package runtime

import (
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
)

// An agent writes in its home and in the folder it works in, and the daemon
// reads and writes files there. A link in such a folder may lead to any file of
// the person who runs the daemon. So it counts only while it stays in the folder
// it lies in; the person's own links, elsewhere, count as always.
//
// Whatever lies below such a folder is opened with the functions of this file,
// never by its path: between a look at a path and its use the agent may change
// it. follow finds out where a path leads, and os.Root holds it to that folder.
//
// Without containers all agents are the person, and every link counts.

var errLeadsOut = errors.New("a link leads out of the folder of the agent")

// tree is a folder of an agent, or the whole machine where no agent writes.
type tree interface {
	OpenFile(name string, flag int, perm os.FileMode) (*os.File, error)
	Lstat(name string) (os.FileInfo, error)
	MkdirAll(name string, perm os.FileMode) error
	Symlink(to, name string) error
	Rename(from, to string) error
	Remove(name string) error
	Close() error
}

type machine struct{}

func (machine) OpenFile(name string, flag int, perm os.FileMode) (*os.File, error) {
	return os.OpenFile(name, flag, perm)
}
func (machine) Lstat(name string) (os.FileInfo, error)       { return os.Lstat(name) }
func (machine) MkdirAll(name string, perm os.FileMode) error { return os.MkdirAll(name, perm) }
func (machine) Symlink(to, name string) error                { return os.Symlink(to, name) }
func (machine) Rename(from, to string) error                 { return os.Rename(from, to) }
func (machine) Remove(name string) error                     { return os.Remove(name) }
func (machine) Close() error                                 { return nil }

// workFolders are the folders in which agents work or have worked.
func (r *Runtime) workFolders() []string {
	r.foldersMu.Lock()
	defer r.foldersMu.Unlock()
	return slices.Clone(r.readWorkFolders())
}

func (r *Runtime) readWorkFolders() []string {
	if r.worked == nil {
		r.worked = append(r.readFolders(personsFolders), r.readFolders(agentsFolders)...)
	}
	return r.worked
}

// worksIn remembers a folder in which an agent is about to start, also for the
// next daemon. It allows nothing: it says where links do not count.
func (r *Runtime) worksIn(real string) error {
	r.foldersMu.Lock()
	defer r.foldersMu.Unlock()
	if slices.Contains(r.readWorkFolders(), real) {
		return nil
	}
	if err := r.writeFolders(agentsFolders, append(r.worked, real)); err != nil {
		return err
	}
	r.worked = append(r.worked, real)
	return nil
}

// agentFolders are the folders of agents that hold path, the widest first. The
// path has no link in it. Agents that run as processes beside Agenity read what Agenity reads, so there none counts. Where
// none runs beside it any more, what they left there is read as theirs, also their talks and notes in the home that they shared.
func (r *Runtime) agentFolders(path string) []folder {
	if r.sharedHome() && !r.apart() {
		return nil
	}
	state, err := r.stateFolder()
	if err != nil {
		state = r.stateDir
	}
	widest := folder{real: string(filepath.Separator)}
	var all []folder
	if inside(path, state) {
		// An agent whose folder holds the state folder sees only the clones in it.
		rel, _ := filepath.Rel(state, path)
		parts := strings.Split(rel, string(filepath.Separator))
		switch {
		case len(parts) > 2 && parts[0] == "agents" && parts[2] == "home":
			widest = folder{at: "/home/agent", real: filepath.Join(state, "agents", parts[1], "home")}
		case len(parts) > 1 && parts[0] == "workspaces":
			widest = folder{real: filepath.Join(state, "workspaces", parts[1])}
		case len(parts) > 2 && parts[0] == accountsFolder && parts[2] == signerOf(parts[1]).folder:
			widest = folder{at: signInAt, real: filepath.Join(state, accountsFolder, parts[1], parts[2])}
		default:
			return nil
		}
		all = append(all, widest)
	}
	worked := r.workFolders()
	if r.apart() {
		home, _ := os.UserHomeDir()
		if talks, err := filepath.EvalSymlinks(filepath.Join(home, ".claude", "projects")); home != "" && err == nil {
			worked = append(worked, talks)
		}
	}
	for _, real := range worked {
		if inside(path, real) && inside(real, widest.real) && !slices.ContainsFunc(all, func(f folder) bool { return f.real == real }) {
			all = append(all, folder{real: real})
		}
	}
	slices.SortFunc(all, func(a, b folder) int { return len(a.real) - len(b.real) })
	return all
}

