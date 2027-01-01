package runtimehttp

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/asks"
	"github.com/agenity-org/agenity/internal/board"
	"github.com/agenity-org/agenity/internal/foryou"
	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/rights"
	"github.com/agenity-org/agenity/internal/runtime"
)

// Projects ask each other (docs/adr/0054). internal/asks says what happens next about an ask. Here it happens: the leads hear of
// it at the end of a turn, what is over ends, and at last the person is asked. It is one more duty of KeepsForYou.

// asksSettle is how long after the end of a turn somebody looks: a program can go on by itself then, and Agenity itself can
// have something to say about the step (docs/adr/0026).
const asksSettle = 3 * time.Second

// asksStay is how long an ask outlives the last agent of a project: somebody can begin there anew with another lead.
const asksStay = 15 * time.Minute

// What the person can say about an ask of which nothing comes.
const (
	askOnce   = "Ask them once more"
	goWithout = "Go on without it"
)

// aWord is something that a lead hears about an ask, and what is written down before that.
type aWord struct {
	ask   string
	text  string
	notes func(*asks.Ask)
}

// bringsAsks makes the next step of each ask that is due.
func (s *Server) bringsAsks(ctx context.Context, now time.Time) {
	list := s.rt.Asks()
	circleOf := func(open []asks.Ask, a asks.Ask, lead asks.Lead) string { // with the names that this lead may know
		return asks.SaysCircle(asks.CircleOf(open, a.ID), func(project string) bool {
			return project == a.To || s.rt.ReachOf(runtime.Caller{ID: lead.ID, Name: lead.Name}).Allows("team "+project, rights.SeeProject)
		})
	}
	defer func() {
		if moved := list.Moved(); moved != s.asksShown && s.courses != nil {
			s.asksShown = moved
			s.courses.notify(allTeams) // a page that shows them, a board or Home reads again
		}
	}()
	s.endsAsks(ctx, now)
	s.rt.LogsAsks()
	open := list.All(func(a asks.Ask) bool { return a.Open() || a.Heard.IsZero() || a.Stops() })
	leads, words := map[string]asks.Lead{}, map[string][]aWord{}
	leadOf := func(project string) asks.Lead {
		if _, known := leads[project]; !known {
			leads[project] = s.rt.SpeaksFor(project)
		}
		return leads[project]
	}
	for _, a := range open {
		if !a.Open() {
			if a.Heard.IsZero() && leadOf(a.From).Hears() {
				words[a.From] = append(words[a.From], aWord{a.ID, a.ForAsker(now), func(a *asks.Ask) { a.Heard = now }})
			}
			if a.Stops() && leadOf(a.To).Hears() {
				words[a.To] = append(words[a.To], aWord{a.ID, a.ForWhoDoesIt(), func(a *asks.Ask) { a.Off = now }})
			}
			continue
		}
		lead := leadOf(a.To)
		if first, _ := list.One(a.With); a.Silent.IsZero() && !first.Silent.IsZero() && leadOf(a.From).Hears() { // both wait for the same
			words[a.From] = append(words[a.From], aWord{a.ID, a.SaysSilent(lead.Why, now), func(a *asks.Ask) { a.Silent = now }})
		}
		switch step := a.Next(lead, s.began, now, s.rt.Limit); step {
		case asks.TellsLead, asks.TellsAgain, asks.TellsLate:
			words[a.To] = append(words[a.To], aWord{a.ID, a.ForLead(step, circleOf(open, a, lead), now), func(a *asks.Ask) { a.Told = append(slices.Clip(a.Told), asks.Told{By: lead.ID, At: now}) }})
		case asks.SaysSilent:
			if leadOf(a.From).Hears() {
				words[a.From] = append(words[a.From], aWord{a.ID, a.SaysSilent(lead.Why, now), func(a *asks.Ask) { a.Silent = now }})
			}
		case asks.AsksPerson:
			s.asksAboutAsk(a, lead, now)
		}
	}
	for project, all := range words {
		text := []string{asks.Head}
		for _, one := range all {
			text = append(text, one.text)
			list.Change(one.ask, one.notes)
		}
		if err := s.fromItself(ctx, leads[project].Name, strings.Join(text, "\n\n"), forEverybody); err != nil { // it has just ended: it is said the next time
			fmt.Fprintf(os.Stderr, "[asks] %s does not hear what other projects ask or answer: %v\n", leads[project].Name, err)
			for _, one := range all {
				i := slices.IndexFunc(open, func(a asks.Ask) bool { return a.ID == one.ask })
				list.Change(one.ask, func(a *asks.Ask) {
					a.Told, a.Silent, a.Heard, a.Off = open[i].Told, open[i].Silent, open[i].Heard, open[i].Off
				})
			}
		}
	}
}

