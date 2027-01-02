package sources_test

import (
	"fmt"
	"net/url"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/memory"
	"github.com/agenity-org/agenity/internal/sources"
	"github.com/agenity-org/agenity/internal/sources/sourcestest"
)

// The connector of a place can be switched off (docs/adr/0097). Then nothing goes there and nobody finds what was read, also who began to sign
// in before; and switched on again everything is as it was, and is not read a second time.
func TestAPlaceThatIsSwitchedOff(t *testing.T) {
	h := newHouse(t)
	h.connects("mira", sources.Want{})
	h.chooses("mira", "d", "work")
	id := h.view("mira").ID
	if !h.finds("mira", "flour") {
		t.Fatal("nothing was read")
	}
	address, key, err := h.Browser(t.Context(), "omar", sources.Want{Kind: sourcestest.Name}, back)
	h.must(err)

	h.off = map[bool]bool{false: true}
	before := map[string]int{}
	asked := []string{"token", "delta", "content", "batch"}
	for _, what := range asked {
		before[what] = h.at.Count(what)
	}
	if v := h.view("mira"); v.State != sources.Off || v.At != "Cabinet" || v.Places[0].Files != 2 {
		t.Errorf("she reads %+v", v)
	}
	if h.finds("mira", "flour") {
		t.Error("it is found")
	}
	a, err := h.memory.Search(t.Context(), memory.Reader{Project: shop, Person: "mira"}, memory.Question{Words: "flour"})
	h.must(err)
	if !strings.Contains(fmt.Sprint(a.Silent), "Cabinet is switched off") {
		t.Errorf("the answer does not say that something was left out: %v", a.Silent)
	}
	if _, err := h.memory.Open(t.Context(), memory.Reader{Project: shop, Person: "mira"}, "document:"+sourcestest.Name+"/d/1"); err == nil {
		t.Error("it opens")
	}
	if err := h.Round(t.Context(), id); sources.StateOf(err) != sources.Off {
		t.Errorf("a round: %v", err)
	}
	if _, err := h.Folders(t.Context(), "mira", id, "d", ""); sources.StateOf(err) != sources.Off {
		t.Errorf("her folders: %v", err)
	}
	if _, _, err := h.Browser(t.Context(), "omar", sources.Want{Kind: sourcestest.Name}, back); sources.StateOf(err) != sources.Off {
		t.Errorf("a sign-in begins: %v", err)
	}
	if _, err := h.WithCode(t.Context(), "omar", sources.Want{Kind: sourcestest.Name}); sources.StateOf(err) != sources.Off {
		t.Errorf("one with a code begins: %v", err)
	}
	for _, what := range asked {
		if n := h.at.Count(what) - before[what]; n != 0 {
			t.Errorf("the place was asked for %s %d times", what, n)
		}
	}
	at, err := h.at.Signs(address, "omar") // begun before
	h.must(err)
	u, err := url.Parse(at)
	h.must(err)
	if how, _ := h.Back(t.Context(), key, came(u.Query())); how != sources.Off {
		t.Errorf("one that was begun before ends with %q", how)
	}
	if h.view("omar").ID != "" || len(h.vault.List()) != 1 {
		t.Error("and something of it was kept")
	}

	h.off = nil
	content := h.at.Count("content")
	if v := h.view("mira"); v.State != "" || !h.finds("mira", "flour") {
		t.Errorf("switched on again: %+v", v)
	}
	h.round("mira")
	if h.at.Count("content") != content {
		t.Error("it is read once more")
	}

	h.off = map[bool]bool{false: true}
	if _, err := h.Disconnect(t.Context(), "mira", id); err != nil || len(h.vault.List()) != 0 {
		t.Errorf("who wants it away need not switch it on for that: %v", err)
	}
}

// A release can come without a place that somebody has connected. What is theirs stays, says that it is off, and can be taken away.
func TestAPlaceThatIsNotThereAnyMore(t *testing.T) {
	h := newHouse(t)
	h.connects("mira", sources.Want{})
	h.chooses("mira", "d", "work")
	id := h.view("mira").ID
	h.without = true
	h.starts()
	h.must(h.Settles(t.Context()))
	if v := h.view("mira"); v.ID != id || v.State != sources.Off || len(v.Places) != 1 {
		t.Errorf("she reads %+v", v)
	}
	if err := h.Round(t.Context(), id); sources.StateOf(err) != sources.Off {
		t.Errorf("a round: %v", err)
	}
	if h.finds("mira", "flour") {
		t.Error("it is found")
	}
	if _, err := h.Folders(t.Context(), "mira", id, "d", ""); sources.StateOf(err) != sources.Off {
		t.Errorf("her folders: %v", err)
	}
	if err := h.Look(t.Context(), "mira", id); err != nil {
		t.Errorf("she asks for it: %v", err)
	}
	if _, _, err := h.Browser(t.Context(), "mira", sources.Want{Kind: sourcestest.Name}, back); sources.StateOf(err) != sources.Off {
		t.Errorf("a sign-in begins: %v", err)
	}
	gone, err := h.Disconnect(t.Context(), "mira", id)
	if err != nil || gone.Documents != 2 || len(h.vault.List()) != 0 || h.view("mira").ID != "" {
		t.Errorf("taken away: %+v, %v", gone, err)
	}
}
