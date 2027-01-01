package runtime

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/agenity-org/agenity/internal/artifacts"
	"github.com/agenity-org/agenity/internal/foryou"
	"github.com/agenity-org/agenity/internal/register"
	"github.com/agenity-org/agenity/internal/rights"
)

// Whose a project is, and who works in it, says internal/rights (docs/adr/0062). The runtime tells the book what happens
// to a project, and gives an agent work only on the word of somebody who may order it there. The book is asked with mu
// held: it never asks the runtime.

// KnowRights gives the runtime the book. Without it there is one person.
func (r *Runtime) KnowRights(book *rights.Book) { r.rights.Store(book) }

// Rights is the book, nil without one.
func (r *Runtime) Rights() *rights.Book { return r.rights.Load() }

// ErrNoProject is for an agent of somebody who is not the first person: all agents that are in no project are together.
var ErrNoProject = errors.New("say in which project it works")

// WorksIn is asked before somebody lets work begin in a project. One that is not there yet is theirs from now on.
func (r *Runtime) WorksIn(project, person string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.worksInLocked(project, person)
}

func (r *Runtime) worksInLocked(project, person string) error {
	book := r.rights.Load()
	switch {
	case project == trialTeam || project == Itself:
		return nil
	case project == "" || project == "default":
		if book != nil && person != "" {
			return ErrNoProject
		}
		return nil
	case r.teams[project] != nil || len(r.agentsInLocked(project)) > 0:
		if book != nil && !book.Of(project, person).Has(rights.OrderWork) {
			if book.StartsNothing(person) {
				return rights.ErrNotLetIn
			}
			return rights.ErrTaken
		} else if t := r.teams[project]; t != nil && t.Paused != nil {
			return &ProjectPaused{project}
		}
		return nil
	case book == nil:
		return nil
	}
	return book.Begins(project, person)
}

// Exists says whether there is a project of this name, also when only its agents know of it.
func (r *Runtime) Exists(project string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.teams[project] != nil || len(r.agentsInLocked(project)) > 0
}

// projectsGoTo gives the projects of one person, and what lies in their folders, to another ID. "" is the first person.
func (r *Runtime) projectsGoTo(was, now string) {
	r.hadMu.Lock()
	changed := false
	for _, all := range r.readHadLocked() {
		for i := range all {
			if all[i].By == was {
				all[i].By, changed = now, true
			}
		}
	}
	if changed {
		r.writeHadLocked()
	}
	r.hadMu.Unlock()
	r.accountsGoTo(was, now)
	r.pausesGoTo(was, now)
	r.libraryFollows("what was made for a person whose ID is another one now", func(ctx context.Context, l *artifacts.Library) error { return l.Becomes(ctx, was, now) })
	book := r.rights.Load()
	if book == nil {
		return
	}
	if was == "" {
		for _, project := range r.AllProjects() { // what is not written down is the first person's, whoever that is
			if !book.Known(project) {
				if err := book.Begins(project, was); err != nil {
					fmt.Fprintf(os.Stderr, "[rights] whose the project %q is: %v\n", project, err)
				}
			}
		}
	}
	if err := book.Becomes(was, now); err != nil {
		fmt.Fprintf(os.Stderr, "[rights] the projects of a person whose ID is another one now: %v\n", err)
	}
}

// AllProjects are the names of all projects, also of those that only their agents know of.
func (r *Runtime) AllProjects() (all []string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for name := range r.teams {
		all = append(all, name)
	}
	for _, a := range r.agentsLocked() {
		all = append(all, a.Teams...)
	}
	slices.Sort(all)
	return slices.DeleteFunc(slices.Compact(all), func(name string) bool { return name == "" || name == trialTeam })
}

