package runtime

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"math/rand/v2"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/agenity-org/agenity/internal/limits"
	"github.com/agenity-org/agenity/internal/persistence"
	"github.com/agenity-org/agenity/internal/ptyhost/session"
)

// How the agents come back after a restart of the daemon (#769).
//
// BringBack compares what is wanted (desired.go) with what runs, and starts what
// is missing: one at a time, the next one when the last has settled, and beside
// others only while there is memory. An agent that ends early or cannot be started
// is tried again with growing pauses. After so many starts (limits.Starts) it stays down, is shown
// with the reason, and a person can start it. Each start is counted in the row
// before the process is there, so that an agent that takes the daemon with it does
// so no more often than that.
//
// An agent also stays down when Agenity was told to stop soon after each start of it (limits.Stops). That is
// mostly a person or an update. But a service manager also does it when Agenity gives no answer, and the
// agent may be why.

type comingBack string

const (
	stateRuns     comingBack = ""         // or somebody is about to start it
	stateQueued   comingBack = "queued"   // its turn comes
	stateWaiting  comingBack = "waiting"  // tried again at a time that is known
	stateStarting comingBack = "starting" // now
	stateFailed   comingBack = "failed"   // a person has to start or remove it
	stateOff      comingBack = "off"      // agents do not come back by themselves
	stateStopped  comingBack = "stopped"  // until somebody starts it, or its removal could not be saved; see Stop
)

// ComingBack says what an agent waits for that should run and does not.
type ComingBack struct {
	State    comingBack `json:"state"`
	Reason   string     `json:"reason,omitempty"`
	NextTry  *time.Time `json:"next_try,omitempty"`
	Attempts int        `json:"attempts,omitempty"`
	// Without is what does not go along when a person lets it begin anew, see apart.go.
	Without string `json:"without,omitempty"`
}

// pace is how long the daemon waits where it brings agents back.
type pace struct {
	steady time.Duration   // an agent that ran this long is back
	quiet  time.Duration   // a new one that prints nothing for this long has settled, once its start is over
	settle time.Duration   // the longest wait for that: a first question may wait for a person
	pauses []time.Duration // before the next try; the last one is repeated
	memory time.Duration   // before the memory is looked at again
	grows  time.Duration   // so long after its start an agent may not have taken its memory yet
	grace  time.Duration   // see markExited

	// How agents are told to go on, see goes_on.go.
	apart time.Duration // between two of them, so that not all load their conversation together
	team  time.Duration // the longest that a lead waits for its agents
	again time.Duration // in this time one is told twice at most

	// Who hears how the work of an agent ends, see nobody_waits.go.
	calm time.Duration // so long after the end of its turn, and so long the news waits for more
	late time.Duration // it has not begun by then
}

var usualPace = pace{
	steady: 2 * time.Minute,
	quiet:  3 * time.Second,
	settle: 20 * time.Second,
	pauses: []time.Duration{10 * time.Second, 30 * time.Second, time.Minute, 2 * time.Minute, 5 * time.Minute},
	memory: 30 * time.Second,
	grows:  30 * time.Second,
	grace:  time.Second,
	apart:  5 * time.Second,
	team:   3 * time.Minute,
	again:  10 * time.Minute,
	calm:   3 * time.Second,
	late:   10 * time.Minute,
}

