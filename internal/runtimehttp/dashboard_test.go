package runtimehttp

import (
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

// sources are the two places a dashboard comes from: a folder, and the program,
// where files have no date.
func sources(t *testing.T, pages map[string]string) map[string]fs.FS {
	t.Helper()
	dir, inside := t.TempDir(), fstest.MapFS{}
	for name, text := range pages {
		file := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		inside[name] = &fstest.MapFile{Data: []byte(text)}
	}
	return map[string]fs.FS{"a folder": os.DirFS(dir), "the program": inside}
}

func get(built fs.FS, path, etag string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodGet, path, nil)
	if etag != "" {
		r.Header.Set("If-None-Match", etag)
	}
	w := httptest.NewRecorder()
	(&Server{Dashboard: built}).Handler().ServeHTTP(w, r)
	return w
}

func TestTheDashboardIsTheSameFromAFolderAndFromTheProgram(t *testing.T) {
	const page, asset = "no-cache", "public, max-age=31536000, immutable"
	for source, built := range sources(t, map[string]string{
		"index.html":       "the first page",
		"app/index.html":   "the dashboard",
		"logo.svg":         "<svg/>",
		"_astro/a.Dk3x.js": "the code",
	}) {
		for path, want := range map[string]struct {
			code                  int
			text, cache, location string
		}{
			"/":                 {302, "", page, "/app/"},
			"/?token=a&b=c":     {302, "", page, "/app/?token=a&b=c"},
			"/index.html":       {302, "", page, "/app/"},
			"/app/":             {200, "the dashboard", page, ""},
			"/app":              {301, "", page, "app/"},
			"/app/index.html":   {301, "", page, "./"},
			"/logo.svg":         {200, "<svg/>", page, ""},
			"/_astro/a.Dk3x.js": {200, "the code", asset, ""},
			// Of another version.
			"/_astro/a.old.js":  {404, "404 page not found", "", ""},
			"/no/such/page":     {302, "", page, "/app/"},
			"/logo.svg/further": {302, "", page, "/app/"},
			// No list of files.
			"/_astro/": {404, "404 page not found", "", ""},
			"/_astro":  {404, "404 page not found", "", ""},
			// No way out.
			"/app/../../":                {400, "", "", ""},
			"/app/../../etc/passwd":      {400, "", "", ""},
			"/app/%2e%2e/%2e%2e/passwd":  {400, "", "", ""},
			"/app/..%2f..%2fetc/passwd":  {400, "", "", ""},
			"/app/%5c..%5c..%5cpasswd":   {302, "", page, "/app/"},
			"//etc/passwd":               {307, "", "", "/etc/passwd"},
			"/%2fetc/passwd":             {302, "", page, "/app/"},
			"/api/v1/no-such-thing":      {404, `{"error":"unknown API path"`, "", ""},
			"/api-v08/v1/no-such-thing/": {404, `{"error":"unknown API path"`, "", ""},
		} {
			t.Run(source+path, func(t *testing.T) {
				w := get(built, path, "")
				if w.Code != want.code || !strings.HasPrefix(w.Body.String(), want.text) {
					t.Errorf("%d %q, want %d %q", w.Code, w.Body, want.code, want.text)
				}
				if got := w.Header().Get("Cache-Control"); got != want.cache {
					t.Errorf("Cache-Control %q, want %q", got, want.cache)
				}
				if got := w.Header().Get("Location"); got != want.location {
					t.Errorf("Location %q, want %q", got, want.location)
				}
			})
		}
	}
}

func TestTheBrowserKeepsAPageUntilItChanges(t *testing.T) {
	before := sources(t, map[string]string{"index.html": "version 1", "app/index.html": "version 1"})
	after := sources(t, map[string]string{"index.html": "version 2", "app/index.html": "version 2"})
	for source := range before {
		for _, path := range []string{"/app/"} {
			t.Run(source+path, func(t *testing.T) {
				etag := get(before[source], path, "").Header().Get("ETag")
				if w := get(before[source], path, etag); etag == "" || w.Code != http.StatusNotModified {
					t.Errorf("the same page again: %d with the ETag %q", w.Code, etag)
				}
				if w := get(after[source], path, etag); w.Code != http.StatusOK || w.Body.String() != "version 2" {
					t.Errorf("the page of the new version: %d %q", w.Code, w.Body)
				}
			})
		}
	}
}
