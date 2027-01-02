package runtime

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/register"
)

// What only this Agenity sees of the work goes into the log of the project (docs/adr/0032) from
// here: that another agent goes on, that a subscription is used up, and the tokens of each ticket.
// What happens to the tickets themselves tells their Git server, see internal/board/scribe.go.
//
// The tokens come from two places and stand in the log in one form: those of a program that
// reaches its model through the daemon (model_gate.go), and those that Claude Code writes into its
// conversations. Of all others nobody knows them, and then the log does not say that there were none.

// books is what the log still has to get. mu guards it. Whoever holds Runtime.mu may take mu, and
// nobody the other way round.
type books struct {
	mu      sync.Mutex
	log     ledger.Log // nil while nobody keeps one
	began   time.Time
	at      map[string]worksAt // by the ID of the agent
	open    map[use]ledger.Tokens
	boxes   map[boxUse]ledger.Data // Tries, Seconds and How, see UsedBox, or Tries and Times, see readWhole
	tried   map[boxUse]string      // how the last one went that stands in the log
	reads   map[string]*wholeReads // by the ID of the agent
	waits   []unbooked
	written time.Time

	reading sync.Mutex           // held while conversations are read
	talks   map[string]*talkRead // by the conversation, and not by its file: that one moves with its agent
}

// worksAt is the ticket at which an agent works. Again: it was handed in before.
type worksAt struct {
	ticket int
	again  bool
}

// unbooked is an event of an agent whose project nobody can tell yet, because the built-in Git server starts.
type unbooked struct {
	of *desired
	is ledger.Event
}

const mostWaiting = 1000 // of a server that never stands

// use is for what tokens were used.
type use struct {
	agent           *desired
	ticket          int
	activity, model string
	account         string // the subscription that gives it, "" for none
}

const useEach = 10 * time.Minute // so often the log gets what was used meanwhile

// KeepLog says where the log is. Before that nothing is written down. It takes from the log at
// what the agents worked when the last Agenity ended.
func (r *Runtime) KeepLog(log ledger.Log) {
	b := &r.books
	b.mu.Lock()
	b.log, b.began, b.written = log, time.Now(), time.Now()
	b.at, b.open, b.talks = map[string]worksAt{}, map[use]ledger.Tokens{}, map[string]*talkRead{}
	b.mu.Unlock()
	r.mu.Lock()
	names := map[string]string{} // the ID by the name
	for id, d := range r.desired {
		names[d.spec.Name] = id
	}
	r.mu.Unlock()
	for _, repo := range r.TicketRepos() {
		events, err := log.Read(context.Background(), repo, time.Time{})
		if err != nil {
			fmt.Fprintf(os.Stderr, "[ledger] %s cannot be read: %v\n", repo, err)
			continue
		}
		tickets := ledger.Tickets(events)
		b.mu.Lock()
		for name, n := range ledger.Busy(events) {
			if id := names[name]; id != "" {
				b.at[id] = worksAt{n, tickets[n].Again}
			}
		}
		b.mu.Unlock()
	}
}

// TicketRepos are the repositories whose tickets the agents work with.
func (r *Runtime) TicketRepos() []string {
	r.mu.Lock()
	all := slices.Collect(maps.Values(r.desired))
	r.mu.Unlock()
	repos := map[string]bool{}
	for _, d := range all {
		repos[r.repoOf(d)] = true
	}
	delete(repos, "")
	return slices.Sorted(maps.Keys(repos))
}

func (r *Runtime) keepsLog() bool {
	r.books.mu.Lock()
	defer r.books.mu.Unlock()
	return r.books.log != nil
}

// logs adds events of our own to the log.
func (r *Runtime) logs(events ...ledger.Event) error {
	r.books.mu.Lock()
	log := r.books.log
	r.books.mu.Unlock()
	if log == nil {
		return nil
	}
	for i := range events {
		events[i].ID, events[i].From = cmp.Or(events[i].ID, ledger.NewID()), ledger.Own
		if events[i].At.IsZero() {
			events[i].At = time.Now()
		}
	}
	events = slices.DeleteFunc(events, func(e ledger.Event) bool { return e.Project == "" }) // it works in no repository
	if len(events) == 0 {
		return nil
	}
	ctx, end := context.WithTimeout(context.Background(), 10*time.Second)
	defer end()
	err := log.Append(ctx, events...)
	if err != nil {
		fmt.Fprintf(os.Stderr, "[ledger] not written: %v\n", err)
	}
	return err
}

