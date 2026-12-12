package model

// Item is a playable resource or a navigable container. IDs are stable within a source.
type Item struct {
	ID        string `json:"id"`
	Kind      string `json:"kind"` // track, book, episode, radio, playlist, folder, favorite, album
	Title     string `json:"title"`
	Artist    string `json:"artist,omitempty"`
	Album     string `json:"album,omitempty"`
	Genre     string `json:"genre,omitempty"`
	Year      int    `json:"year,omitempty"`
	Track     int    `json:"track,omitempty"`
	Disc      int    `json:"disc,omitempty"`
	Duration  int    `json:"duration,omitempty"` // seconds
	Art       string `json:"art,omitempty"`      // relative /cover/... or absolute
	URI       string `json:"uri,omitempty"`
	Meta      string `json:"meta,omitempty"`
	Date      string `json:"date,omitempty"`
	Container bool   `json:"container,omitempty"`
	// Sonos may expose a podcast shortcut instead of a playable episode.
	PodcastHint bool   `json:"podcastHint,omitempty"`
	FeedURL     string `json:"feedUrl,omitempty"`
}
