package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"soyes/internal/audio"
	"soyes/internal/catalog"
	"soyes/internal/feeds"
	"soyes/internal/sonos"
)

func TestPrivateWindow(t *testing.T) {
	a := app{dir: t.TempDir(), host: "127.0.0.1:46890", token: "test-only"}
	a.library = catalog.New(a.dir)
	a.speakers = sonos.New()
	a.media = audio.New(a.library)
	defer a.media.Close()
	a.shows = feeds.New(a.dir)
	defer a.shows.Close()
	server := a.handler()
	url := "http://" + a.host
	request := func(method, path, body, origin, token string, cookie *http.Cookie, expected int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, url+path, strings.NewReader(body))
		req.Header.Set("Origin", origin)
		req.Header.Set("X-SoYes", token)
		if cookie != nil {
			req.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		server.ServeHTTP(w, req)
		if w.Code != expected {
			t.Fatalf("%s: wanted %d, got %d (%s)", path, expected, w.Code, w.Body.String())
		}
		return w
	}
	request("GET", "/", "", url, a.token, nil, 403)
	w := request("GET", "/?session="+a.token, "", url, "", nil, 302)
	c := w.Result().Cookies()[0]
	if !c.HttpOnly || c.SameSite != http.SameSiteStrictMode {
		t.Fatal("missing cookie controls")
	}
	request("GET", "/", "", url, "", c, 200)
	request("GET", "/audio/local_unknown", "", url, "", nil, 403)
	request("GET", "/movie/missing/audio", "", url, "", nil, 404)
	request("GET", "/movie/missing/video", "", "https://example.com", "", nil, 403)
	request("GET", "/movie/../timing.mp4", "", url, "", nil, 404)
	request("GET", "/timing.mp4", "", url, "", nil, 403)
	request("POST", "/api/film.youtube", "{}", url, a.token, nil, 403)
	request("POST", "/api/load", "{}", url, "", c, 403)
	request("POST", "/api/save", "{}", "https://example.org", a.token, c, 403)
	request("POST", "/api/save", "{", url, a.token, c, 400)
	json := `{"lists":[{"title":"My mix"}]}`
	request("POST", "/api/save", json, url, a.token, c, 200)
	w = request("POST", "/api/load", "{}", url, a.token, c, 200)
	if strings.TrimSpace(w.Body.String()) != json {
		t.Error("preference round trip failed")
	}
	request("POST", "/api/catalog.parseShare", `{"path":"//user:password@nas/Music"}`, url, a.token, c, 400)
	request("POST", "/api/catalog.parseShare", `{"path":"//NAS/Music"}`, url, a.token, c, 200)
	request("POST", "/api/catalog.status", "{}", url, a.token, c, 200)
	request("POST", "/api/waveform", `{"id":"unknown"}`, url, a.token, c, 400)
	request("POST", "/api/start", `{"items":[]}`, url, a.token, c, 400)
	request("POST", "/api/episodes", "{}", url, a.token, c, 200)
}

func TestProfileLock(t *testing.T) {
	dir := t.TempDir()
	release, err := acquire(dir)
	if err != nil {
		t.Fatal(err)
	}
	if second, err := acquire(dir); err == nil {
		second()
		t.Error("second process acquired a live profile")
	}
	release()
	release, err = acquire(dir)
	if err != nil {
		t.Fatal(err)
	}
	release()
}
