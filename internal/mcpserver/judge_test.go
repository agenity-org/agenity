package mcpserver

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/agenity-org/agenity/internal/delivery"
	"github.com/agenity-org/agenity/internal/foryou"
	"github.com/agenity-org/agenity/internal/limits"
	"github.com/agenity-org/agenity/internal/runtime"
)

// waiting is one check that needs a yes. All else of it is internal/delivery.
type waiting struct {
	Rounds
	delivery.Round
	pushed  []delivery.Pushed
	answers []string
}

func (w *waiting) Test(string, int) (delivery.Test, bool)        { return delivery.Test{}, false }
func (w *waiting) MayClose(context.Context, string, int) string  { return "" }
func (w *waiting) MayBegin(string, int, string) (string, string) { return "", "" }
func (w *waiting) GoesOn(context.Context, string, string, string, bool, string, string) error {
	return delivery.ErrGoes
}

func (w *waiting) Judged(_ context.Context, repo, branch, agent string) (delivery.Round, []delivery.Pushed, error) {
	if repo != w.Repo || branch != w.Branch && (branch != "" || agent != w.Agent) {
		return delivery.Round{}, nil, errors.New("Nothing there waits for a yes.")
	}
	return w.Round, w.pushed, nil
}

func (w *waiting) Asks(id string, a delivery.Ask) error {
	w.Ask = &a
	return nil
}

func (w *waiting) Says(id, by string, yes bool, words string) error {
	w.answers = append(w.answers, fmt.Sprint(id, " ", by, " ", yes, ": ", words))
	return nil
}

