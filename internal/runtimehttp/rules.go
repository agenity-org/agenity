package runtimehttp

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/rights"
	"github.com/agenity-org/agenity/internal/rules"
	"github.com/agenity-org/agenity/internal/trouble"
)

// The rules by which the agents work, for the page Rules (docs/adr/0075): what holds in a project or in all, and who has set it.
// Only a person changes one. Which one may stands in inWhich: for a project whoever may change it, for all who may change Agenity.

const whoDoesWhatAt = "/api/v1/rules/who-does-what"

func (s *Server) rulesRoutes(mux router) {
	s.rolesRoutes(mux)
	s.readerRoutes(mux)
	s.libraryRoutes(mux)
	s.limitsRoutes(mux)
	s.textsRoutes(mux)
	s.keysRoutes(mux)
	mux.HandleFunc("GET "+whoDoesWhatAt, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, s.whoDoesWhat(r.Context(), r.URL.Query().Get("project")))
	})
	mux.HandleFunc("PUT "+whoDoesWhatAt, func(w http.ResponseWriter, r *http.Request) {
		s.changesRules(w, r, func(ctx context.Context, book *rules.Book, a aboutWho) error {
			return book.Give(ctx, s.me(ctx), a.Project, s.rt.Crew(a.Project), a.Work, a.Who, a.Part, a.Last)
		})
	})
	mux.HandleFunc("POST "+whoDoesWhatAt+"/back", func(w http.ResponseWriter, r *http.Request) {
		s.changesRules(w, r, func(ctx context.Context, book *rules.Book, a aboutWho) error {
			if err := book.Back(ctx, a.Project, s.rt.Crew(a.Project), a.Work, a.Who); err != nil || a.Work != "" {
				return err
			}
			return book.CostlyBack(ctx, s.me(ctx), a.Project)
		})
	})
}

// aboutWho is a cell: a kind of work, and a role or in a project an agent. Last is who gets the last word when it is taken away.
type aboutWho struct{ Project, Work, Who, Part, Last string }

func (s *Server) changesRules(w http.ResponseWriter, r *http.Request, do func(context.Context, *rules.Book, aboutWho) error) {
	var a aboutWho
	s.changesRule(w, r, &a, &a.Project, func(ctx context.Context, book *rules.Book) error { return do(ctx, book, a) }, func() any { return s.whoDoesWhat(r.Context(), a.Project) })
}

// changesRule reads into a what a person wants, does it, and answers with how it is then. project is the one in a, "" for all.
func (s *Server) changesRule(w http.ResponseWriter, r *http.Request, a any, project *string, do func(context.Context, *rules.Book) error, says func() any) {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(a); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "This cannot be read."})
		return
	}
	book := s.rt.Rules()
	if book == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "This Agenity keeps no rules."})
		return
	}
	if *project != "" && !s.rt.Exists(*project) { // else its rules would wait for the next one of this name
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "There is no such project."})
		return
	}
	// It is not cut off when the page goes away: then the page and the agents would know different rules.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 20*time.Second)
	defer cancel()
	var no rules.Refusal
	var loose rules.Loose
	switch err := do(ctx, book); {
	case errors.As(err, &loose): // the page asks once more, with what it means
		writeJSON(w, http.StatusConflict, map[string]any{"error": loose.Means, "loose": loose.To})
	case errors.As(err, &no):
		writeJSON(w, http.StatusConflict, map[string]any{"error": no.Error()})
	case err != nil:
		fmt.Fprintf(os.Stderr, "http: a rule: %v\n", err)
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": trouble.Says("This could not be written down.", err)})
	default:
		writeJSON(w, http.StatusOK, says())
	}
}

// mayRule says whether the person may change the rules of a project, or with "" those for all.
func (s *Server) mayRule(ctx context.Context, project string) bool {
	if s.rt.Rules() == nil {
		return false
	}
	if project == "" {
		return s.rightHere(ctx).Has(rights.ChangeInstallation)
	}
	return s.right(ctx, project).Has(rights.ChangeProject)
}

// ruleFile is how the copy of a rule stands in the repository of a project. Without a project there is none.
func (s *Server) ruleFile(project, path string) *ruleFile {
	if project == "" || s.RuleFiles == nil {
		return nil
	}
	is := s.RuleFiles.Of(project, path)
	file := &ruleFile{Path: is.Path, Waits: is.Waits, Why: is.Why}
	if !is.At.IsZero() {
		file.At = &is.At
	}
	return file
}

type ruleColumn struct {
	ID    string   `json:"id"`
	Name  string   `json:"name"`
	Agent bool     `json:"agent,omitempty"`
	Roles []string `json:"roles,omitempty"` // of an agent, by their names
	Leads bool     `json:"leads,omitempty"`
}

type ruleCell struct {
	Part string     `json:"part"`
	Base string     `json:"base"` // what it is when it goes back
	Set  bool       `json:"set,omitempty"`
	Was  string     `json:"was,omitempty"`
	By   string     `json:"by,omitempty"`
	At   *time.Time `json:"at,omitempty"`
}