// staysIn says whether path lies in the folder dir of an agent. The state folder
// does not, also where a folder of an agent holds it: the agent does not see it.
func (r *Runtime) staysIn(dir, path string) bool {
	return slices.ContainsFunc(r.agentFolders(path), func(f folder) bool { return f.real == dir })
}

// follow returns where path leads, without any link, also when its end does not
// exist. The error is errLeadsOut when a link in a folder of an agent leads out
// of it.
func (r *Runtime) follow(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	if r.stateName != "" && inside(abs, r.stateName) { // whatever lies there now
		rel, _ := filepath.Rel(r.stateName, abs)
		abs = filepath.Join(r.stateDir, rel)
	}
	var stay []string // folders that the path may not leave any more
	done, err := goAlong(abs, func(at, to string) string {
		if in := r.agentFolders(filepath.Dir(at)); len(in) > 0 {
			its := in[len(in)-1]
			stay = append(stay, its.real)
			if its.at != "" && filepath.IsAbs(to) && inside(to, its.at) { // as the agent sees it
				rel, _ := filepath.Rel(its.at, to)
				return filepath.Join(its.real, rel)
			}
		}
		return to
	})
	if err != nil {
		return "", err
	}
	for _, dir := range stay {
		if !r.staysIn(dir, done) {
			return "", fmt.Errorf("%s: %w", path, errLeadsOut)
		}
	}
	return done, nil
}

// goAlong returns where path leads, without any link, also when its end does not
// exist. link is called for each link on the way, with its place and what it names,
// and returns where to go on.
func goAlong(path string, link func(at, to string) string) (string, error) {
	const sep = string(filepath.Separator)
	done, left := sep, strings.Split(path, sep)
	for links := 0; len(left) > 0; {
		next := left[0]
		left = left[1:]
		if next == "" || next == "." {
			continue
		}
		if next == ".." {
			done = filepath.Dir(done)
			continue
		}
		at := filepath.Join(done, next)
		to, err := os.Readlink(at)
		if err != nil { // it is no link, or there is nothing
			done = at
			continue
		}
		if links++; links > 40 {
			return "", fmt.Errorf("%s: %w", path, syscall.ELOOP)
		}
		if to = link(at, to); filepath.IsAbs(to) {
			done = sep
		}
		left = append(strings.Split(to, sep), left...)
	}
	return done, nil
}

// within opens the folder of an agent that path lies in, or the machine. name is
// the path in it.
func (r *Runtime) within(path string) (in tree, name string, err error) {
	if path, err = r.follow(path); err != nil {
		return nil, "", err
	}
	folders := r.agentFolders(path)
	if len(folders) == 0 {
		return machine{}, path, nil
	}
	// One after the other: an agent with a wide folder can put a link in the place
	// of a folder in it, and gets no further with it than its own folder.
	at := folders[0].real
	root, err := os.OpenRoot(at)
	if err != nil {
		return nil, "", err
	}
	for _, f := range folders[1:] {
		rel, _ := filepath.Rel(at, f.real)
		// With "/." the end is a folder on the way to something else: a link there
		// leads nowhere outside, and nobody waits at a pipe. After a "/" alone
		// os.Root of Go 1.25.0 follows a link out of itself.
		next, err := root.OpenRoot(rel + "/.")
		_ = root.Close()
		if err != nil {
			return nil, "", err
		}
		root, at = next, f.real
	}
	name, _ = filepath.Rel(at, path)
	return root, name, nil
}

