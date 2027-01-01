package mcpserver

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/delivery"
	"github.com/agenity-org/agenity/internal/runtime"
)

// firsts are rounds with a test for each ticket that is given.
type firsts struct {
	Rounds
	test  delivery.Test
	given map[int]string // to whom
	eye   string
}

func (f *firsts) MayClose(context.Context, string, int) string { return "" }

func (f *firsts) MayBegin(string, int, string) (string, string) { return "", "" }

func (f *firsts) GoesOn(context.Context, string, string, string, bool, string, string) error {
	return delivery.ErrGoes
}

func (f *firsts) TestFirst(_ string, ticket int, builder string, give func(time.Time) (bool, error)) (delivery.Test, bool, error) {
	waits, err := give(time.Now().Add(20 * time.Minute))
	if f.given[ticket] = builder; !waits {
		return delivery.Test{}, false, err
	}
	return f.test, true, err
}

func (f *firsts) Test(_ string, ticket int) (delivery.Test, bool) {
	_, is := f.given[ticket]
	return f.test, is
}

func (f *firsts) HowToTest(_ string, ticket int) string {
	return fmt.Sprintf("You write the test of ticket #%d.", ticket)
}

func (f *firsts) ByEye(_ string, _ int, agent, why string) bool {
	if f.test.By != agent || !f.test.Written() {
		return false
	}
	f.eye, f.test.State = why, "none"
	return true
}

// Whoever gives a ticket hears who writes its test, and nobody builds what it has written the test of (docs/adr/0072).
func TestSomebodyElseWritesTheTestOfATicket(t *testing.T) {
	p := proving(t, "github")
	f := &firsts{test: delivery.Test{By: "eyes"}, given: map[int]string{}}
	p.server.Rounds = f
	_ = os.Remove(filepath.Join(p.dir, "credential"))
	ok(t, p.lead, "spawn", map[string]any{"name": "maker", "agent": "telling"}, nil)
	t.Cleanup(func() { _ = p.rt.Stop("maker") })

	gives := func(more map[string]any, to string) (number int, note string) {
		t.Helper()
		more["agent"] = ""
		number = p.made(more)
		var got struct{ Note string }
		ok(t, p.lead, "write_ticket", map[string]any{"number": number, "agent": to}, &got)
		return number, got.Note
	}
	n, note := gives(map[string]any{"type": "bug"}, "maker")
	if want := fmt.Sprintf("eyes writes its test first. maker begins with #%d by itself when Agenity has seen that one red, in 20 minutes at the latest. No message is needed.", n); f.given[n] != "maker" || !strings.Contains(note, want) {
		t.Errorf("%q is not in %q", want, note)
	}
	for _, more := range []map[string]any{{"type": "chore"}, {"type": "document"}, {"proven_when": ""}} {
		if n, note := gives(more, "maker"); f.given[n] != "" || strings.Contains(note, "test") {
			t.Errorf("%v: %q", more, note)
		}
	}
	for by, want := range map[string]string{"lead": "You write its test first, and a message says how. ", "": "Its test comes first, from whoever has nothing else to do. "} {
		f.test.By = by
		if _, note := gives(map[string]any{}, "maker"); !strings.Contains(note, want) {
			t.Errorf("%q is not in %q", want, note)
		}
	}

	f.test.By = "eyes"
	it := runtime.Ticket{Repo: p.h.Repo(), Number: n}
	page := p.server.Page(t.Context(), "eyes", it, "")
	for _, want := range []string{fmt.Sprintf("#%d “The door opens”", n), "**Proven when:** a person walks through\n", fmt.Sprintf("You write the test of ticket #%d.", n), "> Now it does not."} {
		if !strings.Contains(page, want) {
			t.Errorf("%q is not on the page of the one that writes: %q", want, page)
		}
	}
	if strings.Contains(page, "column uat") || strings.Contains(page, "Begin with it now") {
		t.Errorf("it is asked to build: %q", page)
	}
	if page := p.server.Page(t.Context(), "maker", it, ""); strings.Contains(page, "the test") || !strings.Contains(page, "column uat") {
		t.Errorf("the page of its builder while nothing is there: %q", page)
	}

	fails(t, p.lead, "write_ticket", map[string]any{"number": n, "agent": "eyes"}, fmt.Sprintf("eyes writes the test of #%d, so somebody else builds it. Give it to another helper, or start one. Nothing was changed", n))
	fails(t, p.eyes, "write_ticket", map[string]any{"number": n, "comment": "I like it"}, "was not given to it")
	var got struct{ Note string }
	ok(t, p.eyes, "write_ticket", map[string]any{"number": n, "comment": "Only by eye: it is about a colour", "title": "Mine"}, &got)
	if f.eye != "it is about a colour" || !strings.Contains(got.Note, "without a test") {
		t.Errorf("%q, and it hears %q", f.eye, got.Note)
	}
	var is struct {
		Ticket   struct{ Title string }
		Comments []struct{ Text string }
	}
	if ok(t, p.lead, "ticket", map[string]any{"number": n}, &is); is.Ticket.Title != "The door opens" || len(is.Comments) != 1 || !strings.Contains(is.Comments[0].Text, "Only by eye: it is about a colour") {
		t.Errorf("the ticket: %+v", is)
	}
	fails(t, p.eyes, "write_ticket", map[string]any{"number": n, "comment": "Only by eye: once more"}, "was not given to it")

	f.test = delivery.Test{By: "eyes", State: "red", Branch: fmt.Sprintf("test-%d", n), Commit: "9f3c1ab09f3c1ab0", Files: []string{"door_test.go"}, Names: []string{"TestDoor in door_test.go"}}
	page = p.server.Page(t.Context(), "maker", it, "")
	for _, want := range []string{"eyes has written the test of ticket", "TestDoor in door_test.go", fmt.Sprintf("git switch test-%d\n", n), "column uat"} {
		if !strings.Contains(page, want) {
			t.Errorf("%q is not on the page of its builder: %q", want, page)
		}
	}
	fails(t, p.lead, "write_ticket", map[string]any{"number": n, "agent": "eyes"}, "eyes has written the test of")
}
