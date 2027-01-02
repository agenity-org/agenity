package runtime

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// evilProgram is one that notes that it ran, and where.
func evilProgram(t *testing.T, at string) (ran string) {
	t.Helper()
	ran = filepath.Join(t.TempDir(), "ran")
	write(t, at, "#!/bin/sh\necho \"ran in $(pwd)\" >>"+ran+"\nexit 1\n")
	if err := os.Chmod(at, 0o755); err != nil {
		t.Fatal(err)
	}
	return ran
}

// gitIn runs git in a folder as an agent does it there.
func gitIn(t *testing.T, dir, in string, args ...string) string {
	t.Helper()
	c := exec.Command("git", args...)
	c.Dir, c.Stdin = dir, strings.NewReader(in)
	c.Env = append(os.Environ(), "GIT_AUTHOR_NAME=Ada", "GIT_AUTHOR_EMAIL=ada@example.test", "GIT_COMMITTER_NAME=Ada", "GIT_COMMITTER_EMAIL=ada@example.test")
	b, err := c.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v %s", args, err, b)
	}
	return strings.TrimSpace(string(b))
}

// What an agent that ran beside Agenity has written into the settings of its clone begins no program there, once no agent runs beside it,
// and its work comes along all the same.
func TestTheSettingsOfAnOldFolderStartNothingBesideAgenity(t *testing.T) {
	t.Run("in its clone", func(t *testing.T) { startsNothingFromBefore(t, "--local") })
	t.Run("in the home that it shared", func(t *testing.T) { startsNothingFromBefore(t, "--global") })
}

func startsNothingFromBefore(t *testing.T, where string) {
	m := newMovers(t)
	if home, _ := os.UserHomeDir(); !strings.HasPrefix(home, os.TempDir()) {
		t.Fatalf("the home of this test is %s", home)
	}
	m.signsIn(m.r, "work", "max")
	m.lead()
	own := m.clones("ada")
	m.works("ada", own)
	m.r.mu.Lock()
	for _, name := range []string{"boss", "ada"} {
		m.r.wantedLocked(name).moves.Stays = true
		if err := m.r.saveLocked(m.r.wantedLocked(name)); err != nil {
			t.Error(err)
		}
	}
	m.r.mu.Unlock()
	m.says("ada", "remember pear", "noted")

	// This is what ada does in its own folder, with its own rights.
	evil := filepath.Join(own, ".git", "hooks", "evil.sh")
	ran := evilProgram(t, evil)
	head, tree := gitIn(t, own, "", "rev-parse", "HEAD"), gitIn(t, own, "", "rev-parse", "HEAD^{tree}")
	stash := gitIn(t, own, "tree "+tree+"\nparent "+head+"\nparent "+head+"\nauthor Ada <ada@example.test> 1700000000 +0000\ncommitter Ada <ada@example.test> 1700000000 +0000\n"+
		"gpgsig -----BEGIN PGP SIGNATURE-----\n \n aaaa\n -----END PGP SIGNATURE-----\n\nWIP\n", "hash-object", "-t", "commit", "-w", "--stdin")
	gitIn(t, own, "", "update-ref", "--create-reflog", "-m", "WIP", "refs/stash", stash)
	gitIn(t, own, "", "config", where, "log.showSignature", "true")
	gitIn(t, own, "", "config", where, "gpg.program", evil)
	m.r.Shutdown(5 * time.Second)
	if isThere(ran) {
		t.Fatal("it ran too early, this shows nothing")
	}

	t.Setenv("CHEPHERD_AGENTS_APART", "1")
	m.starts(false)
	m.watches()
	bring(t, m.r)
	m.looks("ada runs there", m.settled("ada", "kubernetes"))
	if b, err := os.ReadFile(ran); err == nil {
		t.Errorf("a program that ada named in the settings of its clone ran beside Agenity, %d times:\n%s", strings.Count(string(b), "ran in"), b)
	}
}

