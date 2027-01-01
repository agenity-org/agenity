package runtimehttp

import (
	"cmp"
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/board"
	checks "github.com/agenity-org/agenity/internal/delivery"
	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/rules"
	"github.com/agenity-org/agenity/internal/runtime"
)

// What is read a second time (docs/adr/0085): the two lists on the page Rules that say so, how it stands at a ticket, and what a person says there.

const (
	costlyAt  = "/api/v1/rules/second-reader"
	needsAt   = "/api/v1/kanban/second-reader"
	hasReadAt = "/api/v1/kanban/read"
)

func (s *Server) readerRoutes(mux router) {
	mux.HandleFunc("PUT "+costlyAt, s.setCostly)
	mux.HandleFunc("POST "+needsAt, s.needsReader)
	mux.HandleFunc("POST "+hasReadAt, s.hasRead)
}

// ─── the two lists ───────────────────────────────────────────────

type costlyList struct {
	ID   string     `json:"id"`
	Is   []string   `json:"is"`
	Base []string   `json:"base"` // what it is when it goes back
	Set  bool       `json:"set,omitempty"`
	By   string     `json:"by,omitempty"`
	At   *time.Time `json:"at,omitempty"`
}

func (s *Server) costly(project string) (all []costlyList) {
	for _, one := range s.rt.Rules().Costly(project) {
		is := costlyList{ID: one.ID, Is: one.Is, Base: one.Base}
		if one.Own != nil {
			is.Set, is.By, is.At = true, s.nameOf(one.Own.By), &one.Own.At
		}
		all = append(all, is)
	}
	return all
}

// setCostly answers PUT with the whole page of who does what, where the lists stand. What holds without a list of its own is its way back.
// body: {project, list, entries}
func (s *Server) setCostly(w http.ResponseWriter, r *http.Request) {
	var a struct {
		Project, List string
		Entries       []string
	}
	s.changesRule(w, r, &a, &a.Project, func(ctx context.Context, book *rules.Book) error {
		return book.ChangeCostly(ctx, s.me(ctx), a.Project, a.List, a.Entries)
	}, func() any { return s.whoDoesWhat(r.Context(), a.Project) })
}

// theList says for the records which list a person has changed, and what stands in it now.
func theList(s *Server, _ *http.Request, of func(string) string) string {
	project, where := of("project"), "in all projects"
	if project != "" {
		where = "in " + project
	}
	for _, one := range s.rt.Rules().Costly(project) {
		if one.ID == of("list") {
			by := map[string]string{rules.ByLabel: "tickets with one of these labels", rules.ByPath: "changes at one of these paths"}[one.ID]
			return fmt.Sprintf("%s: %s: %s", where, by, cmp.Or(strings.Join(one.Is, ", "), "none"))
		}
	}
	return where
}

// ─── at a ticket ─────────────────────────────────────────────────

// secondReads are the readings of a repository, and by what its tickets need one.
type secondReads struct {
	now    map[int]checks.Reading
	words  map[int]checks.Need
	lists  []rules.List
	labels func(ticket int) []string
}

// secondReads is for a repository whose pushes are checked: without that nothing is read a second time either.
func (s *Server) secondReads(repo string) *secondReads {
	is := secondReads{lists: s.rt.Rules().Costly(s.rt.ProjectAt(repo)), labels: func(ticket int) (names []string) {
		issue, _ := s.Scribe.TicketOf(repo, ticket)
		for _, l := range issue.Labels {
			names = append(names, l.Name)
		}
		return names
	}}
	is.now, is.words = s.Rounds.SecondReads(repo)
	return &is
}

// why a ticket is read a second time, as long as nobody has looked at what it changes: "" when it is not.
func (r *secondReads) why(ticket int) string {
	if word, said := r.words[ticket]; said {
		if !word.Yes {
			return ""
		}
		return word.By + " wants it"
	}
	return rules.WhyCostly(r.lists, r.labels(ticket), nil)
}