// logsOf adds events of the project of an agent. While nobody can tell which one that is they wait, with the time
// at which they happened.
func (r *Runtime) logsOf(d *desired, events ...ledger.Event) {
	repo, err := r.whichRepo(d)
	if err != nil {
		b := &r.books
		b.mu.Lock()
		defer b.mu.Unlock()
		for _, e := range events {
			if e.At = cmp.Or(e.At, time.Now()); b.log != nil && len(b.waits) < mostWaiting {
				b.waits = append(b.waits, unbooked{d, e})
			}
		}
		return
	}
	for i := range events {
		events[i].Project = repo
	}
	_ = r.logs(events...)
}

// logsWaiting is logsOf once more for those that wait.
func (r *Runtime) logsWaiting() {
	b := &r.books
	b.mu.Lock()
	all := b.waits
	b.waits = nil
	b.mu.Unlock()
	for _, one := range all {
		r.logsOf(one.of, one.is)
	}
}

// By is an agent as the log names it.
func (r *Runtime) By(name string) ledger.By {
	r.mu.Lock()
	defer r.mu.Unlock()
	if d := r.wantedLocked(name); d != nil {
		return byOf(d)
	}
	return ledger.By{Agent: name}
}

// StepWent writes into the log of the project what became of a run of a step with a key (docs/adr/0059). by is the
// name of an agent, "" for a person.
func (r *Runtime) StepWent(repo string, ticket int, by string, kind ledger.Kind, run, how string) {
	e := ledger.Event{Project: repo, Ticket: ticket, By: ledger.By{Person: true}, Kind: kind, Data: ledger.Data{Run: run, How: how}}
	if by != "" {
		e.By = r.By(by)
	}
	if err := r.logs(e); err != nil {
		fmt.Fprintf(os.Stderr, "runtime: what became of the step %s does not stand in the log: %v\n", run, err)
	}
}

func byOf(d *desired) ledger.By {
	return ledger.By{Agent: d.spec.Name, ID: d.id, Model: cmp.Or(d.runsOn, d.spec.StatSheet.ModelTier), Role: d.role()}
}

// ─── who goes on ─────────────────────────────────────────────────

// reason is why an agent hands over to the one that a person chose, nil for the next one with room. An
// agent that only moves goes on itself: nobody hands anything over, and there is no reason.
func reason(to *wanted) string {
	if to.moves() {
		return ""
	}
	if to != nil {
		return ledger.Chosen
	}
	return ledger.Limit
}

// handsOver notes that now goes on in the place of was, under the same name. Without a reason the log says
// nothing of it, and what it works at goes along.
func (r *Runtime) handsOver(was, now *desired, why string) {
	r.pasts.goesOn(was.id, now.id)
	if !r.keepsLog() {
		return
	}
	r.hearsUse(was) // the one before it used these tokens
	r.mu.Lock()
	by, to, numbers := byOf(was), byOf(now), []int{0}
	if len(now.tickets) > 0 {
		numbers = nil
		for _, t := range now.tickets {
			numbers = append(numbers, t.Number)
		}
	}
	b := &r.books
	b.mu.Lock()
	if at, is := b.at[was.id]; is {
		b.at[now.id] = at
		delete(b.at, was.id)
	}
	b.mu.Unlock()
	r.mu.Unlock()
	if why == "" {
		return
	}
	by.Agent = to.Agent // the last lead has another name by now
	var events []ledger.Event
	for _, n := range numbers {
		events = append(events, ledger.Event{Ticket: n, By: by, Kind: ledger.WorkHandedOver, Data: ledger.Data{To: to.Agent, ToModel: to.Model, Why: why}})
	}
	r.logsOf(now, events...)
}

