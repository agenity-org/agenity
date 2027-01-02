package runtime

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/limits"
)

// methodHouse is a repository with a lead in it, which has a place for tickets. The first look is
// at what was done since a minute ago, and the files of the first commit are older than that.
func methodHouse(t *testing.T) (r *Runtime, dir string, tickets *[]string) {
	t.Helper()
	r, dir = aRepository(t)
	tickets = &[]string{}
	joins(t, r, "mine", "tech-lead", dir, "")
	r.HoldMethod(t.Context(), func(context.Context, string, time.Time, map[int]bool) (bool, error) {
		if len(*tickets) > 0 && (*tickets)[0] == "no server" {
			return false, errors.New("no server")
		}
		return len(*tickets) > 0, nil
	})
	return r, dir, tickets
}

// joins makes name a member of the project that works in dir. by is the ID of who started it.
func joins(t *testing.T, r *Runtime, name string, role Role, dir, by string) {
	t.Helper()
	long := time.Now().Add(-time.Hour)
	for _, file := range []string{"a.txt", "b.txt"} {
		if err := os.Chtimes(filepath.Join(dir, file), long, long); err != nil {
			t.Fatal(err)
		}
	}
	worksIn(r, name, dir)
	r.mu.Lock()
	defer r.mu.Unlock()
	info, repo := r.info["id-"+name], "https://github.com/example/app"
	info.AgentID, info.Team, info.Role, info.CreatedAt = name, "shop", role, time.Now().Add(-time.Minute)
	d := &desired{id: name, repo: &repo, spec: SpawnSpec{Name: name, AgentSlug: "claude-code", Team: "shop", Role: role, Cwd: dir, folder: folder{at: dir, real: dir}, startedBy: by}}
	r.desired[name] = d
}

func the(name string) Caller { return Caller{ID: name, Name: name} }

// The commits of a test are made in the same second as the look before them, which counts from the
// next second on. So the look is moved.
func movesLook(r *Runtime, name string, by time.Duration) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if m := r.desired[name].method; m != nil {
		m.At = m.At.Add(by)
	}
}

func hasRemote(t *testing.T, dir string) {
	t.Helper()
	far := t.TempDir()
	git(t, far, "init", "-q", "--bare")
	git(t, dir, "remote", "add", "origin", far)
	git(t, dir, "push", "-q", "origin", "main")
}

func wants(t *testing.T, what, said string, words ...string) {
	t.Helper()
	if len(words) == 0 && said != "" {
		t.Errorf("%s: it is told %q", what, said)
	}
	if len(words) > 0 && said == "" {
		t.Errorf("%s: it is told nothing", what)
		return
	}
	for _, w := range words {
		if !strings.Contains(said, w) {
			t.Errorf("%s: it is told %q, without %q", what, said, w)
		}
	}
}

func TestWhatAStepLacks(t *testing.T) {
	for _, c := range []struct {
		what string
		s    stepEnd
		want []string
	}{
		{"a question", stepEnd{Files: 3, Unsent: 2, Remote: true}, nil},
		{"all in order", stepEnd{Worked: true, Ticket: true, Remote: true}, nil},
		{"no ticket", stepEnd{Worked: true, Remote: true}, []string{LacksTicket}},
		{"a file in no commit", stepEnd{Worked: true, Ticket: true, Files: 1, Remote: true}, []string{LacksSent}},
		{"a commit that is not sent", stepEnd{Worked: true, Ticket: true, Unsent: 1, Remote: true}, []string{LacksSent}},
		{"a file, and no place to send it to", stepEnd{Worked: true, Ticket: true, Files: 1}, []string{LacksSaved}},
		{"both", stepEnd{Worked: true, Files: 1, Remote: true}, []string{LacksTicket, LacksSent}},
	} {
		if got := c.s.lacks(); !slices.Equal(got, c.want) {
			t.Errorf("%s lacks %v, and not %v", c.what, got, c.want)
		}
	}
}

