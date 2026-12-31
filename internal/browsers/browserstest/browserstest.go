// Package browserstest stands in for the servers that browsers are fetched from.
package browserstest

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/md5" //nolint:gosec // as the store of Google
	"crypto/sha512"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/agenity-org/agenity/internal/browsers"
)

// Store stands in for the registry of npm and for both stores of browsers. It has Playwright of every version, whose Chromium is 77.
type Store struct {
	*httptest.Server
	Asked atomic.Int64
	JS    string // the program of Playwright
	// Spoil answers in its place, when it says true.
	Spoil func(w http.ResponseWriter, r *http.Request) bool
}

// Program is what stands in the program of Playwright about addresses.
const Program = `
  "chromium": {
    "<unknown>": void 0,
    "ubuntu22.04-x64": cftUrl("linux64/chrome-linux64.zip"),
    "ubuntu22.04-arm64": cftUrl("linux-arm64/chrome-linux-arm64.zip"),
  },
  "chromium-headless-shell": {
    "ubuntu22.04-x64": cftUrl("linux64/chrome-headless-shell-linux64.zip"),
    "ubuntu22.04-arm64": cftUrl("linux-arm64/chrome-headless-shell-linux-arm64.zip"),
  },
  "chromium-tip-of-tree": {
    "ubuntu22.04-x64": "builds/chromium-tip-of-tree/%s/chromium-tip-of-tree-linux.zip",
  },
  "firefox": { "ubuntu22.04-x64": "builds/firefox/%s/firefox-ubuntu-22.04.zip" },
  "ffmpeg": {
    "ubuntu22.04-x64": "builds/ffmpeg/%s/ffmpeg-linux.zip",
    "ubuntu22.04-arm64": "builds/ffmpeg/%s/ffmpeg-linux-arm64.zip",
  },
`

// Packed is the package of Playwright, with a program.
func Packed(js string) []byte {
	var out bytes.Buffer
	z := gzip.NewWriter(&out)
	files := tar.NewWriter(z)
	for _, file := range [][2]string{
		{"package/browsers.json", `{"browsers":[{"name":"chromium","revision":"77","browserVersion":"150.0.1.2"},{"name":"chromium-headless-shell","revision":"77","browserVersion":"150.0.1.2"},` +
			`{"name":"firefox","revision":"5","browserVersion":"1"},{"name":"ffmpeg","revision":"9","revisionOverrides":{"mac12":"1"}}]}`},
		{"package/lib/registry.js", js},
	} {
		name, text := file[0], file[1]
		_ = files.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: int64(len(text))})
		_, _ = files.Write([]byte(text))
	}
	_, _ = files.Close(), z.Close()
	return out.Bytes()
}

// Zipped is a browser with one program.
func Zipped(name string) []byte {
	var out bytes.Buffer
	z := zip.NewWriter(&out)
	head := &zip.FileHeader{Name: name, Method: zip.Deflate}
	head.SetMode(0o755)
	w, _ := z.CreateHeader(head)
	_, _ = w.Write([]byte("#!/bin/sh\necho " + name + "\n"))
	w, _ = z.Create(filepath.Dir(name) + "/data.txt")
	_, _ = w.Write([]byte("data"))
	_ = z.Close()
	return out.Bytes()
}

// New opens one.
func New(t testing.TB) *Store {
	s := &Store{JS: Program}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.Asked.Add(1)
		if s.Spoil != nil && s.Spoil(w, r) {
			return
		}
		pack := Packed(s.JS)
		folder, file := filepath.Split(r.URL.Path)
		switch folder {
		case "/npm/playwright-core/":
			sum := sha512.Sum512(pack)
			_ = json.NewEncoder(w).Encode(map[string]any{"version": file, "dist": map[string]string{"integrity": "sha512-" + base64.StdEncoding.EncodeToString(sum[:])}})
		case "/npm/playwright-core/-/":
			_, _ = w.Write(pack)
		case "/google/150.0.1.2/linux64/", "/google/150.0.1.2/linux-arm64/", "/builds/ffmpeg/9/", "/builds/chromium/77/":
			text := Zipped(strings.TrimSuffix(file, ".zip") + "/program")
			sum := md5.Sum(text)
			w.Header().Add("X-Goog-Hash", "crc32c=AAAAAA==")
			w.Header().Add("X-Goog-Hash", "md5="+base64.StdEncoding.EncodeToString(sum[:]))
			w.Header().Set("Content-Length", fmt.Sprint(len(text)))
			_, _ = w.Write(text)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(s.Close)
	return s
}

// Sources are its addresses.
func (s *Store) Sources() browsers.Sources {
	return browsers.Sources{Packages: s.URL + "/npm/", Google: []string{s.URL + "/google/"}, Builds: []string{s.URL + "/"}}
}
