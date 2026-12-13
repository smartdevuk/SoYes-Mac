// Package party serves a temporary, deliberately small remote on a trusted LAN.
// The desktop API, audio relay and credentials are never mounted here.
package party

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net"
	"net/http"
	"path"
	"sort"
	"strings"
	"sync"
	"time"
)

// Only explicitly public fields can cross the LAN boundary. No source IDs,
// speaker addresses, file paths, playback URLs or DIDL metadata.
type Song struct {
	Title    string `json:"title"`
	Artist   string `json:"artist,omitempty"`
	Album    string `json:"album,omitempty"`
	Duration int    `json:"duration,omitempty"`
}
type Track struct {
	Song
	Number int  `json:"number"`
	Votes  int  `json:"votes"`
	Mine   bool `json:"mine,omitempty"`
	Queued bool `json:"queued,omitempty"`
}
type Playback struct {
	Song
	Playing   bool   `json:"playing"`
	Position  int    `json:"position"`
	Volume    int    `json:"volume"`
	Available bool   `json:"available"`
	UpNext    []Song `json:"upNext,omitempty"`
}
type Board struct {
	Room      string   `json:"room"`
	Title     string   `json:"title"`
	Expires   int64    `json:"expires"`
	Remote    bool     `json:"remote"`
	MaxVolume int      `json:"maxVolume"`
	Tracks    []Track  `json:"tracks"`
	Now       Playback `json:"now"`
}
type Host struct {
	Board
	ID     string `json:"id"`
	Guest  string `json:"guest"`
	Tablet string `json:"tablet"`
}
type Options struct {
	Room, Title string
	Music       []Song
	Tablet      bool
	MaxVolume   int
	Assets      fs.FS
	Read        func() (Playback, error)
	Control     func(string, int) error
	Queue       func(int, bool) error
}
type Session struct {
	opt                     Options
	host, id, guest, tablet string
	expiry                  time.Time
	server                  *http.Server
	mu                      sync.Mutex
	closed                  bool
	now                     Playback
	votes                   []map[string]bool
	first                   []uint64
	sequence                uint64
	queued                  []bool
	clients                 map[string]time.Time
	command                 sync.Mutex
	last                    time.Time
	stop                    chan struct{}
	changed                 chan struct{}
}

func token() string {
	var b [24]byte
	rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

// Use only the local address on the route to this private IPv4 speaker.
func Start(speaker string, opt Options) (*Session, error) {
	ip := net.ParseIP(speaker)
	if ip.To4() == nil || !ip.IsPrivate() {
		return nil, errors.New("Select a Sonos room on a private network.")
	}
	c, err := net.DialUDP("udp4", nil, &net.UDPAddr{IP: ip, Port: 1400})
	if err != nil {
		return nil, err
	}
	local := c.LocalAddr().(*net.UDPAddr).IP
	c.Close()
	if !local.IsPrivate() {
		return nil, errors.New("Use a trusted private Wi-Fi network.")
	}
	return start(local, opt)
}
func start(local net.IP, opt Options) (*Session, error) {
	n := len(opt.Music)
	if n > 500 || (n == 0 && !opt.Tablet) || opt.MaxVolume < 0 || opt.MaxVolume > 60 {
		return nil, errors.New("Choose up to 500 tracks or enable the tablet remote.")
	}
	ln, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: local})
	if err != nil {
		return nil, err
	}
	s := &Session{opt: opt, host: ln.Addr().String(), id: token(), expiry: time.Now().Add(4 * time.Hour),
		stop: make(chan struct{}), changed: make(chan struct{}, 1), votes: make([]map[string]bool, n), first: make([]uint64, n), queued: make([]bool, n), clients: make(map[string]time.Time)}
	if n > 0 {
		s.guest = token()
	}
	if opt.Tablet {
		s.tablet = token()
	}
	for i := range s.votes {
		s.votes[i] = make(map[string]bool)
	}
	s.server = &http.Server{Handler: s, ReadHeaderTimeout: 4 * time.Second, ReadTimeout: 6 * time.Second, WriteTimeout: 18 * time.Second, IdleTimeout: 20 * time.Second, MaxHeaderBytes: 8192}
	go func() { _ = s.server.Serve(ln); s.Close() }()
	go s.watch()
	return s, nil
}
func (s *Session) Close() {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	s.closed = true
	close(s.stop)
	s.mu.Unlock()
	_ = s.server.Close()
}
func (s *Session) watch() {
	expiry := time.NewTimer(time.Until(s.expiry))
	defer expiry.Stop()
	tick := time.NewTicker(3 * time.Second)
	defer tick.Stop()
	for {
		now, err := s.opt.Read()
		s.mu.Lock()
		if err != nil {
			s.now = Playback{}
		} else {
			s.now = now
		}
		s.mu.Unlock()
		select {
		case <-s.stop:
			return
		case <-expiry.C:
			s.Close()
			return
		case <-tick.C:
		case <-s.changed:
		}
	}
}

