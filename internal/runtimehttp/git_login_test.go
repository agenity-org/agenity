package runtimehttp

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/runtime"
)

// atItsStart is what the agents of these tests do: a login shell reads it. They
// use plain git and nobody can type a password. The results of all are in one file.
const atItsStart = `export GIT_TERMINAL_PROMPT=0
[ -d .git ] || return 0
echo more >> "$CHEPHERD_AGENT_NAME.txt"; git add .
git -c user.name=a -c user.email=a@example.org commit -qm more
git fetch -q origin 2>> "$HOME/errors"; fetch=$?
git push -q origin "HEAD:refs/heads/$CHEPHERD_AGENT_NAME-$$" 2>> "$HOME/errors"; push=$?
echo "$CHEPHERD_AGENT_NAME: fetch $fetch, push $push" >> "$HOME/results"
`

// worked waits for the n-th result of the agents.
func worked(t *testing.T, home string, n int, kind string) {
	t.Helper()
	var lines []string
	for end := time.Now().Add(time.Minute); len(lines) < n; time.Sleep(50 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("%s: no result of the agent after a minute", kind)
		}
		b, _ := os.ReadFile(filepath.Join(home, "results"))
		lines = strings.Split(string(b), "\n")
		lines = lines[:len(lines)-1] // complete ones
	}
	t.Logf("%s: %s", kind, lines[n-1])
	if !strings.HasSuffix(lines[n-1], ": fetch 0, push 0") {
		b, _ := os.ReadFile(filepath.Join(home, "errors"))
		t.Errorf("%s: %s\n%s", kind, lines[n-1], b)
	}
}

// An agent in a clone of an earlier version, whose address held the password,
// could fetch and push with plain git. It still can, however it is started.
func TestEveryStartFetchesAndPushes(t *testing.T) {
	for _, where := range []string{"in the git server too", "only in the clone"} {
		t.Run("password "+where, func(t *testing.T) {
			h := newGitHost(t, "ada", leak+"-secret")
			_, home, state := bareServer(t)
			address := h.withLogin(t, url.UserPassword("ada", leak+"-secret"), "/ada/demo.git")
			old := filepath.Join(state, "workspaces", notInName.ReplaceAllString(address, "-"))
			gitIn(t, state, "clone", "--quiet", "--depth=1", address, old)
			server := h.url
			if where != "only in the clone" {
				server = address
			}
			if err := runtime.SaveGitProviders(state, []*runtime.GitProvider{{ID: "gitea:" + server, Kind: "gitea", RepoURL: server, DisplayName: server}}); err != nil {
				t.Fatal(err)
			}
			writeFile(t, filepath.Join(state, "teams", "crew", "apply.json"), `{"template":"t","team":"crew","cwd":"`+old+`","members":[{"name":"saved","agent":"sovereign-shell","role":"worker","cwd":"`+old+`","claude_uuid":""}]}`)
			writeFile(t, filepath.Join(state, "catalog", "t.yaml"), "apiVersion: chepherd.io/v1\nkind: TeamProfile\nname: one-shell\ntopology: hub\nmembers:\n  - name: from-template\n    agent: sovereign-shell\n    role: worker\n")
			writeFile(t, filepath.Join(home, ".profile"), atItsStart)
			// A stand-in for claude, the only agent that is resumed, and its sign-in.
			writeFile(t, filepath.Join(home, ".claude", ".credentials.json"), `{"claudeAiOauth":{"accessToken":"made-up","expiresAt":9999999999999}}`)
			bin := t.TempDir()
			writeFile(t, filepath.Join(bin, "claude"), "#!/bin/bash\n. \"$HOME/.profile\"\nsleep 30\n")
			if err := os.Chmod(filepath.Join(bin, "claude"), 0o755); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

			s := startedAgain(t, state)
			t.Cleanup(func() {
				for _, info := range s.rt.List() {
					_ = s.rt.Stop(info.Name)
				}
			})
			for i, start := range []struct{ kind, path, body string }{
				{"one agent", "/api/v1/sessions", `{"name":"single","agent":"sovereign-shell","cwd":"` + old + `"}`},
				{"a team from a template", "/api/v1/templates/one-shell/apply", `{"team":"new","cwd":"` + old + `"}`},
				{"a saved team", "/api/v1/teams/crew/resurrect", `{}`},
				{"a restart", "/api/v1/sessions/saved/restart", ``},
			} {
				if rec := call(t, s, http.MethodPost, start.path, start.body); rec.Code >= 300 || strings.Contains(rec.Body.String(), "runtime.Spawn") {
					t.Fatalf("%s: %d %s", start.kind, rec.Code, rec.Body)
				}
				worked(t, home, i+1, start.kind)
			}
			// As the daemon does it after its own restart (ResumableSessions).
			if _, _, err := s.rt.Spawn(runtime.SpawnSpec{Name: "resumed", AgentSlug: "claude-code", Role: runtime.RoleWorker, Cwd: old, AgentArgs: []string{"--resume", "made-up"}}); err != nil {
				t.Fatal(err)
			}
			worked(t, home, 5, "a resumed agent")
		})
	}
}

