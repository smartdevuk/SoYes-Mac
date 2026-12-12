package catalog

import (
	"fmt"
	"net/url"
	"path/filepath"
	"strings"
)

type volume struct{ Path, Share string }

// A mounted SMB source looks like //WORK;user@server/share. Remove any
// credentials before decoding the path. Never store or return a login name.
func shareFromMount(source string) string {
	if !strings.HasPrefix(source, "//") {
		return ""
	}
	authority, rest, ok := strings.Cut(source[2:], "/")
	if !ok {
		return ""
	}
	host := authority[strings.LastIndexByte(authority, '@')+1:]
	if strings.Contains(strings.ToLower(rest), "%2f") {
		return ""
	}
	decoded, err := url.PathUnescape(rest)
	if err != nil {
		decoded = rest
	}
	result, _ := ParseShare("//" + host + "/" + decoded)
	return result
}

func enclosingMount(path string, list []volume) volume {
	best := volume{}
	for _, v := range list {
		if len(v.Path) > len(best.Path) && (path == v.Path || strings.HasPrefix(path, v.Path+"/")) {
			best = v
		}
	}
	return best
}

func mountedShare(path string, list []volume) string {
	if !filepath.IsAbs(path) || strings.Contains(path, `\`) {
		return ""
	}
	path = filepath.Clean(path)
	mount := enclosingMount(path, list)
	if mount.Share == "" {
		return ""
	}
	result, _ := ParseShare(mount.Share + strings.TrimPrefix(path, mount.Path))
	return result
}

func localVolume(share string, list []volume) string {
	// Match the full host and shared folder, never just the leaf volume name.
	var best volume
	for _, v := range list {
		n := len(v.Share)
		if n <= len(best.Share) || n > len(share) || (n < len(share) && share[n] != '/') || !strings.EqualFold(v.Share, share[:n]) {
			continue
		}
		best = v
	}
	if best.Path == "" {
		return ""
	}
	return filepath.Join(best.Path, share[len(best.Share):])
}

func (r root) network() bool {
	return r.Share != "" || strings.HasPrefix(r.Path, "/Volumes/")
}

func (c *Catalog) checkMounts(roots []root, previous map[string]string) (map[string]string, map[string]bool) {
	mounts := make(map[string]string)
	failed := make(map[string]bool)
	list := volumes()
	for _, source := range roots {
		if !source.network() {
			continue
		}
		path := source.Path
		old := previous[path]
		v := enclosingMount(path, list)
		current := v.Path
		// Two NAS devices can get the same /Volumes name on consecutive visits.
		// Preserve the old index when a different share takes over that location.
		if v.Share != "" {
			current += "\x00" + strings.ToLower(v.Share)
		}
		if old != "" && old != current || strings.HasPrefix(path, "/Volumes/") && current == "" {
			failed[pathKey(path)] = true
			c.report(fmt.Errorf("volume unavailable. Kept the previous index for %s", path))
			current = old
		}
		if current != "" {
			mounts[path] = current
		}
	}
	return mounts, failed
}
