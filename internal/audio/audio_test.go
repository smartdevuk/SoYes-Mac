package audio

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"soyes/internal/catalog"
	"soyes/internal/model"
)

func TestDirectSharePaths(t *testing.T) {
	unc := `\\NAS-01\Music & Audio\100% classics\№ 2 + #1%20.mp3`
	uri, ok := shareURI(unc)
	if !ok || uri != "x-file-cifs://NAS-01/Music%20%26%20Audio/100%25%20classics/%E2%84%96%202%20%2B%20%231%2520.mp3" {
		t.Fatal(uri)
	}
	if path, ok := sharePath(uri); !ok || path != strings.ReplaceAll(unc, "\\", "/") {
		t.Fatal(path)
	}
	for _, raw := range []string{`D:\Music\01.mp3`, `\\?\UNC\NAS\Music\01.mp3`, `\\user:pass@NAS\Music\01.mp3`, `\\NAS\Music\..\01.mp3`, `//NAS//Music/01.mp3`, `//127.0.0.1/Music/01.mp3`, `//8.8.8.8/Music/01.mp3`} {
		if u, ok := shareURI(raw); ok {
			t.Errorf("accepted %s", u)
		}
	}
}

var sample = bytes.Repeat([]byte("0123456789"), 1024)

func library(t *testing.T) (*Engine, model.Item) {
	t.Helper()
	return indexedAudio(t, "01 - Sea.mp3", sample)
}

func indexedAudio(t *testing.T, name string, data []byte) (*Engine, model.Item) {
	t.Helper()
	c := catalog.New(t.TempDir())
	folder := t.TempDir()
	file := filepath.Join(folder, name)
	if err := os.WriteFile(file, data, 0600); err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(map[string]any{"roots": []map[string]string{{"path": folder, "kind": "track"}}})
	if _, err := c.Call("catalog.scan", body); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(8 * time.Second)
	for {
		status, _ := c.Call("catalog.status", nil)
		b, _ := json.Marshal(status)
		if !bytes.Contains(b, []byte(`"scanning":true`)) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("scan timed out")
		}
		time.Sleep(5 * time.Millisecond)
	}
	it, ok := c.FindFile(file)
	if !ok {
		t.Fatal("file wasn't indexed")
	}
	e := New(c)
	t.Cleanup(e.Close)
	return e, it
}

func TestDesktopRanges(t *testing.T) {
	e, item := library(t)
	for _, c := range []struct {
		method, rng string
		status      int
		data        []byte
	}{
		{"GET", "", 200, sample}, {"GET", "bytes=5-23", 206, sample[5:24]}, {"GET", "bytes=-7", 206, sample[len(sample)-7:]},
		{"GET", "bytes=20000-", 416, nil}, {"HEAD", "", 200, nil}, {"POST", "", 405, nil},
	} {
		req := httptest.NewRequest(c.method, "/audio/"+item.ID, nil)
		req.Header.Set("Range", c.rng)
		w := httptest.NewRecorder()
		e.Local(w, req)
		if w.Code != c.status || c.status != 416 && !bytes.Equal(w.Body.Bytes(), c.data) {
			t.Fatalf("%s %s got %d, %d bytes", c.method, c.rng, w.Code, w.Body.Len())
		}
		if c.status == 200 || c.status == 206 {
			if w.Header().Get("Content-Type") != "audio/mpeg" {
				t.Fatal(w.Header())
			}
		}
	}
	for _, id := range []string{"../other.mp3", "local_missing", "local_../test", "%2Fetc%2Fpasswd"} {
		w := httptest.NewRecorder()
		e.Local(w, httptest.NewRequest("GET", "/audio/"+id, nil))
		if w.Code != 404 {
			t.Fatalf("exposed %s", id)
		}
	}
}

func TestPeerAndToken(t *testing.T) {
	e, item := library(t)
	e.route = func(netip.Addr) (netip.Addr, error) { return netip.MustParseAddr("127.0.0.1"), nil }
	srv, err := e.listen("192.168.0.14")
	if err != nil {
		t.Fatal(err)
	}
	addr := srv.addr
	path, err := e.issue(srv, item.ID, ".mp3")
	if err != nil || strings.Contains(path, item.ID) {
		t.Fatal(path, err)
	}
	e.Allow("192.168.0.12")
	e.Allow("127.0.0.1")
	e.Allow("8.8.8.8")
	for _, c := range []struct {
		peer, path, host string
		code             int
	}{
		{"192.168.0.12", path, addr, 206}, {"192.168.0.13", path, addr, 404}, {"127.0.0.1", path, addr, 404}, {"8.8.8.8", path, addr, 404},
		{"192.168.0.12", path, "h.invalid", 404}, {"192.168.0.12", "/" + item.ID, addr, 404}, {"192.168.0.12", path + "?key=notused", addr, 404},
	} {
		req := httptest.NewRequest("GET", "http://"+c.host+c.path, nil)
		req.Header.Set("Range", "bytes=5-12")
		req.RemoteAddr = c.peer + ":1234"
		w := httptest.NewRecorder()
		e.serve(srv, w, req)
		if w.Code != c.code || w.Code == 206 && w.Body.String() != "56789012" {
			t.Fatalf("%s %s got %d", c.peer, c.path, w.Code)
		}
	}
	if _, err = e.Prepare("8.8.8.8", []model.Item{item}, false, false); err == nil {
		t.Fatal("allowed a non-LAN speaker")
	}
	if _, err = e.Prepare("192.168.0.12", []model.Item{{ID: "local_missing", URI: "file:/private"}}, false, false); err == nil {
		t.Fatal("accepted unknown catalogue ID")
	}
}

