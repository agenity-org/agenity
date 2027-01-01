package runtime

import (
	"cmp"
	"context"
	"fmt"
	"log"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/agenity-org/agenity/internal/drive"
)

// Whoever gives work to an agent ends its turn, and hears when that work ends (docs/adr/0073). So nobody has to look whether it is done, and each
// look costs the whole conversation once more.
//
// The row of an agent says who hears of it, and that its turn has ended and nobody was told yet. Who hears what goes into the rows of those in the
// same step, and from there to them under one ID. So an Agenity that ends in between tells it once.
//
// An agent that wrote to them in that turn has told them itself. When its ticket is not handed in all the same, the agent hears that, once, and when
// it ends its turn like that again, whoever gave it the work does.

// promise is what others hear about an agent without looking at it, and what it is to hear itself.
type promise struct {
	Gave  string    `json:"gave,omitempty"`  // the ID of the agent that started it, or gave it a ticket last, until that one knows how it went
	Last  string    `json:"last,omitempty"`  // the same one, who hears of its next ticket too
	Hear  []string  `json:"hear,omitempty"`  // of those that wrote to it, or were told that they hear it
	Wrote []string  `json:"wrote,omitempty"` // to these it has written since
	Since time.Time `json:"since,omitzero"`  // it got work then, and has not begun
	Over  time.Time `json:"over,omitzero"`   // its turn ended then, and nobody was told yet
	Words string    `json:"words,omitempty"` // its last ones in that turn
	Asked Ticket    `json:"asked,omitzero"`  // it was told that this one is still in its hands,
	Times int       `json:"times,omitempty"` // and with 2 whoever gave it the work has heard that too
	Waits time.Time `json:"waits,omitzero"`  // they know that it has asked the person something then

	Ended bool  `json:"ended,omitempty"` // Agenity has ended its turn, and the next news says so
	News  *news `json:"news,omitempty"`
}

// news is one message of Agenity about all who ended their turn within a few seconds.
type news struct {
	ID   string     `json:"id"`
	At   time.Time  `json:"at"`             // of the first one
	Goes int        `json:"goes,omitempty"` // so many of them went out, or are about to
	Of   []howEnded `json:"of"`
}

type howEnded struct {
	Who  string `json:"who"` // its ID
	Says string `json:"says"`
}

const lastOfTurn = 300 // characters of the last words of a turn

// hears adds something to what d is told next. The newest about somebody counts.
func (p *promise) hears(who, says string, now time.Time) {
	n := news{ID: uuid.NewString(), At: now}
	if p.News != nil {
		n = *p.News
	}
	goes := slices.Clone(n.Of[:n.Goes])
	n.Of = append(append(goes, slices.DeleteFunc(slices.Clone(n.Of[n.Goes:]), func(e howEnded) bool { return e.Who == who })...), howEnded{who, says})
	p.News = &n
}

// goesOn is for a turn that begins. When nobody was told of the one before, those to whom it wrote in that one know how it stands.
func (p *promise) goesOn() {
	if !p.Over.IsZero() {
		p.answered()
	}
	p.Over, p.Words, p.Since = time.Time{}, "", time.Time{}
}

func (p *promise) answered() {
	p.Hear = slices.DeleteFunc(slices.Clone(p.Hear), func(id string) bool { return slices.Contains(p.Wrote, id) })
	p.Wrote = nil
}

// anew is what stays of it in a new conversation, which is no end of the work.
func (p promise) anew(now time.Time) promise {
	p.answered()
	return promise{Gave: p.Last, Last: p.Last, Hear: p.Hear, Since: now, Ended: p.Ended, News: p.News}
}

// ─── who hears ───────────────────────────────────────────────────

// hearsOfLocked is whether somebody can wait for an agent at all.
func (d *desired) hearsOfLocked() bool {
	return !d.spec.itself && d.spec.seat == nil && d.spec.trial == "" && d.spec.Role != RoleShepherd && d.led == ""
}

// GaveWork notes that an agent has given another one a ticket.
func (r *Runtime) GaveWork(by Caller, name string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if d := r.wantedLocked(name); d != nil && r.gaveLocked(by.ID, d, time.Now()) {
		_ = r.saveLocked(d)
	}
}

