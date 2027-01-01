package runtimehttp

import (
	"fmt"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/history"
	"github.com/agenity-org/agenity/internal/limits"
	"github.com/agenity-org/agenity/internal/rights"
	"github.com/agenity-org/agenity/internal/rules"
)

// shopRules is a shop of Ada's with the two agents ann and eve, and Grace, who only looks at it. What persons set there is kept in book.
func shopRules(t *testing.T) (h *twoPeople, book *rules.Book) {
	t.Helper()
	h = theTwo(t, "link")
	h.keepsHistory()
	book, err := rules.Open(t.Context(), h.store.Rules())
	h.works("the rules", err)
	h.rt.KeepRules(book)
	h.begins("shop", "ann", "Sell starfish")
	h.itsOwn("ann")
	h.asked("eve", "shop", "code-reviewer")
	h.itsOwn("eve")
	h.lets("shop", h.graceID, rights.Looks)
	return h, book
}

// does sends what a person or an agent says to a route, "PUT /api/v1/rules/limits".
func (h *twoPeople) does(token, route string, a map[string]any, code int, into any) {
	h.t.Helper()
	method, at, _ := strings.Cut(route, " ")
	h.sends(token, method, at, a, code, into)
}

func (l theLimits) one(t *testing.T, id limits.ID) limitSays {
	t.Helper()
	for _, one := range l.Limits {
		if one.ID == id {
			return one
		}
	}
	t.Fatalf("there is no limit %s", id)
	return limitSays{}
}

// A person changes a limit, and never an agent. It holds at once, goes back, and stands in the records with what it was.
func TestAPersonChangesTheLimits(t *testing.T) {
	h, book := shopRules(t)
	const changes, back = "PUT " + limitsAt, "POST " + limitsAt + "/back"
	sees := func(token, project string) (is theLimits) {
		t.Helper()
		answer(t, h.person, token, "GET", limitsAt+"?project="+project, "", 200, &is)
		return is
	}
	does := func(route string, a map[string]any) (got theLimits) {
		t.Helper()
		h.does(h.ada(), route, a, 200, &got)
		return got
	}

	hers, graces := sees(h.ada(), "shop"), sees(h.grace(), "shop")
	if red := hers.one(t, limits.RedChecks); red.Is != 3 || red.Set != nil || red.Name == "" || red.Unit == "" || !hers.May || graces.May || hers.Changed != 0 || hers.Technical < 300 {
		t.Errorf("Ada sees %+v (may %v, %d technical ones), and Grace may %v", red, hers.May, hers.Technical, graces.May)
	}
	var technical struct{ Numbers []limits.Number }
	answer(t, h.person, h.grace(), "GET", technicalAt, "", 200, &technical)
	if len(technical.Numbers) != hers.Technical || technical.Numbers[0].What == "" {
		t.Errorf("%d technical numbers are shown", len(technical.Numbers))
	}

	// An agent reads none and changes none, with its own credential. Nor does somebody who only looks change one.
	for _, agent := range []string{"ann", "eve"} {
		answer(t, h.person, h.own[agent], "GET", limitsAt, "", 401, nil)
		answer(t, h.person, h.own[agent], "GET", technicalAt, "", 401, nil)
	}
	for route, a := range map[string]map[string]any{changes: {"limit": "red-checks", "value": 2}, back: {"limit": "red-checks"}} {
		for _, project := range []string{"", "shop"} {
			a["project"] = project
			h.does(h.own["ann"], route, a, 401, nil)
			h.does(h.own["eve"], route, a, 401, nil)
			h.does(h.grace(), route, a, 403, nil)
		}
		a["project"] = "nowhere"
		h.does(h.ada(), route, a, 404, nil)
	}
	if got := sees(h.ada(), ""); got.Changed != 0 {
		t.Fatalf("something was changed: %+v", got)
	}

	// Two for all, one in the shop: the shop comes first.
	got := does(changes, map[string]any{"limit": "red-checks", "value": 2})
	if one := got.one(t, limits.RedChecks); one.Is != 2 || one.Set == nil || one.Set.Base != "3" || one.Set.By != "Ada" || got.Changed != 1 {
		t.Errorf("for all it is %+v", one)
	}
	if one := sees(h.grace(), "shop").one(t, limits.RedChecks); one.Is != 2 || one.Set != nil || one.Above == nil || one.Above.By != "Ada" {
		t.Errorf("in the shop it is %+v", one)
	}
	got = does(changes, map[string]any{"project": "shop", "limit": "red-checks", "value": 1})
	if one := got.one(t, limits.RedChecks); got.Project != "shop" || one.Is != 1 || one.Set.Base != "2" || one.Above != nil || h.rt.Limit("shop", limits.RedChecks) != 1 || h.rt.Limit("desk", limits.RedChecks) != 2 {
		t.Errorf("in the shop it is %+v, and the program counts with %d", one, h.rt.Limit("shop", limits.RedChecks))
	}

	// To let it loose is read first, also on the way back.
	reads := func(route string, a map[string]any, to string) {
		t.Helper()
		var is struct{ Error, Loose string }
		h.does(h.ada(), route, a, 409, &is)
		if is.Loose != to || !strings.Contains(is.Error, "go round longer") {
			t.Errorf("%s says %+v", route, is)
		}
	}
	reads(changes, map[string]any{"project": "shop", "limit": "red-checks", "value": 7}, "7 times")
	reads(back, map[string]any{"project": "shop", "limit": "red-checks"}, "2 times")
	if book.Limit("shop", limits.RedChecks) != 1 {
		t.Error("it is loose, and nobody has said yes")
	}
	does(changes, map[string]any{"project": "shop", "limit": "red-checks", "value": 7, "known": true})
	h.does(h.ada(), changes, map[string]any{"limit": "red-checks", "value": 9999, "known": true}, 409, nil)
	h.does(h.ada(), changes, map[string]any{"project": "shop", "limit": "check-time", "value": 20, "known": true}, 409, nil)
	does(back, map[string]any{"project": "shop", "limit": "red-checks"})
	if got = does(back, map[string]any{"known": true}); got.Changed != 0 || got.one(t, limits.RedChecks).Is != 3 {
		t.Errorf("all went back, and %d are changed", got.Changed)
	}

	name := hers.one(t, limits.RedChecks).Name
	h.says(fmt.Sprintf("has set back all limits in all projects to what they were|has set back the limit “%[1]s” in shop: from 7 times to 2 times|"+
		"has changed the limit “%[1]s” in shop: from 1 time to 7 times|has changed the limit “%[1]s” in shop: from 2 times to 1 time|has changed the limit “%[1]s” in all projects: from 3 times to 2 times", name))
}

// says compares what the records say of the settings, the newest first.
func (h *twoPeople) says(want string) {
	h.t.Helper()
	lines, all := h.recordsFor(h.ada(), "?kind="+history.OfSettings), strings.Split(want, "|")
	if len(lines) != len(all) {
		h.t.Fatalf("the records say\n%s", strings.Join(lines, "\n"))
	}
	for i, one := range all {
		if !strings.HasPrefix(lines[i], "I (Ada) "+one) {
			h.t.Errorf("the records say\n%s\nand not\n%s", lines[i], one)
		}
	}
}
