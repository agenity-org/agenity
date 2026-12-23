package runtimehttp

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/runtime"
)

// A saved team comes back with the account that was picked for each member.
func TestASavedTeamKeepsThePickedAccounts(t *testing.T) {
	state := t.TempDir()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("CHEPHERD_FORCE_BAREEXEC", "1")
	rt, err := runtime.New(state)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(rt.Close)
	bin := t.TempDir()
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	for path, body := range map[string]string{
		filepath.Join(bin, "aider"):              "#!/bin/sh\nexec sleep 60\n",
		filepath.Join(state, "catalog/one.yaml"): "apiVersion: chepherd.io/v1\nkind: TeamProfile\nname: one\ntopology: mesh\nmembers:\n  - name: m1\n    agent: aider\n    role: worker\n",
	} {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	s := New(rt)
	picked := func(after string) string {
		t.Helper()
		_, info := rt.Get("m1")
		if info == nil {
			t.Fatalf("no member after %s", after)
		}
		return info.ClaudeTokenID
	}

	rec := httptest.NewRecorder()
	s.templateApply(rec, httptest.NewRequest(http.MethodPost, "/api/v1/templates/one/apply",
		strings.NewReader(`{"team":"crew","cwd":"`+t.TempDir()+`","member_overrides":{"m1":{"claude_token_id":"account-1"}}}`)))
	if got := picked("the start: " + rec.Body.String()); got != "account-1" {
		t.Fatalf("started with %q", got)
	}
	if err := rt.Stop("m1"); err != nil {
		t.Fatal(err)
	}

	rec = httptest.NewRecorder()
	s.resurrectTeamHandler(rec, httptest.NewRequest(http.MethodPost, "/api/v1/teams/crew/resurrect", nil), "crew")
	t.Cleanup(func() { _ = rt.Stop("m1") })
	if got := picked("the resurrection: " + rec.Body.String()); got != "account-1" {
		t.Errorf("the member came back with the account %q, want account-1", got)
	}
}
