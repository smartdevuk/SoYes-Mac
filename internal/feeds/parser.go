package feeds

import (
	"bytes"
	"crypto/sha256"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"io"
	"math"
	"net/mail"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"soyes/internal/model"
)

type chapter struct {
	Title string  `json:"title"`
	Start float64 `json:"start"`
}

type episode struct {
	Item        model.Item `json:"item"`
	Description string     `json:"description,omitempty"`
	Chapters    []chapter  `json:"chapters,omitempty"`
	ChaptersURL string     `json:"chaptersUrl,omitempty"`
}

type show struct {
	Item     model.Item `json:"item"`
	Episodes []episode  `json:"episodes"`
	Checked  time.Time  `json:"checked"`
	Modified string     `json:"modified,omitempty"`
	ETag     string     `json:"etag,omitempty"`
}

func hashID(kind, raw string) string {
	h := sha256.Sum256([]byte(raw))
	return fmt.Sprintf("%s-%x", kind, h[:16])
}

func canonicalURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if !PublicURL(raw) {
		return ""
	}
	u, _ := url.Parse(raw)
	u.Fragment = ""
	u.Host = strings.ToLower(u.Host)
	return u.String()
}

func resolve(base *url.URL, raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || len(raw) > 8192 {
		return ""
	}
	u, err := base.Parse(raw)
	if err != nil {
		return ""
	}
	return canonicalURL(u.String())
}

func first(values ...string) string {
	for _, s := range values {
		if v := strings.TrimSpace(s); v != "" {
			return v
		}
	}
	return ""
}

var htmlTag = regexp.MustCompile(`</?[a-zA-Z!][^>]*>`)

func plain(raw string, maxBytes int) string {
	plain := strings.Join(strings.Fields(html.UnescapeString(htmlTag.ReplaceAllString(raw, " "))), " ")
	if len(plain) > maxBytes {
		for maxBytes > 0 && !utf8.RuneStart(plain[maxBytes]) {
			maxBytes--
		}
		plain = plain[:maxBytes] + "…"
	}
	return plain
}

func seconds(raw string) float64 {
	parts := strings.Split(strings.TrimSpace(raw), ":")
	if len(parts) > 3 {
		return -1
	}
	var total float64
	for _, part := range parts {
		n, err := strconv.ParseFloat(part, 64)
		if err != nil || math.IsNaN(n) || n < 0 {
			return -1
		}
		total = total*60 + n
	}
	if total >= 365*24*3600 {
		return -1
	}
	return total
}

func date(raw string) string {
	raw = strings.TrimSpace(raw)
	if t, err := mail.ParseDate(raw); err == nil {
		return t.UTC().Format(time.RFC3339)
	}
	for _, layout := range []string{time.RFC3339, time.DateTime, time.DateOnly, "Mon, 2 Jan 2006 15:04:05", "02 Jan 2006"} {
		if t, err := time.Parse(layout, raw); err == nil {
			return t.UTC().Format(time.RFC3339)
		}
	}
	return ""
}

func attribute(tag xml.StartElement, name string) string {
	for _, a := range tag.Attr {
		if strings.EqualFold(a.Name.Local, name) {
			return strings.TrimSpace(a.Value)
		}
	}
	return ""
}

func audioScore(mime, raw string) int {
	mime = strings.ToLower(strings.TrimSpace(strings.Split(mime, ";")[0]))
	switch mime {
	case "audio/mpeg", "audio/mp3":
		return 4
	case "audio/mp4", "audio/x-m4a", "audio/aac", "audio/m4a":
		return 3
	case "application/octet-stream", "binary/octet-stream", "":
		u, err := url.Parse(raw)
		if err != nil {
			return 0
		}
		switch strings.ToLower(path.Ext(u.Path)) {
		case ".mp3", ".m4a", ".aac", ".ogg", ".flac", ".wav", ".opus":
			return 2
		case ".jpg", ".jpeg", ".png", ".webp", ".mp4", ".mov", ".pdf", ".html":
			return 0
		}
		return 1 // untitled redirect endpoint
	default:
		if strings.HasPrefix(mime, "audio/") {
			return 2
		}
		return 0
	}
}

type feedEntry struct {
	title, author, art, date, guid, desc, audio, chaptersURL string
	duration, score                                          int
	chapters                                                 []chapter
}

func (e *feedEntry) attrs(base *url.URL, tag xml.StartElement) {
	name := strings.ToLower(tag.Name.Local)
	switch name {
	case "image", "thumbnail":
		art := resolve(base, first(attribute(tag, "href"), attribute(tag, "url")))
		if art != "" && (name == "image" || e.art == "") {
			e.art = art
		}
	case "enclosure", "content", "link", "source":
		if name == "link" && !strings.EqualFold(attribute(tag, "rel"), "enclosure") {
			return
		}
		raw := resolve(base, first(attribute(tag, "url"), attribute(tag, "href"), attribute(tag, "uri")))
		if raw == "" {
			return
		}
		typ := attribute(tag, "type")
		medium := strings.ToLower(attribute(tag, "medium"))
		if strings.HasPrefix(strings.ToLower(typ), "image/") || medium == "image" {
			e.art = first(e.art, raw)
			return
		}
		if medium != "" && medium != "audio" {
			return
		}
		if score := audioScore(typ, raw); score > e.score {
			e.audio, e.score = raw, score
			if e.duration == 0 {
				e.duration = max(0, int(seconds(attribute(tag, "duration"))))
			}
		}
	case "chapters":
		e.chaptersURL = first(resolve(base, attribute(tag, "url")), e.chaptersURL)
	case "chapter":
		start := seconds(attribute(tag, "start"))
		if start >= 0 && len(e.chapters) < 2048 {
			e.chapters = append(e.chapters, chapter{plain(attribute(tag, "title"), 512), start})
		}
	}
}

