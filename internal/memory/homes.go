package memory

import (
	"cmp"
	"context"
	"crypto/rand"
	"fmt"
	mathrand "math/rand/v2"
	"os"
	"slices"
	"sync"
	"time"

	"github.com/agenity-org/agenity/internal/persistence"
)

// Other stores beside Agenity's own database (docs/adr/0061): a Neo4j for the relations, a PostgreSQL with pgvector for the
// meaning. Each is a copy that is filled from the index by an outbox (persistence.MemoryOutbox), and can be deleted.

// Home is one of them. It hears of a change at least once, so to take the same twice makes no difference.
type Home interface {
	Name() string // as a person knows it
	Made() string // how it keeps what it is given. When that is another way than before it is filled anew
	// Begin makes room for an index when there is none yet, and says up to which change it has everything.
	Begin(ctx context.Context, index string) (upTo int64, err error)
	// Take keeps these sources in place of what was there of them, forgets those that are gone, and notes upTo. All of it or nothing.
	Take(ctx context.Context, index string, upTo int64, put, gone []Held) error
	// Drop forgets a whole index. It can be called again when it did not end.
	Drop(ctx context.Context, index string) error
}

// Warms is a home that answers slowly until it has got ready. It is not asked before, and gets ready again after it was away.
type Warms interface {
	Warm(ctx context.Context) error
}

// WaysHome keeps relations and follows them. An index that it does not have is an error there.
type WaysHome interface {
	Home
	Ways
	// Far is over how many steps it is worth asking. What goes further, Agenity's own database answers.
	Far() int
}

// Held is what such a store gets of a source: one for the relations gets Says, one for the meaning gets Means. None gets a
// sentence of it.
type Held struct {
	Project string
	Address string // as Walk has it
	Source  int64
	Set     int64  // of its readers
	Kind    string // for the relations as kindFor says it
	Says    []Says
	Means   []Means
}

// Says is one of its relations. When it says the same several times, it is the first.
type Says struct {
	ID     int64
	Kind   string
	Target string
	Sort   string
}

// HomeState is how it stands with such a store.
type HomeState struct {
	Name  string    `json:"name"`
	For   string    `json:"for"`   // Relations or Meaning
	State string    `json:"state"` // connected, filling, silent
	Waits int       `json:"waits,omitempty"`
	Since time.Time `json:"since,omitzero"` // it is so
	Why   string    `json:"why,omitempty"`  // it can never be connected as it is named
}

// States of such a store.
const (
	Connected = "connected"
	Filling   = "filling"
	Quiet     = "silent"
)

// filled is a home while Agenity runs.
type filled struct {
	Home
	what  string
	made  string                                                                       // Home.Made, and what else decides what it is given
	reads func(context.Context, *Keeper, persistence.MemorySource, int64, *Held) error // adds what this home keeps
	wake  chan struct{}

	mu    sync.Mutex
	index string
	is    HomeState
	warm  bool // it has got ready since it was away
}

const (
	takesAtOnce = 100              // sources
	looksEach   = 2 * time.Second  // in the own database, for what changed
	asksEach    = 15 * time.Second // the store, whether it is there and still has everything
	longestStep = 2 * time.Minute
	restsFirst  = time.Second // after a failure, then twice as long each time
	restsMost   = time.Minute
)

func newFilled(what, made string, home Home, reads func(context.Context, *Keeper, persistence.MemorySource, int64, *Held) error) *filled {
	return &filled{Home: home, what: what, made: home.Made() + made, reads: reads, wake: make(chan struct{}, 1),
		is: HomeState{Name: home.Name(), For: what, State: Quiet, Since: time.Now().UTC()}}
}

func (f *filled) says(state string, waits int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.is.State != state {
		f.is.State, f.is.Since = state, time.Now().UTC()
	}
	f.is.Waits = waits
	f.warm = f.warm && state != Quiet
}

func (f *filled) now() (HomeState, string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.is, f.index
}

// Homes says how it stands with each other store that is connected.
func (k *Keeper) Homes() []HomeState {
	all := []HomeState{}
	for _, f := range []*filled{k.ways, k.meaning} {
		if f != nil {
			is, _ := f.now()
			all = append(all, is)
		}
	}
	return append(all, k.o.Unusable...)
}

// quiet notes that a store did not answer a question. It is not asked again before it has answered here.
func (f *filled) quiet() {
	is, _ := f.now()
	f.says(Quiet, is.Waits)
	select {
	case f.wake <- struct{}{}:
	default:
	}
}

