package runtime

import (
	"cmp"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/agenity-org/agenity/internal/limits"
	"github.com/agenity-org/agenity/internal/ptyhost/session"
)

// Work that a restart cut off goes on by itself.
//
// The row of an agent says whether its turn runs and which messages it has not read. When Agenity
// ends, that is what was cut off. The next one brings the agents back (come_back.go), and then it
// tells each what happened and what it had to do: one after the other, and once. Who had nothing
// open hears nothing. A lead whose project has an open ticket hears how its agents came back, and
// it hears that last. Where all of it is as it was, it hears nothing either: to read its whole
// conversation again for that is what the person pays for.
//
// The row says that an agent was told before the message goes out, and that its turn runs. So no
// restart is told twice. When Agenity ends between the two, the next one finds a turn that was cut
// off, and tells it then.

// work is what the next Agenity has to know of what an agent does.
type work struct {
	Turn   time.Time   `json:"turn,omitzero"`    // its turn began then and is not over
	Unread []string    `json:"unread,omitempty"` // the messages that were typed for it and that it has not read
	Waits  []string    `json:"waits,omitempty"`  // those that its program on another computer does not have yet: that one runs on without Agenity, and nothing is cut off
	Cut    *cut        `json:"cut,omitempty"`    // what a restart cut off, until it is told
	Told   []time.Time `json:"told,omitempty"`   // when it was told to go on, as often as that counts in an hour, see patience
	Lost   []time.Time `json:"lost,omitempty"`   // the same, but only because its own container had ended
	Again  string      `json:"again,omitempty"`  // the order that it was told once more. That one alone is no reason to tell it again
	Word   time.Time   `json:"word,omitzero"`    // then the person did something for it last, or a pause was over, after it was told to go on
	Stands bool        `json:"stands,omitempty"` // it is not told for a while, see stands_still.go
	Stood  time.Time   `json:"stood,omitzero"`   // since then, or then last
	Times  int         `json:"times,omitempty"`  // so often, one after another
	Said   bool        `json:"said,omitempty"`   // the person has read that
}

// cut is what a restart did to an agent.
type cut struct {
	At     time.Time `json:"at,omitzero"` // zero when nobody knows
	Mid    bool      `json:"mid,omitempty"`
	Unread []string  `json:"unread,omitempty"`
	Own    bool      `json:"own,omitempty"`    // only its own program had ended
	Older  bool      `json:"older,omitempty"`  // an Agenity that ran before did not note what it did
	Stays  bool      `json:"stays,omitempty"`  // it was to be replaced, and is not
	Holds  bool      `json:"holds,omitempty"`  // its plan waited for a yes until then, see holdsNow
	Why    string    `json:"why,omitempty"`    // its container ended with it, for this reason, see lost
	Memory bool      `json:"memory,omitempty"` // that was its memory
	Empty  bool      `json:"empty,omitempty"`  // its program began in a new place without its conversation, see beganEmpty
	Moved  bool      `json:"moved,omitempty"`  // because it has moved
}

// ofItsContainer is whether nothing but the container of that agent had ended.
func (c *cut) ofItsContainer() bool { return c.Own && c.Why != "" }

const (
	mostTold   = 2   // so often within pace.again. The next time waits until that is over: a program that ends again and again may cost nothing
	mostUnread = 50  // that are kept of one agent
	mostRead   = 500 // messages of all agents in which its last order is looked for

	mostOfOrder = 8000 // characters of the last order
	mostOfWords = 1200 // of each other message
	mostEarlier = 5    // orders before that one, and words of its own, for one that knows nothing
	mostNamed   = 20   // files, tickets or agents in one list
)

// WorkHooks is what only others know or can do.
type WorkHooks struct {
	Talked  func() []SentMessage                                                 // the newest messages to and from agents, the oldest first
	Message func(id string) (SentMessage, error)                                 // one of them, however old it is
	Told    func(agentID, team string) []SentMessage                             // what an agent told the person last, the same
	Tickets func(ctx context.Context, address string) ([]TicketNow, error)       // of a repository
	Tell    func(name, text string) error                                        // gives an agent a message that stands in no chat
	Once    func(name, id, text string) error                                    // the same under this ID: no conversation gets it twice
	Page    func(ctx context.Context, name string, t Ticket, back string) string // with which an agent begins a conversation about a ticket; back is why it came back
	Tries   func(name string) bool                                               // whether something runs that an agent tries, and hears of when it is over
	Calls   func(name string) bool                                               // whether its call of a connected tool is on its way after a yes
}

// TicketNow is a ticket as it stands now.
type TicketNow struct {
	Number  int
	Title   string
	Open    bool // it is to be done: neither closed nor set aside
	In      bool // whoever built it says that it is ready to be looked at, or it is in
	Updated time.Time
	Closed  time.Time // zero while it is not
}

// KeepWork says how agents are told to go on after a restart. Without it nobody is told.
func (r *Runtime) KeepWork(h WorkHooks) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.workHooks = h
}

// ─── what an agent does ──────────────────────────────────────────

// cutOff notes that the work of an agent stopped at a time. One that was not told of an earlier
// stop hears of both as of one.
func (w *work) cutOff(at time.Time) *cut {
	c := cut{At: at}
	if w.Cut != nil {
		c = *w.Cut
	}
	c.Mid = c.Mid || !w.Turn.IsZero()
	c.Unread = slices.Clone(c.Unread)
	for _, id := range w.Unread {
		if !slices.Contains(c.Unread, id) {
			c.Unread = append(c.Unread, id)
		}
	}
	w.Cut, w.Turn, w.Unread = &c, time.Time{}, nil
	return &c
}

// without is all but one, in a new slice.
func without(all []string, one string) []string {
	return slices.DeleteFunc(slices.Clone(all), func(s string) bool { return s == one })
}

// reads takes a message from those that the agent has not read, also from those before a restart.
func (w *work) reads(message string) (was bool) {
	was = slices.Contains(w.Unread, message)
	w.Unread, w.Waits = without(w.Unread, message), without(w.Waits, message)
	if w.Cut != nil && slices.Contains(w.Cut.Unread, message) {
		c := *w.Cut
		c.Unread, was = without(c.Unread, message), true
		w.Cut = &c
	}
	return was
}

