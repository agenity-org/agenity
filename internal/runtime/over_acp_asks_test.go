package runtime

import (
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/drive"
	"github.com/agenity-org/agenity/internal/foryou"
)

// A program that wants to delete outside of its folder waits for the person, who says yes or no to exactly that. What it may do in
// its own folder nobody is asked about, and what it does not wait for any more nobody can allow.
func TestAProgramAsksThePerson(t *testing.T) {
	h := newSpokenHouse(t)
	o := h.bob()
	failed := func() (n int) {
		for _, e := range h.events(o) {
			if e.Kind == drive.ToolEnded && !strings.Contains(string(e.Data), `"ok":true`) {
				n++
			}
		}
		return n
	}
	asked := func(path string) foryou.Item {
		t.Helper()
		var all []foryou.Item
		until(t, "the approval for "+path, func() bool {
			all = h.r.forYou.Waiting(foryou.Approval)
			return len(all) == 1 && len(all[0].Facts) == 3 && all[0].Facts[1].Text == path
		})
		return all[0]
	}
	says := func(i foryou.Item, choice string) foryou.Item {
		t.Helper()
		reply, err := i.Reply(foryou.Given{Choices: []string{choice}, Shown: i.Sign()})
		ok(t, err)
		i, took := h.r.forYou.Says(i.ID, reply, time.Now())
		if took != foryou.Counts {
			t.Fatalf("the answer: %v", took)
		}
		return i
	}

	first := h.writes("", "ask c1\nask /srv/shared/old\nsay 1")
	i := asked("/srv/shared/old")
	if i.From != "bob" || i.Over != foryou.ByAsking || i.Team != "crew" {
		t.Errorf("the approval: %+v", i)
	}
	if !o.works() {
		t.Error("it went on without the yes")
	}
	i = says(i, "Yes, delete it")
	ok(t, h.r.FollowsFrom(t.Context(), i))
	h.ended(o, first)
	if n := failed(); n != 0 {
		t.Errorf("%d calls did not work, and both were allowed", n)
	}

	second := h.writes("", "ask /srv/shared/new\nsay 1")
	ok(t, h.r.FollowsFrom(t.Context(), says(asked("/srv/shared/new"), "No")))
	h.ended(o, second)
	if n := failed(); n != 1 {
		t.Errorf("%d calls did not work, and the person has said no to one", n)
	}

	third := h.writes("", "ask /srv/shared/third\nsay 1")
	i = asked("/srv/shared/third")
	ok(t, h.r.spoken.acp.Cancel(t.Context(), o.conv))
	h.ended(o, third)
	until(t, "nobody is asked for what it does not wait for", func() bool { return len(h.r.forYou.Waiting(foryou.Approval)) == 0 })
	if i, _ = h.r.forYou.One(i.ID); i.How != foryou.Closed || i.Agreed() {
		t.Errorf("the approval of the turn that was stopped: %+v", i)
	}
	if err := h.r.answersProgram(t.Context(), i); err == nil {
		t.Error("an answer that nobody waits for counts")
	}
}
