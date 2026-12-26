package runtimehttp

import (
	"crypto/sha256"
	"fmt"
	"io/fs"
	"net/http"
	"path"
	"strings"
)

// dashboardHandler serves the built dashboard, from a folder or from the program
// itself. An address that is no file, and the bare address, lead to the dashboard:
// the first page of the same build is the public one of the website, which tells a
// person who has Agenity open how to get it.
func dashboardHandler(built fs.FS) http.HandlerFunc {
	files := http.FileServerFS(built)
	_, err := fs.Stat(built, "app/index.html")
	hasDashboard := err == nil
	return func(w http.ResponseWriter, r *http.Request) {
		// #143 — unknown API paths return JSON 404, not the SPA's
		// index.html. The "API silently returns marketing HTML"
		// antipattern was a debugging nightmare.
		if strings.HasPrefix(r.URL.Path, "/api/") || strings.HasPrefix(r.URL.Path, "/api-v08/") {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"error":"unknown API path","path":"` + r.URL.Path + `"}`))
			return
		}
		name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		if name == "" {
			name = "."
		}
		found, err := fs.Stat(built, name)
		if err == nil && found.IsDir() { // a folder is its page, never a list of its files
			name = path.Join(name, "index.html")
			_, err = fs.Stat(built, name)
		}
		if err == nil && strings.HasPrefix(name, "_astro/") {
			// The name holds a hash of the content.
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			files.ServeHTTP(w, r)
			return
		}
		if err != nil && strings.HasPrefix(name, "_astro/") {
			// Code of another version, or none. The first page in its place would only
			// give an error that nobody understands.
			http.NotFound(w, r)
			return
		}
		if hasDashboard && (err != nil || name == "index.html") {
			target := "/app/"
			if r.URL.RawQuery != "" {
				target += "?" + r.URL.RawQuery
			}
			w.Header().Set("Cache-Control", "no-cache")
			http.Redirect(w, r, target, http.StatusFound)
			return
		}
		if err != nil {
			name = "index.html"
		}
		// The browser asks each time whether it has the page of this version. The
		// answer lies in the content: a file in the program has no date, and an
		// older version in a folder has an older one.
		w.Header().Set("Cache-Control", "no-cache")
		if page, err := fs.ReadFile(built, name); err == nil {
			w.Header().Set("ETag", fmt.Sprintf(`"%x"`, sha256.Sum256(page)))
		}
		if err != nil {
			http.ServeFileFS(w, r, built, name)
			return
		}
		files.ServeHTTP(w, r)
	}
}
