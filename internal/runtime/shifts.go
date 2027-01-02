package runtime

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/agenity-org/agenity/internal/a2a"
	agententity "github.com/agenity-org/agenity/internal/agent"
	guard "github.com/agenity-org/agenity/internal/credential"
	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/limits"
	"github.com/agenity-org/agenity/internal/register"
)

// Shifts: the agents of one subscription hand the work over to those of the next.
//
// A person can have several subscriptions. Each agent stays on its own, and no sign-in and no
// conversation ever moves. When a subscription is nearly used up (shift_when.go), another
// agent on another one goes on, and what it needs lies outside the heads: the commits, the
// tickets, the plan, and a note of at most one page.
//
//	a helper   is told to finish, or to commit, to write its ticket and to leave a note. Then
//	           another one is in its place: the same name, folder, branch and tickets.
//	the lead   comes last. The next one starts beside it, reads, asks it what is open, and says
//	           that it is ready. Then it is the lead, in one step.
//
// A lead has a number that only grows (Plan.Term). The step is one change of the table
// (changeLocked): before it the old one leads, after it the new one, and there is no moment
// with two or with none, whatever ends the daemon. What the old one still sends as the lead is
// refused, because the right belongs to the agent and not to its name (Standing.Led).
//
// Where a hand-over stands is saved with its agent. FollowShifts looks at it again and again,
// and does what is missing. So after a restart it goes on where it was, and each step can be
// done twice.

// shifts is what the daemon knows about them. mu guards it.
type shifts struct {
	shiftBook
	rules   ShiftRules
	every   time.Duration // how often it looks
	quiet   time.Duration // an agent that printed nothing for this long has ended its turn
	wake    chan struct{}
	closing map[string]bool      // the subscriptions that get no new agent
	later   map[string]time.Time // the agents that could not hand over, the same
	plans   planBook             // what the makers of other plans said, see plans.go
	saved   time.Time            // when the meters were written
	sent    func(name string, since time.Time) []SentMessage
}

// SentMessage is one that an agent got or sent.
type SentMessage struct {
	ID, From, To, Text string
	At                 time.Time
	Failed             bool   // it did not get there
	Talk               string // the message in a Talk that it brings, "" when it is one itself
	Person, Private    string // of one that a person wrote, as in a2a.Message; who that is now
}

// alone is whether what somebody wrote can be between a person and the agent that got it. It counts once there are several people.
func (m SentMessage) alone() bool {
	_, only := a2a.WhoReads(m.Private)
	return only || IsPerson(m.From) && m.Private != a2a.ForEverybody
}

func (s *shifts) meterOf(account string) *meter {
	if s.Meters == nil {
		s.Meters = map[string]*meter{}
	}
	if s.Meters[account] == nil {
		s.Meters[account] = &meter{}
	}
	return s.Meters[account]
}

// shift stands with an agent that is to hand over.
type shift struct {
	Asked time.Time `json:"asked,omitzero"`  // when it was told
	Note  string    `json:"note,omitempty"`  // what it wrote, or what Agenity says in its place
	Made  bool      `json:"made,omitempty"`  // it wrote none
	Begin bool      `json:"begin,omitempty"` // something is open, so the next one begins at once
	Next  string    `json:"next,omitempty"`  // the ID of the one that will be the lead
	Tries int       `json:"tries,omitempty"`
	To    *wanted   `json:"to,omitempty"`  // a person chose this one, else it is the next with room; see continue_with.go
	Run   *farRun   `json:"run,omitempty"` // the computer that was ordered for the next one, see moves.go

	in    string    // the session in which it was told
	again time.Time // before that nobody tries again to save the work in its container, see savesFar
}

// took stands with an agent that goes on with the work of another one.
type took struct {
	Name   string    `json:"name"` // of that one
	On     string    `json:"on"`   // the subscription that it worked on
	Text   string    `json:"text"` // what the briefing says about it, with the note
	Note   string    `json:"note"`
	At     time.Time `json:"at"`
	Since  time.Time `json:"since,omitzero"` // what came since then, that one may not have answered
	Begin  bool      `json:"begin,omitempty"`
	From   string    `json:"from,omitempty"`   // the ID of the lead, as long as that one leads
	Worked bool      `json:"worked,omitempty"` // it runs; until then it can go elsewhere
	// Back is on what the one before it ran, until this one has worked: a person chose it, and when it
	// does not start, that one goes on. Told: the person has read that this one begins. Wrote: there was
	// a note. Again: it is that one itself, see goesBack.
	Back  *ranOn `json:"back,omitempty"`
	Told  bool   `json:"told,omitempty"`
	Wrote bool   `json:"wrote,omitempty"`
	Again bool   `json:"again,omitempty"`
	Says  string `json:"says,omitempty"` // why it went back, until the person has it
	// Had is with what those before it worked at each maker, "" for Claude. Whoever comes back
	// to one goes on with that: somebody may have chosen it.
	Had map[string]worker `json:"had,omitempty"`
	// Stays is the account of each maker with register.Plan.Alone that this work was on. It comes
	// back to that one and gets to no other one of the same maker, also not over a third maker.
	Stays map[string]string `json:"stays,omitempty"`
	Moved *moved            `json:"moved,omitempty"` // it is the same agent in another place, see moves.go
	Anew  *anew             `json:"anew,omitempty"`  // it is the same agent in a new conversation, see anew.go
}

// mayGoOn says whether the work of an agent with this past may go on at to by itself.
func (t *took) mayGoOn(to room) bool {
	if !to.alone {
		return true
	}
	if t != nil && t.Stays[to.maker] != "" {
		return t.Stays[to.maker] == to.id
	}
	return to.first
}

// earlier is where the conversation of an agent lies whose work another one goes on with.
type earlier struct {
	Home       string `json:"home"`
	ClaudeHome string `json:"claude_home,omitempty"`
	Talk       string `json:"talk,omitempty"`
	Cwd        string `json:"cwd,omitempty"`
	At         string `json:"at,omitempty"`
	Real       string `json:"real,omitempty"`
}

const (
	mostBefore = 8                // conversations that can be looked up
	answersFor = 10 * time.Minute // so long the earlier lead answers the next one
	triedAgain = 30 * time.Minute // after a hand-over that did not work
)

// The three kinds of agents in a shift, as the page gets them (SessionInfo.Shift).
const (
	shiftHandsOver = "hands_over"
	shiftNext      = "next"
	shiftBefore    = "before"
)

func (d *desired) inShift() string {
	switch {
	case d.led != "":
		return shiftBefore
	case d.took != nil && d.took.From != "":
		return shiftNext
	case d.shift != nil:
		return shiftHandsOver
	}
	return ""
}

// leadsNowLocked says whether an agent hands over as a lead does: beside the next one.
func (r *Runtime) leadsNowLocked(d *desired) bool {
	is, _ := r.standingLocked(d.spec.Name)
	return d.plan != nil || is.Is(RoleMemberOrchestrator)
}

// FollowShifts looks after the subscriptions until ctx ends.
func (r *Runtime) FollowShifts(ctx context.Context) {
	for {
		r.lookAtShifts(time.Now())
		select {
		case <-ctx.Done():
			return
		case <-time.After(r.shifts.every):
		case <-r.shifts.wake:
		}
	}
}

func (r *Runtime) wakeShifts() {
	select {
	case r.shifts.wake <- struct{}{}:
	default:
	}
}

