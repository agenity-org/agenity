package memory

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/pdf/pdftest"
	"github.com/agenity-org/agenity/internal/persistence"
)

// pagesOf is a PDF with one page for each of these texts.
func pagesOf(title string, pages ...string) string {
	var all []pdftest.Page
	for i, text := range pages {
		content := ""
		if i == 0 {
			content = pdftest.Text(72, 60, 24, title)
		}
		for n, line := range strings.Split(text, "\n") {
			content += pdftest.Text(72, 130+float64(n)*30, 12, line)
		}
		all = append(all, pdftest.Page{Content: content})
	}
	return string(pdftest.File(title, nil, all...))
}

// theSuppliers are a contract, and what is known of the two suppliers in it. No text says that a rule touches the contract.
func theSuppliers(t testing.TB) map[string]string {
	return map[string]string{
		"docs/contracts/supply.docx": string(wordFile(t,
			para("Title", "Supply Agreement"),
			para("", "Contract No. C-2027-04"),
			para("", "between Harbour Foods GmbH (the “Customer”), Miller Grains Ltd. and Polar Storage B.V."),
			para("Heading1", "Delivery"),
			para("", "The flour comes each Monday."))),
		"docs/audits/inspection.pdf": pagesOf("Inspection of the mill", "This was looked at on 3 November 2026.", "The mill belongs to Miller Grains Ltd.", "What was found stands in the Hygiene Audit Protocol."),
		"docs/audits/protocol.pdf":   pagesOf("Hygiene Audit Protocol", "Two inspectors were there.", "Point 4 of the Food Safety Policy was not met."),
		"docs/rules/food.docx":       string(wordFile(t, para("Title", "Food Safety Policy"), para("Heading1", "Law"), para("", "It follows Regulation (EC) No 852/2004."))),
		"docs/storage/lease.docx":    string(wordFile(t, para("Title", "Lease of the cold store"), para("Heading1", "Fire"), para("", "Polar Storage B.V. keeps to the Fire Protection Rules."))),
		"docs/rules/fire.md":         "# Fire Protection Rules\n\nDoors stay shut.\n",
		"docs/rules/parking.md":      "# Parking Rules\n\nNobody parks at the ramp.\n",
		"docs/list.md":               "# Customers of the harbour\n\nHarbour Foods GmbH is one of them.\n",
	}
}

func lineOfWay(w Way) string {
	is := w.To.Title
	if w.Through != nil {
		is += ", through " + w.Through.Title
	}
	for _, l := range w.Steps {
		is += "\n  " + lineOfAll(l)
		if l.Page > 0 {
			is += fmt.Sprintf(" (page %d)", l.Page)
		}
		is += ": " + l.Quote
	}
	return is
}

func (k *Keeper) far(t testing.TB, who Reader, q Far) []string {
	t.Helper()
	j, err := k.Ways(t.Context(), who, q)
	if err != nil {
		t.Fatalf("%+v: %v", q, err)
	}
	var all []string
	for _, w := range j.Ways {
		all = append(all, lineOfWay(w))
	}
	return all
}

func sameWays(t testing.TB, what string, is, want []string) {
	t.Helper()
	if !slices.Equal(is, want) {
		t.Errorf("%s:\n%s\nwant\n%s", what, strings.Join(is, "\n"), strings.Join(want, "\n"))
	}
}

