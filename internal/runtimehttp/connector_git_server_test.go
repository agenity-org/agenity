package runtimehttp

import (
	"slices"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/builtin"
	"github.com/agenity-org/agenity/internal/connectors"
	"github.com/agenity-org/agenity/internal/gitserver"
	"github.com/agenity-org/agenity/internal/rules"
	"github.com/agenity-org/agenity/internal/runtime"
)

// Who may change this Agenity chooses which Git server runs beside it, or that none does, for every project at once (docs/adr/0106).
func TestWhoIsTheBuiltInGitServer(t *testing.T) {
	h, _ := connecting(t)
	h.keepsHistory()
	h.begins("shop", "ann", "Sell starfish")
	book, err := rules.Open(t.Context(), h.store.Rules())
	h.works("the rules", err)
	h.rt.KeepRules(book)
	all := gitserver.Begin(gitserver.In{})
	if len(all) == 0 {
		t.Skip("this image has none")
	}
	one := all[0]

	is := func() (is runtime.StartsHere) {
		t.Helper()
		answer(t, h.person, h.ada(), "GET", "/api/v1/connectors/jobs/git-server", "", 200, &is)
		return is
	}
	sets := func(token, body string, code int) {
		t.Helper()
		answer(t, h.person, token, "PUT", "/api/v1/connectors/jobs/git-server", body, code, nil)
	}
	first := is()
	if first.Chosen != "" || len(first.Can) != len(all) || !slices.ContainsFunc(first.Can, func(c runtime.CouldStart) bool { return c.ID == one.ID && c.Name == one.Name }) {
		t.Fatalf("before anybody has chosen: %+v", first)
	}
	sets(h.grace(), `{"by":"nobody"}`, 403)
	sets(h.ada(), `{"by":"nobody","project":"shop"}`, 422)
	sets(h.ada(), `{"by":"nothing-like-it"}`, 404)
	for _, it := range connectors.Here.All() {
		if !gitserver.Has(it.ID) { // a Git service, maybe, and nothing that runs beside Agenity
			sets(h.ada(), `{"by":"`+it.ID+`"}`, 404)
			break
		}
	}
	if now := is().Chosen; now != "" {
		t.Errorf("what was refused is chosen: %q", now)
	}

	for by, says := range map[string]string{one.ID: "has given the built-in Git server to " + one.Name, builtin.Nobody: "the built-in Git server"} {
		sets(h.ada(), `{"by":"`+by+`"}`, 200)
		if now := is().Chosen; now != by {
			t.Errorf("chosen is %q", now)
		}
		if said := strings.Join(h.recordsFor(h.ada(), ""), "\n"); !strings.Contains(said, says) {
			t.Errorf("the record says:\n%s", said)
		}
	}
	sets(h.ada(), `{"by":""}`, 200)
	if now := is().Chosen; now != "" {
		t.Errorf("after the choice was taken back it is %q", now)
	}
}
