package memory

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/agenity-org/agenity/internal/persistence"
	"github.com/agenity-org/agenity/internal/stores"
)

// inMemory is a store for the meaning that only a test has. What another one says is compared with it.
type inMemory struct {
	mu    sync.Mutex
	upTo  map[string]int64
	held  map[string]map[[2]string]Held // of each index
	away  bool
	asked []Near
}

func newInMemory() *inMemory {
	return &inMemory{upTo: map[string]int64{}, held: map[string]map[[2]string]Held{}}
}

var errAway = errors.New("it is away")

func (m *inMemory) Name() string { return "The other store" }
func (m *inMemory) Made() string { return "1" }

func (m *inMemory) Begin(_ context.Context, index string) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.away {
		return 0, errAway
	}
	if m.held[index] == nil {
		m.held[index] = map[[2]string]Held{}
	}
	return m.upTo[index], nil
}

func (m *inMemory) Take(_ context.Context, index string, upTo int64, put, gone []Held) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.away || m.held[index] == nil {
		return errAway
	}
	for _, h := range put {
		m.held[index][[2]string{h.Project, h.Address}] = h
	}
	for _, h := range gone {
		delete(m.held[index], [2]string{h.Project, h.Address})
	}
	m.upTo[index] = max(m.upTo[index], upTo)
	return nil
}

func (m *inMemory) Drop(_ context.Context, index string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.held, index)
	delete(m.upTo, index)
	return nil
}

func (m *inMemory) Near(_ context.Context, q Near) (all []Nearest, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.asked = append(m.asked, q); m.away || m.held[q.Index] == nil {
		return nil, errAway
	}
	for _, h := range m.held[q.Index] {
		if h.Project != q.Project || !slices.Contains(q.Kinds, h.Kind) || !slices.Contains(q.Seen.Sets, h.Set) && !slices.Contains(q.Seen.May, h.Source) || !q.Seen.Uses(h.Source) {
			continue
		}
		for _, one := range h.Means {
			how := 0.0
			for i, n := range one.Like {
				how += float64(n) * float64(q.Like[i])
			}
			all = append(all, Nearest{Source: h.Source, Passage: one.Passage, How: how})
		}
	}
	slices.SortFunc(all, func(a, b Nearest) int {
		return cmp.Or(cmp.Compare(b.How, a.How), cmp.Compare(a.Passage, b.Passage))
	})
	return all[:min(len(all), q.Limit)], nil
}

// fewWords is a model that knows few words, each in several languages.
type fewWords struct{ name string }

var knows = [][]string{{"flour", "mehl", "un"}, {"price", "costs", "cost", "kostet", "preis"}, {"roof", "dach", "çatı"}, {"repairs", "repariert"}, {"late", "delay", "verspätung"}, {"dog", "hund"}, {"key", "schlüssel"}}

func (m fewWords) Name(context.Context) (string, error) { return m.name, nil }

func (m fewWords) Of(_ context.Context, texts []string) (all [][]float32, err error) {
	for _, text := range texts {
		all = append(all, m.like(text))
	}
	return all, nil
}

func (fewWords) like(text string) []float32 {
	like, long := make([]float32, len(knows)), 0.0
	for _, w := range strings.FieldsFunc(strings.ToLower(text), func(r rune) bool { return strings.ContainsRune(" .,?!#\n", r) }) {
		for i, same := range knows {
			if slices.Contains(same, w) {
				like[i]++
			}
		}
	}
	for _, n := range like {
		long += float64(n) * float64(n)
	}
	if long == 0 {
		return nil
	}
	for i := range like {
		like[i] = float32(float64(like[i]) / math.Sqrt(long))
	}
	return like
}

// withMeaning is the same memory with a store for the meaning.
func (k *Keeper) withMeaning(home MeaningHome, m Model) *Keeper {
	return k.withStores(stores.Now{Meaning: chosen(home), Model: chosen(m)})
}

// withStores is the same memory with other stores.
func (k *Keeper) withStores(now stores.Now) *Keeper {
	o := k.o
	o.Stores = func() stores.Now { return now }
	again := New(o)
	again.me = k.me
	again.rights.Store(k.rights.Load())
	return again
}

// chosen is that this one does it.
func chosen[T any](who T) stores.Chosen[T] {
	return stores.Chosen[T]{By: "made-up", Name: "Made up", Stands: fmt.Sprintf("%p", any(who)), Open: func() (T, error) { return who, nil }}
}