// endsAsks ends those that nobody needs any more, and those that are done.
func (s *Server) endsAsks(ctx context.Context, now time.Time) {
	list := s.rt.Asks()
	open := list.All(asks.Ask.Open)
	if len(open) == 0 {
		return
	}
	projects, lost := s.rt.ProjectNames(), map[string]time.Time{}
	isGone := func(project string) bool {
		if slices.Contains(projects, project) {
			return false
		}
		if lost[project] = s.asksLost[project]; lost[project].IsZero() {
			lost[project] = now
		}
		return now.Sub(lost[project]) >= asksStay
	}
	defer func() { s.asksLost = lost }()
	stands := map[string]map[int]ledger.Ticket{}
	placeOf := func(repo string, ticket int) (place string, known bool) {
		if repo == "" || ticket == 0 {
			return "", false
		}
		if _, read := stands[repo]; !read {
			stands[repo] = s.Scribe.Stands(ctx, repo)
		}
		t, known := stands[repo][ticket]
		return t.Place(), known && t.Come
	}
	for _, a := range open {
		only := func(o asks.Ask) bool { return o.ID == a.ID }
		mine, known := placeOf(a.Repo, a.Ticket)
		theirs, _ := placeOf(a.WorkRepo, a.Work)
		switch {
		case isGone(a.To):
			list.Ends(asks.Gone, "the project "+a.To+" is not here any more.", "", now, only)
		case isGone(a.From):
			list.Ends(asks.Gone, "the project "+a.From+" is not here any more.", "", now, only)
		case theirs == ledger.Proven:
			list.Ends(asks.Delivered, "", fmt.Sprintf("Ticket #%d of %s is proven.", a.Work, a.To), now, func(o asks.Ask) bool { return o.ID == a.ID || o.With == a.ID })
		case known && (mine == ledger.Proven || mine == ""):
			list.Ends(asks.TakenBack, fmt.Sprintf("ticket #%d, which waited for it, does not need it any more.", a.Ticket), "", now, only)
		}
	}
	s.rt.AskMoved(func(id string) string {
		a, _ := list.One(id)
		switch {
		case !a.Open():
			return "Nobody waits for it any more."
		case a.State == asks.Taken && a.Took.After(a.Person):
			return a.To + " does it now."
		}
		return ""
	})
}

// asksAboutAsk asks the person, in the name of the lead that waits. One question to somebody about a project is enough.
func (s *Server) asksAboutAsk(a asks.Ask, lead asks.Lead, now time.Time) {
	waits := s.rt.SpeaksFor(a.From)
	if waits.ID == "" {
		return
	}
	s.rt.Asks().Change(a.ID, func(a *asks.Ask) { a.Person = now })
	person := s.rt.OrderOf(runtime.Caller{ID: waits.ID, Name: waits.Name}).Person
	for _, q := range s.rt.ForYou().Waiting(foryou.Question) {
		if q.Ask == "" || q.Person != person {
			continue
		}
		if other, _ := s.rt.Asks().One(q.Ask); other.To == a.To {
			return
		}
	}
	why := "Its lead has heard it twice."
	if lead.ID == "" {
		why = "Nobody leads that project now."
	} else if lead.Why != "" {
		why = strings.ToUpper(lead.Why[:1]) + lead.Why[1:] + "."
	}
	meanwhile := "Everything else goes on."
	if a.Ticket > 0 {
		meanwhile = fmt.Sprintf("Ticket #%d waits, and everything else goes on.", a.Ticket)
	}
	s.rt.AsksInPlaceOf(waits.Name, []foryou.Item{{
		Text: fmt.Sprintf("The project %s has not reacted for %s to what %s asked of it: “%s”. What now?", a.To, asks.Span(now.Sub(a.At)), a.From, asks.Short(a.What, 300)),
		Why:  why, Choices: []string{askOnce, goWithout}, Meanwhile: meanwhile, Ticket: a.Ticket, Repo: a.Repo, Ask: a.ID,
	}})
}

