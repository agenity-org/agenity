package board

import (
	"cmp"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/limits"
	"github.com/agenity-org/agenity/internal/memory"
	"github.com/agenity-org/agenity/internal/poker"
	"github.com/agenity-org/agenity/internal/runtime"
)

// Dealer lets fresh agents say how big the tickets are that have no size yet (docs/adr/0035). Nobody waits
// for it: it looks at what the Scribe knows anyway, and it asks only subscriptions that have much room.
// The rules stand in internal/poker, and who can sit in internal/runtime/seat.go.
type Dealer struct {
	Scribe *Scribe
	Memory *memory.Keeper // where the code is, nil when nobody reads it
	Seats  Seats

	time   dealTimes
	mu     sync.Mutex
	rests  map[string]rest          // by the project
	looked map[string]time.Time     // the state of a ticket in which there was nothing to do, by project and number
	sizes  map[string]poker.Settled // what was changed for a ticket that is proven, by the same
}

func ticketAt(project string, ticket int) string { return fmt.Sprintf("%s#%d", project, ticket) }

// Seats are where somebody can sit.
type Seats interface {
	Free(repo string, now time.Time) []runtime.Seat // for the work in this repository
	SitDown(where runtime.Seat, briefing string) (Sitter, error)
}

// AtTheTable are the seats of a runtime.
type AtTheTable struct{ *runtime.Runtime }

func (t AtTheTable) Free(repo string, now time.Time) []runtime.Seat { return t.SeatsFree(repo, now) }

func (t AtTheTable) SitDown(where runtime.Seat, briefing string) (Sitter, error) {
	one, err := t.Runtime.SitDown(where, briefing)
	if err != nil {
		return nil, err // and no Sitter that is nil inside
	}
	return one, nil
}

// Sitter is one that sits there.
type Sitter interface {
	Ask(ctx context.Context, text string) (string, error)
	End() ledger.Tokens
}

type rest struct {
	until time.Time
	next  time.Duration
}

type dealTimes struct{ quiet, first, talk, again time.Duration }

const (
	mostFiles  = 4 // that are named for a ticket
	mostSizes  = 8 // proven tickets as the measure
	lookAgain  = 20 * time.Second
	sameSecond = 5 * time.Second // a Git server counts whole ones, so what was changed just now can change once more
	longRest   = 6 * time.Hour   // after hands that came to nothing
	thriftFrom = 1_000_000       // tokens of poker in a week. Before that nobody counts its share

	week = 7 * 24 * time.Hour
)

var usualTimes = dealTimes{quiet: time.Minute, first: 4 * time.Minute, talk: 2 * time.Minute, again: 10 * time.Minute}

// NewDealer is one that looks at what a Scribe knows.
func NewDealer(s *Scribe, m *memory.Keeper, seats Seats) *Dealer {
	return &Dealer{Scribe: s, Memory: m, Seats: seats, rests: map[string]rest{}, looked: map[string]time.Time{}, time: usualTimes, sizes: map[string]poker.Settled{}}
}