func TestInOtherWords(t *testing.T) {
	inBoth(t, func(t *testing.T, store persistence.Store) {
		r := newRepo(t)
		r.commit("docs: Who repairs the roof?", map[string]string{
			"docs/lease.md":  "# Lease\n\n## Repairs\n\nThe landlord repairs the roof at his own cost, and nobody else touches it before he has seen it.\n\n## Animals\n\nA dog may lie under the table when it is quiet and when no guest minds that it is there.\n",
			"docs/supply.md": "# Supply\n\nThe flour costs 41 dirhams for each sack that the mill brings to the bakery in the morning.\n",
			"shop/roof.go":   "package shop\n\n// The roof: who repairs it.\nfunc Roof() {}\n",
		})
		first := keeper(store, map[string]*repo{shop: r})
		first.mustRead(t, shop)
		m := newInMemory()
		k := first.withMeaning(m, fewWords{"one"})
		k.mustRead(t, shop)
		who := Reader{Project: shop}
		const german = "Wer repariert das Dach?"
		const dead = "The other store does not answer. Agenity's own database is used instead."
		meant := func(words string) (ids []string, silent string) {
			t.Helper()
			a := k.ask(t, who, words)
			for _, h := range a.Meant {
				ids = append(ids, h.ID)
			}
			for _, s := range a.Silent {
				if s.Source == Meaning {
					silent += s.Why
				}
			}
			return ids, silent
		}
		if ids, silent := meant(german); len(ids) != 0 || silent != dead {
			t.Errorf("before it is filled: %v, %q", ids, silent)
		}
		k.FillNow(t)
		a := k.ask(t, who, german)
		if len(a.Results) != 0 || len(a.Meant) != 1 || !strings.Contains(a.Meant[0].Text, "landlord repairs the roof") {
			t.Fatalf("another language: %s", asJSON(t, a))
		}
		if a.Meant[0].State != Current || a.Meant[0].Kind != Text {
			t.Errorf("a hit like the others: %s", asJSON(t, a.Meant))
		}
		// What the words find is an answer, and stands in one list only.
		a = k.ask(t, who, "Who repairs the roof?")
		if len(a.Results) == 0 || slices.ContainsFunc(a.Meant, func(h Hit) bool {
			return slices.ContainsFunc(a.Results, func(o Hit) bool { return o.ID == h.ID })
		}) {
			t.Errorf("the words: %s", asJSON(t, a))
		}
		for _, q := range m.asked {
			if slices.Contains(q.Kinds, Code) || slices.Contains(q.Kinds, Commit) {
				t.Errorf("code and commits are compared: %v", q.Kinds)
			}
		}
		// Only of the kinds that are asked for, and code is none that has a meaning here.
		n := len(m.asked)
		if a, err := k.Search(t.Context(), who, Question{Words: german, Kinds: []string{Code}}); err != nil || len(a.Meant) != 0 || len(m.asked) != n {
			t.Errorf("only code: %v, %s", err, asJSON(t, a))
		}
		if a, err := k.Search(t.Context(), who, Question{Words: german, Kinds: []string{Decision}}); err != nil || len(a.Meant) != 0 || len(m.asked) != n+1 {
			t.Errorf("only decisions: %v, %s", err, asJSON(t, a))
		}
		// Of what it has no word for it finds nothing.
		if ids, silent := meant("Wann beginnt der Kurs?"); len(ids) != 0 || silent != "" {
			t.Errorf("no word is known: %v, %q", ids, silent)
		}

		// A change that it does not have yet: it is not asked, and nothing is said of it.
		r.commit("docs: no lease", map[string]string{"docs/lease.md": ""})
		k.mustRead(t, shop)
		if ids, silent := meant(german); len(ids) != 0 || silent != "" {
			t.Errorf("a change waits: %v, %q", ids, silent)
		}
		k.FillNow(t)
		if ids, silent := meant(german); len(ids) != 0 || silent != "" {
			t.Errorf("the lease was taken away: %v, %q", ids, silent)
		}
		if ids, _ := meant("Was kostet das Mehl?"); len(ids) != 1 {
			t.Errorf("the contract is there still: %v", ids)
		}

		// It goes away while it is asked, and is not asked again before it has answered.
		m.away = true
		if ids, silent := meant("Was kostet das Mehl?"); len(ids) != 0 || silent != dead {
			t.Errorf("it is away: %v, %q", ids, silent)
		}
		n = len(m.asked)
		if _, silent := meant("Was kostet das Mehl?"); silent != dead || len(m.asked) != n {
			t.Errorf("it is asked again: %q", silent)
		}
		m.away = false
		k.FillNow(t)
		if ids, silent := meant("Was kostet das Mehl?"); len(ids) != 1 || silent != "" {
			t.Errorf("it is back: %v, %q", ids, silent)
		}

		// Another model: all is given to it anew, and what the one before said goes.
		k = first.withMeaning(m, fewWords{"two"})
		k.FillNow(t)
		if ids, _ := meant("Was kostet das Mehl?"); len(ids) != 1 || len(m.held) != 1 {
			t.Errorf("another model: %v, %d indexes", ids, len(m.held))
		}

		// What changes is noted for it as long as somebody names it, also when the address is wrong for a while.
		o := first.o
		o.Stores = func() stores.Now {
			return stores.Now{Meaning: stores.Chosen[MeaningHome]{By: "made-up", Open: func() (MeaningHome, error) { return nil, errors.New("no address") }}, Model: chosen[Model](fewWords{"two"})}
		}
		for i, now := range []*Keeper{New(o), first} {
			now.forgets(t.Context(), now.meaning.Load())
			r.commit("docs: a lease", map[string]string{"docs/lease.md": fmt.Sprintf("# Lease\n\nThe landlord repairs the roof at his own cost, within %d days.\n", 7+i)})
			first.mustRead(t, shop)
			if _, waits, err := raw(o.Store).Waiting(t.Context(), Meaning, "test", 9); err != nil || (waits > 0) != (i == 0) {
				t.Errorf("%d changes are noted, %v; it is named: %v", waits, err, i == 0)
			}
		}
		k = first.withMeaning(m, fewWords{"two"})
		k.FillNow(t)
		if ids, silent := meant(german); len(ids) != 1 || silent != "" {
			t.Errorf("it is named again: %v, %q", ids, silent)
		}
	})
}

