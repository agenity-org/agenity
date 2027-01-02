package runtime

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/a2a"
	"github.com/agenity-org/agenity/internal/limits"
	"github.com/google/uuid"
)

func TestTheVersionWhoseHooksCallATool(t *testing.T) {
	for said, want := range map[string]bool{
		"2.1.357 (Claude Code)\n": true, "2.1.118 (Claude Code)": true, "2.2.0": true, "3.0.0": true,
		"2.1.117 (Claude Code)": false, "2.0.300": false, "1.9.999": false, "": false, "ready": false,
	} {
		if got := atLeast(said, callsToolsSince); got != want {
			t.Errorf("%q: %v", said, got)
		}
	}
}

// Claude Code hands over the last words of a turn where it can. An older one on the machine of the
// person gets no hook that it does not know.
func TestClaudeCodeHandsOverItsLastWords(t *testing.T) {
	r, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(r.Close)
	r.containerRuntime = &BareExecRuntime{}
	bin := t.TempDir()
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	d := &desired{id: uuid.NewString(), home: "a", start: uuid.NewString(), spec: SpawnSpec{Name: "a", AgentSlug: "claude-code"}}
	stop := func(version string) []any {
		t.Helper()
		if err := os.WriteFile(filepath.Join(bin, "claude"), []byte("#!/bin/sh\necho '"+version+"'\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		r.hooks = claudeHooks{}
		args := r.notesTalk(d, talk{start: d.start}, t.TempDir())
		if len(args) != 2 {
			t.Fatalf("%q", args)
		}
		var s struct{ Hooks map[string][]any }
		if err := json.Unmarshal([]byte(args[1]), &s); err != nil || len(s.Hooks["SessionStart"]) != 1 {
			t.Fatalf("%s: %v", args[1], err)
		}
		return s.Hooks["Stop"]
	}
	if hook := stop("2.1.100 (Claude Code)"); hook != nil {
		t.Errorf("an old one gets %v", hook)
	}
	hook, _ := json.Marshal(stop("2.1.357 (Claude Code)"))
	const want = `[{"hooks":[{"input":{"beside":"${background_tasks}","record":"${transcript_path}","text":"${last_assistant_message}"},"server":"agenity","timeout":20,"tool":"agenity.said","type":"mcp_tool"}]}]`
	if string(hook) != want {
		t.Errorf("it gets\n%s\nwant\n%s", hook, want)
	}
}

// When the model of Agenity itself gives no answer, Claude Code calls another hook, with the reason.
func TestAgenityItselfHearsThatItsModelGaveNoAnswer(t *testing.T) {
	r := &Runtime{stateDir: t.TempDir()}
	for _, itself := range []bool{true, false} {
		d := &desired{id: "a", start: "b", spec: SpawnSpec{itself: itself}}
		r.hooks = claudeHooks{can: true}
		args := strings.Join(r.notesTalk(d, talk{start: d.start}, t.TempDir()), " ")
		if has := strings.Contains(args, `"StopFailure":[{"hooks":[{"input":{"refused":"${error}","text":"${last_assistant_message}"}`); has != itself {
			t.Errorf("itself %v: %s", itself, args)
		}
	}
}

// Claude Code asks its model whether its tool servers are connected or not. Only a hook that calls a tool
// lets it wait for them, so every agent on it has one before each message, on every start: Agenity
// itself and the leads. An old one gets none that it does not know.
func TestAnAgentHearsNothingBeforeItHasItsTools(t *testing.T) {
	r := &Runtime{stateDir: t.TempDir(), containerRuntime: &BareExecRuntime{}}
	for _, itself := range []bool{true, false} {
		for _, can := range []bool{true, false} {
			d := &desired{id: "a", start: "b", spec: SpawnSpec{itself: itself}}
			r.hooks = claudeHooks{can: can, asked: time.Now()}
			args := strings.Join(r.notesTalk(d, talk{start: d.start}, t.TempDir()), " ")
			if has := strings.Contains(args, `"UserPromptSubmit":[{"hooks":[{"input":{"record":"${transcript_path}","turn":"begins"},"server":"agenity","timeout":20,"tool":"agenity.said","type":"mcp_tool"}]}]`); has != can {
				t.Errorf("itself %v, its hooks can call a tool %v: %s", itself, can, args)
			}
		}
	}
}

// While the lead changes, the person hears neither the one before it nor the next one this way.
func TestOnlyTheLeadEndsATurnWithAnAnswer(t *testing.T) {
	before, next := &desired{id: "before", wish: wish{Owes: true}, led: "next"}, &desired{id: "next", wish: wish{Owes: true}, took: &took{From: "before"}}
	r := &Runtime{desired: map[string]*desired{"before": before, "next": next}}
	for _, d := range []*desired{before, next} {
		if r.EndsTurn(Caller{ID: d.id}, "done") || !d.wish.Owes {
			t.Errorf("%s has told the person something, or does not owe it any more", d.id)
		}
	}
}

// An agent says "I begin", works, and writes the end only on its own screen. Its program says that
// the turn is over and when the agent worked last, so the person reads the end, and reads it once.
func TestThePersonReadsTheEndOfWhatWasBegun(t *testing.T) {
	type step struct {
		does string // "person", "helper", "other": it reads a message of them; "tells", "works", "ends"; "still": the helper has finished
		text string
	}
	for _, c := range []struct {
		what  string
		steps []step
		reads []string
	}{
		{"begun, and the end only on its screen", []step{{"person", ""}, {"tells", "I begin."}, {"works", ""}, {"ends", "It is there."}}, []string{"I begin.", "It is there."}},
		{"nothing told at all", []step{{"person", ""}, {"ends", "It is nine."}}, []string{"It is nine."}},
		{"told by itself", []step{{"person", ""}, {"tells", "I begin."}, {"works", ""}, {"tells", "It is there."}, {"ends", "I have told them."}}, []string{"I begin.", "It is there."}},
		{"told, and written once more", []step{{"person", ""}, {"tells", "Yes. It is there."}, {"works", ""}, {"ends", "It is there."}}, []string{"Yes. It is there."}},
		{"no last words", []step{{"person", ""}, {"tells", "I begin."}, {"works", ""}, {"ends", " "}}, []string{"I begin."}},
		{"a question is a question", []step{{"person", ""}, {"tells", "Red or blue?"}, {"works", ""}, {"ends", "I wait."}}, []string{"Red or blue?"}},
		{"and the answer to it is the next step", []step{{"person", ""}, {"tells", "Red or blue?"}, {"works", ""}, {"ends", "I wait."}, {"person", ""}, {"tells", "Blue."}, {"works", ""}, {"ends", "It is blue."}}, []string{"Red or blue?", "Blue.", "It is blue."}},
		{"what Agenity still wants of it is not for the person", []step{{"person", ""}, {"tells", "I begin."}, {"works", ""}, {"ends", "It is there."}, {"works", ""}, {"ends", "Now it has a ticket."}}, []string{"I begin.", "It is there."}},
		{"a step for another agent", []step{{"other", ""}, {"works", ""}, {"ends", "Done for you."}}, nil},
		{"also after one for the person", []step{{"person", ""}, {"tells", "I begin."}, {"works", ""}, {"ends", "It is there."}, {"other", ""}, {"works", ""}, {"ends", "Done for you."}}, []string{"I begin.", "It is there."}},
		{"the report of one that it has started", []step{{"person", ""}, {"tells", "Another one does it."}, {"works", ""}, {"tells", "It works on it."}, {"ends", ""}, {"helper", ""}, {"works", ""}, {"ends", "It is there."}}, []string{"Another one does it.", "It works on it.", "It is there."}},
		{"what that one says when all is done", []step{{"person", ""}, {"tells", "Another one does it."}, {"still", ""}, {"works", ""}, {"ends", "It is there."}, {"helper", ""}, {"works", ""}, {"ends", "Good."}}, []string{"Another one does it.", "It is there."}},
	} {
		t.Run(c.what, func(t *testing.T) {
			r, dir, _ := methodHouse(t)
			limitIs(t, r, "", limits.AgentsAsk, 1)
			joins(t, r, "helper", "worker", dir, "mine")
			joins(t, r, "other", "worker", dir, "")
			r.mu.Lock()
			r.activity["id-helper"] = &sessionActivity{created: time.Now()} // it has just begun
			r.mu.Unlock()
			for _, s := range c.steps {
				time.Sleep(2 * time.Millisecond)
				switch s.does {
				case "person":
					r.HeardPerson(the("mine"))
				case "helper", "other":
					r.Heard(the("mine"), s.does)
				case "still":
					r.mu.Lock()
					r.activity["id-helper"] = &sessionActivity{created: time.Now(), total: 9, last: time.Now().Add(-time.Minute)}
					r.mu.Unlock()
				case "tells":
					r.HumanInbox("mine", s.text)
				case "works":
					r.Worked(the("mine"), 0)
				case "ends":
					r.EndsTurn(the("mine"), s.text)
				}
			}
			var reads []string
			for _, e := range r.humanInbox {
				reads = append(reads, e.Body)
			}
			if !slices.Equal(reads, c.reads) {
				t.Errorf("they read %q, and not %q", reads, c.reads)
			}
		})
	}
}

// A program that does not say when its agent worked is asked as before: it answers what it was asked.
func TestWithoutAWordOfItsWorkOnlyAnAnswerIsOwed(t *testing.T) {
	r, _, _ := methodHouse(t)
	r.HeardPerson(the("mine"))
	r.HumanInbox("mine", "It is there.")
	if r.EndsTurn(the("mine"), "I have told them.") {
		t.Error("the person reads what was only for its own screen")
	}
}

// An agent on another computer goes on while Agenity starts again, and the person still reads the end.
func TestTheWishOfThePersonIsSaved(t *testing.T) {
	r, _, _ := methodHouse(t)
	r.HeardPerson(the("mine"))
	r.HumanInbox("mine", "I begin.")
	r.mu.Lock()
	row, err := r.rowLocked(r.desired["mine"])
	r.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	again, err := desiredOf(row)
	if err != nil {
		t.Fatal(err)
	}
	r.mu.Lock()
	r.desired["mine"] = again
	r.mu.Unlock()
	r.Worked(the("mine"), 0)
	if !r.EndsTurn(the("mine"), "It is there.") {
		t.Errorf("they do not read it: %+v", again.wish)
	}
}

// What the plugin of OpenCode hands over at the end of a turn, and what it does with the answer.
func TestThePluginOfOpenCodeHandsOverItsLastWords(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("there is no node to run it with")
	}
	plugin := filepath.Join(t.TempDir(), "index.mjs")
	write(t, plugin, openCodePlugin)
	said := func(ago time.Duration, parts ...any) map[string]any {
		return map[string]any{"type": "assistant", "content": parts, "time": map[string]any{"created": time.Now().Add(-ago).UnixMilli()}}
	}
	text, tool := func(s string) any { return map[string]any{"type": "text", "text": s} }, func(s string) any { return map[string]any{"type": "tool", "name": s} }
	asked := map[string]any{"type": "user", "text": "make a page", "time": map[string]any{"created": 1}}
	tells, all := tool("agenity_agenity_send_to_session"), []any{asked, said(90*time.Second, tool("write")), said(60*time.Second, tool("agenity_agenity_send_to_session")), said(0, text("It is"), text("there."))}
	fine := map[string]any{}
	for _, c := range []struct {
		what   string
		in     map[string]any
		text   string
		worked float64 // so many seconds ago, 0: it has not worked
		hears  string
	}{
		{"it has worked, told and written", map[string]any{"all": all, "answer": fine}, "It is\nthere.", 90, ""},
		{"it works beside what it tells", map[string]any{"all": []any{asked, said(30*time.Second, tells, tool("bash")), said(0, text("Done."))}, "answer": fine}, "Done.", 30, ""},
		{"it only answers", map[string]any{"all": []any{asked, said(0, text("It is nine."))}, "answer": fine}, "It is nine.", 0, ""},
		{"something is missing", map[string]any{"all": all, "answer": map[string]any{"decision": "block", "reason": "No ticket."}}, "It is\nthere.", 90, "No ticket."},
		{"a server runs in the background", map[string]any{"all": all, "answer": fine, "background": []any{map[string]any{"kind": "shell", "sessionID": "s1"}}}, "It is\nthere.", 90, ""},
		{"nobody is there", map[string]any{"all": all}, "It is\nthere.", 90, ""},
		{"its last words stand beside a call", map[string]any{"all": []any{asked, said(30*time.Second, text("I have told Bob."), tells), said(0, text(""))}, "answer": fine}, "I have told Bob.", 0, ""},
		{"it is such a part", map[string]any{"all": all, "answer": fine, "session": map[string]any{"parentID": "s0"}}, "", 0, ""},
	} {
		in, err := json.Marshal(c.in)
		if err != nil {
			t.Fatal(err)
		}
		cmd := exec.CommandContext(t.Context(), node, "testdata/opencode_plugin.mjs", plugin)
		cmd.Stdin, cmd.Env = bytes.NewReader(in), append(os.Environ(), "CHEPHERD_TOKEN=its-own")
		out, err := cmd.Output()
		var did struct {
			URL, Agent, Sign, Name, Hears string
			Input                         struct {
				Text   string
				Worked float64
			}
		}
		if err != nil || json.Unmarshal(out, &did) != nil {
			t.Fatalf("%s: %v, %s", c.what, err, out)
		}
		if c.text == "" {
			if did.Name != "" {
				t.Errorf("%s, and it says %s", c.what, out)
			}
			continue
		}
		if did.URL != "http://agenity/mcp" || did.Agent != "ada" || did.Sign != "Bearer its-own" || did.Name != "agenity.said" {
			t.Errorf("%s: it calls %s", c.what, out)
		}
		if did.Input.Text != c.text || did.Input.Worked < c.worked || did.Input.Worked > c.worked+20 || did.Hears != c.hears {
			t.Errorf("%s: %s", c.what, out)
		}
	}
}

// Several people write to an OpenCode in its terminal. Each answer that it has finished is handed over once, with the messages that it answers.
func TestThePluginOfOpenCodeHandsOverEachAnswer(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("there is no node to run it with")
	}
	plugin := filepath.Join(t.TempDir(), "index.mjs")
	write(t, plugin, openCodePlugin)
	soon := time.Now().Add(time.Minute).UnixMilli() // after the plugin has begun
	at := func(created int64, id string, parts ...any) any {
		return map[string]any{"type": "assistant", "id": id, "content": parts, "time": map[string]any{"created": created}}
	}
	says := func(id, words string) any { return at(soon, id, map[string]any{"type": "text", "text": words}) }
	call := map[string]any{"type": "tool", "name": "bash"}
	writes := func(id string) any {
		return map[string]any{"type": "user", "text": "\n[agenity-knock taskID=" + id + " from=operator]\n", "time": map[string]any{"created": soon}}
	}
	helper := []any{map[string]any{"kind": "subagent", "sessionID": "s1"}}
	for _, c := range []struct {
		what string
		in   map[string]any
		want string
	}{
		{"somebody writes while it answers another one", map[string]any{"all": []any{writes("m1"), says("a1", "One."), writes("m2"), says("a2", "Two.")}},
			"One. for m1, goes on|Two. for m2"},
		{"one answer for both", map[string]any{"all": []any{writes("m1"), at(soon, "a1", call), writes("m2"), says("a2", "Both.")}}, "Both. for m1 m2"},
		{"it has begun with a word to the first one", map[string]any{"all": []any{writes("m1"), at(soon, "a1", map[string]any{"type": "text", "text": "I look."}, call), writes("m2"), says("a2", "Both.")}},
			"I look. for m1, goes on|Both. for m1 m2"},
		{"a helper works", map[string]any{"all": []any{writes("m1"), says("a1", "One.")}, "background": helper}, "One. for m1, goes on"},
		{"and is done, and it says more", map[string]any{"all": []any{writes("m1"), says("a1", "One.")}, "background": helper,
			"then": map[string]any{"all": []any{writes("m1"), says("a1", "One."), says("a2", "It has found it.")}}}, "One. for m1, goes on|It has found it. for m1"},
		{"and is done, and it says nothing more", map[string]any{"all": []any{writes("m1"), says("a1", "One.")}, "background": helper, "then": map[string]any{}}, "One. for m1, goes on|"},
		{"an answer from before it was started again", map[string]any{"all": []any{writes("m1"), at(1, "a0", map[string]any{"type": "text", "text": "Old."}), writes("m2"), says("a1", "New.")}}, "New. for m2"},
	} {
		c.in["answer"] = map[string]any{}
		in, err := json.Marshal(c.in)
		ok(t, err)
		cmd := exec.CommandContext(t.Context(), node, "testdata/opencode_plugin.mjs", plugin)
		cmd.Stdin, cmd.Env = bytes.NewReader(in), append(os.Environ(), "CHEPHERD_TOKEN=its-own")
		out, err := cmd.Output()
		var did struct{ Said []Said }
		if err != nil || json.Unmarshal(out, &did) != nil {
			t.Fatalf("%s: %v, %s", c.what, err, out)
		}
		var got []string
		for _, s := range did.Said {
			one := s.Text
			if len(s.To) > 0 {
				one += " for " + strings.Join(s.To, " ")
			}
			if s.GoesOn {
				one += ", goes on"
			}
			got = append(got, one)
		}
		if is := strings.Join(got, "|"); is != c.want {
			t.Errorf("%s: it hands over %q, want %q", c.what, is, c.want)
		}
	}
}

