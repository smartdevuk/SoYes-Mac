package main

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

type releaseRoundTrip func(*http.Request) (*http.Response, error)

func (r releaseRoundTrip) RoundTrip(req *http.Request) (*http.Response, error) { return r(req) }

func TestReleaseCheck(t *testing.T) {
	for platform, want := range map[string]string{"windows": "SoYes", "darwin": "SoYes-Mac", "linux": "SoYes-Linux", "other": ""} {
		if releaseProject(platform) != want {
			t.Errorf("wrong project for %s", platform)
		}
	}
	valid := `{"draft":false,"prerelease":false,"tag_name":"v3.12.14","html_url":"https://example.invalid/"}`
	for _, tc := range []struct {
		status     int
		body, want string
	}{
		{200, valid, "3.12.14"}, {404, valid, ""}, {403, valid, ""}, {429, valid, ""}, {302, valid, ""},
		{200, strings.Replace(valid, "false", "true", 1), ""}, {200, strings.Replace(valid, "false", "true", 2), ""},
		{200, strings.Replace(valid, "v3.12.14", "v3.12.14-rc.1", 1), ""}, {200, `{"tag_name":"v3.2.0"}`, ""},
		{200, valid + "x", ""}, {200, valid + strings.Repeat(" ", maxReleaseBytes), ""},
	} {
		calls := 0
		version, err := latestVersion("SoYes", releaseRoundTrip(func(r *http.Request) (*http.Response, error) {
			calls++
			if r.Method != "GET" || r.URL.String() != "https://api.github.com/repos/smartdevuk/SoYes/releases/latest" || r.Body != nil ||
				r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" || r.Header.Get("User-Agent") != "SoYes-Update-Check" {
				t.Fatal("unexpected request")
			}
			return &http.Response{StatusCode: tc.status, Header: http.Header{"Location": []string{"https://example.invalid/"}}, Body: io.NopCloser(strings.NewReader(tc.body))}, nil
		}))
		if version != tc.want || (err != nil) != (tc.want == "") || calls != 1 {
			t.Errorf("status %d got %q %v, calls=%d", tc.status, version, err, calls)
		}
	}
}
func TestReleasePage(t *testing.T) {
	for _, input := range []string{"3.0", "4.3.1\n", "3.2.1-beta", "v3.2.1", "03.2.0", "3.2.1/../../", "https://example.invalid", "3.2.1?x", "0.1.1234567"} {
		if _, err := releasePage("SoYes", input); err == nil {
			t.Errorf("unexpected release %q", input)
		}
	}
	base := "https://github.com/smartdevuk/SoYes-Mac/releases"
	for version, want := range map[string]string{"": base, "3.10.8": base + "/tag/v3.10.8"} {
		got, err := releasePage("SoYes-Mac", version)
		if got != want || err != nil {
			t.Fatalf("%s %v", got, err)
		}
	}
}