// Work deals until ctx ends, one hand after the other.
func (d *Dealer) Work(ctx context.Context, repos func() []string) {
	for {
		for _, repo := range repos() {
			if err := d.Look(ctx, repo); err != nil && ctx.Err() == nil {
				fmt.Fprintf(os.Stderr, "poker: %s: %v\n", repo, err)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(lookAgain):
		}
	}
}

// unsized is a ticket that needs a size.
type unsized struct {
	ledger.Ticket
	title string
	at    time.Time // when the server has changed it last
}

// waits are the tickets of a project that need a size and have been left alone for a moment. No server is
// asked for that.
func (d *Dealer) waits(project string, now time.Time) (all []unsized, known *standing) {
	k := d.Scribe.of(project)
	k.book.Lock()
	issues := make([]Issue, 0, len(k.tickets))
	for _, i := range k.tickets {
		issues = append(issues, i)
	}
	k.book.Unlock()
	known = d.Scribe.standing(project)
	for _, i := range issues {
		is := known.now(i)
		over := is.Shut || is.Built || is.Gone || is.Proven || is.Parked
		if is.Type == "incident" { // it is repaired first, and sized once it works again
			over = !is.Built || is.Gone || is.Proof == ledger.Closed
		}
		if is.Named && is.Points == 0 && !over && now.Sub(i.Updated) >= d.time.quiet {
			all = append(all, unsized{is, i.Title, i.Updated})
		}
	}
	slices.SortFunc(all, func(a, b unsized) int { return cmp.Compare(a.Number, b.Number) })
	return all, known
}

// Returned are the tickets that nobody could size, and that have none since. No server is asked.
func (d *Dealer) Returned(repo string) (numbers []int) {
	if d == nil || d.Scribe == nil {
		return nil
	}
	all, known := d.waits(runtime.RepoAddress(repo), time.Now())
	votes := ledger.Votes(known.events)
	for _, t := range all {
		if v, voted := votes[t.Number]; voted && v.Data.Points == 0 {
			numbers = append(numbers, t.Number)
		}
	}
	return numbers
}

// Look deals one hand for a project when tickets wait for a size.
func (d *Dealer) Look(ctx context.Context, repo string) error {
	project, now := runtime.RepoAddress(repo), time.Now()
	d.mu.Lock()
	rests := now.Before(d.rests[project].until)
	d.mu.Unlock()
	if rests {
		return nil
	}
	all, known := d.waits(project, now)
	all = slices.DeleteFunc(all, func(t unsized) bool {
		d.mu.Lock()
		defer d.mu.Unlock()
		return d.looked[ticketAt(project, t.Number)].Equal(t.at)
	})
	if len(all) == 0 {
		return nil
	}
	if _, err := d.Scribe.events(ctx, project, d.Scribe.of(project)); err != nil { // the votes of a moment ago too
		return d.rest(project, err)
	}
	known = d.Scribe.standing(project)
	b, err := Open(d.Scribe.stateDir, project)
	if err != nil {
		return nil // no account lets us in, and the page says so
	}
	free, votes := d.Seats.Free(repo, now), ledger.Votes(known.events)
	nothing := func(t unsized) {
		if now.Sub(t.at) < sameSecond {
			return
		}
		d.mu.Lock()
		defer d.mu.Unlock()
		d.looked[ticketAt(project, t.Number)] = t.at
	}
	var dealt []asks
	mostDealt := d.Scribe.Limits.Of(repo, limits.PokerHand)
	for _, t := range all {
		v, voted := votes[t.Number]
		if !voted && (len(free) == 0 || len(dealt) == mostDealt || len(dealt) > 0 && (dealt[0].is.Type == "incident") != (t.Type == "incident")) {
			continue // the next time
		}
		issue, err := b.Read(ctx, t.Number)
		if err != nil {
			return d.rest(project, err)
		}
		sum := sumOf(issue)
		switch same := voted && v.Data.Sum == sum; {
		case issue.Points != 0 || issue.Proven == "": // the next reading has it
		case same && v.Data.Points > 0 && !sized(known, v): // it broke off before the size stood at the ticket
			if err := d.writes(ctx, b, project, t.Number, v.Data.Points); err != nil {
				return d.rest(project, err)
			}
		case same: // it goes back as it is, or somebody has taken its size away
			nothing(t)
		case len(free) > 0 && len(dealt) < mostDealt:
			dealt = append(dealt, asks{issue, t.Ticket, sum})
		}
	}
	if len(dealt) == 0 {
		return nil
	}
	return d.rest(project, d.hand(ctx, b, project, known, free, dealt))
}

// sized says whether the ticket had a size after this vote.
func sized(known *standing, v ledger.Event) bool {
	return slices.ContainsFunc(known.events, func(e ledger.Event) bool {
		return e.Ticket == v.Ticket && e.Kind == ledger.TicketSized && e.Learned.After(v.Learned) // At can be of another clock
	})
}

// asks is a ticket in a hand.
type asks struct {
	Issue
	is  ledger.Ticket
	sum string
}

func sumOf(i Issue) string {
	return fmt.Sprintf("%x", sha256.Sum256(fmt.Appendf(nil, "%q %q", i.Title, i.Text)))[:16]
}

// rest lets a project alone for a while after something went wrong, each time for longer.
func (d *Dealer) rest(project string, why error) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if why == nil {
		delete(d.rests, project)
		return nil
	}
	next := min(max(d.rests[project].next*2, d.time.again), longRest)
	if no := (Refusal{}); errors.As(why, &no) && no.Status == http.StatusForbidden {
		next = longRest
	}
	d.rests[project] = rest{time.Now().Add(next), next}
	return why
}

