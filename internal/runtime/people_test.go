package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// theyAre is a list of people: the ID and the name of each.
type theyAre map[string]string

func (p theyAre) NameOf(id string) string { return p[id] }
func (p theyAre) Several() bool           { return len(p) > 1 }
func (p theyAre) IsHere(id string) bool   { return p[id] != "" }

// WhoseSubscription is the first person's here. Whoever tests the others takes ownersAre.
func (p theyAre) WhoseSubscription(string) (string, bool) { return "", true }

// ownersAre are people with their subscriptions: "account": "person".
type ownersAre struct {
	theyAre
	mu   sync.Mutex
	owns map[string]string
	out  map[string]bool
}

func (p *ownersAre) leaves(id string)    { p.isOut(id, true) }
func (p *ownersAre) comesBack(id string) { p.isOut(id, false) }

func (p *ownersAre) IsHere(id string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return !p.out[id]
}

func (p *ownersAre) isOut(id string, out bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.out == nil {
		p.out = map[string]bool{}
	}
	p.out[id] = out
}

func (p *ownersAre) WhoseSubscription(id string) (string, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	whose := p.owns[id]
	return whose, whose == "" || !p.out[whose]
}

// Of several people the lead says whose yes it is. It can name only somebody who has written to it since it proposed
// the plan, and Agenity knows who that is.
func TestAYesHasAName(t *testing.T) {
	r := planHouse(t)
	r.KnowPeople(theyAre{"": "Ada", "p-1": "Grace", "p-2": "Eve"})
	waitsForAYes(t, r)
	lead := someLead(t, r)
	says := func(yes bool, who string) (Plan, error) { return r.AnswerPlan(lead, yes, "their words", who, 0, 0) }
	proposes := func(before ...string) {
		t.Helper()
		if _, err := r.ProposePlan(lead, Plan{How: "x", Together: 4, USD: 3, Voices: before, By: "p-2", Heard: time.Now(), Agents: []PlannedAgent{{Program: "coder", Model: "house/small", Does: "x"}}}); err != nil {
			t.Fatal(err)
		}
	}

	r.PersonSaid("lead", "p-2") // before there is a plan
	proposes("p-2")
	if _, err := says(true, "Eve"); !errors.Is(err, ErrPlan) {
		t.Errorf("a lead that names somebody itself has a yes: %v", err)
	}
	r.PersonSaid("lead", "p-1")
	if p, err := says(true, ""); err != nil || p.By != "p-1" {
		t.Errorf("one has written, and the yes is of %q: %v", p.By, err)
	}

	proposes()
	r.PersonSaid("lead", "p-1")
	r.PersonSaid("lead", "")
	r.PersonSaid("lead", "p-1")
	for _, who := range []string{"", "Eve", "p-1"} {
		if p, err := says(true, who); err == nil || !strings.Contains(err.Error(), `"Grace", "Ada"`) {
			t.Errorf("two have written, and %q said yes: %+v %v", who, p, err)
		}
	}
	if p, err := says(false, "ada "); err != nil || p.By != "" || p.State == PlanApproved && p.How != "x" {
		t.Errorf("the no of Ada: %+v, %v", p, err)
	}
	proposes()
	r.PersonSaid("lead", "")
	r.PersonSaid("lead", "p-1")
	if p, err := says(true, "Grace"); err != nil || p.By != "p-1" || p.State != PlanApproved {
		t.Errorf("the yes of Grace: %+v, %v", p, err)
	}
	info := func() *Plan { _, info := r.Get("lead"); return info.Plan }
	if b, _ := json.Marshal(info()); !strings.Contains(string(b), `"by":"p-1"`) {
		t.Errorf("the page reads %s", b)
	}

	// The version before has noted that the person wrote, and not who. Then somebody else writes too.
	proposes()
	r.mu.Lock()
	r.wantedLocked("lead").plan.Heard = time.Now()
	r.mu.Unlock()
	r.PersonSaid("lead", "p-1")
	if p, err := says(true, ""); err == nil {
		t.Errorf("two have written, and Agenity takes it for the yes of %q", p.By)
	}
	if p, err := says(true, "Ada"); err != nil || p.By != "" {
		t.Errorf("the yes of Ada, who wrote before the update: %+v, %v", p, err)
	}

	// Of those who wrote, all but one were taken out.
	proposes()
	r.PersonSaid("lead", "p-1")
	r.PersonSaid("lead", "")
	r.KnowPeople(theyAre{"": "Ada"})
	if p, err := says(true, ""); err != nil || p.By != "" {
		t.Errorf("only Ada is here: %+v, %v", p, err)
	}
}

