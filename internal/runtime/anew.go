package runtime

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/agenity-org/agenity/internal/drive"
	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/limits"
)

// An agent works at one ticket in one conversation (docs/adr/0071). When it gets its next ticket, it keeps its name, role, place, work and
// history, and begins a new conversation with a page about that ticket: its program would read all that it did for the earlier ones once more
// at each step. So it does when a ticket comes back to it for the second time, with what was said each time.
//
// That is a change of its row in place, as when one goes back to what it ran on before (goesBack). Its program ends first, and the row says so
// in one step: until then the next Agenity goes on with the old conversation and begins anew once more, and after it with the new one. The row
// names the old one until the new one works (took.Back), and the page lies in it. The page goes out under one ID: a program that is spoken with
// gets it once into one conversation, and another one reads that it may have had it.

// about is what the conversation of an agent is about, and what comes after that.
type about struct {
	Ticket Ticket        `json:"ticket,omitzero"` // none yet, or something that has no ticket
	In     bool          `json:"in,omitempty"`    // it was handed in, and nobody has sent it back
	Back   int           `json:"back,omitempty"`  // so often somebody who looked has sent it back in this conversation
	Said   []string      `json:"said,omitempty"`  // what the agent was told each time, shortened
	Turns  int           `json:"turns,omitempty"` // that have ended
	Next   []nextOne     `json:"next,omitempty"`  // for each of them it begins anew, one after the other
	Waits  []string      `json:"waits,omitempty"` // the messages that come after the page
	Person time.Time     `json:"person,omitzero"` // a person wrote to it last then
	Used   ledger.Tokens `json:"used,omitzero"`   // by its model
	Test   bool          `json:"test,omitempty"`  // it writes the test of that ticket, which somebody else builds, see test_first.go
	Reads  bool          `json:"reads,omitempty"` // it reads what somebody else has built for that ticket, see second_reader.go
	Once   bool          `json:"once,omitempty"`  // it was started for one look at what somebody else has built, see helper.go

	// Goes is the conversation that it goes on with although a newer one was begun, of a program that is spoken with.
	Goes drive.Conversation `json:"goes,omitempty"`
}

// nextOne is a ticket for which an agent begins anew. Said is why it came back, when it did.
type nextOne struct {
	Ticket Ticket    `json:"ticket"`
	Said   string    `json:"said,omitempty"`
	Until  time.Time `json:"until,omitzero"` // its test is written first, until then at the latest
	Test   bool      `json:"test,omitempty"` // as in about
	Reads  bool      `json:"reads,omitempty"`
}

// anew is the beginning of a new conversation, until that works.
type anew struct {
	ID     string        `json:"id"` // of the page and of the event in the log
	Ticket Ticket        `json:"ticket"`
	Back   bool          `json:"back,omitempty"` // the ticket came back for the second time
	Old    string        `json:"old,omitempty"`  // the conversation before
	Used   ledger.Tokens `json:"used,omitzero"`  // in that one
	Page   string        `json:"page"`
	Stays  string        `json:"stays,omitempty"` // why it goes on in the old one all the same
}

const (
	shortTalk  = 2                // turns without a ticket, and
	shortCalls = 12               // calls of its model: that is the first exchange with an agent, and its ticket goes on with it
	mostSaid   = 2500             // characters of what it was told when a ticket came back last,
	lessSaid   = 700              // and of each time before
	tellsAfter = 10 * time.Second // then a page that did not go out is tried again,
	tellsUntil = 10 * time.Minute // and until then
)

func (a *about) waitsFor(t Ticket) bool {
	return slices.ContainsFunc(a.Next, func(b nextOne) bool { return b.Ticket == t })
}

// nextOwn is the next ticket that an agent has itself, 0 when there is none.
func (a *about) nextOwn() int {
	for _, n := range a.Next {
		if !n.helps() {
			return n.Ticket.Number
		}
	}
	return 0
}

// takes makes a ticket the one that this conversation is about.
func (a *about) takes(t Ticket) {
	a.Ticket, a.In, a.Back, a.Said, a.Test, a.Reads, a.Once = t, false, 0, nil, false, false, false
	a.drops(t)
}

func (a *about) drops(t Ticket) {
	a.Next = slices.DeleteFunc(slices.Clone(a.Next), func(b nextOne) bool { return b.Ticket == t })
}