// place is a seat in a hand.
type place struct {
	Sitter
	name string // at the table
	on   runtime.Seat
}

// hand lets them say it, and writes what comes out.
func (d *Dealer) hand(ctx context.Context, b *Board, project string, known *standing, free []runtime.Seat, dealt []asks) error {
	ways := []poker.Question{poker.Count, poker.Compare}
	if used, all := ledger.PokerUses(known.events, time.Now().Add(-week)); dealt[0].is.Type == "incident" || used > thriftFrom && used*100 > all*int64(d.Scribe.Limits.Of(project, limits.PokerShare)) {
		ways = ways[1:]
	}
	var tickets []poker.Ticket
	for _, a := range dealt {
		tickets = append(tickets, d.ticket(ctx, project, a))
	}
	h := poker.Deal(tickets, d.measure(ctx, project, known, dealt))
	var places []*place
	used := map[string]ledger.Tokens{} // by the model
	defer func() {
		for _, p := range places {
			p.End() // when it breaks off
		}
	}()
	sit := func(q poker.Question, on runtime.Seat) error {
		one, err := d.Seats.SitDown(on, poker.Briefing(q))
		if err != nil {
			return err
		}
		p := &place{one, string(q), on}
		places = append(places, p)
		h.Sit(p.name, q)
		return nil
	}
	var last error
	for i, on := range apart(free, len(ways)) {
		if err := sit(ways[i], on); err != nil {
			last = err // the other one can say it alone
		}
	}
	if len(places) == 0 {
		return last
	}
	last = cmp.Or(d.round(ctx, h, places, d.time.first), last)
	if h.Talk() {
		if err := sit(poker.Risk, third(free, places)); err != nil {
			last = err
		}
		last = cmp.Or(d.round(ctx, h, places, d.time.talk), last)
	}
	if ctx.Err() != nil {
		return ctx.Err() // it is dealt anew
	}
	out, of := h.Reveal(), map[string]string{}
	for _, p := range places {
		of[p.name] = p.on.Name
		sum, more := used[p.on.Name], p.End()
		used[p.on.Name] = ledger.Tokens{Calls: sum.Calls + more.Calls, In: sum.In + more.In, Cached: sum.Cached + more.Cached, Out: sum.Out + more.Out}
	}
	places = nil
	if err := d.books(ctx, project, dealt, used); err != nil {
		last = err
	}
	for _, o := range out {
		at := slices.IndexFunc(dealt, func(a asks) bool { return a.Number == o.Ticket.Number })
		if err := d.keeps(ctx, b, project, dealt[at], o, of); err != nil {
			last = err
		}
	}
	if len(out) > 0 && errors.As(last, new(*silent)) { // somebody has said it all the same
		return nil
	}
	return last
}

// apart are so many of these seats, of makers that are as different as they can be. Two on one
// subscription are one voice, so there is never a second one.
func apart(free []runtime.Seat, most int) []runtime.Seat {
	first := free[0]
	if most < 2 {
		return free[:1]
	}
	for _, differs := range []func(s runtime.Seat) bool{
		func(s runtime.Seat) bool { return s.Maker != first.Maker },
		func(s runtime.Seat) bool { return s.Account != first.Account },
	} {
		if at := slices.IndexFunc(free, differs); at >= 0 {
			return []runtime.Seat{first, free[at]}
		}
	}
	return free[:1]
}