func TestWaysOverFourSteps(t *testing.T) {
	inBoth(t, func(t *testing.T, store persistence.Store) {
		r := newRepo(t)
		r.commit("docs: all of it", theSuppliers(t))
		k := keeper(store, map[string]*repo{shop: r})
		k.mustRead(t, shop)
		who := Reader{Project: shop}
		fire := `Fire Protection Rules, through Polar Storage B.V.
  supply.docx#p_1-p_3 names “Polar Storage B.V.”: between Harbour Foods GmbH (the “Customer”), Miller Grains Ltd. and Polar Storage B.V.
  lease.docx#p_2-p_3 names “Polar Storage B.V.”: Polar Storage B.V. keeps to the Fire Protection Rules.
  lease.docx#p_2-p_3 refers fire.md: Polar Storage B.V. keeps to the Fire Protection Rules.`
		food := `Food Safety Policy, through Miller Grains Ltd.
  supply.docx#p_1-p_3 names “Miller Grains Ltd.”: between Harbour Foods GmbH (the “Customer”), Miller Grains Ltd. and Polar Storage B.V.
  inspection.pdf#p_1-p_4 names “Miller Grains Ltd.” (page 2): The mill belongs to Miller Grains Ltd.
  inspection.pdf#p_1-p_4 refers protocol.pdf (page 3): What was found stands in the Hygiene Audit Protocol.
  protocol.pdf#p_1-p_3 refers food.docx (page 2): Point 4 of the Food Safety Policy was not met.`
		law := `Regulation (EC) No 852/2004, through Miller Grains Ltd.` + food[strings.Index(food, "\n"):] + `
  food.docx#p_2-p_3 refers “Regulation (EC) No 852/2004” (not here): It follows Regulation (EC) No 852/2004.`

		sameWays(t, "which rules touch the contract, through which suppliers", k.far(t, who, Far{From: "file:docs/contracts/supply.docx", To: Rule, Through: Company}), []string{fire, food})
		sameWays(t, "by its number", k.far(t, who, Far{From: "name:no.%20c-2027-04", To: Rule, Through: Company}), []string{fire, food})
		sameWays(t, "one step more", k.far(t, who, Far{From: "file:docs/contracts/supply.docx", To: Rule, Through: Company, Steps: 5}), []string{fire, food, law})
		sameWays(t, "only laws", k.far(t, who, Far{From: "file:docs/contracts/supply.docx", To: Law, Steps: 6}), []string{strings.Replace(law, ", through Miller Grains Ltd.", "", 1)})
		sameWays(t, "through one supplier", k.far(t, who, Far{From: "file:docs/contracts/supply.docx", To: Rule, Through: "Miller Grains Ltd."}), []string{food})
		sameWays(t, "fewer steps", k.far(t, who, Far{From: "file:docs/contracts/supply.docx", To: Rule, Steps: 2}), nil)
		back := k.far(t, who, Far{From: "file:docs/rules/food.docx", To: "file:docs/contracts/supply.docx"})
		if len(back) != 1 || !strings.HasPrefix(back[0], "Supply Agreement\n  protocol.pdf#p_1-p_3 refers food.docx") || strings.Count(back[0], "\n") != 4 {
			t.Errorf("the other way round: %v", back)
		}
		if _, err := k.Ways(t.Context(), who, Far{From: "file:docs/contracts/supply.docx", To: ""}); !errors.Is(err, ErrNoEnd) {
			t.Errorf("without an end: %v", err)
		}
		if _, err := k.Ways(t.Context(), who, Far{From: "file:docs/contracts/none.docx", To: Rule}); !errors.Is(err, ErrNotHere) {
			t.Errorf("from a document that is not here: %v", err)
		}

		// A second text with the title of the protocol: nobody knows which of them is meant, and none is.
		r.commit("docs: once more", map[string]string{"docs/audits/copy.md": "# Hygiene Audit Protocol\n\nNothing was found.\n"})
		k.mustRead(t, shop)
		sameWays(t, "a title of two", k.far(t, who, Far{From: "file:docs/contracts/supply.docx", To: Rule, Through: Company}), []string{fire})
	})
}

