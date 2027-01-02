package runtimehttp

import (
	"reflect"
	"testing"

	"github.com/agenity-org/agenity/internal/board"
	"github.com/agenity-org/agenity/internal/board/boardtest"
	checks "github.com/agenity-org/agenity/internal/delivery"
	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/runtime"
	"github.com/agenity-org/agenity/internal/steps"
)

type goingRounds struct {
	someRounds
	shown *checks.Shown
}

func (g goingRounds) Show(string) checks.Shown { return *g.shown }

// The Board and the sheet of a ticket say at which step a program of Agenity is at work, and which steps the project has before
// a ticket has gone them. Of several rounds and tries the newest one counts.
func TestWhereATicketIsNow(t *testing.T) {
	s, h := aBoard(t, "github")
	for _, title := range []string{"Seats", "A hall", "A lamp", "A door", "A stage", "A curtain", "A bell"} {
		h.Add(boardtest.Issue{Title: title, Labels: []string{"status/in-progress"}})
	}
	if rec := saveAccount(t, s, "github", h.URL, leak); rec.Code >= 300 {
		t.Fatal(rec.Body)
	}
	if err := s.Scribe.Read(t.Context(), h.Repo()); err != nil {
		t.Fatal(err)
	}
	before, _ := tableOf(t, s, h)
	if want := []string{ledger.Wishes, ledger.Ready, ledger.InWork, ledger.Proven}; !reflect.DeepEqual(before.Steps, want) {
		t.Errorf("without checks there are the steps %v", before.Steps)
	}

	shown := checks.Shown{Rounds: []checks.Round{
		{ID: "r5", State: checks.Runs, Step: "safe", Tickets: []int{1, 9}},
		{ID: "r4", State: checks.Waits, Tickets: []int{2}},
		{ID: "r3", State: checks.Red, Step: "tests", Ask: &checks.Ask{Why: "The test was wrong."}, Tickets: []int{3}},
		{ID: "r2", State: checks.Runs, Step: "tests", Tickets: []int{3}}, // a newer one is over
		{ID: "r1", State: checks.Green, Tickets: []int{4}},
		{ID: "r0", State: checks.Runs, Step: "tests", Took: []checks.Took{{Step: "safe", Seconds: 4}}, Tickets: []int{5}},
		// The files are ready and the box opens, in which they are looked at. Then it is over, and the box gets its tools.
		{ID: "q9", State: checks.Runs, Step: "tools", Took: []checks.Took{{Step: "merge"}, {Step: "safe"}}, Tickets: []int{6}},
		{ID: "q8", State: checks.Runs, Step: "tools", Took: []checks.Took{{Step: "merge"}, {Step: "safe"}, {Step: "tools"}}, Tickets: []int{7}},
	}, Tries: []checks.Try{{ID: "t3", State: checks.Ended, Ticket: 1}, {ID: "t2", State: checks.Runs, Ticket: 4}, {ID: "t1", State: checks.Waits, Ticket: 4}, {ID: "t0", State: checks.Runs}}}
	s.Rounds = goingRounds{someRounds{t.TempDir()}, &shown}
	table, _ := tableOf(t, s, h)
	now := map[int]map[string]string{}
	for _, c := range table.Cards {
		now[c.Number] = c.Now
	}
	if want := map[int]map[string]string{1: {"safe": "runs", "read": "spared"}, 2: {"checked": "waits", "read": "spared"}, 3: {"checked": "asks", "read": "spared"}, 4: {"tried": "runs", "read": "spared"}, 5: {"safe": "passed", "checked": "runs", "read": "spared"}, 6: {"checked": "runs", "read": "spared"}, 7: {"safe": "passed", "checked": "runs", "read": "spared"}}; !reflect.DeepEqual(now, want) {
		t.Errorf("now %v, and not %v", now, want)
	}
	if want := []string{ledger.Wishes, ledger.Ready, ledger.InWork, ledger.Checked, ledger.Safe, ledger.Read, ledger.Tried, ledger.Proven}; !reflect.DeepEqual(table.Steps, want) {
		t.Errorf("the project has %v", table.Steps)
	}
	if is := s.wayNow(t.Context(), h.Repo()).round; len(is) != 7 || is[3].ID != "r3" || is[9].ID != "" {
		t.Errorf("the newest rounds are %+v", is)
	}

	// Where no box starts there is no test place.
	shown = checks.Shown{Off: "There is no place for it."}
	if is, _ := tableOf(t, s, h); !reflect.DeepEqual(is.Steps, before.Steps) {
		t.Errorf("without boxes there are the steps %v", is.Steps)
	}
}

// A step with a key that somebody answers for is the last one of a project, and each run of it turns that of its ticket.
func TestAStepWithAKeyIsTheLastOneOfTheWay(t *testing.T) {
	h := theirSteps(t)
	h.person.Rounds = nil
	goes := func() map[int]map[string]string {
		return h.person.wayNow(t.Context(), runtime.RepoAddress(stepRepo)).goes
	}
	if is := h.person.wayNow(t.Context(), stepRepo); !is.has[ledger.RolledOut] || is.has[ledger.Checked] || len(is.goes) != 0 {
		t.Errorf("before anybody asks: %+v", is)
	}
	r, err := h.all.Ask(t.Context(), steps.Wish{Repo: stepRepo, Step: "publish", Values: map[string]string{"APP_VERSION": "1.4.2"}, Agent: "ann", Ticket: 7})
	if err != nil {
		t.Fatal(err)
	}
	if is := goes(); is[7][ledger.RolledOut] != "asks" {
		t.Errorf("while it waits for a yes: %v", is)
	}
	h.says(h.grace(), r, yesOnce, "", 201)
	h.is(r.ID, steps.Done)
	<-h.ran
	if is := goes(); len(is) != 0 {
		t.Errorf("when it is over, the log says it: %v", is)
	}
	c := board.Card{Number: 7, Passed: []string{ledger.RolledOut}}
	wayNow{goes: map[int]map[string]string{7: {ledger.RolledOut: "failed"}}}.at(nil, &c)
	if len(c.Now) != 0 {
		t.Errorf("it is out, and shows a run that failed before: %v", c.Now)
	}
}
