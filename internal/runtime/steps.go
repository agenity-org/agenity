package runtime

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"reflect"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/agenity-org/agenity/internal/a2a"
	"github.com/agenity-org/agenity/internal/drive"
	"github.com/agenity-org/agenity/internal/history"
	"github.com/agenity-org/agenity/internal/persistence"
	"github.com/agenity-org/agenity/internal/register"
	"github.com/agenity-org/agenity/internal/rights"
)

// What the agents do is followed here, and stays after their end (docs/adr/0069).
//
// Whatever an agent runs on, its steps are read from the record that is there already: the conversation that Claude Code
// writes, or the one that Agenity keeps of a program that it talks with. A program that has neither is silent, and the page
// says so. While somebody looks, the records are read each second, and else each minute. An agent that is in the list of the
// wanted ones no more has ended, whichever way that came about.

// pasts are the agents whose steps are followed. Whoever holds Runtime.mu may take mu, and nobody the other way round.
type pasts struct {
	mu     sync.Mutex
	book   *history.Book     // nil while nobody keeps one
	all    map[string]*past  // by the ID of the agent
	tokens map[string]int64  // that are not yet in Past.Tokens, by the same
	next   map[string]string // who goes on with the work of an agent, both by their IDs
	last   map[string]Place  // by the name: where it was, for what is written down of it later
	news   chan struct{}     // closed when an agent has done something, or has ended
	looks  int               // so many look now
	wake   chan struct{}
	todo   []func(context.Context) // what is to be written into the records, in this order
	writes chan struct{}           // closed when all of that is written, nil while nothing is
}

// past is one of them.
type past struct {
	reading sync.Mutex // one reads its record at a time. Whoever has it may take mu
	mark    readTo
	facts   time.Time // when they were looked up
	acted   time.Time // what its program had said last when its record was read, of one that is elsewhere
	failed  string    // why its record cannot be read, as it was said last

	mu   sync.Mutex // whoever has it takes no other one
	is   history.Past
	talk *history.Talk
	kept time.Time // when it was written, and
	dirt bool      // it is another one since
}

// readTo is how far a record was read.
type readTo struct {
	File string `json:"file,omitempty"`
	At   int64  `json:"at,omitempty"`
	Talk string `json:"talk,omitempty"` // a conversation that Agenity keeps
	N    int64  `json:"n,omitempty"`
}

const (
	looksWatched = time.Second
	looksAlone   = time.Minute
	factsEach    = 10 * time.Second
	keepsEach    = time.Minute // so often the steps are written while it works
)

// KeepHistory says where the past of the agents is kept. Before that nothing is. Those that were at work when the last Agenity
// ended go on where they were.
func (r *Runtime) KeepHistory(book history.Book) error {
	h := &r.pasts
	h.mu.Lock()
	h.all, h.tokens, h.next, h.last = map[string]*past{}, map[string]int64{}, map[string]string{}, map[string]Place{}
	h.news, h.wake = make(chan struct{}), make(chan struct{}, 1)
	h.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	found := map[string]*past{}
	for before := ""; ; {
		all, next, err := book.Find(ctx, history.Ask{Working: true, Before: before, Limit: 200})
		if err != nil {
			return err
		}
		for _, is := range all {
			p := &past{kept: time.Now()}
			one, talk, err := book.One(ctx, is.ID, &p.mark)
			if err != nil {
				fmt.Fprintf(os.Stderr, "[history] the steps of %s: %v\n", is.Name, err)
				continue
			}
			if one != nil {
				p.is, p.talk = *one, talk
				found[is.ID] = p
			}
		}
		if before = next; next == "" {
			break
		}
	}
	h.mu.Lock()
	h.all, h.book = found, &book
	h.mu.Unlock()
	return nil
}

// Book is where the past is kept, nil when it is not.
func (r *Runtime) Book() *history.Book {
	r.pasts.mu.Lock()
	defer r.pasts.mu.Unlock()
	return r.pasts.book
}

// FollowSteps does that until ctx ends. Without the list of the wanted agents nobody may call it: all would look as if they had
// ended.
func (r *Runtime) FollowSteps(ctx context.Context) {
	h := &r.pasts
	for h.wake != nil {
		h.mu.Lock()
		wait := looksAlone
		if h.looks > 0 {
			wait = looksWatched
		}
		h.mu.Unlock()
		r.looksAtAll(ctx)
		select {
		case <-ctx.Done():
			return
		case <-h.wake:
		case <-time.After(wait):
		}
	}
}

