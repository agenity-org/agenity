package runtime

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/agenity-org/agenity/internal/persistence"
)

// store puts another store between the daemon and its own.
func store(r *Runtime, other func(persistence.DesiredAgentRepository) persistence.DesiredAgentRepository) (back func()) {
	r.mu.Lock()
	defer r.mu.Unlock()
	good := r.desiredRepo
	r.desiredRepo = other(good)
	return func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		r.desiredRepo = good
	}
}

func diskIsFull(good persistence.DesiredAgentRepository) persistence.DesiredAgentRepository {
	return full{good}
}

func ok(t *testing.T, errs ...error) {
	t.Helper()
	if err := errors.Join(errs...); err != nil {
		t.Fatal(err)
	}
}

func (p *place) saved() (agents []*persistence.DesiredAgent, teams []*persistence.Team) {
	p.t.Helper()
	agents, err := p.store.DesiredAgents().List(context.Background())
	ok(p.t, err)
	teams, err = p.store.DesiredAgents().Teams(context.Background())
	ok(p.t, err)
	return agents, teams
}

type noTeams struct {
	persistence.DesiredAgentRepository
}

func (noTeams) Teams(context.Context) ([]*persistence.Team, error) {
	return nil, errors.New("database is locked")
}

// The agents can be read and the teams cannot. Then none comes back, and nothing that
// happens until the next start touches what is saved.
func TestTeamsThatCannotBeRead(t *testing.T) {
	p := newPlace(t)
	first := p.daemon()
	p.start(first, SpawnSpec{Name: "a", Team: "crew"})
	join(t, first, "a", "crew", RoleMemberOrchestrator, "")
	join(t, first, "a", "others", "tester", "")
	ok(t, first.UpdateTeam("crew", "", TopologyMesh), first.SetTeamText("crew", "The plan."))
	first.Shutdown(10 * time.Second)
	agents, all := p.saved()

	second := p.daemon()
	store(second, func(good persistence.DesiredAgentRepository) persistence.DesiredAgentRepository { return noTeams{good} })
	if err := second.LoadAgents(context.Background(), true); err == nil || !strings.Contains(err.Error(), "database is locked") {
		t.Fatalf("it says %v", err)
	}
	bring(t, second)
	time.Sleep(300 * time.Millisecond)
	if n := len(second.Waiting()); n != 0 || len(running(second)) != 0 || len(second.ListTeams()) != 0 {
		t.Errorf("%d wait, %v run, teams %v", n, running(second), teams(second))
	}
	p.start(second, SpawnSpec{Name: "a", Team: "crew", Member: true})
	p.start(second, SpawnSpec{Name: "b", Team: "others", Member: true})
	ok(t, second.UpdateTeam("others", "crew 2", ""), second.Stop("a"), second.DeleteTeam("", "crew"))
	second.Shutdown(10 * time.Second)
	if now, teams := p.saved(); !reflect.DeepEqual(now, agents) || !reflect.DeepEqual(teams, all) {
		t.Errorf("what is saved changed: %+v %+v, was %+v %+v", now, teams, agents, all)
	}
	third := p.next()
	p.same(third, map[string]string{"crew": "mesh:a orchestrator", "others": "hub:a tester"})
	if _, text, err := third.TeamText("crew"); err != nil || text != "The plan." {
		t.Errorf("the text of crew is %q, %v", text, err)
	}
}

