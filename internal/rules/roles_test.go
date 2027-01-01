package rules

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/roles"
)

func to(s string) *string { return &s }

func (b *Book) has(t *testing.T, project, id string) roles.Role {
	t.Helper()
	all := b.Library(project)
	i := slices.IndexFunc(all, func(r roles.Role) bool { return r.ID == id })
	if i < 0 {
		t.Fatalf("there is no role %s in %q", id, project)
	}
	return all[i]
}

// well is for what has to go, and refused for what a person has to hear no to.
func well(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func refused(t *testing.T, err error, with string) {
	t.Helper()
	if no := Refusal(""); !errors.As(err, &no) || !strings.Contains(no.Error(), with) {
		t.Errorf("it says %v, and not %q", err, with)
	}
}

// What a person changes in a role holds for all projects or for one, and goes back one by one.
func TestARoleIsChangedAndGoesBack(t *testing.T) {
	b, repo := open(t)
	ctx, shipped := context.Background(), roles.Shipped()
	if all := b.Library("shop"); len(all) != len(shipped) || len((*Book)(nil).Library("")) != len(shipped) {
		t.Fatalf("as shipped there are %d roles", len(all))
	}
	was := b.has(t, "", "code-reviewer")
	gets := append(slices.Clone(was.DefaultSkills), "tdd")
	gets = slices.DeleteFunc(gets, func(id string) bool { return id == "code-review" })
	well(t, b.ChangeRole(ctx, "p-ben", "", "code-reviewer", ARole{Name: to("  Second  reader "), Text: to("You read all of it."), Skills: gets}))
	now := b.has(t, "shop", "code-reviewer")
	if now.Name != "Second reader" || now.PrimaryPrompt != "You read all of it." || now.Description != was.Description || slices.Contains(now.DefaultSkills, "code-review") || !slices.Contains(now.DefaultSkills, "tdd") {
		t.Errorf("changed for all it is %+v", now)
	}
	if b.RolesSet("") != 4 || b.RolesSet("shop") != 0 {
		t.Errorf("%d are changed for all and %d in the shop", b.RolesSet(""), b.RolesSet("shop"))
	}

	// The project has its own over that, and no other one does.
	refused(t, b.ChangeRole(ctx, "", "shop", "code-reviewer", ARole{Name: to("Eyes")}), "same name in all projects")
	well(t, b.ChangeRole(ctx, "p-ada", "shop", "code-reviewer", ARole{What: to("Reads it for the shop"), Skills: was.DefaultSkills}))
	here, there := b.has(t, "shop", "code-reviewer"), b.has(t, "bank", "code-reviewer")
	if here.Description != "Reads it for the shop" || !slices.Contains(here.DefaultSkills, "code-review") || there.Description != was.Description || slices.Contains(there.DefaultSkills, "code-review") {
		t.Errorf("in the shop it is %+v, in the bank %+v", here, there)
	}
	for _, r := range b.RolesIn("shop") {
		if set := r.Set[RoleWhat]; r.ID == "code-reviewer" && (set.Base != was.Description || set.By != "p-ada" || set.Was != was.Description || len(r.Set) != 1 || len(r.Skills) != 2) {
			t.Errorf("what was changed in the shop: %+v and %+v", r.Set, r.Skills)
		}
	}
	again, err := Open(ctx, repo)
	well(t, err)
	if got := again.has(t, "shop", "code-reviewer"); got.Description != here.Description || got.Name != "Second reader" {
		t.Errorf("after a restart it is %+v", got)
	}

	// Saving it as it was is going back. So is going back one by one, and all at once.
	well(t, b.ChangeRole(ctx, "p-ada", "shop", "code-reviewer", ARole{What: to(was.Description), Skills: gets}))
	if n := b.RolesSet("shop"); n != 0 {
		t.Errorf("the shop is as all are, and %d are changed", n)
	}
	well(t, b.RoleBack(ctx, "p-ben", "", "code-reviewer", "skills/code-review"))
	well(t, b.RoleBack(ctx, "p-ben", "", "code-reviewer", RoleText))
	if now = b.has(t, "", "code-reviewer"); now.PrimaryPrompt != was.PrimaryPrompt || !slices.Contains(now.DefaultSkills, "code-review") || now.Name != "Second reader" || b.RolesSet("") != 2 {
		t.Errorf("two went back, and it is %+v", now)
	}
	well(t, b.ChangeRole(ctx, "p-ada", "", "code-reviewer", ARole{Skills: []string{"tdd"}}))
	well(t, b.RoleBack(ctx, "p-ben", "", "", AllSkills))
	if now = b.has(t, "", "code-reviewer"); !slices.Equal(now.DefaultSkills, was.DefaultSkills) || now.Name != "Second reader" || b.RolesSet("") != 1 {
		t.Errorf("only the skills went back, and it is %+v", now)
	}
	well(t, b.RoleBack(ctx, "p-ben", "", "", ""))
	if now = b.has(t, "", "code-reviewer"); now.Name != was.Name || len(repo.rows) != 0 {
		t.Errorf("all went back, and it is %+v with %v", now, repo.rows)
	}
	repo.broken = true
	if err := b.ChangeRole(ctx, "", "", "architect", ARole{Name: to("Builder")}); err == nil || b.has(t, "", "architect").Name == "Builder" {
		t.Error("it could not be written down, and holds")
	}
}

// A person makes roles of their own, from nothing or as a copy. They have no part in any work until somebody gives them one.
func TestAPersonMakesARole(t *testing.T) {
	b, repo := open(t)
	ctx := context.Background()
	for with, a := range map[string]ARole{
		"The name is missing":       {Name: to(" "), What: to("x"), Text: to("x")},
		"What it answers for is mi": {Name: to("Cook"), Text: to("x")},
		"The text is missing":       {Name: to("Cook"), What: to("x")},
		"and 60 is the most":        {Name: to(strings.Repeat("é", 61)), What: to("x"), Text: to("x")},
		"and 4000 is the most":      {Name: to("Cook"), What: to("x"), Text: to(strings.Repeat("x", 4001))},
		"There is a role Architect": {Name: to("architect"), What: to("x"), Text: to("x")},
	} {
		_, err := b.NewRole(ctx, "p-ben", "", a)
		refused(t, err, with)
	}
	like := b.has(t, "", "qa-engineer")
	id, err := b.NewRole(ctx, "p-ben", "qa-engineer", ARole{Name: to("Cook"), What: to("Cooks"), Text: to("You cook."), Skills: like.DefaultSkills})
	well(t, err)
	cook := b.has(t, "shop", id)
	if !strings.HasPrefix(id, "user-") || cook.Name != "Cook" || cook.Category != like.Category || cook.ReadOnly || !slices.Equal(cook.DefaultSkills, slices.Sorted(slices.Values(like.DefaultSkills))) {
		t.Errorf("the new one is %+v", cook)
	}
	for _, w := range Works {
		if part := b.Of("", nil, w.ID).Part(id); part != "" {
			t.Errorf("it has %s in %q", part, w.Name)
		}
	}
	// It has nothing to go back to for all, and in a project it has.
	well(t, b.ChangeRole(ctx, "p-ben", "", id, ARole{Text: to("You cook and serve.")}))
	well(t, b.ChangeRole(ctx, "p-ben", "shop", id, ARole{Text: to("You only cook.")}))
	well(t, b.RoleBack(ctx, "p-ben", "", "", ""))
	if b.has(t, "", id).PrimaryPrompt != "You cook and serve." || b.RolesSet("") != 0 || b.has(t, "shop", id).PrimaryPrompt != "You only cook." || b.RolesSet("shop") != 1 {
		t.Errorf("it is %+v, in the shop %+v", b.has(t, "", id), b.has(t, "shop", id))
	}
	well(t, b.RoleBack(ctx, "p-ben", "shop", id, ""))
	if b.has(t, "shop", id).PrimaryPrompt != "You cook and serve." {
		t.Error("in the shop it did not go back")
	}
	text := b.RolesText("shop", map[string]string{"tdd": "Tests first"})
	for _, want := range []string{"## Cook\n\nCooks\n", "You cook and serve.\n", "## Architect\n", "Skills: "} {
		if !strings.Contains(text, want) {
			t.Errorf("there is no %q in\n%s", want, text)
		}
	}
	if strings.Contains(text, "p-ben") {
		t.Error("the file names who has changed it")
	}
	again, err := Open(ctx, repo)
	well(t, err)
	if got := again.has(t, "", id); got.Name != "Cook" || got.PrimaryPrompt != "You cook and serve." {
		t.Errorf("after a restart it is %+v", got)
	}
}

// A role that is removed leaves its work to somebody, and is there again with all of it when it is brought back.
func TestARoleIsRemovedWithAnHeir(t *testing.T) {
	b, repo := open(t)
	ctx := context.Background()
	refused(t, b.RemoveRole(ctx, "", Leading, "architect", false), "somebody who leads")
	refused(t, b.RemoveRole(ctx, "", "cook", "", false), "no such role")
	refused(t, b.RemoveRole(ctx, "", "qa-engineer", "qa-engineer", false), "another one")
	refused(t, b.RemoveRole(ctx, "", "qa-engineer", "cook", false), "no such role")
	refused(t, b.RemoveRole(ctx, "", "finance-manager", "", true), "An agent is Finance Manager")

	give(t, b, "", nil, MergeIt, "code-reviewer", "AR", "")
	refused(t, b.RemoveRole(ctx, "", "code-reviewer", "", false), "has the last word in")
	if !b.MustHaveHeir("code-reviewer") {
		t.Error("it has the last word, and needs nobody to take over")
	}
	before := parts(b.Of("", nil, MergeIt))
	well(t, b.RemoveRole(ctx, "p-ben", "code-reviewer", "qa-engineer", true))
	is(t, "the heir has its parts", b.Of("", nil, MergeIt), map[string]string{"tech-lead": "R", "scrum-master": "I", "devops-sre": "I", "qa-engineer": "AR"})
	is(t, "in the projects too", b.Of("shop", nil, MergeIt), map[string]string{"tech-lead": "R", "scrum-master": "I", "devops-sre": "I", "qa-engineer": "AR"})
	is(t, "as shipped where nothing was set", b.Of("", nil, ReadAgain), func() map[string]string {
		all := parts((*Book)(nil).Of("", nil, ReadAgain))
		all["qa-engineer"] = mix([]string{all["qa-engineer"], all["code-reviewer"]})
		delete(all, "code-reviewer")
		return all
	}())
	if got := b.Carried([]string{"code-reviewer", "architect", "qa-engineer"}); !slices.Equal(got, []string{"qa-engineer", "architect"}) {
		t.Errorf("who was a reviewer carries %v", got)
	}
	if slices.ContainsFunc(b.Library(""), func(r roles.Role) bool { return r.ID == "code-reviewer" }) {
		t.Error("it is there still")
	}
	refused(t, b.ChangeRole(ctx, "", "", "code-reviewer", ARole{Name: to("x")}), "no such role")

	// Who took over goes too: then the next one has both.
	well(t, b.RemoveRole(ctx, "p-ben", "qa-engineer", Leading, false))
	if got := b.Carried([]string{"code-reviewer"}); !slices.Equal(got, []string{Leading}) {
		t.Errorf("after both are gone it carries %v", got)
	}
	is(t, "and its last word", b.Of("", nil, MergeIt), map[string]string{"tech-lead": "AR", "scrum-master": "I", "devops-sre": "I"})
	for _, w := range Works {
		if last := b.Of("shop", nil, w.ID).Last(); len(last) != 1 {
			t.Errorf("the last word in %q have %v", w.Name, last)
		}
	}

	// Another one has its name now: it cannot come back under it.
	id, err := b.NewRole(ctx, "", "", ARole{Name: to("QA Engineer"), What: to("x"), Text: to("x")})
	well(t, err)
	refused(t, b.RoleBack(ctx, "", "", "qa-engineer", Removed), "another role QA Engineer")
	well(t, b.RemoveRole(ctx, "", id, "", false))
	well(t, b.RoleBack(ctx, "", "", "qa-engineer", Removed))
	well(t, b.RoleBack(ctx, "", "", "code-reviewer", Removed))
	is(t, "all is as it was", b.Of("", nil, MergeIt), before)
	if got := b.Carried([]string{"code-reviewer"}); !slices.Equal(got, []string{"code-reviewer"}) {
		t.Errorf("it is back, and who had it carries %v", got)
	}
	if b.Set("", nil) != 2 || len(repo.rows) != 2+5 {
		t.Errorf("%d cells are set, and there is %v", b.Set("", nil), repo.rows)
	}
}

// What lay in the folder of the roles before is taken over once, and what was set here since then counts.
func TestTheRolesFromBeforeAreTakenOver(t *testing.T) {
	b, repo := open(t)
	ctx := context.Background()
	own := []roles.Role{{ID: "user-1", Name: "Cook", PrimaryPrompt: "You cook.", DefaultSkills: []string{"tdd"}}}
	skills := map[string][]string{"architect": {"tdd"}, "gone-role": {"tdd"}}
	well(t, b.TakesRoles(ctx, own, skills))
	cook, architect := b.has(t, "", "user-1"), b.has(t, "", "architect")
	if cook.Name != "Cook" || cook.Description != "Cook" || !slices.Equal(cook.DefaultSkills, []string{"tdd"}) || !slices.Equal(architect.DefaultSkills, []string{"tdd"}) {
		t.Errorf("there are %+v and %+v", cook, architect)
	}
	well(t, b.ChangeRole(ctx, "", "", "user-1", ARole{Name: to("Chef")}))
	rows := len(repo.rows)
	well(t, b.TakesRoles(ctx, own, skills))
	if b.has(t, "", "user-1").Name != "Chef" || len(repo.rows) != rows {
		t.Errorf("taken over a second time it is %+v", b.has(t, "", "user-1"))
	}
}
