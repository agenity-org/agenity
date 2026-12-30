package runtime

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// starting looks at each start before the process is there, and can spoil it.
type starting struct {
	AgentSpawner
	look func(SpawnRequest, *SpawnArtifact) error
}

func (s starting) Spawn(ctx context.Context, req SpawnRequest) (*SpawnArtifact, error) {
	a, err := s.AgentSpawner.Spawn(ctx, req)
	if err == nil && ofAnAgent(req.Name) {
		err = s.look(req, a)
	}
	return a, err
}

// Each start of an agent has a credential of its own, which works before the
// process is there and ends with it, however that comes.
func TestEachStartHasACredentialOfItsOwn(t *testing.T) {
	p := newPlace(t)
	given := map[string][]string{}
	var r *Runtime
	spoil := func(*SpawnArtifact) error { return nil }
	daemon := func() {
		r = p.daemon()
		r.spawner = starting{r.spawner, func(req SpawnRequest, a *SpawnArtifact) error {
			credential := envSliceToMap(req.Env)["CHEPHERD_TOKEN"]
			if by, ok := r.AgentWith(credential, ""); !ok || by.Name != req.Name {
				t.Errorf("before %s runs its credential %q is that of %q (%v)", req.Name, credential, by.Name, ok)
			}
			for name, all := range given {
				if slices.Contains(all, credential) {
					t.Errorf("%s starts with a credential that %s had", req.Name, name)
				}
			}
			given[req.Name] = append(given[req.Name], credential)
			return spoil(a)
		}}
	}
	// only checks that the last credential of these agents works and no other one.
	only := func(what string, names ...string) {
		t.Helper()
		for name, all := range given {
			for i, credential := range all {
				want := i == len(all)-1 && slices.Contains(names, name)
				if got, ok := r.AgentWith(credential, ""); ok != want || ok && got.Name != name {
					t.Errorf("%s: credential %d of %d of %s: works %v, want %v, as %q", what, i+1, len(all), name, ok, want, got.Name)
				}
			}
		}
		r.mu.Lock()
		defer r.mu.Unlock()
		if len(r.credentials) != len(names) {
			t.Errorf("%s: %d credentials work, want %d", what, len(r.credentials), len(names))
		}
	}
	ended := func(name string) func() bool {
		return func() bool {
			for _, info := range r.List() {
				if info.Name == name {
					return info.Exited
				}
			}
			return true
		}
	}

	daemon()
	a := p.start(r, SpawnSpec{Name: "a"})
	p.start(r, SpawnSpec{Name: "b"})
	p.start(r, SpawnSpec{Name: "c"})
	only("three run", "a", "b", "c")
	if _, err := r.Restart(Doer{}, "b"); err != nil {
		t.Fatal(err)
	}
	only("b is restarted", "a", "b", "c")
	p.talked(a)
	if _, err := r.Handoff(Doer{}, "a", "b"); err != nil {
		t.Fatal(err)
	}
	only("a is handed over to b", "b", "c")
	types(t, r, "c", "/exit")
	until(t, "c has ended", ended("c"))
	only("c has ended", "b")
	p.start(r, SpawnSpec{Name: "d"})
	types(t, r, "d", "crash")
	until(t, "d has crashed", ended("d"))
	if s, _ := r.Get("d"); s == nil {
		t.Error("an agent that crashed is not in the list; the test wants one that is")
	}
	only("d has crashed", "b")
	ok(t, r.Stop("c"), r.Stop("d")) // else the next daemon lists the one and starts the other

	for what, f := range map[string]func(*SpawnArtifact) error{
		"no container":              func(*SpawnArtifact) error { return errors.New("no container") },
		"no program":                func(a *SpawnArtifact) error { a.LocalArgv = []string{"/no/such/program"}; return nil },
		"the daemon ends meanwhile": func(*SpawnArtifact) error { r.mu.Lock(); r.stopping = true; r.mu.Unlock(); return nil },
	} {
		spoil = f
		if _, _, err := r.Spawn(SpawnSpec{Name: "e", AgentSlug: "claude-code", Cwd: p.folder}); err == nil {
			t.Errorf("%s: the start did not fail", what)
		}
		r.mu.Lock()
		r.stopping = false
		r.mu.Unlock()
		only(what, "b")
	}

	// The daemon is killed, and b is there again.
	spoil = func(*SpawnArtifact) error { return nil }
	n := len(given["b"])
	daemon()
	comeBack(t, r, 1)
	if len(given["b"]) != n+1 {
		t.Errorf("b was started %d times more, want once", len(given["b"])-n)
	}
	only("b has come back", "b")
}

// The settings of each program point to the credential, in the way that this
// program puts a variable in: tried with gemini-cli 0.46.0, qwen-code 0.18.1,
// copilot 1.0.62, opencode 1.19.6 and Claude Code 2.1.357.
func TestTheSettingsPointToTheCredential(t *testing.T) {
	r := newPlace(t).daemon()
	const usual = "${CHEPHERD_TOKEN}"
	for _, c := range []struct{ program, file, own string }{
		{"claude-code", ".mcp.json", usual},
		{"gemini-cli", ".gemini/settings.json", usual},
		{"qwen-code", ".qwen/settings.json", usual},
		{"copilot", ".copilot/mcp-config.json", usual},
		{"opencode", ".config/opencode/opencode.json", "{env:CHEPHERD_TOKEN}"},
	} {
		for url, want := range map[string]string{
			"":                          `"CHEPHERD_TOKEN": "` + c.own + `"`,
			"http://127.0.0.1:9090/mcp": `"Authorization": "Bearer ` + c.own + `"`,
		} {
			t.Setenv("CHEPHERD_AGENT_MCP_URL", url)
			home := t.TempDir()
			if c.program == "claude-code" {
				if _, _, err := r.writeMCPConfig("a", "a", home); err != nil {
					t.Fatal(err)
				}
			}
			r.writeFlavorMCPConfig(SpawnSpec{Name: "a", AgentSlug: c.program}, home)
			if b, err := os.ReadFile(filepath.Join(home, c.file)); err != nil || !strings.Contains(string(b), want) {
				t.Errorf("%s, address %q: no %s (%v) in\n%s", c.program, url, want, err, b)
			}
		}
	}
}
