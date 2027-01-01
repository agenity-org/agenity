package rules

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"

	"github.com/agenity-org/agenity/internal/skills"
)

// The library of skills (docs/adr/0080): those that Agenity brings, and those that persons have made. They are the same in all
// projects. A role says which ones come with it (InSkills). One that Agenity brings is switched off by giving it to no role; one of a
// person can be removed, and nothing of it is thrown away.

// InLibrary is the area of these rules, with keys skill/field. The fields are RoleName, RoleWhat and RoleText, and Removed.
const InLibrary = "library"

// madeHere is the field that says that a person has made a skill.
const madeHere = "made"

const mostSkill = 12000

// SkillIn is a skill with who has written it. One is of a person when it is not ReadOnly.
type SkillIn struct {
	skills.Skill
	Set  *Rule // the newest that a person has written of it
	Gone *Rule // it was removed, and by whom
}

// SkillsIn are all skills: first those that Agenity brings, then those of persons, the oldest first. Those that were removed are in
// it too.
func (b *Book) SkillsIn() []SkillIn {
	var all, own []SkillIn
	fields := b.own(InLibrary, "")
	for _, one := range skills.Shipped() {
		is := SkillIn{Skill: one}
		if rule, set := fields[inRole(one.ID, RoleText)]; set { // only from an earlier version
			is.OrgOverrideBody, is.UpdatedAt, is.Set = rule.Value, rule.At, &rule
		}
		all = append(all, is)
	}
	for key, rule := range fields {
		if id, field, _ := strings.Cut(key, "/"); field == madeHere {
			own = append(own, SkillIn{Set: &rule, Skill: skills.Skill{ID: id, Source: id, Icon: "Sparkles", SortOrder: 1000, CreatedAt: rule.At, UpdatedAt: rule.At}})
		}
	}
	slices.SortFunc(own, func(x, y SkillIn) int {
		return cmp.Or(x.CreatedAt.Compare(y.CreatedAt), strings.Compare(x.ID, y.ID))
	})
	for i := range own {
		s := &own[i]
		for field, at := range map[string]*string{RoleName: &s.Name, RoleWhat: &s.Description, RoleText: &s.PromptOverride} {
			rule, set := fields[inRole(s.ID, field)]
			if !set {
				continue
			}
			if *at = rule.Value; rule.At.After(s.UpdatedAt) {
				s.UpdatedAt, s.Set = rule.At, &rule
			}
		}
		if rule, gone := fields[inRole(s.ID, Removed)]; gone {
			s.Gone = &rule
		}
	}
	return append(all, own...)
}

// Skills is the library: those that there are now.
func (b *Book) Skills() []skills.Skill {
	all := []skills.Skill{}
	for _, one := range b.SkillsIn() {
		if one.Gone == nil {
			all = append(all, one.Skill)
		}
	}
	return all
}

// skillsGone are those that were removed. No role has them, and each one gets them back with the skill.
func (b *Book) skillsGone() map[string]bool {
	gone := map[string]bool{}
	for key := range b.own(InLibrary, "") {
		if id, field, _ := strings.Cut(key, "/"); field == Removed {
			gone[id] = true
		}
	}
	return gone
}

// ASkill is what a person writes of a skill. What is nil stays as it is.
type ASkill struct{ Name, What, Text *string }

// writtenSkill checks what a person has written, for the skill with this ID.
func (b *Book) writtenSkill(id string, a ASkill) (map[string]string, error) {
	fields, err := clean([]typed{
		{RoleName, "The name", a.Name, mostName, true},
		{RoleWhat, "When it helps", a.What, mostWhat, true},
		{RoleText, "The text", a.Text, mostSkill, false},
	})
	if err == nil && b.otherSkill(id, fields[RoleName]) {
		err = Refusal(fmt.Sprintf("There is a skill %s already.", fields[RoleName]))
	}
	return fields, err
}

// otherSkill is whether another skill that there is has this name.
func (b *Book) otherSkill(id, name string) bool {
	return slices.ContainsFunc(b.Skills(), func(s skills.Skill) bool { return s.ID != id && strings.EqualFold(s.Name, name) })
}

// ownSkill is a skill that a person has made. why is what somebody reads who wants it of one that Agenity brings.
func (b *Book) ownSkill(id, why string) (SkillIn, error) {
	all := b.SkillsIn()
	switch i := slices.IndexFunc(all, func(s SkillIn) bool { return s.ID == id && s.Gone == nil }); {
	case i < 0:
		return SkillIn{}, Refusal("There is no such skill any more. Load the page again.")
	case all[i].ReadOnly:
		return SkillIn{}, Refusal(why)
	default:
		return all[i], nil
	}
}