// worksWithout are the agents that work at a ticket which they do not have, as a lead does that has
// begun with it and now gives it away.
func (r *Runtime) worksWithout(t Ticket) (all []*desired) {
	r.mu.Lock()
	b := &r.books
	b.mu.Lock()
	for id, at := range b.at {
		if d := r.desired[id]; d != nil && at.ticket == t.Number && !slices.Contains(d.tickets, t) {
			all = append(all, d)
		}
	}
	b.mu.Unlock()
	r.mu.Unlock()
	return slices.DeleteFunc(all, func(d *desired) bool { return r.repoOf(d) != t.Repo })
}

// givenLocked is what the log gets when a ticket changes hands: was had it, and beside worked at it
// without that. The caller holds mu.
func (r *Runtime) givenLocked(t Ticket, was []*desired, now *desired, beside []*desired) (events []ledger.Event) {
	b := &r.books
	b.mu.Lock()
	for _, d := range append(slices.Clone(was), now) {
		if d == now && d.about.waitsFor(t) { // it goes on with the one that it has, see anew.go
			continue
		}
		if at := b.at[d.id]; at.ticket == t.Number || d == now && (at.again || at.ticket == 0) { // it begins with this one
			delete(b.at, d.id)
		}
	}
	for _, d := range beside {
		if d == now {
			continue
		}
		delete(b.at, d.id)
		for u, used := range b.open { // to give work away is planning
			if u.agent == d && u.ticket == t.Number {
				delete(b.open, u)
				u.ticket, u.activity = 0, ledger.Planning
				sum := b.open[u]
				b.open[u] = ledger.Tokens{Calls: sum.Calls + used.Calls, In: sum.In + used.In, Cached: sum.Cached + used.Cached, Out: sum.Out + used.Out}
			}
		}
	}
	b.mu.Unlock()
	to := byOf(now)
	for _, d := range was {
		events = append(events, ledger.Event{Project: t.Repo, Ticket: t.Number, By: byOf(d), Kind: ledger.WorkHandedOver, Data: ledger.Data{To: to.Agent, ToModel: to.Model, Why: ledger.Given}})
	}
	return events
}

// Checked notes how the round of a push ended (docs/adr/0030). step is the one that failed, empty
// when it is green. ticket is 0 when the push belongs to none. walked says that the running program was used as its user does.
func (r *Runtime) Checked(name, repo string, ticket int, commit, step string, walked bool) {
	e := ledger.Event{Project: repo, Ticket: ticket, By: r.By(name), Kind: ledger.RoundGreen}
	if ledger.IsCommit(commit) {
		e.Data.Commit = commit
	}
	if step != "" {
		e.Kind, e.Data.How = ledger.RoundRed, strings.ReplaceAll(step, " ", "_") // the log takes single words
	}
	if walked {
		e.Data.Why = ledger.Walked
	}
	if ticket > 0 {
		r.booksAt(ticket, name)
	}
	_ = r.logs(e)
}

// booksAt writes down what was used at a ticket until now: what is used after a red round counts otherwise (docs/adr/0081), and the
// log has it every ten minutes only. name is who has pushed.
func (r *Runtime) booksAt(ticket int, name string) {
	r.mu.Lock()
	all := map[*desired]bool{}
	if d := r.wantedLocked(name); d != nil {
		all[d] = true
	}
	b := &r.books
	b.mu.Lock()
	for id, at := range b.at {
		if d := r.desired[id]; d != nil && at.ticket == ticket {
			all[d] = true
		}
	}
	for u := range b.open {
		if u.ticket == ticket {
			all[u.agent] = true
		}
	}
	b.mu.Unlock()
	r.mu.Unlock()
	for d := range all {
		r.hearsUse(d)
		r.bookUse(d)
	}
}

// PutThere notes that Agenity itself has made a ticket, for which nobody asked. how is "", or ledger.Automated. It can be
// said again: it stands there once.
func (r *Runtime) PutThere(repo string, ticket int, how string) {
	_ = r.logs(ledger.Event{ID: ledger.ServerID(repo, ledger.TicketOwn, ticket), Project: repo, Ticket: ticket, Kind: ledger.TicketOwn, Data: ledger.Data{How: how}})
}

// Measured notes what was counted of a commit (docs/adr/0046). It can be said again: the same stands there once.
func (r *Runtime) Measured(repo string, all []ledger.Measure) {
	var events []ledger.Event
	for _, one := range all {
		events = append(events, one.Event(repo))
	}
	_ = r.logs(events...)
}

