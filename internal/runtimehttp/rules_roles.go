package runtimehttp

import (
	"cmp"
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/rules"
)

// The roles on the page Rules (docs/adr/0079). Making one and taking one away is for all projects, what one answers for, its text
// and its skills can be another one in each.

// At lifeAt are the numbers in the life of a skill. They are in the answer of rolesAt, and go back there.
const (
	rolesAt = "/api/v1/rules/roles"
	lifeAt  = "/api/v1/rules/skills"
)

func (s *Server) rolesRoutes(mux router) {
	mux.HandleFunc("GET "+rolesAt, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, s.theRoles(r.Context(), r.URL.Query().Get("project")))
	})
	route := func(at string, do func(ctx context.Context, book *rules.Book, a *aboutRole) error) {
		mux.HandleFunc(at, func(w http.ResponseWriter, r *http.Request) {
			var a aboutRole
			s.changesRule(w, r, &a, &a.Project, func(ctx context.Context, book *rules.Book) error { return do(ctx, book, &a) }, func() any {
				is := s.theRoles(r.Context(), a.Project)
				is.Made = a.made
				return is
			})
		})
	}
	route("POST "+rolesAt, func(ctx context.Context, book *rules.Book, a *aboutRole) (err error) {
		a.Project = ""
		if err = s.canThinkWith(ctx, "", a.Model); err == nil {
			a.made, err = book.NewRole(ctx, s.me(ctx), a.From, a.ARole)
		}
		return err
	})
	route("PUT "+rolesAt, func(ctx context.Context, book *rules.Book, a *aboutRole) error {
		if err := s.canThinkWith(ctx, a.Project, a.Model); err != nil {
			return err
		}
		return book.ChangeRole(ctx, s.me(ctx), a.Project, a.Role, a.ARole)
	})
	route("PUT "+lifeAt, func(ctx context.Context, book *rules.Book, a *aboutRole) error {
		a.Project = ""
		return book.ChangeLife(ctx, s.me(ctx), a.Number, a.Value)
	})
	route("POST "+rolesAt+"/back", func(ctx context.Context, book *rules.Book, a *aboutRole) error {
		return book.RoleBack(ctx, s.me(ctx), a.Project, a.Role, a.Field)
	})
	route("POST "+rolesAt+"/remove", func(ctx context.Context, book *rules.Book, a *aboutRole) error {
		a.Project = ""
		return book.RemoveRole(ctx, s.me(ctx), a.Role, a.Heir, len(s.rt.Carriers("")[a.Role]) > 0)
	})
}

// aboutRole is a role, for a project or for all. From is which one a new one was copied from, Field what goes back, Heir who takes
// over. Number and Value are of the life of a skill.
type aboutRole struct {
	Project, Role, From, Field, Heir, Number string
	Value                                    int
	rules.ARole
	made string
}

type settingSays struct {
	Base string    `json:"base"` // what it is when it goes back
	Was  string    `json:"was"`
	By   string    `json:"by,omitempty"`
	At   time.Time `json:"at"`
}

type roleSays struct {
	ID     string                 `json:"id"`
	Name   string                 `json:"name"`
	What   string                 `json:"what"`
	Text   string                 `json:"text"`
	Kind   string                 `json:"kind"`
	Model  string                 `json:"model"`         // what it thinks with, "size" when whoever starts it chooses
	Own    bool                   `json:"own,omitempty"` // a person has made it
	Skills []string               `json:"skills"`
	Who    []string               `json:"who,omitempty"`   // the agents in this project that were given it
	Heir   bool                   `json:"heir,omitempty"`  // somebody has to take over when it is removed
	Stays  bool                   `json:"stays,omitempty"` // it cannot be removed
	Set    map[string]settingSays `json:"set,omitempty"`   // what was changed here, by the field
}

type roleGone struct {
	ID   string    `json:"id"`
	Name string    `json:"name"`
	Heir string    `json:"heir,omitempty"` // its name
	By   string    `json:"by,omitempty"`
	At   time.Time `json:"at"`
}

type numberSays struct {
	ID    string       `json:"id"`
	Is    int          `json:"is"`
	Least int          `json:"least"`
	Most  int          `json:"most"`
	Set   *settingSays `json:"set,omitempty"` // it was changed, for all projects
}

type theRoles struct {
	Project string       `json:"project"`
	Roles   []roleSays   `json:"roles"`
	Gone    []roleGone   `json:"gone,omitempty"`
	Skills  []skillSays  `json:"skills"`
	Put     []roleGone   `json:"skillsGone,omitempty"`
	Models  []modelSays  `json:"models"` // what a role can think with
	Life    []numberSays `json:"life"`
	Changed int          `json:"changed"`
	May     bool         `json:"may"`    // change them here
	MayAll  bool         `json:"mayAll"` // make and remove them
	File    *ruleFile    `json:"file,omitempty"`
	Made    string       `json:"made,omitempty"` // the new one
}