// fails notes that it did not answer a question, and gives the sentence for whoever asked.
func (f *filled) fails(err error) string {
	fmt.Fprintf(os.Stderr, "memory: %s: %v\n", f.Name(), err)
	f.quiet()
	return f.silent()
}

func (f *filled) silent() string {
	return f.Name() + " does not answer. Agenity's own database is used instead."
}

// ready says whether a store has all of a project now, under which name, and what a person should know when it does not. One that
// lacks a change is not asked: the own database has it already, and the answer is the same as when nobody is behind.
func (k *Keeper) ready(ctx context.Context, f *filled, project string) (index, why string, is bool) {
	if f == nil {
		return "", "", false
	}
	now, index := f.now()
	switch now.State {
	case Quiet:
		return "", f.silent(), false
	case Filling:
		if now.Waits == 0 {
			return "", now.Name + " is getting ready. Until then Agenity's own database is used.", false
		}
		return "", fmt.Sprintf("%s is being filled, and %d texts wait for it. Until then Agenity's own database is used.", now.Name, now.Waits), false
	}
	n, err := raw(k.o.Store).Lacks(ctx, f.key(), project)
	return index, "", err == nil && n == 0
}

func (f *filled) key() string { return f.what }

// Fill keeps the other stores in step until ctx ends. For one that nobody names any more nothing is noted from now on. One that
// cannot be used as it is named stays: whoever repairs the address finds it as it was.
func (k *Keeper) Fill(ctx context.Context) {
	var all sync.WaitGroup
	for what, f := range map[string]*filled{Relations: k.ways, Meaning: k.meaning} {
		if f != nil {
			all.Go(func() { k.keepsFilled(ctx, f) })
		} else if !slices.ContainsFunc(k.o.Unusable, func(is HomeState) bool { return is.For == what }) {
			if err := raw(k.o.Store).Forget(ctx, what); err != nil {
				fmt.Fprintf(os.Stderr, "memory: changes are still noted for a store that is gone: %v\n", err)
			}
		}
	}
	all.Wait()
}

func (k *Keeper) keepsFilled(ctx context.Context, f *filled) {
	me, rest := rand.Text(), restsFirst
	for asked := (time.Time{}); ctx.Err() == nil; {
		is, _ := f.now()
		again := time.Since(asked) >= asksEach || is.State == Quiet
		waits, err := k.fill(ctx, f, me, again)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			if is.State != Quiet || rest == restsFirst { // it is said once, and not each time that it is asked again
				fmt.Fprintf(os.Stderr, "memory: %s cannot be filled: %v\n", f.Name(), err)
			}
			f.says(Quiet, waits)
			asked = time.Time{}
			f.sleep(ctx, time.Duration(float64(rest)*(0.5+mathrand.Float64()))) // so that many do not come back at once
			rest = min(rest*2, restsMost)
			continue
		}
		if rest = restsFirst; again {
			asked = time.Now()
		}
		if waits == 0 {
			f.sleep(ctx, looksEach)
		}
	}
}

func (f *filled) sleep(ctx context.Context, long time.Duration) {
	select {
	case <-ctx.Done():
	case <-f.wake:
	case <-time.After(long):
	}
}

// fill brings one portion to a store, and gives how many sources wait still. With again it looks first whether the store is
// what it was: one that was played back, or is new, is filled anew.
func (k *Keeper) fill(whole context.Context, f *filled, me string, again bool) (waits int, err error) {
	ctx, end := context.WithTimeout(whole, longestStep)
	defer end()
	store := raw(k.o.Store)
	_, index := f.now()
	if again {
		is, err := store.Fill(ctx, f.key(), f.made, false)
		if err != nil {
			return 0, err
		}
		upTo, err := f.Begin(ctx, is.Index)
		if err != nil {
			return 0, err
		}
		if upTo < is.Taken || upTo > max(is.Taken, is.Given) { // it was played back, or this database was
			if is, err = store.Fill(ctx, f.key(), f.made, true); err != nil {
				return 0, err
			}
			if _, err := f.Begin(ctx, is.Index); err != nil {
				return 0, err
			}
		}
		if is.Taken == 0 && is.Given > 0 {
			f.says(Filling, 0)
		}
		index = is.Index
		f.mu.Lock()
		f.index = index
		f.mu.Unlock()
		if is.Old != "" { // what is left of it, Begin of another day takes away
			if err := f.Drop(ctx, is.Old); err != nil {
				fmt.Fprintf(os.Stderr, "memory: %s keeps an old index: %v\n", f.Name(), err)
			}
		}
	}
	some, all, err := store.Waiting(ctx, f.key(), me, takesAtOnce)
	if err != nil {
		return 0, err
	}
	if all == 0 {
		return f.hasAll(whole)
	}
	is, _ := f.now()
	state := Filling
	if is.State == Connected { // one that has had everything stays so when something changes
		state = Connected
	}
	if len(some) == 0 {
		f.says(state, all)
		return 0, nil // another Agenity brings it
	}
	put, gone, err := k.held(ctx, f, some)
	if err != nil {
		return all, err
	}
	if err := f.Take(ctx, index, some[len(some)-1].Nr, put, gone); err != nil {
		return all, err
	}
	if err := store.Took(ctx, f.key(), index, some); err != nil {
		return all, err
	}
	left := all - len(some)
	if left == 0 {
		return f.hasAll(whole)
	}
	f.says(state, left)
	return left, nil
}