// wentOn takes a stop back: on another computer the agent worked on while no Agenity was there. It returns the messages that the last Agenity
// still had in its hands. Nobody else brings them.
func (r *Runtime) wentOn(d *desired) (waits []string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	c := d.takesBack()
	if c == nil {
		return nil
	}
	if c.Mid && d.work.Turn.IsZero() {
		d.work.Turn = time.Now() // its screen says when that is over
	}
	_ = r.saveLocked(d)
	return slices.DeleteFunc(slices.Clone(c.Unread), func(id string) bool { return !slices.Contains(d.work.Waits, id) })
}

// takesBack forgets a stop and returns it. What was not read stays unread.
func (d *desired) takesBack() *cut {
	c := d.work.Cut
	if c != nil {
		d.work.Unread, d.older = append(slices.Clone(c.Unread), d.work.Unread...), c.Older
	}
	d.work.Cut, d.work.Stands = nil, false
	return c
}

// getsMessage notes a message that is about to be typed into the session with this ID.
func (r *Runtime) getsMessage(id, from, message string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	info := r.info[id]
	if info == nil || r.desired[info.AgentID] == nil {
		return
	}
	d := r.desired[info.AgentID]
	if IsPerson(from) && !slices.Contains(d.work.Waits, message) { // in its own name Agenity itself passes on only what other agents say, and
		r.goesOnForPersonLocked(d) // what the last Agenity had in its hands the person did not write just now
		d.about.Person = time.Now()
	}
	d.about.Waits = without(d.about.Waits, message)
	if d.far != nil {
		d.far.Worked = true
	}
	d.gets(id, message)
	r.wroteLocked(from, d)
	d.work.reads(message)
	d.work.Unread = append(d.work.Unread, message)
	if d.far != nil {
		d.work.Waits = newest(append(d.work.Waits, message), mostUnread)
	}
	if over := len(d.work.Unread) - mostUnread; over > 0 {
		d.work.Unread = d.work.Unread[over:]
	}
	_ = r.saveLocked(d)
}

// waitsNoMore notes that the program of an agent has a message now. The next Agenity does not bring it once more.
func (r *Runtime) waitsNoMore(agent, message string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if d := r.desired[agent]; d != nil && slices.Contains(d.work.Waits, message) {
		d.work.Waits = without(d.work.Waits, message)
		_ = r.saveLocked(d)
	}
}

// typed are the messages that the program in one session got.
type typed struct {
	session  string
	messages []string
}

func (d *desired) gets(session, message string) {
	if d.typed.session != session {
		d.typed = typed{session: session}
	}
	if !slices.Contains(d.typed.messages, message) {
		d.typed.messages = newest(append(d.typed.messages, message), mostUnread)
	}
}

// HasRead notes that an agent has read a message. It does so in a turn.
func (r *Runtime) HasRead(by Caller, message string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	d := r.desired[by.ID]
	if d == nil || d.spec.itself {
		return
	}
	if was := d.work.reads(message); was || d.work.Turn.IsZero() {
		if d.work.Turn.IsZero() {
			d.work.Turn = time.Now()
			d.promise.goesOn()
		}
		_ = r.saveLocked(d)
	}
}

// Unread are the messages that an agent was given and has not read yet, also those from before a restart.
func (r *Runtime) Unread(name string) (all []string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if d := r.wantedLocked(name); d != nil {
		if d.work.Cut != nil {
			all = append(all, d.work.Cut.Unread...)
		}
		all = append(all, d.work.Unread...)
	}
	return all
}

// TurnBegins notes that the program of an agent said so.
func (r *Runtime) TurnBegins(by Caller) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.turnLocked(r.desired[by.ID], true)
}

// turnEnds notes that the program of an agent said so. What it prints after that is no turn until
// somebody presses Enter again.
func (r *Runtime) turnEnds(by Caller) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if d := r.desired[by.ID]; d != nil {
		d.turnOver = time.Now()
		r.turnLocked(d, false)
	}
}

func (r *Runtime) turnLocked(d *desired, runs bool) {
	if d == nil || d.spec.itself || r.stopping || d.work.Turn.IsZero() != runs { // what ends now is cut off
		return
	}
	tookLocked(d)
	if !runs {
		r.castsLocked(d, d.work.Turn)
		d.about.Turns++
		d.promise.Over = time.Now()
	} else {
		d.promise.goesOn()
	}
	d.work.Turn = time.Time{}
	if runs {
		d.work.Turn = time.Now()
		if d.far != nil {
			d.far.Worked = true
		}
	} else if r.AsksMoved(); d.work.Stands { // somebody told it something, and it has done that
		d.takesBack()
	}
	_ = r.saveLocked(d)
}

// WorksForTest says whether the turn of an agent runs, and which messages it has not read.
func (r *Runtime) WorksForTest(name string) (turn bool, unread []string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	d := r.wantedLocked(name)
	return !d.work.Turn.IsZero(), slices.Clone(d.work.Unread)
}

// followTurns looks at the screens: each program shows that it works while it does. Most of them
// say neither when a turn begins nor when it ends, and Claude Code does not say it when a person
// stopped it.
func (r *Runtime) followTurns() {
	type one struct {
		d     *desired
		sess  *session.Session
		over  time.Time
		still bool
	}
	var all []one
	r.mu.Lock()
	for _, d := range r.desired {
		id := r.byName[d.spec.Name]
		info, sess, act := r.info[id], r.sessions[id], r.activity[id]
		if d.spec.itself || info == nil || info.Exited || sess == nil || act == nil {
			continue
		}
		if act.over != nil {
			continue // it says so itself
		}
		_, _, _, idle := act.snapshot()
		if still := idle >= stillFor.Seconds(); still != d.work.Turn.IsZero() {
			all = append(all, one{d, sess, d.turnOver, still})
		}
	}
	r.mu.Unlock()
	for _, o := range all {
		if !o.still { // it prints, and that is a turn when somebody has told it something
			enter := o.sess.LastEnter()
			if !enter.After(o.over) || o.sess.LastOperatorWrite().After(enter) {
				continue
			}
		}
		r.mu.Lock()
		if r.sessions[r.byName[o.d.spec.Name]] == o.sess && o.d.turnOver.Equal(o.over) {
			r.turnLocked(o.d, !o.still)
		}
		r.mu.Unlock()
	}
}

// ─── when Agenity ended ──────────────────────────────────────────

func (r *Runtime) lastAlive() string { return filepath.Join(r.stateDir, "last-alive") }

