package youtube

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// The unofficial interface can change. Keep its profiles here, separate
// from the movie player. No account, page scripts or embedded player.
const webVersion = "2.20260903.01.00"
const playerUA = "com.google.visionos.youtube/1.02 (RealityDevice17,1; U; CPU visionOS 26_5 like Mac OS X; GB)"
const api = "https://www.youtube.com/youtubei/v1/"

var unavailable = errors.New("YouTube didn’t respond. Check your connection and try again.")
var unsupported = errors.New("This video has no supported public MP4 stream. Try a different video.")
var restricted = errors.New("YouTube needs a sign-in for this video or connection. SoYes plays public videos signed out.")
var rateLimited = errors.New("YouTube has paused requests from this connection. Try again later.")

type Client struct {
	mu        sync.Mutex
	opening   chan struct{}
	verified  *guest // only accessed by the active lookup
	now       *session
	transport http.RoundTripper // optional deterministic transport for tests
}
type Result struct {
	Videos []Hit  `json:"videos,omitempty"`
	Movie  *Movie `json:"movie,omitempty"`
}
type Movie struct {
	ID      string `json:"id"`
	Key     string `json:"key"`
	Name    string `json:"name"`
	Author  string `json:"author"`
	Quality string `json:"quality"`
	Start   int    `json:"start"`
}
type guest struct {
	id      string
	until   time.Time
	refused atomic.Bool
}

type session struct {
	guest        *guest
	key          string
	video, audio track
	until        time.Time
	ctx          context.Context
	cancel       context.CancelFunc
}

