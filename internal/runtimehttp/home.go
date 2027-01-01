package runtimehttp

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/agenity-org/agenity/internal/board"
	"github.com/agenity-org/agenity/internal/foryou"
	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/rights"
	"github.com/agenity-org/agenity/internal/runtime"
)

// The first page of a project, and the one above all of them (docs/adr/0031): how it stands, what
// waits for the person, who is at work, and what is new since they were here last. The points come out
// of the log (internal/ledger), the rest from the messages and from who works now. No model writes any
// of it. ?at= shows a moment that is over: what was asked and in work then.

type home struct {
	All         bool     `json:"all,omitempty"`  // it is the page above all projects
	Past        bool     `json:"past,omitempty"` // it shows how it was at Now, and nothing can be changed there
	homeInShort          // its name is "" for all of them, and for the agents without a project
	Names       []string `json:"names"` // of all projects

	Questions []foryou.Item `json:"questions"`        // the oldest first
	Approvals []approval    `json:"approvals"`        // what waits for a yes, for the phone: the page has its Inbox
	Look      []foryou.Item `json:"look"`             // what there is to look at
	Work      []worksNow    `json:"work"`             // who is at work
	Rest      []restsNow    `json:"rest"`             // who cannot go on now, and why
	Proofs    []looksAt     `json:"proofs,omitempty"` // the tickets that wait for their proof, but those that are asked about above
	Waits     *waitsInShort `json:"waits,omitempty"`  // for other projects (docs/adr/0054)
	News      []news        `json:"news"`             // the newest first
	More      int           `json:"more_news"`        // that are not in the list
	Since     time.Time     `json:"since"`            // what is new came after that
	First     bool          `json:"first"`            // they have not been here before, so it is one day
	Decided   []foryou.Item `json:"decided"`          // that the person can still take back, the newest first
	Waited    []foryou.Day  `json:"waited"`           // how much the person was needed, today last
	Kept      int           `json:"kept"`             // so many things they have kept for themselves, of all projects
	Projects  []homeInShort `json:"projects"`         // only on the page above all
	Tickets   string        `json:"tickets"`          // "", "none", "old" (the server does not answer) or "not read"
	Read      time.Time     `json:"tickets_read,omitzero"`
	Now       time.Time     `json:"now"`     // by the clock of Agenity
	Guessed   int           `json:"guessed"` // of the points: nobody has sized those tickets yet
}

// homeInShort is a project in one line.
type homeInShort struct {
	Name     string `json:"name"`
	Lead     string `json:"lead,omitempty"`
	Says     string `json:"says"` // how it stands, in one sentence
	ForYou   int    `json:"for_you"`
	AtWork   int    `json:"at_work"`
	AllRest  bool   `json:"all_rest,omitempty"` // each of its agents cannot go on now, see Rest
	ToLookAt int    `json:"to_look_at"`
	Proven   int    `json:"proven"`
	Of       int    `json:"of"`
	Unit     string `json:"unit"`           // "points", or "tickets" while nobody has sized one
	Left     []int  `json:"left,omitempty"` // from its first moment until this one, for a small line
}

// smallLine is how often a project is looked at for its line on the page of all of them.
const smallLine = 40

type worksNow struct {
	Name   string      `json:"name"`
	Team   string      `json:"team"`
	Lead   bool        `json:"lead,omitempty"`
	Model  string      `json:"model,omitempty"` // for a person
	Ticket *homeTicket `json:"ticket,omitempty"`
	Since  time.Time   `json:"since,omitzero"` // it works on that ticket, as the log knows it
	Step   string      `json:"step,omitempty"` // the last one that it has told somebody
	At     time.Time   `json:"at,omitzero"`
}

// restsNow is an agent that rests, with the same reason as in State.
type restsNow struct {
	Team string `json:"team"`
	Lead bool   `json:"lead,omitempty"`
	alone
}

type homeTicket struct {
	Number int    `json:"number"`
	Title  string `json:"title"`
	URL    string `json:"url,omitempty"`
}

// news is one line of what has happened. Kind is as in foryou.Kinds, "ticket" for one that was closed as done.
type news struct {
	ID     string      `json:"id"`
	Kind   string      `json:"kind"`
	Team   string      `json:"team"`
	By     string      `json:"by,omitempty"`
	Text   string      `json:"text"`
	Said   string      `json:"said,omitempty"` // why a question needs no answer any more
	At     time.Time   `json:"at"`
	Ticket *homeTicket `json:"ticket,omitempty"`
	How    foryou.How  `json:"how,omitempty"`
}

