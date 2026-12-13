package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"soyes/internal/film"
)

func TestWatchLinks(t *testing.T) {
	const watch = "https://www.youtube.com/watch?v=ABCDEFGHI-j"
	for text, want := range map[string]string{
		"  ":                                     "https://www.youtube.com/",
		"drums & bass":                           "https://www.youtube.com/results?search_query=drums+%26+bass",
		"https://youtu.be/ABCDEFGHI-j?si=ignore": watch,
		"youtube.com/watch?v=ABCDEFGHI-j#test":   watch,
		"https://m.youtube.com/shorts/ABCDEFGHI-j": watch,
		"https://www.youtube.com/live/ABCDEFGHI-j": watch,
	} {
		got, err := youtubeURL(text)
		if err != nil || want != got {
			t.Fatalf("%q got %q err %v", text, got, err)
		}
	}
	for _, text := range []string{"https://example.com/watch?v=ABCDEFGHI-j", "https://user@youtube.com/watch?v=ABCDEFGHI-j", "https://youtube.com:9999/watch?v=ABCDEFGHI-j", "file:///tmp/a", "//youtu.be/ABCDEFGHI-j", "https://youtu.be/a", "https://www.youtube.com/watch?v=invalid", "line\nbreak"} {
		if _, err := youtubeURL(text); err == nil {
			t.Errorf("accepted %q", text)
		}
	}
}

type tabStub struct {
	starts, stops int
	audio         []byte
	invalid       bool
}

func (s *tabStub) call(action string, b json.RawMessage) (any, error) {
	switch action {
	case "film.open":
		if string(b) != `{"id":"only-this-room"}` {
			s.invalid = true
		}
		s.starts++
		return film.State{ID: "private-relay"}, nil
	case "film.push", "film.close":
		var q struct {
			ID    string
			Audio []byte
		}
		if json.Unmarshal(b, &q) != nil || q.ID != "private-relay" {
			s.invalid = true
		}
		if action == "film.push" {
			s.audio = append(s.audio, q.Audio...)
		} else {
			s.stops++
		}
		return film.State{ID: "private-relay", Ready: true}, nil
	default:
		s.invalid = true
		return nil, nil
	}
}
func fakeWatch(t *testing.T) (*watchTab, *tabStub, string) {
	t.Helper()
	stub := &tabStub{}
	tab := &watchTab{room: "Study", delay: 750, request: stub.call, selected: json.RawMessage(`{"id":"only-this-room"}`)}
	invite, err := tab.serve()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(tab.stop)
	return tab, stub, invite
}
func TestWatchScope(t *testing.T) {
	tab, stub, invite := fakeWatch(t)
	u, _ := url.Parse(invite)
	base := "http://" + u.Host
	if u.Hostname() != "127.0.0.1" || u.RawQuery != "" || len(u.Fragment) != 64 {
		t.Fatal("unexpected launch origin")
	}
	post := func(action, origin, token, body string, code int) string {
		t.Helper()
		req, err := http.NewRequest("POST", base+action, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", origin)
		req.Header.Set("X-SoYes-Watch", token)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		data, _ := io.ReadAll(res.Body)
		if res.StatusCode != code || bytes.Contains(data, []byte("private-relay")) {
			t.Fatalf("%s: unexpected response %v", action, res.StatusCode)
		}
		return string(data)
	}
	post("/claim", "https://www.youtube.com", u.Fragment, "{}", 403)
	post("/open", base, u.Fragment, "{}", 403)
	var v struct {
		Key, Room string
		Delay     int
	}
	if json.Unmarshal([]byte(post("/claim", base, u.Fragment, "{}", 200)), &v) != nil || v.Room != "Study" || v.Delay != 750 || v.Key == u.Fragment || len(v.Key) != 64 {
		t.Fatal("claim failed")
	}
	post("/claim", base, u.Fragment, "{}", 403)
	post("/api/load", base, v.Key, "{}", 404)
	post("/open", base, u.Fragment, "{}", 403)
	post("/push", base, v.Key, `{"audio":"AQID"}`, 409)
	post("/open", base, v.Key, `{"id":"unrelated"}`, 200)
	post("/open", base, v.Key, "{}", 409)
	post("/push", base, v.Key, `{"audio":"AQID","id":"other"}`, 200)
	post("/push", base, v.Key, `{"audio":"broken"}`, 400)
	if !tab.status().Live {
		t.Fatal("missing active status")
	}
	post("/stop", base, v.Key, "{}", 200)
	post("/stop", base, v.Key, "{}", 200)
	if tab.status().Live || stub.starts != 1 || stub.stops != 1 || stub.invalid || !bytes.Equal(stub.audio, []byte{1, 2, 3}) {
		t.Fatal("wrong relay scope")
	}
	tab.Lock()
	tab.last = time.Now().Add(-6 * time.Minute)
	tab.Unlock()
	post("/open", base, v.Key, "{}", 403)
}

func TestWatchBrowser(t *testing.T) {
	python := os.Getenv("SOYES_WATCH_BROWSER")
	if python == "" {
		t.Skip("Set SOYES_WATCH_BROWSER to run browser and audio checks")
	}
	tab, stub, link := fakeWatch(t)
	cmd := exec.Command(python, "tests/watch_browser.py")
	cmd.Stdin = strings.NewReader(link + "\n")
	cmd.Stderr = os.Stderr
	cmd.Stdout = os.Stdout
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	tab.stop()
	if stub.invalid || stub.starts != 1 || stub.stops != 1 || len(stub.audio) < 35000 {
		t.Fatalf("audio session %d opens, %d closes, %d bytes", stub.starts, stub.stops, len(stub.audio))
	}
	cmd = exec.Command("ffmpeg", "-v", "error", "-f", "mp3", "-i", "pipe:0", "-ar", "8000", "-ac", "1", "-f", "s16le", "pipe:1")
	cmd.Stdin = bytes.NewReader(stub.audio)
	data, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	positive, first, last := 0, -1, -1
	var prev int16
	for i := 0; i+1 < len(data); i += 2 {
		now := int16(uint16(data[i]) | uint16(data[i+1])<<8)
		if prev < 100 && now >= 100 {
			if first < 0 {
				first = i
			}
			last = i
			positive++
		}
		prev = now
	}
	// The real browser starts silently while Chrome confirms that audio
	// plays on the captured stream alone. Measure the sustained tone.
	seconds := float64(last-first) / 16000
	if seconds < 5 {
		t.Fatalf("received only %.2f s of tone in %.2f s of audio", seconds, float64(len(data))/16000)
	}
	hz := float64(positive-1) / seconds
	if hz < 418 || hz > 462 {
		t.Fatalf("unexpected decoded test frequency %.0f Hz", hz)
	}
	// A real double note should be audible in the one relayed stream.
	// Count upward crossings in overlapping 50 ms windows at 8 kHz.
	cue := -1
	matched := false
	for begin := 0; begin+800 <= len(data); begin += 200 {
		crossings := 0
		var last int16
		for i := begin; i < begin+800; i += 2 {
			sample := int16(uint16(data[i]) | uint16(data[i+1])<<8)
			if last < 300 && sample >= 300 {
				crossings++
			}
			last = sample
		}
		if crossings >= 35 && crossings <= 39 {
			cue = begin
		}
		if cue >= 0 && begin-cue <= 3000 && crossings >= 47 && crossings <= 52 {
			matched = true
			break
		}
	}
	if !matched {
		t.Fatal("check timing did not relay the two-note cue")
	}
	t.Logf("PASS %.2f seconds of audio, %.1f Hz, one start and stop", seconds, hz)
}