func (e *feedEntry) text(base *url.URL, name, raw string) {
	switch name {
	case "title":
		e.title = first(e.title, plain(raw, 1024))
	case "author", "name", "creator":
		e.author = first(e.author, plain(raw, 512))
	case "duration":
		if d := seconds(raw); d > 0 {
			e.duration = int(math.Round(d))
		}
	case "description", "encoded", "summary", "content":
		if len(raw) > len(e.desc) {
			e.desc = plain(raw, 4096)
		}
	case "guid", "id":
		e.guid = first(e.guid, strings.TrimSpace(raw))
	case "pubdate", "published":
		e.date = first(date(raw), e.date)
	case "updated", "date":
		e.date = first(e.date, date(raw))
	case "url", "logo", "icon", "image":
		e.art = first(e.art, resolve(base, raw))
	}
}

func (e *feedEntry) toEpisode(feedID string) episode {
	id := hashID("episode", feedID+"\n"+first(e.guid, e.audio))
	return episode{
		Item: model.Item{
			ID: id, Kind: "episode", URI: e.audio, Title: first(e.title, e.date, "Untitled episode"),
			Art: e.art, Date: e.date, Duration: e.duration,
		},
		Description: e.desc, Chapters: e.chapters, ChaptersURL: e.chaptersURL,
	}
}

var errInvalidFeed = errors.New("expected an RSS or Atom podcast feed, not a web page")

// Read records as they arrive. Only selected fields are retained and depth,
// record count and long text fields are bounded even for untrusted feed XML.
func parseFeed(raw string, base *url.URL, data []byte) (*show, error) {
	d := xml.NewDecoder(bytes.NewReader(bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf})))
	d.Entity = map[string]string{"nbsp": " ", "rsquo": "’", "ldquo": "“", "rdquo": "”", "hellip": "…", "amp": "&"}
	showID := hashID("podcast", raw)
	s := &show{Item: model.Item{ID: showID, Kind: "podcast", Container: true, URI: raw}}
	seen := make(map[string]bool)
	var channel, current feedEntry
	active := &channel
	var stack []string
	var capture strings.Builder
	var root, field string
	var itemDepth, fieldDepth, records int
	for {
		tok, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, errors.New("could not read the podcast XML")
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if len(stack) >= 64 {
				return nil, errors.New("feed XML is nested too deeply")
			}
			name := strings.ToLower(t.Name.Local)
			parent := ""
			if len(stack) > 0 {
				parent = stack[len(stack)-1]
			}
			stack = append(stack, name)
			depth := len(stack)
			if depth == 1 {
				if root != "" || (name != "rss" && name != "feed" && name != "rdf") {
					return nil, errInvalidFeed
				}
				root = name
			}
			if fieldDepth != 0 {
				continue
			}
			if itemDepth == 0 && ((name == "item" && (parent == "channel" || parent == "rdf")) || (name == "entry" && parent == "feed")) {
				records++
				if records > 25000 {
					return nil, errors.New("feed contains over 25,000 entries")
				}
				itemDepth = depth
				current = feedEntry{}
				active = &current
			}
			direct := (itemDepth != 0 && depth == itemDepth+1) || (itemDepth == 0 && (parent == "channel" || parent == "feed"))
			if direct || parent == "group" || parent == "chapters" || parent == "alternateenclosure" {
				active.attrs(base, t)
			}
			if !direct && !(name == "url" && parent == "image") && !(name == "name" && parent == "author") {
				continue
			}
			switch name {
			case "title", "author", "name", "creator", "duration", "description", "encoded", "content", "summary", "guid", "id", "pubdate", "published", "updated", "date", "url", "logo", "icon":
				field, fieldDepth = name, depth
				capture.Reset()
			}
		case xml.CharData:
			// Atom authors may include an email address and a web page.
			// Only display the name. RSS normally has plain text here.
			if field == "author" && len(stack) > fieldDepth && stack[len(stack)-1] != "name" {
				continue
			}
			if fieldDepth != 0 && capture.Len() < 32768 {
				capture.Write(t[:min(len(t), 32768-capture.Len())])
			}
		case xml.EndElement:
			if fieldDepth == len(stack) {
				active.text(base, field, strings.ToValidUTF8(capture.String(), ""))
				fieldDepth = 0
			}
			if itemDepth == len(stack) {
				if current.audio != "" {
					ep := current.toEpisode(showID)
					if !seen[ep.Item.ID] {
						seen[ep.Item.ID] = true
						s.Episodes = append(s.Episodes, ep)
					}
				}
				itemDepth = 0
				active = &channel
			}
			stack = stack[:len(stack)-1]
		}
	}
	if root == "" {
		return nil, errInvalidFeed
	}
	if len(s.Episodes) == 0 {
		return nil, errors.New("feed contains no public audio enclosures")
	}
	s.Item.Title, s.Item.Art, s.Item.Artist = first(channel.title, base.Hostname()), channel.art, channel.author
	slices.SortStableFunc(s.Episodes, func(a, b episode) int { return strings.Compare(b.Item.Date, a.Item.Date) })
	s.Item.Track, s.Item.Date = len(s.Episodes), s.Episodes[0].Item.Date
	return s, nil
}
