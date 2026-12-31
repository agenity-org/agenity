package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/foryou"
)

func aNewPlan(text string) foryou.Item {
	return foryou.Item{Kind: foryou.Approval, Team: "shop", Key: "plan/shop", Title: "A new plan", Text: text, Choices: []string{"Draw it", "Leave it"}, Does: "plan", Exactly: json.RawMessage(`{"plan":3}`)}
}

func TestAYesCountsOnceAndForWhatWasShown(t *testing.T) {
	r, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	var done []foryou.Item
	r.WhenSaid("plan", func(_ context.Context, i foryou.Item) error { done = append(done, i); return nil })

	first, was := r.Puts(aNewPlan("The end moves to Friday."))
	if was != foryou.New || !first.Open() || first.From != Itself {
		t.Fatalf("it does not wait: %v %+v", was, first)
	}
	if _, was := r.Puts(aNewPlan("The end moves to Friday.")); was != foryou.Same {
		t.Errorf("the same is there twice: %v", was)
	}
	now, was := r.Puts(aNewPlan("The end moves to Monday."))
	if was != foryou.Changed || now.ID != first.ID {
		t.Errorf("what has changed takes another place: %v %+v", was, now)
	}
	yes := foryou.Reply{Chose: []string{"Draw it"}, Text: "Draw it", Sign: first.Sign()}
	if is, took := r.ForYou().Says(first.ID, yes, time.Now()); took != foryou.Another || !is.Open() {
		t.Errorf("a yes to what was there before counts: %v %+v", took, is)
	}
	yes.Sign = now.Sign()
	is, took := r.ForYou().Says(now.ID, yes, time.Now())
	if took != foryou.Counts || !is.Agreed() {
		t.Fatalf("the yes does not count: %v %+v", took, is)
	}
	if _, took := r.ForYou().Says(now.ID, yes, time.Now()); took != foryou.Over {
		t.Errorf("a second yes counts: %v", took)
	}
	if err := r.FollowsFrom(t.Context(), is); err != nil || len(done) != 1 || string(done[0].Exactly) != `{"plan":3}` || done[0].Text != "The end moves to Monday." {
		t.Errorf("what follows from it: %v %+v", err, done)
	}
	if len(r.ForYou().Undone("plan")) != 0 {
		t.Error("it is done, and would be done again")
	}
	if _, was := r.Puts(aNewPlan("The end moves to Monday.")); was != foryou.Known {
		t.Errorf("what is answered is asked again: %v", was)
	}
}

func TestANoIsNoYesAndAnErrorLetsItWait(t *testing.T) {
	r, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	agreed := true
	r.WhenSaid("plan", func(_ context.Context, i foryou.Item) error {
		if agreed = i.Agreed(); agreed {
			return errors.New("the plan cannot be written now")
		}
		return nil
	})
	say := func(word string) (foryou.Item, error) {
		i, _ := r.Puts(aNewPlan(word))
		i, took := r.ForYou().Says(i.ID, foryou.Reply{Chose: []string{word}, Text: word, Sign: i.Sign()}, time.Now())
		if took != foryou.Counts {
			t.Fatalf("%s: %v", word, took)
		}
		err := r.FollowsFrom(t.Context(), i)
		i, _ = r.ForYou().One(i.ID)
		return i, err
	}
	if i, err := say("Leave it"); err != nil || agreed || i.Open() {
		t.Errorf("no: %v %v %+v", err, agreed, i)
	}
	if i, err := say("Draw it"); err == nil || !i.Open() || i.Trouble != "the plan cannot be written now" || i.Agreed() {
		t.Errorf("a yes that could not be done: %v %+v", err, i)
	}
}

func TestWhatWasAnsweredBeforeTheEndIsDoneAfterIt(t *testing.T) {
	r, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	i, _ := r.Puts(aNewPlan("a"))
	r.ForYou().Says(i.ID, foryou.Reply{Chose: []string{"Draw it"}, Text: "Draw it", Sign: i.Sign()}, time.Now())
	did := make(chan string, 2)
	r.WhenSaid("plan", func(_ context.Context, i foryou.Item) error { did <- i.ID; return nil })
	select {
	case id := <-did:
		if id != i.ID {
			t.Errorf("another one: %s", id)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("nobody does it")
	}
}

func TestNewsComeOnce(t *testing.T) {
	r, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	epic := foryou.Item{Kind: foryou.News, Team: "shop", Key: "epic.done/shop/7", Title: "The epic Settings is done"}
	if _, was := r.Puts(epic); was != foryou.New {
		t.Errorf("they do not come: %v", was)
	}
	epic.Title = "The epic Settings is done, 34 tickets"
	if _, was := r.Puts(epic); was != foryou.Known {
		t.Errorf("they come again: %v", was)
	}
	r.Puts(aNewPlan("a"))
	r.TakesBack("plan/shop", "The plan holds again.")
	if left := r.ForYou().Waiting(foryou.Approval); len(left) != 0 {
		t.Errorf("nobody needs it, and it waits: %+v", left)
	}
}