// numbered is the ticket with this number that an agent works at, or has.
func (d *desired) numbered(number int) (t Ticket, has bool) {
	if d.about.Ticket.Number == number && number > 0 {
		return d.about.Ticket, true
	}
	i := slices.IndexFunc(d.tickets, func(t Ticket) bool { return t.Number == number })
	if i < 0 {
		return t, false
	}
	return d.tickets[i], true
}

// worksNowAt is the ticket that the use of an agent is for when nobody has said at what it works: the one of its conversation as long as it has
// that, or the newest one that does not wait for a conversation of its own.
func (d *desired) worksNowAt() (t Ticket) {
	for _, one := range d.tickets {
		if one == d.about.Ticket {
			return one
		}
		if !d.about.waitsFor(one) {
			t = one
		}
	}
	return t
}

// ─── which ticket, and when ──────────────────────────────────────

// beginsLocked is whether an agent gets new conversations at all. Agenity itself, one that answers others and whoever has agents below it know
// what nobody could write on a page. only says that it begins anew between two tickets alone: a person works with it, or it leads.
func (r *Runtime) beginsLocked(d *desired) (does, only bool) {
	if d.spec.itself || d.spec.seat != nil || d.spec.Role == RoleShepherd || d.led != "" || d.argsLost || d.spec.Name == "" || r.desired[d.id] != d {
		return false, false
	}
	leads := r.leadsNowLocked(d)
	if leads && len(r.agentsOfLocked(d)) > 0 {
		return false, false
	}
	return true, leads || d.spec.startedBy == "" || d.spec.trial != ""
}

// talksWithPersonLocked is whether a person talks with an agent now.
func (r *Runtime) talksWithPersonLocked(d *desired, now time.Time) bool {
	last := d.about.Person
	if s := r.sessions[r.byName[d.spec.Name]]; s != nil {
		if at := s.LastOperatorWrite(); at.After(last) && !at.Equal(d.pressed) {
			last = at
		}
	}
	return d.wish.Owes || !last.IsZero() && now.Sub(last) < r.limits().Long(d.spec.Team, limits.TalkLasts)
}

// getsTicketLocked notes that an agent was given a ticket: it goes on with its conversation, or begins anew for it. Until then, unless that is
// over, somebody writes its test. The caller saves the row.
func (r *Runtime) getsTicketLocked(d *desired, t Ticket, until, now time.Time) {
	a := &d.about
	if a.Ticket == t {
		a.In, a.Test, a.Reads = false, false, false
		return
	}
	a.Next = slices.DeleteFunc(slices.Clone(a.Next), func(b nextOne) bool { return b.helps() && b.Ticket == t })
	if a.waitsFor(t) {
		return
	}
	none := a.Ticket == Ticket{}
	first := none && (a.Turns == 0 || a.Turns <= shortTalk && a.Used.Calls <= shortCalls)
	does, only := r.beginsLocked(d)
	if until.After(now) && (!none || d.work.Turn.IsZero() && len(d.work.Unread) == 0) { // else it works at something, and that is this ticket
		first = false
	} else {
		until = time.Time{}
	}
	if first = first && len(a.Next) == 0; !does || first || only && none || (none || a.In) && r.talksWithPersonLocked(d, now) {
		a.takes(t)
		return
	}
	a.Next = append(a.Next, nextOne{Ticket: t, Until: until})
	a.sorts(now)
}

// losesTicketLocked notes that somebody else has the ticket now.
func (d *desired) losesTicketLocked(t Ticket) {
	a := &d.about
	a.drops(t)
	if a.Ticket == t { // what stands in its conversation is about that one
		if a.takes(Ticket{}); a.Turns > 0 || !d.work.Turn.IsZero() {
			a.Turns = max(a.Turns, shortTalk+1)
		}
	}
}

// isDueLocked is whether an agent begins anew as soon as it has nothing to do. Until then it gets no message: that would come into the
// conversation that ends.
func (r *Runtime) isDueLocked(d *desired, now time.Time) bool {
	return r.comesNextLocked(d, now) && !d.about.Next[0].held(now)
}

// comesNextLocked is the same for one whose next ticket may still wait for its test.
func (r *Runtime) comesNextLocked(d *desired, now time.Time) bool {
	a := &d.about
	if len(a.Next) == 0 || !a.In && a.Ticket != (Ticket{}) && a.Next[0].Ticket != a.Ticket {
		return false
	}
	if d.stopped || r.pausedLocked(d) || d.rests != nil || d.halt != nil || d.shift != nil || d.hearsFirst() || d.took != nil && !d.took.Worked {
		return false
	}
	does, _ := r.beginsLocked(d)
	return does && !r.talksWithPersonLocked(d, now)
}

