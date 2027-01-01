package runtimehttp

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/history"
	"github.com/agenity-org/agenity/internal/rights"
	"github.com/agenity-org/agenity/internal/rules"
)

// A person makes, changes and removes skills, and never an agent, nor somebody who only looks. It stands in the records.
func TestAPersonWritesSkills(t *testing.T) {
	h := theTwo(t, "link")
	h.keepsHistory()
	book, err := rules.Open(t.Context(), h.store.Rules())
	h.works("the rules", err)
	h.rt.KeepRules(book)
	h.begins("shop", "ann", "Sell starfish")
	h.itsOwn("ann")
	h.lets("shop", h.graceID, rights.Looks)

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
	skill := func(is theRoles, id string) skillSays {
		t.Helper()
		i := slices.IndexFunc(is.Skills, func(s skillSays) bool { return s.ID == id })
		if i < 0 {
			t.Fatalf("there is no skill %s in %+v", id, is.Skills)
		}
		return is.Skills[i]
	}
	const makes, changes, back, removes = "POST " + libraryAt, "PUT " + libraryAt, "POST " + libraryAt + "/back", "POST " + libraryAt + "/remove"
	accounts := map[string]any{"name": "Accounts", "what": "Money is counted", "text": "Count twice.", "to": []string{"qa-engineer"}}
	got := does(h.ada(), makes, accounts, 200)
	id := got.Made
	if is := skill(got, id); !is.Own || is.Name != "Accounts" || is.What != "Money is counted" || is.Text != "Count twice." || is.By != "Ada" || is.At == nil || !slices.Contains(got.one(t, "qa-engineer").Skills, id) {
		t.Errorf("the new one is %+v", is)
	}
	if is := skill(got, "tdd"); is.Own || is.Theirs || is.By != "" || is.Text != "" {
		t.Errorf("a shipped one is %+v", is)
	}
	for route, a := range map[string]map[string]any{
		makes: {"name": "Other", "what": "x", "text": "x", "to": []string{"architect"}}, changes: {"skill": id, "text": "Do not count."},
		removes: {"skill": id}, back: {"skill": id}, "PUT " + rolesAt: {"role": "architect", "model": "x y"},
	} {
		does(h.own["ann"], route, a, 401)
		does(h.grace(), route, a, 403)
	}
	if len(book.Skills()) != len(got.Skills) || skill(got, id).Name != "Accounts" {
		t.Fatal("somebody else has changed it")
	}

	does(h.ada(), changes, map[string]any{"skill": id, "text": "Count three times."}, 200)
	does(h.ada(), changes, map[string]any{"skill": "tdd", "text": "x"}, 409)
	does(h.ada(), removes, map[string]any{"skill": "tdd"}, 409)
	got = does(h.ada(), removes, map[string]any{"skill": id}, 200)
	if len(got.Put) != 1 || got.Put[0].Name != "Accounts" || got.Put[0].By != "Ada" || slices.Contains(got.one(t, "qa-engineer").Skills, id) {
		t.Errorf("gone are %+v", got.Put)
	}
	if got = does(h.ada(), back, map[string]any{"skill": id}, 200); len(got.Put) != 0 || !slices.Contains(got.one(t, "qa-engineer").Skills, id) {
		t.Errorf("it is back, and gone are %+v", got.Put)
	}
	// A model that no subscription here has is refused.
	does(h.ada(), "PUT "+rolesAt, map[string]any{"role": "architect", "model": "coder nothing"}, 409)
	if is := does(h.ada(), "PUT "+rolesAt, map[string]any{"role": "architect", "model": ""}, 200).one(t, "architect"); is.Model != rules.BySize || len(is.Set) != 0 {
		t.Errorf("it thinks with %+v", is)
	}

	want := []string{
		"has brought back the skill “Accounts”",
		"has removed the skill “Accounts”",
		"has changed the skill “Accounts”: its text from “twice.” to “three times.”",
		"has made the skill “Accounts” for QA Engineer",
	}
	lines := slices.DeleteFunc(h.recordsFor(h.ada(), "?kind="+history.OfSettings), func(line string) bool { return !strings.Contains(line, "skill") })
	if len(lines) != len(want) {
		t.Fatalf("the records say\n%s", strings.Join(lines, "\n"))
	}
	for i, one := range want {
		if !strings.HasPrefix(lines[i], "I (Ada) "+one) {
			t.Errorf("the records say\n%s\nand not\n%s", lines[i], one)
		}
	}
}
