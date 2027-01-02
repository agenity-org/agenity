package codemap

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"time"
)

// Folder is what a map is made of: the folder that an agent works in.
type Folder struct {
	Path  string   // without any link; the map is kept under it
	Files *os.Root // the same, opened, so that no link leads out of it

	// Top is the folder of the repository that Path lies in, "" when that is Path. What git leaves
	// out counts from there.
	Top string
	// Exclude is what that repository leaves out beside its .gitignore (info/exclude), and Modules
	// is its .gitmodules.
	Exclude, Modules string
	// Leaves are names of folders that a tool for maps leaves in a repository.
	Leaves []string
}

// Which files are the code of a project (docs/adr/0051). git says what it ignores and what is
// marked as copied or generated; the rest are names and first lines.

// noCode are texts, data and pictures that have letters in them. A tool may read some of these, and
// they cost more than all code: it looks for each name in each document in the names of all files.
var noCode = []string{
	".md", ".mdx", ".qmd", ".markdown", ".txt", ".rst", ".adoc", ".org", ".tex", ".html", ".htm",
	".yaml", ".yml", ".csv", ".tsv", ".xml", ".svg", ".log", ".lock", ".po", ".pot", ".ipynb",
}

var (
	// copied are folders in which programs put the packages of others, and people too.
	copied = regexp.MustCompile(`(^|/)(node_modules|bower_components|vendor|third_party|third-party|Pods|Carthage|site-packages|\.venv|venv)/|\.min\.(js|css)$`)
	// generated is how a program says that it wrote the file: a comment that begins with it. The
	// words of Go (go.dev/s/generatedcode) are the example of most others. Whoever writes a program
	// that makes such files has the same words in it, but not so.
	generated = regexp.MustCompile(`(?im)^\s*(//|#|--|/?\*|<!--|;|%|"""|''')\W*(@generated\b|(code |file |this (file|code) (is |was |has been )?)?(auto(matically)?[ -]?)?generated\b(?s:.{0,200}?)\bdo not (edit|modify)\b)`)
)

// notLookedInto is told to git, so that it does not list the packages of a project that has no
// .gitignore. A project that wants one of them all the same says so in its .gitignore.
const notLookedInto = "node_modules/\nbower_components/\n.venv/\nsite-packages/\n__pycache__/\n.terraform/\n.next/\n.nuxt/\n.svelte-kit/\n.worktrees/\n"

const (
	mostOfAFile = 2 << 20   // a larger one is made by a program
	mostOfAll   = 512 << 20 // of the copy
	mostFiles   = 20_000
	headOfAFile = 8000 // in which git looks for a zero too
)

// errTooMuch says, in words for an agent, that a repo is too large for a map.
type errTooMuch string

func (e errTooMuch) Error() string { return string(e) }

// source is one file that goes into a map.
type source struct {
	name string // from the folder of the map, with slashes
	is   string // its size and its time: whether it changed
	own  bool   // the project says itself that nobody else wrote it
}

func (s *source) stamp(is fs.FileInfo) {
	s.is = fmt.Sprintf("%d %d", is.Size(), is.ModTime().UnixNano())
	if s.own {
		s.is += " own"
	}
}

// unheld opens what is in a folder and does not wait at a pipe that an agent put
// in the place of a file.
type unheld struct{ *os.Root }

func (u unheld) Open(name string) (fs.File, error) {
	return u.OpenFile(name, os.O_RDONLY|syscall.O_NONBLOCK, 0)
}

// open opens a file that goes into a map, and reads how it begins. ok is false for all else: a
// link too, or a file that one leads to would be in the map twice. is is there, all the same, for
// one that stays out because of what is in it.
func (f Folder) open(one source) (from fs.File, head []byte, is fs.FileInfo, ok bool) {
	if is, err := f.Files.Lstat(one.name); err != nil || !is.Mode().IsRegular() {
		return nil, nil, nil, false
	}
	from, err := unheld{f.Files}.Open(one.name)
	if err != nil {
		return nil, nil, nil, false
	}
	if is, err = from.Stat(); err != nil || !is.Mode().IsRegular() || is.Size() > mostOfAFile {
		_ = from.Close()
		return nil, nil, nil, false
	}
	head = make([]byte, headOfAFile)
	n, err := io.ReadFull(from, head)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		_ = from.Close()
		return nil, nil, nil, false // it cannot be read
	}
	if head = head[:n]; bytes.IndexByte(head, 0) >= 0 || !one.own && isGenerated(head) {
		_ = from.Close()
		return nil, nil, is, false
	}
	return from, head, is, true
}

