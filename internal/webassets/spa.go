package webassets

import (
	"bytes"
	"io"
	"io/fs"
	"net/http"
	"path"
	"strings"
	"time"
)

const (
	immutable = "public, max-age=31536000, immutable"
	noCache   = "no-cache"
)

// Handler serves fsys as a single-page app: files under /assets/ are
// immutable, other files in the root are revalidated, and every other path
// returns index.html so deep links survive a refresh.
func Handler(fsys fs.FS) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			text(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		clean := path.Clean("/" + r.URL.Path)
		for _, segment := range strings.Split(clean, "/") {
			if strings.HasPrefix(segment, ".") {
				text(w, http.StatusNotFound, "not found")
				return
			}
		}
		name := strings.TrimPrefix(clean, "/")
		if name != "" && name != "index.html" {
			if serveFile(w, r, fsys, name, cacheFor(name)) {
				return
			}
			if strings.HasPrefix(clean, "/assets/") {
				text(w, http.StatusNotFound, "not found")
				return
			}
		}
		if !serveFile(w, r, fsys, "index.html", noCache) {
			text(w, http.StatusServiceUnavailable, `TimeKeepr web assets are not built. Run "make web".`)
		}
	})
}

func cacheFor(name string) string {
	if strings.HasPrefix(name, "assets/") {
		return immutable
	}
	return noCache
}

// serveFile serves a regular file and reports whether it exists.
func serveFile(w http.ResponseWriter, r *http.Request, fsys fs.FS, name, cache string) bool {
	info, err := fs.Stat(fsys, name)
	if err != nil || !info.Mode().IsRegular() {
		return false
	}
	f, err := fsys.Open(name)
	if err != nil {
		return false
	}
	defer f.Close()
	data, err := io.ReadAll(f)
	if err != nil {
		return false
	}
	w.Header().Set("Cache-Control", cache)
	http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(data))
	return true
}

func text(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(status)
	_, _ = io.WriteString(w, message+"\n")
}