// looksAtAll reads what all of them have done since the last time.
func (r *Runtime) looksAtAll(ctx context.Context) {
	h := &r.pasts
	r.mu.Lock()
	here := map[string]*desired{}
	for id, d := range r.desired {
		if id != itselfID && d.spec.seat == nil && !d.spec.itself {
			here[id] = d
		}
	}
	runs := map[string]bool{}
	for _, info := range r.info {
		runs[info.AgentID] = true
	}
	r.mu.Unlock()
	h.mu.Lock()
	if h.book == nil {
		h.mu.Unlock()
		return
	}
	for id := range here {
		if h.all[id] == nil && runs[id] { // one that never ran did nothing
			h.all[id] = &past{talk: &history.Talk{}}
		}
	}
	all := maps.Clone(h.all)
	h.mu.Unlock()
	for id, p := range all {
		if !p.reading.TryLock() {
			continue
		}
		d := here[id]
		if d == nil {
			r.hasEnded(ctx, id, p)
			p.reading.Unlock()
			continue
		}
		r.mu.Lock()
		far := d.far != nil
		r.mu.Unlock()
		if !far {
			r.looksAt(ctx, d, p, false)
			p.reading.Unlock()
			continue
		}
		go func() { // the line there can be slow, and nobody else waits for it
			defer p.reading.Unlock()
			r.looksAt(ctx, d, p, false)
		}()
	}
}

// movedOn is when an agent went to the projects that it is in now, the zero time when it began in them. A new agent of the name
// can have the time from the one before.
func (d *desired) movedOn() time.Time {
	if at := d.moved.Truncate(time.Millisecond); at.After(d.created) { // the lines of a record have no more than that
		return at
	}
	return time.Time{}
}

// wasElsewhere says whether what is kept in p begins before an agent came to where it is now. The caller holds p.reading.
func (p *past) wasElsewhere(moved time.Time) bool {
	if p.is.ID == "" {
		return moved.After(p.talk.Begins)
	}
	return moved.After(p.is.Began)
}

const partsWithin = 10 * time.Minute // so long a record that cannot be read now is waited for

// partsWhenMoved lets the past of an agent end where it went to another project, and a new one begin. Whoever reads in the new
// one does not read what it did in the one before, and the other way round (docs/adr/0062). It goes by the times in its record,
// so nothing is lost when Agenity was not there meanwhile. The caller holds p.reading. It is false when that has to be tried again.
func (r *Runtime) partsWhenMoved(ctx context.Context, d *desired, p *past) bool {
	r.mu.Lock()
	moved, private := d.movedOn(), d.private()
	r.mu.Unlock()
	if !p.wasElsewhere(moved) {
		return true
	}
	before := &past{mark: p.mark, is: p.is, talk: p.talk.Until(moved)}
	_, err := r.readsRecord(ctx, d, before, true)
	if r.pastFails(p, err); p.failed != "" && time.Since(moved) < partsWithin {
		return false
	}
	now, next := before.talk.Anew(moved), history.Past{}
	h := &r.pasts
	h.mu.Lock()
	more := h.tokens[d.id]
	h.mu.Unlock()
	before.talk.Ends()
	before.is.Tokens += more
	if p.is.ID != "" && (before.talk.Last > 0 || before.is.Tokens > 0) {
		before.is.ID = fmt.Sprintf("%s.%d", d.id, moved.UnixMilli()) // the same when it is tried again
		before.is.Ended, before.is.How, before.is.Next, before.is.Private = moved.UTC(), history.Moved, d.id, private
		if !r.keepsPast(ctx, before) {
			return false
		}
		next.From = before.is.ID
	}
	h.mu.Lock()
	h.tokens[d.id] -= more
	h.mu.Unlock()
	p.mu.Lock() // it reads on from where it was, and leaves out what was before
	p.is, p.talk, p.kept, p.facts = next, now, time.Time{}, time.Time{}
	p.mu.Unlock()
	return true
}

