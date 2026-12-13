package main

import (
	"encoding/json"
	"errors"
	"io/fs"
	"strings"
	"sync"

	"soyes/internal/model"
	"soyes/internal/party"
)

type sharing struct {
	sync.Mutex
	link *party.Session
}

func (s *sharing) close() {
	s.Lock()
	defer s.Unlock()
	if s.link != nil {
		s.link.Close()
		s.link = nil
	}
}
func song(i model.Item) party.Song {
	clean := func(s string) string {
		if strings.Contains(s, "://") || strings.Contains(s, "\\") || strings.HasPrefix(s, "/") {
			return ""
		}
		r := []rune(strings.TrimSpace(s))
		return string(r[:min(160, len(r))])
	}
	return party.Song{Title: clean(i.Title), Artist: clean(i.Artist), Album: clean(i.Album), Duration: i.Duration}
}
func (a *app) party(action string, b json.RawMessage) (any, error) {
	var q struct {
		ID, Session, Title   string
		Tracks, Members      []string
		Tablet, Next, Direct bool
		MaxVolume, Number    int
	}
	if err := json.Unmarshal(b, &q); err != nil {
		return nil, err
	}
	s := &a.sharing
	s.Lock()
	defer s.Unlock()
	var host *party.Host
	if s.link != nil {
		host = s.link.Host()
	}
	switch action {
	case "party.status":
		return host, nil
	case "party.stop", "party.queue":
		if host == nil || host.ID != q.Session {
			return nil, errors.New("This session has ended.")
		}
		if action == "party.stop" {
			s.link.Close()
			s.link = nil
			return nil, nil
		}
		if err := s.link.Enqueue(q.Session, q.Number, q.Next); err != nil {
			return nil, err
		}
		return s.link.Host(), nil
	case "party.start":
		if host != nil {
			return nil, errors.New("End the current session before starting another.")
		}
	default:
		return nil, errors.New("Unknown session action.")
	}
	if len(q.Tracks) > 500 || len(q.Title) > 300 {
		return nil, errors.New("Choose a smaller selection.")
	}
	var items []model.Item
	var songs []party.Song
	seen := map[string]bool{}
	for _, id := range q.Tracks {
		if seen[id] {
			continue
		}
		i, ok := a.library.Lookup(id)
		if !ok || i.Kind != "track" || i.Container || !strings.HasPrefix(id, "local_") {
			return nil, errors.New("A song has left your index. Refresh the selection.")
		}
		seen[id] = true
		items = append(items, i)
		songs = append(songs, song(i))
	}
	g, err := a.speakers.Share(q.ID)
	if err != nil {
		return nil, err
	}
	if !g.Matches(q.Members) {
		return nil, errors.New("The group changed. Check the rooms before sharing.")
	}
	assets, _ := fs.Sub(web, "web")
	s.link, err = party.Start(g.IP(), party.Options{
		Room: g.Name, Title: q.Title, Music: songs, Tablet: q.Tablet, MaxVolume: q.MaxVolume, Assets: assets,
		Read: func() (party.Playback, error) {
			st, next, err := g.Read()
			p := party.Playback{Song: song(a.media.Restore(st.Item)), Playing: st.State == "PLAYING", Volume: st.Volume, Position: st.Position, Available: err == nil}
			for _, i := range next {
				p.UpNext = append(p.UpNext, song(a.media.Restore(i)))
			}
			return p, err
		},
		Control: g.Control,
		Queue: func(i int, next bool) error {
			prepared, err := a.media.Prepare(g.IP(), []model.Item{items[i]}, q.Direct, false)
			if err != nil {
				return err
			}
			return g.Append(prepared[0], next)
		},
	})
	if err != nil {
		return nil, err
	}
	return s.link.Host(), nil
}
