// Package audio prepares stable catalogue entries for either desktop playback
// or playback by a Sonos room. The LAN server never exposes the UI or API.
package audio

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"soyes/internal/catalog"
	"soyes/internal/feeds"
	"soyes/internal/model"
)

type Engine struct {
	waves    waveCache
	cat      *catalog.Catalog
	route    func(netip.Addr) (netip.Addr, error)
	client   *http.Client
	slots    chan struct{}
	mu       sync.RWMutex
	closed   bool
	servers  map[netip.Addr]*endpoint
	peers    map[netip.Addr]bool
	links    map[string]string // indexed track ID or episode URI -> random request path
	assets   map[string]string // inverse, never a caller-supplied filesystem path
	episodes map[string]model.Item
}

type endpoint struct {
	host     netip.Addr
	addr     string // advertised HTTP authority, including the port
	listener net.Listener
	server   *http.Server
}

func (srv *endpoint) close() {
	_ = srv.server.Close()
	// A just-created server may still be waiting for its Serve goroutine
	// to run. Release its port synchronously even in that case.
	_ = srv.listener.Close()
}

// New does not open any ports. Direct shares, stations, direct podcasts and
// local playback can all work without allowing inbound media connections.
func New(c *catalog.Catalog) *Engine {
	return &Engine{waves: waveCache{slots: make(chan struct{}, 2)}, cat: c, route: routeTo, client: feeds.PublicClient(0), slots: make(chan struct{}, 24),
		servers: make(map[netip.Addr]*endpoint), peers: make(map[netip.Addr]bool),
		links: make(map[string]string), assets: make(map[string]string), episodes: make(map[string]model.Item)}
}

// Allow a discovered speaker to take over playback after a group change.
// Requests must also contain the unguessable URL of an issued item.
func (e *Engine) Allow(ip string) {
	addr, err := netip.ParseAddr(ip)
	if err == nil && addr.Is4() && addr.IsPrivate() {
		e.mu.Lock()
		if !e.closed {
			e.peers[addr] = true
		}
		e.mu.Unlock()
	}
}

func (e *Engine) Close() {
	e.mu.Lock()
	if e.closed {
		e.mu.Unlock()
		return
	}
	e.closed = true
	servers := e.servers
	e.servers = nil
	e.peers = nil
	e.assets = nil
	e.links = nil
	e.episodes = nil
	e.mu.Unlock()
	for _, srv := range servers {
		srv.close()
	}
	e.client.CloseIdleConnections()
}

// Select the interface using the route to this speaker, including on Macs with
// multiple adapters. DialUDP establishes a local route without sending data.
func routeTo(dest netip.Addr) (netip.Addr, error) {
	conn, err := net.DialUDP("udp4", nil, net.UDPAddrFromAddrPort(netip.AddrPortFrom(dest, 1400)))
	if err != nil {
		return netip.Addr{}, errors.New("no route to the speaker on this network")
	}
	addr := conn.LocalAddr().(*net.UDPAddr).AddrPort().Addr().Unmap()
	conn.Close()
	if !addr.IsPrivate() {
		return netip.Addr{}, errors.New("connect this computer to the same private network as the speaker")
	}
	return addr, nil
}

func (e *Engine) listen(ip string) (*endpoint, error) {
	dest, err := netip.ParseAddr(ip)
	if err != nil || !dest.Is4() || !dest.IsPrivate() {
		return nil, errors.New("a private Sonos IPv4 address is required for the audio relay")
	}
	local, err := e.route(dest)
	if err != nil {
		return nil, err
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.closed {
		return nil, errClosed
	}
	host, port := local, uint16(0)
	e.peers[dest] = true
	if srv := e.servers[host]; srv != nil {
		return srv, nil
	}
	l, err := net.ListenTCP("tcp4", net.TCPAddrFromAddrPort(netip.AddrPortFrom(local, port)))
	if err != nil {
		return nil, errors.New("could not open a local audio relay on the speaker network")
	}
	authority := netip.AddrPortFrom(host, l.Addr().(*net.TCPAddr).AddrPort().Port())
	srv := &endpoint{host: host, addr: authority.String(), listener: l}
	srv.server = &http.Server{
		Handler:                      http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { e.serve(srv, w, r) }),
		DisableGeneralOptionsHandler: true,
		ReadHeaderTimeout:            6 * time.Second, ReadTimeout: 10 * time.Second, IdleTimeout: 60 * time.Second,
		MaxHeaderBytes: 16 << 10,
	}
	e.servers[host] = srv
	go func() {
		_ = srv.server.Serve(l)
		e.mu.Lock()
		if e.servers[host] == srv {
			delete(e.servers, host)
		}
		e.mu.Unlock()
	}()
	return srv, nil
}

var errClosed = errors.New("audio relay stopped")

