package mcpserver

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/board/boardtest"
	"github.com/agenity-org/agenity/internal/delivery"
	"github.com/agenity-org/agenity/internal/runtime"
)

// notDone says no to one ticket.
type notDone struct {
	Rounds
	ticket int
	asked  int
}

func (n *notDone) MayClose(_ context.Context, _ string, ticket int) string {
	n.asked++
	if ticket == n.ticket {
		return "Ticket #1 is not done: the round of feat/x (9f3c1ab0) is red at check: main.go:3: no."
	}
	return ""
}

func (n *notDone) MayBegin(string, int, string) (string, string) { return "", "" }

// halts holds one ticket until somebody lets it go on.
type halts struct {
	Rounds
	of    string // "" for none
	words []string
	no    error
}

func (n *halts) MayClose(context.Context, string, int) string  { return "" }
func (n *halts) Test(string, int) (delivery.Test, bool)        { return delivery.Test{}, false }
func (n *halts) MayBegin(string, int, string) (string, string) { return "", "" }

func (n *halts) GoesOn(_ context.Context, _, of, by string, person bool, why, to string) error {
	if of != n.of {
		return delivery.ErrGoes
	}
	n.words = append(n.words, fmt.Sprintf("%s %v %q %q", by, person, why, to))
	return n.no
}

// A lead lets a ticket go on that stands still, with a reason or by giving it to somebody else. No other agent does.
func TestALeadLetsATicketGoOn(t *testing.T) {
	h := boardtest.New(t, "github")
	still, other := h.Add(boardtest.Issue{Title: "still"}), h.Add(boardtest.Issue{Title: "other"})
	rt := newRuntime(t)
	connect(t, rt, h, h.Token)
	s := New(rt)
	repo := inRepo(t, h.Repo()+".git")
	url := serve(t, s)
	lead := at(t, rt, url, "lead", "tech-lead", repo)
	ben := at(t, rt, url, "ben", "worker", repo)
	is := &halts{of: strconv.Itoa(still.Number)}
	s.Rounds = is

	fails(t, ben, "write_ticket", map[string]any{"number": still.Number, "go_on": "I know now"}, "says how a ticket goes on")
	fails(t, lead, "write_ticket", map[string]any{"title": "new", "go_on": "x"}, "needs its number")
	fails(t, lead, "write_ticket", map[string]any{"number": other.Number, "go_on": "x"}, "does not stand still")
	if len(is.words) != 0 {
		t.Fatalf("%q", is.words)
	}
	ok(t, lead, "write_ticket", map[string]any{"number": still.Number, "go_on": "the library is another one"}, nil)
	ok(t, lead, "write_ticket", map[string]any{"number": still.Number, "agent": "ben"}, nil)
	ok(t, lead, "write_ticket", map[string]any{"number": other.Number, "agent": "ben"}, nil) // it does not stand still
	if want := []string{`lead false "the library is another one" ""`, `lead false "" "ben"`}; !slices.Equal(is.words, want) {
		t.Errorf("%q", is.words)
	}
	is.no = errors.New("Only the person lets ticket #1 go on now.")
	fails(t, lead, "write_ticket", map[string]any{"number": still.Number, "go_on": "once more"}, "Only the person")
	var answer struct{ Note string }
	ok(t, lead, "write_ticket", map[string]any{"number": still.Number, "agent": "lead"}, &answer) // it has the ticket, and hears that this alone does not do it
	if !strings.Contains(answer.Note, "Only the person") {
		t.Errorf("%q", answer.Note)
	}
}

// shuts holds what names a place, and says that place for all else.
type shuts struct {
	halts
	asked []string
}

func (n *shuts) MayBegin(_ string, ticket int, text string) (no, hint string) {
	n.asked = append(n.asked, fmt.Sprint(ticket, " ", text))
	if strings.Contains(text, "internal/door") {
		return "It is about internal/door, and nothing new begins there.", ""
	}
	return "", "Nothing new begins at internal/door."
}

func (n *shuts) TestFirst(_ string, _ int, _ string, give func(time.Time) (bool, error)) (delivery.Test, bool, error) {
	waits, err := give(time.Time{})
	return delivery.Test{}, waits, err
}