// elsewhereModel is a model that somebody else runs: it goes away, and is another one one day.
type elsewhereModel struct {
	fewWords
	away bool
	read int
}

func (m *elsewhereModel) Name(ctx context.Context) (string, error) {
	if m.away {
		return "", errAway
	}
	return m.fewWords.Name(ctx)
}

func (m *elsewhereModel) Of(ctx context.Context, texts []string) ([][]float32, error) {
	if m.away {
		return nil, errAway
	}
	m.read += len(texts)
	return m.fewWords.Of(ctx, texts)
}

func TestTheModelIsElsewhere(t *testing.T) {
	r := newRepo(t)
	r.commit("docs: a lease", map[string]string{"docs/lease.md": "# Lease\n\nThe landlord repairs the roof at his own cost.\n"})
	first := keeper(aStore(t), map[string]*repo{shop: r})
	first.mustRead(t, shop)
	home, model := newInMemory(), &elsewhereModel{fewWords: fewWords{"one"}, away: true}
	k := first.withMeaning(home, model)
	const dead = "The model that says what a text means does not answer. Only the words are compared."
	is := func(when string, want int, why string) {
		t.Helper()
		a := k.ask(t, Reader{Project: shop}, "Wer repariert das Dach?")
		silent := ""
		for _, s := range a.Silent {
			if s.Source == Meaning {
				silent += s.Why
			}
		}
		if len(a.Meant) != want || silent != why {
			t.Errorf("%s: %d, %q", when, len(a.Meant), silent)
		}
	}
	fails := func() {
		t.Helper()
		_, err := k.fill(t.Context(), k.meaning.Load(), true)
		if !errors.Is(err, errNoModel) || !errors.Is(err, errAway) {
			t.Fatalf("it is filled without a model: %v", err)
		}
		k.meaning.Load().blames(err) // as keepsFilled does
	}
	fails()
	is("it was never there", 0, dead)
	model.away = false
	k.FillNow(t)
	is("it is there", 1, "")
	model.away = true
	is("it goes away", 0, dead)
	model.away = false
	k.FillNow(t)
	is("it is back", 1, "")
	read := model.read
	k.FillNow(t)
	if model.read != read {
		t.Errorf("%d texts are read again for nothing", model.read-read)
	}
	model.name = "two"
	k.FillNow(t)
	is("another one", 1, "")
	if model.read <= read+1 || len(home.held) != 1 {
		t.Errorf("another model has read %d texts, and there are %d indexes", model.read-read, len(home.held))
	}
}

