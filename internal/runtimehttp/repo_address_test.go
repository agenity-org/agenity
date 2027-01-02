package runtimehttp

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/cgi"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	gitea "github.com/agenity-org/agenity/connectors/gitea/server"
	"github.com/agenity-org/agenity/internal/connectors"
	"github.com/agenity-org/agenity/internal/runtime"
	"github.com/agenity-org/agenity/internal/runtime/giteatest"
)

// Every secret in this file holds this word, so one search finds it wherever it
// went. The number keeps the test apart from another run on the same machine.
var leak = "leakme" + strconv.Itoa(os.Getpid())

// This one has all the characters that a shell reads.
var typedPassword = leak + "$HOME`id`'\"\\ @/#%"

// gitHost is a real git server that asks for a password. At every request it
// looks for the password in the process list of the machine, as another user
// of the machine could.
type gitHost struct {
	url  string // http://127.0.0.1:<port>
	repo string // the folder of <user>/demo.git

	mu       sync.Mutex
	listed   []string // command lines with the password
	fetches  int
	apiToken string // what came in for /api/v1/user
	anyName  bool   // the password is a token, which needs no name

	builtIn *giteatest.Host // says who may what, when this is the built-in one
	asAdmin int             // how often git came to it with the login of Agenity itself
}

// secrets are the words that stand nowhere where somebody could read them.
func (h *gitHost) secrets() []string {
	all := []string{leak}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.builtIn != nil {
		for _, a := range h.builtIn.Accounts() {
			for _, token := range a.Tokens {
				all = append(all, token.Word)
			}
		}
	}
	return all
}

func (h *gitHost) hasSecret(text string) bool {
	return slices.ContainsFunc(h.secrets(), func(one string) bool { return strings.Contains(text, one) })
}

func newGitHost(t *testing.T, user, password string) *gitHost {
	t.Helper()
	t.Setenv("TMPDIR", t.TempDir()) // for the scripts that hold a password
	root, first := t.TempDir(), t.TempDir()
	h := &gitHost{repo: filepath.Join(root, user, "demo.git")}
	if err := os.WriteFile(filepath.Join(first, "README.md"), []byte("demo\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	gitIn(t, first, "init", "--quiet")
	gitIn(t, first, "symbolic-ref", "HEAD", "refs/heads/main")
	gitIn(t, first, "add", "README.md")
	gitIn(t, first, "commit", "--quiet", "-m", "first")
	gitIn(t, first, "clone", "--quiet", "--bare", first, h.repo)
	gitIn(t, h.repo, "config", "http.receivepack", "true")
	backend := &cgi.Handler{
		Path: filepath.Join(gitIn(t, first, "--exec-path"), "git-http-backend"),
		Env:  []string{"GIT_PROJECT_ROOT=" + root, "GIT_HTTP_EXPORT_ALL=1"},
	}
	srv := giteatest.Serve(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.look()
		h.mu.Lock()
		builtIn := h.builtIn
		h.mu.Unlock()
		if builtIn != nil && strings.HasPrefix(r.URL.Path, "/api/v1/") {
			builtIn.ServeHTTP(w, r)
			return
		}
		if r.URL.Path == "/api/v1/user" {
			h.mu.Lock()
			h.apiToken = r.Header.Get("Authorization")
			h.mu.Unlock()
			_, _ = w.Write([]byte(`{"id":7,"login":"` + user + `","full_name":"Ada Lovelace","email":"private@example.com"}`))
			return
		}
		h.mu.Lock()
		anyName := h.anyName
		h.mu.Unlock()
		name, given, _ := r.BasicAuth()
		in := given == password && (name == user || anyName)
		if builtIn != nil {
			repository, does, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), ".git/")
			may := builtIn.May(name, given, repository)
			if may == "admin" {
				h.mu.Lock()
				h.asAdmin++
				h.mu.Unlock()
			}
			in = may != "" && (may != "read" || does != "git-receive-pack" && r.URL.Query().Get("service") != "git-receive-pack")
		}
		if !in {
			w.Header().Set("WWW-Authenticate", `Basic realm="git"`)
			http.Error(w, "sign in", http.StatusUnauthorized)
			return
		}
		if r.URL.Query().Get("service") == "git-upload-pack" { // each clone and fetch begins with it
			h.mu.Lock()
			h.fetches++
			h.mu.Unlock()
		}
		backend.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	h.url = srv.URL
	return h
}

func (h *gitHost) look() {
	secrets := h.secrets()
	files, _ := filepath.Glob("/proc/[0-9]*/cmdline")
	for _, f := range files {
		if b, err := os.ReadFile(f); err == nil && slices.ContainsFunc(secrets, func(one string) bool { return bytes.Contains(b, []byte(one)) }) {
			h.mu.Lock()
			h.listed = append(h.listed, strings.ReplaceAll(string(b), "\x00", " "))
			h.mu.Unlock()
		}
	}
}

// forget drops what the test itself did.
func (h *gitHost) forget() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.listed, h.fetches, h.asAdmin = nil, 0, 0
}