const (
	mostNews    = 40
	mostDecided = 50
	waitedDays  = 7
	allProjects = "/" // as foryou.List notes a visit to the page above all
)

func (s *Server) homeRoutes(mux router) {
	mux.HandleFunc("GET /api/v1/home", s.home)
	mux.HandleFunc("POST /api/v1/home/visit", s.visitsHome)
	mux.HandleFunc("GET /api/v1/crew", s.crew)
	mux.HandleFunc("GET /api/v1/progress", s.numbers)
}

// momentOf is the moment that ?at= names, on the clock of whoever asks, or now. Where it names none it has said so.
func (s *Server) momentOf(w http.ResponseWriter, r *http.Request) (at time.Time, past, ok bool) {
	at = s.rt.PersonsClock(s.who(r.Context()))
	if !r.URL.Query().Has("at") {
		return at, false, true
	}
	then, err := time.Parse(time.RFC3339, r.URL.Query().Get("at"))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "at is a moment that is over, like 2027-01-10T14:30:00Z."})
		return at, true, false
	}
	if then.Before(at) { // the clock of a browser can be ahead
		at = then.In(at.Location())
	}
	return at, true, true
}

// home answers with one project. Where the address names none it is all of them, or the only one.
func (s *Server) home(w http.ResponseWriter, r *http.Request) {
	if !s.keepsChats(w) {
		return
	}
	at, past, ok := s.momentOf(w, r)
	if !ok {
		return
	}
	agents := s.whoIsWhere(r.Context())
	all := s.itsTeams(r.Context(), agents)
	if name := r.URL.Query().Get("project"); r.URL.Query().Has("project") {
		if !slices.Contains(all, name) {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": fmt.Sprintf("There is no project %q any more.", name)})
			return
		}
		writeJSON(w, http.StatusOK, s.homeOf(r.Context(), []string{name}, agents, false, at, past))
		return
	}
	writeJSON(w, http.StatusOK, s.homeOf(r.Context(), all, agents, len(all) != 1, at, past))
}

// visitsHome notes that the person is there now. What came since their last visit is what is new.
func (s *Server) visitsHome(w http.ResponseWriter, r *http.Request) {
	var a struct{ Project *string }
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&a); err != nil || s.rt == nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "Which project? Send its name, or null for all of them."})
		return
	}
	where := allProjects
	if a.Project != nil {
		where = *a.Project
	}
	s.rt.ForYou().Visits(s.who(r.Context()), where, time.Now())
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// itsTeams are the projects that somebody works in, those that still have something for whoever asks, and where several people
// use Agenity also those that they were let into and in which nobody works.
func (s *Server) itsTeams(ctx context.Context, agents map[string][]anAgent) []string {
	all := slices.Collect(maps.Keys(agents))
	for _, i := range slices.Concat(s.waiting(ctx, foryou.Question, nil), s.waiting(ctx, foryou.Look, nil)) {
		all = append(all, i.Team)
	}
	if s.rt.Rights() != nil && !s.alone() {
		all = append(all, slices.DeleteFunc(s.rt.AllProjects(), func(name string) bool { return name == "default" || !s.sees(ctx, name) })...)
	}
	slices.Sort(all)
	return slices.Compact(all)
}

type anAgent struct {
	name string
	runtime.Standing
}

// whoIsWhere are the agents of each project that whoever asks sees there.
func (s *Server) whoIsWhere(ctx context.Context) map[string][]anAgent {
	in := map[string][]anAgent{}
	for _, name := range s.allAgents() {
		is, known := s.rt.Standing(name)
		if known && !is.Itself() && is.Led == "" && is.Takes == "" && runtime.KindOf(is.Role) != runtime.RoleMemberShepherd && s.rightWhere(ctx, name, is).Has(rights.SeeProject) {
			in[is.Team] = append(in[is.Team], anAgent{name, is})
		}
	}
	return in
}

