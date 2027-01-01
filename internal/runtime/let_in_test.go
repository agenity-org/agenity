package runtime

import (
	"cmp"
	"errors"
	"path/filepath"
	"testing"

	"github.com/agenity-org/agenity/internal/persistence/sqlite"
	"github.com/agenity-org/agenity/internal/rights"
)

// Agents run beside Agenity, and one of somebody whom nobody here has let in waits there, another one in another place. Neither begins, moves
// or comes back before they are let in, and each says why.
func TestAnAgentOfAStrangerWaitsWhereverItWouldRun(t *testing.T) {
	store, err := sqlite.NewStore(t.Context(), filepath.Join(t.TempDir(), "rights.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	book, err := rights.Open(t.Context(), store.ProjectPeople())
	if err != nil {
		t.Fatal(err)
	}
	stranger := true
	book.Strangers(func(person string) bool { return stranger && person == "eve" }, func() bool { return true })
	r := &Runtime{desired: map[string]*desired{}, memory: func() memoryLeft { return memoryLeft{} }}
	r.KnowRights(book)
	for _, where := range []string{"", "kubernetes"} {
		id := cmp.Or(where, here)
		r.desired[id] = &desired{id: id, spec: SpawnSpec{Name: id, AgentSlug: "claude-code", Where: where, For: "eve"}, state: stateWaiting}
	}
	if d, _ := r.nextBack(); d != nil {
		t.Errorf("%s starts", d.id)
	}
	for id, d := range r.desired {
		if d.state != stateWaiting || d.lastError != rights.ErrNotLetIn.Error() {
			t.Errorf("%s: %v, %q", id, d.state, d.lastError)
		}
		for _, to := range []string{here, "kubernetes"} {
			if err := r.couldRead(r.startsThere(id, to, false)); !errors.Is(err, rights.ErrNotLetIn) {
				t.Errorf("%s moves to %s: %v", id, to, err)
			}
		}
		if r.handsOverLocked(d, nil, false) != nil {
			t.Errorf("the next one for %s would begin", id)
		}
	}
	// One in no project is for whoever ordered it alone, and not for them either.
	for _, project := range []string{"default", trialTeam} {
		if may := r.personIn([]string{project}, "eve", "eve", (*rights.Book).In); may.Has(rights.OrderWork) || !may.Has(rights.ReadHistory) {
			t.Errorf("in %s they may %q", project, may)
		}
	}

	stranger = false
	r.TriesWaiting()
	for range r.desired {
		if d, _ := r.nextBack(); d == nil {
			t.Error("they are let in, and one does not start")
		}
	}
	if may := r.personIn([]string{"default"}, "eve", "eve", (*rights.Book).In); !may.Has(rights.OrderWork) {
		t.Errorf("they may %q", may)
	}
}
