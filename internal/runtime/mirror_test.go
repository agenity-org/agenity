package runtime

import (
	"fmt"
	"io/fs"
	"maps"
	"net/http"
	"net/http/cgi"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	gitea "github.com/agenity-org/agenity/connectors/gitea/server"
	"github.com/agenity-org/agenity/internal/runtime/giteatest"
)

// The copy has the history, follows the main branch whatever it is called, also over a history that
// was written anew, and asks the server for nothing when there is nothing new.
func TestTheMirrorFollowsTheMainBranch(t *testing.T) {
	work, served := t.TempDir(), t.TempDir()
	git := func(dir string, args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=Ada", "-c", "user.email=ada@example.org", "-c", "commit.gpgsign=false"}, args...)...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	bare := filepath.Join(served, "ada", "shop.git")
	if err := os.MkdirAll(bare, 0o755); err != nil {
		t.Fatal(err)
	}
	git(bare, "init", "-q", "--bare", "-b", "trunk")
	home := strings.TrimSpace(git(work, "--exec-path"))
	packs := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/git-upload-pack") && r.Header.Get("Content-Length") != "" {
			packs++
		}
		(&cgi.Handler{Path: filepath.Join(home, "git-http-backend"), Env: []string{"GIT_PROJECT_ROOT=" + served, "GIT_HTTP_EXPORT_ALL=1"}}).ServeHTTP(w, r)
	}))
	defer srv.Close()
	address := srv.URL + "/ada/shop"
	r := &Runtime{stateDir: t.TempDir()}

	if dir, commit, err := r.Mirror(t.Context(), address); err != nil || commit != "" || dir != "" {
		t.Fatalf("a repository without a commit: %q %q %v", dir, commit, err)
	}

	git(work, "init", "-q", "-b", "trunk")
	commit := func(message string) string {
		git(work, "commit", "-q", "--allow-empty", "-m", message)
		return git(work, "rev-parse", "HEAD")
	}
	first := commit("one")
	second := commit("two")
	git(work, "push", "-q", bare, "trunk")
	mirror := func(want string) (dir string) {
		t.Helper()
		dir, got, err := r.Mirror(t.Context(), address)
		if err != nil || got != want {
			t.Fatalf("Mirror = %q, %v, want %q", got, err, want)
		}
		return dir
	}
	dir := mirror(second)
	if !strings.HasPrefix(dir, filepath.Join(r.stateDir, "memory")) || git(dir, "rev-list", "--count", mirrorBranch) != "2" {
		t.Errorf("the copy in %s has not the whole history", dir)
	}

	asked := packs
	mirror(second)
	quiet := packs - asked
	third := commit("three")
	git(work, "push", "-q", bare, "trunk")
	asked = packs
	mirror(third)
	if busy := packs - asked; quiet >= busy {
		t.Errorf("without news the server is asked %d times, with some %d", quiet, busy)
	}

	git(work, "reset", "-q", "--hard", first)
	other := commit("another two")
	git(work, "push", "-q", "--force", bare, "trunk")
	mirror(other)
	if got := git(dir, "log", "--format=%s", mirrorBranch); got != "another two\none" {
		t.Errorf("after a history that was written anew: %q", got)
	}

	srv.Close()
	if _, _, err := r.Mirror(t.Context(), address); err == nil || !strings.Contains(err.Error(), "does not answer") {
		t.Errorf("a server that is silent: %v", err)
	}
	for _, address := range []string{"", "/home/ada/shop", "ext::sh -c true", "--upload-pack=x"} {
		if _, _, err := r.Mirror(t.Context(), address); err == nil {
			t.Errorf("%q was taken as the address of a repository", address)
		}
	}
	if r.mirrorDir("https://git.example.org/a-b/c") == r.mirrorDir("https://git.example.org/a/b-c") {
		t.Error("two repositories have one folder")
	}
}

