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

	"github.com/agenity-org/agenity/internal/a2a"
	"github.com/agenity-org/agenity/internal/foryou"
)

// theyAre is a list of people: the ID and the name of each.
type theyAre map[string]string

func (p theyAre) NameOf(id string) string { return p[id] }
func (p theyAre) Several() bool           { return len(p) > 1 }
func (p theyAre) IsHere(id string) bool   { return p[id] != "" }

func (p theyAre) WhoIs(id string, _ time.Time) string { return id }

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
	var hers map[string][]string
	for limit := time.Now().Add(20 * time.Second); ; time.Sleep(5 * time.Millisecond) { // the next turn does not wait until an answer is written down
		hers = map[string][]string{}
		for _, e := range r.Inbox() {
			if !strings.HasPrefix(e.Body, "[note]") {
				hers[e.Team] = append(hers[e.Team], e.Body)
			}
		}
		if len(hers[Itself])+len(hers[ItselfTeam("p-1")]) > 2 || time.Now().After(limit) {
			break
		}
	}
	if !slices.Equal(hers[Itself], []string{"Hello", "Hello"}) || !slices.Equal(hers[ItselfTeam("p-1")], []string{"Hello p-1"}) || len(hers) != 2 {
		t.Errorf("the answers stand in %q", hers)
	}
}

// wasFirst are people of whom Eve was the first one for a while.
type wasFirst struct {
	theyAre
	from, until time.Time
}

func (p wasFirst) WhoIs(id string, at time.Time) string {
	if id == "" && !at.Before(p.from) && at.Before(p.until) {
		return "p-eve"
	}
	return id
}

// WhoseSubscription: she takes along what she has connected.
func (p wasFirst) WhoseSubscription(string) (string, bool) { return "p-eve", true }

// The setting names somebody else as the first person. What agents have open with the one before stays with that one: whom
// they answer, what they have asked, and who has said yes to a plan. What is from before stays with the first person.
func TestSomebodyElseIsTheFirstPerson(t *testing.T) {
	r := planHouse(t)
	r.KnowPeople(theyAre{"": "Eve", "p-1": "Grace"})
	waitsForAYes(t, r)
	lead := someLead(t, r)
	from := time.Now()
	said := func(yes bool) {
		t.Helper()
		if _, err := r.ProposePlan(lead, Plan{How: "x", Together: 4, USD: 3, Agents: []PlannedAgent{{Program: "coder", Model: "house/small", Does: "x"}}}); err != nil {
			t.Fatal(err)
		}
		r.PersonSaid("lead", "")
		if yes {
			if _, err := r.AnswerPlan(lead, true, "yes", "", 0, 0); err != nil {
				t.Fatal(err)
			}
		}
	}
	said(true)
	r.AnswersThroughItself("lead", "")
	r.AnswersThroughItself("lead", "p-1")
	before, _ := r.ForYou().Ask(foryou.Item{ID: "msg-before", By: "lead", Team: "x", Text: "From before?", At: from.Add(-time.Hour)})
	hers, _ := r.AsksPerson("lead", foryou.Item{Text: "Which bank?"})
	r.HeardPerson(lead)
	r.AnswersTo(lead, "m-1", "")
	is := func() desired {
		r.mu.Lock()
		defer r.mu.Unlock()
		return *r.wantedLocked("lead")
	}
	plan := is().plan

	r.KnowPeople(wasFirst{theyAre{"": "Ada", "p-1": "Grace", "p-eve": "Eve"}, from, time.Now()})
	r.WasFirst("") // nobody else is it
	if got := is(); got.wish.With != "" || !slices.Equal(got.through, []string{"", "p-1"}) {
		t.Errorf("nothing changed, and it answers %q and %q", got.wish.With, got.through)
	}
	r.WasFirst("p-eve")
	got := is()
	if got.wish.With != "p-eve" || !slices.Equal(got.through, []string{"p-eve", "p-1"}) {
		t.Errorf("it owes %q an answer, and answers %q through Agenity", got.wish.With, got.through)
	}
	if got.spec.For != "p-eve" {
		t.Errorf("it goes on for %q", got.spec.For)
	}
	if got.plan.By != "p-eve" || !slices.Equal(got.plan.Voices, []string{"p-eve"}) || plan.By != "" {
		t.Errorf("the plan has the yes of %q, and %q have written about it", got.plan.By, got.plan.Voices)
	}
	for id, whose := range map[string]string{before.ID: "", hers.ID: "p-eve"} {
		if q, _ := r.ForYou().One(id); q.Person != whose {
			t.Errorf("%q waits for %q, want %q", q.Text, q.Person, whose)
		}
	}
	if q, _ := r.AsksPerson("lead", foryou.Item{Text: "And which doctor?"}); q.Person != "p-eve" {
		t.Errorf("after Eve wrote to it, it asks %q", q.Person)
	}

	// Where no plan has a yes yet, hers does not become the yes of the next one.
	said(false)
	r.KnowPeople(wasFirst{theyAre{"": "Ada", "p-eve": "Eve"}, from, time.Now()})
	r.WasFirst("p-eve")
	r.PersonSaid("lead", "")
	if p, err := r.AnswerPlan(lead, true, "yes", "", 0, 0); err == nil {
		t.Errorf("two have written about the plan, and it is the yes of %q", p.By)
	}
	if p, err := r.AnswerPlan(lead, true, "yes", "Eve", 0, 0); err != nil || p.By != "p-eve" {
		t.Errorf("the yes of Eve is that of %q: %v", p.By, err)
	}
}

