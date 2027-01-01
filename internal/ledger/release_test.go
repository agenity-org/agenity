package ledger

import (
	"reflect"
	"testing"
	"time"
)

// A release has the tickets that its commits name, by their own number or by that of their pull request, and that are in the
// main branch.
func TestWhichTicketsGoOut(t *testing.T) {
	s := begins()
	for n := 1; n <= 4; n++ {
		s.happens(n, TicketCreated, Data{})
		s.happens(n, WorkStarted, Data{})
	}
	s.happens(1, WorkBuilt, Data{Pull: 11})
	s.happens(2, WorkBuilt, Data{Pull: 12})
	s.happens(3, WorkSubmitted, Data{Pull: 13}) // not in
	s.happens(4, WorkBuilt, Data{})             // without a pull request
	tickets := Fold(s.log, s.at).Tickets
	for _, c := range []struct {
		when  string
		of    Release
		named Named
		want  []int
	}{
		{"nobody is named", Release{}, Named{}, []int{}},
		{"by its number", Release{}, Named{Tickets: []int{4, 1, 4}}, []int{1, 4}},
		{"by the pull request", Release{}, Named{Tickets: []int{12, 13, 99}}, []int{2}},
		{"where a server counts them apart", Release{}, Named{Tickets: []int{4}, Pulls: []int{11, 4}}, []int{1, 4}},
		{"somebody asked for it", Release{Ticket: 2}, Named{}, []int{2}},
		{"it is not in the main branch", Release{Ticket: 3}, Named{Tickets: []int{3}}, []int{}},
	} {
		if is := c.of.GoesOut(s.log, tickets, c.named); !reflect.DeepEqual(is, c.want) {
			t.Errorf("%s: %v go out, and not %v", c.when, is, c.want)
		}
	}
}

// The next release begins behind the last one that went out in the same way, and what was taken back is not out.
func TestWhatIsOut(t *testing.T) {
	s := begins()
	tag, step := Release{How: ByTag, Run: "v2", Commit: commitA, At: s.at}, Release{How: ByStep, Run: "s2", Commit: commitA, At: s.at}
	if _, there := tag.Before(s.log); there {
		t.Error("there is one before the first")
	}
	s.log = append(s.log, Release{How: ByTag, Run: "v1", Commit: commitA, At: s.at.Add(time.Minute)}.Event("p", []int{1}), Release{How: ByTag, Run: "v0", At: s.at}.Event("p", nil))
	if last, there := tag.Before(s.log); !there || last.Data.Run != "v1" || last.Data.Commit != commitA {
		t.Errorf("before it was %+v", last)
	}
	if _, there := step.Before(s.log); there {
		t.Error("a tag stands before a step")
	}
	if is, out := OutWith(s.log, 1); !out || is.Data.Run != "v1" {
		t.Errorf("ticket 1 is out with %+v, %v", is, out)
	}
	s.log = append(s.log, Event{Kind: DeployRestored, At: s.at.Add(time.Hour), Data: Data{Tickets: []int{1}}})
	if _, out := OutWith(s.log, 1); out {
		t.Error("it is out, and somebody has taken it back")
	}
	if is := (Release{How: ByTag, Run: "what I want to say", At: s.at}).Event("p", []int{1}); is.Data.Run != "" || Check(is) != nil {
		t.Errorf("the words of somebody stand in the log: %+v, %v", is, Check(is))
	}
}
