package board

import (
	"cmp"
	"context"
	"fmt"
	"net/http"
	"os"
	"regexp"
	"slices"
	"sync"
	"time"

	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/runtime"
)

// Scribe writes into the log what happens to the tickets of repositories. It takes that from
// their Git servers, whoever did it and with what: a person there, or an agent of any program.
// Reading twice adds nothing.
type Scribe struct {
	stateDir string
	log      ledger.Log
	holders  func(repo string) map[int]ledger.By // who has which ticket

	Librarian *Librarian // gets what was read, for the memory of the project

	mu    sync.Mutex
	repos map[string]*kept
	news  func(project string)
	clock *time.Location // see Clock
}

// kept is what the Scribe knows of a repository. Scribe.mu guards what has no lock of its own.
type kept struct {
	reading sync.Mutex    // held while the server is asked
	asked   time.Time     // when that was the last time
	answers chan struct{} // closed when the one that a page began is over, see Known
	did     []ledger.Event
	soon    *time.Timer
	whole   time.Time      // when each ticket was looked at; reading guards it, and these two
	read    time.Time      // when the last reading began that went well
	told    map[int]string // each ticket as it was when its history was read, see Issue.mark

	book    sync.Mutex
	events  []ledger.Event // the log
	has     map[string]bool
	newest  time.Time                   // learned
	tickets map[int]Issue               // as the server showed them last, without their text
	asOf    time.Time                   // when that was
	logged  bool                        // all that had happened was read once, and is in the log
	said    string                      // what went wrong the last time
	counted map[string]*ledger.Counting // by where a day ends; see Known
	stood   *standing                   // see Table

	foretells sync.Mutex
	end       *ledger.When // see End
	endOf     [2]int64     // the hour, and how many events
}

const (
	eachTime   = 5 * time.Minute // the servers are asked again
	atOnce     = 3 * time.Second // after somebody did something here
	wholeAgain = 6 * time.Hour   // also what nobody has changed is looked at, so what is gone is found
	overlap    = time.Hour       // that is read twice: a list can be behind, and a clock
	settles    = 2 * time.Minute // until then the history of a server can miss what its list shows
	sameTime   = 2 * time.Minute // what was done here and what the server tells are one thing
	mostGone   = 20              // tickets that are looked for one by one
	longest    = 3 * time.Minute // for one repository
)

// NewScribe is one for the accounts in a state folder.
func NewScribe(stateDir string, log ledger.Log, holders func(repo string) map[int]ledger.By) *Scribe {
	return &Scribe{stateDir: stateDir, log: log, holders: holders, repos: map[string]*kept{}}
}

func (s *Scribe) of(project string) *kept {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.repos[project] == nil {
		s.repos[project] = &kept{has: map[string]bool{}, tickets: map[int]Issue{}, told: map[int]string{}}
	}
	return s.repos[project]
}

// OnNews says who hears it when something is new in a project: in its log, whoever wrote it there, or
// in what its Git server shows. There is one, and it must not wait for anybody.
func (s *Scribe) OnNews(hears func(project string)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.news = hears
}

func (s *Scribe) tells(project string) {
	s.mu.Lock()
	hears := s.news
	s.mu.Unlock()
	if hears != nil {
		hears(project)
	}
}

// Log is the log for all others who write into it, so that what they write is news too.
func (s *Scribe) Log() ledger.Log { return overheard{s.log, s} }

type overheard struct {
	ledger.Log
	by *Scribe
}

func (o overheard) Append(ctx context.Context, events ...ledger.Event) error {
	err := o.Log.Append(ctx, events...)
	told := map[string]bool{}
	for _, e := range events {
		if err == nil && !told[e.Project] {
			told[e.Project] = true
			o.by.tells(e.Project)
		}
	}
	return err
}

// Did says who does something to a ticket here at this moment: at the Git server all of them
// write with the account of the person. It is no event yet, because the server can refuse it.
// The Scribe then looks there soon.
func (s *Scribe) Did(repo string, e ledger.Event) {
	if s == nil {
		return
	}
	project := runtime.RepoAddress(repo)
	k := s.of(project)
	e.At = time.Now()
	s.mu.Lock()
	k.did = append(slices.DeleteFunc(k.did, func(d ledger.Event) bool { return e.At.Sub(d.At) > overlap }), e)
	s.mu.Unlock()
	s.Soon(repo)
}

