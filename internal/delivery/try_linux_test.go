package delivery

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/kits"
	"github.com/agenity-org/agenity/internal/kits/kitstest"
)

// hand is the way out of the folder of an agent for these tests: the script that the runtime runs there (internal/runtime/changes.sh), run
// here in the clone. runtime.HandsIn reads what it says, and has its own tests.
type hand struct {
	b     *bench
	mu    sync.Mutex
	away  map[string]bool // agents that are not there any more
	kb    []int           // so much each has handed in
	used  map[string]time.Duration
	named map[string]string // another name than at first, by the ID
	clone map[string]string // where another one than ben works
	slow  time.Duration
	went  []string // how each try went
}

func (h *hand) Known(agent string) string {
	h.mu.Lock()
	defer h.mu.Unlock()
	for id, name := range h.named {
		if name == agent {
			return id
		}
	}
	if h.away[agent] {
		return ""
	}
	return "id-" + agent
}

func (h *hand) Goes(id string) (string, string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	name := cmp.Or(h.named[id], strings.TrimPrefix(id, "id-"))
	if h.away[name] {
		return "", ""
	}
	return name, id
}

func (h *hand) Used(agent string, _ int, took time.Duration, how string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.used[agent] += took
	h.went = append(h.went, how)
}

func (h *hand) HandsIn(ctx context.Context, agent string, known []string, most int, out io.Writer) (is Handed, err error) {
	h.mu.Lock()
	dir := h.clone[agent]
	h.mu.Unlock()
	if dir == "" {
		dir = h.b.clone
	}
	cmd := exec.CommandContext(ctx, "sh", filepath.Join(sources(h.b.t), "..", "runtime", "changes.sh"), "try", "")
	cmd.Dir, cmd.Stdin = dir, strings.NewReader(strconv.Itoa(most)+"\n"+strings.Join(append(slices.Clone(known), ""), "\n"))
	said, err := cmd.Output()
	if err != nil {
		return is, err
	}
	in := bufio.NewReader(bytes.NewReader(said))
	for {
		line, err := in.ReadString('\n')
		if err != nil {
			break
		}
		if line == "tar 0 0\n" {
			_, err := io.Copy(out, in)
			return is, err
		}
		var name string
		var sent, size int
		if _, err := fmt.Sscanf(line, "%s %d %d", &name, &sent, &size); err != nil {
			return is, fmt.Errorf("%q: %w", line, err)
		}
		text := make([]byte, sent)
		if _, err := io.ReadFull(in, text); err != nil {
			return is, err
		}
		switch name {
		case "error":
			return is, errors.New(string(text))
		case "at":
			is.Folder = strings.TrimPrefix(string(text), "/")
		case "left":
			is.Left = strings.Split(strings.TrimSuffix(string(text), "\x00"), "\x00")
		case "facts":
			for line := range strings.Lines(string(text)) {
				word, value, _ := strings.Cut(strings.TrimSpace(line), " ")
				switch word {
				case "try":
					is.Commit = value
				case "onto":
					is.Onto = append(is.Onto, value)
				case "root":
					is.Roots = append(is.Roots, value)
				case "kb":
					is.KB, _ = strconv.Atoi(value)
				}
			}
			h.mu.Lock()
			h.kb = append(h.kb, is.KB)
			h.mu.Unlock()
		}
	}
	return is, errors.New("too much for one try")
}

// sources is the folder of this package, also after a test has gone elsewhere.
var sources = func() func(t *testing.T) string {
	dir, err := os.Getwd()
	return func(t *testing.T) string {
		if err != nil {
			t.Fatal(err)
		}
		return dir
	}
}()

// tries is a bench whose agents can try something.
func newTries(t *testing.T) (*bench, *hand, engine) {
	t.Helper()
	b := newBench(t)
	// "mise exec -- <command>", as the real one has it.
	text := "#!/bin/sh\ncase $1 in install) [ ! -f tasks/install ] || exec sh tasks/install ;; run) exec sh \"tasks/$2\" ;; exec) shift 2; exec \"$@\" ;; esac\n"
	if err := os.WriteFile(b.mise, []byte(text), 0o755); err != nil {
		t.Fatal(err)
	}
	e := b.boxed()
	b.hands = &hand{b: b, away: map[string]bool{}, used: map[string]time.Duration{}, named: map[string]string{}, clone: map[string]string{}}
	return b, b.hands, e
}

