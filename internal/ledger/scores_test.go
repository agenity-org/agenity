package ledger

import (
	"encoding/json"
	"fmt"
	"maps"
	"math/rand/v2"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

// tale writes a made-up log.
type tale struct {
	t      *testing.T
	events []Event
}

func (l *tale) add(ticket int, kind Kind, days float64, d Data) {
	l.t.Helper()
	e := event(fmt.Sprintf("s%04d", len(l.events)), ticket, kind, noon.Add(time.Duration(days*24*float64(time.Hour))), d)
	if err := Check(e); err != nil {
		l.t.Fatal(err)
	}
	l.events = append(l.events, e)
}

func (l *tale) measure(days float64, m Measure) {
	l.t.Helper()
	m.Commit, m.Main = strings.Repeat("ab", 20), true
	if m.State == "" {
		m.State, m.Unit, m.Tool = Got, Measures[m.Name].Unit, "counter"
	}
	l.add(0, Measured, days, Data{Measure: &m})
}

// takes is a ticket of two points that somebody begins, hands in and proves, and 1,000 tokens for each of its hours, 800 of
// them out of the cache.
func (l *tale) takes(ticket int, from, to float64, how string) {
	l.t.Helper()
	l.add(ticket, WorkStarted, from, Data{})
	hours := int64((to-from)*24 + 0.5)
	l.add(ticket, TokensUsed, to, Data{Activity: Build, Calls: 1, In: hours * 900, Cached: hours * 800, Out: hours * 100})
	l.add(ticket, WorkSubmitted, to, Data{})
	l.add(ticket, WorkBuilt, to, Data{})
	l.add(ticket, ProofPassed, to, Data{How: how})
}

// bakery is a project of eight days whose scores are counted by hand in TestTheScoresCountedByHand.
func bakery(t *testing.T) *tale {
	l := &tale{t: t}
	for n := 1; n <= 13; n++ {
		l.add(n, TicketCreated, 0, Data{Cause: Plan})
		if n != 11 {
			l.add(n, TicketSized, 0, Data{Points: 2})
		}
		if n != 12 {
			l.add(n, TicketReady, 0, Data{})
		}
	}
	const h = 1.0 / 24
	// The first six days: two points a day.
	l.takes(1, 0, 1, Seen)
	l.takes(2, 2-10*h, 2, Closed)
	l.add(2, ProofFailed, 2+1*h, Data{Back: true}) // somebody looked, and it did not work
	l.add(2, ProofPassed, 2+5*h, Data{How: Seen})
	l.add(3, ReviewReturned, 3-1*h, Data{})
	l.takes(3, 3-10*h, 3, Closed)
	l.takes(4, 4-10*h, 4, Closed)
	l.takes(5, 5-10*h, 5, Person)
	l.takes(6, 6-10*h, 6, Closed)
	l.add(13, WorkStarted, 5, Data{})
	l.add(13, TokensUsed, 5, Data{Activity: Build, Calls: 1, In: 7_000, Cached: 5_600})
	l.add(13, TicketDropped, 5+1*h, Data{})
	// The last two: three points a day, and each ticket took 15 hours instead of 10.
	l.takes(7, 6.5-9*h, 6.5+6*h, Closed)
	l.takes(8, 7-9*h, 7+6*h, Closed)
	l.takes(9, 7.5-9*h, 7.5+6*h, Closed)
	l.add(10, WorkStarted, 7.9, Data{})

	l.measure(3, Measure{Name: Coverage, Value: 900, Of: 1000})
	l.measure(7, Measure{Name: Coverage, Value: 620, Of: 1000})
	l.measure(7, Measure{Name: Complex, Value: 23, Of: 1000})
	l.measure(7, Measure{Name: Doubled, Value: 60, Of: 1000})
	l.measure(7, Measure{Name: Lint, Value: 12, Of: 4000})
	l.measure(7, Measure{Name: KnownFaults, Value: 3, Of: 80, Parts: map[string]float64{High: 2, Medium: 1}, Rules: "2027-01-17"})
	l.measure(7, Measure{Name: Secrets, Parts: map[string]float64{InHistory: 0}})
	l.measure(7, Measure{Name: InsecureCode, Value: 2, Of: 90, Parts: map[string]float64{Low: 1}}) // one says nothing of how bad it is
	return l
}

func (l *tale) scores(days float64) Scores {
	at := noon.Add(time.Duration(days * 24 * float64(time.Hour)))
	return Show(l.events, at).Scores(at)
}

// says writes an axis as a line: its score or gap, and each part with its score and numbers or its reason.
func (a Axis) says() string {
	score := func(n *int, why string) string {
		if n == nil {
			return "- " + why
		}
		return fmt.Sprint(*n)
	}
	text := score(a.Score, a.Gap)
	if a.Held != "" {
		text += " held by " + a.Held
	}
	for _, p := range a.Parts {
		text += fmt.Sprintf(" | %s %s", p.Part[strings.Index(p.Part, ".")+1:], score(p.Score, p.Why))
		if p.Score != nil {
			text += fmt.Sprintf(" (%g/%g)", p.N, p.Of)
		}
	}
	return text
}

func says(t *testing.T, axes []Axis, axis, want string) {
	t.Helper()
	for _, a := range axes {
		if got := a.says(); a.Axis == axis && got != want {
			t.Errorf("%s:\n got %s\nwant %s", axis, got, want)
		}
	}
}

func TestTheScoresCountedByHand(t *testing.T) {
	s := bakery(t).scores(8)
	for axis, want := range map[string]string{
		// 10, 11 and 12 are open: 12 says nothing of its proof, 11 has no size. Nobody has said what a ticket needs, and the
		// dates are what Course.When says. (30*67 + 20*67 + 15*100 + 20*100) / 85 = 80.6
		"plan": "81 | proof 67 (2/3) | size 67 (2/3) | needs - unsaid | age 100 (3/3) | dates 100 (8/8)",
		// 62 % on the way from 20 to 80 is 70; 2.3 % of 10 to 1 is 86; 6 % of 15 to 3 is 75; 3 for each 1,000 lines of 20 to 0 is 85
		"code": "77 | coverage 70 (620/1000) | complex 86 (23/1000) | doubled 75 (60/1000) | lint 85 (12/4000)",
		// 2 * 20 + 5 off, nothing off, 1 + 5 off. 0.4*55 + 0.3*100 + 0.3*94 = 80.2
		"security": "80 | known 55 (3/80) | secrets 100 (0/0) | code 94 (2/90)",
		// 3 points a day against 2: more than 133 %. 15 hours against 10: 150 % on the way from 200 to 67 is 38
		"pace": "75 | points 100 (3/2) | time 38 (54000/36000)",
		// 45,000 for 6 points against 74,000 for 12; 7,000 of 126,000 are lost, 5.6 % of 50 to 0; 80 % were read again
		"tokens": "71 | point 59 (7500/6167) | lost 89 (7000/126000) | again 75 (100800/126000)",
		// 2 and 3 of nine came back; 2 did after it was proven; of four looks one found a fault
		"proof": "61 | first 69 (7/9) | back 56 (1/9) | walks 56 (3/4)",
	} {
		says(t, s.Now, axis, want)
	}
	behind := map[string]string{}
	for _, a := range s.Now {
		for _, p := range a.Parts {
			behind[p.Part] = fmt.Sprint(p.Tickets, p.Many, p.Doing)
		}
	}
	for part, want := range map[string]string{
		"plan.proof": "[12] 1 []", "plan.size": "[11] 1 []", "plan.needs": "[] 0 []", "plan.age": "[] 0 []",
		"pace.points": "[9 8 7] 3 [10]", "pace.time": "[7 8 9] 3 []", "tokens.point": "[7 8 9] 3 []", "tokens.lost": "[13] 1 []",
		"proof.first": "[2 3] 2 []", "proof.back": "[2] 1 []", "proof.walks": "[2] 1 []",
	} {
		if behind[part] != want {
			t.Errorf("behind %s are %s, and not %s", part, behind[part], want)
		}
	}
	if low := s.Now[0].Low + " " + s.Now[4].Low + " " + s.Now[5].Low; low != "plan.proof tokens.point proof.back" { // 30*33 of 30*33 and 20*33; 50*41; 35*44 and 40*31
		t.Errorf("%s take the most away", low)
	}
	if len(s.Days) != 8 || s.Days[0].Day != "2027-01-10" || s.Days[7].Day != "2027-01-17" {
		t.Errorf("there are %d days: %v", len(s.Days), s.Days)
	}
	says(t, s.Days[3].Axes, "code", "- quality.complex | coverage 100 (900/1000) | complex - not_yet | doubled - not_yet | lint - not_yet")
}

// What is not measured is a gap, and what is bad is said also beside a gap. Whoever writes 0 or 100 for what nobody has
// counted, or takes the mean over a critical finding, fails here.
func TestAGapIsNoNumber(t *testing.T) {
	last := func(change func(*tale)) []Axis {
		l := bakery(t)
		change(l)
		return l.scores(8).Now
	}
	for name, c := range map[string]struct {
		change     func(*tale)
		axis, want string
	}{
		"the check broke": {func(l *tale) { l.measure(7.5, Measure{Name: InsecureCode, State: NotRead, Why: WhyBroke}) },
			"security", "- security.code | known 55 (3/80) | secrets 100 (0/0) | code - broke"},
		"one is critical, and another is not measured": {func(l *tale) {
			l.measure(7.5, Measure{Name: InsecureCode, State: NotRead, Why: WhyTime})
			l.measure(7.5, Measure{Name: KnownFaults, Value: 1, Of: 80, Parts: map[string]float64{Critical: 1}})
		}, "security", "40 held by security.known | known 60 (1/80) | secrets 100 (0/0) | code - took_too_long"},
		"a secret": {func(l *tale) { l.measure(7.5, Measure{Name: Secrets, Value: 1}) },
			"security", "40 held by security.secrets | known 55 (3/80) | secrets 50 (1/0) | code 94 (2/90)"},
		"much worse than the 40": {func(l *tale) {
			l.measure(7.5, Measure{Name: KnownFaults, Value: 9, Of: 80, Parts: map[string]float64{Critical: 9}})
			l.measure(7.5, Measure{Name: Secrets, Value: 3})
		}, "security", "28 held by security.known | known 0 (9/80) | secrets 0 (3/0) | code 94 (2/90)"},
		"no library, so none is weak": {func(l *tale) { l.measure(7.5, Measure{Name: KnownFaults, State: NotGot, Why: WhyNothing}) },
			"security", "97 | known - nothing_here | secrets 100 (0/0) | code 94 (2/90)"},
		"no linter": {func(l *tale) { l.measure(7.5, Measure{Name: Lint, State: NotGot, Why: WhyNoLinter}) },
			"code", "75 | coverage 70 (620/1000) | complex 86 (23/1000) | doubled 75 (60/1000) | lint - no_linter"},
		"neither tests nor a linter": {func(l *tale) {
			l.measure(7.5, Measure{Name: Lint, State: NotGot, Why: WhyNoLinter})
			l.measure(7.5, Measure{Name: Coverage, State: NotGot, Why: WhyNoTests})
		}, "code", "- quality.coverage | coverage - no_tests | complex 86 (23/1000) | doubled 75 (60/1000) | lint - no_linter"},
		"no check had these files": {func(l *tale) {
			l.measure(7.4, Measure{Name: Coverage, State: NotGot, Why: WhyNotRun})
			l.measure(7.5, Measure{Name: Coverage, State: NotGot, Why: WhyNotRun})
		}, "code", "77 | coverage 70 (620/1000) | complex 86 (23/1000) | doubled 75 (60/1000) | lint 85 (12/4000)"},
		"no check had these files, and before there was no linter": {func(l *tale) {
			l.measure(7.4, Measure{Name: Lint, State: NotGot, Why: WhyNoLinter})
			l.measure(7.5, Measure{Name: Lint, State: NotGot, Why: WhyNotRun})
		}, "code", "75 | coverage 70 (620/1000) | complex 86 (23/1000) | doubled 75 (60/1000) | lint - no_linter"},
		"a change that is not in": {func(l *tale) {
			m := Measure{Commit: strings.Repeat("cd", 20), Name: Coverage, State: Got, Unit: "lines", Tool: "counter", Value: 1, Of: 1000}
			l.add(0, Measured, 7.5, Data{Measure: &m})
		}, "code", "77 | coverage 70 (620/1000) | complex 86 (23/1000) | doubled 75 (60/1000) | lint 85 (12/4000)"},
		"somebody says what a ticket needs": {func(l *tale) { l.add(10, TicketNeeds, 7, Data{}) },
			"plan", "73 | proof 67 (2/3) | size 67 (2/3) | needs 33 (1/3) | age 100 (3/3) | dates 100 (8/8)"},
		"and it was proven since": {func(l *tale) { l.add(1, TicketNeeds, 1, Data{}) },
			"plan", "69 | proof 67 (2/3) | size 67 (2/3) | needs 0 (0/3) | age 100 (3/3) | dates 100 (8/8)"},
		"what Agenity put there": {func(l *tale) {
			l.add(40, TicketCreated, 1, Data{})
			l.add(40, TicketOwn, 1, Data{})
			l.add(41, TicketCreated, 1, Data{})
			l.add(41, TicketOwn, 1, Data{})
			l.takes(41, 7, 7.5, Seen)
			l.add(41, ProofFailed, 7.6, Data{Back: true})
		}, "plan", "81 | proof 67 (2/3) | size 67 (2/3) | needs - unsaid | age 100 (3/3) | dates 100 (8/8)"},
	} {
		t.Run(name, func(t *testing.T) { says(t, last(c.change), c.axis, c.want) })
	}
}

// A project that has just begun has no scores, and each gap says what is missing.
// The number that stays is not of today, and the page says of which day it is.
func TestACheckThatHasNotRunSaysNothingNew(t *testing.T) {
	coverage := func(l *tale) Part {
		for _, a := range l.scores(8).Now {
			if i := slices.IndexFunc(a.Parts, func(p Part) bool { return p.Part == Coverage }); i >= 0 {
				return a.Parts[i]
			}
		}
		return Part{}
	}
	l := bakery(t)
	was := coverage(l)
	l.measure(7.5, Measure{Name: Coverage, State: NotGot, Why: WhyNotRun})
	if is := coverage(l); is.N != 620 || !is.At.Equal(was.At) || is.At.IsZero() || is.Tool != was.Tool {
		t.Errorf("it was counted on %s, and not on %s: %+v", was.At, is.At, is)
	}
	l.events = slices.DeleteFunc(l.events, func(e Event) bool { return e.Kind == Measured && e.Data.Measure.State == Got })
	if is := coverage(l); is.Why != WhyNotRun || is.Score != nil {
		t.Errorf("no check has ever counted it: %+v", is)
	}
}

func TestTheScoresOfAYoungProject(t *testing.T) {
	if s := Show(nil, noon).Scores(noon); s.Now != nil || s.Days != nil {
		t.Errorf("an empty log has scores: %+v", s)
	}
	l := &tale{t: t}
	l.add(1, TicketCreated, 0, Data{})
	for axis, want := range map[string]string{
		"plan":     "45 | proof 0 (0/1) | size 0 (0/1) | needs - unsaid | age 100 (1/1) | dates - few",
		"code":     "- quality.coverage | coverage - not_yet | complex - not_yet | doubled - not_yet | lint - not_yet",
		"security": "- security.known | known - not_yet | secrets - not_yet | code - not_yet",
		"pace":     "- pace.points | points - young | time - young",
		"tokens":   "- tokens.point | point - no_tokens | lost - no_tokens | again - no_tokens",
		"proof":    "- proof.first | first - few | back - few | walks - few",
	} {
		if axis == "plan" {
			want = strings.Replace(want, "45", "23", 1) // 15 of 65
		}
		says(t, l.scores(0.1).Now, axis, want)
	}
	l.takes(1, 0.2, 0.5, Seen)
	says(t, l.scores(1).Now, "plan", "- plan.proof | proof - none_open | size - none_open | needs - none_open | age - none_open | dates - all_done")
	old := bakery(t)
	says(t, old.scores(15).Now, "plan", "52 | proof 67 (2/3) | size 67 (2/3) | needs - unsaid | age 0 (0/3) | dates - idle")
	says(t, old.scores(15).Now, "tokens", "82 | point - idle | lost 89 (7000/126000) | again 75 (100800/126000)")
	says(t, old.scores(15).Now, "pace", "0 | points 0 (0/1.6) | time - few")
}

// judged are histories with all that only the scores are made of.
func judged(seed uint64) []Event {
	events, r := busy(seed), rand.New(rand.NewPCG(seed, 47))
	names := []string{Coverage, KnownFaults, Secrets, InsecureCode, Lint, Doubled, Complex}
	for i := range 60 {
		e := event(fmt.Sprint("j", i), 0, Measured, noon.Add(time.Duration(r.IntN(10*24*60))*time.Minute), Data{})
		switch m := (Measure{Commit: strings.Repeat("ab", 20), Name: names[r.IntN(len(names))], Main: r.IntN(5) > 0}); r.IntN(6) {
		case 0:
			e.Kind, e.Ticket, e.Data.Back = TicketNeeds, 1+r.IntN(12), r.IntN(4) == 0
		case 1:
			m.State, m.Why = NotRead, WhyBroke
			e.Data.Measure = &m
		default:
			m.State, m.Unit, m.Tool, m.Value = Got, Measures[m.Name].Unit, "counter", float64(r.IntN(3))
			if m.Name != Secrets {
				m.Of = 100
			}
			e.Data.Measure = &m
		}
		if r.IntN(3) == 0 {
			e.Learned = e.At.Add(time.Duration(r.IntN(48)) * time.Hour)
		}
		events = append(events, e)
	}
	return events
}

// A day that is over has the scores that somebody saw at its end, whatever came in later. This holds for whoever counts on
// and for whoever counts all of it again.
func TestThePastKeepsItsScores(t *testing.T) {
	all := map[string][]Event{"the bakery": asLearned(bakery(t).events), "the example": asLearned(withItsCost(t, repairShop(t)))}
	for seed := range uint64(12) {
		all[fmt.Sprint("judged ", seed)] = asLearned(judged(seed))
	}
	for name, events := range maps.Clone(all) { // and by the newest rules
		rules := event("rules", 0, ScoresRuled, events[0].At, Data{Version: allRules[len(allRules)-1].Version})
		rules.Learned = events[0].Learned
		all[name+" now"] = append([]Event{rules}, events...)
	}
	for name, events := range all {
		if err := slices.IndexFunc(events, func(e Event) bool { return Check(e) != nil }); err >= 0 {
			t.Fatalf("%s: %v", name, Check(events[err]))
		}
		var counting Counting
		var judge Judge
		seen, opened, inTickets := map[string]string{}, events[0].Learned, false
		text := func(d ScoredDay) string { s, _ := json.Marshal(d); return string(s) }
		for end := opened.Truncate(day).Add(day - time.Nanosecond); end.Before(events[len(events)-1].Learned.Add(3 * day)); end = end.Add(day) {
			then := events[:slices.IndexFunc(append(slices.Clone(events), Event{Learned: end.Add(time.Hour)}), func(e Event) bool { return e.Learned.After(end) })]
			s := Show(then, end)
			if len(s.Course.Moments) == 0 {
				continue
			}
			if in := s.Days[len(s.Days)-1].InTickets(); in != inTickets { // then all of it is drawn anew, see Show
				inTickets, seen = in, map[string]string{}
			}
			seen[end.Format(time.DateOnly)] = text(ScoredDay{end.Format(time.DateOnly), s.rulesAt(end).Version, s.Scores(end).Now})
			at := end.Add(5 * time.Hour)
			then = events[:slices.IndexFunc(append(slices.Clone(events), Event{Learned: at.Add(time.Hour)}), func(e Event) bool { return e.Learned.After(at) })]
			anew, on := Show(then, at).Scores(at), judge.Scores(counting.Show(then, at), at)
			if a, b := asText(anew), asText(on); a != b {
				t.Fatalf("%s: on %s whoever counts on has\n%s\nand whoever counts anew\n%s", name, at, b, a)
			}
			for _, d := range anew.Days {
				if Show(then, at).Days[0].InTickets() != inTickets {
					break
				}
				if was, there := seen[d.Day]; there && was != text(d) {
					t.Fatalf("%s: on %s the scores of %s are\n%s\nand were\n%s", name, at, d.Day, text(d), was)
				}
			}
		}
		if len(seen) < 5 {
			t.Errorf("%s has %d days", name, len(seen))
		}
	}
}

func asText(v any) string { s, _ := json.Marshal(v); return string(s) }

// New rules make new scores and leave the old ones.
func TestNewRulesLeaveTheOldScores(t *testing.T) {
	was := allRules
	defer func() { allRules = was }()
	allRules = slices.Clone(was[:1])
	l := bakery(t)
	before := l.scores(8)
	if n := NewRules(l.events); n != 0 {
		t.Errorf("the first rules are new to a log: %d", n)
	}
	var next Rules
	if err := json.Unmarshal([]byte(asText(was[0])), &next); err != nil {
		t.Fatal(err)
	}
	next.Version = 2
	next.Axes[1].Parts[0].Full = 100 // who tests 80 of 100 lines has no longer all
	allRules = append(slices.Clone(was[:1]), next)
	if n := NewRules(l.events); n != 2 {
		t.Errorf("the log has to know of the rules %d", n)
	}
	if s := l.scores(8); asText(s) != asText(before) {
		t.Error("rules that nobody has begun with count")
	}
	l.add(0, ScoresRuled, 7.2, Data{Version: 2})
	if n := NewRules(l.events); n != 0 {
		t.Errorf("the log knows of them, and is told of %d", n)
	}
	s := l.scores(8)
	if !reflect.DeepEqual(asText(s.Days[:7]), asText(before.Days[:7])) || s.Days[6].Rules != 1 || s.Days[7].Rules != 2 {
		t.Error("the old scores are other ones, or the new day has the old rules")
	}
	says(t, s.Now, "code", "70 | coverage 53 (620/1000) | complex 86 (23/1000) | doubled 75 (60/1000) | lint 85 (12/4000)")
	if len(s.Changes) != 1 || s.Changes[0] != (Change{Day: "2027-01-17"}) || len(s.Rules) != 2 {
		t.Errorf("the course marks %v, and there are %d rules", s.Changes, len(s.Rules))
	}
	// A log that this Agenity opens now has never had a score by the old ones.
	for i := range l.events {
		l.events[i].Learned = noon.Add(8 * day)
	}
	if s := l.scores(8.1); s.Days[0].Rules != 2 || len(s.Changes) != 0 || len(s.Rules) != 1 {
		t.Errorf("a new log begins with the rules %d and marks %v", s.Days[0].Rules, s.Changes)
	}
}

// Home says at most one thing, and only when it is true.
func TestWhatFell(t *testing.T) {
	worse := func(l *tale, name string, m Measure) {
		m.Name = name
		l.measure(9, m)
	}
	for name, c := range map[string]struct {
		change func(*tale)
		want   string
	}{
		"nothing": {func(*tale) {}, "<nil>"},
		"the code": {func(l *tale) { worse(l, Coverage, Measure{Value: 200, Of: 1000}) },
			"{code 77 49 2 quality.coverage}"},
		"a little": {func(l *tale) { worse(l, Coverage, Measure{Value: 540, Of: 1000}) }, "<nil>"},
		"the security before what fell more": {func(l *tale) {
			worse(l, Coverage, Measure{Value: 200, Of: 1000})
			worse(l, KnownFaults, Measure{Value: 5, Of: 80, Parts: map[string]float64{High: 5}})
		}, "{security 80 58 2 security.known}"},
		"it is counted by another program": {func(l *tale) {
			m := Measure{Name: Coverage, State: Got, Unit: "lines", Tool: "another", Value: 200, Of: 1000}
			l.measure(9, m)
		}, "<nil>"},
		"another part is missing": {func(l *tale) {
			worse(l, Coverage, Measure{Value: 200, Of: 1000})
			worse(l, Lint, Measure{State: NotRead, Why: WhyBroke})
		}, "<nil>"},
	} {
		t.Run(name, func(t *testing.T) {
			l := bakery(t)
			for n := 20; n < 30; n++ { // it goes on as before
				l.add(n, TicketCreated, 8, Data{})
				l.add(n, TicketSized, 8, Data{Points: 2})
				l.add(n, TicketReady, 8, Data{})
			}
			for n := range 3 {
				l.takes(20+n, 8+0.3*float64(n), 8.4+0.3*float64(n), Seen)
			}
			c.change(l)
			l.events = slices.DeleteFunc(l.events, func(e Event) bool { return e.Kind == TokensUsed }) // or what the work cost has fallen, and rightly
			got := "<nil>"
			if f := l.scores(9.2).Fell; f != nil {
				got = fmt.Sprint(*f)
			}
			if got != c.want {
				t.Errorf("got %s, want %s", got, c.want)
			}
		})
	}
}

// The page asks every few seconds in a project with agents at work.
func TestTheScoresOfABigProject(t *testing.T) {
	events := asLearned(aBigProject())
	now := events[len(events)-1].Learned.Add(time.Hour)
	var counting Counting
	s := counting.Show(events, now)
	var judge Judge
	var is Scores
	works(func() { is = judge.Scores(s, now) }).within(t, "100,000 events for the first time", 500_000, 300<<20, 2*time.Second)
	works(func() { is = judge.Scores(s, now.Add(time.Hour)) }).within(t, "and an hour later", 20_000, 20<<20, 100*time.Millisecond)
	if text := asText(is); len(is.Days) != scoredDays || len(text) > 40<<10 {
		t.Errorf("%d days are %d bytes", len(is.Days), len(text))
	}
	if after := is.After(is.Days[len(is.Days)-2].Day, 0); len(after.Days) != 1 || len(is.Days) != scoredDays || len(after.Rules) != 1 {
		t.Errorf("who has all days but one gets %d", len(after.Days))
	}
	if after := is.After("2199-01-01", 1); len(after.Days) != 0 || after.Rules != nil || strings.Contains(asText(after), `"days":null`) {
		t.Errorf("who has all of them gets %d", len(after.Days))
	}
}

// The rules can be read: all axes are there in the order of the chart, and all weights add up to 100. From the second version on
// there is one more.
func TestTheRulesOfTheScores(t *testing.T) {
	for i, r := range allRules {
		if r.Version != i+1 {
			t.Errorf("version %d comes after %d", r.Version, i)
		}
		var axes []string
		for _, a := range r.Axes {
			sum := 0
			for _, p := range a.Parts {
				sum += p.Weight
				if p.Zero == p.Full || !strings.HasPrefix(p.Part, map[string]string{"code": "quality"}[a.Axis]) {
					t.Errorf("%d: %+v", r.Version, p)
				}
			}
			if axes = append(axes, a.Axis); sum != 100 {
				t.Errorf("%d: the parts of %s add up to %d", r.Version, a.Axis, sum)
			}
		}
		want := "plan code security pace tokens proof"
		if r.Version >= onceRules {
			want += " once"
		}
		if strings.Join(axes, " ") != want {
			t.Errorf("%d has the axes %v", r.Version, axes)
		}
	}
}

// Who counts what stands in the order of the languages, and that order is no other way to count.
func TestTheSameToolsInAnotherOrder(t *testing.T) {
	for _, c := range []struct {
		a, b string
		same bool
	}{{"ruff+golangci-lint", "golangci-lint+ruff", true}, {"ruff", "ruff", true}, {"", "", true}, {"ruff", "golangci-lint+ruff", false}, {"", "ruff", false}} {
		if sameTools(c.a, c.b) != c.same {
			t.Errorf("%q and %q: want %v", c.a, c.b, c.same)
		}
	}
}