// cutOffLocked notes, before the agents come back, what the end of the last Agenity did to d.
func (r *Runtime) cutOffLocked(d *desired, ended time.Time) {
	if d.spec.itself || d.spec.Role == RoleShepherd || d.led != "" || d.took != nil && !d.took.Worked { // see tellToBegin
		d.work.Cut, d.work.Turn = nil, time.Time{}
		return
	}
	d.work.cutOff(ended).Older = d.older
}

// ─── who is told now ─────────────────────────────────────────────

// goesOn tells the agents that came back, one after the other, until ctx ends.
func (r *Runtime) goesOn(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(r.pace.apart):
		}
		now := time.Now()
		r.isAlive(now)
		r.tellsWhoWaits(now)
		r.triesAgain(now)
		if d, info := r.nextToGoOn(now); d != nil {
			r.goOn(ctx, d, info)
		} else {
			r.saysWhoStands(now)
		}
	}
}

// nextToGoOn is the one that is told now, nil when there is none.
func (r *Runtime) nextToGoOn(now time.Time) (*desired, *SessionInfo) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.workHooks.Tell == nil || r.stopping {
		return nil, nil
	}
	var first *desired
	for _, d := range r.desired {
		id := r.byName[d.spec.Name]
		info, sess := r.info[id], r.sessions[id]
		if d.work.Cut == nil || d.state != stateRuns || info == nil || info.Exited || sess == nil || now.Before(d.tellAt) ||
			r.quietLockedWhy(d) != "" || r.waitsLocked(d, now) > 0 || r.awaitsItsAgentsLocked(d, now) || r.comesNextLocked(d, now) { // see anew.go
			continue
		}
		if _, starting := answering.Load(sess); starting {
			continue
		}
		if r.isToldLocked(d) {
			continue // that comes first
		}
		if first == nil || d.created.Before(first.created) {
			first = d
		}
	}
	if first == nil {
		return nil, nil
	}
	return first, copyOf(r.info[r.byName[first.spec.Name]])
}

// isToldLocked is whether somebody is telling d something just now, or its program has not done with what it was told. Until then nobody knows
// whether a message is one that the agent never got, and it would hear that one twice: from us, and by itself.
func (r *Runtime) isToldLocked(d *desired) bool {
	o := r.overLocked(d)
	return r.coming[d.id] > 0 || o != nil && !o.rests()
}

// comes notes that somebody brings a message to an agent. It is called before the message is stored, and isThere when the program has it or
// the list of what the agent has not read.
func (r *Runtime) comes(agent string) (isThere func()) {
	add := func(n int) {
		r.mu.Lock()
		defer r.mu.Unlock()
		if r.coming == nil {
			r.coming = map[string]int{}
		}
		if r.coming[agent] += n; r.coming[agent] == 0 {
			delete(r.coming, agent)
		}
	}
	add(1)
	return sync.OnceFunc(func() { add(-1) })
}

// quietLockedWhy is why an agent is not told now although it runs, "" when nothing speaks against
// it. As soon as that is over it is told.
func (r *Runtime) quietLockedWhy(d *desired) string {
	if d.pays() {
		r.planGoesOnLocked(d) // as its next call would, see ModelFor
	}
	if no := cmp.Or(r.spentLocked(d), r.usedUpLocked(d)); no != nil {
		return no.says
	}
	switch {
	case d.work.Stands && d.work.Cut != nil && d.work.Cut.Own:
		return "it ended again and again in the middle of its work. It is tried again at " + clock(d.work.Stood.Add(d.work.pause())) + ", and at once when the person writes. " + d.work.Cut.Why
	case d.work.Stands:
		return "Agenity ended again and again within an hour in the middle of its work. It is tried again at " + clock(d.work.Stood.Add(d.work.pause())) + ", and at once when the person writes"
	case d.paused:
		return "it is paused"
	case r.itsPauseLocked(d) != nil:
		return "its project is paused"
	case d.rests != nil:
		return "the limit of its subscription is reached. It goes on by itself at " + clock(*d.rests)
	case d.shift != nil:
		return "it hands its work over to an agent on another subscription"
	}
	return ""
}

// waitsLocked is how long an agent waits that was told to go on mostTold times just now.
func (r *Runtime) waitsLocked(d *desired, now time.Time) time.Duration {
	told := d.work.told(now)
	if n := len(told); n >= mostTold {
		return told[n-mostTold].Add(r.pace.again).Sub(now)
	}
	return 0
}

// agentsOfLocked are the ones that a lead has to see to: those below it, and those in its team.
func (r *Runtime) agentsOfLocked(lead *desired) (all []*desired) {
	is, _ := r.standingLocked(lead.spec.Name)
	for _, d := range r.desired {
		if d == lead || d.spec.itself || d.spec.trial != "" || d.led != "" || d.spec.Role == RoleShepherd {
			continue
		}
		one, _ := r.standingLocked(d.spec.Name)
		if slices.Contains(d.above(), lead.id) || is.Team != "" && one.Team == is.Team {
			all = append(all, d)
		}
	}
	slices.SortFunc(all, func(a, b *desired) int { return cmp.Or(a.created.Compare(b.created), cmp.Compare(a.id, b.id)) })
	return all
}

// awaitsItsAgentsLocked is whether a lead waits until it can be told how all of them came back.
func (r *Runtime) awaitsItsAgentsLocked(lead *desired, now time.Time) bool {
	is, _ := r.standingLocked(lead.spec.Name)
	if !is.Leads() || lead.work.Cut.Own || now.Sub(r.loaded) > r.pace.team {
		return false
	}
	return slices.ContainsFunc(r.agentsOfLocked(lead), func(d *desired) bool {
		one, _ := r.standingLocked(d.spec.Name)
		if one.Leads() && !slices.Contains(d.above(), lead.id) { // two leads do not wait for each other
			return false
		}
		return r.comesLocked(d, now)
	})
}

// comesLocked is whether it is still open how d came back, and whether it goes on.
func (r *Runtime) comesLocked(d *desired, now time.Time) bool {
	switch d.state {
	case stateQueued, stateStarting, stateWaiting:
		return true
	case stateRuns:
		return d.work.Cut != nil && d.quiet == "" && r.quietLockedWhy(d) == "" && r.waitsLocked(d, now) <= 0
	}
	return false
}

