package runtimehttp

import (
	"cmp"
	"context"
	"fmt"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/agenity-org/agenity/internal/board"
	checks "github.com/agenity-org/agenity/internal/delivery"
	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/limits"
	"github.com/agenity-org/agenity/internal/people"
	"github.com/agenity-org/agenity/internal/runtime"
)

// The numbers of Home, for one project or for all of them (docs/adr/0066): how much is done and of how much, what has moved
// since the person was there last, today and in seven days, what came in since the first plan, and when it ends. Each number
// is counted in internal/ledger. The page and the apps only look them up, and all three stretches of time are in one answer:
// whoever switches from one to another waits for nothing.

// The stretches of time that a person can choose.
const (
	sinceVisit = "visit"
	sinceToday = "today"
	sinceAWeek = "week"
)

type numbers struct {
	Now   time.Time            `json:"now"`
	Past  bool                 `json:"past,omitempty"`
	Since map[string]time.Time `json:"since"`                 // of the stretches. A moment that is over has no visit
	First bool                 `json:"first_visit,omitempty"` // they have not been here before, so it is one day

	Projects []numbersOf   `json:"projects"`
	Together *numbersOf    `json:"together,omitempty"` // of all that count in points, when there are several
	Without  int           `json:"without,omitempty"`  // so many are not in it: nobody has sized a ticket there
	Waits    *waitsInShort `json:"waits,omitempty"`    // for other projects (docs/adr/0054)

	Price ledger.Price  `json:"price"`           // of all of them
	Once  *ledger.Once  `json:"once,omitempty"`  // what their tokens of the last days went into
	Looks *looksOf      `json:"looks,omitempty"` // who looked at their work in the last days
	Took  []ledger.Took `json:"took,omitempty"`  // from when somebody took a ticket to its proof
	On    []workedOn    `json:"on,omitempty"`    // whose subscription has worked
	Old   int64         `json:"on_nobody_knows,omitempty"`

	// For one project.
	Days     []aDay         `json:"days,omitempty"`
	Finished []finished     `json:"finished,omitempty"`
	Many     map[string]int `json:"many,omitempty"` // finished in each stretch: more than the list has room for
}

// numbersOf is one project. Everything is in Unit.
type numbersOf struct {
	Name    string    `json:"name,omitempty"`
	Unit    string    `json:"unit"`              // "points", or "tickets" while nobody has sized one
	Trouble string    `json:"trouble,omitempty"` // why there is nothing: noTickets, notToldNow or notReadNow
	Of      int       `json:"of"`
	Done    int       `json:"done"`
	Left    int       `json:"left"`
	Guessed int       `json:"guessed,omitempty"` // of Of
	AsOf    time.Time `json:"as_of,omitzero"`    // its Git server does not answer, and this is how it was then
	Tickets [2]int    `json:"tickets"`           // done, and of how many

	Line     *leftLine               `json:"line,omitempty"`
	Moved    map[string]ledger.Moved `json:"moved,omitempty"`
	Sprint   *ledger.Running         `json:"sprint,omitempty"`
	Velocity *ledger.Velocity        `json:"velocity,omitempty"`
	End      *ledger.End             `json:"end,omitempty"`
	Plans    []aPlan                 `json:"plans,omitempty"`      // the first one first
	NoPlan   *ledger.FirstPlan       `json:"first_plan,omitempty"` // why there is none
	Came     *ledger.Moved           `json:"came,omitempty"`       // since the first plan
	Scores   []aScore                `json:"scores,omitempty"`
	Price    *ledger.Price           `json:"price,omitempty"`
	Once     *onceOf                 `json:"once,omitempty"`

	// What the sums of several projects are made of.
	repo   string
	per    int
	course ledger.Course
	cost   ledger.Tally
	took   []ledger.Took
	on     map[string]int64
	looks  *looksOf
}

// looksOf is who looks at the work, and how often that finds something (docs/adr/0081).
type looksOf struct {
	Days int            `json:"days"` // it is of the last ones
	By   []ledger.Looks `json:"by"`
}