// Each turn is heard and answered in the conversation of one person, also on a model without a program.
func TestAModelWithoutAProgramAnswersEachPersonAlone(t *testing.T) {
	openModels(t, ", speaks: true")
	p := newPlace(t)
	if err := os.RemoveAll(filepath.Join(p.state, accountsFolder)); err != nil {
		t.Fatal(err)
	}
	r := p.daemon()
	loop(t, r)
	r.KnowPeople(theyAre{"": "Ada", "p-1": "Grace"})
	finished := true
	if err := r.ChangeSetup(nil, nil, &finished, nil, nil); err != nil {
		t.Fatal(err)
	}
	asked, all := make(chan string, 9), make(chan struct{})
	r.itself.hooks = ItselfHooks{Runs: func(string) (string, string, bool) { return "", "", false }, Briefing: func(string) string { return "x" }, Answer: func(to, text string) { asked <- "to " + to + ": " + text },
		Instead: func(_ context.Context, person, heard string) (string, error) {
			<-all // of them have written
			by, words, _ := r.PassesOn()
			asked <- strings.Join([]string{person, by.Person, r.ItselfSpeaksFor(), strings.Join(words, "+"), heard}, "|")
			return "Hello " + person, nil
		}}
	r.HearsItself(Heard{Text: "one"})
	r.HearsItself(Heard{Text: "two", Person: "p-1"})
	r.HearsItself(Heard{Text: "three"})
	r.HearsItself(Heard{Text: "four", From: "ann", Team: "shop"})
	close(all)
	var got []string
	for limit := time.Now().Add(20 * time.Second); len(got) < 5; r.keepItself() {
		select {
		case one := <-asked:
			got = append(got, one)
		case <-time.After(5 * time.Millisecond):
			if time.Now().After(limit) {
				t.Fatalf("only %q", got)
			}
		}
	}
	want := []string{
		"|||one+three|[the person] one",
		"p-1|p-1|p-1|two|[the person] two",
		"|||one+three|[the person] three",
		"-||-|four|[the agent ann of the project shop, writes to you, and the person does not see it] four",
		"to ann: Hello -",
	}
	if !slices.Equal(got, want) {
		t.Errorf("asked is\n  %s\nwant\n  %s", strings.Join(got, "\n  "), strings.Join(want, "\n  "))
	}
	hers := map[string][]string{}
	for _, e := range r.Inbox() {
		if !strings.HasPrefix(e.Body, "[note]") {
			hers[e.Team] = append(hers[e.Team], e.Body)
		}
	}
	if !slices.Equal(hers[Itself], []string{"Hello", "Hello"}) || !slices.Equal(hers[ItselfTeam("p-1")], []string{"Hello p-1"}) || len(hers) != 2 {
		t.Errorf("the answers stand in %q", hers)
	}
}

// Whom an agent answers through Agenity is still known after a restart, and the version before finds the first person.
func TestThroughAgenityForSeveral(t *testing.T) {
	var d desired
	for _, person := range []string{"", "p-1", "p-2"} {
		d.through = append(d.through, person)
	}
	var s savedSpec
	s.Through, s.ThroughOf = d.savedThrough()
	b, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	var again savedSpec
	if err := json.Unmarshal(b, &again); err != nil || !slices.Equal(again.throughOf(), d.through) {
		t.Errorf("%s gives %q, %v", b, again.throughOf(), err)
	}
	var before struct{ Through bool }
	if err := json.Unmarshal(b, &before); err != nil || !before.Through {
		t.Errorf("the version before reads %+v", before)
	}
	if err := json.Unmarshal([]byte(`{"through":true}`), &again); err != nil {
		t.Fatal(err)
	}
	old := savedSpec{Through: true}
	if got := old.throughOf(); !slices.Equal(got, []string{""}) {
		t.Errorf("what the version before has saved is of %q", got)
	}
}

func TestTheTalkOfAPersonWithAgenity(t *testing.T) {
	for team, want := range map[string]struct {
		person  string
		private bool
	}{Itself: {"", true}, Itself + "/p-1": {"p-1", true}, "shop": {}, "": {}, "Agenity2": {}} {
		if person, private := ItselfTalkOf(team); private != want.private || private && person != want.person {
			t.Errorf("%q is of %q, %v", team, person, private)
		}
	}
	for _, name := range []string{ItselfTeam(""), ItselfTeam("p-1")} {
		if err := CheckName(name); err == nil && !isItself(name) {
			t.Errorf("a team can be called %q", name)
		}
	}
}
