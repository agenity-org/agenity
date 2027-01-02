package automations

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/agenity-org/agenity/internal/limits"
	"github.com/agenity-org/agenity/internal/persistence"
)

// Engine keeps the automations and starts their runs. It is the only one that writes them: every change
// goes through it, and is in the store before it counts.
type Engine struct {
	o    Options
	wake chan struct{}

	mu   sync.Mutex // held while the store is written, and never while anybody else is asked
	all  map[string]*Automation
	runs map[string]*Run     // those that are not over
	work map[string]*working // those of them whose agent is there, by the ID of the run
	made map[string]*Run     // which run has made a ticket, by project and number
	rest map[string]time.Time

	asked time.Time            // when the projects were asked for. Only Once has this and the next one
	empty map[string]time.Time // since when nobody is in a project
}

// Options are what the engine needs from the others.
type Options struct {
	Store  persistence.AutomationRepository
	Here   Runner // programs that Agenity starts
	Others Runner // agents that belong to others
	// Ticket is the title and the text of one, for an agent that cannot look it up itself.
	Ticket func(ctx context.Context, project string, number int) (string, error)
	Post   Post
	Events Source
	// Tell says one line to the owner of an automation.
	Tell func(a Automation, line string)
	// Over is told of every run that had begun and is over now, also of one that is written again. It waits for nothing.
	Over   func(Automation, Run)
	Owners Owners // without them an automation is that of the ID in it
	// Orders says whether this person orders work in this project.
	Orders func(person, project string) bool
	// Paused says whether the project of somebody rests, so that nothing begins in it.
	Paused func(person, project string) bool
	// Projects are the addresses of those in which there are agents. known is false when nobody can say it now.
	Projects func() (here map[string]bool, known bool)
	// Limits are those of the work, by the address of the project.
	Limits limits.Reads

	Now  func() time.Time
	Look time.Duration // how often a run is looked at while it works
	Step time.Duration // how often the clock and the events are looked at
}

// Owners know whose an automation is. It stays with the human who has made it, whoever is the first person later.
type Owners interface {
	Own(automation, person string) error
	Disown(automation string)
	// Whose is the ID that this human has now, "" for the first person. here is false when they were taken out, and when
	// nobody knows whose it is: then the ID is that of nobody.
	Whose(a Automation) (person string, here bool)
}

type asWritten struct{}

func (asWritten) Own(string, string) error          { return nil }
func (asWritten) Disown(string)                     {}
func (asWritten) Whose(a Automation) (string, bool) { return a.Owner, true }

// ownedNow is an automation with the ID that its owner has now, and whether they are here. A proposed one waits for its owner.
func (e *Engine) ownedNow(a Automation) (Automation, bool) {
	if a.Proposed != "" {
		return a, true
	}
	here := false
	a.Owner, here = e.o.Owners.Whose(a)
	return a, here
}

// Runner starts the agent of a run.
type Runner interface {
	// Begin starts it. It is ErrNoRoom when nothing can take it now, and then it is asked again.
	Begin(ctx context.Context, j Job) (Worker, error)
}

// ErrNoRoom is why a run waits and has not failed.
type ErrNoRoom struct{ Words string }

func (e ErrNoRoom) Error() string { return e.Words }

// Job is what an agent is there for.
type Job struct {
	Automation Automation
	Run        Run
	Briefing   string // who it is and what holds for it
	// Report takes what came out. An error is for the agent: it can say it again in another way.
	Report func(Result) error
	// Did notes something that the agent has done.
	Did func(what string)
	// Goes notes under which name the run is known where its agent is, before anything else can happen there.
	Goes func(task string) error
}

// Worker is an agent that is there.
type Worker interface {
	// On says on what it runs, for a person.
	On() string
	// Ask gives it a text, and returns its last words when it has done with that.
	Ask(ctx context.Context, text string) (string, error)
	// Used is what it has used until now.
	Used() (tokens int64, usd float64)
	// End lets it go, with all that it had.
	End()
}

