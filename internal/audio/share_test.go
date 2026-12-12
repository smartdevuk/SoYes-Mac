package audio

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"soyes/internal/model"
)

func TestMountedSharePlaybackAndRestore(t *testing.T) {
	e, original := indexedAudio(t, "#1 + café%20.mp3", sample)
	local, _ := e.cat.File(original.ID)
	dir := filepath.Dir(local)
	if err := os.WriteFile(filepath.Join(dir, "cover.jpg"), []byte("test"), 0600); err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(map[string]any{"roots": []map[string]string{{"path": dir, "share": "smb://NAS/My%20Music/Pop"}}})
	if _, err := e.cat.Call("catalog.scan", body); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		status, _ := e.cat.Call("catalog.status", nil)
		b, _ := json.Marshal(status)
		if !bytes.Contains(b, []byte(`"scanning":true`)) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("timed out waiting for share mapping")
		}
		time.Sleep(time.Millisecond)
	}
	// Empty speaker IP would fail if this attempted to start the relay.
	items, err := e.Prepare("", []model.Item{original}, true, false)
	if err != nil {
		t.Fatal(err)
	}
	const want = "x-file-cifs://NAS/My%20Music/Pop/%231%20%2B%20caf%C3%A9%2520.mp3"
	if len(items) != 1 || items[0].URI != want || items[0].Art != "" {
		t.Fatalf("unexpected direct output: %+v", items)
	}
	got := e.Restore(model.Item{URI: strings.Replace(want, "NAS", "nas", 1), Duration: 42})
	if got.ID != original.ID || got.Title != original.Title || got.Duration != 42 || got.URI != "" || got.Art != "/cover/"+original.ID {
		t.Fatalf("could not restore direct playback: %+v", got)
	}
	if _, err := e.Prepare("", []model.Item{original}, false, false); err == nil {
		t.Fatal("used share when direct mode disabled")
	}
}

func TestRejectInvalidDirectURIs(t *testing.T) {
	for _, s := range []string{
		"nas/share", "nas/share/..%2Fescape.mp3", "nas/share/%2E%2E/x.mp3", "nas/share/%5Cfile.mp3",
		"nas/share/A%00B.mp3", "nas/share/x.mp3?auth=user", "user@test/share/song.mp3", "nas/share/%zz",
	} {
		if path, ok := sharePath(cifs + s); ok {
			t.Errorf("accepted %q as %q", s, path)
		}
	}
}
