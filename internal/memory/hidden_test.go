package memory_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"math/rand/v2"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/memory"
)

var clock = regexp.MustCompile(`\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d[^"]*`)

// answers are those to everything that a reader can ask.
func answers(t *testing.T, k *memory.Keeper, who memory.Reader, words, ids, ends []string) map[string]string {
	t.Helper()
	out := map[string]string{}
	keep := func(name string, a any, err error) {
		var b bytes.Buffer
		e := json.NewEncoder(&b)
		e.SetEscapeHTML(false)
		if err := e.Encode([]any{a, fmt.Sprint(err)}); err != nil {
			t.Fatal(err)
		}
		out[name] = clock.ReplaceAllString(b.String(), "T")
	}
	for _, q := range words {
		a, err := k.Search(t.Context(), who, memory.Question{Words: q, Limit: 20})
		if a != nil {
			a.Silent = nil
		}
		keep("search "+q, a, err)
	}
	for _, id := range ids {
		o, err := k.Open(t.Context(), who, id)
		keep("open "+id, o, err)
		r, err := k.Related(t.Context(), who, id, nil, 50)
		keep("related "+id, r, err)
		for _, to := range ends {
			for _, through := range []string{"", memory.Company} {
				j, err := k.Ways(t.Context(), who, memory.Far{From: id, To: to, Through: through, Limit: 50})
				if j != nil {
					j.Silent = nil
				}
				keep("ways "+id+" to "+to+" through "+through, j, err)
			}
		}
	}
	l, err := k.Library(t.Context(), who)
	keep("library", l, err)
	return out
}

// Whatever lies in documents that somebody may not open, and whyever: each of their answers is letter for letter what it is without
// those documents. With NEO4J_URI and AGENITY_TEST_POSTGRES the other stores are asked too.
func TestHiddenDocumentsChangeNothing(t *testing.T) {
	luck := rand.New(rand.NewPCG(11, 12))
	companies := []string{"Miller Grains Ltd.", "Polar Storage B.V.", "Harbour Foods GmbH", "Zephyr Holdings Ltd.", "Quince Capital PLC"}
	titles := []string{"Supply Agreement", "Food Safety Policy", "Fire Protection Rules", "Parking Rules", "Hygiene Audit Protocol", "Lease of the cold store", "Secret Merger Plan"}
	one := func(all []string) string { return all[luck.IntN(len(all))] }
	sentence := func() string {
		return [...]string{
			"The mill belongs to " + one(companies),
			"Clause 1 of the " + one(titles) + " is replaced by the following: “1 The flour comes each Friday.”",
			"What was found stands in the " + one(titles) + ".",
			"It follows " + one([]string{"Regulation (EC) No 852/2004", "Regulation (EU) 2016/679"}) + ".",
			"This is an amendment to Contract No. C-2027-04 between " + one(companies) + " and " + one(companies) + ".",
			"“Customer” means " + one(companies) + ".",
			"The flour comes each Monday.",
			"Doors stay shut, and nobody parks at the ramp. See docs/rules/fire.md and docs/list.md.",
		}[luck.IntN(8)]
	}
	words := []string{"Who delivers the flour?", "Miller Grains Ltd.", "Zephyr Holdings", "What does clause 1 of the Supply Agreement say?", "Contract No. C-2027-04", "Secret Merger Plan", "doors shut", "Was kostet das Mehl?", "Customer"}
	ids := []string{"file:docs/contracts/supply.docx", "file:docs/rules/fire.md", "Miller Grains Ltd.", "Zephyr Holdings Ltd.", "Supply Agreement", "Hygiene Audit Protocol", "name:eu%202016/679", "document:m/d/1"}
	ends := []string{memory.Rule, memory.Company, memory.Law, "Zephyr Holdings Ltd."}
	omar, nobody, both := memory.Reader{Project: memory.Shop, Person: "omar"}, memory.Reader{Project: memory.Shop}, memory.Reader{Project: memory.Shop, Person: "mira omar"}

	for round := range 3 {
		store, r, rights := memory.AStore(t), memory.NewRepo(t), memory.NewRights()
		all := memory.TheSuppliers(t)
		if round%2 == 0 {
			delete(all, "docs/audits/protocol.pdf")
		}
		r.Commit("docs: all", all)
		k := memory.KeeperWith(store, r)
		if os.Getenv("NEO4J_URI") != "" {
			neo := aNeo4j(t)
			k = k.WithWays(neo)
			defer func() { _ = neo.Drop(context.Background(), k.Index()) }()
		}
		if os.Getenv("AGENITY_TEST_POSTGRES") != "" {
			k = k.WithMeaning(aPgvector(t), memory.FewWords)
		} else {
			k = k.WithMeaning(memory.NewInMemory(), memory.FewWords)
		}
		k.Behind(rights)
		k.MustRead(t, memory.Shop)
		k.FillNow(t)
		before := map[memory.Reader]map[string]string{}
		for _, who := range []memory.Reader{omar, nobody, both} {
			before[who] = answers(t, k, who, words, ids, ends)
		}
		same := func(when string) {
			t.Helper()
			k.FillNow(t)
			for who, was := range before {
				now, others := answers(t, k, who, words, ids, ends), 0
				for _, name := range slices.Sorted(maps.Keys(was)) {
					if was[name] != now[name] {
						if others++; others < 3 {
							t.Errorf("round %d, %s, %+v, %s.\nwithout them: %.900s\nwith them:    %.900s", round, when, who, name, was[name], now[name])
						}
					}
				}
			}
		}
		var names []string
		bring := func(readers ...string) {
			var some []memory.Elsewhere
			for i := range 6 + luck.IntN(6) {
				text := "# " + one(titles) + "\n\n"
				for range 1 + luck.IntN(5) {
					text += sentence() + "\n\n"
				}
				some = append(some, memory.Elsewhere{Name: fmt.Sprintf("m/d/%d", i), File: fmt.Sprintf("%s %d.md", one(titles), i), Content: []byte(text), Readers: readers})
				names = append(names, some[i].Name)
			}
			k.Brings(t, some...)
		}
		bring("mira")
		same("only mira has them")
		bring("mira", "omar")
		for _, name := range names {
			rights.Close(name, "omar")
		}
		same("they were closed where they lie")
		if err := k.TakeAway(t.Context(), memory.Shop, names...); err != nil {
			t.Fatal(err)
		}
		same("they are gone")
	}
}

