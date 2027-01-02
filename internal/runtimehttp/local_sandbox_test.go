package runtimehttp

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/agenity-org/agenity/internal/runtime"
)

// bareServer is a daemon that runs its agents without containers, in a home of
// its own. Asking for the Gitea container fails the test.
func bareServer(t *testing.T) (s *Server, home, state string) {
	t.Helper()
	home, state = t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("CHEPHERD_FORCE_BAREEXEC", "1")
	t.Setenv("CHEPHERD_AGENTS_BESIDE", "1")
	rt, err := runtime.New(state)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(rt.Close)
	orig := ensureEmbeddedGiteaFn
	ensureEmbeddedGiteaFn = func(string, string) (*runtime.EmbeddedGiteaInfo, error) {
		t.Error("asked for the Gitea container, which cannot start here")
		return nil, os.ErrNotExist
	}
	t.Cleanup(func() { ensureEmbeddedGiteaFn = orig })
	return New(rt), home, state
}

func gitIn(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@example.org", "-c", "commit.gpgsign=false"}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

const wizardCwd = "/home/chepherd/repos/chepherd-admin/"

func TestSandboxWithoutContainers(t *testing.T) {
	s, home, state := bareServer(t)
	// The settings of the person must not matter: here every commit would have to
	// be signed by a program that fails, and there is no name and no address.
	if err := os.WriteFile(filepath.Join(home, ".gitconfig"), []byte("[commit]\n\tgpgsign = true\n[gpg]\n\tprogram = false\n[init]\n\tdefaultBranch = other\n[user]\n\tuseConfigOnly = true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_DIR", filepath.Join(home, "elsewhere"))

	dir, err := s.resolveProviderCwd(t.Context(), "embedded", wizardCwd+"my-sandbox", "")
	if err != nil {
		t.Fatalf("the built-in choice: %v", err)
	}
	_ = os.Unsetenv("GIT_DIR")
	if parent := filepath.Join(state, "workspaces"); filepath.Dir(dir) != parent {
		t.Errorf("the sandbox is %s, want a folder in %s", dir, parent)
	}
	if b := gitIn(t, dir, "symbolic-ref", "--short", "HEAD"); b != "main" {
		t.Errorf("branch %q, want main", b)
	}
	if n := gitIn(t, dir, "rev-list", "--count", "HEAD"); n != "1" {
		t.Errorf("%s commits, want one", n)
	}
	if st := gitIn(t, dir, "status", "--porcelain"); st != "" {
		t.Errorf("not clean: %s", st)
	}

	// The next launch finds the work of the last one.
	if err := os.WriteFile(filepath.Join(dir, "work.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	gitIn(t, dir, "add", "work.txt")
	gitIn(t, dir, "commit", "-m", "work")
	again, err := s.resolveProviderCwd(t.Context(), "embedded", wizardCwd+"my-sandbox", "")
	if err != nil || again != dir {
		t.Fatalf("second launch: %s, %v, want %s", again, err, dir)
	}
	if n := gitIn(t, dir, "rev-list", "--count", "HEAD"); n != "2" {
		t.Errorf("%s commits after the second launch, want 2", n)
	}
}

// With podman, but without scripts/start.sh, the daemon would not reach Gitea, whatever
// network the person chose for the agents.
func TestSandboxOfADaemonOnTheMachineWithContainers(t *testing.T) {
	for _, network := range []string{"", "host", "container:chepherd"} {
		t.Run("network "+network, func(t *testing.T) { sandboxWithContainers(t, network) })
	}
}

func sandboxWithContainers(t *testing.T, network string) {
	s, _, state := bareServer(t)
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "podman"), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("CHEPHERD_FORCE_BAREEXEC", "")
	t.Setenv("CHEPHERD_CONTAINER_NETWORK", network)
	rt, err := runtime.New(state)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(rt.Close)
	if n := rt.ContainerRuntime().Name(); n != "podman" {
		t.Fatalf("container runtime %q, want podman", n)
	}
	s.rt = rt
	dir, err := s.resolveProviderCwd(t.Context(), "embedded", wizardCwd+"my-sandbox", "")
	if err != nil || !isGitRepo(dir) {
		t.Errorf("the built-in choice: %s, %v", dir, err)
	}
}

func TestSandboxNameStaysInItsFolder(t *testing.T) {
	s, _, state := bareServer(t)
	for _, cwd := range []string{"", "/", "..", "/x/..", "/x/../..", wizardCwd + "..", wizardCwd + ".git", wizardCwd + "a b;c", "../../../../etc"} {
		dir, err := s.resolveProviderCwd(t.Context(), "embedded", cwd, "")
		if err != nil {
			t.Errorf("%q: %v", cwd, err)
			continue
		}
		if filepath.Dir(dir) != filepath.Join(state, "workspaces") {
			t.Errorf("%q leads to %s", cwd, dir)
		}
	}
}

// The agents of one team start at the same moment and ask for the same sandbox.
func TestSandboxForAWholeTeamAtOnce(t *testing.T) {
	s, _, state := bareServer(t)
	const agents = 16
	dirs, errs := make([]string, agents), make([]error, agents)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := range agents {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			dirs[i], errs[i] = s.resolveProviderCwd(t.Context(), "embedded", wizardCwd+"team", "")
		}()
	}
	close(start)
	wg.Wait()
	for i := range agents {
		if errs[i] != nil || dirs[i] != dirs[0] {
			t.Fatalf("agent %d: %s, %v; agent 0: %s", i, dirs[i], errs[i], dirs[0])
		}
	}
	if n := gitIn(t, dirs[0], "rev-list", "--count", "HEAD"); n != "1" {
		t.Errorf("%s commits, want one", n)
	}
	left, err := os.ReadDir(filepath.Join(state, "workspaces"))
	if err != nil || len(left) != 1 {
		t.Errorf("%d folders under workspaces, want one (%v)", len(left), err)
	}
}

func TestSandboxFolderThatExists(t *testing.T) {
	s, _, state := bareServer(t)
	// A launch that failed with Gitea left an empty folder.
	empty := filepath.Join(state, "workspaces", "embedded-empty")
	// Something else is there: it is somebody's, so it is not touched.
	other := filepath.Join(state, "workspaces", "embedded-other")
	for _, d := range []string{empty, other} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	note := filepath.Join(other, "note.txt")
	if err := os.WriteFile(note, []byte("mine"), 0o600); err != nil {
		t.Fatal(err)
	}

	if dir, err := s.resolveProviderCwd(t.Context(), "embedded", wizardCwd+"empty", ""); err != nil || dir != empty {
		t.Errorf("empty folder: %s, %v", dir, err)
	} else if n := gitIn(t, dir, "rev-list", "--count", "HEAD"); n != "1" {
		t.Errorf("empty folder: %s commits, want one", n)
	}
	if _, err := s.resolveProviderCwd(t.Context(), "embedded", wizardCwd+"other", ""); err == nil || !strings.Contains(err.Error(), other) {
		t.Errorf("a folder with other files: error %v, want one that names %s", err, other)
	}
	if b, err := os.ReadFile(note); err != nil || string(b) != "mine" {
		t.Errorf("the file in it is now %q, %v", b, err)
	}
}

// A person may have put something of their own where the sandbox belongs.
func TestSandboxLeavesAFileOrALinkAlone(t *testing.T) {
	s, _, state := bareServer(t)
	workspaces := filepath.Join(state, "workspaces")
	elsewhere := t.TempDir()
	if err := os.MkdirAll(workspaces, 0o755); err != nil {
		t.Fatal(err)
	}
	at := func(name string) string { return filepath.Join(workspaces, "embedded-"+name) }
	if err := os.WriteFile(at("file"), []byte("mine"), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, target := range map[string]string{"link": elsewhere, "broken-link": filepath.Join(elsewhere, "nothing")} {
		if err := os.Symlink(target, at(name)); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"file", "link", "broken-link"} {
		if dir, err := s.resolveProviderCwd(t.Context(), "embedded", wizardCwd+name, ""); err == nil || !strings.Contains(err.Error(), at(name)) {
			t.Errorf("%s: %q, error %v, want one that names %s", name, dir, err, at(name))
		}
	}
	if b, err := os.ReadFile(at("file")); err != nil || string(b) != "mine" {
		t.Errorf("the file is now %q, %v", b, err)
	}
	for _, name := range []string{"link", "broken-link"} {
		if _, err := os.Readlink(at(name)); err != nil {
			t.Errorf("the link is gone: %v", err)
		}
	}
	if left, err := os.ReadDir(workspaces); err != nil || len(left) != 3 {
		t.Errorf("%d entries under workspaces, want the three that were there (%v)", len(left), err)
	}
}
