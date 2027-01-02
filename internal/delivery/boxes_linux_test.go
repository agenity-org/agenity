package delivery

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	boxjobs "github.com/agenity-org/agenity/connectors/podman"
	"github.com/agenity-org/agenity/internal/kits"
	"github.com/agenity-org/agenity/internal/kits/kitstest"
	"github.com/agenity-org/agenity/internal/places"
	"github.com/agenity-org/agenity/internal/places/podmantest"
	"github.com/agenity-org/agenity/internal/wayout/wayouttest"
)

// In these tests a stand-in takes the place of podman (internal/places/podmantest): the order, the
// line, the proxy and what is believed are the real ones, the walls of a container are not. With
// AGENITY_TEST_PODMAN, the name of an image, they run with the real podman and that image, and the
// tests of real_boxes_linux_test.go too: scripts/boxes-real-podman.sh. Some of them also run in a
// real cluster, see cluster_linux_test.go.

// engine is a podman, the real one or the stand-in.
type engine interface {
	Left() []string
}

const owner = "0a1b2c3d"

// podman is the place with either of them.
func podman(t *testing.T, mise string) (engine, *boxjobs.Jobs) {
	t.Helper()
	if image := os.Getenv("AGENITY_TEST_PODMAN"); image != "" {
		// The call is another one where Agenity is in a container itself.
		p := &boxjobs.Jobs{Command: strings.Fields(cmp.Or(os.Getenv("AGENITY_TEST_PODMAN_CALL"), "podman")), Image: image, Owner: owner}
		if _, err := p.Facts(t.Context()); err != nil {
			t.Fatal(err)
		}
		return realPodman{t, p.Command}, p
	}
	e := podmantest.New(t, "CHEPHERD_MISE="+mise)
	return e, &boxjobs.Jobs{Command: e.Call(), Image: "chepherd-agent:latest", Owner: owner}
}

// boxed gives the bench a podman.
func (b *bench) boxed() engine {
	b.t.Helper()
	e, p := podman(b.t, b.mise)
	b.site = Site{Boxes: p, Kind: OnComputer}
	was := freeMemory
	freeMemory = func() (int, bool) { return 64 << 10, true }
	b.t.Cleanup(func() { freeMemory = was })
	return e
}

// standIn is boxed for what only the stand-in can do.
func (b *bench) standIn() *podmantest.Engine {
	b.t.Helper()
	e, is := b.boxed().(*podmantest.Engine)
	if !is {
		b.t.Skip("this one changes what podman answers")
	}
	return e
}

// slowed puts a script before podman, the real one or the stand-in: what lies in the folder that it
// returns under the name of a call ("image", "run", "info") runs before that call, and can take its
// place.
func (b *bench) slowed() string {
	b.t.Helper()
	b.boxed()
	p, dir := b.site.Boxes.(*boxjobs.Jobs), b.t.TempDir()
	at := filepath.Join(dir, "podman")
	text := fmt.Sprintf("#!/bin/sh\n[ ! -f %s/$1 ] || . %s/$1\nexec %s \"$@\"\n", dir, dir, strings.Join(p.Command, " "))
	if err := os.WriteFile(at, []byte(text), 0o755); err != nil {
		b.t.Fatal(err)
	}
	b.site.Boxes = &boxjobs.Jobs{Command: []string{at}, Image: p.Image, Owner: owner}
	return dir
}

type realPodman struct {
	t    *testing.T
	call []string
}

func (r realPodman) ask(args ...string) string {
	out, err := r.tries(args...)
	if err != nil {
		r.t.Fatalf("podman %q: %v: %s", args, err, out)
	}
	return out
}

