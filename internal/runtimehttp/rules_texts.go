package runtimehttp

import (
	"context"
	"fmt"
	"net/http"
	"slices"

	"github.com/agenity-org/agenity/internal/limits"
	"github.com/agenity-org/agenity/internal/rules"
	"github.com/agenity-org/agenity/internal/texts"
)

// The texts that steer the work on the page Rules (docs/adr/0080): what each of them is says internal/texts, and what persons have written
// in its place internal/rules.
const textsAt = "/api/v1/rules/texts"

func (s *Server) textsRoutes(mux router) {
	mux.HandleFunc("GET "+textsAt, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, s.theTexts(r.Context(), r.URL.Query().Get("project")))
	})
	route := func(at string, do func(ctx context.Context, book *rules.Book, a aboutText) error) {
		mux.HandleFunc(at, func(w http.ResponseWriter, r *http.Request) {
			var a aboutText
			s.changesRule(w, r, &a, &a.Project, func(ctx context.Context, book *rules.Book) error { return do(ctx, book, a) }, func() any { return s.theTexts(r.Context(), a.Project) })
		})
	}
	route("PUT "+textsAt, func(ctx context.Context, book *rules.Book, a aboutText) error {
		return s.projectHears(book, a, book.ChangeText(ctx, s.me(ctx), a.Project, a.Text, a.Body))
	})
	route("POST "+textsAt+"/back", func(ctx context.Context, book *rules.Book, a aboutText) error {
		return s.projectHears(book, a, book.TextBack(ctx, s.me(ctx), a.Project, a.Text))
	})
}

// aboutText is a text for a project or for all. Body is what a person writes in its place.
type aboutText struct{ Project, Text, Body string }

// projectHears brings the text of a project to where its agents read it. That is a file, and the rule comes first: what was not written
// into it is at the next start.
func (s *Server) projectHears(book *rules.Book, a aboutText, err error) error {
	if err != nil || a.Project == "" || a.Text != "" && a.Text != string(texts.Project) {
		return err
	}
	return s.rt.ProjectSays(a.Project, book.Text(a.Project, texts.Project))
}

// setsProjectText is the same for who writes the text of a project at its older address. An empty one goes back.
func (s *Server) setsProjectText(ctx context.Context, project, text string) error {
	book := s.rt.Rules()
	if book == nil || !s.rt.Exists(project) { // the text of a project can be there before it
		return s.rt.SetTeamText(project, text)
	}
	return s.projectHears(book, aboutText{Project: project}, book.ChangeText(ctx, s.me(ctx), project, string(texts.Project), text))
}

type textSays struct {
	ID     texts.ID       `json:"id"`
	Name   string         `json:"name"`
	Who    string         `json:"who"` // who reads it
	Is     string         `json:"is"`
	Most   int            `json:"most"` // letters
	Marks  []texts.Mark   `json:"marks,omitempty"`
	Limits []limitNow     `json:"limits,omitempty"` // those that it names
	Adds   string         `json:"adds,omitempty"`
	All    bool           `json:"all,omitempty"` // one for all projects
	Set    *settingSays   `json:"set,omitempty"`
	Above  *setAbove      `json:"above,omitempty"`
	Now    string         `json:"now,omitempty"`    // what Agenity writes there itself while nobody else does
	Beside *besideOfPlace `json:"beside,omitempty"` // with the one about the place
}

// limitNow is a limit that a text names, and what stands there at this moment.
type limitNow struct {
	ID   limits.ID `json:"id"`
	Name string    `json:"name"`
	Is   string    `json:"is"`
}

// besideOfPlace is what every agent reads beside the text about the place.
type besideOfPlace struct {
	Installation string   `json:"installation,omitempty"`
	Tools        []string `json:"tools,omitempty"`
}

type theTexts struct {
	Project string     `json:"project"`
	Texts   []textSays `json:"texts"`
	Changed int        `json:"changed"`
	May     bool       `json:"may"`
	File    *ruleFile  `json:"file,omitempty"`
}

// theTexts are all of them as they hold for a project, or with "" for all.
func (s *Server) theTexts(ctx context.Context, project string) theTexts {
	all := theTexts{Project: project, May: s.mayRule(ctx, project), File: s.ruleFile(project, rules.TextsFile)}
	for _, t := range s.rt.Rules().Texts(project) {
		is := textSays{ID: t.ID, Name: t.Name, Who: t.Who, Is: t.Is, Most: t.Most, Marks: t.Marks, Adds: t.Adds, All: t.All}
		for _, l := range texts.Limits(t.Is) {
			is.Limits = append(is.Limits, limitNow{l.ID, l.Name, limits.Reads(s.rt.Limit).Short(project, l.ID)})
		}
		if t.Set != nil {
			is.Set = new(s.settingSays(*t.Set))
			all.Changed++
		} else if t.Org != nil {
			is.Above = &setAbove{s.nameOf(t.Org.By), t.Org.At}
		}
		switch {
		case t.ID == texts.Project && t.Is == "":
			is.Now = s.rt.ProjectOwnText(project)
		case t.ID == texts.Place:
			installation, tools := s.rt.EnvironmentOf()
			is.Beside = &besideOfPlace{installation, tools}
		}
		all.Texts = append(all.Texts, is)
	}
	return all
}

// textNamed says for the records which text a person changes.
func (s *Server) textNamed(project, id string) (rules.TextIn, string) {
	all := s.rt.Rules().Texts(project)
	i := slices.IndexFunc(all, func(t rules.TextIn) bool { return string(t.ID) == id })
	if i < 0 {
		return rules.TextIn{}, ""
	}
	return all[i], fmt.Sprintf("“%s”%s", all[i].Name, whereSaid(project))
}

func textSaysChange(s *Server, _ *http.Request, of func(string) string) string {
	_, name := s.textNamed(of("project"), of("text"))
	return name
}

func textSaysBack(s *Server, _ *http.Request, of func(string) string) string {
	if of("text") == "" {
		return "all texts" + whereSaid(of("project")) + " to what they were"
	}
	if t, name := s.textNamed(of("project"), of("text")); t.Set != nil {
		return "the text " + name
	}
	return ""
}
