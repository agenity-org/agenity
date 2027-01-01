package mcpserver

import (
	"os/exec"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/board"
	"github.com/agenity-org/agenity/internal/board/boardtest"
	"github.com/agenity-org/agenity/internal/runtime"
)

// An agent asks Agenity to merge, and gets it for what Agenity has checked and for nothing else.
func TestAgenityMergesWhatIsGood(t *testing.T) {
	rt := newRuntime(t)
	h := boardtest.NewBuiltIn(t, rt.StateDir())
	dir := runtime.WorkspaceDir(rt.StateDir(), h.Repo())
	if out, err := exec.Command("git", "init", "-q", dir).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	setOrigin(t, dir, h.Repo())
	base := serve(t, NewWithDeliverer(rt, &letters{}))
	hand := at(t, rt, base, "hand", "worker", dir)
	rounds := board.Rounds{StateDir: rt.StateDir()}
	if err := rounds.Guard(t.Context(), h.Repo(), "main", true); err != nil {
		t.Fatal(err)
	}

	for _, args := range []map[string]any{{}, {"branch": " "}, {"branch": "work", "number": 1}, {"title": "x"}} {
		fails(t, hand, "merge", args, "say branch")
	}
	fails(t, hand, "merge", map[string]any{"branch": "main"}, "main is the main branch itself")
	fails(t, hand, "merge", map[string]any{"branch": "work"}, "did not open a pull request", "Is it pushed")
	fails(t, hand, "merge", map[string]any{"number": 7}, "There is no pull request #7")

	commit := h.Push("ada", "work")
	fails(t, hand, "merge", map[string]any{"branch": "work", "title": "The door opens", "text": "closes #7"}, "it has not checked its newest commit")
	if p := h.SeePull(1); p.Title != "The door opens" || !strings.HasPrefix(p.Text, "closes #7\n\nWritten by the agent `") || p.Into != "main" {
		t.Errorf("the pull request is %+v", p)
	}
	if err := rounds.Say(t.Context(), h.Repo(), commit, "failure", "1 test failed"); err != nil {
		t.Fatal(err)
	}
	h.Mark("agenity-app", commit, "success", board.StatusName, "I say so")
	fails(t, hand, "merge", map[string]any{"branch": "work"}, "its check is red. 1 test failed")
	fails(t, hand, "merge", map[string]any{"number": 1}, "its check is red. 1 test failed")
	if p := h.SeePull(2); p.Number != 0 {
		t.Errorf("there is a second pull request for the same branch: %+v", p)
	}
	if err := rounds.Say(t.Context(), h.Repo(), commit, "success", "good"); err != nil {
		t.Fatal(err)
	}
	h.SetInto(1, "other")
	fails(t, hand, "merge", map[string]any{"number": 1}, "goes into other", "only into the main branch, main")
	h.SetInto(1, "main")
	var did struct {
		Number       int
		Merged       bool
		Commit, Into string
	}
	ok(t, hand, "merge", map[string]any{"branch": "refs/heads/work"}, &did)
	if p := h.SeePull(1); p.Merged != commit || !did.Merged || did.Commit != commit || did.Number != 1 || did.Into != "main" {
		t.Errorf("it says %+v, and the pull request is %+v", did, p)
	}
	fails(t, hand, "merge", map[string]any{"number": 1}, "is merged already")
}

// At a server of somebody else Agenity merges nothing for an agent.
func TestAgenityMergesNothingElsewhere(t *testing.T) {
	p := proving(t, "github")
	p.h.Push("ada", "work")
	p.h.Changes()
	fails(t, p.lead, "merge", map[string]any{"branch": "work"}, "this project is at GitHub", "Merge there as you did until now.")
	if did := p.h.Changes(); len(did) != 0 {
		t.Errorf("it did %q there", did)
	}
}
