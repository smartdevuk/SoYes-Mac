package catalog

import (
	"encoding/binary"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/dhowden/tag"
)

// Audio metadata readers issue many tiny reads. Cache a 32 KiB window so a
// directory scan doesn't need an SMB round trip per ID3 field or MP4 atom.
// Both bytes read and operations are bounded even when the input is damaged.
type tagReader struct {
	f                *os.File
	size, pos, start int64
	window           []byte
	bytes, ops       int64
}

func reader(f *os.File, size int64) *tagReader {
	return &tagReader{f: f, size: size, bytes: 20 << 20, ops: 25000}
}

func (r *tagReader) Read(p []byte) (int, error) {
	r.ops--
	if r.ops < 0 || int64(len(p)) > r.bytes {
		return 0, io.ErrUnexpectedEOF
	}
	if r.pos >= r.size {
		return 0, io.EOF
	}
	var n int
	var err error
	if r.pos >= r.start && r.pos < r.start+int64(len(r.window)) {
		n = copy(p, r.window[r.pos-r.start:])
	} else if len(p) >= 32<<10 {
		n, err = r.f.ReadAt(p, r.pos)
	} else {
		if r.window == nil {
			r.window = make([]byte, 32<<10)
		}
		r.start = r.pos
		n, err = r.f.ReadAt(r.window[:cap(r.window)], r.pos)
		r.window = r.window[:n]
		n = copy(p, r.window)
		if n > 0 && err == io.EOF {
			err = nil
		}
	}
	r.pos += int64(n)
	r.bytes -= int64(n)
	return n, err
}
func (r *tagReader) Seek(offset int64, whence int) (int64, error) {
	switch whence {
	case io.SeekStart:
	case io.SeekCurrent:
		offset += r.pos
	case io.SeekEnd:
		offset += r.size
	default:
		return r.pos, os.ErrInvalid
	}
	if offset < 0 || offset > r.size {
		return r.pos, io.EOF
	}
	r.pos = offset
	return offset, nil
}
func (r *tagReader) at(pos int64, n int) []byte {
	if _, err := r.Seek(pos, io.SeekStart); err != nil {
		return nil
	}
	buf := make([]byte, n)
	m, _ := io.ReadFull(r, buf)
	return buf[:m]
}
func clean(s string) string {
	s = strings.TrimSpace(strings.ReplaceAll(s, "\x00", " "))
	if len(s) > 1024 {
		s = s[:1024]
	}
	return strings.Clone(strings.ToValidUTF8(s, ""))
}
func (r *record) readTags(f *os.File) {
	// Malformed tags should have the same behaviour as absent tags: keep the
	// filename-derived fallback and continue processing the rest of the share.
	defer func() { recover() }()
	input := reader(f, r.Size)
	i := &r.Item
	ext := strings.ToLower(filepath.Ext(r.Path))
	i.Duration = input.duration(ext)
	input.Seek(0, io.SeekStart)
	tags, err := tag.ReadFrom(input)
	if err != nil || tags == nil {
		return
	}
	if v := clean(tags.Title()); v != "" {
		i.Title = v
	}
	if v := clean(tags.Album()); v != "" {
		i.Album = v
	}
	r.AlbumArtist = clean(tags.AlbumArtist())
	if v := clean(tags.Artist()); v != "" {
		i.Artist = v
	} else if r.AlbumArtist != "" {
		i.Artist = r.AlbumArtist
	}
	i.Genre = clean(tags.Genre())
	if year := tags.Year(); year > 0 && year <= 9999 {
		i.Year = year
	}
	if v, _ := tags.Track(); v > 0 {
		i.Track = v
	}
	if v, _ := tags.Disc(); v > 0 {
		i.Disc = v
	}
	if picture := tags.Picture(); picture != nil && len(picture.Data) > 0 {
		r.Embedded = true
	}
}

var be = binary.BigEndian
var le = binary.LittleEndian

func seconds(samples, rate uint64) int {
	if rate == 0 || samples/rate > 365*86400 {
		return 0
	}
	return int((samples + rate/2) / rate)
}

