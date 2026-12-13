package party

import (
	"encoding/json"
	"net"
	"os"
	"os/exec"
	"strings"
	"sync"
	"testing"
)

// SOYES_BROWSER_TEST is a Python executable with Playwright installed.
// Only a local loopback receiver and fictional song data are used.
func TestTabletBrowser(t *testing.T) {
	python := os.Getenv("SOYES_BROWSER_TEST")
	if python == "" {
		t.Skip("opt-in browser test")
	}
	var mu sync.Mutex
	picks := []Song{
		{Title: "Midnight Drive", Artist: "Arc Meridian", Duration: 253},
		{Title: "Fading Light", Artist: "Echo District", Duration: 215},
		{Title: "Undertow", Artist: "Sea State", Duration: 287},
		{Title: "Ghosts of Kyoto", Artist: "Signal Theory", Duration: 225},
		{Title: "Polychrome", Artist: "Vanta", Duration: 195},
		{Title: "In the Static", Artist: "Northern Lines", Duration: 299},
		{Title: "An Endless Summer", Artist: "Maya Rivers", Duration: 215},
		{Title: "Overload", Artist: "Horizon Club", Duration: 214},
		{Title: "Drift", Artist: "Parkside", Duration: 228},
	}
	now := Playback{Song: Song{Title: "After Dark", Artist: "Neon Atlas", Album: "Nightfall", Duration: 316},
		Position: 122, Playing: true, Volume: 24, Available: true, UpNext: picks[4:7]}
	played := make(map[string]int)
	s, err := start(net.IPv4(127, 0, 0, 1), Options{Room: "Living Room + Kitchen", Title: "Night Shift", Music: picks, Tablet: true, MaxVolume: 35,
		Assets: os.DirFS("../../web"),
		Read:   func() (Playback, error) { mu.Lock(); defer mu.Unlock(); return now, nil },
		Control: func(action string, v int) error {
			mu.Lock()
			defer mu.Unlock()
			played[action]++
			switch action {
			case "play":
				now.Playing = true
			case "pause":
				now.Playing = false
			case "volume":
				now.Volume = v
			case "next":
				now.Song = picks[4]
			}
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	s.mu.Lock()
	for k, n := range []int{5, 4, 3, 2, 1} {
		for i := 0; i < n; i++ {
			_ = s.vote(string(rune('A'+i+6*k)), k+1)
		}
	}
	s.mu.Unlock()
	data, _ := json.Marshal(s.Host())
	cmd := exec.Command(python, "../../tests/tablet.py")
	cmd.Stdin = strings.NewReader(string(data))
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%s: %v", output, err)
	} else {
		t.Log(string(output))
	}
	mu.Lock()
	defer mu.Unlock()
	for _, action := range []string{"play", "pause", "volume", "next"} {
		if played[action] != 1 {
			t.Errorf("%s count %d", action, played[action])
		}
	}
	if now.Volume != 25 {
		t.Errorf("volume %d", now.Volume)
	}
}
