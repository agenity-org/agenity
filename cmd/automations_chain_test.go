package cmd

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/automations"
	"github.com/agenity-org/agenity/internal/board"
	"github.com/agenity-org/agenity/internal/board/boardtest"
	"github.com/agenity-org/agenity/internal/delivery"
	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/persistence/sqlite"
	"github.com/agenity-org/agenity/internal/runtime"
)

// installation is a whole one: its own state, log, reader of the Git server, and one automation that makes a ticket.
type installation struct {
	t       *testing.T
	e       *automations.Engine
	scribe  *board.Scribe
	state   string
	project string
	id      string
	holders map[int]ledger.By // who has which ticket here
	rounds  []delivery.Round
}

func installs(t *testing.T, git *boardtest.Host, when automations.Event) *installation {
	t.Helper()
	rt, err := runtime.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(rt.Close)
	store, err := sqlite.NewStore(t.Context(), filepath.Join(t.TempDir(), "a.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	log := ledger.Open(store.Ledger())
	rt.KeepLog(log)
	if err := runtime.SaveGitProviders(rt.StateDir(), []*runtime.GitProvider{{ID: "1", Kind: runtime.GitProviderKind(git.Kind), RepoURL: git.URL, Token: git.Token, CommitName: "Ada"}}); err != nil {
		t.Fatal(err)
	}
	h := &installation{t: t, state: rt.StateDir(), project: runtime.RepoAddress(git.Repo()), holders: map[int]ledger.By{}}
	h.scribe = board.NewScribe(h.state, log, func(string) map[int]ledger.By { return h.holders })
	h.scribe.Librarian = board.NewLibrarian(h.state)
	h.reads()
	events := newProjectEvents(log, nil, h.scribe.Librarian)
	events.reds = func(string) []delivery.Round { return h.rounds }
	post := automationPost{rt, h.state, func(string, string) error { return nil }, func(string, time.Time) []runtime.SentMessage { return nil }}
	agent := &saysAtOnce{says: automations.Result{Kind: automations.Ticket, Title: "Follow up", Text: "Check what came in."}}
	if h.e, err = automations.New(t.Context(), automations.Options{Store: store.Automations(), Here: agent, Post: post, Events: events, Look: time.Millisecond}); err != nil {
		t.Fatal(err)
	}
	v, err := h.e.Make(t.Context(), automations.Automation{Name: "On " + string(when), Project: h.project, When: automations.When{Event: when}, Does: "Make a ticket to check what came in.",
		May: []automations.Kind{automations.Ticket}, Active: true}, automations.Who{First: true})
	if err != nil {
		t.Fatal(err)
	}
	h.id = v.ID
	return h
}

func (h *installation) reads() {
	h.t.Helper()
	if err := h.scribe.Read(h.t.Context(), h.project); err != nil {
		h.t.Fatal(err)
	}
}

// round reads the Git server and does all that comes of it. It says which tickets were made until now, and how many runs did not begin.
func (h *installation) round() (made []int, dropped int) {
	h.t.Helper()
	h.reads()
	for end := time.Now().Add(20 * time.Second); ; time.Sleep(2 * time.Millisecond) {
		h.e.Once(h.t.Context())
		v, err := h.e.One(h.t.Context(), h.id, automations.Who{First: true})
		if err != nil {
			h.t.Fatal(err)
		}
		made, dropped = nil, 0
		open := false
		for _, r := range v.Runs {
			switch {
			case r.State == automations.Dropped:
				dropped++
			case r.State == automations.Done && r.Result != nil && r.Result.Ticket > 0:
				made = append(made, r.Result.Ticket)
			default:
				open = true
			}
		}
		if !open {
			return made, dropped
		}
		if time.Now().After(end) {
			h.t.Fatalf("its runs do not end: %+v", v.Runs)
		}
	}
}

// A Git server knows no parts of a second, and what was there before an automation was made starts nothing.
func afterThat() { time.Sleep(1100 * time.Millisecond) }

// Two installations work on one repository, and neither knows the log of the other. What a person writes there starts an
// automation of each. What comes of a ticket that an automation has made starts none of the other one, whatever it waits for.
func TestTwoInstallationsDoNotStartEachOther(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	for _, one := range []struct {
		kind, waitsFor string
		event          automations.Event
		happens        func(git *boardtest.Host, h *installation, ticket int)
	}{
		{"gitea", "a ticket that is made", automations.TicketMade, nil},
		{"github", "an issue", automations.IssueOpened, nil},
		{"gitlab", "an issue", automations.IssueOpened, nil},
		{"github", "a merge", automations.TicketMerged, func(git *boardtest.Host, _ *installation, ticket int) { git.Offered(ticket, true) }},
		{"github", "a pull request", automations.PullOpened, func(git *boardtest.Host, _ *installation, ticket int) { git.Offered(ticket, false) }},
		{"github", "a red round", automations.RoundRed, func(_ *boardtest.Host, h *installation, ticket int) {
			over := time.Now()
			h.rounds = append(h.rounds, delivery.Round{ID: ledger.NewID(), State: delivery.Red, Over: &over, Tickets: []int{ticket}})
		}},
	} {
		t.Run(one.kind+" "+one.waitsFor, func(t *testing.T) {
			t.Parallel()
			git := boardtest.New(t, one.kind)
			git.Clock = time.Now
			sorts, other := installs(t, git, automations.IssueOpened), installs(t, git, one.event)
			afterThat()
			git.Add(boardtest.Issue{Title: "Of a person", Created: time.Now(), Updated: time.Now()})
			if one.happens != nil {
				one.happens(git, other, 1)
			}
			var made, others []int
			for n := range 4 {
				made, _ = sorts.round()
				if len(made) != 1 {
					t.Fatalf("look %d: one issue of a person has made the tickets %v", n, made)
				}
				if n == 1 && one.happens != nil {
					one.happens(git, other, made[0])
				}
				if others, _ = other.round(); len(others) != 1 {
					t.Fatalf("look %d: what a person has written, and what came of it, has made the tickets %v at the other one", n, others)
				}
			}
		})
	}
}

// When a Git server has made a ticket and its answer is lost, nobody here has noted who made it. Its last line says it.
func TestATicketWhoseAnswerIsLost(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	git := boardtest.New(t, "github")
	git.Clock = time.Now
	h := installs(t, git, automations.TicketMade)
	afterThat()
	git.Add(boardtest.Issue{Title: "Follow up", Text: board.SignedByAutomation("Check what came in.", "On ticket.made", ledger.NewID()), Created: time.Now(), Updated: time.Now()})
	if made, dropped := h.round(); len(made)+dropped != 0 {
		t.Fatalf("it has made %v, and %d did not begin", made, dropped)
	}
	git.Add(boardtest.Issue{Title: "Of a person", Created: time.Now(), Updated: time.Now()})
	if made, _ := h.round(); len(made) != 1 {
		t.Fatalf("what a person has written has made %v", made)
	}
}

// An automation makes a ticket of each pull request, and somebody builds that ticket. The next pull request comes from the
// automation itself, so it does not start again. What an agent here has offered is for nobody of the others at all.
func TestAChainGoesOnThroughAPullRequest(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	git := boardtest.New(t, "github")
	git.Clock = time.Now
	git.Add(boardtest.Issue{Title: "Bread", Created: time.Now(), Updated: time.Now()})
	h := installs(t, git, automations.PullOpened)
	h.holders[1] = ledger.By{Agent: "mira", ID: "m"}
	afterThat()
	git.Offered(1, false) // for the ticket that an agent here has
	git.Push("ada", "salt")
	b, err := board.Open(h.state, h.project)
	if err != nil {
		t.Fatal(err)
	}
	from, err := b.Fork(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.Offer(t.Context(), from, "salt", "Salt", board.SignedBy("It is salted.", "noor")); err != nil { // of an agent anywhere
		t.Fatal(err)
	}
	if made, dropped := h.round(); len(made)+dropped != 0 {
		t.Fatalf("the pull requests of agents have made %v, and %d did not begin", made, dropped)
	}

	butter := git.Add(boardtest.Issue{Title: "Butter", Created: time.Now(), Updated: time.Now()}).Number
	of := git.Offered(butter, false)
	made, dropped := h.round()
	if len(made) != 1 || dropped != 0 {
		t.Fatalf("pull request #%d of a person has made %v, and %d did not begin", of, made, dropped)
	}
	for n := range 3 {
		git.Offered(made[0], false)
		if again, dropped := h.round(); len(again) != 1 || dropped != n+1 {
			t.Fatalf("the pull request number %d for ticket #%d has made %v, and %d did not begin", n+1, made[0], again, dropped)
		}
	}
}