// ordersLocked is whether a name may give d orders: the person, who also speaks through Agenity
// itself, whoever started it, and the lead of its team.
func (r *Runtime) ordersLocked(d *desired, from string) bool {
	if IsPerson(from) || from == Itself {
		return true
	}
	by := r.wantedLocked(from)
	if by == nil || by == d {
		return false
	}
	if slices.Contains(d.above(), by.id) {
		return true
	}
	is, _ := r.standingLocked(by.spec.Name)
	me, _ := r.standingLocked(d.spec.Name)
	return is.Leads() && !me.Leads() && is.Team == me.Team
}

// ─── what it is told ─────────────────────────────────────────────

// open is what an agent has to know to go on.
type open struct {
	cut   cut
	again time.Time // since then Agenity runs again

	leads, knows bool // knows: it has its conversation
	idle         bool // nothing is open, and it hears only what it does not know any more
	unanswered   bool // its last order has no answer
	tickets      []Ticket
	order        *SentMessage
	earlier      []SentMessage // orders before that one
	said         []SentMessage // by itself
	unread       []SentMessage
	has          []string // what its program got since it runs: that was not cut off
	newer        bool     // an order is among that
	changes      *Changes
	noChanges    error
	folderIs     string // see own_folder.go
	cwd          string
	whole        bool // its new container has all that the last one had

	agents []agentNow // of a lead
	board  []TicketNow
	plan   *Plan
	asks   bool // the person wants to be asked first, see limits.AskFirst
}

// agentNow is one of the agents of a lead.
type agentNow struct {
	name, is string
	tickets  []Ticket
	order    *SentMessage
	alone    bool // only whoever wrote that order and the agent read it
}

// goOn tells d to go on when something of it is open.
func (r *Runtime) goOn(ctx context.Context, d *desired, info *SessionInfo) {
	r.mu.Lock()
	if d.work.Cut == nil {
		r.mu.Unlock()
		return
	}
	hooks, again := r.workHooks, d.work.Again
	// In a new container it began anew and has not heard why, also when Agenity was started again
	// before it could tell it that.
	brought := d.far != nil && d.far.talk != "" // its conversation, into a new container
	anew := d.work.Cut.Empty || d.work.Cut.Why != "" && !brought
	o := open{cut: *d.work.Cut, whole: d.far != nil && d.far.Whole, again: r.loaded, knows: info.Resumed && !anew, tickets: slices.Clone(d.tickets)}
	is, _ := r.standingLocked(info.Name)
	o.leads, o.plan, o.asks = is.Leads(), d.plan, r.MayAsk(d.spec.Team, limits.AskFirst)
	o.folderIs, o.cwd = d.folderIs(), info.Cwd
	before := d.wasOn
	r.mu.Unlock()
	if info.Far != nil && info.Resumed && !anew && !brought {
		waits := r.wentOn(d)
		r.followsAnswers(d) // what it has said while no Agenity was there
		r.tellWhatIsOpen(info, before)
		r.givesAgain(info.Name, waits)
		return
	}

	halt := r.claudeRuntimeExtras(info).halt
	if h := r.stillHalted(info, halt); h != nil {
		r.isQuiet(d, whyHalted(h))
		return
	}
	r.mu.Lock()
	d.quiet = ""
	r.mu.Unlock()
	var talked, told []SentMessage
	if hooks.Talked != nil {
		talked = hooks.Talked()
	}
	if hooks.Told != nil {
		told = hooks.Told(d.id, is.Team)
	}
	several := r.several()
	r.mu.Lock()
	if d.work.Cut == nil || r.isToldLocked(d) { // somebody has written since it was chosen. It is looked at again
		r.mu.Unlock()
		return
	}
	// Where the messages stand is read after the messages: one that has come meanwhile is no order from before.
	if o.cut.Unread = slices.Clone(d.work.Cut.Unread); d.typed.session == info.ID {
		o.has = slices.Clone(d.typed.messages)
	}
	// What comes with its next conversation is none of its orders in this one.
	o.tickets = slices.DeleteFunc(o.tickets, func(t Ticket) bool { return t != d.about.Ticket && d.about.waitsFor(t) })
	talked = slices.DeleteFunc(talked, func(m SentMessage) bool { return slices.Contains(d.about.Waits, m.ID) })
	r.readsTalkLocked(&o, d, talked, told)
	r.mu.Unlock()
	o.cut.Mid = o.cut.Mid || halt != nil // what it was asked last was refused, and now it would not be
	o.unanswered = o.unanswered && o.order.ID != again
	tell := o.cut.Mid || o.cut.Holds || o.unanswered || len(o.unread) > 0

	if sees := o.sees(); sees || o.cut.Older && !tell {
		board, err := r.ticketsNow(ctx, hooks, is)
		if err != nil {
			fmt.Fprintf(os.Stderr, "[agenity-goes-on] the tickets of %s cannot be read now: %v\n", info.Name, err)
			if d.asks++; !tell && d.asks < 3 { // the network of a new container takes a moment
				r.isQuiet(d, "")
				return
			}
		}
		o.board = board
		r.mu.Lock()
		news := sees && (!o.knows || o.folderIs == folderNew || slices.ContainsFunc(r.agentsOfLocked(d), r.isOtherLocked))
		for _, t := range board {
			tell = tell || t.Open && (news || slices.ContainsFunc(o.tickets, func(m Ticket) bool { return m.Number == t.Number }))
		}
		if sees {
			o.agents = r.agentsNowLocked(d, talked, several)
			tell = tell || slices.ContainsFunc(r.agentsOfLocked(d), r.toldNowLocked)
		}
		r.mu.Unlock()
	}
	o.idle, tell = !tell, tell || o.cut.Empty
	if !tell {
		r.mu.Lock()
		speaker := r.speaksForLocked(d)
		lost, _ := r.newFoldersLocked(speaker)
		names := theirNames(lost)
		r.saidFolder = append(r.saidFolder, lost...)
		d.older = o.cut.Older
		d.folderIsTold()
		if d.work.Cut = nil; r.desired[d.id] == d {
			_ = r.saveLocked(d)
		}
		r.mu.Unlock()
		if len(names) > 0 {
			r.tellPerson(speaker, "Since Agenity was started again "+haveNewFolders(names))
		}
		r.tellWhatIsOpen(info, before)
		return
	}
	if r.leadsNowhere(ctx, d, info, is, o, hooks) {
		return
	}
	o.changes, o.noChanges = r.Changes(ctx, info.Name)
	if ctx.Err() == nil {
		r.tellsToGoOn(d, info, o, hooks)
	}
}

