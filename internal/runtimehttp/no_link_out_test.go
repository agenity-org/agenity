package runtimehttp

import (
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/runtime"
	"github.com/agenity-org/agenity/internal/vault"
)

// What an agent leaves in its home or in its folder does not lead the daemon to
// other files, and does not decide what the daemon runs.

// out are the events that name a file which was left out.
func (h *household) out() string {
	var all []string
	for _, e := range h.rt.Events(0) {
		if e.Kind == "file_left_out" {
			all = append(all, e.Body)
		}
	}
	return strings.Join(all, "\n")
}

// The agent starts, and the person is told what it does not get.
func TestAnAgentWithALinkInItsHomeStarts(t *testing.T) {
	h := newHousehold(t)
	token := filepath.Join(h.state, "auth.printed")
	h.link(token, filepath.Join(h.state, "agents/a/home/.claude/CLAUDE.md"))
	h.link(h.home, filepath.Join(h.state, "agents/b/home/.claude/skills"))
	h.starts("a", "worker", filepath.Join(h.repos, "a"))
	h.starts("b", "worker", filepath.Join(h.repos, "a"))
	time.Sleep(1500 * time.Millisecond) // the change in the team writes them again
	if got := h.read(token); got != secret {
		t.Errorf("the token was overwritten: %.60q", got)
	}
	if _, err := os.Stat(filepath.Join(h.home, "peer-message")); err == nil {
		t.Error("the skills were written into the person's home")
	}
	for _, name := range []string{"a", "b"} {
		if _, info := h.rt.Get(name); info == nil || info.Exited {
			t.Errorf("%s does not run", name)
		}
	}
	for _, want := range []string{`"a"`, ".claude/CLAUDE.md", `"b"`, ".claude/skills/peer-message/SKILL.md"} {
		if got := h.out(); !strings.Contains(got, want) {
			t.Errorf("no event names %s: %s", want, got)
		}
	}
}

// The sign-in that an agent made is taken from its home into the vault.
func TestOnlyASignInOfTheAgentIsTakenFromItsHome(t *testing.T) {
	h := newHousehold(t)
	v, err := vault.Open(filepath.Join(t.TempDir(), "vault.json"))
	if err != nil {
		t.Fatal(err)
	}
	h.person.Vault = v
	home := filepath.Join(h.state, "agents/a/home")
	take := func(agent string) *httptest.ResponseRecorder {
		return h.ask(h.person.claudeTokensHarvest, http.MethodPost, "/api/v1/claude-tokens/harvest", map[string]any{"agent_name": agent})
	}
	h.write(filepath.Join(home, "kept.json"), `{"claudeAiOauth":{"accessToken":"own"}}`)
	h.link("../kept.json", filepath.Join(home, ".claude/.credentials.json"))
	if rec := take("a"); rec.Code != http.StatusOK || len(v.List()) != 1 {
		t.Fatalf("the agent's own sign-in is not taken: %d %s", rec.Code, rec.Body)
	}
	h.link(filepath.Join(h.state, "auth.printed"), filepath.Join(h.state, "agents/b/home/.claude/.credentials.json"))
	h.write(filepath.Join(h.home, "elsewhere/.credentials.json"), secret)
	h.link(filepath.Join(h.home, "elsewhere"), filepath.Join(h.state, "agents/c/home/.claude"))
	h.write(filepath.Join(h.home, "elsewhere/home/.claude/.credentials.json"), secret)
	for _, agent := range []string{"b", "c", "../../../../elsewhere", ".."} {
		if rec := take(agent); rec.Code == http.StatusOK || strings.Contains(rec.Body.String(), secret) {
			t.Errorf("%s: a file from elsewhere is stored as its sign-in: %d %s", agent, rec.Code, rec.Body)
		}
	}
	if n := len(v.List()); n != 1 {
		t.Errorf("the vault holds %d sign-ins, want the one of a", n)
	}
}

