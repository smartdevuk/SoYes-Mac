package catalog

import (
	"net/netip"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"soyes/internal/model"
)

var hostName = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_.-]*$`)

// ParseShare normalizes a user-supplied share to //host/share[/folder].
// UNC paths contain literal filenames. Only smb:// URLs use percent escapes.
// Never accept a password, port, device path or traversal segment.
func ParseShare(raw string) (string, bool) {
	if len(raw) > 8192 {
		return "", false
	}
	switch {
	case strings.HasPrefix(raw, `\\`):
		raw = strings.ReplaceAll(raw, `\`, "/")
	case len(raw) >= 6 && strings.EqualFold(raw[:6], "smb://"):
		if strings.ContainsAny(raw, "?#") || strings.Contains(strings.ToLower(raw), "%2f") {
			return "", false
		}
		u, err := url.Parse(raw)
		if err != nil || u.User != nil || u.Host == "" {
			return "", false
		}
		raw = "//" + u.Host + u.Path
	}
	if len(raw) < 5 || !strings.HasPrefix(raw, "//") || !utf8.ValidString(raw) {
		return "", false
	}
	raw = strings.TrimSuffix(raw, "/")
	host, rest, found := strings.Cut(raw[2:], "/")
	if !found || len(host) > 253 || !hostName.MatchString(host) || strings.Contains(host, "..") {
		return "", false
	}
	if strings.Trim(host, "0123456789.") == "" {
		addr, err := netip.ParseAddr(host)
		if err != nil || !addr.IsPrivate() {
			return "", false
		}
	}
	for _, part := range strings.Split(rest, "/") {
		switch strings.TrimSpace(part) {
		case "", ".", "..":
			return "", false
		}
		if strings.ContainsAny(part, `\:?"<>|*`) || strings.IndexFunc(part, unicode.IsControl) >= 0 {
			return "", false
		}
	}
	return raw, true
}

// ShareFile returns an indexed file's literal network path for direct playback.
// A backslash can be part of a Mac filename. Never turn one into a separator.
func (c *Catalog) ShareFile(id string) (string, bool) {
	db := c.index.Load().db
	r := db.Records[id]
	if r == nil || r.Item.Container {
		return "", false
	}
	for _, source := range db.Roots {
		if source.Path == r.Root && source.Share != "" {
			rel, err := filepath.Rel(r.Root, r.Path)
			if err == nil && filepath.IsLocal(rel) && !strings.Contains(rel, `\`) {
				return source.Share + "/" + filepath.ToSlash(rel), true
			}
		}
	}
	return "", false
}

// A mapped subfolder takes precedence over its parent. Only the configured
// prefix is case-insensitive. Preserve exact spelling beneath the mount.
func mappedPath(roots []root, unc string) (root, string) {
	var best root
	for _, source := range roots {
		n := len(source.Share)
		if n > len(best.Share) && len(unc) > n && unc[n] == '/' && strings.EqualFold(unc[:n], source.Share) {
			best = source
		}
	}
	if best.Share == "" {
		return root{}, ""
	}
	return best, filepath.Join(best.Path, unc[len(best.Share)+1:])
}

// FindFile resolves a local path or Sonos CIFS path against a single snapshot.
// No speaker-supplied path is opened, even if it names a file on this computer.
func (c *Catalog) FindFile(path string) (model.Item, bool) {
	db := c.index.Load().db
	var source root
	if strings.HasPrefix(path, "//") || strings.HasPrefix(path, `\\`) {
		unc, ok := ParseShare(path)
		if !ok {
			return model.Item{}, false
		}
		source, path = mappedPath(db.Roots, unc)
		if path == "" {
			return model.Item{}, false
		}
	}
	r := db.Records[localID(path)]
	if r == nil || r.Item.Container || source.Path != "" && source.Path != r.Root {
		return model.Item{}, false
	}
	return r.Item, true
}
