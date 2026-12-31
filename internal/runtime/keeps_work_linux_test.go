package runtime

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// apart is an agent that works in a container of its own.
func (m *movers) apart(name string) {
	m.t.Helper()
	m.works(name, m.clones(name))
	m.says(name, "remember pear", "noted")
	m.signsIn(m.r, "work", "max")
	m.looks("it has moved", m.settled(name, "kubernetes"))
}

// half is work of each kind that lies only in a container, halfSays asks for it there, and halfIs is the answer.
const (
	half = `git config user.name x; git config user.email x@example.org
echo 'package base' > base.go; echo gone > old.go; git add base.go old.go; git commit -qm 'a commit that nobody has sent'
printf 'node_modules/\n.env\ndata/\n' > .gitignore; git add .gitignore
echo '// changed' >> base.go; rm old.go; echo 'package late' > late.go; echo 'A=b' > .env
mkdir -p data node_modules/one; echo rows > data/rows; echo x > node_modules/one/x`
	halfSays = `git log -1 --format=%s; git status --porcelain=v1; tail -n 1 base.go; cat late.go .env data/rows; ls -d node_modules 2>/dev/null; true`
	halfIs   = "a commit that nobody has sent\nA  .gitignore\n M base.go\n D old.go\n?? late.go\n// changed\npackage late\nA=b\nrows\n"
)

// notAtTheServer says that nothing of half is there that is in no commit.
func (m *movers) notAtTheServer() {
	m.t.Helper()
	names := m.git1(m.bare, "log", "--all", "--name-only", "--format=")
	for _, name := range []string{"late.go", ".env", "data/rows", ".gitignore"} {
		if slices.Contains(strings.Split(names, "\n"), name) {
			m.t.Errorf("%s is at the Git server", name)
		}
	}
}

func (m *movers) away() (back func()) {
	m.t.Helper()
	if err := os.Rename(m.bare, m.bare+"-away"); err != nil {
		m.t.Fatal(err)
	}
	return func() {
		m.t.Helper()
		if err := os.Rename(m.bare+"-away", m.bare); err != nil {
			m.t.Fatal(err)
		}
	}
}

// runs waits until an agent runs in a container, another one than was.
func (m *movers) again(name, was string) {
	m.t.Helper()
	until(m.t, name+" runs in a new container", func() bool { is := m.run(name); return is.id != "" && is.id != was })
	m.gone(was)
}

func (m *movers) gone(run string) {
	m.t.Helper()
	until(m.t, "its last container is gone", func() bool { return !slices.Contains(m.there.runs(), "at-"+run) })
}