// NewSkill makes one, for all projects, and gives it to these roles.
func (b *Book) NewSkill(ctx context.Context, by string, a ASkill, to []string) (id string, err error) {
	b.turn.Lock()
	defer b.turn.Unlock()
	empty := ""
	for _, one := range []**string{&a.Name, &a.What, &a.Text} {
		if *one == nil {
			*one = &empty
		}
	}
	fields, err := b.writtenSkill("", a)
	if err != nil {
		return "", err
	}
	if len(to) == 0 {
		return "", Refusal("Tick a role that it comes with. Without one no agent gets it.")
	}
	id = "user-" + uuid.NewString()
	c := b.changes(by, "")
	c.skill(id, fields)
	for _, one := range to {
		r, err := b.role("", one)
		if err != nil {
			return "", err
		}
		c.skills(r, append(slices.Clone(r.DefaultSkills), id))
	}
	return id, c.write(ctx)
}

func (c *changes) skill(id string, fields map[string]string) {
	c.set(InLibrary, inRole(id, madeHere), yes, "", "")
	for field, value := range fields {
		c.set(InLibrary, inRole(id, field), value, "", "")
	}
}

// ChangeSkill changes one that a person has made. Who gets it says the role.
func (b *Book) ChangeSkill(ctx context.Context, by, id string, a ASkill) error {
	b.turn.Lock()
	defer b.turn.Unlock()
	s, err := b.ownSkill(id, "Agenity brings this skill, and its text stays. Make one of your own, and give that to the role instead.")
	if err != nil {
		return err
	}
	fields, err := b.writtenSkill(id, a)
	if err != nil {
		return err
	}
	c, now := b.changes(by, ""), map[string]string{RoleName: s.Name, RoleWhat: s.Description, RoleText: s.PromptOverride}
	for field, value := range fields {
		if value != now[field] {
			c.set(InLibrary, inRole(id, field), value, now[field], "")
		}
	}
	return c.write(ctx)
}

// RemoveSkill takes one that a person has made out of the library. The roles that had it keep that it was theirs.
func (b *Book) RemoveSkill(ctx context.Context, by, id string) error {
	b.turn.Lock()
	defer b.turn.Unlock()
	if _, err := b.ownSkill(id, "Agenity brings this skill, so it stays in the list. Take it from each role, and no agent gets it."); err != nil {
		return err
	}
	c := b.changes(by, "")
	c.set(InLibrary, inRole(id, Removed), yes, "", "")
	return c.write(ctx)
}

// SkillBack brings back a skill that was removed. For one that Agenity brings its own text counts again.
func (b *Book) SkillBack(ctx context.Context, by, id string) error {
	b.turn.Lock()
	defer b.turn.Unlock()
	all := b.SkillsIn()
	i := slices.IndexFunc(all, func(s SkillIn) bool { return s.ID == id })
	c := b.changes(by, "")
	switch {
	case i < 0:
		return Refusal("There is no such skill any more. Load the page again.")
	case all[i].ReadOnly:
		c.out(InLibrary, inRole(id, RoleText))
	case all[i].Gone != nil && b.otherSkill(id, all[i].Name):
		return Refusal(fmt.Sprintf("There is another skill %s now. Give that one another name first.", all[i].Name))
	case all[i].Gone != nil:
		c.out(InLibrary, inRole(id, Removed))
	}
	return c.write(ctx)
}

// TakesSkills writes down what persons had set in the library from before it was rules: the skills that they have made, and by its
// ID the text that they wrote for one that Agenity brings. What is here already stays as it is.
func (b *Book) TakesSkills(ctx context.Context, own []skills.Skill, texts map[string]string) error {
	b.turn.Lock()
	defer b.turn.Unlock()
	c, have := b.changes("", ""), b.SkillsIn()
	at := func(id string) int { return slices.IndexFunc(have, func(s SkillIn) bool { return s.ID == id }) }
	for _, one := range own {
		if at(one.ID) < 0 && !strings.Contains(one.ID, "/") {
			c.skill(one.ID, map[string]string{RoleName: one.Name, RoleWhat: cmp.Or(one.Description, one.Name), RoleText: one.EffectiveBody()})
		}
	}
	for id, text := range texts {
		if i := at(id); i >= 0 && have[i].ReadOnly && have[i].Set == nil {
			c.set(InLibrary, inRole(id, RoleText), text, have[i].PromptOverride, have[i].PromptOverride)
		}
	}
	return c.write(ctx)
}