// What could not be saved is saved with the next change, whatever that is, or when
// Agenity ends. Until then the next daemon has the state of before, as a whole.
func TestWhatIsNotSavedIsSavedLater(t *testing.T) {
	for what, later := range map[string]func(r *Runtime) error{
		"with another change": func(r *Runtime) error { return r.Pause("other", true) },
		"at the end":          func(r *Runtime) error { r.Shutdown(10 * time.Second); return nil },
	} {
		t.Run(what, func(t *testing.T) {
			p := newPlace(t)
			r := p.daemon()
			infos := map[string]*SessionInfo{}
			for _, name := range []string{"a", "b", "gone", "other"} {
				spec := SpawnSpec{Name: name, Team: "crew", Member: true, Role: "tester"}
				if name == "gone" {
					spec.AgentArgs = []string{"a task"} // else it is only stopped at its end
				}
				infos[name] = p.start(r, spec)
			}
			before, talk := teams(r), uuid.NewString()
			works := store(r, diskIsFull)
			// Each of the two gets the name that the other one had.
			ok(t, r.UpdateTeam("crew", "new", TopologyMesh), r.Rename(Doer{}, "a", "x"), r.Rename(Doer{}, "b", "a"), r.Rename(Doer{}, "x", "b"))
			join(t, r, "a", "guests", "guest", "")
			p.notes(r, infos["a"], talk) // the one that is called b now
			r.List()
			types(t, r, "gone", "/exit")
			until(t, "gone is not wanted any more", func() bool { return in(r, "gone", "") == "" })
			p.start(r, SpawnSpec{Name: "gone", Team: "small", Member: true})
			after := teams(r)
			p.same(p.next(), before)

			works()
			ok(t, later(r))
			next := p.next()
			p.same(next, after)
			if got := in(next, "gone", ""); got != "small worker" {
				t.Errorf("the new agent called gone is %q", got)
			}
			if got := talkOf(next, "b"); got != talk {
				t.Errorf("b is in the conversation %s, want %s", got, talk)
			}
			if next.wantedLocked("b").id != infos["a"].AgentID {
				t.Error("a and b are the wrong way round")
			}
		})
	}
	// At the end also when nobody ran.
	p := newPlace(t)
	r := p.daemon()
	works := store(r, diskIsFull)
	_, _, err := r.CreateTeam("crew", "", TopologyMesh)
	works()
	r.Shutdown(time.Second)
	ok(t, err)
	p.same(p.next(), teams(r))
}

// A stop that could not be saved at first. What happens until the agent has ended can
// change that.
func TestAStopThatIsSavedLater(t *testing.T) {
	for what, during := range map[string]func(p *place, r *Runtime, works func()){
		"another change was saved":  func(p *place, r *Runtime, works func()) { works(); ok(p.t, r.Pause("b", true)) },
		"a new one has the name":    func(p *place, r *Runtime, works func()) { _ = r.Rename(Doer{}, "c", "a") }, // not saved either
		"and that one can be saved": func(p *place, r *Runtime, works func()) { works(); ok(p.t, r.Rename(Doer{}, "c", "a")) },
	} {
		t.Run(what, func(t *testing.T) {
			p := newPlace(t)
			r := p.daemon()
			p.start(r, SpawnSpec{Name: "a", Team: "crew"})
			p.start(r, SpawnSpec{Name: "b", Team: "crew"})
			p.start(r, SpawnSpec{Name: "c", Team: "small"})
			works := store(r, diskIsFull)
			var once sync.Once
			r.containerRuntime.(*fakeContainerRuntime).during = func() { once.Do(func() { during(p, r, works) }) }
			err := r.Stop("a")
			if wrong := what == "a new one has the name"; errors.Is(err, ErrNotSaved) != wrong || !wrong && err != nil {
				t.Errorf("the stop says %v", err)
			}
			if len(r.Waiting()) != 0 {
				t.Errorf("it is listed: %+v", r.Waiting()[0])
			}
			works()
			ok(t, r.Pause("b", false))
			rows, _ := p.saved()
			for _, row := range rows {
				if row.Name == "a" && (what == "another change was saved" || !strings.Contains(string(row.Spec), `"team":"small"`)) {
					t.Errorf("the one that was stopped is saved: %s", row.Spec)
				}
			}
		})
	}
}