// isToldToGoOn says whether an agent whose subscription is fresh again hears of a restart anyway.
// Its last request was refused, so something of it is open.
func (r *Runtime) isToldToGoOn(d *desired) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if d.work.Cut == nil || r.workHooks.Tell == nil {
		return false
	}
	c := *d.work.Cut
	c.Mid = true
	d.work.Cut = &c
	return r.saveLocked(d) == nil
}

// saysItStays tells d that nobody takes its place after all. When it has not heard of a restart
// yet, it reads that there: both say that it goes on.
func (r *Runtime) saysItStays(d *desired, byPerson bool) {
	r.mu.Lock()
	later := d.work.Cut != nil && r.workHooks.Tell != nil
	if later {
		c := *d.work.Cut
		c.Mid, c.Stays = true, true
		d.work.Cut = &c
		if byPerson { // they had chosen another model or another place for it
			r.goesOnForPersonLocked(d)
		}
		_ = r.saveLocked(d)
	}
	r.mu.Unlock()
	if !later {
		r.sayTo(d, staysText)
	}
}

// isQuiet notes why an agent is not told now. It is looked at again in a while.
func (r *Runtime) isQuiet(d *desired, why string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	d.quiet, d.tellAt = why, time.Now().Add(6*r.pace.apart)
}

func whyHalted(h *Halt) string {
	switch h.Kind {
	case HaltSignIn:
		return "its Claude account is signed out. It goes on by itself once a person has signed in again"
	case HaltLimit:
		return "the limit of its subscription is reached. It goes on by itself at " + clock(*h.Until)
	case HaltModel:
		return "its account does not have its model"
	}
	return "its subscription has ended or may not be used here"
}

// ticketsNow are the tickets of the project of an agent, nil when it has none.
func (r *Runtime) ticketsNow(ctx context.Context, hooks WorkHooks, is Standing) ([]TicketNow, error) {
	repo, err := r.WhichRepo(is)
	if repo == "" || hooks.Tickets == nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, lookTime)
	defer cancel()
	return hooks.Tickets(ctx, repo)
}

// readsTalkLocked finds in what was said the last order of d, and whether it has answered that.
func (r *Runtime) readsTalkLocked(o *open, d *desired, talked, told []SentMessage) {
	name := d.spec.Name
	var orders []SentMessage
	for _, m := range talked {
		if m.At.Before(d.nameSince()) {
			continue // that was to or from another one, whose name it has now
		}
		if slices.Contains(o.cut.Unread, m.ID) && m.To == name {
			o.unread = append(o.unread, m)
		}
		switch {
		case m.To == name && r.ordersLocked(d, m.From) && slices.Contains(o.has, m.ID) && !slices.Contains(o.cut.Unread, m.ID):
			o.newer = true // it works on that, and would do it twice if it stood here again
		case m.To == name && r.ordersLocked(d, m.From) && (!m.Failed || slices.Contains(o.cut.Unread, m.ID)):
			orders = append(orders, m)
		case m.From == name:
			o.said = append(o.said, m)
		}
	}
	o.said = append(o.said, told...)
	slices.SortStableFunc(o.said, func(a, b SentMessage) int { return a.At.Compare(b.At) })
	if len(orders) == 0 {
		return
	}
	last := orders[len(orders)-1]
	o.order, o.earlier = &last, newest(orders[:len(orders)-1], mostEarlier)
	person := func(name string) bool { return IsPerson(name) || name == Itself }
	o.unanswered = !slices.ContainsFunc(o.said, func(m SentMessage) bool {
		return m.At.After(last.At) && (m.To == last.From || person(m.To) && person(last.From))
	})
	o.said = newest(o.said, mostEarlier)
}

func newest[T any](all []T, n int) []T { return all[max(len(all)-n, 0):] }

// toldNowLocked is whether d was told to go on since this Agenity runs.
func (r *Runtime) toldNowLocked(d *desired) bool {
	n := len(d.work.Told)
	return n > 0 && !d.work.Told[n-1].Before(r.loaded)
}

// isOtherLocked is whether the last restart has changed something of d that its lead has to know: it has not come back as it was, or it goes on with
// something. One that was stopped before is as it was.
func (r *Runtime) isOtherLocked(d *desired) bool {
	if d.stopped && d.lastError == "" {
		return false
	}
	info := r.info[r.byName[d.spec.Name]]
	return d.state != stateRuns || info == nil || info.Exited || !info.Resumed || d.folderIs() == folderNew || slices.Contains(r.saidFolder, d) ||
		d.work.Cut != nil || d.older || r.toldNowLocked(d)
}

// agentsNowLocked says of each agent of a lead how it came back and whether it goes on. several is whether there are several
// people: then an answer that one of them gave to an agent is not for its lead.
func (r *Runtime) agentsNowLocked(lead *desired, talked []SentMessage, several bool) (all []agentNow) {
	for _, d := range r.agentsOfLocked(lead) {
		one, info := agentNow{name: d.spec.Name, tickets: d.tickets}, r.info[r.byName[d.spec.Name]]
		for i := range talked {
			if talked[i].To == one.name && !talked[i].At.Before(d.nameSince()) && r.ordersLocked(d, talked[i].From) {
				one.order, one.alone = &talked[i], several && talked[i].alone()
			}
		}
		switch {
		case d.stopped:
			one.is = "is stopped, and only a person starts it"
			if d.lastError != "" {
				one.is = "is stopped: " + strings.TrimSuffix(d.lastError, ".")
			}
		case d.state == stateFailed, d.state == stateOff:
			one.is = "did not come back, and a person has to start it: " + strings.TrimSuffix(cmp.Or(d.lastError, "nobody knows why"), ".")
		case d.state != stateRuns, info == nil, info.Exited:
			one.is = "is not back yet"
			if d.lastError != "" {
				one.is += ": " + strings.TrimSuffix(d.lastError, ".")
			}
		default:
			one.is = "came back and knows nothing of what it did before"
			switch {
			case !info.Resumed && d.took != nil && d.took.Anew != nil:
				one.is = fmt.Sprintf("began a new conversation for ticket %d", d.took.Anew.Ticket.Number)
			case info.Resumed && info.Far != nil:
				one.is = "runs on another computer and was there all the time"
			case info.Resumed:
				one.is = "came back with its conversation"
			}
			if d.folderIs() == folderNew || slices.Contains(r.saidFolder, d) {
				one.is += ". Its folder is a new one, and what was in the old one is gone"
			}
			one.is += ". " + r.goesOnLocked(d, info)
		}
		all = append(all, one)
	}
	return all
}

