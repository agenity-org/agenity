package runtime

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

const someKey = "-----BEGIN OPENSSH PRIVATE KEY-----\nof-somebody\n"

// Whatever the file with a key is called, none goes to the Git server: nothing goes there that the agent has
// not committed. What looks like one stays in the folder, and the agent reads its name.
func TestNoKeyGoesToTheGitServer(t *testing.T) {
	m := newMovers(t)
	own := m.clones("ada")
	m.works("ada", own)
	m.says("ada", "remember pear", "noted")
	known := []string{".env", "production.env", ".envrc", ".npmrc", ".pypirc", "AuthKey_ABC123.p8", "terraform.tfvars", "kubeconfig", "server.pem", "id_ed25519_deploy", "notes-private.txt"}
	other := []string{"kubeconfig.yaml", "auth.json", "client_secret_1.json", "token.txt"}
	for _, name := range known {
		write(t, filepath.Join(own, name), someKey)
	}
	for _, name := range other {
		write(t, filepath.Join(own, name), "{\n  \"token\": \"of-somebody\"\n}\n")
	}
	write(t, filepath.Join(own, "half.go"), "package half\n")
	write(t, filepath.Join(own, "staged.key"), someKey)
	m.git1(own, "add", "staged.key", "token.txt")
	m.signsIn(m.r, "work", "max")
	m.looks("it has moved", m.settled("ada", "kubernetes"))
	for _, id := range strings.Fields(m.git1(m.bare, "cat-file", "--batch-all-objects", "--batch-check=%(objectname)")) {
		if text := m.git1(m.bare, "cat-file", "-p", id); strings.Contains(text, "of-somebody") || strings.Contains(text, "package half") {
			t.Errorf("at the Git server is %s", text)
		}
	}
	briefing := m.container("ada", `cat "$HOME/.claude/CLAUDE.md"`)
	there := "\n" + m.container("ada", "ls -A; cat token.txt half.go")
	for _, name := range append(known, "staged.key") {
		if strings.Contains(there, "\n"+name+"\n") || !strings.Contains(briefing, "- `"+name+"`\n") || !isThere(filepath.Join(own, name)) {
			t.Errorf("%s: its container has %s, and it reads %s", name, there, briefing)
		}
	}
	for _, name := range other {
		if !strings.Contains(there, "\n"+name+"\n") {
			t.Errorf("%s is not in its container: %s", name, there)
		}
	}
	if !strings.Contains(there, "of-somebody") || !strings.Contains(there, "package half\n") {
		t.Errorf("in its container is %s", there)
	}
}

// The container of an agent that comes back is gone after that. So all comes along that lies only in it: the
// branches, tags and stashes that no server has, the files that git leaves out, and what lies beside the
// repository. What programs make again is named to the agent.
func TestNothingOfAContainerIsLost(t *testing.T) {
	m := newMovers(t)
	m.works("ada", m.clones("ada"))
	m.says("ada", "remember pear", "noted")
	m.signsIn(m.r, "work", "max")
	m.looks("it has moved", m.settled("ada", "kubernetes"))
	m.container("ada", `git config user.name x; git config user.email x@example.org
git switch -qc idea; echo 'package idea' > idea.go; git add idea.go; git commit -qm 'an hour of work'; git tag -a -m one v1
git switch -q -; echo 'an hour, put aside' >> README.md; git stash -q
printf 'data/\nnode_modules/\n.env\n' > .gitignore; git add .gitignore
mkdir -p data node_modules/one tools; echo rows > data/rows; echo x > node_modules/one/x; echo 'A=b' > .env
git init -q tools; echo own > tools/own; echo 'package late' > late.go; chmod +x late.go
mkdir "$HOME/notes"; echo 'what I found' > "$HOME/notes/found.md"
notes=$HOME/.claude/projects/$(pwd -P | sed 's/[^A-Za-z0-9]/-/g')/memory; mkdir -p "$notes"; echo 'he likes tea' > "$notes/MEMORY.md"`)
	if err := m.r.MoveTo("ada", "here"); err != nil {
		t.Fatal(err)
	}
	m.looks("it is back", m.settled("ada", ""))
	until(t, "its container is gone", func() bool { return len(m.there.runs()) == 0 })
	own := infoOf(m.r, "ada").Cwd
	if got := m.git1(own, "status", "--porcelain=v1"); got != "A  .gitignore\n?? late.go\n?? tools/" {
		t.Errorf("its folder is %s", got)
	}
	for name, want := range map[string]string{
		"data/rows": "rows\n", ".env": "A=b\n", "tools/own": "own\n", "late.go": "package late\n", ".agenity/from-its-container/notes/found.md": "what I found\n",
	} {
		if b, err := os.ReadFile(filepath.Join(own, name)); err != nil || string(b) != want {
			t.Errorf("%s is %q %v", name, b, err)
		}
	}
	if is, err := os.Stat(filepath.Join(own, "late.go")); err != nil || is.Mode()&0o100 == 0 {
		t.Errorf("late.go: %v %v", is, err)
	}
	if got := m.git1(own, "log", "-1", "--format=%s", "idea") + m.git1(own, "tag") + m.git1(own, "show", "stash@{0}:README.md"); got != "an hour of workv1demo\nan hour, put aside" {
		t.Errorf("its branches and stashes are %s", got)
	}
	if got := m.git1(m.bare, "log", "--all", "--format=%s"); got != "first" {
		t.Errorf("at the Git server is %s", got)
	}
	text := m.one("ada").took.Text
	if !strings.Contains(text, "- `node_modules/`") || isThere(filepath.Join(own, "node_modules")) {
		t.Errorf("what programs make: %s", text)
	}
	home, _ := os.UserHomeDir()
	if all, _ := filepath.Glob(filepath.Join(home, ".claude", "projects", "*", "memory", "MEMORY.md")); len(all) != 1 {
		all, _ = filepath.Glob(filepath.Join(m.state, "agents", "*", "home", ".claude", "projects", "*", "memory", "MEMORY.md"))
		if len(all) != 1 {
			t.Errorf("what it noted for itself is %q", all)
		}
	}
}

