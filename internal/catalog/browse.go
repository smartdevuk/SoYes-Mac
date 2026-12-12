package catalog

import (
	"cmp"
	"fmt"
	"math/rand/v2"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode"

	"soyes/internal/model"
)

type snapshot struct {
	db           *database
	music, books *shelf
	artAlias     map[string]string
}
type shelf struct {
	tracks   []*record
	views    map[string][]*group
	groups   map[string]*group
	category string
}
type group struct {
	item   model.Item
	title  string
	recent int64
	files  []*record
}

func build(db *database) *snapshot {
	newShelf := func(kind string) *shelf {
		return &shelf{views: map[string][]*group{}, groups: map[string]*group{}, category: kind}
	}
	s := &snapshot{db: db, music: newShelf("track"), books: newShelf("book"), artAlias: map[string]string{}}
	var playlists []*record
	for _, r := range db.Records {
		switch r.Item.Kind {
		case "playlist":
			playlists = append(playlists, r)
		case "book":
			s.books.tracks = append(s.books.tracks, r)
		case "track":
			s.music.tracks = append(s.music.tracks, r)
		}
	}
	for _, h := range []*shelf{s.music, s.books} {
		h.organize()
		for _, pl := range playlists {
			for _, id := range pl.Members {
				if r := db.Records[id]; r != nil && !r.Item.Container && r.Item.Kind == h.category {
					h.add("playlists", "playlist", pl.Path, pl.Item.Title, "", r)
				}
			}
		}
		h.finish()
		// Use one URL for tracks sharing a folder image so a long book
		// only fetches its cover once. Tracks missing an embedded picture
		// can use another chapter's cover without modifying cached records.
		folders := map[string]string{}
		for _, album := range h.views["albums"] {
			for _, r := range album.files {
				if r.CoverPath != "" {
					if first := folders[r.CoverPath]; first != "" {
						s.artAlias[r.Item.ID] = first
					} else {
						folders[r.CoverPath] = r.Item.ID
					}
				} else if r.Item.Art == "" && album.item.Art != "" && album.item.Title != "Unknown album" {
					s.artAlias[r.Item.ID] = strings.TrimPrefix(album.item.Art, "/cover/")
				}
			}
		}
	}
	return s
}

func (h *shelf) add(view, kind, key, title, artist string, r *record) {
	k := view + "\x00" + key
	g := h.groups[k]
	if g == nil {
		id := stableID("group", h.category+"\x00"+k)
		g = &group{title: strings.ToLower(title), item: model.Item{ID: id, Kind: kind, Title: title, Artist: artist, Container: true}}
		h.groups[k] = g
		h.views[view] = append(h.views[view], g)
	}
	g.files = append(g.files, r)
	g.recent = max(g.recent, r.Modified)
}

func (h *shelf) organize() {
	slices.SortFunc(h.tracks, func(a, b *record) int {
		return cmp.Or(cmp.Compare(a.title, b.title), cmp.Compare(a.artist, b.artist), cmp.Compare(a.Path, b.Path))
	})
	for _, r := range h.tracks {
		i := r.Item
		h.add("albums", "album", strings.ToLower(r.AlbumArtist+"\x00"+i.Album), i.Album, r.AlbumArtist, r)
		h.add("artists", "artist", r.artist, i.Artist, "", r)
		folder := filepath.Dir(r.Path)
		label := strings.TrimPrefix(strings.TrimPrefix(folder, r.Root), string(filepath.Separator))
		if label == "" {
			label = filepath.Base(folder)
		}
		h.add("folders", "folder", folder, label, "", r)
		if i.Year > 0 {
			d := fmt.Sprintf("%ds", i.Year/10*10)
			h.add("decades", "decade", d, d, "", r)
		}
		genre := strings.TrimSpace(i.Genre)
		if genre == "" {
			genre = "Untagged"
		}
		h.add("genres", "genre", strings.ToLower(genre), genre, "", r)
		if h.category == "track" {
			h.addMixes(r)
		}
	}
}
func (h *shelf) finish() {
	byID := make(map[string]*group, len(h.groups))
	for _, g := range h.groups {
		byID[g.item.ID] = g
		if g.item.Kind == "album" || g.item.Kind == "folder" {
			slices.SortStableFunc(g.files, func(a, b *record) int {
				if n := cmp.Or(cmp.Compare(a.Item.Disc, b.Item.Disc), cmp.Compare(a.Item.Track, b.Item.Track)); n != 0 {
					return n
				}
				return naturalOrder(a.title, b.title)
			})
		}
		g.item.Track = len(g.files)
		for _, r := range g.files {
			if g.item.Art == "" {
				g.item.Art = r.Item.Art
			}
			if g.item.Kind == "album" {
				if g.item.Year == 0 {
					g.item.Year = r.Item.Year
				}
				if g.item.Genre == "" {
					g.item.Genre = r.Item.Genre
				}
				g.item.Duration += r.Item.Duration
			}
		}
	}
	h.groups = byID
	for view, groups := range h.views {
		slices.SortFunc(groups, func(a, b *group) int {
			if view == "mixes" {
				return cmp.Compare(mixOrder[a.title], mixOrder[b.title])
			}
			return cmp.Or(cmp.Compare(a.title, b.title), cmp.Compare(a.item.Artist, b.item.Artist), cmp.Compare(a.item.ID, b.item.ID))
		})
	}
}

