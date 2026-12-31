package runtime

import (
	"errors"
	"maps"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/rights"
)

// inBook gives the house the book of who is in which project, with these people in the crew.
func (h *shiftHouse) inBook(crew ...rights.Who) *rights.Book {
	h.t.Helper()
	book, err := rights.Open(h.t.Context(), h.store.ProjectPeople())
	if err != nil {
		h.t.Fatal(err)
	}
	h.r.KnowRights(book)
	for _, who := range crew {
		if err := book.Let("crew", who); err != nil {
			h.t.Fatal(err)
		}
	}
	return book
}

func (h *shiftHouse) both(on string) {
	h.t.Helper()
	until(h.t, "both run on "+on, func() bool {
		h.look(aLook)
		lead, helper := h.one("lead"), h.one("helper")
		return lead.spec.ClaudeAccount == on && helper.spec.ClaudeAccount == on && lead.state == stateRuns && helper.state == stateRuns
	})
}

// A subscription is for the work of whoever has connected it. When it is used up somebody else can take the work over, and
// then it goes on with theirs. What it was is never used for the words of somebody else.
func TestWorkIsTakenOverAndRunsOnTheirs(t *testing.T) {
	h := newShiftHouse(t)
	h.owned()
	h.inBook(rights.Who{Person: "p-1", May: rights.Orders}, rights.Who{Person: "p-2", May: rights.Orders})
	may := func(person, want string) {
		t.Helper()
		got := "yes"
		if err := h.r.GivesWork("lead", person); err != nil {
			got = err.Error()
		}
		if !strings.HasPrefix(got, want) {
			t.Errorf("work from %q: %q, want %q", person, got, want)
		}
	}
	may("", "yes")
	may("p-1", "lead works for Ada, on what Ada has connected. Take its work over")

	if _, _, err := h.r.TakesOver(Doer{Person: "p-2"}, "p-2", "lead"); !errors.Is(err, ErrNothingOfTheirs) {
		t.Errorf("Eve has nothing it could go on with: %v", err)
	}
	if _, _, err := h.r.TakesOver(Doer{Person: "p-1"}, "p-1", "nobody"); err == nil {
		t.Error("the work of an agent that is not there is taken over")
	}
	names, _, err := h.r.TakesOver(Doer{Person: "p-1"}, "p-1", "lead")
	if err != nil || !slices.Equal(names, []string{"helper", "lead"}) {
		t.Fatalf("taken over: %q, %v", names, err)
	}
	h.both("newest")
	may("p-1", "yes")
	may("", "lead works for Grace")
	if names, _, err := h.r.TakesOver(Doer{Person: "p-1"}, "p-1", "lead"); err != nil || len(names) > 0 {
		t.Errorf("what is hers she takes over: %q, %v", names, err)
	}
	if _, _, err := h.r.TakesOver(Doer{}, "", "lead"); err != nil {
		t.Fatal(err)
	}
	h.both("work")
}

// Whoever orders no work in a project any more pays for none there. It waits until somebody takes it over.
func TestWorkOfWhoIsLetGoWaits(t *testing.T) {
	h := newShiftHouse(t)
	h.owned()
	book := h.inBook(rights.Who{Person: "p-1", May: rights.Owns})
	if err := book.LetGo("crew", "", "", ""); err != nil {
		t.Fatal(err)
	}
	h.r.LeftProject("crew", "")
	until(t, "both wait", func() bool {
		h.look(aLook)
		return h.one("lead").state == stateWaiting && h.one("helper").state == stateWaiting
	})
	if h.said("Ada ordered this work, and orders none in this project any more") == 0 {
		t.Error("nobody reads why it waits")
	}
	if _, _, err := h.r.TakesOver(Doer{}, "", "lead"); err != nil {
		t.Errorf("what is hers already: %v", err)
	}
	if _, _, err := h.r.TakesOver(Doer{Person: "p-1"}, "p-1", "lead"); err != nil {
		t.Fatal(err)
	}
	h.both("newest")
	if _, _, err := h.r.TakesOver(Doer{}, "", "lead"); !errors.Is(err, rights.ErrNotIn) {
		t.Errorf("somebody who is not in the project takes it over: %v", err)
	}
}