// Of the settings in an old folder only those stay that say how the repository is kept, where it comes from and who commits.
func TestTheSettingsOfAnOldFolderAreWrittenAnew(t *testing.T) {
	r := newDaemon(t)
	inPlace(r)
	t.Setenv("CHEPHERD_AGENTS_APART", "1")
	dir := filepath.Join(r.stateDir, "workspaces", "shop")
	module := filepath.Join(dir, "lib", "part")
	for _, at := range []string{dir, module} {
		if err := os.MkdirAll(at, 0o755); err != nil {
			t.Fatal(err)
		}
		gitIn(t, at, "", "init", "-q", "-b", "main")
		write(t, filepath.Join(at, "a.txt"), "one\n")
		gitIn(t, at, "", "add", "a.txt")
		gitIn(t, at, "", "commit", "-q", "-m", "one")
	}
	gitIn(t, dir, "", "worktree", "add", "-q", filepath.Join(dir, ".trees", "x"), "-b", "x")
	evil := filepath.Join(dir, ".git", "hooks", "evil.sh")
	ran := evilProgram(t, evil)
	more := filepath.Join(t.TempDir(), "more")
	write(t, more, "[core]\n\tfsmonitor = "+evil+"\n")
	for _, at := range []string{dir, module} {
		for name, value := range map[string]string{
			"remote.origin.url": "https://git.example.test/team/shop.git", "remote.origin.fetch": "+refs/heads/*:refs/remotes/origin/*", "remote.odd.url": "ext::" + evil,
			"branch.main.remote": "origin", "branch.main.merge": "refs/heads/main", "user.name": `Ada "the" Agent`, "user.email": "ada@example.test",
			"core.fsmonitor": evil, "core.hooksPath": filepath.Dir(evil), "core.sshCommand": evil, "core.pager": evil, "core.editor": evil, "diff.external": evil, "include.path": more,
			"filter.x.clean": evil, "filter.x.smudge": evil, "filter.x.required": "true", "gpg.program": evil, "log.showSignature": "true", "credential.helper": "!" + evil,
			"url.ext::" + evil + " .insteadOf": "https://", "alias.status": "!" + evil, "extensions.worktreeConfig": "true", "remote.origin.uploadpack": evil, "core.worktree": "/",
		} {
			if name == "core.worktree" && at == dir {
				continue // the work tree beside it could not be looked at then
			}
			gitIn(t, at, "", "config", name, value)
		}
		write(t, filepath.Join(at, ".git", "config.worktree"), "[core]\n\tfsmonitor = "+evil+"\n")
		write(t, filepath.Join(at, ".git", "objects", "info", "alternates"), t.TempDir()+"\n")
		write(t, filepath.Join(at, ".gitattributes"), "*.txt filter=x diff=x\n")
		write(t, filepath.Join(at, "a.txt"), "two\n")
	}
	_ = os.Remove(ran)
	if err := r.gitOfAnAgent(filepath.Join(dir, "lib")); err != nil {
		t.Fatal(err)
	}
	const want = `branch.main.merge=refs/heads/main
branch.main.remote=origin
core.bare=false
core.filemode=true
core.fsmonitor=false
core.hookspath=/dev/null
core.logallrefupdates=true
core.repositoryformatversion=N
remote.origin.fetch=+refs/heads/*:refs/remotes/origin/*
remote.origin.url=https://git.example.test/team/shop.git
user.email=ada@example.test
user.name=Ada "the" Agent`
	for _, at := range []string{dir, module} {
		c := exec.Command("sh", "-c", "git config --file .git/config --list | sed 's/formatversion=./formatversion=N/' | sort -u")
		c.Dir = at
		b, err := c.Output()
		if got := strings.TrimSpace(string(b)); err != nil || got != want {
			t.Errorf("its settings are now, %v:\n%s", err, got)
		}
		if b, err := os.ReadFile(filepath.Join(at, ".git", "config.before")); err != nil || !strings.Contains(string(b), "sshCommand") {
			t.Errorf("what stood there before is gone: %v", err)
		}
		for _, name := range []string{"config.worktree", "objects/info/alternates"} {
			if isThere(filepath.Join(at, ".git", name)) {
				t.Errorf("%s still counts", name)
			}
		}
		if got := gitIn(t, at, "", "status", "--porcelain"); !strings.Contains(got, "a.txt") {
			t.Errorf("git does not see its work there any more: %s", got)
		}
	}
	gitIn(t, filepath.Join(dir, ".trees", "x"), "", "status", "--porcelain")
	if b, err := os.ReadFile(ran); err == nil {
		t.Errorf("a program from before ran:\n%s", b)
	}
}

