package sonos

import (
	"encoding/xml"
	"errors"
	"net/url"
	"path"
	"regexp"
	"strings"

	"soyes/internal/model"
)

// Resource metadata in a favourite is itself an escaped DIDL document. Keep
// this opaque when sending it back so service-specific tokens survive.
const didlStart = `<DIDL-Lite xmlns="urn:schemas-upnp-org:metadata-1-0/DIDL-Lite/" xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:upnp="urn:schemas-upnp-org:metadata-1-0/upnp/" xmlns:r="urn:schemas-rinconnetworks-com:metadata-1-0/">`
const descStart = `<desc id="cdudn" nameSpace="urn:schemas-rinconnetworks-com:metadata-1-0/">`

type entry struct {
	XMLName     xml.Name
	ID          string     `xml:"id,attr"`
	Parent      string     `xml:"parentID,attr"`
	Title       string     `xml:"title"`
	Artist      string     `xml:"artist"`
	Creator     string     `xml:"creator"`
	Description string     `xml:"description"`
	Album       string     `xml:"album"`
	Genre       string     `xml:"genre"`
	Class       string     `xml:"class"`
	Art         string     `xml:"albumArtURI"`
	Stream      string     `xml:"streamContent"`
	Meta        string     `xml:"resMD"`
	Feed        string     `xml:"feedUrl"`
	FeedCaps    string     `xml:"feedURL"`
	RSS         string     `xml:"rssUrl"`
	RSSCaps     string     `xml:"rssURL"`
	Type        string     `xml:"type"`
	Resources   []resource `xml:"res"`
	Inner       string     `xml:",innerxml"`
}
type resource struct {
	URI      string `xml:",chardata"`
	Duration string `xml:"duration,attr"`
	Protocol string `xml:"protocolInfo,attr"`
}

func (e entry) resource() resource {
	if len(e.Resources) > 0 {
		return e.Resources[0]
	}
	return resource{}
}

func parseDIDL(data string) ([]entry, error) {
	var document struct {
		Entries []entry `xml:",any"`
	}
	if err := xml.Unmarshal([]byte(data), &document); err != nil {
		return nil, err
	}
	out := []entry{}
	for _, v := range document.Entries {
		if v.XMLName.Local == "item" || v.XMLName.Local == "container" {
			out = append(out, v)
		}
	}
	return out, nil
}
func firstEntry(data string) entry {
	if strings.HasPrefix(strings.TrimSpace(data), "<") {
		rows, _ := parseDIDL(data)
		if len(rows) > 0 {
			return rows[0]
		}
	}
	return entry{}
}

func artwork(ip, link string) string {
	if strings.HasPrefix(link, "/") && !strings.HasPrefix(link, "//") && privateIP(ip) {
		return "http://" + ip + ":1400" + link
	}
	u, err := url.Parse(link)
	if err == nil && u.Hostname() != "" && u.User == nil && (u.Scheme == "http" || u.Scheme == "https") {
		return link
	}
	return ""
}

func radio(uri string) bool {
	return strings.HasPrefix(uri, "hls-radio:") || strings.HasPrefix(uri, "x-rincon-mp3radio:") || strings.HasPrefix(uri, "x-sonosapi-stream:") || strings.HasPrefix(uri, "x-sonosapi-radio:")
}

func (e entry) item(ip, object string) model.Item {
	child := firstEntry(e.Meta)
	r := e.resource()
	uri := first(r.URI, child.resource().URI)
	item := model.Item{
		ID: e.ID, URI: uri, Title: first(e.Title, child.Title, "Untitled"),
		Artist: first(e.Creator, e.Artist, child.Creator, child.Artist, e.Description),
		Album:  first(e.Album, child.Album), Genre: first(e.Genre, child.Genre),
		Art: artwork(ip, first(e.Art, child.Art)), Kind: "track", Meta: e.Meta,
		Duration: seconds(first(r.Duration, child.resource().Duration)),
	}
	switch {
	case object == "R:0/0" || object == "R:0/1" || strings.Contains(e.Class+child.Class, "audioBroadcast") || radio(uri):
		item.Kind = "radio"
	case object == "SQ:" || strings.HasPrefix(e.ID, "SQ:") && !strings.Contains(e.ID, "/") || strings.Contains(e.Class, "playlistContainer"):
		item.Kind = "playlist"
		item.Container = true
	case e.XMLName.Local == "container":
		item.Kind = "folder"
		item.Container = true
	case object == "FV:2":
		item.Kind = "favorite"
	}
	// Q:0 wrappers are transient. A queue item played again gets new metadata.
	if object != "Q:0" && object != "FV:2" && item.Meta == "" && e.Inner != "" && uri != "" && item.Kind != "radio" {
		tag := e.XMLName.Local
		item.Meta = didlStart + "<" + tag + ` id="` + escape(e.ID) + `" parentID="` + escape(e.Parent) + `" restricted="true">` + e.Inner + "</" + tag + "></DIDL-Lite>"
	}
	if item.Kind == "playlist" && uri == "" && strings.HasPrefix(item.ID, "SQ:") {
		item.URI = "file:///jffs/settings/savedqueues.rsq#" + strings.TrimPrefix(item.ID, "SQ:")
	}
	if object == "FV:2" || object == "R:0/1" {
		podcastHint(&item, e, child)
	}
	return item
}

