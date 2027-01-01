package runtime

import (
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/register"
)

// waits gives an agent a ticket whose test is written first.
func (h *anewHouse) waits(name string, number int, atMost time.Duration) bool {
	h.t.Helper()
	held, err := h.r.GiveTicketAfter(name, Ticket{thePage, number}, time.Now().Add(atMost))
	ok(h.t, err)
	return held
}

// Until its test is there an agent does not begin with its ticket, also not after a restart. What the lead writes to it meanwhile comes after
// the page, and what a person writes does not wait.
func TestATicketWaitsForItsTest(t *testing.T) {
	for _, kind := range bothKinds {
		t.Run(kind, func(t *testing.T) {
			h := newAnewHouse(t)
			name := h.one(kind)
			h.gives(name, 7)
			h.works("lead", name, "Take #7.\nsay 1")
			h.r.HandedIn(name, 7, false)
			if !h.waits(name, 12, time.Hour) {
				t.Fatal("it does not wait")
			}
			talk := h.talk(name)
			h.says("lead", name, "Look at the door as well, pear.\nsay 1", false)
			h.stays(name, talk, "the test is not written")
			if got := h.r.NextOf(name); got != 0 {
				t.Errorf("it is about to begin with #%d", got)
			}
			h.again("killed")
			until(t, "it is back", func() bool { return h.wanted(name).state == stateRuns })
			h.stays(name, h.talk(name), "the test is not written after a restart either")
			if len(h.with(name, "pear")) != 0 {
				t.Error("it went into the conversation before")
			}
			if !h.waits(name, 12, time.Minute) { // the lead writes the ticket once more
				t.Error("it waits no more")
			}
			if !h.r.TestIsThere(name, Ticket{thePage, 12}) {
				t.Error("it did not wait")
			}
			h.pages(name, 12)
			until(t, "it has both", func() bool {
				h.r.lookAtShifts(time.Now())
				all := h.with(name, "Your ticket is #12.")
				return len(all) == 1 && len(all[0]) == 2 && strings.Contains(all[0][1], "pear")
			})
			if h.r.TestIsThere(name, Ticket{thePage, 12}) {
				t.Error("it has begun, and waits")
			}
		})
	}
}

// Who waits, and who goes on as ever.
func TestWhoWaitsForATest(t *testing.T) {
	h := newAnewHouse(t)
	ann := h.one("ann on Claude Code")
	if !h.waits(ann, 12, 500*time.Millisecond) { // it has done nothing yet
		t.Error("a new helper does not wait")
	}
	h.pages(ann, 12) // nobody has written it
	h.over(ann, h.reads(ann))
	h.settles(ann)
	h.r.HandedIn(ann, 12, false)

	// What needs no test comes first.
	h.waits(ann, 13, time.Hour)
	h.gives(ann, 14)
	h.begins(ann, 14)
	h.settles(ann)
	h.r.HandedIn(ann, 14, false)
	h.stays(ann, h.talk(ann), "#13 waits")

	// Somebody closes it.
	h.r.nobodyWaitsFor(Ticket{thePage, 13})
	if d := h.wanted(ann); len(d.about.Next) != 0 {
		t.Errorf("it waits for %+v", d.about.Next)
	}

	// A person writes to it while it waits.
	h.waits(ann, 15, time.Hour)
	talk := h.talk(ann)
	h.works("operator", ann, "How does it look?\nsay 1")
	h.stays(ann, talk, "a person talks with it")
	if h.waits(ann, 16, time.Hour) {
		t.Error("it waits while a person talks with it")
	}

	bob := h.one("bob on OpenCode")
	h.says("lead", bob, "Take #20.\nwait 300ms\nsay 1", false)
	until(t, "it works", func() bool { return !h.wanted(bob).work.Turn.IsZero() })
	if h.waits(bob, 20, time.Hour) {
		t.Error("it works at it, and waits")
	}
	if h.waits("lead", 21, time.Hour) {
		t.Error("the lead waits")
	}
}

