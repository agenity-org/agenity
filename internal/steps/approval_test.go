package steps

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/foryou"
)

// approval is what lies in the Inbox before a run, and warns are the facts among it that can go wrong.
func (b *table) approval(r Run, step Step, around Around) (is foryou.Item, facts, warns string) {
	b.t.Helper()
	is = b.s.Approval(r, step, around)
	for _, f := range is.Facts {
		if facts += f.Name + ": " + f.Text + "\n"; f.Warns {
			warns += f.Name + ": " + f.Text + "\n"
		}
	}
	return is, facts, warns
}

func (b *table) has(text string, words ...string) {
	b.t.Helper()
	for _, w := range words {
		if !strings.Contains(text, w) {
			b.t.Errorf("%q is not in\n%s", w, text)
		}
	}
}

// Before a yes stands what runs, with which values and which key, and what is not as the last time. Agenity itself asks: so
// nothing of it is from the agent but the reason, and that stands apart.
func TestWhatLiesInTheInboxBeforeARun(t *testing.T) {
	b := newTable(t)
	step := publish()
	step.Values[0].About = "the version"
	b.accept(step)
	r := b.ask(wish("1.4.2", "test"))
	is, facts, warns := b.approval(r, step, Around{Key: func(id string) string { return "Releases" }})
	if is.Kind != foryou.Approval || is.By != "" || is.From != "Otto" || is.Person != "ada" || is.Repo != shop || is.Ticket != 7 || RunIn(is) != r.ID {
		t.Errorf("%+v", is)
	}
	if is.Title != "Run the step publish with 1.4.2, test?" || is.Text != "Publishes a version." || is.Why != "Otto says: “It is finished.”" || !slices.Equal(is.Choices, []string{"Yes, run it once", "No"}) {
		t.Errorf("%q %q %q %q", is.Title, is.Text, is.Why, is.Choices)
	}
	b.has(facts, "the version: 1.4.2\n", "TARGET: test\n", "It changes: registry\n", "Commit 11111111 of the main branch", "It has never run before.", "Releases (TOKEN)", "registry.example", "At most 5 minutes.", "Nobody has written down a way back.")
	if warns != "" || strings.Contains(facts, "It is finished") {
		t.Errorf("the first one: %s\n%s", warns, facts)
	}
	b.yes(r, nil)
	defer b.work()()
	b.until(r.ID, Done)

	b.mu.Lock()
	b.head.Commit = green2
	b.mu.Unlock()
	later := Around{Commits: func(_, from, to string) ([]string, int) {
		if from == green && to == green2 {
			return []string{"repairs the till"}, 3
		}
		return nil, 0
	}}
	_, facts, warns = b.approval(b.ask(wish("1.5.0", "test")), step, later)
	b.has(facts, "the version: 1.5.0, before 1.4.2", "3 new commits: repairs the till and more", "A key of whoever has accepted this step (TOKEN)")
	if warns != "" {
		t.Errorf("one that goes on warns: %s", warns)
	}
	_, _, warns = b.approval(b.ask(wish("1.3.9", "test")), step, later)
	b.has(warns, "It goes back: the version 1.3.9 is older than 1.4.2, which is there now.")
}

// The answer counts for that run and for that step as it was read, and once: it can come again when Agenity ended in between.
func TestTheAnswerInTheInboxCountsOnce(t *testing.T) {
	b := newTable(t)
	step := b.accept(publish())
	said := func(r Run, chose, text string) error {
		is, _, _ := b.approval(r, step, Around{})
		is.How, is.Chose, is.Said, is.At = foryou.Answered, []string{chose}, text, time.Now()
		return b.s.Said(t.Context(), is)
	}
	yes, no := b.ask(wish("1.4.2", "test")), b.ask(wish("1.4.3", "test"))
	for range 2 {
		if err := said(yes, "Yes, run it once", "Yes, run it once"); err != nil {
			t.Error(err)
		}
		if err := said(no, "No", "No it is Friday"); err != nil {
			t.Error(err)
		}
	}
	defer b.work()()
	b.until(yes.ID, Done)
	if is, _ := b.s.RunOf(no.ID); is.State != Refused || !strings.Contains(is.Words, "it is Friday") {
		t.Errorf("%+v", is)
	}
	if len(b.jobs) != 1 {
		t.Errorf("%d ran", len(b.jobs))
	}

	other := b.ask(wish("1.4.4", "test"))
	forged := other
	forged.Sum = "another"
	if err := said(forged, "Yes, run it once", ""); err == nil {
		t.Error("a yes to another step counts")
	}
	b.mu.Lock()
	b.out = "ada"
	b.mu.Unlock()
	if err := said(other, "Yes, run it once", ""); err == nil {
		t.Error("a yes counts of somebody who answers for it no longer")
	}
	if err := b.s.Said(t.Context(), foryou.Item{Does: Follows, How: foryou.Answered}); err == nil {
		t.Error("nobody knows which one, and nothing is wrong with that")
	}
}