func (r *Runtime) goesOnLocked(d *desired, info *SessionInfo) string {
	switch why := cmp.Or(r.quietLockedWhy(d), d.quiet); {
	case r.isDueLocked(d, time.Now()):
		return fmt.Sprintf("It begins a new conversation for ticket %d as soon as it has nothing to do", d.about.Next[0].Ticket.Number)
	case r.comesNextLocked(d, time.Now()):
		return fmt.Sprintf("It begins a new conversation for ticket %d as soon as the test of that is there", d.about.Next[0].Ticket.Number)
	case d.work.Cut != nil && d.work.Stands:
		return "It stays quiet: " + strings.TrimSuffix(why, ".")
	case r.toldNowLocked(d) && info.Resumed:
		return "Agenity has told it to go on"
	case r.toldNowLocked(d):
		return "Agenity gave it its orders and its last messages again and told it to go on"
	case d.work.Cut != nil && why != "":
		return "It stays quiet: " + strings.TrimSuffix(why, ".")
	case d.work.Cut != nil && r.waitsLocked(d, time.Now()) > 0:
		return "Agenity was started several times in a few minutes, so it is told to go on only at " + clock(time.Now().Add(r.waitsLocked(d, time.Now())))
	case d.work.Cut != nil:
		return "Agenity tells it in a moment to go on if something of it is open"
	case !d.work.Turn.IsZero():
		return "It is at work"
	case d.older:
		return "Nobody knows whether it was in the middle of its work: ask it, or give it its piece again"
	}
	return "It was in the middle of nothing and waits"
}

// tellsToGoOn writes down that d is told, and then tells it.
func (r *Runtime) tellsToGoOn(d *desired, info *SessionInfo, o open, hooks WorkHooks) {
	now := time.Now()
	r.mu.Lock()
	if r.stopping || r.desired[d.id] != d || d.stopped || d.work.Cut == nil || r.byName[d.spec.Name] != info.ID {
		r.mu.Unlock()
		return
	}
	before, folder := d.work, d.folderChange
	speaker := r.speaksForLocked(d)
	lost, whole := r.newFoldersLocked(speaker)
	names := theirNames(lost)
	d.folderIsTold()
	keeps := r.patience(d).hour
	d.work = work{Turn: now, Unread: before.Unread, Waits: before.Waits, Told: newest(append(slices.Clone(before.Told), now), keeps), Lost: before.Lost, Again: before.Again, Word: before.Word,
		Stood: before.Stood, Times: before.Times, Said: before.Said && before.Times > 0} // it stood still, and is tried again
	if o.cut.ofItsContainer() {
		d.work.Lost = newest(append(slices.Clone(before.Lost), now), keeps)
	}
	if o.order != nil {
		d.work.Again = o.order.ID
	}
	if err := r.saveLocked(d); err != nil { // the next Agenity would tell it once more
		d.work, d.folderChange, d.tellAt = before, folder, now.Add(time.Minute)
		r.mu.Unlock()
		return
	}
	r.saidFolder = append(r.saidFolder, lost...)
	first := !o.cut.Own && !slices.Contains(r.saidGoesOn, speaker)
	if first {
		r.saidGoesOn = append(r.saidGoesOn, speaker)
	}
	r.mu.Unlock()

	switch {
	case first:
		r.tellPerson(speaker, o.line(names, whole))
	case len(names) > 0:
		r.tellPerson(speaker, "Since Agenity was started again "+haveNewFolders(names))
	}
	r.mu.Lock()
	if o.unanswered && IsPerson(o.order.From) {
		r.wishLocked(d, wish{Owes: true, Serves: true, Open: true, Asked: true, Told: d.wish.Told, Tool: d.wish.Tool})
		r.answersToLocked(d, o.order.Talk, o.order.Person)
	}
	r.mu.Unlock()
	if err := hooks.Tell(info.Name, o.text()); err != nil { // it never got there
		fmt.Fprintf(os.Stderr, "[agenity-goes-on] %s could not be told to go on: %v\n", info.Name, err)
		r.mu.Lock()
		d.work.Turn, d.work.Cut, d.work.Told, d.work.Lost, d.work.Again, d.tellAt = time.Time{}, before.Cut, before.Told, before.Lost, before.Again, now.Add(6*r.pace.apart)
		d.folderChange = folder
		if r.desired[d.id] == d {
			_ = r.saveLocked(d)
		}
		r.mu.Unlock()
		return
	}
	if o.cut.Holds && o.plan != nil {
		r.tellPerson(d, o.plan.heldNow())
	}
	r.RecordEvent(Event{Kind: "work_goes_on", Actor: "runtime", Body: fmt.Sprintf("agent %q was told to go on with its work", info.Name), Meta: map[string]any{"name": info.Name}})
}

// speaksForLocked is in whose name the person reads the line: the lead of the team of d, else d.
func (r *Runtime) speaksForLocked(d *desired) *desired {
	me, _ := r.standingLocked(d.spec.Name)
	speaker := d
	for _, other := range r.desired {
		is, _ := r.standingLocked(other.spec.Name)
		if me.Team == "" || is.Team != me.Team || !is.Leads() || other.spec.Role == RoleShepherd || other.led != "" || other.took != nil && r.desired[other.took.From] != nil {
			continue
		}
		if theirs, _ := r.standingLocked(speaker.spec.Name); !theirs.Leads() || other.created.Before(speaker.created) {
			speaker = other
		}
	}
	return speaker
}

// newFoldersLocked are the agents for whom speaker speaks and whose folder is a new one, without
// those of whom the person has read it while this Agenity runs. whole says that there was none.
func (r *Runtime) newFoldersLocked(speaker *desired) (lost []*desired, whole bool) {
	whole = true
	for _, d := range r.desired {
		said := slices.Contains(r.saidFolder, d)
		if !said && d.folderIs() != folderNew || r.speaksForLocked(d) != speaker {
			continue
		}
		if whole = false; !said {
			lost = append(lost, d)
		}
	}
	return lost, whole
}

// haveNewFolders is the end of a sentence about them.
func haveNewFolders(names []string) string {
	if len(names) == 1 {
		return names[0] + " has a new folder, and nothing lies in it: what was in the old one is gone. The new one is kept at a restart."
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1] +
		" have new folders, and nothing lies in them: what was in the old ones is gone. The new ones are kept at a restart."
}