// looksAt reads what one has done, and writes it down. The caller holds p.reading.
func (r *Runtime) looksAt(ctx context.Context, d *desired, p *past, now bool) {
	if !r.partsWhenMoved(ctx, d, p) {
		return
	}
	changed := false
	if now || time.Since(p.facts) >= factsEach {
		p.facts = time.Now()
		changed = r.factsOf(d, p)
	}
	did, err := r.readsRecord(ctx, d, p, now)
	r.pastFails(p, err)
	h := &r.pasts
	r.mu.Lock()
	h.isOnlyFor(d)
	r.mu.Unlock()
	h.mu.Lock()
	more := h.tokens[d.id]
	delete(h.tokens, d.id)
	h.mu.Unlock()
	p.mu.Lock()
	p.is.Tokens += more
	if silent := !register.IsClaude(p.is.Program) && p.mark.Talk == ""; silent != p.is.Silent {
		p.is.Silent, changed = silent, true
	}
	p.dirt = p.dirt || changed || did || more > 0
	due := p.dirt && (now || time.Since(p.kept) >= keepsEach)
	p.mu.Unlock()
	if due {
		r.keepsPast(ctx, p)
	}
	if changed || did {
		h.tellsNews()
	}
}

// private is who alone reads what an agent says from now on, as in history.Past. The caller holds Runtime.mu.
func (d *desired) private() string {
	if d.only == nil {
		return ""
	}
	return a2a.OnlyFor(*d.only)
}

// isOnlyFor gives the past of an agent the mark that it has now (only.go). It is there before the agent has the words, so none of
// them is written down without it. The caller holds Runtime.mu, so none overwrites a newer one.
func (h *pasts) isOnlyFor(d *desired) {
	h.mu.Lock()
	p := h.all[d.id]
	h.mu.Unlock()
	if p == nil {
		return // it gets one with its facts
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if private := d.private(); private != p.is.Private {
		p.is.Private, p.dirt = private, true
	}
}

// marked gives agents at work the mark of this moment: it holds for all that was copied of them before.
func (r *Runtime) marked(is *history.Past) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if d := r.desired[is.ID]; d != nil {
		is.Private = d.private()
	}
}

// pastFails says once why a record cannot be read.
func (r *Runtime) pastFails(p *past, err error) {
	said := ""
	if err != nil && !errors.Is(err, os.ErrNotExist) && !errors.Is(err, errNoRecord) {
		said = err.Error()
	}
	if said != "" && said != p.failed {
		p.mu.Lock()
		name := p.is.Name
		p.mu.Unlock()
		fmt.Fprintf(os.Stderr, "[history] what %s does cannot be read now: %s\n", name, said)
	}
	p.failed = said
}

func (h *pasts) tellsNews() {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.news != nil {
		close(h.news)
		h.news = make(chan struct{})
	}
}

func (h *pasts) kick() {
	h.mu.Lock()
	defer h.mu.Unlock()
	select {
	case h.wake <- struct{}{}:
	default:
	}
}

// keepsPast writes one. The caller holds p.reading.
func (r *Runtime) keepsPast(ctx context.Context, p *past) bool {
	p.mu.Lock()
	is, talk := p.is, p.talk
	is.Steps, is.Made, is.Called = talk.Counts()
	is.First, is.Says = talk.First, talk.Says
	is.Raw.Path, is.Raw.Talk, is.Raw.Bytes = p.mark.File, p.mark.Talk != "", p.mark.At
	p.is, p.kept, p.dirt = is, time.Now(), false
	p.mu.Unlock()
	h := &r.pasts
	h.mu.Lock()
	book := h.book
	h.last[is.Name] = Place{is.ID, is.Team, is.Project, is.Also}
	h.mu.Unlock()
	write, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	if err := book.Keep(write, is, talk, p.mark); err != nil { // nobody changes the talk but who holds p.reading
		fmt.Fprintf(os.Stderr, "[history] what %s did is not written, and it is tried again: %v\n", is.Name, err)
		p.mu.Lock()
		p.dirt = true
		p.mu.Unlock()
		return false
	}
	return true
}