// aBuiltInServer is the built-in Git server with the project ada/demo and what git gets of it. asked are
// the accounts that git was used with.
func aBuiltInServer(t *testing.T) (project, bare string, asked func() []string) {
	t.Helper()
	withGrace(t, 0)
	address, bare := aGitServer(t, "", "")
	git := httputil.NewSingleHostReverseProxy(must1(url.Parse(GitServer(address)))(t))
	h := giteatest.Open("", gitea.AdminUser, "made-up")
	h.Make("ada/demo", true)
	var mu sync.Mutex
	used := map[string]bool{}
	srv := giteatest.Serve(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, word, _ := r.BasicAuth()
		switch {
		case strings.HasPrefix(r.URL.Path, "/api/"):
			h.ServeHTTP(w, r)
		case h.May(user, word, "ada/demo") == "":
			w.Header().Set("WWW-Authenticate", `Basic realm="git"`)
			w.WriteHeader(http.StatusUnauthorized)
		default:
			mu.Lock()
			used[user] = true
			mu.Unlock()
			git.ServeHTTP(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv.URL + "/ada/demo", bare, func() []string {
		mu.Lock()
		defer mu.Unlock()
		return slices.Sorted(maps.Keys(used))
	}
}

// The projects at the built-in Git server are private, and no account of a person is for them. The
// memory and the rounds read each with the login of that project, which gets by this way to nobody else.
// Who comes home from another computer, and whom one from there starts here, gets a clone of its own. It has the
// login of the project, and nothing that is called alike is taken for it.
func TestACloneForOneAgentHasTheLoginOfItsProject(t *testing.T) {
	r, state := bareRuntime(t)
	project, _, asked := aBuiltInServer(t)
	put(t, filepath.Join(builtIn(state).Dir(), "credentials.json"), fmt.Sprintf(`{"clone_url_base":%q,"admin_user":%q,"admin_pass":"made-up"}`, GitServer(project), gitea.AdminUser))
	account := r.farAccount(SpawnSpec{RepoURL: project})
	dir := r.ownClone(project, "ada")
	if dir == WorkspaceDir(state, project+"-ada") {
		t.Errorf("the project %s-ada would be opened in %s", project, dir)
	}
	f, err := r.cloneFor(dir, project, "agenity/ada", account)
	if err != nil {
		t.Fatal(err)
	}
	if by := asked(); !slices.Equal(by, []string{"agenity-demo"}) {
		t.Errorf("it was cloned as %q", by)
	}
	if c := got(t, filepath.Join(f.at, ".git", "config")); !strings.Contains(c, "git-login") || strings.Contains(c, "made-up") {
		t.Errorf("its settings: %s", c)
	}
	if list, err := r.Projects(); err != nil || len(list) != 0 {
		t.Errorf("a person began no work, and the page shows %+v, %v", list, err)
	}
	info, _, err := r.Spawn(SpawnSpec{Name: "ada", AgentSlug: "sovereign-shell", Cwd: f.at, folder: f, AgentArgs: []string{"-c", "sleep 60"}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Stop("ada") })
	ada := Caller{Name: "ada", ID: info.AgentID}
	if user, _, err := r.GitLoginFor(ada, GitServer(project)); err != nil || user != "agenity-demo" {
		t.Errorf("its git gets the login of %q, %v", user, err)
	}
	if repo := r.TicketRepo(Standing{id: ada.ID}); repo != project {
		t.Errorf("it has the tickets of %q", repo)
	}
	if login, has := r.loginFor(must1(r.specThere(SpawnSpec{}, "ada", "kubernetes"))(t)); !has || r.gitReady(&login, project) != nil || login.user != "agenity-demo" {
		t.Errorf("when it moves, its work goes to the server as %q", login.user)
	}
	if login, _ := r.loginFor(SpawnSpec{RepoURL: project}); r.gitReady(&login, GitServer(project)+"/ada/none") == nil {
		t.Error("there is a login for what is no repository")
	}
}

func TestTheDaemonReadsTheBuiltInGitAsTheProject(t *testing.T) {
	r, state := bareRuntime(t)
	project, bare, asked := aBuiltInServer(t)
	if _, _, err := r.Mirror(t.Context(), project); err == nil {
		t.Fatal("this project is not private")
	}
	put(t, filepath.Join(builtIn(state).Dir(), "credentials.json"), fmt.Sprintf(`{"clone_url_base":%q,"admin_user":%q,"admin_pass":"made-up"}`, GitServer(project), gitea.AdminUser))
	head, err := exec.Command("git", "-C", bare, "rev-parse", "main").Output()
	if err != nil {
		t.Fatal(err)
	}
	dir, commit, err := r.Mirror(t.Context(), project)
	if err != nil || commit != strings.TrimSpace(string(head)) {
		t.Fatalf("Mirror = %q, %v, want %s", commit, err, head)
	}
	if heads, main, err := r.BranchesOf(t.Context(), project); err != nil || main != "main" || heads["main"] != commit {
		t.Errorf("the branches are %v, %q, %v", heads, main, err)
	}
	into := filepath.Join(t.TempDir(), "round")
	if out, err := exec.Command("git", "init", "-q", "--bare", into).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if err := r.FetchBranches(t.Context(), project, into, "main"); err != nil {
		t.Error(err)
	}
	if by := asked(); !slices.Equal(by, []string{"agenity-demo"}) {
		t.Errorf("the memory and the round read it as %q", by)
	}
	its := must1(GitAccounts(state, project))(t)[0].Token
	if err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		if b, err := os.ReadFile(path); err != nil || strings.Contains(string(b), "made-up") || strings.Contains(string(b), its) {
			t.Errorf("the login is in %s, %v", path, err)
		}
		return nil
	}); err != nil {
		t.Error(err)
	}

	// Who opens a repository by its address gets an account for the clone and its agents.
	if p, err := r.RepositoryAccess(project, ""); err == nil || p != nil {
		t.Errorf("the login of the built-in server goes into a clone: %v", err)
	}

	// Another server does not hear it, also not one at the same name.
	var heard []string
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		heard = append(heard, r.Header.Get("Authorization"))
		w.Header().Set("WWW-Authenticate", `Basic realm="git"`)
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer other.Close()
	if _, _, err := r.Mirror(t.Context(), other.URL+"/ada/demo"); err == nil {
		t.Error("a server that lets nobody in was read")
	}
	if len(heard) == 0 || slices.ContainsFunc(heard, func(s string) bool { return s != "" }) {
		t.Errorf("another server was asked %d times, and heard a login", len(heard))
	}

	// An agent writes the address of this project into the clone of another one: the memory stays with its own.
	const own = "https://git.example.org/ada/app"
	clone := WorkspaceDir(state, own)
	origin := func(address string) {
		t.Helper()
		for _, args := range [][]string{{"init", "-q", clone}, {"-C", clone, "config", "remote.origin.url", address}} {
			if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
				t.Fatalf("%v: %s", err, out)
			}
		}
	}
	origin(own)
	if _, err := cloneServers(state, filepath.Base(clone), nil, GitServer(own)); err != nil {
		t.Fatal(err)
	}
	d := &desired{id: "ada", home: "ada", spec: SpawnSpec{Name: "ada", folder: folder{at: clone, real: clone}}}
	r.mu.Lock()
	r.desired["ada"] = d
	r.mu.Unlock()
	r.noteRepo(d, d.spec)
	origin(project)
	if all := r.TicketRepos(); !slices.Equal(all, []string{own}) {
		t.Errorf("the memory reads %q", all)
	}
}