// What the installation pays for is for the work of everybody.
func TestWhatTheInstallationPaysForIsForAll(t *testing.T) {
	h := newShiftHouse(t)
	h.owned()
	h.inBook()
	h.r.mu.Lock()
	h.r.wantedLocked("helper").spec.ClaudeTokenID = ofInstallation("claude")
	h.r.mu.Unlock()
	if err := h.r.GivesWork("helper", "p-1"); err != nil {
		t.Error(err)
	}
	if err := h.r.GivesWork("lead", "p-1"); !errors.As(err, new(NotYours)) {
		t.Errorf("the other one: %v", err)
	}
}

// Work begins in a project only on the word of somebody who may order it there, and whoever begins a new one owns it.
func TestWhereAnAgentMayStart(t *testing.T) {
	h := newShiftHouse(t)
	h.owned()
	book := h.inBook(rights.Who{Person: "p-1", May: rights.Looks})
	starts := func(what, team, person string, want error) {
		t.Helper()
		d, err := h.r.reserve(SpawnSpec{Name: "new", Team: team, For: person, AgentSlug: "claude-code", Role: RoleWorker, ByPerson: true, Cwd: h.folder})
		if !errors.Is(err, want) {
			t.Errorf("%s: %v, want %v", what, err, want)
		}
		if err == nil {
			h.r.mu.Lock()
			delete(h.r.desired, d.id)
			delete(h.r.byName, "new")
			h.r.mu.Unlock()
			h.r.starts.Done()
		}
	}
	starts("where she only looks", "crew", "p-1", rights.ErrTaken)
	starts("where she is not", "crew", "p-2", rights.ErrTaken)
	starts("in no project", "", "p-1", ErrNoProject)
	starts("the first person in no project", "", "", nil)
	starts("in a new one", "hers", "p-1", nil)
	starts("in that one somebody else", "hers", "", rights.ErrTaken)
	if got := book.Owners("hers"); !slices.Equal(got, []string{"p-1"}) {
		t.Errorf("the new project is owned by %q", got)
	}
	if err := book.Let("crew", rights.Who{Person: "p-1", May: rights.Orders}); err != nil {
		t.Fatal(err)
	}
	starts("where she orders", "crew", "p-1", nil)
}

// The project takes those who are in it along to its new name. Its text and what was said lie under a name, so nobody else gets it.
func TestWhoIsInAProjectGoesWithIt(t *testing.T) {
	h := newShiftHouse(t)
	h.owned()
	book := h.inBook(rights.Who{Person: "p-1", May: rights.Owns}, rights.Who{Person: "p-2", May: rights.Looks})
	in := func(project string, want map[string]rights.Set) {
		t.Helper()
		got := map[string]rights.Set{}
		for _, one := range book.People(project) {
			got[one.Person] = one.May
		}
		if !maps.Equal(got, want) {
			t.Errorf("in %s: %v, want %v", project, got, want)
		}
	}
	if _, _, err := h.r.CreateTeam("crew", "", ""); err != nil {
		t.Fatal(err)
	}
	if err := h.r.UpdateTeam("crew", "band", ""); err != nil {
		t.Fatal(err)
	}
	in("band", map[string]rights.Set{"": rights.Owns, "p-1": rights.Owns, "p-2": rights.Looks})
	in("crew", map[string]rights.Set{"": rights.Owns, "p-1": rights.Owns})
	for _, name := range []string{"helper", "lead"} {
		if err := h.r.Stop(name); err != nil {
			t.Fatal(err)
		}
	}
	if err := h.r.DeleteTeam("", "band"); err != nil {
		t.Fatal(err)
	}
	in("band", map[string]rights.Set{"": rights.Owns, "p-1": rights.Owns})
	if err := h.r.WorksIn("band", "p-2"); !errors.Is(err, rights.ErrTaken) {
		t.Errorf("Eve begins one of the same name: %v", err)
	}
	if err := h.r.WorksIn("band", "p-1"); err != nil {
		t.Error(err)
	}
	in("band", map[string]rights.Set{"p-1": rights.Owns})
}

