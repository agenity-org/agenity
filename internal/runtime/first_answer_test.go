package runtime

import (
	"testing"
	"time"
)

// How long the steps of an agent take is measured: the middle one of the last ones, and nothing before
// there are three.
func TestHowLongTheStepsTake(t *testing.T) {
	d := &desired{}
	d.spec.Name = "ann"
	r := &Runtime{desired: map[string]*desired{"1": d}}
	step := func(long time.Duration) {
		d.work.Turn = time.Now().Add(-long)
		tookLocked(d)
		d.work.Turn = time.Time{}
	}
	step(2 * time.Minute)
	step(time.Second) // an answer, and no work
	tookLocked(d)     // nothing ran
	step(9 * time.Minute)
	if got := r.PaceOf("ann"); got.Takes != 0 || got.Of != 2 || !got.Since.IsZero() {
		t.Errorf("after two steps: %+v", got)
	}
	step(4 * time.Minute)
	d.work.Turn = time.Now()
	if got := r.PaceOf("ann"); got.Takes.Round(time.Second) != 4*time.Minute || got.Of != 3 || got.Since.IsZero() {
		t.Errorf("after three steps, and one runs: %+v", got)
	}
	for range 2 * keepsSteps {
		step(time.Minute)
	}
	if got := r.PaceOf("ann"); got.Takes.Round(time.Second) != time.Minute || got.Of != keepsSteps {
		t.Errorf("only the last ones count: %+v", got)
	}
	if got := r.PaceOf("bob"); got != (Pace{}) {
		t.Errorf("somebody who is not there: %+v", got)
	}
}