// LoadAgents reads which agents should run. With comeBack they are queued for
// BringBack, else a person starts them. It is called before anything listens, so
// that nobody takes the name of one. When it cannot read all of it, there are none,
// and this daemon saves nothing: that would take the place of what nobody has read.
func (r *Runtime) LoadAgents(ctx context.Context, comeBack bool) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.comeBack = comeBack
	if r.desiredRepo == nil {
		r.far.read = true // nothing is saved here
		r.trustEarlierLocked()
		return nil
	}
	rows, err := r.desiredRepo.List(ctx)
	var teams []*persistence.Team
	if err == nil {
		teams, err = r.desiredRepo.Teams(ctx)
	}
	if err != nil {
		r.desiredRepo = nil
		return err
	}
	r.loaded, r.far.read = time.Now(), true
	var ended time.Time
	if r.stateDir != "" {
		ended, r.lastEnd = howItEndedLast(r.lastAlive())
	}
	r.saysItRunsLocked(r.loaded, runsWell)
	var over changed
	starts, stops := r.Limit("", limits.Starts), r.Limit("", limits.Stops)
	for _, row := range rows {
		d, err := desiredOf(row)
		if err != nil {
			d = &desired{id: row.AgentID, spec: SpawnSpec{Name: row.Name}, home: row.Name, created: row.CreatedAt, unread: true,
				attempts: starts, lastError: "what was saved of it cannot be read: " + err.Error()}
		}
		switch {
		case d.stopped:
			d.state, d.lastError = stateStopped, ""
		case !comeBack:
			d.state = stateOff
		case d.attempts >= starts:
			d.state = stateFailed
			if d.lastError == "" {
				d.lastError = fmt.Sprintf("it was started %d times, and each time Agenity ended soon after", d.attempts)
			}
		case d.stops >= stops:
			d.state = stateFailed
			d.lastError = fmt.Sprintf("it was started %d times, and each time Agenity was told to stop soon after", d.stops)
		default:
			d.state, d.lastError = stateQueued, ""
		}
		if d.state == stateQueued || d.state == stateFailed {
			r.cutOffLocked(d, ended)
			if is := r.limits().In(d.spec.Team); is(limits.AskFirst) == 0 { // it is saved when the lead is told
				d.holdsNow(is(limits.Together), r.sums(d.spec.Team))
			}
		}
		if r.desired[d.id] = d; d.led != "" || leftOfItself(d) { // the next lead has all that it wrote down
			over.gone = append(over.gone, d)
		}
	}
	if slices.ContainsFunc(over.gone, leftOfItself) {
		over.goneTeams = append(over.goneTeams, Itself)
		teams = slices.DeleteFunc(teams, func(t *persistence.Team) bool { return t.Name == Itself })
	}
	for _, d := range r.keepFoldersLocked() {
		if !slices.Contains(over.gone, d) {
			over.agents = append(over.agents, d)
		}
	}
	_ = r.changeLocked(over)
	r.forYou.GoesOn(placesLocked(slices.Collect(maps.Values(r.desired)))) // the Agenity before can have ended before it did
	r.loadTeamsLocked(teams)                                              // before the first one starts: the text of its team names the others
	// Their sessions of the last run are over. The agents are shown instead.
	ids, _ := r.sessionsRepo.List(ctx)
	for _, id := range ids {
		if state, err := r.sessionsRepo.Get(ctx, id); err == nil {
			if of, _ := state["agent_id"].(string); r.desired[of] != nil {
				_ = r.sessionsRepo.Delete(ctx, id)
			}
		}
	}
	r.trustEarlierLocked()
	return nil
}

// GitAccess sets how the tokens for git are looked up, at every start of an agent
// with SpawnSpec.GitAccess: that of the account of its project, and what else is kept for
// all agents, but nothing for those kinds of Git servers. See tokenNow.
func (r *Runtime) GitAccess(lookUp func(account string, noOther []GitProviderKind) []string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.gitAccess = lookUp
}

// ComesBack says whether name belongs to an agent that BringBack starts, or gave
// up and shows.
func (r *Runtime) ComesBack(name string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	d := r.wantedLocked(name)
	return d != nil && d.state != stateOff
}

// Waiting are the agents that should run and do not, and what they wait for.
func (r *Runtime) Waiting() []*SessionInfo {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.waitingLocked()
}