// A name that everybody's texts have is there, however many documents say it that this reader may not open any more.
func TestANameThatManyHiddenDocumentsSay(t *testing.T) {
	r, rights := memory.NewRepo(t), memory.NewRights()
	r.Commit("docs: a", map[string]string{"docs/list.md": "# Suppliers\n\nThe flour comes from Miller Grains Ltd. in the harbour.\n"})
	k := memory.KeeperWith(memory.AStore(t), r)
	k.Behind(rights)
	k.MustRead(t, memory.Shop)
	omar := memory.Reader{Project: memory.Shop, Person: "omar"}
	asks := func(when, quote string) {
		t.Helper()
		j, err := k.Ways(t.Context(), omar, memory.Far{From: "Miller Grains Ltd.", To: memory.Text})
		if err != nil || len(j.Ways) != 1 {
			t.Errorf("%s: %+v, %v", when, j, err)
		}
		o, err := k.Related(t.Context(), omar, "Miller Grains Ltd.", nil, 10)
		if b, _ := json.Marshal(o); err != nil || !strings.Contains(string(b), quote) || strings.Contains(string(b), "m/d/") {
			t.Errorf("%s: %s, %v", when, b, err)
		}
	}
	asks("without them", "The flour comes from Miller Grains Ltd.")
	var all []memory.Elsewhere
	for i := range 230 { // more than one question of theirs can be about
		name := fmt.Sprintf("m/d/%d", i)
		rights.Close(name, "omar")
		all = append(all, memory.Elsewhere{Name: name, File: name[4:] + ".md", Content: []byte(fmt.Sprintf("# Order %d\n\nWe pay Miller Grains Ltd. on day %d.\n", i, i)), Readers: []string{"mira", "omar"}})
	}
	k.Brings(t, all...)
	asks("with them", "The flour comes from Miller Grains Ltd.")
}