// withLogin puts a name and a password into an address of the host.
func (h *gitHost) withLogin(t *testing.T, login *url.Userinfo, path string) string {
	t.Helper()
	u, err := url.Parse(h.url + path)
	if err != nil {
		t.Fatal(err)
	}
	u.User = login
	return u.String()
}

// podmanServer is a daemon with a stand-in for podman, which runs the command
// of a container on this machine, with the variables that podman would give it.
func podmanServer(t *testing.T) (s *Server, state, calls string) {
	t.Helper()
	bin := t.TempDir()
	calls = filepath.Join(bin, "calls")
	script := `#!/bin/bash
printf '%s\n' "$*" >> '` + calls + `'
[ "$1" = run ] || exit 0
vars=()
while [ "$1" != chepherd-agent:latest ]; do
  case "$1" in
  -e)
    shift
    if [[ $1 == *=* ]]; then vars+=("$1"); elif [[ $1 =~ ^[A-Za-z_][A-Za-z0-9_]*$ ]]; then vars+=("$1=${!1}"); fi ;;
  --workdir) shift; cd "$1" ;;
  esac
  shift
done
shift
exec env -i "${vars[@]}" "$@"
`
	if err := os.WriteFile(filepath.Join(bin, "podman"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("HOME", t.TempDir())
	t.Setenv("CHEPHERD_FORCE_BAREEXEC", "")
	state = t.TempDir()
	rt, err := runtime.New(state)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(rt.Close)
	if n := rt.ContainerRuntime().Name(); n != "podman" {
		t.Fatalf("container runtime %q, want podman", n)
	}
	return New(rt), state, calls
}

// The page asks for the repositories while the built-in Git server is still starting.
func TestTheBuiltInGitServerIsAskedOnceItRuns(t *testing.T) {
	s, _, state := bareServer(t)
	var runs atomic.Bool
	srv := giteatest.Serve(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !runs.Load() {
			t.Error("asked before it runs: " + r.URL.Path)
		}
		answer := map[string]string{"/api/v1/user": `{"id":1,"login":"chepherd-admin"}`, "/api/v1/user/orgs": "[]"}[r.URL.Path]
		_, _ = w.Write([]byte(cmp.Or(answer, "{}")))
	}))
	t.Cleanup(srv.Close)
	embeddedGitea(t, &gitHost{url: srv.URL}, state, "secret")
	ensureBuiltInGitFn = func(string, string) (*runtime.BuiltInRepository, error) {
		runs.Store(true)
		return &runtime.BuiltInRepository{}, nil
	}
	if rec := call(t, s, http.MethodGet, "/api/v1/discovery/repos?token-id=embedded", ""); rec.Code != http.StatusOK {
		t.Errorf("%d %s", rec.Code, rec.Body)
	}
	ensureBuiltInGitFn = func(string, string) (*runtime.BuiltInRepository, error) {
		return nil, errors.New("no room on the disk")
	}
	if rec := call(t, s, http.MethodGet, "/api/v1/discovery/repos?token-id=embedded", ""); !strings.Contains(rec.Body.String(), "no room on the disk") {
		t.Errorf("%d %s", rec.Code, rec.Body)
	}
}

