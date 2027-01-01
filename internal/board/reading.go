package board

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/runtime"
)

// A Git server is read in two ways (docs/adr/0032, “Reading”). All that is new in a project is read again and again, and
// what it brings is written into the log. Before somebody acts on one ticket only that one is read: they do not
// wait for the others. Both make the same events with the same IDs, so whoever comes second adds nothing.

// newRules is another one in a test.
var newRules = ledger.NewRules

// reading is one of the two, from what the log has before the server is asked to what is new.
type reading struct {
	s       *Scribe
	k       *kept
	b       *Board
	project string
	from    string // the kind of the server
	only    int    // the one ticket that it is about, 0 for all
	now     time.Time

	did     []ledger.Event
	holders map[int]ledger.By
	seen    int                   // so many events the log had
	log     []ledger.Event        // of them those that it is about
	before  map[int]ledger.Ticket // what they come to
	has     map[string]bool
	begun   bool              // all of the project was read before
	rules   int               // of the scores, that the log does not know, see ledger.NewRules
	since   time.Time         // and what the server has from this time on is read again, see overlap
	last    map[int]time.Time // when something was done to a ticket itself
	newest  map[int]time.Time // when something happened to it at all
	there   map[int]bool      // the server shows it

	news    []ledger.Event
	guessed int // from here on they say what is different from the log
}

func (s *Scribe) begins(ctx context.Context, project string, only int) (*reading, error) {
	b, err := Open(s.stateDir, project)
	if err != nil {
		return nil, err
	}
	k := s.of(project)
	r := &reading{s: s, k: k, b: b, project: project, from: string(b.at.kind), only: only, now: time.Now(),
		has: map[string]bool{}, last: map[int]time.Time{}, newest: map[int]time.Time{}, there: map[int]bool{}}
	s.mu.Lock()
	r.did = slices.Clone(k.did)
	s.mu.Unlock()
	r.holders = s.holders(project) // before the log is read, so what the log gets when one is given is in it
	if r.log, err = s.events(ctx, project, k); err != nil {
		return nil, err
	}
	r.seen, r.rules = len(r.log), newRules(r.log)
	alone := map[string]bool{}
	k.book.Lock()
	for _, e := range k.alone {
		alone[e.ID] = true
	}
	k.book.Unlock()

	// All that the server had until the newest event of it was read together with that one, unless that
	// was the reading of a single ticket.
	for _, e := range r.log {
		r.begun = r.begun || e.Kind == ledger.ProofsBegan
		if e.From == r.from && !alone[e.ID] {
			r.since = later(r.since, e.At)
		}
	}
	if !r.since.IsZero() {
		r.since = r.since.Add(-overlap)
	}
	if only != 0 {
		var of []ledger.Event
		for _, e := range r.log {
			if e.Ticket == only {
				of = append(of, e)
			}
		}
		r.log = of
	}
	for _, e := range r.log {
		r.has[e.ID] = true
		r.note(e)
	}
	r.before = ledger.Tickets(r.log)
	return r, nil
}

func (r *reading) note(e ledger.Event) {
	if e.Data.Pull == 0 && e.From == r.from {
		r.last[e.Ticket] = later(r.last[e.Ticket], e.At)
	}
}

func (r *reading) add(e ledger.Event, id string) {
	if r.has[id] {
		return
	}
	r.has[id] = true
	e.ID, e.Project, e.From = id, r.project, cmp.Or(e.From, r.from)
	attribute(&e, r.did, r.holders)
	r.news = append(r.news, e)
	r.note(e)
}

// shown takes the tickets that the server shows. What it tells of others is not taken.
func (r *reading) shown(issues []Issue) {
	for _, i := range issues {
		r.there[i.Number] = true
		by := ledger.By{Person: true}
		if name := WrittenBy(i.Text); name != "" {
			by = ledger.By{Agent: name}
		}
		r.add(ledger.Event{Ticket: i.Number, At: i.Created, By: by, Kind: ledger.TicketCreated}, ledger.ServerID(r.project, "issue", i.Number, "created"))
		if OfAutomation(i.Text) { // the same event as that of Runtime.PutThere, when it was made here
			r.add(ledger.Event{Ticket: i.Number, At: i.Created, Kind: ledger.TicketOwn, Data: ledger.Data{How: ledger.Automated}}, ledger.ServerID(r.project, ledger.TicketOwn, i.Number))
		}
	}
}

func (r *reading) isTicket(n int) bool { return r.there[n] || r.before[n].Come }

