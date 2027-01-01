package limits

import (
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

// Each limit can be shown, can be set, and says what it means to let it loose.
func TestRegisterIsWhole(t *testing.T) {
	id := regexp.MustCompile(`^[a-z]+(-[a-z]+)*$`)
	seen := map[ID]bool{}
	for _, l := range Register {
		switch {
		case !id.MatchString(string(l.ID)) || seen[l.ID]:
			t.Errorf("%q is no ID of its own", l.ID)
		case !slices.Contains(Areas, l.Area):
			t.Errorf("%s stands in %q", l.ID, l.Area)
		case l.Name == "" || strings.HasSuffix(l.Name, "."):
			t.Errorf("%s is called %q", l.ID, l.Name)
		case !l.Can(l.Shipped):
			t.Errorf("%s is shipped with %d, which nobody could set", l.ID, l.Shipped)
		case len(l.Choices) == 0 && (l.Unit == "" || l.Least >= l.Most):
			t.Errorf("%s goes from %d to %d %s", l.ID, l.Least, l.Most, l.Unit)
		case (l.Looser == Neither) != (l.Means == ""):
			t.Errorf("%s does not say what it means to let it loose: %q", l.ID, l.Means)
		}
		seen[l.ID] = true
	}
}

func TestLooserIsAWay(t *testing.T) {
	red, _ := Of(RedChecks)
	waits, _ := Of(TestFirst)
	quiet, _ := Of(LessonsQuiet)
	for _, c := range []struct {
		of       Limit
		from, to int
		is       bool
	}{{red, 3, 5, true}, {red, 3, 2, false}, {red, 3, 3, false}, {waits, 20, 10, true}, {waits, 20, 30, false}, {quiet, 90, 300, false}} {
		if got := c.of.Loosens(c.from, c.to); got != c.is {
			t.Errorf("%s from %d to %d loosens: %v", c.of.ID, c.from, c.to, got)
		}
	}
}

func TestReads(t *testing.T) {
	var none Reads
	if got := none.Of("shop", RedChecks); got != 3 {
		t.Errorf("without rules there are %d red checks", got)
	}
	if got := none.Long("", CheckWaits); got != 72*time.Hour {
		t.Errorf("without rules a check waits %v", got)
	}
	some := Reads(func(project string, id ID) int {
		if project == "shop" && id == RedChecks {
			return 2
		}
		return none.Of(project, id)
	})
	if here, there := some.Of("shop", RedChecks), some.Of("desk", RedChecks); here != 2 || there != 3 {
		t.Errorf("the shop has %d and the desk %d", here, there)
	}
	if got := some.In("shop")(RedChecks); got != 2 {
		t.Errorf("in the shop it is %d", got)
	}
	sprint, _ := Of(SprintHours)
	if got := sprint.Says(24); got != "a day" {
		t.Errorf("24 is called %q", got)
	}
	if red, _ := Of(RedChecks); red.Says(1) != "1 time" || red.Says(2) != "2 times" {
		t.Errorf("one is called %q and two %q", red.Says(1), red.Says(2))
	}
}
