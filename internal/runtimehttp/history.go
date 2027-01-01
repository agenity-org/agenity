package runtimehttp

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/history"
	"github.com/agenity-org/agenity/internal/persistence"
	"github.com/agenity-org/agenity/internal/rights"
	"github.com/agenity-org/agenity/internal/runtime"
	"github.com/agenity-org/agenity/internal/trouble"
)

// What agents do and did, and who has changed what (docs/adr/0069).
//
//	GET /api/v1/history                  the agents and runs that are over, the newest first: team= person= kind= q= since= until= before= limit=
//	GET /api/v1/history/{id}             one of them, or one at work, with all its steps
//	GET /api/v1/history/{id}/raw         what its program has written itself, as a file
//	GET /api/v1/steps/stream             server-sent events: the last steps of all at work (team=), or all news of one (agent=)
//	GET /api/v1/records                  who did what: team= who= kind= q= since= until= before= limit=
//	GET /api/v1/records/export           the same as a table
//	GET /api/v1/records/storage          how much of all this is kept, and where
//	POST /api/v1/sessions/{name}/interrupt  it stops what it does now, and waits
func (s *Server) historyRoutes(mux router) {
	mux.HandleFunc("GET /api/v1/history", s.pastAgents)
	mux.HandleFunc("GET /api/v1/history/{id}", s.pastAgent)
	mux.HandleFunc("GET /api/v1/history/{id}/raw", s.pastRaw)
	mux.HandleFunc("GET /api/v1/steps/stream", s.stepsStream)
	mux.HandleFunc("GET /api/v1/records", s.records)
	mux.HandleFunc("GET /api/v1/records/export", s.takesRecordsOut)
	mux.HandleFunc("GET /api/v1/records/storage", s.recordsLie)
	mux.HandleFunc("POST /api/v1/sessions/{name}/interrupt", s.interrupts)
}

// ─── who may ─────────────────────────────────────────────────────

// ofPast is about one project, or about all in which whoever asks reads along (docs/adr/0062).
func ofPast(c *aCall) []aim {
	if team := c.URL.Query().Get("team"); team != "" {
		return []aim{ofProject(team, rights.ReadHistory)}
	}
	return []aim{ownRows(rights.ReadHistory)}
}

// readsPast says whether whoever asks may read what an agent did. What somebody talks about with Agenity itself is theirs.
func (s *Server) readsPast(ctx context.Context, p history.Past) bool {
	if _, private := runtime.ItselfTalkOf(p.Team); private {
		return s.mayRead(ctx, p.Team)
	}
	return s.rt.RightOfPast(p, s.asker(ctx)).Has(rights.ReadHistory)
}

// readsWords says whether they read what it was told, did and said too: it can have read documents that they may not open. Who the
// persons of the mark are now follows from when it was written, and at work that is now.
func (s *Server) readsWords(ctx context.Context, p history.Past) bool {
	return s.isAmong(ctx, p.Private, p.Ended)
}

// whyClosed says why somebody does not read them.
func (s *Server) whyClosed(private string, at time.Time) string {
	return "This agent has read documents that not everybody here may open. " + s.onlyThese(private, at)
}

// teamsToRead are the projects for a list, nil for all there are. One that is gone still has its owners. The last two are no
// projects: an agent in none belongs to whoever ordered it, so the list still asks readsPast for each.
func (s *Server) teamsToRead(ctx context.Context, team string) []string {
	switch {
	case team != "" && s.mayRead(ctx, team):
		return []string{team}
	case team != "":
		return []string{}
	case s.alone():
		return nil
	}
	teams := s.rt.AllProjects()
	past, _ := s.rt.Book().Store.PlacesOfPast(ctx)
	for _, p := range past {
		teams = append(teams, p.Team)
	}
	slices.Sort(teams)
	return append(slices.DeleteFunc(slices.Compact(teams), func(name string) bool { return name == "" || name == "default" || !s.mayRead(ctx, name) }), "", "default")
}

// ─── how the page sees them ──────────────────────────────────────

type seenTicket struct {
	Number int    `json:"number"`
	Title  string `json:"title,omitempty"`
}