// An answer with as many ways as there can be says that there are more.
func TestAFullAnswerSaysSo(t *testing.T) {
	files := map[string]string{"docs/rules/ramp.md": "# Ramp Rules\n\nNobody parks there.\n"}
	for i := range mostWays {
		files[fmt.Sprintf("docs/notes/n%03d.md", i)] = fmt.Sprintf("# Note %d\n\nThe Ramp Rules were kept.\n", i)
	}
	r := newRepo(t)
	k := keeper(aStore(t), map[string]*repo{shop: r})
	for _, more := range []int{0, 1} {
		if more > 0 {
			files["docs/notes/last.md"] = "# The last note\n\nThe Ramp Rules were kept.\n"
		}
		r.commit("docs: notes", files)
		k.mustRead(t, shop)
		j, err := k.Ways(t.Context(), Reader{Project: shop}, Far{From: "file:docs/rules/ramp.md", To: Text, Limit: 1000})
		if err != nil || len(j.Ways) != mostWays || j.More != more {
			t.Errorf("%d ways and %d more, not %d and %d: %v", len(j.Ways), j.More, mostWays, more, err)
		}
	}
}

// What somebody may not open is no step for him, and not even its absence shows.
func TestWaysAndRights(t *testing.T) {
	r := newRepo(t)
	all := theSuppliers(t)
	protocol := all["docs/audits/protocol.pdf"]
	delete(all, "docs/audits/protocol.pdf")
	r.commit("docs: without the protocol", all)
	k, rights := keeper(aStore(t), map[string]*repo{shop: r}), &theirs{closed: map[string][]string{}}
	k.Behind(rights)
	k.mustRead(t, shop)
	q := Far{From: "file:docs/contracts/supply.docx", To: Rule, Through: Company}
	mira, omar := Reader{Project: shop, Person: "mira"}, Reader{Project: shop, Person: "omar"}
	without := k.far(t, mira, q)
	if len(without) != 1 {
		t.Fatalf("without the protocol: %v", without)
	}
	k.brings(t, Elsewhere{Name: "m/d/7", File: "protocol.pdf", Content: []byte(protocol), Readers: []string{"mira", "omar"}})
	if has := k.far(t, mira, q); len(has) != 2 || !strings.Contains(has[1], "7#p_1-p_3 refers food.docx (page 2)") {
		t.Errorf("mira has it: %v", has)
	}
	rights.closed["m/d/7"] = []string{"omar"} // since the index was filled
	sameWays(t, "omar has it no more", k.far(t, omar, q), without)
	sameWays(t, "nobody has it", k.far(t, Reader{Project: shop}, q), without)
	if has := k.far(t, mira, q); len(has) != 2 {
		t.Errorf("mira has it still: %v", has)
	}
	rights.dead = true
	j, err := k.Ways(t.Context(), mira, q)
	if err != nil || len(j.Ways) != 1 || len(j.Silent) != 1 || j.Silent[0].Source != Documents {
		t.Errorf("the source does not answer: %s, %v", asJSON(t, j), err)
	}
}

// A store that a person writes about, in the memory of this test.
type standIn struct {
	sync.Mutex
	made   string
	upTo   map[string]int64
	has    map[string]map[string]Held // index, then address
	dead   bool
	asked  int
	warm   func() error
	trails func(Walk) []Trail
}

func (s *standIn) Name() string { return "The other store" }
func (s *standIn) Made() string { return s.made }
func (s *standIn) Far() int     { return usualSteps }

func (s *standIn) answers() error {
	if s.dead {
		return errors.New("connection refused")
	}
	return nil
}

func (s *standIn) Begin(_ context.Context, index string) (int64, error) {
	s.Lock()
	defer s.Unlock()
	if s.has[index] == nil {
		s.has[index] = map[string]Held{}
	}
	return s.upTo[index], s.answers()
}

func (s *standIn) Take(_ context.Context, index string, upTo int64, put, gone []Held) error {
	s.Lock()
	defer s.Unlock()
	if s.dead {
		return s.answers()
	}
	for _, h := range put {
		s.has[index][h.Address] = h
	}
	for _, h := range gone {
		delete(s.has[index], h.Address)
	}
	s.upTo[index] = upTo
	return nil
}

