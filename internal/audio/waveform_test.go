package audio

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// Three seconds. Silence, a low tone, then a louder tone.
func signal() []byte {
	const rate = 44100
	const size = 3 * rate * 2
	b := make([]byte, 44+size)
	le := binary.LittleEndian
	copy(b, "RIFF")
	le.PutUint32(b[4:], size+36)
	copy(b[8:], "WAVEfmt ")
	le.PutUint32(b[16:], 16)
	le.PutUint16(b[20:], 1)
	le.PutUint16(b[22:], 1)
	le.PutUint32(b[24:], rate)
	le.PutUint32(b[28:], rate*2)
	le.PutUint16(b[32:], 2)
	le.PutUint16(b[34:], 16)
	copy(b[36:], "data")
	le.PutUint32(b[40:], size)
	for i := range rate * 3 {
		gain := [3]float64{0, 2000, 20000}[i/rate]
		value := gain * math.Sin(2*math.Pi*440*float64(i)/rate)
		le.PutUint16(b[44+i*2:], uint16(int16(value)))
	}
	return b
}

func checkSignal(t *testing.T, bars []int) {
	t.Helper()
	if len(bars) != 300 || slices.Min(bars) < 0 || slices.Max(bars) != 100 {
		t.Fatalf("invalid bars (%d)", len(bars))
	}
	mean := func(window []int) int {
		total := 0
		for _, b := range window {
			total += b
		}
		return total / len(window)
	}
	low, mid, high := mean(bars[12:88]), mean(bars[112:188]), mean(bars[212:288])
	if low > 2 || mid < 19 || mid > 45 || high < 80 {
		t.Fatalf("unexpected amplitude %d %d %d", low, mid, high)
	}
}

func TestWaveform(t *testing.T) {
	b := signal()
	e, item := indexedAudio(t, "Study.wav", b)
	p, err := e.Waveform(item.ID)
	if err != nil {
		t.Fatal(err)
	}
	checkSignal(t, p)
	p[30] = 99
	p, err = e.Waveform(item.ID)
	if err != nil || p[30] != 0 || e.waves.next != 1 {
		t.Fatal("waveform cache not isolated")
	}
	for _, id := range []string{"https://example.org/song.mp3", "local_missing", "../../Study.wav"} {
		if _, err = e.Waveform(id); err == nil {
			t.Fatal("unindexed audio accepted")
		}
	}
	path, _ := e.cat.File(item.ID)
	if err = os.WriteFile(path, b[:1000], 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = e.Waveform(item.ID); err == nil {
		t.Fatal("waveform was stale")
	}
}

func TestWaveformBounds(t *testing.T) {
	long := signal()
	binary.LittleEndian.PutUint32(long[24:], 1)
	e, it := indexedAudio(t, "Long.wav", long)
	if _, err := e.Waveform(it.ID); err == nil {
		t.Fatal("analysed an oversized duration")
	}
	if bars := mp3Bars(context.Background(), bufio.NewReader(bytes.NewBufferString("ID3abc\x7f\x7f\x7f\x7f"))); bars != nil {
		t.Fatal("invalid tag accepted")
	}
	t.Setenv("SOYES_FFMPEG", "ffmpeg")
	if bars := ffmpegBars(context.Background(), bytes.NewReader(sample), ".m4a"); bars != nil {
		t.Fatal("non-absolute decoder path accepted")
	}
}

func TestWaveformCodecs(t *testing.T) {
	// FFmpeg makes disposable fixtures only. Disable it during the built-in
	// MP3 and FLAC tests to prove they work offline on a vanilla installation.
	exe, err := exec.LookPath("ffmpeg")
	if err != nil || !filepath.IsAbs(exe) {
		t.Skip("FFmpeg not installed for fixture generation")
	}
	for _, ext := range []string{"mp3", "flac", "aac"} {
		t.Run(ext, func(t *testing.T) {
			t.Setenv("SOYES_FFMPEG", "")
			args := []string{"-loglevel", "error", "-f", "wav", "-i", "pipe:0"}
			path := filepath.Join(t.TempDir(), "signal."+ext)
			if ext == "aac" {
				t.Setenv("SOYES_FFMPEG", exe)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, exe, append(args, path)...)
			cmd.Stdin = bytes.NewReader(signal())
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("fixture: %v %s", err, out)
			}
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			e, it := indexedAudio(t, filepath.Base(path), data)
			bars, err := e.Waveform(it.ID)
			if err != nil {
				t.Fatal(err)
			}
			checkSignal(t, bars)
		})
	}
}
