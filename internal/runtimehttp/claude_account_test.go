package runtimehttp

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The page says who is signed in, and when that has ended.
func TestTheClaudeAccountSaysItsAddressAndItsEnd(t *testing.T) {
	s, home := signInServer(t, "")
	lists := func() string { return call(t, s, http.MethodGet, "/api/v1/claude-tokens", "").Body.String() }
	if got := lists(); !strings.Contains(got, `"shared":true`) || !strings.Contains(got, `"tokens":[]`) {
		t.Errorf("nobody is signed in, and it says %s", got)
	}
	settings, signIn := filepath.Join(home, ".claude.json"), filepath.Join(home, ".claude", ".credentials.json")
	if err := os.MkdirAll(filepath.Dir(signIn), 0o700); err != nil {
		t.Fatal(err)
	}
	for path, text := range map[string]string{
		settings: `{"oauthAccount":{"emailAddress":"a@example.org"}}`,
		signIn:   `{"claudeAiOauth":{"accessToken":"secret-one","refreshToken":"secret-two","expiresAt":1}}`,
	} {
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	got := lists()
	if !strings.Contains(got, `"address":"a@example.org"`) || strings.Contains(got, `"ended"`) {
		t.Errorf("somebody is signed in, and it says %s", got)
	}
	if strings.Contains(got, "secret") {
		t.Error("a token is on the page")
	}
	// What claude-code leaves when the sign-in cannot be renewed.
	if err := os.WriteFile(signIn, []byte(`{"claudeAiOauth":{"accessToken":"","refreshToken":"","expiresAt":0}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := lists(); !strings.Contains(got, `"ended":true`) {
		t.Errorf("the sign-in has ended, and it says %s", got)
	}
}

// An account that is connected again stays one account, with the name a person gave it.
func TestConnectingAgainMakesNoSecondAccount(t *testing.T) {
	s, home := signInServer(t, "")
	settings := filepath.Join(home, "settings.json")
	if err := os.WriteFile(settings, []byte(`{"oauthAccount":{"emailAddress":"new@example.org"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	for before, want := range map[string]string{
		"Work":                            "Work",
		"old@example.org":                 "new@example.org",
		"oauth-captured-2026-01-01-10:00": "new@example.org",
	} {
		first, _, err := s.keepSignIn("", before, "one", settings)
		if err != nil {
			t.Fatal(err)
		}
		id, name, err := s.keepSignIn(first, "", "two", settings)
		if err != nil || id != first || name != want {
			t.Errorf("%s connected again: %s %q, %v; want the same account as %q", before, id, name, err, want)
		}
		if v, _ := s.Vault.GetValue(id); v != "two" {
			t.Errorf("%s has the sign-in %q, want the new one", before, v)
		}
	}
	if n := len(s.Vault.ListByProvider("claude-oauth")); n != 3 {
		t.Errorf("%d accounts, want 3", n)
	}
	if id, name, _ := s.keepSignIn("host", "", "three", settings); id == "host" || name != "new@example.org" {
		t.Errorf("in the place of the machine's sign-in there is %s %q, want one more account", id, name)
	}
}
