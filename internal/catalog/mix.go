package catalog

import (
	"strings"
	"time"
)

// These labels follow the Quick Play buttons from Wave on Android. Matching
// happens entirely on the user's index and keeps tags on this device.
var mixOrder = map[string]int{
	"christmas": 0, "summer": 0, "indie": 1, "rock": 2, "pop": 3, "classical": 4, "uk indie": 5, "all songs": 6,
}

var indieArtists = func() map[string]bool {
	names := map[string]bool{}
	for _, name := range strings.Split(
		"arctic monkeys|blur|oasis|suede|pulp|verve|smiths|stone roses|libertines|franz ferdinand|"+
			"bloc party|foals|wombats|kooks|supergrass|stereophonics|elbow|kaiser chiefs|manic street preachers|"+
			"james|ash|courteeners|kasabian|vaccines|maccabees|sundays|charlatans|happy mondays|"+
			"belle and sebastian|belle sebastian|housemartins|wedding present|primal scream|teenage fanclub|"+
			"radiohead|joy division|new order|cure|pale waves|wet leg|florence and the machine|"+
			"florence the machine|wolf alice|alt j|xx|last shadow puppets|catfish and the bottlemen|"+
			"two door cinema club|peace|bombay bicycle club|glasvegas|bis|british sea power|doves|feeder|"+
			"kula shaker|ocean colour scene|shed seven|cast|bluetones|echo and the bunnymen|echo the bunnymen|"+
			"jesus and mary chain|sleeper|ride|slowdive|razorlight|editors|gomez|biffy clyro|travis|keane|"+
			"snow patrol|mystery jets|cribs|lathums|inspiral carpets|sundara karma|easy life|yard act", "|") {
		names[name] = true
	}
	return names
}()

func inSeason(name string, m time.Month) bool {
	switch name {
	case "Christmas":
		return m == time.December
	case "Summer":
		return m >= time.June && m <= time.August
	default:
		return true
	}
}

func hasWord(text string, terms ...string) bool {
	for _, term := range terms {
		if strings.Contains(text, " "+term+" ") {
			return true
		}
	}
	return false
}

func words(text string) string { return strings.Join(strings.Fields(normalize(text)), " ") }

func (h *shelf) addMixes(r *record) {
	g := " " + words(r.Item.Genre) + " "
	title := " " + words(r.Item.Title+" "+r.Item.Album) + " " + g
	artist := strings.TrimPrefix(words(r.artist), "the ")
	add := func(name string) { h.add("mixes", "mix", name, name, "", r) }
	add("All songs")
	indie := hasWord(g, "indie", "indiepop", "indierock")
	uk := indieArtists[artist] || hasWord(g, "britpop", "brit pop", "madchester") ||
		(indie && hasWord(g, "brit", "uk", "u k", "british", "english", "scottish", "welsh", "northern irish"))
	if indie || uk {
		add("Indie")
	}
	if uk {
		add("UK indie")
	}
	if hasWord(g, "rock", "rockabilly", "postrock", "rocknroll", "hardrock") {
		add("Rock")
	}
	if hasWord(g, "pop", "poprock", "synthpop", "electropop", "britpop", "indiepop", "kpop") {
		add("Pop")
	}
	if hasWord(g, "classical", "baroque", "orchestral", "opera", "chamber music", "symphony", "concerto", "classique", "klassik", "neoclassical") {
		add("Classical")
	}
	if hasWord(title, "christmas", "xmas", "x mas", "yuletide", "christmastime", "noel", "navidad", "weihnachten", "jingle bells", "mistletoe", "santa claus", "rudolph", "sleigh ride", "winter wonderland", "silent night", "fairytale of new york", "festive", "holy night", "jingle bell") {
		add("Christmas")
	}
	if hasWord(title, "summer", "summertime", "sunshine", "midsummer", "summerfest", "heatwave", "heat wave", "sunny day", "summernight", "beach party", "sunny afternoon") {
		add("Summer")
	}
}

// rows are already randomly ordered. Bucket by artist, then take one from
// each bucket per pass, skipping duplicate copies of the same recording.
func rotateArtists(rows []*record) []*record {
	seen := make(map[string]bool)
	bins := make(map[string][]*record)
	active := []string{}
	for _, r := range rows {
		key := r.artist + "\x00" + r.title
		if seen[key] {
			continue
		}
		seen[key] = true
		if len(bins[r.artist]) == 0 {
			active = append(active, r.artist)
		}
		bins[r.artist] = append(bins[r.artist], r)
	}
	out := rows[:0]
	for len(active) > 0 {
		more := active[:0]
		for _, artist := range active {
			list := bins[artist]
			out = append(out, list[0])
			if len(list) > 1 {
				bins[artist] = list[1:]
				more = append(more, artist)
			}
		}
		active = more
	}
	return out
}