// Untagged "Chapter 2" should play before "Chapter 10". Compare digit
// runs without converting them to machine integers or changing display names.
func naturalOrder(a, b string) int {
	digit := func(ch byte) bool { return ch >= '0' && ch <= '9' }
	for len(a) > 0 && len(b) > 0 {
		if digit(a[0]) && digit(b[0]) {
			i, j := 0, 0
			for i < len(a) && digit(a[i]) {
				i++
			}
			for j < len(b) && digit(b[j]) {
				j++
			}
			x, y := strings.TrimLeft(a[:i], "0"), strings.TrimLeft(b[:j], "0")
			if c := cmp.Or(cmp.Compare(len(x), len(y)), cmp.Compare(x, y)); c != 0 {
				return c
			}
			a, b = a[i:], b[j:]
			continue
		}
		if a[0] != b[0] {
			return cmp.Compare(a[0], b[0])
		}
		a, b = a[1:], b[1:]
	}
	return cmp.Compare(len(a), len(b))
}

func (s *snapshot) playable(r *record) model.Item {
	i := r.Item
	if source := s.artAlias[i.ID]; source != "" {
		i.Art = "/cover/" + source
	}
	return i
}

func (s *snapshot) item(id string) (model.Item, bool) {
	if r := s.db.Records[id]; r != nil && !r.Item.Container {
		return s.playable(r), true
	}
	if g := s.music.groups[id]; g != nil {
		return g.item, true
	}
	if g := s.books.groups[id]; g != nil {
		return g.item, true
	}
	return model.Item{}, false
}

type query struct {
	Kind    string `json:"kind"`
	View    string `json:"view"`
	Parent  string `json:"parent"`
	Q       string `json:"q"`
	Mix     string `json:"mix"`
	Offset  int    `json:"offset"`
	Limit   int    `json:"limit"`
	Shuffle bool   `json:"shuffle"`
	Sort    string `json:"sort"`
}
type page struct {
	Items []model.Item `json:"items"`
	Total int          `json:"total"`
}

func normalize(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return ' '
	}, s)
}
func matches(haystack string, terms []string) bool {
	for _, q := range terms {
		if !strings.Contains(haystack, q) {
			return false
		}
	}
	return true
}

func (s *snapshot) list(q query) (page, error) {
	out := page{Items: []model.Item{}}
	h := s.music
	if q.Kind == "book" {
		h = s.books
	} else if q.Kind != "" && q.Kind != "track" {
		return out, fmt.Errorf("unknown library type %q", q.Kind)
	}
	if q.Limit <= 0 {
		q.Limit = 100
	}
	q.Limit = min(q.Limit, 1000)
	q.Offset = max(q.Offset, 0)
	terms := strings.Fields(normalize(q.Q))
	if q.Mix != "" {
		for _, g := range h.views["mixes"] {
			if strings.EqualFold(q.Mix, g.item.Title) {
				q.Parent = g.item.ID
				break
			}
		}
		if q.Parent == "" {
			return out, nil
		}
	}
	parent := h.groups[q.Parent]
	if q.Parent != "" && parent == nil {
		return out, nil
	}
	if q.View == "" || q.View == "tracks" {
		rows := h.tracks
		mix := false
		if parent != nil {
			rows = parent.files
			mix = parent.item.Kind == "mix"
		}
		if len(terms) != 0 {
			selected := make([]*record, 0)
			for _, r := range rows {
				if matches(r.search, terms) {
					selected = append(selected, r)
				}
			}
			rows = selected
		}
		if q.Shuffle || mix {
			rows = slices.Clone(rows)
			rand.Shuffle(len(rows), func(i, j int) { rows[i], rows[j] = rows[j], rows[i] })
			if mix {
				rows = rotateArtists(rows)
			}
		} else if q.Sort == "recent" {
			rows = slices.Clone(rows)
			sort.SliceStable(rows, func(i, j int) bool { return rows[i].Modified > rows[j].Modified })
		}
		out.Total = len(rows)
		start := min(q.Offset, out.Total)
		for _, r := range rows[start:min(start+q.Limit, out.Total)] {
			out.Items = append(out.Items, s.playable(r))
		}
		return out, nil
	}
	switch q.View {
	case "albums", "artists", "decades", "genres", "folders", "playlists", "mixes":
	default:
		return out, fmt.Errorf("unknown library view %q", q.View)
	}
	groups := h.views[q.View]
	if q.Shuffle {
		groups = slices.Clone(groups)
		rand.Shuffle(len(groups), func(i, j int) { groups[i], groups[j] = groups[j], groups[i] })
	} else if q.Sort == "recent" {
		groups = slices.Clone(groups)
		sort.SliceStable(groups, func(i, j int) bool { return groups[i].recent > groups[j].recent })
	}
	var allowed map[*record]bool
	if parent != nil {
		allowed = make(map[*record]bool, len(parent.files))
		for _, r := range parent.files {
			allowed[r] = true
		}
	}
	for _, g := range groups {
		i := g.item
		if i.Kind == "mix" && !inSeason(i.Title, time.Now().Month()) {
			continue
		}
		allTerms := len(terms) == 0 || matches(normalize(i.Title+" "+i.Artist), terms)
		if !allTerms || allowed != nil {
			i.Track = 0
			for _, r := range g.files {
				if (allowed == nil || allowed[r]) && (allTerms || matches(r.search, terms)) {
					i.Track++
				}
			}
			if i.Track == 0 {
				continue
			}
		}
		if out.Total >= q.Offset && len(out.Items) < q.Limit {
			out.Items = append(out.Items, i)
		}
		out.Total++
	}
	return out, nil
}
