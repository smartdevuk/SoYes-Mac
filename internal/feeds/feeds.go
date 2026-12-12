// Package feeds maintains an offline-readable podcast index and provides
// explicit online podcast and radio discovery. It never downloads audio.
package feeds

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"soyes/internal/model"
)

const (
	refreshAfter  = 4 * time.Hour
	maxShows      = 300
	maxFeedBytes  = 20 << 20
	maxCacheBytes = 96 << 20
)

// Shows are immutable snapshots. A failed refresh never replaces a usable
// snapshot. Readers can keep using one while another request refreshes it.
type Feeds struct {
	dir           string
	client        *http.Client
	ctx           context.Context
	cancel        context.CancelFunc
	slots         chan struct{}
	mu            sync.RWMutex
	shows         map[string]*show
	previews      []*show
	searchResults []model.Item
}

func New(dir string) *Feeds {
	f := open(dir, PublicClient(18*time.Second))
	go f.background()
	return f
}

func open(dir string, client *http.Client) *Feeds {
	ctx, cancel := context.WithCancel(context.Background())
	f := &Feeds{dir: filepath.Join(dir, "podcasts"), ctx: ctx, cancel: cancel, client: client,
		shows: make(map[string]*show), slots: make(chan struct{}, 5)}
	files, _ := os.ReadDir(f.dir)
	for _, file := range files {
		if file.IsDir() || !strings.HasPrefix(file.Name(), "podcast-") || !strings.HasSuffix(file.Name(), ".json") {
			continue
		}
		fi, err := file.Info()
		if err != nil || fi.Size() > maxCacheBytes {
			continue
		}
		data, err := os.ReadFile(filepath.Join(f.dir, file.Name()))
		if err != nil {
			continue
		}
		var s show
		if json.Unmarshal(data, &s) != nil || !PublicURL(s.Item.URI) || hashID("podcast", s.Item.URI) != s.Item.ID || s.Item.ID+".json" != file.Name() {
			continue
		}
		f.shows[s.Item.ID] = &s
	}
	return f
}

// Close cancels background and in-flight requests. Safe to call more than once.
func (f *Feeds) Close() {
	f.cancel()
	f.client.CloseIdleConnections()
}

func (f *Feeds) background() {
	ticker := time.NewTicker(15 * time.Minute)
	defer ticker.Stop()
	for {
		f.refresh("", true)
		select {
		case <-ticker.C:
		case <-f.ctx.Done():
			return
		}
	}
}

func (f *Feeds) save(s *show) error {
	if err := os.MkdirAll(f.dir, 0700); err != nil {
		return err
	}
	dst := filepath.Join(f.dir, s.Item.ID+".json")
	temp, err := os.CreateTemp(f.dir, ".podcast-*")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())
	err = json.NewEncoder(temp).Encode(s)
	if err == nil {
		if stat, e := temp.Stat(); e != nil {
			err = e
		} else if stat.Size() > maxCacheBytes {
			err = errors.New("podcast index exceeded local size limit")
		}
	}
	if err == nil {
		err = temp.Sync()
	}
	if e := temp.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	return os.Rename(temp.Name(), dst)
}

func (f *Feeds) remove(id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.shows[id] == nil {
		return errors.New("show is not subscribed")
	}
	if err := os.Remove(filepath.Join(f.dir, id+".json")); err != nil && !os.IsNotExist(err) {
		return errors.New("could not remove the saved subscription")
	}
	delete(f.shows, id)
	f.previews = slices.DeleteFunc(f.previews, func(s *show) bool { return s.Item.ID == id })
	return nil
}

func (f *Feeds) snapshots(includePreview bool) []*show {
	f.mu.RLock()
	defer f.mu.RUnlock()
	result := make([]*show, 0, len(f.shows))
	for _, s := range f.shows {
		result = append(result, s)
	}
	slices.SortFunc(result, func(a, b *show) int {
		if cmp := strings.Compare(strings.ToLower(a.Item.Title), strings.ToLower(b.Item.Title)); cmp != 0 {
			return cmp
		}
		return strings.Compare(a.Item.ID, b.Item.ID)
	})
	if includePreview {
		result = append(result, f.previews...)
	}
	return result
}

