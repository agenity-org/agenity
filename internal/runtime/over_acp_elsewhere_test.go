package runtime

import (
	"bytes"
	"crypto/ed25519"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/agenity-org/agenity/internal/drive"
	"github.com/agenity-org/agenity/internal/drive/drivetest"
	"github.com/agenity-org/agenity/internal/line"
	"github.com/agenity-org/agenity/internal/persistence"
)

// spokenAfar is a place somewhere else in which OpenCode speaks ACP.
type spokenAfar struct {
	*afar
	r      *Runtime
	before bool // the Agenity is one that spoke with nobody
}

func newSpokenAfar(t *testing.T) *spokenAfar {
	t.Helper()
	a := &spokenAfar{afar: newAfar(t)}
	exe, err := os.Executable()
	ok(t, err)
	was := farProgram
	farProgram = exe
	t.Cleanup(func() { farProgram = was })
	a.starts()
	return a
}

// starts begins an Agenity there.
func (a *spokenAfar) starts() {
	a.t.Helper()
	a.r = a.daemon()
	exe, err := os.Executable()
	ok(a.t, err)
	path := filepath.Join(a.bin, "opencode")
	inTerminal, err := os.ReadFile(path)
	ok(a.t, err)
	write(a.t, path, strings.Replace(string(inTerminal), "#!/bin/sh\n", `#!/bin/sh
[ "$1" = acp ] && { mkdir -p "$HOME/made"; pwd > "$HOME/made/place"; echo $$ >> "$HOME/made/pids"; exec env `+asMadeUp+`=1 `+drivetest.Dir+`="$HOME/made" `+exe+`; }
`, 1))
	a.r.SetVault(&fakeVault{creds: map[string]fakeCred{"k1": {meta: VaultCredMeta{ID: "k1", Provider: "deepseek-api", Label: "mine"}, value: "made-up"}}})
	if !a.before {
		a.r.TalkOverACP(Spoken{Log: a.store.Conversations()})
	}
}

func (a *spokenAfar) bob(repo string) *spoke {
	a.t.Helper()
	_, _, err := a.r.Spawn(SpawnSpec{Name: "bob", AgentSlug: "opencode", Where: "kubernetes", ClaudeTokenID: "k1", RepoURL: repo, StatSheet: AgentStatSheet{ModelTier: "deepseek/deepseek-v4-pro"}})
	ok(a.t, err)
	return a.open()
}

func (a *spokenAfar) open() (o *spoke) {
	a.t.Helper()
	until(a.t, "bob takes messages", func() bool {
		s, _ := a.r.Get("bob")
		if s == nil {
			return false
		}
		if o = a.r.overOf(s.ID); o == nil {
			return false
		}
		select {
		case <-o.ready:
			return a.r.spoken.acp.Now(o.conv).Open
		default:
			return false
		}
	})
	return o
}

func (a *spokenAfar) says(o *spoke, does string) (id string) {
	a.t.Helper()
	id = uuid.NewString()
	over, err := a.r.tells(o.session, drive.Message{ID: id, From: "lead", Text: wholeMessage(id, "lead", "", does), Says: does})
	if ok(a.t, err); !over {
		a.t.Fatal("it is in its terminal")
	}
	return id
}

func (a *spokenAfar) log(o *spoke, kind string) (all []persistence.ConversationEvent) {
	a.t.Helper()
	rows, err := a.store.Conversations().Read(a.t.Context(), string(o.conv), 0, 100000)
	ok(a.t, err)
	return slices.DeleteFunc(rows, func(e persistence.ConversationEvent) bool { return e.Kind != kind })
}

func (a *spokenAfar) ended(o *spoke, id string) {
	a.t.Helper()
	until(a.t, "the turn of "+id+" is over", func() bool {
		return slices.ContainsFunc(a.log(o, drive.TurnEnded), func(e persistence.ConversationEvent) bool { return e.Turn == id })
	})
}

// got are the messages as its program has got them.
func (a *spokenAfar) got() (all []string) {
	files, _ := filepath.Glob(filepath.Join(farHome, "made", "*.kept"))
	for _, f := range files {
		for _, k := range drivetest.KeptBy(f) {
			if k.Kind == "user" {
				all = append(all, k.Text)
			}
		}
	}
	return all
}

func (a *spokenAfar) kept(name string) string {
	a.t.Helper()
	b, err := os.ReadFile(filepath.Join(farHome, "made", name))
	ok(a.t, err)
	return strings.TrimSpace(string(b))
}

func (a *spokenAfar) nothingTyped() {
	a.t.Helper()
	if b, err := os.ReadFile(filepath.Join(a.bin, "heard")); err == nil {
		a.t.Errorf("something was typed for it: %s", b)
	}
}

// An agent on another computer is spoken with as one here. Agenity ends in the middle of its turn: it works on there, and the
// next Agenity has all that it said meanwhile, and disturbs nobody.
func TestASpokenAgentOnAnotherComputer(t *testing.T) {
	a := newSpokenAfar(t)
	o := a.bob(a.git)
	if got, err := filepath.EvalSymlinks(farFolder); err != nil || a.kept("place") != got {
		t.Errorf("it works in %s, and its repository lies in %s", a.kept("place"), got)
	}
	first := a.says(o, "say 3\ntool c1\nwait 2s\nsay 6")
	until(t, "it has called its tool", func() bool { return len(a.log(o, drive.ToolEnded)) == 1 })
	a.r.Shutdown(5 * time.Second)
	a.starts()
	comeBack(t, a.r, 1)
	now := a.open()
	if now.conv != o.conv {
		t.Error("the conversation is another one")
	}
	a.ended(now, first)
	second := a.says(now, "say 2")
	a.ended(now, second)
	if got := a.got(); len(got) != 2 {
		t.Errorf("it was told %d things, and there were 2: %q", len(got), got)
	}
	if n := len(strings.Fields(a.kept("pids"))); n != 1 || len(a.there.orders) != 1 {
		t.Errorf("its program was started %d times, in %d containers", n, len(a.there.orders))
	}
	if began, over := len(a.log(now, drive.ToolBegan)), len(a.log(now, drive.TurnEnded)); began != 1 || over != 2 {
		var all strings.Builder
		rows, _ := a.store.Conversations().Read(t.Context(), string(now.conv), 0, 100000)
		for _, e := range rows {
			fmt.Fprintf(&all, "%d %s %s about=%s turn=%s %.40q %.200s\n", e.N, e.At.Format("05.000"), e.Kind, e.About, e.Turn, e.Text, e.Data)
		}
		t.Errorf("the log has %d calls and %d turns:\n%s", began, over, all.String())
	}
	has(t, "who looks into its terminal", string(now.sess.RingSnapshot()), "wörd5", "Agenity is back")
	a.nothingTyped()
}

