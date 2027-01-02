package runtime

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"

	"github.com/agenity-org/agenity/internal/register"
)

// Agenity itself, and each seat, goes on beside Agenity where no agent does. Its folders lie in the state folder, where those who ran beside it
// could write, and its program runs what it finds there: hooks, plugins, tool servers, settings that a server is said to have sent. So before
// each start they are emptied but for the sign-in and the conversation, and what belongs there is written anew.

// staying says what stays in the settings folder of a program: one file with its sign-in, and the conversations in a folder.
type staying struct{ signIn, talks string }

var keptOf = map[*signer]staying{
	claudeSigns: {signInFileName, "projects"},
	codexSigns:  {"", "sessions"}, // its sign-in is a link that is laid anew
}

// itselfAlone does that for what does not depend on an account, and gives Claude Code without one a settings folder of its own: else it would
// take that of the home. For anybody else it does nothing.
func (r *Runtime) itselfAlone(d *desired, spec *SpawnSpec) (env []string, err error) {
	if !spec.itself || !r.apart() {
		return nil, nil
	}
	if err := r.emptiedIn(filepath.Join("sessions", spec.place)); err != nil {
		return nil, err
	}
	if signerFor(spec.AgentSlug) != claudeSigns || spec.account != "" {
		return nil, nil
	}
	at := filepath.Join("agents", d.home, "home")
	r.mu.Lock()
	d.claudeHome = at // saved with the start, see willStart
	r.mu.Unlock()
	spec.claudeHome = filepath.Join(r.stateDir, at)
	return []string{configFolderEnv + "=" + filepath.Join(spec.claudeHome, claudeSigns.folder)}, r.ownOnly(*spec)
}

// ownWorkspace is the folder in which Agenity itself runs, or a seat. Nothing is in it: what an agent left there would count as the settings of
// a repository.
func (r *Runtime) ownWorkspace(name string) (folder string, err error) {
	folder = filepath.Join(r.stateDir, "workspaces", name)
	if err := os.MkdirAll(folder, 0o755); err != nil || !r.apart() {
		return folder, err
	}
	return folder, r.emptiedIn(filepath.Join("workspaces", name))
}

// emptiedIn empties a folder of the state folder.
func (r *Runtime) emptiedIn(in string) error {
	root, err := r.oursIn(in)
	if err != nil {
		return err
	}
	defer root.Close()
	return emptied(root, ".", staying{})
}

// ownOnly empties the settings folder that Agenity itself has in its claudeHome but for what it keeps. For anybody else it does nothing.
func (r *Runtime) ownOnly(spec SpawnSpec) error {
	of := signerFor(spec.AgentSlug)
	if !spec.itself || !r.apart() || of == nil {
		return nil
	}
	in, err := filepath.Rel(r.stateDir, spec.claudeHome)
	if err != nil || !filepath.IsLocal(in) || in == "." {
		return errors.New("its settings would be those of the home of this computer, and it needs its own. A newer Claude Code can have them")
	}
	root, err := r.oursIn(in)
	if err != nil {
		return err
	}
	defer root.Close()
	if is, err := root.Lstat(of.folder); err == nil && !is.IsDir() {
		if err := root.Remove(of.folder); err != nil {
			return err
		}
	}
	if err := root.MkdirAll(of.folder, 0o700); err != nil {
		return err
	}
	return emptied(root, of.folder, keptOf[of])
}

// oursIn opens a folder of the state folder, and makes it where it is not there. One that a link stands for is not it.
func (r *Runtime) oursIn(in string) (*os.Root, error) {
	state, err := r.stateFolder()
	if err != nil {
		return nil, err
	}
	at := filepath.Join(state, in)
	if real, err := leadsTo(at); err != nil {
		return nil, withoutPath(err)
	} else if real != at {
		return nil, fmt.Errorf("%s is no folder of its own any more, a link stands there", in)
	}
	if err := os.MkdirAll(at, 0o700); err != nil {
		return nil, err
	}
	return os.OpenRoot(at)
}

// emptied removes what is in a folder but for what stays. Only a regular file is a sign-in or a conversation, and never a link.
func emptied(root *os.Root, folder string, stays staying) error {
	all, err := fs.ReadDir(root.FS(), folder)
	if err != nil {
		return err
	}
	var gone []string
	for _, e := range all {
		name := path.Join(folder, e.Name())
		switch {
		case e.Name() == stays.signIn && e.Type().IsRegular():
		case e.Name() == stays.talks && e.IsDir():
			err := fs.WalkDir(root.FS(), name, func(at string, e fs.DirEntry, err error) error {
				if err == nil && !e.IsDir() && (!e.Type().IsRegular() || path.Ext(at) != ".jsonl") {
					gone = append(gone, at)
				}
				return err
			})
			if err != nil {
				return err
			}
		default:
			gone = append(gone, name)
		}
	}
	for _, name := range gone {
		if err := root.RemoveAll(name); err != nil {
			return fmt.Errorf("%s stays in its folder: %w", path.Base(name), err)
		}
	}
	return nil
}

// openCodeAlone are the variables with which OpenCode finds nothing of the home when it is Agenity itself: no settings, no plugin, no program
// that it has fetched and no sign-in, which can bring settings too. The key of its plan is in its environment.
func (r *Runtime) openCodeAlone(spec SpawnSpec) (env []string) {
	if !spec.itself || !r.apart() || register.Adapter(spec.AgentSlug) != openCode {
		return nil
	}
	own := filepath.Join(r.stateDir, "sessions", spec.place, "home") // itselfAlone has emptied what it lies in
	for name, in := range map[string]string{"HOME": "", "XDG_DATA_HOME": "data", "XDG_CACHE_HOME": "cache", "XDG_STATE_HOME": "state"} {
		env = append(env, name+"="+filepath.Join(own, in))
	}
	return env
}
