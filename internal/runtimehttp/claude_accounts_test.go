package runtimehttp

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/agenity-org/agenity/internal/persistence/sqlite"
	"github.com/agenity-org/agenity/internal/ptyhost/session"
	"github.com/agenity-org/agenity/internal/runtime"
	"github.com/agenity-org/agenity/internal/vault"
)

// asClaude is how a stand-in for Claude Code or for the program that runs containers begins: it
// says who is signed in, and signs in, in the folder that the real one takes for that. Whatever
// a person types is a good code.
const asClaude = `
case "$0 $1" in *"/claude --version") echo '2.1.357 (Claude Code)'; exit 0 ;; esac
login=${CLAUDE_SECURESTORAGE_CONFIG_DIR:-${CLAUDE_CONFIG_DIR:-$HOME/.claude}}
for a; do case "$login $a" in
/home/agent/*:/home/agent:rw*) login=${a%:/home/agent:*}/${login#/home/agent/} ;;
"/run/claude-login "*:/run/claude-login:rw*) login=${a%:/run/claude-login:*} ;;
esac; done
case "$*" in
*"auth status") if [ -s "$login/.credentials.json" ]; then echo '{"loggedIn": true, "email": "ann@example.org", "subscriptionType": "max"}'; else echo '{"loggedIn": false}'; fi; exit 0 ;;
*"auth login") printf 'Paste code here if prompted > '; read -r code; echo made-up > "$login/.credentials.json"; exit 0 ;;
*"auth logout") rm -f "$login/.credentials.json"; exit 0 ;;
esac
`

// claudeServer is a daemon without containers where a shell script stands in for claude-code.
func claudeServer(t *testing.T, script string) (s *Server, home string) {
	t.Helper()
	if _, err := os.Stat("/usr/bin/claude"); err == nil {
		t.Skip("a real claude-code lies at /usr/bin/claude and would run in place of the script")
	}
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "claude"), []byte("#!/bin/sh\n"+asClaude+script+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	s, home, state := bareServer(t)
	t.Cleanup(s.rt.EndClaudeLogins)
	v, err := vault.Open(filepath.Join(state, "vault.json"))
	if err != nil {
		t.Fatal(err)
	}
	s.Vault = v
	return s, home
}

// signedInTo is an account of Claude in a state folder to which somebody is signed in.
func signedInTo(t *testing.T, state, id string) {
	t.Helper()
	for path, body := range map[string]string{
		".claude/.credentials.json": "made-up",
		"account.json":              `{"added":"` + time.Now().Format(time.RFC3339Nano) + `"}`,
	} {
		path = filepath.Join(state, "claude-accounts", id, path)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func call(t *testing.T, s *Server, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)))
	return rec
}