// What a container has ends with it. Whatever a person does with an agent in one, its files are there after that
// as they were, also those in no commit, and the same agent goes on with its conversation.
func TestItsFilesStay(t *testing.T) {
	person := Doer{Actor: "ann"}
	for _, one := range []struct {
		name, knows string
		does        func(m *movers)
	}{
		{"stop and start", "[pear plum]", func(m *movers) {
			if err := m.r.StopAndKeep(person, "ada"); err != nil {
				m.t.Error(err)
			}
			if left := m.there.runs(); len(left) != 0 {
				m.t.Errorf("after the stop %q runs", left)
			}
			if _, err := m.r.StartNow(person, "ada", true, false); err != nil {
				m.t.Error(err)
			}
		}},
		{"an update between stop and start", "[pear plum]", func(m *movers) {
			if err := m.r.StopAndKeep(person, "ada"); err != nil {
				m.t.Error(err)
			}
			m.r.Shutdown(5 * time.Second)
			m.starts(true)
			m.r.keepsOnly(time.Now().Add(24 * time.Hour))
			if _, err := m.r.StartNow(person, "ada", true, false); err != nil {
				m.t.Error(err)
			}
		}},
		{"restart", "[pear plum]", func(m *movers) {
			if _, err := m.r.Restart(person, "ada"); err != nil {
				m.t.Error(err)
			}
		}},
		{"start fresh", "[]", func(m *movers) {
			if _, err := m.r.StartFresh("ada"); err != nil {
				m.t.Error(err)
			}
		}},
		{"its program ends by itself", "[pear plum]", func(m *movers) {
			types(m.t, m.r, "ada", "/exit")
			until(m.t, "it is stopped", func() bool { return m.one("ada").state == stateStopped && len(m.there.runs()) == 0 })
			if _, err := m.r.StartNow(person, "ada", true, false); err != nil {
				m.t.Error(err)
			}
		}},
		{"its subscription is taken back", "[pear plum]", func(m *movers) {
			if err := m.r.leavesAccount("ada"); err != nil {
				m.t.Error(err)
			}
		}},
		{"Agenity ends in the middle of a stop", "[pear plum]", func(m *movers) {
			m.r.mu.Lock()
			d := m.r.wantedLocked("ada")
			d.stopped = true
			err := m.r.saveLocked(d)
			m.r.mu.Unlock()
			if err != nil {
				m.t.Error(err)
			}
			m.r.Shutdown(5 * time.Second)
			m.starts(true)
			until(m.t, "its container ends", func() bool { return len(m.there.runs()) == 0 })
			if d := m.one("ada"); !d.stopped || d.far != nil {
				m.t.Errorf("it is %s", d.state)
			}
			if _, err := m.r.StartNow(person, "ada", true, false); err != nil {
				m.t.Error(err)
			}
		}},
	} {
		t.Run(one.name, func(t *testing.T) {
			m := newMovers(t)
			m.apart("ada")
			m.says("ada", "remember plum", "noted")
			m.container("ada", half)
			was := m.run("ada").id
			for n := range 2 { // what came along once is not gone the next time
				one.does(m)
				m.again("ada", was)
				// It has read nothing yet, so it reads both times what it has to make again.
				if got := m.container("ada", `cat "$HOME/.claude/CLAUDE.md"`); !strings.Contains(got, "- `node_modules/`") {
					t.Errorf("after time %d nothing says that node_modules is not there: %s", n+1, got)
				}
				if got := m.container("ada", halfSays); got != halfIs {
					t.Fatalf("its files are\n%s\nand were\n%s", got, halfIs)
				}
				was = m.run("ada").id
			}
			m.says("ada", "what do you know", "ada knows "+one.knows)
			m.notAtTheServer()
			left, _ := os.ReadDir(m.r.luggageDir())
			for _, e := range left {
				if is, err := e.Info(); err != nil || is.Mode().Perm() != 0o600 {
					t.Errorf("%s is %v %v", e.Name(), is.Mode(), err)
				}
			}
			if len(left) > 2 {
				t.Errorf("%d files are kept", len(left))
			}
		})
	}
}

// Where it cannot be saved nothing ends, and the person decides. A delete says before what it ends.
func TestNothingEndsThatCannotBeSaved(t *testing.T) {
	m := newMovers(t)
	m.apart("ada")
	m.container("ada", half)
	person, run := Doer{Actor: "ann"}, m.run("ada").id
	back := m.away()
	stays := func(does string, err error) {
		t.Helper()
		not := (*NotKept)(nil)
		if !errors.As(err, &not) || not.Ended || !strings.Contains(err.Error(), "ada goes on, because its work could not be saved") {
			t.Errorf("%s: %v", does, err)
		}
		if is := m.run("ada"); is.id != run {
			t.Fatalf("after %s it runs in %q", does, is.id)
		} else if got := m.container("ada", halfSays); got != halfIs+"node_modules\n" {
			t.Fatalf("after %s its files are\n%s", does, got)
		}
	}
	stays("a stop", m.r.StopAndKeep(person, "ada"))
	_, err := m.r.Restart(person, "ada")
	stays("a restart", err)
	_, err = m.r.StartNow(person, "ada", false, false)
	stays("a new start", err)
	stays("a delete", m.r.StopFor(person, "ada"))
	if err := m.r.leavesAccount("ada"); err != nil {
		t.Error(err)
	}
	if n := m.chat("Agenity tries again by itself"); n != 1 || m.run("ada").id != run {
		t.Errorf("it is in %q, and the person has read %q", m.run("ada").id, m.heard())
	}
	m.says("ada", "remember plum", "noted")

	if err := m.r.StopNow(person, "ada", true); err != nil {
		t.Error(err)
	}
	m.gone(run)
	back()
	if _, err := m.r.StartNow(person, "ada", true, false); err != nil {
		t.Fatal(err)
	}
	m.again("ada", run)

	m.container("ada", half+"\ngit branch idea $(git commit-tree HEAD^{tree} -p HEAD -m idea)")
	run = m.run("ada").id
	err = m.r.StopFor(person, "ada")
	if not := (*NotKept)(nil); !errors.As(err, &not) || !slices.Equal(not.Lies, []string{"base.go", "old.go", ".gitignore", "late.go", ".env", "data/", "the branch idea"}) {
		t.Errorf("before a delete one reads %v", err)
	}
	if err := m.r.StopAndKeep(person, "ada"); err != nil {
		t.Error(err)
	}
	if err := m.r.StopFor(person, "ada"); !errors.As(err, new(*NotKept)) || !strings.Contains(err.Error(), "late.go") {
		t.Errorf("before a delete of a stopped one one reads %v", err)
	}
	if err := m.r.RemoveNow(person, "ada", true); err != nil {
		t.Error(err)
	}
	if left, _ := os.ReadDir(m.r.luggageDir()); len(left) != 0 || infoOf(m.r, "ada") != nil {
		t.Errorf("after the delete %d files are there", len(left))
	}
	m.notAtTheServer()
}

