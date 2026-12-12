package sonos

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"soyes/internal/model"
)

// Use real HTTP requests with their original Host headers, routed only to
// loopback. This covers paths, SOAPAction headers, XML nesting and escaping.
type soapCall struct {
	host, action string
	fields       map[string]string
}

func simulator(t *testing.T, resolve func(soapCall) string) *Controller {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ns, action, _ := strings.Cut(strings.Trim(r.Header.Get("SOAPAction"), `"`), "#")
		path := "/MediaRenderer/"
		if strings.Contains(ns, "ZoneGroupTopology") {
			path = "/"
		} else if strings.Contains(ns, "ContentDirectory") {
			path = "/MediaServer/"
		}
		service := strings.TrimSuffix(strings.TrimPrefix(ns, "urn:schemas-upnp-org:service:"), ":1")
		if r.Method != "POST" || r.URL.Path != path+service+"/Control" || !strings.HasSuffix(r.Host, ":1400") {
			t.Errorf("bad request %v", r)
		}
		var req struct {
			Body struct {
				Data struct {
					XMLName xml.Name
					Values  []struct {
						XMLName xml.Name
						Value   string `xml:",chardata"`
					} `xml:",any"`
				} `xml:",any"`
			} `xml:"Body"`
		}
		if err := xml.NewDecoder(r.Body).Decode(&req); err != nil || req.Body.Data.XMLName.Local != action || req.Body.Data.XMLName.Space != ns {
			t.Errorf("malformed SOAP request: %v", err)
		}
		fields := map[string]string{}
		for _, v := range req.Body.Data.Values {
			fields[v.XMLName.Local] = v.Value
		}
		data := resolve(soapCall{strings.TrimSuffix(r.Host, ":1400"), action, fields})
		if strings.HasPrefix(data, "fault:") {
			w.WriteHeader(500)
			data = `<s:Fault><detail><UPnPError xmlns="urn:schemas-upnp-org:control-1-0"><errorCode>` + strings.TrimPrefix(data, "fault:") + "</errorCode></UPnPError></detail></s:Fault>"
		} else {
			data = "<u:" + action + `Response xmlns:u="` + ns + `">` + data + "</u:" + action + "Response>"
		}
		io.WriteString(w, `<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body>`+data+"</s:Body></s:Envelope>")
	}))
	c := New()
	c.client.Transport.(*http.Transport).DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "tcp", srv.Listener.Addr().String())
	}
	t.Cleanup(func() { c.client.CloseIdleConnections(); srv.Close() })
	c.rooms["RINCON_A"] = Room{ID: "RINCON_A", Coordinator: "RINCON_A", IP: "192.168.1.10"}
	c.seed = "192.168.1.10"
	return c
}

func invoke(t *testing.T, c *Controller, action string, data any) any {
	t.Helper()
	b, err := json.Marshal(data)
	if err != nil {
		t.Fatal(err)
	}
	result, err := c.Call(action, b)
	if err != nil {
		t.Fatalf("call %s failed: %v", action, err)
	}
	return result
}

const roomA = `<ZoneGroupMember UUID="RINCON_A" ZoneName="Kitchen" Location="http://192.168.1.10:1400/xml/device_description.xml"/>`
const roomB = `<ZoneGroupMember UUID="RINCON_B" ZoneName="Office" Location="http://192.168.1.11:1400/xml/device_description.xml"/>`
const separated = `<ZoneGroups><ZoneGroup Coordinator="RINCON_A">` + roomA + `</ZoneGroup><ZoneGroup Coordinator="RINCON_B">` + roomB + `</ZoneGroup></ZoneGroups>`
const together = `<ZoneGroups><ZoneGroup Coordinator="RINCON_A">` + roomA + roomB + `</ZoneGroup></ZoneGroups>`