// Orderers are the people who have ordered the work of the agents, by project. A version before let everybody do that in
// all projects: they go on there, see rights.Book.FromBefore.
func (r *Runtime) Orderers() map[string][]string {
	here := r.hereNow()
	r.mu.Lock()
	defer r.mu.Unlock()
	all := map[string][]string{}
	for _, d := range r.desired {
		if by := d.spec.order(); by.Team != "" && by.Team != trialTeam && by.Person != "" && here(by.Person) && !slices.Contains(all[by.Team], by.Person) {
			all[by.Team] = append(all[by.Team], by.Person)
		}
	}
	return all
}

// mayOrder says whether this person may still order work in this project. It never waits for mu.
func (r *Runtime) mayOrder(by Order) bool {
	book := r.rights.Load()
	return book == nil || ofNoProject(by.Team) || book.Of(by.Team, by.Person).Has(rights.OrderWork)
}

// ofNoProject says whether a team is one that nobody is let into: what is there is of whoever has started it.
func ofNoProject(team string) bool {
	return slices.Contains([]string{"", "default", trialTeam, Itself}, team)
}

// severalOrder says whether more than one person orders work in a project. It never waits for mu.
func (r *Runtime) severalOrder(project string) bool {
	book := r.rights.Load()
	if book == nil || ofNoProject(project) {
		return book != nil && r.several()
	}
	here, n := r.hereNow(), 0
	for _, one := range book.People(project) {
		if one.Mail == "" && one.Can.Has(rights.OrderWork) && here(one.Person) {
			n++
		}
	}
	return n > 1
}

// peopleIn are those who are in a project and in this Agenity. It never waits for mu.
func (r *Runtime) peopleIn(project string, here func(string) bool) (all []string) {
	book := r.rights.Load()
	if book == nil || project == "" {
		return nil
	}
	for _, one := range book.People(project) {
		if one.Mail == "" && here(one.Person) {
			all = append(all, one.Person)
		}
	}
	return all
}

// CameToProject is for somebody who orders work in a project from now on: what runs by the words of all who do leaves the
// subscription of the one who was alone there, see leavesNotTheirs.
func (r *Runtime) CameToProject() { r.wakeShifts() }

// moved ends what somebody has open of an agent that is in another project now. mu may be held.
func (r *Runtime) moved() {
	if book := r.rights.Load(); book != nil {
		go book.Again()
	}
}

// ─── who gives an agent work ─────────────────────────────────────

// NotYours is why somebody cannot give an agent work: it works for somebody else, on what that one has connected. All: it works
// for everybody who orders work in its project, and nothing is there on which it could.
type NotYours struct {
	Agent, Who string
	All        bool
}

func (e NotYours) Error() string {
	if e.All {
		return fmt.Sprintf("%s works for everybody who orders work in its project, so it runs on no subscription of a single person. Take its work over, and it goes on with what you have connected yourself.", e.Agent)
	}
	return fmt.Sprintf("%s works for %s, on what %[2]s has connected. Take its work over, and it goes on with what you have connected yourself. Or start an agent of your own.", e.Agent, e.Who)
}

// ErrChangesOver is for an agent that is just leaving the subscription of the person it has worked for.
var ErrChangesOver = errors.New("It is changing over to what you have connected. Send this once more in a moment.")

// GivesWork is asked before the words of a person reach an agent, or somebody starts it: an agent spends what the person has
// connected who ordered its work, and nobody else gives it any (docs/adr/0062, 3). What the installation pays for is for all.
func (r *Runtime) GivesWork(agent, person string) error {
	if !r.several() {
		return nil
	}
	r.mu.Lock()
	d := r.wantedLocked(agent)
	if d == nil || d.id == itselfID || d.spec.seat != nil {
		r.mu.Unlock()
		return nil
	}
	spec, runs := d.spec, d.state == stateRuns
	r.mu.Unlock()
	by := spec.order()
	switch forAll := r.forAll(spec) && r.mayOrder(by); {
	case forAll && r.houseRuns(spec):
		if spec.words == "" && by.Person != person { // from now on it does what others say too, and all that it has started
			r.notesForAll()
			r.wakeShifts()
		}
		return nil
	case forAll && r.severalOrder(by.Team):
		return NotYours{Agent: agent, All: true}
	case by.Person == person:
		for _, on := range []string{spec.ClaudeAccount, spec.ClaudeTokenID} {
			if runs && on != "" && !r.MayRunOn(on, by) {
				return ErrChangesOver
			}
		}
		return nil
	}
	who := r.NameOfPerson(by.Person)
	if who == "" {
		who = "somebody who is not here any more"
	}
	return NotYours{Agent: agent, Who: who}
}