// aProject is what is known of a project before it is put together.
type aProject struct {
	name, lead string
	agents     int // that are not stopped
	work       []worksNow
	rest       []restsNow
	issues     []board.Issue // for their titles, columns and ends
	read       time.Time     // when the server has given them
	silent     bool          // it does not answer now
	counted    ledger.Lines  // as the log has it, see ledger.Fold
	own        map[int]bool  // the tickets that Agenity itself has put there
	repo       string
	unknown    bool          // nobody can tell now which one it has
	last       time.Time     // the newest word of an agent
	quiet      time.Duration // after that nobody is at work, see Server.rest
	left       []int         // see homeInShort
	still      []alone       // tickets in work on which nobody works
	paused     *time.Time    // since when it is paused
	pausedBy   string        // by whom, when that is somebody else than who asks
}

// allRest is a project in which nobody can go on now.
func (p aProject) allRest() bool { return p.agents > 0 && len(p.rest) == p.agents }

// untilWhen is when the first one of a project in which nobody can go on does so by itself, by the clock of now. "" while
// it needs a person.
func (p aProject) untilWhen(now time.Time) string {
	var first *time.Time
	for _, a := range p.rest {
		if a.Until != nil && (first == nil || a.Until.Before(*first)) {
			first = a.Until
		}
	}
	if first == nil {
		return ""
	}
	at := first.In(now.Location())
	clock, midnight := at.Format("15:04"), time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	if now.Location() == time.UTC { // nobody knows where they are
		clock += " UTC"
	}
	switch {
	case at.Before(midnight.AddDate(0, 0, 1)):
		return " until " + clock
	case at.Before(midnight.AddDate(0, 0, 2)):
		return " until tomorrow, " + clock
	}
	return " until " + at.Format("Monday, ") + clock
}

// isNone holds the agents without a project. That is no project that a person has.
func (p aProject) isNone() bool { return p.name == "" || p.name == "default" }

