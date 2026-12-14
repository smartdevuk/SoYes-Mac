package youtube

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strings"
	"time"
)

// Only the authenticated control API issues a per-movie key. The loopback
// media client presents this key instead of receiving a signed remote URL.
// A small fixed upper bound keeps a seek from pulling the rest of a movie.
const window = 2 << 20

var streamUnavailable = errors.New("YouTube declined this stream. Your room hasn’t changed. Try again later or choose another video.")

// A user may explicitly retry a transport error. Avoid retry prompts for
// age gates, login, unsupported streams or rate-limited connections.
func CanRetry(err error) bool {
	return errors.Is(err, unavailable) || errors.Is(err, streamUnavailable)
}

type reader struct {
	guest             *guest
	ctx               context.Context
	transport         http.RoundTripper
	t                 track
	offset, remaining int64
	body              io.ReadCloser
}

func (r *reader) close() {
	if r.body != nil {
		r.body.Close()
		r.body = nil
	}
}
func (r *reader) Seek(delta int64, whence int) (int64, error) {
	switch whence {
	case io.SeekStart:
	case io.SeekCurrent:
		delta += r.offset
	case io.SeekEnd:
		delta += r.t.size
	default:
		return 0, invalid
	}
	if delta < 0 || delta > r.t.size {
		return 0, invalid
	}
	if delta != r.offset {
		r.close()
		r.offset = delta
	}
	return delta, nil
}
func (r *reader) open(size int64) error {
	r.close()
	first, last := r.offset, min(r.t.size-1, r.offset+size-1)
	req, e := http.NewRequestWithContext(r.ctx, http.MethodGet, r.t.address, nil)
	if e != nil || !trusted(req.URL) {
		return unsupported
	}
	req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", first, last))
	req.Header.Set("User-Agent", playerUA)
	req.Header.Set("Accept-Encoding", "identity")
	client := http.Client{Transport: r.transport, Timeout: 25 * time.Second, CheckRedirect: func(n *http.Request, via []*http.Request) error {
		if len(via) > 3 || !trusted(n.URL) {
			return http.ErrUseLastResponse
		}
		return nil
	}}
	resp, e := client.Do(req)
	if e != nil {
		return unavailable
	}
	expected := fmt.Sprintf("bytes %d-%d/%d", first, last, r.t.size)
	kind, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if resp.StatusCode != http.StatusPartialContent || kind != r.t.kind || resp.Header.Get("Content-Range") != expected ||
		(resp.ContentLength != -1 && resp.ContentLength != last-first+1) {
		resp.Body.Close()
		if resp.StatusCode == 429 {
			return rateLimited
		}
		if resp.StatusCode == 403 {
			// A late read can expire only its own playback session.
			if r.guest != nil {
				r.guest.refused.Store(true)
			}
			return streamUnavailable
		}
		return unsupported
	}
	r.body = resp.Body
	r.remaining = last - first + 1
	return nil
}
func (r *reader) Read(p []byte) (int, error) {
	if r.offset >= r.t.size {
		return 0, io.EOF
	}
	if r.body == nil {
		if err := r.open(window); err != nil {
			return 0, err
		}
	}
	n, err := r.body.Read(p[:min(int64(len(p)), r.remaining)])
	r.offset += int64(n)
	r.remaining -= int64(n)
	if r.remaining == 0 {
		r.close()
		err = nil
	} else if err == io.EOF {
		err = io.ErrUnexpectedEOF
	}
	return n, err
}

// Check both tracks away from byte zero before offering to change a room.
// A playable first frame alone doesn't establish that seeking will work.
func probe(ctx context.Context, transport http.RoundTripper, s *session) error {
	ctx, cancel := context.WithTimeout(ctx, 9*time.Second)
	defer cancel()
	tracks := []track{s.video}
	if s.video != s.audio {
		tracks = append(tracks, s.audio)
	}
	ch := make(chan error, len(tracks))
	for _, t := range tracks {
		go func() {
			r := reader{guest: s.guest, ctx: ctx, transport: transport, t: t, offset: t.size / 2}
			defer r.close()
			err := r.open(1024)
			if err == nil {
				if _, e := io.CopyN(io.Discard, r.body, r.remaining); e != nil {
					err = unavailable
				}
			}
			ch <- err
		}()
	}
	// Do not refresh if the other request failed for another reason,
	// particularly a rate limit. A muxed file needs only one check.
	var refused error
	for range tracks {
		if err := <-ch; err != nil {
			if !errors.Is(err, streamUnavailable) {
				return err
			}
			refused = err
		}
	}
	return refused
}

func (c *Client) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	key, which, ok := strings.Cut(strings.TrimPrefix(r.URL.Path, "/movie/"), "/")
	c.mu.Lock()
	s := c.now
	c.mu.Unlock()
	if !ok || (r.Method != "GET" && r.Method != "HEAD") || s == nil || key != s.key || time.Now().After(s.until) || (which != "video" && which != "audio") {
		http.NotFound(w, r)
		return
	}
	if strings.Contains(r.Header.Get("Range"), ",") {
		w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
		return
	}
	t := s.video
	if which == "audio" {
		t = s.audio
	}
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	stop := context.AfterFunc(s.ctx, cancel)
	defer stop()
	src := &reader{guest: s.guest, ctx: ctx, t: t, transport: c.transport}
	defer src.close()
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Content-Type", t.kind)
	http.ServeContent(w, r, "stream.mp4", time.Time{}, src)
}
