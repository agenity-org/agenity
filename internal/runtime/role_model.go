package runtime

import (
	"cmp"
	"fmt"
	"slices"

	"github.com/agenity-org/agenity/internal/register"
)

// What an agent thinks with is chosen by whoever starts it, by the size of the ticket. A person can choose it for a role instead
// (docs/adr/0080): then it holds for each agent that a lead starts with that role, and a lead begins on what the role Tech Lead has.
// The choice and the role stay with the agent, so that a ticket can say why it ran there.

// roleModel is what a person has chosen for a role.
type roleModel struct {
	Role string `json:"role"`
	Choice
}

// ModelChoice is a program with a model on which an agent can run, as a person reads it.
type ModelChoice struct {
	Choice
	Name string `json:"name"` // of the model
	Runs string `json:"runs"` // the name of the program
}

// ModelsFor are those on which the work of this order can run now.
func (r *Runtime) ModelsFor(by Order) []ModelChoice {
	all := []ModelChoice{}
	r.modelsFor(by).each(func(p ProgramChoice, _ string, m register.Model, is Choice) {
		all = append(all, ModelChoice{Choice: is, Name: cmp.Or(m.Name, m.ID), Runs: cmp.Or(p.Name, p.ID)})
	})
	return all
}

// chosenFor is what a person has chosen for the first of these roles that has a choice, nil when whoever starts the agent chooses.
// can is whether the work of this order can run on it now.
func (r *Runtime) chosenFor(ids []string, by Order) (is *roleModel, can bool) {
	role, program, model := r.Rules().RunsOn(by.Team, ids)
	if role == "" {
		return nil, false
	}
	is = &roleModel{role, Choice{program, model}}
	return is, slices.ContainsFunc(r.ModelsFor(by), func(m ModelChoice) bool { return m.Choice == is.Choice })
}

// onItsRole puts an agent that another one starts on what a person has chosen for its role. Where that cannot run now, or not in the
// place that was named, it stays what it is.
func (r *Runtime) onItsRole(spec *SpawnSpec) {
	by := spec.order()
	by.Team = cmp.Or(by.Team, "default")
	is, can := r.chosenFor(spec.Carries, by)
	if !can {
		return
	}
	program, _ := register.Current().Program(is.Program)
	if spec.Where == "here" && r.OnlyElsewhere(is.Program) || spec.Where != "" && spec.Where != "here" && !runsElsewhere(program) {
		return
	}
	spec.AgentSlug, spec.StatSheet.ModelTier = is.Program, is.Model
}

// answersFor are the roles that it starts with, the one of a lead first.
func (s SpawnSpec) answersFor() []string {
	if s.Goal != "" {
		return append([]string{TechLead}, s.Carries...)
	}
	return s.Carries
}

// becauseOf is the choice for a role that a new agent runs on, nil when it runs on something else.
func (r *Runtime) becauseOf(spec SpawnSpec) *roleModel {
	role, program, model := r.Rules().RunsOn(spec.Team, spec.answersFor())
	if role == "" || program != spec.AgentSlug || model != spec.StatSheet.ModelTier {
		return nil
	}
	return &roleModel{role, Choice{program, model}}
}

// role is the one because of which an agent runs on its model, "" when that has another reason, or when it runs on another one by now.
func (d *desired) role() string {
	if is := d.spec.because; is != nil && is.Choice == (Choice{d.spec.AgentSlug, cmp.Or(d.runsOn, d.spec.StatSheet.ModelTier)}) {
		return is.Role
	}
	return ""
}

// RoleName is how a role is called, also one that was removed. "" when there never was one.
func (r *Runtime) RoleName(id string) string {
	for _, one := range r.Rules().RolesIn("") {
		if one.ID == id {
			return one.Name
		}
	}
	return ""
}

// WhyRunsOn says to who has started an agent what a person had chosen for its role, "" when nobody had.
func (r *Runtime) WhyRunsOn(name string) string {
	r.mu.Lock()
	d := r.wantedLocked(name)
	if d == nil {
		r.mu.Unlock()
		return ""
	}
	ids, by, on := d.spec.Carries, d.spec.order(), d.role()
	r.mu.Unlock()
	is, _ := r.chosenFor(ids, by)
	if is == nil {
		return ""
	}
	what, role := programName(is.Program)+", "+modelName(is.Program, is.Model), r.RoleName(is.Role)
	if on != "" {
		return fmt.Sprintf("It runs on %s: a person has chosen that for the role %s.", what, role)
	}
	return fmt.Sprintf("A person has chosen %s for the role %s, and this work cannot run on it now. So it runs on what you have named.", what, role)
}