// limit notes that agents wait for their subscription, or go on after that.
func (r *Runtime) limit(kind ledger.Kind, agents []*desired) {
	if !r.keepsLog() {
		return
	}
	for _, d := range agents {
		e := ledger.Event{Kind: kind}
		r.mu.Lock()
		e.By = byOf(d)
		if kind == ledger.LimitReached && d.rests != nil {
			e.Data.Until = d.rests.UTC()
		}
		r.mu.Unlock()
		r.logsOf(d, e)
	}
}

// ─── tokens ──────────────────────────────────────────────────────

// atLocked is at what an agent works. Everybody who wants to know it asks here. What somebody has said of it counts first. When nobody has, or when
// that ticket is closed, it follows from the tickets that it has, and said is false: the one of its conversation, or the next one, also when it goes
// right on with that before its new conversation begins (docs/adr/0071). The caller holds Runtime.mu and b.mu.
func (b *books) atLocked(d *desired) (at worksAt, said bool) {
	at, said = b.at[d.id]
	switch a := &d.about; {
	case at.ticket != 0:
	case !said && a.helps():
		at.ticket = a.Ticket.Number
	case !said:
		at.ticket = d.worksNowAt().Number
	case !a.In && slices.Contains(d.tickets, a.Ticket):
		at.ticket, said = a.Ticket.Number, false
	case a.nextOwn() > 0:
		at.ticket, said = a.nextOwn(), false
	}
	return at, said
}

// beginsWith forgets at what an agent has worked: from now on it is at the ticket that it begins with. The caller holds mu.
func (b *books) beginsWith(d *desired, n nextOne) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if delete(b.at, d.id); n.Said != "" {
		b.at[d.id] = worksAt{n.Ticket.Number, true}
	}
}

// WorksAt notes that an agent works at a ticket from now on. again: it was handed in before. At one that waits for a new
// conversation it does not work before that, unless it is the next one and the one before is handed in.
func (r *Runtime) WorksAt(name string, ticket int, again bool) {
	r.goesTo(name, func(d *desired, at worksAt, _ bool) (worksAt, bool) {
		a := &d.about
		waits := slices.ContainsFunc(a.Next, func(n nextOne) bool { return n.Ticket.Number == ticket })
		return worksAt{ticket, again}, !waits || a.In && a.nextOwn() == ticket
	})
}

