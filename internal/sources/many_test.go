package sources_test

import (
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/sources"
)

// Fifty thousand files, of which the names are read first and the texts after them. It takes minutes, so it runs only when it is asked for:
// AGENITY_MANY=50000 go test -run Fifty ./internal/sources/
func TestFiftyThousandFiles(t *testing.T) {
	n := 0
	if _, err := fmt.Sscan(os.Getenv("AGENITY_MANY"), &n); err != nil {
		t.Skip("AGENITY_MANY is not set")
	}
	h := newHouse(t)
	h.at.Page = 500
	for i := range n {
		h.at.Put("d", fmt.Sprintf("n%05d", i), "deep", fmt.Sprintf("report %d.md", i), fmt.Sprintf("# Report %d\n\nThe jasmine number%d is in bloom.\n", i, i))
	}
	h.connects("mira", sources.Want{})
	begins := time.Now()
	h.chooses("mira", "d", "work")
	t.Logf("%d files after %s", h.view("mira").Places[0].Files, time.Since(begins).Round(time.Millisecond))
	took := func(what string, do func()) {
		begins := time.Now()
		do()
		t.Logf("%s: %s", what, time.Since(begins).Round(time.Millisecond))
	}
	took("a round without a change", func() { h.round("mira") })
	h.at.Put("d", "n00007", "deep", "report 7.md", "# Report 7\n\nThe gardenia.\n")
	took("a round with one change", func() { h.round("mira") })
	h.now = h.now.Add(25 * time.Hour)
	took("a complete round", func() { h.round("mira") })
	took("a question", func() {
		if !h.finds("mira", "gardenia") {
			t.Error("the one that was changed is not found")
		}
	})
	took("a question for a word that all have", func() {
		if !h.finds("mira", "jasmine") {
			t.Error("nothing is found")
		}
	})
	if got := h.at.Count("content"); got != n+3 {
		t.Errorf("%d fetched for %d files", got, n+2)
	}
}
