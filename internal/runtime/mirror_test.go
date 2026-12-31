package runtime

import (
	"fmt"
	"io/fs"
	"net/http"
	"net/http/cgi"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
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

// The projects at the built-in Git server are private, and no account of a person is for them. The
// memory reads them with the login of that server. By this way it gets to nobody else.
func TestTheMemoryReadsTheBuiltInGit(t *testing.T) {
	r, state := bareRuntime(t)
	address, bare := aGitServer(t, giteaAdminUser, "made-up")
	project := strings.TrimSuffix(address, ".git")
	if _, _, err := r.Mirror(t.Context(), project); err == nil {
		t.Fatal("this project is not private")
	}
	put(t, filepath.Join(giteaDir(state), "credentials.json"), fmt.Sprintf(`{"clone_url_base":%q,"admin_user":%q,"admin_pass":"made-up"}`, GitServer(address), giteaAdminUser))
	head, err := exec.Command("git", "-C", bare, "rev-parse", "main").Output()
	if err != nil {
		t.Fatal(err)
	}
	dir, commit, err := r.Mirror(t.Context(), project)
	if err != nil || commit != strings.TrimSpace(string(head)) {
		t.Fatalf("Mirror = %q, %v, want %s", commit, err, head)
	}
	if err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		if b, err := os.ReadFile(path); err != nil || strings.Contains(string(b), "made-up") {
			t.Errorf("the login is in %s, %v", path, err)
		}
		return nil
	}); err != nil {
		t.Error(err)
	}

	// Who opens a repository by its address gets an account for the clone and its agents.
	if p, err := r.RepositoryAccess(project); err == nil || p != nil {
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
	const its = "https://git.example.org/ada/app"
	clone := WorkspaceDir(state, its)
	origin := func(address string) {
		t.Helper()
		for _, args := range [][]string{{"init", "-q", clone}, {"-C", clone, "config", "remote.origin.url", address}} {
			if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
				t.Fatalf("%v: %s", err, out)
			}
		}
	}
	origin(its)
	if _, err := cloneServers(state, filepath.Base(clone), nil, GitServer(its)); err != nil {
		t.Fatal(err)
	}
	d := &desired{id: "ada", home: "ada", spec: SpawnSpec{Name: "ada", folder: folder{at: clone, real: clone}}}
	r.mu.Lock()
	r.desired["ada"] = d
	r.mu.Unlock()
	r.noteRepo(d, d.spec)
	origin(project)
	if all := r.TicketRepos(); !slices.Equal(all, []string{its}) {
		t.Errorf("the memory reads %q", all)
	}
}