// HandedIn notes that an agent calls its ticket done. What it does there after this repairs that.
// over: the ticket is closed, and what the agent does then belongs to the next one that it has, or to none.
func (r *Runtime) HandedIn(name string, ticket int, over bool) {
	d := r.goesTo(name, func(d *desired, at worksAt, said bool) (worksAt, bool) {
		t, has := d.numbered(ticket)
		waited := !over && has && d.about.In && d.about.waitsFor(t)     // it has gone right on with that one, and nobody has said so
		if at.ticket != ticket && (said || at.ticket != 0) && !waited { // it is at another one by now
			return at, false
		}
		if over {
			return worksAt{}, true
		}
		return worksAt{ticket, true}, true
	})
	if d != nil {
		r.bookUse(d)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if d := r.wantedLocked(name); d != nil {
		if t, has := d.numbered(ticket); has {
			r.isInLocked(d, t)
		}
	}
}

// goesTo changes at what an agent works, and returns it, nil when nothing changed. to gets what atLocked says.
func (r *Runtime) goesTo(name string, to func(d *desired, at worksAt, said bool) (worksAt, bool)) *desired {
	r.mu.Lock()
	d := r.wantedLocked(name)
	r.mu.Unlock()
	if d == nil {
		return nil
	}
	r.hearsUse(d) // until now it worked at what it worked at
	b := &r.books
	r.mu.Lock()
	defer r.mu.Unlock()
	b.mu.Lock()
	defer b.mu.Unlock()
	is, said := b.atLocked(d)
	at, new := to(d, is, said)
	if b.log == nil || !new {
		return nil
	}
	b.at[d.id] = at
	return d
}

// usesLocked counts what an agent has used just now. The caller holds mu.
func (r *Runtime) usesLocked(d *desired, model string, more ledger.Tokens) {
	if s := d.spec.seat; s != nil { // whoever has asked it books that
		s.mu.Lock()
		defer s.mu.Unlock()
		s.used = ledger.Tokens{Calls: s.used.Calls + more.Calls, In: s.used.In + more.In, Cached: s.used.Cached + more.Cached, Out: s.used.Out + more.Out}
		return
	}
	is, _ := r.standingLocked(d.spec.Name)
	b := &r.books
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.log == nil || d.spec.itself {
		return
	}
	d.about.Used = d.about.Used.Plus(more)
	at, said := b.atLocked(d)
	what := ledger.Build
	only := func(role string) bool { return len(is.Carries) == 1 && is.Carries[0] == role }
	switch {
	case !said && (d.about.Reads || is.Is(RoleMemberReviewer) || only("code-reviewer")):
		what = ledger.Review
	case !said && (d.about.Test || is.Is(RoleMemberTester) || only("qa-engineer")):
		what = ledger.Proving
	case at.ticket == 0:
		what = ledger.Planning
	case at.again:
		what = ledger.Rework
	}
	u := use{d, at.ticket, what, model, d.spec.storedAccount()}
	if !ledger.IsAccount(u.account) { // the tokens count all the same, and all others that are written with them
		u.account = ""
	}
	sum := b.open[u]
	b.open[u] = ledger.Tokens{Calls: sum.Calls + more.Calls, In: sum.In + more.In, Cached: sum.Cached + more.Cached, Out: sum.Out + more.Out}
	r.pasts.uses(d.id, more.In+more.Out)
}

// bookUse writes into the log what an agent has used, nil for all of them.
func (r *Runtime) bookUse(of *desired) {
	r.bookBoxes(of)
	b := &r.books
	b.mu.Lock()
	open := map[use]ledger.Tokens{}
	for u, t := range b.open {
		if of == nil || u.agent == of {
			open[u] = t
			delete(b.open, u)
		}
	}
	if of == nil {
		b.written = time.Now()
	}
	b.mu.Unlock()
	if len(open) == 0 {
		return
	}
	var events []ledger.Event
	left := map[use]ledger.Tokens{}
	for u, t := range open {
		repo, err := r.whichRepo(u.agent)
		if err != nil {
			left[u] = t
			continue
		}
		r.mu.Lock()
		by := byOf(u.agent)
		r.mu.Unlock()
		if u.model != by.Model {
			by.Model, by.Role = u.model, ""
		}
		events = append(events, ledger.Event{Project: repo, Ticket: u.ticket, By: by, Kind: ledger.TokensUsed,
			Data: ledger.Data{Activity: u.activity, Calls: t.Calls, In: t.In, Cached: t.Cached, Out: t.Out, Account: u.account}})
	}
	if r.logs(events...) != nil {
		left = open
	}
	b.mu.Lock() // the next time
	defer b.mu.Unlock()
	for u, t := range left {
		sum := b.open[u]
		b.open[u] = ledger.Tokens{Calls: sum.Calls + t.Calls, In: sum.In + t.In, Cached: sum.Cached + t.Cached, Out: sum.Out + t.Out}
	}
}

// FollowUse counts and writes until ctx ends.
func (r *Runtime) FollowUse(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Minute):
		}
		r.hearAll()
		r.logsWaiting()
		r.books.mu.Lock()
		due := time.Since(r.books.written) >= useEach
		r.books.mu.Unlock()
		if due {
			r.bookUse(nil)
		}
	}
}

// BookUse writes all of it now, for the end of the daemon.
func (r *Runtime) BookUse() {
	r.hearAll()
	r.logsWaiting()
	r.bookUse(nil)
	r.keepsAllPasts()
	r.bookUse(nil) // what the records elsewhere still had
}

// hearsTurn counts what the turn has used that ends now.
func (r *Runtime) hearsTurn(by Caller) {
	r.mu.Lock()
	d := r.desired[by.ID]
	far := d != nil && d.far != nil // FollowSteps reads it in a moment, and its hook does not wait for that
	r.mu.Unlock()
	if d != nil && !far {
		r.hearsUse(d)
	}
}

