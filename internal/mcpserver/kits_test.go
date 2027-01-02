package mcpserver

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/agenity-org/agenity/internal/builtin"
	"github.com/agenity-org/agenity/internal/connectors"
	"github.com/agenity-org/agenity/internal/connectors/connectorstest"
	"github.com/agenity-org/agenity/internal/kits"
	"github.com/agenity-org/agenity/internal/rules"
)

// `agenity commands` in the place of an agent asks which languages its project has: also one that somebody has added, and none that was
// switched off there (docs/adr/0103).
func TestAnAgentGetsTheLanguagesOfItsProject(t *testing.T) {
	rt := newRuntime(t)
	book, err := rules.Open(t.Context(), noRows{})
	if err != nil {
		t.Fatal(err)
	}
	rt.KeepRules(book)
	connectorstest.Adds(t, connectors.Files{connectors.FileName: []byte("version: agenity.org/v1\nkind: connector\nid: lake-tongue\nname: Lake tongue\nabout: A made-up language.\n" +
		"gives:\n  - {kind: kit, part: lake, form: commands, says: Lake, projects: [lake.toml], endings: [.lk], commands: {check: {run: [lake test]}}}\n")}, nil)
	s := New(rt)
	s.SetAuthToken("the-token-of-the-person")
	base := serve(t, s)
	alice, bob := start(t, rt, "alice", "worker"), start(t, rt, "bob", "worker")
	if err := book.LetDo(t.Context(), "", "bob-team", connectors.Kit+"/lake", builtin.Nobody); err != nil {
		t.Fatal(err)
	}
	asks := func(token string, want int) (is kits.Set) {
		t.Helper()
		req, err := http.NewRequest(http.MethodPost, base+"/kits", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		said, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer said.Body.Close()
		if said.StatusCode != want {
			t.Fatalf("it answers %s", said.Status)
		}
		var all []kits.Wire
		if want == http.StatusOK {
			if err := json.NewDecoder(said.Body).Decode(&all); err != nil {
				t.Fatal(err)
			}
		}
		return kits.OfWire(all)
	}
	its := asks(alice, http.StatusOK)
	one := its.For("lake")
	if one == nil || one.Says != "Lake" || one.Commands == nil || len(one.Commands(nil)["check"].Run) != 1 {
		t.Fatalf("her project has no Lake: %+v", one)
	}
	if got := len(its.Kits); got != len(kits.All().Kits)+1 {
		t.Errorf("it has %d, and %d come with Agenity", got, len(kits.All().Kits))
	}
	if asks(bob, http.StatusOK).For("lake") != nil {
		t.Error("it is off in his project, and he gets it")
	}
	asks("the-token-of-the-person", http.StatusUnauthorized)
}