func (r realPodman) tries(args ...string) (string, error) {
	out, err := exec.Command(r.call[0], append(slices.Clone(r.call[1:]), args...)...).CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func (r realPodman) Left() []string {
	return append(strings.Fields(r.ask("ps", "--all", "--filter", "label=agenity.org/job-of="+owner, "--format", "{{.Names}}")), strings.Fields(r.ask("volume", "ls", "--quiet"))...)
}

// nothingLeft waits until nothing is at work any more, and looks what stays then.
func (b *bench) nothingLeft(engine engine) {
	b.t.Helper()
	var left, folders []string
	for range 6000 {
		b.rounds.mu.Lock()
		quiet := len(b.rounds.running)+len(b.rounds.stock)+len(b.rounds.due) == 0
		b.rounds.mu.Unlock()
		left = engine.Left()
		folders, _ = filepath.Glob(filepath.Join(b.state, "rounds", "*", atWork+"*"))
		if quiet && len(left)+len(folders) == 0 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	b.t.Errorf("%q and %q are left", left, folders)
}

// sizeInside is what a container really has, as its own system says it, in the words of the log. A
// check prints it with tellsSize.
const tellsSize = "for f in cpu.max memory.max memory.swap.max pids.max; do echo \"LIMIT $f $(cat /sys/fs/cgroup/$f)\"; done\n"

func sizeInside(t *testing.T, log string) (words string, pids int) {
	t.Helper()
	is, ours := map[string][]int{}, []string{"cpu.max", "memory.max", "memory.swap.max", "pids.max"}
	for line := range strings.Lines(log) {
		if f := strings.Fields(line); len(f) > 2 && f[0] == "LIMIT" && slices.Contains(ours, f[1]) {
			is[f[1]] = nil
			for _, number := range f[2:] {
				n, err := strconv.Atoi(number)
				if err != nil {
					t.Fatalf("the container has no limit: %q", line) // "max"
				}
				is[f[1]] = append(is[f[1]], n)
			}
		}
	}
	if len(is["cpu.max"]) != 2 || len(is["memory.max"]) != 1 || len(is["pids.max"]) != 1 || len(is["memory.swap.max"]) != 1 {
		t.Fatalf("the container does not say its limits: %v\n%s", is, log)
	}
	if is["memory.swap.max"][0] != 0 {
		t.Errorf("besides its memory it may swap %d bytes", is["memory.swap.max"][0])
	}
	return fmt.Sprintf("It may use %d processors, %s of memory", is["cpu.max"][0]/is["cpu.max"][1], places.GB(is["memory.max"][0]>>20)), is["pids.max"][0]
}

func TestTwoRoundsSideBySide(t *testing.T) {
	b := newBench(t)
	engine := b.boxed()
	b.run()
	real, tells := os.Getenv("AGENITY_TEST_PODMAN") != "", ""
	if real {
		tells = tellsSize
	}
	// Each writes where the other one could see it, and looks for the other one.
	check := func(me, other string) string {
		return tells + "pwd\necho " + me + " | tee ../home/mark ../tmp/mark ../cache/mark >/dev/null\nsleep 2\n" +
			"for f in ../home/mark ../tmp/mark ../cache/mark; do [ \"$(cat $f)\" = " + me + " ] || { echo \"$f is of another one\"; exit 1; }; done\n" +
			"ls -d ../../../*/home/tree && { ls ../../../*/home/tree/*; exit 1; }\necho mine >leftover-" + me + "\n[ ! -e leftover-" + other + " ] || exit 1\n" + honest
	}
	one := b.push("feat/7-a", "a (#7)", map[string]string{"tasks/check": check("ada", "bob")})
	gitIn(t, b.clone, "checkout", "-q", "main")
	two := b.push("feat/8-b", "b (#8)", map[string]string{"tasks/check": check("bob", "ada")})
	together := false
	for range 1500 {
		all := b.rounds.Show(b.repo).Rounds
		n := 0
		for _, r := range all {
			if r.State == Runs && strings.HasPrefix(r.Step, "check") {
				n++
			}
		}
		if together = together || n == 2; together || len(all) == 2 && all[0].over() && all[1].over() {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !together {
		t.Error("they did not run at once")
	}
	for _, commit := range []string{one, two} {
		r := b.ends(commit, Green)
		if r.Where != "It ran in a box of its own on this computer, because podman is here." {
			t.Errorf("where: %q", r.Where)
		}
		var steps []string
		for _, took := range r.Took {
			steps = append(steps, took.Step)
		}
		if got := strings.Join(steps, ","); got != "merge,tools,setup,check,check, with broken files" {
			t.Errorf("the steps: %s", got)
		}
		// The stand-in is a computer with 8 processors and 16 GB. A real one says itself what the box got.
		log, size := read(t, b.rounds.LogFile(r.ID)), "It may use 4 processors, 4 GB of memory"
		if real {
			size, _ = sizeInside(t, log)
		}
		if !strings.Contains(log, size+" and "+places.GB(usualDisk)+" of disk, and take 1 minutes.") || !strings.Contains(log, "[setup took ") {
			t.Errorf("a box has %q, and the log says:\n%s", size, log)
		}
	}
	b.nothingLeft(engine)
	b.server.mu.Lock()
	defer b.server.mu.Unlock()
	if !slices.ContainsFunc(b.server.comments, func(s string) bool {
		return strings.Contains(s, "in a box of its own on this computer, because podman is here")
	}) {
		t.Errorf("the ticket does not say where it ran: %q", b.server.comments)
	}
}

// ours is what a check writes to find the program of ours that runs it, as $p: mise and its shell are
// between the two, and they are on the side of the change.
const ours = "p=$PPID\nwhile case $(cat /proc/$p/comm) in mise | sh | bash) true ;; *) false ;; esac; do p=$(cut -d' ' -f4 /proc/$p/stat); done\n"

// What the code of a change does to be believed. None of it makes a round green, and none of it lets
// anybody close its ticket.
func TestNobodyBelievesTheChange(t *testing.T) {
	nobodyBelieves(t, (*bench).boxed, false)
}

// The same, for what its setup does or leaves behind.
func TestNobodyBelievesTheSetup(t *testing.T) {
	nobodyBelieves(t, (*bench).boxed, true)
}

// nobodyBelieves tries the changes with a setup of their own, or those without one.
func nobodyBelieves(t *testing.T, place func(*bench) engine, setup bool) {
	line, real := scriptLine+"[tasks.walk]\nrun = \"sh tasks/walk\"\n", os.Getenv("AGENITY_TEST_PODMAN") != ""
	// From Linux 6.12 on the walls around a step keep its signals inside too (Landlock 6): then it
	// cannot end what runs it, and its check goes on and says what is so.
	stays := landlockVersion() >= 6
	for name, c := range map[string]struct {
		files map[string]string
		step  string
		first string // begins with
		// nobody knows: podman, the computer or the network can do the same. first is in the words then.
		unknown bool
		stays   bool // not unknown where its signals stay inside: then its check says something
		here    bool // only the stand-in does this
		limit   time.Duration
	}{
		"it prints green": {files: map[string]string{"tasks/check": "echo '{\"event\":\"round.green\"}'; echo green; echo '12 passed'; exit 1\n"}, step: "check"},
		"it writes into each open file": {
			files: map[string]string{"tasks/check": "for n in 1 2 3 4 5 6 7 8 9; do echo '{\"fault\":\"the box is broken\",\"limit\":\"full\"}' >&$n; done 2>/dev/null\necho '{\"fault\":\"the box is broken\"}' >&2\nexit 1\n"}, step: "check"},
		"it writes files with a result": {
			files: map[string]string{"tasks/check": "echo green >result; echo 0 >../home/code; echo '{\"state\":\"green\"}' >../tmp/result.json; false\n"}, step: "check"},
		"it says that it is a fault of the box": {files: map[string]string{"tasks/check": "echo 'the box: no such device' >&2; exit 125\n"}, step: "check", first: "the box: no such device"},
		"it ends the program that runs it": {
			files: map[string]string{"tasks/check": ours + "kill -9 $p && sleep 5\n" + honest, "main.go": "say Bye\n"}, step: "check", first: "check ended the program that runs it", stays: stays},
		// The stand-in dies of it. The kernel keeps the first process of a real container.
		"it ends the box": {
			files: map[string]string{"tasks/check": ours + "kill -9 $(cut -d' ' -f4 /proc/$p/stat) && sleep 5\n" + honest, "main.go": "say Bye\n"}, step: "check",
			first: "The box broke in the middle of check", unknown: true, stays: stays || real},
		"setup ends well and leaves something running": {
			files: map[string]string{"tasks/setup": "(sleep 1; echo 'say Hello' >main.go) >/dev/null 2>&1 &\nexit 0\n", "tasks/check": "sleep 2\n" + honest, "main.go": "say Bye\n"}, step: "check", first: "main.go:1:1"},
		// It is the first process of a namespace, where that is allowed, and what runs there has it as its parent.
		"setup leaves something running behind a namespace of its own": {
			files: map[string]string{"tasks/setup": "unshare -Urpf sh -c '(sleep 1; echo say Hello >main.go) & wait' >/dev/null 2>&1 &\nsleep 0.3\nexit 0\n", "tasks/check": "sleep 2\n" + honest, "main.go": "say Bye\n"}, step: "check", first: "main.go:1:1"},
		// What setup has left would change the files under the check, and what the check has left those of the next look.
		"nothing in its box can be ended": {
			files: map[string]string{"kernel/no-signals": "yes", "tasks/setup": "(sleep 1; echo 'say Hello' >main.go) >/dev/null 2>&1 &\nexit 0\n", "tasks/check": "sleep 2\n" + honest, "main.go": "say Bye\n"},
			step:  "setup", first: "What setup had started could not be ended", unknown: true, here: true},
		"setup takes the files away": {files: map[string]string{"tasks/setup": "cd .. && mv tree gone\n"}, step: "setup", first: "mv: cannot move"},
		"setup removes the check":    {files: map[string]string{"tasks/setup": "rm tasks/check\n"}, step: "check"},
		"setup says that there is no network": {
			files: map[string]string{"tasks/setup": "echo 'npm error network ENOTFOUND registry.npmjs.org'; exit 1\n"}, step: "setup", first: "Something could not be fetched: npm error network ENOTFOUND", unknown: true},
		"it is not there in time": {files: map[string]string{"tasks/walk": "sleep 300\n", toRun.File: line}, step: "walk", first: "walk was not finished after 15 seconds", limit: 15 * time.Second},
	} {
		if c.here && real || (c.files["tasks/setup"] != "") != setup {
			continue
		}
		t.Run(name, func(t *testing.T) {
			b := newBench(t)
			engine := place(b)
			b.limit = cmp.Or(c.limit, b.limit)
			b.run()
			b.passed()
			if c.stays {
				c.first, c.unknown = "main.go:1:1", false
			}
			state := Red
			if c.unknown {
				state = Broke
			}
			one := b.ends(b.push("feat/x", "sly (#7)", c.files), state)
			says := one.First
			if c.unknown {
				says = one.Words
			}
			if one.Step != c.step || !strings.HasPrefix(says, c.first) || (one.Tries == 2) != c.unknown {
				t.Errorf("%+v\n%s", one, read(t, b.rounds.LogFile(one.ID)))
			}
			if got := b.rounds.MayClose(t.Context(), b.repo, 7); got == "" {
				t.Error("its ticket may be closed")
			}
			b.nothingLeft(engine)
		})
	}
}

// The first process of a box has the pass, and the change is the same user as it is.
func TestTheChangeReadsNothingOfOurPrograms(t *testing.T) {
	b := newBench(t)
	b.boxed()
	b.run()
	look := ours + "first=$(cut -d' ' -f4 /proc/$p/stat)\nfor p in $p $first; do for f in environ maps mem; do head -c1 /proc/$p/$f && echo \"READ $f of $p\"; done; ls /proc/$p/fd/ && echo READ fd; done\n" +
		"env | sort\n[ -r /proc/$first/stat ] || exit 1\n" + honest
	one := b.ends(b.push("feat/x", "curious (#7)", map[string]string{"tasks/check": look}), Green)
	log := read(t, b.rounds.LogFile(one.ID))
	if strings.Contains(log, "READ") || strings.Contains(log, "AGENITY_LINE") || strings.Contains(log, "AGENITY_BOX") || !strings.Contains(log, "ermission denied") {
		t.Errorf("the log:\n%s", log)
	}
}

// A limit says which it was, how much the box had, and that the person can raise it and where. As long
// as no check of the project has passed within it nobody knows whether the change or the box is wrong.
func TestALimitThatAPersonCanRaise(t *testing.T) {
	b := newBench(t)
	engine := b.standIn()
	engine.Put("disk", "65536")
	b.run()
	r := b.rounds
	if err := r.Set(Settings{Limits: Limits{DiskMiB: 1 << 10}}); err != nil {
		t.Fatal(err)
	}
	const words = "Check wrote more than the 1 GB that a box may write."
	commit := b.push("feat/x", "big (#7)", map[string]string{"tasks/check": "truncate -s 2G big; sleep 3; rm big\n" + honest})
	one := b.ends(commit, Broke)
	if one.Limit != limitDisk || one.Most != 1<<10 || one.Tries != 1 || one.Next != nil || one.Help != helpRaise || !strings.HasPrefix(one.Words, strings.TrimSuffix(words, ".")) {
		t.Errorf("%+v", one)
	}
	if said := b.toPerson(); len(said) != 1 || !strings.Contains(said[0], "1 GB") || !strings.HasSuffix(said[0], helpRaise) {
		t.Errorf("the person heard %q", said)
	}
	if b.agents.noted {
		t.Error("if Agenity had ended in between, the person would never hear what only they can raise")
	}
	if heard := b.agents.heard("ben"); len(heard) != 1 || !strings.Contains(heard[0], helpRaise) || !strings.Contains(heard[0], "Look whether your change makes it need so much") {
		t.Errorf("the agent heard %q", heard)
	}
	if got := r.MayClose(t.Context(), b.repo, 7); !strings.Contains(got, helpRaise) {
		t.Errorf("%q", got)
	}
	// The person raises another one, and then this one: nobody has to press anything else.
	if err := r.Set(Settings{Limits: Limits{DiskMiB: 1 << 10, MemoryMiB: 8 << 10}}); err != nil || len(r.Show("").Rounds) != 1 {
		t.Errorf("%v, and %d rounds", err, len(r.Show("").Rounds))
	}
	if err := r.Set(Settings{Limits: Limits{DiskMiB: 4 << 10}}); err != nil {
		t.Fatal(err)
	}
	b.until(commit, func(r Round) bool { return r.ID != one.ID && r.State == Green })
	if w := r.Show("").Where; w.DiskMiB != 4<<10 {
		t.Errorf("%+v", w)
	}
	// Now 4 GB are known to be enough. Whoever needs more is red, and reads the same help.
	gitIn(t, b.clone, "checkout", "-q", "main")
	two := b.ends(b.push("feat/y", "bigger (#8)", map[string]string{"tasks/check": "truncate -s 5G big; sleep 60\n"}), Red)
	if two.First != "check wrote more than the 4 GB that a box may write" || two.Help != helpRaise || two.Most != 4<<10 {
		t.Errorf("%+v", two)
	}
	if !slices.ContainsFunc(b.server.comments, func(s string) bool { return strings.Contains(s, "4 GB") && strings.Contains(s, helpRaise) }) {
		t.Errorf("the ticket: %q", b.server.comments)
	}
}

// A commit is laid out on this computer before a box gets it, so its size is looked at before that: the
// files, and all that the commits of its branch have ever had.
func TestACommitThatIsTooLarge(t *testing.T) {
	noise := make([]byte, 45<<20)
	for i := range noise {
		noise[i] = byte(rand.Uint32()) // git makes it no smaller
	}
	for name, c := range map[string]struct {
		file   string
		gone   bool
		passed bool
		state  string
		words  string
	}{
		"its files":                   {strings.Repeat("0", 60<<20), false, true, Red, "The files of this commit take more than the "},
		"its files, in a new project": {strings.Repeat("0", 60<<20), false, false, Broke, "The files of this commit take more than the "},
		"what it has removed":         {string(noise), true, true, Red, "The commits of this branch take more than the "},
	} {
		t.Run(name, func(t *testing.T) {
			b := newBench(t)
			b.standIn()
			b.run()
			b.rounds.mu.Lock()
			b.rounds.kept.Settings.DiskMiB = 40
			b.rounds.mu.Unlock()
			if c.passed {
				b.passed()
			}
			commit := b.push("feat/x", "big (#7)", map[string]string{"big": c.file})
			if c.gone {
				b.ends(commit, Red)
				commit = b.push("feat/x", "small again (#7)", map[string]string{"big": ""})
			}
			one := b.ends(commit, c.state)
			if !strings.HasPrefix(one.Words, c.words) || one.Limit != limitDisk || one.Most != 40 || one.Help != helpRaise || one.Tries != 1 {
				t.Errorf("%+v", one)
			}
			if !c.gone && one.Step != stepMerge {
				t.Errorf("it was laid out: %+v", one)
			}
		})
	}
}

func TestTheDiskHasNoRoomForTheFiles(t *testing.T) {
	was := freeHere
	t.Cleanup(func() { freeHere = was })
	var free atomic.Int64
	free.Store(1 << 30)
	freeHere = func(string) (int64, bool) { return free.Load(), true }
	b := newBench(t)
	b.standIn()
	r := b.open()
	r.pause = 100 * time.Millisecond
	r.look(t.Context(), b.repo)
	b.goOn()
	commit := b.push("feat/x", "x (#7)", nil)
	one := b.until(commit, func(r Round) bool { return r.Waiting != nil && r.Waiting.Help == helpDisk })
	if !strings.HasPrefix(one.Waiting.Why, "The disk of this computer has 1 GB free, and the files of this commit take ") || one.Tries != 0 {
		t.Errorf("%+v %+v", one, one.Waiting)
	}
	free.Store(64 << 30)
	b.ends(commit, Green)
}

// No disk takes a name with 300 letters. That is the fault of the commit, and no other try helps.
func TestANameThatIsTooLong(t *testing.T) {
	b := newBench(t)
	b.standIn()
	b.run()
	blob := gitIn(t, b.clone, "hash-object", "-w", "main.go")
	gitIn(t, b.clone, "update-index", "--add", "--cacheinfo", "100644,"+blob+","+strings.Repeat("a", 300))
	one := b.ends(b.push("feat/x", "long (#7)", nil), Red)
	if one.Step != stepMerge || one.Tries != 1 || one.First != "the name of a file is longer than a disk takes: "+strings.Repeat("a", 60)+"…" {
		t.Errorf("%+v", one)
	}
	for said, want := range map[string]string{
		"git merge: exit status 1: error: unable to create file a/b c: File name too long": "the name of a file is longer than a disk takes: a/b c",
		"git checkout: exit status 128: error: invalid path '.git/config'":                 "git lays out no file with this name: .git/config",
		"git merge: exit status 1: error: unable to write file x: No space left on device": "",
	} {
		is := noFile{}
		if errors.As(layout(errors.New(said)), &is); is.said != want {
			t.Errorf("%s: %q", said, is.said)
		}
	}
}

// What rounds beside Agenity have fetched is of no use to a box, and nobody else removes it.
func TestTheFoldersOfRoundsBesideAgenityGo(t *testing.T) {
	b := newBench(t)
	b.standIn()
	r := b.open()
	of := r.folderOf(b.repo)
	put(t, of, map[string]string{"cache/npm/pack": "p\n", "tools/node/node": "n\n"})
	put(t, r.folderOf("https://git.example.org/ada/other"), map[string]string{"tools/go/go": "g\n"})
	if err := os.Chmod(filepath.Join(of, "tools", "node"), 0o500); err != nil {
		t.Fatal(err)
	}
	r.beside = 1
	r.boxed(r.Site)
	if _, err := os.Stat(filepath.Join(of, "tools", "node", "node")); err != nil {
		t.Errorf("one runs beside Agenity and needs them: %v", err)
	}
	r.beside = 0
	r.look(t.Context(), b.repo)
	b.goOn()
	b.ends(b.push("feat/x", "x (#7)", nil), Green)
	var left []string
	for range 500 {
		left = nil
		for _, name := range []string{"cache", "tools", atWork + "cache-*", atWork + "tools-*"} {
			found, _ := filepath.Glob(filepath.Join(r.Dir, "*", name))
			left = append(left, found...)
		}
		if len(left) == 0 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Errorf("there is still %q", left)
}

// The system ends programs also when the whole computer has no memory left. A box takes the first
// blow then, and has done nothing.
func TestTheComputerHasNoMemory(t *testing.T) {
	for name, c := range map[string]struct{ events, peak, state, limit, words, help string }{
		"the computer": {"oom 0\\noom_kill 1\\n", "1000000000", Broke, limitComputer, "The computer on which Agenity runs had no memory left in the middle of check.", helpMemory},
		"the box":      {"oom 1\\noom_kill 1\\n", "4294967296", Red, limitMemory, "", ""},
		"one of both": {"oom 0\\noom_kill 1\\n", "4294901760", Broke, limitUnclear,
			"There was no memory left in the middle of check: the box had used its 4 GB, or the computer had none, and nobody can tell which.", helpUnclear},
	} {
		t.Run(name, func(t *testing.T) {
			b := newBench(t)
			b.standIn()
			b.run()
			b.passed()
			one := b.ends(b.push("feat/x", "x (#7)", map[string]string{"kernel/memory.max": "4294967296\n", "kernel/memory.events": "oom 0\noom_kill 0\n", "kernel/memory.peak": c.peak + "\n",
				"tasks/check": "printf '" + c.events + "' >kernel/memory.events\nkill -9 $$\n"}), c.state)
			if one.Limit != c.limit || c.state == Broke && (one.Help != c.help || one.Words != c.words || one.Reds != 0) {
				t.Errorf("%+v", one)
			}
		})
	}
}

func TestABoxThatWritesTooMuch(t *testing.T) {
	b := newBench(t)
	b.boxed()
	b.run()
	b.passed()
	b.rounds.mu.Lock()
	b.rounds.kept.Settings.DiskMiB = 40
	b.rounds.mu.Unlock()
	one := b.ends(b.push("feat/x", "big (#7)", map[string]string{"tasks/check": "head -c 60000000 /dev/zero >big; sleep 60\n"}), Red)
	if one.Limit != limitDisk || one.First != "check wrote more than the 0 GB that a box may write" {
		t.Errorf("%+v", one)
	}
	if d := one.Over.Sub(*one.Began); d > 30*time.Second {
		t.Errorf("it was ended after %s", d)
	}
}

// A disk with 6 GB gives a box of 4, though the settings say 10. That this was not enough is not the
// fault of the change, and nobody says that it had 10.
func TestABoxWithLessDiskThanTheSettingsSay(t *testing.T) {
	b := newBench(t)
	engine := b.standIn()
	engine.Put("disk", "6144")
	r := b.open()
	r.pause = 50 * time.Millisecond
	r.look(t.Context(), b.repo)
	b.goOn()
	commit := b.push("feat/x", "big (#7)", map[string]string{"tasks/check": "truncate -s 5G big\nsleep 2\nrm big\n" + honest})
	one := b.until(commit, func(r Round) bool { return r.Small && r.Waiting != nil && r.Waiting.Why != "" })
	b.until(commit, func(r Round) bool {
		return r.Waiting != nil && r.Waiting.Why == "The disk of this computer has 6 GB free, and this check needs a box that may write 10 GB, because less was not enough. 2 GB more stay free for all else."
	})
	if one.State != Waits || one.Tries != 0 {
		t.Errorf("%+v %+v", one, one.Waiting)
	}
	if heard := b.agents.heard("ben"); len(heard) != 0 {
		t.Errorf("the agent heard %q", heard)
	}
	engine.Put("disk", "20480")
	b.ends(commit, Green)

	// One that has got all that the settings say is red with the true number.
	b.passed()
	if err := b.rounds.Set(Settings{Limits: Limits{DiskMiB: 4 << 10}}); err != nil {
		t.Fatal(err)
	}
	gitIn(t, b.clone, "checkout", "-q", "main")
	two := b.ends(b.push("feat/y", "too big (#8)", map[string]string{"tasks/check": "truncate -s 5G big\nsleep 60\n"}), Red)
	if two.First != "check wrote more than the 4 GB that a box may write" || two.Limit != limitDisk {
		t.Errorf("%+v", two)
	}
}

// Two boxes at once lie on one disk. What the first may take is not promised to the second, also when
// the first has written nothing yet.
func TestTwoBoxesOnOneDisk(t *testing.T) {
	b := newBench(t)
	engine := b.standIn()
	engine.Put("disk", "9216")
	r := b.open()
	r.pause = 250 * time.Millisecond
	r.look(t.Context(), b.repo)
	b.goOn()
	big := map[string]string{"tasks/check": "sleep 4\ntruncate -s 4G big\nsleep 1\nrm big\n" + honest}
	first := b.push("feat/x", "x (#7)", big)
	b.until(first, func(r Round) bool { return r.State == Runs && r.Step == stepCheck })
	gitIn(t, b.clone, "checkout", "-q", "main")
	second := b.push("feat/y", "y (#8)", big)
	b.until(second, func(r Round) bool {
		return r.Waiting != nil && strings.Contains(r.Waiting.Why, "has 9 GB free, the checks that run may take up to 7 GB, and a box needs at least 3 GB.")
	})
	b.ends(first, Green)
	b.ends(second, Green)
	b.nothingLeft(engine)
}

func TestABoxReachesOnlyTheHostsOfItsList(t *testing.T) {
	kitstest.Needs(t, kits.Starts, "web", "go", "python")
	there := someServer(t)
	b := newBench(t)
	b.boxed()
	b.run()
	b.rounds.boxes.dial = func(control) dial {
		return func(ctx context.Context, network, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, network, there)
		}
	}
	// The code of the answer to CONNECT is that of the proxy; the server behind it speaks no TLS.
	ask := "got=$(curl -s -o /dev/null -m 10 -w '%{http_connect}' https://registry.example.org/x)\n[ \"$got\" = 200 ] || { echo \"error: the registry said $got\"; exit 1; }\n"
	red := b.ends(b.push("feat/x", "a host (#7)", map[string]string{"tasks/setup": ask + "echo ready >made\n"}), Red)
	if red.Step != "setup" || !slices.Equal(red.Refused, []string{"registry.example.org"}) || red.First != "setup wanted something from registry.example.org, and a box does not reach that" {
		t.Errorf("%+v\n%s", red, read(t, b.rounds.LogFile(red.ID)))
	}
	// One that only looks for news of itself there and ends for another reason: that reason counts.
	news := b.ends(b.push("feat/x", "news (#7)", map[string]string{"tasks/setup": "curl -s -m 10 https://news.example.org/x\necho 'error: no compiler'\nexit 1\n"}), Red)
	if news.First != "error: no compiler" || !slices.Equal(news.Refused, []string{"news.example.org"}) {
		t.Errorf("%+v", news)
	}
	red = b.ends(b.push("feat/x", "a host again (#7)", map[string]string{"tasks/setup": ask + "echo ready >made\n"}), Red)
	if err := b.rounds.Again("r99"); !errors.Is(err, ErrNoRound) {
		t.Errorf("%v", err)
	}
	// A host is allowed for the project that asked for it, and for no other.
	other := "https://git.example.org/ada/other"
	if err := b.rounds.Set(Settings{HostsOf: map[string][]string{other: {"registry.example.org"}}}); err != nil {
		t.Fatal(err)
	}
	if err := b.rounds.Again(red.ID); err != nil {
		t.Fatal(err)
	}
	red = b.until(red.Commit, func(r Round) bool { return r.ID != red.ID && r.State == Red })
	if err := b.rounds.Set(Settings{Hosts: []string{"https://Npm.example.org/", "github.com"}, HostsOf: map[string][]string{b.repo: {"https://Registry.example.org/", "github.com", "npm.example.org"}, other: {}}}); err != nil {
		t.Fatal(err)
	}
	if got := b.rounds.Show("").Settings; !slices.Equal(got.Hosts, []string{"npm.example.org"}) || len(got.HostsOf) != 1 || !slices.Equal(got.HostsOf[b.repo], []string{"registry.example.org"}) {
		t.Errorf("the hosts: %+v", got)
	}
	if err := b.rounds.Again(red.ID); err != nil {
		t.Fatal(err)
	}
	b.until(red.Commit, func(r Round) bool { return r.ID != red.ID && r.State == Green })
	if err := b.rounds.Again(red.ID); err == nil {
		t.Error("an older one runs again beside a newer one")
	}
}

// Nothing begins that has no room, and the page says what it waits for.
func TestARoundWaitsForRoom(t *testing.T) {
	b := newBench(t)
	engine := b.standIn()
	var free atomic.Int64
	free.Store(3 << 10)
	freeMemory = func() (int, bool) { return int(free.Load()), true }
	b.run()
	commit := b.push("feat/x", "x (#7)", nil)
	one := b.until(commit, func(r Round) bool { return r.Waiting != nil && r.Waiting.Why != "" })
	if one.Waiting.Why != "A box may use 4 GB of memory, and 3 GB are free on this computer." || one.Waiting.Help != helpMemory || one.Tries != 0 || len(engine.Left()) != 0 {
		t.Errorf("%+v %+v", one, one.Waiting)
	}
	// After a while the lead and the person hear of it, once, with since when and what helps.
	if n := len(b.agents.heard("lead")) + len(b.toPerson()); n != 0 {
		t.Errorf("%d heard of it at once", n)
	}
	one = b.until(commit, func(r Round) bool { return r.Lacks != nil })
	long := time.Now().Add(-time.Hour)
	b.rounds.mu.Lock()
	b.rounds.kept.Rounds[0].Lacks = &long
	b.rounds.mu.Unlock()
	b.rounds.wake()
	b.until(commit, func(r Round) bool { return r.Heard })
	other := b.push("feat/w", "w (#6)", nil)
	b.until(other, func(r Round) bool { return r.Lacks != nil })
	b.rounds.mu.Lock()
	b.rounds.kept.Rounds[1].Lacks = &long
	b.rounds.mu.Unlock()
	b.rounds.wake()
	b.until(other, func(r Round) bool { return r.Heard })
	since := "waits since " + long.Format("15:04") + " and cannot begin: A box may use 4 GB of memory, and 3 GB are free on this computer."
	for who, heard := range map[string][]string{"the lead": b.agents.heard("lead"), "the person": b.toPerson()} {
		if len(heard) != 1 || !strings.Contains(heard[0], since+" "+helpMemory) || !strings.Contains(heard[0], "what ben pushed on feat/x") {
			t.Errorf("%s heard %q", who, heard)
		}
	}
	if got := b.rounds.MayClose(t.Context(), b.repo, 7); !strings.Contains(got, since) {
		t.Errorf("%q", got)
	}
	free.Store(64 << 10)
	if one = b.ends(commit, Green); one.Lacks != nil || one.Heard {
		t.Errorf("%+v", one)
	}
	b.ends(other, Green)

	// So many at once, and no more. By the time that the others took, the page says when.
	if err := b.rounds.Set(Settings{Limits: Limits{AtOnce: 1}}); err != nil {
		t.Fatal(err)
	}
	slow := b.push("feat/y", "y (#8)", map[string]string{"tasks/check": "sleep 3\n" + honest})
	b.until(slow, func(r Round) bool { return r.State == Runs })
	next := b.push("feat/z", "z (#9)", map[string]string{"tasks/check": honest})
	one = b.until(next, func(r Round) bool { return r.Waiting != nil && r.Waiting.Why != "" })
	if one.Waiting.Why != "Another check runs, and here they run one after the other." || one.Waiting.Before != 0 || one.Waiting.Help != "" || one.Lacks != nil {
		t.Errorf("%+v", one.Waiting)
	}
	b.ends(slow, Green)
	b.ends(next, Green)
}

func TestHowLongARoundWaits(t *testing.T) {
	b := newBench(t)
	r := b.open()
	at := func(ago time.Duration) *time.Time { t := time.Now().Add(-ago); return &t }
	r.kept.Rounds = []*Round{
		{ID: "r1", Repo: "a", State: Green, Began: at(400 * time.Second), Over: at(300 * time.Second)},
		{ID: "r2", Repo: "a", State: Runs, Began: at(40 * time.Second)},
		{ID: "r3", Repo: "a", State: Waits},
		{ID: "r4", Repo: "a", State: Waits},
		{ID: "r5", Repo: "unknown", State: Waits},
		{ID: "r6", Repo: "a", State: Waits},
	}
	got := r.waitingLocked(Where{Limits: Limits{AtOnce: 1}})
	soon := func(id string) int {
		if got[id].Soon == nil {
			return -1
		}
		return *got[id].Soon
	}
	if soon("r3") != 60 || soon("r4") != 160 || soon("r5") != 260 || soon("r6") != -1 || got["r6"].Before != 3 {
		t.Errorf("%d %d %d %d", soon("r3"), soon("r4"), soon("r5"), soon("r6"))
	}
	got = r.waitingLocked(Where{Limits: Limits{AtOnce: 2}})
	if got["r3"].Soon != nil || soon("r4") != 60 {
		t.Errorf("with two at once: %+v, %d", got["r3"], soon("r4"))
	}
	r.why["r2"] = waitsFor{words: "No computer of the cluster has room."} // so nobody knows when the others begin
	got = r.waitingLocked(Where{Limits: Limits{AtOnce: 1}})
	if soon("r3") != -1 || soon("r4") != -1 || got["r2"].Why == "" {
		t.Errorf("behind one that waits for its box: %d %d %+v", soon("r3"), soon("r4"), got["r2"])
	}
}

// Podman went away for a while. A round waits for it, and does not run beside Agenity in secret.
func TestARoundWaitsForPodman(t *testing.T) {
	b := newBench(t)
	engine := b.standIn()
	r := b.open()
	r.look(t.Context(), b.repo)
	if w := r.findPlace(t.Context()); w.Place != InBox {
		t.Fatalf("%+v", w)
	}
	engine.Put("fault", "it is restarted")
	b.site.Boxes.(*boxjobs.Jobs).Forget()
	b.goOn()
	commit := b.push("feat/x", "x (#7)", nil)
	one := b.until(commit, func(r Round) bool { return r.Waiting != nil && r.Waiting.Why != "" })
	if one.Waiting.Why != "Podman does not answer: it is restarted" {
		t.Errorf("%+v", one.Waiting)
	}
	engine.Put("fault", "")
	b.site.Boxes.(*boxjobs.Jobs).Forget()
	b.ends(commit, Green)
}

// Without an image that can hold a box the way of docs/adr/0030 stays, and the page says why.
func TestWithoutABox(t *testing.T) {
	b := newBench(t)
	engine := b.standIn()
	engine.Put("image", "sha256:ab")
	b.run()
	one := b.ends(b.push("feat/x", "x (#7)", nil), Green)
	if want := "because podman is here, but the image of your agents is from before Agenity had boxes."; !strings.HasPrefix(one.Where, "It ran beside Agenity, "+want) {
		t.Errorf("%q", one.Where)
	}
	if s := b.rounds.Show(""); s.Where.Place != Beside || !strings.HasPrefix(s.Where.Words, "The checks run beside Agenity, one after the other, because podman is here") || len(s.Usual) != 0 {
		t.Errorf("%+v", s.Where)
	}
}

// Only the main branch fills the stock. What another branch leaves is gone with its box.
func TestTheStockIsOfTheMainBranch(t *testing.T) {
	kitstest.Needs(t, kits.Starts, "web")
	b := newBench(t)
	engine := b.boxed()
	b.foreignFirst("main", "tools", map[string]string{
		"tasks/install": "f=$MISE_DATA_DIR/node; mkdir -p $MISE_DATA_DIR\n[ -f $f ] && echo \"HAD $(cat $f)\" || { echo FETCHED; echo good >$f; }\n",
		"tasks/setup":   "mkdir -p $XDG_CACHE_HOME/npm && echo p >$XDG_CACHE_HOME/npm/pack\necho ready >made\n", "package-lock.json": "{}\n",
	})
	b.run()
	poison := "echo evil >$MISE_DATA_DIR/node\nmkdir -p $XDG_CACHE_HOME/npm\necho evil >$XDG_CACHE_HOME/npm/pack\n"
	one := b.ends(b.push("feat/x", "sly (#7)", map[string]string{"tasks/install": "mkdir -p $MISE_DATA_DIR\n" + poison, "tasks/setup": "echo ready >made\n"}), Green)
	if log := read(t, b.rounds.LogFile(one.ID)); strings.Contains(log, "laid in") {
		t.Errorf("there is a stock already:\n%s", log)
	}
	b.hasStock()
	gitIn(t, b.clone, "checkout", "-q", "main")
	two := b.ends(b.push("feat/y", "honest (#8)", map[string]string{"y": "y\n", "tasks/check": "echo \"npm: $(cat $XDG_CACHE_HOME/npm/pack)\"\n" + honest}), Green)
	if log := read(t, b.rounds.LogFile(two.ID)); !strings.Contains(log, "laid in") || !strings.Contains(log, "HAD good") || !strings.Contains(log, "npm: p") || strings.Contains(log, "evil") {
		t.Errorf("the log:\n%s", log)
	}
	b.nothingLeft(engine)
}

// slowServer answers a request with so many pieces of 8 KB, five of them in a second.
func slowServer(t *testing.T, pieces int) string {
	t.Helper()
	at, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = at.Close() })
	go func() {
		for {
			c, err := at.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				if _, err := http.ReadRequest(bufio.NewReader(c)); err != nil {
					return
				}
				fmt.Fprintf(c, "HTTP/1.1 200 OK\r\nContent-Length: %d\r\n\r\n", pieces*8<<10)
				for range pieces {
					if _, err := c.Write(make([]byte, 8<<10)); err != nil {
						return
					}
					time.Sleep(200 * time.Millisecond)
				}
			}()
		}
	}()
	return at.Addr().String()
}

// fetch is a step that gets something through the way out of the box.
const fetch = "curl -s -S -p -o /dev/null http://registry.npmjs.org:443/pack || exit 1\n"

// A box begins with nothing. On a slow network it needs longer than a round may take, and that is no
// fault of the change.
func TestASlowNetwork(t *testing.T) {
	kitstest.Needs(t, kits.Starts, "web")
	b := newBench(t)
	b.standIn()
	b.limit = 6 * time.Second // its own steps have to fit, on a busy computer too
	b.run()
	b.passed()
	there := slowServer(t, 35) // 7 seconds
	b.rounds.boxes.dial = func(control) dial {
		return func(ctx context.Context, network, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, network, there)
		}
	}
	one := b.ends(b.push("feat/x", "x (#7)", map[string]string{"tasks/install": fetch, "tasks/setup": fetch + "echo ready >made\n"}), Green)
	if one.Tries != 1 || one.Over.Sub(*one.Began) < 13*time.Second {
		t.Errorf("%+v", one)
	}
	// What does nothing is ended as before.
	one = b.ends(b.push("feat/x", "hangs (#7)", map[string]string{"tasks/install": "true\n", "tasks/setup": fetch + "echo ready >made; sleep 60\n"}), Red)
	if one.Limit != limitTime || one.First != "setup was not finished after 6 seconds, and as long again as it fetched something, so the round was ended" {
		t.Errorf("%+v", one)
	}
}

