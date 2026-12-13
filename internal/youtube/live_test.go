package youtube

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
)

// Explicit opt-in. Never part of CI or the default offline test suite.
func TestPublicVideo(t *testing.T) {
	if os.Getenv("SOYES_LIVE_VIDEO") != "1" {
		t.Skip("Set SOYES_LIVE_VIDEO=1 to check a public Blender Foundation video")
	}
	ctx := context.Background()
	var client Client
	result, err := client.Lookup(ctx, "Big Buck Bunny Blender")
	if err != nil || len(result.Videos) == 0 {
		t.Fatalf("search: %v (%d hits)", err, len(result.Videos))
	}
	t.Log(len(result.Videos), "search results", result.Videos[0])
	result, err = client.Lookup(ctx, "https://youtu.be/aqz-KE-bpKQ?t=1m2s")
	if err != nil {
		t.Fatal(err)
	}
	m := result.Movie
	if m == nil || m.Start != 62 || m.Name == "" || m.Quality == "" {
		t.Fatal("missing video details")
	}
	defer client.Close(m.Key)
	t.Log(m.Name, m.Quality, m.Start)
	srv := httptest.NewServer(&client)
	defer srv.Close()
	for _, track := range []string{"video", "audio"} {
		for _, span := range []string{"bytes=0-4095", "bytes=2200000-2204095", "bytes=-4096"} {
			req, _ := http.NewRequest("GET", srv.URL+"/movie/"+m.Key+"/"+track, nil)
			req.Header.Set("Range", span)
			resp, err := srv.Client().Do(req)
			if err != nil {
				t.Fatal("missing track")
			}
			n, err := io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
			if err != nil || resp.StatusCode != 206 || n != 4096 {
				t.Fatal(track, span, resp.StatusCode, n, err)
			}
			t.Log(track, span, resp.Header.Get("Content-Range"))
		}
	}
}