func (r *Runtime) waitingLocked() (all []*SessionInfo) {
	for _, d := range r.desired {
		if d.state != stateRuns && !d.spec.itself {
			info := d.infoLocked()
			info.ComingBack.Without = r.beginsWithoutLocked(d)
			all = append(all, r.shownLocked(info))
		}
	}
	return append(all, r.betweenLocked()...)
}

func (d *desired) infoLocked() *SessionInfo {
	why := &ComingBack{State: d.state, Reason: d.lastError, Attempts: d.attempts}
	if d.output != "" {
		why.Reason += ": " + d.output
	}
	if d.state == stateWaiting {
		next := d.next
		why.NextTry = &next
	}
	halt := d.halt
	if d.state == stateStopped {
		halt = nil // it is stopped, and that is why it does not answer
	}
	repo := normalizeRepoURL(withoutPassword(d.spec.RepoURL))
	if repo == "" && d.repo != nil { // of an agent that was started in a folder: without it a stopped project has no board
		repo = *d.repo
	}
	return &SessionInfo{
		ID: d.id, AgentID: d.id, Name: d.spec.Name, AgentSlug: d.spec.AgentSlug, Team: d.spec.Team, Role: d.spec.Role,
		Cwd: d.spec.Cwd, RepoURL: repo, CreatedAt: d.created, AgentCreatedAt: d.created,
		Icon: d.icon, Paused: d.paused, SystemPrompt: d.spec.SystemPrompt, StatSheet: d.spec.StatSheet,
		ClaudeTokenID: d.spec.ClaudeTokenID, ClaudeAccount: d.spec.ClaudeAccount,
		ComingBack: why, Halt: halt, Where: d.spec.Where,
	}
}

// BringBack starts the agents that should run and do not, until ctx ends.
func (r *Runtime) BringBack(ctx context.Context) {
	var beside sync.WaitGroup
	beside.Go(func() { r.goesOn(ctx) })
	defer beside.Wait()
	for ctx.Err() == nil {
		d, pause := r.nextBack()
		if d == nil {
			select {
			case <-ctx.Done():
			case <-time.After(pause):
			case <-r.wake:
			}
			continue
		}
		if info, s, err := r.startAgain(itDoes, d, true, false); err == nil {
			r.settle(ctx, info.ID, s, d)
		}
	}
}

// nextBack is the agent to start now, or how long there is nothing to do. The one
// with the fewest attempts comes first: one that takes the daemon down does so
// when most of the others are back. Among equals it is the one that waits longest for its
// turn: else two whose person is gone, tried again and again, keep a third one from its start.
// Those that find no memory at the same look wait since the same moment, and come as they were made.
func (r *Runtime) nextBack() (*desired, time.Duration) {
	m := r.memoryNow()
	r.mu.Lock()
	defer r.mu.Unlock()
	now, pause := time.Now(), time.Minute
	var due []*desired
	for _, d := range r.desired {
		if d.state != stateQueued && d.state != stateWaiting || r.restarting[d.spec.Name] { // a handoff may take its conversation
			continue
		}
		if wait := d.next.Sub(now); wait > 0 {
			pause = min(pause, wait)
			continue
		}
		due = append(due, d)
	}
	if len(due) == 0 || r.stopping {
		return nil, pause
	}
	due = slices.DeleteFunc(due, func(d *desired) bool {
		why := r.notLetInLocked(d.spec) // wherever it would run
		if why == nil && d.spec.needsRoom() {
			if no := r.couldReadLocked(SpawnSpec{Where: d.spec.Where, Lets: d.lets}); no != nil && no.Apart != "" {
				why = errors.New(cmp.Or(d.behind, outSoon))
			} else if no != nil {
				why = no
			} else if no := r.noMemoryLocked(m, d.spec.AgentSlug, 1, d); no != nil {
				why = no
			}
		}
		if why == nil {
			return false
		}
		d.state, d.next, d.output, d.lastError = stateWaiting, now.Add(r.pace.memory), "", why.Error()
		return true
	})
	if len(due) == 0 {
		return nil, r.pace.memory
	}
	first := due[0]
	for _, d := range due[1:] {
		if cmp.Or(cmp.Compare(d.attempts+d.stops, first.attempts+first.stops), d.next.Compare(first.next), d.created.Compare(first.created)) < 0 {
			first = d
		}
	}
	first.state = stateStarting
	return first, 0
}

