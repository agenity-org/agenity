package cmd

import (
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/meaning"
	"github.com/agenity-org/agenity/internal/memory"
)

func TestWhichStoresTheMemoryHas(t *testing.T) {
	for _, name := range []string{"NEO4J_URL", "NEO4J_USER", "NEO4J_DATABASE", "NEO4J_PASSWORD_FILE", "PGVECTOR_URL", "PGVECTOR_PASSWORD_FILE", "MEANING_FILES", "MEANING_URL", "MEANING_MODEL", "MEANING_TOKEN_FILE"} {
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

	// A model that somebody else runs goes before one of Agenity's own.
	t.Setenv("CHEPHERD_MEANING_URL", "http://models.example.com/v1")
	t.Setenv("CHEPHERD_MEANING_MODEL", "embed-default")
	o = memory.Options{}
	connectStores(&o, state)
	if _, is := o.Model.(*meaning.Gateway); !is || len(memory.New(o).Homes()) != 2 {
		t.Errorf("the model behind an address: %T", o.Model)
	}
	t.Setenv("CHEPHERD_MEANING_MODEL", "")
	o = memory.Options{}
	connectStores(&o, state)
	if is = memory.New(o).Homes(); o.Meaning != nil || len(is) != 2 || is[1].For != memory.Meaning || !strings.Contains(is[1].Why, "has no name") {
		t.Errorf("a model without a name: %+v", is)
	}
	t.Setenv("CHEPHERD_MEANING_URL", "")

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
	m := ownModel(t.TempDir())
	if m.from == nil || m.from(meaning.Files[0]) != scanFilesAt(Version)+meaning.Files[0].Name {
		t.Errorf("on a computer of somebody: %+v", m)
	}
	m = &lateModel{dir: t.TempDir()}
	if _, err := m.Of(t.Context(), []string{"flour"}); err == nil || m.comes {
		t.Errorf("a model that is not there says something, or is fetched: %v", err)
	}
}
