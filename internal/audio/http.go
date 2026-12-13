package audio

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Local is registered only on the authenticated loopback mux. A request
// supplies a catalogue ID, never a path, hostname or URL.
func (e *Engine) Local(w http.ResponseWriter, r *http.Request) {
	if !allowRead(w, r) {
		return
	}
	id, ok := strings.CutPrefix(r.URL.Path, "/audio/")
	if !ok || !strings.HasPrefix(id, "local_") {
		http.NotFound(w, r)
		return
	}
	e.file(w, r, id)
}

func allowRead(w http.ResponseWriter, r *http.Request) bool {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "private, no-store")
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		w.WriteHeader(http.StatusMethodNotAllowed)
		return false
	}
	return true
}

func (e *Engine) serve(srv *endpoint, w http.ResponseWriter, r *http.Request) {
	peer, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil || r.Host != "" && r.Host != srv.addr || r.URL.RawQuery != "" || r.URL.RawPath != "" {
		http.NotFound(w, r)
		return
	}
	path := r.URL.Path
	isCover := strings.HasPrefix(path, "/cover/") && strings.HasSuffix(path, ".jpg")
	if isCover {
		path = strings.TrimSuffix(strings.TrimPrefix(path, "/cover"), ".jpg")
	}
	e.mu.RLock()
	// Only the selected network and a discovered peer can use issued media URLs.
	allowed := e.servers[srv.host] == srv && e.peers[peer.Addr()]
	key := e.assets[path]
	episode, hasEpisode := e.episodes[key]
	e.mu.RUnlock()
	if key == "" || !allowed {
		http.NotFound(w, r)
		return
	}
	if !allowRead(w, r) {
		return
	}
	select {
	case e.slots <- struct{}{}:
		defer func() { <-e.slots }()
	default:
		w.Header().Set("Retry-After", "2")
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	if isCover {
		if !strings.HasPrefix(key, "local_") {
			http.NotFound(w, r)
			return
		}
		req := r.Clone(r.Context())
		req.URL.Path = "/cover/" + key
		e.cat.Cover(w, req)
		return
	}
	// A fixed WriteTimeout would interrupt long audiobooks. Refresh the
	// deadline after progress so abandoned seeks cannot hold a slot forever.
	ctl := http.NewResponseController(w)
	_ = ctl.SetWriteDeadline(time.Now().Add(2 * time.Minute))
	body := progressWriter{w, ctl}
	if hasEpisode {
		e.podcast(body, r, episode.URI)
		return
	}
	e.file(body, r, key)
}

type progressWriter struct {
	http.ResponseWriter
	ctl *http.ResponseController
}

func (w progressWriter) Write(buf []byte) (int, error) {
	_ = w.ctl.SetWriteDeadline(time.Now().Add(2 * time.Minute))
	return w.ResponseWriter.Write(buf)
}

func (e *Engine) file(w http.ResponseWriter, r *http.Request, id string) {
	path, ok := e.cat.File(id)
	typ := mimeTypes[audioExt(path)]
	if !ok || typ == "" {
		http.NotFound(w, r)
		return
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		http.NotFound(w, r)
		return
	}
	f, err := e.cat.Open(id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() || !os.SameFile(info, st) {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", typ)
	http.ServeContent(w, r, filepath.Base(path), st.ModTime(), f)
}

var byteRange = regexp.MustCompile(`^bytes=([0-9]{0,19})-([0-9]{0,19})$`)

// Request the episode directly from its publisher. Forward no inbound
// credentials, headers (except a validated byte range) or redirect targets.
// PublicClient applies address policy on every redirect and resolved IP.
func (e *Engine) podcast(w http.ResponseWriter, r *http.Request, uri string) {
	rng := r.Header.Get("Range")
	if rng != "" && (!byteRange.MatchString(rng) || rng == "bytes=-") {
		w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
		return
	}
	fetch := func(method string) (*http.Response, error) {
		req, err := http.NewRequestWithContext(r.Context(), method, uri, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Accept-Encoding", "identity")
		req.Header.Set("User-Agent", "SoYes/0.2.1 (Mac podcast player)")
		if rng != "" {
			req.Header.Set("Range", rng)
		}
		return e.client.Do(req)
	}
	res, err := fetch(r.Method)
	if err == nil && r.Method == http.MethodHead && (res.StatusCode >= 400 || res.ContentLength < 0) {
		// Some podcast CDNs accept only GET or give HEAD no useful length.
		res.Body.Close()
		res, err = fetch(http.MethodGet)
	}
	if err != nil {
		w.WriteHeader(http.StatusBadGateway)
		return
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusOK, http.StatusPartialContent:
	case http.StatusRequestedRangeNotSatisfiable:
		w.Header().Set("Content-Range", res.Header.Get("Content-Range"))
		w.WriteHeader(res.StatusCode)
		return
	default:
		w.WriteHeader(http.StatusBadGateway)
		return
	}
	typ, _, _ := strings.Cut(strings.ToLower(res.Header.Get("Content-Type")), ";")
	switch {
	case strings.HasPrefix(typ, "audio/"):
	case typ == "video/mp4" || typ == "application/mp4":
		typ = "audio/mp4"
	case typ == "" || typ == "application/octet-stream" || typ == "binary/octet-stream":
		typ = mimeTypes[audioExt(r.URL.Path)]
	default:
		w.WriteHeader(http.StatusBadGateway)
		return
	}
	length, status := res.ContentLength, res.StatusCode
	cr := res.Header.Get("Content-Range")
	if rng != "" && status == http.StatusOK && length >= 0 {
		// A few hosts ignore Range. Emulate it on finite files for resume.
		start, end, err := bounds(rng, length)
		if err != nil {
			w.Header().Set("Content-Range", fmt.Sprintf("bytes */%d", length))
			w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
			return
		}
		if r.Method == http.MethodGet && start > 0 {
			if _, err = io.CopyN(io.Discard, res.Body, start); err != nil {
				w.WriteHeader(http.StatusBadGateway)
				return
			}
		}
		cr = fmt.Sprintf("bytes %d-%d/%d", start, end, length)
		length = end - start + 1
		status = http.StatusPartialContent
	}
	if status == http.StatusPartialContent {
		if !strings.HasPrefix(cr, "bytes ") {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		w.Header().Set("Content-Range", cr)
	}
	if length >= 0 {
		w.Header().Set("Content-Length", strconv.FormatInt(length, 10))
		w.Header().Set("Accept-Ranges", "bytes")
	}
	w.Header().Set("Content-Type", typ)
	w.WriteHeader(status)
	if r.Method == http.MethodHead {
		return
	}
	if length >= 0 {
		_, _ = io.CopyN(w, res.Body, length)
	} else {
		_, _ = io.Copy(w, res.Body)
	}
}

func bounds(header string, size int64) (int64, int64, error) {
	bad := errors.New("invalid range")
	v := byteRange.FindStringSubmatch(header)
	if len(v) != 3 || size <= 0 {
		return 0, 0, bad
	}
	start, e1 := strconv.ParseInt(v[1], 10, 64)
	end, e2 := strconv.ParseInt(v[2], 10, 64)
	if v[1] == "" {
		if e2 != nil || end <= 0 {
			return 0, 0, bad
		}
		return max(size-end, 0), size - 1, nil
	}
	if e1 != nil || start >= size {
		return 0, 0, bad
	}
	if v[2] == "" {
		return start, size - 1, nil
	}
	if e2 != nil || end < start {
		return 0, 0, bad
	}
	return start, min(end, size-1), nil
}
