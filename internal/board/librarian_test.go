package board

import (
	"context"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/board/boardtest"
	"github.com/agenity-org/agenity/internal/memory"
	"github.com/agenity-org/agenity/internal/persistence/sqlite"
)

// What is said at a Git server is found a moment later, whoever said it, and what is deleted there is
// not. The same is not asked for twice.
func TestTheMemoryHearsWhatIsSaidAtTheTickets(t *testing.T) {
	each(t, func(t *testing.T, h *boardtest.Host) {
		now := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
		h.Clock = func() time.Time { return now }
		ctx, b, s := t.Context(), open(t, h, h.Token), scribe(t, h, nil)
		store, err := sqlite.NewStore(ctx, filepath.Join(t.TempDir(), "memory.db"))
		if err != nil {
			t.Fatal(err)
		}
		defer store.Close()
		l := NewLibrarian(s.stateDir)
		l.Memory = memory.New(memory.Options{Store: store.Memory(), Server: l.Server, Mirror: func(context.Context, string) (string, string, error) { return "", "", nil }})
		s.Librarian = l
		who := memory.Reader{Project: h.Repo()}
		ask := func(words string) *memory.Answer {
			t.Helper()
			a, err := l.Memory.Search(ctx, who, memory.Question{Words: words})
			if err != nil {
				t.Fatal(err)
			}
			return a
		}
		read := func() {
			t.Helper()
			err := s.Read(ctx, h.Repo())
			if err != nil {
				t.Log(err)
			}
			for l.once(ctx); len(l.news) > 0; {
				<-l.news
				l.once(ctx)
			}
		}
		do := func(err error) {
			t.Helper()
			if err != nil {
				t.Fatal(err)
			}
		}

		if a := ask("hinge"); len(a.Silent) != 2 {
			t.Errorf("before anything was read the answer hides that: %+v", a)
		}
		door, err := b.Create(ctx, "The door squeaks", "In the evening.\n\nWritten by the agent `lea` in Agenity.")
		do(err)
		_, err = b.Comment(ctx, door.Number, "It is the hinge, says the locksmith.")
		do(err)
		h.Push("ada", "ticket-1-door")
		pull, err := b.Offer(ctx, Fork{Own: true, Branch: "main", Repo: h.Repo(), Owner: "ada", ID: 1}, "ticket-1-door", "Oil", "A drop of linseed oil. Closes #1")
		do(err)
		read()
		a := ask("What does the locksmith say?")
		if len(a.Results) != 1 || !strings.HasPrefix(a.Results[0].ID, "ticket:1") || !strings.Contains(a.Results[0].ID, "#comment-") || a.Results[0].Link == "" {
			t.Fatalf("a comment is not found: %+v", a)
		}
		if h.Kind == "gitea" { // the stand-in writes it as GitHub does
			pull.URL = strings.Replace(pull.URL, "/pull/", "/pulls/", 1)
		}
		if a := ask("linseed"); len(a.Results) != 1 || !strings.HasPrefix(a.Results[0].ID, "change:") || a.Results[0].Link != pull.URL {
			t.Errorf("a pull request, with the address %s: %+v", pull.URL, a)
		}
		if a := ask("Agenity"); len(a.Results) != 0 {
			t.Errorf("the line that Agenity writes under a text is in the memory: %+v", a)
		}

		// Nothing is asked for that has not changed.
		before := h.Requests()
		do(s.Read(ctx, h.Repo()))
		asked := h.Requests() - before
		<-l.news
		before = h.Requests()
		l.once(ctx)
		if n := h.Requests() - before; n != 0 {
			t.Errorf("without news the memory asks the server %d times, beside %d of the log", n, asked)
		}

		now = now.Add(3 * time.Hour)
		_, err = b.Comment(ctx, door.Number, "The carpenter disagrees.")
		do(err)
		read()
		if a := ask("carpenter"); len(a.Results) != 1 {
			t.Errorf("a new comment at an old ticket is not found: %+v", a)
		}

		// The server is silent for a while. What is known stays, and the answer says so.
		h.Fail(http.StatusInternalServerError)
		read()
		if a := ask("carpenter"); len(a.Results) != 1 || !slices.ContainsFunc(a.Silent, func(s memory.Silent) bool { return s.Source == memory.Tickets && s.Why != "" }) {
			t.Errorf("a silent server is not named: %+v", a)
		}
		h.Fail(0)
		read()
		if a := ask("carpenter"); slices.ContainsFunc(a.Silent, func(s memory.Silent) bool { return s.Source == memory.Tickets }) {
			t.Errorf("the server answers again, and is still named as silent: %+v", a.Silent)
		}

		// Somebody deletes the ticket there.
		h.Lose(door.Number)
		s.of(h.Repo()).whole = time.Time{} // as after some hours
		read()
		if a := ask("carpenter"); len(a.Results) != 0 {
			t.Errorf("a ticket that was deleted is still found: %+v", a)
		}
	})
}

// Many tickets come in turns, the newest first, and meanwhile the answers say what is missing.
func TestManyTicketsComeInTurns(t *testing.T) {
	h := boardtest.New(t, "github")
	for range mostTalks + 30 {
		h.Add(boardtest.Issue{Title: "A door", Text: "It squeaks.", Comments: []string{"Oil helps."}})
	}
	s := scribe(t, h, nil)
	store, err := sqlite.NewStore(t.Context(), filepath.Join(t.TempDir(), "memory.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	l := NewLibrarian(s.stateDir)
	l.Memory = memory.New(memory.Options{Store: store.Memory(), Server: l.Server})
	s.Librarian = l
	if err := s.Read(t.Context(), h.Repo()); err != nil {
		t.Fatal(err)
	}
	<-l.news
	l.once(t.Context())
	who := memory.Reader{Project: h.Repo()}
	a, err := l.Memory.Search(t.Context(), who, memory.Question{Words: "oil"})
	if err != nil || !slices.ContainsFunc(a.Silent, func(s memory.Silent) bool { return s.Why == "30 of them are not read yet." }) {
		t.Errorf("after the first turn: %+v, %v", a.Silent, err)
	}
	if len(l.news) == 0 {
		t.Fatal("the rest has no turn")
	}
	<-l.news
	l.once(t.Context())
	all, err := l.Memory.Talks(t.Context(), h.Repo())
	if err != nil || len(all) != mostTalks+30 || len(l.news) != 0 {
		t.Errorf("after the second turn there are %d, %v", len(all), err)
	}
}
