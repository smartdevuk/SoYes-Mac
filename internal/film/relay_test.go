package film

import (
	"bytes"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

type mock struct {
	starts chan string
	stops  chan string
}

func (m *mock) IP() string                  { return "127.0.0.1" }
func (m *mock) Soundtrack(url string) error { m.starts <- url; return nil }
func (m *mock) StopSoundtrack(url string)   { m.stops <- url }

func TestSoundtrack(t *testing.T) {
	room := &mock{make(chan string, 1), make(chan string, 1)}
	if _, err := Open(room); err == nil {
		t.Fatal("loopback accepted as a real speaker")
	}
	r, err := open(net.IPv4(127, 0, 0, 1), room)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if r.Closed() || r.ID() == "" || r.path == r.ID() {
		t.Fatal("expected a fresh relay")
	}
	if _, err = r.Push(make([]byte, 16385)); err == nil {
		t.Fatal("oversized batch")
	}
	client := &http.Client{Timeout: 3 * time.Second}
	for _, path := range []string{"/", "/listen", "/api/load", r.path + "?extra"} {
		res, err := client.Get("http://" + r.host + path)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != 404 {
			t.Fatalf("%s status %d", path, res.StatusCode)
		}
	}
	req := httptest.NewRequest("GET", r.url(), nil)
	req.RemoteAddr = "192.168.0.2:1400"
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, req)
	if rr.Code != 404 {
		t.Fatal("unexpected peer accepted")
	}
	head, err := client.Head(r.url())
	if err != nil {
		t.Fatal(err)
	}
	head.Body.Close()
	if head.StatusCode != 200 || head.Header.Get("Content-Type") != "audio/mpeg" {
		t.Fatal("probe failed")
	}
	one := bytes.Repeat([]byte{1}, 2400)
	state, err := r.Push(one)
	if err != nil || state.Ready || state.ID != r.ID() {
		t.Fatal("head must not count as receiving audio")
	}
	select {
	case url := <-room.starts:
		if url != r.url() {
			t.Fatal("unexpected tune")
		}
	case <-time.After(time.Second):
		t.Fatal("no play")
	}
	res, err := client.Get(r.url())
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if len(res.TransferEncoding) != 0 || !res.Close {
		t.Fatal("stream must be close-delimited")
	}
	p := make([]byte, 2400)
	if _, err = io.ReadFull(res.Body, p); err != nil || !bytes.Equal(p, one) {
		t.Fatal("lost initial audio", err)
	}
	two := bytes.Repeat([]byte{2}, 2400)
	for i := 0; i < 100; i++ {
		r.mu.Lock()
		written := !r.written.IsZero()
		r.mu.Unlock()
		if written {
			break
		}
		time.Sleep(time.Millisecond)
	}
	if state, err = r.Push(two); err != nil || !state.Ready {
		t.Fatal("no receiver", err)
	}
	if _, err = io.ReadFull(res.Body, p); err != nil || !bytes.Equal(p, two) {
		t.Fatal("lost next batch", err)
	}
	r.Close()
	select {
	case url := <-room.stops:
		if url != r.url() {
			t.Fatal("wrong stop")
		}
	default:
		t.Fatal("no stop")
	}
	if _, err := r.Push(one); err == nil {
		t.Fatal("closed relay accepted a push")
	}
	if _, err := client.Get(r.url()); err == nil {
		t.Fatal("listener left active")
	}
}

func TestUnused(t *testing.T) {
	m := &mock{make(chan string, 1), make(chan string, 1)}
	s, err := open(net.IPv4(127, 0, 0, 1), m)
	if err != nil {
		t.Fatal(err)
	}
	s.Close()
	if len(m.starts)+len(m.stops) > 0 {
		t.Fatal("touched the speaker before the user started audio")
	}
}
