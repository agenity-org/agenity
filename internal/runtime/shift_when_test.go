package runtime

import (
	"testing"
	"time"
)

func TestWhenAgentsHandOver(t *testing.T) {
	now := time.Date(2026, 12, 28, 14, 0, 0, 0, time.UTC)
	const five, week = 5 * time.Hour, 7 * 24 * time.Hour
	// full is a quota that is fresh again after left. Its readings are {minutes ago, per cent},
	// the oldest first, with one agent at work.
	full := func(left time.Duration, seen ...[2]float64) quota {
		q := quota{Reset: now.Add(left)}
		for _, one := range seen {
			q.Seen = append(q.Seen, reading{now.Add(-time.Duration(one[0] * float64(time.Minute))), one[1], 1})
		}
		return q
	}
	rules := usualShiftRules
	six := rules.planned(nil) // 4 minutes, one and a half times
	if six != 6*time.Minute {
		t.Fatalf("the first hand-over is planned with %s", six)
	}
	for _, c := range []struct {
		name   string
		quotas []quota
		agents int
		takes  time.Duration
		want   bool
	}{
		{"nobody has said anything", []quota{{}, {}}, 3, six, false},
		{"80 per cent is too early, however fast it goes", []quota{full(3*time.Hour, [2]float64{5, 40}, [2]float64{0, 80})}, 9, six, false},
		{"89.9 is too early as well", []quota{full(3*time.Hour, [2]float64{5, 60}, [2]float64{0, 89.9})}, 9, six, false},
		{"slow, at 90", []quota{full(3*time.Hour, [2]float64{10, 89}, [2]float64{0, 90})}, 1, six, false},
		{"slow, at 95: 3 per cent last a quarter of an hour", []quota{full(3*time.Hour, [2]float64{10, 94}, [2]float64{0, 95})}, 1, six, false},
		{"slow, at 97: now", []quota{full(3*time.Hour, [2]float64{10, 96}, [2]float64{0, 97})}, 1, six, true},
		{"fast, at 90: now", []quota{full(3*time.Hour, [2]float64{10, 74}, [2]float64{0, 90})}, 4, six, true},
		{"fast only in the last minutes", []quota{full(3*time.Hour, [2]float64{10, 87}, [2]float64{2, 88}, [2]float64{0, 92})}, 1, six, true},
		{"the same speed, and four times as many agents since", []quota{full(3*time.Hour, [2]float64{10, 89}, [2]float64{0, 93})}, 4, six, true},
		{"the same with one agent", []quota{full(3*time.Hour, [2]float64{10, 89}, [2]float64{0, 93})}, 1, six, false},
		{"not measured yet, one agent", []quota{full(3*time.Hour, [2]float64{0, 92})}, 1, six, false},
		{"not measured yet, six agents", []quota{full(3*time.Hour, [2]float64{0, 92})}, 6, six, true},
		{"a jump from 88 to 97", []quota{full(3*time.Hour, [2]float64{1, 88}, [2]float64{0, 97})}, 1, six, true},
		{"the same jump within a second", []quota{full(3*time.Hour, [2]float64{0.01, 88}, [2]float64{0, 97})}, 1, six, true},
		{"earlier hand-overs took long: sooner", []quota{full(3*time.Hour, [2]float64{10, 94}, [2]float64{0, 95})}, 1, 20 * time.Minute, true},
		{"fresh again before it is used up", []quota{full(13*time.Minute, [2]float64{10, 94}, [2]float64{0, 96})}, 1, 12 * time.Minute, false},
		{"fresh again before the hand-over is done", []quota{full(5*time.Minute, [2]float64{10, 74}, [2]float64{0, 97})}, 4, six, false},
		{"used up, and fresh again in three hours", []quota{full(3*time.Hour, [2]float64{0, 100})}, 1, six, true},
		{"used up, and fresh again in two minutes", []quota{full(2*time.Minute, [2]float64{0, 100})}, 1, six, false},
		{"the week is full, the five hours are not", []quota{full(five, [2]float64{10, 20}, [2]float64{0, 22}), full(week, [2]float64{10, 97}, [2]float64{0, 97.5})}, 2, six, true},
		{"the week is full and began anew since", []quota{full(five, [2]float64{0, 22}), full(-time.Minute, [2]float64{0, 99})}, 2, six, false},
		{"nobody works", []quota{full(3*time.Hour, [2]float64{0, 99})}, 0, six, false},
	} {
		if got := rules.HandOver(now, c.quotas, c.agents, c.takes); got != c.want {
			t.Errorf("%s: %v, want %v (%.2f per cent in a minute)", c.name, got, c.want, rules.speed(now, c.quotas[0].Seen, c.agents))
		}
	}
}

func TestAQuotaThatBeganAnewHasNoSpeedYet(t *testing.T) {
	now := time.Date(2026, 12, 28, 14, 0, 0, 0, time.UTC)
	var q quota
	add := func(minute int, used float64, reset time.Time) {
		q.add(now.Add(time.Duration(minute)*time.Minute), used, reset, 1, usualShiftRules.Look)
	}
	for minute := range 30 {
		add(minute, 60+float64(minute), now.Add(time.Hour))
	}
	if n := len(q.Seen); n != 12 {
		t.Errorf("%d readings are kept of the last 10 minutes and the one before them", n)
	}
	add(29, 12, now.Add(time.Hour)) // an older one of another agent
	if used, _ := q.used(now.Add(29 * time.Minute)); used != 89 {
		t.Errorf("an old reading took the place of a newer one: %g", used)
	}
	if used, known := q.used(now.Add(time.Hour)); used != 0 || !known {
		t.Errorf("after its reset it is still at %g", used)
	}
	add(61, 3, now.Add(6*time.Hour))
	if len(q.Seen) != 1 {
		t.Errorf("the speed of the last one counts on: %v", q.Seen)
	}
}

func TestTheRulesOfAnInstallation(t *testing.T) {
	want := usualShiftRules
	want.From, want.Takes, want.Each = 93, 8*time.Minute, 0.2
	if got := shiftRules("from=93 takes=8m each=0.2"); got != want {
		t.Errorf("%+v, want %+v", got, want)
	}
	for _, set := range []string{"", "from=80", "from=89.9", "takes=soon", "care=0", "full=50", "color=red"} { // never below 90
		if got := shiftRules(set); got != usualShiftRules {
			t.Errorf("%q: %+v", set, got)
		}
	}
	if got := rulesPlanned(t); got != 15*time.Minute {
		t.Errorf("the longest of the last ones took 10 minutes, and %s are planned", got)
	}
}

func rulesPlanned(t *testing.T) time.Duration {
	t.Helper()
	return usualShiftRules.planned([]time.Duration{2 * time.Minute, 10 * time.Minute, time.Minute})
}
