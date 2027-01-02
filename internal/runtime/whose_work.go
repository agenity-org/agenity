package runtime

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/rights"
)

// Whose subscription a piece of work runs on (docs/adr/0029, 6).
//
// Subscriptions of different people are never pooled. Each agent carries who ordered its work
// (SpawnSpec.For): the person who started it, or who started the one that started it, or who has
// taken the work over (whose_project.go). It runs on a subscription of that person, and on no other
// one: not at its start, not when a shift changes, and not because somebody names one. The same
// holds for keys of models that a person has stored. What the installation brings belongs to
// nobody, and everybody's work may use it.
//
// So everybody who orders work in a project can tell an agent what to do that runs on what the
// installation pays for, or on nothing, as a shell does. What such an agent has others do, any of
// them can have wanted. That goes with the work (SpawnSpec.words), from an agent to all that it
// starts: it runs on nobody's own subscription, until one person takes it over.

// Order is who ordered a piece of work, "" for the first person, and in which project it is. All: any of those who order
// work there can have ordered it.
type Order struct {
	Person, Team string
	All          bool
}

const (
	wordsOfAll = "all" // of everybody who orders work in its project
	wordsOfOne = "one" // of one person, who has taken it over
)

func (s SpawnSpec) order() Order {
	if s.seat != nil { // it is in no project, and works for one
		return s.seat.by
	}
	return Order{Person: s.For, Team: s.Team, All: s.words == wordsOfAll}
}

// orderOf is who ordered what an agent works on, by its ID.
func (r *Runtime) orderOf(agent string) Order {
	if agent == "" { // whoever has the token of the daemon: the first person
		return Order{}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if d := r.desired[agent]; d != nil {
		return d.spec.order()
	}
	return Order{Person: NoPerson}
}

// OrderOf is who ordered what an agent works on: the choices of an agent are what that person has.
func (r *Runtime) OrderOf(by Caller) Order { return r.orderOf(by.ID) }

// OrderIn is who ordered what the agent of this name works on. known is false when there is none.
func (r *Runtime) OrderIn(agent string) (by Order, known bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	d := r.wantedLocked(agent)
	if d == nil {
		return Order{Person: NoPerson}, false
	}
	return d.spec.order(), true
}

// ErrNotTheirs is why nobody runs work on a subscription, or changes one, that is somebody else's.
var ErrNotTheirs = errors.New("this subscription belongs to somebody else")

// ownerOf is whose a subscription or a stored key is. here is false when they were taken out: then
// nothing runs on it any more.
func (r *Runtime) ownerOf(account string) (person string, here bool) {
	r.itself.mu.Lock()
	p := r.itself.people
	r.itself.mu.Unlock()
	if p == nil {
		return "", true
	}
	return p.WhoseSubscription(account)
}

// SomebodysSubscription says whether a person has connected one here. One of the installation is nobody's.
func (r *Runtime) SomebodysSubscription() bool {
	all, _ := r.Subscriptions()
	return slices.ContainsFunc(all, func(s Subscription) bool { return !strings.HasPrefix(s.ID, ofInstallation("")) })
}

// MayRunOn says whether work of this order may run on a subscription or a stored key. It is asked
// wherever work gets an account, with mu and without it, so it never waits for mu.
func (r *Runtime) MayRunOn(account string, by Order) bool {
	if strings.HasPrefix(account, ofInstallation("")) {
		return r.mayOrder(by)
	}
	if !r.onTheirs(by) {
		return false
	}
	if by.Person != "" && account == firstAccountOf(signerOf(account), by.Person) {
		return true
	}
	owner, here := r.ownerOf(account)
	return here && owner == by.Person
}

// onTheirs says whether work of this order runs on what a person has connected at all.
func (r *Runtime) onTheirs(by Order) bool {
	return r.mayOrder(by) && !(by.All && r.severalOrder(by.Team))
}

// onlyTheirs takes out of spec what this work may not run on. A new agent for which somebody names
// such a one is refused. One that is there already has it from before: it gets another one, or waits.
func (r *Runtime) onlyTheirs(spec *SpawnSpec) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	no := func(account string) bool { return account != "" && !r.MayRunOn(account, spec.order()) }
	if no(spec.ClaudeTokenID) {
		if spec.desired == nil {
			return ErrNotTheirs
		}
		spec.ClaudeTokenID = ""
	}
	if no(spec.ClaudeAccount) {
		spec.ClaudeAccount = ""
	}
	return nil
}

// forOrder are those of all on which this work may run: those of the person who ordered it, while that one may order work
// in its project.
func (r *Runtime) forOrder(all []room, by Order) []room {
	var mine []room
	if r.onTheirs(by) {
		for _, s := range all {
			if s.here && s.owner == by.Person {
				mine = append(mine, s)
			}
		}
	}
	first := map[string]int{} // by the maker; see room.first
	for _, s := range mine {
		if at, is := first[s.maker]; s.nth > 0 && (!is || s.nth < at) {
			first[s.maker] = s.nth
		}
	}
	for i, s := range mine {
		mine[i].first = s.nth > 0 && first[s.maker] == s.nth
	}
	return mine
}

// needsTheirs is why work waits: the person who ordered it has no subscription here that can take
// it, or orders no work in this project any more.
type needsTheirs struct {
	who       string
	left, all bool
}

func (e needsTheirs) Error() string {
	if e.left {
		return fmt.Sprintf("%s ordered this work, and orders none in this project any more. It goes on as soon as somebody who does takes it over", e.who)
	}
	if e.all {
		return "Everybody who orders work in this project can have ordered this, so it runs on no subscription of a single person, and nothing that the installation pays for can take it. It goes on as soon as one of them takes it over"
	}
	return fmt.Sprintf("%s ordered this work, and it needs a subscription of theirs: none that is connected can take it. It begins as soon as %s connects one under their picture, My subscriptions, or somebody else who orders work here takes it over", e.who, e.who)
}

