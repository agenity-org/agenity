package runtimehttp

import (
	"slices"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/connectors/connectorstest"
	"github.com/agenity-org/agenity/internal/limits"
	"github.com/agenity-org/agenity/internal/rights"
	"github.com/agenity-org/agenity/internal/rules"
)

const ofTheLake = "version: agenity.org/v1\nkind: connector\nid: lake\nname: Lake\nabout: Boats.\ngives: [{kind: tools, address: \"https://lake.example.com/mcp\"}]\n"

// Where a connector is used is said by who may change this Agenity, for one project or for all, and each sees of it what they may see.
// A project can ask again before a tool that was allowed there.
func TestWhereAConnectorIsUsed(t *testing.T) {
	h, _ := connecting(t)
	connectorstest.Brings(t, ofTheLake)
	h.keepsHistory()
	h.apart = true // Grace sees a project only where she is let in
	book, err := rules.Open(t.Context(), h.store.Rules())
	h.works("the rules", err)
	h.rt.KeepRules(book)
	h.begins("shop", "ann", "Sell starfish")
	h.begins("mill", "ben", "Grind corn")
	h.rt.StepsUntilNow(t.Context())
	h.lets("shop", h.graceID, rights.Looks)

	used := func(token string) *shownUsed {
		t.Helper()
		var all asConnectors
		answer(t, h.person, token, "GET", "/api/v1/connectors", "", 200, &all)
		return all.one(t, "lake").Used
	}
	sets := func(token, body string, code int) {
		t.Helper()
		answer(t, h.person, token, "PUT", "/api/v1/connectors/lake", body, code, nil)
	}
	if is := used(h.ada()); is == nil || is.Every || len(is.In)+is.Others+len(is.Yeses) > 0 {
		t.Errorf("a new one is used at %+v", is)
	}
	sets(h.grace(), `{"project":"shop","on":true}`, 403)
	sets(h.grace(), `{"everywhere":true,"on":true}`, 403)
	sets(h.ada(), `{"project":"nowhere","on":true}`, 404)
	sets(h.ada(), `{"everywhere":true,"project":"shop","on":true}`, 400)
	sets(h.ada(), `{"project":"shop","on":true}`, 200)
	sets(h.ada(), `{"project":"mill","on":true}`, 200)
	if is := used(h.ada()); !slices.Equal(is.In, []string{"mill", "shop"}) || is.Others != 0 {
		t.Errorf("Ada sees %+v", is)
	}
	if is := used(h.grace()); !slices.Equal(is.In, []string{"shop"}) || is.Others != 1 {
		t.Errorf("Grace sees %+v", is)
	}

	wants := func(project string, value int, says string) {
		t.Helper()
		h.works("the limit", book.ChangeLimit(t.Context(), "", project, string(limits.ToolsAsk), value, true))
		if is := used(h.ada()); is.Asks != says {
			t.Errorf("with %d in %q the page says %q, not %q", value, project, is.Asks, says)
		}
	}
	if is := used(h.ada()); is.Asks != "no" {
		t.Errorf("without anybody having said so it asks: %q", is.Asks)
	}
	wants("shop", 1, "some")
	wants("mill", 1, "yes")
	wants("shop", 0, "some")
	h.works("a yes", book.AllowTool(t.Context(), "", "shop", "lake", "rent_boat", "one"))
	if is := used(h.ada()); len(is.Yeses) != 0 {
		t.Errorf("nobody is asked there, and the page shows %+v", is.Yeses)
	}
	wants("shop", 1, "yes")
	wants("", 1, "yes")
	h.works("a yes", book.AllowTool(t.Context(), "", "mill", "lake", "rent_boat", "one"))
	if is := used(h.grace()); len(is.Yeses) != 1 || is.Yeses[0].Project != "shop" || is.Yeses[0].By != "Ada" || is.Yeses[0].Mine {
		t.Errorf("Grace sees %+v", is.Yeses)
	}
	if is := used(h.ada()); len(is.Yeses) != 2 || is.Yeses[1].By != "" || !is.Yeses[1].Mine {
		t.Errorf("Ada sees %+v", is.Yeses)
	}
	again := func(token, project string, code int) {
		t.Helper()
		answer(t, h.person, token, "POST", "/api/v1/connectors/lake/ask-again", `{"project":"`+project+`","server":"lake","tool":"rent_boat"}`, code, nil)
	}
	again(h.grace(), "shop", 403)
	again(h.grace(), "mill", 404) // she does not hear that there is one
	again(h.ada(), "shop", 200)
	again(h.ada(), "shop", 404)
	if is := used(h.ada()); len(is.Yeses) != 1 || is.Yeses[0].Project != "mill" {
		t.Errorf("after that Ada sees %+v", is.Yeses)
	}

	sets(h.ada(), `{"everywhere":true,"on":true}`, 200)
	sets(h.ada(), `{"project":"mill","on":false}`, 200)
	if is := used(h.ada()); !is.Every || !slices.Equal(is.In, []string{"shop"}) || len(is.Yeses) != 1 {
		t.Errorf("in every project: %+v", is)
	}
	sets(h.ada(), `{"everywhere":true,"on":false}`, 200)
	if is := used(h.ada()); is.Every || !slices.Equal(is.In, []string{"shop"}) || len(is.Yeses) > 0 {
		t.Errorf("in the chosen ones again, where mill is not one of them: %+v", is)
	}
	said := strings.Join(h.recordsFor(h.ada(), ""), "\n")
	for _, want := range []string{"lets shop use Lake", "wants to be asked again before shop uses rent_boat of Lake", "lets every project use Lake", "does not let every project use Lake any more"} {
		if !strings.Contains(said, want) {
			t.Errorf("the records do not say %q:\n%s", want, said)
		}
	}
	var all asConnectors
	answer(t, h.person, h.ada(), "GET", "/api/v1/connectors", "", 200, &all)
	for _, c := range all.Connectors {
		if c.ID != "lake" && c.Used != nil {
			t.Errorf("%s has no tools, and a place where it is used", c.ID)
		}
	}
}