// Before another subscription goes on in a new container, the work has to be out of the old one, however long
// that takes. Until then that one stays, and the person reads once why.
func TestAContainerStaysUntilItsWorkIsSaved(t *testing.T) {
	m := newMovers(t)
	m.works("ada", m.clones("ada"))
	m.says("ada", "remember pear", "noted")
	m.signsIn(m.r, "work", "max")
	m.looks("it has moved", m.settled("ada", "kubernetes"))
	m.signsIn(m.r, "newest", "max")
	m.container("ada", "echo 'package late' > late.go")
	if err := os.Rename(m.bare, m.bare+"-away"); err != nil {
		t.Fatal(err)
	}
	was, now := m.one("ada"), time.Now()
	m.r.mu.Lock()
	m.r.shifts.meterOf("work").Five.add(now, 97, now.Add(4*time.Hour), 1, usualShiftRules.Look)
	m.r.mu.Unlock()
	if _, err := m.r.HandOverNow("work"); err != nil {
		t.Fatal(err)
	}
	if err := m.r.HandOver(Caller{ID: was.id, Name: "ada"}, "The file late.go is new. Next: test it."); err != nil {
		t.Fatal(err)
	}
	for _, after := range []time.Duration{2, 5, 11, 13, 40, 90} {
		m.ahead = after * time.Minute
		m.look()
		if d := m.one("ada"); d.id != was.id || d.far == nil || m.container("ada", "cat late.go") != "package late\n" {
			t.Fatalf("after %d minutes its container is gone: %+v", after, d)
		}
		if said := m.chat("stays in its container"); said != 0 && after < 10 || said != 1 && after > 10 {
			t.Errorf("after %d minutes the person has read %q", after, m.heard())
		}
	}
	if err := os.Rename(m.bare+"-away", m.bare); err != nil {
		t.Fatal(err)
	}
	m.looks("the next one works there", func() bool {
		m.ahead += savesAgain // it is not tried at every look
		now := m.one("ada")
		return now.id != was.id && now.far != nil && now.far.Begun && now.spec.ClaudeAccount == "newest"
	})
	if got := m.container("ada", "cat late.go"); got != "package late\n" {
		t.Errorf("the next one finds %s", got)
	}
}

