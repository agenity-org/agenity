package automations

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/agenity-org/agenity/internal/limits"
	"github.com/agenity-org/agenity/internal/persistence"
)

// What people do with automations. Whoever reads the history of a project can see its automations, and whoever orders work there
// can switch them off and stop their runs. What one does and on what it runs is for its owner, because it runs on what is theirs.
// Who may what in a project is asked before (docs/adr/0062).

// ErrNotTheirs is why somebody may not do something with an automation of somebody else.
var ErrNotTheirs = ErrNo{"This automation runs on what belongs to somebody else, so only they start or change it. You can switch it off, or make one of your own."}

// Who asks.
type Who struct {
	Person string
	Owns   bool // they own the project
}

func (a Automation) of(w Who) bool { return a.Proposed != "" || a.Owner == w.Person }

// View is an automation as a page shows it.
type View struct {
	Automation
	Starts string    `json:"starts"` // what starts it, in words
	Next   time.Time `json:"next,omitzero"`
	Mine   bool      `json:"mine"` // whoever asks can change it
	Works  bool      `json:"works"`
	Today  Day       `json:"today"`
	Last   *Run      `json:"last,omitempty"`
	Runs   []Run     `json:"runs,omitempty"` // the newest first
	// Version is that of a proposed one. Whoever says yes to it names the version that they have seen.
	Version string `json:"version,omitempty"`
}

// version changes with everything that a person can change of it.
func (a Automation) version() string {
	body, _ := json.Marshal([]any{a.Name, a.When, a.Does, a.On, a.May, a.Limits})
	is := sha256.Sum256(body)
	return hex.EncodeToString(is[:])
}

