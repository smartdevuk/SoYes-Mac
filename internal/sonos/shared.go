package sonos

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"soyes/internal/model"
)

// SharedGroup pins the exact household selection for one temporary link.
// A speaker moving to another group must never redirect a remote command.
type SharedGroup struct {
	c       *Controller
	lead    Room
	members map[string]string
	Name    string
}

func (c *Controller) Share(id string) (*SharedGroup, error) {
	lead, err := c.coordinator(id)
	if err != nil {
		return nil, err
	}
	g := &SharedGroup{c: c, lead: lead, members: map[string]string{}}
	c.mu.RLock()
	var names []string
	for _, r := range c.rooms {
		if r.Coordinator == lead.ID {
			g.members[r.ID] = r.IP
			names = append(names, r.Name)
		}
	}
	c.mu.RUnlock()
	slices.Sort(names)
	g.Name = strings.Join(names, " + ")
	return g, g.check()
}
func (g *SharedGroup) IP() string { return g.lead.IP }
func (g *SharedGroup) Matches(ids []string) bool {
	if len(ids) != len(g.members) {
		return false
	}
	seen := make(map[string]bool)
	for _, id := range ids {
		if g.members[id] == "" || seen[id] {
			return false
		}
		seen[id] = true
	}
	return true
}

func (g *SharedGroup) Soundtrack(url string) error {
	g.c.topologyLock.Lock()
	defer g.c.topologyLock.Unlock()
	if err := g.check(); err != nil {
		return err
	}
	return g.c.playDirect(g.IP(), model.Item{Title: "SoYes Video", Kind: "radio", URI: url})
}

// Closing this window must never stop a different controller's music.
func (g *SharedGroup) StopSoundtrack(url string) {
	g.c.topologyLock.Lock()
	defer g.c.topologyLock.Unlock()
	media, err := g.c.soap(g.IP(), av, "GetMediaInfo", "InstanceID", "0")
	now := media["CurrentURI"]
	if err == nil && (now == url || now == "x-rincon-mp3radio:"+strings.TrimPrefix(url, "http:")) {
		_ = g.c.transport(g.IP(), "Stop")
	}
}
func (g *SharedGroup) check() error {
	rooms, err := g.c.loadTopology(g.lead.IP)
	if err != nil {
		return err
	}
	seen := 0
	for _, r := range rooms {
		if r.Coordinator == g.lead.ID && g.members[r.ID] == r.IP {
			seen++
		}
		if r.Coordinator == g.lead.ID && g.members[r.ID] != r.IP {
			return errors.New("The shared group changed. Start a new link.")
		}
	}
	if seen != len(g.members) || seen == 0 {
		return errors.New("The shared group changed. Start a new link.")
	}
	return nil
}
func (g *SharedGroup) Read() (Status, []model.Item, error) {
	if err := g.check(); err != nil {
		return Status{}, nil, err
	}
	s, err := g.c.status(g.lead)
	if err != nil || !strings.HasPrefix(s.URI, "x-rincon-queue:") || s.Index < 1 || s.Total <= s.Index {
		return s, nil, err
	}
	q, _ := g.c.browse(g.IP(), "Q:0", s.Index, 4)
	return s, q.Items, nil
}
func (g *SharedGroup) Control(action string, value int) error {
	g.c.topologyLock.Lock()
	defer g.c.topologyLock.Unlock()
	if err := g.check(); err != nil {
		return err
	}
	switch action {
	case "play":
		return g.c.transport(g.IP(), "Play", "Speed", "1")
	case "pause":
		return g.c.transport(g.IP(), "Pause")
	case "previous":
		return g.c.transport(g.IP(), "Previous")
	case "next":
		return g.c.transport(g.IP(), "Next")
	case "volume":
		raw, _ := json.Marshal(value)
		return g.c.setLevel(g.IP(), "volume", raw, true)
	}
	return errors.New("invalid shared command")
}
func (g *SharedGroup) Append(song model.Item, next bool) error {
	g.c.topologyLock.Lock()
	defer g.c.topologyLock.Unlock()
	g.c.queueLock.Lock()
	defer g.c.queueLock.Unlock()
	if err := g.check(); err != nil {
		return err
	}
	_, err := g.c.enqueue(g.lead, request{Items: []model.Item{song}, Next: next}, false)
	return err
}
