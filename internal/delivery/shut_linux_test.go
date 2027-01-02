package delivery

import (
	"context"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/board"
	"github.com/agenity-org/agenity/internal/kits/kitstest"
	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/limits"
	"github.com/agenity-org/agenity/internal/texts"
)

func (s *shelf) Repeats(context.Context, string, time.Time) (board.Repeats, error) { return s.is, nil }

// circling is a project with three places and a log of what its tickets have used.
type circling struct {
	*bench
	log  *shelf
	used map[int]ledger.UsedAt
	from time.Time // what was used before it does not count any more
}

func isCircling(t *testing.T) *circling {
	c := &circling{bench: circles(t), log: &shelf{has: board.Worked{Tickets: map[int]bool{}}}, used: map[int]ledger.UsedAt{}}
	for n := range 20 {
		c.log.has.Tickets[n+2] = false
	}
	c.log.is = board.Repeats{Begin: time.Now().Add(-time.Hour), Share: 30, Judged: true, Proven: map[int]bool{}, Aside: map[int]bool{}, Dearest: []ledger.Anew{{Ticket: 2, Times: 3, Tokens: 1_200_000}},
		Used: func(from time.Time) map[int]ledger.UsedAt {
			if from.After(c.from) && !c.from.IsZero() {
				return map[int]ledger.UsedAt{}
			}
			return c.used
		}}
	c.rounds.Work = c.log
	c.lands("a door (#2)", "internal/door/door.go", "internal/door/door_test.go", "README.md")
	c.lands("a lock (#3)", "internal/door/lock.go")
	c.lands("a shop (#4)", "web/shop.js", "package-lock.json")
	c.lands("a sign (#5)", "web/sign.js")
	c.lands("how it is used (#6)", "docs/use.md")
	c.over("feat/2", Green, 2) // so somebody leads the work
	return c
}

// lands brings files of one line each to the main branch.
func (c *circling) lands(message string, names ...string) {
	c.t.Helper()
	files := map[string]string{}
	for _, name := range names {
		files[name] = message + "\n"
	}
	c.pushes(false, "main", message, files)
}

// looks is one look, and returns what the lead hears of it.
func (c *circling) looks() string {
	c.t.Helper()
	c.rounds.look(c.t.Context(), c.repo)
	clear(c.rounds.waits)
	before := len(c.agents.heard("lead"))
	c.log.is.Again++ // somebody has used more
	c.rounds.repeats(c.t.Context())
	return strings.Join(c.agents.heard("lead")[before:], "\n")
}

func (c *circling) tickets() int {
	c.server.mu.Lock()
	defer c.server.mu.Unlock()
	return len(c.server.tickets)
}

// The lead hears once in a sprint how much was done again, and where.
func TestTheLeadHearsOnceInASprintWhatIsDoneAgain(t *testing.T) {
	c := isCircling(t)
	c.used = map[int]ledger.UsedAt{2: {All: 2_000_000, Again: 600_000}, 3: {All: 2_000_000, Again: 300_000}, 4: {All: 3_000_000, Again: 1_000_000}, 6: {All: 90_000, Again: 9_400}}
	if said := c.looks(); said != "" {
		t.Fatalf("it is not that much yet: %s", said)
	}
	c.log.is.Much = true
	c.agents.lead = "none"
	c.rounds.kept.Rounds = nil
	if said := c.looks(); said != "" {
		t.Fatalf("nobody leads: %s", said)
	}
	c.agents.lead = ""
	c.over("feat/2", Green, 2)
	said := c.looks()
	has(t, said, "30 of 100 tokens of this sprint", "Over 20 you hear it, once in a sprint", "in the last 14 days was here:\n- web/shop.js: 1 million tokens, 34 of 100 there, at #4\n- internal/door: 900 thousand tokens, 23 of 100 there, at #2 and #3\n- docs/use.md: 9 thousand tokens, 11 of 100 there, at #6", "look why it does not hold")
	if strings.Contains(said, "README") || strings.Contains(said, "lock.json") || strings.Contains(said, "nothing new begins") || c.tickets() != 0 {
		t.Errorf("%d tickets, and the lead hears\n%s", c.tickets(), said)
	}
	if said := c.looks(); said != "" {
		t.Errorf("once more in the same sprint: %s", said)
	}
	c.open()
	c.rounds.Work = c.log
	if said := c.looks(); said != "" {
		t.Errorf("once more after a start: %s", said)
	}
	c.log.is.Begin = time.Now()
	c.used = map[int]ledger.UsedAt{}
	has(t, c.looks(), "The dearest tickets:\n- #2: 1.2 million tokens\n")
	c.log.is.Begin, c.log.is.Judged = time.Now(), false
	if said := c.looks(); said != "" {
		t.Errorf("after a few tickets: %s", said)
	}
}

