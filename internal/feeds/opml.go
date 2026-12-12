package feeds

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strings"

	"soyes/internal/model"
)

func parseOPML(raw string) ([]task, error) {
	if len(raw) > 4<<20 {
		return nil, errors.New("OPML file exceeds 4 MiB")
	}
	decoder := xml.NewDecoder(strings.NewReader(strings.TrimPrefix(raw, "\ufeff")))
	var jobs []task
	seen := make(map[string]bool)
	depth := 0
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, errors.New("invalid OPML document")
		}
		switch tag := token.(type) {
		case xml.StartElement:
			depth++
			if depth > 64 {
				return nil, errors.New("OPML document is nested too deeply")
			}
			if depth == 1 && !strings.EqualFold(tag.Name.Local, "opml") {
				return nil, errors.New("expected an OPML subscriptions file")
			}
			if !strings.EqualFold(tag.Name.Local, "outline") {
				continue
			}
			feed := attribute(tag, "xmlUrl")
			if feed == "" {
				continue
			}
			if u := canonicalURL(feed); u != "" {
				feed = u
			}
			if seen[feed] {
				continue
			}
			seen[feed] = true
			if len(jobs) >= maxShows {
				return nil, fmt.Errorf("import up to %d shows per file", maxShows)
			}
			title := plain(first(attribute(tag, "title"), attribute(tag, "text")), 512)
			if title == "" || strings.Contains(title, "://") {
				title = fmt.Sprintf("Feed %d", len(jobs)+1)
			}
			jobs = append(jobs, task{url: feed, title: title})
		case xml.EndElement:
			depth--
		}
	}
	if len(jobs) == 0 {
		return nil, errors.New("no podcast feed addresses found in the OPML file")
	}
	return jobs, nil
}

type outline struct {
	Type  string `xml:"type,attr"`
	Title string `xml:"title,attr"`
	Text  string `xml:"text,attr"`
	URL   string `xml:"xmlUrl,attr"`
}

func exportOPML(shows []model.Item) (map[string]string, error) {
	doc := struct {
		XMLName xml.Name  `xml:"opml"`
		Version string    `xml:"version,attr"`
		Title   string    `xml:"head>title"`
		Feeds   []outline `xml:"body>outline"`
	}{Version: "2.0", Title: "SoYes podcasts"}
	for _, s := range shows {
		doc.Feeds = append(doc.Feeds, outline{"rss", s.Title, s.Title, s.URI})
	}
	data, err := xml.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, errors.New("could not export podcast subscriptions")
	}
	return map[string]string{"xml": xml.Header + string(data) + "\n"}, nil
}
