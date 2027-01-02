package cmd

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/board"
	"github.com/agenity-org/agenity/internal/foryou"
	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/runtime"
)

// The question about a new plan says the dates of the person, comes once for a project, and its answer leads back to the
// plan that was shown.
func TestTheQuestionAboutANewPlan(t *testing.T) {
	rt, err := runtime.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(rt.Close)
	const repo = "https://git.example.org/ann/reader"
	there := time.FixedZone("", 4*3600)
	asked := time.Date(2026, 12, 20, 9, 0, 0, 123e6, there)
	q := board.NewPlan{Project: repo, Number: 2, Asked: asked, Left: 628, First: asked.AddDate(0, 0, -10), Came: ledger.Moved{Came: 227, Done: 656},
		Was: time.Date(2027, 1, 10, 21, 0, 0, 0, time.UTC), Ends: time.Date(2027, 1, 16, 22, 0, 0, 0, time.UTC)} // there it is the day after, both times
	desk := planDesk{rt}
	open := func() []foryou.Item { return rt.ForYou().All(foryou.Item.Open) }
	for range 2 {
		if err := desk.AskPlan(q); err != nil {
			t.Fatal(err)
		}
	}
	all := open()
	if len(all) != 1 {
		t.Fatalf("%d questions wait and not one", len(all))
	}
	one := all[0]
	const stays = " Nothing waits for you: the plan stays until you draw a new one."
	if want := "The work left now ends likely on Sun 17 Jan, 6 days after the plan. 227 points came in since the first plan, and 656 are done." + stays; one.Text != want || one.Title != "The end of reader has moved" || one.Kind != foryou.News || one.Acts() {
		t.Errorf("it says %q: %q", one.Title, one.Text)
	}
	if len(one.Facts) != 3 || !strings.Contains(one.Facts[0].Text, "628 points left, to Sun 17 Jan") {
		t.Errorf("what it does: %+v", one.Facts)
	}

	var said []bool
	no := errors.New("the disk is full")
	follows := planSaid(func(_ context.Context, project string, number int, when time.Time, yes bool) error {
		if project != repo || number != 2 || !when.Equal(asked) {
			t.Errorf("the answer is about %s, plan %d, asked %v", project, number, when)
		}
		said = append(said, yes)
		return no
	})
	is, took := rt.ForYou().Says(one.ID, foryou.Reply{Chose: []string{drawThePlan}, Text: drawThePlan, Sign: one.Sign()}, asked)
	if took != foryou.Counts {
		t.Fatalf("the yes does not count: %v", took)
	}
	if err := follows(t.Context(), is); !errors.Is(err, no) {
		t.Errorf("what went wrong is not said: %v", err)
	}
	q.Number, q.Asked, q.Ends, q.Came = 2, asked, q.Was.AddDate(0, 0, -1), ledger.Moved{Done: 1}
	if err := desk.AskPlan(q); err != nil {
		t.Fatal(err)
	}
	all = open()
	if want := "The work left now ends likely on Sun 10 Jan, 1 day before the plan. Nothing came in since the first plan, and 1 point is done." + stays; len(all) != 1 || all[0].Text != want {
		t.Fatalf("the next one: %+v", all)
	}
	q.Ends = q.Was.AddDate(0, 0, 3)
	if err := desk.AskPlan(q); err != nil {
		t.Fatal(err)
	}
	if now := open(); len(now) != 1 || now[0].ID != all[0].ID || now[0].Text == all[0].Text || len(said) != 1 || !said[0] {
		t.Errorf("the newest does not stand in its place: %+v, said %v", now, said)
	}
	desk.TakeBackPlan(repo, "All of the work is done.")
	if all := open(); len(all) != 0 {
		t.Errorf("nobody needs it any more, and it still waits: %+v", all)
	}

	// What an Agenity before this one has asked becomes the same news, and its yes still counts.
	rt.Puts(foryou.Item{Kind: foryou.Approval, Team: "reader", Repo: repo, Key: planKey(repo), Does: "plan", Exactly: one.Exactly, Title: "A new plan for reader", Text: "It ends later.", Choices: []string{drawThePlan, "Keep the plan"}})
	keepsPlans(&board.Scribe{}, nil, rt)
	if all := open(); len(all) != 1 || all[0].Kind != foryou.News || all[0].Title != "The end of reader has moved" || string(all[0].Exactly) != string(one.Exactly) || all[0].Text != "It ends later."+stays {
		t.Errorf("what was asked before: %+v", all)
	}
}
