package blink

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"github.com/agenity-org/agenity/internal/pinned"
	"github.com/agenity-org/agenity/internal/stores"
)

//go:embed connector.yaml
var file []byte

func init() {
	stores.BuiltModels.Register(file, func(w stores.With) (stores.Model, error) { return from(w), nil })
}

// from is the model as it is part of Agenity. The image of an installation has its files in the folder AGENITY_MEANING_FILES, and nothing
// is ever fetched then. On somebody's computer they come from the release of this program, as what reads scans does: whoever connects a
// store for the meaning wants it.
func from(w stores.With) *late {
	if dir := os.Getenv("CHEPHERD_MEANING_FILES"); dir != "" {
		return &late{dir: dir}
	}
	return &late{dir: filepath.Join(w.Folder, "meaning-files"), from: func(f pinned.File) string { return w.From(f.Name) }}
}

// late is a model whose files can come later than Agenity starts.
type late struct {
	dir  string
	from func(pinned.File) string // nil when it is not fetched

	mu    sync.RWMutex // held for reading while the model is asked
	model *Model
	comes bool
	ended bool
}

func (m *late) Name(context.Context) (string, error) { return Name, nil }

// Fetches puts its files into a folder, for a release and for the image of an installation.
func (m *late) Fetches(ctx context.Context, folder string) error {
	return pinned.Fetch(ctx, Files, folder, func(f pinned.File) string { return f.From }, func(int64) {})
}

func (m *late) Of(ctx context.Context, texts []string) ([][]float32, error) {
	if err := m.open(); err != nil {
		return nil, err
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.ended {
		return nil, errEnded
	}
	return m.model.Of(ctx, texts)
}

var errEnded = errors.New("the model for the meaning is not used any more")

func (m *late) open() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	switch {
	case m.ended:
		return errEnded
	case m.model != nil:
		return nil
	case m.comes:
		return errors.New("the model for the meaning is being fetched")
	case m.from != nil && !pinned.Here(Files, m.dir):
		m.comes = true
		go m.fetch()
		return errors.New("the model for the meaning is fetched now")
	}
	var err error
	m.model, err = Open(m.dir)
	return err
}

func (m *late) fetch() {
	if err := pinned.Fetch(context.Background(), Files, m.dir, m.from, func(int64) {}); err != nil {
		fmt.Fprintf(os.Stderr, "memory: the model for the meaning could not be fetched: %v\n", err)
	}
	m.mu.Lock()
	m.comes = false
	m.mu.Unlock()
}

func (m *late) Close() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.ended = true; m.model == nil {
		return nil
	}
	return m.model.Close()
}
