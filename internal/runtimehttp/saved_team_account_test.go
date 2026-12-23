package runtimehttp

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/runtime"
)

// accounts is a vault whose accounts are named in the order they were added.
type accounts struct {
	ids  []string
	ends map[string]int64 // when each one's token ends
}

func (a *accounts) ListByProvider(string) []runtime.VaultCredMeta {
	var out []runtime.VaultCredMeta
	for _, id := range a.ids {
		out = append(out, runtime.VaultCredMeta{ID: id, Provider: "claude-oauth"})
	}
	return out
}

// GetValue names no refresh token, so nothing here can be renewed.
func (a *accounts) GetValue(id string) (string, error) {
	return fmt.Sprintf(`{"claudeAiOauth":{"accessToken":"AT-%s","expiresAt":%d}}`, id, a.ends[id]), nil
}

func (a *accounts) UpdateValue(string, string) error { return nil }

// A saved team comes back with the account that was picked for each member. When
// that one has died and the person signed in again, it comes back on the new one.
func TestASavedTeamKeepsThePickedAccounts(t *testing.T) {
	const never, longAgo = 9999999999999, 1
	state, bin := t.TempDir(), t.TempDir()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	for path, body := range map[string]string{
		// Agents run in containers, and each of them only waits.
		filepath.Join(bin, "podman"):             "#!/bin/sh\ncase \"$1\" in\nrun) exec sleep 60 ;;\ninspect) printf 'running\\t\\n' ;;\nesac\n",
		filepath.Join(state, "catalog/one.yaml"): "apiVersion: chepherd.io/v1\nkind: TeamProfile\nname: one\ntopology: mesh\nmembers:\n  - name: m1\n    agent: claude-code\n    role: worker\n",
	} {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	rt, err := runtime.New(state)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(rt.Close)
	t.Cleanup(func() { _ = rt.Stop("m1") })
	vault := &accounts{ids: []string{"picked", "another"}, ends: map[string]int64{"picked": never, "another": never}}
	rt.SetVault(vault)
	s := New(rt)

	runsOn := func(after string, rec *httptest.ResponseRecorder, want string) {
		t.Helper()
		list := httptest.NewRecorder()
		s.sessionsRoot(list, httptest.NewRequest(http.MethodGet, "/api/v1/sessions", nil))
		var got struct {
			Sessions []struct {
				Account string `json:"claude_account"`
			} `json:"sessions"`
		}
		if err := json.Unmarshal(list.Body.Bytes(), &got); err != nil || len(got.Sessions) != 1 {
			t.Fatalf("after %s (%s): %v, %s", after, rec.Body, err, list.Body)
		}
		if got.Sessions[0].Account != want {
			t.Errorf("after %s the member runs on %q, want %s", after, got.Sessions[0].Account, want)
		}
	}
	comeBack := func() *httptest.ResponseRecorder {
		t.Helper()
		if err := rt.Stop("m1"); err != nil {
			t.Fatal(err)
		}
		rec := httptest.NewRecorder()
		s.resurrectTeamHandler(rec, httptest.NewRequest(http.MethodPost, "/api/v1/teams/crew/resurrect", nil), "crew")
		return rec
	}

	rec := httptest.NewRecorder()
	s.templateApply(rec, httptest.NewRequest(http.MethodPost, "/api/v1/templates/one/apply",
		strings.NewReader(`{"team":"crew","cwd":"`+t.TempDir()+`","member_overrides":{"m1":{"claude_token_id":"picked"}}}`)))
	runsOn("the start", rec, "picked")
	runsOn("the resurrection", comeBack(), "picked")

	vault.ends["picked"] = longAgo
	vault.ids = append(vault.ids, "signed-in-again")
	vault.ends["signed-in-again"] = never
	runsOn("a new sign-in", comeBack(), "signed-in-again")
}
