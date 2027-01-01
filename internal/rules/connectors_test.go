package rules

import (
	"slices"
	"testing"
)

// A connector is used where somebody said so, and nowhere before that.
func TestWhereAConnectorIsUsed(t *testing.T) {
	ctx := t.Context()
	b, repo := open(t)
	if b.Uses("shop", "lake") || (*Book)(nil).Uses("shop", "lake") || b.Uses("", "lake") {
		t.Error("it is used before anybody said so")
	}
	well(t, b.UseIn(ctx, "p-ben", "shop", "lake", true))
	if !b.Uses("shop", "lake") || b.Uses("mill", "lake") || b.Uses("shop", "hills") || b.Uses("", "lake") {
		t.Error("it is used elsewhere than in the project that was chosen")
	}
	well(t, b.UseIn(ctx, "p-ben", "", "lake", true))
	again, err := Open(ctx, repo)
	well(t, err)
	if !again.Uses("mill", "lake") || again.Uses("", "lake") {
		t.Error("every project, and an agent in none")
	}
	b.Renamed("shop", "store")
	if every, in := b.UsedIn("lake"); !every || !slices.Equal(in, []string{"store"}) {
		t.Errorf("after the project has another name: %v %v", every, in)
	}
	b.Ends("store")
	if every, in := b.UsedIn("lake"); !every || len(in) > 0 {
		t.Errorf("after the project has ended: %v %v", every, in)
	}
}

// A yes is for one tool as it was then, in one project. It ends with the tool, with the use, with the connector and by hand.
func TestAYesForATool(t *testing.T) {
	ctx := t.Context()
	b, repo := open(t)
	well(t, b.UseIn(ctx, "p-ben", "", "lake", true))
	well(t, b.UseIn(ctx, "p-ben", "shop", "lake", true))
	allow := func() {
		t.Helper()
		for _, project := range []string{"shop", "mill"} {
			well(t, b.AllowTool(ctx, "p-ben", project, "lake/lake-north", "rent boat", "sum1"))
		}
		well(t, b.AllowTool(ctx, "p-ben", "shop", "lakeside", "rent", "sum1"))
	}
	allow()
	if b.AllowTool(ctx, "p-ben", "", "lake", "rent", "sum1") == nil || b.AllowTool(ctx, "p-ben", "shop", "lake", "rent", "") == nil {
		t.Error("a yes for no project, or for nothing that anybody has seen")
	}
	if !b.MayUse(ctx, "shop", "lake/lake-north", "rent boat", "sum1") || b.MayUse(ctx, "shop", "lake/lake-north", "rent", "sum1") || b.MayUse(ctx, "shop", "lake", "rent boat", "sum1") || b.MayUse(ctx, "store", "lake/lake-north", "rent boat", "sum1") {
		t.Error("the yes is for more or for less than what was asked")
	}
	all := b.ToolYeses("lake")
	if len(all) != 2 || all[0].Project != "mill" || all[1].Server != "lake/lake-north" || all[1].Tool != "rent boat" || all[1].By != "p-ben" {
		t.Errorf("%+v", all)
	}
	if b.MayUse(ctx, "shop", "lake/lake-north", "rent boat", "sum2") || len(b.ToolYeses("lake")) != 1 {
		t.Errorf("after the tool has changed: %+v", b.ToolYeses("lake"))
	}
	allow()
	well(t, b.UseIn(ctx, "p-ben", "", "lake", false)) // mill was not chosen by itself
	if all := b.ToolYeses("lake"); len(all) != 1 || all[0].Project != "shop" {
		t.Errorf("after the other projects have lost it: %+v", all)
	}
	well(t, b.EndTool(ctx, "shop", "lake/lake-north", "rent boat"))
	if len(b.ToolYeses("lake")) != 0 {
		t.Error("it was taken back, and is there")
	}
	allow()
	well(t, b.ConnectorGone(ctx, "lake"))
	if every, in := b.UsedIn("lake"); every || len(in)+len(b.ToolYeses("lake")) > 0 || len(b.ToolYeses("lakeside")) != 1 || len(repo.rows) != 1 {
		t.Errorf("after the connector is gone: %v %v %v", every, in, repo.rows)
	}
}
