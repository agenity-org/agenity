package runtime

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/agenity-org/agenity/internal/forge"
)

// An agent without a repository worked in the home until 0.36. In a container that home is new
// with each container, so all that such an agent made was gone after an update. Where that is so,
// the agent moves into a folder that is kept, once, before it comes back. On a person's own
// computer it stays where it is. See docs/adr/0040.

// ofAProject are the entries that begin with a dot and belong to the work in a folder. All others
// in a home are the settings, sign-ins and caches of programs. What a Git service has there it says itself (forge.Facts).
var ofAProject = []string{
	".agenity", ".git", ".gitignore", ".gitattributes", ".gitmodules",
	".env", ".env.*", ".envrc", ".editorconfig", ".dockerignore", ".helmignore", ".nvmrc", ".node-version", ".python-version", ".ruby-version", ".tool-versions",
	".prettierrc*", ".prettierignore", ".eslintrc*", ".eslintignore", ".stylelintrc*", ".babelrc*", ".browserslistrc", ".golangci.y*ml", ".pre-commit-config.yaml",
	".htaccess", ".nojekyll", ".well-known",
}

// isWork says whether an entry of a home, by its name, is something that was made there.
func isWork(name string) bool {
	return !strings.HasPrefix(name, ".") || slices.ContainsFunc(ofAProject, func(like string) bool {
		is, _ := path.Match(like, name)
		return is
	}) || slices.ContainsFunc(forge.All(), func(its forge.Entry) bool { return slices.Contains(its.Files, name) })
}

// mountedAt is a place where this machine shows a file system, and which kind it is.
type mountedAt struct{ at, kind string }

var octal = regexp.MustCompile(`\\[0-3][0-7]{2}`) // \040 is a space there

// readMounts reads /proc/self/mountinfo.
func readMounts(info string) (all []mountedAt) {
	for line := range strings.Lines(info) {
		before, after, ok := strings.Cut(line, " - ")
		place, kind := strings.Fields(before), strings.Fields(after)
		if !ok || len(place) < 5 || len(kind) == 0 {
			continue
		}
		at := octal.ReplaceAllStringFunc(place[4], func(c string) string {
			n, _ := strconv.ParseUint(c[1:], 8, 8)
			return string([]byte{byte(n)})
		})
		all = append(all, mountedAt{at, kind[0]})
	}
	return all
}

// mountOf is the one that path lies in. Of two at one place the last one counts.
func mountOf(all []mountedAt, path string) (in mountedAt) {
	for _, m := range all {
		if inside(path, m.at) && len(m.at) >= len(in.at) {
			in = m
		}
	}
	return in
}

// endsWithContainer says whether what lies in home is gone with this container, while what lies
// in state is kept: home lies in the file system of the container itself, and state does not.
// marked says that a container was recognised in another way.
func endsWithContainer(home, state string, mounts []mountedAt, marked bool) bool {
	root := mountOf(mounts, "/")
	ofContainer := marked || root.kind == "overlay" || root.kind == "fuse.fuse-overlayfs"
	return root.at != "" && ofContainer && mountOf(mounts, home).at == "/" && mountOf(mounts, state).at != "/"
}

// EndsWithContainer says whether a folder, also one that is not there yet, is gone with this container
// while the state is kept.
func EndsWithContainer(folder, state string) bool {
	mounts, inContainer := mountsNow()
	return endsWithContainer(withoutLinks(folder), withoutLinks(state), mounts, inContainer)
}

// withoutLinks is where a path leads, as far as it is there.
func withoutLinks(p string) string {
	for at, rest := filepath.Clean(p), ""; ; at, rest = filepath.Dir(at), filepath.Join(filepath.Base(at), rest) {
		if real, err := filepath.EvalSymlinks(at); err == nil {
			return filepath.Join(real, rest)
		}
		if at == filepath.Dir(at) {
			return p
		}
	}
}

// mountsNow are the ones of this process, none where the system has no such file. Tests change it.
var mountsNow = func() (all []mountedAt, inContainer bool) {
	info, _ := os.ReadFile("/proc/self/mountinfo")
	for _, mark := range []string{"/.dockerenv", "/run/.containerenv"} {
		_, err := os.Lstat(mark)
		inContainer = inContainer || err == nil
	}
	return readMounts(string(info)), inContainer
}