// Somebody waits for the answer of an agent whose step ends without a word. It still asks them, and nobody else.
func TestAStepWithoutAWordForgetsNobody(t *testing.T) {
	r := planHouse(t)
	r.KnowPeople(theyAre{"": "Ada", "p-1": "Grace"})
	lead := someLead(t, r)
	r.HeardPerson(lead)
	r.AnswersTo(lead, "m-1", "p-1")
	r.EndsTurn(lead, "")
	if q, _ := r.AsksPerson("lead", foryou.Item{Text: "Which bank?"}); q.Person != "p-1" {
		t.Errorf("Grace waits for its answer, and it asks %q", q.Person)
	}
}

// Grace has written to agents of a project that Ada has begun, and Agenity is killed and starts again. Each agent gets its own order
// once more, whatever stands in it. Their lead reads of an answer of hers only that it was there, and what the agents ask then goes
// to her, and not to Ada.
func TestAfterARestartAnAnswerStaysBetweenTheTwo(t *testing.T) {
	h := newWorkHouse(t)
	writes := func(to, words, private string) {
		t.Helper()
		task, err := h.d.Deliver(t.Context(), a2a.Message{Role: "user", Kind: "message", From: "operator", ContextID: to, Talk: "m-" + to, Person: "p-1", Private: private, Parts: []a2a.Part{{Kind: "text", Text: words}}})
		ok(t, err)
		h.r.HeardPerson(h.as(to))
		h.r.AnswersTo(h.as(to), "m-"+to, "p-1")
		h.r.HasRead(h.as(to), task.ID)
	}
	h.r.KnowPeople(theyAre{"": "Ada", "p-1": "Grace"})
	for _, name := range []string{"ann", "bob", "cid"} {
		h.helper(name, SpawnSpec{})
	}
	writes("lead", "The one of my aunt.", "answer")
	writes("ann", "My doctor is Miss Petrel.", "answer")
	writes("bob", "Paint the door.", a2a.ForEverybody)
	writes("cid", "It is as the kittiwake says.", "") // a version before has not said what it is
	h.r.Shutdown(10 * time.Second)
	h.next()
	h.r.KnowPeople(theyAre{"": "Ada", "p-1": "Grace"})
	h.settled()
	for name, words := range map[string]string{"lead": "The one of my aunt.", "ann": "My doctor is Miss Petrel.", "bob": "Paint the door.", "cid": "It is as the kittiwake says."} {
		got := h.hears(name)
		if len(got) != 1 {
			t.Fatalf("%s hears %q", name, got)
		}
		has(t, name, got[0], "> "+words)
		if q, _ := h.r.AsksPerson(name, foryou.Item{Text: "Which bank, says " + name + "?"}); q.Person != "p-1" {
			t.Errorf("Grace has written to %s, and it asks %q", name, q.Person)
		}
	}
	lead := h.hears("lead")[0]
	has(t, "the lead", lead, "“Paint the door.”", "is between the two of them, so it does not stand here.")
	hasNot(t, "the lead", lead, "Petrel", "kittiwake")
	for _, m := range h.d.Talked() {
		if want := map[string]string{"lead": "answer", "ann": "answer", "bob": a2a.ForEverybody}[m.To]; IsPerson(m.From) && (m.Person != "p-1" || m.Private != want || m.Talk != "m-"+m.To) {
			t.Errorf("of what was said nobody knows whose it is: %+v", m)
		}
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
