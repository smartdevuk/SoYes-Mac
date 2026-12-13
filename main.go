package main

import (
	"bytes"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"soyes/internal/audio"
	"soyes/internal/catalog"
	"soyes/internal/feeds"
	"soyes/internal/model"
	"soyes/internal/sonos"
	"soyes/internal/youtube"
)

//go:embed web/*
var web embed.FS

type app struct {
	videos           youtube.Client
	tabs             tabLinks
	sharing          sharing
	viewing          viewing
	dir, host, token string
	mu               sync.Mutex
	speakers         *sonos.Controller
	library          *catalog.Catalog
	shows            *feeds.Feeds
	media            *audio.Engine
}

func (a *app) prefs(op string, b json.RawMessage) (any, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	path := filepath.Join(a.dir, "preferences.json")
	if op == "load" {
		data, e := os.ReadFile(path)
		if errors.Is(e, os.ErrNotExist) {
			return map[string]any{}, nil
		}
		if e != nil {
			return nil, e
		}
		if !json.Valid(data) {
			return nil, errors.New("Could not read preferences. Check preferences.json before continuing.")
		}
		return json.RawMessage(data), nil
	}
	t, e := os.CreateTemp(a.dir, "settings-*")
	if e != nil {
		return nil, e
	}
	defer os.Remove(t.Name())
	if _, e = t.Write(b); e == nil {
		e = t.Sync()
	}
	if err := t.Close(); e == nil {
		e = err
	}
	if e != nil {
		return nil, e
	}
	return struct{}{}, os.Rename(t.Name(), path)
}

func (a *app) invoke(action string, b json.RawMessage) (any, error) {
	switch action {
	case "updates.check", "updates.view":
		return updateAction(action, b)
	case "film.tab", "film.tabStop", "film.tabStatus":
		return a.watch(action, b)
	}
	if strings.HasPrefix(action, "film.") {
		return a.movie(action, b)
	}
	if strings.HasPrefix(action, "party.") {
		return a.party(action, b)
	}
	if strings.HasPrefix(action, "catalog.") {
		return a.library.Call(action, b)
	}
	switch action {
	case "waveform":
		var item model.Item
		if err := json.Unmarshal(b, &item); err != nil {
			return nil, err
		}
		return a.media.Waveform(item.ID)
	case "load", "save":
		return a.prefs(action, b)
	case "podcasts", "podSearch", "subscribe", "unsubscribe", "refreshPods", "episodes", "episodeInfo", "importOPML", "exportOPML", "stations":
		return a.shows.Call(action, b)
	case "append", "start":
		var q struct {
			ID      string       `json:"id"`
			Items   []model.Item `json:"items"`
			Seconds int          `json:"seconds"`
			Next    bool         `json:"next"`
			Direct  bool         `json:"direct"`
			Relay   bool         `json:"relay"`
		}
		if err := json.Unmarshal(b, &q); err != nil {
			return nil, err
		}
		if len(q.Items) < 1 || len(q.Items) > 1000 {
			return nil, errors.New("Select 1 to 1,000 items per queue operation")
		}
		ip, e := a.speakers.IP(q.ID)
		if e != nil {
			return nil, e
		}
		q.Items, e = a.media.Prepare(ip, q.Items, q.Direct, q.Relay)
		if e != nil {
			return nil, e
		}
		b, e = json.Marshal(q)
		if e != nil {
			return nil, e
		}
	}
	data, err := a.speakers.Call(action, b)
	if err != nil {
		return nil, err
	}
	switch action {
	case "discover", "rooms", "join", "leave", "move":
		var rooms []struct {
			IP string `json:"ip"`
		}
		raw, _ := json.Marshal(data)
		if json.Unmarshal(raw, &rooms) == nil {
			for _, r := range rooms {
				a.media.Allow(r.IP)
			}
		}
	case "status", "queue", "browse":
		raw, _ := json.Marshal(data)
		var res map[string]json.RawMessage
		if json.Unmarshal(raw, &res) == nil {
			var one model.Item
			if json.Unmarshal(res["item"], &one) == nil && one.URI != "" {
				res["item"], _ = json.Marshal(a.media.Restore(one))
			}
			var items []model.Item
			if json.Unmarshal(res["items"], &items) == nil {
				for i := range items {
					if !items[i].Container && items[i].URI != "" {
						items[i] = a.media.Restore(items[i])
					}
				}
				res["items"], _ = json.Marshal(items)
			}
			return res, nil
		}
	}
	return data, nil
}