func TestDiscoveryBoundaries(t *testing.T) {
	for _, s := range []string{"127.0.0.1", "192.168.02.3", "fe80::1", "::ffff:192.168.2.1", "8.8.8.8", "10.0.0.257", "my.speaker.local", "172.32.0.1"} {
		if privateIP(s) {
			t.Fatalf("unexpected address %s", s)
		}
	}
	if !speakerReply("HTTP/1.1 200 OK\r\nST: "+device+"\r\nUSN: uuid:RINCON_123::"+device+"\r\n") || speakerReply("HTTP/1.1 200 OK\r\nST: unrelated") {
		t.Fatal("SSDP filtering")
	}
	rooms, err := parseRooms(`<ZoneGroupState><ZoneGroups><ZoneGroup Coordinator="RINCON_A">` + roomA + roomA +
		strings.Replace(roomB, "ZoneName", "Invisible=\"1\" ZoneName", 1) +
		strings.Replace(roomB, "192.168.1.11", "example.org", 1) +
		strings.Replace(roomB, "192.168.1.11", "10.0.0.1@192.168.1.11", 1) +
		strings.Replace(roomB, "ZoneName", "IsZoneBridge=\"1\" ZoneName", 1) +
		`</ZoneGroup></ZoneGroups></ZoneGroupState>`)
	if err != nil || len(rooms) != 1 || rooms[0].Name != "Kitchen" {
		t.Fatalf("invalid topology %v %v", rooms, err)
	}
}

func TestRoomHandoff(t *testing.T) {
	var mu sync.Mutex
	linked := false
	calls := []string{}
	c := simulator(t, func(q soapCall) string {
		mu.Lock()
		defer mu.Unlock()
		switch q.action {
		case "GetZoneGroupState":
			topo := separated
			if linked {
				topo = together
			}
			return "<ZoneGroupState>" + escape(topo) + "</ZoneGroupState>"
		case "GetVolume":
			return "<CurrentVolume>21</CurrentVolume>"
		case "GetMute":
			return "<CurrentMute>0</CurrentMute>"
		case "SetAVTransportURI":
			if q.host != "192.168.1.11" || q.fields["CurrentURI"] != "x-rincon:RINCON_A" {
				t.Errorf("bad join %#v", q)
			}
			linked = true
		case "DelegateGroupCoordinationTo":
			if !linked || q.host != "192.168.1.10" || q.fields["NewCoordinator"] != "RINCON_B" || q.fields["RejoinGroup"] != "0" {
				t.Errorf("bad delegation %#v", q)
			}
			linked = false
		case "SetVolume":
			if q.host != "192.168.1.11" || q.fields["DesiredVolume"] != "11" {
				t.Errorf("bad room volume %#v", q)
			}
		case "SnapshotGroupVolume", "SetGroupVolume":
			if q.host != "192.168.1.10" {
				t.Errorf("bad group volume %#v", q)
			}
		case "BecomeCoordinatorOfStandaloneGroup":
			linked = false
		default:
			t.Errorf("unexpected speaker action %s", q.action)
		}
		calls = append(calls, q.action)
		return ""
	})
	got := invoke(t, c, "discover", map[string]any{"ip": "192.168.1.10"}).([]Room)
	if len(got) != 2 || !got[1].Online || got[1].Volume != 21 {
		t.Fatal(got)
	}
	invoke(t, c, "join", map[string]any{"id": "RINCON_B", "target": "RINCON_A"})
	ip, err := c.IP("RINCON_B")
	if err != nil || ip != "192.168.1.10" {
		t.Fatal("coordinator", ip, err)
	}
	invoke(t, c, "volume", map[string]any{"id": "RINCON_B", "value": 11})
	invoke(t, c, "volume", map[string]any{"id": "RINCON_B", "value": 17, "group": true})
	invoke(t, c, "leave", map[string]any{"id": "RINCON_B"})
	got = invoke(t, c, "move", map[string]any{"id": "RINCON_A", "target": "RINCON_B"}).([]Room)
	if got[0].Coordinator == got[1].Coordinator {
		t.Fatal("did not detach")
	}
	if err := func() error { _, e := c.Call("volume", json.RawMessage(`{"id":"RINCON_A","value":101}`)); return e }(); err == nil {
		t.Fatal("accepted invalid volume")
	}
	mu.Lock()
	defer mu.Unlock()
	if !slices.Equal(calls, []string{"SetAVTransportURI", "SetVolume", "SnapshotGroupVolume", "SetGroupVolume", "BecomeCoordinatorOfStandaloneGroup", "SetAVTransportURI", "DelegateGroupCoordinationTo"}) {
		t.Fatal(calls)
	}
}

