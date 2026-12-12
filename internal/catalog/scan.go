package catalog

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"soyes/internal/model"
)

type task struct {
	file, old *record
}

func (c *Catalog) scan(ctx context.Context, roots []root) {
	defer func() {
		c.mu.Lock()
		c.cancel()
		c.cancel = nil
		c.mu.Unlock()
	}()
	old := c.index.Load().db
	rootsChanged := !slices.Equal(old.Roots, roots)
	mounts, failed := c.checkMounts(roots, old.Mounts)
	// Retain data for an offline share, but never carry forward files from
	// removed roots or let a parent root consume a nested audiobook folder.
	selected := make(map[string]string)
	for _, r := range roots {
		selected[pathKey(r.Path)] = r.Kind
	}
	records := make(map[string]*record, len(old.Records))
	cached := make(map[string]bool)
	for id, r := range old.Records {
		kind := selected[pathKey(r.Root)]
		if kind != "" && (kind == r.Item.Kind || r.Item.Container) {
			records[id] = r
			if !r.Item.Container {
				cached[r.Root] = true
			}
		}
	}
	publish := func(updated string) {
		c.mu.Lock()
		warnings := append([]string{}, c.errors...)
		c.mu.Unlock()
		db := &database{Roots: roots, Mounts: mounts, Updated: updated, Errors: warnings, Records: maps.Clone(records)}
		c.index.Store(build(db))
		if err := save(c.file, db); err != nil {
			c.report(fmt.Errorf("could not save your library: %w", err))
		}
	}
	if rootsChanged || len(records) != len(old.Records) || (len(records) == 0 && len(roots) > 0) {
		publish(old.Updated)
	}

	// Keep expensive, random network opens bounded. Only new or changed files
	// pass through tag parsing. The walker does a single listing per directory.
	jobs := make(chan task, 64)
	done := make(chan *record, 64)
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		defer close(jobs)
		for _, root := range roots {
			if ctx.Err() != nil {
				return
			}
			if !failed[pathKey(root.Path)] && !c.walk(ctx, root, root.Path, selected, old.Records, jobs) {
				failed[pathKey(root.Path)] = true
			}
		}
	}()
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for job := range jobs {
				if ctx.Err() != nil {
					return
				}
				r := job.file
				if job.old != nil && !(rootsChanged && r.Item.Container) && job.old.Size == r.Size && job.old.Modified == r.Modified && job.old.Root == r.Root && job.old.Item.Kind == r.Item.Kind {
					r = job.old
					if !r.Item.Container && r.CoverPath != job.file.CoverPath {
						copy := *r
						copy.CoverPath = job.file.CoverPath
						copy.prepare()
						r = &copy
					}
				} else if err := r.inspect(roots...); err != nil {
					c.report(err)
					if job.old != nil && job.old.Item.Kind == r.Item.Kind && job.old.Root == r.Root {
						r = job.old
					} else {
						continue
					}
				}
				done <- r
			}
		}()
	}
	go func() { wg.Wait(); close(done) }()

	seen := make(map[string]bool, len(records))
	changed := false
	checkpoint := time.Now().Add(5 * time.Second)
	for r := range done {
		id := r.Item.ID
		seen[id] = true
		if !r.Item.Container {
			delete(cached, r.Root)
		}
		if records[id] != r {
			changed = true
		}
		records[id] = r
		c.progress.Add(1)
		// Make an initial large import useful before it completes. A later
		// rescan can reuse saved progress even after an interrupted session.
		if changed && time.Now().After(checkpoint) {
			publish(old.Updated)
			changed = false
			checkpoint = time.Now().Add(45 * time.Second)
		}
	}
	if ctx.Err() != nil {
		c.report(errors.New("Scan cancelled. Scanned files have been saved."))
		publish(old.Updated)
		return
	}
	// A disconnected NAS can leave a readable but empty mount directory.
	// Removing the source explicitly still clears its cache.
	for _, source := range roots {
		if cached[source.Path] && source.network() && !failed[pathKey(source.Path)] {
			failed[pathKey(source.Path)] = true
			c.report(fmt.Errorf("no audio found in %s. Kept the previous index. Check the mount or remove the folder to clear it", source.Path))
		}
	}
	for id, r := range records {
		if !seen[id] && !failed[pathKey(r.Root)] {
			delete(records, id)
		}
	}
	updated := time.Now().UTC().Format(time.RFC3339)
	if len(failed) > 0 {
		updated = old.Updated
	}
	publish(updated)
}

