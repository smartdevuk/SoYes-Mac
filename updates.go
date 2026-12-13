package main

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"runtime"
	"time"
)

// The browser is only ever sent to this project's release pages. Never
// interpret a release body, an asset URL or an installer command as code.
const releaseOwner = "smartdevuk/"
const maxReleaseBytes = 512 << 10

var releaseNumber = regexp.MustCompile(`^(0|[1-9][0-9]{0,5})\.(0|[1-9][0-9]{0,5})\.(0|[1-9][0-9]{0,5})$`)
var errUpdate = errors.New("Couldn’t check GitHub. Check your connection and try again later.")

func releaseProject(platform string) string {
	switch platform {
	case "windows":
		return "SoYes"
	case "darwin":
		return "SoYes-Mac"
	case "linux":
		return "SoYes-Linux"
	}
	return ""
}

func releasePage(project, version string) (string, error) {
	base := "https://github.com/" + releaseOwner + project + "/releases"
	if version == "" {
		return base, nil
	}
	if !releaseNumber.MatchString(version) {
		return "", errors.New("Invalid release number.")
	}
	return base + "/tag/v" + version, nil
}

func latestVersion(project string, transport http.RoundTripper) (string, error) {
	client := &http.Client{
		Transport:     transport,
		Timeout:       9 * time.Second,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse },
	}
	req, err := http.NewRequest("GET", "https://api.github.com/repos/"+releaseOwner+project+"/releases/latest", nil)
	if err != nil {
		return "", errUpdate
	}
	req.Header.Set("User-Agent", "SoYes-Update-Check")
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2026-03-10")
	res, err := client.Do(req)
	if err != nil {
		return "", errUpdate
	}
	defer res.Body.Close()
	if res.StatusCode == 429 || res.StatusCode == 403 {
		return "", errors.New("GitHub is limiting checks. Please try again later.")
	}
	if res.StatusCode != 200 {
		return "", errUpdate
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, maxReleaseBytes+1))
	var info struct {
		Tag        string `json:"tag_name"`
		Draft      *bool  `json:"draft"`
		Prerelease *bool  `json:"prerelease"`
	}
	if err != nil || len(body) > maxReleaseBytes || json.Unmarshal(body, &info) != nil ||
		info.Draft == nil || *info.Draft || info.Prerelease == nil || *info.Prerelease ||
		len(info.Tag) < 2 || info.Tag[0] != 'v' || !releaseNumber.MatchString(info.Tag[1:]) {
		return "", errors.New("Couldn’t verify the published version. View releases on GitHub.")
	}
	return info.Tag[1:], nil
}

func updateAction(action string, body json.RawMessage) (any, error) {
	project := releaseProject(runtime.GOOS)
	if project == "" {
		return nil, errors.New("No release channel for this platform.")
	}
	if action == "updates.check" {
		return latestVersion(project, nil)
	}
	var params struct{ Version string }
	if action != "updates.view" || len(body) > 128 || json.Unmarshal(body, &params) != nil {
		return nil, errors.New("Invalid release request.")
	}
	page, err := releasePage(project, params.Version)
	if err != nil {
		return nil, err
	}
	if err := systemBrowser(page); err != nil {
		return nil, errors.New("Couldn’t open your browser. Visit soyes.app for downloads.")
	}
	return true, nil
}