// The same in a new clone, for the first agent and for the next one, who starts
// with no word about the git server.
func TestAgentsOfANewCloneFetchAndPush(t *testing.T) {
	login := url.UserPassword("ada", leak+"-secret")
	for name, tc := range map[string]struct{ server, token, repository *url.Userinfo }{
		"password typed in both addresses":  {server: login, repository: login},
		"password typed for the repository": {repository: login},
	} {
		t.Run(name, func(t *testing.T) {
			h := newGitHost(t, "ada", leak+"-secret")
			s, home, _ := bareServer(t)
			writeFile(t, filepath.Join(home, ".profile"), atItsStart)
			host := h.withLogin(t, tc.server, "")
			body, _ := json.Marshal(map[string]string{"kind": "gitea", "repo_url": host, "display_name": host})
			var made struct{ ID string }
			if rec := call(t, s, http.MethodPost, "/api/v1/git-providers", string(body)); json.Unmarshal(rec.Body.Bytes(), &made) != nil || made.ID == "" {
				t.Fatalf("the git server is not accepted: %d %s", rec.Code, rec.Body)
			}
			cwd := startAgent(t, s, map[string]any{"name": "first", "agent": "sovereign-shell", "team": "crew", "provider_id": made.ID, "clone_url": h.withLogin(t, tc.repository, "/ada/demo.git")})
			worked(t, home, 1, "the first agent")
			startAgent(t, s, map[string]any{"name": "next", "agent": "sovereign-shell", "team": "crew", "cwd": cwd})
			worked(t, home, 2, "the next agent")
		})
	}
}

// The token of a stored git server reaches git too. Until now an agent had it
// only as GITHUB_TOKEN and the like, which git does not read.
func TestStoredTokenIsForGitToo(t *testing.T) {
	h := newGitHost(t, "ada", leak+"-token")
	h.mu.Lock()
	h.anyName = true
	h.mu.Unlock()
	s, home, state := bareServer(t)
	writeFile(t, filepath.Join(home, ".profile"), atItsStart)
	if err := runtime.SaveGitProviders(state, []*runtime.GitProvider{{ID: "gitea:" + h.url, Kind: "gitea", RepoURL: h.url, Token: leak + "-token"}}); err != nil {
		t.Fatal(err)
	}
	startAgent(t, s, map[string]any{"name": "first", "agent": "sovereign-shell", "team": "crew", "provider_id": "gitea:" + h.url, "clone_url": h.url + "/ada/demo.git"})
	worked(t, home, 1, "the first agent")
	noPassword(t, s, h, state)
}

// A helper of the machine that stores what it sees must not see a password, not
// from the clone of the daemon and not from the push of an agent.
func TestHelperOfTheMachineStoresNothing(t *testing.T) {
	h := newGitHost(t, "ada", leak+"-secret")
	s, home, state := bareServer(t)
	writeFile(t, filepath.Join(home, ".gitconfig"), "[credential]\n\thelper = store\n[credential \""+h.url+"\"]\n\thelper = store\n")
	writeFile(t, filepath.Join(home, ".profile"), atItsStart)
	if err := runtime.SaveGitProviders(state, []*runtime.GitProvider{{ID: "gitea:" + h.url, Kind: "gitea", RepoURL: h.url}}); err != nil {
		t.Fatal(err)
	}
	startAgent(t, s, map[string]any{"name": "worker", "agent": "sovereign-shell", "team": "crew", "provider_id": "gitea:" + h.url,
		"clone_url": h.withLogin(t, url.UserPassword("ada", leak+"-secret"), "/ada/demo.git")})
	worked(t, home, 1, "the agent")
	if b, _ := os.ReadFile(filepath.Join(home, ".git-credentials")); strings.Contains(string(b), leak) {
		t.Error("the helper of the machine has stored the password")
	}
}