// A team gets a name that another one had. Each has a text of its own, and what a
// person wrote is never lost.
func TestATeamWithTheNameOfAnother(t *testing.T) {
	p := newPlace(t)
	r := p.daemon()
	made := func(r *Runtime, name, file string) {
		t.Helper()
		if _, created, err := r.CreateTeam(name, file, ""); err != nil || !created {
			t.Fatalf("%s: %v, %v", name, created, err)
		}
	}
	is := func(r *Runtime, team, want string) {
		t.Helper()
		r.materializeTeamCanon(team)
		if _, text, err := r.TeamText(team); err != nil || text != want && (want != "" || !ownTeamText(text)) {
			t.Errorf("the text of %s is %.200q, %v, want %q", team, text, err, want)
		}
	}
	made(r, "crew", "")
	ok(t, r.SetTeamText("crew", "The first crew."), r.UpdateTeam("crew", "first", ""))
	ok(t, r.SetTeamText("crew", "Nobody is in it yet.")) // there is no such team
	is(r, "first", "The first crew.")
	made(r, "crew", "")
	ok(t, r.SetTeamText("crew", "The second crew."), r.UpdateTeam("crew", "second", ""))
	made(r, "crew", "")
	for _, r := range []*Runtime{r, p.next()} {
		is(r, "first", "The first crew.")
		is(r, "second", "The second crew.")
		is(r, "crew", "")
	}

	// A deleted one takes its text along, and what a person wrote lies beside it.
	ok(t, r.DeleteTeam("", "first"))
	made(r, "first", "")
	is(r, "first", "")
	ok(t, r.DeleteTeam("", "first"), r.DeleteTeam("", "crew"))
	made(r, "crew", "") // the usual place is free again
	is(r, "crew", "")
	if path, _, _ := r.TeamText("crew"); path != filepath.Join(p.state, "teams", "crew", "CLAUDE.md") {
		t.Errorf("the text lies in %s", path)
	}
	aside, err := filepath.Glob(filepath.Join(p.state, "teams", "crew", "CLAUDE.md.until-*"))
	if err != nil || len(aside) != 1 {
		t.Fatalf("beside it lies %v, %v", aside, err)
	}
	if b, err := os.ReadFile(aside[0]); err != nil || string(b) != "The first crew." {
		t.Errorf("the text of the deleted team is %q, %v", b, err)
	}

	// A file that a person chose stays where it is, and one that two teams have too.
	theirs := filepath.Join(p.folder, "RULES.md")
	write(t, theirs, "Be kind.")
	made(r, "own", theirs)
	made(r, "guest", filepath.Join(p.state, "teams", "second", "..", "crew", "2", "CLAUDE.md"))
	ok(t, r.DeleteTeam("", "own"), r.DeleteTeam("", "guest"))
	is(r, "second", "The second crew.")
	for _, in := range []string{"shared/RULES.md", "shared/old/CLAUDE.md", "CLAUDE.md", "../CLAUDE.md"} { // beside the texts of Agenity
		theirs := filepath.Join(p.state, "teams", in)
		write(t, theirs, "Be kind.")
		made(r, "own", theirs)
		ok(t, r.DeleteTeam("", "own"))
		if b, err := os.ReadFile(theirs); err != nil || string(b) != "Be kind." {
			t.Errorf("the person's file %s is %q, %v", in, b, err)
		}
	}
	if b, err := os.ReadFile(theirs); err != nil || string(b) != "Be kind." {
		t.Errorf("the person's file is %q, %v", b, err)
	}
}

// A team whose deletion cannot be saved stays as it is, with its text: the next daemon
// has it too.
func TestATeamThatCannotBeDeleted(t *testing.T) {
	p := newPlace(t)
	first := p.daemon()
	p.start(first, SpawnSpec{Name: "a", Team: "small"})
	first.Shutdown(5 * time.Second)
	r := p.next() // a is listed, and a new one takes its name below
	p.start(r, SpawnSpec{Name: "b", Team: "small"})
	join(t, r, "a", "crew", "tester", "look twice")
	join(t, r, "b", "crew", "guest", "")
	ok(t, r.UpdateTeam("crew", "", TopologyMesh), r.SetTeamText("crew", "The plan."))
	looks := 0
	r.spawner = watching{failing{r.spawner, errors.New("no process")}, func() {
		looks++
		works := store(r, diskIsFull)
		defer works()
		if err := r.DeleteTeam("", "crew"); !errors.Is(err, ErrNotSaved) || !strings.Contains(err.Error(), `the team "crew" stays`) {
			t.Errorf("it says %v", err)
		}
	}}
	if _, _, err := r.Spawn(SpawnSpec{Name: "a", Team: "small", AgentSlug: "claude-code", Cwd: p.folder}); err == nil || looks != 1 {
		t.Fatalf("it started: %v, %d", err, looks)
	}
	for _, r := range []*Runtime{r, p.next()} {
		if got := teams(r)["crew"]; got != "mesh:a tester look twice, b guest" {
			t.Errorf("crew is %q", got)
		}
		if _, text, err := r.TeamText("crew"); err != nil || text != "The plan." {
			t.Errorf("its text is %q, %v", text, err)
		}
	}
	ok(t, r.DeleteTeam("", "crew"))
	if next := p.next(); teams(r)["crew"] != "" || teams(next)["crew"] != "" {
		t.Errorf("it is there: %v, %v", teams(r), teams(next))
	}
	if _, _, err := r.TeamText("crew"); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("its text is there: %v", err)
	}
}

