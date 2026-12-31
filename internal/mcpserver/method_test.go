package mcpserver

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/board"
	"github.com/agenity-org/agenity/internal/board/boardtest"
)

// Claude Code and Codex call Agenity at the end of each turn. While something is missing they get
// the answer of a hook that keeps the agent at its work, and it stands alone in the answer.
func TestAHookKeepsAnAgentAtItsWork(t *testing.T) {
	rt := newRuntime(t)
	h := boardtest.New(t, "github")
	connect(t, rt, h, h.Token)
	base, dir := serve(t, New(rt)), inRepo(t, h.Repo()+".git")
	rt.HoldMethod(t.Context(), board.Covers(rt.StateDir()))
	lead := at(t, rt, base, "lead", "tech-lead", dir)
	git := func(args ...string) {
		t.Helper()
		if out, err := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=a", "-c", "user.email=a@example.com"}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
	}
	time.Sleep(1100 * time.Millisecond) // the second of its start does not count
	page := filepath.Join(dir, "index.html")
	if err := os.WriteFile(page, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}

	if said := ok(t, lead, "said", map[string]any{"turn": "begins"}, nil); said != "{}" {
		t.Errorf("before it hears something: %s", said)
	}
	runs := func(when string, want bool) {
		t.Helper()
		if is, _ := rt.WorksForTest("lead"); is != want {
			t.Errorf("%s its turn runs: %v", when, is)
		}
	}
	runs("once it hears something", true)
	if text := ok(t, lead, "said", map[string]any{"text": "A helper looks.", "record": "/talk.jsonl", "beside": `[{"id":"a1","type":"subagent","status":"running"}]`}, nil); text != "{}" {
		t.Errorf("RED: its helper of Claude Code still works, and it hears: %s", text)
	}
	runs("while a helper of it works", true)
	var said map[string]string
	ok(t, lead, "said", map[string]any{"text": "The page is there."}, &said)
	if len(said) != 2 || said["decision"] != "block" || !strings.Contains(said["reason"], "No ticket") || !strings.Contains(said["reason"], "in no commit") {
		t.Errorf("at the end of its step: %v", said)
	}
	runs("while it does what was missing", true)
	ok(t, lead, "write_ticket", map[string]any{"title": "A page", "points": 1, "column": "in-progress"}, nil)
	git("add", ".")
	git("commit", "-q", "-m", "A page #1")
	git("update-ref", "refs/remotes/origin/main", "HEAD") // it is sent
	if text := ok(t, lead, "said", map[string]any{"text": "Done."}, nil); text != "{}" {
		t.Errorf("after it did that: %s", text)
	}
	runs("at the end", false)
	var none map[string]any
	if err := json.Unmarshal([]byte(ok(t, lead, "said", map[string]any{"text": "It is nine."}, nil)), &none); err != nil || len(none) > 0 {
		t.Errorf("after a question: %v, %v", none, err)
	}
}