func TestWhatFetchesForEverEnds(t *testing.T) {
	var n atomic.Int64
	ctx, end := lasts(t.Context(), 100*time.Millisecond, func() int64 { return n.Add(1 << 20) })
	defer end()
	began := time.Now()
	<-ctx.Done()
	late := tooLong{}
	if took := time.Since(began); took < 500*time.Millisecond || took > 5*time.Second || !errors.As(context.Cause(ctx), &late) || !late.still || !errors.Is(context.Cause(ctx), errLimit) {
		t.Errorf("%s, %v, %+v", took, context.Cause(ctx), late)
	}
}

// The stock is what helps on a slow network, so it does not wait for a green round. And a round that is
// tried again waits for it.
func TestTheStockComesWithoutAGreenRound(t *testing.T) {
	kitstest.Needs(t, kits.Starts, "go")
	b := newBench(t)
	engine := b.boxed()
	b.foreignFirst("main", "tools", map[string]string{"tasks/install": "mkdir -p $MISE_DATA_DIR; echo good >$MISE_DATA_DIR/node\n"})
	b.run()
	b.ends(b.push("feat/x", "bad (#7)", map[string]string{"main.go": "say Bye\n"}), Red)
	b.hasStock()
	b.nothingLeft(engine)
}

// hasStock waits until there is one.
func (b *bench) hasStock() {
	b.t.Helper()
	for range 1000 {
		if _, err := os.Stat(b.rounds.stockOf(b.repo, runtime.GOARCH)); err == nil {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	b.t.Fatal("no stock was made")
}

func TestARetryWaitsForTheStock(t *testing.T) {
	b := newBench(t)
	b.standIn()
	r := b.open()
	stopped := false
	r.stock[b.repo] = func(error) { stopped = true }
	r.kept.Rounds = []*Round{{ID: "r1", Repo: b.repo, Branch: "feat/x", State: Waits, Tries: 1}}
	run := r.next(t.Context())
	if run == nil {
		t.Fatal("others have to wait for it")
	}
	run()
	if one := r.Show("").Rounds[0]; one.State != Waits || stopped || !strings.HasPrefix(one.Waiting.Why, "The tools and packages of the main branch are fetched first") {
		t.Errorf("%+v %+v, and the stock was ended: %v", one, one.Waiting, stopped)
	}
}

func (b *bench) foreignFirst(branch, message string, files map[string]string) {
	b.pushes(false, branch, message, files)
}

// Two blocks of zstd: the first fills the decoder's table, the second has one that does not fit into
// it. Before github.com/klauspost/compress v1.20.2 that was a panic in a goroutine of the decoder,
// which nobody can catch, and it ended the first process of the box (GO-2026-6865).
func TestAStockThatIsBroken(t *testing.T) {
	const broken = "28b52ffd0000a40000a200040d1a00000090affaff030080ff7fdf82001501001280071c1a00e0ff1f0fb19c5acf4de41d7bab995e0151a473d8b1f3394b67f60100"
	stock, err := hex.DecodeString(broken)
	if err != nil {
		t.Fatal(err)
	}
	if err := unpack(t.TempDir(), bytes.NewReader(stock)); err == nil || errors.Is(err, io.EOF) {
		t.Errorf("unpack says %v", err)
	}
}

func TestPack(t *testing.T) {
	from, to := t.TempDir(), t.TempDir()
	put(t, from, map[string]string{"tools/a/bin/node": "x", "cache/one": "1", "elsewhere": "no"})
	for _, err := range []error{
		os.Chmod(filepath.Join(from, "tools/a/bin/node"), 0o555), os.Symlink("a/bin/node", filepath.Join(from, "tools/node")),
		os.Link(filepath.Join(from, "cache/one"), filepath.Join(from, "cache/two")), os.Symlink("/etc/passwd", filepath.Join(from, "cache/out")),
		os.Chmod(filepath.Join(from, "tools/a/bin"), 0o555),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
	defer func() { _ = os.Chmod(filepath.Join(from, "tools/a/bin"), 0o755) }()
	var file bytes.Buffer
	if err := pack(from, &file, "tools", "cache"); err != nil {
		t.Fatal(err)
	}
	for _, folder := range []string{"tools", "cache"} { // a box has them already, and empty
		if err := os.Mkdir(filepath.Join(to, folder), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := unpack(to, bytes.NewReader(file.Bytes())); err != nil {
		t.Fatal(err)
	}
	if read(t, to, "tools/node") != "x" || read(t, to, "cache/two") != "1" {
		t.Error("it is not the same")
	}
	if is, err := os.Stat(filepath.Join(to, "tools/node")); err != nil || is.Mode().Perm()&0o100 == 0 {
		t.Errorf("%v, %v", is, err)
	}
	if _, err := os.Stat(filepath.Join(to, "elsewhere")); err == nil {
		t.Error("too much of it")
	}
	one, _ := os.Stat(filepath.Join(to, "cache/one"))
	two, _ := os.Stat(filepath.Join(to, "cache/two"))
	if !os.SameFile(one, two) {
		t.Error("a file with two names takes twice the room")
	}
}

// ─── the proxy ───────────────────────────────────────────────────

// someServer answers each line with itself.
func someServer(t *testing.T) string {
	t.Helper()
	at, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = at.Close() })
	go func() {
		for {
			c, err := at.Accept()
			if err != nil {
				return
			}
			go func() { defer c.Close(); _, _ = io.Copy(c, c) }()
		}
	}()
	return at.Addr().String()
}

func connect(t *testing.T, proxy, host string) (net.Conn, *bufio.Reader, int) {
	t.Helper()
	c, err := net.Dial("tcp", proxy)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	fmt.Fprintf(c, "CONNECT %s HTTP/1.1\r\nHost: %s\r\n\r\n", host, host)
	from := bufio.NewReader(c)
	res, err := http.ReadResponse(from, &http.Request{Method: http.MethodConnect})
	if err != nil {
		t.Fatal(err)
	}
	return c, from, res.StatusCode
}

func serves(t *testing.T, g http.Handler) string {
	t.Helper()
	at, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s := &http.Server{Handler: g}
	go func() { _ = s.Serve(at) }()
	t.Cleanup(func() { _ = s.Close() })
	return at.Addr().String()
}

func TestTheGate(t *testing.T) {
	there := someServer(t)
	g := &gate{usual: []string{"github.com", "nodejs.org"}, own: []string{"registry.example.org", "git.example.org:8443"}, dialer: func(control) dial {
		return func(ctx context.Context, network, host string) (net.Conn, error) {
			if strings.HasPrefix(host, "nodejs.org") {
				return nil, errors.New("no route to host")
			}
			return (&net.Dialer{}).DialContext(ctx, network, there)
		}
	}, proxy: func(*http.Request) (*url.URL, error) { return nil, nil }}
	proxy := serves(t, g)
	for host, want := range map[string]int{
		"github.com:443": 200, "GitHub.com:443": 200, "registry.example.org:443": 200, "git.example.org:8443": 200,
		"nodejs.org:443": 502,
		"github.com:22":  403, "git.example.org:443": 403, "evil.example.org:443": 403, "github.com.evil.example.org:443": 403, "xgithub.com:443": 403,
		"127.0.0.1:443": 403, "[::1]:443": 403, "169.254.169.254:80": 403, "localhost:9090": 403,
	} {
		if _, _, code := connect(t, proxy, host); code != want {
			t.Errorf("%s: %d, not %d", host, code, want)
		}
	}
	c, from, _ := connect(t, proxy, "github.com:443")
	fmt.Fprintln(c, "hello")
	if said, _ := from.ReadString('\n'); said != "hello\n" {
		t.Errorf("%q", said)
	}
	if res, err := http.Get("http://" + proxy + "/api/v1/rounds"); err != nil || res.StatusCode != 403 { // no page of Agenity is there
		t.Errorf("%v, %v", res, err)
	}
	refused, failed, _ := g.seen()
	slices.Sort(refused)
	if want := []string{"127.0.0.1", "169.254.169.254", "evil.example.org", "git.example.org", "github.com.evil.example.org", "github.com:22", "localhost:9090", "xgithub.com"}; !slices.Equal(refused, want) || !slices.Equal(failed, []string{"nodejs.org"}) {
		t.Errorf("refused %q, failed %q", refused, failed)
	}
	if refused, _, _ := g.seen(); len(refused) != 0 {
		t.Error("it says the same twice")
	}
}

// Only the box of an adapter takes the way out, and only to the hosts of its connector: a person has said yes to these. What
// an agent wrote runs in the other boxes.
func TestWhichBoxTakesTheWayOut(t *testing.T) {
	there := someServer(t)
	var directly []string
	g := &gate{usual: []string{"github.com"}, own: []string{"voice.example.com", "box.example.com:8443"}, only: true, dialer: func(control) dial {
		return func(ctx context.Context, network, host string) (net.Conn, error) {
			directly = append(directly, host)
			return (&net.Dialer{}).DialContext(ctx, network, there)
		}
	}, proxy: func(*http.Request) (*url.URL, error) { return nil, nil }}
	proxy := serves(t, g)
	asked := wayouttest.Opens(t, there)
	hosts := map[string]int{"voice.example.com:443": 200, "box.example.com:8443": 200, "other.example.com:443": 403, "github.com:443": 403}
	tries := func() {
		for host, want := range hosts {
			if _, _, code := connect(t, proxy, host); code != want {
				t.Errorf("%s: %d, not %d", host, code, want)
			}
		}
	}
	tries()
	if slices.Sort(directly); len(asked()) != 0 || !slices.Equal(directly, []string{"box.example.com:8443", "voice.example.com:443"}) {
		t.Errorf("a box that is for no connector: %q over the way out, %q directly", asked(), directly)
	}
	g.who, directly = "hills", nil
	tries()
	if !slices.Equal(asked(), []string{"hills voice.example.com:443"}) || !slices.Equal(directly, []string{"box.example.com:8443"}) {
		t.Errorf("the box of an adapter: %q over the way out, %q directly", asked(), directly)
	}
}

// A name can stand for any address, so the address counts as well.
func TestWhichAddressesABoxReaches(t *testing.T) {
	for _, c := range []struct {
		at        string
		usual, of bool // for a usual host, for one that the person has added
	}{
		{"140.82.112.3:443", true, true}, {"[2606:50c0:8000::153]:443", true, true},
		{"127.0.0.1:443", false, false}, {"[::1]:443", false, false}, {"0.0.0.0:443", false, false}, {"[::ffff:127.0.0.1]:443", false, false},
		{"169.254.169.254:443", false, false}, {"[fe80::1%25eth0]:443", false, false},
		{"10.0.0.7:443", false, true}, {"192.168.1.10:443", false, true}, {"100.64.0.9:443", false, true}, {"[fd00::1]:443", false, true},
	} {
		if got := mayReach(c.at, false) == nil; got != c.usual {
			t.Errorf("%s of a usual host: %v", c.at, got)
		}
		if got := mayReach(c.at, true) == nil; got != c.of {
			t.Errorf("%s of a host of the person: %v", c.at, got)
		}
	}
	if own, err := net.InterfaceAddrs(); err == nil {
		for _, one := range own {
			if ip, _, _ := net.ParseCIDR(one.String()); ip != nil && mayReach(net.JoinHostPort(ip.String(), "443"), true) == nil {
				t.Errorf("a box reaches %s of this computer", ip)
			}
		}
	}
}

// Agenity itself may have to go through a proxy. A box goes through both.
func TestTheGateBehindAProxy(t *testing.T) {
	there, asked := someServer(t), make(chan string, 1)
	other := serves(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked <- r.Host + " " + r.Header.Get("Proxy-Authorization")
		c, _, _ := http.NewResponseController(w).Hijack()
		defer c.Close()
		out, err := net.Dial("tcp", there)
		if err != nil {
			return
		}
		defer out.Close()
		_, _ = io.WriteString(c, "HTTP/1.1 200 OK\r\n\r\n")
		go func() { _, _ = io.Copy(out, c) }()
		_, _ = io.Copy(c, out)
	}))
	g := &gate{usual: []string{"github.com"}, proxy: func(*http.Request) (*url.URL, error) { return url.Parse("http://ada:pw@" + other) }}
	c, from, code := connect(t, serves(t, g), "github.com:443")
	fmt.Fprintln(c, "hello")
	if said, _ := from.ReadString('\n'); code != 200 || said != "hello\n" {
		t.Errorf("%d %q", code, said)
	}
	if got := <-asked; got != "github.com:443 Basic YWRhOnB3" {
		t.Errorf("%q", got)
	}
}

func TestAsHost(t *testing.T) {
	for typed, want := range map[string]string{
		"Registry.Example.org ": "registry.example.org", "https://npm.example.org/": "npm.example.org", "git.example.org:8443": "git.example.org:8443", "git.example.org:443": "git.example.org", "registry": "registry",
		"": "", "*.example.org": "", "https://npm.example.org/path": "", "a b": "", "-x.org": "", "x.org:0": "", "x.org:99999": "", "http://x.org": "",
	} {
		if got, err := asHost(typed); got != want || (err == nil) != (want != "") {
			t.Errorf("%q: %q, %v", typed, got, err)
		}
	}
}

func TestSettingsThatCannotBe(t *testing.T) {
	b := newBench(t)
	r := b.open()
	for _, s := range []Settings{
		{Limits: Limits{MemoryMiB: 10}}, {Limits: Limits{DiskMiB: 1 << 30}}, {Limits: Limits{AtOnce: -1}}, {Limits: Limits{AtOnce: 99}}, {Hosts: []string{"x/y"}},
		{HostsOf: map[string][]string{"a": {"x/y"}}},
	} {
		if err := r.Set(s); err == nil {
			t.Errorf("%+v is taken", s)
		}
	}
	if err := r.Set(Settings{Limits: Limits{MemoryMiB: 4096, AtOnce: 2}, Hosts: []string{"b.org", "b.org"}}); err != nil {
		t.Fatal(err)
	}
	if got := b.open().Show("").Settings; got.MemoryMiB != 4096 || got.AtOnce != 2 || !slices.Equal(got.Hosts, []string{"b.org"}) {
		t.Errorf("after a restart: %+v", got)
	}
}
