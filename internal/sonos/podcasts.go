package sonos

import (
	"net/url"
	"regexp"
	"strings"

	"soyes/internal/feeds"
	"soyes/internal/model"
)

var tuneInShow = regexp.MustCompile(`^x-sonosapi-(stream|radio):p[0-9]+($|[?])`)
var episodeFile = regexp.MustCompile(`\.(mp3|m4a|aac|ogg|opus|wav|mp4|flac)$`)
var podcastFeed = regexp.MustCompile(`(\.(rss|atom|xml)|/(rss|feed))/?$`)

// A service shortcut can refer to a series rather than an episode. Only
// suggest an explicit feed lookup. Never send a Sonos URI to a directory.
func podcastHint(it *model.Item, outer, ref entry) {
	uri := strings.ToLower(it.URI)
	id := strings.ToLower(first(ref.ID, outer.ID))
	if strings.HasPrefix(id, "sq:") || strings.HasPrefix(id, "a:") || strings.HasPrefix(id, "s:") ||
		strings.HasPrefix(uri, "file:///jffs/") || strings.HasPrefix(uri, "x-rincon-playlist:") || strings.HasPrefix(uri, "x-file-cifs:") {
		return
	}
	identity := id + " " + uri
	for range 2 {
		if s, err := url.PathUnescape(identity); err == nil {
			identity = strings.ToLower(s)
		}
	}
	class := strings.ToLower(first(ref.Class, outer.Class))
	description := strings.ToLower(first(outer.Description, ref.Description))
	path, _, _ := strings.Cut(uri, "?")
	if strings.Contains(class, "episode") || strings.Contains(identity, ":episode:") ||
		strings.Contains(identity, "ondemand~playable~") || description == "podcast episode" || episodeFile.MatchString(path) {
		return
	}
	feed := first(ref.Feed, ref.FeedCaps, ref.RSS, ref.RSSCaps, outer.Feed, outer.FeedCaps, outer.RSS, outer.RSSCaps)
	proto := strings.ToLower(first(outer.resource().Protocol, ref.resource().Protocol))
	if feed == "" && (podcastFeed.MatchString(path) || strings.Contains(proto, "application/rss+xml") || strings.Contains(proto, "application/atom+xml")) {
		feed = it.URI
	}
	if feeds.PublicURL(feed) {
		it.FeedURL = feed
		it.PodcastHint = true
		return
	}
	title := strings.ToLower(it.Title)
	if title == "" || title == "untitled" || title == uri || strings.Contains(title, "://") || strings.Contains(title, "%3a%2f%2f") || strings.HasPrefix(title, "x-") {
		return
	}
	shortcut := it.URI == "" || strings.EqualFold(outer.Type, "shortcut") || strings.HasPrefix(class, "object.container")
	label := strings.Contains(description, "podcast") || description == "series" || description == "show" || strings.Contains(class, "podcast") || shortcut && strings.Contains(title, "podcast")
	it.PodcastHint = tuneInShow.MatchString(uri) || strings.Contains(identity, "spotify:show:") ||
		strings.Contains(identity, ":radio:brand:") || strings.Contains(identity, "ondemand~container~") ||
		strings.Contains(identity, ":podcast:") || label && (shortcut || !strings.HasPrefix(class, "object.item.audioitem"))
}