// Post brings a result to its place.
type Post interface {
	// Deliver does it once, however often it is called for the same run: it looks first whether the result is
	// there. It returns the result with the place where it is.
	Deliver(ctx context.Context, a Automation, r Run) (Result, error)
}

// Source knows what happens in the projects.
type Source interface {
	// Since returns what has happened of these events and was learned after a time.
	Since(ctx context.Context, project string, events []Event, since time.Time) ([]Happened, error)
}

// Happened is something that can start an automation.
type Happened struct {
	Key     string // the same each time that it is told
	Event   Event
	At      time.Time // when it happened
	Learned time.Time // when Agenity came to know it
	Ticket  int
	From    []int  // more tickets that it comes from
	Made    bool   // an automation has made one of these tickets, of this Agenity or of another one
	Why     string // for a person
	What    string // for the agent. It can have words of somebody outside in it
	Look    string // how an agent here reads more about it
}

// working is an agent that is there.
type working struct {
	run    *Run
	cancel context.CancelCauseFunc
	over   chan struct{} // closed when it is gone
}

const (
	usualLook   = 2 * time.Second
	usualStep   = 15 * time.Second
	overlap     = time.Minute // what somebody else has written into the log a moment later is not missed
	lateAfter   = 5 * time.Minute
	tooOld      = 24 * time.Hour // of an event that was learned late
	afterReport = 10 * time.Second
	againSoon   = time.Minute
	deliverFor  = 24 * time.Hour
	longStep    = 2 * time.Minute // for one result on its way, and for the events of one project
	chainKept   = 90 * 24 * time.Hour
	leftFor     = 15 * time.Minute // so long a project has no agent before its automations rest: somebody can begin there anew with others
	eachNote    = 30 * time.Second // of what a run has used
)

// New opens the automations in a store. What was at work when Agenity ended goes on from there.
func New(ctx context.Context, o Options) (*Engine, error) {
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Tell == nil {
		o.Tell = func(Automation, string) {}
	}
	if o.Owners == nil {
		o.Owners = asWritten{}
	}
	if o.Orders == nil {
		o.Orders = func(string, string) bool { return true }
	}
	o.Look, o.Step = cmp.Or(o.Look, usualLook), cmp.Or(o.Step, usualStep)
	e := &Engine{o: o, wake: make(chan struct{}, 1), all: map[string]*Automation{}, runs: map[string]*Run{}, work: map[string]*working{}, made: map[string]*Run{}, rest: map[string]time.Time{}}
	rows, err := o.Store.Automations(ctx)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		a := &Automation{}
		if err := json.Unmarshal(row.Body, a); err != nil {
			return nil, fmt.Errorf("the automation %s cannot be read: %w", row.ID, err)
		}
		e.all[a.ID] = a
	}
	kept, err := o.Store.Runs(ctx, persistence.AutomationRunQuery{States: []string{string(Waits), string(Runs), string(Said), string(Done)}})
	if err != nil {
		return nil, err
	}
	for _, row := range kept {
		r, err := readRun(row)
		if err != nil {
			return nil, err
		}
		if r.State == Runs { // whoever worked on it is gone
			r.State = Waits
		}
		if slices.Contains(open, r.State) {
			e.runs[r.ID] = r
		}
		a := e.all[r.Automation]
		if a != nil && r.Result != nil && r.Result.Ticket > 0 {
			e.made[ticketAt(a.Project, r.Result.Ticket)] = r
		}
		if a != nil && r.Using != (Day{}) { // Agenity was killed while it worked
			of, now := *a, *r
			if of.Day = a.today(o.Now()); of.Day.Date == now.Using.Date {
				of.Day.Tokens, of.Day.USD = of.Day.Tokens+now.Using.Tokens, of.Day.USD+now.Using.USD
			}
			now.Tokens, now.USD, now.Using = now.Tokens+now.Using.Tokens, now.USD+now.Using.USD, Day{}
			e.complain("what a run of "+a.Name+" has used", e.saveLocked(ctx, &of, &now))
		}
	}
	return e, nil
}