// hearsFirst is whether an agent that came back has to hear how it stands, see goes_on.go: it was in the middle of something, or something of it
// is gone. One that had nothing to do begins anew instead, and what it had not read comes after its page.
func (d *desired) hearsFirst() bool {
	c := d.work.Cut
	return c != nil && (d.work.Stands || c.Mid || c.Older || c.Holds || d.far != nil || d.folderIs() == folderNew)
}

// begunLocked is whether an agent begins anew just now: its program does not have the page yet.
func (d *desired) begunLocked() bool {
	return d.took != nil && d.took.Anew != nil && !d.took.Told && !d.stopped
}

// hasNothingToDoLocked is whether an agent that runs has nothing to do, and nothing is on its way to it.
func (r *Runtime) hasNothingToDoLocked(d *desired, now time.Time) bool {
	id := r.byName[d.spec.Name]
	info, sess := r.info[id], r.sessions[id]
	if d.state != stateRuns || info == nil || info.Exited || sess == nil || !d.work.Turn.IsZero() || r.quietLockedWhy(d) != "" || r.isToldLocked(d) {
		return false
	}
	if _, starting := answering.Load(sess); starting {
		return false
	}
	// A message that is typed and not read begins a turn in a moment, unless its program has swallowed it.
	return len(d.work.Unread) == 0 || r.overLocked(d) != nil || r.quietLocked(d, now) > r.shifts.quiet
}

// Given says what becomes of a ticket that an agent has.
type Given struct {
	Anew  bool // it begins a new conversation for it by itself, and reads the ticket there
	After int  // as soon as this one is handed in, 0 when nothing stands in the way
}

// GivenTo is for whoever gives a ticket, after GiveTicket.
func (r *Runtime) GivenTo(name string, t Ticket) (g Given) {
	r.mu.Lock()
	defer r.mu.Unlock()
	d := r.wantedLocked(name)
	if d == nil || !d.about.waitsFor(t) {
		return g
	}
	g.Anew = true
	if a := &d.about; !a.In && !a.helps() && a.Ticket != t {
		g.After = a.Ticket.Number
	}
	return g
}

// NextOf is the ticket for which an agent begins anew when its turn is over, 0 when there is none.
func (r *Runtime) NextOf(name string) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	if d := r.wantedLocked(name); d != nil && r.isDueLocked(d, time.Now()) {
		return d.about.Next[0].Ticket.Number
	}
	return 0
}

// TakesUp notes that an agent has begun by itself with a ticket that it has: its conversation is about that one.
func (r *Runtime) TakesUp(name string, number int) {
	r.mu.Lock()
	if d := r.wantedLocked(name); d != nil {
		if t, has := d.numbered(number); has && (d.about.Ticket != t || d.about.In) {
			if d.about.Ticket == t {
				d.about.In = false
			} else {
				d.about.takes(t)
			}
			_ = r.saveLocked(d)
		}
	}
	r.mu.Unlock()
}

// nobodyWaitsFor notes that a ticket is closed.
func (r *Runtime) nobodyWaitsFor(t Ticket) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, d := range r.desired {
		if a := &d.about; a.Ticket == t && !a.In || a.waitsFor(t) {
			a.In = a.In || a.Ticket == t
			a.drops(t)
			_ = r.saveLocked(d)
			r.wakeShifts()
		}
	}
}

// isInLocked notes that an agent has handed a ticket in.
func (r *Runtime) isInLocked(d *desired, t Ticket) {
	a := &d.about
	if d.promise.Asked == t {
		d.promise.Asked, d.promise.Times = Ticket{}, 0
	}
	switch {
	case a.Ticket == t && !a.In:
		a.In = true
		if len(a.Next) > 0 && a.Next[0].Ticket == t { // it was to begin anew for it, and has done it before
			a.drops(t)
		}
	case a.waitsFor(t):
		a.takes(t)
		a.In = true
	default:
		return
	}
	_ = r.saveLocked(d)
	r.wakeShifts()
}

// comesBack is what the page says of each time.
func (a *about) comesBack() string {
	said := slices.Clone(a.Said)
	for i := range said[:len(said)-1] {
		said[i] = cutTo(said[i], lessSaid)
	}
	return "- " + strings.Join(said, "\n- ")
}

