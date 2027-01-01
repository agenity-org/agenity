package runtime

import (
	"net/http/cgi"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A lead that puts the work of its helper together fetches the branch that the helper has pushed.
// A clone that knows the main branch alone answers nothing, and the lead looks for a fault in the work.
func TestALeadSeesTheBranchOfItsHelper(t *testing.T) {
	noPerson(t)
	served, work := t.TempDir(), t.TempDir()
	bare := filepath.Join(served, "ada", "shop.git")
	if err := os.MkdirAll(bare, 0o755); err != nil {
		t.Fatal(err)
	}
	gitAs(t, bare, "init", "--quiet", "--bare", "--initial-branch=trunk")
	gitAs(t, work, "init", "--quiet", "--initial-branch=trunk")
	for _, message := range []string{"one", "two", "three"} {
		gitAs(t, work, "commit", "--quiet", "--allow-empty", "-m", message)
	}
	gitAs(t, work, "push", "--quiet", bare, "trunk")
	backend := filepath.Join(gitAs(t, work, "--exec-path"), "git-http-backend")
	srv := httptest.NewServer(&cgi.Handler{Path: backend, Env: []string{"GIT_PROJECT_ROOT=" + served, "GIT_HTTP_EXPORT_ALL=1"}})
	defer srv.Close()
	address := srv.URL + "/ada/shop.git"

	pushed := func(branch string) string {
		gitAs(t, work, "checkout", "--quiet", "-B", branch, "trunk")
		gitAs(t, work, "commit", "--quiet", "--allow-empty", "-m", "work on "+branch)
		gitAs(t, work, "push", "--quiet", bare, branch)
		return gitAs(t, work, "rev-parse", "HEAD")
	}
	sees := func(t *testing.T, clone, branch, commit string) {
		t.Helper()
		gitAs(t, clone, "fetch", "--quiet")
		if got := gitAs(t, clone, "for-each-ref", "--format=%(objectname)", "refs/remotes/origin/"+branch); got != commit {
			t.Fatalf("after git fetch origin/%s is %q, want %s", branch, got, commit)
		}
		gitAs(t, clone, "merge", "--quiet", "--ff-only", "origin/"+branch)
	}

	r, state := bareRuntime(t)
	early := pushed("agenity/early")
	fresh := filepath.Join(state, "workspaces", "ada-shop")
	if err := r.CloneRepository("", fresh, address, "", "", false); err != nil {
		t.Fatal(err)
	}
	if got := gitAs(t, fresh, "branch", "--show-current"); got != "trunk" {
		t.Errorf("a new clone stands on %q", got)
	}
	if got := gitAs(t, fresh, "rev-list", "--count", "HEAD"); got != "1" {
		t.Errorf("a new clone has brought %s commits, one is enough to begin", got)
	}
	if got := gitAs(t, fresh, "rev-parse", "origin/agenity/early"); got != early {
		t.Errorf("a new clone has %s of a branch that was there, want %s", got, early)
	}
	sees(t, fresh, "agenity/helper", pushed("agenity/helper"))

	// As an earlier version has made it.
	old := filepath.Join(state, "workspaces", "ada-old")
	gitAs(t, "/", "clone", "--quiet", "--depth=1", address, old)
	if _, err := prepareClone(state, old); err != nil {
		t.Fatal(err)
	}
	sees(t, old, "agenity/second", pushed("agenity/second"))
	before := got(t, filepath.Join(old, ".git", "config"))
	if _, err := prepareClone(state, old); err != nil {
		t.Fatal(err)
	}
	if after := got(t, filepath.Join(old, ".git", "config")); after != before || strings.Count(after, "fetch =") != 1 {
		t.Errorf("the settings changed again:\n%s", after)
	}
}

func TestOnlyALineForOneBranchBecomesOneForAll(t *testing.T) {
	const all = "\tfetch = +refs/heads/*:refs/remotes/origin/*\n"
	for line, want := range map[string]string{
		"\tfetch = +refs/heads/main:refs/remotes/origin/main\n":         all,
		"\tfetch = +refs/heads/feat/a.b:refs/remotes/origin/feat/a.b\n": all,
		all: all,
		"\tfetch = +refs/heads/main:refs/remotes/origin/theirs\n":              "",
		"\tfetch = +refs/heads/feat/*:refs/remotes/origin/feat/*\n":            "",
		"\tfetch = +refs/tags/v1:refs/tags/v1\n":                               "",
		"\turl = https://git.example.org/fetch = +refs/heads/a:refs/remotes\n": "",
	} {
		if want == "" {
			want = line
		}
		const head = "[remote \"origin\"]\n"
		if got := allBranches(head + line + "[core]\n"); got != head+want+"[core]\n" {
			t.Errorf("%q became %q", line, got)
		}
	}
}