// line is what the person reads in the chat of the project, once after a restart. lost and whole
// are from newFoldersLocked.
func (o open) line(lost []string, whole bool) string {
	text := "Agenity was interrupted " + timeFor(o.cut.At) + " and came back " + timeFor(o.again) + ". "
	if o.cut.At.IsZero() {
		text = "Agenity was started again " + timeFor(o.again) + ". "
	}
	switch {
	case whole:
		return text + "The work goes on where it was."
	case len(lost) == 0: // they have read it
		return text + "The work goes on."
	}
	return text + "The work goes on, but " + haveNewFolders(lost)
}

// clock is a time for an agent, which has no other clock.
func clock(t time.Time) string { return t.UTC().Format("15:04 UTC on 2 January") }

// text is the message. The agent reads it with agenity.get_task, so it can have many lines.
func (o open) text() string {
	var b strings.Builder
	b.WriteString("This is Agenity, not the person. Nobody waits for an answer to this message. ")
	switch {
	case o.cut.Own && o.cut.Empty && o.cut.Moved:
		b.WriteString("The person reads that you have moved: tell them nothing about it.")
	case !o.cut.Own || o.cut.Why == "":
		b.WriteString("The person has read that Agenity was started again: tell them nothing about it.")
	}
	b.WriteString("\n\n")
	switch {
	case o.cut.Own && o.cut.Why != "":
		fmt.Fprintf(&b, "Your container ended at %s. ", clock(o.cut.At))
	case o.cut.Own && o.cut.Empty && o.cut.Moved:
		b.WriteString("You have moved to another place, as your briefing says. ")
	case o.cut.Own && o.cut.Empty:
		b.WriteString("You run in a new container, with your folder as it was. ")
	case o.cut.Own:
		fmt.Fprintf(&b, "Your program ended at %s and was started again. ", clock(o.cut.At))
	case o.cut.At.IsZero():
		fmt.Fprintf(&b, "Agenity was started again at %s. ", clock(o.again))
	default:
		fmt.Fprintf(&b, "Agenity was interrupted at %s and runs again since %s. ", clock(o.cut.At), clock(o.again))
	}
	if o.cut.Why != "" {
		if !o.cut.Own {
			b.WriteString("Your container ended meanwhile. ")
		}
		fmt.Fprintf(&b, "The reason: “%s” You run in a new one, and ", o.cut.Why)
		if o.whole {
			b.WriteString("your folder is there as it was. ")
		} else {
			b.WriteString("what you had not pushed is gone. ")
		}
	}
	switch {
	case o.idle:
		b.WriteString("You were in the middle of nothing, and nothing waits for you.")
	case o.cut.Mid:
		b.WriteString("That cut off what you were doing. Go on where you stopped.")
	case o.unanswered:
		b.WriteString("Your last order has no result yet. Go on where you stopped.")
	case len(o.unread) > 0:
		b.WriteString("There are messages that you have not read. Read them, and go on where you stopped.")
	case o.waits():
		b.WriteString("You were in the middle of nothing, and your plan waits for the answer of the person.")
	case o.leads:
		b.WriteString("You were in the middle of nothing, but the work of your project is not done. See to it that it goes on.")
	default:
		b.WriteString("Your ticket is open. Go on where you stopped.")
	}
	if o.cut.Stays {
		b.WriteString(" The change does not happen, and you stay.")
	}
	if o.cut.Memory {
		b.WriteString(" But do not run that step again as it was: it would end you once more. Do it in smaller parts, or with less at the same time, such as fewer tests beside each other. If it cannot be done with this much memory, say so.")
	}
	b.WriteString("\n\n")
	if o.cut.Holds && o.plan != nil {
		o.planText(&b)
	}
	if !o.knows {
		b.WriteString("Your program could not keep its conversation, so you know nothing of what you did before. Below stands what Agenity knows of it.\n\n")
	}
	if len(o.tickets) > 0 {
		fmt.Fprintf(&b, "## Your ticket\n\n%s. Read it with `agenity.ticket`: it says what is done and what comes next.\n\n", ticketsText(o.tickets))
	}
	switch {
	case o.newer:
		b.WriteString("## A newer order\n\nSomebody has written to you since you run again. You have that already, it counts more than all of this, and it is not repeated here: do it once.\n\n")
		if o.order != nil {
			fmt.Fprintf(&b, "## Your last order before that\n\n%s", o.order.quoted(mostOfOrder))
		}
	case o.order != nil:
		fmt.Fprintf(&b, "## Your last order\n\n%s", o.order.quoted(mostOfOrder))
	default:
		b.WriteString("## Your last order\n\nAgenity finds none that somebody has sent you. Your briefing says what you are here for.\n\n")
	}
	if !o.knows && len(o.earlier) > 0 {
		b.WriteString("## Your orders before that one\n\nThe oldest first. Some of it is done: your folder and your ticket say what.\n\n")
		for _, m := range o.earlier {
			b.WriteString(m.quoted(mostOfWords))
		}
	}
	if !o.knows && len(o.said) > 0 {
		b.WriteString("## What you said last\n\nThe oldest first.\n\n")
		for _, m := range o.said {
			b.WriteString(m.said(mostOfWords))
		}
	}
	if len(o.unread) > 0 {
		b.WriteString("## Messages that you have not read\n\n")
		for _, m := range newest(o.unread, mostNamed) {
			fmt.Fprintf(&b, "- from `%s`: `agenity.get_task` with the ID %s\n", m.From, m.ID)
		}
		b.WriteString("\n")
	}
	b.WriteString("## Your folder\n\n" + o.folderText() + "\n\n")
	if o.sees() {
		o.leadText(&b)
	}
	if o.folderIs == folderNew {
		b.WriteString("Do not do again what is done and still there. ")
	} else {
		b.WriteString("Do not do again what is done. ")
	}
	switch {
	case o.idle:
		b.WriteString("End your turn when you have read this.")
	case o.waits(), o.leads && o.asks:
		b.WriteString("When you wait for an answer of the person, go on waiting: end your turn.")
	case o.leads:
		b.WriteString("What needs an answer of the person waits on. Do all else, and end your turn when nothing else is open.")
	case o.order != nil && !IsPerson(o.order.From) && o.order.From != Itself:
		fmt.Fprintf(&b, "When nothing of it is open any more, say so to `%s` in one sentence and end your turn.", o.order.From)
	default:
		b.WriteString("When nothing of it is open any more, end your turn.")
	}
	return b.String()
}