// What cannot go along at all says so, and what is in the new place already is not written over.
func TestWhatGoesAlongAndWhatDoesNot(t *testing.T) {
	m := newMovers(t)
	own := m.clones("ada")
	info := &SessionInfo{Name: "ada", Cwd: own, folder: folder{at: own, real: own}}
	write(t, filepath.Join(own, "film", "one.bin"), strings.Repeat("x", 3<<20))
	_, err := m.r.packs(info, packOrder{ends: true, alone: true, most: 2 << 10})
	if stays := (staysError{}); !errors.As(err, &stays) || !strings.Contains(err.Error(), "3 MB") || !strings.Contains(err.Error(), "film/one.bin") {
		t.Errorf("of 3 MB with 2 allowed it says %v", err)
	}
	plain := t.TempDir() // without a repository nothing can be pushed
	write(t, filepath.Join(plain, "film", "one.bin"), strings.Repeat("x", 3<<20))
	write(t, filepath.Join(plain, "node_modules", "two.bin"), strings.Repeat("x", 4<<20))
	_, err = m.r.packs(&SessionInfo{Name: "ben", Cwd: plain, folder: folder{at: plain, real: plain}}, packOrder{ends: true, alone: true, whole: true, most: 2 << 10})
	if stays := (staysError{}); !errors.As(err, &stays) || !strings.Contains(err.Error(), "3 MB") || !strings.Contains(err.Error(), "film/one.bin") || strings.Contains(err.Error(), "push") {
		t.Errorf("of 3 MB in a folder without a repository it says %v", err)
	}
	if err := os.RemoveAll(filepath.Join(own, "film")); err != nil {
		t.Fatal(err)
	}
	inner := m.clones("inner")
	if err := os.Rename(inner, filepath.Join(own, "inner")); err != nil {
		t.Fatal(err)
	}
	m.git1(own, "-c", "advice.addEmbeddedRepo=false", "add", "inner")
	m.git1(own, "commit", "-qm", "with one in it")
	m.git1(own, "branch", "taken", "HEAD~1")
	m.git1(own, "commit", "-q", "--allow-empty", "-m", "beside")
	m.git1(own, "branch", "other")
	m.git1(own, "tag", "other")
	m.git1(own, "reset", "-q", "--hard", "HEAD~1")
	p, err := m.r.packs(info, packOrder{ends: true, alone: true, most: mostLuggage})
	if err != nil || !p.refs || p.unfinished {
		t.Fatalf("packed is %+v %v", p, err)
	}
	write(t, filepath.Join(own, "inner", "late.go"), "package late\n")
	if _, err = m.r.packs(info, packOrder{ends: true, alone: true, most: mostLuggage}); err == nil || !strings.Contains(err.Error(), "inner is a repository of its own") {
		t.Errorf("of work in a repository in it, it says %v", err)
	}
	if on, err := m.r.packs(info, packOrder{alone: true, most: mostLuggage}); err != nil || !slices.Equal(on.left, []string{"inner/"}) {
		t.Errorf("where the folder stays it says %+v %v", on, err)
	}
	if others, err := m.r.packs(info, packOrder{most: mostLuggage}); err != nil || others.refs || others.kept != nil {
		t.Errorf("of a folder that others use too goes along %+v %v", others, err)
	}

	next := m.clones("next")
	m.git1(own, "push", "-q", "file://"+m.bare, "HEAD:refs/heads/agenity/ada")
	m.git1(next, "fetch", "-q", "file://"+m.bare, "agenity/ada")
	m.git1(next, "branch", "other", "HEAD")
	for range 2 { // also when its container is lost, and gets it once more
		if err := m.r.laysHere(next, t.TempDir(), p.kept); err != nil {
			t.Fatal(err)
		}
	}
	id := m.git1(own, "rev-parse", "refs/heads/other")
	if got := m.git1(next, "log", "-1", "--format=%s", "refs/heads/other") + ", " + m.git1(next, "log", "-1", "--format=%s", "kept/"+id[:8]) + ", " + m.git1(next, "log", "-1", "--format=%s", "refs/tags/other"); got != "first, beside, beside" {
		t.Errorf("the branches there are %s", got)
	}
}

// An agent that does not run cannot make room in its folder. What is small goes along, its notes before all, and the large things stay
// where they are, each by its name: a folder of which nothing goes along is one name.
func TestWhoDoesNotRunLeavesWhatIsTooLarge(t *testing.T) {
	m := newMovers(t)
	own := m.clones("ada")
	info := &SessionInfo{Name: "ada", Cwd: own, folder: folder{at: own, real: own}}
	large := func(kb int) string { return strings.Repeat("x", kb<<10) }
	for name, text := range map[string]string{
		".agenity/state.md": "what is open\n", ".agenity/a name\nof two lines": "x", ".agenity/files/a picture.png": large(100), "new.go": "package new\n", "-a film.bin": large(2100),
		".agenity/tmp/browser/one.bin": large(2300), ".agenity/tmp/browser/two.bin": large(2300), ".agenity/tmp/notes.md": "small\n", ".agenity/tmp/node_modules/x/y.js": large(300),
		".agenity/build/main.bin": large(2200), ".agenity/build/main.txt": "small\n",
	} {
		write(t, filepath.Join(own, name), text)
	}
	if err := os.Symlink(t.TempDir(), filepath.Join(own, ".agenity", "elsewhere")); err != nil {
		t.Fatal(err)
	}
	const most = 2 << 10 // KB
	if _, err := m.r.packs(info, packOrder{alone: true, most: most}); !errors.As(err, new(staysError)) {
		t.Errorf("an agent that runs makes room itself, and here it says %v", err)
	}
	p, err := m.r.packs(info, packOrder{alone: true, stood: true, most: most})
	if err != nil {
		t.Fatal(err)
	}
	left := []string{"the one of two lines", ".agenity/tmp/browser/", ".agenity/build/main.bin", "-a film.bin"}
	if got := len(p.left); got != len(left) || !strings.Contains(p.left[0], "of two lines") || !slices.Equal(p.left[1:], left[1:]) || !slices.Equal(p.made, []string{".agenity/tmp/node_modules/"}) || !p.unfinished || p.head == "" {
		t.Errorf("packed is %+v", p)
	}
	next := m.clones("next")
	if err := m.r.laysHere(next, t.TempDir(), p.kept); err != nil {
		t.Fatal(err)
	}
	for name, goes := range map[string]bool{".agenity/state.md": true, ".agenity/files/a picture.png": true, "new.go": true, ".agenity/tmp/notes.md": true, ".agenity/build/main.txt": true, ".agenity/elsewhere": true,
		".agenity/tmp/browser": false, ".agenity/build/main.bin": false, ".agenity/tmp/node_modules": false, "-a film.bin": false} {
		if isThere(filepath.Join(next, name)) != goes {
			t.Errorf("%s is there: %v", name, !goes)
		}
		if !isThere(filepath.Join(own, name)) {
			t.Errorf("%s is gone from the old folder", name)
		}
	}
}