func (r *Runtime) lookAtShifts(now time.Time) {
	halts := r.halted()
	halted := map[string]*Halt{} // by the ID of the agent
	for info, h := range halts {
		if r.stillHalted(info, h) != nil {
			halted[info.AgentID] = h
		}
	}
	r.leavesNotTheirs()
	on := r.readMeters(now, halts)
	r.askPlans(now, on)
	room := r.rooms(now)
	r.beginShifts(now, on, room, halted)
	r.goOnAfterReset(now, halted)
	for id, h := range r.rests() { // it can write no note either
		halted[id] = h
	}
	r.goOnWithMoney(halted)
	r.sayWhoHasNoModel(halted)
	r.movesByItself(now)
	r.beginsAll(now)

	r.mu.Lock()
	if r.stopping {
		r.mu.Unlock()
		return
	}
	var all []*desired
	for _, d := range r.desired {
		if d.shift != nil || d.took != nil && (!d.took.Worked || d.took.Says != "") || d.led != "" {
			all = append(all, d)
		}
	}
	r.mu.Unlock()
	var under sync.WaitGroup // to end an agent takes some seconds
	for _, d := range all {
		under.Go(func() { r.goOnWithShift(d, now, room, halted[d.id]) })
	}
	under.Wait()
	r.tidiesReady()
	r.keepsOnly(now)

	r.mu.Lock()
	defer r.mu.Unlock()
	if now.Sub(r.shifts.saved) > time.Minute && len(r.shifts.Meters) > 0 {
		r.shifts.saved = now
		if err := r.shifts.write(r.stateDir); err != nil {
			fmt.Fprintf(os.Stderr, "[agenity-shifts] how full the subscriptions are is not kept: %v\n", err)
		}
	}
}

// ─── which subscription is next ──────────────────────────────────

// What a person lets a subscription be used for.
const (
	ForAll     = ""
	ForLeads   = "lead"
	ForHelpers = "helpers"

	// ForItself is one that is by itself: only what a person starts on it runs there, and
	// whoever that one starts. It takes part in no shift, on neither side.
	ForItself = "itself"
)

// room is a subscription, and what is left of it.
type room struct {
	id, name string
	maker    string // "" for Claude, else the source of a plan (plans.go)
	alone    bool   // no work goes by itself from one of its maker to another one, see register.Plan
	first    bool   // the one of its maker that work comes to which was on none of them yet, see forOrder
	nth      int    // which one of its maker it is, from 1, 0 for Claude
	owner    string // whose it is, "" for the first person
	here     bool   // its owner is one of the people here
	able     able   // with what an agent of another maker goes on here
	use      string
	used     float64   // per cent
	reset    time.Time // when it is fresh again, zero when that is not known
	week     time.Time // when its week begins anew, zero when that is not known
	works    bool      // somebody is signed in
	closed   bool      // it gets no new agent now
	barred   bool      // Claude does not let Agenity use it, see shiftBook
}

func (s room) allows(lead bool) bool {
	return s.use == ForAll || lead && s.use == ForLeads || !lead && s.use == ForHelpers
}

// roomy is up to how many per cent a subscription counts as one with much room.
func (r *Runtime) roomy() float64 { return float64(r.Limit("", limits.RoomLeft)) }

