package cmd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"github.com/agenity-org/agenity/internal/meaning"
	"github.com/agenity-org/agenity/internal/memory"
	"github.com/agenity-org/agenity/internal/memory/graph"
	"github.com/agenity-org/agenity/internal/memory/vectors"
	"github.com/agenity-org/agenity/internal/pinned"
)

// The other stores of the memory (docs/adr/0061), each by its address and the file that has its password:
//
//	AGENITY_NEO4J_URL        a Neo4j that gets a copy of the relations, bolt://… or neo4j://…
//	AGENITY_NEO4J_USER       its user, neo4j when there is none here
//	AGENITY_NEO4J_DATABASE   its database, the one of the user when there is none here
//	AGENITY_NEO4J_PASSWORD_FILE
//	AGENITY_PGVECTOR_URL     a PostgreSQL with pgvector that finds what means nearly the same, postgres://user@host/database
//	AGENITY_PGVECTOR_PASSWORD_FILE
//	AGENITY_MEANING_URL      where the model for it answers, in the form of OpenAI: https://host/v1
//	AGENITY_MEANING_MODEL    its name there
//	AGENITY_MEANING_TOKEN_FILE
//	AGENITY_MEANING_FILES    or the folder of a small model that Agenity runs itself

// connectStores adds those that are named. With an address that cannot be one, Agenity starts all the same and uses its own database.
func connectStores(o *memory.Options, stateDir string) {
	cannot := func(name, what string, err error) {
		fmt.Fprintf(os.Stderr, "memory: %s: %v\n", name, err)
		o.Unusable = append(o.Unusable, memory.HomeState{Name: name, For: what, State: memory.Quiet, Why: err.Error()})
	}
	if at := os.Getenv("CHEPHERD_NEO4J_URL"); at != "" {
		s, err := graph.Open(graph.Options{Address: at, User: os.Getenv("CHEPHERD_NEO4J_USER"), Database: os.Getenv("CHEPHERD_NEO4J_DATABASE"), Password: os.Getenv("CHEPHERD_NEO4J_PASSWORD_FILE")})
		if err != nil {
			cannot("Neo4j", memory.Relations, err)
		} else {
			o.Ways = s
		}
	}
	if at := os.Getenv("CHEPHERD_PGVECTOR_URL"); at != "" {
		s, err := vectors.Open(vectors.Options{Address: at, Password: os.Getenv("CHEPHERD_PGVECTOR_PASSWORD_FILE")})
		if err != nil {
			cannot("PostgreSQL with pgvector", memory.Meaning, err)
		} else {
			model, err := meaningModel(stateDir)
			if err != nil {
				cannot("PostgreSQL with pgvector", memory.Meaning, err)
			} else {
				o.Meaning, o.Model = s, model
			}
		}
	}
}

// meaningModel is the model that somebody else runs, or the small one of Agenity's own. That one is where the image of an
// installation has it, and nothing is ever fetched then. On somebody's computer it comes from the release of this program, as what
// reads scans does: whoever names a PostgreSQL with pgvector wants it.
func meaningModel(stateDir string) (memory.Model, error) {
	if at := os.Getenv("CHEPHERD_MEANING_URL"); at != "" {
		return meaning.NewGateway(at, os.Getenv("CHEPHERD_MEANING_MODEL"), os.Getenv("CHEPHERD_MEANING_TOKEN_FILE"))
	}
	return ownModel(stateDir), nil
}

func ownModel(stateDir string) *lateModel {
	if dir := os.Getenv("CHEPHERD_MEANING_FILES"); dir != "" {
		return &lateModel{dir: dir}
	}
	return &lateModel{dir: filepath.Join(stateDir, "meaning-files"), from: func(f pinned.File) string { return scanFilesAt(Version) + f.Name }}
}

// lateModel is a model whose files can come later than Agenity starts.
type lateModel struct {
	dir  string
	from func(pinned.File) string // nil when it is not fetched

	mu    sync.Mutex
	model *meaning.Model
	comes bool
}

func (m *lateModel) Name(context.Context) (string, error) { return meaning.Name, nil }

func (m *lateModel) Of(ctx context.Context, texts []string) ([][]float32, error) {
	model, err := m.open()
	if err != nil {
		return nil, err
	}
	return model.Of(ctx, texts)
}

func (m *lateModel) open() (*meaning.Model, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	switch {
	case m.model != nil:
		return m.model, nil
	case m.comes:
		return nil, errors.New("the model for the meaning is being fetched")
	case m.from != nil && !pinned.Here(meaning.Files, m.dir):
		m.comes = true
		go m.fetch()
		return nil, errors.New("the model for the meaning is fetched now")
	}
	var err error
	m.model, err = meaning.Open(m.dir)
	return m.model, err
}

func (m *lateModel) fetch() {
	if err := pinned.Fetch(context.Background(), meaning.Files, m.dir, m.from, func(int64) {}); err != nil {
		fmt.Fprintf(os.Stderr, "memory: the model for the meaning could not be fetched: %v\n", err)
	}
	m.mu.Lock()
	m.comes = false
	m.mu.Unlock()
}
