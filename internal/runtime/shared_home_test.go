package runtime

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/ptyhost/agentcatalog"
)

const ownText = "# My own instructions\n\nWritten by hand. Agenity and chepherd are named here.\n"

func sharedHomeRuntime(t *testing.T) (*Runtime, string) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("CHEPHERD_FORCE_BAREEXEC", "1")
	r, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return r, home
}

func write(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// survives says whether a file with exactly this text is at path or beside it.
func survives(t *testing.T, path, body string) bool {
	t.Helper()
	near, _ := filepath.Glob(path + "*")
	for _, p := range near {
		if b, err := os.ReadFile(p); err == nil && string(b) == body {
			return true
		}
	}
	return false
}

// No agent type loses a file the person has in their home: not the general
// instructions, not the instructions of a tool, not its settings.
func TestSharedHomeKeepsEveryOwnFile(t *testing.T) {
	own := map[string]string{
		filepath.Join(".claude", "CLAUDE.md"):                 ownText,
		filepath.Join(".gemini", "GEMINI.md"):                 ownText,
		filepath.Join(".gemini", "settings.json"):             `{"theme":"mine"}`,
		filepath.Join(".qwen", "QWEN.md"):                     ownText,
		filepath.Join(".qwen", "settings.json"):               `{"theme":"mine"}`,
		filepath.Join(".config", "opencode", "AGENTS.md"):     ownText,
		filepath.Join(".config", "opencode", "opencode.json"): `{"theme":"mine"}`,
		filepath.Join(".copilot", "copilot-instructions.md"):  ownText,
		filepath.Join(".copilot", "mcp-config.json"):          `{"mcpServers":{"mine":{}}}`,
	}
	for _, a := range agentcatalog.Builtin {
		t.Run(a.Slug, func(t *testing.T) {
			r, home := sharedHomeRuntime(t)
			for rel, body := range own {
				write(t, filepath.Join(home, rel), body)
			}
			spec := SpawnSpec{Name: "a1", AgentSlug: a.Slug, Team: "team-x", Role: "worker"}
			for range 2 { // the start, and a change in the team
				r.writeBriefing(spec, home, nil)
				r.writeFlavorMCPConfig(spec, home)
			}
			for rel, body := range own {
				if !survives(t, filepath.Join(home, rel), body) {
					t.Errorf("%s: the person's own %s is gone", a.Slug, rel)
				}
			}
			if b, _ := os.ReadFile(filepath.Join(home, ".claude", "CLAUDE.md")); string(b) != ownText {
				t.Errorf("%s: ~/.claude/CLAUDE.md was changed", a.Slug)
			}
		})
	}
}

// claude-code still gets its briefing, on its command line, together with the
// prompt a caller asked for, and the home has no new CLAUDE.md.
func TestSharedHomeClaudeGetsItsBriefingAsAnArgument(t *testing.T) {
	r, home := sharedHomeRuntime(t)
	bin := t.TempDir()
	write(t, filepath.Join(bin, "claude"), "#!/bin/sh\nfor a in \"$@\"; do printf '%s\\n' \"$a\"; done > \"$HOME/args\"\nsleep 30\n")
	if err := os.Chmod(filepath.Join(bin, "claude"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat("/usr/bin/claude"); err == nil {
		t.Skip("a real claude is installed at the catalog's path")
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	write(t, filepath.Join(home, ".claude", ".credentials.json"), `{"claudeAiOauth":{"accessToken":"x","expiresAt":4102444800000}}`)
	if _, _, err := r.Spawn(SpawnSpec{Name: "a1", AgentSlug: "claude-code", Team: "team-x", Role: "worker", Cwd: t.TempDir(), SystemPrompt: "OWN PROMPT"}); err != nil {
		t.Fatalf("spawn: %v", err)
	}
	defer func() { _ = r.Stop("a1") }()

	var args string
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		if b, _ := os.ReadFile(filepath.Join(home, "args")); strings.Contains(string(b), "at spawn time") {
			args = string(b)
			break
		}
	}
	for _, want := range []string{"**Team**: `team-x`", "OWN PROMPT", "does not change"} {
		if !strings.Contains(args, want) {
			t.Errorf("claude was started without %q", want)
		}
	}
	if n := strings.Count(args, "--append-system-prompt"); n != 1 {
		t.Errorf("--append-system-prompt given %d times, want 1: the last one would win", n)
	}
	if strings.Contains(args, "REGENERATED") {
		t.Error("the briefing says that a file is rewritten, and none is")
	}
	if _, err := os.Stat(filepath.Join(home, ".claude", "CLAUDE.md")); !os.IsNotExist(err) {
		t.Error("~/.claude/CLAUDE.md was written")
	}
}

// A briefing that an earlier version left in the home is set aside, and a
// person's file that only quotes one is not.
func TestSharedHomeSetsAsideAnOldBriefing(t *testing.T) {
	old := renderAgentClaudeMD(SpawnSpec{Name: "old", AgentSlug: "claude-code", Team: "t", Role: "worker"}, nil)
	for name, c := range map[string]struct {
		body  string
		stays bool
	}{
		"generated": {old, false},
		"quoted":    {ownText + old, true},
		"extended":  {old + "\n" + ownText, true},
		"own":       {ownText, true},
	} {
		t.Run(name, func(t *testing.T) {
			home := t.TempDir()
			path := filepath.Join(home, ".claude", "CLAUDE.md")
			write(t, path, c.body)
			setAsideOldBriefing(home)
			if _, err := os.Stat(path); (err == nil) != c.stays {
				t.Errorf("file stays: %v, want %v", err == nil, c.stays)
			}
			if !survives(t, path, c.body) {
				t.Error("the text is gone")
			}
		})
	}
}