// rooms are the subscriptions in the order in which agents get them. What is left of a week
// when the next one begins is lost. So of those with much room that one comes first whose week
// ends first, and after them the others, the one with the most room first. Of one that nobody
// works on nobody says how full it is, and that is the best sign that it is empty; its week
// begins with its first agent. Of those that are alike the newest one comes first, and that of
// this computer last.
//
// Those of all makers and of all people stand in one list. next goes to the same maker first, and
// whose work may run on which one says forOrder: nobody chooses out of the whole list.
func (r *Runtime) rooms(now time.Time) (all []room) {
	plans, accounts := r.planAccounts(), r.ClaudeAccounts()
	able := r.whoIsAble(plans)
	makers, alone, nth, full, roomy := map[string]string{}, map[string]bool{}, map[string]int{}, r.shiftRules().Full, r.roomy()
	for i, a := range plans { // the newest one is last in this list
		accounts = slices.Insert(accounts, 0, a.ClaudeAccount)
		makers[a.ID], alone[a.ID], nth[a.ID] = a.of.ID, a.of.Plan.Alone, i+1
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, a := range accounts {
		used, reset, _ := r.shifts.meterOf(a.ID).used(now)
		if !reset.After(now) {
			reset = time.Time{}
		}
		week := r.shifts.meterOf(a.ID).Week.Reset
		if !week.After(now) {
			week = time.Time{}
		}
		owner, here := r.ownerOf(a.ID)
		all = append(all, room{owner: owner, here: here, nth: nth[a.ID], week: week, id: a.ID, name: a.Label, use: r.shifts.Use[a.ID], used: used, reset: reset, works: !a.Ended,
			maker: makers[a.ID], alone: alone[a.ID], able: able(makers[a.ID], r.shifts.Use[a.ID] == ForLeads),
			closed: r.shifts.closing[a.ID] || used >= full || r.shifts.Bad[a.ID].After(now), barred: a.Barred})
	}
	slices.SortStableFunc(all, func(a, b room) int {
		ends := func(s room) int64 { // 0 comes first
			switch {
			case s.used >= roomy:
				return math.MaxInt64
			case s.week.IsZero():
				return math.MaxInt64 - 1
			}
			return s.week.Unix() / 3600 // an hour more or less is no reason
		}
		if by := cmp.Or(cmp.Compare(ends(a), ends(b)), cmp.Compare(a.used, b.used)); by != 0 {
			return by
		}
		last := func(s room) int {
			if s.id == hostAccount {
				return 1
			}
			return 0
		}
		return cmp.Or(cmp.Compare(last(a), last(b)), slices.IndexFunc(accounts, func(x ClaudeAccount) bool { return x.ID == b.id })-
			slices.IndexFunc(accounts, func(x ClaudeAccount) bool { return x.ID == a.id }))
	})
	return all
}

// next is the subscription that an agent of from hands over to, "" when none has room. One
// that is about as full itself is none. One of the same maker comes first: the same model goes
// on there, but for a maker that does not want it (register.Plan.Alone). At another one there has
// to be a model for this work. past is what the agent has of those before it. by is who ordered the
// work: it goes only to theirs.
func (r *Runtime) next(all []room, by Order, from string, lead bool, past *took) string {
	is := roomOf(all, from)
	maker := is.maker
	all = r.forOrder(all, by)
	if byItself(all, from) {
		return ""
	}
	for _, same := range []bool{true, false} {
		if same && is.alone {
			continue
		}
		for _, s := range all {
			if s.id != from && s.works && past.mayGoOn(s) && !s.closed && s.used < r.shiftRules().From && s.allows(lead) &&
				(s.maker == maker) == same && (same || s.able.runs(lead).Program != "") {
				return s.id
			}
		}
	}
	return ""
}

func roomOf(all []room, id string) room {
	if i := slices.IndexFunc(all, func(s room) bool { return s.id == id }); i >= 0 {
		return all[i]
	}
	return room{id: id}
}

// byItself says whether a subscription takes part in no shift, see ForItself.
func byItself(all []room, id string) bool {
	return slices.ContainsFunc(all, func(s room) bool { return s.id == id && s.use == ForItself })
}

// nameIn is a subscription in a sentence for a person.
func nameIn(all []room, id string) string {
	for _, s := range all {
		if s.id == id {
			return fmt.Sprintf("%q", s.name)
		}
	}
	return "another subscription"
}

// otherMaker is a helper on the subscription of another maker. It has to be one of the kinds
// that a person approved, of a program that signs in to its maker itself.
func (r *Runtime) otherMaker(d *desired) (PlannedAgent, bool) {
	var planned []PlannedAgent
	r.mu.Lock()
	by := d.spec.order()
	if r.shifts.Use[d.spec.ClaudeAccount] == ForItself {
		r.mu.Unlock()
		return PlannedAgent{}, false
	}
	for _, id := range d.above() {
		if lead := r.desired[id]; lead != nil && lead.plan.holds() != nil {
			planned = lead.plan.holds().Agents
			break
		}
	}
	r.mu.Unlock()
	if len(planned) == 0 {
		return PlannedAgent{}, false
	}
	c := r.Choices(by).ForAgents()
	for _, a := range planned {
		i := slices.IndexFunc(c.Programs, func(p ProgramChoice) bool { return p.ID == a.Program })
		if i < 0 || register.IsClaude(a.Program) {
			continue
		}
		for _, s := range c.Providers {
			p, _ := register.Current().Provider(s.ID)
			if c.Programs[i].Providers[s.ID] == register.Own && p.Env == "" && p.Plan == nil && c.Programs[i].takes([]ProviderChoice{s}, a.Model) == nil {
				return a, true
			}
		}
	}
	return PlannedAgent{}, false
}

// ─── the beginning, and the pause ────────────────────────────────

// beginShifts marks the agents that hand over now. Where nothing is free, or a person does not
// want it, they pause until their subscription is fresh again.
func (r *Runtime) beginShifts(now time.Time, on map[string][]string, all []room, halted map[string]*Halt) {
	r.mu.Lock()
	for account := range r.shifts.closing {
		if len(on[account]) == 0 {
			delete(r.shifts.closing, account)
		}
	}
	r.mu.Unlock()
	for account, ids := range on {
		var pause []*desired
		elsewhere := map[string]bool{} // who can go on with another maker
		for _, id := range ids {
			r.mu.Lock()
			d := r.desired[id]
			none := d != nil && r.next(all, d.spec.order(), account, false, d.took) == ""
			r.mu.Unlock()
			if none {
				_, elsewhere[id] = r.otherMaker(d)
			}
		}
		r.mu.Lock()
		var leads, helpers []*desired
		for _, id := range ids {
			if d := r.desired[id]; d == nil || d.spec.itself { // it begins anew on another one, see itself.go
			} else if r.leadsNowLocked(d) {
				leads = append(leads, d)
			} else {
				helpers = append(helpers, d)
			}
		}
		takes := r.shifts.rules.planned(r.shifts.Took)
		if len(leads) > 0 && len(helpers) > 0 { // one after the other
			takes *= 2
		}
		m := r.shifts.meterOf(account)
		due := r.shiftRules().HandOver(now, m.quotas(), len(ids), takes)
		if r.shifts.closing == nil {
			r.shifts.closing = map[string]bool{}
		}
		r.shifts.closing[account] = due
		if !due {
			r.mu.Unlock()
			continue
		}
		_, reset, _ := m.used(now)
		var begin []*desired
		for _, d := range append(helpers, leads...) {
			if !d.shift.givesWay() && d.inShift() != "" || d.stopped || r.itsPauseLocked(d) != nil || r.shifts.later[d.id].After(now) || d.took != nil && d.took.Back != nil {
				continue
			}
			lead := r.leadsNowLocked(d)
			var goes *shift
			if !r.shifts.Off && (r.next(all, d.spec.order(), account, lead, d.took) != "" || !lead && elsewhere[d.id]) {
				goes = r.handsOverLocked(d, all, lead)
			}
			if goes != nil {
				d.shift, d.rests = goes, nil
				begin = append(begin, d)
			} else if d.rests == nil {
				d.rests = &reset
				pause = append(pause, d)
			}
		}
		_ = r.changeLocked(changed{agents: append(begin, pause...)}) // what is not saved is saved with the next change
		off := r.shifts.Off
		r.mu.Unlock()
		r.limit(ledger.LimitReached, pause)
		if len(begin) > 0 {
			r.RecordEvent(Event{Kind: "shift", Actor: "runtime", Body: fmt.Sprintf("%s is nearly used up: %s hand over", nameIn(all, account), namesOf(begin)), Meta: map[string]any{"names": strings.Split(namesOf(begin), ", ")}})
		}
		r.pause(pause, account, reset, all, off, halted)
	}
}

func namesOf(agents []*desired) string {
	var names []string
	for _, d := range agents {
		names = append(names, d.spec.Name)
	}
	return strings.Join(names, ", ")
}

// pause tells agents that they wait until then, and the person, once.
func (r *Runtime) pause(agents []*desired, account string, until time.Time, all []room, off bool, halted map[string]*Halt) {
	if len(agents) == 0 {
		return
	}
	for _, d := range agents {
		if halted[d.id] == nil { // else it cannot do anything
			r.sayTo(d, pauseText)
		}
	}
	r.mu.Lock()
	known := !r.shifts.Told[account].Before(until.Add(-5 * time.Minute))
	r.mu.Unlock()
	if known {
		return
	}
	why, whose := "No other subscription has room for them. ", "Your agents"
	r.mu.Lock()
	by := agents[len(agents)-1].spec.order()
	stays := r.couldReadLocked(SpawnSpec{})
	if stays != nil && r.next(all, by, account, false, nil) == "" {
		stays = nil // it is for want of room all the same
	}
	r.mu.Unlock()
	if who := r.NameOfPerson(by.Person); who != "" { // the project is read by all, so it says whose is needed
		why = fmt.Sprintf("%s ordered this work and has no other one with room for it. %s can connect one more under their picture, My subscriptions, or somebody else who orders work here takes it over. ", who, who)
		whose = "The agents"
	}
	if stays != nil {
		why = stays.Error() + ", so nobody goes on there on another subscription. "
	}
	if off || byItself(all, account) {
		why = ""
	}
	r.tellPerson(agents[len(agents)-1], fmt.Sprintf("%s is nearly used up. %s%s on it pause, and go on by themselves %s.", nameIn(all, account), why, whose, timeFor(until)))
	_ = r.changeShiftBook(func(b *shiftBook) {
		if b.Told == nil {
			b.Told = map[string]time.Time{}
		}
		b.Told[account] = until
	})
}

// timeFor is a time in a line for the person. Only the page knows what the clock says where
// the person is, and it writes that in its place.
func timeFor(t time.Time) string { return "at " + t.UTC().Truncate(time.Minute).Format(time.RFC3339) }

// tellPerson puts a quiet line into the Talk of the team of d.
func (r *Runtime) tellPerson(d *desired, body string) {
	r.mu.Lock()
	name := d.spec.Name
	r.mu.Unlock()
	r.inbox(told{id: newMessage(time.Now()), from: name, body: "[shift] " + body, heard: "[shift] " + body, daemon: true})
	r.RecordEvent(Event{Kind: "shift", Actor: "runtime", Body: body, Meta: map[string]any{"name": name}})
}

// sayTo types text into the terminal of d, when it runs.
func (r *Runtime) sayTo(d *desired, text string) {
	r.mu.Lock()
	id := r.byName[d.spec.Name]
	r.mu.Unlock()
	r.typeTo(id, text)
}

// goOnAfterReset lets the agents go on whose subscription is fresh again. claude-code does not
// do that by itself: at the limit it ends its turn.
func (r *Runtime) goOnAfterReset(now time.Time, halted map[string]*Halt) {
	r.mu.Lock()
	var c changed
	var goOn, wait []*desired
	for _, d := range r.desired {
		h := halted[d.id]
		switch {
		case d.led != "":
		case d.rests == nil && h != nil && h.Kind == HaltLimit && d.shift == nil:
			d.rests = h.Until
			c.agents, wait = append(c.agents, d), append(wait, d)
		case d.rests != nil && !d.rests.After(now) && h == nil && d.state == stateRuns && r.itsPauseLocked(d) == nil && r.sessions[r.byName[d.spec.Name]] != nil:
			d.rests = nil
			if d.shift != nil && d.shift.Next == "" { // nothing had room for the next one
				d.shift = nil
			}
			c.agents = append(c.agents, d)
			goOn = append(goOn, d)
		}
	}
	if len(c.agents) > 0 {
		_ = r.changeLocked(c)
	}
	r.mu.Unlock()
	r.limit(ledger.LimitReached, wait)
	r.limit(ledger.LimitReset, goOn)
	for _, d := range goOn {
		if !r.isToldToGoOn(d) {
			r.sayTo(d, goOnText+unreadText(r.Unread(d.spec.Name)))
		}
	}
}

// ─── one agent ───────────────────────────────────────────────────

// goOnWithShift does the next step for one agent that is in a shift.
func (r *Runtime) goOnWithShift(d *desired, now time.Time, all []room, h *Halt) {
	r.saysWhy(d)
	several := r.several()
	r.mu.Lock()
	info := r.info[r.byName[d.spec.Name]]
	runs := d.state == stateRuns && info != nil && !info.Exited
	switch {
	case r.desired[d.id] != d:
		r.mu.Unlock()
		return
	case d.led != "":
		over := !runs || h != nil || now.After(d.ends) || r.desired[d.led] == nil
		r.mu.Unlock()
		if over {
			r.remove(d)
		}
		return
	case d.took != nil && d.took.From != "":
		from := r.desired[d.took.From]
		lost := from == nil || from.shift == nil || from.shift.Next != d.id
		r.mu.Unlock()
		if lost { // somebody stopped or removed that lead: there is nothing to take over
			r.remove(d)
		}
		return
	case d.took != nil && d.took.Anew != nil && !d.took.Worked && d.shift == nil:
		r.mu.Unlock()
		r.worksAnew(d, now)
		return
	case d.took != nil && d.took.Back != nil && d.shift == nil:
		r.mu.Unlock()
		r.worksOrGoesBack(d, now, h)
		return
	case d.took != nil && !d.took.Worked && d.shift == nil:
		r.settledLocked(d, info, runs, now, all, h)
		r.mu.Unlock()
		return
	case d.shift == nil:
		r.mu.Unlock()
		return
	case (d.stopped || d.state == stateOff) && !d.stands():
		d.shift = nil
		_ = r.saveLocked(d)
		r.mu.Unlock()
		return
	}
	if d.shift.To.moves() {
		r.mu.Unlock()
		if !r.readyToMove(d, now) {
			return
		}
		if r.mu.Lock(); d.shift == nil {
			r.mu.Unlock()
			return
		}
	}
	lead := r.leadsNowLocked(d)
	if lead && d.shift.Asked.IsZero() && d.shift.Note == "" && r.helpersHandOverLocked(d) {
		r.mu.Unlock()
		return // the lead comes last
	}
	from := d.spec.ClaudeAccount
	if d.shift.Note == "" && !r.noteLocked(d, info, runs, lead, now, h) {
		text := ""
		if runs && d.shift.in != info.ID { // also when it came back meanwhile
			d.shift.in, d.shift.Asked = info.ID, now
			_ = r.saveLocked(d)
			with := ""
			if d.shift.To != nil {
				with = d.shift.To.shown()
			}
			text = askText(lead && d.spec.Where == "", d.spec.Where != "", r.shifts.rules.planned(r.shifts.Took), with, several)
			if d.shift.To.moves() {
				if text = fmt.Sprintf(moveAsks, toWhere(d.shift.To.Where)); several {
					text += " " + strings.TrimSpace(toldAlone)
				}
			}
		}
		r.mu.Unlock()
		if text != "" {
			r.sayTo(d, text)
		}
		return
	}
	// Beside one that runs no other one is needed: a person can choose for a lead that is stopped.
	// One that has a container of its own ends first: only one of the two could go on with its branch.
	beside := lead && d.spec.Where == "" && !d.shift.To.moves() && (d.shift.To == nil || runs || d.shift.Next != "")
	r.mu.Unlock()
	if beside {
		r.nextLead(d, now, all)
	} else {
		r.nextHelper(d, from, now, all)
	}
}

// remove ends an agent that has nothing to do any more.
func (r *Runtime) remove(d *desired) {
	r.mu.Lock()
	name := d.spec.Name
	r.mu.Unlock()
	if err := r.Stop(name); err != nil && !errors.Is(err, ErrBusy) {
		fmt.Fprintf(os.Stderr, "[agenity-shifts] %s: %v\n", name, err)
	}
}

// settledLocked notes that a new agent works, or sends it elsewhere when it cannot start on its
// subscription. It has done nothing yet, so nothing is lost.
func (r *Runtime) settledLocked(d *desired, info *SessionInfo, runs bool, now time.Time, all []room, h *Halt) {
	signIn := h != nil && h.Kind == HaltSignIn || d.halt != nil && d.halt.Kind == HaltSignIn
	switch from := d.spec.ClaudeAccount; {
	case (d.state == stateFailed || signIn) && r.shifts.Use[from] != ForItself && r.next(all, d.spec.order(), from, false, d.took) != "":
		r.isBadLocked(from, now)
		d.shift = &shift{Asked: d.took.Since, Note: d.took.Note, Made: true}
	case runs && h == nil && now.Sub(info.CreatedAt) > time.Minute:
		d.took.Worked = true
	default:
		return
	}
	_ = r.saveLocked(d)
}

// isBadLocked closes a subscription for a while. It is written down: after an update nobody shall
// pay for the same try once more.
func (r *Runtime) isBadLocked(account string, now time.Time) {
	maps.DeleteFunc(r.shifts.Bad, func(_ string, until time.Time) bool { return !until.After(now) })
	r.marksLocked(&r.shifts.Bad, account, now.Add(triedAgain))
}

// barLocked notes that Claude does not let Agenity use a subscription, see shiftBook.
func (r *Runtime) barLocked(account string, now time.Time) {
	r.marksLocked(&r.shifts.Barred, account, now)
}

func (r *Runtime) marksLocked(all *map[string]time.Time, account string, at time.Time) {
	if *all == nil {
		*all = map[string]time.Time{}
	}
	(*all)[account] = at
	if err := r.shifts.write(r.stateDir); err != nil {
		fmt.Fprintf(os.Stderr, "[agenity-shifts] that a subscription was refused is not kept: %v\n", err)
	}
}

// isGoodAgain takes both marks away.
func (r *Runtime) isGoodAgain(account string) {
	r.mu.Lock()
	_, bad := r.shifts.Bad[account]
	_, barred := r.shifts.Barred[account]
	r.mu.Unlock()
	if !bad && !barred {
		return
	}
	if err := r.changeShiftBook(func(b *shiftBook) { delete(b.Bad, account); delete(b.Barred, account) }); err != nil {
		fmt.Fprintf(os.Stderr, "[agenity-shifts] that a subscription can be used again is not kept: %v\n", err)
	}
}

func (r *Runtime) helpersHandOverLocked(lead *desired) bool {
	for _, d := range r.desired {
		if d.shift != nil && d.spec.ClaudeAccount == lead.spec.ClaudeAccount && slices.Contains(d.above(), lead.id) {
			return true
		}
	}
	return false
}

// noteLocked says whether nobody waits for the note of d any more, and then writes one in its
// place: it cannot write one, it took too long, or it ended its turn without one, which a
// helper does whose piece is done.
func (r *Runtime) noteLocked(d *desired, info *SessionInfo, runs, lead bool, now time.Time, h *Halt) bool {
	sh := d.shift
	told := runs && sh.in == info.ID
	switch {
	case h != nil, d.state == stateFailed, sh.To != nil && d.state == stateWaiting,
		told && now.Sub(sh.Asked) > r.shifts.rules.planned(r.shifts.Took):
		sh.Note, sh.Begin = noNote, true
	case told && now.Sub(sh.Asked) > r.shifts.quiet && r.quietLocked(d, now) > r.shifts.quiet:
		sh.Note, sh.Begin = quietNote, lead || sh.To != nil
	default:
		return false
	}
	sh.Made = true
	if sh.Asked.IsZero() {
		sh.Asked = now
	}
	if h != nil && h.Answered != nil && h.Answered.Before(sh.Asked) {
		sh.Asked = *h.Answered // what came since then has no answer
	} else if h != nil && h.Answered == nil { // nor has anything that came to it at all
		sh.Asked = d.created
		if d.took != nil {
			sh.Asked = d.took.At
		}
	}
	_ = r.saveLocked(d)
	return true
}

// HandOver takes the note of an agent that Agenity told to hand over.
func (r *Runtime) HandOver(by Caller, note string) error {
	note = strings.TrimSpace(note)
	defer r.wakeShifts()
	r.mu.Lock()
	defer r.mu.Unlock()
	d := r.desired[by.ID]
	switch {
	case by.ID == "" || d == nil || d.shift == nil:
		return errors.New("nobody asked you to hand over. Go on with your work")
	case d.shift.Note != "":
		return errors.New("your note is there already. End your turn")
	case note == "":
		return errors.New("note: write what somebody has to know who knows nothing of this work")
	case guard.Written(note):
		return errors.New("note: it holds something that looks like a password or a key, and nobody hands one on. Take it out and say only what it is for. " + whereSecretsBelong)
	case len([]rune(note)) > mostNote:
		return fmt.Errorf("note: it has %d characters, and at most %d fit on its page. What is in the tickets or in a commit does not belong into it", len([]rune(note)), mostNote)
	}
	was := *d.shift
	if d.shift.Asked.IsZero() {
		d.shift.Asked = time.Now()
	}
	d.shift.Note, d.shift.Begin = note, true
	if err := r.saveLocked(d); err != nil {
		*d.shift = was
		return err
	}
	return nil
}

// HandOverNow is a person's word that the agents of a subscription hand over, whatever is left
// of it. It returns how many begin.
func (r *Runtime) HandOverNow(account string) (int, error) {
	if !r.hasSubscription(account) {
		return 0, ErrNoSuchAccount
	}
	all := r.rooms(time.Now())
	defer r.wakeShifts()
	r.mu.Lock()
	defer r.mu.Unlock()
	var begin []*desired
	var stays error
	there, under, itself := 0, 0, 0
	for _, d := range r.desired {
		if d.spec.ClaudeAccount != account || d.stopped || d.state == stateOff {
			continue
		}
		there++
		if d.spec.itself { // it has nothing to hand over, and begins anew on another one, see itself.go
			if mine := r.forOrder(all, d.spec.order()); !byItself(mine, account) && itselfCanLeave(mine, account) {
				r.itselfOff, itself = account, 1
				r.wakeItself()
			}
		} else if d.inShift() != "" {
			under++
		} else if r.next(all, d.spec.order(), account, r.leadsNowLocked(d), d.took) != "" {
			goes := r.handsOverLocked(d, all, r.leadsNowLocked(d))
			if goes == nil {
				if no := r.couldReadLocked(SpawnSpec{}); no != nil {
					stays = no
				}
				continue
			}
			d.shift, d.rests = goes, nil
			begin = append(begin, d)
		}
	}
	switch {
	case there == 0:
		return 0, errors.New("no agent works with this subscription")
	case byItself(all, account):
		return 0, errors.New("this subscription is only for what you start on it, so its agents stay there")
	case len(begin)+itself == 0 && under > 0:
		return 0, errors.New("its agents hand over already")
	case len(begin)+itself == 0 && stays != nil:
		return 0, stays
	case len(begin)+itself == 0:
		return 0, errors.New("none of your other subscriptions can take them over now: each one is nearly used up, needs a sign-in, or is not for this work")
	}
	if err := r.changeLocked(changed{agents: begin}); err != nil {
		for _, d := range begin {
			d.shift = nil
		}
		return 0, err
	}
	return len(begin) + itself, nil
}

// UseFor sets what a subscription is for.
func (r *Runtime) UseFor(account, use string) error {
	if !r.hasSubscription(account) {
		return ErrNoSuchAccount
	}
	if !slices.Contains([]string{ForAll, ForLeads, ForHelpers, ForItself}, use) {
		return fmt.Errorf("a subscription is for %q, for %q, for both, or by %q", ForLeads, ForHelpers, ForItself)
	}
	defer r.wakeShifts()
	return r.changeShiftBook(func(b *shiftBook) {
		if b.Use == nil {
			b.Use = map[string]string{}
		}
		if b.Use[account] = use; use == ForAll {
			delete(b.Use, account)
		}
	})
}

// HandsOver turns the hand-over by itself on and off. Without it the agents pause.
func (r *Runtime) HandsOver(on bool) error {
	defer r.wakeShifts()
	return r.changeShiftBook(func(b *shiftBook) { b.Off = !on })
}

// ─── the next one ────────────────────────────────────────────────

// successorLocked is a new agent that goes on where d stands. The caller puts it in the list.
func (r *Runtime) successorLocked(d *desired, now time.Time, account string, all []room, lead bool) *desired {
	n := &desired{
		id: uuid.NewString(), spec: d.spec, created: d.created, named: d.named, moved: d.moved, repo: d.repo, tickets: d.tickets, icon: d.icon,
		rounds: d.rounds, paused: d.paused, leadGone: d.leadGone, out: d.out, chosen: d.chosen, spent: d.spent, below: d.below, state: stateQueued,
		volume: cmp.Or(d.volume, volumeOf(d.id)), moves: d.moves, only: d.only, about: d.about, promise: d.promise,
		before: append([]earlier{{d.home, d.claudeHome, d.conversation, d.spec.Cwd, d.spec.folder.at, d.spec.folder.real}}, d.before...),
		took:   &took{Name: d.spec.Name, On: nameIn(all, d.spec.ClaudeAccount), Note: d.shift.Note, At: now, Since: d.shift.Asked, Begin: d.shift.Begin},
	}
	if d.shift.To != nil {
		n.lets = d.shift.To.lets
	}
	if d.took != nil && !d.took.Worked && d.shift.Made { // that one did nothing
		n.before = d.before
		n.took.Name, n.took.On, n.took.Note, n.took.Since, n.took.Begin = d.took.Name, d.took.On, d.took.Note, d.took.Since, d.took.Begin
	}
	n.before = n.before[:min(len(n.before), mostBefore)]
	w := d.shift.To
	if w.moves() {
		return n // the rest does movesLocked
	}
	n.forgetsTalkLocked() // that one is somebody else
	if w != nil {
		n.goesOnto(*w, d, roomOf(all, d.spec.ClaudeAccount))
		n.took.Begin, n.took.Wrote = true, !d.shift.Made
		return n
	}
	n.moveTo(roomOf(all, account), d, roomOf(all, d.spec.ClaudeAccount), lead)
	return n
}

func volumeOf(agent string) string {
	id, err := uuid.Parse(agent)
	if err != nil {
		return ""
	}
	return agententity.PVCName(id)
}

// nextHelper puts a new agent in the place of d, under its name and in its folder, and ends d.
func (r *Runtime) nextHelper(d *desired, from string, now time.Time, all []room) {
	r.mu.Lock()
	past, lead, by := d.took, r.leadsNowLocked(d), d.spec.order()
	var to *wanted
	if d.shift != nil {
		to = d.shift.To
	}
	r.mu.Unlock()
	if r.staysWithout(d, to, now, all) {
		return
	}
	account := ""
	var other PlannedAgent
	var along *carried
	if to.moves() {
		var err error
		if along, err = r.carries(d, time.Now()); err != nil {
			r.doesNotMove(d, err, now)
			return
		}
		account = to.Account
	} else if to != nil {
		account = to.Account
		if why := r.cannotGo(d, to.Onto, now); why != "" {
			r.staysAsItIs(d, why)
			return
		}
		r.followTalks() // it may go on with its conversation
	} else if account = r.next(r.roomsFor(d, all), by, from, lead, past); account == "" {
		var ok bool
		if other, ok = r.otherMaker(d); !ok {
			r.noRoomFor(d, now, all)
			return
		}
	} else if !r.takesAgent(account, now) {
		r.mu.Lock()
		r.isBadLocked(account, now)
		r.mu.Unlock()
		return // the next look takes another one
	}
	var saved time.Time // when the work in its container was, zero when there is none
	if along == nil {
		var ok bool
		if saved, ok = r.savesFar(d, now); !ok {
			return
		}
	}
	session, release, ok := r.holds(d)
	if !ok {
		r.drops(along)
		return
	}
	r.mu.Lock()
	name := d.spec.Name
	if r.desired[d.id] != d || d.shift == nil || d.shift.To != to || d.stopped && !d.stands() || session == "" && d.state == stateStarting || !along.stillLocked(r, d) ||
		r.coming[d.id] > 0 || to != nil && to.ByItself && r.isToldLocked(d) || // it is told something just now, and would take it to its grave
		!saved.IsZero() && r.quietLocked(d, time.Now()) < time.Since(saved) {
		r.mu.Unlock()
		release()
		r.drops(along)
		return
	}
	n := r.successorLocked(d, now, account, all, lead)
	if to != nil {
		n.took.Back = d.ranOnto(to.Now)
	}
	n.home, n.place, n.claudeHome = d.home, d.place, d.claudeHome // it is there alone
	if other.Program != "" {
		n.spec.AgentSlug, n.spec.StatSheet.ModelTier, n.spec.Skills, n.spec.AgentArgs = other.Program, other.Model, other.Skills, nil
	}
	if along != nil {
		n.movesLocked(d, along)
	}
	n.took.Text = r.helperText(n)
	if d.plan != nil { // a lead that does not run, or has not come back yet: this one is the next all the same
		plan := *d.plan
		plan.Term++
		n.plan = &plan
		if !n.took.knows() {
			n.took.Text += r.leadStands(d)
		}
	}
	asked, made, byPerson := d.shift.Asked, d.shift.Made, len(d.above()) == 0
	n.wish, n.asked = d.wish, d.asked
	n.takesPlaceLocked(d)
	r.desired[n.id] = n
	below, undo := r.belongToLocked(d.id, n.id)
	r.pasts.goesOn(d.id, n.id)
	err := r.changeLocked(changed{agents: append(below, n), gone: []*desired{d}})
	if err != nil {
		undo()
		r.pasts.goesOn(d.id, "")
		delete(r.desired, n.id)
		r.desired[d.id] = d
		along.undoneLocked(d)
	}
	r.mu.Unlock()
	if err == nil && session != "" {
		r.hearsUse(d)
		r.lastSteps(d)
		if err := r.stop(name, session); err != nil {
			fmt.Fprintf(os.Stderr, "[agenity-shifts] %s: %v\n", name, err)
		}
	}
	release()
	if err != nil {
		r.drops(along)
		return // nothing changed, and it is tried again
	}
	r.goOnFor(n)
	r.handsOver(d, n, reason(to))
	body := fmt.Sprintf("a new agent goes on as %q on %s", name, nameIn(all, account))
	if along != nil {
		body = fmt.Sprintf("%q moves to the place %s", name, to.Where)
	}
	r.RecordEvent(Event{Kind: "shift", Actor: "runtime", Body: body, Meta: map[string]any{"name": name}})
	if !made && along == nil {
		r.measured(now.Sub(asked))
	}
	if byPerson && to == nil { // of the others the lead tells what matters, and of a choice tellToBegin
		r.tellPerson(n, r.goesOnText("A new agent goes on with this", n.spec.ClaudeAccount, from, all))
	}
	r.startsNow(n)
}

// holds keeps others from starting and stopping d until release. session is what runs of it, "" when
// nothing does. ok is false while somebody else is at it.
func (r *Runtime) holds(d *desired) (session string, release func(), ok bool) {
	r.mu.Lock()
	name, listed := d.spec.Name, r.info[r.byName[d.spec.Name]] != nil
	starts := !listed && (r.byName[name] != "" || d.state == stateStarting)
	r.mu.Unlock()
	if !listed {
		return "", func() {}, !starts
	}
	agents, release, err := r.claim(name)
	if err != nil {
		return "", nil, false // somebody restarts or stops it
	}
	return agents[0].ID, release, true
}

// goesOnText is the one line that the person reads: on which subscription somebody goes on,
// and when the last one is fresh again.
func (r *Runtime) goesOnText(who, account, before string, all []room) string {
	line := fmt.Sprintf("%s, on %s.", who, nameIn(all, account))
	for _, s := range all {
		if s.id == before && s.used >= r.shiftRules().From && !s.reset.IsZero() {
			line += fmt.Sprintf(" %q is fresh again %s.", s.name, timeFor(s.reset))
		}
	}
	return line
}

// startsNow lets the usual way start a new agent (BringBack), or does it where that does not
// run.
func (r *Runtime) startsNow(n *desired) {
	r.mu.Lock()
	name, comeBack, reads := n.spec.Name, r.comeBack, n.lets
	r.mu.Unlock()
	if comeBack {
		select {
		case r.wake <- struct{}{}:
		default:
		}
	} else if _, err := r.StartNow(itDoes, name, n.conversation != "" || n.moves.OpenCode != nil, false, reads); err != nil {
		fmt.Fprintf(os.Stderr, "[agenity-shifts] %s: %v\n", name, err)
	}
	r.wakeShifts()
}

func (r *Runtime) measured(took time.Duration) {
	_ = r.changeShiftBook(func(b *shiftBook) {
		b.Took = append(b.Took, took.Round(time.Second))
		b.Took = b.Took[max(0, len(b.Took)-5):]
	})
}

// staysWithout ends a change of d where the next one would not start: beside Agenity it could read what no agent may, or nobody has let in
// whoever ordered its work. That is before anything of d is stopped. It says whether that is so.
func (r *Runtime) staysWithout(d *desired, to *wanted, now time.Time, all []room) bool {
	r.mu.Lock()
	next := SpawnSpec{Where: d.spec.Where, For: d.spec.For}
	r.mu.Unlock()
	if to != nil {
		next.Lets = to.lets
	}
	if to.moves() {
		next.Where = to.Where
	}
	no := r.couldRead(next)
	switch {
	case no == nil:
		return false
	case to.moves():
		r.doesNotMove(d, notNowError{no}, now)
	case to != nil:
		r.staysAsItIs(d, no.Error()+".")
	default:
		r.noRoomFor(d, now, all)
	}
	return true
}

// noRoomFor lets an agent pause whose note is written already.
func (r *Runtime) noRoomFor(d *desired, now time.Time, all []room) {
	r.mu.Lock()
	_, reset, _ := r.shifts.meterOf(d.spec.ClaudeAccount).used(now)
	account, off, again := d.spec.ClaudeAccount, r.shifts.Off, d.rests == nil
	if again && reset.After(now) {
		d.rests = &reset
		_ = r.saveLocked(d)
	} else if again { // a person wanted it, and there is no need any more
		d.shift = nil
		_ = r.saveLocked(d)
	}
	r.mu.Unlock()
	if !again {
		return
	}
	if reset.After(now) {
		r.limit(ledger.LimitReached, []*desired{d})
		r.pause([]*desired{d}, account, reset, all, off, map[string]*Halt{d.id: {}})
	} else {
		r.sayTo(d, goOnText)
	}
}

// belongToLocked makes the agents below one those of another one. undo takes that back.
func (r *Runtime) belongToLocked(was, now string) (below []*desired, undo func()) {
	type line struct {
		startedBy string
		further   []string
	}
	before := map[*desired]line{}
	for _, d := range r.desired {
		if !slices.Contains(d.above(), was) {
			continue
		}
		before[d] = line{d.spec.startedBy, d.spec.further}
		below = append(below, d)
		if d.spec.startedBy == was {
			d.spec.startedBy = now
		}
		d.spec.further = slices.Clone(d.spec.further)
		for i, id := range d.spec.further {
			if id == was {
				d.spec.further[i] = now
			}
		}
	}
	return below, func() {
		for d, one := range before {
			d.spec.startedBy, d.spec.further = one.startedBy, one.further
		}
	}
}

// nextLead starts the one that will lead beside d, and looks after it until it does.
func (r *Runtime) nextLead(d *desired, now time.Time, all []room) {
	r.mu.Lock()
	sh, from := d.shift, d.spec.ClaudeAccount
	if r.desired[d.id] != d || sh == nil {
		r.mu.Unlock()
		return
	}
	// A person can say meanwhile that one of the two is by itself. Nothing went wrong then.
	apart, why := false, "it did not take over in time"
	if n := r.desired[sh.Next]; n != nil {
		apart = sh.To == nil && (byItself(all, from) || byItself(all, n.spec.ClaudeAccount))
		info := r.info[r.byName[n.spec.Name]]
		since := n.took.At
		if info != nil && info.CreatedAt.After(since) {
			since = info.CreatedAt
		}
		h := n.halt
		if info != nil {
			c := *info
			r.mu.Unlock()
			h = r.haltOf(n, r.stillHalted(&c, r.claudeRuntimeExtras(&c).halt))
			r.mu.Lock()
		}
		fails := ""
		if sh.To != nil {
			fails = r.whyItDoesNot(n, h)
			why = cmp.Or(fails, why)
		}
		if !apart && fails == "" && n.state != stateFailed && !n.stopped && h == nil && now.Sub(since) < 2*r.shifts.rules.planned(r.shifts.Took) {
			r.mu.Unlock()
			return // it reads
		}
		failed := n.spec.ClaudeAccount
		if !apart && sh.To == nil {
			r.isBadLocked(failed, now)
		}
		r.mu.Unlock()
		r.remove(n)
		all = slices.DeleteFunc(slices.Clone(all), func(s room) bool { return s.id == failed })
		r.mu.Lock()
	}
	if d.shift != sh { // it took over at the last moment, or somebody stopped the lead
		r.mu.Unlock()
		return
	}
	gaveUp, to := false, sh.To
	if sh.Next != "" && to != nil { // a person is there, who chooses again
		r.mu.Unlock()
		r.staysAsItIs(d, fmt.Sprintf("%s did not start: %s.", to.shown(), why))
		return
	}
	if sh.Next != "" {
		sh.Next = ""
		if !apart {
			sh.Tries++
		}
		if sh.Tries >= r.Limit("", limits.ShiftTries) {
			d.shift, gaveUp = nil, true
			if r.shifts.later == nil {
				r.shifts.later = map[string]time.Time{}
			}
			r.shifts.later[d.id] = now.Add(triedAgain)
		}
		_ = r.saveLocked(d)
	}
	r.mu.Unlock()
	if gaveUp {
		r.tellPerson(d, fmt.Sprintf("No next lead could start on another subscription. The lead stays on %s, and this is tried again %s.", nameIn(all, from), timeFor(now.Add(triedAgain))))
		return
	}

	if r.staysWithout(d, to, now, all) {
		return
	}
	account := ""
	if to != nil {
		account = to.Account
		if why := r.cannotGo(d, to.Onto, now); why != "" {
			r.staysAsItIs(d, why)
			return
		}
	} else if account = r.next(all, r.orderOf(d.id), from, true, d.took); account == "" {
		r.noRoomFor(d, now, all)
		return
	} else if !r.takesAgent(account, now) {
		r.mu.Lock()
		r.isBadLocked(account, now)
		r.mu.Unlock()
		return
	}
	r.mu.Lock()
	if d.shift != sh || r.desired[d.id] != d {
		r.mu.Unlock()
		return // also when the person has chosen another one
	}
	n := r.successorLocked(d, now, account, all, true)
	is, _ := r.standingLocked(d.spec.Name)
	n.spec.Name, n.spec.Team, n.spec.Role = r.freeNameLocked(d.spec.Name+"-next"), is.Team, RoleWorker
	n.spec.startedBy, n.spec.further, n.spec.StatSheet.TokenBudgetUSD = "", nil, 0
	n.tickets, n.rounds, n.leadGone, n.spent, n.below, n.created = nil, false, "", Spent{}, Spent{}, now
	n.named, n.moved = time.Time{}, time.Time{}
	n.took.From = d.id
	r.homeForLocked(n, d.before)
	n.took.Text = r.leadText(n, d)
	r.desired[n.id] = n
	sh.Next = n.id
	err := r.changeLocked(changed{agents: []*desired{d, n}})
	if err != nil {
		delete(r.desired, n.id)
		sh.Next = ""
	}
	r.mu.Unlock()
	if err == nil {
		r.startsNow(n)
	}
}

// homeForLocked gives an agent that starts beside the one before it a home of its own: that of
// the one before that when it is free, so that two of them take turns.
func (r *Runtime) homeForLocked(n *desired, before []earlier) {
	taken := map[string]bool{}
	for _, o := range r.everybodyLocked() {
		taken[o.home], taken[o.place] = true, true
	}
	for _, e := range before {
		if e.Home != "" && !taken[e.Home] && !r.ending[e.Home] {
			n.home = e.Home
			break
		}
	}
	n.place = r.placeLocked(n)
	n.home = cmp.Or(n.home, n.place)
	n.claudeHome = ""
	if r.sharedHome() {
		n.claudeHome = filepath.Join("agents", n.home, "home")
	}
}

// FreeName is a name like this one that no agent has.
func (r *Runtime) FreeName(want string) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.freeNameLocked(want)
}