// askingServer asks for a password and counts how often it gets one.
func askingServer(t *testing.T) (address string, got func() int) {
	t.Helper()
	var mu sync.Mutex
	n := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, _, ok := r.BasicAuth(); ok {
			mu.Lock()
			n++
			mu.Unlock()
		}
		w.Header().Set("WWW-Authenticate", `Basic realm="other"`)
		http.Error(w, "sign in", http.StatusUnauthorized)
	}))
	t.Cleanup(srv.Close)
	return srv.URL, func() int { mu.Lock(); defer mu.Unlock(); return n }
}

func TestPasswordGoesToNoOtherServer(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	other, got := askingServer(t)
	sends := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, strings.Replace(other, "127.0.0.1", "localhost", 1)+r.URL.RequestURI(), http.StatusFound)
	}))
	t.Cleanup(sends.Close)
	s, _, state := bareServer(t)
	t.Setenv("GIT_TERMINAL_PROMPT", "0")
	if err := runtime.SaveGitProviders(state, []*runtime.GitProvider{
		{ID: "sends", Kind: "gitea", RepoURL: sends.URL, Token: leak},
		{ID: "stored", Kind: "gitea", RepoURL: "https://git.example.org", Token: leak},
	}); err != nil {
		t.Fatal(err)
	}
	for what, body := range map[string]map[string]string{
		"a typed password, sent on to another server":  {"provider_id": "sends", "clone_url": strings.Replace(sends.URL, "http://", "http://ada:"+leak+"@", 1) + "/ada/one.git"},
		"a stored token, sent on to another server":    {"provider_id": "sends", "clone_url": sends.URL + "/ada/two.git"},
		"a stored token over http, for another server": {"provider_id": "stored", "clone_url": other + "/ada/three.git"},
	} {
		before := got()
		body["name"], body["agent"] = "worker", "sovereign-shell"
		b, _ := json.Marshal(body)
		if rec := call(t, s, http.MethodPost, "/api/v1/sessions", string(b)); rec.Code != http.StatusBadRequest {
			t.Errorf("%s: %d %s", what, rec.Code, rec.Body)
		}
		if n := got() - before; n > 0 {
			t.Errorf("%s: the other server got it %d times", what, n)
		}
	}
}

// Whoever waits for the clone of another agent gets its error, and does not try
// again. A request that is cancelled does not wait.
func TestWaitingForAClone(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	release, reached := make(chan struct{}), make(chan struct{}, 9)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/slow/") {
			time.Sleep(time.Second)
		} else {
			reached <- struct{}{}
			<-release
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(srv.Close)
	s, _, state := bareServer(t)
	if err := runtime.SaveGitProviders(state, []*runtime.GitProvider{{ID: "p", Kind: "gitea", RepoURL: srv.URL}}); err != nil {
		t.Fatal(err)
	}
	post := func(ctx context.Context, name, path string) int {
		rec := httptest.NewRecorder()
		body := fmt.Sprintf(`{"name":%q,"agent":"sovereign-shell","provider_id":"p","clone_url":%q}`, name, srv.URL+path)
		s.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/sessions", strings.NewReader(body)).WithContext(ctx))
		return rec.Code
	}
	begin := time.Now()
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if code := post(t.Context(), fmt.Sprintf("worker-%d", i), "/slow/r.git"); code != http.StatusBadRequest {
				t.Errorf("agent %d: %d", i, code)
			}
		}()
	}
	wg.Wait()
	if d := time.Since(begin); d > 4*time.Second {
		t.Errorf("8 agents waited %v for a server that says no after one second", d)
	}

	ctx, cancel := context.WithCancel(t.Context())
	ended := make(chan struct{})
	for i := range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			post(ctx, fmt.Sprintf("cancelled-%d", i), "/never/r.git")
		}()
	}
	go func() { wg.Wait(); close(ended) }()
	<-reached
	cancel()
	select {
	case <-ended:
	case <-time.After(5 * time.Second):
		t.Error("cancelled requests are still waiting after 5 seconds")
	}
	close(release)
	<-ended
	eventually(t, "the end of the clone", func() bool {
		left, _ := filepath.Glob(filepath.Join(state, "workspaces", "*never*", ".git"))
		return len(left) == 0
	})
}