// theRoles are all of them as they hold for a project, or with "" for all.
func (s *Server) theRoles(ctx context.Context, project string) theRoles {
	book := s.rt.Rules()
	all := theRoles{Project: project, Roles: []roleSays{}, Changed: book.RolesSet(project)}
	all.Skills, all.Put = s.theSkills()
	all.May, all.MayAll = s.mayRule(ctx, project), s.mayRule(ctx, "")
	all.File = s.ruleFile(project, rules.RolesFile)
	for _, n := range book.Life() {
		is := numberSays{ID: n.ID, Is: n.Is, Least: n.Least, Most: n.Most}
		if n.Set != nil && project == "" {
			is.Set = new(s.settingSays(*n.Set))
		}
		all.Life = append(all.Life, is)
	}
	names, given, here := map[string]string{}, s.rt.Carriers(""), map[string][]string{}
	if project != "" {
		here = s.rt.Carriers(project)
	}
	list := book.RolesIn(project)
	all.Models = s.theModels(ctx, project, list)
	for _, one := range list {
		names[one.ID] = one.Name
	}
	for _, one := range list {
		if one.Gone != nil {
			all.Gone = append(all.Gone, roleGone{ID: one.ID, Name: one.Name, Heir: names[one.Heir], By: s.nameOf(one.Gone.By), At: one.Gone.At})
			continue
		}
		is := roleSays{ID: one.ID, Name: one.Name, What: one.Description, Text: one.PrimaryPrompt, Kind: one.Category, Model: one.Model, Own: one.Own, Skills: one.DefaultSkills,
			Who: here[one.ID], Stays: one.ID == rules.Leading, Heir: len(given[one.ID]) > 0 || book.MustHaveHeir(one.ID), Set: map[string]settingSays{}}
		if is.Skills == nil {
			is.Skills = []string{}
		}
		if !one.Own || project != "" {
			for field, set := range one.Set {
				is.Set[field] = s.settingSays(set)
			}
			for skill, set := range one.Skills {
				is.Set["skills/"+skill] = s.settingSays(set)
			}
		}
		all.Roles = append(all.Roles, is)
	}
	return all
}

func (s *Server) settingSays(is rules.Setting) settingSays {
	return settingSays{Base: is.Base, Was: is.Was, By: s.nameOf(is.By), At: is.At}
}

// roleNamed is a role as it is in a layer, and for one that was removed as it was.
func (s *Server) roleNamed(project, id string) (is rules.RoleIn) {
	all := s.rt.Rules().RolesIn(project)
	if i := slices.IndexFunc(all, func(r rules.RoleIn) bool { return r.ID == id }); i >= 0 {
		return all[i]
	}
	return is
}

func whereSaid(project string) string {
	if project == "" {
		return " in all projects"
	}
	return " in " + project
}

// newRoleSays says for the records which role a person has made, and after which.
func newRoleSays(s *Server, _ *http.Request, of func(string) string) string {
	says := "“" + of("name") + "”"
	if like := s.roleNamed("", of("from")).Name; like != "" {
		says += ", as a copy of “" + like + "”"
	}
	return says
}

// roleSaysChange says what a person changes in a role, from what and to what. It is asked before it is done.
func roleSaysChange(s *Server, _ *http.Request, of func(string) string) string {
	project := of("project")
	is := s.roleNamed(project, of("role"))
	if is.ID == "" {
		return ""
	}
	var parts []string
	if says := textsChange(of, []changedText{{"name", "its name", is.Name}, {"what", "what it answers for", is.Description}, {"text", "its text", is.PrimaryPrompt}}); says != "nothing" {
		parts = append(parts, says)
	}
	if next := of("model"); next != "" && next != is.Model {
		parts = append(parts, fmt.Sprintf("what it thinks with from “%s” to “%s”", modelCalled(is.Model), modelCalled(next)))
	}
	if want := of("skills"); want != "" { // without one it is a line end
		parts = append(parts, s.skillsChange(is.DefaultSkills, strings.Fields(want))...)
	}
	return fmt.Sprintf("“%s”%s: %s", is.Name, whereSaid(project), cmp.Or(strings.Join(parts, ", "), "nothing"))
}

// changedText is a field of what somebody sends: its key, what the records call it, and what it says until then.
type changedText struct{ key, called, was string }

