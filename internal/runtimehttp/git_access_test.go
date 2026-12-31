package runtimehttp

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/githubapp/githubapptest"
	"github.com/agenity-org/agenity/internal/runtime"
	"github.com/agenity-org/agenity/internal/vault"
)

// Ada's project worked with a classic token, and she had started an agent there with that account. A second token of
// GitHub lies among the keys that all agents get. The project goes over to an App: the page names the agent that still
// has the token, and once it has started again there is no token of GitHub in its environment, from nowhere.
func TestAnAgentThatStartsAgainHasNoTokenOfBefore(t *testing.T) {
	s, state := setupServer(t, "")
	h := githubapptest.New(t)
	h.Make("acme/shop")
	const wide, kept = "ghp_leakme", "ghp_leakkept"
	token := &runtime.GitProvider{ID: "github:" + h.URL + "#ada", Kind: runtime.GitProviderGitHub, RepoURL: h.URL, Token: wide, Login: "ada", CommitName: "Ada", CommitEmail: "ada@example.org", RegisteredAt: time.Now()}
	if err := runtime.SaveGitProviders(state, []*runtime.GitProvider{token}); err != nil {
		t.Fatal(err)
	}
	v, err := vault.Open(filepath.Join(state, "vault.json"))
	if err != nil {
		t.Fatal(err)
	}
	s.Vault = v
	for name, kind := range map[string]string{"": "github-pat", "GH_ENTERPRISE_TOKEN": "custom", "SHOP_KEY": "custom", "GITLAB_TOKEN": "gitlab-pat"} {
		value := kept + name
		if name == "SHOP_KEY" || name == "GITLAB_TOKEN" {
			value = "no-key-of-GitHub-" + value
		}
		if _, err := v.Set("", kind, name, name, value); err != nil {
			t.Fatal(err)
		}
	}
	address := h.Address("acme/shop")
	dir := runtime.WorkspaceDir(state, address)
	for _, args := range [][]string{{"init", "-q", "-b", "main", dir}, {"-C", dir, "remote", "add", "origin", address}} {
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("%v %s", err, out)
		}
	}
	if err := s.rt.CloneRepository("", dir, address, "ada", wide, true); err != nil {
		t.Fatal(err)
	}
	has := filepath.Join(t.TempDir(), "has")
	// as POST /api/v1/sessions starts it, see beginAgent
	if _, _, err := s.rt.Spawn(runtime.SpawnSpec{Name: "worker", AgentSlug: "sovereign-shell", Cwd: dir, ByPerson: true, GitAccess: true, GitProvider: token.ID, RepoURL: address,
		AgentArgs: []string{"-c", `(env | grep ghp_leak | cut -d= -f1 | sort | tr '\n' ' '; echo) >> ` + has + `; sleep 60`}}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.rt.Stop("worker") })
	started := func(times int) []string {
		t.Helper()
		for end := time.Now().Add(20 * time.Second); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
			if b, _ := os.ReadFile(has); strings.Count(string(b), "\n") >= times {
				return strings.Fields(strings.Split(string(b), "\n")[times-1])
			}
		}
		t.Fatal("it did not start")
		return nil
	}
	if in := started(1); !slices.Contains(in, "GITHUB_TOKEN") || !slices.Contains(in, "GH_TOKEN") || !slices.Contains(in, "SHOP_KEY") || slices.Contains(in, "GH_ENTERPRISE_TOKEN") {
		t.Errorf("before the move the tokens are in %v", in)
	}

	ada := browser{}
	action, manifest, word := ada.asks(t, s, onLocalhost, `{"server":"`+h.URL+`","organization":"acme"}`)
	back, err := h.Create(action, manifest, word)
	if err != nil {
		t.Fatal(err)
	}
	h.Install(strings.Split(ada.comesBack(t, s, strings.TrimPrefix(back, onLocalhost)), "/")[4], "acme/shop")
	apps := theApps(t, s)
	if len(apps) != 1 || len(apps[0].Tokens) != 1 || len(apps[0].Tokens[0].Projects) != 0 {
		t.Fatalf("it has not moved: %+v", apps)
	}
	if with := apps[0].Tokens[0].Agents; !slices.Equal(with, []string{"worker"}) {
		t.Errorf("the page says that these agents still have the token: %v", with)
	}
	if _, err := s.rt.Restart(runtime.Doer{}, "worker"); err != nil {
		t.Fatal(err)
	}
	if in := started(2); !slices.Equal(in, []string{"GITLAB_TOKEN", "SHOP_KEY"}) {
		t.Errorf("after its next start the tokens are in %v", in)
	}
	if with := theApps(t, s)[0].Tokens[0].Agents; len(with) != 0 {
		t.Errorf("the page still says that these agents have the token: %v", with)
	}
}