// Start starts an agent that waits or is stopped, now, because a person asks for it. It goes
// on with its conversation. The error is NoMemory when there is none for it, and nothing has
// changed then.
func (r *Runtime) Start(name string) (*SessionInfo, error) {
	return r.StartNow(itDoes, name, true, false)
}

// StartNow is Start, or StartFresh when it does not go on. With anyway it starts also where
// memory is missing, as far as NoMemory.Anyway allows that. The error is CouldRead where it could read what no agent may,
// and nobody has said that this one can.
func (r *Runtime) StartNow(by Doer, name string, goesOn, anyway bool, said ...Lets) (*SessionInfo, error) {
	m := r.memoryNow()
	r.mu.Lock()
	d := r.wantedLocked(name)
	if no := r.pausedNoLocked(d); no != nil && by != itDoes {
		r.mu.Unlock()
		return nil, no
	}
	if info, err := r.agentLocked(name); err == nil {
		over := info.Exited
		r.mu.Unlock()
		if over || !goesOn { // it may still be shown, with what it printed last
			return r.restart(by, name, goesOn, anyway, lets(said))
		}
		return nil, fmt.Errorf("runtime.Start: %q runs already", name)
	} else if d == nil || errors.Is(err, ErrBusy) {
		r.mu.Unlock()
		return nil, fmt.Errorf("runtime.Start: %w", err)
	}
	if err := r.notLetInLocked(d.spec); err != nil {
		r.mu.Unlock()
		return nil, err
	}
	if r.notBesideLocked(d.spec) != nil { // it ran there before none may, see apart.go
		r.mu.Unlock()
		if info, err := r.startsOut(d, goesOn); info != nil || err != nil {
			return info, err
		}
		r.mu.Lock()
	}
	if no := r.couldReadLocked(SpawnSpec{Where: d.spec.Where, itself: d.spec.itself, Lets: lets(said)}); no != nil {
		r.mu.Unlock()
		return nil, no
	}
	if no := r.noMemoryLocked(m, d.spec.AgentSlug, 1, d); no != nil && d.spec.needsRoom() && !(anyway && no.Anyway) {
		r.mu.Unlock()
		return nil, no
	}
	d.lets = lets(said)
	if d.stopped || !goesOn { // the person tells it what comes now
		d.work.Cut, d.work.Turn = nil, time.Time{}
	}
	d.stopped, d.state, d.attempts, d.stops, d.tries = false, stateStarting, 0, 0, 0
	var unread []string
	if !goesOn {
		r.mu.Unlock()
		unread = r.leavesTalk(d)
		r.mu.Lock()
	}
	r.goesOnForPersonLocked(d)
	if anyway && d.far != nil { // somebody has read that its work could not be saved
		d.far.lets = true
	}
	if !goesOn {
		d.forgetsTalkLocked()
		d.conversation, d.start = "", "" // else a next try goes on with it
	}
	r.mu.Unlock()
	info, _, err := r.startAgain(by, d, goesOn, true)
	if err == nil {
		r.givesAgain(name, unread)
	}
	return info, err
}