// openIn opens a file or a folder in a tree. In a folder of an agent nothing else
// counts: the daemon would wait at a pipe for as long as the agent likes.
func openIn(in tree, name string, flag int, perm os.FileMode) (*os.File, error) {
	if in == (machine{}) {
		return os.OpenFile(name, flag, perm)
	}
	f, err := in.OpenFile(name, flag|syscall.O_NONBLOCK, perm)
	if err != nil {
		return nil, err
	}
	is, err := f.Stat()
	if err == nil && !is.Mode().IsRegular() && !is.IsDir() {
		err = fmt.Errorf("%s is not a file", name)
	}
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	return f, nil
}

// Open opens a file or a folder for reading, wherever it lies.
func (r *Runtime) Open(path string) (*os.File, error) {
	in, name, err := r.within(path)
	if err != nil {
		return nil, err
	}
	defer in.Close()
	return openIn(in, name, os.O_RDONLY, 0)
}

// An agent can make a file of any length, and it takes no space on the disk.
const (
	mostOfAFile = 1 << 20   // of a sign-in, a setting or a text
	mostOfATalk = 512 << 20 // of a conversation, which is copied and not held in memory
)

// ReadFile returns what is in a file, wherever it lies. One above 1 MiB is an
// error.
func (r *Runtime) ReadFile(path string) ([]byte, error) { return r.readUpTo(path, mostOfAFile) }

func (r *Runtime) readUpTo(path string, most int64) ([]byte, error) {
	f, err := r.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return readAll(f, path, most)
}

func readAll(f *os.File, path string, most int64) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(f, most+1))
	if err == nil && int64(len(b)) > most {
		return nil, tooLong(path, most)
	}
	return b, err
}

func tooLong(path string, most int64) error {
	return fmt.Errorf("%s is longer than %d MiB", path, most>>20)
}

// readEnd returns the last part of a file.
func (r *Runtime) readEnd(path string, most int64) ([]byte, error) {
	f, err := r.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if is, err := f.Stat(); err != nil {
		return nil, err
	} else if from := is.Size() - most; from > 0 {
		if _, err := f.Seek(from, io.SeekStart); err != nil {
			return nil, err
		}
	}
	return io.ReadAll(io.LimitReader(f, most))
}

// copyFile puts a copy of a file in the place of to, in one step, and makes the
// folders on the way to it. One that is longer than most is an error.
func (r *Runtime) copyFile(from, to string, most int64, dirPerm, perm os.FileMode) error {
	src, err := r.Open(from)
	if err != nil {
		return err
	}
	defer src.Close()
	if is, err := src.Stat(); err != nil {
		return err
	} else if is.Size() > most {
		return tooLong(from, most)
	}
	in, name, err := r.within(to)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := in.MkdirAll(filepath.Dir(name), dirPerm); err != nil {
		return err
	}
	part := name + ".tmp"
	_ = in.Remove(part) // the agent may have put a link there
	defer in.Remove(part)
	f, err := openIn(in, part, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, perm)
	if err != nil {
		return err
	}
	_ = f.Chmod(perm)                                 // the agent may be another user, whatever the umask is
	n, err := io.Copy(f, io.LimitReader(src, most+1)) // it may grow meanwhile
	if err == nil && n > most {
		err = tooLong(from, most)
	}
	if err := errors.Join(err, f.Close()); err != nil {
		return err
	}
	return in.Rename(part, name)
}

