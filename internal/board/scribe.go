package board

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/agenity-org/agenity/internal/forge"
	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/limits"
	"github.com/agenity-org/agenity/internal/persistence"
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
	// Outside is the branch that has the change of a ticket while the main branch does not have it, "" for none or when nobody
	// knows. What was pushed before merged is in. Nil where no work is checked. See internal/delivery.
	Outside func(ctx context.Context, repo string, number int, merged time.Time) string
	// ReadsAgain is the commit of a branch that is read a second time, "" for none, and Reviewed hears what a person has said about that one at
	// the Git server: it must not wait for the Scribe. Nil where no work is checked. See internal/delivery.
	ReadsAgain func(project, branch string) (commit string)
	Reviewed   func(project, branch, commit string, is Review)
	Plans      persistence.PlanRepository // see KeepPlans
	Desk       PlanDesk
	Limits     limits.Reads // of the work, by the repository
	// TakesFlow gets how long a person has chosen the sprints of a project before that was a limit, 0 for none of them. Without it the
	// log alone says how long they are, see follows.
	TakesFlow func(ctx context.Context, repo string, hours int) error

	mu    sync.Mutex
	repos map[string]*kept
	news  func(project string)
	done  func(project string, epic Epic, tickets int) // see OnEpicDone
	dear  func(project string, is ledger.Costly)       // see OnCostly
	clock *time.Location                               // see Clock
}

// kept is what the Scribe knows of a repository. Scribe.mu guards what has no lock of its own.
type kept struct {
	reading  sync.Mutex    // held while the server is asked
	asked    time.Time     // when that was the last time
	answers  chan struct{} // closed when the one that a page began is over, see Known
	did      []ledger.Event
	soon     *time.Timer
	wished   time.Time             // since when somebody waits for it, zero when nobody does
	turns    map[int]chan struct{} // by ticket, see turn
	whole    time.Time             // when each ticket was looked at; reading guards it, and these two
	read     time.Time             // when the last reading of the project began that went well
	marks    map[int]mark          // see unread
	reviewed map[int]time.Time     // when a pull request had changed whose reviews were read; reading guards it

	adds sync.Mutex // held by whoever looks what the log has and then adds to it

	book     sync.Mutex
	events   []ledger.Event // the log
	has      map[string]bool
	newest   time.Time         // learned
	alone    []ledger.Event    // those of them that the next reading of the project writes down, see readsOne
	pulled   time.Time         // when the newest pull request was changed that was read with the project
	tickets  map[int]Issue     // as the server showed them last, without their text
	looked   map[int]time.Time // when one of them was read alone, see Look
	epics    map[int]Epic      // as the server showed them last, by their numbers
	epicPage epicPage
	asOf     time.Time                   // when that was
	logged   bool                        // all that had happened was read once, and is in the log
	said     string                      // what went wrong the last time
	counted  map[string]*ledger.Counting // by where a day ends; see Known
	stood    *standing                   // see Table

	foretells sync.Mutex
	end       *ledger.When // see End
	endOf     [2]int64     // the hour, and how many events

	judges sync.Mutex
	scored map[string]*scored // by where a day ends, see Scores

	plans planned // see KeepPlans

	weighs map[int]bool // tickets that have used tokens and are looked at now, nil while nobody does. The Scribe's mu guards it
}

type scored struct {
	ledger.Judge
	is *ledger.Scores
	of scoredOf
}

type scoredOf struct {
	hour   int64
	events int
	counts string // State.Of
	few    int    // State.Few
}

const (
	eachTime   = 5 * time.Minute  // the servers are asked again
	atOnce     = 3 * time.Second  // after somebody did something here
	atLatest   = 15 * time.Second // also when they do more and more
	wholeAgain = 6 * time.Hour    // also what nobody has changed is looked at, so what is gone is found
	overlap    = time.Hour        // of the lists that is read twice: a list can be behind, and a clock
	settles    = 2 * time.Minute  // until then the history of a server can miss what its list shows
	sameTime   = 2 * time.Minute  // what was done here and what the server tells are one thing
	mostGone   = 20               // tickets that are looked for one by one
	longest    = 3 * time.Minute  // for one repository
)

// NewScribe is one for the accounts in a state folder.
func NewScribe(stateDir string, log ledger.Log, holders func(repo string) map[int]ledger.By) *Scribe {
	return &Scribe{stateDir: stateDir, log: log, holders: holders, repos: map[string]*kept{}}
}

