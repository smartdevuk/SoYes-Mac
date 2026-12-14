package youtube

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const clipID = "aqz-KE-bpKQ"
const base = "https://test.example.googlevideo.com/videoplayback?"

func TestInput(t *testing.T) {
	for text, start := range map[string]int{
		" https://youtu.be/" + clipID + "?si=tracker&t=72":               72,
		"m.youtube.com/shorts/" + clipID + "?t=1h02m3s":                  3723,
		"youtube.com/watch?v=" + clipID + "#t=3m":                        180,
		"https://www.youtube.com/live/" + clipID:                         0,
		"music.youtube.com/watch?list=none&v=" + clipID:                  0,
		"https://www.youtube-nocookie.com/embed/" + clipID + "?start=61": 61,
	} {
		query, id, got, err := parse(text)
		if err != nil || id != clipID || got != start || query != "" {
			t.Error(text, got, err)
		}
	}
	for _, text := range []string{" ", strings.Repeat("a", 301), "//youtu.be/" + clipID, "file:///movie",
		"https://example.net/?v=" + clipID, "https://youtube.com@localhost/watch?v=" + clipID,
		"https://one@youtube.com/watch?v=" + clipID, "https://youtube.com:443/watch?v=" + clipID,
		"https://m.youtube.com.example/watch?v=" + clipID, "youtu.be/no", "youtu.be/" + clipID + "/b", "a\nb", "javascript:alert(1)"} {
		if _, _, _, e := parse(text); e == nil {
			t.Errorf("accepted %q", text)
		}
	}
	if q, id, _, e := parse("  drums & bass 🥁 "); q != "drums & bass 🥁" || id != "" || e != nil {
		t.Error(q, id, e)
	}
}
func TestSearchOrder(t *testing.T) {
	row := func(id, title string) object {
		return object{"videoRenderer": object{"videoId": id, "ownerText": object{"simpleText": "A"}, "title": object{"runs": []any{object{"text": title}}}, "lengthText": object{"simpleText": "0:30"}}}
	}
	first := row(clipID, "First")
	data := object{"contents": object{"twoColumnSearchResultsRenderer": object{"primaryContents": object{"sectionListRenderer": object{"contents": []any{
		object{"itemSectionRenderer": object{"contents": []any{first, first, row("../invalid", "bad"), object{"promoted": row("anad1234567", "Ad")}, row("abcdefghijk", "Next")}}},
	}}}}}}
	out := hits(data)
	if len(out) != 2 || out[0] != (Hit{clipID, "First", "A", "0:30"}) || out[1].Title != "Next" {
		t.Fatal(out)
	}
}
func TestTracks(t *testing.T) {
	v := format{URL: base + "v", Width: 1280, Height: 720, QualityLabel: "720p", ContentLength: "10000", ApproxDurationMs: "30000", MimeType: "video/mp4; codecs=\"avc1.4D\""}
	a := format{URL: base + "a", AudioChannels: 2, ContentLength: "10000", ApproxDurationMs: "30000", MimeType: "audio/mp4; codecs=\"mp4a.40.2\""}
	a.AudioTrack.ID = "en"
	a.AudioTrack.AudioIsDefault = true
	dub := a
	dub.AudioTrack.AudioIsDefault = false
	dub.Bitrate = 400000
	dub.URL = base + "dub"
	low := v
	low.Height = 360
	low.URL = base + "low"
	huge := v
	huge.Width = 3840
	huge.Height = 2160
	huge.URL = base + "4k"
	var p player
	p.StreamingData.AdaptiveFormats = []format{low, huge, dub, a, v}
	x, y, e := p.selectTracks()
	if x.address != v.URL || y.address != a.URL || e != nil {
		t.Fatal(x, y, e)
	}
	for _, addr := range []string{"http://a.googlevideo.com/videoplayback", "https://a.googlevideo.com:443/videoplayback",
		"https://a.googlevideo.com.evil/videoplayback", "https://googlevideo.com/videoplayback", "https://x@a.googlevideo.com/videoplayback",
		"file:///etc/passwd", "https://a.googlevideo.com/other", "https://127.0.0.1/videoplayback", base + "s#x"} {
		u, _ := url.Parse(addr)
		if trusted(u) {
			t.Error(addr)
		}
	}
	for _, bad := range []func(*format){func(v *format) { v.URL = "" }, func(v *format) { v.DRMFeatures = []json.RawMessage{[]byte("1")} }, func(v *format) { v.ApproxDurationMs = "22005" }, func(v *format) { v.ContentLength = "-1" }} {
		z := v
		bad(&z)
		p.StreamingData.AdaptiveFormats = []format{z, a}
		if _, _, e = p.selectTracks(); e == nil {
			t.Error("accepted unusable track")
		}
	}
}

