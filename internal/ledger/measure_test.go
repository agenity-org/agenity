package ledger

import (
	"context"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/persistence/sqlite"
)

// aCommitOf is a commit that nobody has made.
func aCommitOf(c rune) string { return strings.Repeat(string(c), 40) }

func covered() Measure {
	return Measure{Commit: aCommitOf('a'), Onto: aCommitOf('b'), Name: Coverage, State: Got, Value: 80, Unit: "lines", Of: 100, Parts: map[string]float64{NewCovered: 3, NewLines: 4}, Tool: "go", ToolVersion: "1.27.1", Rules: "1"}
}

func TestWhatTheLogTakesOfAMeasurement(t *testing.T) {
	for why, spoil := range map[string]func(*Event, *Measure){
		"":                                   func(*Event, *Measure) {},
		"of no ticket":                       func(e *Event, _ *Measure) { e.Ticket = 3 },
		"says what was measured":             func(e *Event, _ *Measure) { e.Data.Measure = nil },
		"nobody measures \"quality.beauty\"": func(_ *Event, m *Measure) { m.Name = "quality.beauty" },
		"names its commit in full":           func(_ *Event, m *Measure) { m.Commit = "aaaaaaa" },
		"and not \"\" with the reason \"\"":  func(_ *Event, m *Measure) { m.State = "" },
		"with the reason \"nobody felt like\"": func(_ *Event, m *Measure) {
			*m = Measure{Commit: m.Commit, Name: m.Name, State: NotGot, Why: "nobody felt like"}
		},
		"failed, and not \"failed\"": func(_ *Event, m *Measure) {
			*m = Measure{Commit: m.Commit, Name: m.Name, State: NotRead, Why: WhyNothing}
		},
		"not measured has no value":         func(_ *Event, m *Measure) { m.State, m.Why = NotGot, WhyNoCoverage },
		"counted in lines":                  func(_ *Event, m *Measure) { m.Unit = "%" },
		"says which program did it":         func(_ *Event, m *Measure) { m.Tool = "" },
		"are one word each":                 func(_ *Event, m *Measure) { m.Rules = "found in src/key.ts" },
		"0.8 of 1 is no count":              func(_ *Event, m *Measure) { m.Value, m.Of = 0.8, 1 },
		"101 of 100 is no count":            func(_ *Event, m *Measure) { m.Value = 101 },
		"has no part \"src/key.ts\"":        func(_ *Event, m *Measure) { m.Parts["src/key.ts"] = 1 },
		"has no part \"new_covered\" of -1": func(_ *Event, m *Measure) { m.Parts[NewCovered] = -1 },
	} {
		m := covered()
		e := m.Event("shop")
		e.At, e.From, e.Data.Measure = noon, Own, &m
		spoil(&e, &m)
		if err := Check(e); (err == nil) != (why == "") || err != nil && !strings.Contains(err.Error(), why) {
			t.Errorf("%q: %v", why, err)
		}
	}
	for why, state := range Whys {
		e := Measure{Commit: aCommitOf('a'), Name: Tests, State: state, Why: why}.Event("shop")
		e.At, e.From = noon, Own
		if err := Check(e); err != nil {
			t.Errorf("%s: %v", why, err)
		}
	}
}

func TestAMeasurementStandsInTheLogOnce(t *testing.T) {
	ctx := context.Background()
	store, err := sqlite.NewStore(ctx, filepath.Join(t.TempDir(), "a.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	log, m := Open(store.Ledger()), covered()
	other := covered()
	other.Value++
	for i, one := range []Measure{m, m, other, m} {
		e := one.Event("shop")
		e.At, e.From = noon.Add(time.Duration(i)*time.Hour), Own
		if err := log.Append(ctx, e); err != nil {
			t.Fatal(err)
		}
	}
	all, err := log.Read(ctx, "shop", time.Time{})
	if err != nil || len(all) != 2 || !reflect.DeepEqual(all[0].Data.Measure, &m) || !reflect.DeepEqual(all[1].Data.Measure, &other) {
		t.Errorf("%v: %+v", err, all)
	}
	if share, known := m.Share(); !known || share != 0.8 {
		t.Errorf("the share is %v, known %v", share, known)
	}
}

// What was measured moves no line, no ticket and no moment of a project.
func TestAMeasurementMovesNothing(t *testing.T) {
	events := []Event{event("1", 1, TicketCreated, noon, Data{Points: 3}), event("2", 1, WorkStarted, noon.Add(time.Hour), Data{})}
	before := Show(events, noon.Add(48*time.Hour))
	e := covered().Event("shop")
	e.At, e.Learned, e.From = noon.Add(2*time.Hour), noon.Add(2*time.Hour), Own
	after := Show(append(events, e), noon.Add(48*time.Hour))
	if after.Events != before.Events+1 {
		t.Errorf("%d events, and %d before", after.Events, before.Events)
	}
	if after.Events, after.Of = before.Events, before.Of; !reflect.DeepEqual(before, after) {
		t.Errorf("a measurement has changed the project:\n%+v\n%+v", before, after)
	}
}