// Who may not have a document gets the same answer as when it is not here.
func TestMeaningOfDocumentsElsewhere(t *testing.T) {
	const german = "Was kostet das Mehl?"
	first, rights := elsewhere(t)
	m := newInMemory()
	k := first.withMeaning(m, fewWords{"one"})
	k.FillNow(t)
	omar, eva := Reader{Project: shop, Person: "omar"}, Reader{Project: shop, Person: "eva"}
	if a := k.ask(t, omar, german); !slices.ContainsFunc(a.Meant, func(h Hit) bool {
		return strings.HasPrefix(h.ID, "document:m/d/1") && strings.Contains(h.Text, "41 dirhams")
	}) {
		t.Fatalf("omar has the contract: %s", asJSON(t, a))
	}
	for name, who := range map[string]Reader{"nobody": {Project: shop}, "eva": eva, "omar with eva": {Project: shop, Person: "omar eva"}} {
		if a := k.ask(t, who, german); strings.Contains(asJSON(t, a), "document:") {
			t.Errorf("%s has it not: %s", name, asJSON(t, a))
		}
	}
	// The source says no from now on, though the database has not heard of it.
	rights.closed["m/d/1"] = []string{"omar"}
	if a := k.ask(t, omar, german); strings.Contains(asJSON(t, a), "document:") || !strings.Contains(asJSON(t, a), "docs/plan.md") {
		t.Errorf("omar has it no more: %s", asJSON(t, a))
	}
	delete(rights.closed, "m/d/1")
	rights.dead = true
	if a := k.ask(t, omar, german); strings.Contains(asJSON(t, a), "document:") {
		t.Errorf("the source does not answer: %s", asJSON(t, a))
	}
}

// The questions of the exams once more, now with what the words mean. It takes the real model.
func TestExamWithMeaning(t *testing.T) {
	model := realModel(t)
	r := newRepo(t)
	r.commit("docs: contracts", map[string]string{"docs/delivery.docx": asWord(t, deliveryAgreement), "docs/lease.html": asPage(shopLease), "docs/staff.docx": asWord(t, staffRules), "docs/haus.docx": asWord(t, hausordnung), "docs/uyelik.docx": asWord(t, uyelik)})
	first := keeper(aStore(t), map[string]*repo{shop: r})
	first.mustRead(t, shop)
	k := first.withMeaning(newInMemory(), model)
	k.FillNow(t)
	who := Reader{Project: shop}
	is := func(of, clause string, hits []Hit) bool {
		article, paragraph, _ := strings.Cut(clause, ".")
		want := "#art_" + article + "__para_" + paragraph
		return slices.ContainsFunc(hits, func(h Hit) bool {
			return strings.Contains(h.ID, "docs/"+of+".") && (strings.HasSuffix(h.ID, want) || strings.Contains(h.ID, want+"__") || strings.Contains(h.ID, want+"-"))
		})
	}
	count := func(k *Keeper) (first, across int) {
		for _, q := range clauseQuestions {
			if a := k.ask(t, who, q.question); len(a.Results) > 0 && is(q.of, q.clause, a.Results[:1]) {
				first++
			}
		}
		for _, q := range acrossLanguages {
			if a := k.ask(t, who, q.question); is(q.of, q.clause, slices.Concat(a.Results, a.Near, a.Meant)) {
				across++
			}
		}
		return first, across
	}
	words, wordsAcross := count(first)
	both, bothAcross := count(k)
	t.Logf("at the top: %d of %d by the words, %d with the meaning; in another language: %d of %d, and %d", words, len(clauseQuestions), both, wordsAcross, len(acrossLanguages), bothAcross)
	if both < words || bothAcross < 8 {
		t.Error("the meaning does not help")
	}
	guesses := 0
	for _, q := range slices.Concat(noClause, notThere) {
		if len(k.ask(t, who, q).Results) > len(first.ask(t, who, q).Results) {
			guesses++
		}
	}
	if guesses > 0 {
		t.Errorf("%d questions without an answer have one because of what they mean", guesses)
	}
}

func realModel(t testing.TB) Model {
	t.Helper()
	at := os.Getenv("AGENITY_MEANING_FILES")
	if at == "" {
		t.Skip("AGENITY_MEANING_FILES is the folder of the model (go run ./scripts/meaning-files FOLDER)")
	}
	t.Setenv("CHEPHERD_MEANING_FILES", at)
	return ATool(t, &stores.BuiltModels, "blink", stores.With{})
}
