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

var noon = time.Date(2027, 1, 10, 12, 0, 0, 0, time.UTC)

func event(id string, ticket int, kind Kind, at time.Time, d Data) Event {
	return Event{ID: id, At: at, Learned: at, Project: "shop", Ticket: ticket, Kind: kind, Data: d, From: Own}
}

func TestWhatTheLogTakes(t *testing.T) {
	for why, spoil := range map[string]func(*Event){
		"":                          func(*Event) {},
		"no event of the kind":      func(e *Event) { e.Kind = "ticket.sung" },
		"about a ticket":            func(e *Event) { e.Ticket = 0 },
		"no number of a ticket":     func(e *Event) { e.Kind, e.Ticket = LimitReached, -1 },
		"needs an id":               func(e *Event) { e.ID = "" },
		"a project":                 func(e *Event) { e.Project = "" },
		"who told it":               func(e *Event) { e.From = "" },
		"the time":                  func(e *Event) { e.At = time.Time{} },
		"from 1 to 100 points":      func(e *Event) { e.Data.Points = 101 },
		"and not -1":                func(e *Event) { e.Data.Points = -1 },
		"no type of ticket \"cat\"": func(e *Event) { e.Data.Type = "cat" },
		"not from \"nowhere\"":      func(e *Event) { e.Data.Cause = "nowhere" },
		"one word each":             func(e *Event) { e.Data.Why = "It cost 40 $ at ada@example.org" },
		"tokens are used for":       func(e *Event) { e.Kind, e.Data.Activity = TokensUsed, "lunch" },
		"less than no tokens":       func(e *Event) { e.Data.Out = -1 },
		"2, 4 or 24 hours":          func(e *Event) { e.Kind, e.Data.Hours = FlowChosen, 3 },
		"ends after it has begun":   func(e *Event) { e.Kind, e.Data.Hours, e.Data.Until = SprintOpened, 4, e.At },
		"of which sprint":           func(e *Event) { e.Kind = SprintPromised },
		"has a number and tickets":  func(e *Event) { e.Kind, e.Data = EpicDone, Data{Tickets: []int{3}} },
		"how many times as much":    func(e *Event) { e.Kind, e.Data = TicketCostly, Data{Nr: 3} },
		"what another ticket":       func(e *Event) { e.Kind, e.Data = WorkTraced, Data{CausedBy: e.Ticket} },
		"some were too many":        func(e *Event) { e.Kind, e.Data = FilesRead, Data{Tries: 2, Times: 3} },
		"the time zone":             func(e *Event) { e.Kind, e.Data.Hours, e.Data.Zone = FlowChosen, 4, "Local" },
	} {
		e := event("1", 3, TicketSized, noon, Data{Points: 5, How: "poker"})
		spoil(&e)
		if err := Check(e); (err == nil) != (why == "") || err != nil && !strings.Contains(err.Error(), why) {
			t.Errorf("%q: %v", why, err)
		}
	}
	for kind, about := range kinds {
		e := event("1", 0, kind, noon, Data{Activity: Build, Nr: 7, Times: 3, Tickets: []int{3}, Hours: 4, Until: noon.Add(time.Hour), Of: noon, Tries: 3, Version: 1, Measure: &Measure{Commit: aCommitOf('a'), Name: Doubled, State: NotGot, Why: WhyNothing}})
		if err := Check(e); (err != nil) != about {
			t.Errorf("%s without a ticket: %v", kind, err)
		}
	}
}

func TestTheLogKeepsWhatItIsTold(t *testing.T) {
	ctx := context.Background()
	store, err := sqlite.NewStore(ctx, filepath.Join(t.TempDir(), "a.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	log := Open(store.Ledger())
	e := event("a", 3, TokensUsed, noon.Add(1234*time.Nanosecond).In(time.FixedZone("", 4*3600)), Data{Activity: Rework, Calls: 2, In: 900, Cached: 100, Out: 7, Until: noon})
	e.By = By{Agent: "ada", Model: "a-model"}
	e.Learned = time.Time{} // now
	begin := time.Now()
	if err := log.Append(ctx, e); err != nil {
		t.Fatal(err)
	}
	read := func(since time.Time) []Event {
		t.Helper()
		all, err := log.Read(ctx, "shop", since)
		if err != nil {
			t.Fatal(err)
		}
		return all
	}
	all := read(time.Time{})
	if len(all) != 1 || all[0].Learned.Before(begin.Add(-time.Second)) || time.Since(all[0].Learned) > time.Minute {
		t.Fatalf("what was learned now: %+v", all)
	}
	first := all[0]
	e.At, e.Learned = noon.Add(time.Microsecond), first.Learned
	if !reflect.DeepEqual(first, e) {
		t.Errorf("it comes back as\n%+v and not as\n%+v", first, e)
	}

	// A second time, and one beside it that the log does not take: nothing changes.
	again := e
	again.Data.In, again.Learned = 5000, time.Time{}
	if err := log.Append(ctx, again); err != nil {
		t.Fatal(err)
	}
	if err := log.Append(ctx, event("b", 3, WorkStarted, noon, Data{}), event("c", 0, WorkStarted, noon, Data{})); err == nil {
		t.Error("a start of no ticket was taken")
	}
	if all = read(time.Time{}); len(all) != 1 || !reflect.DeepEqual(all[0], first) {
		t.Errorf("after the same event a second time, and a wrong one: %+v", all)
	}
	if all = read(first.Learned.Add(time.Microsecond)); len(all) != 0 {
		t.Errorf("what is known already is told as new: %+v", all)
	}
	if err := log.Append(ctx); err != nil {
		t.Errorf("nothing to add: %v", err)
	}
}

func TestAnEventOfAServerHasOneID(t *testing.T) {
	id := ServerID("github.com/ada/shop", "issue", 7, "closed", 12345)
	if len(id) != 34 || id != ServerID("github.com/ada/shop", "issue", 7, "closed", int64(12345)) {
		t.Errorf("the same event has another id: %s", id)
	}
	for _, other := range []string{
		ServerID("github.com/ada/shop2", "issue", 7, "closed", 12345),
		ServerID("github.com/ada/shop", "issue", 71, "closed", 2345),
		ServerID("github.com/ada/shop", "issue", 7, "closed"),
	} {
		if other == id {
			t.Errorf("two events have the id %s", id)
		}
	}
	if NewID() == NewID() {
		t.Error("two events of our own have one id")
	}
}