func (r *Runtime) gaveLocked(by string, d *desired, now time.Time) bool {
	if o := r.desired[by]; o == nil || o == d || !o.hearsOfLocked() || !d.hearsOfLocked() {
		return false
	}
	d.promise.Gave, d.promise.Last = by, by
	if d.work.Turn.IsZero() && d.promise.Since.IsZero() {
		d.promise.Since = now
	}
	return true
}

// wroteLocked notes that an agent has a message of another one. An answer, or a report to whoever it works for, is no work for that one. The
// caller saves to.
func (r *Runtime) wroteLocked(from string, to *desired) {
	by := r.wantedLocked(from)
	if by == nil || by == to || !by.hearsOfLocked() || !to.hearsOfLocked() {
		return
	}
	if by.wroteTo == nil {
		by.wroteTo = map[string]int{}
	}
	by.wroteTo[to.id]++ // whoever looks at it finds something new
	if p := &by.promise; r.hearsLocked(by, to) || r.ordersLocked(by, to.spec.Name) {
		if !slices.Contains(p.Wrote, to.id) {
			p.Wrote = append(slices.Clone(p.Wrote), to.id)
			_ = r.saveLocked(by)
		}
		return
	}
	to.promise.promised(by.id)
	if to.work.Turn.IsZero() && to.promise.Since.IsZero() {
		to.promise.Since = time.Now()
	}
}

// promised adds somebody who hears how it ends.
func (p *promise) promised(id string) {
	p.Wrote = without(p.Wrote, id)
	if !slices.Contains(p.Hear, id) {
		p.Hear = append(slices.Clone(p.Hear), id)
	}
}

// hearsLocked is whether x is one of those that hear of d.
func (r *Runtime) hearsLocked(d, x *desired) bool {
	is := func(id string) bool { return r.inPlaceOfLocked(id) == x.id }
	return is(d.promise.Gave) || slices.ContainsFunc(d.promise.Hear, is)
}

// knowsIt notes that Agenity has told whoever started d in another way that it does not run. for good it does not come back by itself.
func (r *Runtime) knowsIt(d *desired, forGood bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	d.promise.Since = time.Time{}
	if forGood {
		d.promise.Hear = without(d.promise.Hear, d.spec.startedBy)
		if d.promise.Gave == d.spec.startedBy {
			d.promise.Gave = ""
		}
	}
	_ = r.saveLocked(d)
}

