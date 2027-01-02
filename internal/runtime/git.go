package runtime

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/agenity-org/agenity/internal/codemap"
	"github.com/agenity-org/agenity/internal/connectors"
)

// What the dashboard shows of the repository that an agent works in. An agent
// writes the settings of its repository, and those can name programs that git
// starts and other files that it reads. So the daemon runs no git there. It reads
// the two files it needs, as every file of an agent; see links.go.

// GitBranch is the branch of the repository that dir lies in, "" when there is none.
func (r *Runtime) GitBranch(dir string) string {
	head, _, err := r.repository(dir)
	if err != nil {
		return ""
	}
	ref, _, _ := strings.Cut(r.readSmall(filepath.Join(head, "HEAD")), "\n")
	branch, on := strings.CutPrefix(ref, "ref: refs/heads/")
	if !on {
		return ""
	}
	return strings.TrimSpace(branch)
}

// GitRemote is the address of origin as the settings of that repository name it.
func (r *Runtime) GitRemote(dir string) string {
	_, settings, err := r.repository(dir)
	if err != nil {
		return ""
	}
	// git reads the text that it is given, follows no include in it and looks for no
	// repository around it.
	cmd := exec.Command("git", "config", "--no-includes", "--file", "-", "--get", "remote.origin.url")
	cmd.Stdin = strings.NewReader(r.readSmall(filepath.Join(settings, "config")))
	cmd.Env = append(os.Environ(), "GIT_DIR="+os.DevNull, "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1")
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return WithoutUser(strings.TrimSpace(string(out)))
}

// readSmall is what is in a file, "" when it cannot be read or is no file of git's.
func (r *Runtime) readSmall(path string) string {
	b, _ := r.ReadFile(path)
	return string(b)
}

// repository finds the folder with HEAD and the one with the settings of the
// repository that dir lies in. They differ in a worktree.
func (r *Runtime) repository(dir string) (head, settings string, err error) {
	if dir == "" {
		return "", "", os.ErrNotExist
	}
	if dir, err = r.follow(dir); err != nil {
		return "", "", err
	}
	top, own := r.ownFolder(dir)
	for {
		at := filepath.Join(dir, ".git")
		if _, err := os.Lstat(at); err == nil {
			return r.gitFolders(at)
		}
		up := filepath.Dir(dir)
		if up == dir || own && dir == top { // what lies above that one is not the agent's
			return "", "", os.ErrNotExist
		}
		dir = up
	}
}

// GraphFolder is the folder, without any link, of which an agent in dir gets a
// code graph. The error says in one sentence why there is none.
//
// All its files are read and copied for the graph. So there is one only in a
// repository, and never of the person's home. .git is looked for in dir and above
// it, but not as far up as that home or the state folder. The graph shows what
// lies in dir, not the whole repository, because the agent sees no more either.
func (r *Runtime) GraphFolder(dir string) (string, error) {
	real, _, err := r.graphFolder(dir)
	return real, err
}

// graphFolder is GraphFolder, with the folder of the repository that it lies in.
func (r *Runtime) graphFolder(dir string) (real, top string, err error) {
	if real, err = r.follow(dir); err != nil {
		return "", "", err
	}
	state, err := r.stateFolder()
	if err != nil {
		return "", "", err
	}
	if holdsHome(real) {
		return "", "", errors.New("the home of the person who runs Agenity lies in this folder, so there is no code graph")
	}
	if _, around := holds(real, state); around {
		return "", "", errors.New("this folder holds Agenity's own data, so there is no code graph")
	}
	for at := real; ; at = filepath.Dir(at) {
		rel, around := holds(at, state)
		if around && rel == "" || holdsHome(at) {
			break
		}
		if _, err := os.Lstat(filepath.Join(at, ".git")); err == nil {
			return real, at, nil
		}
		if at == filepath.Dir(at) {
			break
		}
	}
	return "", "", errors.New("this folder is no git repository, so there is no code graph")
}

// OpenGraphFolder is GraphFolder, opened: every link that leads out of it is an error. With it
// comes what the repository around it says about files that are none of its code. Whoever calls
// closes Files.
func (r *Runtime) OpenGraphFolder(dir string) (f codemap.Folder, err error) {
	if f.Path, f.Top, err = r.graphFolder(dir); err != nil {
		return f, err
	}
	f.Leaves = connectors.Here.Leaves()
	f.Modules = r.readSmall(filepath.Join(f.Top, ".gitmodules"))
	if _, settings, err := r.gitFolders(filepath.Join(f.Top, ".git")); err == nil {
		f.Exclude = r.readSmall(filepath.Join(settings, "info/exclude"))
	}
	f.Files, err = r.openFolder(f.Path)
	return f, err
}

func (r *Runtime) gitFolders(at string) (head, settings string, err error) {
	real, err := r.follow(at)
	if err != nil {
		return "", "", err
	}
	if is, err := os.Lstat(real); err != nil || is.IsDir() {
		return real, real, err
	}
	// A worktree has a file there that names its folder in the repository, and that
	// one has a file that names the repository. Each is as good as a link.
	from := func(dir, path string) string {
		if path = strings.TrimSpace(path); filepath.IsAbs(path) {
			return filepath.Clean(path)
		}
		return filepath.Join(dir, path)
	}
	stays := func(file, to string) bool {
		in := r.agentFolders(file)
		return len(in) == 0 || r.staysIn(in[len(in)-1].real, to)
	}
	to, ok := strings.CutPrefix(r.readSmall(real), "gitdir: ")
	if !ok {
		return "", "", fmt.Errorf("%s names no repository", at)
	}
	if head, err = r.follow(from(filepath.Dir(real), to)); err != nil {
		return "", "", err
	}
	// The repository may lie elsewhere when it names this worktree too.
	if !stays(real, head) && from(head, r.readSmall(filepath.Join(head, "gitdir"))) != at {
		return "", "", fmt.Errorf("%s: %w", at, errLeadsOut)
	}
	settings = head
	if common := r.readSmall(filepath.Join(head, "commondir")); common != "" {
		if settings, err = r.follow(from(head, common)); err != nil {
			return "", "", err
		}
		if !stays(filepath.Join(head, "commondir"), settings) {
			return "", "", fmt.Errorf("%s: %w", head, errLeadsOut)
		}
	}
	return head, settings, nil
}
