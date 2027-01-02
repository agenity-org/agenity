// Package browserstest stands in for a tool that has browsers, and for the server that they are fetched from. Nobody has such a tool: the
// real ones are in connectors/.
package browserstest

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/md5" //nolint:gosec // as some stores have it
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/agenity-org/agenity/internal/browsers"
)

// What stands in for a tool: tests written with Heron drive a Kestrel.
const (
	ID, Name, Has = "heron", "Heron", "Kestrel"
	// LockFile is where a project names its version, and Folder the variable with the folder of the browser.
	LockFile, Folder = "heron.lock", "HERON_BROWSERS"
	// Program is where the browser lies in that folder.
	Program = "kestrel-77/kestrel-linux/program"
	// Misses, MissesOther and NoLibraries are what the tests write when they do not find it, or want another one, or it does not start.
	Misses, MissesOther, NoLibraries = "Heron finds no browser at /x/kestrel-77/kestrel", "Heron finds no browser at /x/osprey-5/osprey", "Heron misses libraries of the system"
	// Asks is how often the server is asked for one browser: once by the tool, and twice for each of its parts.
	Asks = 7
)

// Lock is the file of a project that names a version.
func Lock(version string) string { return "# by heron\nheron " + version + "\n" }

// Parts are the folders of one browser.
var Parts = []string{"kestrel-77", "kestrel_small-77", "films-9"}

// Known is what the connector of such a tool says, when its files lie below an address.
func Known(from string) browsers.Known {
	return browsers.Known{
		Has:     Has,
		Version: []browsers.Names{{Files: []string{LockFile, "nest.yaml"}, Words: `(?m)^heron (\S+)$`}},
		From:    []string{from},
		Sets:    map[string]string{Folder: "{folder}", "HERON_FETCHES": "no"},
		Lacks:   browsers.Lacks{Browser: "Heron finds no browser", Libraries: "Heron misses libraries", Display: "Heron sees no display"},
		Others:  map[string]browsers.Words{"Osprey": `no browser at \S*/osprey-\d+/`, "Plover": `no browser at \S*/plover-\d+/`},
		// It is a command that nobody has.
		Libraries: "heron libraries",
	}
}

// Connector is the file of a connector with that tool, which answers at an address. Its files lie below from.
func Connector(address, from string) string {
	text, err := yaml.Marshal(map[string]any{"version": "agenity.org/v1", "kind": "connector", "id": ID, "name": Name, "about": "Brings the browser for tests written with Heron.", "gives": []any{struct {
		Kind, Address  string
		browsers.Known `yaml:",inline"`
	}{"browser", address, Known(from)}}})
	if err != nil {
		panic(err)
	}
	return string(text)
}

// Store is both. It has each version, whose Kestrel is 77.
type Store struct {
	*httptest.Server
	Asked atomic.Int64
	Told  atomic.Int64 // how often somebody has asked Tool for the files
	// From are other addresses than its own for each part, which are asked first.
	From []string
	// Spoil answers in its place, when it says true.
	Spoil func(w http.ResponseWriter, r *http.Request) bool
}

// Zipped is a part with one program, which says its name.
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

func partOf(folder string) []byte {
	name, _, _ := strings.Cut(folder, "-")
	return Zipped(name + "-linux/program")
}

// Sum is that of a part.
func Sum(folder string) string {
	sum := sha256.Sum256(partOf(folder))
	return hex.EncodeToString(sum[:])
}

// New opens one with https, whose certificate its Kept knows.
func New(t testing.TB) *Store { return open(t, httptest.NewTLSServer) }

// Plain opens one that anybody can ask, for a program of its own. Its files need their sums.
func Plain(t testing.TB) *Store { return open(t, httptest.NewServer) }

func open(t testing.TB, server func(http.Handler) *httptest.Server) *Store {
	s := &Store{}
	s.Server = server(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/tool/files" { // as a connector has it
			var about struct{ Version, Processor string }
			if err := json.NewDecoder(r.Body).Decode(&about); err != nil || about.Processor == "" || r.Method != http.MethodPost {
				http.Error(w, "want a version and a processor", http.StatusBadRequest)
				return
			}
			s.Told.Add(1)
			_ = json.NewEncoder(w).Encode(map[string]any{"files": s.files(Parts)})
			return
		}
		s.Asked.Add(1)
		if s.Spoil != nil && s.Spoil(w, r) {
			return
		}
		folder, is := strings.CutSuffix(strings.TrimPrefix(r.URL.Path, "/"), ".zip")
		switch {
		case is && strings.Contains(strings.Join(Parts, " ")+" ", folder+" "):
			text := partOf(folder)
			sum := md5.Sum(text)
			w.Header().Add("X-Store-Hash", "crc32c=AAAAAA==")
			w.Header().Add("X-Store-Hash", "md5="+base64.StdEncoding.EncodeToString(sum[:]))
			w.Header().Set("Content-Length", fmt.Sprint(len(text)))
			_, _ = w.Write(text)
		case strings.HasPrefix(r.URL.Path, "/versions/"):
			_, _ = w.Write([]byte(strings.Join(Parts, "\n")))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(s.Close)
	return s
}

// Tool is the address of the tool for its connector.
func (s *Store) Tool() string { return s.URL + "/tool" }

// Kept are browsers in a folder, which come from here.
func (s *Store) Kept(dir string) *browsers.Kept { return &browsers.Kept{Dir: dir, Client: s.Client()} }

// By is the tool.
func (s *Store) By() browsers.By {
	return browsers.By{ID: ID, Name: Name, Known: Known(s.URL + "/"), Tool: s}
}

// Chosen is the choice of it, whatever the project is.
func (s *Store) Chosen(string) browsers.Choice { return browsers.Choice{By: s.By()} }

// Files reads which parts a version has.
func (s *Store) Files(ctx context.Context, reads browsers.Reads, version, _ string) ([]browsers.File, error) {
	text, err := reads(ctx, s.URL+"/versions/"+version)
	return s.files(strings.Fields(string(text))), err
}

func (s *Store) files(folders []string) (all []browsers.File) {
	for _, folder := range folders {
		one := browsers.File{Folder: folder}
		for _, from := range append(s.From[:len(s.From):len(s.From)], s.URL+"/") {
			one.From = append(one.From, from+folder+".zip")
		}
		if !strings.HasPrefix(s.URL, "https") {
			one.SHA256 = Sum(folder)
		}
		all = append(all, one)
	}
	return all
}