// saysToAsk does what the person has answered to a question about an ask. Other words only its lead reads.
func (s *Server) saysToAsk(q foryou.Item, words string) {
	if q.Ask == "" {
		return
	}
	switch strings.TrimSpace(words) {
	case askOnce:
		s.rt.Asks().Change(q.Ask, func(a *asks.Ask) { a.Told, a.Silent = nil, time.Time{} })
	case goWithout:
		s.rt.Asks().Ends(asks.TakenBack, "the person says to go on without it.", "", time.Now(), func(a asks.Ask) bool { return a.ID == q.Ask })
		s.rt.Asks().Change(q.Ask, func(a *asks.Ask) { a.Heard = time.Now() }) // their answer goes to that lead
	default:
		return
	}
	s.rt.AsksMoved()
}

// ─── the page ────────────────────────────────────────────────────

// askRow is an ask for the page: with the names of its tickets, and whether something stands still because of it.
type askRow struct {
	asks.Ask
	Title     string `json:"title,omitempty"`      // of the ticket that waits
	WorkTitle string `json:"work_title,omitempty"` // of the one with which the other project does it
	Lead      string `json:"lead,omitempty"`       // who speaks for the asked project now
	Why       string `json:"cannot,omitempty"`     // why that one cannot do anything now
	Late      bool   `json:"late,omitempty"`       // it has not reacted, or its own time is over
}

// askSeen leaves of an ask what somebody may know. Both sides know the ask itself and what is answered. What each does about it at
// home, its tickets, its lead and its other business, is for those who see that project.
func askSeen(a askRow, sees func(project string) bool, with func(id string) bool) askRow {
	if !sees(a.From) {
		a.Title, a.Ticket, a.Repo, a.Meanwhile = "", 0, "", ""
	}
	if !sees(a.To) {
		a.Lead, a.Why, a.WorkTitle, a.Work, a.WorkRepo, a.TookBy, a.Told = "", "", "", 0, "", "", nil
	}
	if a.With != "" && !with(a.With) {
		a.With = ""
	}
	a.Read = slices.DeleteFunc(slices.Clone(a.Read), func(p string) bool { return !sees(p) })
	return a
}

// askedOf is GET /api/v1/asks: what is open, the longest first, with what of it is a circle. ?project= is only what one project
// asks or is asked. Without it these are the asks of all projects that whoever asks may see.
func (s *Server) askedOf(w http.ResponseWriter, r *http.Request) {
	if s.rt == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "Nothing is kept here."})
		return
	}
	project, seen := r.URL.Query().Get("project"), map[string]bool{}
	sees := func(name string) bool {
		may, asked := seen[name]
		if !asked {
			may = s.sees(r.Context(), name)
			seen[name] = may
		}
		return may
	}
	touches := func(a asks.Ask) bool { return sees(a.From) || sees(a.To) }
	is := func(a asks.Ask) bool {
		return touches(a) && (project == "" || a.From == project || a.To == project)
	}
	with := func(id string) bool {
		a, there := s.rt.Asks().One(id)
		return there && touches(a)
	}
	row := func(a asks.Ask) askRow { return askSeen(s.askRow(r.Context(), a), sees, with) }
	open := s.rt.Asks().All(asks.Ask.Open)
	circles := [][]string{}
	for _, circle := range asks.Circles(open) {
		if slices.ContainsFunc(circle, is) {
			ids := []string{}
			for _, a := range circle {
				if touches(a) {
					ids = append(ids, a.ID)
				}
			}
			circles = append(circles, ids)
		}
	}
	rows := []askRow{}
	for _, a := range open {
		if is(a) || slices.ContainsFunc(circles, func(ids []string) bool { return slices.Contains(ids, a.ID) }) {
			rows = append(rows, row(a))
		}
	}
	slices.SortStableFunc(rows, func(a, b askRow) int { return a.At.Compare(b.At) })
	over := []askRow{}
	for _, a := range slices.Backward(s.rt.Asks().All(func(a asks.Ask) bool { return !a.Open() && a.State != asks.Found && is(a) })) {
		if len(over) < 20 {
			over = append(over, row(a))
		}
	}
	offers, offered := []anOffer{}, s.rt.Asks().Offered()
	for _, name := range slices.Sorted(maps.Keys(offered)) {
		if offered[name].Text != "" && sees(name) {
			offers = append(offers, anOffer{name, offered[name].Text})
		}
	}
	answer := map[string]any{"open": rows, "over": over, "circles": circles, "offers": offers}
	if project == "" {
		all := make([]asks.Ask, len(rows))
		for i, one := range rows {
			all[i] = one.Ask
		}
		answer["short"], answer["for"] = s.waitsNow(sees), forWhom(all)
	} else {
		answer["short"] = s.waitsNow(func(p string) bool { return p == project })
	}
	writePacked(w, r, answer)
}