// One row that cannot be made keeps no other one from being saved, and is saved when it
// can be made.
func TestARowThatCannotBeMade(t *testing.T) {
	p := newPlace(t)
	r := p.daemon()
	p.start(r, SpawnSpec{Name: "odd", Team: "crew", Member: true, StatSheet: AgentStatSheet{TokenBudgetUSD: math.Inf(1)}})
	about := func(name string) (n int) {
		for _, e := range noted(r, "agent_not_saved") {
			if strings.Contains(e, "a change of "+name) {
				n++
			}
		}
		return n
	}
	if about("odd") == 0 {
		t.Error("nobody hears of it")
	}
	p.start(r, SpawnSpec{Name: "a", Team: "crew", Member: true})
	p.start(r, SpawnSpec{Name: "b", Team: "crew", Member: true})
	join(t, r, "a", "crew", "tester", "")
	_, _, err := r.CreateTeam("another", "", TopologyMesh)
	ok(t, err, r.Stop("b"))
	p.same(p.next(), map[string]string{"another": "mesh:", "crew": "hub:a tester"})
	if n := about("a") + about("b") + about("the team"); n != 0 {
		t.Errorf("%d events about what was saved", n)
	}
	works := store(r, diskIsFull)
	join(t, r, "a", "crew", "scribe", "")
	works()
	if about("a") != 1 {
		t.Errorf("%d events about a, whose change was not saved", about("a"))
	}
	ok(t, r.UpdateStatSheet("odd", AgentStatSheet{TokenBudgetUSD: 5}))
	p.same(p.next(), map[string]string{"another": "mesh:", "crew": "hub:a scribe, odd worker"})
}

// Agenity ends while a new agent starts in the place of a listed one. Whenever it is
// killed, one of the two is saved, and at the end the listed one is there again.
func TestTheDaemonEndsDuringAStart(t *testing.T) {
	p := newPlace(t)
	first := p.daemon()
	p.start(first, SpawnSpec{Name: "a", Team: "crew", Role: "tester", Member: true})
	first.Shutdown(5 * time.Second)
	r := p.next()
	r.spawner = watching{r.spawner, func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		r.stopping = true
	}}
	looks := 0
	r.containerRuntime.(*fakeContainerRuntime).during = func() {
		looks++
		if got := in(p.next(), "a", ""); got != "small worker" && got != "crew tester" {
			t.Errorf("killed now, a is %q", got)
		}
	}
	if _, _, err := r.Spawn(SpawnSpec{Name: "a", Team: "small", Member: true, AgentSlug: "claude-code", Cwd: p.folder}); !errors.Is(err, errStopping) || looks == 0 {
		t.Fatalf("the start says %v, %d looks", err, looks)
	}
	p.same(p.next(), map[string]string{"crew": "hub:a tester"})
}

// What somebody changes on an agent while it starts counts for its session too, and stays.
func TestWhatChangesDuringAStart(t *testing.T) {
	for what, c := range map[string]struct {
		do            func(r *Runtime) error
		session, team string
	}{
		"its role":             {func(r *Runtime) error { _, err := r.JoinTeam("a", "crew", "reviewer", ""); return err }, "crew reviewer", "crew reviewer"},
		"it gets rounds":       {func(r *Runtime) error { _, err := r.JoinTeam("a", "crew", "shepherd", ""); return err }, "crew shepherd", "crew shepherd"},
		"it leaves":            {func(r *Runtime) error { r.LeaveTeam("a", "crew"); return nil }, " worker", ""},
		"the name of the team": {func(r *Runtime) error { return r.UpdateTeam("crew", "new", "") }, "new tester", "new tester"},
	} {
		for _, back := range []bool{false, true} {
			t.Run(fmt.Sprint(what, ", it comes back: ", back), func(t *testing.T) {
				p := newPlace(t)
				r := p.daemon()
				spec := SpawnSpec{Name: "a", Team: "crew", Role: "tester", Member: true}
				if back {
					p.start(r, spec)
					r.Shutdown(5 * time.Second)
					r = p.next()
				}
				var once sync.Once
				r.spawner = watching{r.spawner, func() { once.Do(func() { ok(t, c.do(r)) }) }}
				if back {
					_, err := r.Start("a")
					ok(t, err)
				} else {
					p.start(r, spec)
				}
				ok(t, r.Pause("a", true)) // that saves it once more
				for _, r := range []*Runtime{r, p.next()} {
					if a, b := listed(r, "a"), in(r, "a", ""); a != c.session || b != c.team {
						t.Errorf("the session is %q and the member %q, want %q and %q", a, b, c.session, c.team)
					}
				}
				_, info := r.Get("a")
				if want := map[bool][]string{true: {"crew"}}[strings.HasSuffix(c.session, "shepherd")]; !slices.Equal(info.Shepherding, want) {
					t.Errorf("it looks after %q, want %q", info.Shepherding, want)
				}
				for _, e := range noted(r, "spawn") {
					if !back && !strings.Contains(e, strings.Replace(c.session, " ", ", role=", 1)) {
						t.Errorf("the event says %q", e)
					}
				}
			})
		}
	}
}