func ticketAt(project string, ticket int) string { return fmt.Sprintf("%s#%d", project, ticket) }

func readRun(row persistence.AutomationRunRow) (*Run, error) {
	r := &Run{}
	if err := json.Unmarshal(row.Body, r); err != nil {
		return nil, fmt.Errorf("the run %s of an automation cannot be read: %w", row.ID, err)
	}
	return r, nil
}

// Work looks at the clock and the events again and again until ctx ends. Then the agents that work go, and
// their runs begin again with the next Agenity.
func (e *Engine) Work(ctx context.Context) {
	for ctx.Err() == nil {
		e.Once(ctx)
		select {
		case <-ctx.Done():
		case <-e.wake:
		case <-time.After(e.o.Step):
		}
	}
	e.mu.Lock()
	var all []*working
	for _, w := range e.work {
		all = append(all, w)
	}
	e.mu.Unlock()
	for _, w := range all {
		<-w.over
	}
}

func (e *Engine) soon() {
	select {
	case e.wake <- struct{}{}:
	default:
	}
}

// Once does all that is to do now. What nobody may run any more ends before anything else, and then the results go: what a run
// has made is known before the events are read that come from it.
func (e *Engine) Once(ctx context.Context) {
	e.setsRight(ctx)
	e.rests(ctx)
	e.delivers(ctx)
	e.tells(ctx)
	e.hears(ctx)
	e.looksAtTheClock(ctx)
	e.begins(ctx)
}

func (e *Engine) complain(what string, err error) {
	if err != nil {
		fmt.Fprintf(os.Stderr, "[automations] %s: %v\n", what, err)
	}
}

// ─── what is written ─────────────────────────────────────────────

// saveLocked writes automations and runs in one step. The caller holds mu, and gives copies: what is in memory
// changes only when it stands in the store. It is a copy too, so what a caller has stays its own after the lock.
func (e *Engine) saveLocked(ctx context.Context, a *Automation, runs ...*Run) error {
	c := persistence.AutomationChange{}
	if a != nil {
		body, err := json.Marshal(a)
		if err != nil {
			return err
		}
		c.Automations = append(c.Automations, persistence.AutomationRow{ID: a.ID, Project: a.Project, Body: body})
	}
	for _, r := range runs {
		body, err := json.Marshal(r)
		if err != nil {
			return err
		}
		c.Runs = append(c.Runs, persistence.AutomationRunRow{ID: r.ID, Automation: r.Automation, Cause: r.Cause, State: string(r.State), At: r.At, Body: body})
	}
	// Agenity can be on its way out, and what has happened has to be written all the same.
	write, end := context.WithTimeout(context.WithoutCancel(ctx), 20*time.Second)
	defer end()
	if err := e.o.Store.Change(write, c); err != nil {
		return err
	}
	project := ""
	if a != nil {
		project = a.Project
		if was := e.all[a.ID]; was != nil {
			*was = *a
		} else {
			e.all[a.ID] = new(*a)
		}
	}
	for _, r := range runs {
		if of := e.all[r.Automation]; of != nil {
			project = of.Project
		}
		at := e.runs[r.ID]
		switch {
		case at != nil:
			*at = *r
		case slices.Contains(open, r.State):
			at = new(*r)
			e.runs[r.ID] = at
		default:
			at = r
		}
		if !slices.Contains(open, r.State) && e.work[r.ID] == nil {
			delete(e.runs, r.ID)
		}
		if of := e.all[r.Automation]; of != nil && e.o.Over != nil && !r.Began.IsZero() && !slices.Contains(open, r.State) {
			now, _ := e.ownedNow(*of)
			e.o.Over(now, *r)
		}
		if r.State == Done && r.Result != nil && r.Result.Ticket > 0 {
			e.made[ticketAt(project, r.Result.Ticket)] = at
		}
	}
	return nil
}

// skipped is what a run says that did not begin, because its project was paused.
const skipped = "Skipped: the project is paused."