// sees is whether it has to know how its project stands: a lead, but one that knows it still,
// because only its own program had ended.
func (o open) sees() bool { return o.leads && (!o.cut.Own || o.cut.Why != "" || o.cut.Empty) }

// waits says whether the whole plan of a lead waits for a yes.
func (o open) waits() bool { return o.plan != nil && o.plan.State == PlanWaits && !o.plan.partly() }

// planText is for a lead whose plan waited until now.
func (o open) planText(b *strings.Builder) {
	b.WriteString("## Your plan\n\nIt waited for the yes of the person. ")
	if o.plan.partly() {
		b.WriteString("So much of it holds now, without one: " + o.plan.Before.limits() + ". The rest is more than they have set and still waits. ")
	} else {
		b.WriteString("It needs none any more and holds now: " + o.plan.limits() + ". ")
	}
	b.WriteString("The person reads the same. Begin with it in this turn. What they have said to it counts more: a no or a smaller number you note first, with `agenity.plan_answered`.\n\n")
}

// quoted is a message that an agent got, word for word up to a length.
func (m SentMessage) quoted(most int) string {
	from := "`" + m.From + "`"
	if IsPerson(m.From) {
		from = "the person"
	}
	return fmt.Sprintf("From %s, at %s:\n\n%s", from, clock(m.At), inQuotes(m.upTo(most)))
}

// said is one that it wrote itself.
func (m SentMessage) said(most int) string {
	to := "`" + m.To + "`"
	if IsPerson(m.To) {
		to = "the person"
	}
	return fmt.Sprintf("To %s, at %s:\n\n%s", to, clock(m.At), inQuotes(m.upTo(most)))
}

func (m SentMessage) upTo(most int) string {
	text := []rune(m.Text)
	if len(text) <= most {
		return m.Text
	}
	rest := "The rest is left out here."
	if m.ID != "" {
		rest = "The rest: `agenity.get_task` with the ID " + m.ID + "."
	}
	return string(text[:most]) + " …\n(" + rest + ")"
}

// folderText says how the folder of the agent stands.
func (o open) folderText() string {
	c := o.changes
	switch o.folderIs {
	case folderNew:
		return "It is a new one, `" + o.cwd + "`, and nothing lies in it: what was in the old one is gone. Make again what your order still needs of it. The new one is kept at a restart."
	case folderMoved:
		o.folderIs = ""
		return "It is `" + o.cwd + "` now, and all that you had made came along. Paths into the old one do not count any more. " + o.folderText()
	}
	switch {
	case o.noChanges != nil:
		return fmt.Sprintf("Agenity could not look into it (%s). Begin with `git status` and `git log`.", strings.TrimSuffix(o.noChanges.Error(), "."))
	case c == nil || !c.Repository:
		return c.withoutVersions()
	}
	text := ""
	if c.Branch != "" {
		text = "You are on the branch `" + c.Branch + "`. "
	}
	if n := len(c.Files) + c.MoreFiles; n == 0 {
		text += "Every change is in a commit."
	} else {
		var files []string
		for _, f := range c.Files[:min(len(c.Files), mostNamed)] {
			files = append(files, fmt.Sprintf("`%s` (%s)", f.Path, f.Is))
		}
		if more := n - len(files); more > 0 {
			files = append(files, fmt.Sprintf("%d more", more))
		}
		text += manyOf(n, "file is", "files are") + " not committed: " + strings.Join(files, ", ") + "."
		if o.knows {
			text += " Look at `git status` and `git diff` first."
		} else {
			text += " It may be your own work that is not finished, also where a file is gone. Look at `git status` and `git diff` before you change anything, and take nothing back that you do not understand."
		}
	}
	if c.Remote && !c.NotNoted && !c.NotCounted && c.Unsent > 0 {
		text += " " + manyOf(c.Unsent, "commit is", "commits are") + " not sent."
	}
	if len(c.Agents) > 1 {
		text += " " + strings.Join(c.Agents, ", ") + " work in this repository, so not all of that is yours."
	}
	return text
}

// leadText says to a lead how its agents came back and what became of the project.
func (o open) leadText(b *strings.Builder) {
	if len(o.agents) > 0 {
		b.WriteString("## Your agents\n\n")
		for _, a := range o.agents[:min(len(o.agents), mostNamed)] {
			fmt.Fprintf(b, "- `%s`", a.name)
			if len(a.tickets) > 0 {
				fmt.Fprintf(b, " (%s)", ticketsText(a.tickets))
			}
			b.WriteString(" " + a.is + ".")
			if a.alone {
				fmt.Fprintf(b, " Its last order, from the person at %s, is between the two of them, so it does not stand here.", clock(a.order.At))
			} else if a.order != nil {
				words := strings.Join(strings.Fields(a.order.Text), " ")
				if long := []rune(words); len(long) > excerptIsAtMost {
					words = string(long[:excerptIsAtMost]) + " …"
				}
				fmt.Fprintf(b, " Its last order, from %s at %s: “%s”", a.order.From, clock(a.order.At), words)
			}
			b.WriteString("\n")
		}
		if more := len(o.agents) - mostNamed; more > 0 {
			fmt.Fprintf(b, "- and %d more: `agenity.list`\n", more)
		}
		b.WriteString("\nWhoever Agenity has told to go on has its order: do not give it the same one again. See to the others, and give out what comes next.\n\n")
	}
	var still, changed []string
	for _, t := range o.board {
		one := fmt.Sprintf("#%d %s", t.Number, t.Title)
		if t.Open {
			still = append(still, one)
		}
		if !o.cut.At.IsZero() && t.Updated.After(o.cut.At) {
			if !t.Open {
				one += " (closed or set aside)"
			}
			changed = append(changed, one)
		}
	}
	list := func(title string, all []string) {
		if len(all) == 0 {
			return
		}
		b.WriteString("## " + title + "\n\n")
		for _, one := range all[:min(len(all), mostNamed)] {
			b.WriteString("- " + one + "\n")
		}
		if more := len(all) - mostNamed; more > 0 {
			fmt.Fprintf(b, "- and %d more: `agenity.tickets`\n", more)
		}
		b.WriteString("\n")
	}
	list("Open tickets", still)
	list("Tickets that somebody changed meanwhile", changed)
}