// listed is the team and the role of an agent as the list shows them.
func listed(r *Runtime, name string) string {
	runs, waits := r.Agents()
	for _, info := range append(runs, waits...) {
		if info.Name == name {
			return info.Team + " " + string(info.Role)
		}
	}
	return ""
}

// A team that a start made, and that somebody arranges meanwhile, stays when the start fails.
func TestATeamThatSomebodyArranges(t *testing.T) {
	for what, c := range map[string]struct {
		do   func(r *Runtime) error
		want string
	}{
		"asked for": {func(r *Runtime) error { _, _, err := r.CreateTeam("crew", "", ""); return err }, "hub:"},
		"arranged":  {func(r *Runtime) error { return r.UpdateTeam("crew", "", TopologyMesh) }, "mesh:"},
		"its text":  {func(r *Runtime) error { return r.SetTeamText("crew", "The plan.") }, "hub:"},
		"by nobody": {func(r *Runtime) error { return nil }, ""},
		"by another": {func(r *Runtime) error {
			_, _, err := r.CreateTeam("other", "", "")
			return errors.Join(err, r.UpdateTeam("other", "", TopologyMesh), r.DeleteTeam("", "other"))
		}, ""},
	} {
		t.Run(what, func(t *testing.T) {
			p := newPlace(t)
			r := p.daemon()
			r.spawner = watching{failing{r.spawner, errors.New("no process")}, func() { ok(t, c.do(r)) }}
			if _, _, err := r.Spawn(SpawnSpec{Name: "a", Team: "crew", Member: true, AgentSlug: "claude-code", Cwd: p.folder}); err == nil {
				t.Fatal("it started")
			}
			for _, r := range []*Runtime{r, p.next()} {
				if got := teams(r)["crew"]; got != c.want {
					t.Errorf("crew is %q, want %q", got, c.want)
				}
			}
		})
	}
	// Somebody asks for it before the start is saved.
	p := newPlace(t)
	r := p.daemon()
	_, err := r.reserve(SpawnSpec{Name: "a", Team: "crew", Member: true, AgentSlug: "claude-code", Cwd: p.folder})
	ok(t, err)
	defer r.starts.Done()
	_, _, err = r.CreateTeam("crew", "", "")
	ok(t, err)
	p.same(p.next(), map[string]string{"crew": "hub:"})
}

// A text that Agenity cannot read is not its own to replace.
func TestATextThatCannotBeRead(t *testing.T) {
	p := newPlace(t)
	r := p.daemon()
	long, closed := filepath.Join(p.folder, "LONG.md"), filepath.Join(p.folder, "CLOSED.md")
	texts := map[string]string{long: strings.Repeat("Be kind. A person wrote this.\n", 40000), closed: "Be kind."}
	for path, text := range texts {
		write(t, path, text)
		_, _, err := r.CreateTeam(filepath.Base(path), path, "")
		ok(t, err)
	}
	ok(t, os.Chmod(closed, 0o200)) // it can be written
	for path, text := range texts {
		r.materializeTeamCanon(filepath.Base(path))
		ok(t, os.Chmod(path, 0o600))
		if b, err := os.ReadFile(path); err != nil || string(b) != text {
			t.Errorf("%s is %.60q now, %v", path, b, err)
		}
	}
}