// third is where the third one sits: at another maker, else on another subscription, else on the one with
// the most room.
func third(free []runtime.Seat, places []*place) runtime.Seat {
	for _, same := range []func(a, b runtime.Seat) bool{
		func(a, b runtime.Seat) bool { return a.Maker == b.Maker },
		func(a, b runtime.Seat) bool { return a.Account == b.Account },
	} {
		if at := slices.IndexFunc(free, func(s runtime.Seat) bool {
			return !slices.ContainsFunc(places, func(p *place) bool { return same(p.on, s) })
		}); at >= 0 {
			return free[at]
		}
	}
	return free[0]
}

// silent is why somebody has no card.
type silent struct{ error }

// round asks all of them at once and waits for their cards.
func (d *Dealer) round(ctx context.Context, h *poker.Hand, places []*place, length time.Duration) error {
	ctx, end := context.WithTimeout(ctx, length)
	defer end()
	errs := make([]error, len(places))
	var all sync.WaitGroup
	for i, p := range places {
		all.Go(func() {
			if err := asked(ctx, h, p); err != nil {
				errs[i] = &silent{err}
			}
		})
	}
	all.Wait()
	return errors.Join(errs...)
}

func asked(ctx context.Context, h *poker.Hand, p *place) error {
	text, err := h.Packet(p.name)
	if err != nil {
		return err
	}
	for range 2 {
		words, wrong := p.Ask(ctx, text)
		if wrong != nil {
			return wrong
		}
		votes, wrong := poker.Read(words)
		if wrong == nil {
			wrong = h.Vote(p.name, votes)
		}
		if err = wrong; err == nil {
			return nil
		}
		text = poker.Again(err)
	}
	return fmt.Errorf("%s gave no cards: %w", p.on.Name, err)
}

// ticket is one as the seats get it.
func (d *Dealer) ticket(ctx context.Context, project string, a asks) poker.Ticket {
	text := strings.TrimSpace(Signature.ReplaceAllString(WithProvenWhen(a.Text, ""), ""))
	t := poker.Ticket{Number: a.Number, Title: a.Title, Type: a.is.Type, Text: text, Proven: a.Proven}
	files, err := d.code(ctx, project, poker.Blind(t))
	if err != nil {
		t.NotLooked = "it could not be read"
		if errors.Is(err, memory.ErrNotRead) {
			t.NotLooked = err.Error()
		}
	}
	for _, f := range files {
		t.Files = append(t.Files, poker.File{Path: f.Name, Lines: f.Lines})
	}
	return t
}

func (d *Dealer) code(ctx context.Context, project string, t poker.Ticket) ([]memory.CodeFile, error) {
	if d.Memory == nil {
		return nil, memory.ErrNotRead
	}
	return d.Memory.Code(ctx, project, t.Title+"\n"+t.Text+"\n"+t.Proven, mostFiles)
}

// measure are proven tickets of all sizes, the newest first: one of each, and then what there is. Not one that Agenity itself has
// put there: nobody has looked at how big that is.
func (d *Dealer) measure(ctx context.Context, project string, known *standing, dealt []asks) (all []poker.Settled) {
	k := d.Scribe.of(project)
	proven := map[int][]ledger.Ticket{}
	for _, t := range known.tickets {
		if _, is := poker.CardOf(fmt.Sprint(t.Points)); is && t.Proven && !t.Own && t.Points > 0 && !slices.ContainsFunc(dealt, func(a asks) bool { return a.Number == t.Number }) {
			proven[t.Points] = append(proven[t.Points], t)
		}
	}
	var take []ledger.Ticket
	for _, some := range proven {
		slices.SortFunc(some, func(a, b ledger.Ticket) int { return cmp.Compare(b.Number, a.Number) })
	}
	for n := 0; len(take) < mostSizes; n++ {
		had := len(take)
		for _, points := range []int{1, 2, 3, 5, 8} {
			if n < len(proven[points]) && len(take) < mostSizes {
				take = append(take, proven[points][n])
			}
		}
		if len(take) == had {
			break
		}
	}
	slices.SortStableFunc(take, func(a, b ledger.Ticket) int { return cmp.Compare(a.Points, b.Points) })
	for _, t := range take {
		k.book.Lock()
		title := k.tickets[t.Number].Title
		k.book.Unlock()
		if title == "" {
			continue
		}
		s := d.changed(ctx, project, known, t.Number)
		s.Number, s.Title, s.Type, s.Points = t.Number, title, t.Type, t.Points
		all = append(all, s)
	}
	return all
}

