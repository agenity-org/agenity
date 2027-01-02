package runtimehttp

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/agenity-org/agenity/internal/runtime"
)

// sandboxDir is the folder of the built-in sandbox with this name. WorkspaceDir
// leaves no dot and no slash in it, so it is always directly under workspaces.
func sandboxDir(stateDir, name string) string {
	return runtime.WorkspaceDir(stateDir, "embedded-"+name)
}

// localSandbox is the built-in sandbox of a daemon that does not run in its own
// container (scripts/start.sh), where it would not reach the built-in Git server: a plain git
// repository with the branch main and one first commit. It needs no network. A
// sandbox that exists is used again.
//
// All agents of a team ask for it at the same moment. Each makes a repository
// under a name of its own and renames it into place; the first one wins and the
// others use what they find there, so nobody ever sees half a repository.
func localSandbox(stateDir, name string) (string, error) {
	dir := sandboxDir(stateDir, name)
	if isGitRepo(dir) {
		return dir, nil
	}
	if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
		return "", fmt.Errorf("built-in sandbox: %w", err)
	}
	fresh, err := os.MkdirTemp(filepath.Dir(dir), ".new-")
	if err != nil {
		return "", fmt.Errorf("built-in sandbox: %w", err)
	}
	defer os.RemoveAll(fresh)
	if err := firstCommit(fresh, name); err != nil {
		return "", fmt.Errorf("built-in sandbox: %w", err)
	}
	// The system puts a folder only in the place of nothing or of an empty folder,
	// which an earlier failed launch leaves. A file, a link or a folder with files
	// is somebody's and stays. (os.Rename refuses the empty folder too.)
	if err := syscall.Rename(fresh, dir); err != nil && !isGitRepo(dir) {
		return "", fmt.Errorf("built-in sandbox: cannot make %s: %w (if something else is there, move it away or choose another name)", dir, err)
	}
	return dir, nil
}

func isGitRepo(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, ".git"))
	return err == nil
}

func firstCommit(dir, name string) error {
	if err := os.Chmod(dir, 0o755); err != nil { // MkdirTemp makes it 0700
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("# "+name+"\n"), 0o644); err != nil {
		return err
	}
	// The settings of the machine and of the person stay out: they may ask for a
	// signature, run a hook, or name nobody.
	env := []string{"HOME=" + dir, "GIT_CONFIG_NOSYSTEM=1"}
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "GIT_") && !strings.HasPrefix(kv, "HOME=") && !strings.HasPrefix(kv, "XDG_CONFIG_HOME=") {
			env = append(env, kv)
		}
	}
	for _, args := range [][]string{
		{"init", "--quiet"},
		{"symbolic-ref", "HEAD", "refs/heads/main"},
		{"add", "README.md"},
		{"-c", "user.name=Agenity", "-c", "user.email=agenity@localhost", "commit", "--quiet", "-m", "Initial commit"},
	} {
		cmd := exec.Command("git", args...)
		cmd.Dir, cmd.Env = dir, env
		if out, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("git %s: %w (%s)", args[0], err, strings.TrimSpace(string(out)))
		}
	}
	return nil
}
