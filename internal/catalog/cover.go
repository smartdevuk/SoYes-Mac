package catalog

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/dhowden/tag"
)

const maxCover = 16 << 20

func (r *record) artwork() []byte {
	defer func() { recover() }()
	root, err := os.OpenRoot(r.Root)
	if err != nil {
		return nil
	}
	defer root.Close()
	if r.CoverPath != "" {
		if rel, err := filepath.Rel(r.Root, r.CoverPath); err == nil {
			if f, err := root.Open(rel); err == nil {
				defer f.Close()
				data, err := io.ReadAll(io.LimitReader(f, maxCover+1))
				if err == nil && len(data) <= maxCover && validImage(data) {
					return data
				}
			}
		}
	}
	if !r.Embedded {
		return nil
	}
	rel, err := filepath.Rel(r.Root, r.Path)
	if err != nil {
		return nil
	}
	f, err := root.Open(rel)
	if err != nil {
		return nil
	}
	defer f.Close()
	m, err := tag.ReadFrom(reader(f, r.Size))
	if err != nil || m == nil {
		return nil
	}
	if p := m.Picture(); p != nil && len(p.Data) <= maxCover && validImage(p.Data) {
		return p.Data
	}
	return nil
}

func validImage(data []byte) bool {
	switch http.DetectContentType(data) {
	case "image/jpeg", "image/png", "image/webp", "image/gif":
		return true
	}
	return false
}

func (c *Catalog) Cover(w http.ResponseWriter, req *http.Request) {
	if req.Method != http.MethodGet && req.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	id := strings.TrimPrefix(req.URL.Path, "/cover/")
	s := c.index.Load()
	if source := s.artAlias[id]; source != "" {
		id = source
	}
	r := s.db.Records[id]
	if r == nil || r.Item.Container || r.Item.Art == "" {
		http.NotFound(w, req)
		return
	}
	select {
	case c.artSlots <- struct{}{}:
		defer func() { <-c.artSlots }()
	case <-req.Context().Done():
		return
	}
	data := r.artwork()
	if len(data) == 0 {
		http.NotFound(w, req)
		return
	}
	w.Header().Set("Content-Type", http.DetectContentType(data))
	w.Header().Set("Cache-Control", "private, max-age=3600")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = w.Write(data)
}