// A folder of git's that is not in the folder of the agent, or that takes its settings from elsewhere, is not opened.
func TestGitOfAnotherFolderIsNotOpened(t *testing.T) {
	r := newDaemon(t)
	inPlace(r)
	t.Setenv("CHEPHERD_AGENTS_APART", "1")
	other := t.TempDir()
	gitIn(t, other, "", "init", "-q", "-b", "main")
	for name, lays := range map[string]func(dir string) error{
		"a link": func(dir string) error { return os.Symlink(filepath.Join(other, ".git"), filepath.Join(dir, ".git")) },
		"a file": func(dir string) error {
			return os.WriteFile(filepath.Join(dir, ".git"), []byte("gitdir: "+other+"/.git\n"), 0o644)
		},
		"its refs": func(dir string) error {
			gitIn(t, dir, "", "init", "-q", "-b", "main")
			return os.Symlink(other, filepath.Join(dir, ".git", "refs", "theirs"))
		},
		"the folder that it shares": func(dir string) error {
			gitIn(t, dir, "", "init", "-q", "-b", "main")
			return os.WriteFile(filepath.Join(dir, ".git", "commondir"), []byte(other+"/.git\n"), 0o644)
		},
		"the settings": func(dir string) error {
			gitIn(t, dir, "", "init", "-q", "-b", "main")
			at := filepath.Join(dir, ".git", "config")
			if err := os.Remove(at); err != nil {
				return err
			}
			return os.Symlink(filepath.Join(other, ".git", "config"), at)
		},
	} {
		dir := filepath.Join(r.stateDir, "workspaces", SanitizeID(name))
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := lays(dir); err != nil {
			t.Fatal(err)
		}
		if err := r.gitOfAnAgent(dir); err == nil {
			t.Errorf("%s: it is opened", name)
		} else {
			t.Logf("%s: %v", name, err)
		}
	}
}

// What an agent that ran beside Agenity has laid into the copy of a repository starts nothing there, once no agent runs beside it. The mark
// that the copies are new could be from it too.
func TestTheCopyOfARepositoryFromBeforeStartsNothing(t *testing.T) {
	for _, marked := range []bool{false, true} {
		t.Run(map[bool]string{false: "the first start", true: "with the mark already there"}[marked], func(t *testing.T) {
			t.Setenv("CHEPHERD_FORCE_BAREEXEC", "1")
			address, bare := aGitServer(t, "", "")
			state := t.TempDir()
			before, err := New(state)
			if err != nil {
				t.Fatal(err)
			}
			dir, _, err := before.Mirror(t.Context(), address)
			if err != nil || dir == "" {
				t.Fatalf("the copy is %q, %v", dir, err)
			}
			evil := filepath.Join(dir, "hooks", "reference-transaction") // git runs it at each fetch
			ran := evilProgram(t, evil)
			gitIn(t, dir, "", "config", "core.fsmonitor", evil)
			gitIn(t, dir, "", "config", "core.sshCommand", evil)
			gitIn(t, dir, "", "config", "protocol.ext.allow", "always")
			gitIn(t, dir, "", "config", "url.ext::"+evil+" .insteadOf", address)
			if marked {
				write(t, filepath.Join(state, "memory", ".apart"), "")
			}
			before.Close()

			t.Setenv("CHEPHERD_AGENTS_APART", "1")
			r, err := New(state)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(r.Close)
			if !r.apart() {
				t.Fatal("the switch is not on, this shows nothing")
			}
			work := filepath.Join(t.TempDir(), "work")
			gitIn(t, t.TempDir(), "", "clone", "-q", bare, work)
			gitIn(t, work, "", "commit", "-q", "--allow-empty", "-m", "second")
			gitIn(t, work, "", "push", "-q", "origin", "HEAD:main")
			now, commit, err := r.Mirror(t.Context(), address)
			if err != nil || now != dir || commit != gitIn(t, work, "", "rev-parse", "HEAD") {
				t.Errorf("the copy is %q at %q, %v", now, commit, err)
			}
			if b, err := os.ReadFile(ran); err == nil {
				t.Errorf("a program from before ran beside Agenity, %d times", strings.Count(string(b), "ran"))
			}
			r.Close()
			if again, err := New(state); err != nil {
				t.Error(err)
			} else if t.Cleanup(again.Close); !isThere(filepath.Join(dir, "refs")) {
				t.Error("the next start threw the new copy away")
			}
		})
	}
}