// The line breaks in the middle of a turn. What is said to it meanwhile waits here.
func TestTheLineOfASpokenAgentBreaks(t *testing.T) {
	a := newSpokenAfar(t)
	o := a.bob("")
	first := a.says(o, "say 3\nwait 2s\nsay 6")
	until(t, "it speaks", func() bool { return len(a.log(o, drive.Said)) > 0 })
	real := a.host.Load()
	other, err := line.NewHost(ed25519.NewKeyFromSeed(bytes.Repeat([]byte{8}, 32)))
	ok(t, err)
	defer other.Close()
	a.host.Store(other)
	conn, err := real.Await(t.Context(), a.r.farOf(o.session).ID)
	ok(t, err)
	_ = conn.Close()
	until(t, "the page says that it is away", func() bool { return farStateOf(a.r, "bob").State == "away" })
	second := a.says(o, "say 2")
	a.host.Store(real)
	a.ended(o, first)
	until(t, "it has read the second one", func() bool { return strings.Contains(strings.Join(a.got(), "\n"), second) })
	until(t, "it is done", func() bool { return !o.works() })
	all := strings.Join(a.got(), "\n")
	if strings.Count(all, first) != 1 || strings.Count(all, second) != 1 || len(a.log(o, drive.Noted)) > 0 {
		t.Errorf("it was told %q, and the log has %v", all, a.log(o, drive.Noted))
	}
	a.nothingTyped()
}

// In a container from an older image Agenity does not know how to speak with a program: the agent works in its terminal there.
func TestAnOlderImageElsewhere(t *testing.T) {
	a := newSpokenAfar(t)
	farProgram = filepath.Join(a.bin, "older")
	write(t, farProgram, "#!/bin/sh\necho 'Error: unknown command \"speak-acp\" for \"chepherd\"' >&2\nexit 1\n")
	ok(t, os.Chmod(farProgram, 0o755))
	_, _, err := a.r.Spawn(SpawnSpec{Name: "bob", AgentSlug: "opencode", Where: "kubernetes", ClaudeTokenID: "k1", StatSheet: AgentStatSheet{ModelTier: "deepseek/deepseek-v4-pro"}})
	ok(t, err)
	until(t, "it is there in its terminal", func() bool {
		s, _ := a.r.Get("bob")
		return s != nil && a.r.overOf(s.ID) == nil && strings.Contains(string(s.RingSnapshot()), "I am bob")
	})
}

// An agent that works in its terminal there goes on in it when Agenity is updated to one that speaks with such a program.
func TestWhoWorksInItsTerminalElsewhereStaysThere(t *testing.T) {
	a := newSpokenAfar(t)
	a.before = true
	a.starts()
	_, _, err := a.r.Spawn(SpawnSpec{Name: "bob", AgentSlug: "opencode", Where: "kubernetes", ClaudeTokenID: "k1", StatSheet: AgentStatSheet{ModelTier: "deepseek/deepseek-v4-pro"}})
	ok(t, err)
	says := func(what string) func() bool {
		return func() bool {
			s, _ := a.r.Get("bob")
			return s != nil && strings.Contains(string(s.RingSnapshot()), what)
		}
	}
	until(t, "it is there in its terminal", says("I am bob"))
	a.r.Shutdown(5 * time.Second)
	a.before = false
	a.starts()
	comeBack(t, a.r, 1)
	until(t, "its terminal is there again", says("I am bob"))
	s, _ := a.r.Get("bob")
	if a.r.overOf(s.ID) != nil {
		t.Fatal("it is spoken with, and its program hears nothing of that")
	}
	_, err = s.Inject([]byte("go on\r"))
	ok(t, err)
	until(t, "it hears what is typed", says("heard: go on"))
	if len(a.there.orders) != 1 {
		t.Errorf("there were %d containers", len(a.there.orders))
	}
}

// What is typed before its program is there goes to the script that fetches the repository, and would stand on the screen.
func TestNobodyIsAskedBeforeItBegins(t *testing.T) {
	a := newSpokenAfar(t)
	real, err := exec.LookPath("git")
	ok(t, err)
	write(t, filepath.Join(a.bin, "git"), "#!/bin/sh\n[ \"$1\" = clone ] && sleep 5\nexec "+real+" \"$@\"\n")
	ok(t, os.Chmod(filepath.Join(a.bin, "git"), 0o755))
	t.Setenv("PATH", a.bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	o := a.bob(a.git)
	first := a.says(o, "say 2")
	a.ended(o, first)
	seen := string(o.sess.RingSnapshot())
	if has(t, "its terminal", seen, "Cloning into"); strings.Contains(seen, "who ") {
		t.Errorf("a question for the carrier stands in it: %q", seen)
	}
	a.nothingTyped()
}
