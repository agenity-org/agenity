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

	Questions []foryou.Item `json:"questions"` // the oldest first
	Look      []foryou.Item `json:"look"`      // what there is to look at
	Work      []worksNow    `json:"work"`      // who is at work
	News      []news        `json:"news"`      // the newest first
	More      int           `json:"more_news"` // that are not in the list
	Since     time.Time     `json:"since"`     // what is new came after that
	First     bool          `json:"first"`     // they have not been here before, so it is one day
	Decided   []foryou.Item `json:"decided"`   // that the person can still take back, the newest first
	Waited    []foryou.Day  `json:"waited"`    // how much the person was needed, today last
	Kept      int           `json:"kept"`      // so many things they have kept for themselves, of all projects
	Projects  []homeInShort `json:"projects"`  // only on the page above all
	Tickets   string        `json:"tickets"`   // "", "none", "old" (the server does not answer) or "not read"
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
	ToLookAt int    `json:"to_look_at"`
	Proven   int    `json:"proven"` // points
	Of       int    `json:"of"`
}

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

func (s *Server) homeRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/home", s.home)
	mux.HandleFunc("POST /api/v1/home/visit", s.visitsHome)
}

// home answers with one project. Where the address names none it is all of them, or the only one.
func (s *Server) home(w http.ResponseWriter, r *http.Request) {
	if !s.keepsChats(w) {
		return
	}
	at := s.rt.PersonsClock()
	past := r.URL.Query().Has("at")
	if past {
		then, err := time.Parse(time.RFC3339, r.URL.Query().Get("at"))
		if err != nil || then.After(at) {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "at is a moment that is over, like 2027-01-10T14:30:00Z."})
			return
		}
		at = then.In(at.Location())
	}
	agents := s.whoIsWhere()
	all := s.itsTeams(agents)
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
	s.rt.ForYou().Visits(where, time.Now())
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// itsTeams are the projects that somebody works in, and those that still have something for the person.
func (s *Server) itsTeams(agents map[string][]anAgent) []string {
	all := slices.Collect(maps.Keys(agents))
	for _, i := range s.rt.ForYou().All(func(i foryou.Item) bool { return i.Open() && (i.Kind == foryou.Question || i.Kind == foryou.Look) }) {
		all = append(all, i.Team)
	}
	slices.Sort(all)
	return slices.Compact(all)
}

type anAgent struct {
	name string
	runtime.Standing
}