// In the middle of a rebase the commits that are still to come stand nowhere but in the folder of git, and
// what lies in the files is half of something. Such an agent stays until that is done.
func TestAFolderInTheMiddleOfSomethingStays(t *testing.T) {
	m := newMovers(t)
	try := func(dir string, args ...string) { // it stops at the conflict
		_ = exec.Command("git", append([]string{"-C", dir, "-c", "user.name=x", "-c", "user.email=x@example.org"}, args...)...).Run()
	}
	conflicts := func(name string) string {
		own := m.clones(name)
		m.git1(own, "switch", "-qc", "topic")
		for _, one := range []string{"README.md", "two.go", "three.go"} {
			write(t, filepath.Join(own, one), "of the agent\n")
			m.git1(own, "add", one)
			m.git1(own, "commit", "-qm", one+" of the agent")
		}
		m.git1(own, "switch", "-qc", "base", "HEAD~3")
		write(t, filepath.Join(own, "README.md"), "of somebody\n")
		m.git1(own, "commit", "-qam", "of somebody")
		m.git1(own, "switch", "-q", "topic")
		return own
	}
	own := conflicts("ada")
	try(own, "rebase", "base")
	m.works("ada", own)
	m.says("ada", "remember pear", "noted")
	m.signsIn(m.r, "work", "max")
	for range 3 {
		m.looks("it tried", func() bool { d := m.one("ada"); return d.spec.Where != "" || !d.moves.Later.IsZero() })
		if d := m.one("ada"); d.spec.Where != "" || d.moves.Failed != 0 {
			t.Fatalf("in the middle of a rebase it went to %q: %+v", d.spec.Where, d.moves)
		}
		m.later()
	}
	if n := m.chat("a merge or a rebase is open"); n != 1 || len(m.git1(m.bare, "branch", "--list", "agenity/*")) != 0 {
		t.Errorf("the person has read %q", m.heard())
	}
	write(t, filepath.Join(own, "README.md"), "of both\n")
	m.git1(own, "add", "README.md")
	m.git1(own, "-c", "core.editor=true", "rebase", "--continue")
	m.looks("it moves when that is done", m.settled("ada", "kubernetes"))
	if got := m.container("ada", "cat README.md three.go"); got != "of both\nof the agent\n" || m.chat("a merge or a rebase is open") != 1 {
		t.Errorf("there is %s, and the person has read %q", got, m.heard())
	}

	for what, does := range map[string][]string{"a merge": {"merge", "base"}, "a pick": {"cherry-pick", "base"}, "a revert": {"revert", "HEAD~2"}} {
		one := conflicts(strings.ReplaceAll(what, " ", "-"))
		if what == "a revert" {
			write(t, filepath.Join(one, "README.md"), "newer\n")
			m.git1(one, "commit", "-qam", "newer")
			does = []string{"revert", "HEAD~3"}
		}
		try(one, does...)
		_, err := m.r.packs(&SessionInfo{Name: "ada", Cwd: one, folder: folder{at: one, real: one}}, packOrder{alone: true, most: mostLuggage})
		if stays := (staysError{}); !errors.As(err, &stays) {
			t.Errorf("in the middle of %s it says %v", what, err)
		}
	}
	busy := m.clones("busy")
	write(t, filepath.Join(busy, ".git", "index.lock"), "")
	_, err := m.r.packs(&SessionInfo{Name: "ada", Cwd: busy, folder: folder{at: busy, real: busy}}, packOrder{alone: true, most: mostLuggage})
	if stays := (staysError{}); err == nil || errors.As(err, &stays) {
		t.Errorf("while git works it says %v", err)
	}
}