// PassesOnTo is GivesWork for the words of an agent. Inside a project they are part of what each of its people has ordered there.
// Into another one an agent that works for all of its own brings what any of them can have told it.
func (r *Runtime) PassesOnTo(from, to string) error {
	r.mu.Lock()
	d := r.wantedLocked(from)
	if d == nil {
		r.mu.Unlock()
		return fmt.Errorf("there is no agent %q", from)
	}
	spec, person := d.spec, d.spec.order().Person
	its, _ := r.standingLocked(spec.Name)
	there, _ := r.standingLocked(to)
	r.mu.Unlock()
	people := []string{person}
	if r.several() && r.forAll(spec) && !slices.ContainsFunc(there.Teams, func(team string) bool { return slices.Contains(its.Teams, team) }) {
		people = r.readers(spec.Team, person)
	}
	for _, one := range people {
		if err := r.GivesWork(to, one); err != nil {
			return err
		}
	}
	return nil
}

// houseRuns says whether an agent runs on what the installation pays for, or on nothing at all as a shell does, and on nothing
// that a person has connected.
func (r *Runtime) houseRuns(spec SpawnSpec) bool {
	if on := spec.storedAccount(); on != "" {
		return strings.HasPrefix(on, ofInstallation(""))
	} else if register.IsClaude(spec.AgentSlug) {
		return false // nobody knows yet on what it will run
	}
	p, ok := register.Current().Program(spec.AgentSlug)
	if !ok || len(p.Speaks) == 0 {
		return ok
	}
	s, ok := sourceOf(p, r.modelOf(p, spec))
	return ok && len(r.keysFor(s.provider.Account, spec.order())) == 0 && KeyOfInstallation(s.provider.Account, s.to()) != ""
}

// ErrNothingOfTheirs is for somebody who wants to take work over and has nothing on which it could go on.
var ErrNothingOfTheirs = errors.New("Connect a subscription of your own first, under your picture, My subscriptions. The work goes on with that.")

