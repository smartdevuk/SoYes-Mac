package feeds

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"soyes/internal/model"
)

const sampleURL = "https://audio.example.org/shows/latest.xml"
const sampleRSS = `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0" xmlns:itunes="http://www.itunes.com/dtds/podcast-1.0.dtd"
 xmlns:psc="http://podlove.org/simple-chapters" xmlns:podcast="https://podcastindex.org/namespace/1.0"
 xmlns:media="http://search.yahoo.com/mrss/">
 <channel>
  <title>After Dark &amp; More</title>
  <itunes:author>Sound Dept.</itunes:author>
  <image><url>cover.png</url><title>Logo</title></image>
  <item>
   <title>The first hour</title><guid>1</guid>
   <pubDate>Sun, 6 Dec 2026 23:30:00 +0100</pubDate>
   <itunes:duration>01:00:12</itunes:duration>
   <description><![CDATA[<p>We visit the <b>countryside</b> &amp; open spaces.</p>]]></description>
   <enclosure url="/old.m4a?day=1&amp;x=2" type="audio/mp4" length="100000"/>
   <psc:chapters version="1.2">
    <psc:chapter start="00:00:12.5" title="Interview"/>
    <psc:chapter start="00:00:00" title="Intro"/>
   </psc:chapters>
  </item>
  <item>
   <title>Episode 2</title><guid>2</guid>
   <pubDate>Tue, 08 Dec 2026 09:47:00 GMT</pubDate>
   <itunes:duration>42:18</itunes:duration>
   <itunes:image href="https://images.example.org/ep2.jpg"/>
   <enclosure url="https://media.example.org/watch.mp4" type="video/mp4"/>
   <media:content url="//media.example.org/2.mp3" type="audio/mpeg"/>
   <podcast:chapters url="chapters.json" type="application/json+chapters"/>
  </item>
  <item><title>Duplicate</title><guid>1</guid><enclosure url="copy.mp3"/></item>
  <item><title>No audio</title><enclosure url="picture.png" type="image/png"/></item>
  <item><title>Private address</title><enclosure url="http://192.168.0.1/x.mp3"/></item>
 </channel>
</rss>`

const sampleAtom = `<feed xmlns="http://www.w3.org/2005/Atom">
 <title>Midnight Drive</title><author><name>The Studio</name><email>mail@example.org</email></author><logo>/logo.png</logo>
 <entry>
  <id>tag:example.org,2025:show:1</id><title>The journey</title>
  <updated>2025-03-23T20:30:00Z</updated><published>2025-02-15T14:00:00+01:00</published>
  <link rel="alternate" href="/episode/1"/>
  <link rel="enclosure" href="/media/1.mp3" type="audio/mpeg"/>
  <summary type="html">&lt;p&gt;An evening walk.&lt;/p&gt;</summary>
 </entry>
</feed>`

type transportFunc func(*http.Request) (*http.Response, error)

func (fn transportFunc) RoundTrip(r *http.Request) (*http.Response, error) { return fn(r) }
func reply(req *http.Request, status int, body string) *http.Response {
	return &http.Response{Request: req, Body: io.NopCloser(strings.NewReader(body)), StatusCode: status, Header: make(http.Header)}
}
func fake(t *testing.T, dir string, fn transportFunc) *Feeds {
	t.Helper()
	c := PublicClient(time.Second)
	c.Transport = fn
	f := open(dir, c)
	t.Cleanup(f.Close)
	return f
}
func call[T any](t *testing.T, f *Feeds, name string, payload any) T {
	t.Helper()
	b, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	v, err := f.Call(name, b)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	out, ok := v.(T)
	if !ok {
		t.Fatalf("unexpected %s result %T", name, v)
	}
	return out
}