// A git that is ended in the middle leaves its lock, and nobody else would ever take it away.
func TestALockThatNobodyHolds(t *testing.T) {
	m := newMovers(t)
	own := m.clones("ada")
	info := &SessionInfo{Name: "ada", Cwd: own, folder: folder{at: own, real: own}}
	lock := filepath.Join(own, ".git", "index.lock")
	write(t, lock, "")
	if _, err := m.r.packs(info, packOrder{alone: true, most: mostLuggage}); err == nil || !strings.Contains(err.Error(), "git is at work") {
		t.Errorf("of a new lock it says %v", err)
	}
	old := time.Now().Add(-5 * time.Minute)
	if err := os.Chtimes(lock, old, old); err != nil {
		t.Fatal(err)
	}
	if _, err := m.r.packs(info, packOrder{alone: true, most: mostLuggage}); err != nil {
		t.Errorf("of an old one it says %v", err)
	}
	git := exec.Command("git", "cat-file", "--batch")
	git.Dir = own
	in, err := git.StdinPipe()
	if err == nil {
		err = git.Start()
	}
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = in.Close(); _ = git.Wait() }()
	if _, err := m.r.packs(info, packOrder{alone: true, most: mostLuggage}); err == nil || !strings.Contains(err.Error(), "git is at work") {
		t.Errorf("while a git runs there it says %v", err)
	}
}

// A branch that is at the server already can be the one of several people. By itself nothing is sent to it.
func TestAMoveSendsNothingToTheBranchOfOthers(t *testing.T) {
	m := newMovers(t)
	own := m.clones("ada")
	m.git1(own, "switch", "-qc", "develop")
	m.git1(own, "push", "-q", "file://"+m.bare, "HEAD:refs/heads/develop")
	m.git1(own, "fetch", "-q", "file://"+m.bare, "+refs/heads/*:refs/remotes/origin/*")
	write(t, filepath.Join(own, "half.go"), "package half // it does not compile yet\n")
	m.git1(own, "add", "half.go")
	m.git1(own, "commit", "-qm", "half of it")
	m.works("ada", own)
	m.says("ada", "remember pear", "noted")
	m.signsIn(m.r, "work", "max")
	m.looks("it has moved", m.settled("ada", "kubernetes"))
	if on, got := m.one("ada").moves.Branch, m.git1(m.bare, "log", "-1", "--format=%s", "develop"); on != "agenity/ada" || got != "first" {
		t.Errorf("its branch is %s, and at the server the last commit of develop is %s", on, got)
	}
	if got := m.container("ada", "git log -1 --format=%s; cat half.go"); got != "half of it\npackage half // it does not compile yet\n" {
		t.Errorf("in its container is %s", got)
	}
}

// While its computer is ordered an agent gets something to do, starts a program for it, and ends its turn. The
// program goes on, as a command in the background does. By itself it is not moved away from under it.
func TestAProgramThatBeginsMeanwhileGoesOn(t *testing.T) {
	m := newMovers(t)
	m.works("ada", m.clones("ada"))
	m.says("ada", "remember pear", "noted")
	root, was := t.TempDir(), processes
	processes = root
	t.Cleanup(func() { processes = was })
	runs := func(id, above, began int) {
		write(t, filepath.Join(root, "proc", strconv.Itoa(id), "stat"), fmt.Sprintf("%d (x) S %d 1 1 0 -1 0 0 0 0 0 0 0 0 0 20 0 1 0 %d 0 0\n", id, above, began))
	}
	pid := infoOf(m.r, "ada").PID
	runs(pid, 1, 1000)
	if err := m.r.MoveByThemselves(false); err != nil {
		t.Fatal(err)
	}
	m.signsIn(m.r, "work", "max")
	room := make(chan struct{})
	m.there.waits = room
	if err := m.r.MoveByThemselves(true); err != nil {
		t.Fatal(err)
	}
	m.look()
	if d := m.one("ada"); d.shift == nil || d.shift.Run == nil {
		t.Fatalf("nothing is ordered: %+v", d.shift)
	}
	runs(pid+1, pid, 100_000)
	close(room)
	for limit := time.Now().Add(3 * time.Second); time.Now().Before(limit); time.Sleep(50 * time.Millisecond) {
		m.look()
		if d := m.one("ada"); d.spec.Where != "" || d.shift == nil || !d.shift.Asked.IsZero() {
			t.Fatalf("it went away from under its program: in %q, %+v", d.spec.Where, d.shift)
		}
	}
	if err := os.RemoveAll(filepath.Join(root, "proc", strconv.Itoa(pid+1))); err != nil {
		t.Fatal(err)
	}
	m.looks("it moves when the program has ended", m.settled("ada", "kubernetes"))
}