// isEnded tells those who wait for an agent that somebody stopped it, but not whoever did.
func (r *Runtime) isEnded(d *desired, by Doer, how string) {
	if by == itDoes {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	who := by.Actor
	if IsPerson(who) {
		who = "The person"
	}
	c := r.saysOfLocked(d, r.waitLocked(d), fmt.Sprintf("%s %s. Nothing more comes of it.", who, how), nil, by.Actor)
	if d.promise = (promise{Ended: d.promise.Ended, News: d.promise.News}); r.desired[d.id] == d {
		c = append(c, d)
	}
	if len(c) > 0 {
		_ = r.changeLocked(changed{agents: c})
	}
}

// waitLocked are those that hear how the turn of d ended: whoever wrote to it, and when nobody did whoever started it or gave it a ticket.
func (r *Runtime) waitLocked(d *desired) []string {
	if len(d.promise.Hear) > 0 {
		return d.promise.Hear
	}
	return []string{d.promise.Gave}
}

// saysOfLocked puts something about d into the news of those who wait, and returns them. Those to whom it wrote know it from itself.
func (r *Runtime) saysOfLocked(d *desired, wait []string, says string, wrote []string, but string) (told []*desired) {
	for _, id := range wait {
		x := r.desired[r.inPlaceOfLocked(id)]
		if x == nil || x == d || !x.hearsOfLocked() || slices.Contains(wrote, id) || slices.Contains(wrote, x.id) || slices.Contains(told, x) || but != "" && x.spec.Name == but {
			continue
		}
		x.promise.hears(d.id, d.spec.Name+": "+says, time.Now())
		told = append(told, x)
	}
	return told
}

// ─── how it ended ────────────────────────────────────────────────

// TellsWhoWaits is for an Agenity that brings no agents back, until ctx ends. Else the loop that tells them to go on does it.
func (r *Runtime) TellsWhoWaits(ctx context.Context) {
	for ctx.Err() == nil {
		r.tellsWhoWaits(time.Now())
		select {
		case <-ctx.Done():
		case <-time.After(r.pace.apart):
		}
	}
}

// tellsWhoWaits is one look at all: who ended its turn, or does not begin, and who hears that.
func (r *Runtime) tellsWhoWaits(now time.Time) {
	r.mu.Lock()
	hooks := r.workHooks
	var ends []*desired
	for _, d := range r.desired {
		if r.howItIsLocked(d, now) != "" {
			ends = append(ends, d)
		}
	}
	r.mu.Unlock()
	for _, d := range ends {
		halt := r.haltNow(d)
		r.mu.Lock()
		first, _ := d.notInLocked()
		asks, name := first > 0 && halt == nil && !d.askedBoard.After(d.promise.Over), d.spec.Name
		if asks {
			d.askedBoard = now
		}
		r.mu.Unlock()
		if hooks.Tries != nil && hooks.Tries(name) {
			continue // what it waits for comes to it
		}
		if asks {
			r.asksWhetherIn(d)
		}
		r.mu.Lock()
		if how := r.howItIsLocked(d, now); how != "" && hooks.Once != nil {
			r.hasEndedLocked(d, how, halt, now)
		}
		r.mu.Unlock()
	}
	r.newsGoes(now, hooks)
}

const (
	hasEnded  = "ended"
	isDown    = "down"
	notBegun  = "not begun"
	waitsLate = 20 // times pace.calm: so long an agent waits for the news about those that work for it, and has time to begin with it
)

// howItIsLocked is what those who wait for d can hear about it now, "" when there is nothing.
func (r *Runtime) howItIsLocked(d *desired, now time.Time) string {
	p := &d.promise
	if !d.hearsOfLocked() || r.stopping || r.workHooks.Once == nil || len(p.Hear) == 0 && p.Gave == "" {
		return ""
	}
	if r.downLocked(d) == "" {
		d.downSince = time.Time{}
	} else if d.downSince.IsZero() {
		d.downSince = now
		return ""
	} else if now.Sub(d.downSince) > r.pace.calm { // a whole service that is told to stop ends its agents first
		return isDown
	}
	if d.stopped || d.begunLocked() || r.comesNextLocked(d, now) {
		return ""
	}
	if !p.Since.IsZero() {
		if now.Sub(p.Since) > r.pace.late && r.quietLockedWhy(d) == "" {
			return notBegun
		}
		return ""
	}
	if p.Over.IsZero() || now.Sub(p.Over) < r.pace.calm || p.News != nil || d.looked || r.toGoOnLocked(d) ||
		!r.hasNothingToDoLocked(d, now) || r.talksWithPersonLocked(d, now) {
		return ""
	}
	for _, o := range r.desired { // who waits for others is not done
		if o != d && r.hearsLocked(o, d) && r.atWorkLocked(o, now) {
			return ""
		}
	}
	return hasEnded
}

// toGoOnLocked is whether an agent is still told to go on after an end of Agenity. Where nobody comes back nobody tells it, see goesOn.
func (r *Runtime) toGoOnLocked(d *desired) bool { return d.work.Cut != nil && r.comeBack }

// atWorkLocked is whether an agent does something, or begins, or whoever waits for it is about to hear of it.
func (r *Runtime) atWorkLocked(d *desired, now time.Time) bool {
	if d.stopped || d.state == stateFailed {
		return false
	}
	return !d.work.Turn.IsZero() || !d.promise.Since.IsZero() || r.toGoOnLocked(d) || len(d.work.Unread) > 0 || d.promise.News != nil ||
		now.Sub(d.promise.Over) < waitsLate*r.pace.calm || d.begunLocked() || r.comesNextLocked(d, now)
}

// downLocked is why an agent does not run and does not come back by itself, "" for every other one.
func (r *Runtime) downLocked(d *desired) string {
	info := r.info[r.byName[d.spec.Name]]
	switch {
	case d.halt != nil: // a person reads that, and then it goes on
	case d.state == stateFailed:
		return cmp.Or(d.ended, "It does not run: "+sayLocked(d))
	case d.stopped && d.lastError == endedByItself:
		return "Its program has ended by itself."
	case d.state == stateRuns && info != nil && info.Exited && !info.onceMore && d.ended != "":
		return d.ended
	}
	return ""
}

// haltNow is why an agent gets no answer of its model now, nil when nothing of that is known.
func (r *Runtime) haltNow(d *desired) *Halt {
	r.mu.Lock()
	info, o, h := copyOf(r.info[r.byName[d.spec.Name]]), r.overLocked(d), d.halt
	r.mu.Unlock()
	if o != nil && h == nil {
		h = o.halt.Load()
	}
	if h != nil || info == nil {
		return h
	}
	return r.haltOf(d, r.stillHalted(info, r.claudeRuntimeExtras(info).halt))
}

// notInLocked are the tickets that d was given and has not handed in: the one of its conversation, and those that come after it.
func (d *desired) notInLocked() (first int, after []int) {
	if a := &d.about; a.Ticket.Number > 0 && !a.In && slices.Contains(d.tickets, a.Ticket) {
		for _, n := range a.Next {
			after = append(after, n.Ticket.Number)
		}
		return a.Ticket.Number, after
	}
	return 0, nil
}

// hasEndedLocked says it to those who wait, or to d itself when only a ticket is missing.
func (r *Runtime) hasEndedLocked(d *desired, how string, halt *Halt, now time.Time) {
	p := &d.promise
	wait, wrote := r.waitLocked(d), p.Wrote
	first, after := d.notInLocked()
	tickets := ""
	if first > 0 {
		tickets = fmt.Sprintf(" Ticket #%d is not handed in%s.", first, comeAfter(after))
	} else if d.about.Ticket.Number > 0 && !d.about.helps() {
		tickets = fmt.Sprintf(" Ticket #%d is handed in.", d.about.Ticket.Number)
	}
	words := ""
	if p.Words != "" {
		words = " Its last words: “" + p.Words + "”"
	}
	c := []*desired{d}
	switch {
	case how == isDown:
		c = append(c, r.saysOfLocked(d, wait, r.downLocked(d)+" It does not come back by itself."+tickets, nil, "")...)
		p.Gave, p.Hear, p.Wrote, p.Since, p.Over = "", nil, nil, time.Time{}, time.Time{}
	case how == notBegun:
		c = append(c, r.saysOfLocked(d, wait, r.notYetLocked(d)+" You hear it when its work is done.", nil, "")...)
		p.Since = time.Time{}
	case halt != nil:
		if halt.Kind == HaltLimit || now.Sub(p.Over) < r.pace.late { // it goes on by itself, or a person has read it and does something
			return
		}
		c = append(c, r.saysOfLocked(d, wait, "It stands still: "+whyHalted(halt)+"."+tickets, nil, "")...)
		p.Over = time.Time{} // and when it has gone on, they hear the end
	case !d.asked.IsZero():
		if !p.Waits.Equal(d.asked) {
			c = append(c, r.saysOfLocked(d, wait, "It has asked the person something, and waits for the answer. You hear it when it has gone on and is done."+tickets, wrote, "")...)
		}
		p.Waits, p.Over = d.asked, time.Time{}
	default:
		again := first > 0 && p.Asked == d.about.Ticket && p.Times == 1
		if again && p.Gave != "" {
			wait = []string{p.Gave}
		}
		says := "It has ended its turn and wrote you nothing." + tickets + words
		if again {
			wrote = nil
			says = fmt.Sprintf("It has ended its turn once more, and ticket #%d is still not handed in%s, although Agenity has told it that.", first, comeAfter(after)) + words
		}
		told := r.saysOfLocked(d, wait, says, wrote, "")
		c = append(c, told...)
		if gave := r.desired[r.inPlaceOfLocked(p.Gave)]; len(told) == 0 && first > 0 && p.Asked != d.about.Ticket {
			if p.Gave = cmp.Or(p.Gave, wait[0]); gave == nil {
				gave = r.desired[r.inPlaceOfLocked(p.Gave)]
			}
			p.hears(d.id, notInText(first, after, gave), now)
			p.Asked, p.Times = d.about.Ticket, 1
		} else {
			if again {
				p.Times = 2
			}
			if gave == nil || slices.Contains(told, gave) || slices.Contains(wrote, gave.id) {
				p.Gave = ""
			}
		}
		p.Hear, p.Wrote, p.Over, p.Words = nil, nil, time.Time{}, ""
	}
	_ = r.changeLocked(changed{agents: c})
}

// notYetLocked is how an agent stands that got work and has not begun.
func (r *Runtime) notYetLocked(d *desired) string {
	length := fmt.Sprintf("In %.0f minutes it has not begun. ", r.pace.late.Minutes())
	switch d.state {
	case stateRuns:
		if len(d.work.Unread) > 0 {
			return length + "It runs, and has not read what was written to it."
		}
		return length + "It runs and has nothing to do: write to it with what it is to begin."
	case stateWaiting:
		return length + "It does not run: " + sayLocked(d) + " Agenity starts it again by itself."
	}
	return length + "It is still starting."
}

// HandIn is how an agent hands a ticket in.
func HandIn(number int) string {
	return fmt.Sprintf("When it is done, commit it, push your branch and hand the ticket in: `agenity.write_ticket` with number %d and column uat. Until then nobody looks at it, and no other ticket comes to you.", number)
}

func notInText(first int, after []int, gave *desired) string {
	text := fmt.Sprintf("Ticket #%d is still in your hands%s. ", first, comeAfter(after)) + HandIn(first)
	if gave != nil {
		text += fmt.Sprintf(" When something is missing, say to %s what it is.", gave.spec.Name)
	}
	return text
}

func comeAfter(after []int) string {
	if len(after) == 0 {
		return ""
	}
	var all []string
	for _, n := range after {
		all = append(all, fmt.Sprintf("#%d", n))
	}
	if n := len(all) - 1; n > 0 {
		return ", and " + strings.Join(all[:n], ", ") + " and " + all[n] + " come after it"
	}
	return ", and " + all[0] + " comes after it"
}

// ─── it is told ──────────────────────────────────────────────────

// newsGoes brings each one its news, as soon as it can read a message.
func (r *Runtime) newsGoes(now time.Time, hooks WorkHooks) {
	type one struct {
		d              *desired
		name, id, text string
	}
	var all []one
	r.mu.Lock()
	for _, d := range r.desired {
		n, id := d.promise.News, r.byName[d.spec.Name]
		info, sess := r.info[id], r.sessions[id]
		if n == nil || hooks.Once == nil || r.stopping || now.Sub(n.At) < r.pace.calm || d.state != stateRuns || info == nil || info.Exited || sess == nil ||
			r.toGoOnLocked(d) || r.quietLockedWhy(d) != "" || d.begunLocked() || r.isDueLocked(d, now) {
			continue
		}
		if _, starting := answering.Load(sess); starting {
			continue
		}
		maybe := ""
		if is := *n; is.Goes > 0 { // an Agenity has ended since, or it did not get there
			maybe = drive.MaybeKnown
		} else {
			is.Goes = len(is.Of)
			if d.promise.News = &is; r.saveLocked(d) != nil {
				d.promise.News = n
				continue
			}
			n = &is
		}
		all = append(all, one{d, d.spec.Name, n.ID, maybe + newsText(d, n.Of[:n.Goes])})
	}
	r.mu.Unlock()
	var under sync.WaitGroup
	for _, o := range all {
		under.Go(func() {
			if err := hooks.Once(o.name, o.id, o.text); err != nil {
				log.Printf("[agenity-news] %s does not have it yet: %v", o.name, err)
				return
			}
			r.mu.Lock()
			defer r.mu.Unlock()
			n := o.d.promise.News
			if n == nil || n.ID != o.id {
				return
			}
			if o.d.promise.News, o.d.promise.Ended = nil, false; n.Goes < len(n.Of) {
				o.d.promise.News = &news{ID: uuid.NewString(), At: now, Of: slices.Clone(n.Of[n.Goes:])}
			}
			if !o.d.promise.Over.IsZero() {
				o.d.promise.Over = now.Add(waitsLate * r.pace.calm) // it goes on with that, and its work ends later
			}
			_ = r.saveLocked(o.d)
		})
	}
	under.Wait()
}

func newsText(d *desired, all []howEnded) string {
	var b strings.Builder
	if d.promise.Ended {
		b.WriteString("Agenity has ended your turn: you looked again and again, and nothing had changed. You hear by yourself when somebody is done.\n\n")
	}
	others := ""
	for _, e := range all {
		if e.Who == d.id {
			b.WriteString(e.Says + "\n")
		} else {
			others += "- " + e.Says + "\n"
		}
	}
	if others != "" {
		b.WriteString("This is how those stand who work for you:\n" + others + "\nYou can write to one of them (`agenity.send_to_session`), look at its ticket (`agenity.ticket`), or take it away (`agenity.stop_session`). Who has ended its turn does nothing more until somebody writes to it.\n")
	}
	return b.String()
}

// ─── who looks ───────────────────────────────────────────────────

// Look is what an agent finds that looks at another one.
type Look struct {
	Turn   string // of whoever looks: with another one it looks for the first time
	Mark   string // another one as soon as a turn of the other one began or ended, its tickets moved, or it wrote to whoever looks
	Begins int    // the other one begins a new conversation for this ticket
	Hears  bool   // whoever looks hears it when the other one is done
	Mine   bool   // it would without this look
}

// LooksAt is for whoever looks at an agent. With hear it is noted as one that hears how that one's work ends, when there is work.
func (r *Runtime) LooksAt(by Caller, name string, hear bool) (l Look, known bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	x, d := r.desired[by.ID], r.wantedLocked(name)
	if x == nil || d == nil || x == d || r.stopping {
		return l, false
	}
	l.Turn = x.work.Turn.Format(time.RFC3339Nano)
	if x.spec.itself {
		l.Turn = x.over.Format(time.RFC3339Nano)
	}
	a := &d.about
	l.Mark = fmt.Sprint(d.work.Turn, a.Ticket, a.In, len(a.Next), d.tickets, d.state, d.stopped, r.pausedLocked(d), d.asked, d.rests != nil, d.wroteTo[x.id])
	if d.begunLocked() {
		l.Begins = a.Ticket.Number
	} else if r.isDueLocked(d, time.Now()) {
		l.Begins = a.Next[0].Ticket.Number
	}
	if !x.hearsOfLocked() || !d.hearsOfLocked() {
		return l, true
	}
	l.Mine = r.hearsLocked(d, x)
	if n := x.promise.News; n != nil && slices.ContainsFunc(n.Of, func(e howEnded) bool { return e.Who == d.id }) {
		l.Hears = true
	} else if r.atWorkLocked(d, time.Now()) || !d.promise.Over.IsZero() || !d.asked.IsZero() || d.rests != nil {
		if l.Hears = true; hear {
			d.promise.promised(x.id)
			_ = r.saveLocked(d)
		}
	}
	return l, true
}

// StopsLooking ends the turn of an agent that looks at others again and again, as “Interrupt” on the page does, and says whether it did. turn is the
// one in which it looked. It does not while a person talks with that agent, and the next news says why.
func (r *Runtime) StopsLooking(by Caller, turn string) bool {
	r.mu.Lock()
	d := r.desired[by.ID]
	if d == nil || d.spec.itself || d.work.Turn.IsZero() || d.work.Turn.Format(time.RFC3339Nano) != turn || r.stopping || r.talksWithPersonLocked(d, time.Now()) {
		r.mu.Unlock()
		return false
	}
	name := d.spec.Name
	r.mu.Unlock()
	if err := r.Interrupt("", name); err != nil {
		log.Printf("[agenity-looks] %s looks on: %v", name, err)
		return false
	}
	sess, _ := r.Get(name)
	r.mu.Lock()
	defer r.mu.Unlock()
	if sess != nil {
		d.pressed = sess.LastOperatorWrite()
	}
	d.promise.Ended = true
	_ = r.saveLocked(d)
	return true
}

// MayStopLooking is whether StopsLooking would.
func (r *Runtime) MayStopLooking(by Caller) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	d := r.desired[by.ID]
	return d != nil && !d.spec.itself && !d.work.Turn.IsZero() && !r.talksWithPersonLocked(d, time.Now())
}