// ReadDir lists a folder, wherever it lies. A link in it is listed as a link.
func (r *Runtime) ReadDir(path string) ([]os.FileInfo, error) {
	in, name, err := r.within(path)
	if err != nil {
		return nil, err
	}
	defer in.Close()
	dir, err := openIn(in, name, os.O_RDONLY, 0)
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	names, err := dir.Readdirnames(-1)
	if err != nil {
		return nil, err
	}
	slices.Sort(names)
	var all []os.FileInfo
	for _, n := range names {
		if is, err := in.Lstat(filepath.Join(name, n)); err == nil {
			all = append(all, is)
		}
	}
	return all, nil
}

// writeFile replaces what is in a file, and makes the folders on the way to it.
func (r *Runtime) writeFile(path string, body []byte, dirPerm, perm os.FileMode) error {
	in, name, err := r.within(path)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := in.MkdirAll(filepath.Dir(name), dirPerm); err != nil {
		return err
	}
	f, err := openIn(in, name, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, perm)
	if err != nil {
		return err
	}
	_ = f.Chmod(perm) // the agent may be another user, whatever the umask is
	_, err = f.Write(body)
	return errors.Join(err, f.Close())
}

// AgentsWrite says whether path lies in a folder that an agent writes in.
func (r *Runtime) AgentsWrite(path string) bool {
	real, err := r.follow(path)
	return err != nil || len(r.agentFolders(real)) > 0
}

// openFolder opens a folder in which every link that leads out of it is an error.
func (r *Runtime) openFolder(path string) (*os.Root, error) {
	in, name, err := r.within(path)
	if err != nil {
		return nil, err
	}
	if root, ok := in.(*os.Root); ok {
		defer root.Close()
		return root.OpenRoot(name + "/.") // see within
	}
	return os.OpenRoot(name)
}

// giveFiles writes files into the home of an agent, each at its place there. The
// agent starts without one that cannot be written.
func (r *Runtime) giveFiles(what, agent, home string, files map[string]string) {
	var out []string
	written := 0
	for _, rel := range slices.Sorted(maps.Keys(files)) {
		err := errLeadsOut
		if filepath.IsLocal(rel) {
			err = r.writeFile(filepath.Join(home, rel), []byte(files[rel]), 0o755, 0o644)
		}
		switch {
		case err == nil:
			written++
		case errors.Is(err, errLeadsOut):
			out = append(out, rel)
		default:
			fmt.Fprintf(os.Stderr, "[%s] %s: %s is not written: %v\n", what, agent, rel, err)
		}
	}
	fmt.Fprintf(os.Stderr, "[%s] %s: wrote %d of %d files\n", what, agent, written, len(files))
	r.leaveOut(agent, out...)
}

// leaveOut tells the person which files an agent does without because of a link.
func (r *Runtime) leaveOut(agent string, files ...string) {
	if len(files) == 0 {
		return
	}
	body := fmt.Sprintf("agent %q goes on without %s: a link there leads out of the folder of an agent, and Agenity does not follow it", agent, strings.Join(files, ", "))
	fmt.Fprintf(os.Stderr, "[chepherd-folders] %s\n", body)
	r.RecordEvent(Event{Kind: "file_left_out", Actor: "runtime", Body: body, Meta: map[string]any{"name": agent, "files": files}})
}

// linkSettings puts the link .mcp.json into the folder that an agent works in,
// in the place of an older one, so that there is a whole one at every moment: another agent
// may start in the same folder. A file that the person wrote stays.
func (r *Runtime) linkSettings(agent, dir, to string) {
	in, name, err := r.within(dir)
	if errors.Is(err, errLeadsOut) {
		r.leaveOut(agent, filepath.Join(dir, ".mcp.json"))
	}
	if err != nil {
		return
	}
	defer in.Close()
	name = filepath.Join(name, ".mcp.json")
	if is, err := in.Lstat(name); err == nil && is.Mode()&os.ModeSymlink == 0 {
		return
	}
	part := name + "." + agent + ".part"
	_ = in.Remove(part)
	if in.Symlink(to, part) != nil || in.Rename(part, name) != nil {
		_ = in.Remove(part)
	}
}