// pausedNow is whether the project of an automation is paused.
func (e *Engine) pausedNow(a Automation) bool {
	if e.o.Paused == nil || a.Project == "" {
		return false
	}
	a, here := e.ownedNow(a)
	return here && e.o.Paused(a.Owner, a.Project)
}

// addLocked notes causes that start an automation, each as a run that waits or as one that is dropped. All of them are
// written in one step, together with the place up to which the clock or the events were looked at.
func (e *Engine) addLocked(ctx context.Context, a Automation, runs ...Run) ([]*Run, error) {
	waits := false
	for _, o := range e.runs {
		waits = waits || o.Automation == a.ID && o.State == Waits
	}
	var all []*Run
	for _, r := range runs {
		r.ID, r.Automation, r.At, r.State = uuid.Must(uuid.NewV7()).String(), a.ID, e.o.Now().UTC(), Waits
		r.What = cut(r.What, mostWhat)
		if r.Cause == thePerson {
			r.Cause = byPerson(r.ID)
		}
		if waits && r.Says == "" {
			r.Says = "Dropped: one run waited already."
		}
		if r.Says == "" && e.pausedNow(a) {
			r.Says = skipped
		}
		if r.Says != "" {
			r.State, r.Ended = Dropped, r.At
		} else {
			waits = true
		}
		all = append(all, &r)
	}
	return all, e.saveLocked(ctx, &a, all...)
}

// known says which of these causes an automation has had.
func (e *Engine) known(ctx context.Context, a string, causes []string) (map[string]bool, error) {
	had := map[string]bool{}
	for some := range slices.Chunk(causes, 200) {
		rows, err := e.o.Store.Runs(ctx, persistence.AutomationRunQuery{Automation: a, Causes: some})
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			had[row.Cause] = true
		}
	}
	return had, nil
}

// forgets takes the oldest runs of an automation away. One that has made a ticket stays longer: it says from where
// what follows of that comes.
func (e *Engine) forgets(ctx context.Context, automation string) error {
	ctx = context.WithoutCancel(ctx)
	rows, err := e.o.Store.Runs(ctx, persistence.AutomationRunQuery{Automation: automation})
	if err != nil {
		return err
	}
	now, runs, drops := e.o.Now(), 0, 0
	var c persistence.AutomationChange
	for _, row := range rows {
		many, most := &runs, keptRuns
		if row.State == string(Dropped) {
			many, most = &drops, keptDrops
		}
		r, err := readRun(row)
		if err != nil {
			return err
		}
		stays := now.Sub(row.At) < time.Hour || r.Result != nil && r.Result.Ticket > 0 && now.Sub(row.At) < chainKept || slices.Contains(open, r.State)
		if *many++; *many > most && !stays {
			c.Forget = append(c.Forget, row.ID)
		}
	}
	if len(c.Forget) == 0 {
		return nil
	}
	return e.o.Store.Change(ctx, c)
}

// ─── what starts a run ───────────────────────────────────────────

func (e *Engine) copies(is func(Automation) bool) (all []Automation) {
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, id := range slices.Sorted(maps.Keys(e.all)) {
		if a, _ := e.ownedNow(*e.all[id]); is(a) {
			all = append(all, a)
		}
	}
	return all
}

// setsRight takes back the times that were written while the clock of the computer was ahead. Else nothing starts until they
// have come.
func (e *Engine) setsRight(ctx context.Context) {
	e.mu.Lock()
	defer e.mu.Unlock()
	now := e.o.Now().UTC()
	for _, id := range slices.Sorted(maps.Keys(e.all)) {
		a := *e.all[id]
		if !a.Since.After(now) && !a.Planned.After(now) && !a.Read.After(now) {
			continue
		}
		if a.Since.After(now) {
			a.Since = now
		}
		if a.Read.After(now) {
			a.Read = now
		}
		if a.Planned.After(now) {
			a.Planned = a.Since // what has started since then is known by its cause
		}
		e.complain("the times of "+a.Name, e.saveLocked(ctx, &a))
	}
}

