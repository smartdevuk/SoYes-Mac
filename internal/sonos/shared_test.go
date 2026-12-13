package sonos

import (
	"strings"
	"sync"
	"testing"
)

func TestPinnedGroupAndVideo(t *testing.T) {
	var mu sync.Mutex
	topology, uri := separated, ""
	calls := []string{}
	c := simulator(t, func(q soapCall) string {
		mu.Lock()
		defer mu.Unlock()
		switch q.action {
		case "GetZoneGroupState":
			return "<ZoneGroupState>" + strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(topology) + "</ZoneGroupState>"
		case "SetAVTransportURI":
			uri = q.fields["CurrentURI"]
		case "GetMediaInfo":
			return "<CurrentURI>" + uri + "</CurrentURI>"
		case "Play", "Pause", "Stop":
		default:
			t.Errorf("unexpected %s", q.action)
		}
		calls = append(calls, q.action)
		return ""
	})
	g, err := c.Share("RINCON_A")
	if err != nil {
		t.Fatal(err)
	}
	if !g.Matches([]string{"RINCON_A"}) || g.Matches([]string{"RINCON_B"}) {
		t.Fatal("wrong room selection")
	}
	const link = "http://192.168.1.2:1234/soyes-sync/test.mp3"
	if err = g.Soundtrack(link); err != nil {
		t.Fatal(err)
	}
	g.StopSoundtrack(link)
	mu.Lock()
	if uri != "x-rincon-mp3radio:"+strings.TrimPrefix(link, "http:") {
		t.Errorf("wrong URI %s", uri)
	}
	if strings.Join(calls, ",") != "SetAVTransportURI,Play,Stop" {
		t.Errorf("wrong order %v", calls)
	}
	uri = "x-rincon-queue:RINCON_A#0"
	topology = together
	mu.Unlock()
	g.StopSoundtrack(link)
	if g.Control("pause", 0) == nil || g.Soundtrack(link) == nil {
		t.Fatal("moved group could still be controlled")
	}
	mu.Lock()
	defer mu.Unlock()
	if len(calls) != 3 {
		t.Errorf("changed another source %v", calls)
	}
}