// seenPast is an agent. A person is a name, and "" is who asks or nobody else.
type seenPast struct {
	ID          string       `json:"id"`
	Name        string       `json:"name"`
	Team        string       `json:"team"`
	Kind        string       `json:"kind"`
	Program     string       `json:"program,omitempty"`
	ProgramName string       `json:"program_name,omitempty"`
	Model       string       `json:"model,omitempty"`
	By          string       `json:"by,omitempty"`
	ByAgent     string       `json:"by_agent,omitempty"`
	AccountOf   *string      `json:"account_of,omitempty"` // whose subscription, not there when it used none
	Began       time.Time    `json:"began"`
	Ended       *time.Time   `json:"ended,omitempty"`
	How         string       `json:"how,omitempty"`
	First       string       `json:"first,omitempty"`
	Says        string       `json:"says,omitempty"`
	Tickets     []seenTicket `json:"tickets"`
	Tokens      int64        `json:"tokens"`
	Steps       int          `json:"steps"`
	Made        int          `json:"made"`
	Called      int          `json:"called"`
	From        string       `json:"from,omitempty"`
	Next        string       `json:"next,omitempty"`
	Of          string       `json:"of,omitempty"`
	Silent      bool         `json:"silent,omitempty"`
	Raw         bool         `json:"raw"`
	Where       string       `json:"where,omitempty"`  // it worked at another place
	Theirs      string       `json:"theirs,omitempty"` // why whoever asks does not read what it did, and who does
}

// asPast shows agents. The titles of the tickets of a project are looked up once.
func (s *Server) asPast(ctx context.Context) func(p history.Past) seenPast {
	titles := map[string]map[int]string{}
	return func(p history.Past) seenPast {
		is := seenPast{ID: p.ID, Name: p.Name, Team: p.Team, Kind: p.Kind, Program: p.Program, ProgramName: p.ProgramName, Model: p.Model, ByAgent: p.ByAgent, Began: p.Began,
			How: p.How, First: p.First, Says: p.Says, Tickets: []seenTicket{}, Tokens: p.Tokens, Steps: p.Steps, Made: p.Made, Called: p.Called, From: p.From, Next: p.Next, Of: p.Of,
			Silent: p.Silent, Raw: p.Raw.Path != "" || p.Raw.Talk, Where: p.Raw.Far}
		if p.Ended != (time.Time{}) {
			is.Ended = &p.Ended
		}
		if !s.readsWords(ctx, p) {
			is.First, is.Says, is.Steps, is.Made, is.Called, is.Raw, is.Theirs = "", "", 0, 0, 0, false, s.whyClosed(p.Private, p.Ended)
		}
		is.By = s.notMeThen(ctx, p.Person, p.Began)
		if p.AccountOf != nil {
			whose := s.notMeThen(ctx, *p.AccountOf, p.Began)
			is.AccountOf = &whose
		}
		known := titles[p.Project]
		if known == nil && len(p.Tickets) > 0 {
			known = s.Scribe.Titles(p.Project)
			titles[p.Project] = known
		}
		for _, n := range p.Tickets {
			is.Tickets = append(is.Tickets, seenTicket{n, known[n]})
		}
		return is
	}
}

type seenWho struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Me   bool   `json:"me,omitempty"`
}

// asPeople are persons of the store for a list to choose from, none when there is only one here.
func (s *Server) asPeople(ctx context.Context, ids []string) []seenWho {
	if s.People == nil || !s.People.Several() {
		return nil
	}
	all := []seenWho{}
	for _, id := range ids {
		is := seenWho{ID: cmp.Or(id, s.People.First()), Name: s.People.NameOf(id), Me: id == s.who(ctx)}
		if !slices.ContainsFunc(all, func(p seenWho) bool { return p.ID == is.ID }) {
			all = append(all, is)
		}
	}
	return all
}

// inStore is the ID of a person as the store has it: "" for the first.
func (s *Server) inStore(id string) string {
	if s.People != nil && id == s.People.First() {
		return ""
	}
	return id
}

// ─── the questions ───────────────────────────────────────────────

var notKept = trouble.Says("What agents did cannot be read now.", nil)

func (s *Server) book(w http.ResponseWriter) *history.Book {
	if s.rt != nil {
		if b := s.rt.Book(); b != nil {
			return b
		}
	}
	writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": notKept})
	return nil
}

func noHistory(w http.ResponseWriter, err error) {
	if errors.Is(err, history.ErrPlace) {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "This list goes on nowhere from here. Open it again."})
		return
	}
	writeJSON(w, http.StatusInternalServerError, map[string]any{"error": plain(err)})
}

// timesAsked are the times that a list is asked for.
func timesAsked(r *http.Request) (since, until time.Time, err error) {
	for name, to := range map[string]*time.Time{"since": &since, "until": &until} {
		if v := r.URL.Query().Get(name); v != "" {
			if *to, err = time.Parse(time.RFC3339, v); err != nil {
				return since, until, fmt.Errorf("%s is no time: %q", name, v)
			}
		}
	}
	return since, until, nil
}