// SentBack notes that a ticket came back to its agent with what that is told. second says that it is the second time in a row; of what somebody
// sends back who has looked at it, Agenity counts that (looked). It is anew when the agent begins a new conversation for it: that one
// has all of it on its page, and nobody has to send it.
func (r *Runtime) SentBack(name string, t Ticket, said string, looked, second bool) (anew bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	d := r.wantedLocked(name)
	if d == nil || d.about.Ticket != t || !slices.Contains(d.tickets, t) {
		return false // it is at another one, and hears it there
	}
	a := &d.about
	a.In = false
	if said = cutTo(strings.TrimSpace(said), mostSaid); looked || !slices.Contains(a.Said, said) { // a round that was told on is told once more after a restart
		a.Said = newest(append(slices.Clone(a.Said), said), 3)
	}
	if looked {
		a.Back++
		second = a.Back >= 2 // the second time a person may have talked with it
	}
	does, only := r.beginsLocked(d)
	if i := slices.IndexFunc(a.Next, func(b nextOne) bool { return b.Ticket == t }); i >= 0 { // it is about to
		a.Next, anew = slices.Clone(a.Next), true
		a.Next[i].Said = a.comesBack()
	} else if anew = second && does && !only && !r.talksWithPersonLocked(d, time.Now()); anew {
		a.Next = append([]nextOne{{Ticket: t, Said: a.comesBack()}}, a.Next...)
		r.wakeShifts()
	}
	_ = r.saveLocked(d)
	return anew
}

// ─── the messages that wait ──────────────────────────────────────

// anewText is what the sender of a message hears that comes after the page.
const anewText = "The message is accepted and waits: the agent begins a new conversation for its next ticket, and gets the message there by itself. Do not send it again."

// beginsForLocked is whether a message from somebody to an agent, by its name or the ID of its session, comes after the page of a new
// conversation. What a person writes while it still works it reads there, and also while its ticket waits for a test.
func (r *Runtime) beginsForLocked(to, from string) (d *desired, begins bool) {
	if info := r.info[to]; info != nil {
		to = info.Name
	}
	if d = r.wantedLocked(to); d == nil || r.spoken.Again == nil { // nobody would bring it
		return nil, false
	}
	now := time.Now()
	if ofDaemon(from) { // what Agenity itself says comes at once, but in a project that is paused
		return d, r.holdsLocked(d, from)
	}
	return d, r.holdsLocked(d, from) || d.begunLocked() || r.comesNextLocked(d, now) && (!IsPerson(from) || d.work.Turn.IsZero() && !d.about.Next[0].held(now))
}

// willBegin is for a message that is not stored yet, see keepsForNew: the name of its agent, when it may have to wait.
func (r *Runtime) willBegin(to, from string) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	if d, begins := r.beginsForLocked(to, from); d != nil && (begins || d.gives && !ofDaemon(from)) {
		return d.spec.Name
	}
	return ""
}

// keepsForNew takes a stored message for the conversation that an agent is about to begin, and says whether it did. It does so until all
// that came before it is on its way, and one of these goes out now.
func (r *Runtime) keepsForNew(to, from, message string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	d, begins := r.beginsForLocked(to, from)
	if d == nil {
		return false
	}
	waits := slices.Contains(d.about.Waits, message)
	if !begins && (waits || !d.gives || len(d.about.Waits) == 0 || ofDaemon(from)) {
		return false
	}
	if d.waitsOn = waits; !waits {
		d.about.Waits = newest(append(slices.Clone(d.about.Waits), message), r.Limit(d.spec.Team, limits.MessagesWait))
		if !ofDaemon(from) {
			r.wroteLocked(from, d)
		}
		_ = r.saveLocked(d)
	}
	return true
}

