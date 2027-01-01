package rules

import (
	"errors"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/limits"
)

// A limit is as Agenity brings it until a person changes one: that of a project comes first, then that for all.
func TestALimitHoldsWhereAPersonHasSetIt(t *testing.T) {
	ctx := t.Context()
	b, repo := open(t)
	if b.Limit("shop", limits.RedChecks) != 3 || (*Book)(nil).Limit("shop", limits.RedChecks) != 3 || len((*Book)(nil).Limits("")) == 0 {
		t.Errorf("as shipped it is %d", b.Limit("shop", limits.RedChecks))
	}
	well(t, b.ChangeLimit(ctx, "p-ben", "", "red-checks", 2, false))
	if b.Limit("", limits.RedChecks) != 2 || b.Limit("shop", limits.RedChecks) != 2 || b.LimitsDiffer(limits.RedChecks) {
		t.Errorf("set for all it is %d in the shop", b.Limit("shop", limits.RedChecks))
	}
	well(t, b.ChangeLimit(ctx, "p-ada", "shop", "red-checks", 1, false))
	again, err := Open(ctx, repo)
	well(t, err)
	if b.Limit("shop", limits.RedChecks) != 1 || again.Limit("shop", limits.RedChecks) != 1 || b.Limit("desk", limits.RedChecks) != 2 || !b.LimitsDiffer(limits.RedChecks) {
		t.Errorf("the shop has %d, after a restart %d, and the desk %d", b.Limit("shop", limits.RedChecks), again.Limit("shop", limits.RedChecks), b.Limit("desk", limits.RedChecks))
	}
	shop, desk := limitOf(t, b, "shop", limits.RedChecks), limitOf(t, b, "desk", limits.RedChecks)
	if shop.Set == nil || shop.Set.Base != "2" || shop.Set.By != "p-ada" || shop.Org != nil || desk.Set != nil || desk.Org == nil || desk.Org.By != "p-ben" {
		t.Errorf("who has set it: in the shop %+v, for the desk %+v", shop, desk)
	}

	refused(t, b.ChangeLimit(ctx, "p-ben", "", "red-checks", 0, true), "from 1 to 20")
	refused(t, b.ChangeLimit(ctx, "p-ben", "", "sprint-hours", 5, true), "none of the choices")
	refused(t, b.ChangeLimit(ctx, "p-ben", "", "luck", 7, true), "no such limit")
	refused(t, b.ChangeLimit(ctx, "p-ben", "shop", "check-time", 7, true), "for all projects")
	refused(t, b.LimitBack(ctx, "p-ben", "desk", "red-checks", true), "not changed here")
}

// Whoever lets a limit loose reads first what that means, and nothing has changed until they have.
func TestToLetALimitLooseIsReadFirst(t *testing.T) {
	ctx := t.Context()
	b, repo := open(t)
	reads := func(err error, to string) {
		t.Helper()
		var loose Loose
		if !errors.As(err, &loose) || loose.Means == "" || loose.To != to {
			t.Errorf("letting it loose says %v", err)
		}
	}
	reads(b.ChangeLimit(ctx, "p-ben", "", "red-checks", 5, false), "5 times")
	if b.Limit("", limits.RedChecks) != 3 || len(repo.rows) != 0 {
		t.Error("it is let loose, and nobody has read what that means")
	}
	well(t, b.ChangeLimit(ctx, "p-ben", "", "red-checks", 5, true))
	well(t, b.ChangeLimit(ctx, "p-ben", "", "red-checks", 2, false))
	reads(b.LimitBack(ctx, "p-ben", "", "red-checks", false), "3 times")
	reads(b.ChangeLimit(ctx, "p-ben", "", "test-first", 10, false), "10 minutes") // the other way round
	well(t, b.LimitBack(ctx, "p-ben", "", "red-checks", true))
	if b.Limit("", limits.RedChecks) != 3 || len(repo.rows) != 0 {
		t.Errorf("it went back, and is %d with %v", b.Limit("", limits.RedChecks), repo.rows)
	}
}

