package main

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"soyes/internal/film"
)

// A browser with the tab picker runs on this computer. It gets a separate
// origin and a short-lived, one-use invitation. No desktop token, LAN
// listener, browser cookies, filesystem or general controller API here.
type tabLinks struct {
	sync.Mutex
	slot *watchTab
}
type watchTab struct {
	sync.Mutex
	server                        *http.Server
	invite, bearer, room, session string
	delay                         int
	limited, closed               bool
	last                          time.Time
	request                       func(string, json.RawMessage) (any, error)
	selected                      json.RawMessage
}
type tabStatus struct {
	Room    string `json:"room"`
	Claimed bool   `json:"claimed"`
	Live    bool   `json:"live"`
}

func (t *watchTab) status() tabStatus {
	if t == nil {
		return tabStatus{}
	}
	t.Lock()
	defer t.Unlock()
	if t.closed {
		return tabStatus{}
	}
	return tabStatus{t.room, t.bearer != "", t.session != ""}
}
func (links *tabLinks) stop() {
	links.Lock()
	defer links.Unlock()
	if links.slot != nil {
		links.slot.stop()
		links.slot = nil
	}
}
func (t *watchTab) disconnect() {
	if t.session != "" {
		payload, _ := json.Marshal(map[string]string{"id": t.session})
		t.session = ""
		_, _ = t.request("film.close", payload)
	}
}
func (t *watchTab) stop() {
	t.Lock()
	if t.closed {
		t.Unlock()
		return
	}
	t.closed = true
	t.invite = ""
	t.bearer = ""
	t.disconnect()
	t.Unlock()
	_ = t.server.Close()
}
func randomTabKey() string {
	var key [32]byte
	rand.Read(key[:])
	return hex.EncodeToString(key[:])
}
func (t *watchTab) serve() (string, error) {
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	t.invite = randomTabKey()
	t.last = time.Now()
	t.server = &http.Server{Addr: l.Addr().String(), Handler: t, ReadHeaderTimeout: 4 * time.Second, ReadTimeout: 8 * time.Second, WriteTimeout: 10 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 8192}
	link := "http://" + t.server.Addr + "/#" + t.invite
	go func() { _ = t.server.Serve(l); t.stop() }()
	go func() {
		ticker := time.NewTicker(5 * time.Second)
		defer ticker.Stop()
		for now := range ticker.C {
			t.Lock()
			stale := t.closed || now.Sub(t.last) > 5*time.Minute || (t.session != "" && now.Sub(t.last) > 20*time.Second)
			t.Unlock()
			if stale {
				t.stop()
				return
			}
		}
	}()
	return link, nil
}
func (t *watchTab) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Cache-Control", "no-store")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
	h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(), display-capture=(self)")
	h.Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; media-src 'self' blob:; frame-ancestors 'none'; object-src 'none'; base-uri 'none'; form-action 'none'")
	if r.Host != t.server.Addr || r.Header.Get("Sec-Fetch-Site") == "cross-site" || r.URL.RawQuery != "" {
		http.Error(w, "Forbidden", 403)
		return
	}
	if r.Method == http.MethodGet {
		name := strings.TrimPrefix(r.URL.Path, "/")
		if name == "" {
			name = "watch.html"
		}
		switch name {
		case "watch.html", "watch.js", "watch.css", "film-tap.js", "film-worker.js", "lamejs.iife.js", "logo.svg", "inter-latin-wght-normal.woff2", "space-grotesk-latin-wght-normal.woff2":
			data, e := web.ReadFile("web/" + name)
			if e != nil {
				http.NotFound(w, r)
				return
			}
			switch {
			case strings.HasSuffix(name, ".js"):
				h.Set("Content-Type", "text/javascript")
			case strings.HasSuffix(name, ".css"):
				h.Set("Content-Type", "text/css")
			case strings.HasSuffix(name, ".svg"):
				h.Set("Content-Type", "image/svg+xml")
			case strings.HasSuffix(name, ".woff2"):
				h.Set("Content-Type", "font/woff2")
			default:
				h.Set("Content-Type", "text/html; charset=utf-8")
			}
			_, _ = w.Write(data)
		default:
			http.NotFound(w, r)
		}
		return
	}
	if r.Method != http.MethodPost || r.Header.Get("Origin") != "http://"+r.Host || r.Header.Get("Content-Type") != "application/json" {
		http.Error(w, "Forbidden", 403)
		return
	}
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 24576))
	if err != nil || !json.Valid(b) {
		http.Error(w, "Invalid payload", 400)
		return
	}
	t.Lock()
	defer t.Unlock()
	claim := r.URL.Path == "/claim"
	expected := t.bearer
	if claim {
		expected = t.invite
	}
	if expected == "" || t.closed || time.Since(t.last) > 5*time.Minute || subtle.ConstantTimeCompare([]byte(expected), []byte(r.Header.Get("X-SoYes-Watch"))) != 1 {
		http.Error(w, "Return to Video in SoYes and open a new player.", 403)
		return
	}
	h.Set("Content-Type", "application/json")
	enc := json.NewEncoder(w)
	t.last = time.Now()
	switch r.URL.Path {
	case "/claim":
		t.bearer = randomTabKey()
		t.invite = ""
		_ = enc.Encode(map[string]any{"key": t.bearer, "room": t.room, "delay": t.delay, "limited": t.limited})
		return
	case "/stop":
		t.disconnect()
		_ = enc.Encode(true)
		return
	case "/open":
		if t.session != "" {
			http.Error(w, "Already sharing", 409)
			return
		}
		var result any
		result, err = t.request("film.open", t.selected)
		if err == nil {
			state := result.(film.State)
			t.session = state.ID
			_ = enc.Encode(map[string]bool{"ok": true})
			return
		}
	case "/push":
		if t.session == "" {
			http.Error(w, "Choose a tab first", 409)
			return
		}
		var data struct{ Audio []byte }
		if json.Unmarshal(b, &data) != nil || len(data.Audio) == 0 || len(data.Audio) > 16384 {
			http.Error(w, "Invalid audio", 400)
			return
		}
		payload, _ := json.Marshal(map[string]any{"id": t.session, "audio": data.Audio})
		var result any
		result, err = t.request("film.push", payload)
		if err == nil {
			_ = enc.Encode(map[string]bool{"ready": result.(film.State).Ready})
			return
		}
		t.disconnect()
	default:
		http.NotFound(w, r)
		return
	}
	w.WriteHeader(400)
	_ = enc.Encode(map[string]string{"error": err.Error()})
}