const (
	noTickets  = "none"    // it has no repository
	notToldNow = "unknown" // nobody can say now which one it has
	notReadNow = "unread"  // its log cannot be read
)

// leftLine is what was left from From until To, at even distances.
type leftLine struct {
	From time.Time `json:"from"`
	To   time.Time `json:"to"`
	Left []int     `json:"left"`
}

type aPlan struct {
	Number  int       `json:"nr"`
	State   string    `json:"state"` // see board.PlanStands
	At      time.Time `json:"at"`
	Of      int       `json:"of"`
	Left    int       `json:"left"`
	Tickets int       `json:"tickets"`
	Ends    time.Time `json:"ends,omitzero"`    // not there while nobody can say it
	Spread  int       `json:"spread,omitempty"` // seconds: so far away an end can be and still be as planned
}

// onceOf is how much of the work of a project was not done again (docs/adr/0081): in the last days, as its score says it, and in
// each of the last sprints.
type onceOf struct {
	ledger.Once
	Whole bool             `json:"whole,omitempty"` // nothing was used in the last days: it is that of all days
	Since time.Time        `json:"since,omitzero"`  // from when on a repair of our own work brings no points, where that was not always so
	Few   int              `json:"few"`             // of fewer finished tickets a number has no colour
	Tell  int              `json:"tell"`            // over so many of 100 whoever leads hears it,
	Stop  int              `json:"stop"`            // and over so many nothing new begins at that place
	Last  []ledger.Stretch `json:"last"`
	List  []doneAgain      `json:"list,omitempty"` // for one project: the tickets behind it, the dearest first
	Many  int              `json:"many,omitempty"` // and so many there are
	Shut  []checks.Shut    `json:"shut,omitempty"` // the places where nothing new begins now

	since time.Time
	is    ledger.State
}

type doneAgain struct {
	homeTicket
	ledger.Anew
}

type aScore struct {
	Axis  string `json:"axis"`
	Score *int   `json:"score,omitempty"`
	Of    *int   `json:"of,omitempty"` // it is made of so many finished tickets, which are too few for a colour
}

type workedOn struct {
	ID     string `json:"id"`
	Name   string `json:"name,omitempty"`  // "" when it is not here any more
	Whose  string `json:"whose,omitempty"` // another person's
	Tokens int64  `json:"tokens"`
}

// aDay is what was done and what came in between one midnight and the next, or now.
type aDay struct {
	Day  string `json:"day"`
	Done int    `json:"done"`
	Came int    `json:"came"`
	Left int    `json:"left"`
}

type finished struct {
	homeTicket
	Kind   string    `json:"kind"`
	Points int       `json:"points"`
	By     string    `json:"by,omitempty"`
	At     time.Time `json:"at"`
	In     []string  `json:"in"` // the stretches
}

const (
	numbersLine  = 48
	numbersDays  = 14
	mostFinished = 300
	mostAgain    = 100
)

// numbers answers GET /api/v1/progress. ?project= names one, else it is all that whoever asks sees; ?at= is a moment that is
// over and ?zone= says where a day begins. A project that is not there and one that is not theirs get the same answer.
func (s *Server) numbers(w http.ResponseWriter, r *http.Request) {
	if !s.keepsChats(w) {
		return
	}
	now, past, ok := s.momentOf(w, r)
	if !ok {
		return
	}
	if r.URL.Query().Get("zone") != "" {
		now = now.In(zone(r))
		if !past {
			s.Scribe.Clock(now.Location())
		}
	}
	agents := s.whoIsWhere(r.Context())
	names, where := s.itsTeams(r.Context(), agents), allProjects
	one := r.URL.Query().Has("project")
	if one {
		if where = r.URL.Query().Get("project"); !slices.Contains(names, where) {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": fmt.Sprintf("There is no project %q any more.", where)})
			return
		}
		names = []string{where}
	}
	names = slices.DeleteFunc(names, func(name string) bool { return aProject{name: name}.isNone() })
	answer := numbers{Now: now, Past: past, Projects: make([]numbersOf, len(names))}
	answer.Since = map[string]time.Time{sinceToday: time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()), sinceAWeek: now.AddDate(0, 0, -7)}
	if !past {
		visit := s.rt.ForYou().Since(s.who(r.Context()), where, now)
		if answer.First = visit.IsZero(); answer.First {
			visit = now.Add(-24 * time.Hour)
		}
		answer.Since[sinceVisit] = visit.In(now.Location())
		answer.Waits = s.waitsNow(func(name string) bool {
			if one {
				return name == where
			}
			return s.sees(r.Context(), name)
		})
	}
	var all sync.WaitGroup
	for i, name := range names {
		all.Go(func() { answer.Projects[i] = s.numbersOf(r.Context(), name, agents[name], answer.Since, now, past) })
	}
	all.Wait()
	answer.sum(now)
	answer.On, answer.Old = s.whoseWork(r.Context(), answer)
	if one && len(names) == 1 {
		s.inOne(r.Context(), &answer, now)
	}
	writePacked(w, r, answer)
}

