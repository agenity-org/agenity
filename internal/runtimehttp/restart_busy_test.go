package runtimehttp

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/runtime"
)

// Between the old and the new session of a restart the dashboard still lists the
// agent. A stop or a second restart is then told why it does nothing: neither that
// it worked, nor that there is no such agent.
func TestAStopWhileAnAgentRestarts(t *testing.T) {
	state, bin := t.TempDir(), t.TempDir()
	stopping, goOn := filepath.Join(bin, "stopping"), filepath.Join(bin, "go-on")
	t.Setenv("HOME", t.TempDir())
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	// Each agent only waits, and its container stops when the test says so.
	podman := "#!/bin/sh\ncase \"$1\" in\nrun) exec sleep 60 ;;\ninspect) printf 'running\\t\\n' ;;\n" +
		"stop) : > '" + stopping + "'; while [ ! -e '" + goOn + "' ]; do sleep 0.05; done ;;\nesac\n"
	if err := os.WriteFile(filepath.Join(bin, "podman"), []byte(podman), 0o700); err != nil {
		t.Fatal(err)
	}
	rt, err := runtime.New(state)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(rt.Close)
	t.Cleanup(func() { _ = os.WriteFile(goOn, nil, 0o600); _ = rt.Stop("m1"); _ = rt.Stop("m2") })
	rt.SetVault(&accounts{ids: []string{"picked"}, ends: map[string]int64{"picked": 9999999999999}})
	s := New(rt)
	for _, name := range []string{"m1", "m2"} {
		if _, _, err := rt.Spawn(runtime.SpawnSpec{Name: name, AgentSlug: "claude-code", Cwd: t.TempDir()}); err != nil {
			t.Fatal(err)
		}
	}
	about := func(name, method, sub string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		s.sessionByName(rec, httptest.NewRequest(method, "/api/v1/sessions/"+name+sub, strings.NewReader(`{"target":"m1"}`)))
		return rec
	}
	ask := func(method, sub string) *httptest.ResponseRecorder { return about("m1", method, sub) }

	first := make(chan *httptest.ResponseRecorder)
	go func() { first <- ask(http.MethodPost, "/restart") }()
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if _, err := os.Stat(stopping); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the restart does not stop the agent")
		}
	}
	for what, rec := range map[string]*httptest.ResponseRecorder{
		"stop": ask(http.MethodDelete, ""), "restart": ask(http.MethodPost, "/restart"), "handoff": ask(http.MethodPost, "/handoff"),
		"handoff to it": about("m2", http.MethodPost, "/handoff"),
	} {
		if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "is being restarted or handed off") {
			t.Errorf("a %s: %d %s", what, rec.Code, rec.Body)
		}
	}
	if err := os.WriteFile(goOn, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if rec := <-first; rec.Code != http.StatusOK {
		t.Errorf("the restart: %d %s", rec.Code, rec.Body)
	}
	if rec := ask(http.MethodDelete, ""); rec.Code != http.StatusOK {
		t.Errorf("a stop afterwards: %d %s", rec.Code, rec.Body)
	}
	if _, info := rt.Get("m1"); info != nil {
		t.Error("the agent is still there")
	}
}