// hearsLast counts what an agent has used that is about to be stopped.
func (r *Runtime) hearsLast(name string) {
	r.mu.Lock()
	d := r.wantedLocked(name)
	r.mu.Unlock()
	if d != nil {
		r.hearsUse(d)
		r.lastSteps(d)
	}
}

func (r *Runtime) hearAll() {
	r.mu.Lock()
	all := slices.Collect(maps.Values(r.desired))
	all = slices.DeleteFunc(all, func(d *desired) bool { return d.far != nil }) // those FollowSteps reads
	r.mu.Unlock()
	for _, d := range all {
		r.hearsUse(d)
	}
}

// ─── what Claude Code writes down ────────────────────────────────

// talkRead is how far a file with a conversation was read. Claude Code writes a line for each part
// of an answer, and in each of them what all of the answer has used until then.
type talkRead struct {
	at     int64
	answer string // the ID of the last one
	had    ledger.Tokens
}

// mostOfUse is how much of a file is read when it is seen for the first time: what is older than
// this Agenity was counted by the one before.
const mostOfUse = 8 << 20

// hearsUse counts what a claude-code has used since the last time. The agents that it starts
// inside of itself have files of their own beside its conversation. What one elsewhere has used stands in the record that its
// steps come from, see usesThere: those of the agents inside of it are not among them. Of one whose conversation nobody
// can tell from others in its folder, nobody knows it.
func (r *Runtime) hearsUse(d *desired) {
	if !r.keepsLog() {
		return
	}
	b := &r.books
	r.mu.Lock()
	info := r.info[r.byName[d.spec.Name]]
	if d.far != nil {
		r.mu.Unlock()
		r.lastSteps(d)
		return
	}
	if info == nil || info.AgentID != d.id || !register.IsClaude(info.AgentSlug) || info.Where != "" || info.ClaudeUUID == "" || d.spec.itself && d.spec.seat == nil {
		r.mu.Unlock()
		return
	}
	is := *info
	r.mu.Unlock()
	path := r.talkOf(&is)
	if path == "" {
		return
	}
	in, talk := filepath.Split(path)
	files := []string{talk}
	inside := filepath.Join(strings.TrimSuffix(talk, ".jsonl"), "subagents")
	more, _ := r.ReadDir(filepath.Join(in, inside))
	for _, f := range more {
		if strings.HasSuffix(f.Name(), ".jsonl") {
			files = append(files, filepath.Join(inside, f.Name()))
		}
	}
	b.reading.Lock()
	defer b.reading.Unlock()
	for i, file := range files {
		all, whole := r.readUse(in, file)
		for model, used := range all {
			r.mu.Lock()
			r.usesLocked(d, model, used)
			r.mu.Unlock()
		}
		if i == 0 { // the agent itself, also when it has begun a new conversation
			file = ""
		}
		r.readWhole(d, file, whole)
	}
}

// readUse returns what the new lines of a conversation in a folder say, by the model, and the files that they read whole. A line
// that is not whole yet is read the next time. The caller holds books.reading.
func (r *Runtime) readUse(in, name string) (used map[string]ledger.Tokens, whole []string) {
	f, err := r.Open(filepath.Join(in, name))
	if err != nil {
		return nil, nil
	}
	defer f.Close()
	is, err := f.Stat()
	if err != nil {
		return nil, nil
	}
	talk := r.books.talks[name]
	if talk == nil {
		talk = &talkRead{at: max(0, is.Size()-mostOfUse)}
		r.books.talks[name] = talk
	}
	if is.Size() < talk.at {
		talk.at = 0
	}
	if is.Size() == talk.at {
		return nil, nil
	}
	if _, err := f.Seek(talk.at, io.SeekStart); err != nil {
		return nil, nil
	}
	used = map[string]ledger.Tokens{}
	lines := bufio.NewReaderSize(io.LimitReader(f, mostOfATalk), 1<<20)
	for {
		line, err := lines.ReadBytes('\n')
		if err != nil {
			return used, whole
		}
		talk.at += int64(len(line))
		whole = append(whole, talk.hears(line, r.books.began, used)...)
	}
}

