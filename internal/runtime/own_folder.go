package runtime

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// The folder of an agent that nobody gave a repository or a folder: workspaces/<name>.files in
// the state folder. It lies beside the clones, so it is kept as long as they are, and the row
// of the agent names it. See docs/adr/0040.

// ownFiles is the end of its name. No clone has a dot in its name (SanitizeID).
const ownFiles = ".files"

// isOwnName says whether what lies under this name in workspaces is such a folder, and no clone.
func isOwnName(name string) bool {
	return strings.HasSuffix(name, ownFiles) && !strings.HasPrefix(name, ".")
}

// ownFolder is the folder of that kind that path is or lies in.
func (r *Runtime) ownFolder(path string) (dir string, ok bool) {
	dir, ok = r.cloneOf(path)
	return dir, ok && isOwnName(filepath.Base(dir))
}

// makeOwnFolder makes one for the agent, or the team, called name. One that is there belongs to
// somebody, also when that agent is gone: then the new one gets a number.
func (r *Runtime) makeOwnFolder(name string) (string, error) {
	state, err := r.stateFolder()
	if err != nil {
		return "", err
	}
	in := filepath.Join(state, "workspaces")
	if err := os.MkdirAll(in, 0o700); err != nil { // closed, see CleanState
		return "", err
	}
	name = SanitizeID(name)
	dir := filepath.Join(in, name+ownFiles)
	for n := 2; ; n++ {
		if err := os.Mkdir(dir, 0o755); err == nil {
			r.isMade(cloneKey(dir))
			return dir, os.Chmod(dir, 0o755) // the agent may be another user, whatever the umask is
		} else if !errors.Is(err, fs.ErrExist) {
			return "", err
		}
		dir = filepath.Join(in, fmt.Sprintf("%s-%d%s", name, n, ownFiles))
	}
}

// ownFolderAgain makes the folder of f once more when it is one of that kind and is gone, with
// the way to cwd in it, and says whether it did. A clone that is gone nobody can make again.
func (r *Runtime) ownFolderAgain(f folder, cwd string) (bool, error) {
	dir, own := r.ownFolder(f.real)
	if !own {
		return false, nil
	}
	if _, err := os.Lstat(dir); !errors.Is(err, fs.ErrNotExist) {
		return false, err
	}
	if err := os.Mkdir(dir, 0o755); err != nil {
		return false, err
	}
	return true, errors.Join(os.Chmod(dir, 0o755), os.MkdirAll(begins(f, cwd), 0o755))
}

// dropUnused takes a folder of that kind away again when nothing was made in it. Agenity's own
// link for the tools is nothing.
func (r *Runtime) dropUnused(dir string) {
	if at, own := r.ownFolder(dir); !own || at != dir {
		return
	}
	tools := filepath.Join(dir, ".mcp.json")
	if is, err := os.Lstat(tools); err == nil && is.Mode()&fs.ModeSymlink != 0 {
		if in, err := os.ReadDir(dir); err == nil && len(in) == 1 {
			_ = os.Remove(tools)
		}
	}
	_ = os.Remove(dir) // only an empty one goes
}

// FolderForTeam is the folder of a team whose agents all work in one: the one that a person named,
// else one that Agenity makes and keeps. unused takes it away again when nobody began there.
func (r *Runtime) FolderForTeam(named, team string) (dir string, unused func(), err error) {
	if named != "" && !r.isHomeThatEnds(named) {
		return named, func() {}, nil
	}
	dir, err = r.makeOwnFolder(team)
	return dir, func() { r.dropUnused(dir) }, err
}

// What became of the folder of an agent.
const (
	folderNew   = "new"   // it is another one, and nothing of what was in the one before lies in it
	folderMoved = "moved" // it is another one, and all of it came along
)

// folderChange is the last time that this happened. Its briefing says it from then on, because the
// agent remembers files, or reads of them in an order. The person reads it once.
type folderChange struct {
	Is   string    `json:"is"`
	At   time.Time `json:"at"`
	Told bool      `json:"told,omitempty"` // to the person
}

func (d *desired) folderChanged(is string) { d.folderChange = &folderChange{Is: is, At: time.Now()} }

// folderIs is folderNew or folderMoved until that is told, else "".
func (d *desired) folderIs() string {
	if c := d.folderChange; c != nil && !c.Told {
		return c.Is
	}
	return ""
}

func (d *desired) folderIsTold() {
	if d.folderChange != nil {
		told := *d.folderChange
		told.Told = true
		d.folderChange = &told
	}
}

// forAgent is what the briefing of an agent in cwd says about it.
func (c *folderChange) forAgent(cwd string) string {
	if c == nil {
		return ""
	}
	at := c.At.UTC().Format("2 January 2006, 15:04 UTC")
	if c.Is == folderMoved {
		return fmt.Sprintf("Until %s you worked in another folder. What you had made there lies in `%s` now, and paths into the old one do not count any more.", at, cwd)
	}
	return fmt.Sprintf("What you made before %s is not there any more, because the folder it was in is gone: do not search for it, make again what your order still needs, or ask whoever gave you the order for it. What you make in `%s` is kept.", at, cwd)
}

// aboutFolder says that to the person, beside the agent.
func aboutFolder(is, cwd string) string {
	switch is {
	case folderNew:
		return "Its folder is a new one, and nothing lies in it: what was in the old one is gone."
	case folderMoved:
		return "Its folder is " + cwd + " now, and what it had made came along."
	}
	return ""
}

// keepFoldersLocked sees to it, before any agent comes back, that each has a folder that is kept,
// and returns those of whom something changed. The caller holds mu.
func (r *Runtime) keepFoldersLocked() (all []*desired) {
	again := map[string]bool{}
	for _, d := range r.desired {
		dir, own := r.ownFolder(d.spec.folder.real)
		if !own || again[dir] {
			continue
		}
		made, err := r.ownFolderAgain(d.spec.folder, d.spec.Cwd)
		if err != nil {
			fmt.Fprintf(os.Stderr, "[agenity-folders] the folder of %s is gone and cannot be made again: %v\n", d.spec.Name, err)
		}
		again[dir] = made
	}
	for _, d := range r.desired {
		if dir, _ := r.ownFolder(d.spec.folder.real); again[dir] {
			_ = os.MkdirAll(begins(d.spec.folder, d.spec.Cwd), 0o755)
			d.folderChanged(folderNew)
			all = append(all, d)
		}
	}
	return append(all, r.leaveHomeLocked()...)
}
