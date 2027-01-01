package equivalence

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/persistence"
)

func rules(t *testing.T, r persistence.RuleRepository) {
	ctx := context.Background()
	at := time.Date(2027, 1, 1, 9, 30, 0, 123_000_000, time.UTC)
	rule := func(project, key, value string) persistence.RuleRow {
		return persistence.RuleRow{Area: "who-does-what", Project: project, Key: key, Value: value, Was: "C", Shipped: "C", By: "p-ben", At: at}
	}
	has := func(what string, want ...persistence.RuleRow) {
		t.Helper()
		got, err := r.Rules(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %+v\nand it is %+v", what, got, want)
		}
	}
	does := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	has("nothing yet")
	all, shop, lead := rule("", "merge/code-reviewer", "AR"), rule("shop", "merge/code-reviewer", "R"), rule("shop", "merge/tech-lead", "AR")
	does(r.ChangeRules(ctx, []persistence.RuleRow{lead, shop, all}, nil))
	has("three", all, shop, lead)
	shop.Value, shop.Was, shop.At, shop.By = "", "R", at.Add(time.Hour), ""
	does(r.ChangeRules(ctx, []persistence.RuleRow{shop}, []persistence.RuleRow{lead}))
	has("one changed and one taken out at once", all, shop)
	does(r.RenameRules(ctx, "shop", "store"))
	shop.Project = "store"
	has("the project has another name", all, shop)
	does(r.EndRules(ctx, ""))
	has("the organization does not end", all, shop)
	does(r.EndRules(ctx, "store"))
	has("the project is gone", all)
}