// The start of an agent fails that was to take the place of a listed one. Meanwhile
// its team was deleted and made anew, or got another name, and somebody joined.
func TestATeamChangesWhileAStartFails(t *testing.T) {
	for what, c := range map[string]struct {
		do   func(r *Runtime) error
		want map[string]string
	}{
		"deleted": {func(r *Runtime) error {
			if err := r.DeleteTeam("", "crew"); err == nil || !strings.Contains(err.Error(), "remove the agent first") {
				return fmt.Errorf("the team of the listed one is deleted: %v", err)
			}
			if err := r.DeleteTeam("", "guests"); err != nil {
				return err
			}
			_, _, err := r.CreateTeam("guests", "", TopologyMesh)
			return err
		}, map[string]string{"crew": "hub:boss orchestrator", "guests": "mesh:"}},
		"renamed": {func(r *Runtime) error {
			return errors.Join(r.UpdateTeam("crew", "crew 2", ""), r.UpdateTeam("guests", "guests 2", ""))
		}, map[string]string{"crew 2": "hub:boss orchestrator", "guests 2": "hub:boss tester"}},
	} {
		t.Run(what, func(t *testing.T) {
			p := newPlace(t)
			first := p.daemon()
			p.start(first, SpawnSpec{Name: "boss", Team: "crew", Role: "orchestrator", Member: true})
			join(t, first, "boss", "guests", "tester", "")
			first.Shutdown(5 * time.Second)

			r := p.next()
			sees := func(when string) {
				t.Helper()
				p.same(r, c.want)
				next := p.next() // when the daemon is killed now
				p.same(next, c.want)
				if n := len(next.Waiting()); n != 1 {
					t.Errorf("%s: %d agents", when, n)
				}
			}
			// Before the new one begins, and once more while its process is made.
			spec := SpawnSpec{Name: "boss", Team: "new", Role: "guest", Member: true, AgentSlug: "claude-code", Cwd: p.folder}
			d, err := r.reserve(spec)
			ok(t, err)
			ok(t, c.do(r))
			_, err = r.JoinTeam("boss", "guests of the new one", "guest", "")
			ok(t, err, r.DeleteTeam("", "guests of the new one"))
			if now := p.next(); in(now, "boss", "") != in2(c.want) {
				t.Errorf("killed before the start, boss is %q", in(now, "boss", ""))
			}
			r.giveBack("boss", "", d, true)
			r.starts.Done()
			sees("after the first one")

			looks := 0
			r.spawner = watching{failing{r.spawner, errors.New("no process")}, func() {
				looks++
				if got := in(p.next(), "boss", ""); got != "new guest" {
					t.Errorf("killed during the start, boss is %q", got)
				}
			}}
			if _, _, err := r.Spawn(spec); err == nil || looks != 1 {
				t.Fatalf("it started: %v, %d", err, looks)
			}
			sees("after the second one")
		})
	}
}

// in2 is what boss is in the teams that are wanted, as in says it.
func in2(want map[string]string) string {
	var all []string
	for _, name := range []string{"crew", "crew 2", "guests", "guests 2"} {
		if _, role, is := strings.Cut(want[name], ":boss "); is {
			all = append(all, name+" "+role)
		}
	}
	return strings.Join(all, ", ")
}

// Who starts an agent in a team says what it is there, and that is saved before there
// is a process. A start that fails leaves nothing behind.
func TestAnAgentStartsAsAMember(t *testing.T) {
	p := newPlace(t)
	r := p.daemon()
	good := r.spawner
	look := func() {
		if _, saved := p.saved(); len(saved) != 1 || saved[0].Name != "crew" {
			t.Errorf("the teams that are saved during the start are %v", saved)
		}
		if next := p.next(); teams(next)["crew"] != "hub:a reviewer look twice" {
			t.Errorf("killed during the start: %v", teams(next))
		}
	}
	r.spawner = watching{good, func() { look() }}
	p.start(r, SpawnSpec{Name: "a", Team: "crew", Role: "reviewer", Member: true, MemberBrief: "look twice"})
	look = func() {}
	if !r.LeaveTeam("a", "crew") {
		t.Error("a was not in it")
	}
	again, err := r.Restart(Doer{}, "a")
	ok(t, err)
	if got := in(r, "a", ""); got != "" || again.Role != RoleWorker {
		t.Errorf("it left, and after a restart it is %q, %s", got, again.Role)
	}
	p.start(r, SpawnSpec{Name: "outside", Team: "crew"})
	r.spawner = failing{good, errors.New("no process")}
	for _, team := range []string{"crew", "another"} {
		if _, _, err := r.Spawn(SpawnSpec{Name: "b", Team: team, Member: true, AgentSlug: "claude-code", Cwd: p.folder}); err == nil {
			t.Fatal("it started")
		}
	}
	p.same(r, map[string]string{"crew": "hub:"})
	p.same(p.next(), map[string]string{"crew": "hub:"})
}