// Probe only headers, never decode the audio or scan a whole audiobook.
func (r *tagReader) duration(ext string) int {
	h := r.at(0, 48)
	if len(h) < 32 {
		return 0
	}
	switch {
	case string(h[:4]) == "fLaC":
		if h[4]&127 != 0 {
			return 0
		}
		v := be.Uint64(h[18:26])
		return seconds(v&((1<<36)-1), v>>44)
	case string(h[4:8]) == "ftyp":
		return r.mp4Duration()
	case string(h[:4]) == "OggS":
		rate := uint64(0)
		prefix := string(r.at(0, 1024))
		if p := strings.Index(prefix, "vorbis"); p >= 0 && len(prefix) >= p+15 {
			rate = uint64(le.Uint32([]byte(prefix[p+11 : p+15])))
		} else if strings.Contains(prefix, "OpusHead") {
			rate = 48000
		}
		if rate == 0 {
			return 0
		}
		start := max(0, r.size-64*1024)
		tail := r.at(start, int(r.size-start))
		if pos := strings.LastIndex(string(tail), "OggS"); pos >= 0 && pos+14 <= len(tail) {
			return seconds(le.Uint64(tail[pos+6:]), rate)
		}
	case string(h[:4]) == "RIFF" && string(h[8:12]) == "WAVE":
		var rate uint64
		pos := int64(12)
		for range 128 {
			chunk := r.at(pos, 8)
			if len(chunk) < 8 {
				break
			}
			n := int64(le.Uint32(chunk[4:]))
			if string(chunk[:4]) == "fmt " && n >= 12 {
				if data := r.at(pos+16, 4); len(data) == 4 {
					rate = uint64(le.Uint32(data))
				}
			}
			if string(chunk[:4]) == "data" {
				return seconds(uint64(n), rate)
			}
			pos += 8 + n + (n & 1)
		}
	case ext == ".mp3":
		return r.mp3Duration(h)
	}
	return 0
}

func (r *tagReader) mp4Duration() int {
	pos := int64(0)
	for range 256 {
		header := r.at(pos, 16)
		if len(header) < 8 {
			return 0
		}
		n := int64(be.Uint32(header))
		off := int64(8)
		if n == 1 && len(header) >= 16 {
			n = int64(be.Uint64(header[8:]))
			off = 16
		}
		if n < off || n > r.size-pos {
			return 0
		}
		switch string(header[4:8]) {
		case "moov":
			pos += off
		case "mvhd":
			box := r.at(pos+off, 32)
			if len(box) < 32 {
				return 0
			}
			if box[0] == 1 {
				return seconds(be.Uint64(box[24:]), uint64(be.Uint32(box[20:])))
			}
			return seconds(uint64(be.Uint32(box[16:])), uint64(be.Uint32(box[12:])))
		default:
			pos += n
		}
	}
	return 0
}

func (r *tagReader) mp3Duration(header []byte) int {
	start := int64(0)
	if string(header[:3]) == "ID3" {
		for _, b := range header[6:10] {
			start = (start << 7) | int64(b&127)
		}
		start += 10
	}
	data := r.at(start, 4096)
	for p := 0; p+64 <= len(data); p++ {
		f := data[p:]
		if f[0] != 0xff || f[1]&0xe6 != 0xe2 {
			continue
		} // MPEG Layer III
		version := (f[1] >> 3) & 3
		br := f[2] >> 4
		sr := (f[2] >> 2) & 3
		if version == 1 || sr == 3 || br == 0 || br == 15 {
			continue
		}
		rate := uint64([]int{44100, 48000, 32000}[sr])
		bitRate := []uint64{0, 32, 40, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320}[br]
		samples := uint64(1152)
		mono := f[3]>>6 == 3
		info := 36
		if mono {
			info = 21
		}
		if version < 3 {
			rate /= 2
			if version == 0 {
				rate /= 2
			}
			samples = 576
			bitRate = []uint64{0, 8, 16, 24, 32, 40, 48, 56, 64, 80, 96, 112, 128, 144, 160}[br]
			info = 21
			if mono {
				info = 13
			}
		}
		switch string(f[info : info+4]) {
		case "Xing", "Info":
			if be.Uint32(f[info+4:])&1 != 0 {
				return seconds(uint64(be.Uint32(f[info+8:]))*samples, rate)
			}
		}
		if string(f[36:40]) == "VBRI" {
			return seconds(uint64(be.Uint32(f[50:]))*samples, rate)
		}
		// Header-only fallback for constant-rate MP3s without Xing/VBRI.
		return seconds(uint64(r.size-start-int64(p))*8, bitRate*1000)
	}
	return 0
}