// answered is a call that has to work, and what it answers.
func answered(t *testing.T, s *Server, method, path, body string) (got map[string]any) {
	t.Helper()
	rec := call(t, s, method, path, body)
	if rec.Code/100 != 2 || json.Unmarshal(rec.Body.Bytes(), &got) != nil {
		t.Fatalf("%s %s: %d %s", method, path, rec.Code, rec.Body)
	}
	return got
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

// A person signs in in a window of the page. It is a process of the daemon and no agent: nobody
// sees it among the agents, and no agent can type into it.
func TestAPersonSignsInInAWindow(t *testing.T) {
	s, home := claudeServer(t, "sleep 60")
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
	server := httptest.NewServer(s.Handler())
	defer server.Close()

	accounts := func() []any { return answered(t, s, http.MethodGet, "/api/v1/claude-accounts", "")["accounts"].([]any) }
	if all := accounts(); len(all) != 0 {
		t.Errorf("before the first one there are %v", all)
	}
	login := answered(t, s, http.MethodPost, "/api/v1/claude-logins", "{}")
	id, account := login["id"].(string), login["account"].(string)
	at := "/api/v1/claude-logins/" + id
	if got := answered(t, s, http.MethodGet, at, ""); got["over"] != false || got["signed_in"] != false || got["account"] != account {
		t.Errorf("while it is open: %v", got)
	}

	for _, path := range []string{"/api/v1/sessions", "/api-v08/v1/sessions", "/api/v1/agents", "/api/v1/teams", "/api/v1/memberships",
		"/api/v1/events", "/api/v1/transcript", "/api/v1/inbox", "/api/v1/teams/saved", "/api/v1/workspaces", "/api/v1/peers"} {
		if rec := call(t, s, http.MethodGet, path, ""); strings.Contains(rec.Body.String(), id) || strings.Contains(rec.Body.String(), "claude-login") {
			t.Errorf("%s shows the window: %s", path, rec.Body)
		}
	}
	for _, info := range s.rt.List() { // the tools for agents and the terminal screen read this list
		if info.Name != "worker" {
			t.Errorf("%s is among the agents", info.Name)
		}
	}
	if sess, _ := s.rt.Get(id); sess != nil { // the terminal of an agent and send_to_session ask here
		t.Error("the window can be typed to like an agent")
	}
	if len(hooked) != 1 {
		t.Errorf("the hooks for new agents ran for %v, want only worker", hooked)
	}

	window := &screen{t: t, attach: "ws" + strings.TrimPrefix(server.URL, "http") + at + "/attach"}
	window.connect()
	window.until("Paste code here")
	if err := window.conn.WriteMessage(websocket.BinaryMessage, []byte("the-code\r")); err != nil {
		t.Fatal(err)
	}
	eventually(t, "the window closes", func() bool { return answered(t, s, http.MethodGet, at, "")["over"] == true })
	if got := answered(t, s, http.MethodGet, at, ""); got["signed_in"] != true {
		t.Errorf("afterwards: %v", got)
	}
	all := accounts()
	if len(all) != 1 {
		t.Fatalf("the accounts are %v", all)
	}
	if got := all[0].(map[string]any); got["id"] != account || got["label"] != "ann@example.org" || got["plan"] != "max" || got["ended"] != nil {
		t.Errorf("the account is %v", got)
	}
	if left, _ := os.ReadDir(home); len(left) != 0 {
		t.Errorf("%s was made in the person's home", left[0].Name())
	}

	answered(t, s, http.MethodPatch, "/api/v1/claude-accounts/"+account, `{"name":"Work"}`)
	if got := accounts()[0].(map[string]any); got["label"] != "Work" || got["name"] != "Work" {
		t.Errorf("with a name it is %v", got)
	}
	answered(t, s, http.MethodPost, "/api/v1/sessions", `{"name":"ann","agent":"claude-code","cwd":"`+t.TempDir()+`","claude_token_id":"`+account+`"}`)
	if rec := call(t, s, http.MethodDelete, "/api/v1/claude-accounts/"+account, ""); rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "ann") {
		t.Errorf("an agent works with it: %d %s", rec.Code, rec.Body)
	}
	answered(t, s, http.MethodDelete, "/api/v1/sessions/ann", "")
	answered(t, s, http.MethodDelete, "/api/v1/claude-accounts/"+account, "")
	if all := accounts(); len(all) != 0 {
		t.Errorf("after the removal there are %v", all)
	}
}

// What is closed on the page is closed in the daemon, and the calls for a window reach no agent.
func TestTheCallsForAWindow(t *testing.T) {
	s, _ := claudeServer(t, "sleep 60")
	if _, _, err := s.rt.Spawn(runtime.SpawnSpec{Name: "worker", AgentSlug: "sovereign-shell", Cwd: t.TempDir(), AgentArgs: []string{"-c", "sleep 60"}}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.rt.Stop("worker") })
	login := answered(t, s, http.MethodPost, "/api/v1/claude-logins", "{}")
	at := "/api/v1/claude-logins/" + login["id"].(string)
	answered(t, s, http.MethodDelete, at, "")
	if got := answered(t, s, http.MethodGet, at, ""); got["over"] != true || got["signed_in"] != false {
		t.Errorf("after it was cancelled: %v", got)
	}
	if left, _ := os.ReadDir(filepath.Join(s.rt.StateDir(), "claude-accounts")); len(left) != 0 {
		t.Errorf("%s is left", left[0].Name())
	}
	worker := ""
	for _, info := range s.rt.List() {
		worker = info.ID
	}
	for _, tc := range []struct {
		method, path, body string
		want               int
	}{
		{http.MethodGet, "claude-logins/worker", "", http.StatusNotFound},
		{http.MethodDelete, "claude-logins/worker", "", http.StatusNotFound},
		{http.MethodDelete, "claude-logins/" + worker, "", http.StatusNotFound},
		{http.MethodGet, "claude-logins/" + worker + "/attach", "", http.StatusNotFound},
		{http.MethodGet, "claude-logins", "", http.StatusMethodNotAllowed},
		{http.MethodPost, "claude-logins", "no json", http.StatusBadRequest},
		{http.MethodPost, "claude-logins", `{"account":"claude-1"}`, http.StatusNotFound},
		{http.MethodPost, "claude-logins", `{"account":"../agents"}`, http.StatusNotFound},
		{http.MethodPost, "claude-accounts", "{}", http.StatusMethodNotAllowed},
		{http.MethodPatch, "claude-accounts/claude-1", `{"name":"x"}`, http.StatusNotFound},
		{http.MethodDelete, "claude-accounts/claude-1", "", http.StatusNotFound},
	} {
		if rec := call(t, s, tc.method, "/api/v1/"+tc.path, tc.body); rec.Code != tc.want {
			t.Errorf("%s %s: %d %s, want %d", tc.method, tc.path, rec.Code, rec.Body, tc.want)
		}
	}
	if sess, _ := s.rt.Get("worker"); sess == nil {
		t.Error("the agent was ended")
	}
}