// factsOf looks up what is known of an agent beside its steps. The caller holds p.reading.
func (r *Runtime) factsOf(d *desired, p *past) (changed bool) {
	repo := r.repoOf(d)
	r.mu.Lock()
	moved := d.movedOn()
	if p.wasElsewhere(moved) { // just now, and what is in p was done where it was
		r.mu.Unlock()
		p.facts = time.Time{}
		return false
	}
	is, _ := r.standingLocked(d.spec.Name)
	info := r.info[r.byName[d.spec.Name]]
	if info != nil && info.AgentID != d.id {
		info = nil
	}
	account, where, by := d.spec.ClaudeAccount, d.spec.Where, ""
	if info != nil {
		account, where = cmp.Or(info.ClaudeAccount, account), info.Where
	}
	if one := r.desired[d.spec.startedBy]; one != nil && moved.IsZero() { // the project before stays unnamed, and who worked there
		by = one.spec.Name
	}
	from := d.tookFrom
	if d.took != nil {
		from = cmp.Or(d.took.From, from)
	}
	numbers := []int{}
	for _, t := range d.tickets {
		if in := cmp.Or(repo, p.is.Project); moved.IsZero() || in != "" && SameRepository(t.Repo, in) {
			numbers = append(numbers, t.Number)
		}
	}
	r.books.mu.Lock()
	if n := r.books.at[d.id].ticket; moved.IsZero() || slices.Contains(numbers, n) {
		numbers = append(numbers, n)
	}
	r.books.mu.Unlock()
	name, team, also, person, program, model, began := d.spec.Name, is.Team, is.besides(), d.spec.For, d.spec.AgentSlug, cmp.Or(d.runsOn, d.spec.StatSheet.ModelTier), d.created
	if !moved.IsZero() {
		began = moved
	}
	r.mu.Unlock()
	owner, here := r.ownerOf(account) // it is asked without mu
	h := &r.pasts
	h.mu.Lock()
	h.last[name] = Place{d.id, team, repo, also}
	if from != "" {
		h.next[from] = d.id
	}
	h.mu.Unlock()

	p.mu.Lock()
	defer p.mu.Unlock()
	was := p.is
	was.Tickets = slices.Clone(was.Tickets)
	p.is.ID, p.is.Kind, p.is.Name, p.is.Team, p.is.Also, p.is.Began, p.is.Ended = d.id, history.Works, name, team, also, began, time.Time{}
	p.is.Project = cmp.Or(repo, p.is.Project) // the server that knows it can start just now
	p.is.Person, p.is.ByAgent = person, cmp.Or(by, p.is.ByAgent)
	if !strings.HasPrefix(p.is.From, d.id+".") { // else it was in another project before
		p.is.From = cmp.Or(from, p.is.From)
	}
	p.is.Program, p.is.ProgramName, p.is.Model = program, programName(program), model
	if p.is.Account = account; account == "" || !here {
		p.is.AccountOf = nil
	} else {
		p.is.AccountOf = &owner
	}
	p.is.Raw.Far = where
	p.is.HasTickets(numbers...)
	if p.is.Began.IsZero() {
		p.is.Began = time.Now().UTC()
	}
	return !reflect.DeepEqual(was, p.is)
}

// readsRecord reads what is new in the record of an agent. The caller holds p.reading.
func (r *Runtime) readsRecord(ctx context.Context, d *desired, p *past, last bool) (did bool, err error) {
	r.mu.Lock()
	info, far := r.info[r.byName[d.spec.Name]], d.far
	if info != nil && info.AgentID != d.id {
		info = nil
	}
	program, runs := d.spec.AgentSlug, info != nil && !info.Exited
	is, path, acted := SessionInfo{}, "", latest(d.worked, d.over, d.asked, d.turnOver)
	if info != nil {
		is = *info
	}
	if far != nil {
		path = far.Record
	}
	r.mu.Unlock()
	did, err = r.readsTalk(ctx, d.id, p)
	switch {
	case !register.IsClaude(program):
	case far != nil && path == "", far != nil && !last && acted.Equal(p.acted) && p.mark.File == path:
	case far != nil:
		more, failed := r.readsFile(d, p, path, far)
		if did, err = did || more, errors.Join(err, failed); failed == nil {
			p.acted = acted
		}
	default:
		if info != nil {
			path = r.talkOf(&is)
		}
		if was := p.mark.File; was != "" && path != was { // the rest of the one before
			more, _ := r.readsFile(d, p, was, nil)
			did = did || more
		}
		if path != "" {
			more, failed := r.readsFile(d, p, path, nil)
			did, err = did || more, errors.Join(err, failed)
		}
	}
	if !runs {
		p.mu.Lock()
		before := p.talk.Rev()
		p.talk.Ends()
		did = did || p.talk.Rev() != before
		p.mu.Unlock()
	}
	return did, err
}

func latest(times ...time.Time) (last time.Time) {
	for _, t := range times {
		if t.After(last) {
			last = t
		}
	}
	return last
}