func (s *Server) numbersOf(ctx context.Context, name string, agents []anAgent, since map[string]time.Time, now time.Time, past bool) numbersOf {
	n := numbersOf{Name: name, Unit: "points", per: 1}
	lead := s.rt.Raci(name).Lead
	repo, unknown := s.repoOfProject(agents, lead)
	switch {
	case unknown != nil:
		n.Trouble = notToldNow
		return n
	case repo == "" || s.Scribe == nil:
		n.Trouble = noTickets
		return n
	}
	is, err := s.Scribe.Known(ctx, repo, false, now)
	var plans []board.Plan
	if err == nil {
		plans, err = s.Scribe.PlansOf(ctx, repo, now)
	}
	sprints := board.Sprints{}
	if err == nil {
		sprints, err = s.Scribe.SprintsOf(ctx, repo, now)
	}
	if err != nil {
		n.Trouble = notReadNow
		return n
	}
	if is.Said != "" && !past && is.Course.At(now) < 0 { // its history has never been read: a zero would say that there is no work
		n.Trouble = notReadNow
		return n
	}
	n.repo, n.course, n.cost = runtime.RepoAddress(repo), is.Course, is.Cost
	if is.Said != "" && !past {
		n.AsOf = is.AsOf
	}
	n.took = is.Course.TookOf(now)
	price := ledger.PriceOf(is.Cost, now)
	n.Price, n.on = &price, price.On
	if is.Course.At(now) >= 0 {
		most := limits.Reads(s.rt.LimitAt)
		once := onceOf{Since: is.OnceSince(), Few: most.Of(repo, limits.AgainFew), Tell: most.Of(repo, limits.AgainTell), Stop: most.Of(repo, limits.AgainStop), Last: ledger.OnceOf(is.State, sprints.Flow, sprints.All, now), is: is.State}
		once.Once, once.since = is.OnceLately(now)
		once.Whole = once.since.IsZero()
		if s.Rounds != nil && !past {
			once.Shut = s.Rounds.Shut(n.repo)
		}
		n.Once, n.looks = &once, &looksOf{}
		n.looks.By, n.looks.Days = is.LooksLately(now)
	}
	end := s.Scribe.EndOf(repo, is, plans, now)
	if at := is.Course.At(now); at >= 0 {
		l := is.Course.Moments[at].Lines
		n.per = l.PerTicket()
		if _, _, n.Unit = howFar(l); n.Unit == "points" {
			n.Guessed = l.Guessed
		}
		n.Of, n.Done, n.Left, n.Tickets = l.Scope/n.per, l.Proven/n.per, l.Left/n.per, [2]int{l.Done, l.Tickets}
		if line := is.Course.LeftUntil(now, numbersLine); line != nil {
			for i := range line {
				line[i] /= n.per
			}
			n.Line = &leftLine{is.Course.Moments[0].At, now, line}
		}
	}
	n.Moved = map[string]ledger.Moved{}
	for stretch, from := range since {
		n.Moved[stretch] = is.Course.Between(from, now).In(n.per)
	}
	var held ledger.Line
	if p := board.Holds(plans, now); p != nil {
		held = ledger.Line{Ends: p.Ends, Spread: p.Spread}
	}
	velocity := ledger.VelocityOf(is.Course, sprints.Flow, sprints.All, now, held).In(n.per)
	n.Velocity, n.Sprint = &velocity, ledger.RunningOf(is.Course, sprints.All, now).In(n.per)
	end = end.In(n.per)
	n.End = &end
	if len(plans) == 0 {
		first := is.Course.FirstPlan(now)
		n.NoPlan = &first
	} else {
		came := is.Course.Between(plans[0].Drawn, now).In(n.per)
		n.Came = &came
	}
	for _, p := range plans {
		n.Plans = append(n.Plans, aPlan{p.Number, p.State, p.Drawn, p.Scope / n.per, p.Left / n.per, p.Tickets, p.Ends, int(p.Spread / time.Second)})
	}
	if !past { // those of a day that is over stand in the course
		for _, axis := range s.Scribe.Scores(repo, is, now).Now {
			n.Scores = append(n.Scores, aScore{axis.Axis, axis.Score, axis.Of()})
		}
	}
	return n
}