func audioMIME(uri string) string {
	u, _ := url.Parse(uri)
	if u == nil {
		return "audio/mpeg"
	}
	switch strings.ToLower(path.Ext(u.Path)) {
	case ".m4a", ".mp4", ".m4b", ".alac":
		return "audio/mp4"
	case ".aac":
		return "audio/aac"
	case ".flac":
		return "audio/flac"
	case ".wav":
		return "audio/wav"
	case ".ogg", ".oga", ".opus":
		return "audio/ogg"
	case ".aif", ".aiff":
		return "audio/aiff"
	case ".wma":
		return "audio/x-ms-wma"
	}
	return "audio/mpeg"
}

func protocol(uri string) string {
	if strings.HasPrefix(uri, "file:///jffs/settings/savedqueues.rsq#") {
		return "file:*:audio/mpegurl:*"
	}
	if strings.HasPrefix(uri, "x-file-cifs:") {
		return "x-file-cifs:*:" + audioMIME(uri) + ":*"
	}
	return "http-get:*:" + audioMIME(uri) + ":*"
}

func makeMeta(item model.Item) string {
	if item.Meta != "" {
		return item.Meta
	}
	name := escape(first(item.Title, "SoYes"))
	if item.Kind == "radio" || radio(item.URI) {
		return didlStart + `<item id="R:0/0/0" parentID="R:0/0" restricted="true"><dc:title>` + name + `</dc:title><upnp:class>object.item.audioItem.audioBroadcast</upnp:class>` + descStart + "SA_RINCON65031_</desc></item></DIDL-Lite>"
	}
	var art, duration string
	if safe := artwork("", item.Art); safe != "" {
		art = "<upnp:albumArtURI>" + escape(safe) + "</upnp:albumArtURI>"
	}
	if item.Duration > 0 {
		duration = ` duration="` + clock(item.Duration) + `"`
	}
	class := "object.item.audioItem.musicTrack"
	if item.Kind == "playlist" {
		class = "object.container.playlistContainer"
	}
	return didlStart + `<item id="` + escape(first(item.ID, "1")) + `" parentID="0" restricted="true"><dc:title>` + name +
		"</dc:title><dc:creator>" + escape(item.Artist) + "</dc:creator><upnp:album>" + escape(item.Album) + "</upnp:album>" +
		art + "<upnp:class>" + class + `</upnp:class><res protocolInfo="` + protocol(item.URI) + `"` + duration + ">" + escape(item.URI) + "</res>" +
		descStart + "RINCON_AssociatedZPUDN</desc></item></DIDL-Lite>"
}

func validateItem(item model.Item) error {
	s := item.URI
	if s == "" || len(s) > 65536 || strings.ContainsAny(s, "\r\n\x00") {
		return errors.New("this item has no playable address")
	}
	switch {
	case strings.HasPrefix(s, "https://"), strings.HasPrefix(s, "http://"):
		u, err := url.Parse(s)
		if err != nil || u.User != nil || u.Hostname() == "" {
			return errors.New("invalid stream address")
		}
	case strings.HasPrefix(s, "x-file-cifs:"), strings.HasPrefix(s, "x-sonos"), strings.HasPrefix(s, "x-rincon-"), strings.HasPrefix(s, "file:///jffs/settings/savedqueues.rsq#"), strings.HasPrefix(s, "aac:"), strings.HasPrefix(s, "hls-static:"), strings.HasPrefix(s, "hls-radio:"), strings.HasPrefix(s, "smb:"):
	default:
		return errors.New("unsupported Sonos media address")
	}
	return nil
}

var favoriteID = regexp.MustCompile(`^FV:2/[0-9]+$`)
var artElement = regexp.MustCompile(`(?s)<upnp:albumArtURI>.*?</upnp:albumArtURI>`)

func (c *Controller) saveFavorite(ip string, it model.Item) (any, error) {
	if first(it.Title) == "" {
		return nil, errors.New("a favourite needs a title")
	}
	if err := validateItem(it); err != nil {
		return nil, err
	}
	metadata := makeMeta(it)
	proto := first(firstEntry(metadata).resource().Protocol, protocol(it.URI))
	var b strings.Builder
	b.WriteString(didlStart + `<item id="" parentID="FV:2" restricted="false"><dc:title>` + escape(it.Title) + "</dc:title>")
	b.WriteString(`<upnp:class>object.itemobject.item.sonos-favorite</upnp:class><r:ordinal>0</r:ordinal><res protocolInfo="` + escape(proto) + `">` + escape(it.URI) + "</res><r:type>instantPlay</r:type>")
	if safe := artwork("", it.Art); safe != "" {
		b.WriteString("<upnp:albumArtURI>" + escape(safe) + "</upnp:albumArtURI>")
	}
	if it.Artist != "" {
		b.WriteString("<r:description>" + escape(it.Artist) + "</r:description>")
	}
	b.WriteString("<r:resMD>" + escape(artElement.ReplaceAllString(metadata, "")) + "</r:resMD></item></DIDL-Lite>")
	res, err := c.soap(ip, directory, "CreateObject", "ContainerID", "FV:2", "Elements", b.String())
	var fault *Fault
	if errors.As(err, &fault) {
		switch fault.Code {
		case "803":
			return nil, errors.New("already in Sonos favourites")
		case "805":
			return nil, errors.New("Sonos favourites are full")
		}
	}
	if err != nil {
		return nil, err
	}
	return map[string]string{"object": res["ObjectID"]}, nil
}
func (c *Controller) removeFavorite(ip, id string) error {
	if !favoriteID.MatchString(id) {
		return errors.New("choose a Sonos favourite to remove")
	}
	_, err := c.soap(ip, directory, "DestroyObject", "ObjectID", id)
	return err
}