// An idle agent writes the test of another one's ticket in a conversation of its own. Nobody hears how that ends, its tokens belong to that
// ticket, and its own next ticket comes after it.
func TestWhoWritesATest(t *testing.T) {
	h := newHeardHouse(t)
	ann, bob := h.one("ann on Claude Code"), h.one("bob on OpenCode")
	twelve := Ticket{thePage, 12}
	h.waits(ann, 12, time.Hour)
	h.r.GaveWork(h.as("lead"), ann)
	until(t, "bob has started, and can write it", func() bool { by, _ := h.r.WhoTests(ann, twelve, nil); return by == bob })
	if by, busy := h.r.WhoTests(ann, twelve, []string{bob}); by != "" || busy {
		t.Errorf("%q writes it, %v", by, busy)
	}
	h.turn("lead", bob, "Look around.\nsay 1", "lead")
	if !h.r.WritesTest(bob, twelve) || !h.r.WritesTest(bob, twelve) {
		t.Fatal("it does not begin anew")
	}
	h.gives(bob, 14)
	h.pages(bob, 12)
	if works, over := h.r.HowTest(bob, twelve); !works || over {
		t.Errorf("it works %v, and is done %v", works, over)
	}
	h.r.CountModel(ModelCall{Model: register.Model{ID: "big"}, agent: h.info(bob).AgentID}, Spent{In: 100, Out: 1, USD: 1})
	h.over(bob, h.reads(bob))
	until(t, "its turn is over", func() bool { works, over := h.r.HowTest(bob, twelve); return works && over })
	h.r.BookUse()
	if all := strings.Join(h.log.has(), "\n"); !strings.Contains(all, "#12 tokens by bob on big: proof 1 100 0 1") {
		t.Errorf("the log has %s", all)
	}
	h.hear("lead", 0)
	if d := h.wanted(bob); !d.about.Test || d.about.Ticket != twelve || len(d.tickets) != 1 {
		t.Errorf("it is at %+v, and has %v", d.about, d.tickets)
	}
	h.settles(bob)
	h.stays(bob, h.talk(bob), "nobody has seen the test")
	h.r.EndsTest(bob, twelve)
	h.begins(bob, 14)
	if works, _ := h.r.HowTest(bob, twelve); works {
		t.Error("it writes the test still")
	}
	if d := h.wanted(bob); d.about.Test {
		t.Error("it writes the test of its own ticket")
	}
	h.hear("lead", 1, "- bob: It has ended its turn and wrote you nothing. Ticket #14 is not handed in.")
}

// Two that wait for their tests write each other's. One that has a ticket in its hands does not, and it is one to wait for.
func TestTwoThatWaitWriteEachOthersTests(t *testing.T) {
	h := newAnewHouse(t)
	ann, bob := h.one("ann on Claude Code"), h.one("bob on OpenCode")
	h.waits(ann, 12, time.Hour)
	h.waits(bob, 13, time.Hour)
	for _, c := range []struct {
		by, of string
		n      int
	}{{bob, ann, 12}, {ann, bob, 13}} {
		if by, _ := h.r.WhoTests(c.of, Ticket{thePage, c.n}, nil); by != c.by {
			t.Errorf("%q writes the test of #%d", by, c.n)
		}
		h.r.WritesTest(c.by, Ticket{thePage, c.n})
	}
	if by, busy := h.r.WhoTests(ann, Ticket{thePage, 12}, nil); by != "" || !busy {
		t.Errorf("%q has two, %v", by, busy)
	}
	h.pages(bob, 12)
	h.over(bob, h.reads(bob))
	h.settles(bob)
	h.r.EndsTest(bob, Ticket{thePage, 12})
	h.stays(bob, h.talk(bob), "its own test is not there")
	h.r.TestIsThere(bob, Ticket{thePage, 13})
	h.begins(bob, 13)

	// A person gives them the very ticket whose test they write, or are to write.
	h.gives(ann, 13)
	if a := h.wanted(ann).about; a.Ticket.Number != 13 || a.Test || a.In || len(a.Next) != 1 {
		t.Errorf("it is at %+v", a)
	}
	h.r.WritesTest(bob, Ticket{thePage, 15})
	h.gives(bob, 15)
	if a := h.wanted(bob).about; len(a.Next) != 1 || a.Next[0] != (nextOne{Ticket: Ticket{thePage, 15}}) {
		t.Errorf("it is at %+v", a)
	}
}