// A move does not work, and the agent goes on in its old place while its container is still saved, which takes minutes. Then
// nothing of it is missing, and nobody reads that it does not run and that Agenity goes on trying.
func TestASaveThatTheAgentHasLeftBehindIsNoTrouble(t *testing.T) {
	m := newMovers(t)
	m.apart("ada")
	m.container("ada", half)
	waits, slow := filepath.Join(t.TempDir(), "waits"), filepath.Join(t.TempDir(), "slow")
	write(t, slow, "")
	hook := filepath.Join(m.bare, "hooks", "pre-receive")
	write(t, hook, "#!/bin/sh\ntouch '"+waits+"'\nwhile [ -e '"+slow+"' ]; do sleep 0.05; done\n")
	if err := os.Chmod(hook, 0o755); err != nil {
		t.Fatal(err)
	}
	has := func(run *farRun) (was *farRun) {
		m.r.mu.Lock()
		defer m.r.mu.Unlock()
		d := m.r.wantedLocked("ada")
		was, d.far = d.far, run
		return was
	}
	run, kept := has(nil), m.one("ada").moves.Kept
	has(run)
	saved := make(chan error, 1)
	go func() { saved <- m.r.keepsLast(run) }()
	until(t, "its commit is on the way", func() bool { _, err := os.Stat(waits); return err == nil })
	has(nil) // as when it goes back
	if err := os.Remove(slow); err != nil {
		t.Fatal(err)
	}
	if err := <-saved; err != nil {
		t.Errorf("the person reads: %v", err)
	}
	if now := m.one("ada").moves.Kept; now != kept {
		t.Errorf("its row names what was saved for somebody else: %+v", now)
	}
	has(run)
}

// The program of an agent ends by itself while the Git server is away. Its container waits for it, also when the
// person starts the agent meanwhile or Agenity begins again.
func TestAContainerWaitsForTheGitServer(t *testing.T) {
	m := newMovers(t)
	m.apart("ada")
	m.container("ada", half)
	run := m.run("ada").id
	m.r.far.pace.away = 200 * time.Millisecond
	back := m.away()
	types(t, m.r, "ada", "/exit")
	until(t, "the person reads that it waits", func() bool { return m.chat("its container stays, because its work could not be saved") == 1 })
	if _, err := m.r.StartNow(Doer{Actor: "ann"}, "ada", true, false); !errors.As(err, new(*NotKept)) {
		t.Errorf("a start says %v", err)
	}
	m.r.Shutdown(5 * time.Second)
	m.starts(true)
	time.Sleep(time.Second)
	if !slices.Contains(m.there.runs(), "at-"+run) {
		t.Fatal("its container is gone")
	}
	back()
	m.again("ada", run)
	if got := m.container("ada", halfSays); got != halfIs {
		t.Errorf("its files are\n%s", got)
	}
	m.says("ada", "what do you know", "ada knows [pear]")
}