// What was done in a step is read from the folder and from the notes of git, and never asked of the
// model. What was fetched is no work, and what lay there before is none either.
func TestTheWorkOfAStepIsRead(t *testing.T) {
	r, dir, _ := methodHouse(t)
	hasRemote(t, dir)
	_, info := r.Get("mine")
	since := time.Now().Add(-10 * time.Second)
	look := func(what string, want stepEnd) {
		t.Helper()
		got, err := r.workSince(t.Context(), info, since)
		if err != nil || got != want {
			t.Errorf("%s: %+v, %v; it is %+v", what, got, err, want)
		}
	}
	old := func(file string) {
		t.Helper()
		long := time.Now().Add(-time.Hour)
		if err := os.Chtimes(filepath.Join(dir, file), long, long); err != nil {
			t.Fatal(err)
		}
	}
	git(t, dir, "reflog", "expire", "--expire=all", "HEAD") // the first commit is as new as the test
	look("nothing", stepEnd{Remote: true})

	write(t, filepath.Join(dir, "a b\n'c.txt"), "x")
	look("a new file with an odd name", stepEnd{Worked: true, Files: 1, Remote: true})
	old("a b\n'c.txt")
	look("a file of before", stepEnd{Files: 1, Remote: true})
	write(t, filepath.Join(dir, ".agenity", "state.md"), "x")
	look("the notes of Agenity", stepEnd{Files: 1, Remote: true})
	if err := os.Remove(filepath.Join(dir, "a b\n'c.txt")); err != nil {
		t.Fatal(err)
	}

	write(t, filepath.Join(dir, "sub", "c.txt"), "x")
	git(t, dir, "add", "sub")
	git(t, dir, "commit", "-q", "-m", "second")
	look("a commit", stepEnd{Worked: true, Commits: true, Unsent: 1, Remote: true})
	git(t, dir, "push", "-q", "origin", "main")
	look("a commit that is sent", stepEnd{Worked: true, Commits: true, Remote: true})

	since = time.Now().Add(time.Second)
	time.Sleep(time.Until(since.Add(1100 * time.Millisecond)))
	look("later", stepEnd{Remote: true})
	if err := os.RemoveAll(filepath.Join(dir, "sub")); err != nil {
		t.Fatal(err)
	}
	look("a folder that is gone", stepEnd{Worked: true, Files: 1, Remote: true})
	git(t, dir, "checkout", "-q", "--", "sub")

	// Somebody else sends a commit, and the agent only fetches it.
	other := filepath.Join(t.TempDir(), "other")
	git(t, dir, "clone", "-q", "-b", "main", git(t, dir, "remote", "get-url", "origin"), other)
	write(t, filepath.Join(other, "d.txt"), "x")
	git(t, other, "add", ".")
	git(t, other, "commit", "-q", "-m", "third")
	git(t, other, "push", "-q", "origin", "HEAD:main")
	since = time.Now().Add(time.Second)
	time.Sleep(time.Until(since.Add(1100 * time.Millisecond)))
	git(t, dir, "pull", "-q", "origin", "main")
	look("a pull", stepEnd{Remote: true})
	if _, err := r.workSince(t.Context(), &SessionInfo{ID: "none", Name: "none", Cwd: t.TempDir()}, since); err == nil {
		t.Error("a folder without a repository has work in it")
	}
}

// The wish of the real walk: one page, made and shown, in no commit and without a ticket.
func TestAStepIsNotOverWithoutTicketAndCommit(t *testing.T) {
	r, dir, tickets := methodHouse(t)
	hasRemote(t, dir)
	r.HeardPerson(the("mine"))
	write(t, filepath.Join(dir, "index.html"), "x")
	wants(t, "the first step", r.StepEnds(t.Context(), the("mine")),
		"This is Agenity, not the person", "No ticket", "agenity.write_ticket", "1 file is in no commit", "push", "unless the person said otherwise")

	// It does that, and what it did for it is no new step.
	*tickets = []string{"#1"}
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-q", "-m", "a page #1")
	git(t, dir, "push", "-q", "origin", "main")
	wants(t, "its answer to that", r.StepEnds(t.Context(), the("mine")))
	if left := r.Undone(t.Context(), []string{"mine"}); len(left) > 0 {
		t.Errorf("all is done, and the project shows %v", left)
	}

	// The next wish is a new step, also for the ticket.
	movesLook(r, "mine", -2*time.Second)
	*tickets = nil
	r.HeardPerson(the("mine"))
	write(t, filepath.Join(dir, "a.txt"), "x")
	wants(t, "the next wish", r.StepEnds(t.Context(), the("mine")), "No ticket", "1 file")
}