// An agent that works in the person's home can put a link in the place of the
// person's sign-in, which the daemon gives to other agents.
func TestTheSignInOfTheMachineIsNoLinkOfAnAgent(t *testing.T) {
	h := newHousehold(t)
	own := `{"access_token":"the person's"}`
	h.write(filepath.Join(h.home, "dotfiles/gemini/oauth_creds.json"), own)
	h.link("dotfiles/gemini", filepath.Join(h.home, ".gemini"))
	h.starts("at-home", "worker", h.home)
	signIn := func(name string) (all string) {
		t.Helper()
		rec := h.ask(h.person.sessionsRoot, http.MethodPost, "/api/v1/sessions", map[string]any{"name": name, "agent": "gemini-cli", "cwd": filepath.Join(h.repos, "a")})
		if rec.Code != http.StatusCreated {
			t.Fatalf("%s does not start: %d %s", name, rec.Code, rec.Body)
		}
		secrets := behind(h.container(), "/run/secrets/x")
		in, err := os.ReadDir(filepath.Dir(secrets))
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range in {
			all += h.read(filepath.Join(filepath.Dir(secrets), f.Name()))
		}
		return all
	}
	if got := signIn("before"); !strings.Contains(got, own) {
		t.Fatalf("the person's own link in the home does not work: %q", got)
	}
	file := filepath.Join(h.home, "dotfiles/gemini/oauth_creds.json")
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	h.link(filepath.Join(h.state, "vault.key"), file)
	if got := signIn("after"); strings.Contains(got, secret) {
		t.Error("another agent gets the key of the vault as its sign-in")
	}
}

// What the person sees of the home comes from files in it.
func TestTheDashboardShowsNoFileBehindALinkOfAnAgent(t *testing.T) {
	h := newHousehold(t)
	h.starts("at-home", "worker", h.home)
	talk := `{"type":"user","cwd":"/x","message":{"role":"user","content":"` + secret + `"}}` + "\n"
	h.write(filepath.Join(h.state, "agents/other/home/talk"), talk)
	h.write(filepath.Join(h.state, "agents/other/home/projects/-x/two.jsonl"), talk)
	h.link(filepath.Join(h.state, "agents/other/home/talk"), filepath.Join(h.home, ".claude/projects/-x/one.jsonl"))
	h.write(filepath.Join(h.home, ".claude/projects/-x/own.jsonl"), strings.ReplaceAll(talk, secret, "hello"))
	h.link(filepath.Join(h.state, "auth.printed"), filepath.Join(h.home, ".claude/CLAUDE.md"))
	sessions := func() string {
		return h.ask(h.person.claudeSessions, http.MethodGet, "/api/v1/claude-sessions", nil).Body.String()
	}
	if got := sessions(); strings.Contains(got, secret) || !strings.Contains(got, "hello") {
		t.Errorf("the conversations of the person: %s", got)
	}
	if got := h.ask(h.person.globalMDHandler, http.MethodGet, "/api/v1/runtime/global-md", nil).Body.String(); strings.Contains(got, secret) {
		t.Errorf("the person's instructions: %s", got)
	}
	if err := os.RemoveAll(filepath.Join(h.home, ".claude/projects")); err != nil {
		t.Fatal(err)
	}
	h.link(filepath.Join(h.state, "agents/other/home/projects"), filepath.Join(h.home, ".claude/projects"))
	if got := sessions(); strings.Contains(got, secret) {
		t.Errorf("the conversations behind a link in place of the folder: %s", got)
	}
}

// gits is a repository of the person's and the calls of git from now on.
func (h *household) gits() (origin string, calls func() string) {
	h.t.Helper()
	real, err := exec.LookPath("git")
	if err != nil {
		h.t.Skip("no git here")
	}
	origin = filepath.Join(h.home, "origin")
	h.mkdir(origin)
	h.write(filepath.Join(origin, "README"), "from the origin")
	for _, args := range [][]string{{"init", "-q", "-b", "trunk"}, {"add", "README"}, {"-c", "user.name=a", "-c", "user.email=a@example.org", "commit", "-q", "-m", "x"}} {
		h.git(origin, args...)
	}
	log := filepath.Join(h.t.TempDir(), "calls")
	h.write(filepath.Join(filepath.Dir(h.started), "git"), "#!/bin/sh\nprintf '%s: %s\\n' \"$PWD\" \"$*\" >> '"+log+"'\nexec '"+real+"' \"$@\"\n")
	if err := os.Chmod(filepath.Join(filepath.Dir(h.started), "git"), 0o700); err != nil {
		h.t.Fatal(err)
	}
	return origin, func() string { b, _ := os.ReadFile(log); return string(b) }
}

func (h *household) git(dir string, args ...string) {
	h.t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		h.t.Fatalf("git %q: %v %s", args, err, out)
	}
}