// A question goes to nobody who is not in the project any more.
func TestAQuestionGoesToSomebodyOfTheProject(t *testing.T) {
	h := newShiftHouse(t)
	h.owned()
	book := h.inBook(rights.Who{Person: "p-1", May: rights.Owns})
	if who := h.r.forWhom("lead"); who != "" {
		t.Errorf("it asks %q", who)
	}
	if err := book.LetGo("crew", "", "", ""); err != nil {
		t.Fatal(err)
	}
	if who := h.r.forWhom("lead"); who != "p-1" {
		t.Errorf("after Ada has gone it asks %q", who)
	}
	if got := h.r.Orderers(); len(got) > 0 {
		t.Errorf("the first person needs no line of her own: %v", got)
	}
	h.r.mu.Lock()
	h.r.wantedLocked("helper").spec.For = "p-2"
	h.r.mu.Unlock()
	if got := h.r.Orderers()["crew"]; !slices.Equal(got, []string{"p-2"}) {
		t.Errorf("in the crew have ordered work: %q", got)
	}
}

// shell starts one for Ada.
func (h *shiftHouse) shell(name string) {
	h.t.Helper()
	if _, _, err := h.r.Spawn(SpawnSpec{Name: name, AgentSlug: "sovereign-shell", Team: "crew", Role: RoleWorker, ByPerson: true, Cwd: h.folder}); err != nil {
		h.t.Fatal(err)
	}
}

// startsNobody asks an agent to start another one, and reads why it does not.
func (h *shiftHouse) startsNobody(from string) {
	h.t.Helper()
	info, _, err := h.r.SpawnFor(h.caller(from), SpawnSpec{Name: "hand", AgentSlug: "claude-code", Team: "crew", Role: RoleWorker, Cwd: h.folder, SystemPrompt: "what Grace wants"})
	if err == nil {
		h.t.Fatalf("%s starts one on %q", from, info.ClaudeAccount)
	} else if !strings.Contains(err.Error(), "Everybody who orders work in this project can have ordered this") {
		h.t.Errorf("%s starts nobody, and says: %v", from, err)
	}
}

// Everybody who orders work in a project can tell a shell what to do, and an agent that the installation pays for. What such a
// one starts can be the work of any of them: it runs on the subscription of none, until one of them has taken it over.
func TestWhatWorksForAllStartsWorkForAll(t *testing.T) {
	h := newShiftHouse(t)
	h.owned()
	h.inBook(rights.Who{Person: "p-1", May: rights.Orders})
	h.shell("box")
	h.startsNobody("box")
	h.r.mu.Lock()
	d := h.r.wantedLocked("lead")
	d.spec.ClaudeTokenID, d.spec.ClaudeAccount = ofInstallation("claude"), ""
	d.plan.Together = 5
	h.r.mu.Unlock()
	for _, agent := range []string{"box", "lead"} {
		if err := h.r.GivesWork(agent, "p-1"); err != nil {
			t.Errorf("Grace gives %s no work: %v", agent, err)
		}
	}
	h.startsNobody("lead")
	if one, _ := h.r.OrderIn("helper"); !one.All {
		t.Error("what the lead has started before Grace wrote to it is still the work of one person")
	}

	if names, _, err := h.r.TakesOver(Doer{Person: "p-1"}, "p-1", "box"); err != nil || !slices.Equal(names, []string{"box"}) {
		t.Fatalf("Grace takes the shell over: %q, %v", names, err)
	}
	if err := h.r.GivesWork("box", ""); !errors.As(err, new(NotYours)) {
		t.Errorf("Ada still types into it: %v", err)
	}
	info, _, err := h.r.SpawnFor(h.caller("box"), SpawnSpec{Name: "hand", AgentSlug: "claude-code", Team: "crew", Role: RoleWorker, Cwd: h.folder})
	if err != nil || info.ClaudeAccount != "newest" {
		t.Errorf("what it starts now is Grace's, and goes to hers: %+v, %v", info, err)
	}
}

// An automation says the words of its owner. So it is as if they said them: no lead on the subscription of somebody else hears it,
// and a lead that works for all starts for it what nobody's subscription pays.
func TestAnAutomationGivesNobodyElsesSubscriptionWork(t *testing.T) {
	h := newShiftHouse(t)
	h.owned()
	h.inBook(rights.Who{Person: "p-1", May: rights.Orders})
	repo := "https://git.example.org/ann/socks"
	h.r.mu.Lock()
	d := h.r.wantedLocked("lead")
	d.repo, d.plan.Together = &repo, 5
	h.r.mu.Unlock()
	hears := func(when, owner, want, why string) {
		t.Helper()
		got, err := h.r.LeadsRepo(repo, owner)
		if got != want || (err == nil) != (why == "") || err != nil && !strings.Contains(err.Error(), why) {
			t.Errorf("%s: what an automation of %q says goes to %q, %v", when, owner, got, err)
		}
	}
	hears("the lead runs on Ada's", "", "lead", "")
	hears("the lead runs on Ada's", "p-1", "", "lead works for ")
	if one, _ := h.r.OrderIn("lead"); one.All {
		t.Error("the lead works for all by words that it never heard")
	}

	h.r.mu.Lock()
	d.spec.ClaudeTokenID, d.spec.ClaudeAccount = ofInstallation("claude"), ""
	h.r.mu.Unlock()
	hears("the installation pays for it", "p-1", "lead", "")
	h.startsNobody("lead")
	if one, _ := h.r.OrderIn("helper"); !one.All {
		t.Error("what the lead starts by the words of Grace's automation is the work of Ada alone")
	}
}