func TestAReminderComesOnce(t *testing.T) {
	r, dir, _ := methodHouse(t)
	hasRemote(t, dir)
	write(t, filepath.Join(dir, "index.html"), "x")
	wants(t, "the first step", r.StepEnds(t.Context(), the("mine")), "No ticket")
	if left := r.Undone(t.Context(), []string{"mine"}); len(left) > 0 {
		t.Errorf("it has not answered yet, and the project shows %v", left)
	}
	wants(t, "it did nothing", r.StepEnds(t.Context(), the("mine")))
	if left := r.Undone(t.Context(), []string{"mine"}); !slices.Equal(left, []string{LacksTicket, LacksSent}) {
		t.Errorf("the project shows %v", left)
	}
	movesLook(r, "mine", -2*time.Second)
	write(t, filepath.Join(dir, "more.html"), "x")
	wants(t, "it goes on by itself", r.StepEnds(t.Context(), the("mine")))
	r.HeardPerson(the("mine"))
	movesLook(r, "mine", 4*time.Second)
	wants(t, "a question after that", r.StepEnds(t.Context(), the("mine")))

	// A person saves it by hand: the project says so without a step of an agent.
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-q", "-m", "by hand")
	git(t, dir, "push", "-q", "origin", "main")
	if left := r.Undone(t.Context(), []string{"mine"}); !slices.Equal(left, []string{LacksTicket}) {
		t.Errorf("a person sent it, and the project shows %v", left)
	}
}

// An agent that cannot send is not told at each step to do it.
func TestWhatCouldNotBeSentIsNotAskedForAgain(t *testing.T) {
	r, dir, tickets := methodHouse(t)
	*tickets = []string{"#1"}
	hasRemote(t, dir)
	commits := func() {
		write(t, filepath.Join(dir, "a.txt"), time.Now().String())
		git(t, dir, "commit", "-q", "-a", "-m", "x")
	}
	commits()
	wants(t, "a commit", r.StepEnds(t.Context(), the("mine")), "1 commit is not sent", "push")
	wants(t, "it could not", r.StepEnds(t.Context(), the("mine")))
	movesLook(r, "mine", -2*time.Second)
	r.Heard(the("mine"), "somebody")
	commits()
	wants(t, "the next step", r.StepEnds(t.Context(), the("mine")))
	movesLook(r, "mine", -2*time.Second)
	r.Heard(the("mine"), "somebody")
	write(t, filepath.Join(dir, "a.txt"), "again")
	wants(t, "a file", r.StepEnds(t.Context(), the("mine")), "1 file is in no commit")
}

func TestWhenNobodyIsReminded(t *testing.T) {
	for what, is := range map[string]func(d *desired){
		"a question":             nil,
		"all in order":           nil,
		"no repository":          nil,
		"a question is open":     nil,
		"an alert that asks":     nil,
		"a helper there at work": nil,
		"stopped":                func(d *desired) { d.stopped = true },
		"paused":                 func(d *desired) { d.paused = true },
		"at its limit":           func(d *desired) { d.rests = new(time.Now()) },
		"without its sign-in":    func(d *desired) { d.halt = &Halt{} },
		"handing over":           func(d *desired) { d.shift = &shift{} },
		"the lead of before":     func(d *desired) { d.led = "next" },
		"a check of a skill":     func(d *desired) { d.spec.trial = "full" },
		"its money used up":      func(d *desired) { d.spec.StatSheet.TokenBudgetUSD, d.spent.USD = 1, 2 },
		"a plan waits":           func(d *desired) { d.plan = &Plan{State: PlanWaits} },
	} {
		t.Run(what, func(t *testing.T) {
			r, dir, tickets := methodHouse(t)
			write(t, filepath.Join(dir, "index.html"), "x")
			r.mu.Lock()
			d := r.desired["mine"]
			if is != nil {
				is(d)
			}
			r.mu.Unlock()
			switch what {
			case "a question":
				if err := os.Remove(filepath.Join(dir, "index.html")); err != nil {
					t.Fatal(err)
				}
				r.mu.Lock()
				d.method = &method{At: time.Now().Add(time.Second)}
				r.mu.Unlock()
			case "all in order":
				*tickets = []string{"#1"}
				git(t, dir, "add", ".")
				git(t, dir, "commit", "-q", "-m", "x")
			case "no repository":
				if err := os.RemoveAll(filepath.Join(dir, ".git")); err != nil {
					t.Fatal(err)
				}
			case "a question is open":
				limitIs(t, r, "", limits.AgentsAsk, 1)
				r.HumanInbox("mine", "Shall the page be blue or green? ")
			case "an alert that asks":
				limitIs(t, r, "", limits.AgentsAsk, 1)
				r.HumanInbox("mine", "[question] Say which colour.")
			case "a helper there at work":
				joins(t, r, "helper", RoleWorker, dir, "mine")
				r.mu.Lock()
				r.activity["id-helper"] = &sessionActivity{last: time.Now(), recent: []recentChunk{{time.Now(), 9}}}
				r.mu.Unlock()
			}
			wants(t, what, r.StepEnds(t.Context(), the("mine")))
			if what == "a question is open" { // it is only put off
				r.HeardPerson(the("mine"))
				wants(t, "the person answered", r.StepEnds(t.Context(), the("mine")), "No ticket")
			}
		})
	}
}

