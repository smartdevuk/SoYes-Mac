// Package youtube presents public, signed-out video results and short-lived
// playback sessions to the desktop's authenticated loopback interface.
package youtube

import (
	"errors"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

var videoID = regexp.MustCompile(`^[A-Za-z0-9_-]{11}$`)
var timestamp = regexp.MustCompile(`^(?:(\d{1,3})h)?(?:(\d{1,5})m)?(?:(\d{1,6})s?)?$`)
var invalid = errors.New("Enter a search or paste a YouTube video link.")

// Parse only a video identity and optional start time. Never fetch the input,
// carry tracking arguments across, or send a malformed URL as a search.
func parse(text string) (query, id string, seconds int, err error) {
	text = strings.TrimSpace(text)
	if text == "" || len(text) > 2048 || strings.ContainsAny(text, "\x00\r\n") {
		err = invalid
		return
	}
	lower := strings.ToLower(text)
	for _, h := range []string{"youtube.com/", "www.youtube.com/", "m.youtube.com/", "music.youtube.com/", "youtu.be/", "www.youtube-nocookie.com/"} {
		if strings.HasPrefix(lower, h) {
			text = "https://" + text
			break
		}
	}
	if !strings.Contains(text, "://") && !strings.HasPrefix(text, "//") &&
		!strings.HasPrefix(lower, "www.") && !strings.ContainsAny(text, `\`) && !strings.HasPrefix(lower, "javascript:") && !strings.HasPrefix(lower, "data:") {
		if utf8.RuneCountInString(text) > 300 {
			err = invalid
			return
		}
		query = text
		return
	}
	u, e := url.Parse(text)
	if e != nil || u.User != nil || (u.Scheme != "https" && u.Scheme != "http") {
		err = invalid
		return
	}
	path := strings.TrimSuffix(u.Path, "/")
	q := u.Query()
	switch strings.ToLower(u.Host) {
	case "youtu.be":
		id = strings.TrimPrefix(path, "/")
	case "www.youtube.com", "youtube.com", "m.youtube.com", "music.youtube.com", "www.youtube-nocookie.com":
		if path == "/watch" {
			id = q.Get("v")
		} else {
			for _, prefix := range []string{"/shorts/", "/live/", "/embed/"} {
				if strings.HasPrefix(path, prefix) {
					id = path[len(prefix):]
					break
				}
			}
		}
	}
	if !videoID.MatchString(id) {
		err = invalid
		return
	}
	offset := q.Get("t")
	if offset == "" {
		offset = q.Get("start")
	}
	if offset == "" {
		offset = strings.TrimPrefix(u.Fragment, "t=")
	}
	if m := timestamp.FindStringSubmatch(offset); m != nil {
		h, _ := strconv.Atoi(m[1])
		min, _ := strconv.Atoi(m[2])
		s, _ := strconv.Atoi(m[3])
		seconds = h*3600 + min*60 + s
	}
	return
}

type Hit struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Author   string `json:"author"`
	Duration string `json:"duration"`
}
type object = map[string]any

func field(o object, k string) object { v, _ := o[k].(object); return v }
func str(o object, k string) string   { v, _ := o[k].(string); return v }
func text(o object) string {
	if t := str(o, "simpleText"); t != "" {
		return t
	}
	if t := str(o, "content"); t != "" {
		return t
	}
	runs, _ := o["runs"].([]any)
	var b strings.Builder
	for _, r := range runs {
		run, _ := r.(object)
		b.WriteString(str(run, "text"))
	}
	return strings.TrimSpace(b.String())
}
func safeName(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if utf8.RuneCountInString(s) > 180 {
		return string([]rune(s)[:180]) + "…"
	}
	return s
}

// Follow only the ordered search result shelves. Ads, related searches,
// playlists and live broadcasts are not playable movie results.
func hits(root object) []Hit {
	result := make([]Hit, 0, 20)
	seen := map[string]bool{}
	var visit func(any, int)
	visit = func(raw any, depth int) {
		if depth > 16 || len(result) >= 20 {
			return
		}
		switch v := raw.(type) {
		case []any:
			for _, item := range v {
				visit(item, depth+1)
			}
		case object:
			if r := field(v, "videoRenderer"); r != nil {
				id := str(r, "videoId")
				title := safeName(text(field(r, "title")))
				by := safeName(text(field(r, "ownerText")))
				if by == "" {
					by = safeName(text(field(r, "longBylineText")))
				}
				duration := text(field(r, "lengthText"))
				if title != "" && videoID.MatchString(id) && !seen[id] && duration != "" && len(duration) < 18 {
					seen[id] = true
					result = append(result, Hit{id, title, by, duration})
				}
				return
			}
			for _, key := range []string{"contents", "twoColumnSearchResultsRenderer", "primaryContents", "sectionListRenderer", "itemSectionRenderer", "richItemRenderer", "content"} {
				if child, ok := v[key]; ok {
					visit(child, depth+1)
				}
			}
		}
	}
	visit(root, 0)
	return result
}
