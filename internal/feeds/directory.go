package feeds

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/url"
	"slices"
	"strings"

	"soyes/internal/model"
)

func (f *Feeds) search(q string) ([]model.Item, error) {
	lower := strings.ToLower(q)
	if strings.Contains(q, "://") || strings.HasPrefix(lower, "http:") || strings.HasPrefix(lower, "https:") {
		s, err := f.store(q, nil, false)
		if err != nil {
			return nil, err
		}
		return []model.Item{s.Item}, nil
	}
	if q == "" || len(q) > 512 {
		return nil, errors.New("enter a show name or a feed URL")
	}
	params := url.Values{"term": {q}, "media": {"podcast"}, "entity": {"podcast"}, "country": {"GB"}, "limit": {"40"}}
	data, _, err := f.get("https://itunes.apple.com/search?"+params.Encode(), 4<<20, nil)
	if err != nil {
		return nil, fmt.Errorf("podcast search failed: %w", err)
	}
	var directory struct {
		Results []struct {
			CollectionName, TrackName, ArtistName, FeedURL, ArtworkURL600, ArtworkURL100 string
		}
	}
	if json.Unmarshal(data, &directory) != nil {
		return nil, errors.New("Apple Podcasts returned invalid results")
	}
	items := make([]model.Item, 0, 40)
	seen := map[string]bool{}
	for _, r := range directory.Results {
		raw := canonicalURL(r.FeedURL)
		title := plain(first(r.CollectionName, r.TrackName), 1024)
		if raw == "" || title == "" || seen[raw] {
			continue
		}
		seen[raw] = true
		items = append(items, model.Item{
			ID: hashID("podcast", raw), Kind: "podcast", Container: true, URI: raw, Title: title,
			Artist: plain(r.ArtistName, 512), Art: first(canonicalURL(r.ArtworkURL600), canonicalURL(r.ArtworkURL100)),
		})
		if len(items) == 40 {
			break
		}
	}
	f.mu.Lock()
	f.searchResults = append(slices.Clone(items), f.searchResults...)
	if len(f.searchResults) > 160 {
		f.searchResults = f.searchResults[:160:160]
	}
	f.mu.Unlock()
	return items, nil
}

type station struct {
	StationUUID, Name, Country, CountryCode, Tags, Codec, URL, Favicon string
	Stream                                                             string `json:"url_resolved"`
	Bitrate                                                            int
}

func (f *Feeds) stations(q, country string) ([]model.Item, error) {
	if country != "" && (len(country) != 2 || country[0] < 'A' || country[0] > 'Z' || country[1] < 'A' || country[1] > 'Z') {
		return nil, errors.New("use a two-letter country code or leave it empty for worldwide search")
	}
	if len(q) > 512 {
		return nil, errors.New("choose a shorter station name")
	}
	params := url.Values{"order": {"clickcount"}, "reverse": {"true"}, "hidebroken": {"true"}, "limit": {"80"}}
	if q != "" {
		params.Set("name", q)
	}
	if country != "" {
		params.Set("countrycode", country)
	}
	var stations []station
	for _, host := range []string{"all.api.radio-browser.info", "de1.api.radio-browser.info"} {
		data, _, err := f.get("https://"+host+"/json/stations/search?"+params.Encode(), 4<<20, nil)
		if err != nil {
			continue
		}
		var result []station
		if json.Unmarshal(data, &result) == nil && result != nil {
			stations = result
			break
		}
	}
	if stations == nil {
		return nil, errors.New("Radio Browser is unavailable. Try again later or add a direct stream URL")
	}
	items := make([]model.Item, 0, len(stations))
	seen := map[string]bool{}
	for _, r := range stations {
		raw := first(canonicalURL(r.Stream), canonicalURL(r.URL))
		title := plain(r.Name, 512)
		if raw == "" || title == "" || seen[raw] {
			continue
		}
		seen[raw] = true
		var labels []string
		if place := plain(first(r.Country, r.CountryCode), 128); place != "" {
			labels = append(labels, place)
		}
		if codec := plain(r.Codec, 32); codec != "" && codec != "UNKNOWN" {
			labels = append(labels, codec)
		}
		if r.Bitrate > 0 {
			labels = append(labels, fmt.Sprintf("%d kbps", r.Bitrate))
		}
		items = append(items, model.Item{
			ID: hashID("radio", first(r.StationUUID, raw)), Kind: "radio", Title: title,
			Artist: strings.Join(labels, " · "), Genre: plain(r.Tags, 256), URI: raw, Art: canonicalURL(r.Favicon),
		})
		if len(items) == 80 {
			break
		}
	}
	return items, nil
}

type detail struct {
	Description string    `json:"description"`
	Chapters    []chapter `json:"chapters"`
}

func (f *Feeds) info(id string) (detail, error) {
	for _, s := range f.snapshots(true) {
		for i := range s.Episodes {
			e := &s.Episodes[i]
			if e.Item.ID != id {
				continue
			}
			chapters := slices.Clone(e.Chapters)
			if len(chapters) == 0 && e.ChaptersURL != "" {
				// Chapter metadata is optional. A missing file must not hide
				// the episode description or prevent playback.
				chapters = f.fetchChapters(e.ChaptersURL)
			}
			chapters = slices.DeleteFunc(chapters, func(c chapter) bool {
				return c.Start < 0 || (e.Item.Duration > 0 && c.Start >= float64(e.Item.Duration))
			})
			slices.SortStableFunc(chapters, func(a, b chapter) int {
				if a.Start < b.Start {
					return -1
				}
				if a.Start > b.Start {
					return 1
				}
				return 0
			})
			chapters = slices.CompactFunc(chapters, func(a, b chapter) bool { return a.Start == b.Start })
			for i := range chapters {
				if chapters[i].Title == "" {
					chapters[i].Title = fmt.Sprintf("Chapter %d", i+1)
				}
			}
			if chapters == nil {
				chapters = []chapter{}
			}
			return detail{e.Description, chapters}, nil
		}
	}
	return detail{}, errors.New("episode no longer in the podcast index")
}

func (f *Feeds) fetchChapters(raw string) []chapter {
	data, _, err := f.get(raw, 1<<20, nil)
	if err != nil {
		return nil
	}
	var doc struct {
		Chapters []struct {
			StartTime *float64
			Title     string
			TOC       *bool
		}
	}
	if json.Unmarshal(data, &doc) != nil {
		return nil
	}
	var result []chapter
	for _, entry := range doc.Chapters {
		if entry.StartTime == nil || math.IsNaN(*entry.StartTime) || *entry.StartTime < 0 || *entry.StartTime >= 365*24*3600 || (entry.TOC != nil && !*entry.TOC) {
			continue
		}
		result = append(result, chapter{plain(entry.Title, 512), *entry.StartTime})
		if len(result) >= 2048 {
			break
		}
	}
	return result
}
