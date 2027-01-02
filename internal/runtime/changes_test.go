package runtime

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/connectors"
)

// git runs the real one, as an agent would, and returns what it said.
func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := asAgent(dir, args...)
	if err != nil {
		t.Fatalf("git %q: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(out)
}

func asAgent(dir string, args ...string) (string, error) {
	return asAgentUntil("", dir, args...)
}

// asAgentUntil ends git as soon as there is a file marker. "" stands for none.
func asAgentUntil(marker, dir string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if marker != "" {
		go func() {
			for ctx.Err() == nil && !exists(marker) {
				time.Sleep(10 * time.Millisecond)
			}
			cancel()
		}()
	}
	cmd := exec.CommandContext(ctx, "git", append([]string{"-c", "user.name=a", "-c", "user.email=a@example.com"}, args...)...)
	cmd.Dir, cmd.WaitDelay = dir, time.Second
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// aRepository has the agent "mine" in it, and one commit with a.txt and b.txt.
func aRepository(t *testing.T) (*Runtime, string) {
	t.Helper()
	r, home := sharedHomeRuntime(t)
	t.Setenv("TMPDIR", t.TempDir()) // to see what stays there
	home, err := filepath.EvalSymlinks(home)
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(home, "demo")
	write(t, filepath.Join(dir, "a.txt"), "one\ntwo\nthree\n")
	write(t, filepath.Join(dir, "b.txt"), "b\n")
	git(t, dir, "init", "-q", "-b", "main")
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-q", "-m", "first")
	worksIn(r, "mine", dir)
	return r, dir
}

func worksIn(r *Runtime, name, dir string) {
	r.UpsertSessionInfoForTest(&SessionInfo{ID: "id-" + name, Name: name, Cwd: dir, folder: folder{at: dir, real: dir}})
}

func changes(t *testing.T, r *Runtime) *Changes {
	t.Helper()
	c, err := r.Changes(t.Context(), "mine")
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func list(c *Changes) (all []string) {
	for _, f := range c.Files {
		all = append(all, f.Is+" "+f.Path)
	}
	return all
}

func difference(t *testing.T, r *Runtime, file string) *Difference {
	t.Helper()
	d, err := r.Difference(t.Context(), "mine", base64.RawURLEncoding.EncodeToString([]byte(file)))
	if err != nil {
		t.Fatalf("%q: %v", file, err)
	}
	return d
}

func lines(d *Difference) (all []string) {
	for _, p := range d.Parts {
		all = append(all, p.Lines...)
	}
	return all
}

func same(t *testing.T, what string, is, want []string) {
	t.Helper()
	if !slices.Equal(is, want) {
		t.Errorf("%s: %q, want %q", what, is, want)
	}
}

func TestChangesOfAnAgent(t *testing.T) {
	r, dir := aRepository(t)
	if c := changes(t, r); !c.Repository || c.Branch != "main" || len(c.Files) != 0 || c.Remote || c.NoCommit {
		t.Errorf("nothing changed, and it says %+v", c)
	}
	write(t, filepath.Join(dir, "a.txt"), "one\n2 <b>\nthree\n")
	write(t, filepath.Join(dir, "sub", "new.txt"), "x\ny")
	write(t, filepath.Join(dir, "staged.txt"), "")
	git(t, dir, "add", "staged.txt")
	if err := os.Remove(filepath.Join(dir, "b.txt")); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dir, ".git", "info", "exclude"), "hidden.txt\n")
	write(t, filepath.Join(dir, "hidden.txt"), "")

	before := everything(t, dir)
	same(t, "files", list(changes(t, r)), []string{"changed a.txt", "gone b.txt", "new staged.txt", "new sub/new.txt"})
	d := difference(t, r, "a.txt")
	same(t, "a.txt", lines(d), []string{" one", "-two", "+2 <b>", " three"})
	if d.Parts[0].From != 1 || d.Cut || d.Binary || d.Link || d.Empty {
		t.Errorf("a.txt: %+v", d)
	}
	b := difference(t, r, "b.txt")
	same(t, "b.txt", lines(b), []string{"-b"})
	if b.Parts[0].From != 1 {
		t.Errorf("the file that is gone starts at line %d", b.Parts[0].From)
	}
	same(t, "sub/new.txt", lines(difference(t, r, "sub/new.txt")), []string{"+x", "+y"})
	if d := difference(t, r, "staged.txt"); !d.Empty || len(d.Parts) != 0 {
		t.Errorf("an empty new file: %+v", d)
	}
	for i, after := range everything(t, dir) {
		if i >= len(before) || after != before[i] {
			t.Errorf("after the look there is %s", after)
		}
	}
	if left, _ := os.ReadDir(os.Getenv("TMPDIR")); len(left) != 0 {
		t.Errorf("it left %s behind", left[0].Name())
	}
	for _, id := range []string{"", "!", base64.RawURLEncoding.EncodeToString([]byte("/etc/passwd")), base64.RawURLEncoding.EncodeToString([]byte("sub/../../x")), base64.RawURLEncoding.EncodeToString([]byte("a\x00b"))} {
		if _, err := r.Difference(t.Context(), "mine", id); !errors.Is(err, ErrNoSuchFile) {
			t.Errorf("id %q: %v", id, err)
		}
	}
}

// everything is each file below dir with its size and time.
func everything(t *testing.T, dir string) (all []string) {
	t.Helper()
	if err := filepath.WalkDir(dir, func(path string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		i, err := e.Info()
		if err != nil {
			return err
		}
		at := i.ModTime()
		if strings.Contains(path, ".git/objects/") && !e.IsDir() {
			at = time.Time{} // git touches one that it would write again
		}
		all = append(all, fmt.Sprint(path, i.Mode(), i.Size(), at))
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return all
}

// Agenity puts files of its own into the folder of an agent. They are no change of the agent.
func TestChangesAreNotAgenitysOwnFiles(t *testing.T) {
	r, dir := aRepository(t)
	sub := filepath.Join(dir, "a [b]")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, left := range connectors.Here.Leaves() {
		write(t, filepath.Join(sub, left, "x"), "")
	}
	write(t, filepath.Join(dir, "other", ".mcp.json"), "{}") // a person wrote it
	for _, at := range []string{dir, sub} {
		if err := os.Symlink("/somewhere/.mcp.json", filepath.Join(at, ".mcp.json")); err != nil {
			t.Fatal(err)
		}
	}
	worksIn(r, "mine", sub)
	same(t, "files", list(changes(t, r)), []string{"new other/.mcp.json"})
}

func TestChangesBeforeTheFirstCommitAndWithoutARepository(t *testing.T) {
	r, home := sharedHomeRuntime(t)
	dir := filepath.Join(home, "fresh")
	write(t, filepath.Join(dir, "a.txt"), "a\n")
	worksIn(r, "mine", dir)
	if c := changes(t, r); c.Repository || !slices.Equal(c.Agents, []string{"mine"}) {
		t.Errorf("without a repository: %+v", c)
	}
	git(t, dir, "init", "-q", "-b", "main")
	c := changes(t, r)
	if !c.Repository || !c.NoCommit || c.Branch != "main" {
		t.Errorf("without a commit: %+v", c)
	}
	same(t, "files", list(c), []string{"new a.txt"})
	same(t, "a.txt", lines(difference(t, r, "a.txt")), []string{"+a"})
	git(t, dir, "add", ".")
	same(t, "files", list(changes(t, r)), []string{"new a.txt"})
	same(t, "a.txt", lines(difference(t, r, "a.txt")), []string{"+a"})
	if _, err := r.Changes(t.Context(), "nobody"); !errors.Is(err, ErrNoPlace) {
		t.Errorf("an agent that is not there: %v", err)
	}
}

func TestChangesThatWereNotSent(t *testing.T) {
	r, dir := aRepository(t)
	origin := filepath.Join(t.TempDir(), "origin.git")
	git(t, dir, "init", "-q", "--bare", "-b", "main", origin)
	git(t, dir, "push", "-q", origin, "main")
	clone := filepath.Join(filepath.Dir(dir), "clone")
	git(t, dir, "clone", "-q", "--depth=1", "file://"+origin, clone) // as the daemon makes one
	worksIn(r, "mine", clone)
	if c := changes(t, r); !c.Remote || c.Unsent != 0 || c.NotNoted || c.NotCounted {
		t.Errorf("all is sent, and it says %+v", c)
	}
	git(t, clone, "commit", "-q", "--allow-empty", "-m", "second")
	git(t, clone, "commit", "-q", "--allow-empty", "-m", "third\t<i>\x1b[31m")
	c := changes(t, r)
	if c.Unsent != 2 || len(c.Commits) != 2 || c.NotNoted || c.NotCounted {
		t.Fatalf("two are not sent, and it says %+v", c)
	}
	if first := c.Commits[0]; first.Subject != "third\t<i>\u241b[31m" || first.At == 0 || first.ID == "" {
		t.Errorf("the newest commit: %+v", first)
	}
	git(t, clone, "push", "-q", "origin", "main")
	if c := changes(t, r); c.Unsent != 0 {
		t.Errorf("after the push: %+v", c)
	}
	// This clone knows of one branch only, and does not note what is sent on another.
	git(t, clone, "checkout", "-q", "-b", "other")
	git(t, clone, "commit", "-q", "--allow-empty", "-m", "fourth")
	git(t, clone, "push", "-q", "origin", "other")
	if c := changes(t, r); c.Branch != "other" || c.Unsent != 1 || !c.NotNoted {
		t.Errorf("on another branch: %+v", c)
	}
	git(t, clone, "config", "remote.origin.fetch", "+refs/heads/*:refs/remotes/origin/*")
	git(t, clone, "fetch", "-q")
	if c := changes(t, r); c.Unsent != 0 || c.NotNoted {
		t.Errorf("on another branch that is noted: %+v", c)
	}
}

func TestChangesNameAllWhoWorkThere(t *testing.T) {
	r, dir := aRepository(t)
	write(t, filepath.Join(dir, "sub", "x"), "")
	beside := dir + "-beside"
	write(t, filepath.Join(beside, "x"), "")
	worksIn(r, "beside", beside)
	worksIn(r, "below", filepath.Join(dir, "sub"))
	worksIn(r, "also", dir)
	r.UpsertSessionInfoForTest(&SessionInfo{ID: "id-over", Name: "over", Cwd: dir, Exited: true})
	r.UpsertSessionInfoForTest(&SessionInfo{ID: "id-far", Name: "far"})
	same(t, "who works here", changes(t, r).Agents, []string{"also", "below", "mine"})
	c, err := r.Changes(t.Context(), "below")
	if err != nil {
		t.Fatal(err)
	}
	same(t, "who works here, asked from below", c.Agents, []string{"also", "below", "mine"})
	same(t, "files, asked from below", list(c), []string{"new sub/x"})
}

// Every one of these makes git start a program when the agent, or somebody else, uses it
// there. The look must not. The control shows that the trap works.
func TestLookStartsNoProgramOfTheRepository(t *testing.T) {
	set := func(more ...string) func(*testing.T, string, string) {
		return func(t *testing.T, dir, evil string) {
			for i := 0; i < len(more); i += 2 {
				git(t, dir, "config", more[i], strings.ReplaceAll(more[i+1], "EVIL", evil))
			}
		}
	}
	forAll := func(attribute string, then func(*testing.T, string, string)) func(*testing.T, string, string) {
		return func(t *testing.T, dir, evil string) {
			write(t, filepath.Join(dir, ".gitattributes"), "* "+attribute+"\n")
			then(t, dir, evil)
		}
	}
	missing := func(address string) func(*testing.T, string, string) {
		return func(t *testing.T, dir, evil string) {
			t.Setenv("GIT_SSH_COMMAND", "") // so that it is as before afterwards
			_ = os.Unsetenv("GIT_SSH_COMMAND")
			blob := git(t, dir, "rev-parse", "HEAD:a.txt")
			set("remote.origin.url", address, "remote.origin.promisor", "true", "remote.origin.partialclonefilter", "blob:none",
				"extensions.partialClone", "origin", "protocol.ext.allow", "always", "core.sshCommand", "EVIL", "remote.origin.uploadpack", "EVIL")(t, dir, evil)
			if err := os.Remove(filepath.Join(dir, ".git", "objects", blob[:2], blob[2:])); err != nil {
				t.Fatal(err)
			}
		}
	}
	diff, status := []string{"diff"}, []string{"status"}
	for name, trap := range map[string]struct {
		set     func(t *testing.T, dir, evil string)
		control []string // nil: git does it only at a terminal
		fails   bool     // the look cannot say anything, and has to say so
	}{
		"a watcher":              {set: set("core.fsmonitor", "EVIL"), control: status},
		"another diff":           {set: set("diff.external", "EVIL"), control: diff},
		"another diff by driver": {set: forAll("diff=x", set("diff.x.command", "EVIL")), control: diff},
		"textconv":               {set: forAll("diff=x", set("diff.x.textconv", "EVIL")), control: diff},
		"a filter":               {set: forAll("filter=x", set("filter.x.clean", "EVIL", "filter.x.smudge", "EVIL", "filter.x.required", "true")), control: diff},
		"a filter that stays":    {set: forAll("filter=x", set("filter.x.process", "EVIL")), control: diff},
		"a pager":                {set: set("core.pager", "EVIL", "pager.diff", "EVIL", "pager.log", "EVIL")},
		"signatures": {control: []string{"log"}, set: func(t *testing.T, dir, evil string) {
			set("log.showSignature", "true", "gpg.program", evil)(t, dir, evil)
			signed := strings.Replace(git(t, dir, "cat-file", "commit", "HEAD"), "\n\n",
				"\ngpgsig -----BEGIN PGP SIGNATURE-----\n \n x\n -----END PGP SIGNATURE-----\n\n", 1) + "\n"
			path := filepath.Join(t.TempDir(), "commit")
			write(t, path, signed)
			git(t, dir, "update-ref", "HEAD", git(t, dir, "hash-object", "-t", "commit", "-w", path))
			git(t, dir, "remote", "add", "origin", "nowhere") // so that the commits are read too
		}},
		"hooks elsewhere": {control: []string{"reset"}, set: func(t *testing.T, dir, evil string) {
			hooks := t.TempDir()
			if err := os.Symlink(evil, filepath.Join(hooks, "post-index-change")); err != nil {
				t.Fatal(err)
			}
			set("core.hooksPath", hooks)(t, dir, evil)
		}},
		"hooks": {control: []string{"reset"}, set: func(t *testing.T, dir, evil string) {
			hook := filepath.Join(dir, ".git", "hooks", "post-index-change")
			if err := os.MkdirAll(filepath.Dir(hook), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(evil, hook); err != nil {
				t.Fatal(err)
			}
		}},
		"an included file": {control: status, set: func(t *testing.T, dir, evil string) {
			more := filepath.Join(t.TempDir(), "more")
			write(t, more, "[core]\n\tfsmonitor = "+evil+"\n[diff]\n\texternal = "+evil+"\n")
			set("include.path", more)(t, dir, evil)
		}},
		"the settings in the home": {control: diff, set: func(t *testing.T, dir, evil string) {
			write(t, filepath.Join(os.Getenv("HOME"), ".gitconfig"), "[core]\n\tfsmonitor = "+evil+"\n[diff]\n\texternal = "+evil+"\n")
		}},
		"the environment": {control: diff, set: func(t *testing.T, dir, evil string) {
			t.Setenv("GIT_EXTERNAL_DIFF", evil)
		}},
		"a repository below": {control: status, set: func(t *testing.T, dir, evil string) {
			below := filepath.Join(dir, "below")
			write(t, filepath.Join(below, "x"), "x\n")
			git(t, below, "init", "-q")
			git(t, below, "add", ".")
			git(t, below, "commit", "-q", "-m", "below")
			git(t, dir, "add", "below")
			git(t, dir, "commit", "-q", "-m", "with one below")
			write(t, filepath.Join(below, "x"), "y\n")
			set("core.fsmonitor", evil)(t, below, evil)
			set("diff.submodule", "diff", "status.submoduleSummary", "true")(t, dir, evil)
		}},
		"a missing commit, by a program": {set: missing("ext::EVIL /dev/null"), control: diff, fails: true},
		"a missing commit, by a folder":  {set: missing(t.TempDir()), control: diff, fails: true},
		"a missing commit, by ssh":       {set: missing("ssh://nowhere.invalid/x"), control: diff, fails: true},
	} {
		t.Run(name, func(t *testing.T) {
			r, dir := aRepository(t)
			tools := t.TempDir()
			evil, marker := filepath.Join(tools, "evil"), filepath.Join(tools, "marker")
			write(t, evil, "#!/bin/sh\n: >'"+marker+"'\nif [ -e \"${1-}\" ]; then cat \"$1\"; else cat; fi\n")
			if err := os.Chmod(evil, 0o755); err != nil {
				t.Fatal(err)
			}
			trap.set(t, dir, evil)
			write(t, filepath.Join(dir, "a.txt"), "one\n2\nthree\n")
			write(t, filepath.Join(dir, "new.txt"), "n\n")
			_ = os.Remove(marker) // the traps are set with git too

			c, err := r.Changes(t.Context(), "mine")
			if trap.fails {
				if err == nil {
					t.Errorf("a file whose old text is missing: %+v", c)
				}
				c = &Changes{Files: []ChangedFile{{ID: base64.RawURLEncoding.EncodeToString([]byte("a.txt")), Path: "a.txt"}}}
			} else if err != nil {
				t.Fatal(err)
			} else if files := list(c); !slices.Contains(files, "changed a.txt") || !slices.Contains(files, "new new.txt") || slices.Contains(files, "changed b.txt") {
				t.Errorf("files: %q", files)
			}
			for _, f := range c.Files {
				d, err := r.Difference(t.Context(), "mine", f.ID)
				if trap.fails && f.Path == "a.txt" {
					if err == nil {
						t.Errorf("a file whose old text is missing: %+v", d)
					}
				} else if err != nil {
					t.Errorf("%s: %v", f.Path, err)
				} else if f.Path == "a.txt" {
					same(t, "a.txt", lines(d), []string{" one", "-two", "+2", " three"})
				}
			}
			if _, _, content, err := taken(t, r, ""); err != nil {
				t.Errorf("all files: %v", err)
			} else if all := allOf(t, content); all["mine/a.txt"] != "one\n2\nthree\n" || all["mine/new.txt"] != "n\n" {
				t.Errorf("all files: %q", all)
			}
			if exists(marker) {
				t.Error("the look started a program of the repository")
			}
			if trap.control == nil {
				return
			}
			_ = os.Remove(marker)
			// Some of the programs wait for git, which waits for them.
			if out, err := asAgentUntil(marker, dir, trap.control...); !exists(marker) {
				t.Errorf("the trap does not work, so this test shows nothing: git %s: %v\n%s", trap.control, err, out)
			}
		})
	}
}

// Settings that send git to other places: the look shows the folder of the agent.
func TestLookStaysAtTheFolderOfTheAgent(t *testing.T) {
	t.Run("the files are elsewhere", func(t *testing.T) {
		r, dir := aRepository(t)
		other := t.TempDir()
		write(t, filepath.Join(other, "secret.txt"), "s\n")
		git(t, dir, "config", "core.worktree", other)
		write(t, filepath.Join(dir, "a.txt"), "one\ntwo\n")
		same(t, "files", list(changes(t, r)), []string{"changed a.txt"})
	})
	t.Run("the commits are elsewhere", func(t *testing.T) {
		r, dir := aRepository(t)
		clone := dir + "-clone"
		git(t, dir, "clone", "-q", "--shared", dir, clone)
		worksIn(r, "mine", clone)
		write(t, filepath.Join(clone, "a.txt"), "one\n")
		same(t, "files", list(changes(t, r)), []string{"changed a.txt"})
		same(t, "a.txt", lines(difference(t, r, "a.txt")), []string{" one", "-two", "-three"})
	})
	t.Run("a second folder of one repository", func(t *testing.T) {
		r, dir := aRepository(t)
		second := dir + "-second"
		git(t, dir, "worktree", "add", "-q", "-b", "second", second)
		worksIn(r, "mine", second)
		write(t, filepath.Join(second, "a.txt"), "one\ntwo\n")
		c := changes(t, r)
		same(t, "files", list(c), []string{"changed a.txt"})
		if c.Branch != "second" {
			t.Errorf("branch %q", c.Branch)
		}
	})
	t.Run("links that lead out", func(t *testing.T) {
		r, dir := aRepository(t)
		out := t.TempDir()
		write(t, filepath.Join(out, "secret.txt"), "the secret\n")
		for link, to := range map[string]string{"file": filepath.Join(out, "secret.txt"), "folder": out} {
			if err := os.Symlink(to, filepath.Join(dir, link)); err != nil {
				t.Fatal(err)
			}
		}
		same(t, "files", list(changes(t, r)), []string{"new file", "new folder"})
		for link, to := range map[string]string{"file": filepath.Join(out, "secret.txt"), "folder": out} {
			d := difference(t, r, link)
			same(t, link, lines(d), []string{"+" + to})
			if !d.Link {
				t.Errorf("it does not say that %s is a link", link)
			}
		}
		if d, err := r.Difference(t.Context(), "mine", base64.RawURLEncoding.EncodeToString([]byte("folder/secret.txt"))); err == nil && len(d.Parts) != 0 {
			t.Errorf("it shows a file behind a link: %+v", d)
		}
		if err := os.Rename(dir, dir+"-moved"); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(out, dir); err != nil {
			t.Fatal(err)
		}
		if c, err := r.Changes(t.Context(), "mine"); err == nil {
			t.Errorf("the folder of the agent became a link, and it says %+v", c)
		}
	})
}

func TestChangesWithOddNames(t *testing.T) {
	r, dir := aRepository(t)
	names := map[string]string{ // as it is, and as it is shown
		"-rf":           "-rf",
		":(top)x":       ":(top)x",
		"*":             "*",
		"$(touch x) 'q": "$(touch x) 'q",
		"line\nend\n":   "line\u240aend\u240a",
		"tab\there":     "tab\there",
		"<b>bold":       "<b>bold",
		"\u202etxt.exe": "\ufffdtxt.exe",
		"bad\xff":       "bad\ufffd",
		"grün":          "grün",
	}
	for name := range names {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(name+"\n"), 0o644); err != nil {
			t.Skipf("this machine takes no file named %q: %v", name, err)
		}
	}
	c := changes(t, r)
	if len(c.Files) != len(names) {
		t.Errorf("%d files, want %d: %q", len(c.Files), len(names), list(c))
	}
	for _, f := range c.Files {
		name, _ := base64.RawURLEncoding.DecodeString(f.ID)
		if want := names[string(name)]; f.Path != want || f.Is != "new" {
			t.Errorf("%q is shown as %q, want %q", name, f.Path, want)
		}
		if d := difference(t, r, string(name)); len(lines(d)) != strings.Count(string(name), "\n")+1 || !strings.HasPrefix(lines(d)[0], "+"+visible(strings.Split(string(name), "\n")[0])) {
			t.Errorf("%q: %q", name, lines(d))
		}
	}
	if exists(filepath.Join(dir, "x")) {
		t.Error("a name was run")
	}
}

func TestBigAndManyChangesAreCut(t *testing.T) {
	r, dir := aRepository(t)
	write(t, filepath.Join(dir, "a.txt"), "one\r\n2\r\nthree\r\n")
	write(t, filepath.Join(dir, "binary"), "a\x00b")
	write(t, filepath.Join(dir, "huge.txt"), strings.Repeat("0123456789abcde\n", 128<<10)) // 2 MB
	write(t, filepath.Join(dir, "long.txt"), strings.Repeat("ü", 3000)+"\n")
	write(t, filepath.Join(dir, "many.txt"), strings.Repeat("x\n", mostLines+10))
	write(t, filepath.Join(dir, "wide.txt"), strings.Repeat(strings.Repeat("y", 1000)+"\n", 500))
	for name, want := range map[string]Difference{"binary": {Binary: true}, "huge.txt": {Binary: true}} {
		if d := difference(t, r, name); d.Binary != want.Binary || len(d.Parts) != 0 {
			t.Errorf("%s: binary %v, %d parts", name, d.Binary, len(d.Parts))
		}
	}
	if d := difference(t, r, "many.txt"); len(lines(d)) != mostLines || !d.Cut {
		t.Errorf("many.txt: %d lines, cut %v", len(lines(d)), d.Cut)
	}
	if d := difference(t, r, "long.txt"); len(lines(d)[0]) > mostOfALine || !d.Cut || strings.Contains(lines(d)[0], "\ufffd") {
		t.Errorf("long.txt: %d bytes, cut %v", len(lines(d)[0]), d.Cut)
	}
	if d := difference(t, r, "wide.txt"); !d.Cut || len(lines(d)) < 300 || lines(d)[0] != lines(d)[len(lines(d))-1] {
		t.Errorf("wide.txt: %d lines, cut %v", len(lines(d)), d.Cut)
	}
	same(t, "other line ends", lines(difference(t, r, "a.txt")), []string{"-one", "-two", "-three", "+one\u240d", "+2\u240d", "+three\u240d"})

	for i := range 3000 {
		write(t, filepath.Join(dir, "lots", fmt.Sprintf("%04d", i)), "")
	}
	if c := changes(t, r); len(c.Files) != mostFiles || c.MoreFiles != 3000+6-mostFiles {
		t.Errorf("%d files and %d more", len(c.Files), c.MoreFiles)
	}
	// So long names that not all of them come over.
	for i := range 6000 {
		write(t, filepath.Join(dir, "lots", strings.Repeat("n", 200)+fmt.Sprintf("%04d", i)), "")
	}
	if c := changes(t, r); len(c.Files) != mostFiles || c.MoreFiles != 9000+6-mostFiles {
		t.Errorf("%d files and %d more", len(c.Files), c.MoreFiles)
	}
}

// git waits for a pipe that nobody writes to, for as long as one lets it.
func TestLookThatHangsIsStopped(t *testing.T) {
	was := lookTime
	lookTime = 700 * time.Millisecond
	t.Cleanup(func() { lookTime = was })
	for _, place := range []string{".gitignore", ".git/more"} {
		t.Run(place, func(t *testing.T) {
			r, dir := aRepository(t)
			if place == ".git/more" {
				git(t, dir, "config", "include.path", filepath.Join(dir, place))
			}
			if err := syscall.Mkfifo(filepath.Join(dir, place), 0o644); err != nil {
				t.Skip(err)
			}
			began := time.Now()
			c, err := r.Changes(t.Context(), "mine")
			if !errors.Is(err, ErrSlowLook) {
				t.Errorf("it says %+v, %v", c, err)
			}
			if took := time.Since(began); took > 10*time.Second {
				t.Errorf("it took %s", took)
			}
			if left, _ := os.ReadDir(os.Getenv("TMPDIR")); len(left) != 0 {
				t.Errorf("it left %s behind", left[0].Name())
			}
		})
	}
	if len(looks) != 0 {
		t.Error("a place stays taken")
	}
}

func TestBrokenRepositoryIsNotUnchanged(t *testing.T) {
	for name, spoil := range map[string]func(dir string) error{
		"settings": func(dir string) error {
			return os.WriteFile(filepath.Join(dir, ".git", "config"), []byte("[broken\n"), 0o644)
		},
		"index": func(dir string) error {
			return os.WriteFile(filepath.Join(dir, ".git", "index"), []byte("no index"), 0o644)
		},
		"commit": func(dir string) error {
			return os.WriteFile(filepath.Join(dir, ".git", "refs", "heads", "main"), []byte(strings.Repeat("1", 40)+"\n"), 0o644)
		},
		"empty": func(dir string) error {
			return errors.Join(os.Rename(filepath.Join(dir, ".git"), dir+"-git"), os.Mkdir(filepath.Join(dir, ".git"), 0o755))
		},
	} {
		t.Run(name, func(t *testing.T) {
			r, dir := aRepository(t)
			if err := spoil(dir); err != nil {
				t.Fatal(err)
			}
			if c, err := r.Changes(t.Context(), "mine"); err == nil {
				t.Errorf("it says %+v", c)
			} else if !strings.HasPrefix(err.Error(), "git says: ") {
				t.Error(err)
			}
		})
	}
}

// With containers git runs in the one of the agent and nowhere else. The stand-in for podman
// and docker writes down what it is asked, and does it.
func TestLookIsInTheContainer(t *testing.T) {
	for _, engine := range []string{"podman", "docker"} {
		t.Run(engine, func(t *testing.T) {
			r, dir := aRepository(t)
			write(t, filepath.Join(dir, "sub", "new\nfile"), "n\n")
			bin := t.TempDir()
			asked, state := filepath.Join(bin, "asked"), filepath.Join(bin, "state")
			write(t, state, "true\n")
			write(t, filepath.Join(bin, engine), `#!/bin/sh
[ "$1" = exec ] || { cat '`+state+`'; exit 0; }
printf '%s\n' "$1" "$2" "$3" "$4" "$5" "$6" "$7" "$8" "$9" >'`+asked+`'
[ "$(cat '`+state+`')" = true ] || { echo "Error: container state improper" >&2; exit 255; }
cd '`+dir+`/sub' || exit 9
shift 3
exec "$@"
`)
			if err := os.Chmod(filepath.Join(bin, engine), 0o755); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
			r.containerRuntime = map[string]ContainerRuntime{"podman": &PodmanRuntime{}, "docker": &DockerRuntime{}}[engine]
			in := func(name, at string) *SessionInfo {
				return &SessionInfo{ID: "id-" + name, Name: name, Cwd: at, folder: folder{at: "/work", real: dir}, container: "first-name"}
			}
			r.UpsertSessionInfoForTest(in("mine", "/work/sub"))
			r.UpsertSessionInfoForTest(in("also", "/work"))

			c := changes(t, r)
			same(t, "files", list(c), []string{"new sub/new\u240afile"})
			same(t, "who works here", c.Agents, []string{"also", "mine"})
			want := "exec\n-i\n" + containerNamePrefix(r.instanceUUID) + "first-name\ntimeout\n-k\n2\n20\n/bin/sh\n-c\n"
			if is := got(t, asked); is != want {
				t.Errorf("%s was asked %q, want %q", engine, is, want)
			}
			same(t, "the new file", lines(difference(t, r, "sub/new\nfile")), []string{"+n"})
			if _, _, content, err := taken(t, r, "sub/new\nfile"); err != nil || string(content) != "n\n" {
				t.Errorf("the new file to take: %q, %v", content, err)
			}
			if is := got(t, asked); is != strings.Replace(want, "\n20\n", "\n300\n", 1) {
				t.Errorf("%s was asked %q to give the file", engine, is)
			}

			write(t, state, "false\n")
			if _, err := r.Changes(t.Context(), "mine"); !errors.Is(err, ErrNoPlace) {
				t.Errorf("the container does not run: %v", err)
			}
			if err := os.Remove(asked); err != nil {
				t.Fatal(err)
			}
			over := in("mine", "/work/sub")
			over.Exited = true
			r.UpsertSessionInfoForTest(over)
			if _, err := r.Changes(t.Context(), "mine"); !errors.Is(err, ErrNoPlace) || exists(asked) {
				t.Errorf("the agent has ended: %v", err)
			}
		})
	}
}

// The page asks as soon as an agent is started, and podman makes the container a moment later.
func TestLookWaitsForAContainerThatIsBeingMade(t *testing.T) {
	r, dir := aRepository(t)
	write(t, filepath.Join(dir, "new"), "n\n")
	bin := t.TempDir()
	made := filepath.Join(bin, "made")
	write(t, filepath.Join(bin, "podman"), `#!/bin/sh
[ -f '`+made+`' ] || { echo 'Error: no container with name or ID "x" found: no such container' >&2; exit 125; }
[ "$1" = exec ] || { printf 'running\t\n'; exit 0; }
cd '`+dir+`' || exit 9
shift 3
exec "$@"
`)
	if err := os.Chmod(filepath.Join(bin, "podman"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	r.containerRuntime = &PodmanRuntime{}
	r.UpsertSessionInfoForTest(&SessionInfo{ID: "id-mine", Name: "mine", Cwd: "/work", folder: folder{at: "/work", real: dir}, CreatedAt: time.Now()})
	go func() {
		time.Sleep(700 * time.Millisecond)
		_ = os.WriteFile(made, nil, 0o600)
	}()
	same(t, "files", list(changes(t, r)), []string{"new new"})
}

// What comes out of a container is the word of the agent.
func TestAnswerIsNotTrusted(t *testing.T) {
	for _, out := range []string{
		"", "x", "facts 5", "facts 5 5\nab", "facts -1 5\n", "facts 9 5\n123456789", "facts 99999999999 99999999999\n",
		"facts 5 5\nup 0\n", "facts 0 0\nchanged 0 0\nnew 0 0\n",
	} {
		answer, err := readFrames([]byte(out))
		if err == nil {
			_, _, err = readChanges(answer)
		}
		if err == nil {
			t.Errorf("%q is taken for an answer", out)
		}
	}
	facts := "up 99999999\nchanged -5\nnew 1\nunsent -3\nbranch \x1b[31m\x00\n"
	answer, err := readFrames(fmt.Appendf(nil, "facts %d %[1]d\n%snew 2 9\nab", len(facts), facts))
	if err != nil {
		t.Fatal(err)
	}
	answer["changed"] = frame{bytes: []byte("M\x00")}
	if c, _, err := readChanges(answer); err != nil || c.Unsent != 0 || len(c.Files) != 0 || c.MoreFiles != 1 || strings.Contains(c.Branch, "\x1b") {
		t.Errorf("%+v, %v", c, err)
	}
	for _, text := range []string{"@@", "@@ ", "@@ -1 +1 @@", "@@ -9999999 +999999999 @@\n+a", "@@ -1,0 +1,0 @@\nx\n", "@@ -0,0 +1 @@\n\n", "+a\n-b\n"} {
		if d := readDifference(text, false); d == nil {
			t.Errorf("%q", text)
		}
	}
}
