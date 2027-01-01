package runtime

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"time"
)

// A project can be paused (docs/adr/0083). Its agents finish the step that they are in and begin nothing new: nobody tells them to go on, gives
// them their next ticket, starts one more or hands their work to another one. Whatever is written to them waits in their row, as a message waits for
// the page of a new conversation (anew.go), and comes in its order when the project goes on. It stands in the row of the project, so a restart of
// Agenity changes nothing about it.

// Pause is who has paused a project, and since when. It is replaced and never changed.
type Pause struct {
	By    string    `json:"-"`            // the ID of a person
	Name  string    `json:"by,omitempty"` // how they are called, where there are several; filled in for whoever reads the list
	Since time.Time `json:"since"`
}

// ErrNoSuchProject is the answer about a project that is not there.
var ErrNoSuchProject = errors.New("there is no such project")

// ProjectPaused is why nobody starts work in a project now.
type ProjectPaused struct{ Project string }

func (p *ProjectPaused) Error() string {
	return fmt.Sprintf("The project %s is paused, so no work begins in it. Whoever orders work there lets it go on, on the page Agents.", p.Project)
}

// pausedText is what the sender of a message hears that waits until the project goes on.
const pausedText = "The message is accepted and waits: the project is paused. The agent gets it by itself as soon as somebody lets the project go on. Do not send it again."

// PauseProject pauses a project, or lets it go on. Who did it first counts: to pause it once more changes nothing.
func (r *Runtime) PauseProject(project, person string, paused bool) (*Pause, error) {
	r.mu.Lock()
	t := r.teams[project]
	switch {
	case project == "", project == "default", project == Itself, project == trialTeam, t == nil && len(r.agentsInLocked(project)) == 0:
		r.mu.Unlock()
		return nil, ErrNoSuchProject
	case t == nil: // only its agents know of it
		t = r.newTeamLocked(project, "", "")
	}
	if (t.Paused != nil) == paused {
		defer r.mu.Unlock()
		return t.Paused, nil
	}
	was := t.Paused
	if t.Paused = nil; paused {
		t.Paused = &Pause{By: person, Since: time.Now().UTC().Truncate(time.Millisecond)}
	}
	if err := r.changeLocked(changed{teams: []*Team{t}}); err != nil { // after a restart it would be otherwise than whoever pressed has read
		t.Paused = was
		r.mu.Unlock()
		return was, err
	}
	is := t.Paused
	var give []*desired
	for _, d := range r.desired {
		if a := &d.about; !paused && len(a.Waits) > 0 && (len(a.Next) == 0 || !d.hearsFirst()) && r.itsPauseLocked(d) == nil {
			give = append(give, d)
		}
	}
	r.cond.Broadcast()
	r.mu.Unlock()
	for _, d := range give { // what waited comes before what is written now
		go r.givesWaiting(d)
	}
	kind, says := "project_goes_on", "the project goes on"
	if paused {
		kind, says = "project_paused", "the project is paused: its agents finish their step and begin nothing new"
	}
	r.RecordEvent(Event{Kind: kind, Actor: "person", Person: person, Body: says, Meta: map[string]any{"team": project}})
	r.wakeShifts()
	return is, nil
}

// PauseOf is since when a project is paused and by whom, nil when it goes on.
func (r *Runtime) PauseOf(project string) *Pause {
	r.mu.Lock()
	defer r.mu.Unlock()
	if t := r.teams[project]; t != nil {
		return t.Paused
	}
	return nil
}

// itsPauseLocked is the pause of the project that an agent is in. An agent that has one task alone ends with it, and the one that is Agenity itself is
// in no project.
func (r *Runtime) itsPauseLocked(d *desired) *Pause {
	if d.spec.itself || d.spec.trial != "" || d.spec.seat != nil {
		return nil
	}
	is, _ := r.standingLocked(d.spec.Name)
	if t := r.teams[is.Team]; t != nil {
		return t.Paused
	}
	return nil
}

// pausedLocked is whether an agent begins nothing now, because it is paused itself or its project is.
func (r *Runtime) pausedLocked(d *desired) bool { return d.paused || r.itsPauseLocked(d) != nil }

// pausedNoLocked is why nobody sets this agent to work now, nil where its project goes on.
func (r *Runtime) pausedNoLocked(d *desired) error {
	if d == nil || r.itsPauseLocked(d) == nil {
		return nil
	}
	is, _ := r.standingLocked(d.spec.Name)
	return &ProjectPaused{is.Team}
}

// restsInPause is whether the agent of this session is in a project that is paused.
func (r *Runtime) restsInPause(session string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	info := r.info[session]
	if info == nil {
		return false
	}
	d := r.desired[info.AgentID]
	return d != nil && r.itsPauseLocked(d) != nil
}

// holdsLocked is whether a message for an agent waits until its project goes on. What belongs to the step that it is in does not: the page of a
// conversation that it has just begun, and the words with which it takes over from another one. To one that was stopped nobody would bring it.
func (r *Runtime) holdsLocked(d *desired, from string) bool {
	if r.spoken.Again == nil || d.stopped || d.state == stateOff || d.state == stateFailed || r.itsPauseLocked(d) == nil {
		return false
	}
	return !ofDaemon(from) || !d.begunLocked() && (d.took == nil || d.took.Worked)
}

// ofDaemon is whether Agenity itself has written a message, and no agent and no person.
func ofDaemon(from string) bool { return from == "" || from == "daemon" }

// waitsText is what the sender of a message hears that waits for this agent.
func (r *Runtime) waitsText(name string) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	if d := r.wantedLocked(name); d != nil && r.itsPauseLocked(d) != nil {
		return pausedText
	}
	return anewText
}

// waitsToHear keeps words that Agenity would type into an agent of a paused project, and says whether it did.
func (r *Runtime) waitsToHear(session, text string) bool {
	r.mu.Lock()
	tell, name := r.workHooks.Tell, ""
	if info := r.info[session]; info != nil && tell != nil {
		if d := r.desired[info.AgentID]; d != nil && r.holdsLocked(d, "") {
			name = d.spec.Name
		}
	}
	r.mu.Unlock()
	return name != "" && tell(name, text) == nil
}

// pausesGoTo gives the pauses of one person to another ID, see projectsGoTo.
func (r *Runtime) pausesGoTo(was, now string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var c changed
	for _, t := range r.teams {
		if t.Paused != nil && t.Paused.By == was {
			t.Paused = &Pause{By: now, Since: t.Paused.Since}
			c.teams = append(c.teams, t)
		}
	}
	if len(c.teams) > 0 {
		slices.SortFunc(c.teams, func(a, b *Team) int { return cmp.Compare(a.Name, b.Name) })
		_ = r.changeLocked(c) // what is not saved is saved with the next change
	}
}
