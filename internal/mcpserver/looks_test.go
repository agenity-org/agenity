package mcpserver

import (
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/agenity-org/agenity/internal/runtime"
)

// Which look waits, and at which one the turn ends.
func TestHowOftenAnAgentLooks(t *testing.T) {
	now := time.Date(2027, 1, 1, 9, 0, 0, 0, time.UTC)
	type at struct {
		who, turn, mark string
		after           time.Duration
		want            string
	}
	same := func(want string) at { return at{"bob", "1", "a", 2 * time.Second, want} }
	for what, all := range map[string][]at{
		"again and again":            {same(""), same(""), same("waits"), same("waits"), same("waits"), same("ends"), same("ends")}, // until somebody has tried to end it
		"five helpers once each":     {{"a", "1", "", 0, ""}, {"b", "1", "", 0, ""}, {"c", "1", "", 0, ""}, {"d", "1", "", 0, ""}, {"e", "1", "", 0, ""}},
		"ten minutes later":          {same(""), same(""), {"bob", "1", "a", 11 * time.Minute, ""}, same(""), same("waits")},
		"something is new each time": {same(""), same(""), {"bob", "1", "b", 0, ""}, {"bob", "1", "c", 0, ""}, {"bob", "1", "d", 0, ""}},
		"once in each turn":          {same(""), {"bob", "2", "a", 0, ""}, {"bob", "3", "a", 0, ""}, {"bob", "4", "a", 0, ""}},
		"once with each tool":        {same(""), same(""), {"bob read_pane", "1", "a", 0, ""}, {"bob get_peer_card", "1", "a", 0, ""}, same("waits"), {"bob read_pane", "1", "a", 0, "waits"}},
		"two in turn":                {{"a", "1", "", 0, ""}, {"b", "1", "", 0, ""}, {"a", "1", "", 0, ""}, {"b", "1", "", 0, ""}, {"a", "1", "", 0, "waits"}, {"b", "1", "", 0, "waits"}, {"a", "1", "", 0, "waits"}, {"b", "1", "", 0, "ends"}},
	} {
		t.Run(what, func(t *testing.T) {
			var l looks
			for n, one := range all {
				now = now.Add(one.after)
				got := ""
				who, with, _ := strings.Cut(one.who, " ")
				if wait, ends := l.counts("lead", who, with, runtime.Look{Turn: one.turn, Mark: one.mark}, now, asShipped); ends {
					got = "ends"
				} else if wait {
					got = "waits"
				}
				if got != one.want {
					t.Errorf("look %d at %s: %q and not %q", n+1, one.who, got, one.want)
				}
			}
		})
	}
}

// lookHouse is a lead that has given work to bob, whose screen is full.
type lookHouse struct {
	t           *testing.T
	s           *Server
	rt          *runtime.Runtime
	lead, bob   runtime.Caller
	asks, asBob agent
	base        string
}

func newLookHouse(t *testing.T) *lookHouse {
	t.Helper()
	rt := newRuntime(t)
	h := &lookHouse{t: t, rt: rt, s: New(rt)}
	h.s.looks.hold, h.s.looks.apart, h.s.looks.answers = 300*time.Millisecond, 5*time.Millisecond, 50*time.Millisecond
	h.base = serve(t, h.s)
	is := func(name string, role runtime.Role) (runtime.Caller, agent) {
		credential := start(t, rt, name, role)
		call := httptest.NewRequest("POST", "/mcp", nil)
		call.Header.Set("Authorization", "Bearer "+credential)
		by, ok := h.s.caller(call, name)
		if !ok {
			t.Fatalf("%s may not call", name)
		}
		return by.Caller, overPOST(h.base+"/mcp", credential, "")
	}
	h.lead, h.asks = is("lead", "orchestrator")
	h.bob, h.asBob = is("bob", runtime.RoleWorker)
	sess, _ := rt.Get("bob")
	for n := range 60 {
		if _, err := sess.Inject(fmt.Appendf(nil, "test %d of the shop: 41 passed, 0 failed, 12 to go\n", n)); err != nil {
			t.Fatal(err)
		}
	}
	rt.TurnBegins(h.lead)
	rt.TurnBegins(h.bob)
	rt.GaveWork(h.lead, "bob")
	return h
}

func (h *lookHouse) looks(tool string) (text string) {
	h.t.Helper()
	return ok(h.t, h.asks, tool, map[string]any{"name": "bob", "lines": 50}, nil)
}

// Whoever starts an agent reads that it hears of it, when that is so.
func TestWhatIsSaidOfAStart(t *testing.T) {
	h := newLookHouse(t)
	const promise = "end your turn: you hear it when it is done, and also when it does not begin."
	if says := h.s.startsNow(who{Caller: h.lead, agent: true}, "bob"); !strings.HasPrefix(says, "It starts, and that can take some minutes.") || !strings.HasSuffix(says, promise) {
		t.Errorf("the lead reads %q", says)
	}
	if says := h.s.startsNow(who{}, "bob"); !strings.HasPrefix(says, "It starts, and that can take some minutes.") || strings.Contains(says, "you hear it") {
		t.Errorf("the program of a person reads %q", says)
	}
}