// restsYet says whether a run is left alone for a moment. A longer rest than that comes from a clock that was ahead.
func (e *Engine) restsYet(run string, now time.Time) bool {
	left := e.rest[run].Sub(now)
	return left > 0 && left <= againSoon
}

// rests switches off what nobody may run any more, or what has no project: its owner is not here, or orders no work there. Then
// its agent goes too, and what it has said and nobody has heard yet goes nowhere.
func (e *Engine) rests(ctx context.Context) {
	left, busy := e.leftNow(), map[string]bool{}
	e.mu.Lock()
	for _, r := range e.runs {
		busy[r.Automation] = true
	}
	e.mu.Unlock()
	for _, a := range e.copies(func(a Automation) bool { return a.Proposed == "" && (a.Active || busy[a.ID]) }) {
		const anew = "Somebody else can make it anew, on what is theirs."
		why, then, drops := "", anew, true
		switch _, here := e.ownedNow(a); {
		case !here:
			why = "its owner is not here any more"
		case !e.o.Orders(a.Owner, a.Project):
			why = "its owner orders no work in this project any more"
		case a.Active && left[a.Project]:
			why, then, drops = "its project is not here any more", "When it is back, switch this on again.", false
		default:
			continue
		}
		e.mu.Lock()
		if is := e.all[a.ID]; is != nil {
			if now, _ := e.ownedNow(*is); now.Owner == a.Owner {
				e.restsLocked(ctx, now, why, then, drops)
			}
		}
		e.mu.Unlock()
	}
}

func (e *Engine) restsLocked(ctx context.Context, a Automation, why, then string, drops bool) {
	if a.Active {
		a.Active, a.Off = false, sentence(why)+" "+then
		a.Tell = fmt.Sprintf("The automation “%s” rests now. %s", a.Name, a.Off)
		e.complain("the automation "+a.Name, e.saveLocked(ctx, &a))
	}
	e.stopsLocked(a.ID, errLeft{why})
	for _, is := range slices.Collect(maps.Values(e.runs)) {
		if r := *is; r.Automation == a.ID && (r.State == Waits || r.State == Said) && (drops || r.State == Waits && r.Cause != byPerson(r.ID)) {
			r.State, r.Says, r.Ended = Dropped, "Dropped: "+why+".", e.o.Now().UTC()
			e.complain("a run of "+a.Name, e.saveLocked(ctx, nil, &r))
		}
	}
}

// leftNow are the projects of automations in which nobody has been for a while. It asks at most once a minute.
func (e *Engine) leftNow() map[string]bool {
	now := e.o.Now()
	if since := now.Sub(e.asked); e.o.Projects == nil || since >= 0 && since < againSoon {
		return nil
	}
	e.asked = now
	here, known := e.o.Projects()
	since, left := map[string]time.Time{}, map[string]bool{}
	for _, a := range e.copies(func(a Automation) bool { return a.Active && known && !here[a.Project] }) {
		if since[a.Project] = e.empty[a.Project]; since[a.Project].IsZero() {
			since[a.Project] = now
		}
		left[a.Project] = now.Sub(since[a.Project]) >= leftFor
	}
	maps.DeleteFunc(since, func(project string, _ time.Time) bool { return left[project] }) // switched on again it has as long again
	e.empty = since
	return left
}