func (a *app) api(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != "POST" || r.Header.Get("Origin") != "http://"+a.host || subtle.ConstantTimeCompare([]byte(r.Header.Get("X-SoYes")), []byte(a.token)) != 1 {
		http.Error(w, "Forbidden", 403)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 32<<20)
	b, e := io.ReadAll(r.Body)
	if e != nil || !json.Valid(b) || !bytes.HasPrefix(bytes.TrimSpace(b), []byte("{")) {
		http.Error(w, "Invalid payload", 400)
		return
	}
	var v any
	action := strings.TrimPrefix(r.URL.Path, "/api/")
	switch action {
	case "film.youtube", "film.releaseVideo":
		var q struct{ Query, Key string }
		if len(b) > 8192 || json.Unmarshal(b, &q) != nil {
			e = errors.New("Invalid video selection.")
		} else if action == "film.releaseVideo" {
			a.videos.Close(q.Key)
		} else {
			v, e = a.videos.Lookup(r.Context(), q.Query)
		}
	default:
		v, e = a.invoke(action, b)
	}
	enc := json.NewEncoder(w)
	if e != nil {
		w.WriteHeader(400)
		if action == "film.youtube" && youtube.CanRetry(e) {
			_ = enc.Encode(map[string]any{"error": e.Error(), "retry": true})
			return
		}
		_ = enc.Encode(map[string]string{"error": e.Error()})
		return
	}
	_ = enc.Encode(v)
}

func (a *app) handler() http.Handler {
	// Keep embedded asset types independent of local MIME settings.
	for ext, typ := range map[string]string{".js": "text/javascript", ".css": "text/css", ".webp": "image/webp", ".woff2": "font/woff2", ".svg": "image/svg+xml", ".html": "text/html"} {
		_ = mime.AddExtensionType(ext, typ)
	}
	root, _ := fs.Sub(web, "web")
	mux := http.NewServeMux()
	mux.HandleFunc("/api/", a.api)
	mux.HandleFunc("/audio/", a.media.Local)
	mux.HandleFunc("/cover/", a.library.Cover)
	mux.Handle("/", http.FileServer(http.FS(root)))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; connect-src 'self'; img-src 'self' http: https: data:; media-src 'self' blob: http: https:; frame-ancestors 'none'; object-src 'none'; base-uri 'none'; form-action 'none'")
		if r.Host != a.host || r.Header.Get("Sec-Fetch-Site") == "cross-site" {
			http.Error(w, "Forbidden", 403)
			return
		}
		if r.URL.Path == "/" && r.URL.Query().Get("session") == a.token {
			http.SetCookie(w, &http.Cookie{Name: "soyes" + strings.Split(a.host, ":")[1], Value: a.token, HttpOnly: true, SameSite: http.SameSiteStrictMode, Path: "/"})
			path := "/"
			http.Redirect(w, r, path+"#"+a.token, http.StatusFound)
			return
		}
		// WebKit's native media process can omit all window cookies. Only the
		// two read-only tracks use their own expiring, 192-bit session key.
		// Dispatch directly, never through the mux that serves other assets.
		if strings.HasPrefix(r.URL.Path, "/movie/") {
			if origin := r.Header.Get("Origin"); origin != "" && origin != "http://"+a.host {
				http.Error(w, "Forbidden", 403)
				return
			}
			a.videos.ServeHTTP(w, r)
			return
		}
		c, err := r.Cookie("soyes" + strings.Split(a.host, ":")[1])
		if err != nil || subtle.ConstantTimeCompare([]byte(c.Value), []byte(a.token)) != 1 {
			http.Error(w, "Open SoYes from the desktop.", 403)
			return
		}
		mux.ServeHTTP(w, r)
	})
}
func run() error {
	base, e := os.UserConfigDir()
	if e != nil {
		return e
	}
	home := flag.String("data", filepath.Join(base, "SoYes"), "local settings and catalogue directory")
	dev := flag.Bool("serve", false, "start a loopback test server and print its private launch link")
	desktop := flag.Bool("desktop", false, "serve until the Mac window closes its pipe")
	flag.Parse()
	if !*desktop && !*dev {
		return errors.New("Open SoYes from the Applications folder")
	}
	dir := *home
	if e = os.MkdirAll(dir, 0700); e != nil {
		return e
	}
	lock, e := acquire(dir)
	if e != nil {
		return e
	}
	defer lock()
	l, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		return e
	}
	defer l.Close()
	secret := make([]byte, 32)
	if _, e = rand.Read(secret); e != nil {
		return e
	}
	a := app{dir: dir, host: l.Addr().String(), token: hex.EncodeToString(secret), library: catalog.New(dir), shows: feeds.New(dir), speakers: sonos.New()}
	defer a.shows.Close()
	a.media = audio.New(a.library)
	defer a.media.Close()
	defer a.sharing.close()
	defer a.viewing.close()
	defer a.tabs.stop()
	srv := http.Server{Handler: a.handler(), ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 60 * time.Second}
	link := "http://" + a.host + "/?session=" + a.token
	if *desktop {
		go func() { _, _ = io.Copy(io.Discard, os.Stdin); _ = srv.Close() }()
	}
	fmt.Println(link)
	if e := srv.Serve(l); !errors.Is(e, http.ErrServerClosed) {
		return e
	}
	return nil
}
func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