func nonce(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

func (c *Client) post(ctx context.Context, method, visitor string, body object, out any) error {
	client := object{"clientName": "WEB", "clientVersion": webVersion, "hl": "en", "gl": "GB"}
	if method == "player" {
		client = object{"clientName": "VISIONOS", "clientVersion": "1.02", "hl": "en", "gl": "GB", "deviceMake": "Apple", "deviceModel": "RealityDevice17,1", "osName": "visionOS", "osVersion": "26.5.23O471", "platform": "MOBILE", "clientScreen": "WATCH", "utcOffsetMinutes": 0}
	}
	if visitor != "" {
		client["visitorData"] = visitor
	}
	body["context"] = object{"client": client}
	b, err := json.Marshal(body)
	if err != nil {
		return invalid
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, api+method+"?prettyPrint=false", bytes.NewReader(b))
	if err != nil {
		return unavailable
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "SoYes/3.5")
	if method == "player" {
		req.Header.Set("User-Agent", playerUA)
		req.Header.Set("X-YouTube-Client-Name", "101")
		req.Header.Set("X-YouTube-Client-Version", "1.02")
	}
	if visitor != "" {
		req.Header.Set("X-Goog-Visitor-Id", visitor)
	}
	cli := http.Client{Transport: c.transport, Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, e := cli.Do(req)
	if e != nil {
		return unavailable
	}
	defer res.Body.Close()
	if res.StatusCode == 429 {
		return rateLimited
	}
	if res.StatusCode == 403 {
		return restricted
	}
	if res.StatusCode != 200 {
		return unavailable
	}
	const limit = 6 << 20
	data, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil || len(data) > limit || json.Unmarshal(data, out) != nil {
		return unavailable
	}
	return nil
}

// A successful search does not establish that the visitor can play media.
// Only cache a playback session once both tracks have served real ranges.
func (c *Client) begin(ctx context.Context) (*guest, error) {
	var data object
	if e := c.post(ctx, "visitor_id", "", object{}, &data); e != nil {
		return nil, e
	}
	id := str(field(data, "responseContext"), "visitorData")
	if len(id) == 0 || len(id) > 4096 {
		return nil, unavailable
	}
	for _, ch := range id {
		if ch < 33 || ch > 126 {
			return nil, unavailable
		}
	}
	// The visitor response escapes Base64 padding. The player expects
	// the raw value in both places. Form decoding would corrupt '+'.
	id = strings.ReplaceAll(strings.ReplaceAll(id, "%3D", "="), "%3d", "=")
	return &guest{id: id, until: time.Now().Add(4 * time.Hour)}, nil
}

func (c *Client) Lookup(ctx context.Context, input string) (Result, error) {
	query, id, seconds, e := parse(input)
	if e != nil {
		return Result{}, e
	}
	if id == "" {
		var data object
		e = c.post(ctx, "search", "", object{"query": query, "params": "EgIQAQ%3D%3D"}, &data)
		if e != nil {
			return Result{}, e
		}
		if field(data, "contents") == nil {
			return Result{}, unavailable
		}
		return Result{Videos: hits(data)}, nil
	}

	// Serialize opening, without locking out searches, close or media
	// requests. A cancelled opener should not cost a second network call.
	c.mu.Lock()
	if c.opening == nil {
		c.opening = make(chan struct{}, 1)
	}
	gate := c.opening
	c.mu.Unlock()
	select {
	case gate <- struct{}{}:
		defer func() { <-gate }()
	case <-ctx.Done():
		return Result{}, unavailable
	}
	if ctx.Err() != nil {
		return Result{}, unavailable
	}
	g := c.verified
	if g == nil || g.refused.Load() || !time.Now().Before(g.until) {
		c.verified = nil
		g, e = c.begin(ctx)
		if e != nil {
			return Result{}, e
		}
	}
	// Only a refused media range following an OK player response can
	// cause a single re-resolution. Never retry restrictions or 429s.
	result, e := c.open(ctx, g, id, seconds)
	if !errors.Is(e, streamUnavailable) || ctx.Err() != nil {
		return result, e
	}
	next, err := c.begin(ctx)
	if err != nil {
		return Result{}, err
	}
	if next.id == g.id {
		return Result{}, streamUnavailable
	}
	return c.open(ctx, next, id, seconds)
}

func (c *Client) open(ctx context.Context, g *guest, id string, seconds int) (Result, error) {
	var data player
	if e := c.post(ctx, "player", g.id, object{"videoId": id, "contentPlaybackNonce": nonce(12), "t": nonce(9)}, &data); e != nil {
		return Result{}, e
	}
	if data.PlayabilityStatus.Status == "LOGIN_REQUIRED" {
		return Result{}, restricted
	}
	if data.PlayabilityStatus.Status != "OK" {
		return Result{}, errors.New("YouTube cannot play this video here. Try another public video.")
	}
	if data.VideoDetails.IsLive {
		return Result{}, errors.New("Live broadcasts don’t have a fixed timeline. Choose a recorded video.")
	}
	if data.VideoDetails.VideoID != id {
		return Result{}, unsupported
	}
	video, audio, err := data.selectTracks()
	if err != nil {
		return Result{}, err
	}
	if seconds >= video.duration/1000 {
		seconds = 0
	}
	s := &session{guest: g, key: nonce(24), video: video, audio: audio, until: time.Now().Add(5 * time.Hour)}
	if expiration, _ := strconv.Atoi(data.StreamingData.ExpiresInSeconds); expiration > 0 && expiration < 5*3600 {
		s.until = time.Now().Add(time.Duration(expiration) * time.Second)
	}
	if err := probe(ctx, c.transport, s); err != nil {
		if g.refused.Load() {
			c.verified = nil
		}
		return Result{}, err
	}
	if ctx.Err() != nil {
		return Result{}, unavailable
	}
	c.verified = g
	s.ctx, s.cancel = context.WithCancel(context.Background())
	c.mu.Lock()
	if c.now != nil {
		c.now.cancel()
	}
	c.now = s
	c.mu.Unlock()
	return Result{Movie: &Movie{ID: id, Key: s.key, Name: safeName(data.VideoDetails.Title), Author: safeName(data.VideoDetails.Author), Quality: video.label, Start: seconds}}, nil
}

// A late close from an old player must never stop the current one.
func (c *Client) Close(key string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.now != nil && c.now.key == key {
		c.now.cancel()
		c.now = nil
	}
}

type player struct {
	VideoDetails struct {
		VideoID, Title, Author string
		IsLive                 bool
	}
	PlayabilityStatus struct{ Status string }
	StreamingData     struct {
		AdaptiveFormats, Formats []format
		ExpiresInSeconds         string
	}
}
type format struct {
	URL, MimeType, ContentLength, ApproxDurationMs, QualityLabel, AudioQuality string
	Height, Width, Bitrate, AudioChannels                                      int
	IsDrc                                                                      bool
	AudioTrack                                                                 struct {
		AudioIsDefault  bool
		ID, DisplayName string
	}
	DRMFeatures []json.RawMessage `json:"drmFamilies"`
}
type track struct {
	address, kind, label string
	size                 int64
	duration             int
}

func trusted(u *url.URL) bool {
	return u != nil && u.Scheme == "https" && u.User == nil && u.Port() == "" && strings.HasSuffix(strings.ToLower(u.Host), ".googlevideo.com") && u.Path == "/videoplayback" && u.Fragment == ""
}
func (f format) media(kind string) (track, bool) {
	u, err := url.Parse(f.URL)
	size, e1 := strconv.ParseInt(f.ContentLength, 10, 64)
	duration, e2 := strconv.Atoi(f.ApproxDurationMs)
	if err != nil || !trusted(u) || e1 != nil || e2 != nil || size <= 0 || size > 64<<30 || duration <= 0 || duration > 24*3600*1000 || len(f.DRMFeatures) > 0 {
		return track{}, false
	}
	return track{f.URL, kind, f.QualityLabel, size, duration}, true
}
func (p player) selectTracks() (track, track, error) {
	var video, audio track
	bestHeight, bestAudio := 0, 0
	for _, f := range p.StreamingData.AdaptiveFormats {
		if strings.HasPrefix(f.MimeType, "video/mp4;") && strings.Contains(f.MimeType, "avc1.") && f.Height > bestHeight && f.Height <= 1920 && min(f.Width, f.Height) <= 1080 && f.Width <= 1920 {
			if t, ok := f.media("video/mp4"); ok {
				video = t
				bestHeight = f.Height
			}
		}
		if strings.HasPrefix(f.MimeType, "audio/mp4;") && strings.Contains(f.MimeType, "mp4a.40.") && f.AudioChannels <= 2 {
			score := 1 + min(1_000_000, f.Bitrate)
			if f.AudioTrack.AudioIsDefault {
				score += 4_000_000
			}
			if f.AudioTrack.ID == "" {
				score += 2_000_000
			}
			if !f.IsDrc {
				score += 1_000_000
			}
			if score > bestAudio {
				if t, ok := f.media("audio/mp4"); ok {
					audio = t
					bestAudio = score
				}
			}
		}
	}
	if bestHeight > 0 && bestAudio > 0 && video.duration < audio.duration+2000 && audio.duration < video.duration+2000 {
		return video, audio, nil
	}
	// Some older encodes have a single MP4 containing both tracks.
	for _, f := range p.StreamingData.Formats {
		if strings.HasPrefix(f.MimeType, "video/mp4;") && strings.Contains(f.MimeType, "avc1.") && strings.Contains(f.MimeType, "mp4a.40.") {
			if t, ok := f.media("video/mp4"); ok {
				return t, t, nil
			}
		}
	}
	return track{}, track{}, unsupported
}