// givesWaiting brings an agent the messages that came while it began anew, in their order. Each stays in the row until it is on its way.
func (r *Runtime) givesWaiting(d *desired) {
	r.mu.Lock()
	if d.gives || r.spoken.Again == nil {
		r.mu.Unlock()
		return
	}
	d.gives = true
	r.mu.Unlock()
	for {
		r.mu.Lock()
		info := r.info[r.byName[d.spec.Name]]
		if len(d.about.Waits) == 0 || d.state != stateRuns || info == nil || info.Exited || d.begunLocked() || r.itsPauseLocked(d) != nil {
			d.gives = false
			r.mu.Unlock()
			return
		}
		one := d.about.Waits[0]
		d.waitsOn = false
		r.mu.Unlock()
		err := r.spoken.Again(one)
		r.mu.Lock()
		if err != nil {
			log.Printf("[agenity-anew] %s did not get %s: %v", d.spec.Name, one, err)
			if now := r.info[r.byName[d.spec.Name]]; now == nil || now.Exited || now.ID != info.ID { // the next one gets it
				d.gives = false
				r.mu.Unlock()
				return
			}
		}
		if d.waitsOn { // meanwhile it is to begin anew for the next ticket
			d.gives = false
			r.mu.Unlock()
			return
		}
		if slices.Contains(d.about.Waits, one) { // else getsMessage has noted it
			d.about.Waits = without(d.about.Waits, one)
			_ = r.saveLocked(d)
		}
		r.mu.Unlock()
	}
}

// ─── it begins ───────────────────────────────────────────────────

// beginsAll lets each agent begin anew for which it is time, and gives the others what waits for them.
func (r *Runtime) beginsAll(now time.Time) {
	r.mu.Lock()
	var due, give, asks []*desired
	for _, d := range r.desired {
		switch a := &d.about; {
		case r.stopping:
		case d.begunLocked():
		case r.itsPauseLocked(d) != nil:
		case r.isDueLocked(d, now):
			if r.hasNothingToDoLocked(d, now) {
				due = append(due, d)
			}
		case r.comesNextLocked(d, now): // its test is written, and what it is told comes after the page
		case len(a.Waits) > 0 && (len(a.Next) == 0 || !d.hearsFirst()):
			give = append(give, d)
		case len(a.Next) > 0 && !a.In && now.Sub(d.askedBoard) > time.Minute && r.hasNothingToDoLocked(d, now):
			d.askedBoard = now
			asks = append(asks, d)
		}
	}
	r.mu.Unlock()
	var under sync.WaitGroup // to end an agent takes some seconds
	for _, d := range due {
		under.Go(func() { r.beginsAnew(d, now) })
	}
	for _, d := range give {
		under.Go(func() { r.givesWaiting(d) })
	}
	for _, d := range asks {
		under.Go(func() { r.asksWhetherIn(d) })
	}
	under.Wait()
}

// asksWhetherIn looks at the board: a person can hand a ticket in there, and a server can close it.
func (r *Runtime) asksWhetherIn(d *desired) {
	r.mu.Lock()
	hooks, t := r.workHooks, d.about.Ticket
	r.mu.Unlock()
	if hooks.Tickets == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	all, err := hooks.Tickets(ctx, t.Repo)
	if err != nil {
		log.Printf("[agenity-anew] whether #%d is handed in nobody can tell now: %v", t.Number, err)
		return
	}
	if slices.ContainsFunc(all, func(now TicketNow) bool { return now.Number == t.Number && (!now.Open || now.In) }) {
		r.mu.Lock()
		r.isInLocked(d, t)
		r.mu.Unlock()
	}
}

// pageFor is what a new conversation begins with.
func (r *Runtime) pageFor(name string, b nextOne) string {
	r.mu.Lock()
	hooks := r.workHooks
	before, team := "", ""
	if d := r.wantedLocked(name); d != nil {
		if team = d.spec.Team; d.conversation != "" || slices.ContainsFunc(d.before, func(e earlier) bool { return e.Talk != "" }) {
			before = "\nWhat you did for earlier tickets is not in this conversation. `agenity.look_back` finds it there with a few words.\n"
		}
	}
	r.mu.Unlock()
	page := ""
	if hooks.Page != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		page = hooks.Page(ctx, name, b.Ticket, b.Said)
	}
	if page == "" {
		page = fmt.Sprintf("Your ticket is #%d, and this conversation is about that one alone. Read it with `agenity.ticket`, and begin.\n", b.Ticket.Number)
		if b.Said != "" {
			page += "\nIt came back twice. What was said:\n" + b.Said + "\n"
		}
	}
	return cutTo(page, r.Limit(team, limits.FirstPage)-1-len(before)) + before
}

