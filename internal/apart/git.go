package apart

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Where no agent runs beside Agenity, the folders are still there in which one could write when it did, and Agenity runs git in some of
// them. The settings in such a folder can name programs, so none of them counts as it stands: they are written anew from the few that say
// how the repository is kept, where it comes from, and who commits.

// Quiet is what stands in the environment of each git that runs in such a folder. What the home of this computer says about git does not
// count there: whoever ran beside Agenity could write it.
func Quiet() []string {
	return []string{"GIT_CONFIG_GLOBAL=" + os.DevNull, "GIT_ALLOW_PROTOCOL=http:https", "GIT_TERMINAL_PROMPT=0", "GIT_ASKPASS="}
}

var (
	yesOrNo    = regexp.MustCompile(`^(?i:true|false|yes|no|on|off|0|1)?$`)
	plainWord  = regexp.MustCompile(`^[0-9A-Za-z]{1,20}$`)
	gitAddress = regexp.MustCompile(`^(?i:(?:https?|ssh|git)://[^-\s][^\s]*|[A-Za-z0-9_][A-Za-z0-9_.-]*@[A-Za-z0-9][A-Za-z0-9.-]*:[^-\s:][^\s]*)$`)
	gitFetches = regexp.MustCompile(`^[+^]?refs/[^\s:]+(?::refs/[^\s:]+)?$`)
	gitRef     = regexp.MustCompile(`^(?:refs/[^\s:]+|[^-\s:][^\s:]*)$`)
	gitName    = regexp.MustCompile(`^[^\x00-\x1f\x7f]{0,500}$`)
)

// gitKept are the settings of a repository that stay, by section and name, with what may stand there.
var gitKept = map[string]*regexp.Regexp{
	"core.repositoryformatversion": regexp.MustCompile(`^[01]$`),
	"core.filemode":                yesOrNo, "core.bare": yesOrNo, "core.logallrefupdates": regexp.MustCompile(`^(?i:true|false|always)?$`),
	"core.ignorecase": yesOrNo, "core.symlinks": yesOrNo, "core.precomposeunicode": yesOrNo,
	"core.autocrlf": regexp.MustCompile(`^(?i:true|false|input)?$`), "core.eol": regexp.MustCompile(`^(?i:lf|crlf|native)$`),
	"core.sparsecheckout": yesOrNo, "core.sparsecheckoutcone": yesOrNo, "index.sparse": yesOrNo,
	"extensions.objectformat": plainWord, "extensions.refstorage": plainWord,
	"user.name": gitName, "user.email": gitName,
	"remote.*.url": gitAddress, "remote.*.pushurl": gitAddress, "remote.*.fetch": gitFetches,
	"branch.*.remote": gitRef, "branch.*.merge": gitRef, "branch.*.rebase": yesOrNo,
}

const mostGitSettings = 4 << 20

// ErrNoAnswer is for a git that did not come to its end: it was ended, its time was over, or it did not even begin. That says nothing about the
// folder, so whoever asked can ask again.
var ErrNoAnswer = errors.New("git was ended before it answered")

// asks runs a git that only answers, in an environment without what this one says about git. no is that git itself has come to its end and
// answers with no.
func asks(dir string, in io.Reader, env []string, args ...string) (said string, no bool, err error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir, cmd.Stdin = dir, in
	cmd.Env = append(slices.DeleteFunc(os.Environ(), func(kv string) bool { return strings.HasPrefix(kv, "GIT_") }), env...)
	out, err := cmd.Output()
	if exit := (*exec.ExitError)(nil); errors.As(err, &exit) && exit.Exited() && ctx.Err() == nil {
		return "", true, nil
	} else if err != nil {
		return "", false, fmt.Errorf("%w: %w", ErrNoAnswer, err)
	}
	return string(out), false, nil
}