// embeddedGitea says that the host is the embedded Gitea of the daemon, as an earlier version left
// it: with the login of the administrator and no other.
func embeddedGitea(t *testing.T, h *gitHost, state, password string) {
	t.Helper()
	info := gitea.Login{CloneURLBase: h.url, AdminUser: gitea.AdminUser, AdminPass: password}
	b, err := json.Marshal(info)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(state, "embedded-gitea", "credentials.json"), string(b))
	besideGitea(t)
	builtIn := giteatest.Open("", info.AdminUser, password)
	for _, name := range []string{"demo", "other"} {
		builtIn.Make(info.AdminUser+"/"+name, false)
	}
	h.mu.Lock()
	h.builtIn = builtIn
	h.mu.Unlock()
	orig := ensureBuiltInGitFn
	ensureBuiltInGitFn = func(_, name string) (*runtime.BuiltInRepository, error) {
		return &runtime.BuiltInRepository{Address: info.CloneURLForRepo(name)}, nil
	}
	t.Cleanup(func() { ensureBuiltInGitFn = orig })
}

func writeFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

// The agent of these tests commits, fetches and pushes, without a word about a
// password.
const agentAtWork = `echo done > result.txt
git add result.txt
git -c user.name=a -c user.email=a@example.org commit -qm result
git fetch -q origin && git push -q origin HEAD:refs/heads/from-the-agent
sleep 30`

// Its environment lies in the clone then, where noPassword reads it.
const showsWhatItHas = "env > .git/environment\n"

// filesOfTheBuiltIn are those of the daemon in which it keeps the logins at the built-in server.
func filesOfTheBuiltIn(state string) []string {
	return []string{filepath.Join(state, "embedded-gitea", "credentials.json"), filepath.Join(state, "embedded-gitea", "logins.json")}
}

func startAgent(t *testing.T, s *Server, body map[string]any) (cwd string) {
	t.Helper()
	b, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	rec := call(t, s, http.MethodPost, "/api/v1/sessions", string(b))
	if rec.Code != http.StatusCreated {
		t.Fatalf("the agent does not start: %d %s", rec.Code, rec.Body)
	}
	name := body["name"].(string)
	t.Cleanup(func() { _ = s.rt.Stop(name) })
	_, info := s.rt.Get(name)
	return info.Cwd
}

func pushed(t *testing.T, h *gitHost) {
	t.Helper()
	eventually(t, "the push of the agent", func() bool {
		return exec.Command("git", "-C", h.repo, "rev-parse", "--verify", "--quiet", "refs/heads/from-the-agent").Run() == nil
	})
}

// noPassword looks in every place where the password was: the process list, the
// files and folders of the daemon, and what it answers.
func noPassword(t *testing.T, s *Server, h *gitHost, state string, mayHoldIt ...string) {
	t.Helper()
	h.mu.Lock()
	for _, line := range h.listed {
		t.Errorf("in the process list: %s", line)
	}
	if h.asAdmin > 0 {
		t.Errorf("git came %d times with the login of Agenity itself", h.asAdmin)
	}
	h.mu.Unlock()
	err := filepath.WalkDir(state, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if strings.Contains(d.Name(), "leakme") {
			t.Errorf("in a name: %s", path)
		}
		if !d.Type().IsRegular() || slices.Contains(mayHoldIt, path) {
			return nil
		}
		if b, err := os.ReadFile(path); err == nil && h.hasSecret(string(b)) {
			t.Errorf("in the file %s", path)
		}
		return nil
	})
	if err != nil {
		t.Error(err)
	}
	for _, path := range []string{"/api/v1/sessions", "/api/v1/events", "/api/v1/transcript", "/api/v1/git-providers", "/api/v1/teams/saved"} {
		if rec := call(t, s, http.MethodGet, path, ""); h.hasSecret(rec.Body.String()) {
			t.Errorf("in the answer of %s: %s", path, rec.Body)
		}
	}
	for _, info := range s.rt.List() {
		if strings.Contains(s.teamRepoURL(info.Team), "leakme") {
			t.Errorf("in the transcript of team %s: %s", info.Team, s.teamRepoURL(info.Team))
		}
	}
	if left, _ := filepath.Glob(filepath.Join(os.TempDir(), "chepherd-askpass-*")); len(left) != 0 {
		t.Errorf("left behind: %v", left)
	}
}

