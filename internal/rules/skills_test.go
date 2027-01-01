package rules

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/skills"
)

func (b *Book) skill(t *testing.T, id string) *SkillIn {
	t.Helper()
	all := b.SkillsIn()
	i := slices.IndexFunc(all, func(s SkillIn) bool { return s.ID == id })
	if i < 0 {
		t.Fatalf("there is no skill %s", id)
	}
	return &all[i]
}

// A person writes a skill for the roles that it helps, changes it, takes it out and has it back. Nothing of it is lost on the way.
func TestAPersonMakesASkill(t *testing.T) {
	b, repo := open(t)
	clock := time.Now()
	b.now = func() time.Time { clock = clock.Add(time.Second); return clock } // who was last is read from the time
	ctx, shipped := context.Background(), len(skills.Shipped())
	if len((*Book)(nil).Skills()) != shipped || len(b.Skills()) != shipped {
		t.Fatalf("as shipped there are %d", len(b.Skills()))
	}
	gets := []string{"qa-engineer", "architect"}
	for with, a := range map[string]ASkill{
		"The name is missing":      {What: to("x"), Text: to("x")},
		"When it helps is missing": {Name: to("Accounts"), Text: to("x")},
		"The text is missing":      {Name: to("Accounts"), What: to("x"), Text: to(" \n")},
		"and 60 is the most":       {Name: to(strings.Repeat("é", 61)), What: to("x"), Text: to("x")},
		"and 12000 is the most":    {Name: to("Accounts"), What: to("x"), Text: to(strings.Repeat("x", 12001))},
		"There is a skill":         {Name: to("TEST first"), What: to("x"), Text: to("x")},
	} {
		_, err := b.NewSkill(ctx, "p-ben", a, gets)
		refused(t, err, with)
	}
	accounts := ASkill{Name: to(" Accounts "), What: to("Money is\ncounted"), Text: to("Count twice.\r\nThen once more.")}
	_, err := b.NewSkill(ctx, "p-ben", accounts, nil)
	refused(t, err, "Tick a role")
	_, err = b.NewSkill(ctx, "p-ben", accounts, []string{"juggler"})
	refused(t, err, "no such role")
	if len(repo.rows) != 0 {
		t.Fatalf("something was written down: %v", repo.rows)
	}

	id, err := b.NewSkill(ctx, "p-ben", accounts, gets)
	well(t, err)
	if is := b.skill(t, id); is.ReadOnly || is.Name != "Accounts" || is.Description != "Money is counted" || is.EffectiveBody() != "Count twice.\nThen once more." || is.Set.By != "p-ben" || is.Gone != nil || len(b.Skills()) != shipped+1 {
		t.Errorf("the new one is %+v", is)
	}
	carries := func(role string) bool { return slices.Contains(b.has(t, "shop", role).DefaultSkills, id) }
	if !carries("qa-engineer") || !carries("architect") || carries("code-reviewer") {
		t.Error("other roles have it than those that were ticked")
	}
	if b.RolesSet("") != 2 {
		t.Errorf("%d are changed in the roles", b.RolesSet(""))
	}

	well(t, b.ChangeSkill(ctx, "p-ada", id, ASkill{Name: to("accounts"), Text: to("Count three times.")}))
	if is := b.skill(t, id); is.Name != "accounts" || is.Description != "Money is counted" || is.EffectiveBody() != "Count three times." || is.Set.By != "p-ada" {
		t.Errorf("changed it is %+v", is)
	}
	refused(t, b.ChangeSkill(ctx, "p-ada", id, ASkill{Name: to("Planning")}), "There is a skill")
	refused(t, b.ChangeSkill(ctx, "p-ada", "tdd", ASkill{Text: to("x")}), "Make one of your own")
	refused(t, b.RemoveSkill(ctx, "p-ada", "tdd"), "Take it from each role")
	refused(t, b.RemoveSkill(ctx, "p-ada", "nothing"), "no such skill")

	// Removed, no agent gets it, and what is ticked meanwhile does not bring it back.
	well(t, b.RemoveSkill(ctx, "p-ada", id))
	if carries("architect") || len(b.Skills()) != shipped || b.skill(t, id).Gone.By != "p-ada" {
		t.Errorf("it was removed, and is %+v", b.skill(t, id))
	}
	well(t, b.ChangeRole(ctx, "p-ada", "", "architect", ARole{Skills: append(slices.Clone(b.has(t, "", "architect").DefaultSkills), "tdd")}))
	refused(t, b.ChangeSkill(ctx, "p-ada", id, ASkill{Text: to("x")}), "no such skill")
	other, err := b.NewSkill(ctx, "p-ada", ASkill{Name: to("Accounts"), What: to("x"), Text: to("x")}, gets)
	well(t, err)
	refused(t, b.SkillBack(ctx, "p-ada", id), "There is another skill accounts now")
	well(t, b.ChangeSkill(ctx, "p-ada", other, ASkill{Name: to("Books")}))
	again, err := Open(ctx, repo)
	well(t, err)
	b = again
	well(t, b.SkillBack(ctx, "p-ada", id))
	if !carries("architect") || !carries("qa-engineer") || b.skill(t, id).Gone != nil || b.skill(t, id).EffectiveBody() != "Count three times." {
		t.Errorf("it is back as %+v", b.skill(t, id))
	}
}