func (e *Engine) looksAtTheClock(ctx context.Context) {
	for _, a := range e.copies(func(a Automation) bool { return a.Active && a.When.Clock != nil }) {
		e.mu.Lock()
		if is := e.all[a.ID]; is != nil && is.Active && is.When.Clock != nil {
			a, now := *is, e.o.Now()
			// Only the newest planned time counts, so what was missed starts once.
			if at := a.When.Clock.last(now, a.zone()); at.After(a.Planned) && at.After(a.Since) {
				a.Planned = at.UTC()
				run := Run{Cause: "clock " + at.UTC().Format(time.RFC3339), Why: a.When.Clock.words(), Late: now.Sub(at) > lateAfter,
					What: "Its planned time has come: " + at.In(a.zone()).Format("Monday, 2 January 2006, 15:04 (MST)") + "."}
				had, err := e.known(ctx, a.ID, []string{run.Cause})
				switch {
				case err != nil:
				case had[run.Cause]: // a clock that was ahead has started it
					err = e.saveLocked(ctx, &a)
				default:
					_, err = e.addLocked(ctx, a, run)
				}
				e.complain("the clock of "+a.Name, err)
			}
		}
		e.mu.Unlock()
	}
}

// hears looks what has happened in the projects whose automations wait for it.
func (e *Engine) hears(ctx context.Context) {
	if e.o.Events == nil {
		return
	}
	of := map[string][]Automation{}
	for _, a := range e.copies(func(a Automation) bool { return a.Active && a.When.Event != "" }) {
		of[a.Project] = append(of[a.Project], a)
	}
	for _, project := range slices.Sorted(maps.Keys(of)) {
		var events []Event
		began := e.o.Now()
		since := began
		for _, a := range of[project] {
			events = append(events, a.When.Event)
			if from := later(a.Read, a.Since); from.Before(since) {
				since = from
			}
		}
		slices.Sort(events)
		one, end := context.WithTimeout(ctx, longStep)
		all, err := e.o.Events.Since(one, project, slices.Compact(events), since.Add(-overlap))
		end()
		if err != nil {
			e.complain("the events of "+project, err)
			continue // the next time
		}
		for _, a := range of[project] {
			e.complain("the events for "+a.Name, e.starts(ctx, a.ID, began, all))
		}
	}
}

func later(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

// starts makes a run of each of these that is new for the automation. asked is until when they were read.
func (e *Engine) starts(ctx context.Context, id string, asked time.Time, all []Happened) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	is := e.all[id]
	if is == nil || !is.Active {
		return nil
	}
	a, read := *is, later(is.Read, is.Since).Add(-overlap)
	var fresh, old []Happened
	var causes []string
	for _, h := range all {
		switch {
		case h.Event != a.When.Event || h.At.Before(a.Since) || h.Learned.Before(read):
		case h.Learned.Sub(h.At) <= tooOld:
			fresh, causes = append(fresh, h), append(causes, h.Key)
		case !h.Made:
			old = append(old, h)
		}
	}
	var late *Run // starts nothing, and says so once for all of them
	if len(old) > 0 {
		last := slices.MaxFunc(old, func(a, b Happened) int { return a.At.Compare(b.At) })
		late = &Run{Cause: "late " + last.Key, Why: last.Why, Late: true, Says: "Dropped: Agenity heard of it more than a day later."}
		if more := len(old) - 1; more > 0 {
			late.Says = fmt.Sprintf("Dropped: Agenity heard of it more than a day later, and of %d more before it.", more)
		}
		causes = append(causes, late.Cause)
	}
	had, err := e.known(ctx, a.ID, causes)
	if err != nil {
		return err
	}
	a.Read = asked.UTC()
	var runs []Run
	if late != nil && !had[late.Cause] {
		runs = append(runs, *late)
	}
	for _, h := range fresh {
		if had[h.Key] {
			continue
		}
		had[h.Key] = true
		run := Run{Cause: h.Key, Why: h.Why, What: h.What}
		if a.On.Agent != nil {
			run.Ticket = h.Ticket
		} else if h.Look != "" {
			run.What += " " + h.Look
		}
		var by *Run // the one with the longest chain
		for _, ticket := range append([]int{h.Ticket}, h.From...) {
			if one := e.made[ticketAt(a.Project, ticket)]; ticket > 0 && one != nil && (by == nil || len(one.Chain) > len(by.Chain)) {
				by = one
			}
		}
		if by != nil {
			run.Chain = append(slices.Clone(by.Chain), by.Automation)
			run.Says = e.circleLocked(a, run.Chain)
		} else if h.Made {
			continue // it comes from an automation whose chain is not known here
		}
		runs = append(runs, run)
	}
	if len(runs) == 0 {
		is.Read = a.Read // it is stored with the next run. Until then the same events are read again after a restart, and start nothing twice
		return nil
	}
	_, err = e.addLocked(ctx, a, runs...)
	return err
}