func (r *reading) happened(events []ledger.Event) {
	for _, e := range events {
		if r.isTicket(e.Ticket) {
			r.add(e, ledger.ServerID(r.project, "event", e.Data.Nr))
		}
	}
}

func (r *reading) offered(works []work) {
	for _, w := range works {
		for _, n := range w.tickets() {
			if !r.isTicket(n) {
				continue
			}
			r.add(ledger.Event{Ticket: n, At: w.opened, Kind: ledger.WorkSubmitted, Data: ledger.Data{Pull: w.number}}, ledger.ServerID(r.project, "pull", w.number, "opened", n))
			if w.merged != nil {
				r.add(ledger.Event{Ticket: n, At: *w.merged, Kind: ledger.WorkBuilt, Data: ledger.Data{Pull: w.number}}, ledger.ServerID(r.project, "pull", w.number, "merged", n))
			}
		}
	}
}

// differs adds what the server shows and nobody told. It comes after all that was told.
func (r *reading) differs(issues []Issue) {
	r.guessed = len(r.news)
	is := ledger.Tickets(slices.Concat(r.log, r.news))
	for _, all := range [][]ledger.Event{r.log, r.news} {
		for _, e := range all {
			r.newest[e.Ticket] = later(r.newest[e.Ticket], e.At)
		}
	}
	for _, i := range issues {
		is := is[i.Number]
		is.Come = r.before[i.Number].Come
		// The list and the history of a server are two answers, and the older one says nothing new.
		if is.Come && r.last[i.Number].After(i.Updated) || r.b.at.dated() && r.now.Sub(i.Updated) < settles {
			continue
		}
		for _, e := range i.differs(is) {
			d := e.Data
			id := ledger.ServerID(r.project, "seen", i.Number, e.Kind, d.Points, d.Type, d.Back, d.How, e.At.UnixMilli())
			// It is different from all that the log has, so it came after that, whatever the clock of the
			// server says. The time is ours then, and no word of the server about how new its list is.
			if last := r.newest[i.Number]; is.Come && !e.At.After(last) {
				e.At, e.From = last.Add(time.Millisecond), ledger.Own
				r.newest[i.Number] = e.At
			}
			r.add(e, id)
		}
	}
}

// given adds who has a ticket: they work at it, whoever began with it: a lead that gave it away a moment later, or a
// person on the Board.
func (r *reading) given() {
	for n, is := range ledger.Tickets(slices.Concat(r.log, r.news)) {
		if by := r.holders[n]; is.Place() == ledger.InWork && by.Agent != "" && !is.With(by) {
			at := r.now
			if last := r.newest[n]; !at.After(last) {
				at = last.Add(time.Millisecond)
			}
			r.news = append(r.news, ledger.Event{ID: ledger.NewID(), At: at, Project: r.project, Ticket: n, Kind: ledger.WorkHandedOver, From: ledger.Own,
				Data: ledger.Data{To: by.Agent, ToID: by.ID, ToModel: by.Model, Why: ledger.Given}})
		}
	}
}

// left is what the log still does not have: another one can have read meanwhile, or somebody has acted. Then what
// is different from the log as it was says nothing about how it is now, and the next reading looks again. Whoever
// calls it holds adds.
func (r *reading) left(ctx context.Context) (news []ledger.Event, err error) {
	log, err := r.s.events(ctx, r.project, r.k)
	if err != nil {
		return nil, err
	}
	has, moved := map[string]bool{}, map[int]bool{}
	for _, e := range log[r.seen:] {
		has[e.ID] = true
		moved[e.Ticket] = moved[e.Ticket] || e.Kind != ledger.TokensUsed && e.Kind != ledger.BoxUsed
	}
	for n, e := range r.news {
		if !has[e.ID] && (n < r.guessed || !moved[e.Ticket]) {
			news = append(news, e)
		}
	}
	return news, nil
}

// ─── all that is new in a project ────────────────────────────────