// How much is too much is what a person has set for this project, and the lead hears it in their words (docs/adr/0080).
func TestAPlaceIsShutByTheLimitOfAPerson(t *testing.T) {
	c := isCircling(t)
	most := 60
	c.rounds.Limits = func(project string, id limits.ID) int {
		if id == limits.AgainStop && project == c.repo {
			return most
		}
		return limits.Get(id).Shipped
	}
	c.rounds.Texts = func(project string, id texts.ID, is map[string]string) string {
		if id != texts.Shut || project != c.repo {
			return texts.Says(nil).Of(project, id, is)
		}
		return texts.Fill("Leave {place} alone until #{anew}: {share} is over {again-stops}.", is, func(id limits.ID) string { return c.rounds.Limits.Short(project, id) })
	}
	c.used = map[int]ledger.UsedAt{2: {All: 1000, Again: 500}, 3: {All: 1000, Again: 500}}
	if said := c.looks(); said != "" || c.tickets() != 0 {
		t.Fatalf("50 of 100 is less than they allow: %s", said)
	}
	most = 49
	if said := c.looks(); said != "Leave internal/door alone until #1: 50 is over 49." {
		t.Errorf("the lead hears %q", said)
	}
}

// Where too much is done again nothing new begins, until it is built anew.
func TestNothingNewBeginsWhereTooMuchIsDoneAgain(t *testing.T) {
	kitstest.Needs(t, "go")
	c := isCircling(t)
	begins := func(ticket int, text, want string) {
		t.Helper()
		if no, _ := c.rounds.MayBegin(c.repo, ticket, text); !strings.Contains(no, want) || no != "" && want == "" {
			t.Errorf("#%d %q: %q, and not %q", ticket, text, no, want)
		}
	}
	// Exactly 35 of 100 is not over it, and what one ticket alone does is for the breaker.
	c.used = map[int]ledger.UsedAt{2: {All: 1000, Again: 400}, 3: {All: 1000, Again: 300}, 4: {All: 1000, Again: 900}}
	if said := c.looks(); said != "" || c.tickets() != 0 {
		t.Fatalf("%d tickets: %s", c.tickets(), said)
	}
	begins(8, "internal/door/door.go", "")

	c.used[2] = ledger.UsedAt{All: 1000, Again: 401}
	c.server.down = context.DeadlineExceeded // there can be no ticket, so the place stays open
	if c.looks(); len(c.rounds.Shut(c.repo)) != 0 {
		t.Fatal("it is shut without a ticket that opens it")
	}
	c.server.down = nil
	said := c.looks()
	has(t, said, "From now on nothing new begins at internal/door: 36 of 100 tokens there", "(#2 and #3), and over 35", "Ticket #1 is that work")
	shut := c.rounds.Shut(c.repo)
	if len(shut) != 1 || shut[0].Place != "internal/door" || shut[0].Anew != 1 || shut[0].Share != 36 || !slices.Equal(shut[0].By, []int{2, 3}) || !reflect.DeepEqual(c.desk.shut, []string{"internal/door #1 lead"}) {
		t.Fatalf("%+v, %q", shut, c.desk.shut)
	}
	has(t, c.server.tickets[0], "Build internal/door anew\n", "36 of 100 tokens that were used at `internal/door`", "**Proven when:** each case that came back in #2 and #3 works")
	if board.ProvenWhen(c.server.tickets[0]) == "" || c.server.points[0] != 3 || c.server.kinds[0] != "task" {
		t.Errorf("%v %v", c.server.points, c.server.kinds)
	}
	if c.looks(); c.tickets() != 1 {
		t.Errorf("%d tickets for one place", c.tickets())
	}

	wants := "Ticket #8 is about internal/door, and nothing new begins there: 36 of 100 tokens"
	begins(8, "The bell\nIt rings in `internal/door/bell.go`.", wants)
	begins(8, "See internal/door.", wants)
	begins(9, "See door/, and wait", "")
	begins(9, "all of internal/door/", "Ticket #9 is about")
	begins(0, "in ./internal/door/lock.go:12", "This ticket is about")
	begins(10, "the internal door of web/shop.js, internal/doorbell and internal", "")
	begins(1, "Build internal/door anew", "")
	if _, hint := c.rounds.MayBegin(c.repo, 10, "the shop"); !strings.Contains(hint, "Nothing new begins at internal/door (#1) before") {
		t.Errorf("%q", hint)
	}
	waits := board.Held{Place: "internal/door", Anew: 1}
	if all := c.rounds.Stands(c.repo); len(all) != 2 || all[8] != waits || all[9] != waits {
		t.Errorf("on the Board: %+v", all)
	}

	// After a start it is the same, and when the ticket is proven it is over.
	c.open()
	c.rounds.Work = c.log
	begins(8, "internal/door/door.go", wants)
	c.from = time.Now()
	c.log.is.Proven[1] = true
	has(t, c.looks(), "New tickets begin at internal/door again: ticket #1 is proven, so it is built anew. These waited for it: #8 and #9. Give them out now")
	begins(8, "internal/door/door.go", "")
	if c.looks(); len(c.rounds.Shut(c.repo)) != 0 || c.tickets() != 1 || len(c.rounds.Stands(c.repo)) != 0 {
		t.Error("what was done again before shuts it once more")
	}
	if !slices.Equal(c.desk.opens, []string{"internal/door: Ticket #1 is proven, so it is built anew."}) {
		t.Errorf("%q", c.desk.opens)
	}

	// The person lets it go on, by a word or by what they do with the ticket.
	c.from = time.Time{}
	c.looks()
	if len(c.rounds.Shut(c.repo)) != 1 {
		t.Fatal("it is done again there, and nobody notices")
	}
	if err := c.rounds.Opens(c.repo, "internal/door", "the person lets it go on"); err != nil {
		t.Fatal(err)
	}
	has(t, c.last("lead"), "New tickets begin at internal/door again: the person lets it go on.")
	if err := c.rounds.Opens(c.repo, "internal/door", "the person lets it go on"); err != ErrOpen {
		t.Errorf("%v", err)
	}
	c.looks()
	c.log.is.Aside[3] = true
	has(t, c.looks(), "again: the person has put ticket #3 aside")
}

