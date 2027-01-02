package delivery

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	boxjobs "github.com/agenity-org/agenity/connectors/podman"
)

// What Agenity does when it could not run a round: podman, the disk, the network or a server had a bad
// moment. Then nobody knows whether the push is good, and that is neither green nor red.

func (b *bench) toPerson() []string {
	b.agents.mu.Lock()
	defer b.agents.mu.Unlock()
	return slices.Clone(b.agents.person)
}

// goesOn lets everything that waits for its next try begin now.
func (b *bench) goesOn() {
	b.t.Helper()
	b.rounds.mu.Lock()
	defer b.rounds.mu.Unlock()
	now := time.Now()
	for _, one := range b.rounds.kept.Rounds {
		delete(b.rounds.waits, one.ID)
		if one.Next != nil {
			one.Next = &now
		}
	}
}

// becomes waits until nobody knows no longer, and the agent has heard what came out.
func (b *bench) becomes(commit, state string) Round {
	b.t.Helper()
	b.until(commit, func(r Round) bool { return r.State == state && r.Told })
	return b.ends(commit, state)
}

func TestNobodyKnowsIsAnAnswerOfItsOwn(t *testing.T) {
	b := newBench(t)
	b.agents.tickets = []int{7, 9}
	b.run()
	b.away.Store(true)
	bad := b.push("feat/x", "bad (#7)", map[string]string{"main.go": "say Bye\n"})
	one := b.ends(bad, Broke)
	if one.Tries != 2 || one.Next == nil || one.Help != helpServer || one.Words != "The commit could not be fetched from the Git server." {
		t.Errorf("%+v", one)
	}
	// It is no proof. Nobody can read which ticket it is about, so it holds up each that ben has.
	for ticket, held := range map[int]bool{7: true, 9: true, 8: false} {
		if got := b.rounds.MayClose(t.Context(), b.repo, ticket); (got != "") != held || held && !strings.Contains(got, "nobody knows whether it works") {
			t.Errorf("ticket %d: %q", ticket, got)
		}
	}
	heard := b.agents.heard("ben")
	if len(heard) != 1 || !strings.Contains(heard[0], "repair nothing for it") || !strings.Contains(heard[0], helpServer) || strings.Contains(heard[0], `"again"`) {
		t.Errorf("the agent heard %q", heard)
	}
	if lead := b.agents.heard("lead"); len(lead) != 1 || !strings.Contains(lead[0], one.Words+" "+helpServer) {
		t.Errorf("the lead heard %q", lead)
	}
	// A second one has the same reason. The person hears of a reason, and not of each round.
	gitIn(t, b.clone, "checkout", "-q", "main")
	good := b.push("feat/y", "good (#9)", map[string]string{"y": "y\n"})
	b.ends(good, Broke)
	if said := b.toPerson(); len(said) != 1 || !strings.Contains(said[0], one.Words) || !strings.HasSuffix(said[0], helpServer) {
		t.Errorf("the person heard %q", said)
	}
	// Tried again and still so: nobody hears it a second time.
	b.goesOn()
	for _, commit := range []string{bad, good} {
		b.until(commit, func(r Round) bool { return r.Tries == 3 && r.State == Broke })
	}
	if n := len(b.agents.heard("ben")); n != 2 {
		t.Errorf("two pushes, and it heard %d times", n)
	}

	// The server is there again. Nobody pushes, and yet there is an answer to both.
	b.away.Store(false)
	b.goesOn()
	b.becomes(bad, Red)
	if got := b.rounds.MayClose(t.Context(), b.repo, 7); !strings.Contains(got, "is red at check") {
		t.Errorf("ticket 7: %q", got)
	}
	b.becomes(good, Green)
	if got := b.rounds.MayClose(t.Context(), b.repo, 9); got != "" {
		t.Errorf("ticket 9: %q", got)
	}
}

// The first ticket of a project is "The line stands". It does not stand because nobody could look.
func TestTheLineDoesNotStandBecauseNobodyKnows(t *testing.T) {
	b := newBench(t)
	r := b.open()
	r.NewProject(t.Context(), b.repo)
	b.away.Store(true)
	b.goOn()
	commit := b.push("main", "The line stands (#1)", nil)
	b.ends(commit, Broke)
	if got := r.MayClose(t.Context(), b.repo, 1); got == "" {
		t.Error("it stands before anybody has seen it")
	}
	b.away.Store(false)
	b.goesOn()
	b.becomes(commit, Green)
	if got := r.MayClose(t.Context(), b.repo, 1); got != "" {
		t.Errorf("%q", got)
	}
}