// lies puts files into the folder of the agent, without a commit.
func (b *bench) lies(files map[string]string) {
	b.t.Helper()
	put(b.t, b.clone, files)
}

func (b *bench) tries(command string) Try {
	b.t.Helper()
	one, err := b.rounds.Try(b.t.Context(), Order{Agent: "ben", Repo: b.repo, Command: command})
	if err != nil {
		b.t.Fatal(err)
	}
	return one
}

// comes waits until a try is over, without reading it for the agent.
func (b *bench) comes(id string, states ...string) Try {
	b.t.Helper()
	var last Try
	for end := time.Now().Add(4 * time.Minute); time.Now().Before(end); { // one of 4 seconds has taken 70 on a full computer
		b.rounds.mu.Lock()
		for _, one := range b.rounds.kept.Tries {
			if one.ID == id {
				last = b.rounds.shownLocked(one)
			}
		}
		b.rounds.mu.Unlock()
		if len(states) == 0 && last.over() || slices.Contains(states, last.State) {
			return last
		}
		time.Sleep(10 * time.Millisecond)
	}
	b.t.Fatalf("try %s does not come so far: %+v", id, last)
	return last
}

// waitsBecause waits until a try waits for this, and it may not begin before.
func (b *bench) waitsBecause(id, why string) {
	b.t.Helper()
	var one Try
	for range 3000 {
		if one = b.comes(id, Waits, Runs, Ended); one.State != Waits {
			b.t.Fatalf("it did not wait: %+v", one)
		}
		if one.Waiting != nil && one.Waiting.Why == why {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	b.t.Fatalf("it waits for %+v", one.Waiting)
}

// exits is comes for one that ends by itself.
func (b *bench) exits(id string, code int) Try {
	b.t.Helper()
	one := b.comes(id)
	if one.State != Ended || one.Code == nil || *one.Code != code {
		b.t.Fatalf("it is %+v and has not ended with %d:\n%s", one, code, b.wrote(id))
	}
	return one
}

func (b *bench) wrote(id string) string {
	b.t.Helper()
	text, err := b.rounds.Output("ben", id)
	if err != nil {
		b.t.Fatal(err)
	}
	return text
}

// hears waits until the agent was told of a try, and returns what.
func (b *bench) hears(agent, id string) string {
	b.t.Helper()
	for range 1000 {
		for _, text := range b.agents.heard(agent) {
			if strings.HasPrefix(text, "Your try "+id+" of ") {
				return text
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	b.t.Fatalf("%s does not hear of %s: %q", agent, id, b.agents.heard(agent))
	return ""
}

// An agent runs a command on what lies in its folder, commits or not, and hears once what came out. The second time only what has changed
// goes into the same box, and what git leaves out is still there.
func TestAnAgentTriesACommand(t *testing.T) {
	kitstest.Needs(t, kits.Starts)
	b, hand, engine := newTries(t)
	b.push("main", "more", map[string]string{".gitignore": "cache/\nout/\n", "sub/keep.txt": "keep\n", "tasks/setup": "mkdir -p out; echo x >>out/setups\n"})
	b.run()
	gitIn(t, b.clone, "checkout", "-qb", "feat/7-basket")
	put(t, b.clone, map[string]string{"in-a-commit.txt": "1\n"})
	gitIn(t, b.clone, "add", ".")
	gitIn(t, b.clone, "commit", "-qm", "not pushed")
	b.lies(map[string]string{"main.go": "say Hello\nand more\n", "new.txt": "in no commit\n", ".env": "KEY=1\n"})
	if err := os.Remove(filepath.Join(b.clone, "sub", "keep.txt")); err != nil {
		t.Fatal(err)
	}

	oldest := strings.Fields(gitIn(t, b.clone, "rev-list", "--reverse", "HEAD"))[0]
	one := b.tries("git cat-file -e " + oldest + ` 2>/dev/null && echo CARRIED; cat main.go new.txt in-a-commit.txt; ls -a; ls sub 2>&1
git log --format=%s | cat; git diff --exit-code && echo CLEAN; git rev-parse --abbrev-ref origin/HEAD; git diff --stat origin/main...HEAD | tail -1
mkdir -p cache; echo made >cache/x; echo FORMATTED >main.go; echo left >litter.txt; set -o pipefail; false | true || exit 3`)
	if one.State != Waits || !slices.Equal(one.Left, []string{".env"}) {
		t.Errorf("the answer is %+v", one)
	}
	done := b.exits(one.ID, 3)
	out := b.wrote(one.ID)
	for _, want := range []string{"and more\n", "in no commit\n", "What is in no commit yet\nnot pushed\nmore\n", "CLEAN\n", "origin/main\n", "4 files changed"} {
		if !strings.Contains(out, want) {
			t.Errorf("%q is not in what it wrote:\n%s", want, out)
		}
	}
	if strings.Contains(out, ".env") || strings.Contains(out, "keep.txt") || strings.Contains(out, "begin (#1)") || strings.Contains(out, "\nCARRIED\n") {
		t.Errorf("a key, a file that was removed, or what is older than the branch came along:\n%s", out)
	}
	if !slices.Equal(slices.Sorted(slices.Values(done.Changed)), []string{"litter.txt", "main.go"}) || done.NotSeen {
		t.Errorf("it has changed %q", done.Changed)
	}
	text := b.hears("ben", one.ID)
	if !strings.Contains(text, "ended with exit code 3 after ") || !strings.Contains(text, "proves nothing") || strings.Contains(strings.ToLower(text), "green") || strings.Count(text, "\n") > 20 {
		t.Errorf("the agent hears\n%s", text)
	}
	patch, err := b.rounds.Patch("ben", one.ID)
	if err != nil || !strings.Contains(patch, "+FORMATTED") {
		t.Errorf("the difference is %q %v", patch, err)
	}
	apply := exec.Command("git", "-C", b.clone, "apply", "--check", "-")
	apply.Stdin = strings.NewReader(patch)
	if said, err := apply.CombinedOutput(); err != nil {
		t.Errorf("and it does not fit onto the files of the agent: %v: %s", err, said)
	}
	if read(t, filepath.Join(b.clone, "main.go")) != "say Hello\nand more\n" {
		t.Error("somebody has written into the folder of the agent")
	}

	b.lies(map[string]string{"new.txt": "changed\n"})
	two := b.tries("cat new.txt main.go cache/x out/setups; ls; exit 0")
	b.exits(two.ID, 0)
	out = b.wrote(two.ID)
	_, wrote, _ := strings.Cut(out, "exit 0 ==\n")
	if !strings.HasPrefix(wrote, "changed\nsay Hello\nand more\nmade\nx\ncache\nin-a-commit.txt\n") || strings.Contains(wrote, "litter.txt") || !strings.Contains(out, "the box of your last try goes on") {
		t.Errorf("the second one wrote\n%s", out)
	}
	if strings.Contains(out, "== setup ==") {
		t.Errorf("the packages were fetched again:\n%s", out)
	}
	// A tool or a package more, and setup runs again.
	b.lies(map[string]string{"package.json": "{}\n"})
	three := b.tries("cat out/setups")
	b.exits(three.ID, 0)
	if out = b.wrote(three.ID); !strings.Contains(out, "x\nx\n") {
		t.Errorf("with a new package it wrote\n%s", out)
	}
	hand.mu.Lock()
	if slices.Max(hand.kb) > 10 || hand.used["ben"] <= 0 {
		t.Errorf("handed in were %v KB, and used %v", hand.kb, hand.used)
	}
	hand.mu.Unlock()
	// Nothing at the Git server, at a ticket or in the log of the project speaks of it.
	b.server.mu.Lock()
	if n := len(b.server.comments); n > 0 {
		t.Errorf("at the tickets stands %q", b.server.comments)
	}
	b.server.mu.Unlock()
	if len(b.rounds.Show(b.repo).Rounds) != 0 || b.rounds.MayClose(t.Context(), b.repo, 7) != "" {
		t.Error("a try counts as a check")
	}
	// Its box goes with the agent.
	hand.mu.Lock()
	hand.away["ben"] = true
	hand.mu.Unlock()
	b.nothingLeft(engine)
}

// Whoever has tried a weaker check with success has allowed nothing by that: a try is no round, and the push of the same files needs its yes (docs/adr/0049).
func TestATryAllowsNothing(t *testing.T) {
	b, hand, engine := newTries(t)
	b.strict = true
	b.run()
	files := map[string]string{"tasks/check": honest + "exit 0\n"}
	b.lies(files)
	b.exits(b.tries("sh tasks/check").ID, 0)
	b.rounds.mu.Lock()
	p := *b.rounds.projectLocked(b.repo)
	b.rounds.mu.Unlock()
	if len(p.Allowed) != 0 || p.Good != p.Heads["main"] || len(b.rounds.Show(b.repo).Rounds) != 0 {
		t.Errorf("a try has changed what the rounds know: %+v", p)
	}
	one := b.ends(b.change("feat/7-x", "weaker (#7)", files), Red)
	if one.Step != stepTests || len(one.Changes) != 1 || one.Changes[0].File != "tasks/check" {
		t.Errorf("it is red at %s with %+v", one.Step, one.Changes)
	}
	hand.mu.Lock()
	hand.away["ben"] = true
	hand.mu.Unlock()
	b.nothingLeft(engine)
}

// Each end has a word of its own, and only a command that has ended by itself has an exit code.
func TestNoTryEndsGreen(t *testing.T) {
	kitstest.Needs(t, kits.Starts)
	b, _, _ := newTries(t)
	b.limit = 10 * time.Second // also laying out the files has to fit into it, on a full computer too
	b.run()
	real := os.Getenv("AGENITY_TEST_PODMAN") != ""
	for name, c := range map[string]struct {
		command, state, limit, words string
		files                        map[string]string
	}{
		"it never ends":        {command: "echo begun; sleep 1000 & sleep 1000", state: AtLimit, limit: limitTime, words: "The command was not over after 10 seconds."},
		"it ends what runs it": {command: ours + "kill -9 $p; sleep 5", state: Unknown, words: "The command ended the program that runs it, so nobody knows how it went."},
		"setup is red":         {command: "echo never", files: map[string]string{"tasks/setup": "echo 'error: no such package' >&2; exit 1\n"}, state: NotRun, words: "Setup of the project ended with exit code 1: error: no such package. The command has not begun."},
	} {
		t.Run(name, func(t *testing.T) {
			if real && c.state == Unknown && landlockVersion() >= 6 {
				t.Skip("here it cannot end that")
			}
			put(t, b.clone, map[string]string{"tasks/setup": "true\n"})
			b.lies(c.files)
			asked, err := b.rounds.Try(t.Context(), Order{Agent: "ben", Repo: b.repo, Command: c.command, Fresh: true})
			if err != nil {
				t.Fatal(err)
			}
			one := b.comes(asked.ID)
			if c.state == Unknown && landlockVersion() >= 6 { // from Linux 6.12 on its signals do not get there
				if out := b.wrote(one.ID); one.Code == nil || *one.Code != 0 || !strings.Contains(out, "not permitted") {
					t.Errorf("it is %+v:\n%s", one, out)
				}
				return
			}
			if one.State != c.state || one.Code != nil || one.Limit != c.limit || one.Words != c.words {
				t.Errorf("it is %+v:\n%s", one, b.wrote(one.ID))
			}
			if text := b.hears("ben", one.ID); strings.Contains(text, "ended with exit code") && c.state != NotRun {
				t.Errorf("the agent hears\n%s", text)
			}
		})
	}
}

// Who asks for the same twice gets the one that is there. One that waits says for what and at which place, and an agent has its turn also
// when another one has asked for much before it.
func TestEachAgentHasItsTurn(t *testing.T) {
	b, hand, _ := newTries(t)
	b.limit = 20 * time.Minute // the first one never ends by itself
	b.run()
	if err := b.rounds.Set(Settings{Limits: Limits{Tries: 1}}); err != nil {
		t.Fatal(err)
	}
	ada := filepath.Join(t.TempDir(), "ada")
	gitIn(t, t.TempDir(), "clone", "-q", b.origin, ada)
	hand.mu.Lock()
	hand.clone["ada"] = ada
	hand.mu.Unlock()
	first := b.tries("sleep 1000") // it runs until all others wait
	b.comes(first.ID, Runs)
	if again := b.tries("sleep 1000"); !again.Again || again.ID != first.ID {
		t.Errorf("the same once more is %+v", again)
	}
	var its []string
	for n := 2; n <= 6; n++ {
		its = append(its, b.tries(fmt.Sprintf("echo %d", n)).ID)
	}
	if _, err := b.rounds.Try(t.Context(), Order{Agent: "ben", Repo: b.repo, Command: "echo 7"}); err == nil || !strings.HasPrefix(err.Error(), "5 tries of yours wait already") {
		t.Errorf("a sixth one that waits: %v", err)
	}
	hers, err := b.rounds.Try(t.Context(), Order{Agent: "ada", Repo: b.repo, Command: "echo hers"})
	if err != nil {
		t.Fatal(err)
	}
	if hers.Waiting == nil || hers.Waiting.Before != 0 || hers.Waiting.Why != "Another try runs, and no more run at once." {
		t.Errorf("hers waits with %+v", hers.Waiting)
	}
	if _, err := b.rounds.Tried(t.Context(), "ada", first.ID, 0); !errors.Is(err, ErrNoTry) {
		t.Errorf("another agent reads it: %v", err)
	}
	if last, err := b.rounds.Tried(t.Context(), "ben", its[4], 0); err != nil || last.Waiting == nil || last.Waiting.Before != 5 {
		t.Errorf("his last one waits with %+v: %v", last.Waiting, err)
	}
	if one, err := b.rounds.Stop("ben", its[4]); err != nil || one.State != Stopped {
		t.Errorf("stopped it is %+v: %v", one, err)
	}
	if _, err := b.rounds.Stop("ben", first.ID); err != nil {
		t.Error(err)
	}
	if one := b.comes(first.ID); one.State != Stopped {
		t.Errorf("the first one is %+v", one)
	}
	if one, next := b.comes(hers.ID), b.exits(its[0], 0); one.Began.After(*next.Began) {
		t.Error("her only one had to wait for two of his")
	}
	b.exits(its[3], 0)
	if n := len(slices.DeleteFunc(b.agents.heard("ben"), func(s string) bool { return !strings.HasPrefix(s, "Your try "+its[4]+" ") })); n > 0 {
		t.Error("he hears that he has stopped one himself")
	}
}

// The check of a push goes before each try that waits, and no try takes the last room of a computer from it.
func TestACheckGoesBeforeATry(t *testing.T) {
	kitstest.Needs(t, kits.Starts)
	b, _, _ := newTries(t)
	var free atomic.Int64
	free.Store(2 * 4 << 10) // room for two boxes
	freeMemory = func() (int, bool) { return int(free.Load()), true }
	b.limit = 20 * time.Minute // the first one never ends by itself
	b.run()
	if err := b.rounds.Set(Settings{Limits: Limits{Tries: 2, AtOnce: 1}}); err != nil {
		t.Fatal(err)
	}
	// It runs until the check of the push is over.
	first := b.tries("sleep 1000")
	b.comes(first.ID, Runs)
	second := b.tries("echo 2")
	b.waitsBecause(second.ID, "What memory is left stays free for the check of a push.")
	commit := b.push("feat/7-basket", "a basket (#7)", map[string]string{"x": "x\n"})
	round := b.ends(commit, Green)
	if one := b.comes(second.ID, Waits, Runs, Ended); one.State != Waits {
		t.Errorf("beside the first one the second is %+v", one)
	}
	if _, err := b.rounds.Stop("ben", first.ID); err != nil {
		t.Error(err)
	}
	if one := b.exits(second.ID, 0); round.Began.After(*one.Began) {
		t.Errorf("the try of %s began before the check of %s", one.Began, round.Began)
	}

	free.Store(1) // now a check waits, and with it each try
	late := b.push("feat/7-basket", "more (#7)", map[string]string{"x": "y\n"})
	b.until(late, func(one Round) bool { return one.State == Waits && one.Waiting != nil })
	third := b.tries("echo 3")
	b.waitsBecause(third.ID, "The check of what somebody has pushed waits for room, and it goes first.")
	free.Store(64 << 10)
	b.ends(late, Green)
	b.exits(third.ID, 0)
}

// Agenity starts again in the middle: the try begins once more on the same files, and its agent hears once how it ended.
func TestATryAfterARestart(t *testing.T) {
	kitstest.Needs(t, kits.Starts)
	b, hand, _ := newTries(t)
	b.run()
	b.lies(map[string]string{"new.txt": "as it was then\n"})
	one := b.tries("cat new.txt; sleep 1; echo over")
	b.comes(one.ID, Runs)
	b.lies(map[string]string{"new.txt": "later\n"})
	waits := b.tries("echo second")
	b.stop()
	b.open()
	b.goOn()
	b.exits(waits.ID, 0)
	if done := b.exits(one.ID, 0); done.Runs != 2 || !strings.Contains(b.wrote(one.ID), "as it was then\n") {
		t.Errorf("after the restart it is %+v:\n%s", done, b.wrote(one.ID))
	}
	b.hears("ben", one.ID)
	time.Sleep(100 * time.Millisecond)
	if n := len(slices.DeleteFunc(b.agents.heard("ben"), func(s string) bool { return !strings.HasPrefix(s, "Your try "+one.ID+" ") })); n != 1 {
		t.Errorf("he hears of it %d times", n)
	}

	twice := b.tries("sleep 30")
	for range 2 {
		b.comes(twice.ID, Runs)
		b.stop()
		b.open()
		b.goOn()
	}
	if done := b.comes(twice.ID); done.State != Unknown || done.Code != nil {
		t.Errorf("ended twice in the middle it is %+v", done)
	}
	// Somebody gives the agent another name: it hears of its try by that one.
	named := b.tries("sleep 1; echo named")
	b.comes(named.ID, Runs)
	hand.mu.Lock()
	hand.named["id-ben"], hand.away["ben"] = "benjamin", true
	hand.mu.Unlock()
	b.exits(named.ID, 0)
	b.hears("benjamin", named.ID)
	if text, err := b.rounds.Output("benjamin", named.ID); err != nil || !strings.Contains(text, "\nnamed\n") {
		t.Errorf("by its new name it reads %q: %v", text, err)
	}
	hand.mu.Lock()
	hand.named, hand.away = map[string]string{}, map[string]bool{}
	hand.mu.Unlock()
	// Whoever asked is gone: so is its try, and nobody else with its name reads it.
	gone := b.tries("sleep 30")
	b.comes(gone.ID, Runs)
	if busy := b.rounds.Busy(); len(busy.Tries) != 1 || busy.Tries[0].Agent != "ben" || busy.Full != nil {
		t.Errorf("a person sees %+v", busy)
	}
	hand.mu.Lock()
	hand.away["ben"] = true
	hand.mu.Unlock()
	if done := b.comes(gone.ID); done.State != Stopped {
		t.Errorf("without its agent it is %+v", done)
	}
}

// Where nothing can give a try a box it does not run beside Agenity: that is where the agent is itself.
func TestNoTryWithoutABox(t *testing.T) {
	b, _, _ := newTries(t)
	b.site = Site{}
	b.run()
	_, err := b.rounds.Try(t.Context(), Order{Agent: "ben", Repo: b.repo, Command: "echo 1"})
	if no := (noTry{}); !errors.As(err, &no) || err.Error() != "There is no box here for a try, because nothing on this computer starts a box. Run the command yourself, beside you." {
		t.Errorf("it says %v", err)
	}
	if regexp.MustCompile(`echo 1`).MatchString(strings.Join(b.agents.heard("ben"), "")) {
		t.Error("and he hears of a try")
	}
}