// read says whether there is news. Whoever calls it holds reading.
func (s *Scribe) read(ctx context.Context, project string, k *kept) (bool, error) {
	r, err := s.begins(ctx, project, 0)
	if err != nil {
		return false, err
	}
	b, at := r.b, r.b.issues.(history)
	asks, whole := r.since, r.now.Sub(k.whole) > wholeAgain
	if whole {
		asks = time.Time{}
	}
	epics := b.epicsMeanwhile(ctx)
	issues, err := at.changed(ctx, asks)
	if err != nil {
		return false, b.explain(ctx, err, 0, false)
	}
	issues = b.asWritten(ctx, issues)
	shown := k.shows(issues, whole, r.now)
	shown = k.showsEpics(<-epics) || shown
	if shown { // the history can take its time
		s.tells(project)
	}
	s.Librarian.hear(project, b, issues, nil, whole, nil)
	r.shown(issues)

	to, marks := k.unread(issues, r.since, whole)
	happened, err := at.happened(ctx, to, r.since)
	if err != nil {
		return shown, b.explain(ctx, err, 0, false)
	}
	r.happened(happened)
	// Who may not see the pull requests still gets the log of the tickets.
	works, err := at.works(ctx, r.since)
	if err != nil {
		fmt.Fprintf(os.Stderr, "ledger: the pull requests of %s could not be read: %v\n", project, err)
	} else {
		r.offered(works)
		s.reviews(ctx, b, project, k, works)
	}
	if !r.begun { // what is closed from now on is built, and proven when somebody has seen it work
		r.add(ledger.Event{At: r.now, Kind: ledger.ProofsBegan, From: ledger.Own}, ledger.ServerID(project, "proofs"))
	}
	if r.rules > 0 {
		r.add(ledger.Event{At: r.now, Kind: ledger.ScoresRuled, From: ledger.Own, Data: ledger.Data{Version: r.rules}}, ledger.ServerID(project, "scores", r.rules))
	}
	r.differs(issues)
	if whole {
		r.gone(ctx)
	}
	r.given()

	news, err := r.writes(ctx)
	if err != nil {
		return shown, err
	}
	// It comes after the log: whoever hears of a pull request here finds there for which ticket it is, and of whom.
	if len(works) > 0 {
		s.Librarian.hear(project, b, nil, works, false, nil)
	}
	k.marks = marks
	if whole {
		k.whole = r.now
	}
	k.book.Lock()
	k.logged = true
	for _, w := range works {
		k.pulled = later(k.pulled, w.updated)
	}
	k.book.Unlock()
	if epics, err := s.epicsDone(ctx, project, k, r.now); err != nil {
		fmt.Fprintf(os.Stderr, "ledger: which epics of %s are done could not be written: %v\n", project, err)
	} else if epics {
		news = true
	}
	return shown || news, nil
}

// gone looks one by one for the tickets that are not in the list of all of them.
func (r *reading) gone(ctx context.Context) {
	looked := 0
	for n, is := range r.before {
		if !is.Come || is.Shut || r.there[n] || looked >= mostGone {
			continue
		}
		looked++
		if i, err := r.b.read(ctx, n); err == nil && i.Number == n || err != nil && status(err) != http.StatusNotFound && status(err) != http.StatusGone {
			continue
		}
		r.add(ledger.Event{Ticket: n, At: r.now, Kind: ledger.TicketDropped, Data: ledger.Data{Why: "gone", Estimated: true}}, ledger.ServerID(r.project, "gone", n, r.last[n].UnixMilli()))
	}
}

// writes puts all of it into the log or nothing, and with it what was read of single tickets before.
func (r *reading) writes(ctx context.Context) (is bool, err error) {
	k := r.k
	k.adds.Lock()
	defer k.adds.Unlock()
	news, err := r.left(ctx)
	if err != nil {
		return false, err
	}
	k.book.Lock()
	news = slices.Concat(k.alone, news)
	k.book.Unlock()
	if err := r.s.log.Append(ctx, news...); err != nil {
		return false, err
	}
	k.book.Lock()
	k.alone = nil
	k.book.Unlock()
	return len(news) > 0, nil
}

// mark is how the server showed a ticket when its history was read.
type mark struct {
	updated time.Time // it was changed, as the server says
	looks   string    // see Issue.looks
	first   time.Time // when that was seen the first time, by our clock
	read    time.Time // when its history was asked the last time
}

// unread are the tickets whose history can have something that the log does not, and what to remember once it was read.
// A server changes the time of a ticket with each thing that it writes into its history. So nothing can be new in one
// whose time is the same as before, once the history was read when it had settled. Which of two times is the later
// one says nothing: the clock of a server can be put back. And when it shows something else at the same time it was changed too.
func (k *kept) unread(issues []Issue, since time.Time, whole bool) (to []Issue, marks map[int]mark) {
	marks = map[int]mark{}
	now := time.Now()
	for _, i := range issues {
		if i.Updated.Before(since) {
			continue
		}
		m, was := k.marks[i.Number]
		if !was || !m.updated.Equal(i.Updated) || m.looks != i.looks() {
			m = mark{updated: i.Updated, looks: i.looks(), first: now}
		}
		if whole || m.read.Sub(m.first) < settles {
			m.read = now
			to = append(to, i)
		}
		marks[i.Number] = m
	}
	return to, marks
}