func (s *Scribe) of(project string) *kept {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.repos[project] == nil {
		s.repos[project] = &kept{has: map[string]bool{}, tickets: map[int]Issue{}, looked: map[int]time.Time{}, turns: map[int]chan struct{}{}}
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
	if err == nil {
		o.by.weigh(events)
	}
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
	switch now := time.Now(); {
	case k.soon == nil:
		k.wished = now
		k.soon = time.AfterFunc(atOnce, func() {
			s.mu.Lock()
			k.wished = time.Time{}
			s.mu.Unlock()
			_ = s.readNow(project)
		})
	case k.wished.IsZero():
		k.wished = now
		k.soon.Reset(atOnce)
	case now.Sub(k.wished) < atLatest:
		k.soon.Reset(atOnce)
	}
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
	s.mu.Unlock()

	news, err := s.read(ctx, project, k)
	if err != nil && errors.Is(ctx.Err(), context.Canceled) {
		return err // whoever asked has gone, or Agenity ends: that says nothing about the server
	}
	if err == nil {
		k.read = began
	}
	if s.answered(project, k, err) || news {
		s.tells(project)
	}
	return err
}

// answered notes whether the server of a project answers, for the pages that show what is known, and says whether that
// is news.
func (s *Scribe) answered(project string, k *kept, err error) (news bool) {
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
	}
	return said != was
}

// shows takes in what the server shows of its tickets, and says whether something of it is new. When
// all of them were read, what is not among them is gone. One that was read alone after this list was asked
// for stays as it was read there, unless the list has it newer.
func (k *kept) shows(issues []Issue, all bool, asked time.Time) (news bool) {
	k.book.Lock()
	defer k.book.Unlock()
	news = k.asOf.IsZero()
	k.asOf = time.Now()
	before, had, newer := k.tickets, len(k.tickets), map[int]Issue{}
	for n, at := range k.looked {
		if i, there := before[n]; there && at.After(asked) {
			newer[n] = i
		} else {
			delete(k.looked, n)
		}
	}
	if all {
		k.tickets = make(map[int]Issue, len(issues))
		maps.Copy(k.tickets, newer)
	}
	for _, i := range issues {
		if is, there := newer[i.Number]; there && !i.Updated.After(is.Updated) {
			continue
		}
		i.Text = "" // nobody needs it here, and it can be long
		was, there := before[i.Number]
		news = news || !there || was.Title != i.Title || was.Column != i.Column || was.Closed != i.Closed || was.Points != i.Points ||
			was.Type != i.Type || was.Proven != i.Proven || was.Comments != i.Comments || len(was.Labels) != len(i.Labels) || !slices.Equal(was.Assignees, i.Assignees) || was.epic() != i.epic()
		k.tickets[i.Number] = i
	}
	return news || all && len(k.tickets) != had
}

// asWritten is a list with the tickets as they are that were changed here a moment ago, where the list of
// the server shows for a while what was before.
func (b *Board) asWritten(ctx context.Context, issues []Issue) []Issue {
	late, is := b.git.(forge.Late)
	if !is {
		return issues
	}
	for _, number := range late.Written() {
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
		if d.Ticket == e.Ticket && d.Kind == e.Kind && d.Data.Points == e.Data.Points && (e.Data.Type == "" || d.Data.Type == e.Data.Type) && d.At.Sub(e.At).Abs() <= sameTime {
			e.By, e.Data.Why = d.By, cmp.Or(d.Data.Why, e.Data.Why)
			return
		}
	}
	if e.Kind == ledger.WorkStarted || e.Kind == ledger.WorkSubmitted {
		by := holders[e.Ticket]
		e.By.Agent, e.By.ID, e.By.Model, e.By.Role = by.Agent, by.ID, by.Model, by.Role
	}
}

// Signature is the line that Agenity puts under what an agent writes at a Git server.
var Signature = regexp.MustCompile("(?:\n|^)Written by the agent `([^`\n]*)` in Agenity\\.\\s*$")

// SignedBy puts that line under a text. The name stands as code, so that one with an @ in it calls nobody there.
func SignedBy(text, agent string) string {
	return strings.TrimSpace(text + "\n\nWritten by the agent `" + strings.ReplaceAll(agent, "`", "'") + "` in Agenity.")
}

// byAutomation is the line under a ticket that an automation has made (docs/adr/0060). It says the same in every Agenity:
// two of them can work on one repository, and neither has the log of the other.
var byAutomation = regexp.MustCompile("(?m)^Written by the automation `[^`\n]*` in Agenity, run [0-9A-Za-z-]+\\.\\s*$")

// SignedByAutomation puts that line under a text. run is the ID of what it did.
func SignedByAutomation(text, name, run string) string {
	return strings.TrimSpace(text + "\n\nWritten by the automation `" + strings.ReplaceAll(name, "`", "'") + "` in Agenity, run " + run + ".")
}

// OfAutomation says whether an automation of any Agenity has written a text.
func OfAutomation(text string) bool { return byAutomation.MatchString(text) }

// WrittenBy is the agent that wrote a text, "" when it was a person.
func WrittenBy(text string) string {
	if found := Signature.FindStringSubmatch(text); found != nil {
		return found[1]
	}
	return ""
}