// changed is how much the commits changed that name a ticket, or its pull requests.
func (d *Dealer) changed(ctx context.Context, project string, known *standing, ticket int) (s poker.Settled) {
	d.mu.Lock()
	s, had := d.sizes[ticketAt(project, ticket)]
	d.mu.Unlock()
	if had || d.Memory == nil {
		return s
	}
	for _, number := range append([]int{ticket}, pullsOf(known.events, ticket)...) {
		files, added, removed, err := d.Memory.Changed(ctx, project, number)
		if err != nil {
			return s // it was not read yet
		}
		if files > 0 {
			s = poker.Settled{Files: fmt.Sprint(files), Added: added, Removed: removed}
			break
		}
	}
	d.mu.Lock()
	d.sizes[ticketAt(project, ticket)] = s
	d.mu.Unlock()
	return s
}

// books writes what the hand has used, each ticket its part.
func (d *Dealer) books(ctx context.Context, project string, dealt []asks, used map[string]ledger.Tokens) error {
	var events []ledger.Event
	for model, t := range used {
		if t == (ledger.Tokens{}) {
			continue // the program does not say it
		}
		n := int64(len(dealt))
		for i, a := range dealt {
			part := func(all int64) int64 { // the first ones have what is left over
				if int64(i) < all%n {
					return all/n + 1
				}
				return all / n
			}
			events = append(events, ledger.Event{ID: ledger.NewID(), At: time.Now(), Project: project, From: ledger.Own, Ticket: a.Number, By: ledger.By{Model: model}, Kind: ledger.TokensUsed,
				Data: ledger.Data{Activity: ledger.Poker, Calls: part(t.Calls), In: part(t.In), Cached: part(t.Cached), Out: part(t.Out)}})
		}
	}
	if len(events) == 0 {
		return nil
	}
	return d.Scribe.Log().Append(ctx, events...)
}

// keeps writes what came out for a ticket: the reasons as a comment, the cards into the log, and the size as
// the label. When it breaks off before the label, Look goes on with that.
func (d *Dealer) keeps(ctx context.Context, b *Board, project string, a asks, o poker.Outcome, of map[string]string) error {
	now, err := b.Read(ctx, a.Number)
	if err != nil {
		return err
	}
	if sumOf(now) != a.sum { // they have voted on another text
		return nil
	}
	note, err := b.once(ctx, now, saysVote(o, of, now.Points))
	if err != nil {
		return err
	}
	var cards []ledger.Card
	for _, c := range o.Cast {
		cards = append(cards, ledger.Card{Question: string(c.Question), Model: of[c.Seat], Card: poker.Name(c.Card), Round: c.Round})
	}
	if err := d.Scribe.Says(ctx, project, ledger.Event{Ticket: a.Number, Kind: ledger.TicketVoted, Data: ledger.Data{Cards: cards, Points: o.Size, Note: note, Sum: a.sum}}); err != nil {
		return err
	}
	if o.Size == 0 || now.Points != 0 { // the person was faster, and their word counts
		return nil
	}
	return d.writes(ctx, b, project, a.Number, o.Size)
}