// endsWhen is when a project is done, for the page that draws its course. A backlog that does not shrink has no end, and then no
// page says one.
func (s *Server) endsWhen(ctx context.Context, repo string, is board.Known, now time.Time) ledger.When {
	end := s.Scribe.End(repo, is, now)
	if plans, err := s.Scribe.PlansOf(ctx, repo, now); err == nil && s.Scribe.EndOf(repo, is, plans, now).Is == ledger.Grows {
		return ledger.When{No: ledger.Grows}
	}
	return end
}

// sum adds up what can be added up. Two projects can work at one repository: it is counted once.
func (a *numbers) sum(now time.Time) {
	together := numbersOf{Unit: "points", Moved: map[string]ledger.Moved{}}
	var took [][]ledger.Took
	var looks [][]ledger.Looks
	var with []*numbersOf
	seen := map[string]bool{}
	for i := range a.Projects {
		p := &a.Projects[i]
		if p.repo == "" || seen[p.repo] {
			continue
		}
		seen[p.repo] = true
		took = append(took, p.took)
		if p.Once != nil {
			if a.Once == nil {
				a.Once = &ledger.Once{}
			}
			*a.Once = a.Once.Plus(p.Once.Once)
		}
		if p.looks != nil {
			looks = append(looks, p.looks.By)
			a.Looks = &looksOf{Days: p.looks.Days, By: ledger.LooksTogether(looks...)}
		}
		a.Price.Tokens, a.Price.Points, a.Price.Used = a.Price.Tokens+p.Price.Tokens, a.Price.Points+p.Price.Points, a.Price.Used+p.Price.Used
		switch {
		case p.Tickets[1] == 0:
		case p.Unit != together.Unit:
			a.Without++
		default:
			with = append(with, p)
		}
	}
	a.Price, a.Took = a.Price.ForOne(), ledger.TookTogether(took...)
	if len(with) < 2 {
		a.Without = 0
		return
	}
	var came ledger.Moved
	begins := now
	for _, p := range with {
		together.Of, together.Done, together.Left, together.Guessed = together.Of+p.Of, together.Done+p.Done, together.Left+p.Left, together.Guessed+p.Guessed
		together.Tickets[0], together.Tickets[1] = together.Tickets[0]+p.Tickets[0], together.Tickets[1]+p.Tickets[1]
		for stretch, moved := range p.Moved {
			together.Moved[stretch] = together.Moved[stretch].Add(moved)
		}
		if p.Came != nil {
			came = came.Add(*p.Came)
			together.Came = &came
		}
		if from := p.course.Moments[0].At; from.Before(begins) {
			begins = from
		}
	}
	line := leftLine{From: begins, To: now, Left: make([]int, numbersLine)}
	step := now.Sub(begins) / (numbersLine - 1)
	for i := range line.Left {
		at := begins.Add(step * time.Duration(i))
		if i == numbersLine-1 {
			at = now
		}
		for _, p := range with {
			if is := p.course.At(at); is >= 0 {
				line.Left[i] += p.course.Moments[is].Left
			}
		}
	}
	together.Line = &line
	a.Together = &together
}