// One without a repository has its files nowhere but there.
func TestTheFilesOfAnAgentWithoutARepository(t *testing.T) {
	m := newMovers(t)
	m.signsIn(m.r, "work", "max")
	_, s, err := m.r.Spawn(SpawnSpec{Name: "ada", AgentSlug: "claude-code", Where: "kubernetes", ClaudeTokenID: "work", ByPerson: true})
	if err != nil {
		t.Fatal(err)
	}
	m.shows(s, "bypass permissions on")
	person := Doer{Actor: "ann"}
	if err := m.r.mayGo(m.r.desired[infoOf(m.r, "ada").AgentID]); err != nil {
		t.Errorf("before it has made anything a delete says %v", err)
	}
	m.says("ada", "remember pear", "noted")
	m.container("ada", `mkdir -p site/node_modules/one own; echo x > site/node_modules/one/x; echo page > site/index.html; echo A=b > site/.env
cd own; git init -q; echo mine > mine; git add mine; git -c user.name=x -c user.email=x@example.org commit -qm mine; echo late >> mine`)
	for range 2 {
		run := m.run("ada").id
		if _, err := m.r.Restart(person, "ada"); err != nil {
			t.Fatal(err)
		}
		m.again("ada", run)
		if got := m.container("ada", "cat site/index.html site/.env; ls -A site; git -C own log --format=%s; git -C own status --porcelain"); got != "page\nA=b\n.env\nindex.html\nmine\n M mine\n" {
			t.Errorf("its files are %s", got)
		}
	}
	m.says("ada", "what do you know", "ada knows [pear]")
	err = m.r.StopFor(person, "ada")
	if not := (*NotKept)(nil); !errors.As(err, &not) || !slices.Contains(not.Lies, "site/index.html") || slices.ContainsFunc(not.Lies, func(name string) bool { return strings.Contains(name, ".git/") }) {
		t.Errorf("before a delete one reads %v", err)
	}
}

// A person lets an agent in a container go on with the program of another maker. Its files go along, with the note.
// When the new one does not start, the agent goes on as it was, with its conversation.
func TestAHandOverInAContainer(t *testing.T) {
	for _, works := range []bool{true, false} {
		t.Run(map[bool]string{true: "it works", false: "it does not start"}[works], func(t *testing.T) {
			m := newMovers(t)
			m.r.SetVault(&fakeVault{creds: map[string]fakeCred{"k1": {meta: VaultCredMeta{ID: "k1", Provider: "deepseek-api", Label: "mine"}, value: "the-key-of-the-maker"}}})
			program := strings.NewReplacer("BIN", m.bin, "echo '┃ Build · '", "printf '┃ Build · DeepSeek V4 Pro\\n'").Replace(theProgram)
			if !works {
				program = "#!/bin/sh\n[ ! -e late.go ] || echo x > made-by-another; echo 'a fault'; exit 7\n"
			}
			m.program("opencode", program)
			m.apart("ada")
			m.container("ada", half)
			if works { // the next one has a conversation of its own, so nobody waits for one that is too long
				m.container("ada", tooLongTalk)
			}
			was := m.one("ada")
			run := m.run("ada").id
			var to Onto
			options, err := m.r.ContinueOptions("ada")
			for _, o := range options.Options {
				if o.Program == "opencode" {
					to = o.Onto
				}
			}
			if err != nil || to.Program == "" {
				t.Fatal(options, err)
			}
			if err := m.r.ContinueWith("ada", to, false); err != nil {
				t.Fatal(err)
			}
			m.look()
			if s, _ := m.r.Get("ada"); s != nil {
				m.shows(s, "your folder go along as they are then")
			}
			if err := m.r.HandOver(Caller{ID: was.id, Name: "ada"}, "The file late.go is new. Next: test it."); err != nil {
				t.Fatal(err)
			}
			if works {
				m.looks("the next one works there", func() bool { is := m.run("ada"); return is.id != "" && is.id != run && is.agent != was.id })
				m.gone(run)
				if got := m.container("ada", halfSays); got != halfIs {
					t.Errorf("its files are\n%s", got)
				}
				if got := m.container("ada", `cat $(grep -rl "Next: test it" "$HOME" | head -n 1)`); !strings.Contains(got, "node_modules/") {
					t.Errorf("it reads %s", got)
				}
				return
			}
			m.looks("it goes on as before", func() bool {
				is, d := m.run("ada"), m.one("ada")
				return is.id != "" && is.id != run && d.runsOnto() == was.runsOnto() && d.chosen == nil
			})
			if got := m.container("ada", halfSays); got != strings.Replace(halfIs, "?? late.go\n", "?? late.go\n?? made-by-another\n", 1) {
				t.Errorf("its files are\n%s", got)
			}
			m.says("ada", "what do you know", "ada knows [pear]")
		})
	}
}

// tooLongTalk makes the conversation of Claude Code longer than one that can go along.
const tooLongTalk = `for f in "$HOME"/.claude/projects/*/*.jsonl; do truncate -s 70M "$f"; done`