// homeThatEnds is the home, without any link, when agents run in it and it ends with this
// container; else "".
func (r *Runtime) homeThatEnds() string {
	if !r.sharedHome() {
		return ""
	}
	home, err := os.UserHomeDir()
	if err == nil {
		home, err = filepath.EvalSymlinks(home)
	}
	state, err2 := r.stateFolder()
	if err != nil || err2 != nil {
		return ""
	}
	mounts, inContainer := mountsNow()
	if !endsWithContainer(home, state, mounts, inContainer) {
		return ""
	}
	return home
}

// isHomeThatEnds says whether a folder that somebody named is that home itself.
func (r *Runtime) isHomeThatEnds(named string) bool {
	real, err := filepath.EvalSymlinks(named)
	return err == nil && real == r.homeThatEnds()
}

// leaveHomeLocked moves the agents out of a home that ends with the container, and returns them.
func (r *Runtime) leaveHomeLocked() (moved []*desired) {
	home := r.homeThatEnds()
	if home == "" {
		return nil
	}
	var there []*desired
	for _, d := range r.desired {
		if d.spec.itself || d.spec.Where != "" || d.far != nil || d.led != "" {
			continue
		}
		at := cmp.Or(d.spec.folder.real, d.spec.Cwd)
		if at == "" { // it works where the daemon does
			at, _ = os.Getwd()
		}
		if real, err := filepath.EvalSymlinks(at); err == nil {
			at = real
		}
		if at == home {
			there = append(there, d)
		}
	}
	slices.SortFunc(there, func(a, b *desired) int { return cmp.Or(a.created.Compare(b.created), cmp.Compare(a.id, b.id)) })
	for _, group := range inTheirGroups(there) {
		dir, took, err := r.copyOfHome(home, group[0].spec.Name)
		if err != nil {
			fmt.Fprintf(os.Stderr, "[agenity-folders] %s stays in %s, which ends with this container, because it cannot be copied: %v\n", strings.Join(theirNames(group), ", "), home, err)
			continue
		}
		for _, d := range group {
			r.movesLocked(d, home, dir, took)
		}
		moved = append(moved, group...)
	}
	return moved
}

// theirNames are the names of the agents, sorted.
func theirNames(all []*desired) (names []string) {
	for _, d := range all {
		names = append(names, d.spec.Name)
	}
	slices.Sort(names)
	return names
}

// inTheirGroups puts together who worked in one folder on purpose: the agents of a team, and
// those that started one another. All others were there by accident.
func inTheirGroups(all []*desired) (groups [][]*desired) {
	together := func(a, b *desired) bool {
		if a.spec.Team == b.spec.Team && a.spec.Team != "" && a.spec.Team != "default" {
			return true
		}
		of := append(b.above(), b.id)
		return slices.ContainsFunc(append(a.above(), a.id), func(id string) bool { return slices.Contains(of, id) })
	}
	for _, d := range all {
		group := []*desired{d}
		groups = slices.DeleteFunc(groups, func(g []*desired) bool {
			joins := slices.ContainsFunc(g, func(other *desired) bool { return together(d, other) })
			if joins { // the older ones stay in front
				group = append(g, group...)
			}
			return joins
		})
		groups = append(groups, group)
	}
	return groups
}

// movesLocked gives d the folder dir in the place of home.
func (r *Runtime) movesLocked(d *desired, home, dir string, took bool) {
	was, cwd := d.spec.folder, cmp.Or(d.spec.Cwd, home)
	in, err := filepath.Rel(cmp.Or(was.at, home), cwd)
	if err != nil || !filepath.IsLocal(in) {
		in = "."
	}
	d.spec.folder, d.spec.Cwd = folder{at: dir, real: dir}, filepath.Join(dir, in)
	if d.folderChanged(folderNew); took {
		d.folderChanged(folderMoved)
	}
	err = os.MkdirAll(d.spec.Cwd, 0o755)
	if d.conversation != "" {
		err = errors.Join(err, r.talkMoves(r.claudeHome(d, home), d.conversation, cwd, was, d.spec.Cwd))
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "[agenity-folders] %s works in %s now, but not all of its conversation came along: %v\n", d.spec.Name, d.spec.Cwd, err)
	}
	r.RecordEvent(Event{Kind: "folder_moved", Actor: "runtime", Meta: map[string]any{"name": d.spec.Name, "cwd": d.spec.Cwd, "files": took},
		Body: fmt.Sprintf("agent %q worked in the home, which ends with the container of Agenity. It works in %s now, which is kept", d.spec.Name, d.spec.Cwd)})
}

