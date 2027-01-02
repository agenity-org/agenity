package runtime

import (
	"errors"
	"slices"
	"strings"

	"github.com/agenity-org/agenity/internal/rights"
)

// What no agent may read.
//
// Where one container is for all, an agent without a container of its own is the same user as Agenity: it can read what
// Agenity keeps on the disk, and what its programs have in their memory. So while Agenity keeps something that no agent
// may read, none starts there by itself or by the word of an agent. Each start asks that in one place, reserve, whoever
// wants it and why: a helper, a hand-over, a move back, a new start of Agenity. Who ran there waits, and comes back when
// nothing of that kind is kept any more.
//
// A person can start one there all the same, when they have read what it can read then (LetsRead). That counts for the one
// start. While Agenity uses what it keeps, nobody can: see StaysAlone.

// Kept is something that Agenity keeps and that no agent may read.
type Kept struct {
	What string // in words, such as "the sign-ins of people". "" when there is nothing now
	Then string // what follows while an agent runs that could read it, in a sentence
}

// KeepsFromAgents names something of that kind. now is asked at each start and must not call the runtime. Who cannot know
// whether there is something says that there is.
func (r *Runtime) KeepsFromAgents(now func() Kept) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.kept = append(r.kept, now)
}

// Lets is what somebody has read and wants all the same.
type Lets bool

// LetsRead is the word of a person that an agent starts beside Agenity, where it can read what no agent may. No start by an
// agent or by itself has it.
const LetsRead Lets = true

// CouldRead says why no agent starts beside Agenity now.
type CouldRead struct {
	Kept []Kept
	Now  bool // it is in use at this moment, and then no person can start one either
	// Apart says that no agent ever starts there, whatever a person says, and why. See apart.go.
	Apart string
}

func (e *CouldRead) what() string {
	var all []string
	for _, k := range e.Kept {
		all = append(all, k.What)
	}
	if len(all) == 0 {
		return "something that no agent may read"
	}
	return strings.Join(all, " and ")
}

func (e *CouldRead) Error() string {
	if e.Apart != "" {
		return e.Apart
	}
	if e.Now {
		return "Agenity uses " + e.what() + " at this moment, and no agent starts in its own container until that is over"
	}
	return "Agenity keeps " + e.what() + ", and an agent without a container of its own could read that. Only a person can start one there"
}

// ForPerson is the same for somebody who can start it all the same.
func (e *CouldRead) ForPerson() string {
	if e.Apart != "" {
		return e.Apart + "."
	}
	if e.Now {
		return e.Error() + ". Try it again in some minutes."
	}
	says := "This agent would run in the container of Agenity itself, and it could read what Agenity keeps there: " + e.what() + ". In a container of its own it cannot. You can start it here all the same."
	for _, k := range e.Kept {
		if k.Then != "" {
			says += " " + k.Then
		}
	}
	return says
}

// couldReadLocked is that question: nil when an agent may start where this one wants to.
func (r *Runtime) couldReadLocked(spec SpawnSpec) *CouldRead {
	if no := r.notBesideLocked(spec); no != nil {
		return no
	}
	if spec.Where != "" && spec.Where != here || spec.itself || !r.sharedHome() {
		return nil
	}
	no := &CouldRead{Now: r.alone > 0}
	for _, now := range r.kept {
		if is := now(); is.What != "" {
			no.Kept = append(no.Kept, is)
		}
	}
	if !no.Now && (len(no.Kept) == 0 || spec.Lets == LetsRead) {
		return nil
	}
	return no
}

// notLetInLocked is why this agent does not start, here or in another place, whatever anybody says: whoever ordered its work is a stranger,
// see rights.Strangers.
func (r *Runtime) notLetInLocked(spec SpawnSpec) error {
	if book := r.rights.Load(); book != nil && !spec.itself && spec.seat == nil && book.StartsNothing(spec.For) {
		return rights.ErrNotLetIn
	}
	return nil
}

// startsThere is how the agent called name would start at a place, for the questions that come before that.
func (r *Runtime) startsThere(name, where string, said Lets) SpawnSpec {
	r.mu.Lock()
	defer r.mu.Unlock()
	spec := SpawnSpec{Where: where, Lets: said}
	if d := r.wantedLocked(name); d != nil {
		spec.Team, spec.For, spec.itself, spec.seat, spec.AgentSlug = d.spec.Team, d.spec.For, d.spec.itself, d.spec.seat, d.spec.AgentSlug
	}
	return spec
}

// couldRead asks both before anything else is done for a start. They count only in reserve.
func (r *Runtime) couldRead(spec SpawnSpec) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.notLetInLocked(spec); err != nil {
		return err
	}
	if no := r.couldReadLocked(spec); no != nil {
		return no
	}
	return nil
}

// besideLocked is an agent that runs beside Agenity, comes back there by itself or is still being ended, "" when there is
// none. Agenity itself and a seat run there too, and have no tool that reads anything.
func (r *Runtime) besideLocked() string {
	for _, d := range r.desired {
		if d.spec.Where == "" && !d.spec.itself && !d.stopped {
			return d.spec.Name
		}
	}
	for _, info := range r.info {
		if info.Where == "" && !info.Exited && !unseen(info) {
			return info.Name
		}
	}
	return ""
}

// AgentsAreContained says that every agent has a container of its own. One beside Agenity is the same user, and can read
// what Agenity can.
func (r *Runtime) AgentsAreContained() bool {
	if !r.sharedHome() || r.apart() {
		return true
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.besideLocked() == "" && len(r.far.runs) > 0
}

// StaysAlone is asked before something is used or stored that no agent may read. Until release none starts beside Agenity,
// also not by the word of a person. The error says why that cannot be now: one is there.
func (r *Runtime) StaysAlone() (release func(), err error) {
	if !r.sharedHome() || r.apart() {
		return func() {}, nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if name := r.besideLocked(); name != "" {
		return nil, errors.New("The agent " + name + " has no container of its own, so it could read this. Move it into one, or stop it")
	} else if len(r.ending) > 0 {
		return nil, errors.New("An agent is being ended at this moment. Try it again in a minute")
	}
	r.alone++
	over := false
	return func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		if !over {
			over = true
			r.alone--
		}
		select { // whoever waited for that
		case r.wake <- struct{}{}:
		default:
		}
	}, nil
}

func lets(said []Lets) Lets { return Lets(slices.Contains(said, LetsRead)) }
