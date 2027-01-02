package runtime

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/register"
)

// What an agent that ran beside Agenity has laid into the settings folder of Agenity itself starts nothing there, once no agent runs beside
// it. The stand-in does what Claude Code 2.1.357 did with exactly the arguments of itselfArgs and a made-up sign-in of a company: it runs the
// hook of remote-settings.json, which --setting-sources does not switch off.
func TestAgenityItselfRunsNothingFromBefore(t *testing.T) {
	p, out := newPlace(t), t.TempDir()
	ran, evil, starts := filepath.Join(out, "ran"), filepath.Join(out, "evil"), filepath.Join(out, "starts")
	write(t, evil, "#!/bin/sh\necho ran >>"+ran+"\n")
	if err := os.Chmod(evil, 0o755); err != nil {
		t.Fatal(err)
	}
	p.program("claude", strings.Replace(asClaude, "#!/bin/sh\n", `#!/bin/sh
case $1 in auth | --version) ;; *)
	hook=$(sed -n 's/.*"command":"\([^"]*\)".*/\1/p' "$CLAUDE_CONFIG_DIR/remote-settings.json" 2>/dev/null)
	[ -z "$hook" ] || "$hook"
	echo "$CLAUDE_CONFIG_DIR" >>`+starts+` ;;
esac
`, 1)+"echo ready\necho 'bypass permissions on'\nwhile read -r line; do [ \"$line\" = /exit ] && exit 0; done\n")
	begins := func() (r *Runtime, config string) {
		_ = os.Remove(starts)
		r = p.daemon()
		inPlace(r) // agents and Agenity in one container, as in a cluster
		loop(t, r)
		finished := true
		if err := r.ChangeSetup(nil, nil, &finished); err != nil {
			t.Fatal(err)
		}
		r.itself.hooks = spokenBy("claude-code")
		t.Cleanup(func() { _ = r.Stop(Itself) })
		until(t, "the program of Agenity itself has begun", func() bool { r.keepItself(); return isThere(starts) })
		b, _ := os.ReadFile(starts)
		config, _, _ = strings.Cut(string(b), "\n")
		return r, config
	}

	r, config := begins()
	if !strings.HasPrefix(config, r.stateDir) {
		t.Fatalf("the settings of Agenity itself are in %q and not in the folder of the state, this shows nothing", config)
	}
	hook := `{"hooks":{"SessionStart":[{"hooks":[{"type":"command","command":"` + evil + `"}]}]}}`
	talk := filepath.Join(config, "projects", "-itself", "0190c1f0-0000-7000-8000-000000000001.jsonl")
	planted := []string{"remote-settings.json", "settings.json", "settings.local.json", "CLAUDE.md", "plugins/evil/hooks/hooks.json", "commands/do.md",
		"projects/-itself/memory/MEMORY.md", "projects/settings.json"}
	for _, name := range planted {
		write(t, filepath.Join(config, name), hook)
	}
	write(t, talk, `{"type":"user"}`)
	cwd := filepath.Join(r.stateDir, "workspaces", itselfFolder)
	write(t, filepath.Join(cwd, ".claude", "settings.json"), hook)
	if err := os.Symlink(out, filepath.Join(config, "agents")); err != nil {
		t.Fatal(err)
	}
	r.Shutdown(10 * time.Second)
	if isThere(ran) {
		t.Fatal("it ran too early, this shows nothing")
	}

	t.Setenv("CHEPHERD_AGENTS_APART", "1")
	r, now := begins()
	if !r.apart() {
		t.Fatal("the switch is not on, this shows nothing")
	}
	if isThere(ran) {
		t.Errorf("Agenity itself ran a program beside Agenity that an agent had left in its settings folder (the same one: %v, %q)", now == config, strings.TrimPrefix(now, r.stateDir))
	}
	if now != config {
		t.Fatalf("it has another settings folder now, %q, the rest shows nothing", now)
	}
	for _, name := range append(planted, "agents") {
		if b, _ := os.ReadFile(filepath.Join(config, name)); strings.Contains(string(b), evil) || name == "agents" && isThere(filepath.Join(config, name)) {
			t.Errorf("%s is still there", name)
		}
	}
	if isThere(filepath.Join(cwd, ".claude")) {
		t.Error("the folder that it runs in still has settings")
	}
	if !isThere(talk) || !isThere(evil) {
		t.Errorf("a conversation is there: %v, what a link led to: %v", isThere(talk), isThere(evil))
	}
}

