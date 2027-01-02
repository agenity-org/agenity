package memory

import (
	"context"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/persistence"
	"github.com/agenity-org/agenity/internal/stores"
)

// holds says how many sources of a project it has in all its indexes, and how many indexes there are.
func (m *inMemory) holds(project string) (sources, indexes int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, all := range m.held {
		for of := range all {
			if of[0] == project {
				sources++
			}
		}
	}
	return sources, len(m.held)
}

// hears is a model that is heard.
type hears struct {
	fewWords
	mu    sync.Mutex
	texts int
}

func (c *hears) Of(ctx context.Context, texts []string) ([][]float32, error) {
	c.mu.Lock()
	c.texts += len(texts)
	c.mu.Unlock()
	return c.fewWords.Of(ctx, texts)
}

func (c *hears) heard() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.texts
}

// Who finds what means nearly the same is chosen while Agenity runs. Another one gets everything, the one before keeps nothing, and a
// project can be left out.
func TestWhoFindsTheMeaningIsChosen(t *testing.T) {
	inBoth(t, func(t *testing.T, store persistence.Store) {
		const inn = "https://git.example.com/town/inn"
		lease := map[string]string{"docs/lease.md": "# Lease\n\nThe landlord repairs the roof at his own cost, and nobody else touches it.\n"}
		shops, inns := newRepo(t), newRepo(t)
		shops.commit("docs: a lease", lease)
		inns.commit("docs: a lease", lease)
		opt := keeper(store, map[string]*repo{shop: shops, inn: inns}).o
		var mu sync.Mutex
		var now stores.Now
		opt.Stores = func() stores.Now {
			mu.Lock()
			defer mu.Unlock()
			return now
		}
		choose := func(is stores.Now) {
			mu.Lock()
			defer mu.Unlock()
			now = is
		}
		k := New(opt)
		for _, project := range []string{shop, inn} {
			k.mustRead(t, project)
		}
		ctx, end := context.WithCancel(t.Context())
		done := make(chan struct{})
		go func() { defer close(done); k.Fill(ctx) }()
		defer func() { end(); <-done }()

		finds := func(project string) (hits int) {
			t.Helper()
			a := k.ask(t, Reader{Project: project}, "Wer repariert das Dach?")
			return len(a.Meant)
		}
		until := func(what string, is func() bool) {
			t.Helper()
			for begun := time.Now(); !is(); time.Sleep(50 * time.Millisecond) {
				if time.Since(begun) > time.Minute {
					t.Fatalf("%s: %+v", what, k.Homes())
				}
			}
		}
		if finds(shop) != 0 || len(k.Homes()) != 0 {
			t.Errorf("nobody was chosen: %+v", k.Homes())
		}

		one, two := newInMemory(), newInMemory()
		model := &hears{fewWords: fewWords{"one"}}
		choose(stores.Now{Meaning: chosen[MeaningHome](one), Model: chosen[Model](model)})
		until("the first one", func() bool { return finds(shop) == 1 && finds(inn) == 1 })

		choose(stores.Now{Meaning: stores.Chosen[MeaningHome]{By: "another", Name: "Another", Stands: "2", Open: func() (MeaningHome, error) { return two, nil }}, Model: chosen[Model](model)})
		until("another one", func() bool {
			return len(k.Homes()) == 1 && k.Homes()[0].By == "another" && finds(shop) == 1 && finds(inn) == 1
		})
		if n, indexes := one.holds(shop); n != 0 || indexes != 0 {
			t.Errorf("the one before has %d sources still, in %d indexes", n, indexes)
		}

		// Nobody does it for one project: nothing of it stays there, and no model hears of it.
		another := now
		another.WithoutMeaning.Projects = []string{shop}
		choose(another)
		until("not for the shop", func() bool { n, _ := two.holds(shop); return n == 0 })
		until("still for the inn", func() bool { return finds(inn) == 1 })

		// When the last agent of the shop is gone nobody can tell where it works, and it stays as it was. Whatever is new there goes nowhere.
		another.WithoutMeaning = stores.Without{Unknown: true, Others: []string{inn}}
		choose(another)
		heard := model.heard()
		shops.commit("docs: a roof", map[string]string{"docs/roof.md": "# Roof\n\nWho repairs the roof asks the landlord first.\n"})
		k.mustRead(t, shop)
		until("nothing waits", func() bool {
			n, err := raw(store.Memory()).Lacks(t.Context(), Meaning, shop)
			return err == nil && n == 0
		})
		if n, _ := two.holds(shop); n != 0 || finds(shop) != 0 || model.heard() != heard {
			t.Errorf("it has %d sources of the shop, and the model got %d texts more", n, model.heard()-heard)
		}
		if a := k.ask(t, Reader{Project: shop}, "Wer repariert das Dach?"); !a.WordsAlone || slices.ContainsFunc(a.Silent, func(s Silent) bool { return s.Source == Meaning }) {
			t.Errorf("what somebody has switched off is no fault: %+v", a)
		}
		if a := k.ask(t, Reader{Project: inn}, "Wer repariert das Dach?"); a.WordsAlone {
			t.Error("the inn has one still")
		}

		another.WithoutMeaning = stores.Without{}
		choose(another)
		until("for the shop again", func() bool { return finds(shop) == 2 })

		choose(stores.Now{})
		until("nobody", func() bool { _, indexes := two.holds(shop); return len(k.Homes()) == 0 && indexes == 0 })
		until("nothing is noted any more", func() bool {
			_, waits, err := raw(store.Memory()).Waiting(t.Context(), Meaning, "test", 9)
			return err == nil && waits == 0
		})
	})
}