type rt func(*http.Request) (*http.Response, error)

func (f rt) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func response(code int, kind, span string, b []byte) *http.Response {
	return &http.Response{StatusCode: code, Header: http.Header{"Content-Type": {kind}, "Content-Range": {span}}, Body: io.NopCloser(bytes.NewReader(b)), ContentLength: int64(len(b))}
}
func TestSession(t *testing.T) {
	const size = window + 1234
	var bytesRead atomic.Int64
	var bad atomic.Bool
	c := Client{transport: rt(func(r *http.Request) (*http.Response, error) {
		if r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" {
			bad.Store(true)
		}
		if r.URL.Host == "www.youtube.com" {
			if strings.HasSuffix(r.URL.Path, "visitor_id") {
				return response(200, "application/json", "", []byte(`{"responseContext":{"visitorData":"session"}}`)), nil
			}
			if !strings.HasSuffix(r.URL.Path, "player") || r.Header.Get("X-Goog-Visitor-Id") != "session" {
				bad.Store(true)
			}
			s := fmt.Sprintf(`{"videoDetails":{"videoId":"%s","title":"Demo","author":"Example"},"playabilityStatus":{"status":"OK"},"streamingData":{"formats":[{"url":"%ssigned","approxDurationMs":"70000","contentLength":"%d","mimeType":"video/mp4; codecs=\"avc1.1, mp4a.40.2\"","qualityLabel":"360p"}]}}`, clipID, base, size)
			return response(200, "application/json", "", []byte(s)), nil
		}
		var first, last int
		if _, err := fmt.Sscanf(r.Header.Get("Range"), "bytes=%d-%d", &first, &last); err != nil || last-first >= window || first < 0 || last >= size {
			bad.Store(true)
			return nil, errors.New("invalid request")
		}
		b := bytes.Repeat([]byte{byte(first % 256)}, last-first+1)
		bytesRead.Add(int64(len(b)))
		return response(206, "video/mp4", fmt.Sprintf("bytes %d-%d/%d", first, last, size), b), nil
	})}
	value, err := c.Lookup(context.Background(), "youtu.be/"+clipID+"?t=5")
	if err != nil {
		t.Fatal(err)
	}
	key := value.Movie.Key
	b, _ := json.Marshal(value)
	if key == "" || bytes.Contains(b, []byte("signed")) || bytes.Contains(b, []byte("googlevideo")) {
		t.Fatal("remote URL disclosed")
	}
	get := func(method, which, span string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "/movie/"+which, nil)
		if span != "" {
			r.Header.Set("Range", span)
		}
		w := httptest.NewRecorder()
		c.ServeHTTP(w, r)
		return w
	}
	if w := get("HEAD", key+"/video", ""); w.Code != 200 || w.Body.Len() != 0 || bytesRead.Load() != 1024 {
		t.Fatal("HEAD or probe exceeded bounds")
	}
	if get("GET", "wrong/video", "").Code != 404 || get("GET", key+"/other", "").Code != 404 {
		t.Fatal("invalid session")
	}
	if get("GET", key+"/video", "bytes=0-12,90-110").Code != 416 {
		t.Fatal("multi range")
	}
	if w := get("GET", key+"/audio", "bytes=-300"); w.Code != 206 || w.Body.Len() != 300 {
		t.Fatal(w.Code, w.Body.Len())
	}
	c.Close("stale")
	if w := get("GET", key+"/video", "bytes=0-"); w.Code != 206 || w.Body.Len() != size || bad.Load() {
		t.Fatal(w.Code, w.Body.Len())
	}
	c.Close(key)
	if get("GET", key+"/audio", "").Code != 404 {
		t.Fatal("closed session")
	}
}
func TestRefusedPlayback(t *testing.T) {
	for _, status := range []string{"LOGIN_REQUIRED", "UNPLAYABLE", "ERROR"} {
		c := Client{verified: &guest{id: "session", until: time.Now().Add(time.Hour)}, transport: rt(func(r *http.Request) (*http.Response, error) {
			return response(200, "application/json", "", []byte(`{"playabilityStatus":{"status":"`+status+`"}}`)), nil
		})}
		v, e := c.Lookup(context.Background(), "youtu.be/"+clipID)
		if v.Movie != nil || c.now != nil || e == nil || (status == "LOGIN_REQUIRED" && !errors.Is(e, restricted)) {
			t.Error(status)
		}
	}
}

func TestRetryAdvice(t *testing.T) {
	for _, problem := range []error{restricted, unsupported, rateLimited, invalid, nil} {
		if CanRetry(problem) {
			t.Error("unexpected retry prompt", problem)
		}
	}
	for _, problem := range []error{unavailable, streamUnavailable} {
		if !CanRetry(problem) {
			t.Error("no retry action", problem)
		}
	}
}