// What cannot be saved is lost once somebody has said so. All else is there as after any other end, and nobody goes on
// with a conversation from before that work.
func TestWhatIsLostIsOnlyWhatCannotBeSaved(t *testing.T) {
	person := Doer{Actor: "ann"}
	tooLong := func(m *movers, err error, words string) {
		m.t.Helper()
		if !errors.As(err, new(*NotKept)) || !strings.Contains(err.Error(), "its conversation is longer than the 64 MB that Agenity takes along") || !strings.Contains(err.Error(), words) {
			m.t.Errorf("one reads %v", err)
		}
	}
	for _, one := range []struct {
		name, files string
		does        func(m *movers)
	}{
		{"its conversation is too long", halfIs, func(m *movers) {
			m.container("ada", tooLongTalk)
			run := m.run("ada").id
			tooLong(m, m.r.StopAndKeep(person, "ada"), "ada goes on")
			if is := m.run("ada").id; is != run {
				m.t.Fatalf("it runs in %q", is)
			}
			if err := m.r.StopNow(person, "ada", true); err != nil {
				m.t.Error(err)
			}
			if _, err := m.r.StartNow(person, "ada", true, false); err != nil {
				m.t.Error(err)
			}
		}},
		{"its program ends with one that is too long", halfIs, func(m *movers) {
			m.container("ada", tooLongTalk)
			types(m.t, m.r, "ada", "/exit")
			until(m.t, "its container waits for a person", func() bool { return m.chat("does not run any more, and its container stays") == 1 })
			_, err := m.r.StartNow(person, "ada", true, false)
			tooLong(m, err, "start it anyway")
			until(m.t, "it starts anyway", func() bool { // Agenity itself can be at it in this moment
				_, err := m.r.StartNow(person, "ada", true, true)
				if err != nil && !errors.Is(err, ErrBusy) {
					m.t.Fatal(err)
				}
				return err == nil
			})
		}},
		{"its subscription is taken back, and its conversation is too long", halfIs, func(m *movers) {
			m.container("ada", tooLongTalk)
			if err := m.r.leavesAccount("ada"); err != nil {
				m.t.Error(err)
			}
		}},
		{"nothing can be saved", "", func(m *movers) {
			was := m.run("ada").id
			if _, err := m.r.Restart(person, "ada"); err != nil {
				m.t.Error(err)
			}
			m.again("ada", was)
			m.r.getsMessage(infoOf(m.r, "ada").ID, "ann", "remember plum")
			m.says("ada", "remember plum", "noted")
			back := m.away()
			if err := m.r.StopNow(person, "ada", true); err != nil {
				m.t.Error(err)
			}
			back()
			if _, err := m.r.StartNow(person, "ada", true, false); err != nil {
				m.t.Error(err)
			}
		}},
	} {
		t.Run(one.name, func(t *testing.T) {
			m := newMovers(t)
			m.apart("ada")
			m.container("ada", half)
			was := m.run("ada").id
			one.does(m)
			m.again("ada", was)
			m.says("ada", "what do you know", "ada knows []")
			if got := m.container("ada", halfSays); one.files != "" && got != one.files {
				t.Errorf("its files are\n%s", got)
			}
		})
	}
}

// A container goes away by itself, and what its agent did since the last start is gone with it. The next one does
// not go on with the conversation of before that: it would do all of that once more.
func TestAConversationFromBeforeTheWorkIsNotGoneOnWith(t *testing.T) {
	for _, worked := range []bool{true, false} {
		t.Run(map[bool]string{true: "it had worked", false: "nobody had said anything"}[worked], func(t *testing.T) {
			m := newMovers(t)
			m.apart("ada")
			m.container("ada", "echo 'package late' > late.go")
			run := m.run("ada").id
			if _, err := m.r.Restart(Doer{Actor: "ann"}, "ada"); err != nil {
				t.Fatal(err)
			}
			m.again("ada", run)
			knows := "[pear]"
			if worked {
				knows = "[]"
				m.r.getsMessage(infoOf(m.r, "ada").ID, "ann", "remember plum")
				m.says("ada", "remember plum", "noted")
			}
			is := m.run("ada")
			m.there.usesUp(is.at)
			m.again("ada", is.id)
			m.says("ada", "what do you know", "ada knows "+knows)
			if got := m.container("ada", "cat late.go"); got != "package late\n" {
				t.Errorf("its file is %s", got)
			}
		})
	}
}
