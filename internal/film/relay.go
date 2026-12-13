// Package film serves just the MP3 soundtrack of a selected local video.
// The video and the filesystem stay on the desktop. Each viewing uses a new
// listener, a new random path and one permitted speaker address.
package film

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net"
	"net/http"
	"sync"
	"time"
)

type Room interface {
	IP() string
	Soundtrack(string) error
	StopSoundtrack(string)
}

type State struct {
	ID    string `json:"id"`
	Ready bool   `json:"ready"`
}

type Relay struct {
	mu                         sync.Mutex
	id, host, path, ip         string
	room                       Room
	server                     *http.Server
	peers                      map[chan []byte]struct{}
	last                       []byte
	created, received, written time.Time
	started, closed            bool
	done                       chan struct{}
	tuned                      chan struct{}
	stopped                    chan struct{}
	problem                    string
}

func random() string {
	var nonce [24]byte
	rand.Read(nonce[:])
	return hex.EncodeToString(nonce[:])
}

func Open(room Room) (*Relay, error) {
	ip := net.ParseIP(room.IP())
	if ip.To4() == nil || !ip.IsPrivate() {
		return nil, errors.New("Choose a speaker on a private network.")
	}
	route, err := net.DialUDP("udp4", nil, &net.UDPAddr{IP: ip, Port: 1400})
	if err != nil {
		return nil, err
	}
	local := route.LocalAddr().(*net.UDPAddr).IP
	route.Close()
	if !local.IsPrivate() {
		return nil, errors.New("Check your home network.")
	}
	return open(local, room)
}

func open(local net.IP, room Room) (*Relay, error) {
	listener, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: local})
	if err != nil {
		return nil, err
	}
	now := time.Now()
	r := &Relay{
		id: random(), host: listener.Addr().String(), ip: room.IP(),
		path: "/soyes-sync/" + random() + ".mp3", room: room,
		peers: map[chan []byte]struct{}{}, created: now, received: now,
		done: make(chan struct{}), tuned: make(chan struct{}), stopped: make(chan struct{}),
	}
	r.server = &http.Server{Handler: r, ReadHeaderTimeout: 4 * time.Second, ReadTimeout: 5 * time.Second, MaxHeaderBytes: 8192}
	go func() { _ = r.server.Serve(listener); r.end("The soundtrack connection closed.") }()
	go r.watch()
	return r, nil
}
func (r *Relay) ID() string  { return r.id }
func (r *Relay) url() string { return "http://" + r.host + r.path }
func (r *Relay) Closed() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.closed
}
func (r *Relay) watch() {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case <-r.done:
			return
		case now := <-tick.C:
			r.mu.Lock()
			stalled := now.Sub(r.received) > 6*time.Second
			absent := r.written.IsZero() && now.Sub(r.created) > 20*time.Second
			gone := !r.written.IsZero() && now.Sub(r.written) > 5*time.Second
			r.mu.Unlock()
			if stalled || absent || gone {
				r.end("Soundtrack disconnected. Check the speaker, network and desktop firewall.")
				return
			}
		}
	}
}

// Push accepts a short batch of frames. Keep a single batch for a new reader,
// never an unbounded backlog. A stalled client can reconnect near live.
func (r *Relay) Push(p []byte) (State, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return State{}, errors.New(r.problem)
	}
	if len(p) == 0 || len(p) > 16384 {
		return State{}, errors.New("Invalid audio batch.")
	}
	r.received = time.Now()
	r.last = p
	for q := range r.peers {
		select {
		case q <- p:
		default:
			delete(r.peers, q)
			close(q)
		}
	}
	if !r.started {
		r.started = true
		go func() {
			defer close(r.tuned)
			if !r.Closed() && r.room.Soundtrack(r.url()) != nil {
				r.end("Couldn’t start this group. Check the selected rooms and try again.")
			}
		}()
	}
	return State{r.id, !r.written.IsZero() && time.Since(r.written) < time.Second}, nil
}
func (r *Relay) end(message string) {
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return
	}
	r.closed = true
	r.problem = message
	r.last = nil
	close(r.done)
	started := r.started
	r.mu.Unlock()
	_ = r.server.Close()
	go func() {
		defer close(r.stopped)
		if started {
			<-r.tuned
			r.room.StopSoundtrack(r.url())
		}
	}()
}
func (r *Relay) Close() {
	r.end("Video sync ended.")
	select {
	case <-r.stopped:
	case <-time.After(2500 * time.Millisecond):
	}
}

func (r *Relay) ServeHTTP(w http.ResponseWriter, q *http.Request) {
	addr, _, _ := net.SplitHostPort(q.RemoteAddr)
	if q.Host != r.host || addr != r.ip || q.URL.Path != r.path || q.URL.RawQuery != "" ||
		(q.Method != "GET" && q.Method != "HEAD") {
		http.NotFound(w, q)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "audio/mpeg")
	w.Header().Set("Connection", "close")
	w.Header().Set("Transfer-Encoding", "identity")
	w.Header().Set("Accept-Ranges", "none")
	w.Header().Set("icy-name", "SoYes Video")
	w.Header().Set("icy-br", "192")
	if q.Method == "HEAD" {
		w.WriteHeader(http.StatusOK)
		return
	}
	batches := make(chan []byte, 10)
	r.mu.Lock()
	if r.closed || len(r.peers) >= 4 {
		r.mu.Unlock()
		http.Error(w, "Busy", 503)
		return
	}
	r.peers[batches] = struct{}{}
	if r.last != nil {
		batches <- r.last
	}
	r.mu.Unlock()
	defer func() { r.mu.Lock(); delete(r.peers, batches); r.mu.Unlock() }()
	control := http.NewResponseController(w)
	w.WriteHeader(http.StatusOK)
	if control.Flush() != nil {
		return
	}
	for {
		select {
		case <-q.Context().Done():
			return
		case <-r.done:
			return
		case b, ok := <-batches:
			if !ok {
				return
			}
			_ = control.SetWriteDeadline(time.Now().Add(1800 * time.Millisecond))
			if _, err := w.Write(b); err != nil || control.Flush() != nil {
				return
			}
			r.mu.Lock()
			r.written = time.Now()
			r.mu.Unlock()
		}
	}
}
