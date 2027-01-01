package runtime

import (
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/register"
)

// carries gives an agent its roles.
func (h *anewHouse) carries(name string, roles ...string) {
	h.r.mu.Lock()
	defer h.r.mu.Unlock()
	h.r.wantedLocked(name).spec.Carries = roles
}

func nobodyNot(string) bool { return false }

// The one whose work it is reads in a conversation of its own, and once more after a new push. Its tokens count as reading at that ticket,
// nobody hears how its turn ends, and its own next ticket comes after it.
func TestWhoReadsASecondTime(t *testing.T) {
	h := newHeardHouse(t)
	ann, bob := h.one("ann on Claude Code"), h.one("bob on OpenCode")
	twelve := Ticket{thePage, 12}
	h.gives(ann, 12)
	if by, busy, person := h.r.WhoReads(ann, thePage, "", nobodyNot); by != "" || busy || person {
		t.Errorf("without a reviewer %q reads it, %v, %v", by, busy, person)
	}
	h.carries(bob, "code-reviewer")
	until(t, "bob has started, and can read it", func() bool { by, _, _ := h.r.WhoReads(ann, thePage, "", nobodyNot); return by == bob })
	asked := make(chan string, 1)
	go func() { // whoever knows who has written at it looks at the agents for that
		by, _, _ := h.r.WhoReads(ann, thePage, "", func(name string) bool { _, there := h.r.Standing(name); return !there })
		asked <- by
	}()
	select {
	case by := <-asked:
		if by != bob {
			t.Errorf("%q reads it", by)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("it waits for itself")
	}
	if by, busy, _ := h.r.WhoReads(ann, thePage, "", func(name string) bool { return name == bob }); by != "" || busy {
		t.Errorf("%q reads it, %v, although bob has written at it", by, busy)
	}
	h.turn("lead", bob, "Look around.\nsay 1", "lead")
	for range 2 {
		if anew, may := h.r.Reads(bob, twelve); !anew || !may {
			t.Fatal("it does not begin anew")
		}
	}
	h.gives(bob, 14)
	h.pages(bob, 12)
	if works, over := h.r.HowReads(bob, twelve); !works || over || !h.r.ReadsNow(bob, twelve) {
		t.Errorf("it works %v, and is done %v", works, over)
	}
	h.r.CountModel(ModelCall{Model: register.Model{ID: "big"}, agent: h.info(bob).AgentID}, Spent{In: 100, Out: 1, USD: 1})
	h.over(bob, h.reads(bob))
	until(t, "its turn is over", func() bool { works, over := h.r.HowReads(bob, twelve); return works && over })
	h.r.BookUse()
	if all := strings.Join(h.log.has(), "\n"); !strings.Contains(all, "#12 tokens by bob on big: review 1 100 0 1") {
		t.Errorf("the log has %s", all)
	}
	h.hear("lead", 0)
	h.settles(bob)
	h.stays(bob, h.talk(bob), "nobody knows what it says")
	h.r.EndsRead(bob, twelve, false)
	h.begins(bob, 14)
	if d := h.wanted(bob); d.about.Reads || h.r.ReadsNow(bob, twelve) {
		t.Errorf("it reads its own ticket: %+v", d.about)
	}
	if by, busy, _ := h.r.WhoReads(ann, thePage, bob, nobodyNot); by != "" || !busy {
		t.Errorf("%q reads the next one, %v, and has a ticket in its hands", by, busy)
	}

	// After a new push the same one reads it once more, and that begins anew too.
	h.settles(bob)
	h.r.HandedIn(bob, 14, false)
	talk := h.talk(bob)
	if anew, may := h.r.Reads(bob, twelve); !anew || !may {
		t.Fatal("it does not read it once more")
	}
	h.pages(bob, 12)
	if h.talk(bob) == talk || !h.r.ReadsNow(bob, twelve) {
		t.Errorf("it reads it in the conversation before: %+v", h.wanted(bob).about)
	}
}

// Those that a person has started have nobody above them. The lead of their project is theirs here, and without one they read for each other.
func TestWhoReadsForOneOfAPerson(t *testing.T) {
	h := newAnewHouse(t)
	for _, name := range []string{"ann", "dora"} {
		h.helper(name, SpawnSpec{ByPerson: true})
	}
	twelve := Ticket{thePage, 12}
	if got := h.r.LeadsReading("ann"); got != "lead" || h.r.LeadOf("ann") != "" {
		t.Errorf("%q leads it", got)
	}
	h.carries("dora", "code-reviewer")
	until(t, "dora can read it", func() bool { by, _, _ := h.r.WhoReads("ann", thePage, "", nobodyNot); return by == "dora" })
	if may, started := h.r.MayRead("dora", "ann", twelve, time.Now().Add(-time.Hour)); !may || started {
		t.Errorf("one of the same project: %v, and was started for it: %v", may, started)
	}
	h.r.mu.Lock()
	h.r.wantedLocked("lead").stopped = true
	h.r.mu.Unlock()
	if got := h.r.LeadsReading("ann"); got != "" {
		t.Errorf("%q leads it, and is stopped", got)
	}
	if by, _, _ := h.r.WhoReads("ann", thePage, "", nobodyNot); by != "dora" {
		t.Errorf("without a lead %q reads it", by)
	}
}

// One that the lead has started for it reads it in the conversation that it has, and ends with its answer. One that has got something else since
// stays, and so does one that was there before.
func TestOneThatWasStartedToRead(t *testing.T) {
	h := newAnewHouse(t)
	ann, asked := h.one("ann on Claude Code"), time.Now()
	twelve := Ticket{thePage, 12}
	h.gives(ann, 12)
	dora := h.one("dora on Claude Code")
	if may, _ := h.r.MayRead(dora, ann, twelve, asked); may {
		t.Error("it is not its work, and it may")
	}
	h.carries(dora, "code-reviewer")
	if may, started := h.r.MayRead(dora, ann, twelve, time.Now()); !may || started {
		t.Errorf("one that was there before: %v, %v", may, started)
	}
	if may, _ := h.r.MayRead(dora, ann, Ticket{"https://git.example.org/other/shop", 12}, asked); may {
		t.Error("it works in another repository")
	}
	if may, started := h.r.MayRead(dora, ann, twelve, asked); !may || !started || !h.r.ReadsNow(dora, twelve) {
		t.Errorf("it was started for it: %v, %v, %+v", may, started, h.wanted(dora).about)
	}
	h.r.EndsRead(dora, twelve, true)
	until(t, "it ends", func() bool { _, there := h.r.Standing(dora); return !there })

	eve := h.one("eve on Claude Code")
	h.carries(eve, "code-reviewer")
	h.r.MayRead(eve, ann, twelve, asked)
	h.gives(eve, 15)
	h.r.EndsRead(eve, twelve, true)
	if _, there := h.r.Standing(eve); !there {
		t.Error("it has a ticket, and was ended")
	}
	if may, _ := h.r.MayRead("lead", ann, twelve, asked); may {
		t.Error("there is a reviewer, so it is not the lead's work")
	}
	h.carries(eve)
	if may, started := h.r.MayRead("lead", ann, twelve, asked); !may || started {
		t.Errorf("the lead has what nobody else has: %v, %v", may, started)
	}
}