// Who asks the person whether it works has to have sent it: else they are asked about something that
// is nowhere. That is all it is told until they have answered.
func TestWhatThePersonIsAskedAboutIsSent(t *testing.T) {
	for _, sends := range []bool{true, false} {
		r, dir, _ := methodHouse(t)
		limitIs(t, r, "", limits.AgentsAsk, 1)
		hasRemote(t, dir)
		r.HeardPerson(the("mine"))
		r.HumanInbox("mine", "What shall it say?")
		write(t, filepath.Join(dir, "index.html"), "x")
		wants(t, "nothing is ready", r.StepEnds(t.Context(), the("mine")))
		git(t, dir, "add", ".")
		git(t, dir, "commit", "-q", "-m", "a page")
		r.HumanInbox("mine", "The page is ready. Does it work?")
		said := r.StepEnds(t.Context(), the("mine"))
		wants(t, "it asks about the page", said, "1 commit is not sent", "push", "Write the person nothing about it")
		if strings.Contains(said, "ticket") {
			t.Errorf("it is told %q while the person thinks", said)
		}
		if sends {
			git(t, dir, "push", "-q", "origin", "main")
		}
		wants(t, "its answer to that", r.StepEnds(t.Context(), the("mine")))
		left := r.Undone(t.Context(), []string{"mine"})
		if want := !sends; slices.Contains(left, LacksSent) != want {
			t.Errorf("sent %v, and the project shows %v", sends, left)
		}
		r.HeardPerson(the("mine")) // they have answered: now the ticket of all of it is asked for
		said = r.StepEnds(t.Context(), the("mine"))
		wants(t, "after the answer", said, "No ticket")
		if strings.Contains(said, "push") {
			t.Errorf("sent %v, and it is told again: %q", sends, said)
		}
	}
}

func TestWhatWaitsForThePerson(t *testing.T) {
	for body, want := range map[string]bool{
		"Shall it be blue?": true, "**Shall it be blue?**\n": true, "[question] Say which colour.": true, "[stuck] I need a key.": true, "هل أبدأ؟": true,
		"The page is there.": false, "What you asked for (blue?) is there.": false, "[accomplishment] It is there.": false, "": false,
	} {
		if got := isQuestion(body); got != want {
			t.Errorf("%q: %v", body, got)
		}
	}
}

// Without a server there are no tickets, and where the server does not answer nobody knows.
func TestWhereThereIsNoTicketNobodyIsAskedForOne(t *testing.T) {
	r, dir, tickets := methodHouse(t)
	write(t, filepath.Join(dir, "index.html"), "x")
	*tickets = []string{"no server"}
	said := r.StepEnds(t.Context(), the("mine"))
	if wants(t, "no answer", said, "1 file is in no commit"); strings.Contains(said, "write_ticket") || strings.Contains(said, "push") {
		t.Errorf("it is told %q", said)
	}
	r, dir, _ = methodHouse(t)
	r.desired["mine"].repo = new("")
	write(t, filepath.Join(dir, "index.html"), "x")
	if said := r.StepEnds(t.Context(), the("mine")); strings.Contains(said, "write_ticket") {
		t.Errorf("it is told %q", said)
	}
}