// anOffer is what a project says that it does for the others.
type anOffer struct {
	Project string `json:"project"`
	Text    string `json:"text"`
}

// waitedFor is a project for which others wait.
type waitedFor struct {
	Project string    `json:"project"`
	Asks    int       `json:"asks"`
	Tickets int       `json:"tickets"` // that stand still because of it
	Since   time.Time `json:"since"`   // the longest

	still map[string]bool
}

// forWhom are the projects for which others wait: first where the most stands still, then where somebody waits the longest.
func forWhom(open []asks.Ask) []*waitedFor {
	all, by := []*waitedFor{}, map[string]*waitedFor{}
	for _, a := range open { // the oldest first
		p := by[a.To]
		if p == nil {
			p = &waitedFor{Project: a.To, Since: a.At, still: map[string]bool{}}
			all, by[a.To] = append(all, p), p
		}
		p.Asks++
		if a.Ticket > 0 {
			p.still[fmt.Sprint(a.Repo, "#", a.Ticket)] = true
			p.Tickets = len(p.still)
		}
	}
	slices.SortStableFunc(all, func(a, b *waitedFor) int { return cmp.Or(b.Tickets-a.Tickets, a.Since.Compare(b.Since)) })
	return all
}

func (s *Server) askRow(ctx context.Context, a asks.Ask) askRow {
	lead := s.rt.SpeaksFor(a.To)
	due := a.State == asks.Taken && !a.Till.IsZero() && time.Now().After(a.Till)
	return askRow{Ask: a, Title: s.Scribe.TitleOf(a.Repo, a.Ticket), WorkTitle: s.Scribe.TitleOf(a.WorkRepo, a.Work), Lead: lead.Name, Why: lead.Why, Late: due || !a.Silent.IsZero()}
}

// waitForOthers says at the cards of a repository which projects they wait for.
func (s *Server) waitForOthers(repo string, cards ...*board.Card) {
	repo = runtime.RepoAddress(repo)
	for _, a := range s.rt.Asks().All(func(a asks.Ask) bool { return a.Waits() && a.Repo == repo }) {
		for _, c := range cards {
			if c.Number == a.Ticket {
				c.Elsewhere = append(c.Elsewhere, board.Elsewhere{Ask: a.ID, Project: a.To, Since: a.At})
			}
		}
	}
}

// waitsNow is how these projects wait for each other and for others, for the first page. nil when nothing does.
func (s *Server) waitsNow(these func(project string) bool) *waitsInShort {
	is, tickets := waitsInShort{}, map[string]bool{}
	open := s.rt.Asks().All(asks.Ask.Open)
	circles := asks.Circles(open)
	for _, a := range open {
		if !these(a.From) {
			if these(a.To) {
				is.OfUs++
			}
			continue
		}
		is.Open++
		if a.Ticket > 0 {
			tickets[fmt.Sprint(a.Repo, "#", a.Ticket)] = true
			if is.Since.IsZero() {
				is.Since, is.For = a.At, a.To
			}
		}
	}
	is.Tickets = len(tickets)
	for _, circle := range circles {
		is.Circle = is.Circle || slices.ContainsFunc(circle, func(a asks.Ask) bool { return these(a.From) })
	}
	if is.Open+is.OfUs == 0 {
		return nil
	}
	return &is
}

// waitsInShort is one line about it.
type waitsInShort struct {
	Open    int       `json:"open"`            // asks of this project, or of all that somebody sees
	OfUs    int       `json:"of_us,omitempty"` // of others to this one
	Tickets int       `json:"tickets"`         // that stand still
	For     string    `json:"for,omitempty"`   // for whom the one that waits the longest does
	Since   time.Time `json:"since,omitzero"`
	Circle  bool      `json:"circle,omitempty"`
}
