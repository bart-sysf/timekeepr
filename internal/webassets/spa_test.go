package webassets

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

var site = fstest.MapFS{
	"index.html":             {Data: []byte(`<div id="app"></div>`)},
	"theme-init.js":          {Data: []byte("x")},
	"favicon.svg":            {Data: []byte("<svg/>")},
	"assets/index-3fa1c2.js": {Data: []byte("console.log(1)")},
	".gitkeep":               {Data: nil},
}

func get(h http.Handler, method, target string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(method, target, nil))
	return rec
}

func TestServing(t *testing.T) {
	h := Handler(site)
	tests := []struct {
		method, path string
		status       int
		cache        string
		body         string
	}{
		{"GET", "/", 200, "no-cache", `<div id="app">`},
		{"GET", "/index.html", 200, "no-cache", `<div id="app">`},
		{"HEAD", "/", 200, "no-cache", ""},
		{"GET", "/reports/2026", 200, "no-cache", `<div id="app">`},
		{"GET", "/assets/index-3fa1c2.js", 200, "public, max-age=31536000, immutable", "console.log(1)"},
		{"GET", "/assets/gone.js", 404, "", "not found"},
		{"GET", "/theme-init.js", 200, "no-cache", "x"},
		{"GET", "/favicon.svg", 200, "no-cache", "<svg/>"},
		{"GET", "/.gitkeep", 404, "", "not found"},
		{"GET", "/a/.hidden/b", 404, "", "not found"},
		{"POST", "/", 405, "", "method not allowed"},
		{"DELETE", "/assets/index-3fa1c2.js", 405, "", "method not allowed"},
	}
	for _, tt := range tests {
		rec := get(h, tt.method, tt.path)
		if rec.Code != tt.status {
			t.Errorf("%s %s: status %d, want %d", tt.method, tt.path, rec.Code, tt.status)
			continue
		}
		if tt.cache != "" && rec.Header().Get("Cache-Control") != tt.cache {
			t.Errorf("%s %s: cache %q, want %q", tt.method, tt.path, rec.Header().Get("Cache-Control"), tt.cache)
		}
		if !strings.Contains(strings.ToLower(rec.Body.String()), tt.body) {
			t.Errorf("%s %s: body %q, want %q", tt.method, tt.path, rec.Body, tt.body)
		}
	}
}

func TestMissingBuild(t *testing.T) {
	h := Handler(fstest.MapFS{".gitkeep": {}})
	for _, path := range []string{"/", "/reports/2026"} {
		rec := get(h, "GET", path)
		if rec.Code != 503 || !strings.Contains(rec.Body.String(), `TimeKeepr web assets are not built. Run "make web".`) {
			t.Errorf("%s: %d %q", path, rec.Code, rec.Body)
		}
	}
}