// A helper makes no tickets: whoever may hears it at the end of its own next step.
func TestTheWorkOfAHelper(t *testing.T) {
	r, dir, _ := methodHouse(t)
	hasRemote(t, dir)
	own := filepath.Join(t.TempDir(), "own")
	git(t, dir, "worktree", "add", "-q", own)
	own, _ = filepath.EvalSymlinks(own)
	joins(t, r, "helper", RoleWorker, own, "mine")
	write(t, filepath.Join(own, "index.html"), "x")
	said := r.StepEnds(t.Context(), the("helper"))
	if wants(t, "the helper", said, "1 file is in no commit"); strings.Contains(said, "write_ticket") || strings.Contains(said, "push") {
		t.Errorf("a helper is told to make a ticket, or to send what its lead puts together: %q", said)
	}
	wants(t, "the helper did nothing", r.StepEnds(t.Context(), the("helper")))
	if left := r.Undone(t.Context(), []string{"mine", "helper"}); !slices.Equal(left, []string{LacksSaved}) {
		t.Errorf("the helper saved nothing, and the project shows %v", left)
	}
	git(t, own, "add", ".")
	git(t, own, "commit", "-q", "-m", "x")
	wants(t, "the helper did it", r.StepEnds(t.Context(), the("helper")))
	r.Heard(the("mine"), "somebody")
	said = r.StepEnds(t.Context(), the("mine"))
	if wants(t, "its lead", said, "No ticket"); strings.Contains(said, "commit") {
		t.Errorf("the lead is told of the files of its helper: %q", said)
	}

	// In the folder of its lead nobody knows whose the files are: the lead answers for them.
	r, dir, _ = methodHouse(t)
	joins(t, r, "helper", RoleWorker, dir, "mine")
	write(t, filepath.Join(dir, "index.html"), "x")
	wants(t, "a helper in the same folder", r.StepEnds(t.Context(), the("helper")))
	wants(t, "the lead of the folder", r.StepEnds(t.Context(), the("mine")), "No ticket", "1 file")
}

// What an agent was told stays known when Agenity starts again.
func TestTheMethodIsSaved(t *testing.T) {
	r, dir, _ := methodHouse(t)
	write(t, filepath.Join(dir, "index.html"), "x")
	r.StepEnds(t.Context(), the("mine"))
	r.mu.Lock()
	defer r.mu.Unlock()
	row, err := r.rowLocked(r.desired["mine"])
	if err != nil {
		t.Fatal(err)
	}
	if d, err := desiredOf(row); err != nil || d.method == nil || !slices.Equal(d.method.Told, []string{LacksTicket, LacksSaved}) || d.method.At.IsZero() {
		t.Errorf("it comes back with %+v, %v", d.method, err)
	}
}