// looks is another word after each thing that a list shows of a ticket and the log counts.
func (i Issue) looks() string {
	is := []string{fmt.Sprint(i.Closed)}
	for _, l := range i.Labels {
		is = append(is, l.Name)
	}
	slices.Sort(is[1:])
	return strings.Join(is, "\n")
}

// ─── one ticket ──────────────────────────────────────────────────

// readsOne asks the server what happened to one ticket, whatever the size of the project, and returns the ticket. From
// then on it counts here. It is written into the log by the next reading of the project, which comes soon: only that one
// has read all others too, and the newest event in the log says until when this was so.
func (s *Scribe) readsOne(ctx context.Context, project string, number int) (*Board, Issue, error) {
	r, err := s.begins(ctx, project, number)
	if err == nil && !r.begun { // nobody has read this project yet
		if err = s.Read(ctx, project); err == nil {
			r, err = s.begins(ctx, project, number)
		}
	}
	if err != nil {
		return nil, Issue{}, err
	}
	r.k.book.Lock()
	pulled := r.k.pulled
	r.k.book.Unlock()
	if pulled = pulled.Add(-settles); pulled.Before(r.since) {
		pulled = r.since // nothing is known of them since Agenity began
	}

	at := r.b.issues.(history)
	var (
		tells          func(Issue) []ledger.Event
		works          []work
		unread, hidden error
		both           sync.WaitGroup
	)
	both.Go(func() { tells, unread = at.about(ctx, number, r.since) })
	both.Go(func() { works, hidden = at.works(ctx, pulled) })
	both.Wait()
	var issue Issue
	if err = r.b.explain(ctx, unread, number, false); err == nil {
		issue, err = r.b.Read(ctx, number) // after its history, so it is never the older of the two
	}
	if err != nil {
		var no Refusal
		if errors.As(err, &no) && no.Status != http.StatusNotFound && ctx.Err() == nil { // it is about the server, and not about this ticket
			if s.answered(project, r.k, err) {
				s.tells(project)
			}
			s.Soon(project) // which looks whether it still is so
		}
		return r.b, issue, err
	}
	if hidden != nil {
		fmt.Fprintf(os.Stderr, "ledger: the pull requests of %s could not be read: %v\n", project, hidden)
	}
	issues := []Issue{issue}
	r.shown(issues)
	r.happened(tells(issue))
	r.offered(works)
	r.differs(issues)
	r.given()
	news, err := r.keeps(ctx)
	if err != nil {
		return r.b, issue, err
	}
	if news {
		s.tells(project)
	}
	s.Soon(project)
	return r.b, issue, nil
}

// keeps lets it count at once, until writes puts it into the log. If Agenity ends before, the server still has it.
func (r *reading) keeps(ctx context.Context) (is bool, err error) {
	k := r.k
	k.adds.Lock()
	defer k.adds.Unlock()
	news, err := r.left(ctx)
	if err != nil || len(news) == 0 {
		return false, err
	}
	k.book.Lock()
	defer k.book.Unlock()
	now := time.Now().UTC().Truncate(time.Microsecond) // as the log gives it back
	for i := range news {
		news[i].At, news[i].Learned = news[i].At.UTC().Truncate(time.Microsecond), now
		k.has[news[i].ID] = true
	}
	k.events, k.alone, k.newest = append(k.events, news...), append(k.alone, news...), later(k.newest, now)
	return true, nil
}

// turn waits until nobody else acts on a ticket here. What each of them finds is then what the one before has left: two
// taps on “It works” are one proof.
func (s *Scribe) turn(ctx context.Context, repo string, number int) (ends func(), err error) {
	k := s.of(runtime.RepoAddress(repo))
	s.mu.Lock()
	at := k.turns[number]
	if at == nil {
		at = make(chan struct{}, 1)
		k.turns[number] = at
	}
	s.mu.Unlock()
	select {
	case at <- struct{}{}:
		return func() { <-at }, nil
	case <-ctx.Done():
		return nil, conflict("Somebody else is at ticket #%d at this moment. Try again.", number)
	}
}