// The minute in which an agent can still go back counts from the start of its program. The repository of this
// one takes longer to come than that, and then its program ends at once.
func TestTheMinuteBeginsWithTheProgram(t *testing.T) {
	m := newMovers(t)
	own := m.clones("ada")
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	m.program("git", "#!/bin/sh\ncase \"$HOME $1\" in */container-*' clone') sleep 3 ;; esac\nexec "+git+" \"$@\"\n")
	text, err := os.ReadFile(filepath.Join(m.bin, "claude"))
	if err != nil {
		t.Fatal(err)
	}
	m.program("claude", strings.Replace(string(text), "exit 7;", "sleep 0.5; exit 7;", 1))
	m.works("ada", own)
	m.says("ada", "remember pear", "noted")
	m.signsIn(m.r, "work", "max")
	write(t, filepath.Join(m.bin, "breaks"), "")
	m.ahead = 58 * time.Second
	m.looks("it is back", func() bool {
		d := m.one("ada")
		if d.spec.Where != "" && d.took != nil && d.took.Worked {
			t.Fatal("the move counts as done, and its program ran for no second")
		}
		return d.spec.Where == "" && d.took != nil && d.took.Moved != nil && d.took.Moved.Back && d.state == stateRuns
	})
	m.says("ada", "what do you know", "ada knows [pear]")
}

// A note costs a turn. When the sign-in at the Git server ends while an agent writes one, it is asked no more,
// however often half an hour goes by: the person reads once what to do, and after that it moves.
func TestASignInAtTheGitServerThatHasEnded(t *testing.T) {
	m := newMovers(t)
	m.r.SetVault(&fakeVault{creds: map[string]fakeCred{"k1": {meta: VaultCredMeta{ID: "k1", Provider: "deepseek-api", Label: "mine"}, value: "the-key-of-the-maker"}}})
	m.program("opencode", strings.NewReplacer("BIN", m.bin, "echo '┃ Build · '", "printf '┃ Build · DeepSeek V4 Pro\\n'").Replace(theProgram))
	info, s, err := m.r.Spawn(SpawnSpec{Name: "ada", AgentSlug: "opencode", Cwd: m.clones("ada"), RepoURL: m.git, ClaudeTokenID: "k1", ByPerson: true, StatSheet: AgentStatSheet{ModelTier: "deepseek/deepseek-v4-pro"}})
	if err != nil {
		t.Fatal(err)
	}
	m.shows(s, "I am ada")
	signIn := func(is GitSignIn) {
		t.Helper()
		all, err := LoadGitProviders(m.state)
		if err != nil || len(all) == 0 {
			t.Fatal(all, err)
		}
		for _, p := range all {
			p.SignIn = is
		}
		if err := SaveGitProviders(m.state, all); err != nil {
			t.Fatal(err)
		}
	}
	asked := func() int {
		return strings.Count(string(s.RingSnapshot()), "heard: You move into a container of your own.")
	}
	m.looks("it is asked for a note", func() bool { return asked() == 1 })
	signIn(GitSignIn{Refresh: "x", Back: "http://127.0.0.1/back", Ends: time.Now().Add(-time.Hour), Ended: true})
	if err := m.r.HandOver(Caller{ID: info.AgentID, Name: "ada"}, "The second page is still red."); err != nil {
		t.Fatal(err)
	}
	m.looks("it does not move", func() bool { return m.one("ada").shift == nil })
	orders := m.ordered()
	for range 5 {
		m.r.mu.Lock()
		m.r.wantedLocked("ada").moves.Later = time.Time{} // half an hour goes by
		m.r.mu.Unlock()
		for range 5 {
			m.look()
		}
	}
	if d := m.one("ada"); d.spec.Where != "" || d.shift != nil || d.moves.Failed != 0 || m.ordered() != orders || asked() != 1 {
		t.Errorf("it is in %q, %+v, asked %d times, with %d more orders", d.spec.Where, d.moves, asked(), m.ordered()-orders)
	}
	if n := m.chat("has ended. Sign in there again, under Connectors."); n != 1 {
		t.Errorf("the person has read %q", m.heard())
	}
	if _, why := m.r.cannotMove("ada"); !strings.Contains(why, "Sign in there again") {
		t.Errorf("the page says %q", why)
	}
	signIn(GitSignIn{})
	m.looks("it is asked once more", func() bool { return asked() == 2 })
}