// What persons had written before the library was rules is the same after it, and is taken over once.
func TestTheSkillsOfBefore(t *testing.T) {
	b, _ := open(t)
	ctx := context.Background()
	was := b.skill(t, "tdd").EffectiveBody()
	own := []skills.Skill{{ID: "user-1", Name: "Accounts", PromptOverride: "Count twice."}}
	for range 2 {
		well(t, b.TakesSkills(ctx, own, map[string]string{"tdd": "Our way.", "gone-since": "x"}))
		if is := b.skill(t, "user-1"); is.Name != "Accounts" || is.Description != "Accounts" || is.EffectiveBody() != "Count twice." || is.ReadOnly {
			t.Errorf("it is %+v", is)
		}
		if is := b.skill(t, "tdd"); is.EffectiveBody() != "Our way." || !is.ReadOnly || is.Set == nil || is.Set.Was != was {
			t.Errorf("the shipped one is %+v", is)
		}
		if len(b.SkillsIn()) != len(skills.Shipped())+1 {
			t.Errorf("there are %d", len(b.SkillsIn()))
		}
		own[0].PromptOverride = "Something else."
	}
	well(t, b.SkillBack(ctx, "p-ada", "tdd"))
	if is := b.skill(t, "tdd"); is.EffectiveBody() != was || is.Set != nil {
		t.Errorf("its own text counts again, and it is %+v", is)
	}
}

// What a role thinks with is the choice of whoever starts the agent, until a person chooses a model: for all projects or for one.
func TestARoleThinksWithAModel(t *testing.T) {
	b, repo := open(t)
	ctx := context.Background()
	runs := func(project string, ids ...string) string {
		role, program, model := b.RunsOn(project, ids)
		return strings.TrimSpace(role + " " + program + " " + model)
	}
	if got := runs("shop", "architect", Leading); got != "" {
		t.Errorf("as shipped it is %q", got)
	}
	well(t, b.ChangeRole(ctx, "p-ada", "", "architect", ARole{Model: to("coder  house/big")}))
	well(t, b.ChangeRole(ctx, "p-ada", "shop", "code-reviewer", ARole{Model: to("coder house/small")}))
	if got := runs("bank", "code-reviewer", "architect"); got != "architect coder house/big" {
		t.Errorf("in the bank it is %q", got)
	}
	if got := runs("shop", "code-reviewer", "architect"); got != "code-reviewer coder house/small" {
		t.Errorf("in the shop it is %q", got)
	}
	if b.RolesSet("") != 1 || b.RolesSet("shop") != 1 || !strings.Contains(b.RolesText("shop", nil), "\nThinks with: coder, house/small\n") || strings.Contains(b.RolesText("bank", nil), "house/small") {
		t.Errorf("%d and %d are changed, and the file says\n%s", b.RolesSet(""), b.RolesSet("shop"), b.RolesText("shop", nil))
	}
	// Somebody else has the work of a role that was removed, and thinks with what that one has.
	well(t, b.RemoveRole(ctx, "p-ada", "qa-engineer", "architect", false))
	if got := runs("", "qa-engineer"); got != "architect coder house/big" {
		t.Errorf("whoever took over has %q", got)
	}
	// Choosing by the size again is going back.
	well(t, b.RoleBack(ctx, "p-ada", "", "qa-engineer", Removed))
	well(t, b.ChangeRole(ctx, "p-ada", "", "architect", ARole{Model: to("")}))
	well(t, b.RoleBack(ctx, "p-ada", "shop", "code-reviewer", RoleModel))
	if got := runs("shop", "code-reviewer", "architect"); got != "" || len(repo.rows) != 0 {
		t.Errorf("all went back, and it is %q with %v", got, repo.rows)
	}
	id, err := b.NewRole(ctx, "p-ada", "", ARole{Name: to("Cook"), What: to("x"), Text: to("x"), Model: to(BySize)})
	well(t, err)
	if all := b.RolesIn(""); all[len(all)-1].Model != BySize || len(all[len(all)-1].Set[RoleModel].Is) != 0 {
		t.Errorf("the new one is %+v", all[len(all)-1])
	}
	well(t, b.ChangeRole(ctx, "p-ada", "", id, ARole{Model: to("coder house/big")}))
	if got := runs("shop", id); got != id+" coder house/big" {
		t.Errorf("the new one has %q", got)
	}
}
