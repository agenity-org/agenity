package runtimehttp

import (
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/connectors/connectorstest"
	"github.com/agenity-org/agenity/internal/rights"
	"github.com/agenity-org/agenity/internal/rules"
)

// The records name no project that whoever reads them does not see.
func TestTheRecordsNameNoProjectThatSheDoesNotSee(t *testing.T) {
	h, _ := connecting(t)
	connectorstest.Brings(t, ofTheLake)
	h.keepsHistory()
	h.apart = true
	book, err := rules.Open(t.Context(), h.store.Rules())
	h.works("the rules", err)
	h.rt.KeepRules(book)
	h.begins("shop", "ann", "Sell starfish")
	h.begins("mill", "ben", "Grind corn")
	h.rt.StepsUntilNow(t.Context())
	h.lets("shop", h.graceID, rights.Looks)
	answer(t, h.person, h.ada(), "PUT", "/api/v1/connectors/lake", `{"project":"mill","on":true}`, 200, nil)
	h.works("a yes", book.AllowTool(t.Context(), "", "mill", "lake", "rent_boat", "one"))
	answer(t, h.person, h.ada(), "POST", "/api/v1/connectors/lake/ask-again", `{"project":"mill","server":"lake","tool":"rent_boat"}`, 200, nil)
	for _, query := range []string{"", "?project=shop"} {
		said := strings.Join(h.recordsFor(h.grace(), query), "\n")
		if strings.Contains(said, "mill") {
			t.Errorf("Grace does not see mill, and reads: %s", said)
		}
	}
}