// Podman needs its time to start a box: a slow disk, or a copy of the image. The box has a few seconds
// for its handshake, and they begin when it is there.
func TestABoxThatStartsSlowly(t *testing.T) {
	b := newBench(t)
	dir := b.slowed()
	put(t, dir, map[string]string{"run": "sleep 18\n"})
	b.run()
	if one := b.ends(b.push("feat/x", "x (#7)", nil), Green); one.Tries != 1 {
		t.Errorf("%+v", one)
	}
}

// It is set once and before any test: who waits for a box can still read it when the round and its test are over.
func init() { asksPlace = 50 * time.Millisecond }

func TestABoxThatDoesNotStart(t *testing.T) {
	b := newBench(t)
	b.limit = 3 * time.Second
	dir := b.slowed()
	b.run()
	b.ends(b.push("feat/a", "a box works here (#6)", nil), Green)
	gitIn(t, b.clone, "checkout", "-q", "main")
	put(t, dir, map[string]string{"run": "cat >/dev/null\nexit 1\n"})
	commit := b.push("feat/x", "x (#7)", nil)
	one := b.ends(commit, Broke)
	if one.Words != "The box did not start within 3 seconds." || one.Help != b.site.by().Help || one.Step != stepTools {
		t.Errorf("%+v", one)
	}
	if got := b.rounds.MayClose(t.Context(), b.repo, 7); !strings.Contains(got, "nobody knows") {
		t.Errorf("its ticket may be closed: %q", got)
	}
	// Podman does not answer at all any more: nobody waits for the box until its time is up.
	b.stop()
	b.limit = time.Hour
	put(t, dir, map[string]string{"info": "echo 'Error: the lock is held' >&2; exit 125\n"})
	b.open()
	b.goesOn()
	b.goOn()
	b.until(commit, func(r Round) bool { return r.State == Runs && r.Step == stepTools })
	b.site.Boxes.(*boxjobs.Jobs).Forget()
	one = b.until(commit, func(r Round) bool { return r.State == Waits && r.Waiting.Why != "" })
	if one.Waiting.Why != "Podman does not answer: the lock is held" {
		t.Errorf("%+v", one.Waiting)
	}
	for _, name := range []string{"run", "info"} {
		if err := os.Remove(filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	b.site.Boxes.(*boxjobs.Jobs).Forget()
	b.goesOn()
	b.becomes(commit, Green)
}

// A podman that has never started a box here: it answers, and the computer lacks something. Then the
// rounds run as on a computer without podman, and the page says why. After a while it is tried again.
func TestPodmanThatStartsNoBox(t *testing.T) {
	b := newBench(t)
	dir := b.slowed()
	put(t, dir, map[string]string{"run": "echo 'Error: crun: there is no cgroup here' >&2\nexit 126\n"})
	b.run()
	one := b.ends(b.push("feat/x", "x (#7)", nil), Green)
	const why = ", because podman is here, but it has started no box yet: Error: crun: there is no cgroup here."
	if one.Tries != 2 || one.Where != "It ran beside Agenity"+why {
		t.Errorf("%+v", one)
	}
	if is := b.rounds.Show("").Where; is.Place != Beside || is.Words != "The checks run beside Agenity, one after the other"+why {
		t.Errorf("%+v", is)
	}
	if err := os.Remove(filepath.Join(dir, "run")); err != nil {
		t.Fatal(err)
	}
	b.rounds.mu.Lock()
	b.rounds.noBoxAt = time.Now().Add(-noBoxHolds)
	b.rounds.mu.Unlock()
	two := b.ends(b.push("feat/y", "y (#8)", map[string]string{"y": "y\n"}), Green)
	if two.Where != "It ran in a box of its own on this computer, because podman is here." {
		t.Errorf("%q", two.Where)
	}
}

// On a Mac podman runs in a Linux computer of its own. The page says so before the first round.
func TestPodmanInAComputerOfItsOwn(t *testing.T) {
	foreign = true
	t.Cleanup(func() { foreign = false })
	b := newBench(t)
	b.standIn()
	is := b.open().Show("").Where
	if is.Place != InBox || !strings.HasPrefix(is.Words, "Each check runs in a box of its own, in the Linux computer that podman keeps on this one. It has 16 GB of memory.") {
		t.Errorf("%+v", is)
	}
}

// Agenity starts again, as after each start of the computer, and podman answers later than it does.
func TestPodmanAnswersLateAfterARestart(t *testing.T) {
	for name, contained := range map[string]bool{"agents beside, with walls": false, "agents in containers, on a computer without walls": true} {
		t.Run(name, func(t *testing.T) {
			b := newBench(t)
			b.agents.contained, b.noWalls = contained, contained
			dir := b.slowed()
			b.run()
			b.ends(b.push("feat/a", "a (#7)", nil), Green)
			waits := b.push("feat/x", "waits (#7)", map[string]string{"main.go": "say Bye\n", "tasks/check": "sleep 5\n" + honest})
			b.until(waits, func(r Round) bool { return r.State == Runs })
			b.stop()

			put(t, dir, map[string]string{"info": "echo 'Error: unable to connect to Podman socket' >&2; exit 125\n"})
			was := b.site.Boxes.(*boxjobs.Jobs)
			b.site.Boxes = &boxjobs.Jobs{Command: was.Command, Image: was.Image, Owner: owner} // another process, which knows nothing
			b.open()
			b.goOn()
			gitIn(t, b.clone, "checkout", "-q", "main")
			new := b.push("feat/new", "pushed meanwhile (#8)", map[string]string{"main.go": "say Bye\n"})
			for _, commit := range []string{waits, new} {
				one := b.until(commit, func(r Round) bool { return r.Waiting != nil && r.Waiting.Why != "" })
				if one.State != Waits || one.Waiting.Why != "Podman does not answer: unable to connect to Podman socket" {
					t.Errorf("%+v %+v", one, one.Waiting)
				}
			}
			if is := b.rounds.Show(""); is.Off != "" || is.Where.Words != "The checks wait. Podman does not answer: unable to connect to Podman socket" {
				t.Errorf("the page says %q and %+v", is.Off, is.Where)
			}
			if got := b.rounds.MayClose(t.Context(), b.repo, 8); got == "" {
				t.Error("nobody has checked it, and its ticket may be closed")
			}
			if err := os.Remove(filepath.Join(dir, "info")); err != nil {
				t.Fatal(err)
			}
			b.site.Boxes.(*boxjobs.Jobs).Forget()
			for _, commit := range []string{waits, new} {
				if one := b.ends(commit, Red); one.Where != "It ran in a box of its own on this computer, because podman is here." {
					t.Errorf("%q", one.Where)
				}
			}
		})
	}
}

// Agenity, or the whole computer, ends while git writes into Agenity's own copy of the repository. What
// git has locked then stays locked, and no commit of the project could be fetched ever again.
func TestAGitThatWasEndedInTheMiddle(t *testing.T) {
	b := newBench(t)
	b.run()
	b.ends(b.push("feat/x", "x (#7)", nil), Green)
	b.stop()
	mirror := b.rounds.mirrorOf(b.repo)
	left := []string{"HEAD.lock", "packed-refs.lock", "refs/heads/feat/x.lock", "refs/heads/main.lock", "objects/pack/tmp_pack_x7Yq2a"}
	for _, name := range left {
		put(t, mirror, map[string]string{name: "half of it"})
	}
	b.open()
	b.goOn()
	b.ends(b.push("feat/x", "once more (#7)", map[string]string{"more": "x\n"}), Green)
	for _, name := range left {
		if _, err := os.Stat(filepath.Join(mirror, name)); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s is there: %v", name, err)
		}
	}
}

// Podman cannot look at the image now. That is no reason to run beside Agenity.
func TestTheImageCannotBeLookedAt(t *testing.T) {
	b := newBench(t)
	engine := b.standIn()
	r := b.open()
	r.look(t.Context(), b.repo)
	engine.Put("locked", "database is locked")
	b.site.Boxes.(*boxjobs.Jobs).Forget()
	b.goOn()
	commit := b.push("feat/x", "x (#7)", nil)
	one := b.until(commit, func(r Round) bool { return r.Waiting != nil && r.Waiting.Why != "" || r.State != Waits })
	if one.State != Waits || one.Waiting.Why != "Podman does not answer: database is locked" {
		t.Errorf("%+v %+v", one, one.Waiting)
	}
	engine.Put("locked", "")
	b.site.Boxes.(*boxjobs.Jobs).Forget()
	b.ends(commit, Green)
}

// Nothing can run now, because the image is of an older Agenity and nothing closes the files here. Then
// what is pushed has its round later.
func TestWhatIsPushedWhileNothingRuns(t *testing.T) {
	for name, worked := range map[string]bool{"boxes have worked before": true, "never": false} {
		t.Run(name, func(t *testing.T) {
			b := newBench(t)
			engine := b.standIn()
			b.agents.contained, b.noWalls = true, true
			good := read(t, engine.Dir, "image")
			if !worked {
				engine.Put("image", "sha256:ab")
			}
			b.run()
			if worked {
				b.ends(b.push("feat/a", "a (#7)", nil), Green)
				gitIn(t, b.clone, "checkout", "-q", "main")
				engine.Put("image", "sha256:ab")
				b.site.Boxes.(*boxjobs.Jobs).Forget()
			}
			bad := b.push("feat/x", "x (#8)", map[string]string{"main.go": "say Bye\n"})
			if worked {
				one := b.until(bad, func(r Round) bool { return r.Waiting != nil && r.Waiting.Why != "" })
				if !strings.Contains(one.Waiting.Why, "is from before Agenity had boxes") {
					t.Errorf("%+v", one.Waiting)
				}
			} else {
				time.Sleep(200 * time.Millisecond) // ten looks
				if is := b.rounds.Show(""); is.Off == "" || len(is.Rounds) != 0 {
					t.Errorf("%+v", is)
				}
				if got := b.rounds.MayClose(t.Context(), b.repo, 8); got != "" {
					t.Errorf("it has no checks yet, and %q", got)
				}
				b.rounds.mu.Lock()
				b.rounds.projectLocked(b.repo).Stands = true
				b.rounds.mu.Unlock()
				if got := b.rounds.MayClose(t.Context(), b.repo, 8); !strings.Contains(got, "nobody knows whether it works") {
					t.Errorf("it has checks, and none ran: %q", got)
				}
			}
			engine.Put("image", good)
			b.site.Boxes.(*boxjobs.Jobs).Forget()
			b.rounds.findPlace(t.Context())
			b.ends(bad, Red)
		})
	}
}

// The container of an agent does not answer for a while. Its push has a round when it does.
func TestWhoPushedIsSaidLate(t *testing.T) {
	b := newBench(t)
	b.agents.silent = 7
	b.run()
	b.ends(b.push("feat/x", "x (#7)", map[string]string{"main.go": "say Bye\n"}), Red)
}

func TestWhenNobodyKnowsItIsTriedLaterAndLater(t *testing.T) {
	r := &Rounds{pause: 5 * time.Minute}
	now := time.Now()
	for tries, want := range map[int]time.Duration{2: 5 * time.Minute, 3: 10 * time.Minute, 5: 40 * time.Minute, 6: time.Hour, 90: time.Hour} {
		if next := r.tryAgain(&Round{Tries: tries, Asked: now.Add(-time.Hour)}, now); next == nil || next.Sub(now) != want {
			t.Errorf("after %d tries: %v", tries, next)
		}
	}
	if next := r.tryAgain(&Round{Tries: 90, Asked: now.Add(-73 * time.Hour)}, now); next != nil {
		t.Errorf("after three days: %v", next)
	}
	// A newer push, also one of a person, takes its place.
	b := newBench(t)
	b.agents.tickets = []int{7}
	b.run()
	b.away.Store(true)
	commit := b.push("feat/x", "x (#7)", nil)
	b.ends(commit, Broke)
	b.foreign("feat/x", "by hand (#7)", map[string]string{"by": "hand\n"})
	b.until(commit, func(r Round) bool { return r.Next == nil })
	if got := b.rounds.MayClose(t.Context(), b.repo, 7); !strings.Contains(got, "The next push with #7") {
		t.Errorf("%q", got)
	}
}
