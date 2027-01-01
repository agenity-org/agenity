package mcpserver

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/board"
	"github.com/agenity-org/agenity/internal/delivery"
	"github.com/agenity-org/agenity/internal/runtime"
)

// The test of a ticket comes before its code, and somebody who does not build the ticket writes it (docs/adr/0072).

// byEye is how whoever writes the test of a ticket says that there can be none.
var byEye = regexp.MustCompile(`(?is)^\s*only by eye\b[\s:.,-]*(.*)$`)

// testOf is the test of a ticket, false when it has none, or goes on without one.
func (s *Server) testOf(t runtime.Ticket) (test delivery.Test, is bool) {
	if s.Rounds == nil {
		return test, false
	}
	test, is = s.Rounds.Test(t.Repo, t.Number)
	return test, is && (test.Written() || test.Red())
}

// writesTest is whether an agent writes the test of a ticket now.
func (s *Server) writesTest(name string, t runtime.Ticket) bool {
	test, is := s.testOf(t)
	return is && test.Written() && test.By == name
}

// needsTest is whether the test of a ticket comes first: a story or a bug that says when it is proven, and nobody has worked at it. One of which
// the rounds know already goes on there.
func (s *Server) needsTest(t runtime.Ticket, kind, proven string, was board.Issue) bool {
	if s.Rounds == nil {
		return false
	}
	if _, known := s.Rounds.Test(t.Repo, t.Number); known {
		return true
	}
	begun := was.Column == board.Columns[1].ID && s.rt.TicketHolders(t.Repo)[t.Number] != ""
	return proven != "" && (kind == "story" || kind == "bug") && !was.Closed && !begun && was.Column != board.Columns[2].ID && was.Column != board.Done.ID
}

// mayBuild says why an agent does not build a ticket: it has written the test of it.
func (s *Server) mayBuild(name string, t runtime.Ticket) error {
	test, is := s.testOf(t)
	if !is || test.By != name {
		return nil
	}
	does := "has written"
	if test.Written() {
		does = "writes"
	}
	return fmt.Errorf("%s %s the test of #%d, so somebody else builds it. Give it to another helper, or start one. Nothing was changed", name, does, t.Number)
}

// whoTests says to whoever gave a ticket who writes its test.
func whoTests(test delivery.Test, caller string) string {
	switch test.By {
	case "":
		return "Its test comes first, from whoever has nothing else to do. "
	case caller:
		return "You write its test first, and a message says how. "
	}
	return test.By + " writes its test first. "
}

// saysByEye notes that no test can show whether a ticket works, and nothing else of that call counts. It is false when the one that says it does
// not write the test.
func (s *Server) saysByEye(ctx context.Context, b *board.Board, t runtime.Ticket, comment string, w who) (any, *rpcErr) {
	why := byEye.FindStringSubmatch(comment)
	if why == nil || !w.agent || s.Rounds == nil || !s.Rounds.ByEye(t.Repo, t.Number, w.Name, why[1]) {
		return nil, nil
	}
	if _, err := b.Comment(ctx, t.Number, signed(comment, w)); err != nil {
		return nil, notNow(err)
	}
	s.changed(w, "ticket_changed", "a comment added: ticket #%d in %s", t.Number, t.Repo)
	return map[string]any{"number": t.Number, "did": []string{"a comment added"}, "note": "It goes to its builder without a test. End your turn."}, nil
}

// testPage is what whoever writes the test of a ticket reads first: the ticket, and not how to build it.
func (s *Server) testPage(t runtime.Ticket, issue board.Issue) string {
	head := fmt.Sprintf("This conversation is about the test of ticket #%d “%s” alone.\n", t.Number, cut(issue.Title, 200))
	if issue.Proven != "" {
		head += "\n**Proven when:** " + issue.Proven + "\n"
	}
	return head + "\n" + strings.TrimSpace(s.Rounds.HowToTest(t.Repo, t.Number)) + "\n"
}

// giveTicket gives a ticket to an agent here, unless somebody of another Agenity has it. tested: somebody else writes its test first where one
// can, and then the agent waits for that.
func (s *Server) giveTicket(agent string, t runtime.Ticket, tested bool) (test delivery.Test, waits bool, err error) {
	give := func(until time.Time) (waits bool, err error) {
		does := func() error {
			waits, err = s.rt.GiveTicketAfter(agent, t, until)
			return err
		}
		if s.projects != nil {
			err = s.projects.Keep(t.Repo, t.Number, does)
		} else {
			err = does()
		}
		return waits, err
	}
	if tested {
		return s.Rounds.TestFirst(t.Repo, t.Number, agent, give)
	}
	_, err = give(time.Time{})
	return test, false, err
}
