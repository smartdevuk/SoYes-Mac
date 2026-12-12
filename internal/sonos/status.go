package sonos

import (
	"errors"
	"strings"
	"sync"

	"soyes/internal/model"
)

type Status struct {
	State     string     `json:"state"`
	Item      model.Item `json:"item"`
	Position  int        `json:"position"`
	Duration  int        `json:"duration"`
	Index     int        `json:"index"`
	Total     int        `json:"total"`
	Mode      string     `json:"mode"`
	Volume    int        `json:"volume"`
	Mute      bool       `json:"mute"`
	URI       string     `json:"uri"`
	Crossfade bool       `json:"crossfade"`
}

func streamInfo(item *model.Item, data string) {
	if data == "" || strings.HasPrefix(data, "x-sonos") || strings.HasPrefix(data, "ZPSTR_") || strings.Contains(data, "://") {
		return
	}
	if strings.Contains(data, "TYPE=SNG|") {
		for _, chunk := range strings.Split(data, "|") {
			key, val, _ := strings.Cut(chunk, " ")
			switch key {
			case "TITLE":
				item.Title = first(val, item.Title)
			case "ARTIST":
				item.Artist = first(val, item.Artist)
			case "ALBUM":
				item.Album = first(val, item.Album)
			}
		}
	} else if artist, title, ok := strings.Cut(data, " - "); ok {
		item.Artist = first(artist, item.Artist)
		item.Title = first(title, item.Title)
	} else if !strings.Contains(data, "TYPE=") {
		item.Title = data
	}
}

func (c *Controller) status(room Room) (Status, error) {
	ip := room.IP
	state, err := c.soap(ip, av, "GetTransportInfo", "InstanceID", "0")
	if err != nil {
		return Status{}, err
	}
	st := Status{State: state["CurrentTransportState"], Volume: room.Volume, Mute: room.Mute}
	if st.State == "" {
		return Status{}, errors.New("speaker returned no playback state")
	}
	// Optional calls (e.g. crossfade on a line input) can fail on otherwise
	// usable rooms. Read in small batches rather than opening many connections.
	var media, pos map[string]string
	var wg sync.WaitGroup
	wg.Go(func() {
		media, _ = c.soap(ip, av, "GetMediaInfo", "InstanceID", "0")
		if st.State != "NO_MEDIA_PRESENT" && !strings.HasPrefix(media["CurrentURI"], "x-sonos-htastream:") {
			pos, _ = c.soap(ip, av, "GetPositionInfo", "InstanceID", "0")
		}
	})
	wg.Go(func() {
		if res, e := c.soap(ip, av, "GetTransportSettings", "InstanceID", "0"); e == nil {
			st.Mode = res["PlayMode"]
		}
		if res, e := c.soap(ip, av, "GetCrossfadeMode", "InstanceID", "0"); e == nil {
			st.Crossfade = truth(res["CrossfadeMode"])
		}
	})
	wg.Go(func() {
		if res, e := c.soap(ip, group, "GetGroupVolume", "InstanceID", "0"); e == nil && res["CurrentVolume"] != "" {
			st.Volume = number(res["CurrentVolume"])
		}
		if res, e := c.soap(ip, group, "GetGroupMute", "InstanceID", "0"); e == nil && res["CurrentMute"] != "" {
			st.Mute = truth(res["CurrentMute"])
		}
	})
	wg.Wait()

	st.URI = media["CurrentURI"]
	st.Total = number(media["NrTracks"])
	st.Index = number(pos["Track"])
	st.Position = seconds(pos["RelTime"])
	song, source := firstEntry(pos["TrackMetaData"]), firstEntry(media["CurrentURIMetaData"])
	st.Duration = seconds(first(pos["TrackDuration"], song.resource().Duration))
	item := model.Item{
		ID: first(song.ID, source.ID), Kind: "track", Duration: st.Duration,
		URI:    first(pos["TrackURI"], song.resource().URI, st.URI),
		Artist: first(song.Creator, song.Artist, source.Creator, source.Artist),
		Album:  first(song.Album, source.Album),
		Art:    artwork(ip, first(song.Art, source.Art)),
	}
	for _, title := range []string{song.Title, source.Title} {
		if title != "" && !strings.Contains(title, "://") && title != st.URI && title != item.URI {
			item.Title = title
			break
		}
	}
	switch {
	case strings.HasPrefix(st.URI, "x-sonos-htastream:"):
		item = model.Item{Title: "TV", Kind: "tv"}
	case strings.HasPrefix(st.URI, "x-rincon-stream:"):
		item = model.Item{Title: "Line-in", Kind: "lineIn"}
	default:
		if radio(st.URI) || strings.Contains(song.Class+source.Class, "audioBroadcast") {
			item.Kind = "radio"
			item.URI = st.URI
			item.Meta = media["CurrentURIMetaData"]
		}
		if st.Duration == 0 {
			streamInfo(&item, song.Stream)
		}
	}
	st.Item = item
	return st, nil
}
