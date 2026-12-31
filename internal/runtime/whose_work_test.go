package runtime

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/register"
)

// owned says whose the subscriptions of the house are: "work" is Ada's, the first person's, and
// "newest" Grace's. Eve has connected none.
func (h *shiftHouse) owned() *ownersAre {
	p := &ownersAre{theyAre: theyAre{"": "Ada", "p-1": "Grace", "p-2": "Eve"}, owns: map[string]string{"newest": "p-1"}}
	h.r.KnowPeople(p)
	return p
}

// lends does what Grace does on the page.
func (h *shiftHouse) lends(on bool) {
	h.t.Helper()
	if err := h.r.Lend("newest", "crew", on); err != nil {
		h.t.Fatal(err)
	}
}

func TestAnAgentStartsOnASubscriptionOfWhoOrderedIt(t *testing.T) {
	h := newShiftHouse(t)
	p := h.owned()
	gets := func(what string, spec SpawnSpec, want string) {
		t.Helper()
		if got := h.picks(spec); got != want && (want != "" || !strings.Contains(got, "needs a subscription of theirs")) {
			t.Errorf("%s: %q, want %q", what, got, want)
		}
	}
	ada, grace, eve := SpawnSpec{Team: "crew"}, SpawnSpec{Team: "crew", For: "p-1"}, SpawnSpec{Team: "crew", For: "p-2"}
	gets("Ada, although the newest is Grace's", ada, "work")
	gets("Grace", grace, "newest")
	gets("Eve", eve, "")
	if why := h.picks(eve); !strings.HasPrefix(why, "Eve ordered this work") || !strings.Contains(why, "Eve connects one in the settings, under Accounts") {
		t.Errorf("it does not say whose it needs and what helps: %q", why)
	}

	// Naming one helps nobody, and a name that is there already from before does not count.
	named := eve
	for _, on := range []string{"work", "newest"} {
		if named.ClaudeTokenID = on; h.picks(named) != ErrNotTheirs.Error() {
			t.Errorf("Eve names %q: %q", on, h.picks(named))
		}
	}
	back := ada
	back.ClaudeTokenID, back.ClaudeAccount, back.desired = "newest", "newest", &desired{}
	gets("one that a version before ran on Grace's", back, "work")

	// Lent: her own first, then what is lent, and only in this project.
	h.lends(true)
	elsewhere := eve
	elsewhere.Team = "other"
	gets("Ada in the project that has one lent", ada, "work")
	gets("Eve there", eve, "newest")
	gets("Eve in another project", elsewhere, "")
	h.isFull("work", 99)
	gets("Ada, whose own is full", ada, "newest")
	h.lends(false)
	gets("Eve after Grace has taken it back", eve, "")
	if got := h.picks(ada); got == "newest" {
		t.Error("Ada, whose own is full, gets Grace's")
	}

	// Whoever was taken out pays for nothing any more, and nobody gets it instead.
	p.leaves("p-1")
	gets("Grace is out", grace, "")
	h.lends(true)
	gets("what she had lent", eve, "")
}

// With one person nothing of this holds: all is theirs, as before.
func TestOnePersonHasAllSubscriptions(t *testing.T) {
	h := newShiftHouse(t)
	h.r.KnowPeople(&ownersAre{theyAre: theyAre{"": "Ada"}})
	if got := h.picks(SpawnSpec{Team: "crew"}); got != "newest" {
		t.Errorf("a new agent starts on %q", got)
	}
}

// What an agent starts is ordered by whoever ordered the agent itself.
func TestAHelperWorksForWhoeverOrderedItsLead(t *testing.T) {
	h := newShiftHouse(t)
	h.owned()
	h.start(h.r, SpawnSpec{Name: "boss", Team: "hers", Role: Role(RoleMemberOrchestrator), For: "p-1", ByPerson: true})
	h.r.mu.Lock()
	h.r.wantedLocked("boss").plan = &Plan{State: PlanApproved, How: "x", Together: 1, Agents: []PlannedAgent{{Program: "claude-code", Does: "x"}}}
	h.r.mu.Unlock()
	info, _, err := h.r.SpawnFor(h.caller("boss"), SpawnSpec{Name: "hand", AgentSlug: "claude-code", Team: "hers", Role: RoleWorker, Cwd: h.folder, For: "p-2"})
	if err != nil {
		t.Fatal(err)
	}
	if by, _ := h.r.OrderIn("hand"); by.Person != "p-1" || info.ClaudeAccount != "newest" {
		t.Errorf("it works for %q on %q", by.Person, info.ClaudeAccount)
	}
}