// Soon looks at a repository in a moment, because something is different there or here.
func (s *Scribe) Soon(repo string) {
	if s == nil {
		return
	}
	project := runtime.RepoAddress(repo)
	k := s.of(project)
	s.mu.Lock()
	defer s.mu.Unlock()
	if k.soon != nil {
		k.soon.Reset(atOnce)
		return
	}
	k.soon = time.AfterFunc(atOnce, func() { _ = s.readNow(project) })
}

// Moves is Did for an issue that gets the label of a column.
func (s *Scribe) Moves(repo string, number int, label string, by ledger.By) {
	kind, d := labelled(label, false)
	if kind == "" {
		kind = ledger.WorkLaidDown
	}
	s.Did(repo, ledger.Event{Ticket: number, Kind: kind, By: by, Data: d})
}

// Closes is Did for one that is closed, or opened again.
func (s *Scribe) Closes(repo string, number int, is bool, by ledger.By) {
	kind := ledger.TicketReopened
	if is {
		kind = ledger.ProofPassed
	}
	s.Did(repo, ledger.Event{Ticket: number, Kind: kind, By: by})
}

func (s *Scribe) readNow(project string) error {
	ctx, end := context.WithTimeout(context.Background(), longest)
	defer end()
	return s.Read(ctx, project)
}

// Follow reads the repositories again and again until ctx ends.
func (s *Scribe) Follow(ctx context.Context, repos func() []string) {
	for {
		for _, repo := range repos() {
			one, end := context.WithTimeout(ctx, longest)
			_ = s.Read(one, repo) // it says so itself
			end()
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(eachTime):
		}
	}
}

