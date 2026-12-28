package cmd

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/discovery/signintest"
	"github.com/agenity-org/agenity/internal/mcpserver"
	"github.com/agenity-org/agenity/internal/register"
	"github.com/agenity-org/agenity/internal/runtime"
	"github.com/agenity-org/agenity/internal/runtimehttp"
)

// The whole way, with a browser that keeps cookies, with real git, and with this program as
// the one that git asks: a person signs in, an agent works, the token ends, the agent works on,
// and the person takes the sign-in back.
func TestAnAgentWorksWithASignIn(t *testing.T) {
	home, state, entries := t.TempDir(), t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("CHEPHERD_FORCE_BAREEXEC", "1")
	h := signintest.New(t)
	h.Lasts = 2 * time.Second
	if err := os.WriteFile(filepath.Join(entries, "git.yaml"), []byte(h.Entry("company", "")), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CHEPHERD_REGISTER_DIR", entries)
	register.Changed()
	t.Cleanup(register.Changed)
	rt, err := runtime.New(state)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(rt.Close)
	tools := httptest.NewServer(mcpserver.New(rt).Handler())
	defer tools.Close()
	t.Setenv("CHEPHERD_MCP_URL", "ws"+strings.TrimPrefix(tools.URL, "http")+"/mcp/ws")
	pages := runtimehttp.New(rt)
	page := httptest.NewServer(pages.Handler())
	defer page.Close()
	pages.PublicURL = page.URL
	h.Back = page.URL + "/api/v1/git-accounts/callback"

	jar, _ := cookiejar.New(nil)
	browser := &http.Client{Jar: jar}
	ask := func(method, path string, body, out any) {
		t.Helper()
		text, _ := json.Marshal(body)
		req, _ := http.NewRequest(method, page.URL+path, bytes.NewReader(text))
		req.Header.Set("Origin", page.URL)
		r, err := browser.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer r.Body.Close()
		if said, _ := io.ReadAll(r.Body); r.StatusCode/100 != 2 || json.Unmarshal(said, out) != nil {
			t.Fatalf("%s %s: %s %s", method, path, r.Status, said)
		}
	}
	var to struct{ Address string }
	ask(http.MethodPost, "/api/v1/git-accounts/sign-in", map[string]string{"server": "company", "from": "setup"}, &to)
	r, err := browser.Get(to.Address)
	if err != nil {
		t.Fatal(err)
	}
	_ = r.Body.Close()
	if at := r.Request.URL.String(); at != page.URL+"/app/?setup=git&git=connected" {
		t.Fatalf("the browser is at %s", at)
	}
	var list struct {
		Providers []struct{ ID, Login string }
	}
	ask(http.MethodGet, "/api/v1/git-providers", nil, &list)
	if len(list.Providers) != 1 || list.Providers[0].Login != "ada" {
		t.Fatalf("the accounts are %+v", list)
	}

	const work = `env > ../env
git fetch -q origin && git commit -q --allow-empty -m one && git push -q origin HEAD:refs/heads/one
sleep 3
git commit -q --allow-empty -m two && git push -q origin HEAD:refs/heads/two
until test -e ../back; do sleep 0.1; done
git push origin HEAD:refs/heads/three > ../said 2>&1
echo $? > ../end
sleep 60`
	var agent struct{ Cwd string }
	ask(http.MethodPost, "/api/v1/sessions", map[string]any{"name": "a", "agent": "sovereign-shell", "provider_id": list.Providers[0].ID, "clone_url": h.Repository(), "agent_args": []string{"-c", work}}, &agent)
	t.Cleanup(func() { _ = rt.Stop("a") })
	near := filepath.Join(state, "workspaces")
	read := func(name string) string { b, _ := os.ReadFile(filepath.Join(near, name)); return string(b) }
	until := func(what string, ok func() bool) {
		t.Helper()
		for end := time.Now().Add(20 * time.Second); !ok(); time.Sleep(50 * time.Millisecond) {
			if time.Now().After(end) {
				t.Fatalf("never happened: %s", what)
			}
		}
	}
	until("the first push", func() bool { return h.Has("one") != "" })
	if env := read("env"); strings.Contains(env, "leakme") || !strings.Contains(env, "AGENITY_GIT_ASK_") {
		t.Errorf("the environment of the agent is %s", env)
	}
	before := h.Renewals()
	until("the push after the token has ended", func() bool { return h.Has("two") != "" })
	if h.Renewals() == before {
		t.Error("nothing was renewed")
	}
	h.TakeBack()
	time.Sleep(3 * time.Second)
	if err := os.WriteFile(filepath.Join(near, "back"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	until("the end of the third push", func() bool { return read("end") != "" })
	if said := read("said"); strings.TrimSpace(read("end")) == "0" || !strings.Contains(said, "has ended. Sign in there again") || strings.Contains(said, "Username") || h.Has("three") != "" {
		t.Errorf("the agent reads %s", said)
	}
	config, err := os.ReadFile(filepath.Join(runtime.WorkspaceDir(state, h.Repository()), ".git", "config"))
	if err != nil || strings.Contains(string(config), "leakme") {
		t.Errorf("the settings of the clone are %s, %v", config, err)
	}
}

func TestWhatGitHearsWithoutALogin(t *testing.T) {
	const asks = "protocol=https\nhost=git.example.com\n\n"
	answer := func() (string, error) {
		var out bytes.Buffer
		err := gitLogin(strings.NewReader(asks), &out)
		return out.String(), err
	}
	// A person who runs git in the clone: git asks them, as it does without Agenity.
	t.Setenv("CHEPHERD_TOKEN", "")
	t.Setenv("CHEPHERD_MCP_URL", "ws://127.0.0.1:1/mcp/ws")
	if out, err := answer(); err == nil || out != "" {
		t.Errorf("a person hears %q, %v", out, err)
	}
	// An agent: git ends, and does not wait at the terminal for a name.
	t.Setenv("CHEPHERD_TOKEN", "made-up")
	if out, err := answer(); err == nil || out != "quit=1\n" {
		t.Errorf("without a daemon it is %q, %v", out, err)
	}
	daemon := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/git-login" || r.Header.Get("Authorization") != "Bearer made-up" || r.FormValue("server") != "https://git.example.com" {
			t.Errorf("it asks %s for %q", r.URL, r.FormValue("server"))
		}
		http.Error(w, "No login here.", http.StatusForbidden)
	}))
	defer daemon.Close()
	t.Setenv("CHEPHERD_MCP_URL", "ws"+strings.TrimPrefix(daemon.URL, "http")+"/mcp/ws")
	t.Setenv("http_proxy", "http://127.0.0.1:1")
	if out, err := answer(); fmt.Sprint(err) != "No login here." || out != "quit=1\n" {
		t.Errorf("a refusal is %q, %v", out, err)
	}
}