// A lead that gives work to one helper and looks at it a hundred times in one turn.
func TestALeadThatLooksAHundredTimes(t *testing.T) {
	for _, tool := range []string{"peer_status", "read_pane", "get_peer_card", "list"} {
		t.Run(tool, func(t *testing.T) {
			h := newLookHouse(t)
			time.Sleep(200 * time.Millisecond) // the screen of bob is there
			before, beforeAgain := 0, 0        // a program gives its model all earlier answers at each step
			for range 100 {
				h.s.looks.mu.Lock()
				h.s.looks.by = nil // as if nobody counted
				h.s.looks.mu.Unlock()
				before += utf8.RuneCountInString(h.looks(tool))
				beforeAgain += before
			}
			h.s.looks.mu.Lock()
			h.s.looks.by = nil
			h.s.looks.mu.Unlock()

			sess, _ := h.rt.Get("lead")
			after, afterAgain, looked := 0, 0, 0
			var answers []string
			for range 100 {
				says := h.looks(tool)
				after, looked, answers = after+utf8.RuneCountInString(says), looked+1, append(answers, says)
				afterAgain += after
				if strings.Contains(says, "Agenity ends this turn now") {
					for limit := time.Now().Add(20 * time.Second); sess.LastOperatorWrite().IsZero() && time.Now().Before(limit); { // a model thinks for longer than that
						time.Sleep(5 * time.Millisecond)
					}
				}
				if !sess.LastOperatorWrite().IsZero() { // Esc was pressed
					break
				}
			}
			t.Logf("%s: 100 looks gave the lead %d characters, %d with what its model reads again, and now %d looks give it %d and %d", tool, before, beforeAgain, looked, after, afterAgain)
			who := "bob"
			if tool == "list" {
				who = "one of them"
			}
			nothing := "Nothing new. End your turn now: you hear it when " + who + " is done or asks."
			if looked != 6 {
				t.Fatalf("its turn ends at look %d: %q", looked, answers)
			}
			for n, says := range answers {
				if strings.Contains(says, nothing) != (n > 1) || strings.Contains(says, "Agenity ends this turn now") != (n == 5) {
					t.Errorf("look %d: %s", n+1, says)
				}
			}
			until(t, "it is counted", func() bool {
				h.s.looks.mu.Lock()
				defer h.s.looks.mu.Unlock()
				return h.s.looks.held == 4 && h.s.looks.ends == 1
			})
		})
	}
}

func until(t *testing.T, what string, is func() bool) {
	t.Helper()
	for limit := time.Now().Add(20 * time.Second); !is(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(limit) {
			t.Fatalf("not within 20 seconds: %s", what)
		}
	}
}

// A look that waits ends with the whole answer as soon as something is new, and at once when the turn of whoever looks is over.
func TestALookThatWaits(t *testing.T) {
	for what, c := range map[string]struct {
		comes func(h *lookHouse)
		says  string
	}{
		"bob ends its turn":         {func(h *lookHouse) { h.rt.EndsTurn(h.bob, "Done.") }, `"lines"`},
		"the turn of the lead ends": {func(h *lookHouse) { h.rt.EndsTurn(h.lead, "I am done.") }, "Nothing new."},
	} {
		t.Run(what, func(t *testing.T) {
			h := newLookHouse(t)
			h.s.looks.hold = time.Minute
			h.looks("read_pane")
			h.looks("read_pane")
			time.AfterFunc(100*time.Millisecond, func() { c.comes(h) })
			began := time.Now()
			if says := h.looks("read_pane"); !strings.Contains(says, c.says) {
				t.Errorf("it reads %s", says)
			}
			if took := time.Since(began); took < 90*time.Millisecond || took > 30*time.Second {
				t.Errorf("it waits for %s", took)
			}
		})
	}
}

// A person looks as often as they like, and so does an agent at itself and at what is not there.
func TestWhoLooksAsOftenAsTheyLike(t *testing.T) {
	h := newLookHouse(t)
	h.s.looks.hold = time.Minute
	for range 8 {
		if resp := h.s.toolCallDirect(nil, "read_pane", []byte(`{"name":"bob"}`), who{}); resp.Error != nil || strings.Contains(fmt.Sprint(resp.Result), "Nothing new") {
			t.Fatalf("a person reads %+v, %v", resp.Result, resp.Error)
		}
		if says := ok(t, h.asBob, "peer_status", map[string]any{"name": "bob"}, nil); strings.Contains(says, "Nothing new") {
			t.Fatalf("bob reads of itself: %s", says)
		}
		if got, err := h.asks("peer_status", map[string]any{"name": "nobody"}); err != nil || !got.IsError {
			t.Fatalf("somebody who is not there: %+v, %v", got, err)
		}
	}
}

// What a look says of one that does nothing, and of one that begins anew. Agenity itself hears of nobody, so it is promised nothing.
func TestWhatALookSaysWhenNothingIsNew(t *testing.T) {
	for want, is := range map[string]runtime.Look{
		"Nothing new. End your turn now: you hear it when bob is done or asks.":                             {Hears: true},
		"Nothing new: bob begins with ticket #12. End your turn now: you hear it when bob is done or asks.": {Hears: true, Begins: 12},
		"Nothing new, and another look shows the same. Write to bob what is to be done, or end your turn.":  {},
	} {
		if got := nothingNew("bob", is); got != want {
			t.Errorf("%+v: %s", is, got)
		}
	}
}
