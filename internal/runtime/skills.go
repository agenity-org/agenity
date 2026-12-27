package runtime

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/agenity-org/agenity/internal/skills"
)

// A skill is a text of the library that says how a kind of work is done well. Whoever starts
// an agent chooses which it gets: the page those of the role, a lead those that fit the piece
// and the model (docs/adr/0004). The names are kept, the texts are read at every start.

// mostSkills is how many an agent can give to another one. With more of them models did worse.
const mostSkills = 3

// skillsOf are the skills of an agent that are in the library now.
func (r *Runtime) skillsOf(spec SpawnSpec) (have []skills.Skill) {
	if len(spec.Skills) == 0 {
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
	return have
}

// skillChoices are the skills that a lead can give, without those that are for the lead itself.
func (r *Runtime) skillChoices() []SkillChoice {
	all := []SkillChoice{}
	library, err := skills.NewStore(r.stateDir)
	if err != nil {
		return all
	}
	have, _ := library.List(skills.ListOpts{})
	for _, one := range have {
		if !one.TeamOnly {
			all = append(all, SkillChoice{one.ID, one.Description})
		}
	}
	return all
}

// checkSkills says what is wrong with the skills that an agent chose for another one.
func (r *Runtime) checkSkills(ids []string) error {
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
	return nil
}

// skillFile is a skill as a program reads it: the name and what it is for on top, then the text.
func skillFile(one skills.Skill) string {
	return fmt.Sprintf("---\nname: %s\ndescription: %q\n---\n\n# %s\n\n%s\n", one.ID, one.Description, one.Name, strings.TrimSpace(one.EffectiveBody()))
}
