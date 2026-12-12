// Package catalog indexes user-selected audio folders independently of Sonos.
// A scan never writes to the library. Queries use immutable snapshots so a slow
// or sleeping NAS cannot block searches or invalidate a page mid-request.
package catalog

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/gob"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"

	"soyes/internal/model"
)

type root struct {
	Path  string `json:"path"`
	Kind  string `json:"kind"`
	Share string `json:"share,omitempty"`
}
type status struct {
	Roots     []root   `json:"roots"`
	Scanning  bool     `json:"scanning"`
	Progress  int64    `json:"progress"`
	Updated   string   `json:"updated"`
	Errors    []string `json:"errors"`
	Tracks    int      `json:"tracks"`
	Books     int      `json:"books"`
	Albums    int      `json:"albums"`
	Artists   int      `json:"artists"`
	Playlists int      `json:"playlists"`
}

// Fields with capital initials are persisted. Cover images stay on the NAS.
type record struct {
	Item           model.Item
	Path           string
	Root           string
	AlbumArtist    string
	Size, Modified int64
	CoverPath      string
	Embedded       bool
	// Populated only for a playlist, in original order. Never arbitrary URLs.
	Members []string
	// Cached for case-insensitive search and sort.
	search, title, artist string
}
type database struct {
	Roots   []root
	Mounts  map[string]string
	Updated string
	Errors  []string
	Records map[string]*record
}

type Catalog struct {
	file     string
	index    atomic.Pointer[snapshot]
	progress atomic.Int64
	mu       sync.Mutex
	cancel   context.CancelFunc
	roots    []root
	errors   []string
	artSlots chan struct{}
}

func New(dir string) *Catalog {
	c := &Catalog{file: filepath.Join(dir, "audio-index-v1.gob"), artSlots: make(chan struct{}, 4)}
	db, err := load(c.file)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		c.errors = []string{"Could not read the saved library. Rescan your folders. " + err.Error()}
	}
	if db == nil {
		db = &database{}
	}
	c.roots = db.Roots
	c.errors = append(c.errors, db.Errors...)
	c.index.Store(build(db))
	return c
}

func (c *Catalog) getStatus() status {
	c.mu.Lock()
	defer c.mu.Unlock()
	s := c.index.Load()
	return status{
		Roots: append([]root{}, c.roots...), Scanning: c.cancel != nil, Progress: c.progress.Load(),
		Updated: s.db.Updated, Errors: append([]string{}, c.errors...),
		Tracks: len(s.music.tracks), Books: len(s.books.tracks),
		Albums: len(s.music.views["albums"]), Artists: len(s.music.views["artists"]),
		Playlists: len(s.music.views["playlists"]) + len(s.books.views["playlists"]),
	}
}

func (c *Catalog) Call(action string, body json.RawMessage) (any, error) {
	var request struct {
		query
		Path  string   `json:"path"`
		Roots []root   `json:"roots"`
		IDs   []string `json:"ids"`
	}
	if len(body) > 0 {
		if err := json.Unmarshal(body, &request); err != nil {
			return nil, err
		}
	}
	switch action {
	case "catalog.parseShare":
		share, ok := ParseShare(request.Path)
		if !ok {
			return nil, errors.New("enter a share like //NAS/Music without login details")
		}
		return map[string]string{"share": share}, nil
	case "catalog.resolveShare":
		share, ok := ParseShare(request.Path)
		if !ok {
			return nil, errors.New("enter an SMB share without login details")
		}
		return map[string]string{"path": localVolume(share, volumes())}, nil
	case "catalog.mountStatus":
		return map[string]bool{"mounted": enclosingMount(request.Path, volumes()).Path != ""}, nil
	case "catalog.suggestShare":
		return map[string]string{"share": mountedShare(request.Path, volumes())}, nil
	case "catalog.scan":
		if err := c.start(request.Roots); err != nil {
			return nil, err
		}
		return c.getStatus(), nil
	case "catalog.cancel":
		c.mu.Lock()
		if c.cancel != nil {
			c.cancel()
		}
		c.mu.Unlock()
		return c.getStatus(), nil
	case "catalog.status":
		return c.getStatus(), nil
	case "catalog.list":
		return c.index.Load().list(request.query)
	case "catalog.get":
		items := make([]model.Item, 0, len(request.IDs))
		s := c.index.Load()
		for _, id := range request.IDs {
			if i, ok := s.item(id); ok {
				items = append(items, i)
			}
		}
		return items, nil
	default:
		return nil, fmt.Errorf("unknown library action %q", action)
	}
}