func TestStartAndResume(t *testing.T) {
	var mu sync.Mutex
	var calls []string
	c := simulator(t, func(q soapCall) string {
		mu.Lock()
		defer mu.Unlock()
		calls = append(calls, q.action)
		switch q.action {
		case "AddURIToQueue":
			meta := firstEntry(q.fields["EnqueuedURIMetaData"])
			if meta.Title != "Rock & Roll" || meta.resource().URI != "http://192.168.1.3:20100/a.mp3?a=2&b=3" || meta.Art != "http://192.168.1.3:20100/cover/a.jpg" {
				t.Errorf("lost metadata %v", meta)
			}
			return "<FirstTrackNumberEnqueued>4</FirstTrackNumberEnqueued><NumTracksAdded>1</NumTracksAdded>"
		case "SetAVTransportURI":
			if q.fields["CurrentURI"] != "x-rincon-queue:RINCON_A#0" {
				t.Errorf("invalid queue %s", q.fields["CurrentURI"])
			}
		case "Seek":
			if q.fields["Target"] != "4" && q.fields["Target"] != "01:02:03" {
				t.Errorf("invalid seek: %#v", q)
			}
		case "Browse":
			if q.fields["StartingIndex"] != "3" {
				t.Errorf("invalid queue check")
			}
			return "<Result>" + escape(didlStart+`<item id="Q:0/4"><dc:title>Rock &amp; Roll</dc:title></item></DIDL-Lite>`) + "</Result><NumberReturned>1</NumberReturned><TotalMatches>4</TotalMatches><UpdateID>77</UpdateID>"
		case "RemoveTrackRangeFromQueue":
			if q.fields["UpdateID"] != "77" || q.fields["StartingIndex"] != "1" || q.fields["NumberOfTracks"] != "3" {
				t.Errorf("wrong range %v", q)
			}
		case "AddMultipleURIsToQueue":
			if q.fields["NumberOfURIs"] != "2" || strings.Count(q.fields["EnqueuedURIsMetaData"], "</DIDL-Lite>") != 2 {
				t.Errorf("missing batch metadata")
			}
			return "<FirstTrackNumberEnqueued>2</FirstTrackNumberEnqueued><NumTracksAdded>2</NumTracksAdded>"
		}
		return ""
	})
	item := model.Item{ID: "local_1", Title: "Rock & Roll", Artist: "An artist", Kind: "track", Art: "http://192.168.1.3:20100/cover/a.jpg", URI: "http://192.168.1.3:20100/a.mp3?a=2&b=3"}
	result := invoke(t, c, "start", map[string]any{"id": "RINCON_A", "items": []model.Item{item, item, item}, "seconds": 3723}).(map[string]int)
	mu.Lock()
	defer mu.Unlock()
	if result["added"] != 3 || strings.Join(calls, ",") != "AddURIToQueue,SetAVTransportURI,Seek,Play,Browse,RemoveTrackRangeFromQueue,Seek,AddMultipleURIsToQueue" {
		t.Fatal(result, calls)
	}
}

