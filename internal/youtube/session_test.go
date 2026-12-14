package youtube

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

// A small test service with separate catalogue, player and media responses.
// The two ranges arrive concurrently, just as they do for a real video.
type playbackTest struct {
	mu                     sync.Mutex
	starts                 int
	guests, videos, probes []string
	fixed                  *string
	status                 string
	replies                map[string]int
	metadataHTTP           int
}

func (f *playbackTest) RoundTrip(r *http.Request) (*http.Response, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" {
		return nil, errors.New("unexpected credentials")
	}
	jsonResponse := func(v any) (*http.Response, error) {
		data, err := json.Marshal(v)
		return response(200, "application/json", "", data), err
	}
	if r.URL.Host == "www.youtube.com" {
		var body object
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			return nil, err
		}
		id := r.Header.Get("X-Goog-Visitor-Id")
		if id != str(field(field(body, "context"), "client"), "visitorData") {
			return nil, errors.New("header mismatch")
		}
		switch r.URL.Path {
		case "/youtubei/v1/search":
			return jsonResponse(object{"responseContext": object{"visitorData": "catalogue"}, "contents": object{}})
		case "/youtubei/v1/visitor_id":
			if id != "" {
				return nil, errors.New("old session sent to bootstrap")
			}
			f.starts++
			fresh := fmt.Sprintf("guest%d", f.starts)
			if f.fixed != nil {
				fresh = *f.fixed
			}
			return jsonResponse(object{"responseContext": object{"visitorData": fresh}})
		case "/youtubei/v1/player":
			f.guests = append(f.guests, id)
			clip := str(body, "videoId")
			f.videos = append(f.videos, clip)
			if f.metadataHTTP != 0 {
				return response(f.metadataHTTP, "", "", nil), nil
			}
			if f.status != "" {
				return jsonResponse(object{"playabilityStatus": object{"status": f.status}})
			}
			video := format{URL: base + id + "-video", Width: 1280, Height: 720, QualityLabel: "720p", ContentLength: "8000000", ApproxDurationMs: "80000", MimeType: "video/mp4; codecs=\"avc1.1\""}
			audio := format{URL: base + id + "-audio", AudioChannels: 2, ContentLength: "3200000", ApproxDurationMs: "80000", MimeType: "audio/mp4; codecs=\"mp4a.40.2\""}
			return jsonResponse(object{"playabilityStatus": object{"status": "OK"}, "videoDetails": object{"videoId": clip}, "streamingData": object{"adaptiveFormats": []format{video, audio}}})
		}
		return nil, errors.New("unexpected API call")
	}
	key := r.URL.RawQuery
	f.probes = append(f.probes, key)
	if code := f.replies[key]; code != 0 {
		return response(code, "", "", nil), nil
	}
	var from, to int
	if _, e := fmt.Sscanf(r.Header.Get("Range"), "bytes=%d-%d", &from, &to); e != nil || from < 0 || to < from || to-from >= window {
		return nil, errors.New("bad range")
	}
	kind, size := "video/mp4", 8000000
	if strings.HasSuffix(key, "-audio") {
		kind, size = "audio/mp4", 3200000
	}
	return response(206, kind, fmt.Sprintf("bytes %d-%d/%d", from, to, size), bytes.Repeat([]byte{1}, to-from+1)), nil
}

func TestFreshPlaybackAfterRefusedRange(t *testing.T) {
	for _, failed := range []string{"video", "audio"} {
		t.Run(failed, func(t *testing.T) {
			f := &playbackTest{replies: map[string]int{"guest1-" + failed: 403}}
			c := &Client{transport: f}
			ctx := context.Background()
			if _, err := c.Lookup(ctx, "test title"); err != nil {
				t.Fatal(err)
			}
			got, err := c.Lookup(ctx, "https://youtu.be/"+clipID+"?t=31")
			if err != nil {
				t.Fatal(err)
			}
			if got.Movie == nil || got.Movie.Start != 31 || got.Movie.Quality != "720p" || c.now.video.address != base+"guest2-video" || c.now.audio.address != base+"guest2-audio" {
				t.Fatal("incomplete replacement")
			}
			if len(f.probes) != 4 {
				t.Fatal(f.probes)
			}
			old := got.Movie.Key
			if _, err = c.Lookup(ctx, "youtu.be/abcdefghijk"); err != nil {
				t.Fatal(err)
			}
			c.Close(old)
			if c.now == nil || f.starts != 2 || !reflect.DeepEqual(f.guests, []string{"guest1", "guest2", "guest2"}) || !reflect.DeepEqual(f.videos, []string{clipID, clipID, "abcdefghijk"}) {
				t.Fatal(f.guests, f.videos)
			}
			c.Close(c.now.key)
		})
	}
}