// A lead and its helpers share a folder, and each has something half done in it. Nobody can tell whose it is, so
// by itself nobody goes. A person can still move one. When all is committed they go, with the same work.
func TestAFolderOfSeveral(t *testing.T) {
	m := newMovers(t)
	m.lead()
	m.works("ada", m.folder)
	m.works("bob", m.folder)
	for _, name := range []string{"boss", "ada", "bob"} {
		m.says(name, "remember pear", "noted")
		write(t, filepath.Join(m.folder, name+".go"), "package "+name+" // half\n")
	}
	m.signsIn(m.r, "work", "max")
	orders := m.ordered()
	halfAnHour := func() {
		m.r.mu.Lock()
		defer m.r.mu.Unlock()
		for _, d := range m.r.desired {
			d.moves.Later = time.Time{}
		}
	}
	for range 4 {
		for range 5 {
			m.look()
		}
		halfAnHour()
	}
	for _, name := range []string{"boss", "ada", "bob"} {
		if d := m.one(name); d.spec.Where != "" || d.shift != nil || d.moves.Failed != 0 {
			t.Fatalf("%s is in %q, %+v", name, d.spec.Where, d.moves)
		}
	}
	if n := m.chat("ada, bob, boss work in one folder, " + m.folder + ", and this is in no commit there: ada.go, bob.go, boss.go."); n != 1 || m.ordered() != orders {
		t.Errorf("after %d orders the person has read %q", m.ordered()-orders, m.heard())
	}

	if err := m.r.MoveTo("ada", "kubernetes"); err != nil {
		t.Fatal(err)
	}
	m.looks("ada has moved", m.settled("ada", "kubernetes"))
	if got := m.container("ada", "git status --porcelain"); got != "?? ada.go\n?? bob.go\n?? boss.go\n" || !strings.Contains(m.one("ada").took.Text, "some of it can be theirs") {
		t.Errorf("ada has %s and reads %s", got, m.one("ada").took.Text)
	}

	m.git1(m.folder, "add", "ada.go", "bob.go", "boss.go")
	m.git1(m.folder, "commit", "-qm", "all of it")
	halfAnHour()
	m.looks("the others have moved", func() bool { return m.settled("bob", "kubernetes")() && m.settled("boss", "kubernetes")() })
	for _, name := range []string{"bob", "boss"} {
		if got := m.container(name, "git log -1 --format=%s; git status --porcelain; git branch --show-current"); got != "all of it\nagenity/"+name+"\n" {
			t.Errorf("%s has %s", name, got)
		}
	}
	m.container("bob", "git config user.name x; git config user.email x@example.org; echo 'package bob // done' > bob.go; git commit -qam 'bob is done'; git push -q origin HEAD")
	if got := m.container("boss", "git config user.name x; git config user.email x@example.org; git fetch -q; git merge -q origin/agenity/bob 2>&1; cat bob.go"); got != "package bob // done\n" {
		t.Errorf("the lead takes the work of bob: %s", got)
	}
}

// The program of an agent that has just moved ends at once. The next look brings the agent back to its old
// place, however late that look is: meanwhile nobody orders a second container for it.
func TestAnAgentOnTrialGetsNoSecondContainer(t *testing.T) {
	m := newMovers(t)
	m.works("ada", m.clones("ada"))
	m.says("ada", "remember pear", "noted")
	m.signsIn(m.r, "work", "max")
	orders := m.ordered()
	write(t, filepath.Join(m.bin, "breaks"), "")
	m.ahead = 58 * time.Second
	m.looks("its program has ended there", func() bool {
		info := infoOf(m.r, "ada")
		return m.one("ada").spec.Where != "" && (info == nil || info.Exited)
	})
	time.Sleep(2 * time.Second)
	if n := m.ordered() - orders; n != 1 {
		t.Errorf("%d containers were ordered", n)
	}
	m.looks("it is back", m.settled("ada", ""))
	m.says("ada", "what do you know", "ada knows [pear]")
}

// Somebody sets Agenity back to a version that knows no moves, while an agent is on its way. That version
// finds nothing that it takes for a hand-over to the next subscription, so the agent goes on where it is.
func TestAnOlderAgenityFindsNoHandOver(t *testing.T) {
	m := newMovers(t)
	m.works("ada", m.clones("ada"))
	m.says("ada", "remember pear", "noted")
	m.signsIn(m.r, "work", "max")
	room := make(chan struct{})
	m.there.waits = room
	m.look()
	m.r.mu.Lock()
	d := m.r.wantedLocked("ada")
	ordered := d.shift != nil && d.shift.Run != nil
	row, err := m.r.rowLocked(d)
	m.r.mu.Unlock()
	if err != nil || !ordered {
		t.Fatal("no container is ordered", err)
	}
	var saved map[string]json.RawMessage
	if err := json.Unmarshal(row.Spec, &saved); err != nil {
		t.Fatal(err)
	}
	if saved["shift"] != nil || saved["move"] == nil {
		t.Errorf("the row has a hand-over %s and a move %s", saved["shift"], saved["move"])
	}
	if again, err := desiredOf(row); err != nil || again.shift == nil || again.shift.Run == nil || !again.shift.To.moves() {
		t.Errorf("this version does not find it again: %v", err)
	}
	close(room)
	m.looks("it has moved", m.settled("ada", "kubernetes"))
}