func TestEmbeddedGiteaPasswordIsInNoAddress(t *testing.T) {
	password := leak + "FromGitea"
	h := newGitHost(t, "chepherd-admin", password)
	s, state, calls := podmanServer(t)
	embeddedGitea(t, h, state, password)
	answersAgents(t, s)

	startAgent(t, s, map[string]any{"name": "worker", "agent": "sovereign-shell", "team": "crew", "cwd": wizardCwd + "demo",
		"provider_id": "embedded", "agent_args": []string{"-c", showsWhatItHas + agentAtWork}})
	pushed(t, h)

	noPassword(t, s, h, state, filesOfTheBuiltIn(state)...)
	if b, err := os.ReadFile(calls); err != nil || h.hasSecret(string(b)) {
		t.Errorf("on podman's command line (%v): %s", err, b)
	}
	if got, want := s.rt.List()[0].RepoURL, h.url+"/chepherd-admin/demo"; got != want {
		t.Errorf("repo_url %s, want %s", got, want)
	}
}

// The names of two projects can make one name for a folder. Each project has a folder of its own all the
// same, also when both are opened at one moment, and its agents push to it and to no other one.
func TestTwoProjectsWhoseNamesMakeOneFolder(t *testing.T) {
	password := leak + "FromGitea"
	h := newGitHost(t, "chepherd-admin", password)
	s, _, state := bareServer(t)
	embeddedGitea(t, h, state, password)
	answersAgents(t, s)
	names := []string{"my-app", "my.app"}
	at := func(name string) string { return filepath.Join(filepath.Dir(h.repo), name+".git") }
	for _, name := range names {
		h.builtIn.Make("chepherd-admin/"+name, false)
		first := t.TempDir()
		writeFile(t, filepath.Join(first, "README.md"), name)
		gitIn(t, first, "init", "--quiet")
		gitIn(t, first, "symbolic-ref", "HEAD", "refs/heads/main")
		gitIn(t, first, "add", "README.md")
		gitIn(t, first, "commit", "--quiet", "-m", "first")
		gitIn(t, first, "clone", "--quiet", "--bare", first, at(name))
		gitIn(t, at(name), "config", "http.receivepack", "true")
	}

	var all sync.WaitGroup
	folders := make([]string, len(names))
	for i, name := range names {
		all.Go(func() {
			dir, err := s.resolveEmbeddedCwd(t.Context(), name, "", func(string, string) error { return nil })
			if err != nil {
				t.Errorf("%s is not opened: %v", name, err)
			}
			folders[i] = dir
		})
	}
	all.Wait()
	if folders[0] == folders[1] {
		t.Fatalf("both are opened in %s", folders[0])
	}
	for i, name := range names {
		cwd := startAgent(t, s, map[string]any{"name": fmt.Sprintf("worker-%d", i), "agent": "sovereign-shell", "team": "crew", "cwd": wizardCwd + name,
			"provider_id": "embedded", "agent_args": []string{"-c", agentAtWork}})
		if cwd != folders[i] {
			t.Errorf("opened again %s is in %s, and was in %s", name, cwd, folders[i])
		}
		if b, err := os.ReadFile(filepath.Join(cwd, "README.md")); err != nil || string(b) != name {
			t.Errorf("in the folder of %s lies %q, %v", name, b, err)
		}
	}
	for _, name := range names {
		eventually(t, "the push to "+name, func() bool {
			return exec.Command("git", "-C", at(name), "rev-parse", "--verify", "--quiet", "refs/heads/from-the-agent").Run() == nil
		})
		if has := gitIn(t, at(name), "show", "from-the-agent:README.md"); has != name {
			t.Errorf("to %s came the work on %s", name, has)
		}
	}
}

