package runtime

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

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
	const want = `[{"hooks":[{"input":{"text":"${last_assistant_message}"},"server":"agenity","timeout":20,"tool":"agenity.said","type":"mcp_tool"}]}]`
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
			if has := strings.Contains(args, `"UserPromptSubmit":[{"hooks":[{"input":{"turn":"begins"},"server":"agenity","timeout":20,"tool":"agenity.said","type":"mcp_tool"}]}]`); has != can {
				t.Errorf("itself %v, its hooks can call a tool %v: %s", itself, can, args)
			}
		}
	}
}

// While the lead changes, the person hears neither the one before it nor the next one this way.
func TestOnlyTheLeadEndsATurnWithAnAnswer(t *testing.T) {
	before, next := &desired{id: "before", owes: true, led: "next"}, &desired{id: "next", owes: true, took: &took{From: "before"}}
	r := &Runtime{desired: map[string]*desired{"before": before, "next": next}}
	for _, d := range []*desired{before, next} {
		if r.EndsTurn(Caller{ID: d.id}, "done") || !d.owes {
			t.Errorf("%s has told the person something, or does not owe it any more", d.id)
		}
	}
}
