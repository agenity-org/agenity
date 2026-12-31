package runtime

import (
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/memory"
	"github.com/agenity-org/agenity/internal/persistence/sqlite"
)

// TestBuiltInGitWithTheRealProgram runs where AGENITY_REAL_GITEA names a folder with the
// program gitea: a project is made, code is pushed, a question to the memory of the project finds it,
// and all of it is there after a restart.
func TestBuiltInGitWithTheRealProgram(t *testing.T) {
	bin := os.Getenv("AGENITY_REAL_GITEA")
	if bin == "" {
		t.Skip("AGENITY_REAL_GITEA names no folder with the program gitea")
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	r := &Runtime{stateDir: t.TempDir(), containerRuntime: &BareExecRuntime{}}
	t.Cleanup(r.endBuiltInGit)
	info := must1(EnsureEmbeddedGitea(r.stateDir, "shop"))(t)
	giteaMu.Lock()
	status, _ := os.ReadFile("/proc/" + strconv.Itoa(giteaRun.cmd.Process.Pid) + "/status")
	giteaMu.Unlock()
	for _, line := range strings.Split(string(status), "\n") {
		if strings.HasPrefix(line, "VmRSS") {
			t.Log(line)
		}
	}

	work := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = work
		cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GIT_CONFIG_GLOBAL=/dev/null",
			"GIT_AUTHOR_NAME=a", "GIT_AUTHOR_EMAIL=a@example.com", "GIT_COMMITTER_NAME=a", "GIT_COMMITTER_EMAIL=a@example.com")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %s: %v", args[0], err) // what it says can name the address with the token
		}
		return string(out)
	}
	from := strings.Replace(info.CloneURLBase, "://", "://"+info.AdminUser+":"+info.AdminPass+"@", 1) + "/" + info.AdminUser + "/shop.git"
	git("clone", "-q", from, ".")
	if err := os.WriteFile(filepath.Join(work, "made.txt"), []byte("done\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Join(work, "docs", "adr", "0001-orders.md"), "# 0001: Orders close at 18:00\n\nWhy do orders close at 18:00? The oven needs the night for the sourdough.\n")
	git("add", "made.txt", "docs")
	git("commit", "-q", "-m", "one")
	git("push", "-q", "origin", "HEAD")

	// Without the token nobody reads a project, over the API or with git.
	for _, path := range []string{"/api/v1/user", "/api/v1/repos/" + info.AdminUser + "/shop", "/" + info.AdminUser + "/shop.git/info/refs?service=git-upload-pack"} {
		resp, err := http.Get(info.CloneURLBase + path)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized && resp.StatusCode != http.StatusForbidden {
			t.Errorf("%s answers a stranger with %d", path, resp.StatusCode)
		}
	}

	// The memory of the project reads it, with no account of a person.
	store := must1(sqlite.NewStore(t.Context(), filepath.Join(t.TempDir(), "memory.db")))(t)
	defer store.Close()
	knows := memory.New(memory.Options{Store: store.Memory(), Mirror: r.Mirror})
	project := RepoAddress(info.CloneURLForRepo("shop"))
	if err := knows.Read(t.Context(), project); err != nil {
		t.Fatal(err)
	}
	found := must1(knows.Search(t.Context(), memory.Reader{Project: project}, memory.Question{Words: "Why do orders close at 18:00?"}))(t)
	if len(found.Results) == 0 || !strings.Contains(found.Results[0].ID, "0001-orders") || slices.ContainsFunc(found.Silent, func(s memory.Silent) bool { return s.Source == memory.Repository }) {
		t.Errorf("the memory of the project says %+v", found)
	}

	r.endBuiltInGit()
	if info.answers() {
		t.Fatal("it runs on after Agenity has ended")
	}
	again := must1(EnsureEmbeddedGitea(r.stateDir, "shop"))(t)
	if again.CloneURLBase != info.CloneURLBase || again.AdminPass != info.AdminPass {
		t.Error("it has another address or account after a restart")
	}
	work = t.TempDir()
	git("clone", "-q", from, ".")
	if b, _ := os.ReadFile(filepath.Join(work, "made.txt")); string(b) != "done\n" {
		t.Error("what was pushed is gone after a restart")
	}
}