// An agent has one role in its own team, whoever gives it: that is what the list
// shows, what the team says, and what the next daemon starts it with.
func TestAnAgentHasOneRoleInItsTeam(t *testing.T) {
	p := newPlace(t)
	r := p.daemon()
	p.start(r, SpawnSpec{Name: "a", Team: "crew", Role: "reviewer", Member: true})
	p.start(r, SpawnSpec{Name: "outside", Team: "crew", Role: "reviewer"})
	is := func(r *Runtime, name, role, member string) {
		t.Helper()
		if got := listed(r, name); got != role || in(r, name, "") != member {
			t.Errorf("%s is %q and as a member %q, want %q and %q", name, got, in(r, name, ""), role, member)
		}
	}
	both := func(name, role, member string) {
		t.Helper()
		is(r, name, role, member)
		is(p.next(), name, role, member)
	}
	both("a", "crew reviewer", "crew reviewer")
	join(t, r, "a", "crew", "tester", "")
	both("a", "crew tester", "crew tester")
	join(t, r, "a", "others", "guest", "") // that is another team
	both("a", "crew tester", "crew tester, others guest")
	ok(t, r.Assign("a", "crew", "reviewer"))
	both("a", "crew reviewer", "crew reviewer, others guest")
	// Without a role it keeps the one it has there.
	join(t, r, "a", "crew", "", "look twice")
	both("a", "crew reviewer", "crew reviewer look twice, others guest")
	ok(t, r.Assign("a", "crew", ""), r.Assign("a", "others", "")) // that moves it
	both("a", "others guest", "others guest")
	join(t, r, "a", "fourth", "", "")
	ok(t, r.Assign("a", "third", "")) // a new one is a worker, and it stays in the fourth
	both("a", "third worker", "fourth worker, third worker")
	if !r.LeaveTeam("a", "fourth") || r.LeaveTeam("a", "fourth") {
		t.Error("a was not in it, or still is")
	}
	ok(t, r.Assign("a", "others", "tester"))
	both("a", "others tester", "others tester")
	if !r.LeaveTeam("a", "others") {
		t.Error("a was not in it")
	}
	both("a", " worker", "") // in none, whoever starts it
	join(t, r, "a", "crew", "", "")
	both("a", "crew worker", "crew worker")
	if !r.LeaveTeam("a", "crew") {
		t.Error("a was not in it")
	}
	ok(t, r.Assign("a", "others", "tester"))
	both("a", "others tester", "")
	join(t, r, "outside", "crew", "", "")
	both("outside", "crew reviewer", "crew reviewer")
	join(t, r, "outside", "crew", "tester", "")
	both("outside", "crew tester", "crew tester")
	r.Shutdown(10 * time.Second)

	// The same while it waits to come back.
	r = p.next()
	join(t, r, "outside", "crew", "scribe", "")
	both("outside", "crew scribe", "crew scribe")

	// A row can name two.
	for _, c := range []struct{ role, member, want string }{
		{"worker", "reviewer", "reviewer"}, {"reviewer", "tester", "tester"}, {"reviewer", "", "worker"},
	} {
		row := &persistence.DesiredAgent{AgentID: uuid.NewString(), Name: "before", CreatedAt: time.Now(),
			Spec: []byte(fmt.Sprintf(`{"agent":"claude-code","team":"crew","role":%q,"member":%q,"home":"before"}`, c.role, c.member))}
		ok(t, p.store.DesiredAgents().Change(context.Background(), persistence.DesiredChange{SaveAgents: []*persistence.DesiredAgent{row}}))
		is(p.next(), "before", "crew "+c.want, "crew "+c.want)
		ok(t, p.store.DesiredAgents().Change(context.Background(), persistence.DesiredChange{RemoveAgents: []string{row.AgentID}}))
	}
}

// Each of the agents went into the conversation that the one before it had left, and
// Agenity ended before it looked. All notes count, in whatever order they are read, and
// are saved in one step with a limit.
func TestNotesThatDependOnEachOther(t *testing.T) {
	p := newPlace(t)
	first := p.daemon()
	const n = 6
	var infos []*SessionInfo
	for i := range n {
		infos = append(infos, p.start(first, SpawnSpec{Name: fmt.Sprint("a", i)}))
	}
	want := map[string]string{"a0": uuid.NewString()}
	for i, info := range infos {
		if i > 0 {
			want[info.Name] = infos[i-1].ClaudeUUID
		}
		p.notes(first, info, want[info.Name])
	}
	for range 8 { // the order in a map is another one each time
		r := p.next()
		var all []persistence.DesiredChange
		limited := true
		store(r, func(good persistence.DesiredAgentRepository) persistence.DesiredAgentRepository {
			return withLimit{counting{full{good}, &all}, &limited}
		})
		r.List()
		for name, talk := range want {
			if got := talkOf(r, name); got != talk {
				t.Errorf("%s is in %s, want %s", name, got, talk)
			}
		}
		if len(all) != 1 || len(all[0].SaveAgents) != n {
			t.Errorf("saved in %d steps", len(all))
		}
		if !limited {
			t.Error("a disk that gives no answer holds everybody up")
		}
	}
}

type withLimit struct {
	persistence.DesiredAgentRepository
	all *bool
}

func (w withLimit) Change(ctx context.Context, c persistence.DesiredChange) error {
	at, has := ctx.Deadline()
	*w.all = *w.all && has && time.Until(at) <= 5*time.Second
	return w.DesiredAgentRepository.Change(ctx, c)
}