func (f *Feeds) list() []model.Item {
	shows := f.snapshots(false)
	items := make([]model.Item, 0, len(shows))
	for _, s := range shows {
		items = append(items, s.Item)
	}
	return items
}

func (f *Feeds) download(raw string, prev *show) (*show, error) {
	select {
	case f.slots <- struct{}{}:
		defer func() { <-f.slots }()
	case <-f.ctx.Done():
		return nil, f.ctx.Err()
	}
	data, response, err := f.get(raw, maxFeedBytes, prev)
	if err != nil {
		return nil, err
	}
	if response.StatusCode == http.StatusNotModified {
		s := *prev
		s.Checked = time.Now().UTC()
		return &s, nil
	}
	s, err := parseFeed(raw, response.Request.URL, data)
	if err != nil {
		return nil, err
	}
	s.Checked = time.Now().UTC()
	s.ETag = response.Header.Get("ETag")
	s.Modified = response.Header.Get("Last-Modified")
	return s, nil
}

// previous is set only for a refresh. Compare the pointer again at commit so
// an in-flight refresh cannot reinstate a show the listener has just removed.
func (f *Feeds) store(raw string, previous *show, subscribe bool) (*show, error) {
	raw = canonicalURL(raw)
	if raw == "" {
		return nil, errPublicURL
	}
	id := hashID("podcast", raw)
	var s *show
	if previous == nil {
		f.mu.RLock()
		existing := f.shows[id]
		for _, p := range f.previews {
			if p.Item.ID == id && time.Since(p.Checked) < refreshAfter {
				s = p
				break
			}
		}
		f.mu.RUnlock()
		if existing != nil {
			return existing, nil
		}
	}
	if s == nil {
		var err error
		s, err = f.download(raw, previous)
		if err != nil {
			return nil, err
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if current := f.shows[id]; current != previous {
		if current == nil {
			return nil, errors.New("subscription removed during refresh")
		}
		return current, nil
	}
	if subscribe {
		if previous == nil && len(f.shows) >= maxShows {
			return nil, fmt.Errorf("up to %d shows can be subscribed", maxShows)
		}
		if err := f.save(s); err != nil {
			return nil, errors.New("could not save the podcast index to disk")
		}
		f.shows[id] = s
	}
	f.previews = slices.DeleteFunc(f.previews, func(p *show) bool { return p.Item.ID == id })
	if !subscribe {
		f.previews = append(f.previews, s)
		if len(f.previews) > 6 {
			f.previews = slices.Delete(f.previews, 0, 1)
		}
	}
	return s, nil
}

type report struct {
	Updated int      `json:"updated"`
	Failed  []string `json:"failed"`
}

type task struct {
	url, title string
	previous   *show
}

func (f *Feeds) run(jobs []task) report {
	r := report{Failed: []string{}}
	errs := make([]error, len(jobs))
	var wg sync.WaitGroup
	workers := min(5, len(jobs))
	for i := range workers {
		wg.Go(func() {
			for j := i; j < len(jobs); j += workers {
				if f.ctx.Err() != nil {
					errs[j] = f.ctx.Err()
					continue
				}
				job := jobs[j]
				_, errs[j] = f.store(job.url, job.previous, true)
			}
		})
	}
	wg.Wait()
	for i, err := range errs {
		if err == nil {
			r.Updated++
		} else {
			r.Failed = append(r.Failed, jobs[i].title+" — "+err.Error())
		}
	}
	return r
}

func (f *Feeds) refresh(id string, staleOnly bool) (report, error) {
	var jobs []task
	for _, s := range f.snapshots(false) {
		if id != "" && id != s.Item.ID {
			continue
		}
		if staleOnly && time.Since(s.Checked) < refreshAfter {
			continue
		}
		jobs = append(jobs, task{s.Item.URI, s.Item.Title, s})
	}
	if id != "" && len(jobs) == 0 {
		return report{}, errors.New("subscription not found")
	}
	return f.run(jobs), nil
}

type request struct {
	ID      string  `json:"id"`
	URL     string  `json:"url"`
	Q       string  `json:"q"`
	XML     string  `json:"xml"`
	Country *string `json:"country"`
	Offset  int     `json:"offset"`
	Limit   int     `json:"limit"`
}

type page struct {
	Items []model.Item `json:"items"`
	Total int          `json:"total"`
}

func (f *Feeds) resolveShow(id, raw string) (*show, error) {
	if raw != "" {
		return f.store(raw, nil, false)
	}
	f.mu.RLock()
	s := f.shows[id]
	if s == nil {
		for _, p := range f.previews {
			if p.Item.ID == id {
				s = p
				break
			}
		}
	}
	if s == nil {
		for _, item := range f.searchResults {
			if item.ID == id {
				raw = item.URI
				break
			}
		}
	}
	f.mu.RUnlock()
	if s != nil {
		return s, nil
	}
	if raw != "" {
		return f.store(raw, nil, false)
	}
	return nil, errors.New("podcast not found, try searching for the show again")
}

// Use pointers for the unpaged result set, avoiding a copy of every large
// item in the library when the caller only needs the newest few episodes.
func (f *Feeds) episodes(req request) (page, error) {
	var shows []*show
	if req.ID != "" || req.URL != "" {
		s, err := f.resolveShow(req.ID, req.URL)
		if err != nil {
			return page{}, err
		}
		shows = []*show{s}
	} else {
		shows = f.snapshots(false)
	}
	q := strings.ToLower(req.Q)
	type match struct{ episode, show *model.Item }
	var matches []match
	for _, s := range shows {
		all := q == "" || strings.Contains(strings.ToLower(s.Item.Title), q)
		for i := range s.Episodes {
			ep := &s.Episodes[i]
			if all || strings.Contains(strings.ToLower(ep.Item.Title), q) || strings.Contains(strings.ToLower(ep.Description), q) {
				matches = append(matches, match{&ep.Item, &s.Item})
			}
		}
	}
	if len(shows) > 1 {
		slices.SortStableFunc(matches, func(a, b match) int { return strings.Compare(b.episode.Date, a.episode.Date) })
	}
	start := min(max(req.Offset, 0), len(matches))
	if req.Limit <= 0 {
		req.Limit = 100
	}
	end := min(start+min(req.Limit, 500), len(matches))
	out := page{Items: make([]model.Item, 0, end-start), Total: len(matches)}
	for _, m := range matches[start:end] {
		// Fill shared metadata here, so a long archive stores the channel
		// artwork and name once rather than thousands of times on disk.
		item := *m.episode
		item.Artist, item.Album = m.show.Title, m.show.Title
		item.Art = first(item.Art, m.show.Art)
		out.Items = append(out.Items, item)
	}
	return out, nil
}

func (f *Feeds) Call(action string, body json.RawMessage) (any, error) {
	var req request
	if len(body) > 0 && json.Unmarshal(body, &req) != nil {
		return nil, errors.New("invalid podcast or radio request")
	}
	req.Q = strings.TrimSpace(req.Q)
	req.URL = strings.TrimSpace(req.URL)
	if len(req.Q) > 8192 || len(req.ID) > 256 || len(req.URL) > 8192 {
		return nil, errors.New("request is too long")
	}
	switch action {
	case "podcasts":
		return f.list(), nil
	case "podSearch":
		return f.search(req.Q)
	case "subscribe":
		s, err := f.store(req.URL, nil, true)
		if err != nil {
			return nil, err
		}
		return s.Item, nil
	case "unsubscribe":
		if err := f.remove(req.ID); err != nil {
			return nil, err
		}
		return map[string]bool{"ok": true}, nil
	case "refreshPods":
		return f.refresh(req.ID, false)
	case "episodes":
		return f.episodes(req)
	case "episodeInfo":
		return f.info(req.ID)
	case "importOPML":
		jobs, err := parseOPML(req.XML)
		if err != nil {
			return nil, err
		}
		return f.run(jobs), nil
	case "exportOPML":
		return exportOPML(f.list())
	case "stations":
		country := "GB"
		if req.Country != nil {
			country = strings.ToUpper(strings.TrimSpace(*req.Country))
		}
		return f.stations(req.Q, country)
	default:
		return nil, errors.New("unknown podcast or radio action")
	}
}
