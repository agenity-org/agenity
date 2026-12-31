package runtime

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"
)

// Whose subscription a piece of work runs on (docs/adr/0029, 6).
//
// Subscriptions of different people are never pooled. Each agent carries who ordered its work
// (SpawnSpec.For): the person who started it, or who started the one that started it. It runs on a
// subscription of that person, or on one that its owner has lent to the project, and on no other
// one: not at its start, not when a shift changes, and not because somebody names one. The same
// holds for keys of models that a person has stored. What the installation brings belongs to
// nobody, and everybody's work may use it.

// Order is who ordered a piece of work, "" for the first person, and in which project it is.
type Order struct{ Person, Team string }

func (s SpawnSpec) order() Order {
	if s.seat != nil { // it is in no project, and works for one
		return s.seat.by
	}
	return Order{s.For, s.Team}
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

// says makes what is lent known to MayRunOn. Whoever has changed it calls this, with mu.
func (s *shifts) says() {
	now := make(map[string][]string, len(s.Lent))
	for account, teams := range s.Lent {
		now[account] = slices.Clone(teams)
	}
	s.lent.Store(&now)
}

// MayRunOn says whether work of this order may run on a subscription or a stored key. It is asked
// wherever work gets an account, with mu and without it, so it never waits for mu.
func (r *Runtime) MayRunOn(account string, by Order) bool {
	if strings.HasPrefix(account, ofInstallation("")) || by.Person != "" && account == firstAccountOf(by.Person) {
		return true
	}
	owner, here := r.ownerOf(account)
	return here && (owner == by.Person || slices.Contains(r.LentTo()[account], by.Team))
}

// onlyTheirs takes out of spec what this work may not run on. A new agent for which somebody names
// such a one is refused. One that is there already has it from before, or its owner has taken it
// back: it gets another one, or waits.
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

// forOrder are those of all on which this work may run: first those of the person who ordered it,
// then what was lent to the project.
func forOrder(all []room, by Order) []room {
	var own, lent []room
	for _, s := range all {
		switch {
		case !s.here:
		case s.owner == by.Person:
			own = append(own, s)
		case slices.Contains(s.lent, by.Team):
			lent = append(lent, s)
		}
	}
	mine := append(own, lent...)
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
// it, and nobody has lent one.
type needsTheirs struct{ who string }

func (e needsTheirs) Error() string {
	return fmt.Sprintf("%s ordered this work, and it needs a subscription of theirs: none that is connected can take it. It begins as soon as %s connects one under More, Accounts, or somebody lends theirs to this project", e.who, e.who)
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
		return needsTheirs{who}
	}
	return alone
}

// Lend lets the work of a project run on a subscription, whoever ordered it, or ends that. Whether
// it is the owner who asks says the caller.
func (r *Runtime) Lend(account, team string, on bool) error {
	r.mu.Lock()
	known := r.teams[team] != nil
	if on && !known && len(r.agentsInLocked(team)) > 0 { // one that nobody made. What is lent goes with it from now on
		known = r.changeLocked(changed{teams: []*Team{r.newTeamLocked(team, "", "")}}) == nil
	}
	r.mu.Unlock()
	switch {
	case on && !r.hasSubscription(account) && !r.hasKey(account):
		return ErrNoSuchAccount
	case on && !known:
		return fmt.Errorf("there is no project %q", team)
	}
	defer r.wakeShifts()
	err := r.changeShiftBook(func(b *shiftBook) {
		now := without(b.Lent[account], team)
		if on {
			now = append(now, team)
		}
		if b.Lent == nil {
			b.Lent = map[string][]string{}
		}
		if b.Lent[account] = now; len(now) == 0 {
			delete(b.Lent, account)
		}
	})
	if err == nil && on {
		r.TriesWaiting()
	}
	return err
}

// hasKey says whether a key of this ID is stored.
func (r *Runtime) hasKey(id string) bool {
	if r.vault == nil {
		return false
	}
	_, err := r.vault.GetValue(id)
	return err == nil
}

// NotLent forgets to whom a subscription was lent, and who does not want to be asked about it, because it is gone.
func (r *Runtime) NotLent(account string) {
	r.mu.Lock()
	_, was := r.shifts.Lent[account]
	_, asked := r.shifts.Later[account]
	r.mu.Unlock()
	if was || asked {
		_ = r.changeShiftBook(func(b *shiftBook) { delete(b.Lent, account); delete(b.Later, account) }) // a line about something that is gone does no harm
	}
}

// LentTo are the projects to which each subscription is lent. Nobody changes what it answers.
func (r *Runtime) LentTo() map[string][]string {
	if now := r.shifts.lent.Load(); now != nil {
		return *now
	}
	return map[string][]string{}
}

// lentWithTeamLocked keeps what was lent with its project: under its new name, or no more when now is
// "". Else the next project of that name would have it.
func (r *Runtime) lentWithTeamLocked(was, now string) {
	changed := false
	for account, teams := range r.shifts.Lent {
		if !slices.Contains(teams, was) {
			continue
		}
		changed, teams = true, without(teams, was)
		if now != "" {
			teams = append(teams, now)
		}
		if r.shifts.Lent[account] = teams; len(teams) == 0 {
			delete(r.shifts.Lent, account)
		}
	}
	if changed {
		r.shifts.says()
		if err := r.shifts.write(r.stateDir); err != nil {
			fmt.Fprintf(os.Stderr, "[agenity-shifts] to whom a subscription is lent is not kept: %v\n", err)
		}
	}
}

// leavesNotTheirs ends every run on a subscription on which that work may not run any more: its owner
// has taken it back, was taken out, or a version before had them in common. The agent goes on with
// its conversation on another one of its order, or it waits for one and says so.
func (r *Runtime) leavesNotTheirs() {
	r.mu.Lock()
	var itself *desired
	var names []string
	for _, d := range r.desired {
		may := func(on string) bool { return on == "" || r.MayRunOn(on, d.spec.order()) }
		if d.state != stateRuns || d.stopped || may(d.spec.ClaudeAccount) && may(d.spec.ClaudeTokenID) {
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
	_, err := r.restart(itDoes, name, true, !far) // memory may be missing for it, and nothing may be lost
	if not := (*NotKept)(nil); errors.As(err, &not) {
		r.staysThere(is, not)
		return nil
	} else if !errors.Is(err, errNoClaudeAccount) {
		return err
	}
	why := errNoClaudeAccount
	if theirs := (needsTheirs{}); errors.As(err, &theirs) {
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
	for _, d := range r.desired {
		if d.state == stateWaiting {
			d.next = time.Now()
		}
	}
	r.mu.Unlock()
	select {
	case r.wake <- struct{}{}:
	default:
	}
}