// whoIsWhere are the agents of each project that a person sees there.
func (s *Server) whoIsWhere() map[string][]anAgent {
	in := map[string][]anAgent{}
	for _, name := range s.allAgents() {
		is, known := s.rt.Standing(name)
		if known && !is.Itself() && is.Led == "" && is.Takes == "" && runtime.KindOf(is.Role) != runtime.RoleMemberShepherd {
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
	issues     []board.Issue // for their titles, columns and ends
	read       time.Time     // when the server has given them
	counted    ledger.Day    // as the log has it, see ledger.Fold
	repo       string
	last       time.Time // the newest word of an agent
}

func (s *Server) homeOf(ctx context.Context, names []string, agents map[string][]anAgent, all bool, now time.Time, past bool) home {
	where, one := allProjects, (*string)(nil)
	if !all {
		where, one = names[0], &names[0]
	}
	since := time.Time{}
	h := home{All: all, Names: s.itsTeams(agents), Past: past, Now: now, News: []news{}, Work: []worksNow{}, Decided: []foryou.Item{}, Projects: []homeInShort{}, Waited: []foryou.Day{}}
	if past {
		h.Questions, h.Look = s.waitedThen(foryou.Question, one, now), s.waitedThen(foryou.Look, one, now)
	} else {
		since = s.rt.ForYou().Since(where, now)
		h.Questions, h.Look, h.Waited = s.waiting(foryou.Question, one), s.waiting(foryou.Look, one), s.rt.ForYou().Days(one, now, waitedDays)
		h.Kept = len(s.rt.ForYou().Mine())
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
	busy, tasks := s.inAStep(), s.readSent(ctx)
	var under sync.WaitGroup
	for i, name := range names {
		under.Go(func() { projects[i] = s.aProject(ctx, name, agents[name], busy, tasks, then) })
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
	tickets := map[string]*homeTicket{}
	for _, p := range projects {
		short := homeInShort{Name: p.name, Lead: p.lead, ForYou: count(h.Questions, p.name), AtWork: len(p.work), ToLookAt: count(h.Look, p.name), Proven: p.counted.Proven, Of: p.counted.Scope}
		if past {
			short.Says = howItStood(p, short.ForYou)
		} else {
			short.Says = howItStands(p, short.ForYou, now)
		}
		h.Projects = append(h.Projects, short)
		h.Work = append(h.Work, p.work...)
		for _, i := range p.issues {
			t := &homeTicket{i.Number, i.Title, i.URL}
			tickets[fmt.Sprint(p.repo, "#", i.Number)] = t
			if i.Ended != nil && !i.Dropped && i.Ended.After(since) && !i.Ended.After(now) {
				h.News = append(h.News, news{ID: fmt.Sprint("ticket ", i.Number, " ", p.name), Kind: "ticket", Team: p.name, Text: i.Title, At: *i.Ended, Ticket: t})
			}
		}
		if !all {
			h.homeInShort, h.Guessed, h.Read = short, p.counted.Guessed, p.read
			switch {
			case p.repo == "":
				h.Tickets = "none"
			case p.read.IsZero():
				h.Tickets = "not read"
			case !past && now.Sub(p.read) > 2*time.Minute:
				h.Tickets = "old"
			}
		}
	}
	for _, i := range s.rt.ForYou().All(func(i foryou.Item) bool { return one == nil || i.Team == *one }) {
		i = s.asItIsNow(i)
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
	slices.Reverse(h.Decided)
	h.Decided = h.Decided[:min(len(h.Decided), mostDecided)]
	h.News = onceEach(h.News)
	h.More = max(len(h.News)-mostNews, 0)
	h.News = h.News[:len(h.News)-h.More]
	if !all {
		h.Projects = []homeInShort{}
		return h
	}
	// What needs the person first, then where somebody works.
	slices.SortStableFunc(h.Projects, func(a, b homeInShort) int {
		return cmp.Or(b.ForYou-a.ForYou, b.AtWork-a.AtWork, strings.Compare(a.Name, b.Name))
	})
	h.ForYou, h.AtWork, h.ToLookAt = len(h.Questions), len(h.Work), len(h.Look)
	h.Says = howAllStand(len(names), h.AtWork, h.ForYou, past)
	return h
}

// waitedThen is what waited at a moment that is over.
func (s *Server) waitedThen(kind foryou.Kind, team *string, at time.Time) []foryou.Item {
	all := s.rt.ForYou().All(func(i foryou.Item) bool {
		return i.Kind == kind && (team == nil || i.Team == *team) && !i.At.After(at) && (i.Open() || i.Ended.After(at))
	})
	for n := range all {
		all[n].How, all[n].Ended, all[n].Said = "", time.Time{}, ""
	}
	return all
}

// aProject looks at all that a project does now, or at what the log knows of a moment before.
func (s *Server) aProject(ctx context.Context, team string, agents []anAgent, busy map[string]bool, tasks sent, then *time.Time) aProject {
	p := aProject{name: team}
	who := s.rt.Raci(team)
	p.lead = who.Lead
	models := map[string]string{}
	for _, a := range who.Who {
		models[a.Name] = cmp.Or(a.ModelName, a.Model)
	}
	if at := slices.IndexFunc(agents, func(a anAgent) bool { return a.Leads() }); p.lead == "" && at >= 0 {
		p.lead = agents[at].name // it leads without a goal
	}
	for _, is := range agents { // the lead has it first, else whoever does
		if repo := s.rt.TicketRepo(is.Standing); repo != "" && (p.repo == "" || is.name == p.lead) {
			p.repo = repo
		}
	}
	var holds map[int]string
	if p.repo != "" {
		p.issues, p.read = s.ticketsNear(ctx, p.repo)
		at := s.rt.PersonsClock()
		if then != nil {
			at = *then
		}
		is, works, err := s.Scribe.At(ctx, p.repo, at)
		if err == nil && len(is.Days) > 0 {
			p.counted = is.Days[len(is.Days)-1]
		}
		if then != nil {
			p.work = s.workedThen(team, p.lead, p.issues, works)
			return p
		}
		holds = s.rt.TicketHolders(p.repo)
	}
	if then != nil {
		return p
	}
	said := map[string]foryou.Step{} // the newest that each has written to anybody
	for _, row := range s.collectTranscriptRows(ctx, s.channelOf(ctx, team), team, tasks) {
		if row.CreatedAt.After(said[row.Author].At) {
			said[row.Author] = foryou.Step{Text: row.Body, At: row.CreatedAt}
		}
	}
	for _, is := range agents {
		if !is.Off && !is.Stopped {
			p.agents++
		}
		step := s.rt.LastStep(is.name)
		if step.At.Before(said[is.name].At) {
			step = said[is.name]
		}
		if step.At.After(p.last) {
			p.last = step.At
		}
		if !busy[is.name] {
			continue
		}
		one := worksNow{Name: is.name, Team: team, Lead: is.name == p.lead, Model: models[is.name], Step: beginning(step.Text), At: step.At}
		for _, i := range p.issues {
			if holds[i.Number] == is.name && !i.Closed && (one.Ticket == nil || i.Column == "in-progress") {
				one.Ticket = &homeTicket{i.Number, i.Title, i.URL}
			}
		}
		p.work = append(p.work, one)
	}
	slices.SortFunc(p.work, func(a, b worksNow) int {
		if a.Lead != b.Lead {
			return map[bool]int{true: -1, false: 1}[a.Lead]
		}
		return strings.Compare(a.Name, b.Name)
	})
	return p
}

// workedThen is who was at which ticket, also who is gone since. Titles are those of today: the log has none.
func (s *Server) workedThen(team, lead string, issues []board.Issue, works map[string]board.Worked) (all []worksNow) {
	for name, on := range works {
		if is, known := s.rt.Standing(name); known && is.Team != team {
			continue // another project with the same repository
		}
		one := worksNow{Name: name, Team: team, Lead: name == lead, Ticket: &homeTicket{Number: on.Ticket}, Since: on.Since}
		if i := slices.IndexFunc(issues, func(i board.Issue) bool { return i.Number == on.Ticket }); i >= 0 {
			one.Ticket = &homeTicket{on.Ticket, issues[i].Title, issues[i].URL}
		}
		all = append(all, one)
	}
	slices.SortFunc(all, func(a, b worksNow) int { return a.Since.Compare(b.Since) })
	return all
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

// ─── how it stands, in one sentence ──────────────────────────────

// far is how much of a project is proven, as the log counts it.
func (p aProject) far() string {
	c := p.counted
	switch {
	case p.repo != "" && p.read.IsZero() && c.Scope == 0:
		return "The tickets cannot be read now"
	case c.Scope == 0 && slices.ContainsFunc(p.issues, func(i board.Issue) bool { return !i.Dropped && i.Column != "parked" }):
		return "The tickets are not counted yet"
	case c.Scope == 0:
		return "There is no ticket yet"
	case c.Scope == 1:
		return fmt.Sprintf("%d of 1 point is proven", c.Proven)
	case c.Left == 0:
		return fmt.Sprintf("All %d points are proven", c.Scope)
	}
	return fmt.Sprintf("%d of %d points are proven", c.Proven, c.Scope)
}

func howItStands(p aProject, forYou int, now time.Time) string {
	far := p.far()
	waits := someOf(forYou, "question waits", "questions wait") + " for you"
	busy := len(p.work)
	switch {
	case busy > 0 && forYou > 0:
		return fmt.Sprintf("%s, %s at work, and %s.", far, someOf(busy, "agent is", "agents are"), waits)
	case busy > 0:
		return fmt.Sprintf("%s, and %s at work.", far, someOf(busy, "agent is", "agents are"))
	case forYou > 0:
		return fmt.Sprintf("%s, and nobody is at work: %s.", far, waits)
	case p.agents == 0:
		return far + ", and its agents are stopped."
	case p.counted.Scope > 0 && p.counted.Left == 0:
		return far + "."
	}
	if still := now.Sub(p.last); !p.last.IsZero() && still >= 10*time.Minute {
		return fmt.Sprintf("%s, and nobody has been at work for %s.", far, howLong(still))
	}
	return far + ", and nobody is at work now."
}

// howItStood is the same for a moment that is over.
func howItStood(p aProject, forYou int) string {
	far := strings.NewReplacer(" are proven", " were proven", " is proven", " was proven", "There is no ticket", "There was no ticket", "are not counted", "were not counted", "cannot be read now", "cannot be read").Replace(p.far())
	return fmt.Sprintf("%s, %s in work, and %s for you.", far, someOf(len(p.work), "ticket was", "tickets were"), someOf(forYou, "question waited", "questions waited"))
}

func howAllStand(projects, busy, forYou int, past bool) string {
	if past {
		return fmt.Sprintf("%s in work in your %s, and %s for you.", capital(someOf(busy, "ticket was", "tickets were")), someOf(projects, "project", "projects"), someOf(forYou, "question waited", "questions waited"))
	}
	says := "Nobody is at work now"
	if busy == 1 {
		says = "One agent is at work"
	} else if busy > 1 {
		says = fmt.Sprint(busy, " agents are at work")
	}
	if projects > 1 {
		says += fmt.Sprintf(" in your %d projects", projects)
	}
	if forYou == 0 {
		return says + ", and nothing waits for you."
	}
	return says + ", and " + someOf(forYou, "question waits", "questions wait") + " for you."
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

// ─── the tickets, without asking the Git server for each look ────

const (
	ticketsFresh = 20 * time.Second       // as board.Scribe has it, which is asked together with them
	ticketsWait  = 3 * time.Second        // for the first ones
	ticketsSoon  = 300 * time.Millisecond // later: the page gets those of before, and hears when there are newer ones
	ticketsTake  = 30 * time.Second
)

// ticketRead are the tickets of one repository, as they were a moment ago.
type ticketRead struct {
	mu     sync.Mutex
	tried  time.Time
	read   time.Time // when the server has answered last
	issues []board.Issue
	asks   chan struct{} // closed when the one who asks now is back
	late   bool          // somebody has got the older ones meanwhile
}

// ticketsNear are the tickets of a repository, and when they were read, never if that is zero. Many
// pages ask at once, and one of them asks the Git server. The log hears of the same news.
func (s *Server) ticketsNear(ctx context.Context, repo string) (issues []board.Issue, read time.Time) {
	kept, _ := s.tickets.LoadOrStore(repo, &ticketRead{})
	t := kept.(*ticketRead)
	t.mu.Lock()
	if t.asks == nil && time.Since(t.tried) > ticketsFresh {
		t.asks = make(chan struct{})
		go s.asksForTickets(context.WithoutCancel(ctx), repo, t)
	}
	asks, wait := t.asks, ticketsWait
	if !t.read.IsZero() {
		wait = ticketsSoon
	}
	t.mu.Unlock()
	if asks != nil {
		select {
		case <-asks:
		case <-time.After(wait):
		case <-ctx.Done():
		}
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.late = t.asks != nil
	return t.issues, t.read
}

func (s *Server) asksForTickets(ctx context.Context, repo string, t *ticketRead) {
	ctx, cancel := context.WithTimeout(ctx, ticketsTake)
	defer cancel()
	var log sync.WaitGroup
	log.Go(func() { _, _ = s.Scribe.State(ctx, repo, time.Now()) }) // it asks the server for what the log lacks
	var found []board.Issue
	b, err := board.Open(s.rt.StateDir(), repo)
	if err == nil {
		found, _, err = b.List(ctx, "all")
	}
	log.Wait()
	t.mu.Lock()
	if t.tried = time.Now(); err == nil {
		t.issues, t.read = found, t.tried
	}
	late := t.late && err == nil
	close(t.asks)
	t.asks, t.late = nil, false
	t.mu.Unlock()
	if late && s.transcripts != nil {
		s.transcripts.notify(allTeams)
	}
}