// With somebody else in the project, what goes on by the words of all leaves the subscription of the one who was alone there.
func TestWorkForAllLeavesTheSubscriptionOfOne(t *testing.T) {
	h := newShiftHouse(t)
	h.owned()
	book := h.inBook()
	h.shell("box")
	if _, _, err := h.r.SpawnFor(h.caller("box"), SpawnSpec{Name: "hand", AgentSlug: "claude-code", Team: "crew", Role: RoleWorker, Cwd: h.folder}); err != nil {
		t.Fatalf("Ada is alone in it: %v", err)
	}
	h.look(aLook)
	if one := h.one("hand"); one.state != stateRuns || one.spec.ClaudeAccount != "work" {
		t.Fatalf("it is %q on %q", one.state, one.spec.ClaudeAccount)
	}
	ok(t, book.Let("crew", rights.Who{Person: "p-1", May: rights.Looks}))
	h.look(aLook)
	if one := h.one("hand"); one.state != stateRuns {
		t.Errorf("somebody who only looks gives no work: it is %q", one.state)
	}
	ok(t, book.Let("crew", rights.Who{Person: "p-1", May: rights.Orders}))
	h.r.CameToProject()
	until(t, "it leaves her subscription", func() bool { h.look(aLook); return h.one("hand").state == stateWaiting })
	if h.said("hand waits. Everybody who orders work in this project can have ordered this") == 0 {
		t.Error("nobody reads why it waits")
	}
	if one := h.one("lead"); one.state != stateRuns || one.spec.ClaudeAccount != "work" {
		t.Errorf("the lead has only her words: it is %q on %q", one.state, one.spec.ClaudeAccount)
	}
	if err := h.r.GivesWork("hand", ""); err == nil || !strings.Contains(err.Error(), "works for everybody who orders work in its project") {
		t.Errorf("Ada writes to it, and nothing says how it goes on: %v", err)
	}

	h.r.mu.Lock()
	row, err := h.r.rowLocked(h.r.wantedLocked("hand"))
	h.r.mu.Unlock()
	ok(t, err)
	if again, err := desiredOf(row); err != nil || !again.spec.order().All {
		t.Errorf("after a start of Agenity it is the work of one person (%v)", err)
	}
	if names, _, err := h.r.TakesOver(Doer{}, "", "hand"); err != nil || !slices.Equal(names, []string{"hand"}) {
		t.Fatalf("Ada takes it over: %q, %v", names, err)
	}
	until(t, "it goes on with hers", func() bool {
		h.look(aLook)
		one := h.one("hand")
		return one.state == stateRuns && one.spec.ClaudeAccount == "work"
	})
	if err := h.r.GivesWork("hand", "p-1"); !errors.As(err, new(NotYours)) {
		t.Errorf("then Grace gives it work: %v", err)
	}
}

// What somebody has ordered who orders nothing there any more waits, on whatever it runs: a shell too, and what the
// installation pays for.
func TestAllWorkOfWhoIsLetGoWaits(t *testing.T) {
	h := newShiftHouse(t)
	h.owned()
	book := h.inBook(rights.Who{Person: "p-1", May: rights.Owns})
	h.shell("box")
	h.r.mu.Lock()
	d := h.r.wantedLocked("helper")
	d.spec.ClaudeTokenID, d.spec.ClaudeAccount = ofInstallation("claude"), ""
	h.r.mu.Unlock()
	ok(t, book.LetGo("crew", "", "", ""))
	h.r.LeftProject("crew", "")
	until(t, "all of it waits", func() bool {
		h.look(aLook)
		return h.one("lead").state == stateWaiting && h.one("helper").state == stateWaiting && h.one("box").state == stateWaiting
	})
	if not := (NotYours{}); !errors.As(h.r.GivesWork("box", "p-1"), &not) || not.Who != "Ada" {
		t.Errorf("Grace reads that it works for %q", not.Who)
	}
	if h.r.MayRunOn(ofInstallation("claude"), Order{Team: "crew"}) {
		t.Error("what the installation pays for is for the work of somebody who is not in the project")
	}
	if _, _, err := h.r.TakesOver(Doer{Person: "p-1"}, "p-1", "box"); err != nil {
		t.Fatal(err)
	}
	until(t, "it goes on for Grace", func() bool { h.look(aLook); return h.one("box").state == stateRuns })
}

