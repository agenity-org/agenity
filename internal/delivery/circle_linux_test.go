package delivery

import (
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/board"
)

// desk notes what lies before the person.
type desk struct {
	mu    sync.Mutex
	open  map[string]Halted
	asked int
	shut  []string
	opens []string
}

func newDesk() *desk { return &desk{open: map[string]Halted{}} }

func (d *desk) Stops(is Halted) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if _, there := d.open[is.Of]; !there {
		d.asked++
	}
	d.open[is.Of] = is
}

func (d *desk) Goes(_, of, _ string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	delete(d.open, of)
}

func (d *desk) Shuts(is Shut) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.shut = append(d.shut, fmt.Sprintf("%s #%d %s", is.Place, is.Anew, is.Lead))
}

func (d *desk) Opens(_, place, why string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.opens = append(d.opens, place+": "+why)
}

// circles is a bench on which nobody runs a round: over says how each one ended.
func circles(t *testing.T) *bench {
	b := newBench(t)
	b.desk = newDesk()
	b.open()
	return b
}

func (b *bench) over(branch, state string, tickets ...int) Round {
	b.t.Helper()
	r := b.rounds
	r.mu.Lock()
	commit := fmt.Sprintf("%040d", r.kept.Next+1)
	r.projectLocked(b.repo).Heads[branch] = commit
	r.mu.Unlock()
	one := &Round{Repo: b.repo, Branch: branch, Commit: commit, Agent: "ben", Tickets: tickets}
	r.ask(one)
	r.mu.Lock()
	if at := r.dueLocked(); at < 0 || r.kept.Rounds[at] != one {
		r.mu.Unlock()
		b.t.Fatalf("the push on %s gets no round", branch)
	}
	one.Step, one.First = "check", "error "+short(commit[30:])
	r.overLocked(one, state, "It ended.")
	_ = r.keepLocked()
	is := *one
	r.mu.Unlock()
	r.tellAll(b.t.Context())
	return is
}

func (b *bench) last(agent string) string {
	all := b.agents.heard(agent)
	if len(all) == 0 {
		return ""
	}
	return all[len(all)-1]
}

func has(t *testing.T, text string, all ...string) {
	t.Helper()
	for _, one := range all {
		if !strings.Contains(text, one) {
			t.Errorf("%q is not in\n%s", one, text)
		}
	}
}

func TestTheThirdRedRoundInARowStops(t *testing.T) {
	b := circles(t)
	b.over("feat/x", Red, 7)
	b.over("feat/x", Broke, 7) // nobody knows
	b.over("feat/x", Red, 7)
	b.over("feat/x", Ended, 7)
	if n := len(b.rounds.Stands(b.repo)); n != 0 {
		t.Fatal("it stands still after two")
	}
	b.over("feat/z", Red, 8) // another ticket
	third := b.over("feat/y", Red, 7)
	if third.Reds != 3 || third.Stop != stopsHere {
		t.Fatalf("on another branch the count begins anew: %+v", third)
	}
	has(t, b.last("ben"), "3 in a row for ticket #7", "Stop here", "Your lead, lead, decides", `"event":"round.stopped"`)
	if strings.Contains(b.last("ben"), "Repair it") {
		t.Errorf("it is told to go on: %s", b.last("ben"))
	}
	has(t, b.last("lead"), "3 rounds in a row were red for ticket #7", "1. check", "2. check", "3. check", "feat/x", "feat/y", "Cut it smaller", "another agent", "go_on", "number 7")
	if all := b.rounds.Stands(b.repo); len(all) != 1 || all[7] != (board.Held{Reds: 3, By: "lead"}) {
		t.Errorf("on the Board: %+v", all)
	}
	if len(b.desk.open) != 0 {
		t.Errorf("the person is asked before the lead has decided: %+v", b.desk.open)
	}
	has(t, b.rounds.MayClose(t.Context(), b.repo, 7), "3 rounds in a row were red", "the lead of ben decides")
	b.over("feat/z", Red, 8) // others are checked as before
}

func TestAGreenRoundBetweenThem(t *testing.T) {
	b := circles(t)
	b.over("feat/x", Red, 7)
	b.over("feat/x", Red, 7)
	b.over("feat/y", Green, 7)
	b.over("feat/x", Red, 7)
	if one := b.over("feat/x", Red, 7); one.Reds != 2 || one.Stop != "" {
		t.Errorf("%+v", one)
	}
	b.over("feat/x", Green, 9, 7) // it is the second one that this push is about
	if one := b.over("feat/x", Red, 7); one.Reds != 1 {
		t.Errorf("%+v", one)
	}
}

