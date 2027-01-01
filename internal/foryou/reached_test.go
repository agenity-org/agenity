package foryou

import (
	"testing"
	"time"
)

// An answer that no agent had got when Agenity ended waits again after the start, once, and says why. One that has come does not.
func TestAnAnswerThatDidNotGetThere(t *testing.T) {
	dir, in, now := t.TempDir(), aBook(t), time.Now()
	l := In(dir, in)
	for _, i := range []Item{
		{ID: "lost", Team: "shop", Kind: Question, By: "ann", Text: "Which name?", At: now},
		{ID: "came", Kind: Question, By: "ann", Text: "Which colour?", At: now},
		{ID: "own", Kind: Approval, Text: "A new plan?", At: now},
		{ID: "does", Kind: Approval, By: "ann", Text: "Show it to everybody?", Does: "raise", At: now},
	} {
		i.Asked = now
		l.Ask(i)
		is, _ := l.One(i.ID)
		if _, took := l.Says(i.ID, Reply{Text: "Sugar", Sign: is.Sign()}, now); took != Counts {
			t.Fatalf("%s: %v", i.ID, took)
		}
	}
	l.Belongs("m1", "came")
	l = In(dir, in)
	for id, waits := range map[string]bool{"lost": true, "came": false, "own": false, "does": false} {
		if is, there := l.One(id); !there || is.Open() != waits || waits != (is.Trouble == NotReached) || waits != (is.Said == "") {
			t.Errorf("%s: %+v", id, is)
		}
	}
}