// circleLocked is why a run does not begin that comes from these automations, "" when it may.
func (e *Engine) circleLocked(a Automation, chain []string) string {
	names := func(all []string) string {
		var words []string
		for _, id := range all {
			name := "one that is gone"
			if is := e.all[id]; is != nil {
				name = is.Name
			}
			words = append(words, name)
		}
		return strings.Join(words, " → ")
	}
	if at := slices.Index(chain, a.ID); at >= 0 {
		return "Dropped: it would start itself in a circle: " + names(append(slices.Clone(chain[at:]), a.ID)) + "."
	}
	if len(chain) >= e.o.Limits.Of(a.Project, limits.RunsChain) {
		return fmt.Sprintf("Dropped: %d automations have started each other already: %s.", len(chain), names(chain))
	}
	return ""
}

// Call is one from outside.
type Call struct {
	Key   string // the same key starts an automation once
	What  string // what the caller said
	Talk  string // see Run
	Chain []string
}

// Called starts an automation by a call from outside.
func (e *Engine) Called(ctx context.Context, id string, c Call) (Run, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	is := e.all[id]
	if is == nil || !is.When.Call {
		return Run{}, ErrNone
	}
	if !is.Active {
		return Run{}, no("This automation is switched off.")
	}
	rows, err := e.o.Store.Runs(ctx, persistence.AutomationRunQuery{Automation: id, Causes: []string{c.Key}})
	if err != nil {
		return Run{}, err
	}
	if len(rows) > 0 {
		r, err := readRun(rows[0])
		if err != nil {
			return Run{}, err
		}
		return *r, nil
	}
	all, err := e.addLocked(ctx, *is, Run{Cause: c.Key, Why: "a call to its address", What: c.What, Talk: c.Talk, Chain: c.Chain, Says: e.circleLocked(*is, c.Chain)})
	if err != nil {
		return Run{}, err
	}
	e.soon()
	return *all[0], nil
}

// ProjectOf is the project of an automation, "" when there is none.
func (e *Engine) ProjectOf(id string) string {
	e.mu.Lock()
	defer e.mu.Unlock()
	if is := e.all[id]; is != nil {
		return is.Project
	}
	return ""
}

// Calls says whether an automation is started by a call, and whether it is on.
func (e *Engine) Calls(id string) (a Automation, is bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if one := e.all[id]; one != nil && one.When.Call {
		return *one, true
	}
	return Automation{}, false
}

// RunOf is a run of an automation, ErrNone when there is none.
func (e *Engine) RunOf(ctx context.Context, automation, run string) (Run, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if r := e.runs[run]; r != nil && r.Automation == automation {
		return *r, nil
	}
	rows, err := e.o.Store.Runs(ctx, persistence.AutomationRunQuery{Automation: automation})
	if err != nil {
		return Run{}, err
	}
	for _, row := range rows {
		if row.ID == run {
			r, err := readRun(row)
			if err != nil {
				return Run{}, err
			}
			return *r, nil
		}
	}
	return Run{}, ErrNone
}

// ─── the results ─────────────────────────────────────────────────