// Searches and watch links go straight to the system browser. Never open a
// caller-supplied URL, pass a command line to a shell or keep a search log.
var videoID = regexp.MustCompile(`^[A-Za-z0-9_-]{11}$`)

func youtubeURL(text string) (string, error) {
	q := strings.TrimSpace(text)
	if len(q) > 1200 || strings.ContainsAny(q, "\x00\r\n") {
		return "", errors.New("Enter a search or one YouTube video link.")
	}
	if q == "" {
		return "https://www.youtube.com/", nil
	}
	lower := strings.ToLower(q)
	for _, prefix := range []string{"youtube.com/", "www.youtube.com/", "m.youtube.com/", "youtu.be/", "music.youtube.com/"} {
		if strings.HasPrefix(lower, prefix) {
			q = "https://" + q
			break
		}
	}
	if !strings.Contains(q, "://") && !strings.HasPrefix(q, "//") {
		return "https://www.youtube.com/results?search_query=" + url.QueryEscape(q), nil
	}
	bad := errors.New("Paste a YouTube watch link or enter a search.")
	u, err := url.Parse(q)
	if err != nil || u.User != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return "", bad
	}
	var id string
	switch strings.ToLower(u.Host) {
	case "youtu.be":
		id = strings.TrimPrefix(u.Path, "/")
	case "www.youtube.com", "youtube.com", "m.youtube.com", "music.youtube.com":
		if u.Path == "/watch" {
			id = u.Query().Get("v")
		} else {
			for _, prefix := range []string{"/shorts/", "/live/", "/embed/"} {
				if strings.HasPrefix(u.Path, prefix) {
					id = strings.TrimPrefix(u.Path, prefix)
					break
				}
			}
		}
	}
	if !videoID.MatchString(id) {
		return "", bad
	}
	return "https://www.youtube.com/watch?v=" + id, nil
}
func (a *app) watch(action string, b json.RawMessage) (any, error) {
	var q struct {
		ID, Query string
		Members   []string
		Delay     int
	}
	if len(b) > 24576 || json.Unmarshal(b, &q) != nil {
		return nil, errors.New("Invalid video selection.")
	}
	if action == "film.youtube" {
		address, err := youtubeURL(q.Query)
		if err != nil {
			return nil, err
		}
		if err := systemBrowser(address); err != nil {
			return nil, errors.New("Cannot open your browser. Check the default browser setting.")
		}
		return nil, nil
	}
	links := &a.tabs
	if action == "film.tabStop" {
		links.stop()
		return nil, nil
	}
	links.Lock()
	defer links.Unlock()
	if action == "film.tabStatus" {
		return links.slot.status(), nil
	}
	if links.slot.status().Live {
		return nil, errors.New("Stop the current tab before opening another.")
	}
	group, err := a.speakers.Share(q.ID)
	if err != nil {
		return nil, err
	}
	if !group.Matches(q.Members) {
		return nil, errors.New("The group changed. Choose your rooms again.")
	}
	selection, _ := json.Marshal(map[string]any{"id": q.ID, "members": q.Members})
	tab := &watchTab{room: group.Name, delay: min(3000, max(0, q.Delay)), limited: q.Delay > 3000, request: a.movie, selected: selection}
	link, err := tab.serve()
	if err != nil {
		return nil, err
	}
	if links.slot != nil {
		links.slot.stop()
	}
	links.slot = tab
	return map[string]any{"url": link, "opened": systemBrowser(link) == nil}, nil
}