// A team, a restart and a saved team start their agents in the clone that is
// there. One from 0.9.5 has the password in its settings.
func TestCloneFromBeforeIsCleanedAndStillPushes(t *testing.T) {
	for _, name := range []string{"podman", "bare"} {
		t.Run(name, func(t *testing.T) {
			password := leak + "FromGitea"
			h := newGitHost(t, "chepherd-admin", password)
			var s *Server
			var state string
			if name == "podman" {
				s, state, _ = podmanServer(t)
			} else {
				s, _, state = bareServer(t)
			}
			embeddedGitea(t, h, state, password)
			answersAgents(t, s)
			dir := filepath.Join(state, "workspaces", "embedded-demo")
			login := url.UserPassword("chepherd-admin", password)
			gitIn(t, state, "clone", "--quiet", "--depth=1", h.withLogin(t, login, "/chepherd-admin/demo.git"), dir)
			gitIn(t, dir, "config", "remote.origin.pushurl", h.withLogin(t, login, "/chepherd-admin/demo.git"))
			gitIn(t, dir, "remote", "add", "second", h.withLogin(t, login, "/chepherd-admin/other.git"))
			gitIn(t, dir, "remote", "add", "by-ssh", "git@github.com:o/r.git")
			gitIn(t, dir, "commit", "--quiet", "--allow-empty", "-m", "not pushed yet")
			writeFile(t, filepath.Join(dir, "notes.txt"), "not committed yet")
			h.forget()

			if _, _, err := s.rt.Spawn(runtime.SpawnSpec{Name: "worker", AgentSlug: "sovereign-shell", Team: "crew", Cwd: dir, AgentArgs: []string{"-c", showsWhatItHas + agentAtWork}}); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = s.rt.Stop("worker") })
			pushed(t, h)

			noPassword(t, s, h, state, filesOfTheBuiltIn(state)...)
			for remote, want := range map[string]string{"origin": h.url + "/chepherd-admin/demo.git", "second": h.url + "/chepherd-admin/other.git", "by-ssh": "git@github.com:o/r.git"} {
				if got := gitIn(t, dir, "remote", "get-url", remote); got != want {
					t.Errorf("remote %s is %s, want %s", remote, got, want)
				}
			}
			if log := gitIn(t, h.repo, "log", "--format=%s", "from-the-agent"); !strings.Contains(log, "not pushed yet") {
				t.Errorf("the commit from before is gone: %s", log)
			}
			if b, err := os.ReadFile(filepath.Join(dir, "notes.txt")); err != nil || string(b) != "not committed yet" {
				t.Errorf("the file from before: %q, %v", b, err)
			}
		})
	}
}

func TestTypedPasswordIsInNoAddress(t *testing.T) {
	for name, typedPassword := range map[string]string{
		"name and password": typedPassword,
		"token as the name": leak + strings.Repeat("0", 40), // https://TOKEN@host/…
	} {
		t.Run(name, func(t *testing.T) {
			login := url.UserPassword("ada", typedPassword)
			if name == "token as the name" {
				login = url.User(typedPassword)
			}
			h := newGitHost(t, "ada", typedPassword)
			h.mu.Lock()
			h.anyName = name == "token as the name"
			h.mu.Unlock()
			s, _, state := bareServer(t)

			host := h.withLogin(t, login, "")
			body, _ := json.Marshal(map[string]string{"kind": "gitea", "repo_url": host, "display_name": host})
			rec := call(t, s, http.MethodPost, "/api/v1/git-providers", string(body))
			var made struct{ ID string }
			if err := json.Unmarshal(rec.Body.Bytes(), &made); err != nil || made.ID == "" {
				t.Fatalf("the git server is not accepted: %d %s", rec.Code, rec.Body)
			}
			if want := "gitea:" + h.url + "#ada"; made.ID != want {
				t.Errorf("id %q, want %q", made.ID, want)
			}
			h.mu.Lock()
			if want := "token " + typedPassword; h.apiToken != want {
				t.Errorf("the git server was asked with %q, want %q", h.apiToken, want)
			}
			h.mu.Unlock()

			cwd := startAgent(t, s, map[string]any{"name": "worker", "agent": "sovereign-shell", "team": "crew", "provider_id": made.ID,
				"clone_url": h.withLogin(t, login, "/ada/demo.git"), "agent_args": []string{"-c", "echo \"$GITEA_TOKEN\" > \"$HOME/token\"; sleep 30"}})
			// The next one is chosen from the list of the stored server: its
			// address has no name and no password.
			if _, err := s.resolveProviderCwd(t.Context(), made.ID, "", h.url+"/ada/demo"); err != nil {
				t.Errorf("the next clone: %v", err)
			}
			noPassword(t, s, h, state)
			if got, want := gitIn(t, cwd, "remote", "get-url", "origin"), h.url+"/ada/demo.git"; got != want {
				t.Errorf("origin is %s, want %s", got, want)
			}
			// With podman the clone will belong to the agents' user. The daemon
			// goes on reading it, and other users do not get as far.
			for path, want := range map[string]os.FileMode{cwd: 0o755, filepath.Dir(cwd): 0o700} {
				if fi, err := os.Stat(path); err != nil || fi.Mode().Perm() != want {
					t.Errorf("%s: %v, %v; want %v", path, fi.Mode().Perm(), err, want)
				}
			}
			// The password is now the stored token, and reaches the agent as one.
			eventually(t, "the token of the agent", func() bool {
				b, _ := os.ReadFile(filepath.Join(os.Getenv("HOME"), "token"))
				return string(b) == typedPassword+"\n"
			})
		})
	}
}