// Prepare never mutates the caller's copy, so history and local playlists can
// store permanent IDs instead of ephemeral playback URLs. Direct playback
// needs an SMB mapping. The relay handles unmapped local folders.
func (e *Engine) Prepare(ip string, items []model.Item, direct bool, relayEpisode bool) ([]model.Item, error) {
	out := append([]model.Item(nil), items...)
	var srv *endpoint
	for n, v := range out {
		var ext, key string
		switch {
		case strings.HasPrefix(v.ID, "local_"):
			path, ok := e.cat.File(v.ID)
			if !ok {
				return nil, errors.New("this file is no longer in the library; check the folder or rescan")
			}
			original, found := e.cat.Lookup(v.ID)
			if !found {
				return nil, errors.New("the library changed; choose the track again")
			}
			v = original
			if direct {
				share, _ := e.cat.ShareFile(v.ID)
				if uri, ok := shareURI(share); ok {
					v.URI = uri
					v.Art = "" // the private artwork endpoint isn't a speaker URL
					out[n] = v
					continue
				}
			}
			ext = audioExt(path)
			if ext == "" {
				return nil, errors.New("unsupported local audio file type")
			}
			key = v.ID
		case v.Kind == "episode":
			if !feeds.PublicURL(v.URI) {
				return nil, errors.New("podcasts need a public HTTP or HTTPS audio link")
			}
			if err := e.remember(v); err != nil {
				return nil, err
			}
			if !relayEpisode {
				continue
			}
			u, _ := url.Parse(v.URI)
			ext = audioExt(u.Path)
			if ext == "" {
				ext = ".mp3"
			}
			key = v.URI
			v.Meta = ""
		default:
			continue
		}
		if srv == nil {
			var err error
			srv, err = e.listen(ip)
			if err != nil {
				return nil, err
			}
		}
		path, err := e.issue(srv, key, ext)
		if err != nil {
			return nil, err
		}
		origin := "http://" + srv.addr
		v.URI = origin + path
		if strings.HasPrefix(v.Art, "/cover/") {
			v.Art = origin + "/cover" + path + ".jpg"
		}
		out[n] = v
	}
	return out, nil
}

func (e *Engine) remember(item model.Item) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.closed {
		return errClosed
	}
	e.episodes[item.URI] = item
	return nil
}

func (e *Engine) issue(srv *endpoint, key, ext string) (string, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.closed {
		return "", errClosed
	}
	if e.servers[srv.host] != srv {
		return "", errors.New("audio relay settings changed. Play the track again")
	}
	if path, ok := e.links[key]; ok {
		return path, nil
	}
	var token [24]byte
	if _, err := rand.Read(token[:]); err != nil {
		return "", err
	}
	path := "/" + hex.EncodeToString(token[:]) + ext
	e.links[key] = path
	e.assets[path] = key
	return path, nil
}

// Restore recovers durable IDs and original artwork for play counts, resume
// positions and "save to playlist", including Sonos' own direct-share tracks.
func (e *Engine) Restore(item model.Item) model.Item {
	if item.URI == "" || item.Container || strings.HasPrefix(item.ID, "FV:") {
		return item
	}
	if unc, ok := sharePath(item.URI); ok {
		if original, found := e.cat.FindFile(unc); found {
			return withDuration(original, item)
		}
		return item
	}
	e.mu.RLock()
	key := item.URI
	if u, err := url.Parse(item.URI); err == nil && u.Scheme == "http" && u.User == nil && u.RawQuery == "" {
		if ap, err := netip.ParseAddrPort(u.Host); err == nil {
			if srv := e.servers[ap.Addr()]; srv != nil && u.Host == srv.addr {
				key = e.assets[u.Path]
			}
		}
	}
	episode, ok := e.episodes[key]
	e.mu.RUnlock()
	if ok {
		return withDuration(episode, item)
	}
	if strings.HasPrefix(key, "local_") {
		if original, found := e.cat.Lookup(key); found {
			return withDuration(original, item)
		}
	}
	return item
}

func withDuration(original, live model.Item) model.Item {
	if live.Duration > 0 {
		original.Duration = live.Duration
	}
	return original
}

// File extensions on the relay are hints to the speaker. Audiobooks and ALAC
// with MP4 containers work as M4A on more players. No transcoding is applied.
func audioExt(path string) string {
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".m4b", ".alac", ".mp4":
		return ".m4a"
	case ".opus", ".oga":
		return ".ogg"
	case ".aif":
		return ".aiff"
	}
	if mimeTypes[ext] != "" {
		return ext
	}
	return ""
}

var mimeTypes = map[string]string{
	".mp3": "audio/mpeg", ".flac": "audio/flac", ".m4a": "audio/mp4", ".aac": "audio/aac",
	".wav": "audio/wav", ".aiff": "audio/aiff", ".ogg": "audio/ogg", ".wma": "audio/x-ms-wma",
}
