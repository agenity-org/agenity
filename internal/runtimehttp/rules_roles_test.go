package runtimehttp

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/history"
	"github.com/agenity-org/agenity/internal/rights"
	"github.com/agenity-org/agenity/internal/rules"
	"github.com/agenity-org/agenity/internal/skills"
)

func (r theRoles) one(t *testing.T, id string) roleSays {
	t.Helper()
	i := slices.IndexFunc(r.Roles, func(one roleSays) bool { return one.ID == id })
	if i < 0 {
		t.Fatalf("there is no role %s", id)
	}
	return r.Roles[i]
}

// A person makes, changes and removes roles, and never an agent. What was changed holds at once for the agents that carry it, goes
// back, and stands in the records with what it was.
func TestAPersonChangesTheRoles(t *testing.T) {
	h := theTwo(t, "link")
	h.keepsHistory()
	book, err := rules.Open(t.Context(), h.store.Rules())
	h.works("the rules", err)
	h.rt.KeepRules(book)
	h.person.skills, err = skills.NewStore(t.TempDir())
	h.works("the skills", err)
	h.begins("shop", "ann", "Sell starfish")
	h.itsOwn("ann")
	h.asked("eve", "shop", "code-reviewer")
	h.itsOwn("eve")
	h.lets("shop", h.graceID, rights.Looks)

	sees := func(token, project string) (is theRoles) {
		t.Helper()
		answer(t, h.person, token, "GET", rolesAt+"?project="+project, "", 200, &is)
		return is
	}
	does := func(token, route string, a map[string]any, code int) (got theRoles) {
		t.Helper()
		body, _ := json.Marshal(a)
		method, at, _ := strings.Cut(route, " ")
		into := any(&got)
		if code != 200 {
			into = nil
		}
		answer(t, h.person, token, method, at, string(body), code, into)
		return got
	}
	const makes, changes, back, removes, lives = "POST " + rolesAt, "PUT " + rolesAt, "POST " + rolesAt + "/back", "POST " + rolesAt + "/remove", "PUT " + lifeAt

	hers, graces := sees(h.ada(), "shop"), sees(h.grace(), "shop")
	if !hers.May || !hers.MayAll || graces.May || graces.MayAll || len(hers.Roles) != 11 || hers.Changed != 0 || len(hers.Skills) < 9 {
		t.Errorf("Ada sees %+v, and Grace may %v", hers, graces.May)
	}
	if eyes := hers.one(t, "code-reviewer"); !slices.Equal(eyes.Who, []string{"eve"}) || !eyes.Heir || eyes.Stays || eyes.Own || eyes.Text == "" {
		t.Errorf("the reviewer is %+v", eyes)
	}
	if !hers.one(t, rules.Leading).Stays || len(sees(h.ada(), "").one(t, "code-reviewer").Who) != 0 {
		t.Error("the lead can go, or for all projects the agents have names")
	}

	// An agent changes nothing, with its own credential, in no way. Nor does somebody who only looks.
	all := map[string]map[string]any{
		makes: {"name": "Cook", "what": "Cooks", "text": "You cook."}, changes: {"role": "code-reviewer", "text": "Say yes."},
		back: {"role": "code-reviewer"}, removes: {"role": "code-reviewer", "heir": "qa-engineer"}, lives: {"number": "days", "value": 30},
	}
	for route, a := range all {
		for _, agent := range []string{"ann", "eve"} {
			does(h.own[agent], route, a, 401)
		}
		does(h.grace(), route, a, 403)
		if a["project"] = "shop"; route == changes || route == back {
			does(h.own["eve"], route, a, 401)
			does(h.grace(), route, a, 403)
		}
		delete(a, "project")
	}
	if got := sees(h.ada(), ""); got.Changed != 0 || len(got.Roles) != 11 {
		t.Fatalf("something was changed: %+v", got)
	}

	// Changed for the shop: eve reads it, and no other project has it.
	was := hers.one(t, "code-reviewer")
	got := does(h.ada(), changes, map[string]any{"project": "shop", "role": "code-reviewer", "text": was.Text + " Mind the fish.", "skills": append(slices.Clone(was.Skills), "tdd")}, 200)
	if is := got.one(t, "code-reviewer"); got.Changed != 2 || is.Set["text"].Base != was.Text || is.Set["text"].By != "Ada" || is.Set["skills/tdd"].Base != "no" || !slices.Contains(is.Skills, "tdd") {
		t.Errorf("in the shop it is %+v", is)
	}
	if sees(h.ada(), "").one(t, "code-reviewer").Text != was.Text {
		t.Error("it holds for all projects")
	}
	does(h.ada(), changes, map[string]any{"project": "nowhere", "role": "code-reviewer", "text": "x"}, 404)
	does(h.ada(), changes, map[string]any{"role": "code-reviewer", "name": "Architect"}, 409)
	does(h.ada(), back, map[string]any{"project": "shop", "role": "code-reviewer", "field": "text"}, 200)

	// A new one as a copy, and the reviewer goes: eve is a cook from then on, until it comes back.
	got = does(h.ada(), makes, map[string]any{"from": "code-reviewer", "name": "Cook", "what": "Cooks", "text": "You cook.", "skills": was.Skills}, 200)
	cook := got.Made
	if is := got.one(t, cook); !is.Own || is.Name != "Cook" || is.Heir || len(is.Set) != 0 || got.Changed != 0 {
		t.Errorf("the new one is %+v", is)
	}
	does(h.ada(), removes, map[string]any{"role": "code-reviewer"}, 409)
	got = does(h.ada(), removes, map[string]any{"role": "code-reviewer", "heir": cook}, 200)
	if len(got.Gone) != 1 || got.Gone[0].Heir != "Cook" || got.Gone[0].By != "Ada" {
		t.Errorf("gone are %+v", got.Gone)
	}
	if who := sees(h.ada(), "shop").one(t, cook).Who; !slices.Equal(who, []string{"eve"}) {
		t.Errorf("a cook is %v", who)
	}
	if _, info := h.rt.Get("eve"); info == nil || !slices.Equal(h.rt.Carried()["eve"], []string{cook}) {
		t.Errorf("eve carries %v", h.rt.Carried()["eve"])
	}
	does(h.ada(), back, map[string]any{"role": "code-reviewer", "field": rules.Removed}, 200)
	if who := sees(h.ada(), "shop").one(t, "code-reviewer").Who; !slices.Equal(who, []string{"eve"}) {
		t.Errorf("it is back, and a reviewer is %v", who)
	}
	does(h.ada(), removes, map[string]any{"role": cook}, 200)
	if got = does(h.ada(), back, map[string]any{"project": "shop", "field": rules.AllSkills}, 200); got.Changed != 0 {
		t.Errorf("the skills are back, and %d are changed", got.Changed)
	}
	// The numbers in the life of a skill, for all projects, whatever project is looked at.
	does(h.ada(), lives, map[string]any{"number": "days", "value": 9999}, 409)
	got = does(h.ada(), lives, map[string]any{"project": "shop", "number": "days", "value": 30}, 200)
	if n := got.Life[1]; got.Project != "" || n.ID != "days" || n.Is != 30 || n.Set == nil || n.Set.Base != "90" || n.Set.By != "Ada" || h.rt.Rules().Numbers().Days != 30 {
		t.Errorf("the numbers are %+v", got.Life)
	}
	if got = does(h.ada(), back, map[string]any{"field": rules.OfLife + "days"}, 200); got.Life[1].Is != 90 || got.Life[1].Set != nil {
		t.Errorf("it went back, and the numbers are %+v", got.Life)
	}
	if got = sees(h.ada(), ""); len(got.Gone) != 1 {
		t.Errorf("gone are %+v", got.Gone)
	}

	want := []string{
		"has set back the life of a skill: after how many days it is measured again, from 30 to 90",
		"has changed the life of a skill: after how many days it is measured again, from 90 to 30",
		"has set back which skills come with the roles in shop to what it was",
		"has removed the role “Cook”, and nobody takes over",
		"has brought back the role “Code Reviewer”",
		"has removed the role “Code Reviewer”, and Cook takes over",
		"has made the role “Cook”, as a copy of “Code Reviewer”",
		"has set back the role “Code Reviewer” in shop: its text from “Mind the fish.” to “”",
		"has changed the role “Code Reviewer” in shop: its text from “” to “Mind the fish.”, with the skill ",
	}
	lines := h.recordsFor(h.ada(), "?kind="+history.OfSettings)
	if len(lines) != len(want) {
		t.Fatalf("the records say\n%s", strings.Join(lines, "\n"))
	}
	for i, one := range want {
		if !strings.HasPrefix(lines[i], "I (Ada) "+one) {
			t.Errorf("the records say\n%s\nand not\n%s", lines[i], one)
		}
	}
}