func (s *standIn) Drop(_ context.Context, index string) error {
	s.Lock()
	defer s.Unlock()
	delete(s.has, index)
	delete(s.upTo, index)
	return s.answers()
}

func (s *standIn) Ways(_ context.Context, w Walk) ([]Trail, error) {
	s.Lock()
	defer s.Unlock()
	s.asked++
	return s.trails(w), s.answers()
}

func (s *standIn) Warm(context.Context) error {
	if s.warm == nil {
		return nil
	}
	return s.warm()
}

func (s *standIn) holds() (addresses []string) {
	s.Lock()
	defer s.Unlock()
	for _, all := range s.has {
		addresses = append(addresses, slices.Sorted(maps.Keys(all))...)
	}
	return addresses
}

func TestAnotherStoreIsFilledAndAsked(t *testing.T) {
	inBoth(t, func(t *testing.T, store persistence.Store) {
		r := newRepo(t)
		r.commit("docs: all of it", theSuppliers(t))
		first := keeper(store, map[string]*repo{shop: r})
		first.mustRead(t, shop)
		o := &standIn{made: "1", upTo: map[string]int64{}, has: map[string]map[string]Held{}}
		opt := first.o
		opt.Ways = o
		k := New(opt)
		k.mustRead(t, shop)
		o.trails = func(w Walk) []Trail {
			trails, err := own{store.Memory(), func(address string) Project { is, _, _ := k.of(address).now(); return is }}.Ways(context.Background(), w)
			if err != nil {
				t.Error(err)
			}
			return trails
		}
		q := Far{From: "file:docs/contracts/supply.docx", To: Rule, Through: Company}
		who := Reader{Project: shop}
		want := first.far(t, who, q)
		ask := func(by, silent string) {
			t.Helper()
			j, err := k.Ways(t.Context(), who, q)
			if err != nil {
				t.Fatal(err)
			}
			var is []string
			for _, w := range j.Ways {
				is = append(is, lineOfWay(w))
			}
			said := ""
			for _, s := range j.Silent {
				said += s.Why
			}
			sameWays(t, "the ways", is, want)
			if j.By != by || said != silent {
				t.Errorf("asked by %q, says %q; want %q, %q", j.By, said, by, silent)
			}
		}
		fill := func() {
			t.Helper()
			for again := true; ; again = false {
				waits, err := k.fill(t.Context(), k.ways, "me", again)
				if err != nil {
					t.Fatal(err)
				}
				if waits == 0 {
					return
				}
			}
		}
		const dead = "The other store does not answer. Agenity's own database is used instead."
		ask(OwnStore, dead) // it has not answered yet
		fill()
		if is := k.Homes(); len(is) != 1 || is[0].State != Connected || is[0].Waits != 0 || is[0].For != Relations {
			t.Errorf("it has all: %+v", is)
		}
		ask("The other store", "")
		before := o.asked
		if further, err := k.Ways(t.Context(), who, Far{From: q.From, To: q.To, Through: q.Through, Steps: 5}); err != nil || further.By != OwnStore || len(further.Silent) != 0 || o.asked != before {
			t.Errorf("it is asked for more steps than it is good at: %v, %d times", err, o.asked-before)
		}
		here, err := store.Memory().Sources(t.Context(), setsOf(t, store), persistence.MemorySourceQuery{})
		if err != nil {
			t.Fatal(err)
		}
		if has := o.holds(); len(has) != len(here) || !slices.Contains(has, "file:docs/audits/protocol.pdf") {
			t.Errorf("it has %d, and there are %d: %v", len(has), len(here), has)
		}

		// It was away, and answers slowly until it has got ready. Nobody waits for that, and a change is no reason for it.
		warmed := 0
		o.warm = func() error { warmed++; return errors.New("connection refused") }
		k.ways.quiet()
		if _, err := k.fill(t.Context(), k.ways, "me", true); err == nil {
			t.Error("it does not get ready, and nobody hears of it")
		}
		o.warm = func() error {
			warmed++
			ask(OwnStore, "The other store is getting ready. Until then Agenity's own database is used.")
			r.commit("docs: a ramp", map[string]string{"docs/ramp.md": "# The ramp\n\nNobody parks there.\n"})
			k.mustRead(t, shop)
			return nil
		}
		if waits, err := k.fill(t.Context(), k.ways, "me", true); err != nil || waits == 0 || k.Homes()[0].State == Connected {
			t.Errorf("something has changed while it got ready: %d wait, %v, %+v", waits, err, k.Homes())
		}
		fill()
		ask("The other store", "")
		fill()
		if warmed != 2 {
			t.Errorf("it got ready %d times", warmed)
		}

		// A change that it does not have yet: the own database answers, and says nothing of it.
		r.commit("docs: no lease", map[string]string{"docs/storage/lease.docx": ""})
		k.mustRead(t, shop)
		want = want[1:]
		ask(OwnStore, "")
		fill()
		ask("The other store", "")
		if slices.Contains(o.holds(), "file:docs/storage/lease.docx") {
			t.Error("a document that is taken away is there still")
		}

		// It gives what holds no more.
		honest := o.trails
		o.trails = func(w Walk) []Trail { return []Trail{{Through: "name:x", To: "name:y", Way: []int64{1, 2, 3}}} }
		ask(OwnStore, "")
		o.trails = honest
		ask("The other store", "")

		// It dies while it is asked, and is not asked again before it was filled.
		o.dead = true
		ask(OwnStore, dead)
		asked := o.asked
		ask(OwnStore, dead)
		if o.asked != asked {
			t.Error("one that does not answer is asked again")
		}
		if _, err := k.fill(t.Context(), k.ways, "me", true); err == nil {
			t.Error("a dead store is filled")
		}
		o.dead = false
		fill()
		ask("The other store", "")

		// It comes back empty, as a new volume does: all is filled once more.
		o.upTo, o.has = map[string]int64{}, map[string]map[string]Held{}
		fill()
		ask("The other store", "")
		if here, err = store.Memory().Sources(t.Context(), setsOf(t, store), persistence.MemorySourceQuery{}); err != nil || len(o.holds()) != len(here) {
			t.Errorf("filled anew it has %d of %d, %v", len(o.holds()), len(here), err)
		}
		// It keeps them in another way: the old index goes.
		o.made = "2"
		fill()
		ask("The other store", "")
		if len(o.has) != 1 {
			t.Errorf("the old index is there still: %d", len(o.has))
		}
	})
}

