package audio

import (
	"bufio"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	mp3 "github.com/hajimehoshi/go-mp3"
	"github.com/mewkiz/flac"
)

// The seek bar is optional. Never let its analysis queue compete with
// playback or scan an entire audiobook to show its first few seconds.
const (
	waveBins       = 300
	maxWaveFile    = 96 << 20
	maxWaveSeconds = 12 * 60
)

var errWave = errors.New("no measured waveform available for this track")

type waveCache struct {
	mu    sync.Mutex
	slots chan struct{}
	next  int
	rows  [256]struct {
		id             string
		size, modified int64
		bars           []int
	}
}

// Waveform returns 300 relative loudness measurements in playback order.
// No URI, path or codec can be supplied by the browser.
func (e *Engine) Waveform(id string) ([]int, error) {
	if !strings.HasPrefix(id, "local_") {
		return nil, errWave
	}
	item, ok := e.cat.Lookup(id)
	if !ok || item.Container || item.Duration > maxWaveSeconds || item.Kind == "book" && item.Duration == 0 {
		return nil, errWave
	}
	select {
	case e.waves.slots <- struct{}{}:
	default:
		return nil, errWave
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	result := make(chan []int, 1)
	go func() {
		// Even if a network file open stalls, the caller times out and the
		// worker retains its slot until the OS returns. Bound stuck jobs to two.
		defer func() { <-e.waves.slots }()
		defer close(result)
		defer func() { _ = recover() }() // an unreadable codec must not stop playback
		result <- e.analyse(ctx, id)
	}()
	select {
	case bars := <-result:
		if len(bars) == waveBins {
			return bars, nil
		}
	case <-ctx.Done():
	}
	return nil, errWave
}

func (e *Engine) analyse(ctx context.Context, id string) []int {
	path, ok := e.cat.File(id)
	if !ok {
		return nil
	}
	f, err := e.cat.Open(id)
	if err != nil {
		return nil
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil || fi.Size() <= 0 || fi.Size() > maxWaveFile || ctx.Err() != nil {
		return nil
	}
	c := &e.waves
	c.mu.Lock()
	for i := range c.rows {
		row := &c.rows[i]
		if row.id == id && row.size == fi.Size() && row.modified == fi.ModTime().UnixNano() {
			bars := slices.Clone(row.bars)
			c.mu.Unlock()
			return bars
		}
	}
	c.mu.Unlock()
	ext := strings.ToLower(filepath.Ext(path))
	bars := measure(ctx, f, fi.Size(), ext)
	if len(bars) == 0 || ctx.Err() != nil {
		return nil
	}
	c.mu.Lock()
	row := &c.rows[c.next]
	row.id, row.size, row.modified, row.bars = id, fi.Size(), fi.ModTime().UnixNano(), slices.Clone(bars)
	c.next = (c.next + 1) % len(c.rows)
	c.mu.Unlock()
	return bars
}

func measure(ctx context.Context, f *os.File, size int64, ext string) []int {
	r := io.LimitReader(f, size)
	switch ext {
	case ".mp3":
		if size > 32<<20 {
			return nil
		}
		return mp3Bars(ctx, bufio.NewReaderSize(r, 128<<10))
	case ".flac":
		return flacBars(ctx, bufio.NewReaderSize(r, 128<<10))
	case ".wav":
		return wavBars(ctx, bufio.NewReaderSize(r, 128<<10))
	default:
		return ffmpegBars(ctx, r, ext)
	}
}

type energy struct {
	sum float64
	n   int
}

func (e *energy) add(s float64) { e.sum += s * s; e.n++ }

type levels [waveBins]energy

// RMS combines both channels without cancelling out-of-phase audio.
// Anchor to the 98th percentile like Wave on Android so an isolated click
// doesn't flatten a whole song. Preserve actual silence.
func (v *levels) bars() []int {
	var values [waveBins]float64
	for i, bin := range v {
		if bin.n > 0 {
			values[i] = math.Sqrt(bin.sum / float64(bin.n))
		}
	}
	sorted := values
	slices.Sort(sorted[:])
	ref := sorted[waveBins*98/100]
	if ref == 0 {
		ref = sorted[waveBins-1]
	}
	out := make([]int, waveBins)
	if ref == 0 {
		return out
	}
	for i, x := range values {
		out[i] = int(math.Round(100 * math.Sqrt(min(1, x/ref))))
	}
	return out
}

func (e *energy) pcm16(data []byte) {
	for len(data) >= 2 {
		e.add(float64(int16(binary.LittleEndian.Uint16(data))))
		data = data[2:]
	}
}

// Decode sequentially so the MP3 bit reservoir is intact at every point
// and a VBR file is aligned by playback time. Retain only the energy in
// each 256-sample window rather than whole minutes of decoded PCM.
func mp3Bars(ctx context.Context, input *bufio.Reader) []int {
	// Strip length-checked tags without allocating a buffer from the
	// publisher-supplied tag size.
	for count := 0; ; count++ {
		hdr, err := input.Peek(10)
		if err != nil || count > 4 {
			return nil
		}
		if string(hdr[:3]) != "ID3" {
			break
		}
		n := 0
		for _, b := range hdr[6:10] {
			if b >= 128 {
				return nil
			}
			n = (n << 7) | int(b)
		}
		if n > 16<<20 {
			return nil
		}
		if _, err = input.Discard(10 + n); err != nil {
			return nil
		}
	}
	d, err := mp3.NewDecoder(input)
	if err != nil || d.SampleRate() <= 0 || d.SampleRate() > 48000 {
		return nil
	}
	const block = 256
	var buf [block * 4]byte
	power := make([]energy, 0, 4096)
	for {
		if ctx.Err() != nil {
			return nil
		}
		n, err := io.ReadFull(d, buf[:])
		if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
			return nil
		}
		if n > 0 {
			if len(power)*block+n/4 > d.SampleRate()*maxWaveSeconds {
				return nil
			}
			var frame energy
			frame.pcm16(buf[:n])
			power = append(power, frame)
		}
		if err != nil {
			break
		}
	}
	if len(power) == 0 {
		return nil
	}
	var bins levels
	for i := range bins {
		first := i * len(power) / waveBins
		last := max(first+1, (i+1)*len(power)/waveBins)
		for _, v := range power[first:last] {
			bins[i].sum += v.sum
			bins[i].n += v.n
		}
	}
	return bins.bars()
}

func flacBars(ctx context.Context, r *bufio.Reader) []int {
	header, err := r.Peek(8)
	if err != nil || string(header[:4]) != "fLaC" || binary.BigEndian.Uint32(header[4:])&0x7fffffff != 34 {
		return nil
	}
	s, err := flac.New(r)
	if err != nil || s.Info == nil || s.Info.NSamples < waveBins || s.Info.NSamples > uint64(s.Info.SampleRate)*maxWaveSeconds || s.Info.NSamples > 100_000_000 {
		return nil
	}
	var bins levels
	total := s.Info.NSamples
	var pos uint64
	for pos < total {
		if ctx.Err() != nil {
			return nil
		}
		fr, err := s.ParseNext()
		if err != nil || fr.BlockSize == 0 || pos+uint64(fr.BlockSize) > total {
			return nil
		}
		for _, channel := range fr.Subframes {
			if len(channel.Samples) != int(fr.BlockSize) {
				return nil
			}
			for n, sample := range channel.Samples {
				bins[(pos+uint64(n))*waveBins/total].add(float64(sample))
			}
		}
		pos += uint64(fr.BlockSize)
	}
	return bins.bars()
}

func wavBars(ctx context.Context, r io.Reader) []int {
	var h [16]byte
	if _, err := io.ReadFull(r, h[:12]); err != nil || string(h[:4]) != "RIFF" || string(h[8:12]) != "WAVE" {
		return nil
	}
	le := binary.LittleEndian
	var frame, width, rate int
	for range 256 {
		if _, err := io.ReadFull(r, h[:8]); err != nil || ctx.Err() != nil {
			return nil
		}
		n := int(le.Uint32(h[4:8]))
		if n < 0 || n > maxWaveFile {
			return nil
		}
		switch string(h[:4]) {
		case "fmt ":
			if n < 16 {
				return nil
			}
			if _, err := io.ReadFull(r, h[:]); err != nil || le.Uint16(h[:]) != 1 {
				return nil
			}
			ch := int(le.Uint16(h[2:]))
			rate = int(le.Uint32(h[4:]))
			frame = int(le.Uint16(h[12:]))
			bits := int(le.Uint16(h[14:]))
			width = bits / 8
			if width < 1 || width > 4 || bits%8 != 0 || ch < 1 || ch > 8 || frame != ch*width || rate < 1 || rate > 384000 {
				return nil
			}
			n -= 16
		case "data":
			if frame == 0 || n/frame < waveBins || n/frame > rate*maxWaveSeconds {
				return nil
			}
			var bins levels
			buf := make([]byte, 4096*frame)
			total := n / frame
			for pos := 0; pos < total; {
				part := buf[:min(4096, total-pos)*frame]
				if _, err := io.ReadFull(r, part); err != nil || ctx.Err() != nil {
					return nil
				}
				for j := 0; j < len(part); j += width {
					// High 16 bits suffice for the envelope, including PCM24/32.
					sample := int(part[j]) - 128
					if width >= 2 {
						sample = int(int16(le.Uint16(part[j+width-2:])))
					}
					bins[(pos+j/frame)*waveBins/total].add(float64(sample))
				}
				pos += len(part) / frame
			}
			return bins.bars()
		}
		if _, err := io.CopyN(io.Discard, r, int64(n+(n&1))); err != nil {
			return nil
		}
	}
	return nil
}