func later(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

// events returns the log of a project. What was read of it before is not read again.
func (s *Scribe) events(ctx context.Context, project string, k *kept) ([]ledger.Event, error) {
	k.book.Lock()
	defer k.book.Unlock()
	since := k.newest
	if !since.IsZero() {
		since = since.Add(-time.Minute) // somebody else can have added one a moment later
	}
	news, err := s.log.Read(ctx, project, since)
	for _, e := range news {
		if !k.has[e.ID] {
			k.has[e.ID] = true
			k.events = append(k.events, e)
			k.newest = later(k.newest, e.Learned)
		}
	}
	return k.events, err
}

// Read asks the Git server of a repository what happened to its tickets, and adds what the log
// does not have. It adds all or nothing. Those who come while it asks share the next time: it begins after all of them
// have come, so it has what each of them wants to know.
func (s *Scribe) Read(ctx context.Context, repo string) error {
	project := runtime.RepoAddress(repo)
	k, came := s.of(project), time.Now()
	k.reading.Lock()
	defer k.reading.Unlock()
	if k.read.After(came) {
		return nil
	}
	began := time.Now()
	s.mu.Lock()
	k.asked = began
	did := slices.Clone(k.did)
	s.mu.Unlock()

	news, err := s.read(ctx, project, k, did)
	said := ""
	if err != nil {
		said = err.Error()
	}
	k.book.Lock()
	was := k.said
	k.said = said
	k.book.Unlock()
	if said != "" && said != was {
		fmt.Fprintf(os.Stderr, "ledger: what happened in %s could not be read: %v\n", project, err)
	}
	if err != nil {
		s.Librarian.hear(project, nil, nil, nil, false, err)
	} else {
		k.read = began
	}
	if news || said != was {
		s.tells(project)
	}
	return err
}

// shows takes in what the server shows of its tickets, and says whether something of it is new. When
// all of them were read, what is not among them is gone.
func (k *kept) shows(issues []Issue, all bool) (news bool) {
	k.book.Lock()
	defer k.book.Unlock()
	news = k.asOf.IsZero()
	k.asOf = time.Now()
	before := k.tickets
	if all {
		k.tickets = make(map[int]Issue, len(issues))
		news = news || len(issues) != len(before)
	}
	for _, i := range issues {
		i.Text = "" // nobody needs it here, and it can be long
		was, there := before[i.Number]
		news = news || !there || was.Title != i.Title || was.Column != i.Column || was.Closed != i.Closed || was.Points != i.Points ||
			was.Type != i.Type || was.Proven != i.Proven || was.Comments != i.Comments || len(was.Labels) != len(i.Labels) || !slices.Equal(was.Assignees, i.Assignees)
		k.tickets[i.Number] = i
	}
	return news
}

// read says whether there is news.
func (s *Scribe) read(ctx context.Context, project string, k *kept, did []ledger.Event) (bool, error) {
	b, err := Open(s.stateDir, project)
	if err != nil {
		return false, err
	}
	at, from, now := b.issues.(history), string(b.at.kind), time.Now()

	holders := s.holders(project) // before the log is read, so what the log gets when one is given is in it
	log, err := s.events(ctx, project, k)
	if err != nil {
		return false, err
	}

	// All that the server had until the newest event of it was read together with that one.
	var since time.Time
	last := map[int]time.Time{} // when something was done to a ticket itself
	note := func(e ledger.Event) {
		if e.Data.Pull == 0 && e.From == from {
			last[e.Ticket] = later(last[e.Ticket], e.At)
		}
	}
	has := map[string]bool{}
	for _, e := range log {
		has[e.ID] = true
		if e.From == from {
			since = later(since, e.At)
		}
		note(e)
	}
	if !since.IsZero() {
		since = since.Add(-overlap)
	}
	asks, whole := since, now.Sub(k.whole) > wholeAgain
	if whole {
		asks = time.Time{}
	}
	issues, err := at.changed(ctx, asks)
	if err != nil {
		return false, b.explain(ctx, err, 0, false)
	}
	issues = b.asWritten(ctx, issues)
	shown := k.shows(issues, whole)
	if shown { // the history can take its time
		s.tells(project)
	}

	s.Librarian.hear(project, b, issues, nil, whole, nil)

	var news []ledger.Event
	add := func(e ledger.Event, id string) {
		if has[id] {
			return
		}
		has[id] = true
		e.ID, e.Project, e.From = id, project, cmp.Or(e.From, from)
		attribute(&e, did, holders)
		news = append(news, e)
		note(e)
	}
	there := map[int]bool{}
	for _, i := range issues {
		there[i.Number] = true
		by := ledger.By{Person: true}
		if name := WrittenBy(i.Text); name != "" {
			by = ledger.By{Agent: name}
		}
		add(ledger.Event{Ticket: i.Number, At: i.Created, By: by, Kind: ledger.TicketCreated}, ledger.ServerID(project, "issue", i.Number, "created"))
	}
	tickets := ledger.Tickets(log)
	isTicket := func(n int) bool { return there[n] || tickets[n].Come }

	// A server is asked for the history of one ticket after the other. That of a ticket that is as it was then has nothing new.
	asksOf := issues
	if !whole {
		asksOf = slices.DeleteFunc(slices.Clone(issues), func(i Issue) bool { return k.told[i.Number] == i.mark() })
	}
	happened, err := at.happened(ctx, asksOf, since)
	if err != nil {
		return shown, b.explain(ctx, err, 0, false)
	}
	for _, e := range happened {
		if isTicket(e.Ticket) {
			add(e, ledger.ServerID(project, "event", e.Data.Nr))
		}
	}
	// Who may not see the pull requests still gets the log of the tickets.
	if works, err := at.works(ctx, since); err != nil {
		fmt.Fprintf(os.Stderr, "ledger: the pull requests of %s could not be read: %v\n", project, err)
	} else {
		s.Librarian.hear(project, b, nil, works, false, nil)
		for _, w := range works {
			for _, n := range w.tickets() {
				if !isTicket(n) {
					continue
				}
				add(ledger.Event{Ticket: n, At: w.opened, Kind: ledger.WorkSubmitted, Data: ledger.Data{Pull: w.number}}, ledger.ServerID(project, "pull", w.number, "opened", n))
				if w.merged != nil {
					add(ledger.Event{Ticket: n, At: *w.merged, Kind: ledger.WorkBuilt, Data: ledger.Data{Pull: w.number}}, ledger.ServerID(project, "pull", w.number, "merged", n))
				}
			}
		}
	}

	tickets = ledger.Tickets(slices.Concat(log, news))
	before := ledger.Tickets(log)
	newest := map[int]time.Time{}
	for _, all := range [][]ledger.Event{log, news} {
		for _, e := range all {
			newest[e.Ticket] = later(newest[e.Ticket], e.At)
		}
	}
	for _, i := range issues {
		is := tickets[i.Number]
		is.Come = before[i.Number].Come
		// The list and the history of a server are two answers, and the older one says nothing new.
		if is.Come && last[i.Number].After(i.Updated) || b.at.dated() && now.Sub(i.Updated) < settles {
			continue
		}
		for _, e := range i.differs(is) {
			d := e.Data
			id := ledger.ServerID(project, "seen", i.Number, e.Kind, d.Points, d.Type, d.Back, d.How, e.At.UnixMilli())
			// It is different from all that the log has, so it came after that, whatever the clock of the
			// server says. The time is ours then, and no word of the server about how new its list is.
			if last := newest[i.Number]; is.Come && !e.At.After(last) {
				e.At, e.From = last.Add(time.Millisecond), ledger.Own
				newest[i.Number] = e.At
			}
			add(e, id)
		}
	}
	if whole {
		looked := 0
		for n, is := range before {
			if !is.Come || is.Shut || there[n] || looked >= mostGone {
				continue
			}
			looked++
			if i, err := b.read(ctx, n); err == nil && i.Number == n || err != nil && status(err) != http.StatusNotFound && status(err) != http.StatusGone {
				continue
			}
			add(ledger.Event{Ticket: n, At: now, Kind: ledger.TicketDropped, Data: ledger.Data{Why: "gone", Estimated: true}}, ledger.ServerID(project, "gone", n, last[n].UnixMilli()))
		}
	}
	// Whoever has a ticket works at it, whoever began with it: a lead that gave it away a moment later,
	// or a person on the Board.
	for n, is := range ledger.Tickets(slices.Concat(log, news)) {
		if by := holders[n]; is.Place() == ledger.InWork && by.Agent != "" && !is.With(by) {
			at := now
			if last := newest[n]; !at.After(last) {
				at = last.Add(time.Millisecond)
			}
			news = append(news, ledger.Event{ID: ledger.NewID(), At: at, Project: project, Ticket: n, Kind: ledger.WorkHandedOver, From: ledger.Own,
				Data: ledger.Data{To: by.Agent, ToID: by.ID, ToModel: by.Model, Why: ledger.Given}})
		}
	}
	// What is closed from now on is built, and proven when somebody has seen it work.
	if id := ledger.ServerID(project, "proofs"); !has[id] {
		news = append(news, ledger.Event{ID: id, At: now, Project: project, Kind: ledger.ProofsBegan, From: ledger.Own})
	}
	if err := s.log.Append(ctx, news...); err != nil {
		return shown, err
	}
	if whole {
		k.whole = now
	}
	k.book.Lock()
	k.logged = true
	k.book.Unlock()
	for _, i := range issues {
		if delete(k.told, i.Number); now.Sub(i.Updated) >= settles {
			k.told[i.Number] = i.mark()
		}
	}
	return shown || len(news) > 0, nil
}

// mark is another one after each thing that somebody did to a ticket. The time alone has seconds only.
func (i Issue) mark() string {
	is := fmt.Sprint(i.Updated.UnixNano(), i.Closed)
	for _, l := range i.Labels {
		is += "\n" + l.Name
	}
	return is
}

// asWritten is a list with the tickets as they are that were changed here a moment ago: the list of
// GitHub shows for a while what was before.
func (b *Board) asWritten(ctx context.Context, issues []Issue) []Issue {
	for _, number := range justWritten(b.at.api) {
		is, err := b.read(ctx, number)
		if err != nil {
			continue // the list has what there is to say about it
		}
		if at := slices.IndexFunc(issues, func(i Issue) bool { return i.Number == number }); at >= 0 {
			issues[at] = is
		} else {
			issues = append(issues, is)
		}
	}
	return issues
}

// attribute says who did what a server tells: whoever did it here at that time, and of work the
// agent that has the ticket.
func attribute(e *ledger.Event, did []ledger.Event, holders map[int]ledger.By) {
	for _, d := range did {
		if d.Ticket == e.Ticket && d.Kind == e.Kind && d.Data.Points == e.Data.Points && d.At.Sub(e.At).Abs() <= sameTime {
			e.By, e.Data.Why = d.By, cmp.Or(d.Data.Why, e.Data.Why)
			return
		}
	}
	if e.Kind == ledger.WorkStarted || e.Kind == ledger.WorkSubmitted {
		by := holders[e.Ticket]
		e.By.Agent, e.By.ID, e.By.Model = by.Agent, by.ID, by.Model
	}
}

// Signature is the line that Agenity puts under what an agent writes at a Git server.
var Signature = regexp.MustCompile("(?:\n|^)Written by the agent `([^`\n]*)` in Agenity\\.\\s*$")

// WrittenBy is the agent that wrote a text, "" when it was a person.
func WrittenBy(text string) string {
	if found := Signature.FindStringSubmatch(text); found != nil {
		return found[1]
	}
	return ""
}