// sources are the files that go into a map, sorted, and those that do not because of what is in
// them. was and wasOut are what it said the last time: of a file that has not changed since it reads
// nothing. The error is errTooMuch when there are too many, or too much is in them.
func (c *Drawn) sources(ctx context.Context, f Folder, was, wasOut map[string]string) (all []source, out map[string]string, err error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute) // an agent can put a pipe in the place of a .gitignore
	defer cancel()
	top := f.Top
	if top == "" {
		top = f.Path
	}
	names, err := c.listed(ctx, f, top, true)
	if err == nil && len(names) == 0 && top != f.Path { // the repository around it ignores this folder
		names, err = c.listed(ctx, f, f.Path, true)
	}
	if err != nil {
		return nil, nil, err
	}
	out = map[string]string{}
	left := int64(mostOfAll)
	for _, one := range names {
		if ctx.Err() != nil {
			return nil, nil, ctx.Err()
		}
		is, err := f.Files.Lstat(one.name)
		if err != nil || !is.Mode().IsRegular() || is.Size() > mostOfAFile {
			continue
		}
		one.stamp(is)
		if was[one.name] != one.is {
			if wasOut[one.name] == one.is {
				out[one.name] = one.is
				continue
			}
			from, _, is, ok := f.open(one)
			if !ok {
				if is != nil {
					out[one.name] = one.is
				}
				continue
			}
			_ = from.Close()
		}
		if left -= is.Size(); left < 0 {
			return nil, out, errTooMuch(fmt.Sprintf("the code in this folder is larger than %d MiB in all", mostOfAll>>20))
		}
		if all = append(all, one); len(all) > mostFiles {
			return nil, out, errTooMuch(fmt.Sprintf("this folder holds more than %d files of code", mostFiles))
		}
	}
	slices.SortFunc(all, func(a, b source) int { return strings.Compare(a.name, b.name) })
	return all, out, nil
}

// listed asks git for the files of the repository at top that lie in the folder. modules is whether
// the repositories that its .gitmodules names belong to it. Any other one in a folder of it is
// somebody else's, or a second copy of the same: another worktree.
//
// An agent writes the settings of its repository, and git starts programs that settings name. So
// git gets a folder of its own here, without settings and without commits, and reads only names
// there, .gitignore and .gitattributes.
func (c *Drawn) listed(ctx context.Context, f Folder, top string, modules bool) ([]source, error) {
	in, err := filepath.Rel(top, f.Path)
	if err != nil {
		return nil, err
	}
	own := filepath.Join(c.folder(f.Path), "git")
	if err := errors.Join(os.MkdirAll(filepath.Join(own, "objects"), 0o700), os.MkdirAll(filepath.Join(own, "refs"), 0o700), os.MkdirAll(filepath.Join(own, "info"), 0o700),
		os.WriteFile(filepath.Join(own, "HEAD"), []byte("ref: refs/heads/main\n"), 0o600),
		os.WriteFile(filepath.Join(own, "info/exclude"), []byte(notLookedInto+f.leaves()+f.Exclude), 0o600)); err != nil {
		return nil, err
	}
	// Seen from top, a folder below Path comes out of Rel as "../sub", and all of it belongs to the map.
	if strings.HasPrefix(in, "..") {
		in = "."
	}
	out, err := gitIn(ctx, own, top, nil, "ls-files", "--others", "--exclude-standard", "-z", "--", in)
	if err != nil {
		return nil, err
	}
	named := func(name string) string { // from the folder of the map, "" when it does not lie there
		rel, err := filepath.Rel(f.Path, filepath.Join(top, name))
		if err != nil || rel == ".." || strings.HasPrefix(rel, "../") {
			return ""
		}
		return rel
	}
	others := map[string]bool{".": false, named("."): false} // the second is that of a module
	var elsewhere func(dir string) bool
	elsewhere = func(dir string) bool {
		is, known := others[dir]
		if !known {
			_, err := f.Files.Lstat(filepath.Join(dir, ".git"))
			is = err == nil || elsewhere(path.Dir(dir))
			others[dir] = is
		}
		return is
	}
	var all []source
	var ask bytes.Buffer
	for _, name := range strings.Split(string(out), "\x00") {
		rel := named(name)
		if name == "" || rel == "" {
			continue
		}
		if strings.HasSuffix(name, "/") {
			if !modules || !isModule(f.Modules, strings.TrimSuffix(name, "/")) || copied.MatchString(rel+"/") || f.isLeft(rel+"/x") {
				continue
			}
			more, err := c.listed(ctx, Folder{Path: f.Path, Files: f.Files, Leaves: f.Leaves}, filepath.Join(top, name), false)
			if err != nil {
				return nil, err
			}
			all = append(all, more...)
			continue
		}
		// Without .gitignore: a tool would go by its rules once more, in a copy that has less.
		if slices.Contains(noCode, strings.ToLower(path.Ext(rel))) || strings.HasPrefix(path.Base(rel), ".git") || elsewhere(path.Dir(rel)) {
			continue
		}
		ask.WriteString(name + "\x00")
	}
	if ask.Len() == 0 {
		return all, nil
	}
	// What the project says in .gitattributes about a file, in the words of linguist, which Git servers read there.
	out, err = gitIn(ctx, own, top, &ask, "check-attr", "--stdin", "-z", "linguist-generated", "linguist-vendored")
	if err != nil {
		return nil, err
	}
	says := strings.Split(string(out), "\x00") // name, attribute, value, and again
	for i := 0; i+5 < len(says); i += 6 {
		yes, no := 0, 0
		for _, value := range []string{says[i+2], says[i+5]} {
			switch value {
			case "set", "true":
				yes++
			case "unset", "false":
				no++
			}
		}
		rel := named(says[i])
		if yes > 0 || no == 0 && (copied.MatchString(rel) || f.isLeft(rel)) {
			continue
		}
		all = append(all, source{name: rel, own: no > 0})
	}
	return all, nil
}