// A note that was read counts for nobody else: not for the next start of the agent, and
// not for a new agent with its name.
func TestANoteOfAnEarlierStart(t *testing.T) {
	p := newPlace(t)
	r := p.daemon()
	old := uuid.NewString()
	is := func(name, want string) {
		t.Helper()
		if _, info := r.Get(name); info.ClaudeUUID != want || talkOf(r, name) != want {
			t.Errorf("%s is in %s and %s, want %s", name, info.ClaudeUUID, talkOf(r, name), want)
		}
	}
	for _, name := range []string{"restarted", "replaced"} {
		p.notes(r, p.start(r, SpawnSpec{Name: name}), old)
		read := r.readTalks()
		if len(read) == 0 || read[0].talk != old {
			t.Fatalf("read was %+v", read)
		}
		var now *SessionInfo
		if name == "restarted" {
			var err error
			now, err = r.Restart(Doer{}, name)
			ok(t, err)
		} else {
			ok(t, r.Stop(name))
			now = p.start(r, SpawnSpec{Name: name})
		}
		r.takeTalks(read)
		is(name, now.ClaudeUUID)
		ok(t, r.Stop(name))
	}
}

// The source of a handoff begins another conversation while the target stops.
func TestAHandoffTakesTheLastConversation(t *testing.T) {
	for _, said := range []bool{true, false} {
		p := newPlace(t)
		r := p.daemon()
		from, to := p.start(r, SpawnSpec{Name: "from"}), p.start(r, SpawnSpec{Name: "to"})
		p.talked(from)
		after := *from
		after.ClaudeUUID = uuid.NewString()
		var once sync.Once
		r.containerRuntime.(*fakeContainerRuntime).during = func() {
			once.Do(func() {
				p.notes(r, from, after.ClaudeUUID)
				if said {
					p.talked(&after)
				}
			})
		}
		info, err := r.Handoff(Doer{}, "from", "to")
		ok(t, err)
		want, tell := after.ClaudeUUID, 0
		if !said {
			want, tell = from.ClaudeUUID, 1
		}
		if info.ClaudeUUID != want || !info.Resumed || len(noted(r, "handoff-incomplete")) != tell {
			t.Errorf("something was said: %v: it goes on with %s, want %s; %q", said, info.ClaudeUUID, want, noted(r, "handoff-incomplete"))
		}
		copied := *to
		copied.ClaudeUUID = want
		if _, err := os.Stat(filepath.Join(talkDirs(copied.AgentHomeDir, copied.Cwd, copied.folder)[0], want+".jsonl")); err != nil {
			t.Error(err)
		}
	}
	// It began another one before, and nothing was said in the first.
	p := newPlace(t)
	r := p.daemon()
	from, _ := p.start(r, SpawnSpec{Name: "from"}), p.start(r, SpawnSpec{Name: "to"})
	after := *from
	after.ClaudeUUID = uuid.NewString()
	p.talked(&after)
	p.notes(r, from, after.ClaudeUUID)
	info, err := r.Handoff(Doer{}, "from", "to")
	ok(t, err)
	if info.ClaudeUUID != after.ClaudeUUID {
		t.Errorf("it goes on with %s, want %s", info.ClaudeUUID, after.ClaudeUUID)
	}
}

// The list of the dashboard makes no folder, and a note goes with its agent.
func TestTheListLeavesNothingBehind(t *testing.T) {
	p := newPlace(t)
	r := p.daemon()
	r.containerRuntime = &PodmanRuntime{}
	d := &desired{id: uuid.NewString(), home: "a", start: uuid.NewString(), state: stateFailed, spec: SpawnSpec{Name: "a", AgentSlug: "claude-code"}}
	r.mu.Lock()
	r.desired[d.id] = d
	r.mu.Unlock()
	r.List()
	if _, err := os.Stat(filepath.Join(p.state, "agents", "a")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the list made the home of an agent that does not run: %v", err)
	}
	made, err := r.containerRuntime.AgentHomeDir("a", p.state)
	if err != nil || made != agentHome("a", p.state) {
		t.Errorf("its home is %s, %v", made, err)
	}

	r.containerRuntime = &BareExecRuntime{}
	dir, _, err := r.talkNotes("")
	ok(t, err, os.MkdirAll(dir, 0o755), os.Symlink(d.start+"/"+uuid.NewString(), filepath.Join(dir, d.id)), os.Symlink("x/y", filepath.Join(dir, "another")))
	ok(t, r.Stop("a"))
	until(t, "only the note of the other one is there", func() bool {
		left, err := os.ReadDir(dir)
		return err == nil && len(left) == 1 && left[0].Name() == "another"
	})
}
