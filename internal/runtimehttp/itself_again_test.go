package runtimehttp

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/forge/forgetest"
	"github.com/agenity-org/agenity/internal/runtime"
)

// next is the Agenity after this one. The first daemon of a household keeps no agents.
func (h *aboveAll) next() {
	h.t.Helper()
	h.comeBack()
	h.above = above{h.person}
	ctx, stop := context.WithCancel(h.t.Context())
	hooks := h.person.itsHooks(ctx)
	hooks.Runs = func(string) (string, string, bool) { return "sovereign-shell", "", true }
	rt, ended := h.rt, make(chan struct{})
	go func() { defer close(ended); rt.KeepItself(ctx, hooks) }()
	h.t.Cleanup(func() { stop(); <-ended; _ = rt.Stop(runtime.Itself) })
}

// Agenity itself was answering the person when the program ended, as at each update. The next one
// hears the question once, and answers it. Until now the person waited for nothing. What was
// answered is not heard again, and what was passed on is not passed on a second time.
func TestAQuestionToAgenityOutlivesARestart(t *testing.T) {
	h := newAboveAll(t)
	h.next()
	h.adds("ann", "shop")

	h.writesTo(runtime.Itself, "what is with the socks")
	h.hears("[the person] what is with the socks")
	h.writesTo(runtime.Itself, "and what is with the hats")
	h.rt.HumanInbox(runtime.Itself, "[note] My model rests."+runtime.ForNow+"Quick.") // that is no answer
	h.next()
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
		_, err := h.above.PassOn(t.Context(), "ann", "Sell gloves.", nil, nil, false)
		h.works("the word of the person", err)
		h.next()
		const left = "Agenity (failure): I was started again before I could answer you. Before that I had given something to ann. Please say once more what is still open."
		eventually(t, "the person reads what was done", func() bool { return h.rt.HasItself() && slices.Contains(h.chat(runtime.Itself), left) })
		if open := h.person.cutOff(t.Context(), time.Now()); len(open) > 0 || h.rt.ItselfWorks("") {
			t.Errorf("busy %v: it hears once more what was passed on: %+v %q", busy, open, h.typed())
		}
		if waits, _ := h.person.points.waiting(h.rt.StateDir(), h.person.whoIs); len(waits) > 0 != busy {
			t.Errorf("busy %v: for the end of the step wait %v", busy, waits)
		}
	}
}

// Something that the person said earlier still waits for the end of ann's step, and what they say next
// waits behind it. So she has both, and Agenity does not hear the second one again after a restart:
// it would pass that on once more.
func TestWhatWaitsBehindSomethingElseIsNotPassedOnTwice(t *testing.T) {
	h := newAboveAll(t)
	h.next()
	h.adds("ann", "shop")
	h.person.steps = func() map[string]bool { return map[string]bool{"ann": true} }
	passes := func(said string) {
		t.Helper()
		h.writesTo(runtime.Itself, said)
		h.hears(said)
		_, err := h.above.PassOn(t.Context(), "ann", said, nil, nil, false)
		h.works("the word of the person", err)
	}
	passes("sell socks too")
	h.ends("She gets it when her step ends.")
	passes("order 100 gloves")
	h.next()
	eventually(t, "the person reads what was done", func() bool {
		return h.rt.HasItself() && slices.ContainsFunc(h.chat(runtime.Itself), func(line string) bool { return strings.Contains(line, "Before that I had given something to ann.") })
	})
	if text := h.typed(); strings.Contains(text, "gloves") {
		t.Errorf("Agenity hears it once more: %q", text)
	}
}

// The repository of a new project is made, and it has no lead yet when Agenity ends: here the lead
// cannot clone it. The next Agenity begins the same project in that repository, and makes no second
// one. Another project gets its own.
func TestAProjectThatWasBegunHalfGoesOnInItsRepository(t *testing.T) {
	forgetest.Needs(t, "github")
	h := newAboveAll(t)
	h.next()
	var made []string
	var host *httptest.Server
	host = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/api/v3/user/repos" && r.Method == http.MethodPost:
			var asked struct{ Name string }
			_ = json.NewDecoder(r.Body).Decode(&asked)
			made = append(made, asked.Name)
			w.WriteHeader(http.StatusCreated)
			fmt.Fprintf(w, `{"name":%q,"full_name":"ada/%s","clone_url":"%s/ada/%s.git"}`, asked.Name, asked.Name, host.URL, asked.Name)
		case strings.HasPrefix(r.URL.Path, "/api/v3/"):
			fmt.Fprint(w, `{"id":7,"login":"ada"}`)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(host.Close)
	if rec := saveAccount(t, h.person, "github", host.URL, leak); rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	begins := func(name string, want ...string) {
		t.Helper()
		_, err := h.above.newProject(t.Context(), runtime.Choice{Program: "sovereign-shell"}, runtime.NewProject{Name: name, Goal: "sell " + name})
		h.cannot(name, "the lead of ada/"+strings.ToLower(name)+" does not start", err)
		if !slices.Equal(made, want) {
			t.Errorf("the repositories %q were made, want %q", made, want)
		}
	}
	begins("Hats", "hats")
	h.next()
	begins("hats", "hats")
	begins("Gloves", "hats", "gloves")

	dir, nobody := h.rt.StateDir(), func(string) bool { return false }
	half, ok := h.person.begun.find(dir, h.rt.DefaultGitAccount(false, ""), "gloves", "", nobody)
	if !ok || half.FullName != "ada/gloves" {
		t.Fatalf("it knows %+v, %v", half, ok)
	}
	if _, ok := h.person.begun.find(dir, half.Account, "gloves", "", func(name string) bool { return name == "gloves" }); ok {
		t.Error("a project that has its lead is begun half")
	}
	if _, ok := h.person.begun.find(dir, half.Account, "gloves", "p-2", nobody); ok {
		t.Error("somebody else who wants a project of this name gets the repository of the first person")
	}
	half.At = half.At.Add(-2 * time.Hour)
	h.person.begun.keep(dir, half)
	if _, ok := h.person.begun.find(dir, half.Account, "gloves", "", nobody); ok {
		t.Error("what was begun hours ago still counts")
	}
}
