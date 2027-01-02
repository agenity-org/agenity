package toolcalls

import (
	"context"
	"testing"

	"github.com/agenity-org/agenity/internal/foryou"
	"github.com/agenity-org/agenity/internal/runtime"
)

// works lets ada read a message, and end the turn for the one before it. "" is one that no person has written.
func (l *lake) works(talk string) {
	ada := runtime.Caller{ID: l.Rt.By("ada").ID, Name: "ada"}
	if l.Rt.EndsTurn(ada, ""); talk == "" {
		l.Rt.Heard(ada, "bert")
		return
	}
	l.Rt.HeardPerson(ada)
	l.Rt.AnswersTo(ada, talk, "")
}

// wait is in which Talks somebody waits for the message that she has heard last.
func (l *lake) wait(n int, parts ...string) (talks []string) {
	l.Helper()
	l.hears(n, parts...)
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, w := range l.waits[n-1] {
		talks = append(talks, w.Talk)
	}
	return talks
}

// For whom an agent calls a tool stands with the question. It comes back with what came of the call, however that ends.
func TestWhoAskedIsNamedWithWhatCameOfIt(t *testing.T) {
	for name, c := range map[string]struct {
		ends func(l *lake, i foryou.Item)
		says string
	}{
		"yes": {func(l *lake, i foryou.Item) { l.well(l.says(i, Once, "")) }, "It was done."},
		"no":  {func(l *lake, i foryou.Item) { l.well(l.says(i, No, ": too dear")) }, "the person says no"},
		"it cannot hear it at once": {func(l *lake, i foryou.Item) {
			l.isDeaf(true)
			l.well(l.says(i, Once, ""))
			l.until("its call is over", func() bool { now, _ := l.Rt.ForYou().One(i.ID); return now.Came != "" && l.Runs("ada") })
			l.isDeaf(false)
			l.Tidies()
		}, "It was done."},
		"Agenity ends after the yes": {func(l *lake, i foryou.Item) {
			l.Rt.WhenSaid(Follows, func(context.Context, foryou.Item) error { return runtime.ErrGoesOn })
			l.well(l.says(i, Once, ""))
			l.works("") // she does something else meanwhile
			l.Calls = &Calls{Rt: l.Rt, Shelf: l.Shelf, Tell: l.Tell}
			now, _ := l.Rt.ForYou().One(i.ID)
			if err := l.Said(t.Context(), now); err != runtime.ErrGoesOn {
				t.Error(err)
			}
		}, "It was done."},
		"Agenity ended in the middle of the call": {func(l *lake, i foryou.Item) {
			l.Rt.WhenSaid(Follows, func(context.Context, foryou.Item) error { return runtime.ErrGoesOn })
			l.well(l.says(i, Once, ""))
			l.well(l.Rt.ForYou().Begins(i.ID, i.At))
			now, _ := l.Rt.ForYou().One(i.ID)
			if err := l.Said(t.Context(), now); err != runtime.ErrGoesOn {
				t.Error(err)
			}
		}, "nobody knows whether it was done"},
		"its connector is not used any more": {func(l *lake, _ foryou.Item) {
			l.well(l.Rt.Rules().UseIn(t.Context(), "", "shop", "lake", false))
			l.Tidies()
		}, "is not used in this project any more"},
	} {
		t.Run(name, func(t *testing.T) {
			l := atTheLake(t)
			l.works("talk-1")
			i := l.asks(`{"boat":"Anna"}`)
			if c.ends(l, i); name != "its connector is not used any more" {
				l.over(i.ID)
			}
			l.until("she hears it", func() bool { l.mu.Lock(); defer l.mu.Unlock(); return len(l.heard) > 0 })
			if talks := l.wait(1, "ada: ", c.says); len(talks) != 1 || talks[0] != "talk-1" {
				t.Errorf("%q wait for it", talks)
			}
			l.until("nothing is on its way", func() bool { return !l.Runs("ada") })
		})
	}
}

// Nobody waits for what an agent does for another one. And the same call is one question, whoever asks for it.
func TestNobodyWaitsForACallOfItsOwn(t *testing.T) {
	l := atTheLake(t)
	i := l.asks(`{"boat":"Anna"}`)
	l.works("talk-1")
	if a, err := l.use("ada", "rent_boat", `{"boat":"Anna"}`); err != nil || !a.Asked || len(l.open()) != 1 {
		t.Errorf("the same call is asked twice: %v", err)
	}
	l.works("")
	second := l.asks(`{"boat":"Berta"}`)
	l.well(l.says(i, No, ""))
	l.over(i.ID)
	if talks := l.wait(1, "says no"); len(talks) > 0 {
		t.Errorf("%q wait for it", talks)
	}
	l.works("talk-2")
	if _, err := l.use("ada", "rent_boat", `{"boat":"Anna"}`); err == nil {
		t.Error("the same call is asked about again after a no")
	}
	l.well(l.says(second, Once, ""))
	l.over(second.ID)
	if talks := l.wait(2, "It was done."); len(talks) > 0 {
		t.Errorf("%q wait for it", talks)
	}
	if l.Runs("bert") {
		t.Error("a call of bert is on its way")
	}
}
