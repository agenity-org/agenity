package runtime

import (
	"cmp"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/agenity-org/agenity/internal/roles"
	"github.com/agenity-org/agenity/internal/skills"
)

// A skill is a text of the library that says how a kind of work is done well. Whoever starts
// an agent chooses which it gets: those of its roles, as many as help its model, or what a lead
// names because it fits the piece better (docs/adr/0004). The names are kept, the texts are read at every start.

// mostSkills is how many an agent can give to another one. With more of them models did worse.
const mostSkills = 3

// skillsOf are the skills of an agent that are in the library now: those that were chosen for
// it, and what its roles have to know about Agenity.
func (r *Runtime) skillsOf(spec SpawnSpec) (have []skills.Skill) {
	if len(spec.Skills) == 0 && len(spec.roles) == 0 {
		return nil
	}
	library, err := skills.NewStore(r.stateDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "[agenity-skills] %s starts without its skills: %v\n", spec.Name, err)
		return nil
	}
	all, err := library.List(skills.ListOpts{})
	for _, id := range spec.Skills {
		i := slices.IndexFunc(all, func(one skills.Skill) bool { return one.ID == id })
		if i < 0 || !filepath.IsLocal(id) || strings.TrimSpace(all[i].EffectiveBody()) == "" {
			fmt.Fprintf(os.Stderr, "[agenity-skills] %s starts without the skill %q: it is not in the library (%v)\n", spec.Name, id, err)
			continue
		}
		have = append(have, all[i])
	}
	for _, one := range all {
		names := func(role roles.Role) bool { return slices.Contains(role.DefaultSkills, one.ID) }
		if one.House && !slices.Contains(spec.Skills, one.ID) && slices.ContainsFunc(spec.roles, names) {
			have = append(have, one)
		}
	}
	return have
}

// skillChoices are the skills that a lead can give. What is about Agenity comes with the role.
func (r *Runtime) skillChoices() []SkillChoice {
	all := []SkillChoice{}
	library, err := skills.NewStore(r.stateDir)
	if err != nil {
		return all
	}
	have, _ := library.List(skills.ListOpts{})
	for _, one := range have {
		if !one.House {
			all = append(all, SkillChoice{one.ID, one.Description})
		}
	}
	return all
}

// checkSkills says what is wrong with the skills that an agent chose for another one on that
// program and model.
func (r *Runtime) checkSkills(ids []string, program, model string) error {
	if len(ids) > mostSkills {
		return fmt.Errorf("skills: at most %d, those that fit the piece best. More make the work worse", mostSkills)
	}
	have := r.skillChoices()
	for i, id := range ids {
		if slices.Contains(ids[:i], id) {
			return fmt.Errorf("skills: %q stands there twice", id)
		}
		if !slices.ContainsFunc(have, func(one SkillChoice) bool { return one.ID == id }) {
			return fmt.Errorf("skills: there is no %q. agenity.choices names those that are there", id)
		}
	}
	practices := 0
	if library, err := skills.NewStore(r.stateDir); err == nil {
		all, _ := library.List(skills.ListOpts{})
		for _, one := range all {
			if slices.Contains(ids, one.ID) && isPractice(one) {
				practices++
			}
		}
	}
	most := r.skillsThatHelp(SpawnSpec{AgentSlug: program, StatSheet: AgentStatSheet{ModelTier: model}})
	switch name := cmp.Or(model, program); {
	case practices > 0 && most == 0:
		return fmt.Errorf("skills: %s works as well or better without: agenity.choices names no number of skills for it. Leave them out. Only those that a person wrote help every model", name)
	case practices > most:
		return fmt.Errorf("skills: at most %d help %s", most, name)
	}
	return nil
}

// skillFile is a skill as a program reads it: the name and what it is for on top, then the text.
func skillFile(one skills.Skill) string {
	return fmt.Sprintf("---\nname: %s\ndescription: %q\n---\n\n# %s\n\n%s\n", one.ID, one.Description, one.Name, strings.TrimSpace(one.EffectiveBody()))
}

// Skills that Agenity gave to every agent up to 0.25, and those that left the library then.
var goneSkills = []string{"team-orientation", "peer-message", "operator-escalation", "role", "team-orchestration", "process-coaching"}

// takeOldSkills removes the skills of the library that an agent has no more out of its own
// home. Its program would go on reading them.
func (r *Runtime) takeOldSkills(spec SpawnSpec, home string) {
	names := slices.Clone(goneSkills)
	if library, err := skills.NewStore(r.stateDir); err == nil {
		all, _ := library.List(skills.ListOpts{})
		for _, one := range all {
			if !slices.ContainsFunc(spec.skills, func(has skills.Skill) bool { return has.ID == one.ID }) {
				names = append(names, one.ID)
			}
		}
	}
	for _, id := range names {
		dir := filepath.Join(home, ".claude", "skills", id)
		in, name, err := r.within(dir)
		if err != nil {
			continue
		}
		if in.Remove(filepath.Join(name, "SKILL.md")) == nil {
			_ = in.Remove(name) // stays when somebody has put something else there
		}
		in.Close()
	}
}