// A person sees how full each subscription is, says what it is for, and lets its agents hand
// over to the next one.
func TestAPersonLooksAfterTheShifts(t *testing.T) {
	s, _ := claudeServer(t, "echo 'bypass permissions on'; sleep 60")
	for _, id := range []string{"claude-1", "claude-2"} {
		signedInTo(t, s.rt.StateDir(), id)
	}
	account := func(id string) map[string]any {
		t.Helper()
		for _, a := range answered(t, s, http.MethodGet, "/api/v1/claude-accounts", "")["accounts"].([]any) {
			if a := a.(map[string]any); a["id"] == id {
				return a
			}
		}
		t.Fatalf("there is no %s", id)
		return nil
	}
	answered(t, s, http.MethodPost, "/api/v1/sessions", `{"name":"ann","agent":"claude-code","cwd":"`+t.TempDir()+`","claude_token_id":"claude-1"}`)
	t.Cleanup(func() { _ = s.rt.Stop("ann") })
	if a, b := account("claude-1"), account("claude-2"); fmt.Sprint(a["agents"], a["next"], a["moves"], a["five_hours"], b["agents"], b["next"]) != "[ann] <nil> <nil> <nil> <nil> true" {
		t.Errorf("they are %v and %v", a, b)
	}

	answered(t, s, http.MethodPatch, "/api/v1/claude-accounts", `{"hand_over":false}`)
	if got := answered(t, s, http.MethodGet, "/api/v1/claude-accounts", ""); got["hand_over"] != false {
		t.Errorf("turned off it says %v", got)
	}
	answered(t, s, http.MethodPatch, "/api/v1/claude-accounts/claude-2", `{"use":"lead"}`)
	if a := account("claude-2"); a["use"] != "lead" || a["next"] != nil {
		t.Errorf("for leads it is %v", a)
	}
	for _, tc := range []struct {
		method, path, body string
		want               int
	}{
		{http.MethodPost, "/claude-1/hand-over", "", http.StatusBadRequest}, // the other one is for leads
		{http.MethodPost, "/claude-2/hand-over", "", http.StatusBadRequest}, // nobody works on it
		{http.MethodPost, "/claude-3/hand-over", "", http.StatusNotFound},
		{http.MethodGet, "/claude-1/hand-over", "", http.StatusMethodNotAllowed},
		{http.MethodDelete, "/claude-2/hand-over", "", http.StatusMethodNotAllowed},
		{http.MethodPatch, "/claude-1/hand-over", `{"name":"x"}`, http.StatusMethodNotAllowed},
		{http.MethodPatch, "/claude-1", `{"use":"everything"}`, http.StatusBadRequest},
		{http.MethodPatch, "/claude-3", `{"use":"lead"}`, http.StatusNotFound},
		{http.MethodPatch, "", `{}`, http.StatusMethodNotAllowed},
	} {
		if rec := call(t, s, tc.method, "/api/v1/claude-accounts"+tc.path, tc.body); rec.Code != tc.want {
			t.Errorf("%s %s: %d %s, want %d", tc.method, tc.path, rec.Code, rec.Body, tc.want)
		}
	}
	answered(t, s, http.MethodPatch, "/api/v1/claude-accounts/claude-2", `{"use":""}`)
	answered(t, s, http.MethodPost, "/api/v1/claude-accounts/claude-1/hand-over", "") // a person may, also when it is turned off
	if a := account("claude-1"); a["moves"] != true {
		t.Errorf("while they hand over it is %v", a)
	}
}

// The vault takes no sign-in for Claude, and shows none from a version before 0.18.
func TestTheVaultHasNoSignInForClaude(t *testing.T) {
	s, _ := claudeServer(t, "sleep 60")
	if rec := call(t, s, http.MethodPost, "/api/v1/vault", `{"provider":"claude-oauth","value":"made up"}`); rec.Code != http.StatusBadRequest || len(s.Vault.List()) != 0 {
		t.Errorf("it is kept: %d %s", rec.Code, rec.Body)
	}
	for _, kind := range []string{"claude-oauth", "openai-api"} {
		if _, err := s.Vault.Set("", kind, kind, "", "made up"); err != nil {
			t.Fatal(err)
		}
	}
	if said := call(t, s, http.MethodGet, "/api/v1/vault", "").Body.String(); strings.Contains(said, "claude-oauth") || !strings.Contains(said, "openai-api") {
		t.Errorf("the vault shows %s", said)
	}
}