func (s *Server) homeOf(ctx context.Context, names []string, agents map[string][]anAgent, all bool, now time.Time, past bool) home {
	where, one := allProjects, (*string)(nil)
	if !all {
		where, one = names[0], &names[0]
	}
	since := time.Time{}
	h := home{All: all, Names: s.itsTeams(ctx, agents), Past: past, Now: now, Approvals: []approval{}, News: []news{}, Work: []worksNow{}, Rest: []restsNow{}, Decided: []foryou.Item{}, Projects: []homeInShort{}, Waited: []foryou.Day{}}
	if past {
		h.Questions, h.Look = s.waitedThen(ctx, foryou.Question, one, now), s.waitedThen(ctx, foryou.Look, one, now)
	} else {
		since = s.rt.ForYou().Since(s.who(ctx), where, now)
		h.Questions, h.Approvals, h.Look = s.waiting(ctx, foryou.Question, one), s.approvals(ctx, one), s.waiting(ctx, foryou.Look, one)
		h.Waited = s.wasNeeded(ctx, one, now)
		if kept, err := s.keptOnes(s.who(ctx)); err == nil { // else the page says why, when they open it
			h.Kept = len(kept)
		}
	}
	if h.First = since.IsZero(); h.First {
		since = now.Add(-24 * time.Hour)
	}
	h.Since = since

	projects := make([]aProject, len(names))
	var then *time.Time
	if past {
		then = &now
	}
	busy, doing, tasks := s.inAStep(), s.doing(now), s.readSent(ctx)
	var under sync.WaitGroup
	for i, name := range names {
		under.Go(func() { projects[i] = s.aProject(ctx, name, agents[name], busy, doing, tasks, then) })
	}
	under.Wait()

	count := func(of []foryou.Item, team string) (n int) {
		for _, i := range of {
			if i.Team == team {
				n++
			}
		}
		return n
	}
	more := []foryou.Item{} // what else only they can allow or do
	if !past {
		more = append(s.waiting(ctx, foryou.Approval, one), s.waiting(ctx, foryou.Task, one)...)
	}
	waits := func(team string) forThem { return forThem{count(h.Questions, team), count(more, team)} }
	tickets, still, looked := map[string]*homeTicket{}, map[string]bool{}, map[string]bool{}
	for _, p := range projects {
		short := homeInShort{Name: p.name, Lead: p.lead, Left: p.left, ForYou: count(h.Questions, p.name), AtWork: len(p.work), AllRest: p.allRest(), ToLookAt: count(h.Look, p.name)}
		short.Proven, short.Of, short.Unit = howFar(p.counted)
		if past {
			short.Says = howItStood(p, short.ForYou)
		} else {
			short.Says = howItStands(p, waits(p.name), s.askedToo(ctx, p.name), now)
			if p.paused == nil {
				short.Says += standStill(len(p.still))
			}
		}
		for _, a := range p.still { // two projects can be in one repository
			still[fmt.Sprint(p.repo, "#", a.Ticket)] = true
		}
		h.Projects = append(h.Projects, short)
		h.Work = append(h.Work, p.work...)
		h.Rest = append(h.Rest, p.rest...)
		for _, i := range p.issues {
			t := &homeTicket{i.Number, i.Title, i.URL}
			tickets[fmt.Sprint(p.repo, "#", i.Number)] = t
			if i.Ended != nil && !i.Dropped && i.Ended.After(since) && !i.Ended.After(now) {
				h.News = append(h.News, news{ID: fmt.Sprint("ticket ", i.Number, " ", p.name), Kind: "ticket", Team: p.name, Text: i.Title, At: *i.Ended, Ticket: t})
			}
		}
		if p.repo != "" && !past && !looked[p.repo] {
			looked[p.repo] = true
			h.Proofs = append(h.Proofs, s.whoLooks(ctx, runtime.RepoAddress(p.repo), now)...)
		}
		if !all {
			h.homeInShort, h.Read = short, p.read
			if short.Unit == "points" {
				h.Guessed = p.counted.Guessed
			}
			switch {
			case p.repo == "" && !p.unknown:
				h.Tickets = "none"
			case p.silent && p.counted.Scope > 0 && !past:
				h.Tickets = "old"
			case p.read.IsZero():
				h.Tickets = "not read"
			}
		}
	}
	there := s.rt.KnownProjects() // what is new in one that is deleted leads nowhere
	for _, i := range s.rt.ForYou().All(func(i foryou.Item) bool {
		return (one == nil && there(i.Team) || one != nil && i.Team == *one) && s.isFor(ctx, i)
	}) {
		i = s.asRead(ctx, s.asItIsNow(i))
		ticket := tickets[fmt.Sprint(i.Repo, "#", i.Ticket)]
		if ticket == nil && i.Ticket > 0 {
			ticket = &homeTicket{Number: i.Ticket}
		}
		if past && !i.Ended.IsZero() && i.Ended.After(now) {
			i.How, i.Ended, i.Said = "", time.Time{}, "" // nobody knew it then
		}
		if i.Kind == foryou.Decision && i.Open() && !past {
			h.Decided = append(h.Decided, i)
		}
		if line, is := asNews(i, ticket); is && line.At.After(since) && !line.At.After(now) {
			h.News = append(h.News, line)
		}
	}
	if !past {
		h.Waits = s.waitsNow(func(name string) bool {
			if one != nil {
				return name == *one
			}
			return s.sees(ctx, name)
		})
	}
	slices.Reverse(h.Decided)
	h.Decided = h.Decided[:min(len(h.Decided), mostDecided)]
	h.News, h.More = theNewest(onceEach(h.News), mostNews)
	if !all {
		h.Projects = []homeInShort{}
		return h
	}
	// What needs the person first, then where somebody works.
	slices.SortStableFunc(h.Projects, func(a, b homeInShort) int {
		return cmp.Or(b.ForYou-a.ForYou, b.AtWork-a.AtWork, strings.Compare(a.Name, b.Name))
	})
	h.ForYou, h.AtWork, h.ToLookAt = len(h.Questions), len(h.Work), len(h.Look)
	h.AllRest = len(h.Rest) > 0 && !slices.ContainsFunc(projects, func(p aProject) bool { return p.agents > len(p.rest) })
	finished := []string{}
	for _, p := range projects {
		if p.isFinished(waits(p.name), s.askedToo(ctx, p.name)) && !past && !p.isNone() {
			finished = append(finished, p.name)
		}
	}
	real, outside := 0, false
	for _, p := range projects {
		if p.isNone() {
			outside = outside || len(p.work) > 0
		} else {
			real++
		}
	}
	h.Says = howAllStand(real, finished, h.AtWork, forThem{len(h.Questions), len(more)}, s.needThem(ctx, h.Rest), past, outside) + standStill(len(still))
	return h
}

