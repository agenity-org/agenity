package runtime

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/ptyhost/agentcatalog"
	"github.com/agenity-org/agenity/internal/register"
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
	t.Cleanup(r.Close) // it still writes about the teams there, and the folder goes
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
	for _, slug := range agentcatalog.AllSlugs() {
		t.Run(slug, func(t *testing.T) {
			r, home := sharedHomeRuntime(t)
			for rel, body := range own {
				write(t, filepath.Join(home, rel), body)
			}
			spec := SpawnSpec{Name: "a1", AgentSlug: slug, Team: "team-x", Role: "worker"}
			if slug == register.Codex {
				spec.claudeHome = t.TempDir() // see settleCodex
			}
			for range 2 { // the start, and a change in the team
				r.writeBriefing(spec, home, nil)
				r.writeFlavorMCPConfig(spec, home)
			}
			for rel, body := range own {
				if strings.HasSuffix(rel, ".json") {
					if !strings.Contains(mustRead(t, filepath.Join(home, rel)), "mine") {
						t.Errorf("%s: the person's settings in %s are gone", slug, rel)
					}
					continue
				}
				if !survives(t, filepath.Join(home, rel), body) {
					t.Errorf("%s: the person's own %s is gone", slug, rel)
				}
			}
			if b, _ := os.ReadFile(filepath.Join(home, ".claude", "CLAUDE.md")); string(b) != ownText {
				t.Errorf("%s: ~/.claude/CLAUDE.md was changed", slug)
			}
		})
	}
}

