package ledger

import (
	"fmt"
	"slices"
	"testing"
)

func (l Looks) said() string {
	text := fmt.Sprintf("%s %d/%d", l.Who, l.Found, l.Times)
	if l.Each > 0 {
		text += fmt.Sprintf(" %d each", l.Each/1000)
	}
	return text
}

func saidOf(all []Looks) (said []string) {
	for _, one := range all {
		said = append(said, one.said())
	}
	return said
}

// by is an event of an agent.
func (l *tale) by(agent string, ticket int, kind Kind, days float64, data Data) {
	l.t.Helper()
	l.add(ticket, kind, days, data)
	l.events[len(l.events)-1].By = By{Agent: agent}
}

// searched is what Security writes for a push: a measurement for each of its programs.
func (l *tale) searched(commit rune, days, news float64) {
	l.t.Helper()
	for i, name := range []string{KnownFaults, Secrets, InsecureCode} {
		m := Measure{Commit: aCommitOf(commit), Onto: aCommitOf('b'), Name: name, State: Got, Unit: Measures[name].Unit, Tool: "tool", Parts: map[string]float64{News: 0}}
		if i > 0 { // two of them found it
			m.Value, m.Parts[News] = news, news
		}
		l.add(0, Measured, days, Data{Measure: &m})
	}
}

// Each of them looked as often as its own events say, and found something as often as it sent the work back.
func TestWhoLooksAndWhatItFinds(t *testing.T) {
	l := &tale{t: t}
	l.comes(1, 5, "story", 0)
	expects := func(days float64, want ...string) {
		t.Helper()
		s := Fold(l.events, at(days))
		all, last := s.LooksLately(at(days))
		if got := saidOf(all); !slices.Equal(got, want) || last != 7 {
			t.Errorf("after %g days, in the last %d:\n got %q\nwant %q", days, last, got, want)
		}
		if got := saidOf(LooksTogether(all)); !slices.Equal(got, want) {
			t.Errorf("after %g days the sum of one project is %q", days, got)
		}
	}
	expects(0.1)

	// A round ends at the first step that is red, and what comes after that has not looked.
	l.add(1, RoundRed, 1, Data{How: "merge"})
	l.add(1, RoundRed, 1.01, Data{How: "setup"})
	expects(1.1)
	l.searched('1', 1.2, 2)
	l.add(1, RoundRed, 1.2, Data{How: "safe"})
	expects(1.3, "security 1/1")
	l.searched('2', 1.4, 0)
	l.add(1, RoundRed, 1.4, Data{How: "check"})
	l.searched('3', 1.5, 0)
	l.add(1, RoundRed, 1.5, Data{How: "its_test"})
	expects(1.6, "tests 2/2", "security 1/3")
	l.add(1, RoundRed, 1.7, Data{How: "walk", Why: Walked})
	l.add(1, RoundRed, 1.8, Data{How: "tests", Why: Walked})
	l.add(1, RoundGreen, 1.9, Data{Why: Walked})
	l.add(1, RoundGreen, 2, Data{}) // a project without that step
	expects(2.1, "tests 3/6", "browser 1/3", "security 1/3")

	// The main branch is searched every day, and that is no look at a change. What could not be searched is none either.
	main := Measure{Commit: aCommitOf('4'), Main: true, Name: Secrets, State: Got, Unit: "secrets", Tool: "tool", Value: 1}
	l.add(0, Measured, 2.1, Data{Measure: &main})
	l.add(0, Measured, 2.1, Data{Measure: &Measure{Commit: aCommitOf('5'), Name: Secrets, State: NotRead, Why: WhyNoProgram}})
	expects(2.2, "tests 3/6", "browser 1/3", "security 1/3")

	// A reader and who proves use tokens. A program that proves uses none, and nobody has looked at what was only closed.
	l.uses("ben", 1, Review, 2.2, 30)
	l.by("ben", 1, ReviewReturned, 2.3, Data{})
	l.uses("ben", 1, Review, 2.4, 10)
	l.by("ben", 1, ReviewPassed, 2.5, Data{})
	l.add(1, ProofPassed, 2.6, Data{How: Checks})
	l.add(1, ProofPassed, 2.65, Data{How: Closed})
	expects(2.7, "tests 3/6", "browser 1/3", "security 1/3", "reader 1/2 20 each", "proof 0/1")
	l.uses("cat", 1, Proving, 2.8, 9)
	l.by("cat", 1, ProofFailed, 2.9, Data{Back: true})
	expects(3, "tests 3/6", "browser 1/3", "security 1/3", "reader 1/2 20 each", "proof 1/2 9 each")

	// It is of the last days, and who did not look in them is not there.
	expects(9.25, "reader 1/2 5 each", "proof 1/2 9 each") // the first of its two uses lies before them
	expects(30)
}

// The sum of several projects has the tokens of all looks, and not the middle of the middles.
func TestTheLooksOfSeveralProjects(t *testing.T) {
	a := []Looks{{Who: ByTests, Times: 10, Found: 2}, {Who: ByReader, Times: 3, Found: 1, Each: 10000, agents: 3, tokens: 30000}}
	b := []Looks{{Who: ByReader, Times: 2, Each: 90000, agents: 1, tokens: 90000}, {Who: ByProof, Times: 1}}
	if got := saidOf(LooksTogether(a, nil, b)); !slices.Equal(got, []string{"tests 2/10", "reader 1/5 30 each", "proof 0/1"}) {
		t.Errorf("together they say %q", got)
	}
	if got := LooksTogether(); got == nil || len(got) > 0 {
		t.Errorf("of no project it is %v", got)
	}
}
