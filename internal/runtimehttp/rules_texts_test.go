package runtimehttp

import (
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/limits"
	"github.com/agenity-org/agenity/internal/texts"
)

func (l theTexts) one(t *testing.T, id texts.ID) textSays {
	t.Helper()
	for _, one := range l.Texts {
		if one.ID == id {
			return one
		}
	}
	t.Fatalf("there is no text %s", id)
	return textSays{}
}

// A person writes the texts that agents read, and never an agent. What they write holds from the next ticket on, goes back, and stands in
// the records.
func TestAPersonChangesTheTexts(t *testing.T) {
	h, book := shopRules(t)
	const changes, back = "PUT " + textsAt, "POST " + textsAt + "/back"
	sees := func(token, project string) (is theTexts) {
		t.Helper()
		answer(t, h.person, token, "GET", textsAt+"?project="+project, "", 200, &is)
		return is
	}
	does := func(route string, a map[string]any) (got theTexts) {
		t.Helper()
		h.does(h.ada(), route, a, 200, &got)
		return got
	}

	hers, graces := sees(h.ada(), ""), sees(h.grace(), "shop")
	lead := hers.one(t, texts.Lead)
	if lead.Is != texts.Lead.Shipped() || lead.Set != nil || lead.Most != 12000 || len(lead.Limits) != 5 || lead.Limits[2].ID != limits.RedChecks || lead.Limits[2].Is != "3" || !hers.May || graces.May || hers.Changed != 0 {
		t.Errorf("Ada sees %+v (may %v), and Grace may %v", lead, hers.May, graces.May)
	}
	if one := graces.one(t, texts.Project); one.Is != "" || !strings.Contains(one.Now, "ann") || strings.Contains(one.Now, "Materialized") {
		t.Errorf("the agents of the shop read %q", one.Now)
	}

	// An agent reads none and changes none, with its own credential. Nor does somebody who only looks change one.
	for _, agent := range []string{"ann", "eve"} {
		answer(t, h.person, h.own[agent], "GET", textsAt, "", 401, nil)
	}
	for route, a := range map[string]map[string]any{changes: {"text": "builder", "body": "Build {number}."}, back: {"text": "builder"}} {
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

	got := does(changes, map[string]any{"text": "builder", "body": "Build {number} for {red-checks}.\n"})
	if one := got.one(t, texts.Builder); one.Is != "Build {number} for {red-checks}." || one.Set == nil || one.Set.Base != texts.Builder.Shipped() || one.Set.By != "Ada" || len(one.Limits) != 1 {
		t.Errorf("for all it is %+v", one)
	}
	if one := sees(h.grace(), "shop").one(t, texts.Builder); one.Set != nil || one.Above == nil || one.Above.By != "Ada" {
		t.Errorf("in the shop it is %+v", one)
	}
	if got := h.rt.TextFor("shop", texts.Builder, map[string]string{"number": "7"}); got != "Build 7 for 3 times." && got != "Build 7 for 3." {
		t.Errorf("whoever builds reads %q", got)
	}
	var no struct{ Error string }
	h.does(h.ada(), changes, map[string]any{"text": "builder", "body": "Build it."}, 409, &no)
	if !strings.Contains(no.Error, "{number}") {
		t.Errorf("without the number: %q", no.Error)
	}
	h.does(h.ada(), changes, map[string]any{"text": "project", "body": "Be kind."}, 409, nil) // of no project

	// The text of a project lies in a file that its agents read, and it follows, also from its older address.
	file := func(want string) {
		t.Helper()
		if _, is, err := h.rt.TeamText("shop"); err != nil || !strings.Contains(is, want) {
			t.Errorf("the agents of the shop read %q, %v, and not %q", is, err, want)
		}
	}
	does(changes, map[string]any{"project": "shop", "text": "project", "body": "Be kind."})
	file("Be kind.")
	h.does(h.ada(), "PUT /api/v1/teams/shop/canon", map[string]any{"body": "Be quick."}, 200, nil)
	file("Be quick.")
	if book.Text("shop", texts.Project) != "Be quick." {
		t.Errorf("the rule says %q", book.Text("shop", texts.Project))
	}
	if got = does(back, map[string]any{"project": "shop"}); got.Changed != 0 || got.one(t, texts.Project).Now == "" {
		t.Errorf("all went back in the shop: %+v", got.one(t, texts.Project))
	}
	file("ann")
	does(back, map[string]any{"text": "builder"})

	h.says("has set back the text “For a builder” in all projects|has set back all texts in shop to what they were|has changed what all agents of shop are told|" +
		"has changed the text “For one project” in shop|has changed the text “For a builder” in all projects")
}