// readsFile takes in what is new in a conversation of Claude Code. It is read before mu is taken, so nobody waits for it.
func (r *Runtime) readsFile(d *desired, p *past, path string, far *farRun) (did bool, err error) {
	at := int64(-1)
	if path == p.mark.File {
		at = p.mark.At
	}
	var part aPart
	if far != nil {
		part, err = r.partThere(far, path, at)
	} else {
		part, err = r.partHere(path, at)
	}
	if err != nil {
		return false, err
	}
	cuts := part.from != at && part.from > 0 // its first line is not whole
	if cuts {
		end := bytes.IndexByte(part.bytes, '\n') + 1
		part.from, part.bytes = part.from+int64(end), part.bytes[end:]
	}
	if far != nil {
		r.usesThere(d, far, path, part)
	}
	alone := r.saidAlone()
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.mark.File != "" && p.mark.File != path {
		p.talk.Ends()
	}
	p.mark.File, p.mark.At, p.talk.Alone = path, part.from, alone
	rev, empty := p.talk.Rev(), p.talk.Last == 0
	for {
		end := bytes.IndexByte(part.bytes, '\n') + 1
		if end == 0 {
			break // the rest of it comes
		}
		p.talk.Claude(part.bytes[:end])
		part.bytes, p.mark.At = part.bytes[end:], p.mark.At+int64(end)
	}
	if cuts && empty { // what it was told first stands before that
		p.talk.First = ""
	}
	return p.talk.Rev() != rev, nil
}

// readsTalk takes in what is new in the conversations that Agenity has kept of an agent.
func (r *Runtime) readsTalk(ctx context.Context, id string, p *past) (did bool, err error) {
	r.spoken.mu.Lock()
	log := r.spoken.Log
	r.spoken.mu.Unlock()
	if log == nil {
		return false, nil
	}
	all, err := log.Of(ctx, id)
	if err != nil || len(all) == 0 {
		return false, err
	}
	if p.mark.Talk != "" {
		at := slices.IndexFunc(all, func(c persistence.Conversation) bool { return c.ID == p.mark.Talk })
		if at < 0 {
			return false, fmt.Errorf("the conversation %s is gone", p.mark.Talk)
		}
		all = all[at:]
	}
	alone := r.saidAlone()
	for _, c := range all {
		if p.mark.Talk == c.ID && p.mark.N >= c.Last && c.Last > 0 {
			continue
		}
		if p.mark.Talk != c.ID {
			p.mark.Talk, p.mark.N = c.ID, 0
		}
		for {
			rows, err := log.Read(ctx, c.ID, p.mark.N, 500)
			if err != nil {
				return did, err
			}
			if len(rows) == 0 {
				break
			}
			p.mu.Lock()
			rev := p.talk.Rev()
			p.talk.Alone = alone
			for _, row := range rows {
				p.talk.Driven(drive.Stored(row))
				p.mark.N = row.N
			}
			did = did || p.talk.Rev() != rev
			p.mu.Unlock()
		}
	}
	return did, nil
}

// saidAlone is Talk.Alone. A message that cannot be found is one for a person alone: who may read it nobody knows.
func (r *Runtime) saidAlone() func(message string) bool {
	r.mu.Lock()
	message := r.workHooks.Message
	r.mu.Unlock()
	if !r.several() {
		return nil
	}
	return func(id string) bool {
		if message == nil {
			return true
		}
		m, err := message(id)
		return err != nil || m.alone()
	}
}

// hasEnded closes the past of an agent that is not wanted any more. The caller holds p.reading.
func (r *Runtime) hasEnded(ctx context.Context, id string, p *past) {
	h := &r.pasts
	if p.mark.File != "" && p.is.Raw.Far == "" {
		_, _ = r.readsFile(nil, p, p.mark.File, nil) // its last words, when its home is still there
	}
	if _, err := r.readsTalk(ctx, id, p); err != nil {
		r.pastFails(p, err)
	}
	h.mu.Lock()
	next, more := h.next[id], h.tokens[id]
	delete(h.tokens, id)
	h.mu.Unlock()
	p.mu.Lock()
	p.talk.Ends()
	p.is.Tokens += more
	p.is.Ended, p.is.How, p.is.Next = time.Now().UTC(), history.Removed, next
	if next != "" {
		p.is.How = history.HandedOver
	}
	nothing := p.is.ID == "" || p.talk.Last == 0 && p.is.Tokens == 0 && p.kept.IsZero()
	p.mu.Unlock()
	if !nothing && !r.keepsPast(ctx, p) {
		return // the next time
	}
	h.mu.Lock()
	delete(h.all, id)
	delete(h.next, id)
	h.mu.Unlock()
	h.tellsNews()
}