// talkMoves copies a conversation of Claude Code, with what it noted for itself, to where it looks
// for them when it runs in the folder to: they lie under the name of the folder.
func (r *Runtime) talkMoves(home, id, cwd string, f folder, to string) error {
	from, err := r.transcript(home, id, cwd, f)
	if err != nil || from == "" {
		return err
	}
	there := talkDirs(home, to, folder{at: to, real: to})[0]
	if err := r.copyTalk(from, filepath.Join(there, filepath.Base(from))); err != nil {
		return err
	}
	for _, beside := range []string{"memory", id} { // its notes, and what its helpers said
		at := filepath.Join(there, beside)
		if _, err := os.Lstat(at); err == nil {
			continue
		}
		if err := (&copying{}).tree(filepath.Join(filepath.Dir(from), beside), at); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}

// copyOfHome makes a folder that is kept, with what was made in the home, and says whether there
// was anything. The home stays as it is.
func (r *Runtime) copyOfHome(home, name string) (dir string, took bool, err error) {
	entries, err := os.ReadDir(home)
	if err != nil {
		return "", false, err
	}
	state, err := r.stateFolder()
	if err != nil {
		return "", false, err
	}
	if dir, err = r.makeOwnFolder(name); err != nil {
		return "", false, err
	}
	mounts, _ := mountsNow()
	c := &copying{from: home, to: dir, stays: func(at string) bool {
		return at == state || slices.ContainsFunc(mounts, func(m mountedAt) bool { return m.at == at }) // that is kept already
	}}
	var stayed []string
	for _, e := range entries {
		at := filepath.Join(home, e.Name())
		if !isWork(e.Name()) || c.stays(at) {
			stayed = append(stayed, e.Name())
			continue
		}
		if err := c.tree(at, filepath.Join(dir, e.Name())); err != nil {
			_ = os.RemoveAll(dir) // only copies were in it
			return "", false, err
		}
		took = true
	}
	if len(stayed) > 0 {
		fmt.Fprintf(os.Stderr, "[agenity-folders] what was made in %s was copied to %s. This stayed, as settings of programs or because it is kept already: %s\n", home, dir, strings.Join(stayed, ", "))
	}
	return dir, took, nil
}

// copying copies files as they are, with their rights and times. Nobody works in them meanwhile.
type copying struct {
	from, to string            // a link that leads to something in from leads to the same in to
	stays    func(string) bool // is not copied
}

func (c *copying) tree(from, to string) error {
	is, err := os.Lstat(from)
	if err != nil {
		return err
	}
	switch mode := is.Mode(); {
	case c.stays != nil && c.stays(from):
		return nil
	case mode&fs.ModeSymlink != 0:
		goal, err := os.Readlink(from)
		if err != nil {
			return err
		}
		if in, err := filepath.Rel(c.from, goal); c.from != "" && filepath.IsAbs(goal) && err == nil && filepath.IsLocal(in) {
			if first, _, _ := strings.Cut(in, string(filepath.Separator)); in != "." && isWork(first) {
				goal = filepath.Join(c.to, in)
			}
		}
		return os.Symlink(goal, to)
	case mode.IsDir():
		if err := os.MkdirAll(to, 0o700); err != nil {
			return err
		}
		entries, err := os.ReadDir(from)
		if err != nil {
			return err
		}
		for _, e := range entries {
			if err := c.tree(filepath.Join(from, e.Name()), filepath.Join(to, e.Name())); err != nil {
				return err
			}
		}
		return errors.Join(os.Chmod(to, mode.Perm()), os.Chtimes(to, is.ModTime(), is.ModTime()))
	case mode.IsRegular():
		return copyAsItIs(from, to, is)
	}
	return nil // a socket or a pipe is of a program that is over
}

func copyAsItIs(from, to string, is fs.FileInfo) error {
	src, err := os.Open(from)
	if err != nil {
		return err
	}
	defer src.Close()
	dst, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(dst, src)
	return errors.Join(err, dst.Chmod(is.Mode().Perm()), dst.Close(), os.Chtimes(to, is.ModTime(), is.ModTime()))
}