func (needsTheirs) Is(target error) bool { return target == errNoClaudeAccount }

// waitsForOwnSignIn says whether a start waits only for somebody to sign in to the account that it has. The page
// offers that then. Where an account of a certain person is missing, a sign-in of another one helps nothing.
func waitsForOwnSignIn(err error) bool {
	return errors.Is(err, errNoClaudeAccount) && !errors.As(err, new(needsTheirs))
}

// noneFor is that error, as soon as there are several people. Else it is what one person reads.
func (r *Runtime) noneFor(by Order, alone error) error {
	if who := r.NameOfPerson(by.Person); who != "" {
		return needsTheirs{who, !r.mayOrder(by), !r.onTheirs(by)}
	}
	return alone
}

// forAll says whether everybody who orders work in its project can tell an agent what to do.
func (r *Runtime) forAll(spec SpawnSpec) bool {
	return spec.words == wordsOfAll || spec.words == "" && r.houseRuns(spec)
}

// notesForAll writes that down at each agent, and at those that such a one has started. What a person has taken over stays
// that person's.
func (r *Runtime) notesForAll() {
	if r.rights.Load() == nil {
		return
	}
	var open []*desired
	var specs []SpawnSpec
	r.mu.Lock()
	for _, d := range r.desired {
		if d.spec.words == "" && !d.spec.itself && d.spec.seat == nil && d.spec.Team != trialTeam {
			open, specs = append(open, d), append(specs, d.spec)
		}
	}
	r.mu.Unlock()
	house := make([]bool, len(open))
	for i, spec := range specs {
		house[i] = r.houseRuns(spec)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	is := func(d *desired) {
		if d.spec.words == "" && r.desired[d.id] == d {
			d.spec.words = wordsOfAll
			_ = r.saveLocked(d)
		}
	}
	for i, d := range open {
		if house[i] {
			is(d)
		}
	}
	for _, d := range open {
		for _, id := range d.above() {
			if up := r.desired[id]; up != nil && up.spec.words != "" {
				if up.spec.words == wordsOfAll {
					is(d)
				}
				break
			}
		}
	}
}

// leavesNotTheirs ends every run that may not go on: on a subscription whose owner was taken out, that somebody else has taken
// the work over from, or that a version before had in common with others, and all work of somebody who orders none in the
// project any more. The agent goes on with its conversation on another one of its order, or it waits for one and says so.
func (r *Runtime) leavesNotTheirs() {
	r.notesForAll()
	r.mu.Lock()
	var itself *desired
	var names []string
	for _, d := range r.desired {
		may := func(on string) bool { return on == "" || r.MayRunOn(on, d.spec.order()) }
		if d.state != stateRuns || d.stopped || r.mayOrder(d.spec.order()) && may(d.spec.ClaudeAccount) && may(d.spec.ClaudeTokenID) {
			continue
		}
		if d.spec.itself {
			itself = d
		} else {
			names = append(names, d.spec.Name)
		}
	}
	r.mu.Unlock()
	if itself != nil {
		_ = r.beginItselfAnew(itself)
	}
	slices.Sort(names)
	for _, name := range names {
		if err := r.leavesAccount(name); err != nil && !errors.Is(err, ErrBusy) {
			fmt.Fprintf(os.Stderr, "[agenity-shifts] %s runs on a subscription that is not for it any more: %v\n", name, err)
		}
	}
}

func (r *Runtime) leavesAccount(name string) error {
	r.mu.Lock()
	is, far := r.wantedLocked(name), false
	if is != nil && is.far != nil {
		if far = true; time.Now().Before(is.far.again) {
			r.mu.Unlock()
			return nil
		}
		is.far.anew = true // whose subscription it is does not wait for a decision of somebody else
	}
	r.mu.Unlock()
	_, err := r.restart(itDoes, name, true, !far, false) // memory may be missing for it, and nothing may be lost
	stays := (*CouldRead)(nil)
	if not := (*NotKept)(nil); errors.As(err, &not) {
		r.staysThere(is, not)
		return nil
	} else if !errors.Is(err, errNoClaudeAccount) && !errors.As(err, &stays) && !errors.Is(err, rights.ErrNotLetIn) {
		return err
	}
	why := errNoClaudeAccount
	if theirs := (needsTheirs{}); stays != nil {
		why = stays
	} else if errors.Is(err, rights.ErrNotLetIn) {
		why = err
	} else if errors.As(err, &theirs) {
		why = theirs
	}
	r.mu.Lock()
	d := r.wantedLocked(name)
	runs := d != nil && d.state == stateRuns
	r.mu.Unlock()
	if d == nil {
		return nil // somebody has just removed it
	}
	if runs { // restart lets an agent run when nobody has one for it. This one may not
		agents, release, busy := r.claim(name)
		if busy != nil {
			return busy
		}
		defer release()
		if gone := r.stop(name, agents[0].ID); gone != nil && !errors.As(gone, new(*NotKept)) {
			return gone
		}
		r.notStarted(d, why)
	}
	r.tellPerson(d, fmt.Sprintf("%s waits. %s.", name, strings.TrimSuffix(why.Error(), ".")))
	return nil
}

// TriesWaiting starts those anew that wait for a subscription.
func (r *Runtime) TriesWaiting() {
	r.mu.Lock()
	now := time.Now()
	for _, d := range r.desired {
		if d.state == stateWaiting {
			d.next = now
		}
	}
	r.mu.Unlock()
	select {
	case r.wake <- struct{}{}:
	default:
	}
}