func (s *Server) pastAgents(w http.ResponseWriter, r *http.Request) {
	book := s.book(w)
	if book == nil {
		return
	}
	ctx, q := r.Context(), r.URL.Query()
	since, until, err := timesAsked(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	limit, _ := strconv.Atoi(q.Get("limit"))
	ask := history.Ask{Teams: s.teamsToRead(ctx, q.Get("team")), Words: q.Get("q"), Since: since, Until: until, Before: q.Get("before"), Limit: limit}
	if q.Has("person") {
		id := s.inStore(q.Get("person"))
		ask.Person = &id
	}
	if q.Has("kind") {
		ask.Kinds = strings.Split(q.Get("kind"), ",")
	}
	shows, all, next, last := s.asPast(ctx), []seenPast{}, "", ""
	for more := true; more && next == ""; more = ask.Before != "" { // it goes on only where they see another one
		found, goesOn, err := book.Find(ctx, ask)
		if err != nil {
			noHistory(w, err)
			return
		}
		for _, p := range found {
			if !s.readsPast(ctx, p) || !s.readsWords(ctx, p) && !p.IsFoundBy(ask.Words) { // nor do they hear that these words stand there
				continue
			}
			if len(all) == ask.Most() {
				next = last
				break
			}
			all, last = append(all, shows(p)), p.After()
		}
		ask.Before = goesOn
	}
	answer := map[string]any{"agents": all, "next": next}
	if s.People != nil && s.People.Several() && q.Get("before") == "" {
		ids, err := book.Store.PeopleOfPast(ctx, slices.DeleteFunc(ask.Teams, func(name string) bool { return !s.mayRead(ctx, name) }))
		if err != nil {
			noHistory(w, err)
			return
		}
		answer["people"] = s.asPeople(ctx, ids)
	}
	writePacked(w, r, answer)
}

// onePast looks for one that who asks may see. Of all others it says that there is none.
func (s *Server) onePast(w http.ResponseWriter, r *http.Request) (*history.Past, *history.Talk) {
	if s.book(w) == nil {
		return nil, nil
	}
	is, talk, err := s.rt.PastOf(r.Context(), r.PathValue("id"))
	if err != nil {
		noHistory(w, err)
		return nil, nil
	}
	if is == nil || !s.readsPast(r.Context(), *is) {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "There is no such agent."})
		return nil, nil
	}
	return is, talk
}

func (s *Server) pastAgent(w http.ResponseWriter, r *http.Request) {
	is, talk := s.onePast(w, r)
	if is == nil {
		return
	}
	agent := s.asPast(r.Context())(*is)
	for _, other := range []*string{&agent.From, &agent.Next} {
		if *other == "" {
			continue
		}
		if one, _, err := s.rt.PastOf(r.Context(), *other); err != nil || one == nil || !s.readsPast(r.Context(), *one) {
			*other = "" // nothing leads to what they would not find
		}
	}
	if agent.Theirs != "" {
		talk = &history.Talk{}
	}
	writePacked(w, r, map[string]any{"agent": agent, "steps": orNone(talk.Steps), "made": orNone(talk.Made), "called": orNone(talk.Called), "left": talk.Left, "rev": talk.Rev()})
}

func orNone[T any](all []T) []T {
	if all == nil {
		return []T{}
	}
	return all
}

func (s *Server) pastRaw(w http.ResponseWriter, r *http.Request) {
	is, talk := s.onePast(w, r)
	if is == nil {
		return
	}
	if !s.readsWords(r.Context(), *is) {
		writeJSON(w, http.StatusForbidden, map[string]any{"error": s.whyClosed(is.Private, is.Ended)})
		return
	}
	if talk.Hides() { // the record of its program knows nobody for whom something is not
		writeJSON(w, http.StatusForbidden, map[string]any{"error": "Somebody has written something to this agent for themselves alone. So nobody takes out its whole record. Its steps are here."})
		return
	}
	if (is.How == history.Moved || !talk.Begins.IsZero()) && !s.alone() {
		writeJSON(w, http.StatusForbidden, map[string]any{"error": "This agent has worked in more than one project, and its whole record holds all of it. So nobody takes it out. Its steps are here."})
		return
	}
	isAbout(r.Context(), runtime.Place{ID: is.ID, Team: is.Team, Project: is.Project, Also: is.Also})
	text, cut, err := s.rt.RawOf(r.Context(), *is)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": plain(err)})
		return
	}
	h := w.Header()
	h.Set("Content-Type", "text/plain; charset=utf-8")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Cache-Control", "no-store")
	h.Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", fileName(is.Name)+".jsonl"))
	if cut {
		h.Set("X-Agenity-Cut", "true") // only its end is there
	}
	_, _ = w.Write(text)
}