// No ticket is held by the breaker and by its place.
func TestABreakerAndAPlaceNeverHoldTheSameTicket(t *testing.T) {
	c := isCircling(t)
	c.used = map[int]ledger.UsedAt{2: {All: 1000, Again: 900}, 3: {All: 1000, Again: 900}}
	c.looks()
	if no, _ := c.rounds.MayBegin(c.repo, 7, "internal/door"); no == "" {
		t.Fatal("it is open")
	}
	c.reds(3) // the person has let #7 begin all the same
	if is := c.rounds.Stands(c.repo)[7]; is != (board.Held{Reds: 3, By: "lead"}) {
		t.Errorf("%+v", is)
	}
}

// A ticket counts at what it has changed, also before that is in.
func TestWhatIsNotInYetCountsWhereItWasPushed(t *testing.T) {
	c := isCircling(t)
	commit := c.pushes(false, "feat/7", "a handle", map[string]string{"internal/door/handle.go": "one\ntwo\nthree\n", "web/handle.js": "one\n"})
	c.rounds.look(t.Context(), c.repo)
	c.rounds.mu.Lock()
	c.rounds.kept.Rounds = append(c.rounds.kept.Rounds, &Round{ID: "x", Repo: c.repo, Branch: "feat/7", Commit: commit, Agent: "ben", Tickets: []int{7}, State: Red, Asked: time.Now()})
	c.rounds.mu.Unlock()
	if err := c.rounds.fetch(t.Context(), c.rounds.mirrorOf(c.repo), &Round{Repo: c.repo, Branch: "feat/7", Commit: commit}, "feat/7"); err != nil {
		t.Fatal(err)
	}
	c.used = map[int]ledger.UsedAt{2: {All: 1000, Again: 100}, 7: {All: 4000, Again: 4000}}
	has(t, c.looks(), "nothing new begins at internal/door: 78 of 100 tokens there went into work that was done again (#2 and #7)")
}

func TestWhatANameMeans(t *testing.T) {
	const place = "web/src/parts/board"
	for name, want := range map[string]bool{
		place: true, place + "/Card.js": true, "parts/board": true, "parts/board/Card.js": true, "src/parts/board/small/Card.js": true,
		"board/Card.js": false, "web/src/parts": false, "src/parts/boards": false, "other/parts/board": false, place + "s/Card.js": false,
	} {
		if means(name, place) != want {
			t.Errorf("%s means %s: %v", name, place, !want)
		}
	}
}

func TestWhatATextNames(t *testing.T) {
	for text, want := range map[string][]string{
		"web/app.js, and web.":                 {"web/app.js"},
		"(./internal/door/) or /internal/door": {"internal/door", "internal/door"},
		"see `go.mod`; e.g. that":              {"go.mod", "e.g"},
		"... / and -- nothing":                 nil,
		"Tür/Schloss.go:12":                    {"Tür/Schloss.go"},
	} {
		if got := namesIn(text); !slices.Equal(got, want) {
			t.Errorf("%q names %q", text, got)
		}
	}
}
