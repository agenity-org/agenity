package runtimehttp

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/rules"
	"github.com/agenity-org/agenity/internal/runtime"
)

// The skills of persons, and the model of a role, on the page Rules (docs/adr/0080). Both are in the answer of rolesAt. The library is
// the same in all projects.
const libraryAt = "/api/v1/rules/library"

// aboutSkill is a skill, and To the roles that a new one comes with.
type aboutSkill struct {
	Skill string
	To    []string
	rules.ASkill
}

func (s *Server) libraryRoutes(mux router) {
	mux.HandleFunc("GET /api/v1/skills", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"skills": s.rt.Rules().Skills()})
	})
	route := func(at string, do func(ctx context.Context, book *rules.Book, a aboutSkill) (made string, err error)) {
		mux.HandleFunc(at, func(w http.ResponseWriter, r *http.Request) {
			var a aboutSkill
			made := ""
			s.changesRule(w, r, &a, new(string), func(ctx context.Context, book *rules.Book) (err error) {
				made, err = do(ctx, book, a)
				return err
			}, func() any {
				is := s.theRoles(r.Context(), "")
				is.Made = made
				return is
			})
		})
	}
	route("POST "+libraryAt, func(ctx context.Context, book *rules.Book, a aboutSkill) (string, error) {
		return book.NewSkill(ctx, s.me(ctx), a.ASkill, a.To)
	})
	route("PUT "+libraryAt, func(ctx context.Context, book *rules.Book, a aboutSkill) (string, error) {
		return "", book.ChangeSkill(ctx, s.me(ctx), a.Skill, a.ASkill)
	})
	route("POST "+libraryAt+"/remove", func(ctx context.Context, book *rules.Book, a aboutSkill) (string, error) {
		return "", book.RemoveSkill(ctx, s.me(ctx), a.Skill)
	})
	route("POST "+libraryAt+"/back", func(ctx context.Context, book *rules.Book, a aboutSkill) (string, error) {
		return "", book.SkillBack(ctx, s.me(ctx), a.Skill)
	})
}

// skillSays is a skill of the library. Of one that a person has written in there is who, and when.
type skillSays struct {
	ID     string     `json:"id"`
	Name   string     `json:"name"`
	Own    bool       `json:"own,omitempty"` // a person has made it, and What and Text are theirs
	What   string     `json:"what,omitempty"`
	Text   string     `json:"text,omitempty"`
	Theirs bool       `json:"theirs,omitempty"` // Agenity brings it, and the text is one that a person wrote in an earlier version
	By     string     `json:"by,omitempty"`
	At     *time.Time `json:"at,omitempty"`
}

// theSkills are all of them, and those that were removed.
func (s *Server) theSkills() (all []skillSays, gone []roleGone) {
	all = []skillSays{}
	for _, one := range s.rt.Rules().SkillsIn() {
		if one.Gone != nil {
			gone = append(gone, roleGone{ID: one.ID, Name: one.Name, By: s.nameOf(one.Gone.By), At: one.Gone.At})
			continue
		}
		is := skillSays{ID: one.ID, Name: one.Name, Own: !one.ReadOnly, Theirs: one.ReadOnly && one.Set != nil}
		if is.Own {
			is.What, is.Text = one.Description, one.EffectiveBody()
		}
		if one.Set != nil {
			is.By, is.At = s.nameOf(one.Set.By), &one.Set.At
		}
		all = append(all, is)
	}
	return all, gone
}

// modelSays is what an agent can think with. Is is how the rules say it.
type modelSays struct {
	Is   string `json:"is"`
	Name string `json:"name"`
	Runs string `json:"runs,omitempty"`
	Gone bool   `json:"gone,omitempty"` // a role has it, and nobody can use it any more
}

// theModels are those that work of this person in a project can run on, and those that a role has beside them.
func (s *Server) theModels(ctx context.Context, project string, list []rules.RoleIn) []modelSays {
	all := []modelSays{}
	for _, m := range s.rt.ModelsFor(runtime.Order{Person: s.me(ctx), Team: project}) {
		all = append(all, modelSays{Is: m.Program + " " + m.Model, Name: m.Name, Runs: m.Runs})
	}
	for _, one := range list {
		if one.Gone == nil && one.Model != rules.BySize && !slices.ContainsFunc(all, func(m modelSays) bool { return m.Is == one.Model }) {
			_, model, _ := strings.Cut(one.Model, " ")
			all = append(all, modelSays{Is: one.Model, Name: runtime.ShownModel(model), Gone: true})
		}
	}
	return all
}

// canThinkWith refuses a model for a role that nothing here can run on.
func (s *Server) canThinkWith(ctx context.Context, project string, model *string) error {
	if model == nil || *model == "" || *model == rules.BySize || slices.ContainsFunc(s.theModels(ctx, project, nil), func(m modelSays) bool { return m.Is == *model }) {
		return nil
	}
	return rules.Refusal("No subscription here has this model. Load the page again, and choose one of the list.")
}

// modelCalled is what the records and the page call the model of a role.
func modelCalled(is string) string {
	if is == rules.BySize || is == "" {
		return "by the size of the ticket"
	}
	_, model, _ := strings.Cut(is, " ")
	return runtime.ShownModel(model)
}

// newSkillSays says for the records which skill a person has made, and for whom.
func newSkillSays(s *Server, _ *http.Request, of func(string) string) string {
	var roles []string
	for _, id := range strings.Fields(of("to")) {
		if name := s.rt.RoleName(id); name != "" {
			roles = append(roles, name)
		}
	}
	says := "“" + of("name") + "”"
	if len(roles) > 0 {
		says += " for " + strings.Join(roles, ", ")
	}
	return says
}

func (s *Server) skillNamed(id string) rules.SkillIn {
	for _, one := range s.rt.Rules().SkillsIn() {
		if one.ID == id {
			return one
		}
	}
	return rules.SkillIn{}
}

// skillSaysChange says what a person changes in a skill, from what and to what.
func skillSaysChange(s *Server, _ *http.Request, of func(string) string) string {
	is := s.skillNamed(of("skill"))
	if is.ID == "" {
		return ""
	}
	return "“" + is.Name + "”: " + textsChange(of, []changedText{{"name", "its name", is.Name}, {"what", "when it helps", is.Description}, {"text", "its text", is.EffectiveBody()}})
}

// skillSaysGone names the skill that a person removes, and skillSaysBack the one that comes back or whose own text counts again.
func skillSaysGone(s *Server, _ *http.Request, of func(string) string) string {
	if is := s.skillNamed(of("skill")); is.ID != "" {
		return "“" + is.Name + "”"
	}
	return ""
}

func skillSaysBack(s *Server, _ *http.Request, of func(string) string) string {
	switch is := s.skillNamed(of("skill")); {
	case is.ID == "":
		return ""
	case is.ReadOnly:
		return "has set back the text of the skill “" + is.Name + "” to what it was"
	default:
		return "has brought back the skill “" + is.Name + "”"
	}
}
