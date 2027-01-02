package runtime

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/agenity-org/agenity/internal/apart"
)

// Where no agent runs beside Agenity (CHEPHERD_AGENTS_APART), the folders of those who did are still there, and Agenity runs git in them to
// bring their work out. See docs/adr/0094-only-agenity-runs-in-its-container.md, and internal/apart for the settings that count there.

var gitAnew sync.Mutex // one at a time lays the settings anew

// leadsTo is where a path leads without any link, also when nothing is there.
func leadsTo(path string) (string, error) {
	return goAlong(path, func(_, to string) string { return to })
}

// gitOfAnAgent makes the folder of an agent one in which Agenity itself can run git. Every git that Agenity starts beside itself in such a
// folder goes through here first. The error says why the work in it cannot be read, and then nothing ran.
//
// It does so each time and not once: what an agent wrote could say that it is done.
func (r *Runtime) gitOfAnAgent(cwd string) error {
	gitAnew.Lock()
	defer gitAnew.Unlock()
	err := r.gitBelow(cwd)
	if errors.Is(err, apart.ErrNoAnswer) { // it can be asked again
		return fmt.Errorf("its repository could not be looked at: %w", err)
	} else if err != nil {
		return staysError{error: fmt.Errorf("its repository cannot be opened safely: %w", err)}
	}
	return nil
}

func (r *Runtime) gitBelow(cwd string) error {
	top, err := leadsTo(cwd)
	if err != nil {
		return withoutPath(err)
	}
	own, isOwn := r.ownFolder(top)
	for at := top; ; at = filepath.Dir(at) { // as changes.sh looks for it
		if _, err := os.Lstat(filepath.Join(at, ".git")); err == nil {
			top = at
			break
		}
		if isOwn && at == own || at == filepath.Dir(at) {
			break
		}
	}
	if state, err := r.stateFolder(); err != nil {
		return err
	} else if _, holds := holds(top, state); holds {
		return errors.New("the folder around it holds Agenity's own data")
	}

	var plain []apart.Folder // the folders of git's that are as Agenity wrote them
	var files []string       // where a file called .git lies
	err = filepath.WalkDir(top, func(path string, e fs.DirEntry, err error) error {
		rel, _ := filepath.Rel(top, path)
		switch {
		case errors.Is(err, fs.ErrPermission):
			return noGitThere{fmt.Errorf("nobody may look into %s", cmp.Or(visible(strings.TrimPrefix(rel, ".")), "it"))}
		case err != nil:
			return withoutPath(err)
		case e.Name() != ".git" || path == top:
			return nil
		case e.IsDir():
			these, err := apart.CloneFolder(path, top)
			if err != nil {
				return orNoGit(err)
			}
			plain = append(plain, these...)
			return fs.SkipDir
		case e.Type().IsRegular():
			files = append(files, filepath.Dir(path))
			return nil
		}
		return noGitThere{fmt.Errorf("%s is a link", visible(rel))}
	})
	if err != nil {
		return err
	}
	for _, dir := range files {
		err := namesOneOf(plain, dir)
		if common := r.repositoryOfTree(dir); err != nil && common != "" {
			these, not := apart.CloneFolder(common, filepath.Dir(common))
			if not != nil {
				return orNoGit(not)
			}
			plain = append(plain, these...)
			err = namesOneOf(plain, dir)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// repositoryOfTree is the folder .git of the repository of which dir is a further work tree, as its file .git says, and "" when that is none
// in a folder that Agenity has made for an agent. A helper can work in such a one, see method.go.
func (r *Runtime) repositoryOfTree(dir string) string {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return ""
	}
	defer root.Close()
	said, _, err := readSettings(root, ".git")
	at, is := strings.CutPrefix(strings.TrimSuffix(said, "\n"), "gitdir: ")
	common := filepath.Dir(filepath.Dir(at))
	if err != nil || !is || filepath.Base(filepath.Dir(at)) != "worktrees" || filepath.Base(common) != ".git" {
		return ""
	}
	if real, err := leadsTo(common); err != nil || real != common {
		return ""
	}
	if _, is := r.cloneOf(common); !is {
		return ""
	}
	return common
}

// noGitThere is why Agenity runs no git in a folder, and that does not go away: something in it is not what git itself makes.
type noGitThere struct{ error }

func (e noGitThere) Unwrap() error { return e.error }

func orNoGit(err error) error {
	if is := (apart.NotPlain{}); errors.As(err, &is) {
		return noGitThere{err}
	}
	return err
}

// namesOneOf is whether the file .git in dir is just what git writes there for one of these.
func namesOneOf(plain []apart.Folder, dir string) error {
	for _, f := range plain {
		if is, err := f.IsNamedIn(dir); is || err != nil {
			return orNoGit(err)
		}
	}
	return noGitThere{errors.New("a file called .git in it names a folder that is none of its repositories")}
}