// startAgain starts an agent that did not run. Its state is stateStarting. asked says that a
// person asks for it.
func (r *Runtime) startAgain(by Doer, d *desired, goesOn, asked bool) (*SessionInfo, *session.Session, error) {
	defer r.comes(d.id)() // what the person wrote meanwhile comes first, see giveMissed
	r.mu.Lock()
	spec, lost := d.spec, d.argsLost
	spec.Lets, d.lets = d.lets, false
	d.wasOn = spec.storedAccount()
	if !asked && (!d.work.Turn.IsZero() || len(d.work.Unread) > 0) { // its program ended in the middle of a turn, or with a message that it had not read
		own := d.work.Cut == nil // as in cutOffOwn
		c := d.work.cutOff(time.Now())
		c.Own = c.Own || own
	}
	hears := d.work.Cut != nil && r.workHooks.Tell != nil // see goes_on.go
	r.mu.Unlock()
	spec.desired, spec.goesOn, spec.cameBack, spec.asked = d, goesOn, true, asked
	var info *SessionInfo
	var s *session.Session
	err := errArgsLost
	if !lost {
		info, s, err = r.Spawn(spec)
	}
	if err != nil {
		r.notStarted(d, err)
		return nil, nil, err
	}
	r.did(by, "agent_came_back", strings.TrimSpace(fmt.Sprintf("agent %q is back. %s", spec.Name, info.Note)), map[string]any{"name": spec.Name, "resumed": info.Resumed})
	if !hears {
		r.tellWhatIsOpen(info, spec.storedAccount())
	}
	r.tellToBegin(d, info)
	r.followsAnswers(d) // the Agenity before this one could have missed something
	r.giveMissed(d)
	r.mu.Lock()
	loop := r.shepherdLoops[spec.Name]
	if loop == nil && d.rounds {
		loop = func(s *session.Session) { r.watchTeam(s, spec.Name) }
	}
	r.mu.Unlock()
	if spec.Role == RoleShepherd && loop != nil {
		// It is told nothing, see cutOffLocked. claude-code itself asks its model one word
		// at every start, "quota", for an answer of one token.
		go func() {
			select {
			case <-s.Told():
				loop(s)
			case <-s.Done():
			}
		}()
	}
	return info, s, nil
}

// ShepherdLoop names the loop that goes on when the shepherd called name comes
// back and somebody has written to it, in place of the usual one.
func (r *Runtime) ShepherdLoop(name string, loop func(*session.Session)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.shepherdLoops == nil {
		r.shepherdLoops = map[string]func(*session.Session){}
	}
	r.shepherdLoops[name] = loop
}

var (
	errArgsLost     = errors.New("it was started with arguments that Agenity does not keep, because they may hold a key or a task. Remove it and start it anew")
	errUnknownAgent = errors.New("unknown agent")
)

// notStarted says when an agent that is wanted and could not be started is tried
// again. While nobody is signed in to its account, the start was not counted, and it is
// tried until somebody is.
func (r *Runtime) notStarted(d *desired, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	d.ended = "" // that was an earlier one
	r.notStartedLocked(d, err, "")
}

func (r *Runtime) notStartedLocked(d *desired, err error, output string) {
	if r.desired[d.id] != d {
		return // somebody stopped it
	}
	if !errors.Is(err, errStopping) {
		d.lastError, d.output = strings.TrimPrefix(strings.TrimPrefix(err.Error(), "runtime.Spawn: "), "agent secrets: "), output
	}
	if !waitsForOwnSignIn(err) {
		d.halt = nil
	}
	pause := r.pace.pause(d.tries)
	d.tries++
	d.next = time.Now().Add(pause)
	switch {
	case !r.comeBack:
		d.state = stateOff
	case d.attempts >= r.Limit("", limits.Starts) && !errors.As(err, new(*NotKept)), errors.Is(err, ErrFolder), errors.Is(err, errUnknownAgent), errors.Is(err, errArgsLost), errors.Is(err, errTwoOnOne), errors.Is(err, errItsOwnIsGone), errors.Is(err, errGetsNoOther):
		d.state = stateFailed
	default:
		d.state = stateWaiting
	}
	fmt.Fprintf(os.Stderr, "[chepherd-come-back] %s does not run (%s): %s\n", d.spec.Name, d.state, d.lastError)
	_ = r.saveLocked(d)
	select {
	case r.wake <- struct{}{}:
	default:
	}
}