func TestRelayEndToEnd(t *testing.T) {
	// Keep the listener, requests and responses on loopback, including on
	// CI machines without a LAN interface. Production rejects this route.
	const ip = "192.168.1.20"
	loop := netip.MustParseAddr("127.0.0.1")
	e, item := library(t)
	e.route = func(dest netip.Addr) (netip.Addr, error) {
		if dest.String() != ip {
			t.Errorf("unexpected route: %s", dest)
		}
		return loop, nil
	}
	e.peers[loop] = true
	input := []model.Item{item}
	out, err := e.Prepare(ip, input, true, false)
	if err != nil {
		t.Fatal(err)
	}
	if input[0].URI != "" || !strings.HasPrefix(out[0].URI, "http://127.0.0.1:") {
		t.Fatalf("incorrect preparation %#v", out)
	}
	got := e.Restore(model.Item{URI: out[0].URI, Duration: 42})
	if got.ID != item.ID || got.Title != item.Title || got.Duration != 42 || got.URI != "" {
		t.Fatal(got)
	}
	client := &http.Client{Transport: &http.Transport{}, Timeout: 4 * time.Second}
	defer client.CloseIdleConnections()
	res, err := client.Get(out[0].URI)
	if err != nil {
		t.Fatal(err)
	}
	b, err := io.ReadAll(res.Body)
	res.Body.Close()
	if err != nil || res.StatusCode != 200 || !bytes.Equal(b, sample) {
		t.Fatalf("relay: %v %v, %d bytes", err, res.StatusCode, len(b))
	}
	// Concurrent preparation should reuse the random URL while groups change.
	var done sync.WaitGroup
	for range 12 {
		done.Go(func() {
			e.Allow(ip)
			v, err := e.Prepare(ip, input, false, false)
			if err != nil || v[0].URI != out[0].URI {
				t.Errorf("unstable URI: %v", err)
			}
		})
	}
	done.Wait()
	srv, err := e.listen(ip)
	if err != nil {
		t.Fatal(err)
	}
	e.Close()
	if _, err = e.issue(srv, item.ID, ".mp3"); err == nil {
		t.Fatal("issued a URL after close")
	}
}

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestEpisodeSeeking(t *testing.T) {
	e := New(nil)
	defer e.Close()
	episode := model.Item{ID: "episode_a", Kind: "episode", URI: "https://pod.example.org/play.mp3?private=1", Title: "At sea"}
	if _, err := e.Prepare("", []model.Item{episode}, false, false); err != nil {
		t.Fatal(err)
	}
	if v := e.Restore(model.Item{URI: episode.URI}); v != episode {
		t.Fatal(v)
	}
	invalid := episode
	invalid.URI = "http://192.168.1.100/secret"
	if _, err := e.Prepare("192.168.1.200", []model.Item{invalid}, false, true); err == nil {
		t.Fatal("accepted private upstream")
	}
	e.client.Transport = roundTrip(func(req *http.Request) (*http.Response, error) {
		if req.URL.String() != episode.URI || req.Header.Get("Cookie") != "" || req.Header.Get("Authorization") != "" || req.Header.Get("Accept-Encoding") != "identity" {
			t.Fatal("unexpected headers")
		}
		resp := &http.Response{Header: http.Header{"Set-Cookie": {"secret"}, "Content-Type": {"audio/mpeg"}}, StatusCode: 200, ContentLength: int64(len(sample)), Body: io.NopCloser(bytes.NewReader(sample))}
		if req.Method == "HEAD" {
			resp.StatusCode = 405
		}
		if req.Header.Get("Range") == "bytes=8-9" && req.Method == "GET" {
			resp.StatusCode = 206
			resp.Header.Set("Content-Range", "bytes 8-9/10240")
			resp.ContentLength = 2
			resp.Body = io.NopCloser(bytes.NewReader(sample[8:10]))
		}
		return resp, nil
	})
	for _, c := range []struct {
		method, rng string
		status      int
		data        []byte
	}{
		{"HEAD", "", 200, nil}, {"GET", "", 200, sample}, {"GET", "bytes=8-9", 206, sample[8:10]}, {"GET", "bytes=101-111", 206, sample[101:112]},
		{"GET", "bytes=-12", 206, sample[len(sample)-12:]}, {"GET", "bytes=10000-", 206, sample[10000:]},
		{"GET", "bytes=0-1,2-3", 416, nil}, {"GET", "bytes=999999-", 416, nil}, {"GET", "bytes=-0", 416, nil}, {"GET", "bytes=20-5", 416, nil},
	} {
		req := httptest.NewRequest(c.method, "/nonce.mp3", nil)
		req.Header.Set("Range", c.rng)
		req.Header.Set("Cookie", "should not leak")
		req.Header.Set("Authorization", "also sensitive")
		w := httptest.NewRecorder()
		e.podcast(w, req, episode.URI)
		if w.Code != c.status || !bytes.Equal(w.Body.Bytes(), c.data) || w.Header().Get("Set-Cookie") != "" {
			t.Fatalf("%s %s got %d, %d bytes", c.method, c.rng, w.Code, w.Body.Len())
		}
		if w.Code == 206 && w.Header().Get("Content-Length") != strconv.Itoa(len(c.data)) {
			t.Fatal(w.Header())
		}
	}
	u, _ := url.Parse(episode.URI)
	if audioExt(u.Path) != ".mp3" || audioExt("book.M4B") != ".m4a" {
		t.Fatal("audio extension")
	}
}