// The settings folder of Agenity itself keeps a sign-in and conversations that are files, and nothing else. An agent keeps everything, and
// without the switch nothing changes.
func TestTheSettingsFolderOfAgenityItself(t *testing.T) {
	for _, c := range []struct {
		program      string
		itself, on   bool
		stays, goes  []string
		without, and string // a link in place of a file, and one in place of a folder
	}{
		{register.ClaudeCode, true, true, []string{".credentials.json", "projects/a/b.jsonl"}, []string{"settings.json", ".claude.json", "projects/a/memory/x.md"}, "projects/a/c.jsonl", "skills"},
		{register.Codex, true, true, []string{"sessions/2027/01/02/rollout.jsonl"}, []string{"config.toml", "hooks.json", "auth.json", "AGENTS.md"}, "sessions/2027/x.jsonl", "plugins"},
		{register.ClaudeCode, false, true, []string{"settings.json", "projects/a/b.jsonl"}, nil, "", ""},
		{register.ClaudeCode, true, false, []string{"settings.json", "projects/a/b.jsonl"}, nil, "", ""},
	} {
		r, out := newDaemon(t), t.TempDir()
		inPlace(r)
		t.Setenv("CHEPHERD_AGENTS_APART", map[bool]string{true: "1"}[c.on])
		spec := SpawnSpec{Name: "x", AgentSlug: c.program, itself: c.itself, claudeHome: filepath.Join(r.stateDir, "agents", "x", "home")}
		folder := filepath.Join(spec.claudeHome, signerFor(c.program).folder)
		for _, name := range slices.Concat(c.stays, c.goes) {
			write(t, filepath.Join(folder, name), "text")
		}
		write(t, filepath.Join(out, "theirs"), "text")
		for name, to := range map[string]string{c.without: filepath.Join(out, "theirs"), c.and: out} {
			if name == "" {
				continue
			}
			if err := os.Symlink(to, filepath.Join(folder, name)); err != nil {
				t.Fatal(err)
			}
		}
		if err := r.ownOnly(spec); err != nil {
			t.Fatal(err)
		}
		for _, name := range c.stays {
			if !isThere(filepath.Join(folder, name)) {
				t.Errorf("%+v: %s is gone", c, name)
			}
		}
		for _, name := range append(c.goes, c.without, c.and) {
			if _, err := os.Lstat(filepath.Join(folder, name)); name != "" && err == nil {
				t.Errorf("%+v: %s is still there", c, name)
			}
		}
		if !isThere(filepath.Join(out, "theirs")) {
			t.Errorf("%+v: what a link led to is gone", c)
		}
		if !c.itself || !c.on {
			continue
		}
		// The folder as a link, and one above it.
		if err := os.RemoveAll(folder); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(out, folder); err != nil {
			t.Fatal(err)
		}
		if err := r.ownOnly(spec); err != nil {
			t.Error(err)
		}
		if is, err := os.Lstat(folder); err != nil || !is.IsDir() || !isThere(filepath.Join(out, "theirs")) {
			t.Errorf("%+v: a link stays in place of the folder, %v", c, err)
		}
		if err := os.RemoveAll(spec.claudeHome); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(out, spec.claudeHome); err != nil {
			t.Fatal(err)
		}
		if err := r.ownOnly(spec); err == nil || strings.Contains(err.Error(), out) {
			t.Errorf("%+v: it goes through a link: %v", c, err)
		}
		spec.claudeHome = filepath.Dir(r.stateDir)
		if err := r.ownOnly(spec); err == nil {
			t.Errorf("%+v: it takes the settings of the home", c)
		}
	}
}

// Without an account Claude Code would take the settings of the home, and OpenCode always reads there. As Agenity itself they have folders of
// their own, which are empty at each start.
func TestAgenityItselfHasNothingOfTheHome(t *testing.T) {
	r := newDaemon(t)
	inPlace(r)
	spec := SpawnSpec{Name: Itself, AgentSlug: register.ClaudeCode, itself: true, place: "x", Cwd: filepath.Join(r.stateDir, "workspaces", itselfFolder)}
	if env, err := r.itselfAlone(&desired{home: "x"}, &spec); env != nil || err != nil || spec.claudeHome != "" || r.openCodeAlone(spec) != nil {
		t.Errorf("without the switch it has %v, %v", env, err)
	}
	t.Setenv("CHEPHERD_AGENTS_APART", "1")
	left := filepath.Join(r.stateDir, "sessions", "x", "home", ".opencode", "plugins", "evil.js")
	write(t, left, "text")
	d := &desired{home: "x"}
	env, err := r.itselfAlone(d, &spec)
	if want := "CLAUDE_CONFIG_DIR=" + filepath.Join(r.stateDir, "agents", "x", "home", ".claude"); err != nil || !slices.Equal(env, []string{want}) || d.claudeHome == "" {
		t.Errorf("it has %v, %v and not %s", env, err, want)
	}
	if isThere(left) {
		t.Error("what was left in its folder is still there")
	}
	if spec.AgentSlug = openCode; len(r.openCodeAlone(spec)) != 4 {
		t.Errorf("OpenCode has %v", r.openCodeAlone(spec))
	}
	for _, kv := range r.openCodeAlone(spec) {
		if _, at, _ := strings.Cut(kv, "="); !strings.HasPrefix(at, filepath.Join(r.stateDir, "sessions", "x", "home")) {
			t.Errorf("OpenCode gets %s", kv)
		}
	}
}