func TestSubscriptionPreviewSearchAndCache(t *testing.T) {
	var requests atomic.Int32
	dir := t.TempDir()
	f := fake(t, dir, func(req *http.Request) (*http.Response, error) {
		switch req.URL.String() {
		case sampleURL:
			requests.Add(1)
			r := reply(req, 200, sampleRSS)
			r.Header.Set("ETag", `"001"`)
			return r, nil
		case "https://audio.example.org/shows/chapters.json":
			return reply(req, 200, `{"version":"1.2.0","chapters":[{"startTime":0,"title":"Intro"},{"startTime":20,"toc":false},{"startTime":150,"title":"Part II"},{"startTime":2700}]}`), nil
		}
		return nil, errors.New("unexpected request")
	})

	preview := call[[]model.Item](t, f, "podSearch", request{Q: sampleURL})
	if len(preview) != 1 || preview[0].Title != "After Dark & More" || preview[0].Artist != "Sound Dept." || preview[0].Track != 2 || preview[0].Art != "https://audio.example.org/shows/cover.png" {
		t.Fatalf("%+v", preview)
	}
	if got := call[[]model.Item](t, f, "podcasts", nil); len(got) != 0 || got == nil {
		t.Fatalf("preview subscribed the show: %+v", got)
	}
	sh := call[model.Item](t, f, "subscribe", request{URL: sampleURL})
	if sh != preview[0] || requests.Load() != 1 {
		t.Fatal("preview must be reusable")
	}
	list := call[page](t, f, "episodes", request{ID: sh.ID, Limit: 1})
	if list.Total != 2 || len(list.Items) != 1 {
		t.Fatal(list)
	}
	latest := list.Items[0]
	if latest.Title != "Episode 2" || latest.Duration != 2538 || latest.URI != "https://media.example.org/2.mp3" || latest.Art != "https://images.example.org/ep2.jpg" || latest.Artist != sh.Title {
		t.Fatal(latest)
	}
	external := call[detail](t, f, "episodeInfo", request{ID: latest.ID})
	if len(external.Chapters) != 2 || external.Chapters[1].Start != 150 {
		t.Fatal(external)
	}
	f.Close()

	f = fake(t, dir, func(req *http.Request) (*http.Response, error) {
		if req.Header.Get("If-None-Match") != `"001"` {
			t.Error("missing conditional request header")
		}
		if requests.Add(1) == 2 {
			return reply(req, 304, ""), nil
		}
		return reply(req, 503, "unavailable"), nil
	})
	if got := call[[]model.Item](t, f, "podcasts", nil); len(got) != 1 || got[0] != sh {
		t.Fatal(got)
	}
	unchanged := call[report](t, f, "refreshPods", nil)
	failed := call[report](t, f, "refreshPods", request{ID: sh.ID})
	if unchanged.Updated != 1 || len(failed.Failed) != 1 {
		t.Fatal(unchanged, failed)
	}
	old := call[page](t, f, "episodes", request{Q: "COUNTRYSIDE"})
	if old.Total != 1 || len(old.Items) != 1 {
		t.Fatal(old)
	}
	episode := old.Items[0]
	if episode.Duration != 3612 || episode.URI != "https://audio.example.org/old.m4a?day=1&x=2" || episode.Art != sh.Art || episode.Date != "2026-12-06T22:30:00Z" {
		t.Fatal(episode)
	}
	info := call[detail](t, f, "episodeInfo", request{ID: episode.ID})
	if info.Description != "We visit the countryside & open spaces." || len(info.Chapters) != 2 || info.Chapters[1].Start != 12.5 {
		t.Fatal(info)
	}
	call[map[string]bool](t, f, "unsubscribe", request{ID: sh.ID})
	if got := call[page](t, NewForTest(t, dir), "episodes", nil); got.Total != 0 || got.Items == nil {
		t.Fatal(got)
	}
}

func NewForTest(t *testing.T, dir string) *Feeds {
	f := New(dir)
	t.Cleanup(f.Close)
	return f
}