var notInName = regexp.MustCompile(`[^A-Za-z0-9_-]`)

// startedAgain is this version, started on the state folder of an earlier one.
func startedAgain(t *testing.T, state string) *Server {
	t.Helper()
	rt, err := runtime.New(state)
	if err != nil {
		t.Fatal(err)
	}
	return New(rt)
}

// Until 0.9.5 the whole address was the name of the clone's folder, until 0.9.2
// with the kind of the git server before it. It keeps that name and its work. Who
// asks for the repository again gets a new clone, and is told about the old one.
func TestCloneInAFolderNamedAfterThePassword(t *testing.T) {
	for _, kind := range []string{"", "gitea:"} {
		t.Run(kind, func(t *testing.T) {
			h := newGitHost(t, "ada", leak+"-secret")
			_, _, state := bareServer(t)
			address := h.withLogin(t, url.UserPassword("ada", leak+"-secret"), "/ada/demo.git")
			old := filepath.Join(state, "workspaces", notInName.ReplaceAllString(kind+address, "-"))
			gitIn(t, state, "clone", "--quiet", "--depth=1", address, old)
			writeFile(t, filepath.Join(old, "notes.txt"), "not committed yet")
			// Agents make worktrees in their clone, and git stores the full paths.
			tree := filepath.Join(old, ".claude", "worktrees", "x")
			gitIn(t, old, "worktree", "add", "--quiet", "--detach", tree)
			if err := runtime.SaveGitProviders(state, []*runtime.GitProvider{{ID: "gitea:" + address, Kind: "gitea", RepoURL: address, DisplayName: address}}); err != nil {
				t.Fatal(err)
			}
			h.forget()
			s := startedAgain(t, state)

			events := call(t, s, http.MethodGet, "/api/v1/events", "").Body.String()
			if n := strings.Count(events, "password_in_folder_name"); n != 1 || !strings.Contains(events, h.url+"/ada/demo.git") || strings.Contains(events, "leakme") {
				t.Errorf("%d events about the folder, want one with the address and without the password: %s", n, events)
			}
			dir, err := s.resolveProviderCwd(t.Context(), "gitea:"+h.url+"/ada/demo.git", "", "")
			if err != nil || strings.Contains(dir, "leakme") {
				t.Errorf("the new clone is %s, %v", dir, err)
			}
			if b, err := os.ReadFile(filepath.Join(old, "notes.txt")); err != nil || string(b) != "not committed yet" {
				t.Errorf("the work in the old clone: %q, %v", b, err)
			}
			if got, want := gitIn(t, tree, "remote", "get-url", "origin"), h.url+"/ada/demo.git"; got != want {
				t.Errorf("origin of the worktree is %s, want %s", got, want)
			}
			h.mu.Lock()
			if len(h.listed) > 0 {
				t.Errorf("in the process list: %q", h.listed)
			}
			h.mu.Unlock()
		})
	}
}

