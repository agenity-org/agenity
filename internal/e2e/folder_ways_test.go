package e2e

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// house is a daemon in the home of a person, who has started the agent "lead" in a
// clone. That agent asks for others through its tools.
type house struct {
	t                *testing.T
	bin, home, state string
	*startedDaemon          // the one that runs now
	token            string // of the person; with it, a call counts for the agent that it names
	asked            int
}

// starts ends the daemon, if one runs, and starts it with these arguments. The agents
// of the start before stay away.
func (h *house) starts(args ...string) {
	h.t.Helper()
	if h.startedDaemon != nil {
		h.stop()
	}
	h.startedDaemon = startDaemon(h.t, h.bin, h.state, []string{"HOME=" + h.home}, append([]string{"--no-shepherd", "--agents-come-back=false"}, args...)...)
	h.serves(h.http, "/healthz")
	token, err := os.ReadFile(filepath.Join(h.state, "auth.printed"))
	if err != nil {
		h.t.Fatal(err)
	}
	h.token = string(token)
	clone := filepath.Join(h.state, "workspaces/clone")
	if err := os.MkdirAll(clone, 0o700); err != nil {
		h.t.Fatal(err)
	}
	h.person("lead", clone)
}

// startsShepherd is starts with the shepherd that the daemon can start by itself.
func (h *house) startsShepherd(args ...string) {
	h.t.Helper()
	h.starts(append([]string{"--no-shepherd=false", "--agent", "sovereign-shell"}, args...)...)
	for end := time.Now().Add(15 * time.Second); !strings.Contains(h.output(), "Default shepherd spawned"); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			h.t.Fatalf("no shepherd:\n%s", h.output())
		}
	}
}

func (h *house) post(address, agent string, body any) (int, string) {
	h.t.Helper()
	b, _ := json.Marshal(body)
	req, err := http.NewRequest(http.MethodPost, "http://"+address, strings.NewReader(string(b)))
	if err != nil {
		h.t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Chepherd-Agent", agent)
	req.Header.Set("Authorization", "Bearer "+h.token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		h.t.Fatal(err)
	}
	defer resp.Body.Close()
	if b, err = io.ReadAll(resp.Body); err != nil {
		h.t.Fatal(err)
	}
	return resp.StatusCode, string(b)
}

// person starts an agent in a folder, or without one.
func (h *house) person(name, folder string) {
	h.t.Helper()
	body := map[string]any{"name": name, "agent": "sovereign-shell"}
	if folder != "" {
		body["cwd"] = folder
	}
	if code, answer := h.post(h.http+"/api/v1/sessions", "", body); code != http.StatusCreated {
		h.t.Fatalf("a person cannot start %s in %q: %d %s\n%s", name, folder, code, answer, h.output())
	}
}

// agent lets the lead start another one in a folder.
func (h *house) agent(folder string, may bool) (answer string) {
	h.t.Helper()
	h.asked++
	_, answer = h.post(h.mcp+"/mcp", "lead", map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": map[string]any{
		"name": "agenity.spawn", "arguments": map[string]any{"name": "peer-" + strings.Repeat("i", h.asked), "agent": "sovereign-shell", "cwd": folder}}})
	if is := strings.Contains(answer, `"isError":false`); is != may {
		h.t.Errorf("an agent starts one in %s: %v, want %v: %s", folder, is, may, answer)
	}
	return answer
}

func newHouse(t *testing.T, state string, folders ...string) *house {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	home := filepath.Join(dir, "home/me") // the folder above it holds nothing else
	if !filepath.IsAbs(state) {
		state = filepath.Join(home, state)
	}
	for _, dir := range folders {
		if err := os.MkdirAll(filepath.Join(home, dir), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	return &house{t: t, bin: buildDaemon(t), home: home, state: state}
}

// A refusal tells an agent whom to ask, and what the person can do then has to
// work with the program that they start.
func TestTheWaysToAllowAFolderWork(t *testing.T) {
	h := newHouse(t, ".local/state/chepherd", "repos/b/sub", "elsewhere", "named")
	repos, elsewhere, named := filepath.Join(h.home, "repos"), filepath.Join(h.home, "elsewhere"), filepath.Join(h.home, "named")

	h.starts("--cwd", repos)
	h.agent(repos, true)
	h.agent(filepath.Join(repos, "b"), true)
	h.agent(filepath.Join(repos, "b/sub"), true)
	h.agent(h.state, false)
	h.agent(h.home, false)
	answer := h.agent(elsewhere, false)
	for _, word := range []string{elsewhere, "Ask the person", "--cwd"} {
		if !strings.Contains(answer, word) {
			t.Errorf("the refusal does not say %q: %s", word, answer)
		}
	}
	if strings.Contains(answer, "/api/") || strings.Contains(answer, "POST") {
		t.Errorf("the refusal shows the agent the way of the person: %s", answer)
	}
	h.person("once", elsewhere)
	h.agent(elsewhere, true)

	h.starts("--cwd", h.home) // it holds the state folder
	h.agent(h.home, false)
	h.agent(repos, false)
	h.agent(elsewhere, true) // as before the restart

	here, err := os.Getwd() // of the daemon too, and nobody named it
	if err != nil {
		t.Fatal(err)
	}
	h.starts()
	h.agent(here, false)
	h.agent(repos, false)

	// The shepherd that the daemon starts by itself is not a person's choice,
	// unless the person has named its folder.
	h.startsShepherd()
	h.agent(here, false)
	h.startsShepherd("--cwd", named)
	h.starts()
	h.agent(named, true)
	h.agent(here, false)
}

// The home of a person holds more than work: keys, sign-ins, mails. No agent gets
// it because it was named once, wherever Agenity keeps its own data.
func TestAHomeIsAllowedToNobody(t *testing.T) {
	h := newHouse(t, filepath.Join(t.TempDir(), "state"), ".ssh", "repos")
	real := h.home
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	refused := func(when string) {
		t.Helper()
		h.agent(filepath.Join(real, ".ssh"), false)
		h.agent(filepath.Join(link, ".ssh"), false)
		h.agent(filepath.Dir(real), false)
		if answer := h.agent(real, false); !strings.Contains(answer, "home of the person") || strings.Contains(answer, "--cwd") {
			t.Errorf("%s: the refusal of the home: %s", when, answer)
		}
	}
	for _, home := range []string{real, link} { // as the environment names it
		h.home = home
		for _, named := range []string{real, link, filepath.Dir(real)} {
			h.starts("--cwd", named)
			refused("the home is " + home + ", --cwd " + named)
		}
		h.starts()
		h.person("nowhere", "") // it begins in the home
		refused("the home is " + home + ", and a person has started an agent without a folder")
		h.starts()
		refused("the same after a restart")
	}
	h.person("once", filepath.Join(real, "repos"))
	h.agent(filepath.Join(real, "repos"), true)
}