// beginsAnew ends the program of an agent that has nothing to do, and lets it begin a new conversation for its next ticket.
func (r *Runtime) beginsAnew(d *desired, now time.Time) {
	r.mu.Lock()
	if !r.isDueLocked(d, now) {
		r.mu.Unlock()
		return
	}
	name, b := d.spec.Name, d.about.Next[0]
	r.mu.Unlock()
	page := r.pageFor(name, b)
	if err := r.mayEnd(d, false); err != nil { // its work could not be saved, so its program stays
		r.staysFor(d, b, page, strings.TrimSuffix(err.Error(), "."))
		return
	}
	r.looksOnce(d)
	session, release, ok := r.holds(d)
	if !ok {
		return
	}
	r.mu.Lock()
	still := session != "" && r.isDueLocked(d, now) && d.about.Next[0] == b && r.hasNothingToDoLocked(d, now)
	old := d.conversation
	if o := r.overLocked(d); o != nil {
		old = string(o.conv)
	}
	r.mu.Unlock()
	if !still {
		release()
		return
	}
	r.lastSteps(d)
	// From here on nobody writes to it: what comes now waits, see beginsForLocked. Whoever starts it meanwhile waits for the release.
	if err := r.stop(name, session); errors.As(err, new(*NotKept)) { // the next start waits for that, and then it begins anew
		release()
		r.notStarted(d, err)
		return
	} else if err != nil {
		log.Printf("[agenity-anew] %s: %v", name, err)
	}
	r.leavesTalk(d)
	r.hearsUse(d) // all of that was for the ticket before
	r.mu.Lock()
	if r.desired[d.id] != d || r.stopping || d.stopped || len(d.about.Next) == 0 || d.about.Next[0] != b {
		lives := r.desired[d.id] == d && !r.stopping && !d.stopped // somebody took the ticket away just now
		if lives {
			d.state = stateQueued
		}
		r.mu.Unlock()
		if release(); lives {
			r.startsNow(d)
		}
		return
	}
	r.anewLocked(d, b, old, page, now)
	if err := r.saveLocked(d); err != nil { // the next Agenity begins anew once more, for its row says that it still has to
		log.Printf("[agenity-anew] %s: %v", name, err)
	}
	r.mu.Unlock()
	release()
	r.startsNow(d)
	r.broadcast()
}

// anewLocked is the change of the row.
func (r *Runtime) anewLocked(d *desired, b nextOne, old, page string, now time.Time) {
	a := d.about
	t := &took{Name: d.spec.Name, On: d.runsOnto().shown(), At: now, Since: now, Begin: true, Back: d.ranOnto(""),
		Anew: &anew{ID: uuid.NewString(), Ticket: b.Ticket, Back: b.Said != "", Old: old, Used: a.Used, Page: page}}
	if d.took != nil {
		t.Had, t.Stays = d.took.Had, d.took.Stays
	}
	// What its program was given and never read comes after the page.
	var waits []string
	if d.work.Cut != nil {
		waits = slices.Clone(d.work.Cut.Unread)
	}
	for _, m := range slices.Concat(d.work.Unread, a.Waits) {
		if !slices.Contains(waits, m) {
			waits = append(waits, m)
		}
	}
	d.before = append([]earlier{{d.home, d.claudeHome, d.conversation, d.spec.Cwd, d.spec.folder.at, d.spec.folder.real}}, d.before...)
	d.before = d.before[:min(len(d.before), mostBefore)]
	d.forgetsTalkLocked()
	d.conversation, d.start, d.took, d.work = "", "", t, work{}
	d.about, d.promise = about{Ticket: b.Ticket, Next: slices.Clone(a.Next[1:]), Waits: newest(waits, r.Limit(d.spec.Team, limits.MessagesWait)), Test: b.Test, Reads: b.Reads}, d.promise.anew(now)
	if b.helps() { // Agenity has asked for it, and looks at it itself
		d.promise.Gave = ""
	}
	d.startsOverLocked()
	r.books.beginsWith(d, b)
}

// startsOverLocked lets an agent come back as one that nothing has happened to.
func (d *desired) startsOverLocked() {
	d.attempts, d.stops, d.tries, d.next, d.halt, d.rests, d.refused, d.answered = 0, 0, 0, time.Time{}, nil, nil, "", false
	d.lastError, d.output, d.ended, d.missing = "", "", "", time.Time{}
	d.state = stateQueued
}

// hasLeftTalk is whether an agent has begun anew after this conversation. The caller holds mu.
func (d *desired) hasLeftTalk(conv drive.Conversation) bool {
	return d.took != nil && d.took.Anew != nil && d.took.Anew.Stays == "" && conv != "" && d.took.Anew.Old == string(conv)
}

// oldTalkOf is the conversation that an agent goes on with although it has begun a newer one.
func (r *Runtime) oldTalkOf(d *desired) drive.Conversation {
	r.mu.Lock()
	defer r.mu.Unlock()
	return d.about.Goes
}