// fileName takes from a name what every system can write.
func fileName(name string) string {
	return strings.Map(func(c rune) rune {
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_' {
			return c
		}
		return '-'
	}, name)
}

// ─── at work ─────────────────────────────────────────────────────

const (
	lastSteps = 6  // of each, where all of them are on one page
	allSteps  = 50 // of one, at the beginning. The page has read the others already
)

func (s *Server) stepsStream(w http.ResponseWriter, r *http.Request) {
	if s.book(w) == nil {
		return
	}
	ctx, team, agent := r.Context(), r.URL.Query().Get("team"), r.URL.Query().Get("agent")
	over := s.endOf(w) // the browser opens it again
	defer over.Stop()
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-cache")
	h.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	out := http.NewResponseController(w)
	sends := func(event string, v any) {
		text, _ := json.Marshal(v)
		_, _ = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, text)
	}
	next, done := s.rt.Looks()
	defer done()
	heart := time.NewTicker(25 * time.Second)
	defer heart.Stop()
	newest := either(agent == "", lastSteps, allSteps)
	revs, shown, closed := map[string]int64{}, map[string]history.Past{}, map[string]string{} // closed: why they read nothing of it
	gone := func(id string) {
		delete(shown, id)
		delete(closed, id)
		sends("gone", map[string]any{"id": id})
	}
	for {
		news := next()
		did, all := s.rt.StepsNow(revs, newest, agent != "")
		for id, is := range shown {
			if !all[id] || !s.readsPast(ctx, is) {
				gone(id)
			}
		}
		slices.SortFunc(did, func(a, b runtime.StepsOf) int { return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.ID, b.ID)) })
		for _, one := range did {
			if was, is := shown[one.ID]; is && !was.Began.Equal(one.Began) { // it is in another project now, and begins anew
				gone(one.ID)
			}
			revs[one.ID] = one.Rev
			if agent != "" && one.ID != agent || team != "" && one.Team != team || !s.readsPast(ctx, one.Past) {
				continue
			}
			shown[one.ID] = one.Past
			is := map[string]any{"id": one.ID, "name": one.Name, "team": one.Team, "program_name": one.ProgramName, "by": s.notMeThen(ctx, one.Person, one.Began), "rev": one.Rev, "steps": orNone(one.Steps)}
			if one.AccountOf != nil {
				is["account_of"] = s.notMeThen(ctx, *one.AccountOf, one.Began)
			}
			if s.readsWords(ctx, one.Past) {
				delete(closed, one.ID)
			} else if why := s.whyClosed(one.Private, one.Ended); closed[one.ID] == why {
				continue // nor how often it does something
			} else {
				closed[one.ID], is["theirs"], is["steps"], is["rev"] = why, why, []history.Step{}, 0
			}
			sends("steps", is)
		}
		if out.Flush() != nil {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-over.C:
			return
		case <-news:
		case <-heart.C:
			_, _ = fmt.Fprint(w, ": still here\n\n")
		}
	}
}