func TestBrowseAndEditVersion(t *testing.T) {
	var changedVersion bool
	var mu sync.Mutex
	c := simulator(t, func(q soapCall) string {
		mu.Lock()
		defer mu.Unlock()
		if q.action == "ReorderTracksInQueue" {
			if q.fields["StartingIndex"] != "2" || q.fields["InsertBefore"] != "9" || q.fields["UpdateID"] != "32" {
				t.Errorf("incorrect reorder %#v", q)
			}
			return ""
		}
		if q.action != "Browse" {
			t.Errorf("unexpected mutation %s", q.action)
		}
		n := min(number(q.fields["RequestedCount"]), 70-number(q.fields["StartingIndex"]))
		version := 32
		if changedVersion {
			version++
		}
		didl := didlStart + strings.Repeat(`<item id="Q:0/1"><dc:title>S &amp; D</dc:title><upnp:albumArtURI>/art</upnp:albumArtURI><res duration="0:03:34.000">x-file-cifs://nas/s.mp3</res></item>`, n) + "</DIDL-Lite>"
		return fmt.Sprintf("<Result>%s</Result><NumberReturned>%d</NumberReturned><TotalMatches>70</TotalMatches><UpdateID>%d</UpdateID>", escape(didl), n, version)
	})
	got := invoke(t, c, "queue", map[string]any{"id": "RINCON_A", "count": 100}).(Page)
	if len(got.Items) != 70 || got.Update != 32 || got.Items[69].Duration != 214 || got.Items[0].Art != "http://192.168.1.10:1400/art" {
		t.Fatal(got)
	}
	invoke(t, c, "queueMove", map[string]any{"id": "RINCON_A", "index": 2, "to": 8, "update": 32})
	mu.Lock()
	changedVersion = true
	mu.Unlock()
	if _, err := c.Call("queueClear", json.RawMessage(`{"id":"RINCON_A","update":32}`)); err != changed {
		t.Fatalf("stale edit allowed: %v", err)
	}
}

func TestRadioFavorites(t *testing.T) {
	var mu sync.Mutex
	var calls []string
	const uri = "x-sonosapi-stream:s987?sid=2&flags=0"
	nested := didlStart + `<item id="R:0"><dc:title>Rock &amp; Folk</dc:title><upnp:class>object.item.audioItem.audioBroadcast</upnp:class></item></DIDL-Lite>`
	fav := didlStart + `<item id="FV:2/2"><dc:title>R &amp; F</dc:title><res>` + escape(uri) + "</res><r:resMD>" + escape(nested) + "</r:resMD></item></DIDL-Lite>"
	c := simulator(t, func(q soapCall) string {
		mu.Lock()
		defer mu.Unlock()
		calls = append(calls, q.action)
		switch q.action {
		case "Browse":
			return "<Result>" + escape(fav) + "</Result><NumberReturned>1</NumberReturned><TotalMatches>1</TotalMatches><UpdateID>3</UpdateID>"
		case "SetAVTransportURI":
			if q.fields["CurrentURI"] != uri || q.fields["CurrentURIMetaData"] != nested {
				t.Errorf("favourite metadata changed %#v", q)
			}
		case "CreateObject":
			e := firstEntry(q.fields["Elements"])
			if q.fields["ContainerID"] != "FV:2" || e.Title != "R & F" || e.Meta != nested || e.resource().URI != uri {
				t.Errorf("broken favourite %v", e)
			}
			return "<ObjectID>FV:2/23</ObjectID>"
		case "DestroyObject":
			if q.fields["ObjectID"] != "FV:2/23" {
				t.Errorf("bad favourite removal")
			}
		case "Pause":
			return "fault:701"
		}
		return ""
	})
	got := invoke(t, c, "browse", map[string]any{"id": "RINCON_A", "object": "FV:2"}).(Page)
	if len(got.Items) != 1 || got.Items[0].Kind != "radio" {
		t.Fatal(got)
	}
	invoke(t, c, "start", map[string]any{"id": "RINCON_A", "items": got.Items})
	invoke(t, c, "pause", map[string]any{"id": "RINCON_A"})
	invoke(t, c, "favoriteAdd", map[string]any{"id": "RINCON_A", "item": got.Items[0]})
	invoke(t, c, "favoriteRemove", map[string]any{"id": "RINCON_A", "object": "FV:2/23"})
	if _, err := c.Call("favoriteRemove", json.RawMessage(`{"id":"RINCON_A","object":"SQ:42"}`)); err == nil {
		t.Fatal("allowed deleting other object")
	}
	mu.Lock()
	defer mu.Unlock()
	if strings.Join(calls, ",") != "Browse,SetAVTransportURI,Play,Pause,Stop,CreateObject,DestroyObject" {
		t.Fatal(calls)
	}
}