// delivers brings the results that are known to their places.
func (e *Engine) delivers(ctx context.Context) {
	e.mu.Lock()
	var due []Run
	now := e.o.Now()
	for _, r := range e.runs {
		if r.State == Said && !e.restsYet(r.ID, now) {
			due = append(due, *r)
		}
	}
	e.mu.Unlock()
	slices.SortFunc(due, func(a, b Run) int { return strings.Compare(a.ID, b.ID) })
	for _, r := range due {
		e.mu.Lock()
		is := e.all[r.Automation]
		if is == nil {
			e.mu.Unlock()
			continue
		}
		a, _ := e.ownedNow(*is)
		e.mu.Unlock()
		result, err := *r.Result, error(nil)
		if result.Kind != Nothing {
			one, end := context.WithTimeout(ctx, longStep)
			result, err = e.o.Post.Deliver(one, a, r)
			end()
		}
		if ctx.Err() != nil {
			return // the next Agenity looks whether it is there
		}
		e.mu.Lock()
		e.complain("a result of "+a.Name, e.deliveredLocked(ctx, r.ID, result, err))
		e.mu.Unlock()
	}
}

func (e *Engine) deliveredLocked(ctx context.Context, id string, result Result, err error) error {
	is := e.runs[id]
	if is == nil || is.State != Said {
		return nil
	}
	a := e.all[is.Automation]
	if a == nil {
		return nil
	}
	r, of, now := *is, *a, e.o.Now()
	if err != nil {
		if now.Sub(r.Ended) < deliverFor && !errors.As(err, new(ErrNo)) {
			e.rest[id] = now.Add(againSoon)
			r.Says = line("Its result is not delivered yet: " + err.Error())
			return e.saveLocked(ctx, nil, &r)
		}
		return e.failLocked(ctx, of, r, "Its result could not be delivered: "+err.Error())
	}
	delete(e.rest, id)
	r.State, r.Result, r.Says, of.Fails = Done, &result, says(result), 0
	return e.saveLocked(ctx, &of, &r)
}

// says is a result in one line.
func says(r Result) string {
	words := cut(inOneLine(cmp.Or(r.Title, r.Text)), mostLine)
	switch r.Kind {
	case Nothing:
		return cmp.Or(words, "Nothing to tell.")
	case Ticket:
		return fmt.Sprintf("Ticket #%d: %s", r.Ticket, words)
	}
	return words
}

// failLocked ends a run that did not work, and switches its automation off after some of them in a row, see limits.RunsFail.
func (e *Engine) failLocked(ctx context.Context, a Automation, r Run, why string) error {
	r.State, r.Says, r.Ended = Failed, line(why), e.o.Now().UTC()
	a.Fails++
	if a.Fails >= e.o.Limits.Of("", limits.RunsFail) && a.Active {
		a.Active, a.Off = false, fmt.Sprintf("It failed %d times in a row. The last time: %s", a.Fails, r.Says)
		a.Tell = fmt.Sprintf("The automation “%s” is switched off now. %s", a.Name, a.Off)
	}
	err := e.saveLocked(ctx, &a, &r)
	e.dropsLocked(ctx, a, "Dropped: the automation was switched off.")
	return err
}

// tells says to the owners what they have to hear, and to whoever is first when an owner is not here. When Agenity ends right
// after it they hear it once more, and never not at all.
func (e *Engine) tells(ctx context.Context) {
	for _, a := range e.copies(func(a Automation) bool { return a.Tell != "" }) {
		to, here := e.ownedNow(a)
		if !here {
			to.Owner = ""
		}
		e.o.Tell(to, harmless(a.Tell)) // Agenity says it itself, with a name and a reason that others have written
		e.mu.Lock()
		if is := e.all[a.ID]; is != nil && is.Tell == a.Tell {
			now := *is
			now.Tell = ""
			e.complain("the automation "+a.Name, e.saveLocked(ctx, &now))
		}
		e.mu.Unlock()
	}
}

// dropsLocked ends the runs that wait, of an automation that is switched off.
func (e *Engine) dropsLocked(ctx context.Context, a Automation, why string) {
	if a.Active {
		return
	}
	for _, is := range slices.Collect(maps.Values(e.runs)) {
		if r := *is; r.Automation == a.ID && r.State == Waits && r.Cause != byPerson(r.ID) {
			r.State, r.Says, r.Ended = Dropped, why, e.o.Now().UTC()
			e.complain("a run of "+a.Name, e.saveLocked(ctx, nil, &r))
		}
	}
}
