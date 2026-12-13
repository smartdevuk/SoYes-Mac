package main

import (
	"encoding/json"
	"errors"
	"sync"

	"soyes/internal/film"
)

type viewing struct {
	sync.Mutex
	current *film.Relay
}

func (v *viewing) close() {
	v.Lock()
	r := v.current
	v.current = nil
	v.Unlock()
	if r != nil {
		r.Close()
	}
}

func (a *app) movie(action string, b json.RawMessage) (any, error) {
	var q struct {
		ID      string
		Members []string
		Audio   []byte
	}
	if len(b) > 24576 || json.Unmarshal(b, &q) != nil {
		return nil, errors.New("Invalid video sync request.")
	}
	v := &a.viewing
	v.Lock()
	defer v.Unlock()
	switch action {
	case "film.open":
		if v.current != nil && !v.current.Closed() {
			return nil, errors.New("A video is already playing. Close it before starting another.")
		}
		g, err := a.speakers.Share(q.ID)
		if err != nil {
			return nil, err
		}
		if !g.Matches(q.Members) {
			return nil, errors.New("The group changed. Check the rooms first.")
		}
		r, err := film.Open(g)
		if err != nil {
			return nil, err
		}
		v.current = r
		return film.State{ID: r.ID()}, nil
	case "film.push", "film.close":
		if v.current == nil || v.current.ID() != q.ID {
			return nil, errors.New("This video session has ended.")
		}
		if action == "film.close" {
			v.current.Close()
			v.current = nil
			return nil, nil
		}
		return v.current.Push(q.Audio)
	}
	return nil, errors.New("Unknown video action.")
}
