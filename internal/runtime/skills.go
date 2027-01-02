package runtime

import (
	"cmp"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/agenity-org/agenity/internal/fit"
	"github.com/agenity-org/agenity/internal/limits"
	"github.com/agenity-org/agenity/internal/roles"
	"github.com/agenity-org/agenity/internal/skills"
)

// A skill is a text of the library that says how a kind of work is done well. Whoever starts
// an agent chooses which it gets: those of its roles, or what a lead names because it fits the
// piece better (docs/adr/0004). How much of each follows from its model (skill_fit.go). The names are kept, the texts are read at every start.

// skillsOf are the skills of an agent now, and what those of its roles ask for. What a person
// wrote and what is about Agenity it gets as it is. Of the others, how much its model needs:
// nothing, the light text or the whole one, and no more of them than limits.SkillsAtOnce. With more of them models did worse.
func (r *Runtime) skillsOf(spec SpawnSpec) (have []skills.Skill, asks []string) {
	if spec.itself || len(spec.Skills) == 0 && len(spec.roles) == 0 && r.library == nil {
		return nil, nil
	}
	all := r.Rules().Skills()
	table, model, practices, most := r.fitTable(), r.modelNow(spec), 0, r.Limit("", limits.SkillsAtOnce)
	for _, id := range spec.Skills {
		i := slices.IndexFunc(all, func(one skills.Skill) bool { return one.ID == id })
		if i < 0 || !filepath.IsLocal(id) || strings.TrimSpace(all[i].EffectiveBody()) == "" {
			fmt.Fprintf(os.Stderr, "[agenity-skills] %s starts without the skill %q: it is not in the library\n", spec.Name, id)
			continue
		}
		one := all[i]
		if one.House { // comes with the role
			continue
		}
		if !one.ReadOnly && toldOf(table, one, spec.AgentSlug, model).Level == fit.None {
			continue
		}
		if isPractice(one) {
			switch level := cmp.Or(spec.trial, table.For(id, spec.AgentSlug, model).Level); {
			case level == fit.None || practices >= most:
				continue
			case level == fit.Light && one.Light != "":
				one.PromptOverride, one.Version = one.Light, string(fit.Light)
			}
			practices++
		}
		have = append(have, one)
	}
	for _, one := range all {
		if one.Everybody {
			if r.library != nil { // else there is nothing yet that it could be about
				have = append(have, one)
			}
			continue
		}
		if !slices.ContainsFunc(spec.roles, func(role roles.Role) bool { return slices.Contains(role.DefaultSkills, one.ID) }) {
			continue
		}
		if one.House {
			have = append(have, one)
		} else if one.Asks != "" {
			asks = append(asks, one.Name+": "+one.Asks)
		}
	}
	return have, asks
}

// skillChoices are the skills that a lead can give. What is about Agenity comes with the role.
func (r *Runtime) skillChoices() []SkillChoice {
	all := []SkillChoice{}
	for _, one := range r.Rules().Skills() {
		if !one.House {
			all = append(all, SkillChoice{one.ID, one.Description})
		}
	}
	return all
}

// checkSkills says what is wrong with the skills that an agent chose for another one.
func (r *Runtime) checkSkills(ids []string) error {
	if most := r.Limit("", limits.SkillsAtOnce); len(ids) > most {
		return fmt.Errorf("skills: at most %d, those that fit the piece best. More make the work worse", most)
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
	return nil
}

// skillFile is a skill as a program reads it: the name and what it is for on top, then the text.
func skillFile(one skills.Skill) string {
	return fmt.Sprintf("---\nname: %s\ndescription: %q\n---\n\n# %s\n\n%s\n", one.ID, one.Description, one.Name, strings.TrimSpace(one.EffectiveBody()))
}

// skillInText is a skill within a longer text: what it is for, then how it is done, and nothing twice.
func skillInText(one skills.Skill) string {
	return fmt.Sprintf("### skill: %s\n\n%s\n\n%s\n\n", one.ID, one.Description, strings.TrimSpace(one.EffectiveBody()))
}

// Skills that Agenity gave to every agent up to 0.25, and those that left the library then.
var goneSkills = []string{"team-orientation", "peer-message", "operator-escalation", "role", "team-orchestration", "process-coaching"}

// takeOldSkills removes the skills of the library that an agent has no more out of its own
// home. Its program would go on reading them.
func (r *Runtime) takeOldSkills(spec SpawnSpec, home string) {
	names := slices.Clone(goneSkills)
	for _, one := range r.Rules().SkillsIn() { // also those that a person has taken out of it
		if !slices.ContainsFunc(spec.skills, func(has skills.Skill) bool { return has.ID == one.ID }) {
			names = append(names, one.ID)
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
