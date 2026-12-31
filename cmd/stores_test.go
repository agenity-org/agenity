package cmd

import (
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/meaning"
	"github.com/agenity-org/agenity/internal/memory"
)

func TestWhichStoresTheMemoryHas(t *testing.T) {
	for _, name := range []string{"NEO4J_URL", "NEO4J_USER", "NEO4J_DATABASE", "NEO4J_PASSWORD_FILE", "PGVECTOR_URL", "PGVECTOR_PASSWORD_FILE", "MEANING_FILES"} {
		t.Setenv("CHEPHERD_"+name, "")
	}
	state := t.TempDir()
	o := memory.Options{}
	if connectStores(&o, state); o.Ways != nil || o.Meaning != nil || o.Model != nil || len(memory.New(o).Homes()) != 0 {
		t.Errorf("nobody has named one: %+v", o)
	}

	t.Setenv("CHEPHERD_NEO4J_URL", "bolt://neo4j.example.com:7687")
	t.Setenv("CHEPHERD_PGVECTOR_URL", "postgres://agenity@db.example.com/agenity?sslmode=verify-full")
	t.Setenv("CHEPHERD_MEANING_FILES", "/app/meaning-files")
	o = memory.Options{}
	connectStores(&o, state)
	is := memory.New(o).Homes()
	if len(is) != 2 || is[0].For != memory.Relations || is[1].For != memory.Meaning || is[0].State != memory.Quiet || is[1].Why != "" {
		t.Errorf("both are named: %+v", is)
	}
	if m := o.Model.(*lateModel); m.dir != "/app/meaning-files" || m.from != nil {
		t.Errorf("an installation fetches a model: %+v", m)
	}

	// A wrong address is said, and does not hold Agenity up. The password is nowhere.
	t.Setenv("CHEPHERD_NEO4J_URL", "bolt://neo4j:hidden@neo4j.example.com:7687")
	t.Setenv("CHEPHERD_PGVECTOR_URL", "postgres://agenity:hidden@db.example.com/agenity")
	o = memory.Options{}
	connectStores(&o, state)
	if o.Ways != nil || o.Meaning != nil {
		t.Errorf("an address with a password is used: %+v", o)
	}
	if is = memory.New(o).Homes(); len(is) != 2 || is[0].State != memory.Quiet || !strings.Contains(is[0].Why, "has a password in it") || strings.Contains(is[0].Why+is[1].Why, "hidden") {
		t.Errorf("a wrong address: %+v", is)
	}
}

func TestWhereTheModelForTheMeaningComesFrom(t *testing.T) {
	t.Setenv("CHEPHERD_MEANING_FILES", "")
	m := meaningModel(t.TempDir())
	if m.from == nil || m.from(meaning.Files[0]) != scanFilesAt(Version)+meaning.Files[0].Name {
		t.Errorf("on a computer of somebody: %+v", m)
	}
	m = &lateModel{dir: t.TempDir()}
	if _, err := m.Of("flour"); err == nil || m.comes {
		t.Errorf("a model that is not there says something, or is fetched: %v", err)
	}
}
