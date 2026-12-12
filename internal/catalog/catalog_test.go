package catalog

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"soyes/internal/model"
)

func call(t *testing.T, c *Catalog, action string, body any) any {
	t.Helper()
	data, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	v, err := c.Call(action, data)
	if err != nil {
		t.Fatal(err)
	}
	return v
}
func scan(t *testing.T, c *Catalog, roots []root) status {
	t.Helper()
	call(t, c, "catalog.scan", map[string]any{"roots": roots})
	until := time.Now().Add(10 * time.Second)
	for time.Now().Before(until) {
		s := c.getStatus()
		if !s.Scanning {
			return s
		}
		// Exercise concurrent queries while a scan is replacing its index.
		call(t, c, "catalog.list", query{View: "albums"})
		time.Sleep(time.Millisecond)
	}
	t.Fatal("scan timed out")
	return status{}
}
func write(t *testing.T, root, path string, data []byte) string {
	t.Helper()
	path = filepath.Join(root, path)
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func tagged(title string) []byte {
	body := new(bytes.Buffer)
	for key, val := range map[string]string{"TIT2": title, "TALB": "After Hours", "TPE1": "The Example", "TPE2": "Various", "TCON": "Indie Rock", "TYER": "1995", "TRCK": "8/14", "TPOS": "1/2"} {
		body.WriteString(key)
		_ = binary.Write(body, binary.BigEndian, uint32(1+len(val)))
		body.Write([]byte{0, 0, 3})
		body.WriteString(val)
	}
	n := body.Len()
	header := []byte{'I', 'D', '3', 3, 0, 0, 0, 0, byte(n >> 7), byte(n & 127)}
	audio := make([]byte, 128)
	copy(audio, []byte{0xff, 0xfb, 0x90, 0x64})
	copy(audio[36:], "Xing")
	binary.BigEndian.PutUint32(audio[40:], 1)
	binary.BigEndian.PutUint32(audio[44:], 5000)
	return append(append(header, body.Bytes()...), audio...)
}

func TestScanSearchAndResume(t *testing.T) {
	dir := t.TempDir()
	music := t.TempDir()
	books := filepath.Join(music, "Books")
	taggedPath := write(t, music, "Band/Record/01 Original.mp3", tagged("Late summer"))
	other := write(t, music, "Band/Record/02 Another song.mp3", nil)
	mockPNG := []byte("\x89PNG\r\n\x1a\n")
	write(t, music, "Band/Record/folder.png", mockPNG)
	write(t, music, "Band/Record/ignored.txt", nil)
	write(t, music, "playlists/night.m3u8", []byte("\uFEFF#EXTM3U\n../Band/Record/02 Another song.mp3\n#EXTINF:90,Test\n..\\Band\\Record\\01 Original.mp3\nhttp://invalid.test/a.mp3\n../secret.txt\n"))
	write(t, books, "A Writer/The Book/10 Last.m4b", nil)
	write(t, books, "A Writer/The Book/2 Second.m4b", nil)
	{
		if err := os.Symlink(t.TempDir(), filepath.Join(music, "symlink")); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(other, filepath.Join(music, "fake.mp3")); err != nil {
			t.Fatal(err)
		}
	}

	c := New(dir)
	st := scan(t, c, []root{{Path: music, Kind: "track"}, {Path: books, Kind: "book"}})
	if st.Tracks != 2 || st.Books != 2 || st.Playlists != 1 || st.Albums != 2 || len(st.Errors) != 0 || st.Updated == "" {
		t.Fatalf("incorrect counts: %+v", st)
	}
	list := func(q query) page { return call(t, c, "catalog.list", q).(page) }
	results := list(query{Q: "Summer after exa"})
	if results.Total != 1 {
		t.Fatal(results)
	}
	item := results.Items[0]
	if item.Title != "Late summer" || item.Artist != "The Example" || item.Album != "After Hours" || item.Year != 1995 || item.Duration != 131 || item.Track != 8 || item.Disc != 1 || item.Art == "" || item.URI != "" {
		t.Fatalf("incorrect tags: %+v", item)
	}
	if path, ok := c.File(item.ID); !ok || path != taggedPath {
		t.Fatal(path)
	}
	if file, ok := c.FindFile(filepath.ToSlash(taggedPath)); !ok || file.ID != item.ID {
		t.Fatal(file)
	}
	if _, ok := c.File(taggedPath); ok {
		t.Fatal("path incorrectly accepted as ID")
	}
	if _, ok := c.File(localID(filepath.Join(music, "secret.txt"))); ok {
		t.Fatal("unindexed file exposed")
	}
	if v := list(query{View: "decades"}); v.Total != 1 || v.Items[0].Title != "1990s" {
		t.Fatal(v)
	}
	if v := list(query{View: "albums", Q: "summer"}); v.Total != 1 || v.Items[0].Artist != "Various" {
		t.Fatal(v)
	}
	if v := list(query{View: "genres", Q: "Rock"}); v.Total != 1 || v.Items[0].Title != "Indie Rock" {
		t.Fatal(v)
	}
	if v := list(query{Mix: "Rock"}); v.Total != 1 || v.Items[0].ID != item.ID {
		t.Fatal(v)
	}
	if v := list(query{Mix: "Summer"}); v.Total != 1 {
		t.Fatal(v)
	}
	if v := list(query{Mix: "UK indie"}); v.Total != 0 {
		t.Fatal(v)
	}
	if v := list(query{View: "tracks", Limit: 1, Offset: 1}); v.Total != 2 || len(v.Items) != 1 {
		t.Fatal(v)
	}
	if v := list(query{View: "tracks", Limit: 1, Offset: 100}); v.Total != 2 || len(v.Items) != 0 {
		t.Fatal(v)
	}
	album := list(query{View: "albums", Kind: "book"})
	if album.Total != 1 || album.Items[0].Track != 2 {
		t.Fatal(album)
	}
	if rows := list(query{Kind: "book", Parent: album.Items[0].ID}); rows.Items[0].Track != 2 || rows.Items[1].Track != 10 {
		t.Fatal(rows)
	}
	playlist := list(query{View: "playlists"}).Items[0]
	if v := list(query{Parent: playlist.ID}); v.Total != 2 || v.Items[0].Title != "Another song" || v.Items[1].ID != item.ID {
		t.Fatal(v)
	}
	if _, ok := c.File(playlist.ID); ok {
		t.Fatal("playlist returned as audio")
	}
	if got := call(t, c, "catalog.get", map[string]any{"ids": []string{"nope", item.ID}}).([]model.Item); len(got) != 1 || got[0].ID != item.ID {
		t.Fatal(got)
	}
	w := httptest.NewRecorder()
	c.Cover(w, httptest.NewRequest("GET", item.Art, nil))
	if w.Code != 200 || !bytes.Equal(w.Body.Bytes(), mockPNG) {
		t.Fatalf("missing cover: %d", w.Code)
	}
	w = httptest.NewRecorder()
	c.Cover(w, httptest.NewRequest("GET", "/cover/../secret", nil))
	if w.Code != 404 {
		t.Fatal("invalid cover ID succeeded")
	}

	c = New(dir)
	if st := c.getStatus(); st.Tracks != 2 || len(st.Errors) > 0 {
		t.Fatal(st)
	}
	original := c.index.Load().db.Records[item.ID]
	if st := scan(t, c, nil); st.Tracks != 2 || original != c.index.Load().db.Records[item.ID] {
		t.Fatalf("unchanged track re-read: %+v", st)
	}
	write(t, music, "Band/Record/01 Original.mp3", tagged("Changed song"))
	if err := os.Remove(other); err != nil {
		t.Fatal(err)
	}
	if st := scan(t, c, nil); st.Tracks != 1 || list(query{Q: "changed"}).Total != 1 {
		t.Fatal(st)
	}
	if err := os.RemoveAll(music); err != nil {
		t.Fatal(err)
	}
	if st := scan(t, c, nil); st.Tracks != 1 || st.Books != 2 || len(st.Errors) == 0 {
		t.Fatalf("offline share not preserved: %+v", st)
	}
	if st := scan(t, c, []root{}); st.Tracks != 0 || st.Books != 0 || len(st.Errors) != 0 {
		t.Fatal(st)
	}
	if _, ok := c.Lookup(item.ID); ok {
		t.Fatal("removed root references were retained")
	}
}

func TestRejectInvalidRequests(t *testing.T) {
	c := New(t.TempDir())
	for _, bad := range []string{`{}`, `{"roots":[{"path":"../relative"}]}`, `{"roots":[{"path":"/tmp","kind":"junk"}]}`} {
		if _, err := c.Call("catalog.scan", []byte(bad)); err == nil {
			t.Fatalf("accepted %s", bad)
		}
	}
}

func TestBeyondSpeakerIndex(t *testing.T) {
	if testing.Short() {
		t.Skip("large index test")
	}
	const count = 95001
	db := &database{Records: make(map[string]*record, count)}
	for n := range count {
		path := fmt.Sprintf("/Music/album%04d/%05d.mp3", n/20, n)
		r := &record{Item: model.Item{Title: fmt.Sprintf("Title %05d", n), ID: localID(path), Kind: "track", Artist: fmt.Sprintf("Artist %03d", n%30), Album: fmt.Sprintf("Record %04d", n/20), Track: n%20 + 1, Genre: "Pop", Year: 1995}, Path: path, Root: "/Music", AlbumArtist: "Various"}
		r.prepare()
		db.Records[r.Item.ID] = r
	}
	s := build(db)
	last, err := s.list(query{Offset: 95000, Limit: 100})
	if err != nil || last.Total != count || len(last.Items) != 1 || last.Items[0].Title != "Title 95000" {
		t.Fatalf("last page missing: %v %+v", err, last)
	}
	found, _ := s.list(query{Q: "title 95000"})
	if found.Total != 1 {
		t.Fatal(found.Total)
	}
	mix, _ := s.list(query{Mix: "Pop", Limit: 24})
	artists := map[string]bool{}
	for _, r := range mix.Items {
		artists[r.Artist] = true
	}
	if len(artists) != 24 || mix.Total != count {
		t.Fatal("mix did not rotate performers")
	}
}

func TestAudioFormats(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg unavailable for optional fixture generation")
	}
	music := t.TempDir()
	for _, ext := range []string{"mp3", "flac", "m4a", "m4b", "wav", "ogg", "opus"} {
		t.Run(ext, func(t *testing.T) {
			path := filepath.Join(music, "tone."+ext)
			command := exec.Command(ffmpeg, "-v", "error", "-f", "lavfi", "-i", "sine=d=3", "-metadata", "artist=Example", "-metadata", "album=Test Album", "-metadata", "title=Tone", path)
			if out, err := command.CombinedOutput(); err != nil {
				t.Skipf("cannot generate .%s fixture: %s", ext, out)
			}
			fi, err := os.Stat(path)
			if err != nil {
				t.Fatal(err)
			}
			r := &record{Path: path, Root: music, Size: fi.Size(), Item: model.Item{Kind: "track", Title: "tone"}}
			if err = r.inspect(); err != nil {
				t.Fatal(err)
			}
			if r.Item.Duration != 3 {
				t.Fatalf("bad duration: %+v", r.Item)
			}
			if ext != "wav" && ext != "opus" && r.Item.Artist != "Example" {
				t.Fatalf("missing artist: %+v", r.Item)
			}
		})
	}
}