// TakesOver makes the work of an agent, and of all that it has started, the one of the person who asks. From then on it runs
// on what they have connected. It keeps its conversation. Its answer are the agents that changed over, and those that have asked
// the person of before something and have to hear that no answer comes. The person is as in SpawnSpec.For.
func (r *Runtime) TakesOver(by Doer, person, agent string) (names []string, waits []Unanswered, err error) {
	r.mu.Lock()
	d := r.wantedLocked(agent)
	if d == nil || d.id == itselfID || d.spec.seat != nil {
		r.mu.Unlock()
		return nil, nil, fmt.Errorf("there is no agent %q", agent)
	}
	was, now := d.spec.order(), d.spec
	now.For, now.words = person, wordsOfOne
	r.mu.Unlock()
	switch {
	case was.Person == person && !was.All:
		return nil, nil, nil
	case !r.mayOrder(now.order()):
		return nil, nil, rights.ErrNotIn
	case register.IsClaude(now.AgentSlug) && !r.houseRuns(now) && !r.hasClaude(now.order()):
		return nil, nil, ErrNothingOfTheirs
	}
	changed := map[string]bool{}
	r.mu.Lock()
	if r.desired[d.id] != d || d.spec.order() != was || !r.mayOrder(now.order()) { // meanwhile
		r.mu.Unlock()
		return nil, nil, ErrChangesOver
	}
	for _, one := range r.desired {
		if one != d && !slices.Contains(one.above(), d.id) || one.spec.For != was.Person || one.spec.Team != was.Team || one.spec.seat != nil {
			continue
		}
		one.spec.For, one.spec.words = person, wordsOfOne
		if was.Person != person && !slices.Contains(one.others, was.Person) {
			one.others = append(slices.Clone(one.others), was.Person) // it can know what is theirs alone, see sharedLocked
		}
		_ = r.saveLocked(one)
		names, changed[one.id] = append(names, one.spec.Name), true
	}
	r.mu.Unlock()
	slices.Sort(names)
	from, to := r.NameOfPerson(was.Person), r.NameOfPerson(person)
	if was.Person == person {
		r.did(by, "work_taken_over", fmt.Sprintf("%s has taken over what %s works on. It works by the words of %[1]s alone now, and runs on what %[1]s has connected.", to, strings.Join(names, ", ")), map[string]any{"target": agent, "team": was.Team})
		r.moved()
		r.wakeShifts()
		r.TriesWaiting()
		return names, nil, nil
	}
	for _, q := range r.askedNoMore(was.Person, to+" has taken this work over.", func(i foryou.Item) bool { return changed[i.By] }) {
		if q.Plan == "" { // about a plan Agenity asks again, below
			waits = append(waits, Unanswered{q.By, fmt.Sprintf("%s has taken your work over from %s, whom you asked something at %s, so no answer comes. When you still need it, ask again: it goes to %[1]s.", to, from, clock(q.At))})
		}
	}
	r.did(by, "work_taken_over", fmt.Sprintf("%s has taken over from %s what %s works on. It runs on what %[1]s has connected.", to, from, strings.Join(names, ", ")), map[string]any{"target": agent, "team": was.Team})
	r.moved()      // the terminal in which somebody else has written to it
	r.wakeShifts() // see leavesNotTheirs
	r.TriesWaiting()
	r.AsksAboutPlans()
	return names, waits, nil
}

// hasClaude says whether this person has a Claude subscription here on which work of this order may run.
func (r *Runtime) hasClaude(by Order) bool {
	return r.ownMachine() && r.MayRunOn(hostAccount, by) || slices.ContainsFunc(r.accountsOf(claudeAccountKind), func(a AccountChoice) bool { return r.MayRunOn(a.ID, by) })
}

// ─── somebody is let go ──────────────────────────────────────────

// LeftProject is for somebody who is not in a project any more, or orders no more work there. What they have ordered waits
// until somebody takes it over. It answers which agents wait for them and have to hear that nothing comes.
func (r *Runtime) LeftProject(project, person string) (waits []Unanswered) {
	return r.leftProjects(person, func(its string) bool { return its == project })
}

// OrdersLess is for somebody who was given less than before, in whatever way: LeftProject for each project in which they order no
// work now.
func (r *Runtime) OrdersLess(person string) (waits []Unanswered) {
	book := r.rights.Load()
	if book == nil {
		return nil
	}
	return r.leftProjects(person, func(its string) bool {
		return !ofNoProject(its) && !book.In(its, person).Has(rights.OrderWork)
	})
}

func (r *Runtime) leftProjects(person string, left func(project string) bool) (waits []Unanswered) {
	r.accountsLeave(person, left)
	defer r.wakeShifts() // nothing runs there on what they have connected, see leavesNotTheirs
	defer r.AsksAboutPlans()
	name := r.nameOfGone(person)
	return r.answersNoMore(person, name+" is not in this project any more.", left, func(q foryou.Item) string {
		return fmt.Sprintf("%s, whom you asked something at %s, is not in this project any more, so no answer comes. When you still need it, ask again: it goes to somebody who is.", name, clock(q.At))
	}, fmt.Sprintf("%s, who has written to you since you proposed your plan, is not in this project any more. Nobody who is has said anything about it. Agenity asks somebody who is.", name))
}

// warnKept says that something about a project stands only in memory.
func warnKept(project string, err error) {
	if err != nil {
		fmt.Fprintf(os.Stderr, "[rights] who is in the project %q: %v\n", project, err)
	}
}
