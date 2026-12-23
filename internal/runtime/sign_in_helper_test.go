package runtime

import (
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
