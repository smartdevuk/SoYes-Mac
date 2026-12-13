package party

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"
)

func TestBoundaries(t *testing.T) {
	var controls, adds atomic.Int32
	var fail atomic.Bool
	s, err := start(net.IPv4(127, 0, 0, 1), Options{
		Room: "Test room", Music: []Song{{Title: "One"}, {Title: "Two"}, {Title: "Three"}, {Title: "Four"}},
		Tablet: true, MaxVolume: 30, Assets: fstest.MapFS{"remote.html": {Data: []byte("remote")}, "app.js": {Data: []byte("admin")}},
		Read: func() (Playback, error) {
			return Playback{Available: true, Volume: 28, UpNext: []Song{{Title: "Private"}}}, nil
		},
		Control: func(action string, v int) error { controls.Add(1); return nil },
		Queue: func(i int, next bool) error {
			if fail.Load() {
				return errors.New("unavailable")
			}
			if i != 0 || !next {
				t.Errorf("wrong pick %d %v", i, next)
			}
			adds.Add(1)
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for until := time.Now().Add(time.Second); !s.Host().Now.Available; {
		if time.Now().After(until) {
			t.Fatal("reader never ran")
		}
		time.Sleep(time.Millisecond)
	}
	host := s.Host()
	if host.Guest == host.Tablet || !strings.Contains(host.Guest, "/#") {
		t.Fatal("capability separation")
	}
	root := "http://" + s.host
	client := http.Client{Timeout: 2 * time.Second}
	for target, status := range map[string]int{"/": 200, "/app.js": 404, "/api/load": 404, "/cover/local_1": 404, "/remote.html": 200} {
		res, err := client.Get(root + target)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != status {
			t.Errorf("%s: %d", target, res.StatusCode)
		}
	}
	submit := func(ip, key, origin, body string, want int) string {
		t.Helper()
		r := httptest.NewRequest("POST", root+"/listen", bytes.NewBufferString(body))
		r.RemoteAddr = ip + ":27322"
		r.Header.Set("Origin", origin)
		r.Header.Set("X-SoYes-Link", key)
		s.mu.Lock()
		delete(s.clients, ip)
		s.last = time.Time{}
		s.mu.Unlock()
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if w.Code != want {
			t.Errorf("action %q: got %d, want %d", body, w.Code, want)
		}
		return w.Body.String()
	}
	ip := "192.168.3.5"
	const read = `{"action":"read"}`
	submit(ip, "", root, read, 403)
	submit(ip, s.id, root, read, 403)
	submit(ip, s.guest, "https://other.invalid", read, 403)
	submit("203.0.113.7", s.guest, root, read, 403)
	submit(ip, s.guest, root, strings.Repeat("a", 513), 400)
	view := submit(ip, s.guest, root, read, 200)
	for _, secret := range []string{"Private", s.guest, s.tablet, host.ID, `"volume":28`} {
		if strings.Contains(view, secret) {
			t.Fatal("private state visible")
		}
	}
	if !strings.Contains(submit(ip, s.tablet, root, read, 200), "Private") {
		t.Fatal("missing next tracks")
	}
	for _, action := range []string{"stop", "volume", "pause", "play", "next", "previous", "admin.set", "append", "party.queue", "party.stop"} {
		submit(ip, s.guest, root, fmt.Sprintf(`{"action":%q,"volume":20}`, action), 403)
	}
	submit(ip, s.tablet, root, `{"action":"volume","volume":31}`, 400)
	submit(ip, s.tablet, root, `{"action":"volume","volume":-1}`, 400)
	submit(ip, s.tablet, root, `{"action":"volume"}`, 403)
	submit(ip, s.tablet, root, `{"action":"admin.set"}`, 400)
	if controls.Load() != 0 {
		t.Fatal("unapproved control")
	}
	submit(ip, s.tablet, root, `{"action":"volume","volume":30}`, 200)
	if controls.Load() != 1 {
		t.Fatal("volume not sent")
	}
	vote := func(ip string, n, status int) {
		t.Helper()
		submit(ip, s.guest, root, fmt.Sprintf(`{"action":"vote","number":%d}`, n), status)
	}
	vote(ip, 0, 400)
	vote(ip, 5, 400)
	vote(ip, 2, 200)
	vote(ip, 1, 200)
	vote(ip, 3, 200)
	vote(ip, 4, 400)
	if s.Host().Tracks[0].Number != 2 {
		t.Fatal("ties must retain vote order")
	}
	vote(ip, 3, 200)
	vote(ip, 4, 200)
	vote("192.168.3.8", 1, 200)
	if s.Host().Tracks[0].Number != 1 || s.Host().Tracks[0].Votes != 2 {
		t.Fatal("vote count")
	}
	if s.Enqueue("old", 1, true) == nil {
		t.Fatal("stale desktop")
	}
	fail.Store(true)
	if s.Enqueue(s.id, 1, true) == nil || s.Host().Tracks[0].Votes != 2 {
		t.Fatal("failed write lost votes")
	}
	fail.Store(false)
	if err := s.Enqueue(s.id, 1, true); err != nil {
		t.Fatal(err)
	}
	if s.Enqueue(s.id, 1, true) == nil || adds.Load() != 1 {
		t.Fatal("duplicate queue")
	}
	vote(ip, 1, 400)
	vote(ip, 3, 200)
	s.Close()
	if s.Host() != nil {
		t.Fatal("link retained")
	}
	if res, err := client.Get(root); err == nil {
		io.Copy(io.Discard, res.Body)
		res.Body.Close()
		t.Fatal("still listening")
	}
}
func TestPrivateOnly(t *testing.T) {
	for _, addr := range []string{"example.com", "0.0.0.0", "127.0.0.1", "2001:db8::1", "198.51.100.9"} {
		if s, err := Start(addr, Options{Tablet: true}); err == nil {
			s.Close()
			t.Fatalf("accepted public address %s", addr)
		}
	}
	if matches("", "") || matches("a", "") || matches("", "a") {
		t.Fatal("empty credentials")
	}
}