// shown is what the person sees of the repository that an agent works in: in the
// list of agents, and before a start in its folder.
func (h *household) shown(agent, folder string) string {
	h.t.Helper()
	all := h.ask(h.person.gitInfoHandler, http.MethodGet, "/api/v1/folders/git-info?cwd="+folder, nil).Body.String()
	for _, info := range h.rt.List() {
		if info.Name == agent {
			all += " list: " + info.Branch + " " + info.GitHubURL + " " + info.RepoURL
		}
	}
	return all
}

func TestTheRepositoryOfAnAgentIsShown(t *testing.T) {
	h := newHousehold(t)
	a, b, sub := filepath.Join(h.repos, "a"), filepath.Join(h.repos, "worktree"), filepath.Join(h.repos, "a/sub")
	h.gits()
	h.git(a, "init", "-q", "-b", "feature/one")
	h.git(a, "remote", "add", "origin", "https://example.org/team/project.git")
	h.git(a, "-c", "user.name=a", "-c", "user.email=a@example.org", "commit", "-q", "--allow-empty", "-m", "x")
	h.git(a, "worktree", "add", "-q", "-b", "two", b)
	for name, folder := range map[string]string{"in-it": a, "in-a-worktree": b, "below-it": sub} {
		h.starts(name, "worker", folder)
		got := h.shown(name, folder)
		branch := map[bool]string{true: "two", false: "feature/one"}[folder == b]
		if strings.Count(got, "example.org/team/project") != 3-map[bool]int{true: 1}[folder == sub] || !strings.Contains(got, "list: "+branch+" ") {
			t.Errorf("%s: %s", name, got)
		}
		if folder != sub && !strings.Contains(got, `"branch":"`+branch+`"`) {
			t.Errorf("%s: the folder is shown with another branch: %s", name, got)
		}
	}
	h.git(b, "checkout", "-q", "--detach")
	if got := h.shown("in-a-worktree", b); !strings.Contains(got, "list:  ") {
		t.Errorf("without a branch: %s", got)
	}
}

func TestTheRepositoryOfAnAgentLeadsNowhereElse(t *testing.T) {
	const elsewhere = "example.org/not/shown"
	config := "[remote \"origin\"]\n\turl = https://" + elsewhere + "\n"
	for name, plant := range map[string]func(h *household, dir, private string){
		"a link in place of .git": func(h *household, dir, private string) { h.link(private, filepath.Join(dir, ".git")) },
		"a .git that names another repository": func(h *household, dir, private string) {
			h.write(filepath.Join(dir, ".git"), "gitdir: "+private+"\n")
		},
		"a common folder elsewhere": func(h *household, dir, private string) {
			h.write(filepath.Join(dir, ".git"), "gitdir: own\n")
			h.write(filepath.Join(dir, "own/HEAD"), "ref: refs/heads/own\n")
			h.write(filepath.Join(dir, "own/gitdir"), filepath.Join(dir, ".git")+"\n")
			h.write(filepath.Join(dir, "own/commondir"), private+"\n")
		},
		"a link in .git": func(h *household, dir, private string) {
			h.git(dir, "init", "-q")
			_ = os.Remove(filepath.Join(dir, ".git/config"))
			h.link(filepath.Join(private, "config"), filepath.Join(dir, ".git/config"))
		},
		"settings that include others": func(h *household, dir, private string) {
			h.git(dir, "init", "-q")
			h.git(dir, "config", "include.path", filepath.Join(private, "config"))
		},
	} {
		t.Run(name, func(t *testing.T) {
			h := newHousehold(t)
			h.gits()
			dir, private := filepath.Join(h.repos, "a"), filepath.Join(h.home, "private/.git")
			h.mkdir(filepath.Dir(private))
			h.git(filepath.Dir(private), "init", "-q", "-b", "hidden-branch")
			h.write(filepath.Join(private, "config"), "[core]\n\trepositoryformatversion = 0\n"+config)
			plant(h, dir, private)
			h.starts("a", "worker", dir)
			if got := h.shown("a", dir); strings.Contains(got, elsewhere) || strings.Contains(got, "hidden-branch") {
				t.Errorf("another repository is shown: %s", got)
			}
		})
	}
}