// hasAll notes that a store has everything. One that was away gets ready first, and because that takes its time it is looked again
// at once what has changed meanwhile.
func (f *filled) hasAll(ctx context.Context) (waits int, err error) {
	f.mu.Lock()
	warm := f.warm
	f.mu.Unlock()
	if home, is := f.Home.(Warms); is && !warm {
		f.says(Filling, 0)
		if err := home.Warm(ctx); err != nil {
			return 0, fmt.Errorf("it has everything and does not get ready: %w", err)
		}
		f.mu.Lock()
		f.warm = true
		f.mu.Unlock()
		return 1, nil
	}
	f.says(Connected, 0)
	return 0, nil
}

// held reads from the index what these sources are now.
func (k *Keeper) held(ctx context.Context, f *filled, changes []persistence.MemoryChange) (put, gone []Held, err error) {
	of := map[string][]string{}
	for _, c := range changes {
		of[c.Project] = append(of[c.Project], k.onWay(c.Project, c.Address))
	}
	store := raw(k.o.Store)
	for project, addresses := range of {
		all, err := store.Sets(ctx, project)
		if err != nil {
			return nil, nil, err
		}
		sets, who := []int64{}, map[string]int64{}
		for _, s := range all {
			sets, who[s.Who] = append(sets, s.ID), s.ID
		}
		p, _, _ := k.of(project).now()
		var names []string // a ticket that is a pull request now is the same thing
		for _, a := range addresses {
			names = append(names, p.alias(a)...)
		}
		sources, err := store.Sources(ctx, sets, persistence.MemorySourceQuery{Addresses: names})
		if err != nil {
			return nil, nil, err
		}
		here := map[string]bool{}
		for _, s := range sources {
			h := Held{Project: project, Address: p.onWay(s.Address), Source: s.ID, Set: who[s.Readers], Kind: kindFor(s.Address, s.Kind, s.Title)}
			if err := f.reads(ctx, k, s, h.Set, &h); err != nil {
				return nil, nil, err
			}
			here[h.Address] = true
			put = append(put, h)
		}
		for _, address := range addresses {
			if !here[address] {
				here[address] = true
				gone = append(gone, Held{Project: project, Address: address})
			}
		}
	}
	return put, gone, nil
}

func (k *Keeper) onWay(project, address string) string {
	p, _, _ := k.of(project).now()
	return p.onWay(address)
}

// readsWays adds the relations of a source, each once.
func readsWays(ctx context.Context, k *Keeper, s persistence.MemorySource, set int64, h *Held) error {
	all, err := raw(k.o.Store).Relations(ctx, []int64{set}, persistence.MemoryRelationQuery{Of: []int64{s.ID}})
	if err != nil {
		return err
	}
	slices.SortFunc(all, func(a, b persistence.MemoryRelation) int { return cmp.Compare(a.ID, b.ID) })
	p, _, _ := k.of(s.Project).now()
	for _, r := range all {
		to := p.onWay(r.Target)
		if to != h.Address && !slices.ContainsFunc(h.Says, func(o Says) bool { return o.Kind == r.Kind && o.Target == to }) {
			h.Says = append(h.Says, Says{r.ID, r.Kind, to, sortFor(r.Target, r.MadeBy)})
		}
	}
	return nil
}

func (k *Keeper) waysHome(ctx context.Context, project string, steps int) (home WaysHome, index, why string) {
	if k.ways == nil {
		return nil, "", ""
	}
	if home = k.ways.Home.(WaysHome); steps > home.Far() {
		return nil, "", ""
	}
	index, why, is := k.ready(ctx, k.ways, project)
	if !is {
		return nil, "", why
	}
	return home, index, ""
}