func (c *Catalog) Lookup(id string) (model.Item, bool) {
	return c.index.Load().item(id)
}
func (c *Catalog) File(id string) (string, bool) {
	r := c.index.Load().db.Records[id]
	if r == nil || r.Item.Container {
		return "", false
	}
	return r.Path, true
}

// Keep IDs stable across rescans and tag changes. Never interpret a URL
// argument as a path or a directory to walk.
func stableID(prefix, key string) string {
	hash := sha256.Sum256([]byte(key))
	return prefix + "_" + hex.EncodeToString(hash[:16])
}
func pathKey(p string) string { return filepath.Clean(p) }
func localID(p string) string { return stableID("local", pathKey(p)) }

func (c *Catalog) start(roots []root) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.cancel != nil {
		return errors.New("a library scan is already running")
	}
	if roots == nil {
		roots = c.roots
		if len(roots) == 0 {
			return errors.New("add a music or audiobook folder first")
		}
	} else {
		for i, r := range roots {
			if r.Kind == "" {
				r.Kind = "track"
			}
			if r.Kind != "track" && r.Kind != "book" {
				return errors.New("folders must be music (track) or audiobook (book) folders")
			}
			if !filepath.IsAbs(r.Path) || strings.HasPrefix(r.Path, "//") || strings.ContainsRune(r.Path, 0) {
				return errors.New("choose an absolute Mac folder path. Mount a network share first")
			}
			r.Path = filepath.Clean(r.Path)
			if r.Share == "" {
				r.Share = mountedShare(r.Path, volumes())
			} else {
				var ok bool
				r.Share, ok = ParseShare(r.Share)
				if !ok {
					return errors.New("use a share like //NAS/Music or smb://NAS/Music, without a username or password")
				}
			}
			for _, prev := range roots[:i] {
				if pathKey(prev.Path) == pathKey(r.Path) {
					return fmt.Errorf("folder already selected: %s", r.Path)
				}
				if r.Share != "" && strings.EqualFold(prev.Share, r.Share) {
					return fmt.Errorf("share already mapped to %s", prev.Path)
				}
			}
			roots[i] = r
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	c.roots = roots
	c.errors = nil
	c.progress.Store(0)
	c.cancel = cancel
	go c.scan(ctx, roots)
	return nil
}

func (c *Catalog) report(err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.errors) < 12 {
		c.errors = append(c.errors, err.Error())
	} else if len(c.errors) == 12 {
		c.errors = append(c.errors, "Further scan warnings omitted.")
	}
}

// A series of individual gob records avoids an additional library-sized
// intermediate allocation when saving a large collection.
func load(path string) (*database, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	dec := gob.NewDecoder(bufio.NewReaderSize(f, 128*1024))
	var db database
	if err = dec.Decode(&db); err != nil {
		return nil, err
	}
	var n int
	if err = dec.Decode(&n); err != nil {
		return nil, err
	}
	db.Records = make(map[string]*record)
	for range n {
		r := new(record)
		if err = dec.Decode(r); err != nil {
			return nil, err
		}
		r.prepare()
		db.Records[r.Item.ID] = r
	}
	return &db, nil
}

func save(path string, db *database) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".audio-index-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	buf := bufio.NewWriterSize(f, 128*1024)
	enc := gob.NewEncoder(buf)
	header := *db
	header.Records = nil
	if err = enc.Encode(header); err != nil {
		return err
	}
	if err = enc.Encode(len(db.Records)); err != nil {
		return err
	}
	for _, r := range db.Records {
		if err = enc.Encode(r); err != nil {
			return err
		}
	}
	if err = buf.Flush(); err != nil {
		return err
	}
	if err = f.Sync(); err != nil {
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

// Open returns a regular audio file inside the selected root. Re-resolve the
// path at playback time, including any changes to links since the last scan.
func (c *Catalog) Open(id string) (*os.File, error) {
	r := c.index.Load().db.Records[id]
	if r == nil || r.Item.Container {
		return nil, os.ErrNotExist
	}
	rel, err := filepath.Rel(r.Root, r.Path)
	if err != nil {
		return nil, err
	}
	f, err := os.OpenInRoot(r.Root, rel)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		_ = f.Close()
		if err != nil {
			return nil, err
		}
		return nil, os.ErrInvalid
	}
	return f, nil
}
