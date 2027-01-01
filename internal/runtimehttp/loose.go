package runtimehttp

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"time"

	"github.com/agenity-org/agenity/internal/artifacts"
	"github.com/agenity-org/agenity/internal/limits"
	"github.com/agenity-org/agenity/internal/persistence"
	"github.com/agenity-org/agenity/internal/rights"
	"github.com/agenity-org/agenity/internal/runtime"
)

// What lies in no project, in piles with one yes for each (docs/adr/0083). Each thing is its person's alone, so each sorts their
// own. What somebody has left behind who is not here any more, the first person sorts, and reads its number and no title.

const (
	mostShown = 50 // titles of a pile
	mostYeses = 20 // of which the page says what they were
)

func (s *Server) looseRoutes(mux router) {
	mux.HandleFunc("GET /api/v1/loose", s.listsLoose)
	mux.HandleFunc("POST /api/v1/loose", s.sortsLoose)
	mux.HandleFunc("POST /api/v1/loose/{id}/back", s.takesBackLoose)
}

// hasLeft says whether a person is not here any more. "" is the first person.
func (s *Server) hasLeft(person string) bool {
	return person != "" && s.People != nil && !s.People.IsHere(person)
}

// sortsIt says whether whoever asks says where something lies that is in no project.
func (s *Server) sortsIt(ctx context.Context, a artifacts.Artifact) bool {
	return a.Person == s.who(ctx) || s.isFirst(ctx) && s.hasLeft(a.Person)
}

type loosePile struct {
	Why     artifacts.Why `json:"why"`
	Project string        `json:"project,omitempty"`
	Word    string        `json:"word,omitempty"`
	Person  string        `json:"person,omitempty"` // the name of whoever is gone
	Things  []string      `json:"things"`           // their IDs
	Shown   []looseThing  `json:"shown"`            // the first ones of them, none of somebody who is gone
}

type looseThing struct {
	ID      string         `json:"id"`
	Title   string         `json:"title"`
	Kind    artifacts.Kind `json:"kind"`
	Changed time.Time      `json:"changed"`
}

type saidYes struct {
	ID      string    `json:"id"`
	At      time.Time `json:"at"`
	N       int       `json:"n"`
	Project string    `json:"project,omitempty"`
	Person  string    `json:"person,omitempty"` // their name, "" when it is whoever asks
	Away    bool      `json:"away,omitempty"`
}

func asYes(s *Server, ctx context.Context, y artifacts.Yes) saidYes {
	is := saidYes{ID: y.ID, At: y.At, N: len(y.Were), Project: y.To.Team, Away: y.To.Away}
	if !y.To.Away && y.To.Team == "" {
		is.Person = s.notMe(ctx, y.To.Person)
	}
	return is
}

func (s *Server) listsLoose(w http.ResponseWriter, r *http.Request) {
	l, ctx := s.libraryOr503(w), r.Context()
	if l == nil {
		return
	}
	all, err := l.Loose(ctx)
	if s.noArtifact(w, err) {
		return
	}
	said, err := l.Yeses(ctx, s.who(ctx))
	if s.noArtifact(w, err) {
		return
	}
	all = slices.DeleteFunc(all, func(a artifacts.Artifact) bool { return !s.sortsIt(ctx, a) })
	var of []artifacts.About
	for _, project := range s.rt.AllProjects() {
		if slices.Contains(persistence.NoProject, project) || !s.right(ctx, project).Has(rights.OrderWork) {
			continue
		}
		is := artifacts.About{Project: project}
		for _, title := range s.Scribe.Titles(s.rt.RepoOf(project)) {
			is.Titles = append(is.Titles, title)
		}
		of = append(of, is)
	}
	piles := []loosePile{}
	for _, p := range artifacts.Piles(all, of, s.hasLeft, time.Now(), limits.Reads(s.rt.Limit).Long("", limits.OldThings)) {
		is := loosePile{Why: p.Why, Project: p.Project, Word: p.Word, Things: make([]string, len(p.Things)), Shown: []looseThing{}}
		if p.Why == artifacts.OfSomebodyGone {
			is.Person = s.nameOf(p.Person)
		}
		for i, a := range p.Things {
			if is.Things[i] = a.ID; i < mostShown && p.Why != artifacts.OfSomebodyGone {
				is.Shown = append(is.Shown, looseThing{a.ID, a.Title, a.Kind, a.Changed})
			}
		}
		piles = append(piles, is)
	}
	yeses := []saidYes{}
	for _, y := range said[:min(len(said), mostYeses)] {
		yeses = append(yeses, asYes(s, ctx, y))
	}
	writeJSON(w, http.StatusOK, map[string]any{"total": len(all), "piles": piles, "said": yeses})
}