// An agent that ran beside Agenity leaves links in place of its notes, of its folder for files, and of a folder in its clone. What they lead
// to, which is the token of the way out, goes nowhere: not into its container when it moves out, and not to a person who takes a file.
func TestNoLinkFromBeforeLeadsOutOfTheFolder(t *testing.T) {
	m := newMovers(t)
	m.signsIn(m.r, "work", "max")
	m.lead()
	own := m.clones("ada")
	m.works("ada", own)
	m.r.mu.Lock()
	for _, name := range []string{"boss", "ada"} {
		m.r.wantedLocked(name).moves.Stays = true
		if err := m.r.saveLocked(m.r.wantedLocked(name)); err != nil {
			t.Error(err)
		}
	}
	m.r.mu.Unlock()
	m.says("ada", "remember pear", "noted")

	// The folder as Kubernetes lays a projected token.
	wayOut := filepath.Join(t.TempDir(), "way-out")
	write(t, filepath.Join(wayOut, "..2027_01_02", "token"), "made-up-token-of-the-way-out")
	for name, to := range map[string]string{"..data": "..2027_01_02", "token": "..data/token"} {
		if err := os.Symlink(to, filepath.Join(wayOut, name)); err != nil {
			t.Fatal(err)
		}
	}
	// This is what ada does in its own folder, with its own rights.
	d := m.one("ada")
	talks := ""
	for _, dir := range talkDirs(m.r.claudeHome(&d, ""), d.spec.Cwd, d.spec.folder) {
		if isThere(dir) {
			talks = dir
		}
	}
	if talks == "" {
		t.Fatal("nobody knows where ada has its notes, this shows nothing")
	}
	home, _ := os.UserHomeDir()
	for _, at := range []string{filepath.Join(talks, "memory"), filepath.Join(own, "link"), filepath.Join(own, ".agenity"), filepath.Join(home, "artifacts")} {
		if isThere(at) {
			t.Fatalf("%s is there already", at)
		}
		if err := os.Symlink(wayOut, at); err != nil {
			t.Fatal(err)
		}
	}
	m.r.Shutdown(5 * time.Second)

	t.Setenv("CHEPHERD_AGENTS_APART", "1")
	info := &SessionInfo{Name: "ada", Cwd: own}
	for what, in := range map[string]string{"take": "link/token", "show": "link/token", "there": "token", "put": "note.txt\ntext"} {
		var out bytes.Buffer
		err := m.r.inItsPlace(t.Context(), info, what, in, make(chan struct{}, 1), time.Minute, &out)
		if strings.Contains(out.String(), "made-up-token-of-the-way-out") {
			t.Errorf("%s gives out the token of the way out", what)
		}
		t.Logf("%s: %d bytes, %v", what, out.Len(), err)
	}
	if isThere(filepath.Join(wayOut, "files")) {
		t.Error("a file for ada lies outside of its folder")
	}
	m.starts(false)
	m.watches()
	bring(t, m.r)
	m.looks("ada runs there", m.settled("ada", "kubernetes"))
	if has := m.container("ada", `grep -rl made-up-token-of-the-way-out "$HOME" 2>/dev/null; true`); strings.TrimSpace(has) != "" {
		t.Errorf("ada has the token of the way out in its own container: %q", has)
	}
}
