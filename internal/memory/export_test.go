package memory

import (
	"testing"

	"github.com/agenity-org/agenity/internal/persistence"
	"github.com/agenity-org/agenity/internal/stores"
)

// What the tests of the other stores need (homes_test.go). They stand outside of this package, because the stores need it.

const Shop = shop

var (
	InBoth       = inBoth
	AStore       = aStore
	NewRepo      = newRepo
	TheSuppliers = theSuppliers
	SameWays     = sameWays
	NewInMemory  = newInMemory
)

// FewWords is a model for a test.
var FewWords Model = fewWords{"few"}

func NewRights() *theirs { return &theirs{closed: map[string][]string{}} }

func (r *theirs) Close(name, person string) { r.closed[name] = append(r.closed[name], person) }

func KeeperWith(store persistence.Store, r *repo) *Keeper {
	return keeper(store, map[string]*repo{shop: r})
}

func (r *repo) Commit(message string, files map[string]string) string {
	return r.commit(message, files)
}

func (k *Keeper) MustRead(t testing.TB, project string) { t.Helper(); k.mustRead(t, project) }

func (k *Keeper) Brings(t *testing.T, all ...Elsewhere) { t.Helper(); k.brings(t, all...) }

func (k *Keeper) Lines(t testing.TB, who Reader, q Far) []string { t.Helper(); return k.far(t, who, q) }

// WithWays is the same memory with another store for the relations.
func (k *Keeper) WithWays(home Home) *Keeper {
	return k.withStores(stores.Now{Relations: chosen(home)})
}

// WithMeaning is the same memory with a store for the meaning.
func (k *Keeper) WithMeaning(home MeaningHome, m Model) *Keeper { return k.withMeaning(home, m) }

// MeaningIndex is the name under which that store has it.
func (k *Keeper) MeaningIndex() string { _, index := k.meaning.Load().now(); return index }

// FillNow gives the other stores all that waits for them.
func (k *Keeper) FillNow(t testing.TB) {
	t.Helper()
	for _, f := range []*filled{k.ways.Load(), k.meaning.Load()} {
		for again := true; f.Home != nil; again = false {
			waits, err := k.fill(t.Context(), f, again)
			if err != nil {
				t.Fatal(err)
			}
			if waits == 0 {
				break
			}
		}
	}
}

// Fills is one portion for the store of the meaning.
func (k *Keeper) Fills(t testing.TB, again bool) (waits int, err error) {
	t.Helper()
	return k.fill(t.Context(), k.meaning.Load(), again)
}

// AllHeld is what the store of the relations has to have by now.
func (k *Keeper) AllHeld(t testing.TB) []Held {
	t.Helper()
	sets, err := raw(k.o.Store).Sets(t.Context(), shop)
	if err != nil {
		t.Fatal(err)
	}
	var ids []int64
	for _, s := range sets {
		ids = append(ids, s.ID)
	}
	sources, err := raw(k.o.Store).Sources(t.Context(), ids, persistence.MemorySourceQuery{})
	if err != nil {
		t.Fatal(err)
	}
	var all []persistence.MemoryChange
	for _, s := range sources {
		all = append(all, persistence.MemoryChange{Project: shop, Address: s.Address})
	}
	put, gone, err := k.held(t.Context(), k.ways.Load(), all)
	if err != nil || len(gone) != 0 {
		t.Fatalf("%d are gone, %v", len(gone), err)
	}
	return put
}

// Index is the name under which the other store has it.
func (k *Keeper) Index() string { _, index := k.ways.Load().now(); return index }

// OwnWays follows the relations in Agenity's own database.
func OwnWays(store persistence.Store) own {
	return own{store.Memory(), func(address string) Project { return NewProject(address, nil) }, &meshes{}}
}

// ATool is a tool of the image, or the test is skipped when this Agenity is made without it.
func ATool[T any](t testing.TB, built interface {
	Of(id string) (stores.Opens[T], bool)
}, id string, with stores.With) T {
	t.Helper()
	open, is := built.Of(id)
	if !is {
		t.Skipf("this Agenity has no %s", id)
	}
	if with.Secret == nil {
		with.Secret = func() (string, error) { return "", nil }
	}
	it, err := open(with)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if c, is := any(it).(interface{ Close() error }); is {
			_ = c.Close()
		}
	})
	return it
}
