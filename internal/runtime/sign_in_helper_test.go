package runtime

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// With containers the helper must take its container with it, and nothing of it
// may reach the lists that agents and people read.
func TestSignInHelperStopsItsContainer(t *testing.T) {
	if _, err := os.Stat("/usr/bin/claude"); err == nil {
		t.Skip("a real claude-code lies at /usr/bin/claude and would run in place of the script")
	}
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "claude"), []byte("#!/bin/sh\nsleep 60\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	cr := &fakeContainerRuntime{}
	rt := newTestRuntime(t, cr)
	rt.spawner = &LocalRuntimeSpawner{cr: cr}

	sess, stop, err := rt.StartSignInHelper("helper", t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if n := len(rt.List()) + len(rt.byName); n != 0 {
		t.Errorf("%d entries in the registry, want none", n)
	}
	stop()
	select {
	case <-sess.Done():
	case <-time.After(10 * time.Second):
		t.Error("the process still runs")
	}
	if len(cr.stopped) != 1 || cr.stopped[0] != "helper" {
		t.Errorf("stopped containers %v, want helper", cr.stopped)
	}
}

// signInOf leaves a sign-in in the home of a container, as claude-code does.
func signInOf(t *testing.T, r *Runtime, name string) (folder string) {
	t.Helper()
	folder = filepath.Join(r.stateDir, "agents", name)
	for file, text := range map[string]string{
		"home/.claude/.credentials.json":         `{"claudeAiOauth":{"accessToken":"made-up","refreshToken":"made-up"}}`,
		"secrets/spawn-1766500000/something":     "made-up",
		"home/.claude/projects/-state-cwd/x.log": "made-up",
	} {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(folder, file)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(folder, file), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return folder
}

// With containers claude-code leaves the whole sign-in in the home of the helper.
func TestASignInLeavesNothingBehind(t *testing.T) {
	if _, err := os.Stat("/usr/bin/claude"); err == nil {
		t.Skip("a real claude-code lies at /usr/bin/claude and would run in place of the script")
	}
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "claude"), []byte("#!/bin/sh\nsleep 60\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	cr := &fakeContainerRuntime{}
	rt := newTestRuntime(t, cr)
	rt.spawner = &LocalRuntimeSpawner{cr: cr}
	other := signInOf(t, rt, "worker")

	for what, begin := range map[string]func() (stop func(), err error){
		"it ends": func() (func(), error) {
			_, stop, err := rt.StartSignInHelper("oauth-capture-1", t.TempDir())
			return stop, err
		},
		"it does not start": func() (func(), error) {
			_, _, err := rt.StartSignInHelper("oauth-capture-1", filepath.Join(t.TempDir(), "no such folder"))
			if err == nil {
				return nil, errors.New("it started")
			}
			return func() {}, nil
		},
	} {
		stop, err := begin()
		if err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		folder := filepath.Join(rt.stateDir, "agents", "oauth-capture-1")
		if what == "it ends" {
			signInOf(t, rt, "oauth-capture-1")
		}
		stop()
		if isThere(folder) {
			t.Errorf("%s: the folder of the sign-in is still there", what)
		}
	}
	if !isThere(filepath.Join(other, "home/.claude/.credentials.json")) {
		t.Error("the home of an agent is gone")
	}
}

// Versions before this one left the home of every sign-in helper.
func TestOldSignInsGoAtTheStart(t *testing.T) {
	rt := newTestRuntime(t, &fakeContainerRuntime{})
	saved := &desired{id: "1", home: "oauth-capture-1766500000000000003", spec: SpawnSpec{Name: "renamed"}}
	rt.desired = map[string]*desired{"1": saved}
	rt.byName["oauth-capture-1766500000000000004"] = "4"
	stays := []string{"worker", "oauth-capture-", "oauth-capture-me", "oauth-capture-1-b", saved.home, "oauth-capture-1766500000000000004"}
	for _, name := range stays {
		signInOf(t, rt, name)
	}
	elsewhere := filepath.Join(t.TempDir(), "elsewhere")
	if err := os.WriteFile(elsewhere, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	old := signInOf(t, rt, "oauth-capture-1766500000000000001")
	if err := os.Symlink(elsewhere, filepath.Join(old, "home", "link")); err != nil {
		t.Fatal(err)
	}
	left := []string{old, signInOf(t, rt, "oauth-capture-1766500000002")}

	rt.ReapOrphanContainers()
	for _, folder := range left {
		if isThere(folder) {
			t.Errorf("%s is still there", filepath.Base(folder))
		}
	}
	for _, name := range stays {
		if !isThere(filepath.Join(rt.stateDir, "agents", name, "home/.claude/.credentials.json")) {
			t.Errorf("the home of %s is gone", name)
		}
	}
	if !isThere(elsewhere) {
		t.Error("what a link in the home leads to is gone")
	}
}

// When the list of the agents cannot be read, one of them may have such a name.
func TestOldSignInsStayWhenNobodyKnowsTheAgents(t *testing.T) {
	store := openTestStore(t)
	rt := newTestRuntime(t, &fakeContainerRuntime{})
	rt.sessionsRepo = store.Sessions()
	folder := signInOf(t, rt, "oauth-capture-1766500000000000001")
	rt.ReapOrphanContainers()
	if !isThere(folder) {
		t.Error("it is gone")
	}
}