func setsOf(t testing.TB, store persistence.Store) (ids []int64) {
	t.Helper()
	all, err := store.Memory().Sets(t.Context(), shop)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range all {
		ids = append(ids, s.ID)
	}
	return ids
}

// The follower runs by itself: it brings what changes, and comes back when the store does.
func TestAnotherStoreIsKeptInStep(t *testing.T) {
	store := aStore(t)
	r := newRepo(t)
	r.commit("docs: all of it", theSuppliers(t))
	o := &standIn{made: "1", upTo: map[string]int64{}, has: map[string]map[string]Held{}, dead: true}
	opt := keeper(store, map[string]*repo{shop: r}).o
	opt.Ways = o
	k := New(opt)
	k.mustRead(t, shop)
	ctx, end := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { defer close(done); k.Fill(ctx) }()
	is := func(state string) {
		t.Helper()
		for range 200 {
			if k.Homes()[0].State == state && k.Homes()[0].Waits == 0 {
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatalf("it is %+v, not %s", k.Homes()[0], state)
	}
	time.Sleep(100 * time.Millisecond)
	is(Quiet)
	o.Lock()
	o.dead = false
	o.Unlock()
	is(Connected)
	if len(o.holds()) == 0 {
		t.Error("it is connected and has nothing")
	}
	end()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Error("it does not end")
	}
}