func (e *Engine) view(ctx context.Context, a Automation, w Who, runs int) (View, error) {
	now := e.o.Now()
	v := View{Automation: a, Starts: a.Starts(), Mine: a.of(w), Today: a.today(now)}
	if a.Active && a.When.Clock != nil {
		v.Next = a.When.Clock.next(now, a.zone())
	}
	if !v.Mine {
		v.On.Account = "" // which of their subscriptions it is, is for its owner alone
	}
	if a.Proposed != "" {
		v.Version = a.version()
	}
	rows, err := e.o.Store.Runs(ctx, persistence.AutomationRunQuery{Automation: a.ID, Limit: max(runs, 1)})
	if err != nil {
		return v, err
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, row := range rows {
		r, err := readRun(row)
		if err != nil {
			return v, err
		}
		if is := e.runs[r.ID]; is != nil { // with the steps that are not written yet
			*r = *is
		}
		v.Works = v.Works || r.State == Runs
		if v.Last == nil {
			v.Last = r
		}
		if runs > 0 {
			v.Runs = append(v.Runs, *r)
		}
	}
	v.Tell = ""
	return v, nil
}

// List are the automations of a project, or all for "".
func (e *Engine) List(ctx context.Context, project string, w Who) ([]View, error) {
	all := []View{}
	for _, a := range e.copies(func(a Automation) bool { return project == "" || a.Project == project }) {
		v, err := e.view(ctx, a, w, 0)
		if err != nil {
			return nil, err
		}
		all = append(all, v)
	}
	return all, nil
}

const shownRuns = 30

// One is an automation with its last runs.
func (e *Engine) One(ctx context.Context, id string, w Who) (View, error) {
	all := e.copies(func(a Automation) bool { return a.ID == id })
	if len(all) == 0 {
		return View{}, ErrNone
	}
	return e.view(ctx, all[0], w, shownRuns)
}

// Make keeps a new one. It is on at once when active says so.
func (e *Engine) Make(ctx context.Context, a Automation, w Who) (View, error) {
	a, err := checked(Automation{Name: a.Name, Project: a.Project, Owner: w.Person, When: a.When, Does: a.Does, On: a.On, May: a.May, Limits: a.Limits, Active: a.Active}, e.Usual())
	if err != nil {
		return View{}, err
	}
	return e.makes(ctx, a, w)
}

// Propose keeps one that an agent wants. The person for whom that one works hears of it. Whoever switches it on owns it then.
func (e *Engine) Propose(ctx context.Context, a Automation, agent, person string) (View, error) {
	// On what it runs and what it may cost is not for an agent to say.
	a, err := checked(Automation{Name: a.Name, Project: a.Project, Owner: person, When: a.When, Does: a.Does, May: a.May, Proposed: agent}, e.Usual())
	if err != nil {
		return View{}, err
	}
	waiting := e.copies(func(o Automation) bool { return o.Project == a.Project && o.Proposed != "" })
	if slices.ContainsFunc(waiting, func(o Automation) bool { return strings.EqualFold(o.Name, a.Name) }) {
		return View{}, no("An automation with this name is proposed already, and waits for the person.")
	}
	if len(waiting) >= e.o.Limits.Of(a.Project, limits.RunsProposed) {
		return View{}, no("%d automations of this project are proposed already. The person looks at those first.", len(waiting))
	}
	a.Tell = fmt.Sprintf("Your agent %s proposes an automation, “%s” (%s). It is off until you switch it on.", agent, a.Name, a.Starts())
	return e.makes(ctx, a, Who{})
}

const (
	mostOfAll = 200
)

func (e *Engine) makes(ctx context.Context, a Automation, w Who) (View, error) {
	e.mu.Lock()
	if len(e.all) >= mostOfAll {
		e.mu.Unlock()
		return View{}, no("There are %d automations already. Remove one first.", mostOfAll)
	}
	a.ID, a.Made = uuid.Must(uuid.NewV7()).String(), e.o.Now().UTC()
	if a.Active {
		a = e.on(a)
	}
	var err error
	if a.Proposed == "" { // noted first: what is nobody's never runs
		err = e.o.Owners.Own(a.ID, w.Person)
	}
	if err == nil {
		if err = e.saveLocked(ctx, &a); err != nil {
			e.o.Owners.Disown(a.ID)
		}
	}
	e.mu.Unlock()
	if err != nil {
		return View{}, err
	}
	e.soon()
	return e.One(ctx, a.ID, w)
}

// on is an automation from this moment on. Nothing from before starts it.
func (e *Engine) on(a Automation) Automation {
	now := e.o.Now().UTC()
	a.Active, a.Off, a.Tell, a.Fails, a.Since, a.Read, a.Planned = true, "", "", 0, now, now, time.Time{}
	if a.When.Clock != nil {
		a.Planned = a.When.Clock.last(now, a.zone()).UTC()
	}
	return a
}

// does changes one of them.
func (e *Engine) does(ctx context.Context, id string, w Who, how func(a Automation) (Automation, error)) (View, error) {
	e.mu.Lock()
	is := e.all[id]
	if is == nil {
		e.mu.Unlock()
		return View{}, ErrNone
	}
	a, _ := e.ownedNow(*is)
	a, err := how(a)
	if err == nil {
		err = e.saveLocked(ctx, &a)
	}
	if err == nil {
		e.dropsLocked(ctx, a, "Dropped: the automation was switched off.")
	}
	e.mu.Unlock()
	if err != nil {
		return View{}, err
	}
	e.soon()
	return e.One(ctx, id, w)
}

// Usual are the limits of an automation for which nobody has said any, as they are now.
func (e *Engine) Usual() Limits { return Usual(e.o.Limits) }

// changed is an automation with another name, task, start, place, way or limit, or why it cannot have them.
func (a Automation) changed(to Automation, w Who, usual Limits) (Automation, error) {
	if !a.of(w) {
		return a, ErrNotTheirs
	}
	a.Name, a.When, a.Does, a.On, a.May, a.Limits = to.Name, to.When, to.Does, to.On, to.May, to.Limits
	return checked(a, usual)
}

// Moves says whether a change takes an automation away from its agent of others, and so from the key for it. It changes nothing.
func (e *Engine) Moves(id string, to Automation, w Who) (bool, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	is := e.all[id]
	if is == nil {
		return false, ErrNone
	}
	a, _ := e.ownedNow(*is)
	a, err := a.changed(to, w, e.Usual())
	return is.On.Agent != nil && (a.On.Agent == nil || a.On.Agent.Card != is.On.Agent.Card), err
}

// Change takes another name, task, start, place, way or limit for one of them.
func (e *Engine) Change(ctx context.Context, id string, to Automation, w Who) (View, error) {
	return e.does(ctx, id, w, func(a Automation) (Automation, error) {
		started := a.When
		a, err := a.changed(to, w, e.Usual())
		if err == nil && a.Active && fmt.Sprint(started.words()) != fmt.Sprint(a.When.words()) {
			fails := a.Fails
			a = e.on(a) // what it waits for now counts from now on
			a.Fails = fails
		}
		return a, err
	})
}

func (w When) words() string {
	if w.Clock != nil {
		return w.Clock.words() + w.Zone
	}
	return fmt.Sprint(w.Event, w.Call)
}

// Switch switches one on or off. Off is for everybody who is here. To a proposed one somebody says yes with Accept.
func (e *Engine) Switch(ctx context.Context, id string, on bool, w Who) (View, error) {
	return e.does(ctx, id, w, func(a Automation) (Automation, error) {
		switch {
		case !on:
			a.Active = false
			e.stopsLocked(a.ID, errOff)
			return a, nil
		case !a.of(w):
			return a, ErrNotTheirs
		case a.Active:
			return a, nil
		case a.Proposed != "":
			return a, errAnother
		}
		return e.on(a), nil
	})
}

var errAnother = no("This one is only proposed, and everybody here can change it. Look at it as it is now, and say yes to that.")

// Accept makes a proposed one theirs and switches it on, when it is still the version that they have seen.
func (e *Engine) Accept(ctx context.Context, id, seen string, w Who) (View, error) {
	return e.does(ctx, id, w, func(a Automation) (Automation, error) {
		switch {
		case !a.of(w):
			return a, ErrNotTheirs
		case a.Proposed == "": // they have said it twice
			return a, nil
		case a.version() != seen:
			return a, errAnother
		}
		if err := e.o.Owners.Own(a.ID, w.Person); err != nil {
			return a, err
		}
		a.Owner, a.Proposed = w.Person, ""
		return e.on(a), nil
	})
}

// Now starts one at once, also when it is switched off: whoever has made it wants to see what it does.
func (e *Engine) Now(ctx context.Context, id string, w Who) (Run, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	is := e.all[id]
	if is == nil {
		return Run{}, ErrNone
	}
	a, _ := e.ownedNow(*is)
	switch {
	case a.Proposed != "":
		return Run{}, no("It is only proposed. Switch it on first: then it is yours, and runs on what is yours.")
	case !a.of(w):
		return Run{}, ErrNotTheirs
	case e.pausedNow(a):
		return Run{}, no("The project is paused. It runs again when somebody lets the project go on, on the page Agents.")
	}
	for _, r := range e.runs {
		if r.Automation == id && r.State == Waits {
			return Run{}, no("One run waits already. It begins as soon as it can.")
		}
	}
	all, err := e.addLocked(ctx, a, Run{Cause: thePerson, Why: "a person started it", What: "A person wants it now, outside of its plan."})
	if err != nil {
		return Run{}, err
	}
	e.soon()
	return *all[0], nil
}

// Remove takes one away, with its log. Its owner does that, and whoever owns the project.
func (e *Engine) Remove(ctx context.Context, id string, w Who) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	is := e.all[id]
	if is == nil {
		return ErrNone
	}
	if a, _ := e.ownedNow(*is); !a.of(w) && !w.Owns {
		return ErrNotTheirs
	}
	if err := e.o.Store.Change(ctx, persistence.AutomationChange{Remove: []string{id}}); err != nil {
		return err
	}
	e.o.Owners.Disown(id)
	e.stopsLocked(id, errOff)
	delete(e.all, id)
	for run, r := range e.runs {
		if r.Automation == id {
			delete(e.runs, run)
		}
	}
	for ticket, r := range e.made {
		if r.Automation == id {
			delete(e.made, ticket)
		}
	}
	return nil
}