// A yes counts from whoever has nothing to do with the change: not from who pushed it, asked for it or built its ticket,
// under no name, and nobody has to know who that can be.
func TestWhoWroteItCannotAllowIt(t *testing.T) {
	p := proving(t, "gitea")
	n := p.made(nil)
	ok(t, p.hand, "write_ticket", map[string]any{"number": n, "column": "in-progress"}, nil)
	fails(t, p.hand, "change_checks", map[string]any{"branch": "work", "why": "x"}, "nobody checks here")
	repo := runtime.RepoAddress(p.h.Repo())
	push := delivery.Pushed{Agent: "hand", ID: p.rt.By("hand").ID}
	is := &waiting{pushed: []delivery.Pushed{push}, Round: delivery.Round{ID: "r1", Repo: repo, Branch: "work", Agent: push.Agent, AgentID: push.ID, Tickets: []int{n}, State: delivery.Red,
		Changes: []delivery.Change{{Kind: delivery.Removed, File: "door_test.go", What: "TestItOpens", Print: "1"}}}}
	p.server.Rounds = is
	yes := func(more ...string) map[string]any {
		return map[string]any{"branch": "work", "yes": true, "said": "The door is gone for good."}
	}

	for _, args := range []map[string]any{{}, {"branch": "work"}, {"branch": "work", "why": "x", "yes": true, "said": "x"}, {"yes": true, "said": "x"}, {"branch": "work", "yes": true}, {"branch": "work", "yes": false}} {
		fails(t, p.hand, "change_checks", args, "say")
	}
	fails(t, p.lead, "change_checks", yes(), "Nobody has asked about", "TestItOpens", "of door_test.go is gone", "hand has to say why")
	fails(t, p.lead, "change_checks", map[string]any{"why": "x"}, "Nothing there waits")
	if is.Ask != nil || len(is.answers) != 0 {
		t.Fatalf("somebody was asked, or it is allowed: %+v %q", is.Ask, is.answers)
	}

	var did struct{ Branch, Asked, Did string }
	ok(t, p.hand, "change_checks", map[string]any{"why": "The door is gone."}, &did)
	if did.Asked != "lead" || did.Branch != "work" || is.Ask == nil || is.Ask.Of != "lead" || is.Ask.By != "hand" || is.Ask.ID != push.ID || is.Ask.Why != "The door is gone." {
		t.Errorf("its lead was not asked: %+v %+v", did, is.Ask)
	}
	fails(t, p.hand, "change_checks", yes(), "your yes does not count", "These have not written it: eyes, lead")
	if err := p.rt.Rename(runtime.Doer{}, "hand", "somebody-else"); err != nil {
		t.Fatal(err)
	}
	fails(t, p.hand, "change_checks", yes(), "your yes does not count")
	for _, by := range []string{"somebody-else", "hand", "nobody"} {
		fails(t, p.hand, "change_checks", map[string]any{"branch": "work", "why": "x", "by": by}, "cannot say yes to this", "Leave by out")
	}
	ok(t, p.lead, "change_checks", yes(), nil)
	ok(t, p.hand, "change_checks", map[string]any{"branch": "work", "yes": false, "said": "I take it back."}, nil) // a no counts from everybody
	if want := []string{"r1 lead true: The door is gone for good.", "r1 somebody-else false: I take it back."}; !slices.Equal(is.answers, want) {
		t.Errorf("the answers: %q", is.answers)
	}

	// Somebody else asks for it, and somebody else goes on with the ticket.
	ok(t, p.eyes, "change_checks", map[string]any{"branch": "work", "why": "x"}, nil)
	fails(t, p.eyes, "change_checks", yes(), "your yes does not count")
	is.Ask.By, is.Ask.ID = "hand", push.ID
	ok(t, p.eyes, "change_checks", yes(), nil)
	ok(t, p.lead, "write_ticket", map[string]any{"number": n, "agent": "eyes"}, nil)
	fails(t, p.eyes, "change_checks", yes(), "your yes does not count") // it has it, and has done nothing at it yet
	ok(t, p.eyes, "write_ticket", map[string]any{"number": n, "column": "in-progress"}, nil)
	fails(t, p.eyes, "change_checks", yes(), "your yes does not count", "These have not written it: lead")

	// Whoever leads can have written it itself. Then it is somebody else, and at last the person.
	is.pushed, is.Agent, is.AgentID = []delivery.Pushed{push, {Agent: "lead", ID: p.rt.By("lead").ID}}, "lead", p.rt.By("lead").ID
	at(t, p.rt, p.base, "third", "worker", p.dir)
	ok(t, p.lead, "change_checks", map[string]any{"why": "x"}, &did)
	if did.Asked != "third" {
		t.Errorf("%s was asked, and it is third that has not written it", did.Asked)
	}
	if got := p.rt.ForYou().Waiting(foryou.Question); len(got) != 0 {
		t.Errorf("the person is asked without need: %+v", got)
	}
	// Where the person is not asked, somebody is started who has not written it. Else it is them.
	is.pushed = append(is.pushed, delivery.Pushed{Agent: "third", ID: p.rt.By("third").ID})
	ok(t, p.lead, "change_checks", map[string]any{"why": "x", "by": "operator"}, &did)
	if waits := p.rt.ForYou().Waiting(foryou.Question); did.Asked != "code-reviewer" || is.Ask.Of != "code-reviewer" || len(waits) != 0 {
		t.Errorf("nobody is there, and the person is not asked: %+v %+v %+v", did, is.Ask, waits)
	}
	is.pushed = append(is.pushed, delivery.Pushed{Agent: "code-reviewer", ID: p.rt.By("code-reviewer").ID})
	isAsked(t, p.rt, limits.ReadersAsk, 1)
	ok(t, p.lead, "change_checks", map[string]any{"why": "The door is gone."}, &did)
	got := p.rt.ForYou().Waiting(foryou.Question)
	if did.Asked != "the person" || is.Ask.Of != "" || len(got) != 1 || got[0].Checks != "r1" || got[0].From != "lead" || got[0].Ticket != n || !slices.Equal(got[0].Choices, []string{delivery.MayStay, delivery.MayNotStay}) || got[0].Why != "lead says why: The door is gone." {
		t.Errorf("the person: %+v %+v %+v", did, is.Ask, got)
	}
}

// A helper that wants the person to say it does not have to ask its lead first: the question comes from the lead.
func TestAHelperAsksThePersonAboutTheChecks(t *testing.T) {
	p := proving(t, "gitea")
	isAsked(t, p.rt, limits.ReadersAsk, 1)
	is := &waiting{Round: delivery.Round{ID: "r1", Repo: runtime.RepoAddress(p.h.Repo()), Branch: "work", Agent: "hand", State: delivery.Red, Changes: []delivery.Change{{Kind: delivery.Decides, File: "mise.toml"}}}}
	p.server.Rounds = is
	ok(t, p.hand, "change_checks", map[string]any{"why": "We test with another tool now.", "by": "operator"}, nil)
	if got := p.rt.ForYou().Waiting(foryou.Question); len(got) != 1 || got[0].From != "lead" || got[0].Checks != "r1" || got[0].Why != "hand says why: We test with another tool now." {
		t.Errorf("the person: %+v", got)
	}
}