// Bitbucket names the person in the addresses it gives out. With a token beside
// it that is only a name, and the clone stays where it is.
func TestCloneInAFolderWithAPlainName(t *testing.T) {
	h := newGitHost(t, "ada", leak+"-token")
	_, _, state := bareServer(t)
	address := h.withLogin(t, url.User("ada"), "/ada/demo.git")
	old := filepath.Join(state, "workspaces", notInName.ReplaceAllString(address, "-"))
	gitIn(t, state, "init", "--quiet", old)
	gitIn(t, old, "remote", "add", "origin", address)
	if err := runtime.SaveGitProviders(state, []*runtime.GitProvider{{ID: "p", Kind: "bitbucket", RepoURL: h.url, Token: leak + "-token"}}); err != nil {
		t.Fatal(err)
	}
	s := startedAgain(t, state)
	if dir, err := s.resolveProviderCwd(t.Context(), "p", "", address); err != nil || dir != old {
		t.Errorf("%s, %v; want %s", dir, err, old)
	}
}

// The agents of one team ask for the same repository at the same moment.
func TestOneCloneForAWholeTeam(t *testing.T) {
	password := leak + "FromGitea"
	h := newGitHost(t, "chepherd-admin", password)
	s, state, _ := podmanServer(t)
	embeddedGitea(t, h, state, password)
	const agents = 8
	errs := make([]error, agents)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := range agents {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			dir, err := s.resolveProviderCwd(t.Context(), "embedded", wizardCwd+"demo", "")
			if err == nil {
				_, err = os.Stat(filepath.Join(dir, "README.md"))
			}
			if err == nil {
				_, _, err = s.rt.Spawn(runtime.SpawnSpec{Name: "worker-" + string(rune('a'+i)), AgentSlug: "sovereign-shell", Cwd: dir, AgentArgs: []string{"-c", "sleep 30"}})
			}
			errs[i] = err
		}()
	}
	close(start)
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Errorf("agent %d: %v", i, err)
		}
		_ = s.rt.Stop("worker-" + string(rune('a'+i)))
	}
	h.mu.Lock()
	if h.fetches != 1 {
		t.Errorf("%d clones, want one", h.fetches)
	}
	h.mu.Unlock()
	noPassword(t, s, h, state, filesOfTheBuiltIn(state)...)
	b, _ := os.ReadFile(filepath.Join(state, "workspaces", "embedded-demo", ".git", "info", "exclude"))
	if n := strings.Count(string(b), ".mcp.json"); n != 1 {
		t.Errorf(".mcp.json stands %d times in the exclude file, want once", n)
	}
}

// The routes for a folder of the person's own.
func TestTypedPasswordForAnOwnFolder(t *testing.T) {
	s, home, _ := bareServer(t)
	for remote, want := range map[string]string{
		"https://ada:leakme@git.example.org/o/r.git": "https://git.example.org/o/r.git",
		"git@github.com:o/r.git":                     "git@github.com:o/r.git",
		"ssh://git@git.example.org:22/o/r.git":       "ssh://git@git.example.org:22/o/r.git",
	} {
		dir := filepath.Join(home, notInName.ReplaceAllString(want, "-"))
		body, _ := json.Marshal(map[string]string{"cwd": dir, "mode": "connect-remote", "remote": remote})
		if rec := call(t, s, http.MethodPost, "/api/v1/folders/git-setup", string(body)); rec.Code != http.StatusOK {
			t.Fatalf("git-setup: %d %s", rec.Code, rec.Body)
		}
		if got := gitIn(t, dir, "config", "remote.origin.url"); got != want {
			t.Errorf("%s: origin is %s, want %s", remote, got, want)
		}
		// A person may have the password in the settings of a folder; that is theirs.
		if strings.Contains(remote, "leakme") {
			gitIn(t, dir, "config", "remote.origin.url", remote)
		}
		var info struct{ Remote string }
		if err := json.Unmarshal(call(t, s, http.MethodGet, "/api/v1/folders/git-info?cwd="+url.QueryEscape(dir), "").Body.Bytes(), &info); err != nil || info.Remote != want {
			t.Errorf("git-info says %q (%v), want %q", info.Remote, err, want)
		}
	}
	if events := call(t, s, http.MethodGet, "/api/v1/events", "").Body.String(); strings.Contains(events, "leakme") {
		t.Errorf("in an event: %s", events)
	}
	if rec := call(t, s, http.MethodGet, "/api/v1/kanban?repo="+url.QueryEscape("https://ada:leakme@git.example.org/o/r"), ""); strings.Contains(rec.Body.String(), "leakme") {
		t.Errorf("in the answer of kanban: %s", rec.Body)
	}
}

