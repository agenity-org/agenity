package ledger

import (
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

// story is a log in which something happens every minute.
type story struct {
	at  time.Time
	log []Event
}

func (s *story) happens(ticket int, kind Kind, data Data) {
	s.at = s.at.Add(time.Minute)
	s.log = append(s.log, Event{ID: NewID(), Project: "p", Ticket: ticket, At: s.at, Learned: s.at, Kind: kind, Data: data})
}

// looked says what was found in a commit: "" is a number, and every other word why there is none.
func (s *story) looked(commit string, whys ...string) {
	for i, name := range looksFor {
		m := Measure{Commit: commit, Name: name, State: Got, Unit: Measures[name].Unit, Tool: "one"}
		if whys[i] != "" {
			m.State, m.Why, m.Unit, m.Tool = Whys[whys[i]], whys[i], "", ""
		}
		s.happens(0, Measured, Data{Measure: &m})
	}
}

func (s *story) passed(now time.Time) map[int][]string {
	is := Fold(s.log, now)
	var tickets []Ticket
	for _, t := range is.Tickets {
		tickets = append(tickets, t)
	}
	return Passed(s.log, tickets, now)
}

func begins() *story { return &story{at: time.Date(2026, 12, 30, 8, 0, 0, 0, time.UTC)} }

var commitA, commitB = strings.Repeat("a", 40), strings.Repeat("b", 40)

// What a ticket on its way has behind it: the last word of the checks, and nothing from before it came back.
func TestWhatATicketHasPassed(t *testing.T) {
	s := begins()
	for n := 1; n <= 5; n++ {
		s.happens(n, TicketCreated, Data{})
	}
	if is := s.passed(s.at); is != nil {
		t.Errorf("nobody has begun, and %v is passed", is)
	}
	for n := 2; n <= 5; n++ {
		s.happens(n, WorkStarted, Data{})
	}
	s.happens(2, RoundRed, Data{How: "tests"})
	s.happens(3, RoundRed, Data{How: "tests"})
	s.happens(3, RoundGreen, Data{})
	s.happens(3, WorkSubmitted, Data{Pull: 7})
	s.happens(3, ReviewPassed, Data{Pull: 7})
	s.happens(3, WorkBuilt, Data{Pull: 7})
	s.happens(0, DeployDone, Data{Tickets: []int{3}})
	s.happens(4, RoundGreen, Data{})
	s.happens(4, WorkSubmitted, Data{Pull: 8})
	s.happens(4, ReviewReturned, Data{Pull: 8})
	want := map[int][]string{2: {Failing}, 3: {Checked, Read, Merged, RolledOut}}
	if is := s.passed(s.at); !reflect.DeepEqual(is, want) {
		t.Errorf("they have passed %v, and not %v", is, want)
	}
}

// The step of security turns with what was found in the commit of the last round, and with nothing else.
func TestHowSafeATicketIs(t *testing.T) {
	for _, c := range []struct {
		when string
		goes func(s *story)
		want []string
	}{
		{"nobody has looked", func(s *story) { s.happens(1, RoundGreen, Data{Commit: commitA}) }, []string{Checked}},
		{"an old round does not name its commit", func(s *story) { s.looked(commitA, "", "", ""); s.happens(1, RoundGreen, Data{}) }, []string{Checked}},
		{"all three were looked for", func(s *story) { s.looked(commitA, "", "", ""); s.happens(1, RoundGreen, Data{Commit: commitA}) }, []string{Checked, Safe}},
		{"there are no libraries", func(s *story) { s.looked(commitA, "", WhyNothing, ""); s.happens(1, RoundGreen, Data{Commit: commitA}) }, []string{Checked, Safe}},
		{"the data are too old", func(s *story) { s.looked(commitA, "", WhyOldData, ""); s.happens(1, RoundGreen, Data{Commit: commitA}) }, []string{Checked, Unseen}},
		{"one program broke", func(s *story) {
			s.looked(commitA, WhyBroke, WhyNothing, WhyNothing)
			s.happens(1, RoundGreen, Data{Commit: commitA})
		}, []string{Checked, Unseen}},
		{"the round ended before", func(s *story) {
			s.looked(commitA, WhyNotRun, WhyNotRun, WhyNotRun)
			s.happens(1, RoundRed, Data{Commit: commitA, How: "joining"})
		}, []string{Failing}},
		{"it is the other commit that is safe", func(s *story) {
			s.looked(commitA, "", "", "")
			s.happens(1, RoundGreen, Data{Commit: commitA})
			s.happens(1, RoundRed, Data{Commit: commitB, How: "tests"})
		}, []string{Failing}},
		{"something was found: the checks did not run", func(s *story) {
			s.looked(commitA, "", "", "")
			s.happens(1, RoundGreen, Data{Commit: commitA})
			s.looked(commitB, "", "", "")
			s.happens(1, RoundRed, Data{Commit: commitB, How: Safe})
		}, []string{Unsafe}},
		{"and it was repaired", func(s *story) {
			s.looked(commitB, "", "", "")
			s.happens(1, RoundRed, Data{Commit: commitB, How: Safe})
			s.looked(commitA, "", "", "")
			s.happens(1, RoundGreen, Data{Commit: commitA})
		}, []string{Checked, Safe}},
	} {
		s := begins()
		s.happens(1, TicketCreated, Data{})
		s.happens(1, WorkStarted, Data{})
		c.goes(s)
		if is := s.passed(s.at)[1]; !slices.Equal(is, c.want) {
			t.Errorf("%s: it has passed %v, and not %v", c.when, is, c.want)
		}
	}
}

// A ticket is on its way until it is out: a day after its proof, and until the next release where there are any.
func TestHowLongAProvenTicketIsOnItsWay(t *testing.T) {
	s := begins()
	for n := 1; n <= 3; n++ {
		s.happens(n, TicketCreated, Data{})
		s.happens(n, WorkStarted, Data{})
		s.happens(n, BoxUsed, Data{Tries: 1, Seconds: 3, How: TryRed})
		s.happens(n, BoxUsed, Data{Tries: 1, Seconds: 3, How: TryPassed})
		s.happens(n, BoxUsed, Data{Tries: 2, Seconds: 9})
	}
	s.happens(1, WorkBuilt, Data{Pull: 7})
	s.happens(1, ProofPassed, Data{How: Seen})
	s.happens(3, ProofPassed, Data{How: Seen}) // it has no change
	whole := []string{Tried, Merged, Proven}
	if is := s.passed(s.at); !slices.Equal(is[1], whole) || !slices.Equal(is[2], []string{Tried}) {
		t.Errorf("it was proven just now, and %v is passed", is)
	}
	later := s.at.Add(2 * Fresh)
	if is := s.passed(later); is[1] != nil || is[2] == nil {
		t.Errorf("nobody releases here, and two days later %v is passed", is)
	}
	s.at = s.at.Add(-time.Hour)
	before := len(s.log)
	s.happens(0, DeployDone, Data{How: ByTag, Run: "v1"}) // before the merge
	if is := s.passed(later); !slices.Equal(is[1], whole) || is[3] != nil {
		t.Errorf("it waits for the next release, and %v is passed", is)
	}
	s.log, s.at = s.log[:before], later
	s.happens(0, DeployDone, Data{How: ByStep, Run: "r1", Tickets: []int{1, 2}})
	if is := s.passed(s.at); is[1] != nil || !slices.Equal(is[2], []string{Tried, RolledOut}) {
		t.Errorf("it is out, and %v is passed", is)
	}
	s.happens(0, DeployRestored, Data{Run: "r2", Tickets: []int{1, 2}})
	if is := s.passed(s.at); !slices.Equal(is[2], []string{Tried}) {
		t.Errorf("it was taken back, and %v is passed", is)
	}
}

// The way of a ticket names the security beside the checks, and says the same only once.
func TestTheSafetyOnTheWay(t *testing.T) {
	s := begins()
	s.happens(1, TicketCreated, Data{})
	s.happens(1, WorkStarted, Data{})
	for range 2 {
		s.looked(commitA, "", "", "")
		s.happens(1, RoundGreen, Data{Commit: commitA})
	}
	s.happens(1, RoundRed, Data{Commit: commitB, How: Safe})
	s.happens(1, BoxUsed, Data{Tries: 1, Seconds: 1, How: TryPassed})
	s.happens(1, RoundGreen, Data{Commit: commitA})
	s.happens(1, BoxUsed, Data{Tries: 1, Seconds: 1, How: TryPassed})
	var got []string
	for _, m := range Marks(s.log, 1) {
		got = append(got, m.Step)
	}
	want := []string{Wishes, InWork, Checked, Safe, Unsafe, Tried, Checked, Safe}
	if !slices.Equal(got, want) {
		t.Errorf("its way is %v, and not %v", got, want)
	}
	if is := Steps(s.log); !slices.Equal(is, []string{Wishes, Ready, InWork, Checked, Safe, Tried, Proven}) {
		t.Errorf("the project has the steps %v", is)
	}
}