func TestABranchWithoutATicketIsCountedByItself(t *testing.T) {
	b := circles(t)
	b.over("feat/x", Red)
	b.over("feat/y", Red)
	b.over("feat/x", Red)
	b.over("feat/y", Red)
	if one := b.over("feat/x", Red); one.Stop != stopsHere {
		t.Errorf("%+v", one)
	}
	has(t, b.last("lead"), "feat/x", "It names no ticket. Write one with agenity.write_ticket")
	if len(b.rounds.Stands(b.repo)) != 0 {
		t.Error("it has a card")
	}
}

// word lets ticket 7 go on, and says what it is told.
func (b *bench) word(by string, person bool, why, to string) string {
	b.t.Helper()
	if err := b.rounds.GoesOn(b.t.Context(), b.repo, "7", by, person, why, to); err != nil {
		return err.Error()
	}
	return ""
}

func (b *bench) reds(n int) (last Round) {
	b.t.Helper()
	for range n {
		last = b.over("feat/x", Red, 7)
	}
	return last
}

// The main branch is checked for a step of the pipeline: nobody has pushed anything, so nothing goes round there.
func TestACheckForAStepIsNotCounted(t *testing.T) {
	b := circles(t)
	for range 3 {
		b.over("main", Red)
	}
	r := b.rounds
	one := &Round{Repo: b.repo, Branch: "main", Commit: strings.Repeat("a", 40), Agent: "ben", ForStep: true}
	r.ask(one)
	r.mu.Lock()
	defer r.mu.Unlock()
	if at := r.dueLocked(); at < 0 || r.kept.Rounds[at] != one {
		t.Error("it waits for a word about the main branch")
	}
	r.overLocked(one, Red, "It ended.")
	if c := r.projectLocked(b.repo).Circles["refs/heads/main"]; c == nil || c.Reds != 3 || one.Reds != 0 || one.Stop != "" {
		t.Errorf("it is counted: %+v %+v", c, one)
	}
}

func TestAReasonGivesTwoMoreRoundsAndNotEndlessOnes(t *testing.T) {
	b := circles(t)
	if said := b.word("lead", false, "x", ""); said != ErrGoes.Error() {
		t.Errorf("it does not stand still: %q", said)
	}
	b.reds(3)
	if said := b.word("lead", false, "the library is another one now", ""); said != "" {
		t.Fatal(said)
	}
	has(t, b.last("ben"), "Ticket #7 goes on. Lead says: the library is another one now", "2 more rounds", "3. check")
	has(t, b.server.comments[len(b.server.comments)-1], "it goes on", "lead says", "the library is another one now")
	if len(b.rounds.Stands(b.repo)) != 0 {
		t.Error("it still stands on the Board")
	}
	if one := b.over("feat/x", Red, 7); one.Stop != "" || one.Reds != 4 {
		t.Errorf("%+v", one)
	}
	if one := b.over("feat/x", Red, 7); one.Stop != stopsHere || one.Reds != 5 {
		t.Errorf("%+v", one)
	}
	is, there := b.desk.open["7"]
	if !there || b.desk.asked != 1 || is.Reds != 5 || len(is.First) != 3 || len(is.Went) != 1 || is.Went[0].Why != "the library is another one now" {
		t.Fatalf("before the person: %+v", is)
	}
	has(t, b.last("ben"), "5 in a row", "The person decides")
	has(t, b.last("lead"), "5 rounds in a row", "now the person decides")
	if is := b.rounds.Stands(b.repo)[7]; is != (board.Held{Reds: 5}) {
		t.Errorf("on the Board: %+v", is)
	}
	has(t, b.word("lead", false, "once more", ""), "Only the person")
	if said := b.word("Rana", true, "I want to see it", ""); said != "" {
		t.Fatal(said)
	}
	if len(b.desk.open) != 0 {
		t.Error("the question still lies there")
	}
	if one := b.reds(2); one.Stop != stopsHere || b.desk.asked != 2 {
		t.Errorf("%+v, asked %d times", one, b.desk.asked)
	}
}

func TestItGoesOnWithAnotherAgent(t *testing.T) {
	b := circles(t)
	b.reds(3)
	has(t, b.word("ben", false, "I know now", ""), "your lead says how ticket #7 goes on")
	has(t, b.word("lead", false, " ", "ben"), "what is different now")
	if said := b.word("lead", false, "", "mia"); said != "" {
		t.Fatal(said)
	}
	has(t, b.last("mia"), "Ticket #7 goes on", "1. check", "It is with mia now.")
	if strings.Contains(b.last("ben"), "goes on.") {
		t.Errorf("ben goes on too: %s", b.last("ben"))
	}
}

