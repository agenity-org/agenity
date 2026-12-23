package runtimehttp

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/runtime"
	"github.com/agenity-org/agenity/internal/vault"
)

// Without containers a sign-in lands in the daemon's own home. The screen must
// see it there, wait for the new one when an old one exists, and keep no copy.
// It used to answer "credentials never appeared" after a sign-in that worked.
func TestLoginSubmitWithoutContainers(t *testing.T) {
	home, state := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("CHEPHERD_FORCE_BAREEXEC", "1")
	cred := filepath.Join(home, ".claude", ".credentials.json")
	if err := os.MkdirAll(filepath.Dir(cred), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cred, []byte(`{"claudeAiOauth":{"accessToken":"old"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	rt, err := runtime.New(state)
	if err != nil {
		t.Fatal(err)
	}
	v, err := vault.Open(filepath.Join(state, "vault.json"))
	if err != nil {
		t.Fatal(err)
	}
	s := New(rt)
	s.Vault = v
	// Stands in for claude-code: takes the code, then writes the sign-in.
	if _, _, err := rt.Spawn(runtime.SpawnSpec{
		Name: "login", AgentSlug: "sovereign-shell", Team: "default", Role: runtime.RoleWorker, Cwd: t.TempDir(),
		AgentArgs: []string{"-c", `read -r code; sleep 1; printf '{"claudeAiOauth":{"accessToken":"%s"}}' "$code" > "$HOME/.claude/.credentials.json"; sleep 60`},
	}); err != nil {
		t.Fatalf("spawn: %v", err)
	}
	t.Cleanup(func() { _ = rt.Stop("login") })

	rec := httptest.NewRecorder()
	s.claudeLoginSubmit(rec, httptest.NewRequest(http.MethodPost, "/api/v1/claude-tokens/login-submit/login", strings.NewReader(`{"code":"new"}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	var got struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || got.ID != "host" {
		t.Errorf("answer %s, want the id host", rec.Body)
	}
	if b, _ := os.ReadFile(cred); !strings.Contains(string(b), `"new"`) {
		t.Errorf("the screen answered before the new sign-in was there: %s", b)
	}
	if n := len(v.ListByProvider("claude-oauth")); n != 0 {
		t.Errorf("%d copies of the sign-in in the vault, want none", n)
	}
}