// Walk only ordinary files and directories. A link in a selected share must
// not make an unrelated directory part of the playback server.
func (c *Catalog) walk(ctx context.Context, source root, dir string, roots map[string]string, old map[string]*record, jobs chan<- task) bool {
	if dir == source.Path {
		info, err := os.Lstat(dir)
		if err != nil {
			c.report(fmt.Errorf("folder unavailable: %w", err))
			return false
		}
		if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			c.report(fmt.Errorf("choose a folder, not a file or link: %s", dir))
			return false
		}
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		c.report(fmt.Errorf("could not list folder: %w", err))
		return false
	}
	cover := ""
	rank := 99
	for _, e := range entries {
		if !e.Type().IsRegular() {
			continue
		}
		name := strings.ToLower(e.Name())
		ext := filepath.Ext(name)
		switch ext {
		case ".jpg", ".jpeg", ".png", ".webp":
		default:
			continue
		}
		for i, prefix := range []string{"cover", "folder", "front", "albumart", "artwork"} {
			if i < rank && strings.TrimSuffix(name, ext) == prefix {
				rank = i
				cover = filepath.Join(dir, e.Name())
			}
		}
	}
	ok := true
	for _, e := range entries {
		if ctx.Err() != nil {
			return false
		}
		name := e.Name()
		if e.Type()&os.ModeSymlink != 0 {
			continue
		}
		if e.IsDir() {
			path := filepath.Join(dir, name)
			if roots[pathKey(path)] != "" {
				continue
			}
			switch strings.ToLower(name) {
			case "@eadir", "#recycle", ".snapshot", "$recycle.bin", ".trash", "system volume information":
				continue
			}
			if !c.walk(ctx, source, path, roots, old, jobs) {
				ok = false
			}
			continue
		}
		if !e.Type().IsRegular() || strings.HasPrefix(name, "._") {
			continue
		}
		ext := strings.ToLower(filepath.Ext(name))
		container := false
		kind := source.Kind
		switch ext {
		case ".mp3", ".flac", ".m4a", ".m4b", ".mp4", ".aac", ".oga", ".ogg", ".opus", ".wav", ".aiff", ".aif", ".wma", ".alac":
		case ".m3u", ".m3u8":
			container = true
			kind = "playlist"
		default:
			continue
		}
		fi, err := e.Info()
		if err != nil {
			c.report(err)
			ok = false
			continue
		}
		if !fi.Mode().IsRegular() {
			continue
		}
		path := filepath.Join(dir, name)
		id := localID(path)
		if container {
			id = stableID("m3u", pathKey(path))
		}
		r := &record{Root: source.Path, Path: path, Size: fi.Size(), Modified: fi.ModTime().UnixNano(), CoverPath: cover, Item: model.Item{
			ID: id, Kind: kind, Container: container, Title: strings.TrimSuffix(name, filepath.Ext(name)),
		}}
		select {
		case jobs <- task{r, old[id]}:
		case <-ctx.Done():
			return false
		}
	}
	return ok
}

var leadingTrack = regexp.MustCompile(`^([0-9]{1,3})[\s._\-]+(.+)$`)
var discDir = regexp.MustCompile(`(?i)^(?:cd|disc|disk)[ _.-]*([0-9]{1,3})$`)
var yearInTitle = regexp.MustCompile(`(?:^|[^0-9])((?:19|20)[0-9]{2})(?:[^0-9]|$)`)

func (r *record) inspect(roots ...root) error {
	f, err := os.Open(r.Path)
	if err != nil {
		return err
	}
	defer f.Close()
	if r.Item.Container {
		if err := r.parsePlaylist(f, roots); err != nil {
			return err
		}
		r.prepare()
		return nil
	}

	i := &r.Item
	stem := i.Title
	if m := leadingTrack.FindStringSubmatch(stem); m != nil {
		i.Track, _ = strconv.Atoi(m[1])
		i.Title = strings.TrimSpace(m[2])
	}
	dir := filepath.Dir(r.Path)
	if m := discDir.FindStringSubmatch(filepath.Base(dir)); m != nil && dir != r.Root {
		i.Disc, _ = strconv.Atoi(m[1])
		dir = filepath.Dir(dir)
	}
	if dir != r.Root {
		i.Album = filepath.Base(dir)
		if author := filepath.Dir(dir); author != r.Root {
			i.Artist = filepath.Base(author)
		}
	} else if i.Kind == "book" {
		i.Album = i.Title
	}
	if i.Artist == "" {
		if artist, song, ok := strings.Cut(i.Title, " - "); ok {
			i.Artist = strings.TrimSpace(artist)
			i.Title = strings.TrimSpace(song)
		}
	}
	r.readTags(f)
	if i.Title == "" {
		i.Title = stem
	}
	if i.Artist == "" {
		i.Artist = r.AlbumArtist
	}
	if i.Artist == "" {
		i.Artist = "Unknown artist"
	}
	if i.Album == "" {
		i.Album = "Unknown album"
	}
	if r.AlbumArtist == "" {
		r.AlbumArtist = i.Artist
	}
	if i.Year == 0 {
		if m := yearInTitle.FindStringSubmatch(i.Album); m != nil {
			i.Year, _ = strconv.Atoi(m[1])
		}
	}
	r.prepare()
	return nil
}

func (r *record) prepare() {
	i := &r.Item
	i.Art = ""
	if !i.Container && (r.Embedded || r.CoverPath != "") {
		i.Art = "/cover/" + i.ID
	}
	r.title = strings.ToLower(i.Title)
	r.artist = strings.ToLower(i.Artist)
	r.search = normalize(strings.Join([]string{i.Title, i.Artist, r.AlbumArtist, i.Album, i.Genre, strconv.Itoa(i.Year), strings.TrimPrefix(r.Path, r.Root)}, " "))
}

// M3U paths are reduced to IDs. Resolving those IDs against the finished
// library is the only step that makes an entry playable. Mapped SMB entries
// become IDs too. Unmapped shares and other URLs never trigger a read.
func (r *record) parsePlaylist(f io.Reader, roots []root) error {
	if r.Size > 32<<20 {
		return fmt.Errorf("playlist over 32 MiB skipped: %s", r.Path)
	}
	scanner := bufio.NewScanner(io.LimitReader(f, 32<<20))
	for scanner.Scan() {
		line := strings.TrimSpace(strings.TrimPrefix(scanner.Text(), "\uFEFF"))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "//") || strings.HasPrefix(line, `\\`) || strings.Contains(line, "://") {
			if unc, ok := ParseShare(line); ok {
				if _, path := mappedPath(roots, unc); path != "" {
					r.Members = append(r.Members, localID(path))
				}
			}
			continue
		}
		p := filepath.FromSlash(strings.ReplaceAll(line, "\\", "/"))
		if !filepath.IsAbs(p) {
			p = filepath.Join(filepath.Dir(r.Path), p)
		}
		r.Members = append(r.Members, localID(p))
	}
	return scanner.Err()
}
