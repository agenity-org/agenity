package runtimehttp

import (
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/connectors"
	"github.com/agenity-org/agenity/internal/connectors/connectorstest"
	"github.com/agenity-org/agenity/internal/rules"
)

// A made-up connector knows a language of which no line of Agenity speaks. It is there as soon as it is added, it is switched off for one project
// and on for another, and what was chosen for it ends with it (docs/adr/0103).
func TestALanguageIsChosen(t *testing.T) {
	h := theirSteps(t)
	book, err := rules.Open(t.Context(), h.store.Rules())
	h.works("the rules", err)
	h.rt.KeepRules(book)
	connectorstest.Adds(t, connectors.Files{connectors.FileName: []byte(`version: agenity.org/v1
kind: connector
id: dale
name: Dale
about: A made-up language.
gives:
  - {kind: kit, part: dalish, form: commands, says: Dalish, projects: [dale.toml], endings: [.dl], commands: {check: {run: [dale test]}}}
`)}, nil)
	const mill = "https://git.example.org/ada/mill"
	has := func(shop, others bool) {
		t.Helper()
		for repo, want := range map[string]bool{stepRepo: shop, mill: others} {
			if got := h.rt.KitsAt(repo).For("dalish") != nil; got != want {
				t.Errorf("%s has the language: %v", repo, got)
			}
		}
	}
	gives := func(part, project, by string, code int) {
		t.Helper()
		answer(t, h.person, h.ada(), "PUT", "/api/v1/connectors/jobs/kit", `{"part":"`+part+`","project":"`+project+`","by":"`+by+`"}`, code, nil)
	}
	type part struct {
		ID, Name string
		Now      map[string]string
	}
	named := func(id string) (one part, there bool) {
		t.Helper()
		var is struct {
			Jobs []struct {
				ID    string
				Parts []part
			}
		}
		answer(t, h.person, h.ada(), "GET", "/api/v1/connectors", "", 200, &is)
		for _, job := range is.Jobs {
			for _, one := range job.Parts {
				if job.ID == connectors.Kit && one.ID == id {
					return one, true
				}
			}
		}
		return one, false
	}
	works := func(want string) {
		t.Helper()
		if said := answer(t, h.person, h.ada(), "GET", "/api/v1/connectors/dale/uses", "", 200, nil).Body.String(); !strings.Contains(said, want) {
			t.Errorf("before it goes a person reads %s, want %s", said, want)
		}
	}

	has(true, true)
	if one, _ := named("dalish"); one.Name != "Dalish" || one.Now[""] != "dale" {
		t.Errorf("the page hears %+v", one)
	}
	gives("dalish", "shop", "nobody", 200)
	has(false, true)
	if one, _ := named("dalish"); one.Now["shop"] != "nobody" || one.Now[""] != "dale" {
		t.Errorf("off for the shop: %+v", one)
	}
	gives("dalish", "", "nobody", 200)
	gives("dalish", "shop", "dale", 200)
	has(true, false)
	works(`"what":"The building and testing of Dalish"`)
	gives("dalish", "shop", "moor", 404)
	gives("danish", "", "dale", 404)

	answer(t, h.person, h.ada(), "DELETE", "/api/v1/connectors/dale", "", 200, nil)
	has(false, false)
	if left := h.rt.Rules().Chosen("kit/dalish"); len(left) > 0 {
		t.Errorf("it is gone, and %v is still chosen", left)
	}
	if one, there := named("dalish"); there {
		t.Errorf("the page still has %+v", one)
	}
}