// pause is the one before the next try after n that came to nothing, up to a
// fifth shorter or longer, so that many do not ask for an account together.
func (p pace) pause(n int) time.Duration {
	if len(p.pauses) == 0 {
		return 0
	}
	usual := p.pauses[min(n, len(p.pauses)-1)]
	return time.Duration(float64(usual) * (0.8 + 0.4*rand.Float64()))
}

// settle waits until a new agent has started up, so that the next one does not
// start on top of it. One on its last attempt is watched alone the whole time: if
// the daemon ends now, it is known who did it.
func (r *Runtime) settle(ctx context.Context, id string, s *session.Session, d *desired) {
	r.mu.Lock()
	act, last := r.activity[id], d.attempts >= r.Limit("", limits.Starts)
	r.mu.Unlock()
	limit := r.pace.settle
	if last {
		limit = r.pace.steady
	}
	for from := time.Now(); time.Since(from) < limit; {
		select {
		case <-ctx.Done():
			return
		case <-s.Done():
			return
		case <-time.After(r.pace.quiet / 4):
		}
		// A slow claude-code can print nothing for a while and still load.
		if _, starting := answering.Load(s); last || starting || act == nil {
			continue
		}
		act.mu.Lock()
		printed := act.last
		act.mu.Unlock()
		if !printed.IsZero() && time.Since(printed) >= r.pace.quiet {
			return
		}
	}
}

// Shutdown stops all agents together because the daemon ends, and waits for them
// and for a start that is under way, but no longer than limit. They stay wanted.
func (r *Runtime) Shutdown(limit time.Duration) {
	r.mu.Lock()
	r.stopping = true
	var all sync.WaitGroup
	var c changed
	now := time.Now()
	r.saysItRunsLocked(now, wasToldStop)
	for id, info := range r.info {
		if d := r.desired[info.AgentID]; d != nil && !info.Exited {
			if d.attempts != 0 {
				d.attempts = 0 // it did not end the daemon
				d.stops++
			}
			d.work.cutOff(now)
			c.agents = append(c.agents, d)
		}
		name := info.Name
		all.Add(1)
		go func() {
			defer all.Done()
			_ = r.stop(name, id)
		}()
	}
	all.Add(1)
	go func() { defer all.Done(); r.starts.Wait() }()
	all.Go(r.endVoice)
	_ = r.changeLocked(c) // also what could not be saved before
	r.mu.Unlock()
	done := make(chan struct{})
	go func() { all.Wait(); r.endBuiltInGit(); close(done) }() // an agent can push until its end
	over, long := time.After(limit), time.After(time.Second)
	for {
		select {
		case <-done:
			return
		case <-long: // without a word a person takes it for a program that hangs
			fmt.Fprintf(os.Stderr, "Waiting until the agents have ended, %s at most.\n", limit)
		case <-over:
			fmt.Fprintln(os.Stderr, "[chepherd-stop] not every agent ended in time")
			return
		}
	}
}

var (
	cursorMoves   = regexp.MustCompile("\x1b\\[[0-9]*[CG]")
	terminalCodes = regexp.MustCompile("\x1b(\\[[0-?]*[ -/]*[@-~]|\\][^\x07\x1b]*(\x07|\x1b\\\\)|[()].|[^\\[\\]()])|[\x00-\x09\x0b-\x1f]")
)

// printed is the text of what a program printed. claude-code moves the cursor to the
// next word and prints no space.
func printed(output string) string {
	return terminalCodes.ReplaceAllString(cursorMoves.ReplaceAllString(output, " "), "")
}

// lastLine is the last line with text that a program printed.
func lastLine(output string) string {
	lines := strings.Split(printed(output), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if line := strings.TrimSpace(lines[i]); line != "" {
			return fmt.Sprintf("%.200s", line)
		}
	}
	return ""
}