// wasNeeded are the last days until now: how much whoever asks was needed on each. team is nil for all projects.
func (s *Server) wasNeeded(ctx context.Context, team *string, now time.Time) []foryou.Day {
	return s.rt.ForYou().Days(func(i foryou.Item) bool { return (team == nil || i.Team == *team) && s.isFor(ctx, i) }, now, waitedDays)
}

// waitedThen is what waited for whoever asks at a moment that is over.
func (s *Server) waitedThen(ctx context.Context, kind foryou.Kind, team *string, at time.Time) []foryou.Item {
	all := s.rt.ForYou().All(func(i foryou.Item) bool {
		return i.Kind == kind && s.isFor(ctx, i) && (team == nil || i.Team == *team) && !i.At.After(at) && (i.Open() || i.Ended.After(at))
	})
	for n := range all {
		all[n] = s.asRead(ctx, all[n])
		all[n].How, all[n].Ended, all[n].Said = "", time.Time{}, ""
	}
	return all
}

// askedToo are the others for whom a question of a project waits. What it says nobody else reads, but a project that
// stands still for one of them has a reason.
func (s *Server) askedToo(ctx context.Context, team string) (names []string) {
	for _, q := range s.rt.ForYou().Asking() {
		if name := s.notMeThen(ctx, q.Person, q.At); q.Team == team && name != "" && !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	return names
}

// aProject looks at all that a project does now, or at what the log knows of a moment before.
func (s *Server) aProject(ctx context.Context, team string, agents []anAgent, busy map[string]bool, doing func(string) alone, tasks sent, then *time.Time) aProject {
	p := aProject{name: team, quiet: s.rest(team)}
	who := s.rt.Raci(team)
	p.lead = who.Lead
	models := map[string]string{}
	for _, a := range who.Who {
		models[a.Name] = cmp.Or(a.ModelName, a.Model)
	}
	if at := slices.IndexFunc(agents, func(a anAgent) bool { return a.Leads() }); p.lead == "" && at >= 0 {
		p.lead = agents[at].name // it leads without a goal
	}
	repo, unknown := s.repoOfProject(agents, p.lead)
	p.repo, p.unknown = repo, unknown != nil
	var holds map[int]string
	if p.repo != "" {
		now := s.rt.PersonsClock(s.who(ctx))
		is, err := s.Scribe.Known(ctx, p.repo, false, now)
		p.issues, p.read, p.silent = is.Issues, is.AsOf, err != nil || is.Said != ""
		at := len(is.Course.Moments) - 1
		until := now
		if then != nil {
			at, until = is.Course.At(*then), *then
			p.work = s.workedThen(team, p.lead, p.issues, is.Course, at)
		} else {
			var names []string
			for _, a := range agents {
				names = append(names, a.name)
			}
			p.still = s.leftAlone(ctx, runtime.RepoAddress(p.repo), names, is.State, doing)
		}
		if at >= 0 {
			p.counted = is.Course.Moments[at].Lines
		}
		p.own = map[int]bool{}
		for _, way := range is.Course.Ways {
			p.own[way.Number] = way.Own
		}
		p.left = is.Course.LeftUntil(until, smallLine)
		holds = s.rt.TicketHolders(p.repo)
	}
	if then != nil {
		return p
	}
	if is := s.rt.PauseOf(team); is != nil {
		p.paused, p.pausedBy = &is.Since, s.notMe(ctx, is.By)
	}
	said := map[string]foryou.Step{} // the newest that each has written to anybody
	for _, row := range s.collectTranscriptRows(ctx, s.channelOf(ctx, team), team, tasks) {
		if !ofAgenity[row.Kind] && row.CreatedAt.After(said[row.Author].At) {
			said[row.Author] = foryou.Step{Text: row.Body, At: row.CreatedAt}
		}
	}
	for _, is := range agents {
		if !is.Off && !is.Stopped {
			p.agents++
		}
		step := s.rt.LastStep(is.name)
		if !s.isAmong(ctx, step.Private, step.At) {
			step = foryou.Step{}
		}
		if step.At.Before(said[is.name].At) {
			step = said[is.name]
		}
		if step.At.After(p.last) {
			p.last = step.At
		}
		if why := doing(is.name); why.rests() {
			why.Who = is.name
			p.rest = append(p.rest, restsNow{Team: team, Lead: is.name == p.lead, alone: why})
			continue
		}
		if !busy[is.name] {
			continue
		}
		p.work = append(p.work, worksNow{Name: is.name, Team: team, Lead: is.name == p.lead, Model: models[is.name], Ticket: ticketOf(is.name, p.issues, holds), Step: beginning(step.Text), At: step.At})
	}
	first := func(lead bool) int { return map[bool]int{true: 0, false: 1}[lead] }
	slices.SortFunc(p.work, func(a, b worksNow) int {
		return cmp.Or(first(a.Lead)-first(b.Lead), strings.Compare(a.Name, b.Name))
	})
	slices.SortFunc(p.rest, func(a, b restsNow) int {
		return cmp.Or(first(a.Lead)-first(b.Lead), strings.Compare(a.Who, b.Who))
	})
	return p
}

// workedThen is who was at which ticket at a moment of the project, also who is gone since: the last one
// that each of them had begun. Titles are those of today, for the log has none.
func (s *Server) workedThen(team, lead string, issues []board.Issue, c ledger.Course, at int) (all []worksNow) {
	newest := map[string]worksNow{}
	for _, w := range c.Ways {
		now := w.At(at)
		if now.Place != ledger.InWork || now.Who == "" {
			continue
		}
		if is, known := s.rt.Standing(now.Who); known && is.Team != team {
			continue // another project with the same repository
		}
		began := now.From
		for _, step := range w.Steps { // a new size in between is no new beginning
			if step.Place != ledger.InWork || step.Who != now.Who {
				began = -1
			} else if began < 0 {
				began = step.From
			}
			if step.From == now.From {
				break
			}
		}
		one := worksNow{Name: now.Who, Team: team, Lead: now.Who == lead, Ticket: &homeTicket{Number: w.Number}, Since: c.Moments[began].Event.At}
		if i := slices.IndexFunc(issues, func(i board.Issue) bool { return i.Number == w.Number }); i >= 0 {
			one.Ticket = &homeTicket{w.Number, issues[i].Title, issues[i].URL}
		}
		if had, is := newest[now.Who]; !is || one.Since.After(had.Since) {
			newest[now.Who] = one
		}
	}
	return slices.SortedFunc(maps.Values(newest), func(a, b worksNow) int {
		return cmp.Or(a.Since.Compare(b.Since), strings.Compare(a.Name, b.Name))
	})
}

// asNews is what a person reads later of something that an agent has told them. A question that they
// have answered themselves is no news, and neither is what they have taken back.
func asNews(i foryou.Item, ticket *homeTicket) (news, bool) {
	line := news{ID: i.ID, Kind: string(i.Kind), Team: i.Team, By: i.From, Text: i.Text, At: i.At, Ticket: ticket, How: i.How}
	switch i.Kind {
	case foryou.Finished, foryou.Problem:
		return line, true
	case foryou.Decision:
		return line, i.Open()
	case foryou.Question:
		line.At, line.Said = i.Ended, i.Said
		return line, i.How == foryou.Found || i.How == foryou.Closed || i.How == foryou.Gone
	}
	return line, false
}

// onceEach puts the newest first. A ticket that was closed is no news beside the words of the agent
// that has finished it.
func onceEach(all []news) []news {
	told := map[string]bool{}
	for _, n := range all {
		if n.Kind == string(foryou.Finished) && n.Ticket != nil {
			told[fmt.Sprint(n.Team, "#", n.Ticket.Number)] = true
		}
	}
	all = slices.DeleteFunc(all, func(n news) bool { return n.Kind == "ticket" && told[fmt.Sprint(n.Team, "#", n.Ticket.Number)] })
	slices.SortStableFunc(all, func(a, b news) int { return b.At.Compare(a.At) })
	return all
}

// theNewest are so many of the news, and how many there are beside them. What went wrong is always among them:
// after a night with forty finished tickets it would be the first to go.
func theNewest(all []news, most int) (some []news, more int) {
	more = max(len(all)-most, 0)
	for i, out := len(all)-1, more; i >= 0 && out > 0; i-- {
		if all[i].Kind != string(foryou.Problem) {
			all = slices.Delete(all, i, i+1)
			out--
		}
	}
	all = all[:min(len(all), most)]
	return all, more
}

// ─── how it stands, in one sentence ──────────────────────────────

// howFar is how much is proven, and of how much. While nobody has sized a ticket the tickets are counted:
// the log takes each one for as big as the others, and nobody has said those points.
func howFar(c ledger.Lines) (proven, of int, unit string) {
	if c.Tickets > 0 && c.Guessed == c.Scope {
		return c.Done, c.Tickets, "tickets"
	}
	return c.Proven, c.Scope, "points"
}

// far is that in words.
func (p aProject) far() string {
	c := p.counted
	proven, of, unit := howFar(c)
	switch {
	case p.unknown || p.repo != "" && p.read.IsZero() && c.Scope == 0:
		return "The tickets cannot be read now"
	case c.Scope == 0 && slices.ContainsFunc(p.issues, func(i board.Issue) bool { return !i.Dropped && i.Column != "parked" && !p.own[i.Number] }):
		return "The tickets are not counted yet"
	case c.Scope == 0 && c.Own > 0: // what Agenity itself has put there is nothing that they have asked for
		return "Nothing is planned yet"
	case c.Scope == 0:
		return "There is no ticket yet"
	case of == 1:
		return fmt.Sprintf("%d of 1 %s is proven", proven, strings.TrimSuffix(unit, "s"))
	case c.Left == 0:
		return fmt.Sprintf("All %d %s are proven", of, unit)
	}
	return fmt.Sprintf("%d of %d %s are proven", proven, of, unit)
}

// forThem is what waits for whoever reads a sentence about their work: questions, and what else only they can allow or do.
type forThem struct{ questions, more int }

func (w forThem) any() bool { return w.questions+w.more > 0 }

// wait says how much it is. Where some of it is no question, it says the number that the Inbox has.
func (w forThem) wait() string {
	if w.more > 0 {
		return someOf(w.questions+w.more, "thing waits", "things wait") + " for you"
	}
	return someOf(w.questions, "question waits", "questions wait") + " for you"
}

// isFinished is a project in which all that was planned is proven, where nobody works any more and
// nothing waits for a person, whoever that is.
func (p aProject) isFinished(forYou forThem, forOthers []string) bool {
	return p.counted.Scope > 0 && p.counted.Left == 0 && len(p.work) == 0 && !forYou.any() && len(forOthers) == 0
}

// forOthers are the names of those who were asked something too.
func howItStands(p aProject, forYou forThem, forOthers []string, now time.Time) string {
	far := p.far()
	waits := forYou.wait()
	busy := len(p.work)
	switch {
	case p.isFinished(forYou, forOthers) && p.paused != nil:
		return "Finished: " + strings.ToLower(far[:1]) + far[1:] + ". " + p.pausedSince(busy, forYou, now)
	case p.isFinished(forYou, forOthers):
		return "Finished: " + strings.ToLower(far[:1]) + far[1:] + "."
	case p.paused != nil:
		return far + ". " + p.pausedSince(busy, forYou, now)
	case busy > 0 && forYou.any():
		return fmt.Sprintf("%s, %s at work, and %s.", far, someOf(busy, "agent is", "agents are"), waits)
	case busy > 0:
		return fmt.Sprintf("%s, and %s at work.", far, someOf(busy, "agent is", "agents are"))
	case forYou.any():
		return fmt.Sprintf("%s, and nobody is at work: %s.", far, waits)
	case p.agents == 0:
		return far + ", and its agents are stopped."
	case p.allRest():
		return far + map[bool]string{true: ", and its agent rests", false: ", and its agents rest"}[p.agents == 1] + p.untilWhen(now) + "."
	case len(forOthers) > 0:
		return fmt.Sprintf("%s, and nobody is at work: it has asked %s something.", far, strings.Join(forOthers, " and "))
	}
	if still := now.Sub(p.last); !p.last.IsZero() && still >= p.quiet {
		return fmt.Sprintf("%s, and nobody has been at work for %s.", far, howLong(still))
	}
	return far + ", and nobody is at work now."
}

// pausedSince says who has paused a project, since when, and who still finishes a step.
func (p aProject) pausedSince(busy int, forYou forThem, now time.Time) string {
	at, midnight := p.paused.In(now.Location()), time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	since := at.Format("15:04")
	if at.Before(midnight) {
		since = at.Format("2 January, ") + since
	}
	if now.Location() == time.UTC { // nobody knows where they are
		since += " UTC"
	}
	says := "Paused since " + since
	if p.pausedBy != "" {
		says = "Paused by " + p.pausedBy + ", since " + since
	}
	if busy > 0 {
		says += fmt.Sprintf(": %s", map[bool]string{true: "one agent finishes its step", false: fmt.Sprintf("%d agents finish their step", busy)}[busy == 1])
	}
	if forYou.any() {
		says += ", and " + forYou.wait()
	}
	return says + "."
}

// standStill is said after it, in the words that the page of one project has for it (alone in web/src/words/state.js): the
// board says "in work", and nobody works.
func standStill(tickets int) string {
	switch tickets {
	case 0:
		return ""
	case 1:
		return " Nobody works on one ticket that is in work."
	}
	return fmt.Sprintf(" Nobody works on %d tickets that are in work.", tickets)
}

// howItStood is the same for a moment that is over.
func howItStood(p aProject, forYou int) string {
	far := strings.NewReplacer("Nothing is planned yet", "Nothing was planned yet", " are proven", " were proven", " is proven", " was proven", "There is no ticket", "There was no ticket", "are not counted", "were not counted", "cannot be read now", "cannot be read").Replace(p.far())
	return fmt.Sprintf("%s, %s in work, and %s for you.", far, someOf(len(p.work), "ticket was", "tickets were"), someOf(forYou, "question waited", "questions waited"))
}

// howAllStand is the sentence above several projects. The finished ones are named, and the rest of it is of the others.
// needs are the agents that stand still until whoever reads this does something. outside: some of those at work have no
// project, so they do not work in one of these.
func howAllStand(projects int, finished []string, busy int, forYou forThem, needs int, past, outside bool) string {
	if past {
		in := ""
		if projects > 0 && !outside {
			in = " in your " + someOf(projects, "project", "projects")
		}
		return fmt.Sprintf("%s in work%s, and %s for you.", capital(someOf(busy, "ticket was", "tickets were")), in, someOf(forYou.questions, "question waited", "questions waited"))
	}
	says, others := "", projects-len(finished)
	switch n := len(finished); {
	case n > 0 && others == 0 && !forYou.any() && needs == 0 && !outside:
		if n == 1 {
			return fmt.Sprintf("“%s” is finished.", finished[0])
		}
		return fmt.Sprintf("Your %d projects are finished.", n)
	case n == 1:
		says = fmt.Sprintf("“%s” is finished. ", finished[0])
	case n == 2:
		says = fmt.Sprintf("“%s” and “%s” are finished. ", finished[0], finished[1])
	case n > 2:
		says = fmt.Sprintf("%d of your %d projects are finished. ", n, projects)
	}
	if outside {
		others = 0 // it is said of all of them, wherever they work
	}
	says += workIn(others, len(finished) > 0, busy)
	if !forYou.any() && needs == 0 {
		return says + ", and no question waits for you."
	}
	if forYou.any() && needs > 0 {
		says += ", "
	} else {
		says += ", and "
	}
	if forYou.any() {
		says += forYou.wait()
	}
	if forYou.any() && needs > 0 {
		says += ", and "
	}
	if needs > 0 {
		says += someOf(needs, "agent needs", "agents need") + " you"
	}
	return says + "."
}

// workIn is how many work in so many projects. rest: there are others beside these.
func workIn(projects int, rest bool, busy int) string {
	says := "Nobody is at work now"
	if busy == 1 {
		says = "One agent is at work"
	} else if busy > 1 {
		says = fmt.Sprint(busy, " agents are at work")
	}
	switch {
	case projects == 1 && rest:
		says += " in your other project"
	case projects > 1 && rest:
		says += fmt.Sprintf(" in your %d other projects", projects)
	case projects > 1:
		says += fmt.Sprintf(" in your %d projects", projects)
	}
	return says
}

// someOf is a number with what it counts, as somebody writes it.
func someOf(n int, one, more string) string {
	if n == 1 {
		return "one " + one
	}
	return fmt.Sprint(n, " ", more)
}

func capital(text string) string { return strings.ToUpper(text[:1]) + text[1:] }

func howLong(d time.Duration) string {
	switch {
	case d < 2*time.Hour:
		return fmt.Sprint(int(d.Minutes()), " minutes")
	case d < 48*time.Hour:
		return fmt.Sprint(int(d.Hours()), " hours")
	}
	return fmt.Sprint(int(d.Hours()/24), " days")
}