// The one that is used up is not followed by somebody else's: the work waits, and says whose it needs. When Grace lends hers
// it goes on there, and it leaves it when she takes it back.
func TestAShiftStaysWithThePersonWhoOrderedTheWork(t *testing.T) {
	h := newShiftHouse(t)
	h.owned()
	h.uses("lead", 97, 2*time.Hour)
	for range 5 {
		h.look(time.Second)
	}
	hears(t, h, "lead", "You are told when the subscription is fresh again")
	if h.said("Ada") == 0 {
		t.Error("nobody reads whose subscription the work needs")
	}
	for _, name := range []string{"lead", "helper"} {
		if is := h.one(name).spec; is.ClaudeAccount != "work" {
			t.Errorf("%s runs on %q", name, is.ClaudeAccount)
		}
	}
	h.lends(true)
	h.shift("newest")

	h.look(2 * time.Hour) // "work" is fresh again
	h.lends(false)
	until(t, "both are on Ada's again", func() bool {
		h.look(aLook)
		h.act()
		for _, name := range []string{"lead", "helper"} {
			if is := h.one(name); is.spec.ClaudeAccount != "work" || is.state != stateRuns {
				return false
			}
		}
		return true
	})
}

// Whoever hands over writes into the tickets what is not in them yet, and everybody here reads those. So what one person has told
// it alone it leaves out there. With one person nothing is said of it.
func TestAHandOverKeepsWhatOnePersonSaidOutOfTheTickets(t *testing.T) {
	const alone = "What one of them has told you alone, as an answer to a question of yours, stands in the note with their name, and in no ticket, commit or file"
	for _, several := range []bool{true, false} {
		h := newShiftHouse(t)
		if several {
			h.owned()
			h.lends(true)
		}
		for _, name := range []string{"helper", "lead"} {
			h.uses(name, 93, 2*time.Hour)
			h.look(20 * time.Second)
			hears(t, h, name, "agenity.hand_over")
			if is := strings.Contains(strings.Join(h.heard(name), "\n"), alone); is != several {
				t.Errorf("several people: %v, and %s hears %q", several, name, h.heard(name))
			}
			h.act()
			h.look(20 * time.Second)
			until(t, "the next helper is there", func() bool { return h.one("helper").state == stateRuns && !h.starting("helper") })
			h.look(20 * time.Second)
		}
	}
}

// Whoever is taken out pays for nothing any more, also not for what runs at that moment.
func TestNothingRunsOnTheSubscriptionOfWhoIsOut(t *testing.T) {
	h := newShiftHouse(t)
	p := h.owned()
	h.start(h.r, SpawnSpec{Name: "hers", Team: "hers", Role: RoleWorker, For: "p-1", ByPerson: true})
	if is := h.one("hers").spec.ClaudeAccount; is != "newest" {
		t.Fatalf("it runs on %q", is)
	}
	p.leaves("p-1")
	h.r.PersonLeft("p-1")
	until(t, "it waits", func() bool { h.look(aLook); return h.one("hers").state == stateWaiting })
	if s, _ := h.r.Get("hers"); s != nil {
		t.Error("its program still runs")
	}
	if h.said("hers waits. ") != 1 {
		t.Errorf("the project reads it %d times", h.said("hers waits. "))
	}
	for _, name := range []string{"lead", "helper"} {
		if is := h.one(name); is.state != stateRuns || is.spec.ClaudeAccount != "work" {
			t.Errorf("%s, who works for Ada: %+v", name, is.state)
		}
	}
	p.comesBack("p-1")
	h.r.TriesWaiting()
	until(t, "it goes on when she is back", func() bool { is := h.one("hers"); return is.state == stateRuns && is.spec.ClaudeAccount == "newest" })
}

// Whether work may run on something is asked at every start, also by those that hold the lock of the runtime. If that
// waited for the lock, no agent could start on another computer, and nothing else would go on either.
func TestWhoseWorkItIsIsAskedWithTheLockToo(t *testing.T) {
	h := newShiftHouse(t)
	h.owned()
	h.lends(true)
	eve, elsewhere := Order{Person: "p-2", Team: "crew"}, Order{Person: "p-2", Team: "other"}
	program, _ := register.Current().Program("opencode")
	answers := make(chan [2]bool, 1)
	h.r.mu.Lock()
	go func() {
		h.r.firstModel(program, eve)
		answers <- [2]bool{h.r.MayRunOn("newest", eve), h.r.MayRunOn("newest", elsewhere)}
	}()
	select {
	case got := <-answers:
		if got != [2]bool{true, false} {
			t.Errorf("Eve may run on what Grace has lent to the crew: there %v, elsewhere %v", got[0], got[1])
		}
	case <-time.After(5 * time.Second):
		t.Error("it waits for the lock")
	}
	h.r.mu.Unlock()
}

