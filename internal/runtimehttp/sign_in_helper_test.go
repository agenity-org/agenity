package runtimehttp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/persistence/sqlite"
	"github.com/agenity-org/agenity/internal/ptyhost/session"
	"github.com/agenity-org/agenity/internal/runtime"
	"github.com/agenity-org/agenity/internal/vault"
)

// signInServer is a daemon without containers where a shell script stands in for
// claude-code. The script notes its process number in $HOME/helper.pid first.
func signInServer(t *testing.T, script string) (s *Server, home string) {
	t.Helper()
	if _, err := os.Stat("/usr/bin/claude"); err == nil {
		t.Skip("a real claude-code lies at /usr/bin/claude and would run in place of the script")
	}
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "claude"), []byte("#!/bin/sh\necho $$ > \"$HOME/helper.pid\"\n"+script+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	s, home, state := bareServer(t)
	v, err := vault.Open(filepath.Join(state, "vault.json"))
	if err != nil {
		t.Fatal(err)
	}
	s.Vault = v
	return s, home
}

func call(t *testing.T, s *Server, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)))
	return rec
}

func beginSignIn(t *testing.T, s *Server) string {
	t.Helper()
	rec := call(t, s, http.MethodPost, "/api/v1/claude-tokens/login-begin", "")
	var got struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != http.StatusAccepted || got.Name == "" {
		t.Fatalf("login-begin: %d %s", rec.Code, rec.Body)
	}
	t.Cleanup(func() { call(t, s, http.MethodPost, "/api/v1/claude-tokens/login-cancel/"+got.Name, "") })
	return got.Name
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Fatal("never happened: " + what)
}

func helperRuns(home string) bool {
	b, _ := os.ReadFile(filepath.Join(home, "helper.pid"))
	pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
	return err == nil && syscall.Kill(pid, 0) == nil
}

const showsAddress = `echo "https://claude.ai/oauth/authorize?code=true&client_id=x&state=abc"; sleep 60`

// The helper that shows the sign-in address is a process of the daemon. A person
// must not see it among the agents, and nothing they type may reach it.
func TestSignInHelperIsNotAnAgent(t *testing.T) {
	s, home := signInServer(t, showsAddress)
	store, err := sqlite.NewStore(context.Background(), filepath.Join(t.TempDir(), "s.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	s.SessionStore = store.Sessions()
	var hooked []string
	s.rt.AddSpawnHook(func(_ *session.Session, name string) { hooked = append(hooked, name) })
	if _, _, err := s.rt.Spawn(runtime.SpawnSpec{Name: "worker", AgentSlug: "sovereign-shell", Cwd: t.TempDir(), AgentArgs: []string{"-c", "sleep 60"}}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.rt.Stop("worker") })

	name := beginSignIn(t, s)
	eventually(t, "the sign-in address", func() bool {
		return call(t, s, http.MethodGet, "/api/v1/claude-tokens/login-url/"+name, "").Code == http.StatusOK
	})
	if !helperRuns(home) {
		t.Fatal("the helper does not run")
	}

	for _, path := range []string{"/api/v1/sessions", "/api-v08/v1/sessions", "/api/v1/agents", "/api/v1/teams", "/api/v1/memberships",
		"/api/v1/events", "/api/v1/transcript", "/api/v1/inbox", "/api/v1/teams/saved", "/api/v1/workspaces", "/api/v1/peers"} {
		rec := call(t, s, http.MethodGet, path, "")
		if strings.Contains(rec.Body.String(), name) {
			t.Errorf("%s shows the helper: %s", path, rec.Body)
		}
	}
	for _, info := range s.rt.List() { // the tools for agents and the terminal screen read this list
		if info.Name != "worker" {
			t.Errorf("%s is among the agents", info.Name)
		}
	}
	if sess, _ := s.rt.Get(name); sess != nil { // the terminal in the browser and send_to_session ask here
		t.Error("the helper can be typed to like an agent")
	}
	if len(hooked) != 1 {
		t.Errorf("the hooks for new agents ran for %v, want only worker", hooked)
	}
	left, err := filepath.Glob(filepath.Join(s.rt.StateDir(), "sessions", "oauth-capture-*"))
	if err != nil || len(left) != 0 {
		t.Errorf("saved as an agent: %v %v", left, err)
	}

	if rec := call(t, s, http.MethodPost, "/api/v1/claude-tokens/login-cancel/"+name, ""); rec.Code != http.StatusOK {
		t.Errorf("cancel: %d %s", rec.Code, rec.Body)
	}
	eventually(t, "the end of the helper after a cancel", func() bool { return !helperRuns(home) })
	if rec := call(t, s, http.MethodGet, "/api/v1/claude-tokens/login-url/"+name, ""); rec.Code != http.StatusNotFound {
		t.Errorf("after the cancel login-url answers %d, want 404", rec.Code)
	}
}

// The three calls of a sign-in are for its helper only.
func TestSignInCallsLeaveAgentsAlone(t *testing.T) {
	s, _ := signInServer(t, showsAddress)
	if _, _, err := s.rt.Spawn(runtime.SpawnSpec{Name: "worker", AgentSlug: "sovereign-shell", Cwd: t.TempDir(), AgentArgs: []string{"-c", "sleep 60"}}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.rt.Stop("worker") })
	if rec := call(t, s, http.MethodGet, "/api/v1/claude-tokens/login-url/worker", ""); rec.Code != http.StatusNotFound {
		t.Errorf("login-url answers %d for an agent, want 404", rec.Code)
	}
	if rec := call(t, s, http.MethodPost, "/api/v1/claude-tokens/login-submit/worker", `{"code":"x"}`); rec.Code != http.StatusNotFound {
		t.Errorf("login-submit answers %d for an agent, want 404", rec.Code)
	}
	call(t, s, http.MethodPost, "/api/v1/claude-tokens/login-cancel/worker", "")
	if sess, _ := s.rt.Get("worker"); sess == nil {
		t.Error("login-cancel stopped an agent")
	}
}

// A closed browser sends nothing. The helper ends by itself, but not while the
// page still asks for the address.
func TestSignInHelperEndsByItself(t *testing.T) {
	s, home := signInServer(t, "sleep 60")
	s.signIns.limit = 500 * time.Millisecond
	name := beginSignIn(t, s)
	eventually(t, "the start of the helper", func() bool { return helperRuns(home) })
	for range 10 { // twice the limit
		time.Sleep(100 * time.Millisecond)
		if rec := call(t, s, http.MethodGet, "/api/v1/claude-tokens/login-url/"+name, ""); rec.Code != http.StatusAccepted {
			t.Fatalf("while the page asks: %d %s", rec.Code, rec.Body)
		}
	}
	eventually(t, "the end of a helper nobody asks for", func() bool { return !helperRuns(home) })
	if rec := call(t, s, http.MethodGet, "/api/v1/claude-tokens/login-url/"+name, ""); rec.Code != http.StatusNotFound {
		t.Errorf("after its end login-url answers %d, want 404", rec.Code)
	}
	if _, left := s.tokenBefore.Load(name); left {
		t.Error("the note about the earlier sign-in is still there")
	}
}
