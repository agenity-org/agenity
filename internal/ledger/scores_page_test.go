package ledger

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"time"
)

// The tests of the page have the scores of three projects from here, so that they show what this program makes and nothing
// that somebody has thought up. After a change that is meant:
//
//	go test ./internal/ledger -run TestThePagesScores -update
func TestThePagesScores(t *testing.T) {
	type project struct {
		Now    int64 `json:"now"`
		Answer struct {
			When   *When  `json:"when,omitempty"`
			Scores Scores `json:"scores"`
			*State
		} `json:"answer"`
	}
	zone := time.FixedZone("", 4*60*60)
	all := map[string]project{}
	add := func(name string, events []Event) Scores {
		events = asLearned(events)
		for _, e := range events {
			if err := Check(e); err != nil {
				t.Fatalf("%s: %v", name, err)
			}
		}
		end := events[len(events)-1].Learned.Add(3 * time.Hour).Truncate(time.Hour).In(zone)
		s := Show(events, end)
		is := project{Now: end.UnixMilli()}
		when := s.Course.When(end)
		is.Answer.State, is.Answer.When, is.Answer.Scores = &s, &when, s.Scores(end)
		all[name] = is
		return is.Answer.Scores
	}
	if s := add("shop", aMeasuredShop(t)); s.Fell == nil || s.Fell.Axis != security {
		t.Errorf("the security of the shop has not fallen: %+v", s.Fell)
	}
	add("young", []Event{event("1", 1, TicketCreated, noon, Data{})})

	was := allRules
	defer func() { allRules = was }()
	next := was[len(was)-1]
	next.Version, next.Old = aNextVersion, 21
	allRules = append(slices.Clone(was), next)
	s := add("long", aLongProject())
	if len(s.Days) != scoredDays || len(s.Rules) != 2 || s.Rules[0].Version != 2 || len(s.Changes) != 2 {
		t.Errorf("the long project has %d days, %d rules and %v", len(s.Days), len(s.Rules), s.Changes)
	}
	for _, a := range s.Now {
		if a.Score == nil {
			t.Errorf("%s has no score: %s", a.Axis, a.says())
		}
	}
	isOnFile(t, "scores.json", all)
}

// measures adds what a round found.
func measures(events []Event, at time.Time, tool string, coverage, complex, doubled, lint float64, known map[string]float64) []Event {
	sum := 0.0
	for _, n := range known {
		sum += n
	}
	for _, m := range []Measure{
		{Name: Coverage, Value: coverage, Of: 4200, Tool: "go", ToolVersion: "1.27.5"},
		{Name: Complex, Value: complex, Of: 610, Tool: "counter", ToolVersion: "2.1", Rules: "1"},
		{Name: Doubled, Value: doubled, Of: 9800, Tool: "counter", ToolVersion: "2.1", Rules: "1"},
		{Name: Lint, Value: lint, Of: 9800, Tool: tool, ToolVersion: "2.8"},
		{Name: KnownFaults, Value: sum, Of: 84, Parts: known, Tool: "osv", ToolVersion: "3", Rules: at.Format(time.DateOnly)},
		{Name: Secrets, Tool: "leaks", ToolVersion: "8.2", Rules: "1", Parts: map[string]float64{InHistory: 0}},
		{Name: InsecureCode, Value: 3, Of: 122, Tool: "rules", ToolVersion: "1.9", Rules: "4", Parts: map[string]float64{Medium: 1, Low: 2}},
	} {
		m.Commit, m.Main, m.State, m.Unit = strings.Repeat(fmt.Sprintf("%02x", len(events)%256), 20), true, Got, Measures[m.Name].Unit
		e := m.Event("https://git.example.org/ada/app")
		e.At, e.Learned, e.From = at, at, Own
		events = append(events, e)
	}
	return events
}

// aMeasuredShop is the example with what the checks have counted. On its last day a library turned out to be weak.
func aMeasuredShop(t *testing.T) []Event {
	events := withItsCost(t, repairShop(t))
	end := events[len(events)-1].At
	for i := range 7 {
		known := map[string]float64{Low: 2, Medium: 1}
		if i == 6 {
			known = map[string]float64{Low: 2, Medium: 1, High: 3}
		}
		events = measures(events, end.Add(time.Duration(i-6)*day), "lint", 2300+float64(i)*120, 31-float64(i), 700, 40-3*float64(i), known)
	}
	for i, n := range []int{1, 2, 3, 4, 5, 8, 10} {
		events = append(events, event(fmt.Sprint("ready", i), n, TicketReady, events[0].At.Add(time.Hour), Data{}))
	}
	// Two that came after the end of the example: the page has something that is left.
	for i, n := range []int{21, 22, 23} {
		at := end.Add(time.Duration(i-9) * time.Hour)
		events = append(events, event(fmt.Sprint("late", n), n, TicketCreated, at, Data{Type: []string{"security", "story", "story"}[i]}))
		if n != 22 {
			events = append(events, event(fmt.Sprint("size", n), n, TicketSized, at, Data{Points: 3}))
		}
		if n == 21 {
			e := event("starts", n, WorkStarted, at.Add(time.Hour), Data{})
			e.By.Agent = "ada"
			events = append(events, e, event("proof", n, TicketReady, at, Data{}))
		}
	}
	return events
}