func (r *Runtime) freeNameLocked(want string) string {
	name := want
	for n := 2; r.byName[name] != "" || r.wantedLocked(name) != nil; n++ {
		name = fmt.Sprintf("%s-%d", want, n)
	}
	return name
}

// TakeOver makes the agent that calls the lead, when it is the next one. It returns what it
// has to know. After this one step the last one only answers it.
func (r *Runtime) TakeOver(by Caller) (say string, err error) {
	r.mu.Lock()
	n := r.desired[by.ID]
	switch {
	case by.ID == "" || n == nil || n.took == nil:
		err = errors.New("there is nothing for you to take over")
	case n.took.From == "":
		err = errors.New("you have taken over already. Go on with the work")
	default:
		if old := r.desired[n.took.From]; old == nil || old.shift == nil || old.shift.Next != n.id {
			err = errors.New("the lead that you were to take over from goes on, or is gone. End your turn")
		}
	}
	if err != nil {
		r.mu.Unlock()
		return "", err
	}
	old := r.desired[n.took.From]
	asked, made, was, to := old.shift.Asked, old.shift.Made, n.spec.Name, old.shift.To
	if err = r.leadsNextLocked(old, n); err != nil {
		r.mu.Unlock()
		return "", fmt.Errorf("%w. You do not lead yet. Call this again in a minute", err)
	}
	name, last, account, before, program := n.spec.Name, old.spec.Name, n.spec.ClaudeAccount, old.spec.ClaudeAccount, old.spec.AgentSlug
	r.mu.Unlock()
	r.goOnFor(n)
	r.handsOver(old, n, reason(to))
	if !made {
		r.measured(time.Since(asked))
	}

	if to != nil {
		r.tellPerson(n, r.begun(to.Onto, program, !made, to.AsRole))
	} else {
		r.tellPerson(n, r.goesOnText("A new lead goes on with this", account, before, r.rooms(time.Now())))
	}
	r.broadcast()

	say = fmt.Sprintf("You are the lead now, and you are called %s. The lead before you is called %s now and answers you for some minutes more.", name, last)
	return say + r.cameSince(name, asked, was), nil
}