func TestTwoRefusalsStopAndLeaveActiveSessionAlone(t *testing.T) {
	f := &playbackTest{}
	c := &Client{transport: f}
	ctx := context.Background()
	query := "youtu.be/" + clipID
	value, err := c.Lookup(ctx, query)
	if err != nil {
		t.Fatal(err)
	}
	f.replies = map[string]int{"guest1-video": 403, "guest2-audio": 403}
	_, err = c.Lookup(ctx, query)
	if !errors.Is(err, streamUnavailable) || c.verified != nil || c.now.key != value.Movie.Key || len(f.guests) != 3 || f.starts != 2 {
		t.Fatal(err, f.guests)
	}
	if _, err = c.Lookup(ctx, query); err != nil || f.guests[3] != "guest3" {
		t.Fatal(err, f.guests)
	}
	c.Close(c.now.key)
}

func TestNoRenewalForRestrictedPlayerOrRateLimit(t *testing.T) {
	for _, test := range []struct {
		name    string
		code    int
		replies map[string]int
		want    error
	}{
		{"player status", 403, nil, restricted},
		{"limited", 429, nil, rateLimited},
		{"different track rate limit", 0, map[string]int{"guest1-video": 403, "guest1-audio": 429}, rateLimited},
		{"invalid response", 0, map[string]int{"guest1-video": 500}, unsupported},
	} {
		t.Run(test.name, func(t *testing.T) {
			f := &playbackTest{metadataHTTP: test.code, replies: test.replies}
			c := &Client{transport: f}
			_, err := c.Lookup(context.Background(), "youtu.be/"+clipID)
			if !errors.Is(err, test.want) || len(f.guests) != 1 || f.starts != 1 || c.now != nil || c.verified != nil {
				t.Fatal(err, f.starts)
			}
		})
	}
}

func TestGuestPaddingForPlayer(t *testing.T) {
	for encoded, want := range map[string]string{
		"a+b%3D": "a+b=", "a+b%3d": "a+b=", "a+b=": "a+b=",
		"ab%3D%3d": "ab==", "ab==": "ab==", "abcd": "abcd",
	} {
		f := &playbackTest{fixed: &encoded}
		c := &Client{transport: f}
		for _, id := range []string{clipID, "abcdefghijk"} {
			if _, err := c.Lookup(context.Background(), "youtu.be/"+id); err != nil {
				t.Fatal(err)
			}
		}
		if f.starts != 1 || !reflect.DeepEqual(f.guests, []string{want, want}) {
			t.Fatalf("for %q got %q", encoded, f.guests)
		}
	}
}

func TestUnusableGuestCannotTriggerRepeatLookups(t *testing.T) {
	for _, value := range []string{"", "bad id", "line\nbreak", strings.Repeat("x", 4097), "same"} {
		f := &playbackTest{fixed: &value, replies: map[string]int{"same-video": 403}}
		c := &Client{transport: f}
		_, err := c.Lookup(context.Background(), "youtu.be/"+clipID)
		if err == nil || c.verified != nil || c.now != nil {
			t.Fatal("unexpected success")
		}
		if value == "same" {
			if f.starts != 2 || len(f.guests) != 1 {
				t.Fatal(f.starts, f.guests)
			}
		} else if f.starts != 1 || len(f.guests) != 0 {
			t.Fatal(f.starts, f.guests)
		}
	}
}

func TestExpiredSessionAndLateRefusal(t *testing.T) {
	f := &playbackTest{}
	c := &Client{transport: f}
	query := "youtu.be/" + clipID
	again := func() *session {
		t.Helper()
		if _, err := c.Lookup(context.Background(), query); err != nil {
			t.Fatal(err)
		}
		return c.now
	}
	first := again()
	f.replies = map[string]int{"guest1-audio": 403}
	w := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/movie/"+first.key+"/audio", nil)
	req.Header.Set("Range", "bytes=40-80")
	c.ServeHTTP(w, req)
	if !first.guest.refused.Load() {
		t.Fatal("late refusal was forgotten")
	}
	second := again()
	first.guest.refused.Store(true)
	if again().guest != second.guest {
		t.Fatal("old movie cleared the new session")
	}
	c.verified.until = time.Now().Add(-time.Hour)
	if again().guest == second.guest || f.starts != 3 {
		t.Fatal("expired guest reused")
	}
	c.Close(c.now.key)
}
func TestAbandonedLookupDoesNotStartNetworkWork(t *testing.T) {
	for _, busy := range []bool{true, false} {
		f := &playbackTest{}
		c := &Client{transport: f, opening: make(chan struct{}, 1)}
		if busy {
			c.opening <- struct{}{}
		}
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if _, err := c.Lookup(ctx, "youtu.be/"+clipID); err == nil || f.starts != 0 {
			t.Fatal(err, f.starts)
		}
	}
}