// leaves are the lines of Leaves for git.
func (f Folder) leaves() string {
	all := ""
	for _, one := range f.Leaves {
		all += one + "/\n"
	}
	return all
}

// isLeft says whether a file lies in one of Leaves.
func (f Folder) isLeft(name string) bool {
	in := strings.Split(path.Dir(name), "/")
	return slices.ContainsFunc(f.Leaves, func(one string) bool { return slices.Contains(in, one) })
}

// isModule says whether a .gitmodules names this folder.
func isModule(modules, dir string) bool {
	for line := range strings.Lines(modules) {
		if key, value, _ := strings.Cut(line, "="); strings.TrimSpace(key) == "path" && strings.Trim(strings.TrimSpace(value), `"`) == dir {
			return true
		}
	}
	return false
}

func gitIn(ctx context.Context, own, top string, in io.Reader, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "git", append([]string{"--git-dir=" + own, "--work-tree=" + top, "-c", "core.quotePath=false"}, args...)...)
	cmd.Dir, cmd.Stdin = top, in
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + own, "GIT_CONFIG_GLOBAL=" + os.DevNull, "GIT_CONFIG_NOSYSTEM=1", "GIT_OPTIONAL_LOCKS=0",
		"GIT_LITERAL_PATHSPECS=1", "GIT_TERMINAL_PROMPT=0", "LC_ALL=C"}
	var said bytes.Buffer
	cmd.Stderr = &said
	out, err := cmd.Output()
	if ctx.Err() != nil {
		err = ctx.Err()
	}
	if err != nil {
		return nil, fmt.Errorf("git %s: %w: %s", args[0], err, truncate(said.Bytes(), 300))
	}
	return out, nil
}

// copyTo copies the files for the tool and says how many went along. Their times go along too, or
// it would have to read all of them to know what changed.
func (f Folder) copyTo(ctx context.Context, all []source, to string) (n int, err error) {
	for _, one := range all {
		if ctx.Err() != nil {
			return n, ctx.Err()
		}
		went, err := f.copyOne(one, filepath.Join(to, one.name))
		if err != nil {
			return n, err
		}
		if went {
			n++
		}
	}
	return n, nil
}

func (f Folder) copyOne(one source, to string) (went bool, err error) {
	from, head, is, ok := f.open(one)
	if !ok {
		return false, nil // it has changed since it was listed
	}
	defer from.Close()
	if err := os.MkdirAll(filepath.Dir(to), 0o700); err != nil {
		return false, err
	}
	w, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return false, err
	}
	_, err = io.Copy(w, io.MultiReader(bytes.NewReader(head), io.LimitReader(from, max(is.Size()-int64(len(head)), 0)))) // it may grow meanwhile
	return true, errors.Join(err, w.Close(), os.Chtimes(to, time.Time{}, is.ModTime()))
}

// isGenerated looks for the one word first: that is a hundred times faster, and most files have none.
func isGenerated(head []byte) bool {
	return (bytes.Contains(head, []byte("enerated")) || bytes.Contains(head, []byte("ENERATED"))) && generated.Match(head)
}

func truncate(b []byte, n int) string {
	if len(b) <= n {
		return string(b)
	}
	return string(b[:n]) + "…"
}