// textsChange says which of them change, from what and to what, "nothing" for none.
func textsChange(of func(string) string, all []changedText) string {
	var parts []string
	for _, one := range all {
		if next := strings.TrimSpace(of(one.key)); next != "" && next != one.was {
			was, next := apart(one.was, next)
			parts = append(parts, fmt.Sprintf("%s from “%s” to “%s”", one.called, was, next))
		}
	}
	return cmp.Or(strings.Join(parts, ", "), "nothing")
}

func (s *Server) skillsChange(had, gets []string) (parts []string) {
	for _, one := range s.rt.Rules().Skills() {
		switch has := slices.Contains(had, one.ID); {
		case has && !slices.Contains(gets, one.ID):
			parts = append(parts, "without the skill "+one.Name)
		case !has && slices.Contains(gets, one.ID):
			parts = append(parts, "with the skill "+one.Name)
		}
	}
	return parts
}

// apart are the words in which two texts differ, without what both begin and end with.
func apart(was, next string) (string, string) {
	a, b := strings.Fields(was), strings.Fields(next)
	for len(a) > 0 && len(b) > 0 && a[0] == b[0] {
		a, b = a[1:], b[1:]
	}
	for len(a) > 0 && len(b) > 0 && a[len(a)-1] == b[len(b)-1] {
		a, b = a[:len(a)-1], b[:len(b)-1]
	}
	short := func(words []string) string {
		text := []rune(strings.Join(words, " "))
		if len(text) > 120 {
			return string(text[:119]) + "…"
		}
		return string(text)
	}
	return short(a), short(b)
}

// roleSaysBack says what goes back.
func roleSaysBack(s *Server, _ *http.Request, of func(string) string) string {
	project, field := of("project"), of("field")
	is := s.roleNamed(project, of("role"))
	switch skill, one := strings.CutPrefix(field, "skills/"); {
	case strings.HasPrefix(field, rules.OfLife):
		if n := s.numberNamed(strings.TrimPrefix(field, rules.OfLife)); n.Set != nil {
			return fmt.Sprintf("has set back the life of a skill: %s, from %d to %s", lifeCalled[n.ID], n.Is, n.Set.Base)
		}
		return ""
	case of("role") == "" && field == rules.AllSkills && project == "":
		return "has set back which skills come with the roles in all projects, and the numbers in the life of a skill, to what they were"
	case of("role") == "" && field == rules.AllSkills:
		return "has set back which skills come with the roles" + whereSaid(project) + " to what it was"
	case of("role") == "":
		return "has set back all roles" + whereSaid(project) + " to what they were"
	case is.ID == "":
		return ""
	case field == rules.Removed:
		return "has brought back the role “" + is.Name + "”"
	case field == "":
		return "has set back the role “" + is.Name + "”" + whereSaid(project) + " to what it was"
	case one:
		gets := slices.DeleteFunc(slices.Clone(is.DefaultSkills), func(id string) bool { return id == skill })
		if is.Skills[skill].Base == "yes" {
			gets = append(gets, skill)
		}
		return "has set back the role “" + is.Name + "”" + whereSaid(project) + ": " + strings.Join(s.skillsChange(is.DefaultSkills, gets), ", ")
	case field == rules.RoleModel:
		return fmt.Sprintf("has set back the role “%s”%s: what it thinks with from “%s” to “%s”", is.Name, whereSaid(project), modelCalled(is.Model), modelCalled(is.Set[field].Base))
	default:
		was, next := apart(is.Set[field].Is, is.Set[field].Base)
		called := map[string]string{"name": "its name", "what": "what it answers for", "text": "its text"}[field]
		return fmt.Sprintf("has set back the role “%s”%s: %s from “%s” to “%s”", is.Name, whereSaid(project), called, was, next)
	}
}

// roleSaysGone says which role a person takes away, and who takes over.
func roleSaysGone(s *Server, _ *http.Request, of func(string) string) string {
	is := s.roleNamed("", of("role"))
	if is.ID == "" {
		return ""
	}
	return "“" + is.Name + "”, and " + cmp.Or(s.roleNamed("", of("heir")).Name, "nobody") + " takes over"
}

// lifeCalled are the numbers in the life of a skill as the records name them.
var lifeCalled = map[string]string{
	"more":  "in how many more of 100 it has to help",
	"days":  "after how many days it is measured again",
	"cents": "for how many cents it is measured by itself",
}

func (s *Server) numberNamed(id string) (is rules.Number) {
	for _, n := range s.rt.Rules().Life() {
		if n.ID == id {
			return n
		}
	}
	return is
}

// lifeSays says which number a person changes, from what and to what.
func lifeSays(s *Server, _ *http.Request, of func(string) string) string {
	n := s.numberNamed(of("number"))
	if n.ID == "" {
		return ""
	}
	return fmt.Sprintf("%s, from %d to %s", lifeCalled[n.ID], n.Is, of("value"))
}