func TestDirectoryResults(t *testing.T) {
	f := fake(t, t.TempDir(), func(req *http.Request) (*http.Response, error) {
		q := req.URL.Query()
		switch req.URL.Hostname() {
		case "itunes.apple.com":
			if q.Get("country") != "GB" || q.Get("term") != "Night & day" || q.Get("media") != "podcast" {
				t.Error(q)
			}
			return reply(req, 200, `{"resultCount":3,"results":[{"collectionName":"Midnight Drive","artistName":"The Studio","feedUrl":"https://audio.example.org/feed","artworkUrl600":"https://img.example.org/i.jpg"},{"trackName":"Duplicate","feedUrl":"https://audio.example.org/feed"},{"trackName":"No RSS feed"}]}`), nil
		case "audio.example.org":
			return reply(req, 200, sampleAtom), nil
		case "all.api.radio-browser.info":
			return reply(req, 503, ""), nil
		case "de1.api.radio-browser.info":
			if q.Get("name") == "UK" && q.Get("countrycode") != "GB" {
				t.Error("UK station search not scoped")
			}
			if q.Get("name") == "World" && q.Has("countrycode") {
				t.Error("worldwide search constrained by country")
			}
			return reply(req, 200, `[{"name":"Public Radio","country":"United Kingdom","codec":"MP3","bitrate":128,"url":"https://example.org/playlist.m3u","url_resolved":"https://stream.example.org/live","favicon":"https://images.example.org/live.ico","tags":"radio,music"},{"name":"LAN","url":"http://10.0.0.1"},{"name":"Duplicate","url":"https://stream.example.org/live"}]`), nil
		default:
			return nil, errors.New("unexpected request")
		}
	})
	pods := call[[]model.Item](t, f, "podSearch", request{Q: "Night & day"})
	if len(pods) != 1 || pods[0].Art != "https://img.example.org/i.jpg" {
		t.Fatal(pods)
	}
	result := call[page](t, f, "episodes", request{ID: pods[0].ID})
	if len(result.Items) != 1 {
		t.Fatal(result)
	}
	ep := result.Items[0]
	if show := call[model.Item](t, f, "subscribe", request{URL: pods[0].URI}); show.Artist != "The Studio" {
		t.Fatal(show.Artist)
	}
	if ep.URI != "https://audio.example.org/media/1.mp3" || ep.Art != "https://audio.example.org/logo.png" || ep.Date != "2025-02-15T13:00:00Z" {
		t.Fatal(ep)
	}
	if info := call[detail](t, f, "episodeInfo", request{ID: ep.ID}); info.Description != "An evening walk." || info.Chapters == nil {
		t.Fatal(info)
	}
	for _, payload := range []map[string]string{{"q": "UK"}, {"q": "World", "country": ""}} {
		stations := call[[]model.Item](t, f, "stations", payload)
		if len(stations) != 1 || stations[0].URI != "https://stream.example.org/live" || stations[0].Artist != "United Kingdom · MP3 · 128 kbps" {
			t.Fatal(stations)
		}
	}
}

func TestOPMLRoundTripAndInvalidDocuments(t *testing.T) {
	const opml = `<?xml version="1.0"?><opml version="2.0"><head/><body>
		<outline text="Audio"><outline type="rss" xmlUrl="https://audio.example.org/shows/latest.xml?first=A&amp;second=B"/>
		<outline xmlURL="https://audio.example.org/shows/latest.xml?first=A&amp;second=B"/></outline>
		<outline title="Bad" xmlUrl="http://127.0.0.1/test?token=secret"/>
		<outline text="Broken" xmlUrl="https://failed.example.org/test?token=secret"/>
		</body></opml>`
	f := fake(t, t.TempDir(), func(req *http.Request) (*http.Response, error) {
		if req.URL.Hostname() == "failed.example.org" {
			return nil, errors.New("secret")
		}
		if req.URL.Hostname() != "audio.example.org" {
			t.Errorf("unexpected host %s", req.URL.Hostname())
		}
		return reply(req, 200, sampleRSS), nil
	})
	report := call[report](t, f, "importOPML", request{XML: opml})
	if report.Updated != 1 || len(report.Failed) != 2 || strings.Contains(fmt.Sprint(report.Failed), "secret") {
		t.Fatal(report)
	}
	export := call[map[string]string](t, f, "exportOPML", nil)
	jobs, err := parseOPML(export["xml"])
	if err != nil || len(jobs) != 1 || jobs[0].url != sampleURL+"?first=A&second=B" || jobs[0].title != "After Dark & More" {
		t.Fatal(jobs, err)
	}
	for _, text := range []string{"", `<html/>`, `<opml><outline>`, strings.Repeat("a", 4<<20+1)} {
		if _, err := parseOPML(text); err == nil {
			t.Error("expected invalid OPML error")
		}
	}
}

