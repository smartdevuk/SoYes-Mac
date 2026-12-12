package audio

import (
	"strings"

	"soyes/internal/catalog"
)

const cifs = "x-file-cifs://"

// Convert filenames as literal bytes. URL parsing the input would change
// names containing %, +, # and & before the speaker opened the file.
func shareURI(path string) (string, bool) {
	path, ok := catalog.ParseShare(path)
	if !ok {
		return "", false
	}
	host, rest, _ := strings.Cut(path[2:], "/")
	if !strings.Contains(rest, "/") {
		return "", false
	}
	const hex = "0123456789ABCDEF"
	var b strings.Builder
	b.WriteString(cifs + host + "/")
	for i := 0; i < len(rest); i++ {
		ch := rest[i]
		if ch >= 'a' && ch <= 'z' || ch >= 'A' && ch <= 'Z' || ch >= '0' && ch <= '9' || strings.IndexByte("/-_.~", ch) >= 0 {
			b.WriteByte(ch)
		} else {
			b.WriteByte('%')
			b.WriteByte(hex[ch>>4])
			b.WriteByte(hex[ch&15])
		}
	}
	return b.String(), b.Len() <= 8192
}

// The result is only used for a catalogue lookup, never a filesystem open.
func sharePath(uri string) (string, bool) {
	if len(uri) > 8192 || len(uri) <= len(cifs) || !strings.EqualFold(uri[:len(cifs)], cifs) || strings.ContainsAny(uri, "?#") {
		return "", false
	}
	unc, ok := catalog.ParseShare("smb://" + uri[len(cifs):])
	if !ok || strings.Count(unc, "/") < 4 {
		return "", false
	}
	return unc, true
}