// interrupts is what the Esc key does in the terminal of an agent.
func (s *Server) interrupts(w http.ResponseWriter, r *http.Request) {
	if s.rt == nil {
		http.NotFound(w, r)
		return
	}
	if err := s.rt.Interrupt(s.who(r.Context()), r.PathValue("name")); err != nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": plain(err)})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// ─── the records ─────────────────────────────────────────────────

func (s *Server) asksRecords(w http.ResponseWriter, r *http.Request) (a history.AskRecords, ok bool) {
	ctx, q := r.Context(), r.URL.Query()
	since, until, err := timesAsked(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return a, false
	}
	limit, _ := strconv.Atoi(q.Get("limit"))
	places, all := s.placesOf(ctx, q.Get("team"))
	a = history.AskRecords{Places: places, Every: all, Who: q.Get("who"), Only: s.People == nil || !s.People.Several(), Kind: q.Get("kind"), Words: q.Get("q"),
		Since: since, Until: until, Before: q.Get("before"), Limit: limit}
	if person, id := history.WhoIs(a.Who); person {
		a.Who = history.ByPerson(s.inStore(id))
	}
	if !s.alone() {
		if a.Common = q.Get("team") == ""; !s.mayRead(ctx, "") {
			a.Own = history.ByPerson(s.who(ctx))
		}
		a.Sees = func(one history.Act) bool {
			return !slices.ContainsFunc(one.Also, func(team string) bool { return !s.mayRead(ctx, team) })
		}
	} else if all && s.AuditEventStore != nil { // as in the list of these calls
		a.Outside = s.callsOfOthers
	}
	return a, true
}

// callsOfOthers are the calls between agents that belong to different people or places, each with its own proof (docs/adr/0029).
func (s *Server) callsOfOthers(ctx context.Context, since, until time.Time, limit int) ([]history.Act, error) {
	q := persistence.AuditEventListOpts{OrgID: s.effectiveDaemonOrgID(), Limit: limit}
	if !since.IsZero() {
		q.Since = &since
	}
	if !until.IsZero() {
		q.Until = &until
	}
	found, err := s.AuditEventStore.List(ctx, q)
	if err != nil {
		return nil, err
	}
	acts := make([]history.Act, len(found))
	for i, e := range found {
		says := "has called " + cmp.Or(e.Callee, "an agent here")
		if e.Error != "" {
			says += " in vain"
		}
		acts[i] = history.Act{ID: "call-" + e.ID, At: e.Timestamp, Kind: history.FromOutside, Who: history.ByAgent(cmp.Or(e.Caller, "somebody outside")), Does: says, About: e.Error}
	}
	return acts, nil
}

// whoDid is how who asks sees somebody of the records. Of a person whom the ledger does not name there is no name.
func (s *Server) whoDid(ctx context.Context, who string, at time.Time) (name, side string, me bool) {
	person, id := history.WhoIs(who)
	switch {
	case who == "":
		return "Agenity", history.Itself, false
	case !person:
		return id, "agent", false
	case id == "?":
		return "", "person", false
	}
	id = s.whoIs(id, at)
	return s.nameOf(id), "person", id == s.who(ctx)
}

func (s *Server) records(w http.ResponseWriter, r *http.Request) {
	book := s.book(w)
	if book == nil {
		return
	}
	ask, ok := s.asksRecords(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	found, next, err := book.Records(ctx, ask)
	if err != nil {
		noHistory(w, err)
		return
	}
	type seen struct {
		ID     string    `json:"id"`
		At     time.Time `json:"at"`
		Who    string    `json:"who"`
		Side   string    `json:"side"`
		Me     bool      `json:"me,omitempty"`
		Does   string    `json:"does"`
		About  string    `json:"about,omitempty"`
		Team   string    `json:"team,omitempty"`
		Ticket int       `json:"ticket,omitempty"`
		Agent  string    `json:"agent,omitempty"`
		Kind   string    `json:"kind"`
	}
	all := make([]seen, len(found))
	for i, a := range found {
		all[i] = seen{ID: a.ID, At: a.At, Does: a.Does, About: a.About, Team: a.Team, Ticket: a.Ticket, Agent: a.Agent, Kind: a.Kind}
		all[i].Who, all[i].Side, all[i].Me = s.whoDid(ctx, a.Who, a.At)
	}
	answer := map[string]any{"records": all, "next": next}
	if s.People != nil && s.People.Several() && ask.Before == "" {
		ids := []string{}
		for _, p := range s.People.List() {
			ids = append(ids, s.inStore(p.ID))
		}
		answer["people"] = s.asPeople(ctx, ids)
	}
	writePacked(w, r, answer)
}

// recordsLie says how much is kept and where. It counts over all projects, so it is for whoever runs this Agenity.
func (s *Server) recordsLie(w http.ResponseWriter, r *http.Request) {
	book := s.book(w)
	if book == nil {
		return
	}
	is, err := book.Lies(r.Context())
	if err != nil {
		noHistory(w, err)
		return
	}
	writeJSON(w, http.StatusOK, is)
}

func (s *Server) takesRecordsOut(w http.ResponseWriter, r *http.Request) {
	book := s.book(w)
	if book == nil {
		return
	}
	ask, ok := s.asksRecords(w, r)
	if !ok {
		return
	}
	h := w.Header()
	h.Set("Content-Type", "text/csv; charset=utf-8")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Cache-Control", "no-store")
	h.Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", "agenity-records-"+time.Now().UTC().Format(time.DateOnly)+".csv"))
	err := book.TakeOut(r.Context(), w, ask, func(who string) string {
		name, side, _ := s.whoDid(r.Context(), who, time.Time{})
		return cmp.Or(name, either(side == "person", "a person", ""))
	})
	if err != nil { // the table has begun, so its end says it
		_, _ = fmt.Fprintf(w, "\nThis table is not whole: %s\n", plain(err))
	}
}
