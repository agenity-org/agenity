package connectors

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/agenity-org/agenity/internal/codemap"
)

// MapGift draws a map of the code of a project, and answers questions about it.
type MapGift struct {
	// Leaves are folders that the tool leaves in a repository when a person runs it there. They are no code, and no agent hands them over.
	Leaves []string `yaml:"leaves"`
}

var aFolder = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._-]{0,60}$`)

func (m *MapGift) check() error {
	for _, name := range m.Leaves {
		if !aFolder.MatchString(name) {
			return fmt.Errorf("leaves: %q is no name of one folder", name)
		}
	}
	return nil
}

// Leaves are the folders that the tools of the connectors leave in a repository.
func (s *Shelf) Leaves() (all []string) {
	for _, it := range s.All() {
		for _, g := range it.Gives {
			if g.Map != nil {
				all = append(all, g.Map.Leaves...)
			}
		}
	}
	slices.Sort(all)
	return slices.Compact(all)
}

// IsLeft says whether a file of a repository lies in such a folder.
func (s *Shelf) IsLeft(name string) bool {
	in := strings.Split(path.Dir(name), "/")
	return slices.ContainsFunc(s.Leaves(), func(folder string) bool { return slices.Contains(in, folder) })
}

// Mapper is the tool that draws the map of the code, for what was chosen, see Doer.
func (s *Shelf) Mapper(chosen string) (d codemap.Drawer, err error) {
	it, g, err := s.Doer(Map, chosen)
	if err != nil {
		return d, err
	}
	d = codemap.Drawer{ID: it.ID, Name: it.Name}
	d.Tool, err = s.mapOf(it, g)
	return d, err
}

func (s *Shelf) mapOf(it Item, g Gift) (codemap.Tool, error) {
	if g.Form == FormImage {
		tool, _ := codemap.Built.Of(it.ID) // it is there, see checkGift
		return tool, nil
	}
	at, err := s.called(it, g)
	if errors.Is(err, errUnset) {
		return nil, fmt.Errorf("the address of %s is missing", it.Name)
	}
	if err != nil {
		return nil, err
	}
	if g.By != ByAdapter {
		at.client.Timeout = 0 // whoever asks says how long it may take
	}
	return mapService{at, it.sum}, nil
}

// mapService is a tool of somebody else that draws a map: three calls with JSON, see docs/PLUGINS.md.
type mapService struct {
	service
	sum string // of its connector
}

var _ MapService = mapService{}

const (
	mostCode = 20 << 20 // that goes to it in one call
	mostMap  = 20 << 20 // that comes back
)

func (m mapService) Version() (string, error) { return m.sum, nil }

// It works elsewhere. Here is only what goes there and comes back.
func (mapService) ToDraw(int, bool) int64    { return 100 << 20 }
func (mapService) ToAnswer(size int64) int64 { return 3 * size }
func (m mapService) tooMuch(what string) error {
	return fmt.Errorf("%s is too large for %s", what, m.name)
}

type codeFile struct {
	Path string `json:"path"`
	Text string `json:"text"`
}

func (m mapService) Draw(ctx context.Context, d codemap.Drawing) error {
	var files []codeFile
	size := 0
	err := filepath.WalkDir(d.Source, func(path string, e fs.DirEntry, err error) error {
		if err != nil || !e.Type().IsRegular() {
			return err
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if size += len(b); size > mostCode {
			return m.tooMuch("the code")
		}
		name, err := filepath.Rel(d.Source, path)
		files = append(files, codeFile{filepath.ToSlash(name), string(b)})
		return err
	})
	if err != nil {
		return err
	}
	b, err := m.draws(ctx, files)
	if err != nil {
		return err
	}
	return os.WriteFile(d.Map, b, 0o600)
}

func (m mapService) draws(ctx context.Context, files []codeFile) ([]byte, error) {
	a, err := m.sends(ctx, http.MethodPost, "/draw", nil, map[string]any{"files": files})
	if a == nil {
		return nil, err
	}
	defer a.Body.Close()
	if err != nil {
		return nil, err
	}
	if a.StatusCode == http.StatusNoContent {
		return nil, codemap.NoCode
	}
	b, err := io.ReadAll(io.LimitReader(a.Body, mostMap+1))
	switch {
	case err != nil:
		return nil, fmt.Errorf("%s does not answer", m.name)
	case len(b) > mostMap:
		return nil, m.tooMuch("the map")
	case !json.Valid(b):
		return nil, fmt.Errorf("%s answers something that Agenity does not understand", m.name)
	}
	return b, nil
}

func (m mapService) Explain(ctx context.Context, file, node string) (string, error) {
	return m.answers(ctx, "/explain", file, map[string]any{"node": node})
}

func (m mapService) Path(ctx context.Context, file, from, to string) (string, error) {
	return m.answers(ctx, "/path", file, map[string]any{"from": from, "to": to})
}

func (m mapService) answers(ctx context.Context, path, file string, asks map[string]any) (string, error) {
	b, err := os.ReadFile(file)
	if err != nil {
		return "", err
	}
	asks["map"] = json.RawMessage(bytes.TrimSpace(b))
	var a struct{ Text string }
	_, err = m.asks(ctx, http.MethodPost, path, nil, asks, &a)
	return a.Text, err
}

// Works draws a map of one line, to try it.
func (m mapService) Works(ctx context.Context) error {
	_, err := m.draws(ctx, []codeFile{{"try.py", "def one():\n    return 1\n"}})
	return err
}