// Where too much was done again no agent begins with something new. What has begun goes on, and the person begins what they want.
func TestNoAgentBeginsWhereNothingNewBegins(t *testing.T) {
	p := proving(t, "github")
	is := &shuts{}
	p.server.Rounds = is
	var made struct {
		Number int
		Note   string
	}
	text := "**Proven when:** the bell of internal/door/bell.go rings."
	for _, args := range []map[string]any{{"agent": "hand"}, {"column": "in-progress"}} {
		args["title"], args["text"] = "A bell", text
		fails(t, p.lead, "write_ticket", args, "nothing new begins there. So it was not made. Make it without agent and without column")
	}
	if all := p.h.Titles(); len(all) != 0 {
		t.Fatalf("%q", all)
	}
	asked := len(is.asked)
	ok(t, p.lead, "write_ticket", map[string]any{"title": "A bell", "text": text}, &made)
	ok(t, p.lead, "write_ticket", map[string]any{"number": made.Number, "points": 2, "comment": "It can wait."}, nil)
	if len(is.asked) != asked {
		t.Errorf("nobody begins, and it is asked: %q", is.asked[asked:])
	}
	n := made.Number
	fails(t, p.lead, "write_ticket", map[string]any{"number": n, "agent": "hand", "title": "A loud bell"}, "nothing new begins there. Nothing was changed")
	fails(t, p.lead, "write_ticket", map[string]any{"number": n, "column": "in-progress"}, "nothing new begins there. Nothing was changed")
	if got := p.h.See(n); got.Title != "A bell" || len(p.rt.TicketHolders(runtime.RepoAddress(p.h.Repo()))) != 0 {
		t.Errorf("something was changed all the same: %+v", got)
	}
	// It is about something else now, or it was begun before.
	ok(t, p.lead, "write_ticket", map[string]any{"number": n, "text": "**Proven when:** a bell rings.", "agent": "hand", "column": "in-progress"}, &made)
	if !strings.Contains(made.Note, "Nothing new begins at internal/door.") {
		t.Errorf("%q", made.Note)
	}
	asked = len(is.asked)
	ok(t, p.lead, "write_ticket", map[string]any{"number": n, "text": text + " Loud.", "agent": "eyes"}, nil)
	if len(is.asked) != asked {
		t.Errorf("it has begun, and it is asked: %q", is.asked[asked:])
	}
}

func TestATicketWithARedRoundIsNotDoneByTheWordOfAnAgent(t *testing.T) {
	h := boardtest.New(t, "github")
	red, green := h.Add(boardtest.Issue{Title: "red"}), h.Add(boardtest.Issue{Title: "green"})
	rt := newRuntime(t)
	connect(t, rt, h, h.Token)
	s := New(rt)
	lead := at(t, rt, serve(t, s), "lead", "tech-lead", inRepo(t, h.Repo()+".git"))
	checks := &notDone{ticket: red.Number}
	s.Rounds = checks

	for _, args := range []map[string]any{{"closed": true}, {"column": "completed"}, {"closed": true, "comment": "all fine", "column": "uat"}} {
		args["number"] = red.Number
		fails(t, lead, "write_ticket", args, "Ticket #1 is not done", "red at check")
	}
	if is := h.See(red.Number); is.Closed || len(is.Comments) != 0 || len(is.Labels) != 0 {
		t.Errorf("something was changed all the same: %+v", is)
	}
	// All else goes on, and a ticket without a red round is closed.
	asked := checks.asked
	ok(t, lead, "write_ticket", map[string]any{"number": red.Number, "column": "in-progress", "comment": "at it"}, nil)
	if checks.asked != asked {
		t.Error("the rounds are asked for what closes nothing")
	}
	ok(t, lead, "write_ticket", map[string]any{"number": green.Number, "closed": true, "column": "completed"}, nil)
	if !h.See(green.Number).Closed {
		t.Error("a ticket without a red round stays open")
	}
	s.Rounds = nil
	ok(t, lead, "write_ticket", map[string]any{"number": red.Number, "closed": true}, nil)
}
