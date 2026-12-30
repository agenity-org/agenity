package runtime

import (
	"net/http"
	"net/http/cgi"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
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