// What cannot be kept does not count: else work would run on somebody's subscription until the next start only.
func TestWhatCannotBeKeptIsNotLent(t *testing.T) {
	h := newShiftHouse(t)
	h.owned()
	inTheWay := filepath.Join(h.state, "shifts.json.tmp")
	if err := os.MkdirAll(filepath.Join(inTheWay, "x"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := h.r.Lend("newest", "crew", true); !errors.Is(err, ErrNotSaved) {
		t.Fatalf("it was written: %v", err)
	}
	if h.r.MayRunOn("newest", Order{Person: "p-2", Team: "crew"}) {
		t.Error("Eve runs on it")
	}
}

// What is lent goes with the project, and not with its name.
func TestWhatIsLentGoesWithTheProject(t *testing.T) {
	h := newShiftHouse(t)
	h.owned()
	if err := h.r.Lend("newest", "nobody knows it", true); err == nil {
		t.Error("lent to a project that is not there")
	}
	if err := h.r.Lend("gone", "crew", true); !errors.Is(err, ErrNoSuchAccount) {
		t.Errorf("one that is not there is lent: %v", err)
	}
	h.lends(true)
	h.lends(true)
	if err := h.r.UpdateTeam("crew", "band", ""); err != nil {
		t.Fatal(err)
	}
	if got := h.r.LentTo()["newest"]; !slices.Equal(got, []string{"band"}) {
		t.Errorf("after the new name it is lent to %q", got)
	}
	if b, err := readShiftBook(h.state); err != nil || !slices.Equal(b.Lent["newest"], []string{"band"}) {
		t.Errorf("after a restart it is lent to %+v, %v", b.Lent, err)
	}
	for _, name := range []string{"helper", "lead"} {
		if err := h.r.Stop(name); err != nil {
			t.Fatal(err)
		}
	}
	if err := h.r.DeleteTeam("band"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := h.r.CreateTeam("band", "", ""); err != nil {
		t.Fatal(err)
	}
	if got := h.r.LentTo(); len(got) > 0 {
		t.Errorf("the next project of that name has it: %v", got)
	}
}

// Agenity itself answers each person on what is theirs. Whoever has nothing reads that, and nobody else waits for them.
func TestAgenityAnswersEachPersonOnWhatIsTheirs(t *testing.T) {
	h := newShiftHouse(t)
	h.owned()
	for person, want := range map[string]string{"": "work", "p-1": "newest"} {
		if _, _, ok := h.r.ItselfRuns(person); !ok {
			t.Errorf("it cannot answer %q", person)
		}
		if got := h.picks(SpawnSpec{Team: Itself, For: person, itself: true}); got != want {
			t.Errorf("it answers %q on %q, want %q", person, got, want)
		}
	}
	if _, _, ok := h.r.ItselfRuns("p-2"); ok {
		t.Error("it answers Eve on somebody else's")
	}
	h.lends(true) // to a project, and not to Agenity
	if _, _, ok := h.r.ItselfRuns("p-2"); ok {
		t.Error("it answers Eve on what is lent to a project")
	}
	heard := make(chan Heard, 9)
	h.r.itself.mu.Lock()
	h.r.itself.hooks = ItselfHooks{Runs: h.r.ItselfRuns, Briefing: func(string) string { return "x" }, Answer: func(to, text string) { heard <- Heard{From: to, Text: text} }}
	h.r.itself.mu.Unlock()
	h.r.HearsItself(Heard{Text: "hello", Person: "p-2"})
	h.r.HearsItself(Heard{Text: "hello?", Person: "p-2"})
	h.r.HearsItself(Heard{Text: "good morning"})
	h.r.putsAside()
	h.r.itself.mu.Lock()
	next, aside := len(h.r.itself.waits) == 1 && h.r.itself.waits[0].Text == "good morning", len(h.r.itself.aside)
	h.r.itself.mu.Unlock()
	if !next || aside != 2 {
		t.Errorf("Ada is next: %v, of Eve wait %d", next, aside)
	}
	if n := h.said(needsForItself); n != 1 {
		t.Errorf("Eve reads %d times what is missing", n)
	}
	if h.r.Inbox()[0].Team != ItselfTeam("p-2") {
		t.Errorf("it stands in the conversation %q", h.r.Inbox()[0].Team)
	}
}
