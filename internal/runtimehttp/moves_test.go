package runtimehttp

import (
	"crypto/ed25519"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/line"
	"github.com/agenity-org/agenity/internal/register"
	"github.com/agenity-org/agenity/internal/runtime"
)

// Nobody has signed in to an account in the cluster yet: the settings ask for that, and "Not now" is kept for the person at
// the server.
func TestTheQuestionForASignInInTheClusterIsPutAway(t *testing.T) {
	s, _ := claudeServer(t, "echo 'bypass permissions on'; sleep 60")
	signedInTo(t, s.rt.StateDir(), "claude-1")
	host, err := line.NewHost(ed25519.NewKeyFromSeed(make([]byte, 32)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(host.Close)
	s.rt.RunElsewhere(host, map[string]runtime.FarPlace{"kubernetes": {Place: &computers{}, Door: "ws://daemon.example/line", Brought: true, SignIns: true, Apart: true}})
	asks := func(rec *httptest.ResponseRecorder) {
		t.Helper()
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"sign_ins":[{"account":"claude-1"`) {
			t.Errorf("the settings do not ask: %d %s", rec.Code, rec.Body)
		}
	}
	asks(call(t, s, http.MethodGet, "/api/v1/setup", ""))
	asks(call(t, s, http.MethodPut, "/api/v1/setup", `{"sign_in_later":"claude-1"}`))
	if kept, _ := os.ReadFile(filepath.Join(s.rt.StateDir(), "shifts.json")); !strings.Contains(string(kept), `"later":{"claude-1":""}`) {
		t.Errorf("the server keeps %s", kept)
	}
}

// Where the cluster takes agents, the page says how many still share the one container, and a person can
// turn off that they move by themselves. "Continue with" names the places of an agent, and says why one
// cannot be.
func TestThePageMovesAnAgent(t *testing.T) {
	t.Setenv("CHEPHERD_FORCE_BAREEXEC", "1") // all agents of this installation share one container
	program := filepath.Join(t.TempDir(), "opencode")
	if err := os.WriteFile(program, []byte("#!/bin/sh\nexec cat\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	shipped, err := os.ReadFile("../register/shipped/programs.yaml")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("CHEPHERD_REGISTER_DIR", t.TempDir())
	if err := os.WriteFile(filepath.Join(os.Getenv("CHEPHERD_REGISTER_DIR"), "programs.yaml"), []byte(strings.ReplaceAll(string(shipped), "/usr/local/bin/opencode", program)), 0o644); err != nil {
		t.Fatal(err)
	}
	register.Changed()
	h := newHousehold(t)
	h.rt.SetVault(oneKey{})
	if _, _, err := h.rt.Spawn(runtime.SpawnSpec{Name: "ada", AgentSlug: "opencode", Team: "crew", Cwd: h.repos + "/a", ByPerson: true, StatSheet: runtime.AgentStatSheet{ModelTier: "deepseek/deepseek-flash"}}); err != nil {
		t.Fatal(err)
	}
	ask := func(handler http.HandlerFunc, method, path string, body any, code int, says string) {
		t.Helper()
		if rec := h.ask(handler, method, path, body); rec.Code != code || !strings.Contains(rec.Body.String(), says) {
			t.Errorf("%s %s %v: want %d and %q, got %d %s", method, path, body, code, says, rec.Code, rec.Body)
		}
	}
	const onto, setup = "/api/v1/sessions/ada/continue", "/api/v1/setup"
	if rec := h.ask(h.person.setup, http.MethodGet, setup, nil); strings.Contains(rec.Body.String(), `"moves"`) {
		t.Errorf("without a cluster the page says %s", rec.Body)
	}
	if rec := h.ask(h.person.sessionByName, http.MethodGet, onto, nil); strings.Contains(rec.Body.String(), `"places"`) {
		t.Errorf("without a cluster there is %s", rec.Body)
	}
	ask(h.person.sessionByName, http.MethodPost, onto, map[string]any{"place": "kubernetes"}, http.StatusUnprocessableEntity, "This agent cannot run there.")

	host, err := line.NewHost(ed25519.NewKeyFromSeed(make([]byte, 32)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(host.Close)
	h.rt.RunElsewhere(host, map[string]runtime.FarPlace{"kubernetes": {Place: &computers{}, Door: "ws://daemon.example/line", Brought: true}})
	ask(h.person.setup, http.MethodGet, setup, nil, http.StatusOK, `"moves":{"place":"kubernetes","on":true,"share":1}`)
	ask(h.person.changeSetup, http.MethodPut, setup, map[string]any{"moves": false}, http.StatusOK, `"moves":{"place":"kubernetes","on":false,"share":1}`)
	ask(h.person.setup, http.MethodGet, setup, nil, http.StatusOK, `"on":false`)
	ask(h.person.changeSetup, http.MethodPut, setup, map[string]any{"moves": true}, http.StatusOK, `"on":true`)

	const why = "It works in no repository that Agenity can send its work to, and what is not on a Git server is lost there when its computer breaks."
	ask(h.person.sessionByName, http.MethodGet, onto, nil, http.StatusOK, `"places":[{"id":"here","name":"In this installation, with the others","now":true},{"id":"kubernetes","name":"In a container of its own","why":"`+why+`"`)
	ask(h.person.sessionByName, http.MethodPost, onto, map[string]any{"place": "kubernetes"}, http.StatusUnprocessableEntity, "It cannot move now. "+why)
	ask(h.person.sessionByName, http.MethodPost, onto, map[string]any{"place": "iogrid"}, http.StatusUnprocessableEntity, "This agent cannot run there.")
	ask(h.person.sessionByName, http.MethodPost, onto, map[string]any{"place": "here"}, http.StatusOK, "")
	if ada := h.agents()["ada"]; ada["continues"] != nil {
		t.Errorf("it goes somewhere: %v", ada["continues"])
	}
}