func TestUnsubscribeDuringRefresh(t *testing.T) {
	started, release := make(chan struct{}), make(chan struct{})
	f := fake(t, t.TempDir(), func(req *http.Request) (*http.Response, error) {
		if req.Header.Get("If-None-Match") != "" {
			close(started)
			<-release
		}
		r := reply(req, 200, sampleRSS)
		r.Header.Set("ETag", "v1")
		return r, nil
	})
	sh := call[model.Item](t, f, "subscribe", request{URL: sampleURL})
	done := make(chan struct{})
	go func() { defer close(done); f.refresh("", false) }()
	<-started
	call[map[string]bool](t, f, "unsubscribe", request{ID: sh.ID})
	close(release)
	<-done
	if len(f.list()) != 0 {
		t.Error("refresh restored deleted show")
	}
}

func TestPublicFetchAndParserBounds(t *testing.T) {
	for _, raw := range []string{"http://127.0.0.1/", "http://127.1/", "http://localhost/", "https://host.local/", "http://intranet/", "http://[::ffff:10.0.0.1]/", "http://[fe80::1]/", "http://[::1]/", "http://100.64.1.1/", "http://169.254.169.254/", "https://user:pass@audio.example.org", "file:///tmp/example", "https://example.org:99999"} {
		if PublicURL(raw) {
			t.Errorf("unexpected public URL %s", raw)
		}
	}
	for _, raw := range []string{sampleURL, "https://1.1.1.1/", "https://[2606:4700:4700::1111]/", "http://media.example.org:8000/play"} {
		if !PublicURL(raw) {
			t.Errorf("unexpected URL rejection %s", raw)
		}
	}
	f := fake(t, t.TempDir(), func(req *http.Request) (*http.Response, error) {
		if req.URL.Path == "/redirect" {
			r := reply(req, 302, "")
			r.Header.Set("Location", "http://192.168.0.1/")
			return r, nil
		}
		return reply(req, 200, "truncated"), nil
	})
	if _, _, err := f.get("https://example.org/redirect", 100, nil); !errors.Is(err, errPublicURL) {
		t.Fatal(err)
	}
	if _, _, err := f.get(sampleURL, 8, nil); err == nil {
		t.Error("expected size rejection")
	}
	base, _ := url.Parse(sampleURL)
	for _, raw := range []string{`<html></html>`, `<rss><channel>`, `<rss><channel/></rss>`, `<rss>` + strings.Repeat("<x>", 65)} {
		if _, err := parseFeed(sampleURL, base, []byte(raw)); err == nil {
			t.Error("invalid feed accepted")
		}
	}
}

func TestLongArchivePagination(t *testing.T) {
	var feed strings.Builder
	feed.WriteString("<rss><channel><title>Archive</title>")
	for i := 0; i < 1200; i++ {
		fmt.Fprintf(&feed, `<item><title>Old episode %04d</title><enclosure url="/%d.mp3"/></item>`, i, i)
	}
	feed.WriteString("</channel></rss>")
	f := fake(t, t.TempDir(), func(req *http.Request) (*http.Response, error) {
		return reply(req, 200, feed.String()), nil
	})
	call[model.Item](t, f, "subscribe", request{URL: sampleURL})
	result := call[page](t, f, "episodes", request{Offset: 1195, Limit: 15})
	if result.Total != 1200 || len(result.Items) != 5 || result.Items[4].Title != "Old episode 1199" {
		t.Fatal(result.Total, len(result.Items))
	}
	if got := call[page](t, f, "episodes", request{Q: "1199"}); got.Total != 1 {
		t.Error(got.Total)
	}
}