// An agent that nobody else leads hears it once, and the person decides.
func TestAnAgentThatLeadsItself(t *testing.T) {
	for _, lead := range []string{"ben", "none"} {
		b := circles(t)
		b.agents.lead = lead
		b.reds(3)
		if n := len(b.agents.heard("ben")); n != 3 {
			t.Errorf("%s: three rounds, and it heard %d times", lead, n)
		}
		has(t, b.last("ben"), "Stop here", "the person decides", "1. check", "cut it smaller")
		if len(b.desk.open) != 1 {
			t.Errorf("%s: before the person: %+v", lead, b.desk.open)
		}
		has(t, b.word("ben", false, "I can", ""), "Only the person")
	}
}

// Where the person is not asked, a ticket that goes round in circles waits for nobody: the lead decides each time, and not for the same once more.
// Without a lead it is put aside, and they read both.
func TestNobodyWaitsForATicketThatGoesRoundInCircles(t *testing.T) {
	bench := func(lead string) (*bench, *shelf) {
		b, log := circles(t), &shelf{}
		b.unasked, b.agents.lead, b.rounds.Work = true, lead, log
		return b, log
	}
	b, log := bench("lead")
	b.reds(3)
	has(t, b.last("lead"), "Let ben go on", "or not at all")
	if said := b.word("lead", false, "the library is another one now", ""); said != "" || len(b.desk.open) != 0 {
		t.Fatalf("%q, %+v", said, b.desk.open)
	}
	b.reds(2)
	has(t, b.last("ben"), "Your lead, lead, decides")
	has(t, b.last("lead"), "5 rounds in a row were red", "Cut it smaller", "another agent", "column parked")
	if is := b.desk.open["7"]; !is.Unasked || is.Lead != "lead" || is.Aside || b.rounds.Stands(b.repo)[7] != (board.Held{Reds: 5, By: "lead"}) {
		t.Errorf("the second time: %+v, %+v", is, b.rounds.Stands(b.repo))
	}
	has(t, b.word("lead", false, "once more", ""), "only with an agent that has not tried it yet")
	has(t, b.word("lead", false, "once more", "ben"), "only with an agent that has not tried it yet")
	if said := b.word("lead", false, "", "mia"); said != "" || len(log.aside) != 0 {
		t.Errorf("another agent: %q, aside %v", said, log.aside)
	}

	b, log = bench("none")
	b.reds(3)
	has(t, b.last("ben"), "it is put aside", "You can cut it smaller")
	if is := b.desk.open["7"]; len(log.aside) != 1 || log.aside[0] != 7 || !is.Aside || b.rounds.Stands(b.repo)[7].Reds != 3 {
		t.Errorf("without a lead: aside %v, %+v", log.aside, is)
	}
	if said := b.word("Rana", true, "I have moved it on the Board.", ""); said != "" {
		t.Error(said)
	}

	b, log = bench("ben") // it leads what it has built
	b.reds(3)
	has(t, b.last("ben"), "you decide", "Cut it smaller", "column parked")
	has(t, b.word("ben", false, "I can", ""), "You have pushed what was red")
	if said := b.word("ben", false, "", "mia"); said != "" || len(log.aside) != 0 {
		t.Errorf("a lead that built it: %q, aside %v", said, log.aside)
	}

	b, log = bench("lead") // it lies before them, and then they switch it off
	b.unasked = false
	b.reds(3)
	b.word("lead", false, "x", "")
	b.reds(2)
	if len(b.desk.open) != 1 {
		t.Fatal("they are not asked")
	}
	b.unasked = true
	b.rounds.asksPerson()
	if is := b.desk.open["7"]; !is.Unasked || b.rounds.Stands(b.repo)[7].By != "lead" {
		t.Errorf("it still waits for them: %+v", is)
	}
	has(t, b.last("lead"), "5 rounds in a row were red", "column parked")
	b.agents.deaf = true
	if b.word("lead", false, "", "mia"); len(log.aside) != 0 {
		t.Error("it was put aside although a lead decides")
	}
	b.reds(2)
	if len(log.aside) != 1 {
		t.Error("nobody hears it, and it was not put aside")
	}
}

func TestTheLeadIsGone(t *testing.T) {
	b := circles(t)
	b.reds(2)
	b.agents.deaf = true
	b.reds(1)
	if is := b.rounds.Stands(b.repo)[7]; len(b.desk.open) != 1 || is != (board.Held{Reds: 3}) {
		t.Errorf("nobody decides: %+v, %+v", b.desk.open, is)
	}
}