type ruleRow struct {
	ID      string              `json:"id"`
	Name    string              `json:"name"`
	Persons bool                `json:"persons,omitempty"` // the last word stays with the person
	Cells   map[string]ruleCell `json:"cells"`
}

type ruleFile struct {
	Path  string     `json:"path"`
	At    *time.Time `json:"at,omitempty"`
	Waits bool       `json:"waits,omitempty"`
	Why   string     `json:"why,omitempty"`
}

type whoDoesWhat struct {
	Project string       `json:"project"`
	Columns []ruleColumn `json:"columns"`
	Rows    []ruleRow    `json:"rows"`
	Changed int          `json:"changed"`
	May     bool         `json:"may"`
	File    *ruleFile    `json:"file,omitempty"`
	Costly  []costlyList `json:"costly"` // what is read a second time
}

// whoDoesWhat is the whole table, as it holds for a project or with "" for all. In a project the columns are its agents. One
// without agents has those of the roles.
func (s *Server) whoDoesWhat(ctx context.Context, project string) whoDoesWhat {
	book, crew := s.rt.Rules(), s.rt.Crew(project)
	all := whoDoesWhat{Project: project, Columns: []ruleColumn{{ID: rules.Person}}, Changed: book.Set(project, crew)}
	names := map[string]string{}
	library := s.rt.RoleColumns()
	for _, one := range library {
		names[one.ID] = one.Name
		if len(crew) == 0 {
			all.Columns = append(all.Columns, ruleColumn{ID: one.ID, Name: one.Name})
		}
	}
	for _, one := range crew {
		has := ruleColumn{ID: one.ID, Name: one.Name, Agent: true, Leads: one.Leads}
		for _, role := range one.Roles {
			has.Roles = append(has.Roles, cmp.Or(names[role], role))
		}
		all.Columns = append(all.Columns, has)
	}
	for _, r := range book.Rows(project, crew) {
		row := ruleRow{ID: r.Work.ID, Name: r.Work.Name, Persons: r.Work.OnlyAPerson(), Cells: map[string]ruleCell{}}
		for id, c := range r.Cells {
			if !slices.ContainsFunc(all.Columns, func(one ruleColumn) bool { return one.ID == id }) {
				continue // a role that was taken out of the library
			}
			cell := ruleCell{Part: c.Part, Base: c.Base}
			if c.Own != nil {
				cell.Set, cell.Was, cell.By, cell.At = true, c.Own.Was, s.nameOf(c.Own.By), &c.Own.At
			}
			row.Cells[id] = cell
		}
		all.Rows = append(all.Rows, row)
	}
	all.May, all.File, all.Costly = s.mayRule(ctx, project), s.ruleFile(project, rules.WhoFile), s.costly(project)
	for _, one := range all.Costly {
		if one.Set {
			all.Changed++
		}
	}
	return all
}

// aRuleOf is for whom a rule is: all projects or one of them.
func aRuleOf(c *aCall) []aim {
	var a struct{ Project string }
	if c.body(&a); a.Project == "" {
		return []aim{inAll(rights.ChangeInstallation, forAll)}
	}
	return []aim{ofProject(a.Project, rights.ChangeProject)}
}

// theCell says for the records which rule a person changes, from what and to what: “Merge it”, eyes: from “is asked before” to
// “does it”. It is asked before it is done, and with nothing in it there is nothing that it says.
func theCell(s *Server, _ *http.Request, of func(string) string) string {
	project, work, who := of("project"), of("work"), of("who")
	where := " in all projects"
	if project != "" {
		where = " in " + project
	}
	crew := s.rt.Crew(project)
	if work == "" {
		return "all of who does what" + where + " to what it was"
	}
	row := s.rt.Rules().Of(project, crew, work)
	if row.Work.ID == "" {
		return ""
	}
	called := func(id string) string {
		if id == rules.Person {
			return "the person"
		}
		for _, one := range slices.Concat(crew, s.rt.RoleColumns()) {
			if one.ID == id {
				return one.Name
			}
		}
		return id
	}
	next, last := of("part"), of("last")
	says := fmt.Sprintf("“%s”%s for %s: from “%s” to “%s”", row.Work.Name, where, called(who), rules.Says[row.Part(who)], rules.Says[next])
	had := strings.Join(row.Last(), "")
	switch gets := strings.Contains(next, rules.Last); {
	case gets && had != who:
		says += ", and the last word goes there from " + called(had)
	case !gets && had == who && last != "":
		says += ", and the last word goes to " + called(last)
	}
	return says
}

// theCellBack is the same for what goes back.
func theCellBack(s *Server, r *http.Request, of func(string) string) string {
	return theCell(s, r, func(name string) string {
		if name != "part" || of("work") == "" {
			return either(name == "last", "", of(name))
		}
		return s.rt.Rules().Of(of("project"), s.rt.Crew(of("project")), of("work")).Cells[of("who")].Base
	})
}