func TestPlaylistAndStatus(t *testing.T) {
	c := simulator(t, func(q soapCall) string {
		switch q.action {
		case "Browse":
			playlist := didlStart + `<container id="SQ:7" parentID="SQ:"><dc:title>Evening</dc:title><upnp:class>object.container.playlistContainer</upnp:class><res>file:///jffs/settings/savedqueues.rsq#7</res></container></DIDL-Lite>`
			return "<Result>" + escape(playlist) + "</Result><NumberReturned>1</NumberReturned><TotalMatches>1</TotalMatches><UpdateID>3</UpdateID>"
		case "AddURIToQueue":
			if q.fields["EnqueuedURI"] != "file:///jffs/settings/savedqueues.rsq#7" {
				t.Errorf("playlist URI changed")
			}
			return "<FirstTrackNumberEnqueued>1</FirstTrackNumberEnqueued><NumTracksAdded>28</NumTracksAdded>"
		case "GetTransportInfo":
			return "<CurrentTransportState>PLAYING</CurrentTransportState>"
		case "GetMediaInfo":
			return "<CurrentURI>x-rincon-queue:RINCON_A#0</CurrentURI><NrTracks>28</NrTracks>"
		case "GetPositionInfo":
			song := didlStart + `<item id="Q:0/5"><dc:title>A &amp; B</dc:title><dc:creator>Band</dc:creator></item></DIDL-Lite>`
			return "<Track>5</Track><TrackURI>x-file-cifs://nas/track.mp3</TrackURI><RelTime>0:00:36</RelTime><TrackDuration>0:03:32</TrackDuration><TrackMetaData>" + escape(song) + "</TrackMetaData>"
		case "GetGroupVolume":
			return "<CurrentVolume>19</CurrentVolume>"
		case "GetTransportSettings":
			return "<PlayMode>SHUFFLE</PlayMode>"
		case "GetCrossfadeMode":
			return "<CrossfadeMode>1</CrossfadeMode>"
		}
		return ""
	})
	got := invoke(t, c, "browse", map[string]any{"id": "RINCON_A", "object": "SQ:"}).(Page)
	if len(got.Items) != 1 || got.Items[0].Kind != "playlist" || !got.Items[0].Container {
		t.Fatal(got)
	}
	result := invoke(t, c, "start", map[string]any{"id": "RINCON_A", "items": got.Items}).(map[string]int)
	if result["added"] != 28 {
		t.Fatal(result)
	}
	now := invoke(t, c, "status", map[string]any{"id": "RINCON_A"}).(Status)
	if now.Index != 5 || now.Total != 28 || now.Position != 36 || now.Duration != 212 || now.Item.Artist != "Band" || now.Item.Title != "A & B" || now.Mode != "SHUFFLE" || !now.Crossfade || now.Volume != 19 {
		t.Fatal(now)
	}
}

func TestSonosPodcastHints(t *testing.T) {
	for _, tt := range []struct {
		title, uri, inner, feed string
		want                    bool
	}{
		{"A show", "x-sonosapi-stream:p472?sid=3", "", "", true},
		{"Radio", "x-sonosapi-stream:s472?sid=3", "", "", false},
		{"Science", "x-rincon-cpcontainer:spotify%253Ashow%253A3?sid=12", "", "", true},
		{"Evening", "x-sonos-spotify:spotify%3Aepisode%3Aabc", "", "", false},
		{"Daily", "https://host.org/feed", "", "https://host.org/feed", true},
		{"Series", "", "<r:feedURL>https://example.org/one</r:feedURL>", "https://example.org/one", true},
		{"Episode", "https://host.org/episode.mp3", "<r:feedURL>https://example.org/one</r:feedURL>", "", false},
		{"https://example.org/signed", "x-sonosapi-radio:p1", "", "", false},
		{"Internal", "", "<r:feedUrl>http://10.3.0.2/feed</r:feedUrl>", "", false},
	} {
		inner := didlStart + "<item>" + tt.inner + "</item></DIDL-Lite>"
		e := entry{ID: "FV:2/19", Title: tt.title, Resources: []resource{{URI: tt.uri}}, Meta: inner}
		item := e.item("192.168.1.1", "FV:2")
		if item.PodcastHint != tt.want || item.FeedURL != tt.feed || item.Title != tt.title || item.URI != tt.uri {
			t.Errorf("misclassified %q: %#v", tt.title, item)
		}
	}
}