// Coalesce updates and read the actual speaker state in the background.
func (s *Session) refresh() {
	select {
	case s.changed <- struct{}{}:
	default:
	}
}
func (s *Session) board(ip string, remote bool) Board {
	b := Board{Room: s.opt.Room, Title: s.opt.Title, Expires: s.expiry.UnixMilli(), Remote: remote, Now: s.now, Tracks: make([]Track, 0, len(s.votes))}
	if remote {
		b.MaxVolume = s.opt.MaxVolume
	} else {
		b.Now.Volume = -1
		b.Now.UpNext = nil
	}
	for i, song := range s.opt.Music {
		b.Tracks = append(b.Tracks, Track{song, i + 1, len(s.votes[i]), s.votes[i][ip], s.queued[i]})
	}
	sort.SliceStable(b.Tracks, func(i, j int) bool {
		a, b := b.Tracks[i], b.Tracks[j]
		if a.Queued != b.Queued {
			return !a.Queued
		}
		if a.Votes != b.Votes {
			return a.Votes > b.Votes
		}
		return s.first[a.Number-1] < s.first[b.Number-1]
	})
	return b
}
func (s *Session) Host() *Host {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || time.Now().After(s.expiry) {
		return nil
	}
	link := func(key string) string {
		if key == "" {
			return ""
		}
		return "http://" + s.host + "/#" + key
	}
	return &Host{s.board("", true), s.id, link(s.guest), link(s.tablet)}
}
func (s *Session) Enqueue(id string, number int, next bool) error {
	s.command.Lock()
	defer s.command.Unlock()
	i := number - 1
	s.mu.Lock()
	ok := !s.closed && time.Now().Before(s.expiry) && s.id == id && i >= 0 && i < len(s.queued) && !s.queued[i]
	s.mu.Unlock()
	if !ok {
		return errors.New("This pick is no longer available.")
	}
	if err := s.opt.Queue(i, next); err != nil {
		return err
	}
	s.mu.Lock()
	s.queued[i] = true
	clear(s.votes[i])
	s.mu.Unlock()
	s.refresh()
	return nil
}
func (s *Session) vote(ip string, number int) error {
	i := number - 1
	if i < 0 || i >= len(s.votes) || s.queued[i] {
		return errors.New("Choose an available song.")
	}
	if s.votes[i][ip] {
		delete(s.votes[i], ip)
		if len(s.votes[i]) == 0 {
			s.first[i] = 0
		}
		return nil
	}
	used := 0
	for _, v := range s.votes {
		if v[ip] {
			used++
		}
	}
	if used >= 3 {
		return errors.New("Three votes in use. Tap a pick again to swap it.")
	}
	if len(s.votes[i]) == 0 {
		s.sequence++
		s.first[i] = s.sequence
	}
	s.votes[i][ip] = true
	return nil
}
func (s *Session) control(action string, volume int) error {
	if !s.command.TryLock() {
		return errors.New("Another change is in progress.")
	}
	defer s.command.Unlock()
	s.mu.Lock()
	allowed := !s.closed && s.now.Available && time.Now().Before(s.expiry) && time.Since(s.last) > 350*time.Millisecond
	if allowed {
		s.last = time.Now()
	}
	s.mu.Unlock()
	if !allowed {
		return errors.New("Wait for the room to reconnect or finish the last change.")
	}
	switch action {
	case "play", "pause", "next", "previous":
	case "volume":
		if s.opt.MaxVolume == 0 || volume < 0 || volume > s.opt.MaxVolume {
			return errors.New("Outside the host’s volume limit.")
		}
	default:
		return errors.New("Unknown control.")
	}
	if err := s.opt.Control(action, volume); err != nil {
		return errors.New("Couldn’t reach this group. Check the speakers on the desktop.")
	}
	s.refresh()
	return nil
}
func matches(key, expected string) bool {
	return expected != "" && subtle.ConstantTimeCompare([]byte(key), []byte(expected)) == 1
}
func (s *Session) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Cache-Control", "no-store")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
	h.Set("Content-Security-Policy", "default-src 'none'; connect-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self'; font-src 'self'; base-uri 'none'; frame-ancestors 'none'; form-action 'none'")
	addr, _, _ := net.SplitHostPort(r.RemoteAddr)
	ip := net.ParseIP(addr)
	if r.Host != s.host || (!ip.IsPrivate() && !ip.IsLoopback()) {
		http.Error(w, "Forbidden", 403)
		return
	}
	if r.Method == "GET" {
		name := strings.TrimPrefix(r.URL.Path, "/")
		if name == "" {
			name = "remote.html"
		}
		switch name {
		case "remote.html", "remote.js", "remote.css", "logo.svg", "sleeves.webp", "night.webp", "space-grotesk-latin-wght-normal.woff2", "inter-latin-wght-normal.woff2", "ibm-plex-mono-latin-500-normal.woff2":
			if path.Base(name) == name {
				http.ServeFileFS(w, r, s.opt.Assets, name)
				return
			}
		}
		http.NotFound(w, r)
		return
	}
	key := r.Header.Get("X-SoYes-Link")
	remote := matches(key, s.tablet)
	if r.Method != "POST" || r.URL.Path != "/listen" || r.Header.Get("Origin") != "http://"+s.host || (!remote && !matches(key, s.guest)) {
		http.Error(w, "This link is invalid.", 403)
		return
	}
	var q struct {
		Action string
		Number int
		Volume *int
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 512))
	if err != nil || json.Unmarshal(raw, &q) != nil {
		http.Error(w, "Invalid action.", 400)
		return
	}
	s.mu.Lock()
	if s.closed || time.Now().After(s.expiry) {
		s.mu.Unlock()
		http.Error(w, "Link expired.", 410)
		return
	}
	last, known := s.clients[addr]
	if (!known && len(s.clients) >= 128) || time.Since(last) < 100*time.Millisecond {
		s.mu.Unlock()
		http.Error(w, "Try again in a moment.", 429)
		return
	}
	s.clients[addr] = time.Now()
	switch q.Action {
	case "read":
	case "vote":
		err = s.vote(addr, q.Number)
	default:
		if !remote || (q.Action == "volume" && q.Volume == nil) {
			s.mu.Unlock()
			http.Error(w, "Not allowed.", 403)
			return
		}
		value := 0
		if q.Volume != nil {
			value = *q.Volume
		}
		s.mu.Unlock()
		err = s.control(q.Action, value)
		s.mu.Lock()
	}
	if err != nil {
		s.mu.Unlock()
		http.Error(w, err.Error(), 400)
		return
	}
	b := s.board(addr, remote)
	s.mu.Unlock()
	h.Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(b)
}