// A program without a hook has ended its step when its screen is still. It is told in its terminal.
func TestAProgramWithoutAHookIsToldInItsTerminal(t *testing.T) {
	old := stillFor
	stillFor = 300 * time.Millisecond
	t.Cleanup(func() { stillFor = old })
	r := planHouse(t) // its program is cat, which shows what is typed
	someLead(t, r)
	_, info := r.Get("lead")
	git(t, info.Cwd, "init", "-q", "-b", "main")
	r.HoldMethod(t.Context(), func(context.Context, string, time.Time, map[int]bool) (bool, error) { return false, nil })
	shows := func() string {
		sess, _ := r.Get("lead")
		sub, screen, err := sess.Subscribe(1)
		if err != nil {
			t.Fatal(err)
		}
		sess.Unsubscribe(sub)
		return string(screen)
	}
	type look struct {
		printed, seen int64
		runs, still   bool
	}
	now := func() look {
		r.mu.Lock()
		defer r.mu.Unlock()
		d := r.wantedLocked("lead")
		printed, _, _, idle := r.activity[r.byName["lead"]].snapshot()
		return look{printed, d.seen, d.looked, idle >= stillFor.Seconds()}
	}
	// settles waits until its screen is still and Agenity has nothing more to look at there. What Agenity says about it
	// comes a moment later, and then the screen is not still any more: so it waits for that twice.
	settles := func() {
		t.Helper()
		for range 2 {
			until(t, "Agenity is done with the still screen", func() bool {
				was := now()
				r.looksAtSteps(t.Context())
				return was.still && !was.runs && now() == was
			})
			time.Sleep(stillFor)
		}
	}
	told := func() int { return strings.Count(shows(), "This is Agenity, not the person") }
	// works lets it write a file. Work counts from the next whole second on, and the test does not wait for that.
	works := func(name string) {
		t.Helper()
		path, later := filepath.Join(info.Cwd, name), time.Now().Add(2*time.Second)
		write(t, path, "x")
		if err := os.Chtimes(path, later, later); err != nil {
			t.Fatal(err)
		}
	}
	settles()
	works("index.html")
	sess, _ := r.Get("lead") // programs show something by themselves, and nobody has asked for that
	_, err := sess.Inject([]byte("welcome "))
	ok(t, err)
	settles()
	if strings.Contains(shows(), "This is Agenity") {
		t.Fatalf("nobody has written to it, and it is told: %s", shows())
	}
	r.typeTo(info.ID, "make a page")
	until(t, "it is told, and cat has repeated that", func() bool {
		r.looksAtSteps(t.Context())
		return told() == 2
	})
	settles()
	if n := told(); n != 2 {
		t.Errorf("it is told again, that stands there %d times: %s", n, shows())
	}

	// Its program has said that the step is over, and it was asked then. The still screen adds nothing.
	r.mu.Lock()
	lead := Caller{ID: r.wantedLocked("lead").id, Name: "lead"}
	r.mu.Unlock()
	r.Heard(lead, "somebody")
	works("more.html")
	r.typeTo(info.ID, "make another page")
	r.EndsTurn(lead, "It is there.")
	before := strings.Count(shows(), "This is Agenity")
	settles()
	if n := strings.Count(shows(), "This is Agenity"); n != before {
		t.Errorf("its program says when a step ends, and its terminal says it too: %s", shows())
	}
}

// Two work in one folder, and the lead ends its step while the other one is at work. Nobody can say then whose the
// files are, so it is looked at when that one is still, also when the program of the lead says when a step ends.
func TestAStepThatEndsBesideAnotherOneIsLookedAtLater(t *testing.T) {
	old := stillFor
	stillFor = 500 * time.Millisecond
	t.Cleanup(func() { stillFor = old })
	r := planHouse(t) // its program is cat, which shows what is typed
	lead := someLead(t, r)
	_, info := r.Get("lead")
	git(t, info.Cwd, "init", "-q", "-b", "main")
	helper, _, err := r.Spawn(SpawnSpec{Name: "helper", AgentSlug: "coder", Team: "x", Role: RoleWorker, Cwd: info.Cwd, ByPerson: true, StatSheet: AgentStatSheet{ModelTier: "house/small"}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Stop("helper") })
	r.HoldMethod(t.Context(), func(context.Context, string, time.Time, map[int]bool) (bool, error) { return false, nil })
	told := func() int {
		sess, _ := r.Get("lead")
		return strings.Count(string(sess.RingSnapshot()), "This is Agenity, not the person")
	}
	works := func(each int) {
		for range each {
			r.typeTo(helper.ID, "one more line")
			time.Sleep(100 * time.Millisecond)
			r.looksAtSteps(t.Context())
		}
	}
	r.typeTo(info.ID, "make a page")
	works(3)
	write(t, filepath.Join(info.Cwd, "index.html"), "x")
	r.EndsTurn(lead, "The helper goes on.")
	if said := r.StepEnds(t.Context(), lead); said != "" {
		t.Fatalf("the files can be of the helper, and it is told %q", said)
	}
	works(12) // for longer than a screen has to be still
	if told() != 0 {
		t.Fatal("it is told while the helper is at work")
	}
	settles := func() {
		for range 12 {
			time.Sleep(200 * time.Millisecond)
			r.looksAtSteps(t.Context())
		}
	}
	settles()
	n := told()
	if n == 0 {
		t.Fatal("nobody has looked at what it left")
	}
	r.EndsTurn(lead, "I leave it so.")
	r.StepEnds(t.Context(), lead)
	settles()
	if told() != n {
		t.Error("it is told again")
	}
}