func (s *Server) libraryOr503(w http.ResponseWriter) *artifacts.Library {
	if s.rt == nil || s.rt.Artifacts() == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": runtime.ErrNoLibrary.Error()})
		return nil
	}
	return s.rt.Artifacts()
}

// looseYes is what a yes says: which things, and one of the three places.
type looseYes struct {
	Things  []string `json:"things"`
	Project string   `json:"project"`
	Person  *string  `json:"person"` // as GET /api/v1/people has them, "" for whoever asks
	Away    bool     `json:"away"`
}

// toProject says for the rights into which project a yes puts something.
func toProject(c *aCall) []aim {
	var is looseYes
	if c.body(&is); is.Project != "" {
		return []aim{ofProject(is.Project, rights.OrderWork)}
	}
	return []aim{ownRows(rights.SeeProject)}
}

func (s *Server) sortsLoose(w http.ResponseWriter, r *http.Request) {
	l, ctx := s.libraryOr503(w), r.Context()
	if l == nil {
		return
	}
	no := func(code int, why string) { writeJSON(w, code, map[string]any{"error": why}) }
	var is looseYes
	places := 0
	if err := json.NewDecoder(r.Body).Decode(&is); err == nil {
		for _, said := range []bool{is.Project != "", is.Person != nil, is.Away} {
			if said {
				places++
			}
		}
	}
	if places != 1 || len(is.Things) == 0 {
		no(http.StatusBadRequest, "say which things, and one place for them: a project, a person or away")
		return
	}
	to := artifacts.Place{Away: is.Away}
	switch {
	case is.Project != "":
		if slices.Contains(persistence.NoProject, is.Project) || !slices.Contains(s.rt.AllProjects(), is.Project) {
			no(http.StatusNotFound, "This project is not there any more.")
			return
		}
		to.Team, to.Repo = is.Project, s.rt.RepoOf(is.Project)
	case is.Person != nil && *is.Person == "":
		to.Person = s.who(ctx)
	case is.Person != nil:
		if s.People == nil || !s.People.IsHere(*is.Person) {
			no(http.StatusNotFound, "This person is not here any more.")
			return
		}
		if *is.Person != s.People.First() {
			to.Person = *is.Person
		}
	}
	yes, err := l.Puts(ctx, s.who(ctx), is.Things, func(a artifacts.Artifact) bool { return s.sortsIt(ctx, a) }, to)
	if s.noArtifact(w, err) {
		return
	}
	if len(yes.Were) == 0 {
		no(http.StatusConflict, "None of these lies without a project any more.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"said": asYes(s, ctx, yes)})
}

func (s *Server) takesBackLoose(w http.ResponseWriter, r *http.Request) {
	l, ctx := s.libraryOr503(w), r.Context()
	if l == nil {
		return
	}
	n, err := l.TakesBack(ctx, s.who(ctx), r.PathValue("id"), func(a artifacts.Artifact) bool {
		return a.InNoProject() || s.right(ctx, a.Team).Has(rights.OrderWork)
	})
	if s.noArtifact(w, err) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"n": n})
}