// settingsAnew is the text of the settings that stay, of what stands in a file of git's.
func settingsAnew(was []byte, hooks bool) ([]byte, error) {
	// git reads the text that it is given, follows no include in it and looks for no repository around it.
	out, no, err := asks(string(filepath.Separator), bytes.NewReader(was), []string{"GIT_DIR=" + os.DevNull, "GIT_CONFIG_GLOBAL=" + os.DevNull, "GIT_CONFIG_NOSYSTEM=1", "LC_ALL=C"},
		"config", "--no-includes", "--file", "-", "--list", "-z")
	if err != nil {
		return nil, fmt.Errorf("its settings cannot be read: %w", err)
	} else if no {
		return nil, notPlain("its settings cannot be read")
	}
	var all bytes.Buffer
	all.WriteString("# Written by Agenity: only what says how this repository is kept, where it comes from and who commits.\n" +
		"# What stood here before is in config.before, and git does not read it. A file in this folder that git neither makes nor reads has \".before\" at the end of its name too.\n")
	for entry := range strings.SplitSeq(out, "\x00") {
		key, value, has := strings.Cut(entry, "\n")
		first, last := strings.Index(key, "."), strings.LastIndex(key, ".")
		if first < 1 || !has {
			continue // a name without a value says "yes", and no setting of these needs that
		}
		quoted := strings.NewReplacer(`\`, `\\`, `"`, `\"`)
		section, name := key[:first], key[last+1:]
		head, known := "["+section+"]", section+"."+name
		if first != last {
			sub := key[first+1 : last]
			if !gitName.MatchString(sub) {
				continue
			}
			head, known = "["+section+` "`+quoted.Replace(sub)+`"]`, section+".*."+name
		}
		if may := gitKept[known]; may == nil || !may.MatchString(value) {
			continue
		}
		fmt.Fprintf(&all, "%s\n\t%s = \"%s\"\n", head, name, quoted.Replace(value))
	}
	all.WriteString("[core]\n\tfsmonitor = false\n")
	if !hooks {
		all.WriteString("\thooksPath = " + os.DevNull + "\n")
	}
	return all.Bytes(), nil
}

// What a folder of git's may hold is a list of what git makes there, and of nothing else: names that lead git to other settings cannot all
// be known. Measured with git 2.43 in each state that a repository can be in (TestGitMakesNothingThatIsNotOnTheList), and with the built-in Git server in the version that we ship.

// kind is what a folder of git's is there for.
type kind int

const (
	bareOne  kind = iota // a copy, or a repository of the built-in Git server
	cloneOne             // the folder .git of somebody's work, or the one of a module in it
	treeOne              // the one of a further work tree, in the folder worktrees of a clone
)

const (
	gitHash  = `(?:[0-9a-f]{40}|[0-9a-f]{64})`
	gitWord  = `[A-Za-z0-9_][A-Za-z0-9_.-]*`
	refWord  = `[^./\x00-\x1f\x7f][^/\x00-\x1f\x7f]*` // a part of the name of a branch never begins with a dot
	gitTable = `0x[0-9a-f]+-0x[0-9a-f]+-[0-9a-f]+\.(?:ref|log)`

	gitEach      = `(?:HEAD|ORIG_HEAD|FETCH_HEAD|gc\.log|gc\.pid)(?:\.lock)?|info/(?:sparse-checkout|attributes|exclude)(?:\.lock)?|(?:refs|logs/refs)(?:/` + refWord + `)+|logs/[A-Z][A-Z_]*(?:\.lock)?`
	gitEachIn    = `info|logs|(?:refs|logs/refs)(?:/` + refWord + `)*`
	gitWhole     = `(?:config|description|packed-refs|shallow)(?:\.lock)?|packed-refs\.new|shallow_\w+|config\.before|config\.agenity|hooks/` + gitWord + `|info/(?:grafts|refs|refs_\w+)`
	gitWholeIn   = `hooks|branches`
	gitObjects   = `(?:objects/(?:tmp_objdir-)?(?:incoming|bulk-fsync)-\w+/|objects/)(?:[0-9a-f]{2}/(?:[0-9a-f]{38}|[0-9a-f]{62}|tmp_obj_\w+)|pack/(?:(?:pack|loose)-` + gitHash + `\.(?:pack|idx|rev|bitmap|mtimes|keep|promisor)|multi-pack-index(?:-` + gitHash + `\.(?:bitmap|rev))?(?:\.lock)?|multi-pack-index\.d/(?:multi-pack-index-chain(?:\.lock)?|multi-pack-index-` + gitHash + `\.(?:midx|bitmap|rev)|tmp_midx_\w+)|\.?tmp[-_]` + gitWord + `))|objects/(?:tmp_obj_\w+|maintenance\.lock|info/(?:packs(?:_\w+)?|alternates(?:\.lock|\.agenity)?|commit-graph(?:\.lock)?|tmp_graph_\w+|commit-graphs/(?:commit-graph-chain(?:\.lock)?|graph-` + gitHash + `\.graph|tmp_graph_\w+)))`
	gitObjectsIn = `objects|(?:objects/(?:tmp_objdir-)?(?:incoming|bulk-fsync)-\w+)(?:/(?:pack|[0-9a-f]{2}))?|objects/(?:pack|pack/multi-pack-index\.d|info|info/commit-graphs|[0-9a-f]{2})`
	gitWork      = `(?:index|config\.worktree)(?:\.lock)?|next-index-\d+\.lock|index\.stash\.\d+(?:\.lock)?|sharedindex(?:\.` + gitHash + `|_\w+)|AUTO_MERGE(?:\.lock)?|(?:MERGE|CHERRY_PICK|REVERT|REBASE)_HEAD(?:\.lock)?|MERGE_(?:MODE|MSG|RR|AUTOSTASH)(?:\.lock)?|SQUASH_MSG|` +
		`(?:COMMIT|TAG|NOTES)_EDITMSG|EDIT_DESCRIPTION|ADD_EDIT\.patch|addp-hunk-edit\.diff|NOTES_MERGE_(?:REF|PARTIAL)(?:\.lock)?|NOTES_MERGE_WORKTREE/` + gitHash + `|BISECT_(?:ANCESTORS_OK|EXPECTED_REV|FIRST_PARENT|HEAD|LOG|NAMES|RUN|START|TERMS)(?:\.lock)?|` +
		`(?:rebase-merge|rebase-apply|sequencer)/` + gitWord + `|rr-cache/` + gitHash + `/(?:preimage|postimage|thisimage)(?:\.\d+)?|lost-found/(?:commit|other)/` + gitHash +
		// The branches in the newer way, in tables. Tools keep more than hooks beside them and in hooks/_, and none runs in a git of Agenity.
		// The names with "before" are from movesAside.
		`|reftable/(?:tables\.list(?:\.lock)?|` + gitTable + `(?:\.(?:lock|temp\.\w+))?)|hooks/(?:_/)?[^/\x00-\x1f\x7f]+|[^/\x00-\x1f\x7f]+\.before(?:\.\d+)?` +
		// Git LFS keeps what it loads there, OpenCode which project this is, and Agenity who commits.
		`|lfs/(?:objects/[0-9a-f]{2}/[0-9a-f]{2}/[0-9a-f]{64}|lockcache\.db|(?:tmp|incomplete|cache|logs)(?:/` + gitWord + `)+)|opencode|agenity-identity(?:\.lock)?`
	gitWorkIn = `reftable|hooks/_|NOTES_MERGE_WORKTREE|rebase-merge|rebase-apply|sequencer|rr-cache(?:/` + gitHash + `)?|lost-found(?:/(?:commit|other))?|lfs(?:/objects(?:/[0-9a-f]{2}(?:/[0-9a-f]{2})?)?|(?:/(?:tmp|incomplete|cache|logs)(?:/` + gitWord + `)*))?`
)

// gitMakes are the names in each kind: of the files, and of the folders. modules and worktrees hold folders of git's again, see gitFolders.
var gitMakes = map[kind][2]*regexp.Regexp{
	bareOne:  {onlyThese(gitEach, gitWhole, gitObjects, `git-daemon-export-ok`), onlyThese(gitEachIn, gitWholeIn, gitObjectsIn)},
	cloneOne: {onlyThese(gitEach, gitWhole, gitObjects, gitWork), onlyThese(gitEachIn, gitWholeIn, gitObjectsIn, gitWorkIn)},
	treeOne:  {onlyThese(gitEach, gitWork, `commondir`, `gitdir`, `locked`), onlyThese(gitEachIn, gitWorkIn)},
}

// gitReads are the names at the top of such a folder for which git looks by itself, those on the list and the others, and the words with which it
// names a state, for a newer git can have one more. They count also when only large and small letters differ: not each disk tells them apart.
var gitReads = regexp.MustCompile("(?i)" + onlyThese(gitEach, gitEachIn, gitWhole, gitWholeIn, gitObjectsIn, gitWork, gitWorkIn, `\.git|git-daemon-export-ok|commondir|gitdir|locked|remotes|worktrees|modules`,
	`.*_HEAD(?:\.lock)?|(?:AUTO|BISECT|MERGE|NOTES|REBASE)_.*`).String())

// plainName is the name of a file as people and programs write one, with nothing in it that one does not see.
var plainName = regexp.MustCompile(`^[A-Za-z0-9_.,+~#@-](?:[A-Za-z0-9 _.,+~#@()=-]*[A-Za-z0-9_+~#@)-])?$`)

func onlyThese(names ...string) *regexp.Regexp {
	return regexp.MustCompile(`^(?:` + strings.Join(names, "|") + `)$`)
}

// gitBegins is what stands at the beginning of a file that git writes below refs, which is all of it, and below logs. A branch can have any name
// there, so the names alone would leave room for a whole folder of git's. An empty one, or one of zeros, is what a
// computer leaves that went off while git wrote. A list of tables names files beside it and no others.
var gitBegins = []struct{ in, with *regexp.Regexp }{
	{onlyThese(`refs/.*`), regexp.MustCompile(`^(?:` + gitHash + `\s*|ref: refs/[^\x00-\x1f\x7f]+\s*|this repository uses the reftable format\n|\x00*)$`)},
	{onlyThese(`reftable/tables\.list`), regexp.MustCompile(`^(?:` + gitTable + `\n)*$`)},
	{onlyThese(`logs/.*`), regexp.MustCompile(`^(?:` + gitHash + ` ` + gitHash + ` |\x00|$)`)},
}

// begins says whether this file holds what git writes under such a name.
func begins(path, name string) (bool, error) {
	for _, of := range gitBegins {
		if !of.in.MatchString(name) {
			continue
		}
		f, err := os.Open(path)
		if err != nil {
			return false, err
		}
		defer f.Close()
		first, err := io.ReadAll(io.LimitReader(f, 64<<10))
		return of.with.Match(first), err
	}
	return true, nil
}

// NotPlain is why a folder of git's is none in which Agenity runs git: something in it is not what git itself makes there, or cannot be read.
type NotPlain struct{ why string }

func (e NotPlain) Error() string { return e.why }

func notPlain(format string, with ...any) error { return NotPlain{fmt.Sprintf(format, with...)} }

// unread makes an error of reading, or of a folder that is closed to us, one that says so. All others can go away by themselves.
func unread(name string, err error) error {
	if errors.Is(err, fs.ErrPermission) || errors.Is(err, fs.ErrNotExist) {
		return notPlain("%q in its git folder cannot be read", name)
	}
	return noPath(err)
}

// Folder is a folder of git's that is plain and has its settings from Agenity. Common is the one that has the settings for it: itself, but
// for the one of a further work tree.
type Folder struct {
	At, Common string
	of         kind
	aside      []string // the names of the plain files at its top that git neither makes nor reads
}

// gitFolders says whether a folder of git's is a plain one. It is asked here alone, for the work of an agent, for a copy and for a repository
// of the built-in Git server, and before anything in it is read or written. It gives back dir and those that lie in it, for its modules and
// its further work trees.
func gitFolders(dir string, of kind) ([]Folder, error) {
	common := dir
	if of == treeOne {
		common = filepath.Dir(filepath.Dir(dir))
	}
	all := []Folder{{At: dir, Common: common, of: of}}
	err := filepath.WalkDir(dir, func(path string, e fs.DirEntry, err error) error {
		rel, _ := filepath.Rel(dir, path)
		name := filepath.ToSlash(rel)
		if err != nil {
			return unread(name, err)
		}
		switch {
		case name == "." && !e.IsDir():
			return notPlain("its git folder is no folder")
		case name == ".":
			return nil
		case e.IsDir() && (name == "worktrees" && of == cloneOne || name == "modules" && of != bareOne):
			within, err := gitFoldersIn(path, name == "modules")
			if all = append(all, within...); err != nil {
				return err
			}
			return fs.SkipDir
		case e.IsDir():
			if !gitMakes[of][1].MatchString(name) {
				return notPlain("the folder %q in its git folder is none that git makes", name)
			}
			return nil
		case e.Type().IsRegular() && gitMakes[of][0].MatchString(name):
		case e.Type().IsRegular() && of != bareOne && plainName.MatchString(name) && !gitReads.MatchString(name):
			all[0].aside = append(all[0].aside, name) // the text of a commit, what an editor keeps
		default:
			return notPlain("%q in its git folder is no file that git makes", name)
		}
		if is, err := e.Info(); err != nil {
			return unread(name, err)
		} else if is.Mode().Perm()&0o444 == 0 {
			return unread(name, fs.ErrPermission)
		}
		if is, err := begins(path, name); err != nil {
			return unread(name, err)
		} else if !is {
			return notPlain("in %q in its git folder stands something that git does not write there", name)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if of == treeOne {
		if text, err := os.ReadFile(filepath.Join(dir, "commondir")); err != nil {
			return nil, unread("commondir", err)
		} else if string(text) != "../..\n" {
			return nil, notPlain("a further work tree of it belongs to another repository")
		}
	}
	return all, nil
}

// gitFoldersIn are those of the modules, or of the further work trees, which lie in one folder. The name of a module can hold a slash.
func gitFoldersIn(in string, modules bool) (all []Folder, err error) {
	some, err := os.ReadDir(in)
	if err != nil {
		return nil, unread(filepath.Base(in), err)
	}
	for _, e := range some {
		if !e.IsDir() {
			return nil, notPlain("%q in its git folder is no folder", filepath.Base(in)+"/"+e.Name())
		}
		at, of := filepath.Join(in, e.Name()), treeOne
		var found []Folder
		if modules {
			of = cloneOne
		}
		if _, err := os.Lstat(filepath.Join(at, "HEAD")); modules && errors.Is(err, fs.ErrNotExist) {
			found, err = gitFoldersIn(at, modules)
			if err != nil {
				return nil, err
			}
		} else if found, err = gitFolders(at, of); err != nil {
			return nil, err
		}
		all = append(all, found...)
	}
	return all, nil
}

// named lets git itself say which folder of git's it uses in dir, and where the settings of that one are.
func named(dir string) (at, common string, err error) {
	out, no, err := asks(dir, nil, append(Quiet(), "GIT_CEILING_DIRECTORIES="+filepath.Dir(dir), "LC_ALL=C"),
		"-c", "safe.directory=*", "rev-parse", "--path-format=absolute", "--absolute-git-dir", "--git-common-dir")
	if err != nil {
		return "", "", err
	} else if no {
		return "", "", notPlain("git itself takes its git folder for none")
	}
	at, common, _ = strings.Cut(strings.TrimSuffix(out, "\n"), "\n")
	return at, common, nil
}

// isNamed is whether git itself finds just this folder from dir.
func (f Folder) isNamed(dir string) error {
	at, common, err := named(dir)
	if err != nil {
		return err
	}
	for _, two := range [][2]string{{at, f.At}, {common, f.Common}} {
		if real, err := filepath.EvalSymlinks(two[1]); err != nil {
			return unread(".", err)
		} else if two[0] != real {
			return notPlain("git itself finds another git folder than that one")
		}
	}
	return nil
}

// IsNamedIn is whether the file .git in dir is, byte for byte, what git writes there for this folder.
func (f Folder) IsNamedIn(dir string) (bool, error) {
	text, err := os.ReadFile(filepath.Join(dir, ".git"))
	if err != nil {
		return false, unread(".git", err)
	}
	from, err := filepath.Rel(dir, f.At)
	if said := string(text); said != "gitdir: "+f.At+"\n" && (err != nil || said != "gitdir: "+from+"\n") {
		return false, nil
	}
	return true, f.isNamed(dir)
}

// GitFolder makes git in a copy of ours start nothing that somebody has laid there: it is a plain one, its settings are written anew, and it
// takes neither settings nor objects from elsewhere. in is the folder that it may not leave.
func GitFolder(dir, in string) error {
	_, err := settled(dir, in, bareOne, false)
	return err
}

// ServedFolder is GitFolder for a repository of a Git server of ours, whose own hooks go on. The caller has taken out all others.
func ServedFolder(dir, in string) error {
	_, err := settled(dir, in, bareOne, true)
	return err
}

// CloneFolder is GitFolder for the folder .git of somebody's work. It gives back all that are settled then, with those of its modules and of
// its further work trees.
func CloneFolder(dir, in string) ([]Folder, error) { return settled(dir, in, cloneOne, false) }

func settled(dir, in string, of kind, hooks bool) ([]Folder, error) {
	all, err := gitFolders(dir, of)
	if err != nil {
		return nil, err
	}
	for _, f := range all {
		if err := movesAside(f); err != nil {
			return nil, err
		}
		if err := settingsIn(f, in, hooks); err != nil {
			return nil, err
		}
	}
	for _, f := range all {
		if err := f.isNamed(f.At); err != nil {
			return nil, err
		}
	}
	return all, nil
}

// movesAside gives each file at the top of one that git neither makes nor reads a name that no git looks for, now or later. Nothing of it is lost.
func movesAside(f Folder) error {
	if len(f.aside) == 0 {
		return nil
	}
	root, err := os.OpenRoot(f.At)
	if err != nil {
		return unread(".", err)
	}
	defer root.Close()
	for _, name := range f.aside {
		to := name + ".before"
		for n := 2; ; n++ {
			if _, err := root.Lstat(to); errors.Is(err, fs.ErrNotExist) {
				break
			} else if err != nil {
				return unread(to, err)
			}
			to = fmt.Sprintf("%s.before.%d", name, n)
		}
		if err := root.Rename(name, to); err != nil {
			return unread(name, err)
		}
	}
	return nil
}

// settingsIn writes the settings of one anew. It is known to be plain.
func settingsIn(f Folder, in string, hooks bool) error {
	root, err := os.OpenRoot(f.At)
	if err != nil {
		return unread(".", err)
	}
	defer root.Close()
	if err := root.RemoveAll("config.worktree"); err != nil {
		return unread("config.worktree", err)
	} else if f.of == treeOne {
		return nil
	}
	was, err := small(root, "config")
	if errors.Is(err, fs.ErrNotExist) {
		was, err = nil, nil
	}
	if err != nil {
		return err
	}
	if now, err := settingsAnew(was, hooks); err != nil {
		return err
	} else if !bytes.Equal(was, now) {
		if _, err := root.Lstat("config.before"); errors.Is(err, fs.ErrNotExist) && was != nil {
			if err := root.WriteFile("config.before", was, 0o600); err != nil {
				return unread("config.before", err)
			}
		}
		if err := lay(root, "config", now, 0o644); err != nil {
			return err
		}
	}
	if f.of == bareOne { // a copy and a repository that is served have all of their objects themselves
		if err := root.Remove(others); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return unread(others, err)
		}
		return nil
	}
	return objectsInside(root, f.At, in)
}

// others is the list of further folders from which git takes objects.
const others = "objects/info/alternates"

// objectsInside strikes out each folder that git would take objects from, but for one that lies in in and has all of its objects itself: git
// goes on from each of them to those that it names.
func objectsInside(root *os.Root, dir, in string) error {
	was, err := small(root, others)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	in, err = filepath.EvalSymlinks(in)
	if err != nil {
		return noPath(err)
	}
	var stay []byte
	for line := range bytes.Lines(was) {
		at := strings.TrimRight(string(line), "\r\n")
		if at == "" || strings.HasPrefix(at, "#") || strings.HasPrefix(at, `"`) {
			continue
		}
		if !filepath.IsAbs(at) {
			at = filepath.Join(dir, "objects", at)
		}
		real, err := filepath.EvalSymlinks(at)
		if err != nil {
			continue
		}
		if rel, err := filepath.Rel(in, real); err != nil || !filepath.IsLocal(rel) {
			continue
		}
		if all, err := hasAll(real); err != nil {
			return err
		} else if all {
			stay = append(stay, line...)
		}
	}
	if bytes.Equal(was, stay) {
		return nil
	} else if len(stay) == 0 {
		return unread(others, root.Remove(others))
	}
	return lay(root, others, stay, 0o644)
}

// hasAll says whether a folder of objects has all that it has in itself: no link in it, and no list of further ones.
func hasAll(dir string) (bool, error) {
	err := filepath.WalkDir(dir, func(path string, e fs.DirEntry, err error) error {
		rel, _ := filepath.Rel(dir, path)
		if name := filepath.ToSlash(rel); err != nil {
			return unread(name, err)
		} else if !e.IsDir() && !e.Type().IsRegular() || name == "info/alternates" || name == "info/http-alternates" {
			return notPlain("%q leads further", name)
		}
		return nil
	})
	if errors.As(err, &NotPlain{}) {
		return false, nil
	}
	return err == nil, err
}

// small reads a file of git's that is a file, and no link.
func small(root *os.Root, name string) ([]byte, error) {
	is, err := root.Lstat(name)
	if err != nil {
		return nil, err
	} else if !is.Mode().IsRegular() {
		return nil, notPlain("%q in its git folder is no file", name)
	} else if is.Size() > mostGitSettings {
		return nil, notPlain("%q in its git folder is too large", name)
	}
	b, err := root.ReadFile(name)
	if err != nil {
		return nil, unread(name, err)
	}
	return b, nil
}

// lay puts a file in its place in one step.
func lay(root *os.Root, name string, text []byte, mode fs.FileMode) error {
	fresh := name + ".agenity"
	if err := root.RemoveAll(fresh); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return unread(name, err)
	}
	if err := root.WriteFile(fresh, text, mode); err != nil {
		return unread(name, err)
	}
	return unread(name, root.Rename(fresh, name))
}

// noPath leaves out where the folder lies: a person reads the sentence.
func noPath(err error) error {
	if at := (*fs.PathError)(nil); errors.As(err, &at) {
		return fmt.Errorf("%s: %w", at.Op, at.Err)
	}
	return err
}

const marker = ".apart" // in a folder of copies: they were made since no agent runs beside Agenity

// Copies looks after a folder in which Agenity has copies of repositories, those that pattern finds in it, before the first git works there.
// Whoever ran beside Agenity could write into them. So the first time that Anew holds they are thrown away, and each is made anew when
// somebody needs it. Every later time their settings are written anew, because the mark of the first time could be written too; one where that
// does not work, for whatever reason, is made anew as well.
func Copies(dir, pattern string) error {
	if is, err := os.Lstat(dir); errors.Is(err, fs.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	} else if !is.IsDir() {
		if !Anew() {
			return nil
		}
		return fmt.Errorf("%s is no folder", dir)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	if !Anew() {
		if err := root.Remove(marker); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	_, err = root.Lstat(marker)
	first := err != nil
	all, err := fs.Glob(root.FS(), pattern)
	if err != nil {
		return err
	}
	for _, copied := range all {
		if at := filepath.Join(dir, copied); !first && GitFolder(at, at) == nil {
			continue
		}
		if err := root.RemoveAll(copied); err != nil {
			return err
		}
	}
	return root.WriteFile(marker, nil, 0o600)
}
