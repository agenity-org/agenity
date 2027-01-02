package anyengine_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/builtin"
	"github.com/agenity-org/agenity/internal/connectors"
	"github.com/agenity-org/agenity/internal/connectors/connectorstest"
	"github.com/agenity-org/agenity/internal/persistence/sqlite"
	"github.com/agenity-org/agenity/internal/rules"
	"github.com/agenity-org/agenity/internal/runtime"
)

// installation is one Agenity that begins again and again, with what persons have chosen in it.
type installation struct {
	t     *testing.T
	dir   string
	store *sqlite.Store
	book  *rules.Book
}

func installed(t *testing.T) *installation {
	t.Helper()
	connectorstest.Brings(t, shipyard, harbour)
	i := &installation{t: t, dir: t.TempDir()}
	store, err := sqlite.NewStore(t.Context(), filepath.Join(i.dir, "agenity.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	i.store = store
	if i.book, err = rules.Open(t.Context(), store.Rules()); err != nil {
		t.Fatal(err)
	}
	return i
}

func (i *installation) chooses(connector string) {
	i.t.Helper()
	if err := i.book.LetDo(i.t.Context(), "ada", "", connectors.Place, connector); err != nil {
		i.t.Fatal(err)
	}
}

func (i *installation) begins() *runtime.Runtime {
	i.t.Helper()
	alone(i.t)
	r, err := runtime.NewIn(i.dir, i.dir, i.store)
	if err != nil {
		i.t.Fatal(err)
	}
	i.t.Cleanup(r.Close)
	r.KeepRules(i.book)
	r.ReapOrphanContainers()
	return r
}

func TestAPersonChoosesWhatStartsTheAgents(t *testing.T) {
	yard, port := program(t, "shipyard"), program(t, "harbour")
	shut["harbour"] = ""
	i := installed(t)

	r := i.begins()
	if is := r.StartsHere(); is.By != "shipyard" || is.Chosen != "" || is.Next != nil || len(is.Can) < 2 {
		t.Errorf("before anybody chose: %+v", is)
	}
	i.chooses("harbour")
	if is := r.StartsHere(); is.By != "shipyard" || is.Chosen != "harbour" || is.Next == nil || *is.Next != "harbour" {
		t.Errorf("before the next start: %+v", is)
	}
	r.Close()
	yard.leaves("old")

	r = i.begins()
	if is := r.StartsHere(); is.By != "harbour" || is.Chosen != "harbour" || is.Next != nil {
		t.Errorf("after it: %+v", is)
	}
	if said := yard.calls(); !strings.Contains(said, "-old\n") {
		t.Errorf("what the one of before has left stays there:\n%s", said)
	}
	if _, _, err := r.Spawn(runtime.SpawnSpec{Name: "ann", AgentSlug: "sovereign-shell"}); err != nil {
		t.Fatal(err)
	}
	port.wait(t, "--fast run ")
	if said := yard.calls(); strings.Contains(said, " run ") {
		t.Errorf("the other one starts it:\n%s", said)
	}
	r.Close()

	yard.forgets()
	r = i.begins()
	if said := yard.calls(); said != "" {
		t.Errorf("the one of before is empty, and is asked again:\n%s", said)
	}
}

// Nothing takes the place of what was chosen by itself: no other engine, and no start beside Agenity.
func TestWhatWasChosenAndCannotStartsNothing(t *testing.T) {
	for what, c := range map[string]struct{ chosen, harbour, says string }{
		"it cannot now":               {"harbour", "the harbour is shut", "the harbour is shut. It was chosen on the page Connectors"},
		"somebody switched it off":    {"harbour", "", "Harbour is switched off on the page Connectors"},
		"nobody is to do it":          {builtin.Nobody, "", "is not there any more"},
		"it was taken away":           {builtin.Gone, "", "is not there any more"},
		"this image does not have it": {"dry-dock", "", "is not there any more"},
	} {
		t.Run(what, func(t *testing.T) {
			yard, port := program(t, "shipyard"), program(t, "harbour")
			shut["harbour"] = c.harbour
			t.Cleanup(func() { shut["harbour"] = usuallyShut })
			i := installed(t)
			i.chooses(c.chosen)
			if what == "somebody switched it off" {
				if err := connectors.Here.Switch("harbour", connectors.Place, "harbour", false); err != nil {
					t.Fatal(err)
				}
			}
			r := i.begins()
			if by := r.StartedBy(); by != "" {
				t.Errorf("the agents start with %s", by)
			}
			_, _, err := r.Spawn(runtime.SpawnSpec{Name: "ann", AgentSlug: "sovereign-shell"})
			if err == nil || !strings.Contains(err.Error(), c.says) {
				t.Errorf("the agent starts, or nobody hears why not: %v", err)
			}
			if said := yard.calls() + port.calls(); strings.Contains(said, " run ") {
				t.Errorf("one of them was asked for\n%s", said)
			}
		})
	}
}

// One that is switched off is not taken either where nobody chose.
func TestOneThatIsSwitchedOffIsPassedOver(t *testing.T) {
	program(t, "shipyard")
	program(t, "harbour")
	shut["harbour"] = ""
	t.Cleanup(func() { shut["harbour"] = usuallyShut })
	i := installed(t)
	if err := connectors.Here.Switch("shipyard", connectors.Place, "shipyard", false); err != nil {
		t.Fatal(err)
	}
	if by := i.begins().StartedBy(); by == "shipyard" || by == "" {
		t.Errorf("the agents start with %q", by)
	}
}