// goes says how the step is at a ticket, "" where the log says it or nothing has happened. round is the newest one of its checks.
func (r *secondReads) goes(c *board.Card, round checks.Round) string {
	is, there := r.now[c.Number]
	switch {
	case !there && (slices.Contains(c.Passed, ledger.Read) || r.why(c.Number) != ""):
		return ""
	case !there:
		return goesSpared
	case round.Branch == is.Branch && round.Commit != is.Commit: // somebody has pushed since, and that is checked first
		return goesWaits
	case is.State == checks.ReadPassed:
		return goesOn
	case is.State == checks.ReadReturned:
		return goesRed
	case is.Person:
		return goesAsks
	case is.State == checks.ReadsNow:
		return goesRuns
	}
	return goesWaits
}

// secondReader is what the sheet of a ticket says of it.
type secondReader struct {
	Now  *checks.Reading `json:"now,omitempty"`
	Word *checks.Need    `json:"word,omitempty"` // of a person, that goes before the rules
	Why  string          `json:"why,omitempty"`  // it will be read, after "because"
}

func (r *secondReads) of(ticket int) *secondReader {
	if r == nil {
		return nil
	}
	is := secondReader{Why: r.why(ticket)}
	if now, there := r.now[ticket]; there {
		is.Now, is.Why = &now, now.Why
	}
	if word, said := r.words[ticket]; said {
		is.Word = &word
	}
	return &is
}

// asPerson is how everybody reads who has said something at a ticket.
func (s *Server) asPerson(ctx context.Context) string {
	return cmp.Or(s.nameOf(s.me(ctx)), "The person")
}

// theNeed is that word for the records.
func theNeed(_ *Server, _ *http.Request, of func(string) string) string {
	says := "the rules say whether it is read a second time"
	switch of("need") {
	case "true":
		says = "somebody reads it a second time"
	case "false":
		says = "nobody has to read it a second time"
	}
	return "#" + of("number") + ": " + says
}

// needsReader takes the word of a person on whether a ticket is read a second time. Without need it is as the rules say it.
// body: {repo, number, need}
func (s *Server) needsReader(w http.ResponseWriter, r *http.Request) {
	var a struct {
		Repo   string
		Number int
		Need   *bool
	}
	if takesBody(w, r, &a) {
		s.saysOfReading(w, r, a.Repo, a.Number, func(ctx context.Context, repo string) error {
			return s.Rounds.NeedsReader(ctx, repo, a.Number, s.asPerson(ctx), a.Need)
		})
	}
}

// hasRead takes the answer of a person who has read a change. commit is the one that they have seen.
// body: {repo, number, branch, commit, passed, points: [{file, line, what}]}
func (s *Server) hasRead(w http.ResponseWriter, r *http.Request) {
	var a struct {
		Repo, Branch, Commit string
		Number               int
		Passed               bool
		Points               []checks.Point
	}
	if takesBody(w, r, &a) {
		s.saysOfReading(w, r, a.Repo, a.Number, func(ctx context.Context, repo string) error {
			_, err := s.Rounds.HasRead(ctx, repo, a.Number, a.Branch, checks.Reader{Name: s.asPerson(ctx), Person: true}, a.Commit, a.Passed, a.Points)
			return err
		})
	}
}

// saysOfReading does what a person says at a ticket, also when their page goes away. What does not go is a sentence.
func (s *Server) saysOfReading(w http.ResponseWriter, r *http.Request, repo string, number int, do func(ctx context.Context, repo string) error) {
	switch {
	case number < 1:
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "A ticket has a number."})
		return
	case s.Rounds == nil:
		writeJSON(w, http.StatusConflict, map[string]any{"error": "The checks after each push are switched off in this installation, so nothing is read a second time."})
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 2*time.Minute)
	defer cancel()
	if err := do(ctx, runtime.RepoAddress(repo)); err != nil {
		writeJSON(w, http.StatusConflict, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
