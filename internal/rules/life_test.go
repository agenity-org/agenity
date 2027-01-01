package rules

import (
	"testing"

	"github.com/agenity-org/agenity/internal/fit"
)

// The numbers in the life of a skill are as Agenity brings them until a person changes one. It is there after a restart, and goes back.
func TestTheLifeOfASkillHasNumbersThatAPersonChanges(t *testing.T) {
	ctx := t.Context()
	b, repo := open(t)
	if b.Numbers() != fit.Usual || (*Book)(nil).Numbers() != fit.Usual {
		t.Errorf("as shipped they are %+v", b.Numbers())
	}
	well(t, b.ChangeLife(ctx, "p-ben", "more", 20))
	well(t, b.ChangeLife(ctx, "p-ben", "days", 30))
	refused(t, b.ChangeLife(ctx, "p-ben", "days", 0), "from 1 to 365")
	refused(t, b.ChangeLife(ctx, "p-ben", "luck", 7), "no such number")
	again, err := Open(ctx, repo)
	well(t, err)
	if want := (fit.Numbers{More: 20, Days: 30, Cents: fit.Usual.Cents}); b.Numbers() != want || again.Numbers() != want {
		t.Errorf("changed they are %+v, and after a restart %+v", b.Numbers(), again.Numbers())
	}
	if set := b.Life()[0].Set; set == nil || set.Is != "20" || set.Base != "5" || set.Was != "5" || set.By != "p-ben" || b.Life()[2].Set != nil {
		t.Errorf("what was changed is %+v", set)
	}
	well(t, b.ChangeLife(ctx, "p-ben", "days", fit.Usual.Days))
	if b.Life()[1].Set != nil {
		t.Error("the number that Agenity brings counts as changed")
	}

	// It goes back alone, with the skills, and not with a project.
	well(t, b.RoleBack(ctx, "p-ben", "", "", OfLife+"more"))
	well(t, b.ChangeLife(ctx, "p-ben", "cents", 20))
	well(t, b.RoleBack(ctx, "p-ben", "shop", "", AllSkills))
	if n := b.Numbers(); n.More != fit.Usual.More || n.Cents != 20 {
		t.Errorf("one went back, and they are %+v", n)
	}
	well(t, b.RoleBack(ctx, "p-ben", "", "", AllSkills))
	if b.Numbers() != fit.Usual || len(repo.rows) != 0 {
		t.Errorf("all went back, and they are %+v with %v", b.Numbers(), repo.rows)
	}
}