// What the daemon and the code graph put into a repository that the daemon made
// must not be committed by an agent. A person's own repository stays as it is.
func TestOurFilesStayOutOfTheCommits(t *testing.T) {
	s, home, _ := bareServer(t)
	sandbox := startAgent(t, s, map[string]any{"name": "worker", "agent": "sovereign-shell", "cwd": wizardCwd + "demo", "provider_id": "embedded",
		"agent_args": []string{"-c", "sleep 30"}})
	for _, left := range connectors.Here.Leaves() {
		writeFile(t, filepath.Join(sandbox, left, "graph.json"), "{}")
	}
	if _, err := os.Lstat(filepath.Join(sandbox, ".mcp.json")); err != nil {
		t.Fatal(err)
	}
	if st := gitIn(t, sandbox, "status", "--porcelain"); st != "" {
		t.Errorf("an agent would commit:\n%s", st)
	}

	own := filepath.Join(home, "own")
	gitIn(t, home, "init", "--quiet", own)
	exclude := filepath.Join(own, ".git", "info", "exclude")
	before, _ := os.ReadFile(exclude)
	startAgent(t, s, map[string]any{"name": "second", "agent": "sovereign-shell", "cwd": own, "agent_args": []string{"-c", "sleep 30"}})
	if after, _ := os.ReadFile(exclude); string(after) != string(before) {
		t.Errorf("the person's own repository was changed: %s", after)
	}
	for _, dir := range []string{sandbox, own} {
		if _, err := os.Lstat(filepath.Join(dir, ".gitignore")); err == nil {
			t.Errorf("%s has a .gitignore now", dir)
		}
	}
}

// The login of an account goes only to the server of the account, which is one scheme,
// one name and one port.
func TestStoredTokenStaysWithItsServer(t *testing.T) {
	h := newGitHost(t, "ada", leak)
	h.anyName = true
	target, err := url.Parse(h.url)
	if err != nil {
		t.Fatal(err)
	}
	proxy := httputil.NewSingleHostReverseProxy(target)
	var mu sync.Mutex
	logins := 0 // that came in
	other := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, _, given := r.BasicAuth(); given {
			mu.Lock()
			logins++
			mu.Unlock()
		}
		proxy.ServeHTTP(w, r)
	}))
	t.Cleanup(other.Close)
	t.Setenv("GIT_SSL_NO_VERIFY", "1")
	s, _, state := bareServer(t)

	for _, c := range []struct {
		account string
		its     bool
	}{
		{"https://github.com", false},
		{"http" + strings.TrimPrefix(other.URL, "https"), false},
		{"https" + strings.TrimPrefix(h.url, "http"), false}, // another port
		{other.URL, true},
	} {
		if err := runtime.SaveGitProviders(state, []*runtime.GitProvider{
			{ID: "one", Kind: "gitea", RepoURL: c.account, Token: leak},
		}); err != nil {
			t.Fatal(err)
		}
		dir, err := s.resolveProviderCwd(t.Context(), "one", "", other.URL+"/ada/demo.git")
		mu.Lock()
		came := logins > 0
		logins = 0
		mu.Unlock()
		if came != c.its {
			t.Errorf("%s: a login came to the server: %v, want %v", c.account, came, c.its)
		}
		var refused *runtime.GitRefusal
		if !c.its {
			if !errors.As(err, &refused) || !refused.Private {
				t.Errorf("%s: %v, want that it is private", c.account, err)
			}
			continue
		}
		if err != nil {
			t.Fatalf("%s: %v", c.account, err)
		}
		b, err := os.ReadFile(filepath.Join(dir, ".git", "config"))
		if err != nil {
			t.Fatal(err)
		}
		if n := strings.Count(string(b), "[credential "); n != 1 {
			t.Errorf("%s: %d logins in the settings of the clone, want 1", c.account, n)
		}
		if ps, err := runtime.LoadGitProviders(state); err != nil || len(ps) != 1 {
			t.Errorf("%s: %d entries in the list of git servers, want 1 (%v)", c.account, len(ps), err)
		}
	}
}
