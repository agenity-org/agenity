package board

import (
	"cmp"
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/limits"
	"github.com/agenity-org/agenity/internal/persistence/sqlite"
)

const bakery = "https://git.example.org/ada/bakery"

// clocked is a project whose log somebody writes, and an Agenity that looks at the clock beside it.
type clocked struct {
	*testing.T
	log   ledger.Log
	from  time.Time // midnight, some days ago
	wrote int
}

func aProject(t *testing.T) *clocked {
	store, err := sqlite.NewStore(t.Context(), filepath.Join(t.TempDir(), "log.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return &clocked{T: t, log: ledger.Open(store.Ledger()), from: time.Now().UTC().Truncate(24 * time.Hour).Add(-3 * 24 * time.Hour)}
}

func (c *clocked) did(hour float64, ticket int, kind ledger.Kind, d ledger.Data) {
	c.Helper()
	c.wrote++
	at := c.from.Add(time.Duration(hour * float64(time.Hour)))
	e := ledger.Event{ID: fmt.Sprintf("e%04d", c.wrote), At: at, Learned: at, Project: bakery, Ticket: ticket, Kind: kind, Data: d, From: ledger.Own}
	if err := c.log.Append(c.Context(), e); err != nil {
		c.Fatal(err)
	}
}

func (c *clocked) agenity() *Scribe {
	s := NewScribe(c.TempDir(), c.log, nil)
	s.Clock(time.UTC)
	return s
}

func (c *clocked) looks(s *Scribe, hour float64) {
	c.Helper()
	if err := s.sprint(c.Context(), bakery, c.from.Add(time.Duration(hour*float64(time.Hour)))); err != nil {
		c.Fatal(err)
	}
}

// said is what the log has of the sprints.
func (c *clocked) said() (all []string) {
	c.Helper()
	events, err := c.log.Read(c.Context(), bakery, time.Time{})
	if err != nil {
		c.Fatal(err)
	}
	slices.SortStableFunc(events, func(a, b ledger.Event) int { return cmp.Or(a.At.Compare(b.At), cmp.Compare(a.Kind, b.Kind)) })
	for _, e := range events {
		if strings.HasPrefix(string(e.Kind), "sprint.") {
			all = append(all, fmt.Sprintf("%s %s %v", strings.TrimPrefix(string(e.Kind), "sprint."), e.At.UTC().Sub(c.from), e.Data.Tickets))
		}
	}
	return all
}

// Two sprints end by the clock, and nobody has done anything for it. An Agenity that was away when they ended writes the same,
// and one that looks a second time writes nothing twice.
func TestTwoSprintsEndByTheClock(t *testing.T) {
	var logs [][]string
	for _, looks := range [][]float64{{8, 9, 12, 12.01, 14, 16, 16.01, 16.02, 18}, {8, 11.5, 12.9, 15.5, 16.9, 18}} { // the second one is away at noon and at four
		c := aProject(t)
		for n := 1; n <= 12; n++ {
			c.did(7, n, ledger.TicketCreated, ledger.Data{})
			c.did(7, n, ledger.TicketSized, ledger.Data{Points: 3})
			c.did(7, n, ledger.TicketReady, ledger.Data{})
		}
		c.did(7.9, 1, ledger.WorkStarted, ledger.Data{})
		steps := []struct {
			hour   float64
			ticket int
			kind   ledger.Kind
		}{{10, 1, ledger.ProofPassed}, {10.1, 2, ledger.WorkStarted}, {11, 2, ledger.ProofPassed}, {11.1, 3, ledger.WorkStarted}, {13, 1, ledger.TicketReopened}, {15, 3, ledger.ProofPassed}, {15.1, 4, ledger.WorkStarted}}
		s := c.agenity()
		for _, hour := range looks {
			for len(steps) > 0 && steps[0].hour <= hour {
				c.did(steps[0].hour, steps[0].ticket, steps[0].kind, ledger.Data{How: map[bool]string{true: ledger.Seen}[steps[0].kind == ledger.ProofPassed]})
				steps = steps[1:]
			}
			if hour > 12 && hour < 13 {
				s = c.agenity() // another start
			}
			c.looks(s, hour)
			if which, asks := s.ToReview(bakery); hour < 16 && (which != nil || asks != "") {
				t.Errorf("at %v, when nothing went wrong, whoever leads is asked: %s", hour, asks)
			}
		}
		if got := c.said(); fmt.Sprint(got) != "[opened 8h0m0s [] closed 12h0m0s [] opened 12h0m0s [3] closed 16h0m0s [] opened 16h0m0s [1]]" {
			t.Errorf("looking at %v the log says %q", looks, got)
		}
		logs = append(logs, c.said())

		now := c.from.Add(18 * time.Hour)
		is, err := s.SprintsOf(t.Context(), bakery, now)
		if err != nil || len(is.All) != 3 || is.All[0].Proven != 6 || is.All[1].Kept != 3 || is.All[1].Net != 0 || is.All[2].Over || is.Fits != 0 {
			t.Fatalf("they are %+v, %v", is, err)
		}
		// #1 came back, so whoever leads is asked, until they have said something.
		if which, asks := s.ToReview(bakery); len(which) != 1 || int64(which[0]) != c.from.Add(12*time.Hour).Unix() || !strings.Contains(asks, "The sprint from 12:00 to 16:00 is over. 3 of the 3 points that it promised are proven. Proven before, and it does not work: #1.") || !strings.Contains(asks, "agenity.sprint") {
			t.Errorf("whoever leads is asked about %v: %s", which, asks)
		}
		five, lead := 5, ledger.By{Agent: "lead"}
		if _, err := s.LeadSays(t.Context(), bakery, lead, Leads{Change: &five}); err != nil {
			t.Fatal(err)
		}
		if which, asks := s.ToReview(bakery); which != nil || asks != "" {
			t.Errorf("they are asked again: %s", asks)
		}
		if _, err := s.LeadSays(t.Context(), bakery, lead, Leads{Change: &five}); err == nil || !strings.Contains(err.Error(), "#5") {
			t.Errorf("a second change for the same sprint: %v", err)
		}
		if _, err := s.LeadSays(t.Context(), bakery, lead, Leads{Promise: []int{6}, Goal: 6}); err == nil {
			t.Error("a sprint of three days ago can promise something else")
		}

		// The person wants none any more. What was so far stays, and the lines are as they were.
		before, err := s.Known(t.Context(), bakery, false, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		if err := s.Flows(t.Context(), bakery, ledger.Flow{Off: true}); err != nil {
			t.Fatal(err)
		}
		if err := s.Flows(t.Context(), bakery, ledger.Flow{Hours: 3}); err == nil || !strings.Contains(err.Error(), "2, 4 or 24") {
			t.Errorf("a sprint of three hours: %v", err)
		}
		is, err = s.SprintsOf(t.Context(), bakery, time.Now())
		if err != nil || !is.Off || len(is.All) != 3 || !is.All[2].Over || is.All[1].Change != 5 || is.Hours != 4 {
			t.Errorf("without sprints: %+v, %v", is, err)
		}
		after, err := s.Known(t.Context(), bakery, false, time.Now())
		if err != nil || len(before.Days) == 0 || fmt.Sprint(before.Days) != fmt.Sprint(after.Days) || before.Course.When(time.Now()).No != after.Course.When(time.Now()).No {
			t.Errorf("without sprints the project is another one: %v", err)
		}
	}
	if !slices.Equal(logs[0], logs[1]) {
		t.Errorf("away for an hour the log says %q, and else %q", logs[1], logs[0])
	}
}

// How long they last is a limit. What a person had chosen in the log before that becomes one, and a change of the limit is in the log at
// the next look.
func TestTheSprintsFollowTheLimit(t *testing.T) {
	c := aProject(t)
	for n := 1; n <= 8; n++ {
		c.did(1, n, ledger.TicketCreated, ledger.Data{})
	}
	c.did(1, 1, ledger.WorkStarted, ledger.Data{})
	c.did(2, 0, ledger.FlowChosen, ledger.Data{Hours: 2, Zone: "UTC"}) // by a version before
	limit, taken := limits.Get(limits.SprintHours).Shipped, []int(nil)
	s := c.agenity()
	s.Limits = func(project string, id limits.ID) int {
		if id == limits.SprintHours && project == bakery {
			return limit
		}
		return limits.Get(id).Shipped
	}
	s.TakesFlow = func(_ context.Context, repo string, hours int) error {
		limit, taken = hours, append(taken, hours)
		return nil
	}
	is := func(hour float64) ledger.Flow {
		t.Helper()
		c.looks(s, hour)
		c.looks(s, hour+0.1)
		all, err := s.SprintsOf(t.Context(), bakery, c.from.Add(time.Duration(hour*float64(time.Hour))+10*time.Minute))
		if err != nil {
			t.Fatal(err)
		}
		return all.Flow
	}
	if f := is(3); f.Hours != 2 || f.Zone != "UTC" || f.Off || fmt.Sprint(taken) != "[2]" {
		t.Errorf("what was chosen before is %+v, and taken over was %v", f, taken)
	}
	limit = 24
	if f := is(5); f.Hours != 24 || f.Zone != "UTC" || f.Off {
		t.Errorf("with the limit at 24 hours: %+v", f)
	}
	limit = limits.NoSprints
	if f := is(7); !f.Off {
		t.Errorf("with no sprints: %+v", f)
	}
	limit = 4
	if f := is(9); f.Off || f.Hours != 4 || f.Zone != "UTC" || len(taken) != 1 {
		t.Errorf("with four hours: %+v, taken over was %v", f, taken)
	}
}

// The clock is that of whoever looks at the project first, and it stays that of the project.
func TestASprintEndsByTheClockOfThePerson(t *testing.T) {
	c := aProject(t)
	for n := 1; n <= 8; n++ {
		c.did(7, n, ledger.TicketCreated, ledger.Data{})
	}
	c.did(7, 1, ledger.WorkStarted, ledger.Data{})
	in, err := time.LoadLocation("Asia/Kolkata") // half an hour beside the others
	if err != nil {
		t.Fatal(err)
	}
	s := c.agenity()
	s.Clock(in)
	c.looks(s, 8)
	s.Clock(time.UTC)
	c.looks(s, 11)
	if got := fmt.Sprint(c.said()); got != "[opened 8h0m0s [] closed 10h30m0s [] opened 10h30m0s []]" {
		t.Errorf("the log says %s", got)
	}
	is, err := s.SprintsOf(context.Background(), bakery, c.from.Add(11*time.Hour))
	if err != nil || is.Zone != "Asia/Kolkata" {
		t.Errorf("its clock: %+v, %v", is, err)
	}
}