// whoseWork is what each subscription has given to these projects, the most first. What was used before Agenity wrote down
// the subscription is counted apart.
func (s *Server) whoseWork(ctx context.Context, a numbers) (all []workedOn, old int64) {
	gave := map[string]int64{}
	old = a.Price.Used
	seen := map[string]bool{}
	for _, p := range a.Projects {
		if p.repo == "" || seen[p.repo] {
			continue
		}
		seen[p.repo] = true
		for id, tokens := range p.on {
			gave[id] += tokens
			old -= tokens
		}
	}
	if len(gave) == 0 {
		return nil, max(0, old)
	}
	here, _ := s.rt.Subscriptions()
	for id, tokens := range gave {
		one := workedOn{ID: id, Tokens: tokens, Whose: s.notMe(ctx, s.ownerOf(people.Subscription, id))}
		if i := slices.IndexFunc(here, func(h runtime.Subscription) bool { return h.ID == id }); i >= 0 {
			one.Name = cmp.Or(here[i].Name, here[i].Label)
		}
		all = append(all, one)
	}
	slices.SortFunc(all, func(a, b workedOn) int { return cmp.Or(cmp.Compare(b.Tokens, a.Tokens), cmp.Compare(a.ID, b.ID)) })
	return all, max(0, old)
}

// inOne is what only the page of one project shows: each of the last days, and which tickets were finished.
func (s *Server) inOne(ctx context.Context, a *numbers, now time.Time) {
	p := a.Projects[0]
	if p.repo == "" || len(p.course.Moments) == 0 {
		return
	}
	for end, midnight := now, a.Since[sinceToday]; len(a.Days) < numbersDays && end.After(p.course.Moments[0].At); end, midnight = midnight, midnight.AddDate(0, 0, -1) {
		// What happens with the stroke of midnight belongs to the new day.
		from, to := midnight.Add(-1), end
		if end != now {
			to = end.Add(-1)
		}
		moved := p.course.Between(from, to).In(p.per)
		a.Days = append(a.Days, aDay{Day: midnight.Format(time.DateOnly), Done: moved.Done, Came: moved.Came, Left: moved.Left})
	}
	slices.Reverse(a.Days)
	named := map[int]homeTicket{}
	if is, err := s.Scribe.Known(ctx, p.repo, false, now); err == nil {
		for _, i := range is.Issues {
			named[i.Number] = homeTicket{i.Number, i.Title, i.URL}
		}
	}
	if p.Once != nil {
		list := p.Once.is.Dearest(p.Once.since, now)
		p.Once.Many = len(list)
		for _, one := range list[:min(len(list), mostAgain)] {
			ticket, known := named[one.Ticket]
			if !known {
				ticket = homeTicket{Number: one.Ticket}
			}
			p.Once.List = append(p.Once.List, doneAgain{ticket, one})
		}
	}
	at := map[int]int{}
	a.Many = map[string]int{}
	for _, stretch := range []string{sinceVisit, sinceToday, sinceAWeek} {
		from, is := a.Since[stretch]
		if !is {
			continue
		}
		done := p.course.Finished(from, now)
		a.Many[stretch] = len(done)
		for _, d := range done {
			i, there := at[d.Ticket]
			if !there {
				i, at[d.Ticket] = len(a.Finished), len(a.Finished)
				ticket, known := named[d.Ticket]
				if !known {
					ticket = homeTicket{Number: d.Ticket}
				}
				a.Finished = append(a.Finished, finished{homeTicket: ticket, Kind: d.Kind, Points: d.Points / p.per, By: d.By, At: d.At})
			}
			a.Finished[i].In = append(a.Finished[i].In, stretch)
		}
	}
	slices.SortStableFunc(a.Finished, func(a, b finished) int { return b.At.Compare(a.At) })
	a.Finished = a.Finished[:min(len(a.Finished), mostFinished)]
}