// A program that is not spoken with hands over each answer with the messages that it answers. Two people read theirs, each once, and a message
// that another agent got is no reason to tell anybody anything.
func TestAnAnswerIsForThoseWhomItsMessagesAreOf(t *testing.T) {
	h := newWorkHouse(t)
	h.r.KnowPeople(bothPeople)
	h.helper("mine", SpawnSpec{})
	h.helper("other", SpawnSpec{})
	h.listens("mine")
	me := h.as("mine")
	writes := func(to, person string) string {
		task, err := h.d.Deliver(t.Context(), a2a.Message{Role: "user", Kind: "message", From: "operator", Person: person, Talk: "talk-" + person + to, ContextID: to,
			Parts: []a2a.Part{{Kind: "text", Text: "What is it?"}}})
		ok(t, err)
		return task.ID
	}
	ada, grace, elsewhere := writes("mine", ""), writes("mine", "p-1"), writes("other", "p-1")
	h.r.HeardPerson(me)
	h.r.AnswersTo(me, "talk-p-1mine", "p-1")
	for range 2 { // its answer is there once, also when the program hands it over again
		h.r.Says(me, Said{Text: "One.", ID: "a1", To: []string{ada}, GoesOn: true})
	}
	h.r.Says(me, Said{Text: "Two.", ID: "a2", To: []string{grace, elsewhere}, GoesOn: true})
	h.r.Says(me, Said{Text: "Both.", ID: "a3", To: []string{ada, grace}})
	h.mu.Lock()
	defer h.mu.Unlock()
	var got []string
	for _, m := range h.kept {
		got = append(got, m.Body+" in "+h.r.forYou.To(m.ID))
	}
	if want := []string{"One. in talk-mine", "Two. in talk-p-1mine", "For Ada and Grace:\n\nBoth. in talk-p-1mine"}; !slices.Equal(got, want) {
		t.Errorf("the chat has %q, want %q", got, want)
	}
}