// Two more ways for a wide token of GitHub into an agent of an App's project: the environment of Agenity, and a key that a person
// keeps for all agents under a name of their own. What signs in elsewhere, and what is no key, the agent has.
func TestNoOtherTokenOfGitHubReachesAnAgentOfAnApp(t *testing.T) {
	t.Setenv("GITHUB_TOKEN", "ghp_leakdaemon")
	t.Setenv("GH_TOKEN", "0123456789abcdefghp_leakold") // as a GitHub server of a company gave them out
	t.Setenv("CHEPHERD_AGENT_ENV", "GITHUB_TOKEN")
	t.Setenv("GH_HOST", "keep-ghp_leak")
	s, state := setupServer(t, "")
	h := githubapptest.New(t)
	h.Make("acme/shop")
	for name, kind := range map[string]string{"GIT_TOKEN": "custom", "HOMEBREW_GITHUB_API_TOKEN": "custom", "GITHUB_PAT": "custom"} {
		if _, err := s.Vault.Set("", kind, name, name, "ghp_leak"+name); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.Vault.Set("", "custom", "shop", "SHOP_KEY", "keep-ghp_leak"); err != nil {
		t.Fatal(err)
	}
	ada := browser{}
	action, manifest, word := ada.asks(t, s, onLocalhost, `{"server":"`+h.URL+`","organization":"acme"}`)
	back, err := h.Create(action, manifest, word)
	if err != nil {
		t.Fatal(err)
	}
	h.Install(strings.Split(ada.comesBack(t, s, strings.TrimPrefix(back, onLocalhost)), "/")[4], "acme/shop")
	apps := theApps(t, s)
	accounts, err := runtime.LoadGitProviders(state)
	if err != nil || len(apps) != 1 {
		t.Fatalf("%v %+v", err, apps)
	}
	address := h.Address("acme/shop")
	dir := runtime.WorkspaceDir(state, address)
	i := slices.IndexFunc(accounts, func(p *runtime.GitProvider) bool { return p.ID == apps[0].ID })
	for _, args := range [][]string{{"init", "-q", "-b", "main", dir}, {"-C", dir, "remote", "add", "origin", address}} {
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("%v %s", err, out)
		}
	}
	if err := s.rt.CloneSignedIn("", dir, address, accounts[i]); err != nil {
		t.Fatal(err)
	}
	has := filepath.Join(t.TempDir(), "has")
	if _, _, err := s.rt.Spawn(runtime.SpawnSpec{Name: "worker", AgentSlug: "sovereign-shell", Cwd: dir, ByPerson: true, GitAccess: true, GitProvider: apps[0].ID, RepoURL: address,
		AgentArgs: []string{"-c", `(env | grep ghp_leak | sort | tr '\n' ' '; echo) >> ` + has + `; sleep 60`}}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.rt.Stop("worker") })
	for end := time.Now().Add(20 * time.Second); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		if b, _ := os.ReadFile(has); strings.Contains(string(b), "\n") {
			if has := strings.TrimSpace(string(b)); has != "GH_HOST=keep-ghp_leak SHOP_KEY=keep-ghp_leak" {
				t.Errorf("an agent of the App's project has %s", has)
			}
			return
		}
	}
	t.Fatal("it did not start")
}