// lastSteps reads what an agent has done until now, before it is stopped or goes.
func (r *Runtime) lastSteps(d *desired) {
	h := &r.pasts
	r.mu.Lock()
	far := d.far != nil && d.far.Record != "" && r.desired[d.id] == d
	r.mu.Unlock()
	h.mu.Lock()
	if h.all[d.id] == nil && h.book != nil && far { // FollowSteps has not seen it yet
		h.all[d.id] = &past{talk: &history.Talk{}}
	}
	p := h.all[d.id]
	h.mu.Unlock()
	if p == nil {
		return
	}
	p.reading.Lock()
	defer p.reading.Unlock()
	r.looksAt(context.Background(), d, p, true)
}

// goesOn notes which agent goes on with the work of another one, both by their IDs. The caller can hold mu.
func (h *pasts) goesOn(was, now string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.next != nil {
		h.next[was] = now
	}
}

// keepsAllPasts writes all of them for the end of the daemon, and what is still to be written into the records.
func (r *Runtime) keepsAllPasts() {
	h := &r.pasts
	h.mu.Lock()
	all := maps.Clone(h.all)
	h.mu.Unlock()
	for id, p := range all {
		r.mu.Lock()
		d := r.desired[id]
		r.mu.Unlock()
		if d == nil {
			continue
		}
		p.reading.Lock()
		r.looksAt(context.Background(), d, p, true)
		p.reading.Unlock()
	}
	r.RecordsWritten()
}

// ─── who looks ───────────────────────────────────────────────────

// Looks is for somebody who looks at the agents at work, until done is called. next gives the channel that is closed with the
// next news.
func (r *Runtime) Looks() (next func() <-chan struct{}, done func()) {
	h := &r.pasts
	h.mu.Lock()
	h.looks++
	h.mu.Unlock()
	h.kick()
	return func() <-chan struct{} {
			h.mu.Lock()
			defer h.mu.Unlock()
			return h.news
		}, sync.OnceFunc(func() {
			h.mu.Lock()
			h.looks--
			h.mu.Unlock()
		})
}

// StepsOf is an agent that has not ended, with some of its steps.
type StepsOf struct {
	history.Past
	Rev   int64 // of what it did
	Steps []history.Step
}

// StepsNow gives the agents that did something since a revision of each. Of one that is not in since there are the newest
// steps, and with changed only those that are new or other ones. All are the IDs of all that have not ended.
func (r *Runtime) StepsNow(since map[string]int64, newest int, changed bool) (did []StepsOf, all map[string]bool) {
	h := &r.pasts
	h.mu.Lock()
	here := maps.Clone(h.all)
	h.mu.Unlock()
	all = map[string]bool{}
	for id, p := range here {
		p.mu.Lock()
		rev, known := since[id]
		if all[id] = p.is.ID != ""; all[id] && (!known || p.talk.Rev() != rev) {
			one := StepsOf{Past: p.is, Rev: p.talk.Rev()}
			if known && changed {
				one.Steps = p.talk.Since(rev)
			} else {
				one.Steps = p.talk.Newest(newest)
			}
			did = append(did, one)
		}
		p.mu.Unlock()
	}
	for i := range did {
		r.marked(&did[i].Past)
	}
	return did, all
}

// PastOf is an agent with all that is kept of it, at work or not, nil when nobody knows it.
func (r *Runtime) PastOf(ctx context.Context, id string) (*history.Past, *history.Talk, error) {
	h := &r.pasts
	h.mu.Lock()
	p, book := h.all[id], h.book
	h.mu.Unlock()
	if p == nil {
		if book == nil {
			return nil, nil, nil
		}
		return book.One(ctx, id, nil)
	}
	p.mu.Lock()
	is, talk := p.is, p.talk.Copy()
	is.Tickets = slices.Clone(is.Tickets)
	p.mu.Unlock()
	if is.ID == "" {
		return nil, nil, nil
	}
	is.Steps, is.Made, is.Called = talk.Counts()
	is.First, is.Says = talk.First, talk.Says
	r.marked(&is)
	return &is, talk, nil
}