// cameSince names the messages that came to an agent while it handed over, but for those of
// one other, "" when there are none.
func (r *Runtime) cameSince(name string, since time.Time, but string) string {
	r.mu.Lock()
	sent := r.shifts.sent
	r.mu.Unlock()
	if sent == nil || since.IsZero() {
		return ""
	}
	var all []string
	for _, m := range sent(name, since) {
		if m.From != but {
			all = append(all, fmt.Sprintf("%s (from %s)", m.ID, m.From))
		}
	}
	if len(all) == 0 {
		return ""
	}
	return " These messages came during the hand-over, and maybe nobody has answered them. Read each one with agenity.get_task, and answer what is open: " + strings.Join(all, ", ") + "."
}

// leadsNextLocked is the step itself: n gets the name, the role, the plan with the next
// number, the money, the tickets and the helpers of old. When that cannot be saved, nothing of
// it is so. The caller holds mu.
func (r *Runtime) leadsNextLocked(old, n *desired) error {
	name, next := old.spec.Name, n.spec.Name
	if r.restarting[name] || r.restarting[next] || r.byName[name] == spawnPendingSentinel || r.byName[next] == spawnPendingSentinel {
		return r.busyLocked(name)
	}
	wasOld, wasNext := *old, *n
	below, undo := r.belongToLocked(old.id, n.id)
	in := r.takeMembershipsLocked(next)
	last := r.freeNameLocked(name + "-before")

	r.nameLocked(old, last)
	r.nameLocked(n, name) // and with it the teams, which go by the name
	if old.plan != nil {
		plan := *old.plan
		plan.Term++
		n.plan = &plan
	}
	n.spec.Role, n.spec.Carries, n.spec.Team, n.spec.startedBy, n.spec.further = old.spec.Role, old.spec.Carries, old.spec.Team, old.spec.startedBy, old.spec.further
	n.spec.because = old.spec.because
	model := n.spec.StatSheet.ModelTier // at another maker it is another one, and it stays also after a restart
	n.spec.StatSheet = old.spec.StatSheet
	n.spec.StatSheet.ModelTier = model
	n.spent, n.below = n.spent.plus(old.spent), old.below
	n.tickets, n.rounds, n.leadGone, n.out, n.icon, n.paused, n.created = old.tickets, old.rounds, old.leadGone, old.out, old.icon, old.paused, old.created
	n.method, n.asked, n.wish, n.only = old.method, old.asked, old.wish, both(old.only, n.only)
	n.promise, old.promise = old.promise, promise{}
	n.named, n.moved, old.named = old.named, old.moved, time.Now().UTC()
	took := *n.took
	took.From, took.Worked = "", true
	n.took = &took

	old.plan, old.shift, old.tickets, old.rounds, old.leadGone, old.rests, old.method = nil, nil, nil, false, "", nil, nil
	old.spec.Role, old.spec.startedBy, old.spec.further, old.spec.StatSheet.TokenBudgetUSD = RoleWorker, "", nil, 0
	old.spent, old.below, old.out, old.created = Spent{}, Spent{}, true, wasNext.created
	old.led, old.ends = n.id, time.Now().Add(answersFor)
	n.takesPlaceLocked(old)
	old.inPlaceOf = nil

	if err := r.changeLocked(changed{agents: append(below, old, n)}); err != nil {
		r.nameLocked(n, next)
		r.nameLocked(old, name)
		*old, *n = wasOld, wasNext
		undo()
		for _, m := range in {
			r.memberships[m.key()] = m
		}
		return err
	}
	var kept []*SessionInfo
	for _, d := range []*desired{old, n} {
		if info := r.info[r.byName[d.spec.Name]]; info != nil {
			info.Team, info.Role, info.Icon, info.Paused = d.spec.Team, d.spec.Role, d.icon, d.paused
			info.StatSheet.TokenBudgetUSD = d.spec.StatSheet.TokenBudgetUSD
			kept = append(kept, info)
		}
	}
	for _, info := range kept {
		_ = r.persistInfoLocked(info)
	}
	if is, _ := r.standingLocked(name); is.id == n.id { // the briefings name another one now
		for _, team := range is.Teams {
			r.emitTeamEvent(teamEvent{Kind: TeamEventLeave, Agent: last, Team: team, OldRole: string(old.spec.Role), At: time.Now().UTC()})
		}
	}
	return nil
}

// nameLocked gives an agent another name, here and in the list of what runs. The teams stay
// with the name that it had.
func (r *Runtime) nameLocked(d *desired, name string) {
	was := d.spec.Name
	d.spec.Name = name
	id, runs := r.byName[was]
	if !runs {
		return
	}
	delete(r.byName, was)
	r.byName[name] = id
	if info := r.info[id]; info != nil {
		info.Name = name
	}
}

// OnSent says how to find the messages that an agent got since a time, the oldest first.
func (r *Runtime) OnSent(find func(name string, since time.Time) []SentMessage) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.shifts.sent = find
}