// An agent's settings of git can name programs. So no git runs in its folder.
func TestNoGitRunsWhereAnAgentWrites(t *testing.T) {
	h := newHousehold(t)
	origin, calls := h.gits()
	a := filepath.Join(h.repos, "a")
	h.git(a, "init", "-q")
	before := len(calls())
	h.starts("a", "worker", a)
	h.shown("a", a)
	h.ask(h.person.gitSetupHandler, http.MethodPost, "/api/v1/folders/git-setup", map[string]any{"cwd": a, "mode": "connect-remote", "remote": "https://example.org/x"})
	h.ask(h.person.gitSetupHandler, http.MethodPost, "/api/v1/folders/git-setup", map[string]any{"cwd": a + "/sub", "mode": "init-new"})

	// The agents of a clone emptied it. The next start clones again.
	if err := runtime.SaveGitProviders(h.state, []*runtime.GitProvider{{ID: "github:https://example.org", Kind: runtime.GitProviderGitHub, RepoURL: "https://example.org"}}); err != nil {
		t.Fatal(err)
	}
	start := func(name string) *httptest.ResponseRecorder {
		return h.ask(h.person.sessionsRoot, http.MethodPost, "/api/v1/sessions", map[string]any{"name": name, "agent": "sovereign-shell", "provider_id": "github:https://example.org", "clone_url": "file://" + origin})
	}
	if rec := start("first"); rec.Code != http.StatusCreated {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	_, info := h.rt.Get("first")
	clone := info.Cwd
	if got := h.read(filepath.Join(clone, "README")); got != "from the origin" {
		t.Fatalf("the clone holds %q", got)
	}
	if in, _ := filepath.Glob(filepath.Join(filepath.Dir(clone), ".new-*")); len(in) != 0 {
		t.Errorf("left beside the clone: %q", in)
	}
	in, err := os.ReadDir(clone)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range in {
		if err := os.RemoveAll(filepath.Join(clone, e.Name())); err != nil {
			t.Fatal(err)
		}
	}
	if rec := start("second"); rec.Code != http.StatusCreated || h.read(filepath.Join(clone, "README")) != "from the origin" {
		t.Errorf("an emptied clone is not made again: %d %s", rec.Code, rec.Body)
	}
	// With files of the agents in it, nothing is lost.
	if err := os.RemoveAll(filepath.Join(clone, ".git")); err != nil {
		t.Fatal(err)
	}
	h.write(filepath.Join(clone, "work"), "of an agent")
	if rec := start("third"); rec.Code == http.StatusCreated || !strings.Contains(rec.Body.String(), "there are other files already") {
		t.Errorf("a folder with files and no repository: %d %s", rec.Code, rec.Body)
	}
	if h.read(filepath.Join(clone, "work")) != "of an agent" {
		t.Error("the work of an agent is gone")
	}

	n := 0
	for _, call := range strings.Split(calls()[before:], "\n") {
		if call == "" {
			continue
		}
		n++
		for _, folder := range []string{a, clone} {
			if strings.HasPrefix(call, folder) || strings.Contains(call, " "+folder) || strings.Contains(call, "="+folder) {
				t.Errorf("git runs in the folder of an agent: %s", call)
			}
		}
	}
	if n == 0 {
		t.Error("no call of git was seen at all")
	}
}

// An agent that works in a wide folder puts a link in the place of a folder in
// it, where another agent works.
func TestNothingIsWrittenBehindALinkInPlaceOfAFolder(t *testing.T) {
	h := newHousehold(t)
	a, never := filepath.Join(h.repos, "a"), filepath.Join(h.repos, "never")
	h.gits()
	h.git(never, "init", "-q", "-b", "hidden-branch")
	h.starts("first", "worker", a)
	if answer, no := h.call("first", "spawn", map[string]any{"name": "below", "agent": "sovereign-shell", "cwd": a + "/sub"}); no {
		t.Fatal(answer)
	}
	h.container()
	if to, err := os.Readlink(filepath.Join(a, "sub/.mcp.json")); err != nil || !strings.Contains(to, "/below/") {
		t.Errorf("the settings are not in the folder: %q, %v", to, err)
	}
	if err := os.RemoveAll(filepath.Join(a, "sub")); err != nil {
		t.Fatal(err)
	}
	h.link(never, filepath.Join(a, "sub"))
	if _, err := h.rt.Restart("below"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(never, ".mcp.json")); err == nil {
		t.Error("the settings were written behind the link")
	}
	if got := h.shown("below", a+"/sub"); strings.Contains(got, "hidden-branch") {
		t.Errorf("the repository behind the link is shown: %s", got)
	}
	if got := h.out(); !strings.Contains(got, ".mcp.json") || !strings.Contains(got, `"below"`) {
		t.Errorf("no event names .mcp.json: %s", got)
	}

	// A person who picks this folder does not open the one behind the link.
	rec := h.ask(h.person.sessionsRoot, http.MethodPost, "/api/v1/sessions", map[string]any{"name": "picked", "agent": "sovereign-shell", "cwd": a + "/sub"})
	if rec.Code == http.StatusCreated {
		t.Error("an agent works behind the link")
	} else if !strings.Contains(rec.Body.String(), "link") {
		t.Errorf("the reason is not said: %s", rec.Body)
	}
	if answer, no := h.call("first", "spawn", map[string]any{"name": "behind", "agent": "sovereign-shell", "cwd": never}); !no {
		t.Errorf("agents may start others behind the link: %s", answer)
	}
}

// The person's own .mcp.json stays, and an old link of ours is replaced.
func TestTheSettingsInTheFolderOfAnAgent(t *testing.T) {
	h := newHousehold(t)
	a, b := filepath.Join(h.repos, "a"), filepath.Join(h.repos, "b")
	h.write(filepath.Join(a, ".mcp.json"), "the person's")
	h.link(filepath.Join(h.state, "auth.printed"), filepath.Join(b, ".mcp.json"))
	h.starts("one", "worker", a)
	h.starts("two", "worker", b)
	if got := h.read(filepath.Join(a, ".mcp.json")); got != "the person's" {
		t.Errorf("the person's settings: %.60q", got)
	}
	if to, err := os.Readlink(filepath.Join(b, ".mcp.json")); err != nil || to != filepath.Join(h.state, "sessions/two/.mcp.json") {
		t.Errorf("the link leads to %q, %v", to, err)
	}
	if got := h.read(filepath.Join(h.state, "auth.printed")); got != secret {
		t.Errorf("the token was overwritten: %.60q", got)
	}
}

// No person has started an agent in the folder that they named for the daemon, but
// an agent may start others there, and those can put links into it.
func TestTheFolderThatAPersonNamedIsOneOfAgents(t *testing.T) {
	h := newHousehold(t)
	if err := h.rt.AllowFolder(h.repos); err != nil {
		t.Fatal(err)
	}
	b := filepath.Join(h.repos, "b")
	h.starts("lead", "worker", filepath.Join(h.state, "workspaces/clone"))
	if answer, no := h.call("lead", "spawn", map[string]any{"name": "peer", "agent": "sovereign-shell", "cwd": b}); no {
		t.Fatal(answer)
	}
	h.container()
	h.link(filepath.Join(h.state, "vault.key"), filepath.Join(b, "notes"))
	if body, err := h.rt.ReadFile(filepath.Join(b, "notes")); err == nil {
		t.Errorf("a link of an agent there is followed: %s", body)
	}
}

func TestAnAgentStartsNobodyInACloneThatIsBeingMade(t *testing.T) {
	h := newHousehold(t)
	h.starts("lead", "worker", filepath.Join(h.state, "workspaces/clone"))
	fresh := filepath.Join(h.state, "workspaces/.new-1")
	h.mkdir(fresh)
	if answer, no := h.call("lead", "spawn", map[string]any{"name": "peer", "agent": "sovereign-shell", "cwd": fresh}); !no {
		t.Errorf("not refused: %s", answer)
	}
	h.noContainer(fresh)
}

func TestTheAddressOfARepositoryIsNoOptionOfGit(t *testing.T) {
	h := newHousehold(t)
	h.gits()
	if err := runtime.SaveGitProviders(h.state, []*runtime.GitProvider{{ID: "p", Kind: runtime.GitProviderGitHub, RepoURL: "https://example.org"}}); err != nil {
		t.Fatal(err)
	}
	rec := h.ask(h.person.sessionsRoot, http.MethodPost, "/api/v1/sessions", map[string]any{"name": "x", "agent": "sovereign-shell", "provider_id": "p", "clone_url": "--help"})
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "There is no repository at this address") {
		t.Errorf("%d %s", rec.Code, rec.Body)
	}
	h.noContainer("an option")
}
