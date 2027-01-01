package delivery

import (
	"errors"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/limits"
)

// set is what a person has set in the repository of a bench. All else is as shipped.
func (b *bench) set(values map[limits.ID]int) {
	b.rounds.mu.Lock()
	defer b.rounds.mu.Unlock()
	b.rounds.Limits = func(repo string, id limits.ID) int {
		if value, is := values[id]; is && (repo == b.repo || repo == "") {
			return value
		}
		return limits.Reads(nil).Of(repo, id)
	}
}

// How many rounds may be red is asked when one is, so a change holds for the next one, also for a ticket that goes round already.
func TestAPersonSaysHowManyRoundsMayBeRed(t *testing.T) {
	b := circles(t)
	b.set(map[limits.ID]int{limits.RedChecks: 2, limits.MoreChecks: 1})
	b.over("feat/x", Red, 7)
	if two := b.over("feat/x", Red, 7); two.Stop != stopsHere {
		t.Fatalf("it goes on after the second one: %+v", two)
	}
	has(t, b.last("lead"), "2 rounds in a row were red for ticket #7", "1. check", "2. check", "The last two give it 1 more round")
	if err := b.rounds.GoesOn(t.Context(), b.repo, "7", "lead", false, "the library is another one now", ""); err != nil {
		t.Fatal(err)
	}
	has(t, b.last("ben"), "It has 1 more round,")
	b.set(map[limits.ID]int{limits.RedChecks: 9})
	if three := b.over("feat/x", Red, 7); three.Stop != stopsHere {
		t.Errorf("what somebody has given it holds on, and it goes on: %+v", three)
	}

	b.set(nil)
	b.over("feat/y", Red, 8)
	b.over("feat/y", Red, 8)
	b.set(map[limits.ID]int{limits.RedChecks: 4})
	if three := b.over("feat/y", Red, 8); three.Stop != "" {
		t.Errorf("four may be red now, and it stands still after three: %+v", three)
	}
	b.set(map[limits.ID]int{limits.RedChecks: 2})
	if four := b.over("feat/y", Red, 8); four.Stop != stopsHere {
		t.Errorf("two may be red now, and it goes on after four: %+v", four)
	}
}

// How long a check may take was set at another place before. That is given away once.
func TestHowLongACheckMayTake(t *testing.T) {
	b := circles(t)
	r := b.rounds
	r.Limit = 0
	if r.lasts() != 10*time.Minute {
		t.Errorf("as shipped it is %v", r.lasts())
	}
	r.kept.Settings.Minutes = 45
	got := 0
	if err := r.OldTime(func(int) error { return errors.New("no disk") }); err == nil || r.kept.Settings.Minutes != 45 {
		t.Errorf("nobody has it, and it is gone: %v", err)
	}
	for range 2 {
		if err := r.OldTime(func(minutes int) error { got += minutes; return nil }); err != nil {
			t.Error(err)
		}
	}
	if got != 45 {
		t.Errorf("%d minutes were given away", got)
	}
	b.set(map[limits.ID]int{limits.CheckTime: 45})
	if r.lasts() != 45*time.Minute {
		t.Errorf("set it is %v", r.lasts())
	}
}