// What is known of it lies on the disk, and whoever has to hear it hears it after a start.
func TestACircleOutlivesAStart(t *testing.T) {
	b := circles(t)
	b.reds(2)
	b.open()
	r := b.rounds
	one := &Round{Repo: b.repo, Branch: "feat/x", Commit: "abc", Agent: "ben", Tickets: []int{7}}
	r.ask(one)
	r.mu.Lock()
	r.overLocked(one, Red, "It ended.")
	_ = r.keepLocked()
	r.mu.Unlock()
	before := len(b.agents.heard("lead")) // it ends here, before anybody has heard of it
	b.open()
	if len(b.rounds.Stands(b.repo)) != 1 {
		t.Fatal("after a start it is forgotten")
	}
	b.rounds.tellAll(t.Context())
	b.rounds.tellAll(t.Context())
	if n := len(b.agents.heard("lead")); n != before+1 {
		t.Errorf("the lead heard it %d times", n-before)
	}
	if said := b.word("lead", false, "x", ""); said != "" {
		t.Fatal(said)
	}
	b.open()
	if one := b.reds(2); one.Stop != stopsHere || len(b.desk.open) != 1 {
		t.Errorf("after a start the word of the lead is forgotten: %+v", one)
	}
}

// What is pushed meanwhile gets no round and wakes nobody. It has one when it goes on.
func TestATicketDoesNotGoRoundInCircles(t *testing.T) {
	b := newBench(t)
	b.desk = newDesk()
	b.run()
	red := func(branch string, n int) string {
		return b.push(branch, fmt.Sprintf("try %d (#7)", n), map[string]string{"main.go": fmt.Sprintf("say Bye %d\n", n)})
	}
	b.ends(red("feat/x", 1), Red)
	b.ends(red("feat/x", 2), Red)
	b.ends(red("feat/y", 3), Red)
	ben, lead := len(b.agents.heard("ben")), len(b.agents.heard("lead"))
	waits := func(commit string) {
		t.Helper()
		one := b.until(commit, func(r Round) bool { return r.State == Waits && r.Waiting != nil })
		has(t, one.Waiting.Why, "Ticket #7 stands still after 3 red rounds in a row")
	}
	waits(red("feat/z", 4))
	good := b.push("feat/z", "repaired (#7)", map[string]string{"main.go": "say Hello\n"})
	waits(good)
	b.ends(b.push("feat/other", "another one (#8)", map[string]string{"main.go": "say Hello\n", "more": "x\n"}), Green)
	time.Sleep(100 * time.Millisecond)
	waits(good)
	if n, m := len(b.agents.heard("ben")), len(b.agents.heard("lead")); n != ben+1 || m != lead {
		t.Errorf("somebody hears of it: %d and %d", n-ben-1, m-lead)
	}
	b.server.mu.Lock()
	notes := slices.DeleteFunc(slices.Clone(b.server.comments), func(s string) bool { return !strings.Contains(s, "not checked.") })
	b.server.mu.Unlock()
	if len(notes) != 1 {
		t.Errorf("the ticket says it %d times: %q", len(notes), notes)
	}
	if said := b.word("the person", true, "It looks good.", ""); said != "" {
		t.Fatal(said)
	}
	has(t, b.last("ben"), "What was pushed meanwhile is checked now, by itself")
	b.ends(good, Green)
	b.ends(red("feat/z", 5), Red)
	if len(b.rounds.Stands(b.repo)) != 0 {
		t.Error("a green one, and it still stands")
	}
}

// The button of the person under Checks is their word too.
func TestThePersonChecksOnceMore(t *testing.T) {
	b := circles(t)
	last := b.reds(3)
	if err := b.rounds.Again(last.ID); err != nil {
		t.Fatal(err)
	}
	b.rounds.mu.Lock()
	due := b.rounds.dueLocked()
	b.rounds.mu.Unlock()
	if due < 0 || len(b.rounds.Stands(b.repo)) != 0 {
		t.Error("it still stands")
	}
}

// Each red round of a ticket is noted for its agent. The second in a row begins a new conversation, which has it on its page, so the agent gets no
// message about it; its lead does.
func TestTheSecondRedRoundBeginsAnew(t *testing.T) {
	for _, anew := range []bool{true, false} {
		b := circles(t)
		b.agents.anew = anew
		b.over("feat/x", Red, 7)
		has(t, b.last("ben"), "The round of your push is red", "Repair it")
		told := len(b.agents.heard("ben"))
		b.over("feat/x", Red, 7)
		if got := len(b.agents.heard("ben")) - told; (got == 0) != anew {
			t.Errorf("anew %v: it got %d messages of the second", anew, got)
		}
		has(t, b.last("lead"), "Two rounds of ben on feat/x were red one after the other", `"ticket":7`)
		b.over("feat/x", Broke, 7)
		b.over("feat/x", Green, 7)
		if len(b.agents.back) != 2 {
			t.Fatalf("it came back %d times: %q", len(b.agents.back), b.agents.back)
		}
		has(t, b.agents.back[0], "ben: #7, second false: The round of your push is red", "check")
		has(t, b.agents.back[1], "ben: #7, second true: The round of your push is red", "check")
		b.over("feat/x", Red) // of no ticket
		if len(b.agents.back) != 2 {
			t.Errorf("without a ticket: %q", b.agents.back)
		}
		has(t, b.last("ben"), "The round of your push is red")
	}
}