// An agent has moved, and its program begins without its conversation: it does not take the one that came
// along, or that one is gone. The agent hears its orders and its last words once, and the person reads it.
func TestAConversationThatBeginsEmpty(t *testing.T) {
	for _, one := range []struct{ name, knows string }{
		{"the program begins a new one", "[]"},
		{"its record is gone", "[]"},
		{"it goes on with it", "[pear]"},
	} {
		t.Run(one.name, func(t *testing.T) {
			m := newMovers(t)
			m.works("ada", m.clones("ada"))
			m.says("ada", "remember pear", "noted")
			m.signsIn(m.r, "work", "max")
			var goOn goOns
			asked := time.Now()
			hooks := WorkHooks{Tell: goOn.tell, Talked: func() []SentMessage {
				return []SentMessage{{ID: "one", From: "operator", To: "ada", Text: "Make the chart blue.", At: asked}}
			}, Told: func(string, string) []SentMessage {
				return []SentMessage{{From: "ada", To: "operator", Text: "It is blue on the first page.", At: asked.Add(time.Millisecond)}}
			}}
			if one.name == "the program begins a new one" {
				write(t, filepath.Join(m.bin, "forgets"), "")
			}
			if one.name == "its record is gone" { // between the change of the row and the start
				m.r.Shutdown(5 * time.Second)
				m.starts(false)
				if _, err := m.r.StartNow(itDoes, "ada", true, false); err != nil {
					t.Fatal(err)
				}
				s, _ := m.r.Get("ada")
				m.shows(s, "bypass permissions on")
				m.looks("the table has it", func() bool { return m.one("ada").spec.Where != "" })
				path, _ := m.r.recordAt(*m.one("ada").took.Moved.Talk)
				if err := os.Remove(path); err != nil {
					t.Fatal(err)
				}
				bring(t, m.r)
			}
			m.r.KeepWork(hooks)
			m.looks("it has moved", m.settled("ada", "kubernetes"))
			empty := one.knows == "[]"
			if empty {
				until(t, "it hears its orders", func() bool { return len(goOn.of("ada")) > 0 })
			}
			m.says("ada", "what do you know", "ada knows "+one.knows)
			time.Sleep(300 * time.Millisecond)
			got := goOn.of("ada")
			if !empty {
				if len(got) != 0 || m.chat("Its conversation") != 0 {
					t.Errorf("it is told %q, and the person reads %q", got, m.heard())
				}
				until(t, "its program says that it goes on", func() bool {
					m.r.mu.Lock()
					defer m.r.mu.Unlock()
					return m.r.wantedLocked("ada").far.heard
				})
				return
			}
			if len(got) != 1 {
				t.Fatalf("it is told %q", got)
			}
			for _, part := range []string{"You have moved", "you know nothing of what you did before", "Make the chart blue.", "It is blue on the first page.", "nothing waits for you", "End your turn"} {
				if !strings.Contains(got[0], part) {
					t.Errorf("nothing says %q: %s", part, got[0])
				}
			}
			if strings.Contains(got[0], "was started again") || strings.Contains(got[0], "Go on where you stopped") {
				t.Errorf("it hears of what was not: %s", got[0])
			}
			const line = "ada runs in a container of its own now. Its conversation did not come along."
			m.looks("the person reads it", func() bool { return m.chat(line) > 0 && m.settled("ada", "kubernetes")() })
			for range 3 {
				m.look()
			}
			if m.chat(line) != 1 {
				t.Errorf("the person reads %q", m.heard())
			}

			// On the way back the record of its container can be missing too.
			m.r.turnEnds(Caller{ID: m.run("ada").agent, Name: "ada"})
			m.container("ada", `mv "$HOME/.claude/projects" "$HOME/away"`)
			if err := m.r.MoveTo("ada", "here"); err != nil {
				t.Fatal(err)
			}
			m.looks("it is back", m.settled("ada", ""))
			if m.chat("ada runs in this installation again. Its conversation did not come along.") != 1 {
				t.Errorf("the person reads %q", m.heard())
			}
			ada := m.one("ada")
			if text := ada.moveText(); !strings.Contains(text, "Make the chart blue.") {
				t.Errorf("its briefing says %s", text)
			}
		})
	}
}

// As long as one row cannot be read nobody knows whose a file is that no other row names.
func TestTheWorkOfAnAgentThatCannotBeReadStays(t *testing.T) {
	m := newMovers(t)
	at := m.r.luggageAt(&luggage{File: "one.tar"})
	if err := os.Mkdir(m.r.luggageDir(), 0o700); err != nil {
		t.Fatal(err)
	}
	write(t, at, "its work")
	unread := func(is bool) {
		m.r.mu.Lock()
		defer m.r.mu.Unlock()
		if delete(m.r.desired, "bob"); is {
			m.r.desired["bob"] = &desired{id: "bob", unread: true}
		}
	}
	for _, is := range []bool{true, false} {
		unread(is)
		m.r.keepsOnly(time.Now().Add(24 * time.Hour))
		if isThere(at) != is {
			t.Errorf("it is there: %v, and a row cannot be read: %v", !is, is)
		}
	}
}