func (d *Dealer) writes(ctx context.Context, b *Board, project string, ticket, points int) error {
	d.Scribe.Did(project, ledger.Event{Ticket: ticket, Kind: ledger.TicketSized, Data: ledger.Data{Points: points}})
	err := b.Estimate(ctx, ticket, points)
	if err == nil {
		d.Scribe.Look(ctx, project, ticket)
	}
	return err
}

var asksWhat = map[poker.Question]string{poker.Count: "How much changes?", poker.Compare: "Which proven ticket is like it?", poker.Risk: "What can go wrong?"}

// PokerBegins is how the comment with the reasons begins.
const PokerBegins = "**Poker: "

// saysVote is that comment. stands is a size that somebody else has given meanwhile.
func saysVote(o poker.Outcome, of map[string]string, stands int) string {
	var b strings.Builder
	switch {
	case o.Size > 0:
		fmt.Fprintf(&b, PokerBegins+"%s.**", manyPoints(o.Size))
	default:
		b.WriteString(PokerBegins + "no size.** It goes back.")
	}
	if stands > 0 {
		fmt.Fprintf(&b, " Somebody has said %d meanwhile, and that counts.", stands)
	}
	rounds := o.Cast[len(o.Cast)-1].Round
	switch first := slices.IndexFunc(o.Cast, func(c poker.Cast) bool { return c.Round > 1 }); {
	case len(o.Cast) == 1 && o.Asked == 1:
		b.WriteString(" One agent has said it: there was room for one voice only.")
	case len(o.Cast) == 1:
		b.WriteString(" One agent has said it. The other one gave no card in time.")
	case first < 0:
		b.WriteString(" Two agents have said it, and neither has seen the card of the other one.")
	default:
		b.WriteString(" The first two cards were far apart. So a third agent came, and all have read the two reasons and said it once more.")
	}
	for round := 1; round <= rounds; round++ {
		b.WriteString("\n")
		if rounds > 1 {
			b.WriteString([]string{"\nFirst:\n", "\nOnce more:\n"}[round-1])
		}
		for _, c := range o.Cast {
			if c.Round == round {
				b.WriteString("\n" + saysCard(ledger.Card{Question: string(c.Question), Model: of[c.Seat], Card: poker.Name(c.Card)}) + quiet(c.Because))
			}
		}
	}
	if missing := o.Missing(); o.Size == 0 && len(missing) > 0 {
		b.WriteString("\n\n" + isMissing + "\n")
		for _, m := range missing {
			b.WriteString("\n- " + quiet(m))
		}
	}
	return b.String() + "\n\nWritten by the agent `" + runtime.Itself + "` in Agenity."
}

const isMissing = "What is missing before it can be sized:"

// saysCard is how the line of a card begins, before the reason.
func saysCard(c ledger.Card) string {
	return fmt.Sprintf("- %s **%s** (%s): ", asksWhat[poker.Question(c.Question)], c.Card, c.Model)
}

// readsVote takes the reasons out of a comment that saysVote has written, one for each card and in their
// order, and what is missing. What somebody has changed in it at the Git server is left out.
func readsVote(text string, cards []ledger.Card) (because, missing []string) {
	because = make([]string, len(cards))
	at, lacks := 0, false
	for line := range strings.SplitSeq(text, "\n") {
		line = strings.ReplaceAll(strings.TrimRight(line, " \r"), "\u200b", "")
		switch {
		case line == isMissing:
			lacks = true
		case lacks && strings.HasPrefix(line, "- "):
			missing = append(missing, line[2:])
		case at < len(cards) && strings.HasPrefix(line, saysCard(cards[at])):
			because[at] = strings.TrimPrefix(line, saysCard(cards[at]))
			at++
		}
	}
	return because, missing
}

func manyPoints(n int) string {
	if n == 1 {
		return "1 point"
	}
	return fmt.Sprintf("%d points", n)
}

// quiet is a sentence of a model that calls nobody by their name at the Git server.
func quiet(text string) string {
	return strings.ReplaceAll(strings.Join(strings.Fields(text), " "), "@", "@\u200b")
}