// All of a layer go back at once, and whoever lets some of them loose with that reads what each one means.
func TestAllLimitsGoBack(t *testing.T) {
	ctx := t.Context()
	b, repo := open(t)
	well(t, b.ChangeLimit(ctx, "p-ben", "", "red-checks", 2, false))
	well(t, b.ChangeLimit(ctx, "p-ben", "", "together", 2, false))
	well(t, b.ChangeLimit(ctx, "p-ben", "", "first-page", 9000, true))
	well(t, b.ChangeLimit(ctx, "p-ben", "shop", "no-plan", 2, false))
	err, loose := b.LimitBack(ctx, "p-ben", "", "", false), Loose{}
	if !errors.As(err, &loose) || !strings.Contains(loose.Means, limits.Get(limits.RedChecks).Means) || !strings.Contains(loose.Means, limits.Get(limits.Together).Means) || strings.Contains(loose.Means, limits.Get(limits.FirstPage).Means) {
		t.Errorf("who lets two loose reads %v", err)
	}
	if b.Limit("", limits.RedChecks) != 2 || len(repo.rows) != 4 {
		t.Error("they are back, and nobody has read what that means")
	}
	well(t, b.LimitBack(ctx, "p-ben", "", "", true))
	if b.Limit("", limits.RedChecks) != 3 || b.Limit("", limits.Together) != 5 || b.Limit("shop", limits.NoPlan) != 2 || len(repo.rows) != 1 {
		t.Errorf("all are back, and %v is left", repo.rows)
	}
	well(t, b.LimitBack(ctx, "p-ben", "", "", false)) // there is nothing to take back, and nothing to say
}

// What was set at another place before this step holds on, and only where nobody has changed it here.
func TestWhatWasSetElsewhereIsTakenOver(t *testing.T) {
	ctx := t.Context()
	b, _ := open(t)
	well(t, b.ChangeLimit(ctx, "p-ben", "", "check-time", 30, true))
	well(t, b.TakesLimits(ctx, "", map[limits.ID]int{limits.Together: 12, limits.AskFirst: 1, limits.CheckTime: 90, limits.NoPlan: 3, limits.RedChecks: 9000}))
	for id, want := range map[limits.ID]int{limits.Together: 12, limits.AskFirst: 1, limits.CheckTime: 30, limits.NoPlan: 3, limits.RedChecks: 3} {
		if got := b.Limit("shop", id); got != want {
			t.Errorf("%s is %d and not %d", id, got, want)
		}
	}
	if one := limitOf(t, b, "", limits.Together); one.Set == nil || one.Set.By != "" {
		t.Errorf("who has set it is %+v", one.Set)
	}
	if one := limitOf(t, b, "", limits.NoPlan); one.Set != nil {
		t.Errorf("what is as shipped counts as changed: %+v", one.Set)
	}
}

// The installation brings some values itself. Without one there is nothing to set.
func TestAnInstallationBringsValues(t *testing.T) {
	ctx := t.Context()
	b, _ := open(t)
	refused(t, b.ChangeLimit(ctx, "p-ben", "", "models-day", 5, true), "no such limit")
	b.Ships(limits.ModelsDay, 25)
	if value, set := b.LimitSet("", limits.ModelsDay); value != 25 || set {
		t.Errorf("it brings %d, set %v", value, set)
	}
	well(t, b.ChangeLimit(ctx, "p-ben", "", "models-day", 5, false))
	if value, set := b.LimitSet("", limits.ModelsDay); value != 5 || !set {
		t.Errorf("changed it is %d, set %v", value, set)
	}
	if text := b.LimitsText("shop"); !strings.Contains(text, "| The shared models cost in a day at most | $5 | $25 |\n") || strings.Count(text, "\n| ") != 2 {
		t.Errorf("the file says\n%s", text)
	}
}

func limitOf(t *testing.T, b *Book, project string, id limits.ID) LimitIn {
	t.Helper()
	for _, one := range b.Limits(project) {
		if one.ID == id {
			return one
		}
	}
	t.Fatalf("there is no %s", id)
	return LimitIn{}
}