// hears adds to used what a line says, by the model, and returns the files that it reads from the first line to the last. What was
// before since somebody else has counted.
func (talk *talkRead) hears(line []byte, since time.Time, used map[string]ledger.Tokens) (whole []string) {
	if !bytes.Contains(line, []byte(`"usage"`)) {
		return nil
	}
	var says struct {
		Timestamp time.Time `json:"timestamp"`
		Message   struct {
			ID    string `json:"id"`
			Model string `json:"model"`
			Usage *struct {
				In      int64 `json:"input_tokens"`
				Written int64 `json:"cache_creation_input_tokens"`
				Cached  int64 `json:"cache_read_input_tokens"`
				Out     int64 `json:"output_tokens"`
			} `json:"usage"`
			Content json.RawMessage `json:"content"`
		} `json:"message"`
	}
	m := &says.Message
	if json.Unmarshal(line, &says) != nil || m.Usage == nil || m.Model == "" || m.Model == "<synthetic>" || says.Timestamp.Before(since) {
		return nil
	}
	if bytes.Contains(m.Content, []byte(`"Read"`)) {
		var parts []struct {
			Type  string `json:"type"`
			Name  string `json:"name"`
			Input struct {
				File   string          `json:"file_path"`
				Offset json.RawMessage `json:"offset"`
				Limit  json.RawMessage `json:"limit"`
				Pages  json.RawMessage `json:"pages"`
			} `json:"input"`
		}
		_ = json.Unmarshal(m.Content, &parts) // then it is not known, and the tokens count all the same
		for _, p := range parts {
			if p.Type == "tool_use" && p.Name == "Read" && p.Input.File != "" && p.Input.Offset == nil && p.Input.Limit == nil && p.Input.Pages == nil {
				whole = append(whole, p.Input.File)
			}
		}
	}
	if m.ID == "" || m.ID != talk.answer {
		talk.answer, talk.had = m.ID, ledger.Tokens{}
	}
	now := ledger.Tokens{Calls: 1, In: m.Usage.In + m.Usage.Written + m.Usage.Cached, Cached: m.Usage.Cached, Out: m.Usage.Out}
	sum := used[m.Model]
	used[m.Model] = ledger.Tokens{Calls: sum.Calls + max(0, now.Calls-talk.had.Calls), In: sum.In + max(0, now.In-talk.had.In),
		Cached: sum.Cached + max(0, now.Cached-talk.had.Cached), Out: sum.Out + max(0, now.Out-talk.had.Out)}
	talk.had = ledger.Tokens{Calls: 1, In: max(now.In, talk.had.In), Cached: max(now.Cached, talk.had.Cached), Out: max(now.Out, talk.had.Out)}
	return whole
}

// usesThere counts what the new lines in the record of a Claude Code elsewhere say. Each of them counts once, by its place in the
// conversation, however often a part is read. What is older than its program there was counted where that was before.
func (r *Runtime) usesThere(d *desired, far *farRun, path string, part aPart) {
	b := &r.books
	if !r.keepsLog() {
		return
	}
	r.mu.Lock()
	since := far.began
	r.mu.Unlock()
	if since.Before(b.began) {
		since = b.began
	}
	b.reading.Lock()
	defer b.reading.Unlock()
	name := filepath.Base(path) // as readUse calls it, so a conversation that has moved goes on where it was
	talk := b.talks[name]
	if talk == nil {
		talk = &talkRead{}
		b.talks[name] = talk
	}
	if part.from+int64(len(part.bytes)) < talk.at { // as readUse: it is another file than the one that was read
		talk.at = 0
	}
	used, whole := map[string]ledger.Tokens{}, []string(nil)
	for at, rest := part.from, part.bytes; ; {
		end := bytes.IndexByte(rest, '\n') + 1
		if end == 0 {
			break
		}
		if at >= talk.at {
			talk.at = at + int64(end)
			whole = append(whole, talk.hears(rest[:end], since.Add(part.ahead), used)...)
		}
		at, rest = at+int64(end), rest[end:]
	}
	r.mu.Lock()
	for model, more := range used {
		r.usesLocked(d, model, more)
	}
	r.mu.Unlock()
	r.readWhole(d, "", whole)
}
