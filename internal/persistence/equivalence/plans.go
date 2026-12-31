package equivalence

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/persistence"
)

func plans(t *testing.T, r persistence.PlanRepository) {
	ctx := context.Background()
	at := time.Date(2027, 1, 10, 0, 0, 0, 123_000_000, time.UTC)
	const shop, page = "https://git.example.org/shop", "https://git.example.org/page"
	first := persistence.PlanRow{Project: shop, Number: 1, State: "stands", Way: "first", Drawn: at, Scope: 1057, Left: 1001, Tickets: 88}
	second := persistence.PlanRow{Project: shop, Number: 2, State: "asked", Way: "asked", Drawn: at.Add(time.Hour), Scope: 1284, Left: 628, Tickets: 97,
		Ends: at.Add(200 * time.Hour), Spread: 26 * time.Hour, Dated: at.Add(time.Minute), Asked: at.Add(time.Hour), Said: at.Add(2 * time.Hour), Was: at.Add(100 * time.Hour)}
	has := func(what, project string, want ...persistence.PlanRow) {
		t.Helper()
		got, err := r.Plans(ctx, project)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %+v\nand it is %+v", what, got, want)
		}
	}
	draw := func(p persistence.PlanRow) {
		t.Helper()
		if err := r.Draw(ctx, p); err != nil {
			t.Fatal(err)
		}
	}
	has("nothing yet", shop)
	draw(second)
	draw(first)
	other := first
	other.Project = page
	draw(other)
	has("two plans", shop, first, second)
	second.State, second.Drawn, second.Left = "stands", at.Add(3*time.Hour), 620
	draw(second)
	has("the second one holds", shop, first, second)
	has("the other project", page, other)
}