func TestBookChaptersAndSharedArt(t *testing.T) {
	folder := t.TempDir()
	write(t, folder, "Author/Example/Chapter 10.mp3", nil)
	write(t, folder, "Author/Example/Chapter 2.mp3", nil)
	write(t, folder, "Author/Example/Cover.JPG", []byte{0xff, 0xd8, 0xff})
	c := New(t.TempDir())
	st := scan(t, c, []root{{Path: folder, Kind: "book"}})
	if st.Books != 2 {
		t.Fatal(st)
	}
	album := call(t, c, "catalog.list", query{Kind: "book", View: "albums"}).(page).Items[0]
	tracks := call(t, c, "catalog.list", query{Kind: "book", Parent: album.ID}).(page).Items
	if tracks[0].Title != "Chapter 2" || tracks[0].Art == "" || tracks[0].Art != tracks[1].Art {
		t.Fatal(tracks)
	}
	for _, track := range tracks {
		w := httptest.NewRecorder()
		c.Cover(w, httptest.NewRequest("GET", "/cover/"+track.ID, nil))
		if w.Code != 200 || w.Header().Get("Content-Type") != "image/jpeg" {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	if _, err := c.Open(album.ID); err == nil {
		t.Fatal("cannot serve a container")
	}
	f, err := c.Open(tracks[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
	{
		old, _ := c.File(tracks[0].ID)
		if err := os.Remove(old); err != nil {
			t.Fatal(err)
		}
		outside := write(t, t.TempDir(), "other.txt", []byte("not audio"))
		if err := os.Symlink(outside, old); err != nil {
			t.Fatal(err)
		}
		if _, err := c.Open(tracks[0].ID); err == nil {
			t.Fatal("a replaced symlink escaped the root")
		}
	}
}