// aNextVersion is one that there is not yet.
const aNextVersion = 3

// aLongProject has 300 tickets in 70 days. From the 52nd day on another linter counts, and from the 60th on other rules make
// the scores.
func aLongProject() (events []Event) {
	r := rand.New(rand.NewPCG(39, 47))
	id := 0
	add := func(ticket int, kind Kind, at time.Time, agent string, d Data) {
		id++
		e := event(fmt.Sprintf("p%05d", id), ticket, kind, at, d)
		e.By.Agent = agent
		if agent != "" {
			e.By.Model = "claude-opus-5-5"
		}
		events = append(events, e)
	}
	agents := []string{"ada", "ben", "eli", "lea", "noa"}
	for n := 1; n <= 300; n++ {
		came := noon.Add(time.Duration(n/10) * 2 * day).Add(time.Duration(r.IntN(600)) * time.Minute)
		points, agent := 1+r.IntN(8), agents[r.IntN(len(agents))]
		add(n, TicketCreated, came, "", Data{Cause: Plan, Type: []string{"story", "story", "bug", "task", "security"}[r.IntN(5)]})
		if r.IntN(12) > 0 {
			add(n, TicketSized, came.Add(time.Minute), "lea", Data{Points: points})
		}
		if r.IntN(8) > 0 {
			add(n, TicketReady, came.Add(time.Minute), "lea", Data{})
		}
		if n > 40 && r.IntN(3) > 0 {
			add(n, TicketNeeds, came.Add(time.Minute), "lea", Data{})
		}
		at := came.Add(time.Duration(4+r.IntN(200)) * time.Hour)
		if n%60 == 0 {
			add(n, TicketDropped, at, "lea", Data{})
			continue
		}
		if at.After(noon.Add(69*day)) || n > 200 && n%4 == 1 { // nobody has begun it yet
			continue
		}
		add(n, WorkStarted, at, agent, Data{})
		took := time.Duration(points*(2+r.IntN(5))) * time.Hour
		for again := true; again; {
			if again = r.IntN(6) == 0; at.Add(took).After(noon.Add(70 * day)) {
				break
			}
			at = at.Add(took)
			used := int64(points * (90_000 + r.IntN(80_000)))
			add(n, TokensUsed, at, agent, Data{Activity: Build, Calls: 30, In: used, Cached: used * int64(70+r.IntN(20)) / 100, Out: used / 20})
			add(n, WorkSubmitted, at, agent, Data{})
			if again {
				add(n, ReviewReturned, at.Add(time.Hour), "lea", Data{})
				continue
			}
			add(n, WorkBuilt, at.Add(time.Hour), "lea", Data{})
			add(n, ProofPassed, at.Add(2*time.Hour), agents[r.IntN(len(agents))], Data{How: Seen})
			if r.IntN(14) == 0 {
				at = at.Add(30 * time.Hour)
				add(n, ProofFailed, at, "lea", Data{Back: true})
				again = true
			}
		}
	}
	for i := range 70 {
		known, tool := map[string]float64{Low: 3, Medium: float64(1 + i/20)}, "lint"
		if i > 30 && i < 36 {
			known[Critical] = 1
		}
		if i >= 52 {
			tool = "another-lint"
		}
		if i == 44 || i == 45 { // the program did not come to its end
			continue
		}
		events = measures(events, noon.Add(time.Duration(i)*day), tool, 1500+float64(i*22+r.IntN(120)), 60-float64(i/3), 1300-float64(i*9), 150-float64(i), known)
	}
	add(0, ScoresRuled, noon.Add(-day), "", Data{Version: 2})
	add(0, ScoresRuled, noon.Add(60*day), "", Data{Version: aNextVersion})
	slices.SortStableFunc(events, func(a, b Event) int { return a.At.Compare(b.At) })
	return events
}
