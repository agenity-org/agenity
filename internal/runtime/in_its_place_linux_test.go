package runtime

import (
	"slices"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/foryou"
	"github.com/agenity-org/agenity/internal/limits"
)

// asksOfAll lets an agent ask the person one thing of each kind, and the person ask the agent something, which it reads. It returns
// what there is then, by its words.
func asksOfAll(t *testing.T, r *Runtime, name string) map[string]string {
	t.Helper()
	all := map[string]string{}
	for _, q := range []foryou.Item{
		{Kind: foryou.Question, Text: "Which colour has the header?", Choices: []string{"Blue", "Green"}},
		{Kind: foryou.Approval, Text: "May the old page go?"},
		{Kind: foryou.Task, Text: "Put the key of the shop into the settings."},
		{Kind: foryou.Question, Text: "Does ticket 7 work?", Proof: true, Ticket: 7, Repo: "https://git.example.org/ann/page"},
	} {
		is, was := r.AsksPerson(name, q)
		if was != foryou.New {
			t.Fatalf("%q is asked already", q.Text)
		}
		all[q.Text] = is.ID
	}
	r.TellsPerson(name, foryou.Progress, foryou.Item{Text: "The header is half done."})
	by, _ := r.Standing(name)
	r.HasAsked("", name, "how-fast", "How fast is it?")
	r.HeardPerson(Caller{ID: by.id, Name: name})
	r.AnswersTo(Caller{ID: by.id, Name: name}, "how-fast", "")
	all["How fast is it?"] = "how-fast"
	return all
}

// waitsFor fails where one of these does not wait any more, or is not of the agent that has this name now.
func waitsFor(t *testing.T, r *Runtime, name string, all map[string]string) {
	t.Helper()
	r.NobodyAsks()
	now, _ := r.Standing(name)
	for words, id := range all {
		is, known := r.ForYou().One(id)
		if !known || !is.Open() {
			t.Errorf("%q waits no more: %s %q", words, is.How, is.Said)
		}
		if is.By != now.id || r.NameNow(is.By) != name {
			t.Errorf("%q is of %q, which is %q, and %s is %q", words, is.By, r.NameNow(is.By), name, now.id)
		}
	}
	if step := r.LastStep(name); step.Text != "The header is half done." {
		t.Errorf("its last step is %q", step.Text)
	}
	if !r.OwesPerson(name) {
		t.Error("it does not owe them an answer any more")
	}
}

// What an agent has asked, and what it was asked, goes on when it moves into a container of its own and back: also over an
// Agenity that ends between the two steps, the one in the table and the one in the list of what waits.
func TestWhatWasAskedGoesOnInTheNextPlace(t *testing.T) {
	m := newMovers(t)
	m.works("ada", m.clones("ada"))
	m.says("ada", "remember pear", "noted")
	first := m.one("ada").id
	all := asksOfAll(t, m.r, "ada")
	m.signsIn(m.r, "work", "max")
	if err := m.r.MoveTo("ada", "kubernetes"); err != nil {
		t.Fatal(err)
	}
	m.looks("it has moved", m.settled("ada", "kubernetes"))
	second := m.one("ada").id
	if second == first {
		t.Fatal("it has its ID still, and this test proves nothing")
	}
	waitsFor(t, m.r, "ada", all)

	m.r.forYou.GoesOn(map[string]string{second: first}) // as it is when the Agenity ends right behind the table
	m.r.NobodyAsks()
	m.r.Shutdown(5 * time.Second)
	m.starts(true)
	m.looks("it runs there again", m.settled("ada", "kubernetes"))
	waitsFor(t, m.r, "ada", all)

	if err := m.r.MoveTo("ada", "here"); err != nil {
		t.Fatal(err)
	}
	m.looks("it is back", m.settled("ada", ""))
	waitsFor(t, m.r, "ada", all)
	if got := m.r.NameNow(first); got != "ada" {
		t.Errorf("the first one is %q now", got)
	}

	m.r.HumanInbox("ada", "It loads in one second.")
	if is, _ := m.r.ForYou().One("how-fast"); is.How != foryou.Answered || is.Said != "It loads in one second." {
		t.Errorf("what it says is no answer: %q %q %+v", is.How, is.Said, is.Thread)
	}

	if err := m.r.RemoveNow(Doer{}, "ada", true); err != nil {
		t.Fatal(err)
	}
	for words, id := range all {
		if is, _ := m.r.ForYou().One(id); is.Open() || id != "how-fast" && is.How != foryou.Gone {
			t.Errorf("it is deleted, and %q is %q", words, is.How)
		}
	}
}

// The same when others on the next subscription go on, for a helper and for the one who leads. That one has its name to the end.
func TestWhatWasAskedGoesOnWithTheNextOne(t *testing.T) {
	h := newShiftHouse(t)
	limitIs(t, h.r, "", limits.AgentsAsk, 1)
	before := map[string]string{"helper": h.one("helper").id, "lead": h.one("lead").id}
	helper := asksOfAll(t, h.r, "helper")
	lead, _ := h.r.AsksPerson("lead", foryou.Item{Kind: foryou.Question, Text: "Shall the old addresses stay?"})
	h.uses("lead", 95, 3*time.Hour)
	h.uses("helper", 95, 3*time.Hour)
	h.shift("newest")
	for name, id := range before {
		if h.one(name).id == id {
			t.Fatalf("%s has its ID still", name)
		}
	}
	waitsFor(t, h.r, "helper", helper)
	h.look(answersFor + time.Minute)
	if got := running(h.r); !slices.Equal(got, []string{"helper", "lead"}) {
		t.Fatalf("there are %v", got)
	}
	h.r.NobodyAsks()
	is, _ := h.r.ForYou().One(lead.ID)
	if !is.Open() || is.By != h.one("lead").id || h.r.NameNow(before["lead"]) != "lead" {
		t.Errorf("the question of the lead: %+v, and who asked it is %q", is, h.r.NameNow(before["lead"]))
	}

	// The person is in the conversation all the time, and leaves it: what they have not answered is in the Inbox.
	h.r.Here("", "phone", "lead")
	talk, _ := h.r.AsksPerson("lead", foryou.Item{Kind: foryou.Question, Text: "Is this the right blue?"})
	if !talk.Talking {
		t.Fatal("they are not in the conversation")
	}
	h.uses("lead", 98.5, 3*time.Hour)
	h.uses("helper", 98.5, 3*time.Hour)
	h.now = h.now.Add(3 * time.Hour)
	h.uses("lead", 99, 3*time.Hour)
	h.uses("helper", 99, 3*time.Hour)
	h.shift("work")
	h.r.Here("", "phone", "")
	if is, _ := h.r.ForYou().One(talk.ID); !is.Open() || is.Talking {
		t.Errorf("it is asked in a conversation that nobody has open: %+v", is)
	}
}