func TestSingleEpisodeAndCustomRadio(t *testing.T) {
	var mu sync.Mutex
	var sources []string
	var ops []string
	c := simulator(t, func(q soapCall) string {
		mu.Lock()
		defer mu.Unlock()
		ops = append(ops, q.action)
		switch q.action {
		case "SetAVTransportURI":
			sources = append(sources, q.fields["CurrentURI"])
			e := firstEntry(q.fields["CurrentURIMetaData"])
			if len(sources) == 1 && (e.resource().Protocol != "http-get:*:audio/mp4:*" || e.Title != "Case #21" || e.Creator != "The show") {
				t.Errorf("episode metadata missing %v", e)
			}
			if len(sources) == 2 && e.Class != "object.item.audioItem.audioBroadcast" {
				t.Errorf("radio class %q", e.Class)
			}
		case "Seek":
			if q.fields["Target"] != "00:02:08" {
				t.Errorf("invalid resume %v", q)
			}
		}
		return ""
	})
	ep := model.Item{Kind: "episode", Title: "Case #21", Artist: "The show", URI: "https://host.example/episode.m4a?key=a&d=b"}
	station := model.Item{Kind: "radio", URI: "http://host.example/live", Title: "Live"}
	invoke(t, c, "start", map[string]any{"id": "RINCON_A", "items": []model.Item{ep}, "seconds": 128})
	invoke(t, c, "start", map[string]any{"id": "RINCON_A", "items": []model.Item{station}})
	mu.Lock()
	defer mu.Unlock()
	if !slices.Equal(sources, []string{ep.URI, "x-rincon-mp3radio://host.example/live"}) || strings.Join(ops, ",") != "SetAVTransportURI,Play,Seek,SetAVTransportURI,Play" {
		t.Fatal(ops, sources)
	}
}

func TestStreamMetadata(t *testing.T) {
	var info model.Item
	streamInfo(&info, "TYPE=SNG|TITLE Smile|ARTIST Radio Band|ALBUM After Hours|")
	if info.Artist != "Radio Band" || info.Title != "Smile" || info.Album != "After Hours" {
		t.Fatal(info)
	}
	streamInfo(&info, "Artist - Track")
	streamInfo(&info, "https://host.example/track?secret")
	if info.Artist != "Artist" || info.Title != "Track" {
		t.Fatal(info)
	}
}

func TestQueueAppendsAndStaleReplacement(t *testing.T) {
	var mu sync.Mutex
	var calls []string
	c := simulator(t, func(q soapCall) string {
		mu.Lock()
		defer mu.Unlock()
		calls = append(calls, q.action)
		switch q.action {
		case "AddURIToQueue":
			if len(calls) == 1 && q.fields["EnqueueAsNext"] != "1" {
				t.Errorf("missing play next")
			}
			if len(calls) == 2 && (q.fields["EnqueueAsNext"] != "0" || q.fields["DesiredFirstTrackNumberEnqueued"] != "5") {
				t.Errorf("invalid subsequent position")
			}
			return "<FirstTrackNumberEnqueued>4</FirstTrackNumberEnqueued><NumTracksAdded>1</NumTracksAdded>"
		case "Browse":
			return "<Result>" + escape(didlStart+`<item id="Q:0/4"><dc:title>Changed</dc:title></item></DIDL-Lite>`) + "</Result><NumberReturned>1</NumberReturned><TotalMatches>9</TotalMatches><UpdateID>113</UpdateID>"
		}
		return ""
	})
	track := model.Item{Kind: "track", URI: "x-file-cifs://server/music/song.flac"}
	invoke(t, c, "append", map[string]any{"id": "RINCON_A", "items": []model.Item{track, track}, "next": true})
	req, _ := json.Marshal(map[string]any{"id": "RINCON_A", "items": []model.Item{track}})
	if _, err := c.Call("start", req); err != changed {
		t.Fatalf("failed to check for other edits %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if slices.Contains(calls, "RemoveTrackRangeFromQueue") {
		t.Fatalf("applied stale edits %v", calls)
	}
}