// claude-code still gets its briefing, on its command line, together with the
// prompt a caller asked for, and the home has no new CLAUDE.md.
func TestSharedHomeClaudeGetsItsBriefingAsAnArgument(t *testing.T) {
	r, home := sharedHomeRuntime(t)
	bin := t.TempDir()
	write(t, filepath.Join(bin, "claude"), asClaude+"for a in \"$@\"; do printf '%s\\n' \"$a\"; done > \"$HOME/args\"\nsleep 30\n")
	if err := os.Chmod(filepath.Join(bin, "claude"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat("/usr/bin/claude"); err == nil {
		t.Skip("a real claude is installed at the catalog's path")
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	write(t, filepath.Join(home, ".claude", ".credentials.json"), `{"claudeAiOauth":{"accessToken":"x","expiresAt":4102444800000}}`)
	if _, _, err := r.Spawn(SpawnSpec{Name: "a1", AgentSlug: "claude-code", Team: "team-x", Role: "worker", Cwd: t.TempDir(), SystemPrompt: "OWN PROMPT", Carries: []string{"finance-manager"}}); err != nil {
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
	for _, want := range []string{"**Team**: `team-x`", "OWN PROMPT", "does not change", "### skill: token-economy", "**Finance Manager**"} {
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
		"generated":    {old, false},
		"quoted":       {ownText + old, true},
		"extended":     {old + "\n" + ownText, true},
		"rules inside": {strings.Replace(old, "## The others", "## 🛑 HARD RULE\n\nMine.\n\n## The others", 1), true},
		"own":          {ownText, true},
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

// What a person, or the agent's program, changes later stays too: other settings
// in the same file, a setting of ours they changed and text in a copy beside it.
func TestSharedHomeKeepsLaterChanges(t *testing.T) {
	r, home := sharedHomeRuntime(t)
	settings := filepath.Join(home, ".gemini", "settings.json")
	text := filepath.Join(home, ".gemini", "GEMINI.md")
	start := func(name string) {
		spec := SpawnSpec{Name: name, AgentSlug: "gemini-cli", Team: "team-x", Role: "worker"}
		r.writeBriefing(spec, home, nil)
		r.writeFlavorMCPConfig(spec, home)
	}
	kept := func(of string) int {
		m, _ := filepath.Glob(of + ".before-agenity-*")
		return len(m)
	}
	start("a1")
	start("a2") // another agent: other names in both files, and nothing of a person
	if n := kept(settings) + kept(text); n != 0 {
		t.Fatalf("%d copies of our own files", n)
	}

	write(t, settings, strings.Replace(mustRead(t, settings), "{", `{"theme":"mine","big":9007199254740993,`, 1))
	start("a1")
	if got := mustRead(t, settings); !strings.Contains(got, `"theme": "mine"`) || !strings.Contains(got, "9007199254740993") {
		t.Errorf("settings.json lost what was added:\n%s", got)
	}
	if n := kept(settings); n != 0 {
		t.Errorf("%d copies of settings that lost nothing", n)
	}

	changed := strings.Replace(mustRead(t, settings), "gemini-3.1-flash-lite", "my-own-model", 1)
	write(t, settings, changed)
	extended := mustRead(t, text) + "\nAlways answer in Turkish.\n"
	write(t, text, extended)
	start("a1")
	start("a1")
	if !survives(t, settings, changed) || kept(settings) != 1 {
		t.Errorf("the changed model is not in the one copy (%d)", kept(settings))
	}
	if !survives(t, text, extended) || kept(text) != 1 {
		t.Errorf("the text added to GEMINI.md is not in the one copy (%d)", kept(text))
	}
}

// A person's own settings that already name our tool server are theirs.
func TestSharedHomeKeepsSettingsThatNameOurServer(t *testing.T) {
	r, home := sharedHomeRuntime(t)
	path := filepath.Join(home, ".gemini", "settings.json")
	own := `{"theme":"mine","mcpServers":{"agenity":{"command":"/my/own"}}}`
	write(t, path, own)
	r.writeFlavorMCPConfig(SpawnSpec{Name: "a1", AgentSlug: "gemini-cli", Team: "t", Role: "worker"}, home)
	if !survives(t, path, own) {
		t.Errorf("no copy of the person's settings; the file is now %s", mustRead(t, path))
	}
}

// The person's settings may hold secrets: their rights stay, and a comment that
// cannot be merged is in a copy.
func TestSharedHomeKeepsRightsAndComments(t *testing.T) {
	r, home := sharedHomeRuntime(t)
	path := filepath.Join(home, ".gemini", "settings.json")
	own := "{\"token\":\"mine\"}\n// why this is here\n"
	write(t, path, own)
	if err := os.Chmod(path, 0o600); err != nil {
		t.Fatal(err)
	}
	r.writeFlavorMCPConfig(SpawnSpec{Name: "a1", AgentSlug: "gemini-cli", Team: "t", Role: "worker"}, home)
	if !survives(t, path, own) {
		t.Error("the comment is gone")
	}
	near, _ := filepath.Glob(path + "*")
	for _, p := range near {
		if fi, _ := os.Stat(p); fi.Mode().Perm() != 0o600 {
			t.Errorf("%s has the rights %o", filepath.Base(p), fi.Mode().Perm())
		}
	}
	fresh := filepath.Join(home, ".qwen", "settings.json")
	r.writeFlavorMCPConfig(SpawnSpec{Name: "a2", AgentSlug: "qwen-code", Team: "t", Role: "worker"}, home)
	if fi, err := os.Stat(fresh); err != nil || fi.Mode().Perm() != 0o600 {
		t.Errorf("a new settings file: %v %v", fi, err)
	}
}

// Agents that start together lose no settings and make no needless copies.
func TestSharedHomeStartsTogether(t *testing.T) {
	r, home := sharedHomeRuntime(t)
	path := filepath.Join(home, ".gemini", "settings.json")
	write(t, path, `{"theme":"mine"}`)
	var wg sync.WaitGroup
	for n := range 16 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			spec := SpawnSpec{Name: fmt.Sprintf("a%d", n), AgentSlug: "gemini-cli", Team: "t", Role: "worker"}
			r.writeFlavorMCPConfig(spec, home)
			r.writeBriefing(spec, home, nil)
		}()
	}
	wg.Wait()
	if got := mustRead(t, path); !strings.Contains(got, `"theme": "mine"`) || !strings.Contains(got, "mcpServers") {
		t.Errorf("settings.json is now %s", got)
	}
	if near, _ := filepath.Glob(filepath.Join(home, ".gemini", "*before-agenity*")); len(near) != 0 {
		t.Errorf("needless copies: %v", near)
	}
}

// An entry that an earlier version wrote under the old name goes, whether this
// daemon wrote the file or an older one did. One of the person's own under that
// name stays, also when they added it after our first write.
func TestSharedHomeHasOurServerOnce(t *testing.T) {
	for name, c := range map[string]struct {
		entry string
		stays bool
	}{
		"over a command": {`{"command":"old","env":{"CHEPHERD_AGENT_NAME":"other"}}`, false},
		"over http":      {`{"httpUrl":"http://x","headers":{"X-Chepherd-Agent":"other"}}`, false},
		"the person's":   {`{"command":"/my/own"}`, true},
	} {
		for _, first := range []bool{true, false} {
			r, home := sharedHomeRuntime(t)
			path := filepath.Join(home, ".gemini", "settings.json")
			start := func() {
				r.writeFlavorMCPConfig(SpawnSpec{Name: "a1", AgentSlug: "gemini-cli", Team: "t", Role: "worker"}, home)
			}
			if !first {
				start()
			}
			write(t, path, `{"mcpServers":{"mine":{},"chepherd":`+c.entry+`}}`)
			start()
			got := mustRead(t, path)
			if strings.Contains(got, `"chepherd":`) != c.stays || !strings.Contains(got, `"agenity":`) || !strings.Contains(got, `"mine"`) {
				t.Errorf("%s, first start %v: %s", name, first, got)
			}
		}
	}
}

// GEMINI.md may be a link to the person's CLAUDE.md. Nothing goes through it.
func TestSharedHomeWritesThroughNoLink(t *testing.T) {
	r, home := sharedHomeRuntime(t)
	own := filepath.Join(home, ".claude", "CLAUDE.md")
	link := filepath.Join(home, ".gemini", "GEMINI.md")
	write(t, own, ownText)
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(own, link); err != nil {
		t.Fatal(err)
	}
	r.writeBriefing(SpawnSpec{Name: "a1", AgentSlug: "gemini-cli", Team: "t", Role: "worker"}, home, nil)
	if got := mustRead(t, own); got != ownText {
		t.Errorf("CLAUDE.md was written through the link: %.60s", got)
	}
	if !strings.Contains(mustRead(t, link), "worker briefing") {
		t.Error("gemini has no briefing")
	}
}

func mustRead(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// Two agents that start at once in a home where OpenCode never ran: each makes its database alone.
func TestTheFirstOpenCodesDoNotMeet(t *testing.T) {
	r, home := sharedHomeRuntime(t)
	dir := t.TempDir()
	t.Setenv("CHEPHERD_REGISTER_DIR", dir)
	program := filepath.Join(dir, "opencode")
	write(t, program, `#!/bin/sh
d=$HOME/.local/share/opencode; mkdir -p $d
[ -e $d/ready ] || mkdir $d/making || { echo "exited before reporting readiness"; exit 1; }
touch $d/opencode.db; sleep 0.7; touch $d/ready; echo "takes messages"; exec cat > /dev/null
`)
	if err := os.Chmod(program, 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dir, "coder.yaml"), "version: agenity.org/v1\nkind: program\nid: coder\nname: Coder\nadapter: opencode\ncommand: {binary: "+program+"}\nready: takes messages\n")
	var all sync.WaitGroup
	for _, name := range []string{"ada", "ben", "cem"} {
		all.Go(func() {
			_, s, err := r.Spawn(SpawnSpec{Name: name, AgentSlug: "coder", Team: "x", Cwd: t.TempDir()})
			if err != nil {
				t.Error(err)
				return
			}
			if !AnswerFirstQuestions(s) {
				t.Errorf("%s has ended", name)
			}
		})
	}
	all.Wait()
	if _, err := os.Stat(filepath.Join(home, ".local", "share", "opencode", "ready")); err != nil {
		t.Error(err)
	}
}