// worksAnew looks after one that has begun anew until that works. Its page is tried again until it has it. When its program does not start, or
// takes no page, it goes on in the conversation before. An account at its limit or without a sign-in would stop it there just as well.
func (r *Runtime) worksAnew(d *desired, now time.Time) {
	r.followTalks()
	r.mu.Lock()
	t, info := d.took, r.info[r.byName[d.spec.Name]]
	if r.desired[d.id] != d || t == nil || t.Anew == nil || t.Worked || d.shift != nil {
		r.mu.Unlock()
		return
	}
	runs, tells, why, began := d.state == stateRuns && info != nil && !info.Exited, false, "", time.Time{}
	if runs {
		began = info.CreatedAt
	}
	if d.far != nil && d.far.began.After(began) {
		began = d.far.began
	}
	switch {
	case d.far != nil && d.far.Asks: // a person signs it in there, and then it begins
	case runs && d.far != nil && !d.far.Begun: // its files are on their way, which can take minutes
		if t.Back != nil && now.Sub(began) > r.far.pace.patience {
			why = "its repository did not get there in time"
		}
	case runs && !t.Told && t.Back != nil && now.Sub(began) > tellsUntil:
		why = "its program takes no message"
	case runs && !t.Told:
		info, tells = copyOf(info), now.Sub(began) > tellsAfter
	case runs && (t.Anew.Stays != "" || d.answered || now.Sub(began) > time.Minute):
		e := r.anewEventLocked(d, t)
		r.mu.Unlock()
		if r.logs(e) != nil {
			return // once more, with the same ID
		}
		r.mu.Lock()
		if d.took == t {
			is := *t.Anew
			is.Page = ""
			t.Anew, t.Worked, t.Back = &is, true, nil
			_ = r.saveLocked(d)
		}
	case runs, t.Back == nil, d.halt != nil, info != nil && info.Exited && info.onceMore:
	case info != nil && info.Exited:
		why = strings.TrimSuffix(cmp.Or(d.ended, "its program ended right after its start"), ".")
	default:
		why = r.whyItDoesNot(d, nil)
	}
	r.mu.Unlock()
	if tells {
		r.tellsPage(d, info)
	} else if why != "" {
		r.staysAfterAll(d, why, now)
	}
}

// anewEventLocked is what the log gets.
func (r *Runtime) anewEventLocked(d *desired, t *took) ledger.Event {
	is, talk := t.Anew, d.conversation
	if o := r.overLocked(d); o != nil {
		talk = string(o.conv)
	}
	e := ledger.Event{ID: is.ID, At: t.At, Project: is.Ticket.Repo, Ticket: is.Ticket.Number, By: byOf(d), Kind: ledger.WorkAnew, Data: ledger.Data{
		Why: ledger.Next, WasTalk: is.Old, Talk: talk, Calls: is.Used.Calls, In: is.Used.In, Cached: is.Used.Cached, Out: is.Used.Out}}
	if is.Back {
		e.Data.Why = ledger.Back
	}
	if is.Stays != "" {
		e.Data.How = ledger.Stays
	}
	return e
}

// staysAfterAll lets one whose new conversation does not work go on in the one before, and gives it the page there.
func (r *Runtime) staysAfterAll(d *desired, why string, now time.Time) {
	session, release, ok := r.holds(d)
	if !ok {
		return
	}
	r.mu.Lock()
	is := r.desired[d.id] == d && d.took != nil && d.took.Anew != nil && d.took.Back != nil && !(session == "" && d.state == stateStarting)
	name := d.spec.Name
	r.mu.Unlock()
	if !is {
		release()
		return
	}
	if session != "" {
		if err := r.stop(name, session); err != nil {
			log.Printf("[agenity-anew] %s: %v", name, err)
		}
	}
	r.hearsUse(d)
	r.mu.Lock()
	if r.desired[d.id] != d || d.stopped || r.stopping {
		r.mu.Unlock()
		release()
		return
	}
	was, b, a := *d, d.took.Back, *d.took.Anew
	a.ID, a.Stays = uuid.NewString(), why
	t := &took{Name: name, On: d.took.On, At: now, Since: d.took.Since, Again: true, Had: d.took.Had, Stays: d.took.Stays, Says: staysInOldText(a.Ticket, why), Anew: &a}
	if b.Took != nil {
		t.Text, t.Note = b.Took.Text, b.Took.Note
	}
	d.conversation, d.start, d.before, d.took = b.Talk, "", b.Before, t
	if k := b.Kept; k != nil && k.Talk != "" { // its files are as it has left them now
		now := luggage{At: k.At}
		if d.moves.Kept != nil {
			now = *d.moves.Kept
		}
		now.Talk, now.Record = k.Talk, k.Record
		d.moves.Kept = &now
	}
	if d.moves.OpenCode = b.OpenCode; d.far != nil {
		d.far.others = true
	}
	d.about.Used, d.about.Turns = d.about.Used.Plus(a.Used), max(d.about.Turns, shortTalk+1)
	if b.Talk == "" {
		d.about.Goes = drive.Conversation(a.Old)
	}
	d.startsOverLocked()
	err := r.saveLocked(d)
	if err != nil {
		*d = was
	}
	r.mu.Unlock()
	release()
	if err != nil {
		return // it is tried again
	}
	r.saysWhy(d)
	r.startsNow(d)
	r.broadcast()
}

