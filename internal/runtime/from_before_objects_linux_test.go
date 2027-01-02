package runtime

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	gitea "github.com/agenity-org/agenity/connectors/gitea/server"
	"github.com/agenity-org/agenity/internal/apart"
	"github.com/agenity-org/agenity/internal/gitserver"
)

// gitTries runs git as a server does, also where it may fail.
func gitTries(dir, in string, args ...string) (string, error) {
	c := exec.Command("git", args...)
	c.Dir, c.Stdin = dir, strings.NewReader(in)
	c.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_TERMINAL_PROMPT=0")
	b, err := c.CombinedOutput()
	return string(b), err
}

// twoServed makes two projects of the built-in Git server, shop and bank.
func twoServed(t *testing.T) (dir, shop, bank string) {
	t.Helper()
	dir = t.TempDir()
	in := filepath.Join(dir, "repositories", gitea.Owner)
	if err := os.MkdirAll(in, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"shop.git", "bank.git"} {
		gitIn(t, in, "", "init", "-q", "--bare", "-b", "main", name)
	}
	return dir, filepath.Join(in, "shop.git"), filepath.Join(in, "bank.git")
}

// pushed puts a commit with one file on main of a bare repository.
func pushed(t *testing.T, repo, text string) (commit string) {
	t.Helper()
	blob := gitIn(t, repo, text+"\n", "hash-object", "-w", "--stdin")
	tree := gitIn(t, repo, "100644 blob "+blob+"\tplan.txt\n", "mktree")
	commit = gitIn(t, repo, "", "commit-tree", "-m", text, tree)
	gitIn(t, repo, "", "update-ref", "refs/heads/main", commit)
	return commit
}

// hasNothingOf wants that whoever may read one repository gets nothing that is pushed to the other one.
func hasNothingOf(t *testing.T, one, other string) {
	t.Helper()
	commit, mine := pushed(t, other, "for this project alone"), t.TempDir()
	if said, _ := gitTries(mine, "0000", "receive-pack", "--http-backend-info-refs", one); strings.Contains(said, commit) {
		t.Errorf("a push is told of a commit of the other project: %q", said)
	}
	gitIn(t, mine, "", "init", "-q")
	_, _ = gitTries(mine, "", "-c", "protocol.version=2", "fetch", "-q", "file://"+one, commit)
	if text, err := gitTries(mine, "", "show", commit+":plan.txt"); err == nil {
		t.Errorf("a fetch brings a file of the other project: %q", text)
	}
}

// A project of the built-in Git server has all of its objects itself, and so has a copy. A list of further folders in it goes as a whole.
func TestEachProjectOfTheServerHasItsObjectsItself(t *testing.T) {
	dir, shop, bank := twoServed(t)
	was, list := pushed(t, shop, "of the shop"), filepath.Join(shop, "objects", "info", "alternates")
	for what, settles := range map[string]func() error{
		"served": func() error { return gitea.New(gitserver.In{Outside: toHostPath}).FolderAnew(dir) },
		"a copy": func() error { return apart.GitFolder(shop, filepath.Dir(shop)) },
	} {
		put(t, list, "../../bank.git/objects\n")
		if err := settles(); err != nil {
			t.Fatal(err)
		}
		if isThere(list) || gitIn(t, shop, "", "rev-parse", "main") != was {
			t.Errorf("%s: its list is still there, or its branch is another one", what)
		}
		hasNothingOf(t, shop, bank)
	}
}

// A whole folder of git's can lie below the names of branches or of their logs. What git writes there is none of its files.
func TestNoRepositoryLiesAmongTheBranchesOrTheirLogs(t *testing.T) {
	for _, in := range []string{"logs/x", "logs/refs/x", "refs/x", "refs/heads/x"} {
		t.Run(in, func(t *testing.T) {
			dir, shop, bank := twoServed(t)
			pushed(t, shop, "of the shop")
			at := filepath.Join(shop, in)
			if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
				t.Fatal(err)
			}
			gitIn(t, dir, "", "init", "-q", "--bare", "-b", "main", at)
			pushed(t, at, "within")
			for _, gone := range []string{"description", "info", "hooks", "branches"} {
				if err := os.RemoveAll(filepath.Join(at, gone)); err != nil {
					t.Fatal(err)
				}
			}
			put(t, filepath.Join(at, "objects", "info", "alternates"), filepath.Join(bank, "objects")+"\n")
			put(t, filepath.Join(shop, "objects", "info", "alternates"), at+"/objects\n")
			if err := apart.GitFolder(shop, shop); err == nil {
				t.Error("a copy with it is taken for a plain one")
			}
			if err := gitea.New(gitserver.In{Outside: toHostPath}).FolderAnew(dir); err != nil {
				t.Fatal(err)
			}
			if isThere(shop) || !isThere(filepath.Join(dir, gitea.AsideFolder, gitea.Owner, "shop.git", in, "HEAD")) {
				t.Error("it is served, or something of it is deleted")
			}
			if !isThere(bank) {
				t.Error("the other project is not served")
			}
		})
	}
}

// A git that was ended, because memory is short or its time was over, says nothing about the folder. A sound project stays where it is, whoever
// asked hears it, and the next time it goes on.
func TestAGitThatWasEndedLaysNothingAside(t *testing.T) {
	real, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	for what, when := range map[string]string{"at the question which folder it is": "rev-parse", "at its settings": "config"} {
		t.Run(what, func(t *testing.T) {
			dir, shop, _ := twoServed(t)
			pushed(t, shop, "of the shop")
			r := newDaemon(t)
			inPlace(r)
			t.Setenv("CHEPHERD_AGENTS_APART", "1")
			work := filepath.Join(r.stateDir, "workspaces", "shop")
			gitIn(t, dir, "", "clone", "-q", shop, work)

			bin, path := t.TempDir(), os.Getenv("PATH")
			put(t, filepath.Join(bin, "git"), "#!/bin/sh\ncase \" $* \" in *\" "+when+" \"*) kill -9 $$ ;; esac\nexec "+real+" \"$@\"\n")
			if err := os.Chmod(filepath.Join(bin, "git"), 0o755); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", bin+":"+path)
			if err := gitea.New(gitserver.In{Outside: toHostPath}).FolderAnew(dir); !errors.Is(err, apart.ErrNoAnswer) || !isThere(shop) || isThere(filepath.Join(dir, gitea.AsideFolder)) {
				t.Errorf("the server says %v, and the project is served: %v", err, isThere(shop))
			}
			if err := r.gitOfAnAgent(work); !errors.Is(err, apart.ErrNoAnswer) || errors.As(err, new(staysError)) || errors.As(err, new(noGitThere)) {
				t.Errorf("of the work of an agent it says for good: %v", err)
			}

			t.Setenv("PATH", path)
			if err := gitea.New(gitserver.In{Outside: toHostPath}).FolderAnew(dir); err != nil || !isThere(shop) {
				t.Errorf("the next time the server says %v", err)
			}
			if err := r.gitOfAnAgent(work); err != nil {
				t.Errorf("the next time of the work of an agent: %v", err)
			}
		})
	}
}
