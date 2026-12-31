package mcpserver

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/board"
	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/runtime"
)

// A sprint that kept less than it promised: the one who leads is asked once what is done in another way, when their step ends,
// and what they say is a ticket. A helper has nothing to do with it.
func TestTheLeadLooksBackAtASprint(t *testing.T) {
	p := proving(t, "github")
	n := p.made(nil)
	p.is(n)
	// What was before: a sprint of four hours that promised #90.
	project, ago := runtime.RepoAddress(p.h.Repo()), func(hours float64) time.Time {
		return time.Now().Add(-time.Duration(hours * float64(time.Hour)))
	}
	from := ago(5).Truncate(time.Second)
	log := someLog(t)
	for i, e := range []ledger.Event{
		{At: ago(6), Ticket: 90, Kind: ledger.TicketCreated},
		{At: ago(6), Ticket: 90, Kind: ledger.TicketSized, Data: ledger.Data{Points: 3}},
		{At: ago(6), Ticket: 90, Kind: ledger.TicketReady},
		{At: ago(5.5), Ticket: n, Kind: ledger.TicketCreated},
		{At: from, Kind: ledger.SprintOpened, Data: ledger.Data{Until: ago(1), Hours: 4, Zone: "UTC", Tickets: []int{90}, Goal: 90}},
		{At: ago(1), Kind: ledger.SprintClosed, Data: ledger.Data{Of: from}},
	} {
		e.ID, e.Learned, e.Project, e.From = fmt.Sprint("e", i), e.At, project, ledger.Own
		if err := log.Append(t.Context(), e); err != nil {
			t.Fatal(err)
		}
	}
	p.scribe = board.NewScribe(p.rt.StateDir(), log, p.rt.Holding)
	p.server.Scribe = p.scribe
	p.rt.KeepReviews(p.scribe.ToReview)
	p.rt.HoldMethod(t.Context(), board.Covers(p.rt.StateDir()))
	ends := func(who agent) string {
		t.Helper()
		ok(t, who, "said", map[string]any{"turn": "begins"}, nil)
		var said map[string]string
		ok(t, who, "said", map[string]any{"text": "It is nine."}, &said)
		return said["reason"]
	}
	if said := ends(p.hand); strings.Contains(said, "sprint") {
		t.Errorf("a helper is asked: %s", said)
	}
	if said := ends(p.lead); !strings.Contains(said, "0 of the 3 points that it promised are proven") || !strings.Contains(said, "lay the longest not begun: 4h0m0s") || !strings.Contains(said, "agenity.sprint (change)") {
		t.Errorf("the lead hears %q", said)
	}
	for range 2 {
		if said := ends(p.lead); said != "" {
			t.Errorf("once more: %s", said)
		}
	}
	var is board.Sprints
	fails(t, p.hand, "sprint", nil, "may not use agenity.sprint", "your piece does not wait for it")
	ok(t, p.lead, "sprint", nil, &is)
	if len(is.All) != 1 || is.All[0].Promise != 3 || is.All[0].Reviewed {
		t.Errorf("the lead reads %+v", is)
	}
	fails(t, p.lead, "sprint", map[string]any{"change": 4711}, "#4711 is no open ticket", "Nothing was changed")
	fails(t, p.lead, "sprint", map[string]any{"goal": 90}, "name them too")
	fails(t, p.lead, "sprint", map[string]any{"promise": []int{90}, "goal": 90}, "no sprint runs now")
	ok(t, p.lead, "sprint", map[string]any{"change": n}, &is)
	if len(is.All) != 1 || is.All[0].Change != n || !is.All[0].Reviewed {
		t.Errorf("and then %+v", is)
	}
	if which, _ := p.scribe.ToReview(p.h.Repo()); which != nil {
		t.Errorf("it still waits for the lead: %v", which)
	}
}