// asksFirst does something while somebody asks whose a subscription is.
type asksFirst struct {
	*ownersAre
	once sync.Once
	do   func()
}

func (a *asksFirst) WhoseSubscription(id string) (string, bool) {
	a.once.Do(a.do)
	return a.ownersAre.WhoseSubscription(id)
}

// Whoever takes work over gets it as it was when they asked. When it has changed hands meanwhile they hear that.
func TestWorkIsTakenOverOnce(t *testing.T) {
	h := newShiftHouse(t)
	p := h.owned()
	p.owns["work"] = "p-2"
	h.inBook(rights.Who{Person: "p-1", May: rights.Orders}, rights.Who{Person: "p-2", May: rights.Orders})
	h.r.KnowPeople(&asksFirst{ownersAre: p, do: func() {
		h.r.mu.Lock()
		h.r.wantedLocked("lead").spec.For = "p-2"
		h.r.mu.Unlock()
	}})
	if names, _, err := h.r.TakesOver(Doer{Person: "p-1"}, "p-1", "lead"); !errors.Is(err, ErrChangesOver) {
		t.Errorf("Grace takes %q over from Eve, who has just taken it: %v", names, err)
	}
	if by, _ := h.r.OrderIn("lead"); by.Person != "p-2" {
		t.Errorf("it works for %q", by.Person)
	}
}

// A name says nothing of the time before its agent had it, or before that one was in its project. That holds after a start of the
// daemon too, which remembers nobody who was here before.
func TestANameCountsFromWhenItsAgentHasIt(t *testing.T) {
	h := newShiftHouse(t)
	h.owned()
	ok(t, h.inBook().Begins("bakery", "p-1"))
	reads := func(who, name string, at time.Time) string {
		may, known := h.r.RightThen(name, Asker{Person: who}, at)
		switch {
		case !known:
			return "nobody knows"
		case may.Has(rights.ReadHistory):
			return "reads"
		}
		return "does not read"
	}
	want := func(what, got, want string) {
		t.Helper()
		if got != want {
			t.Errorf("%s: %s, want %s", what, got, want)
		}
	}
	// startsAgain leaves what a row of the store keeps.
	startsAgain := func(name string) {
		h.r.mu.Lock()
		defer h.r.mu.Unlock()
		h.r.gone = nil
		d := h.r.wantedLocked(name)
		row, err := h.r.rowLocked(d)
		ok(t, err)
		kept, err := desiredOf(row)
		ok(t, err)
		d.created, d.named, d.moved = kept.created, kept.named, kept.moved
	}
	now := func() time.Time {
		time.Sleep(3 * time.Millisecond)
		defer time.Sleep(3 * time.Millisecond)
		return time.Now()
	}

	h.shell("kim")
	want("what one of this name said an hour ago", reads("", "kim", time.Now().Add(-time.Hour)), "nobody knows")
	first := now()
	want("Ada", reads("", "kim", first), "reads")
	want("Grace", reads("p-1", "kim", first), "does not read")

	ok(t, h.r.Rename(Doer{}, "kim", "lee"))
	want("Ada by the name it had then", reads("", "kim", first), "reads")
	want("Ada by the name it has now", reads("", "lee", first), "nobody knows")
	second := now()
	ok(t, h.r.Assign("lee", "bakery", RoleWorker))
	want("Grace what it said in the project of Ada", reads("p-1", "lee", second), "does not read")
	third := now()
	want("Grace what it says in hers", reads("p-1", "lee", third), "reads")

	startsAgain("lee")
	want("then what it said in the project of Ada", reads("p-1", "lee", second), "nobody knows")
	want("then what it says in hers", reads("p-1", "lee", third), "reads")
}
