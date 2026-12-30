package runtimehttp

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/runtime"
)

// Agenity itself was answering the person when the program ended, as at each update. The next one
// hears the question once, and answers it. Until now the person waited for nothing. What was
// answered is not heard again, and what was passed on is not passed on a second time.
func TestAQuestionToAgenityOutlivesARestart(t *testing.T) {
	h := newAboveAll(t)
	next := func() {
		t.Helper()
		h.comeBack()
		h.above = above{h.person}
		ctx, stop := context.WithCancel(t.Context())
		hooks := h.person.itsHooks(ctx)
		hooks.Runs = func(string) (string, string, bool) { return "sovereign-shell", "", true }
		rt, ended := h.rt, make(chan struct{})
		go func() { defer close(ended); rt.KeepItself(ctx, hooks) }()
		t.Cleanup(func() { stop(); <-ended; _ = rt.Stop(runtime.Itself) })
	}
	next() // the first daemon of a household keeps no agents
	h.adds("ann", "shop")

	h.writesTo(runtime.Itself, "what is with the socks")
	h.hears("[the person] what is with the socks")
	h.writesTo(runtime.Itself, "and what is with the hats")
	h.rt.HumanInbox(runtime.Itself, "[note] My model rests."+runtime.ForNow+"Quick.") // that is no answer
	next()
	h.hears("[the person] what is with the socks")
	h.hears("and what is with the hats")
	if n := strings.Count(h.typed(), "what is with the socks"); n != 1 {
		t.Errorf("it hears it %d times: %q", n, h.typed())
	}
	h.ends("Both are done.")
	if open := h.person.cutOff(t.Context(), time.Now()); len(open) > 0 {
		t.Errorf("what is answered is heard again: %+v", open)
	}

	// The lead has it already, or gets it when its step ends.
	for _, busy := range []bool{false, true} {
		h.person.steps = func() map[string]bool { return map[string]bool{"ann": busy} }
		h.writesTo(runtime.Itself, "sell gloves too")
		if open := h.person.cutOff(t.Context(), time.Now()); len(open) != 1 || open[0].Text != "sell gloves too" || time.Since(open[0].At) > time.Minute {
			t.Errorf("before anything is passed on it hears %+v", open)
		}
		if open := h.person.cutOff(t.Context(), time.Now().Add(2*time.Hour)); len(open) > 0 {
			t.Errorf("hours later it hears %+v", open)
		}
		eventually(t, "Agenity answers", func() bool { return h.rt.ItselfWorks("") })
		_, err := h.above.PassOn(t.Context(), "ann", "Sell gloves.", nil, false)
		h.works("the word of the person", err)
		next()
		const left = "Agenity (failure): I was started again before I could answer you. Before that I had given something to ann. Please say once more what is still open."
		eventually(t, "the person reads what was done", func() bool { return h.rt.HasItself() && slices.Contains(h.chat(runtime.Itself), left) })
		if open := h.person.cutOff(t.Context(), time.Now()); len(open) > 0 || h.rt.ItselfWorks("") {
			t.Errorf("busy %v: it hears once more what was passed on: %+v %q", busy, open, h.typed())
		}
		if waits, _ := h.person.points.waiting(h.rt.StateDir()); len(waits) > 0 != busy {
			t.Errorf("busy %v: for the end of the step wait %v", busy, waits)
		}
	}
}