// staysFor is for one that cannot begin anew: it gets the page in the conversation that it has.
func (r *Runtime) staysFor(d *desired, b nextOne, page, why string) {
	r.hearsUse(d) // all of that was for the ticket before
	r.mu.Lock()
	if len(d.about.Next) == 0 || d.about.Next[0] != b || d.took != nil && !d.took.Worked {
		r.mu.Unlock()
		return
	}
	was := *d
	t := &took{Name: d.spec.Name, At: time.Now(), Since: time.Now(), Again: true, Says: staysInOldText(b.Ticket, why),
		Anew: &anew{ID: uuid.NewString(), Ticket: b.Ticket, Back: b.Said != "", Page: page, Stays: why}}
	if d.took != nil {
		t.Had, t.Stays, t.Text, t.Note = d.took.Had, d.took.Stays, d.took.Text, d.took.Note
	}
	d.took = t
	d.about.takes(b.Ticket)
	info := r.info[r.byName[d.spec.Name]]
	if info == nil {
		*d = was
		r.mu.Unlock()
		return
	}
	info = copyOf(info)
	err := r.saveLocked(d)
	if err != nil {
		*d = was
	} else {
		r.books.beginsWith(d, b)
	}
	r.mu.Unlock()
	if err == nil {
		r.saysWhy(d)
		r.tellsPage(d, info)
	}
}

func staysInOldText(t Ticket, why string) string {
	return fmt.Sprintf("It could not begin anew for ticket %d: %s. It goes on in the conversation that it has.", t.Number, why)
}

// ─── its first message ───────────────────────────────────────────

// tellsPage gives the page to an agent that has begun, as the first message of that conversation, and then what waited for it. It does so after each
// start until the conversation works.
func (r *Runtime) tellsPage(d *desired, info *SessionInfo) {
	r.mu.Lock()
	t := d.took
	if t == nil || t.Anew == nil || t.Worked || d.tells || t.Told && info.Resumed && d.work.Cut != nil { // that one is told to go on, see goes_on.go
		r.mu.Unlock()
		return
	}
	d.tells = true
	is, told, hooks, name := *t.Anew, t.Told, r.workHooks, d.spec.Name
	line := fmt.Sprintf("Began anew for ticket %d.", is.Ticket.Number)
	if is.Stays != "" {
		line = staysInOldText(is.Ticket, is.Stays)
	} else if now := r.info[info.ID]; now != nil {
		now.Note = line // the person reads it at its tile
	}
	r.mu.Unlock()
	text := is.Page
	if info.Resumed && is.Stays == "" {
		text = drive.MaybeKnown + text
	}
	var err error
	if hooks.Once != nil {
		err = hooks.Once(name, is.ID, text)
	} else {
		r.typeTo(info.ID, text)
	}
	r.mu.Lock()
	d.tells = false
	if err != nil {
		r.mu.Unlock()
		log.Printf("[agenity-anew] %s does not have its page yet: %v", name, err) // see worksAnew
		return
	}
	if d.took == t && !t.Told {
		t.Told = true
		_ = r.saveLocked(d)
	}
	r.mu.Unlock()
	if !told {
		r.RecordEvent(Event{Kind: "anew", Actor: "runtime", Body: fmt.Sprintf("%s: %s", name, line), Meta: map[string]any{"name": name, "ticket": is.Ticket.Number}})
	}
	r.givesWaiting(d)
}
