package runtimehttp

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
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
	// Stands in for claude-code: takes the code, writes the sign-in, notes a key that
	// comes unasked, and shows the pages after it as 2.1.185 printed them: one that
	// asks for Enter, and "terminal setup?", where "Yes" is marked and would change the
	// settings of the person's editor.
	t.Setenv("TERM", "linux")
	t.Setenv("TERM_PROGRAM", "vscode")
	for _, name := range []string{"CHEPHERD_HUB_TURN_SECRET", "ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN", "CLAUDE_CODE_OAUTH_TOKEN", "ANTHROPIC_BASE_URL"} {
		t.Setenv(name, "made-up")
	}
	var recorded map[string][][2]string
	b, err := os.ReadFile("../runtime/testdata/claude_first_questions.json")
	if err != nil || json.Unmarshal(b, &recorded) != nil || len(recorded["2.1.185 first-run"]) < 4 {
		t.Fatalf("no recording: %v", err)
	}
	pages := t.TempDir()
	for n, step := range recorded["2.1.185 first-run"] {
		if err := os.WriteFile(filepath.Join(pages, strconv.Itoa(n)), []byte(step[1]), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	s, home := signInServer(t, `printf '%s %s' "$TERM" "$TERM_PROGRAM$CHEPHERD_HUB_TURN_SECRET$ANTHROPIC_API_KEY$ANTHROPIC_AUTH_TOKEN$CLAUDE_CODE_OAUTH_TOKEN$ANTHROPIC_BASE_URL" > "$HOME/terminal"
read -r code; printf '{"mcpOAuth":{"x":1}}' > "$HOME/.claude/.credentials.json"; sleep 1
printf '{"claudeAiOauth":{"accessToken":"%s"}}' "$code" > "$HOME/.claude/.credentials.json"; sleep 1
stty raw -echo min 0 time 10; dd bs=1 count=1 > "$HOME/unasked" 2>/dev/null; stty min 1
key() { dd bs=1 count=$1 2>/dev/null >> "$HOME/keys"; }
cat `+pages+`/0 `+pages+`/1; key 1; cat `+pages+`/2; key 3; cat `+pages+`/3; key 1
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
	if b, err := os.ReadFile(filepath.Join(home, "unasked")); err != nil || len(b) != 0 {
		t.Errorf("claude-code got %q before it asked for a key (%v)", b, err)
	}
	if b, _ := os.ReadFile(filepath.Join(home, "keys")); string(b) != "\r\x1b[B\r" {
		t.Errorf("after the code claude-code got %q, want Enter, and Down and Enter for \"No, maybe later\"", b)
	}
	if b, _ := os.ReadFile(filepath.Join(home, "terminal")); string(b) != "xterm-256color " {
		t.Errorf("TERM, TERM_PROGRAM, the daemon's own secret and the keys of claude-code are %q", b)
	}
	if n := len(s.Vault.ListByProvider("claude-oauth")); n != 0 {
		t.Errorf("%d copies of the sign-in in the vault, want none", n)
	}
	if helperRuns(home) {
		t.Error("the helper still runs after the sign-in")
	}
}

// Where the first run of claude-code is over it prints no address by itself, and is
// started as "claude auth login". That one ends after the code, also after a wrong one.
func TestSignInWhereTheFirstRunIsOver(t *testing.T) {
	s, home := signInServer(t, `[ "$*" = "auth login" ] || { echo "$*" > "$HOME/args"; sleep 60; }
printf 'visit: https://claude.com/cai/oauth/authorize?code=true&state=abc\r\nPaste code here if prompted > '
read -r code; [ "$code" = good ] || { echo "Login failed"; exit 1; }
printf '{"oauthAccount":{"emailAddress":"a@example.org"},"hasCompletedOnboarding":true}' > "$HOME/.claude.json"
mkdir -p "$HOME/.claude"; printf '{"claudeAiOauth":{"accessToken":"new"}}' > "$HOME/.claude/.credentials.json"`)
	if err := os.WriteFile(filepath.Join(home, ".claude.json"), []byte(`{"hasCompletedOnboarding":true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		code, says string
		status     int
	}{{"wrong", signInRefused, http.StatusNotFound}, {"good", `"id":"host"`, http.StatusOK}} {
		name, start := beginSignIn(t, s), time.Now()
		eventually(t, "the address", func() bool {
			return strings.Contains(call(t, s, http.MethodGet, "/api/v1/claude-tokens/login-url/"+name, "").Body.String(), "oauth/authorize")
		})
		rec := call(t, s, http.MethodPost, "/api/v1/claude-tokens/login-submit/"+name, `{"code":"`+c.code+`"}`)
		if rec.Code != c.status || !strings.Contains(rec.Body.String(), c.says) {
			t.Errorf("%s: %d %s, want %d and %s", c.code, rec.Code, rec.Body, c.status, c.says)
		}
		if took := time.Since(start); took > 15*time.Second {
			t.Errorf("%s: the answer took %s", c.code, took)
		}
		if rec := call(t, s, http.MethodGet, "/api/v1/claude-tokens/login-url/"+name, ""); rec.Code != http.StatusNotFound {
			t.Errorf("%s: the helper is still there: %d", c.code, rec.Code)
		}
	}
}

// What claude-code 2.1.357 printed after a wrong code, and after one that is not whole. It
// waits after both, so nothing but its words says so. The person waited 40 seconds.
func TestAWrongCodeIsSaidAtOnce(t *testing.T) {
	var recorded map[string]string
	b, err := os.ReadFile("../runtime/testdata/claude_refuses_a_code.json")
	if err != nil || json.Unmarshal(b, &recorded) != nil || len(recorded) != 3 {
		t.Fatalf("no recording: %v", err)
	}
	for name, printed := range recorded {
		if refused, notWhole := refusedCode([]byte(printed)); refused != (name == "refused") || notWhole == refused {
			t.Errorf("%s: read as refused %v, not whole %v", name, refused, notWhole)
		}
	}
	pages := t.TempDir()
	for file, name := range map[string]string{"half": "not whole", "wrong": "refused"} {
		if err := os.WriteFile(filepath.Join(pages, file), []byte(recorded[name]), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	s, home := signInServer(t, `while read -r code; do
if [ "$code" != good ]; then sleep 1; cat `+pages+`/"$code"; continue; fi
printf '{"oauthAccount":{"emailAddress":"a@example.org"},"hasCompletedOnboarding":true}' > "$HOME/.claude.json"
mkdir -p "$HOME/.claude"; printf '{"claudeAiOauth":{"accessToken":"new"}}' > "$HOME/.claude/.credentials.json"; done`)
	submit := func(name, code string) (int, string) {
		start := time.Now()
		rec := call(t, s, http.MethodPost, "/api/v1/claude-tokens/login-submit/"+name, `{"code":"`+code+`"}`)
		if took := time.Since(start); took > 10*time.Second {
			t.Errorf("%s: the answer took %s", code, took)
		}
		return rec.Code, strings.TrimSpace(rec.Body.String())
	}
	name := beginSignIn(t, s)
	if status, says := submit(name, "wrong"); status != http.StatusNotFound || says != signInRefused {
		t.Errorf("a wrong code: %d %s", status, says)
	}
	if helperRuns(home) {
		t.Error("the helper still runs after a wrong code, and its link is no good any more")
	}
	name = beginSignIn(t, s)
	for range 2 {
		if status, says := submit(name, "half"); status != http.StatusUnprocessableEntity || says != signInNotWhole {
			t.Errorf("a code that is not whole: %d %s", status, says)
		}
	}
	if status, says := submit(name, "good"); status != http.StatusOK || !strings.Contains(says, `"id":"host"`) {
		t.Errorf("the whole code after it: %d %s", status, says)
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
