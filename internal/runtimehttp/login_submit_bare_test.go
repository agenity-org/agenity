package runtimehttp

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Without containers a sign-in lands in the daemon's own home. The screen must
// see it there, wait for the new one when an old one exists, take no other
// change of the file for a sign-in, let claude-code note who signed in before it
// is stopped, and keep no copy.
// It used to answer "credentials never appeared" after a sign-in that worked.
func TestLoginSubmitWithoutContainers(t *testing.T) {
	// Stands in for claude-code: takes the code, then writes the sign-in.
	s, home := signInServer(t, `read -r code; printf '{"mcpOAuth":{"x":1}}' > "$HOME/.claude/.credentials.json"; sleep 1
printf '{"claudeAiOauth":{"accessToken":"%s"}}' "$code" > "$HOME/.claude/.credentials.json"; sleep 1
printf '{"oauthAccount":{"emailAddress":"a@example.org"},"hasCompletedOnboarding":true}' > "$HOME/.claude.json"; sleep 60`)
	cred := filepath.Join(home, ".claude", ".credentials.json")
	if err := os.MkdirAll(filepath.Dir(cred), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cred, []byte(`{"claudeAiOauth":{"accessToken":"old"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	s.signIns.limit = time.Second // shorter than the submit: it must not cut one that is under way

	name := beginSignIn(t, s)
	rec := call(t, s, http.MethodPost, "/api/v1/claude-tokens/login-submit/"+name, `{"code":"new"}`)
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
	if _, err := os.Stat(filepath.Join(home, ".claude.json")); err != nil {
		t.Error("claude-code was stopped before it noted who signed in")
	}
	if n := len(s.Vault.ListByProvider("claude-oauth")); n != 0 {
		t.Errorf("%d copies of the sign-in in the vault, want none", n)
	}
	if helperRuns(home) {
		t.Error("the helper still runs after the sign-in")
	}
}

// The first submit ran out of time and the sign-in came after it. A second
// submit finds it, because it is compared with the token from the beginning.
func TestLoginSubmitAgainAfterASlowSignIn(t *testing.T) {
	s, home := signInServer(t, "sleep 60")
	name := beginSignIn(t, s)
	for path, body := range map[string]string{
		filepath.Join(home, ".claude", ".credentials.json"): `{"claudeAiOauth":{"accessToken":"new"}}`,
		filepath.Join(home, ".claude.json"):                 `{"oauthAccount":{},"hasCompletedOnboarding":true}`,
	} {
		_ = os.MkdirAll(filepath.Dir(path), 0o700)
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	rec := call(t, s, http.MethodPost, "/api/v1/claude-tokens/login-submit/"+name, `{"code":"new"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
}