// RightOfPast is RightOver for an agent of the history: the least of what somebody may in the projects that it was in. One that
// was in none is of whoever ordered it, and of the first person.
func (r *Runtime) RightOfPast(is history.Past, by Asker) rights.Can {
	teams := slices.Clone(is.Also)
	if is.Team != "" {
		teams = append(teams, is.Team)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.rightInLocked(teams, is.Person, by)
}

// StepsUntilNow reads what all have done until now, for whoever does not wait for the next look.
func (r *Runtime) StepsUntilNow(ctx context.Context) { r.looksAtAll(ctx) }

// uses counts tokens of an agent. The caller can hold any other lock of the runtime.
func (h *pasts) uses(id string, tokens int64) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.tokens != nil {
		h.tokens[id] += tokens
	}
}

// ─── the whole record ────────────────────────────────────────────

// RawOf is what the program of an agent has written itself, as far as it lies here. cut says that only its end is there.
func (r *Runtime) RawOf(ctx context.Context, is history.Past) (text []byte, cut bool, err error) {
	id, _, _ := strings.Cut(is.ID, ".") // what it did in the project before has the record of the same agent
	if is.Raw.Path == "" && is.Raw.Talk {
		return r.rawTalk(ctx, id)
	}
	if is.Raw.Path == "" {
		return nil, false, errors.New("Its program has written no record that Agenity can read.")
	}
	var part aPart
	if is.Raw.Far == "" {
		part, err = r.partHere(is.Raw.Path, -1)
	} else {
		r.mu.Lock()
		var far *farRun
		if d := r.desired[id]; d != nil {
			far = d.far
		}
		r.mu.Unlock()
		if far == nil {
			return nil, false, fmt.Errorf("Its record is at the place %s, and the agent is not there any more.", is.Raw.Far)
		}
		part, err = r.partThere(far, is.Raw.Path, -1)
	}
	if errors.Is(err, os.ErrNotExist) {
		return nil, false, errors.New("Its whole record is gone: it went with the folder of the agent. Its steps are kept.")
	} else if err != nil {
		return nil, false, err
	}
	if part.from > 0 {
		part.bytes = part.bytes[bytes.IndexByte(part.bytes, '\n')+1:]
	}
	return part.bytes, part.from > 0, nil
}

// rawTalk is the same of a program that Agenity talks with: each event as a line.
func (r *Runtime) rawTalk(ctx context.Context, id string) ([]byte, bool, error) {
	r.spoken.mu.Lock()
	log := r.spoken.Log
	r.spoken.mu.Unlock()
	if log == nil {
		return nil, false, errors.New("What was said to it is not kept.")
	}
	all, err := log.Of(ctx, id)
	if err != nil {
		return nil, false, err
	}
	var out bytes.Buffer
	to := json.NewEncoder(&out)
	for _, c := range all {
		for n := int64(0); ; {
			rows, err := log.Read(ctx, c.ID, n, 500)
			if err != nil {
				return nil, false, err
			}
			if len(rows) == 0 {
				break
			}
			for _, row := range rows {
				n = row.N
				if err := to.Encode(drive.Stored(row)); err != nil {
					return nil, false, err
				}
			}
			if out.Len() > mostOfUse {
				return out.Bytes(), true, nil
			}
		}
	}
	return out.Bytes(), false, nil
}

// Interrupt lets an agent stop what it does now, as the Esc key does in its terminal. It waits for its next word then.
func (r *Runtime) Interrupt(person, name string) error {
	sess, _ := r.Get(name)
	if sess == nil {
		return fmt.Errorf("There is no agent %q at work.", name)
	}
	return r.TypesTo(sess, person, []byte{0x1b})
}

// KeepsRun keeps the run of an automation that is over, as an agent that is gone. fills adds what is looked up then.
func (r *Runtime) KeepsRun(is history.Past, talk *history.Talk, fills func(*history.Past)) {
	r.pasts.later(func(ctx context.Context) {
		fills(&is)
		is.Steps, is.Made, is.Called = talk.Counts()
		is.First, is.Says = talk.First, talk.Says
		if err := r.Book().Keep(ctx, is, talk, nil); err != nil {
			fmt.Fprintf(os.Stderr, "[history] a run of %s is not kept: %v\n", is.Name, err)
		}
	})
}

// AccountOwner is whose subscription something used, nil when nobody knows. ProgramCalled is the name of a program.
func (r *Runtime) AccountOwner(account string) *string {
	owner, here := r.ownerOf(account)
	if account == "" || !here {
		return nil
	}
	return &owner
}

func ProgramCalled(id string) string { return programName(id) }
