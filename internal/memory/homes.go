package memory

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	mathrand "math/rand/v2"
	"os"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/agenity-org/agenity/internal/persistence"
	"github.com/agenity-org/agenity/internal/stores"
)

// Other stores beside Agenity's own database (docs/adr/0061): one that is asked for the meaning, and one with the relations for people
// who look into it with its own tools. Agenity does not ask that one: it is quicker by itself. Each is a copy that is filled from the
// index by an outbox (persistence.MemoryOutbox), and can be deleted. Who does it is chosen, and can be another one while Agenity runs
// (docs/adr/0100): then that one is filled from the beginning, and until it has everything the own database is used.

type (
	// Home is one of them.
	Home = stores.Home
	// Held is what such a store gets of a source.
	Held = stores.Held
	// Says is one of its relations.
	Says = stores.Says
)

// HomeState is how it stands with such a store.
type HomeState struct {
	By    string    `json:"by,omitempty"` // the connector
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
	Without   = "off" // nobody does it for this project, see HomesOf
)

// filled is a home while Agenity runs. Home is nil when nobody does it, or when who should cannot be used as it is: then is.Why says so.
type filled struct {
	Home
	what   string
	by     string                                                                                // the connector
	stands string                                                                                // see stores.Chosen
	model  Model                                                                                 // of a home for the meaning
	made   func(context.Context) (string, error)                                                 // what decides beside Home.Made what it is given
	reads  func(context.Context, *Keeper, *filled, persistence.MemorySource, int64, *Held) error // adds what this home keeps
	takes  int                                                                                   // sources in a portion
	step   time.Duration                                                                         // for a portion
	wake   chan struct{}

	mu      sync.Mutex
	index   string
	is      HomeState
	noModel bool           // that is why it is silent
	chosen  stores.Without // the projects that nobody does it for
	without []string       // the same with those that stay so
	left    bool           // the outbox knows of them

	asking sync.RWMutex // held for reading while somebody asks it
	ended  bool
}

const (
	takesAtOnce = 100              // sources
	looksEach   = 2 * time.Second  // in the own database, for what changed
	asksEach    = 15 * time.Second // the store, whether it is there and still has everything
	longestStep = 2 * time.Minute
	restsFirst  = time.Second // after a failure, then twice as long each time
	restsMost   = time.Minute
	dropsFor    = 10 * time.Second // for what another store did until now
)

// whoDoes is what was chosen for a job now: who does it, how that stands, and for which projects nobody does.
func (k *Keeper) whoDoes(what string) (now stores.Now, stands string, without stores.Without) {
	if k.o.Stores != nil {
		now = k.o.Stores()
	}
	if what == Relations {
		return now, now.Relations.Stands, now.WithoutRelations
	}
	return now, now.Meaning.Stands + "\n" + now.Model.Stands, now.WithoutMeaning
}

// readies makes who does a job now ready. It is never nil.
func (k *Keeper) readies(what string) *filled {
	now, stands, without := k.whoDoes(what)
	f := &filled{what: what, by: now.Relations.By, stands: stands, chosen: without, without: without.Projects, reads: readsWays, takes: takesAtOnce, step: longestStep,
		made: func(context.Context) (string, error) { return "", nil }, wake: make(chan struct{}, 1)}
	name := now.Relations.Name
	var err error
	if what == Relations {
		if f.by != "" {
			f.Home, err = now.Relations.Open()
		}
	} else {
		f.by, name = now.Meaning.By, now.Meaning.Name
		f.reads, f.takes, f.step, f.made = readsMeaning, meaningTakes, meaningStep, f.madeBy
		if f.by != "" {
			f.Home, f.model, err = opensMeaning(now)
		}
	}
	f.is = HomeState{By: f.by, Name: name, For: what, State: Quiet, Since: time.Now().UTC()}
	if err != nil {
		fmt.Fprintf(os.Stderr, "memory: %s: %v\n", name, err)
		f.Home, f.is.Why = nil, err.Error()
	}
	return f
}

// close ends it when nobody asks it any more.
func (f *filled) close() {
	f.asking.Lock()
	defer f.asking.Unlock()
	f.ended = true
	for _, one := range []any{f.Home, f.model} {
		if c, is := one.(interface{ Close() error }); is {
			_ = c.Close()
		}
	}
}

// does gives who does a job now for a project, nil when nobody does. Whoever gets one calls f.asking.RUnlock after the last question.
func (k *Keeper) does(at *atomic.Pointer[filled], project string) *filled {
	for {
		f := at.Load()
		if f.asking.RLock(); !f.ended { // another one is there already when this one has ended
			if f.Home != nil && !f.isWithout(project) {
				return f
			}
			f.asking.RUnlock()
			return nil
		}
		f.asking.RUnlock()
	}
}

func (f *filled) isWithout(project string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Contains(f.without, project)
}

func (f *filled) says(state string, waits int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.is.State != state {
		f.is.State, f.is.Since = state, time.Now().UTC()
	}
	f.is.Waits = waits
}

func (f *filled) now() (HomeState, string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.is, f.index
}

// Homes says how it stands with each other store that is connected.
func (k *Keeper) Homes() []HomeState {
	all := []HomeState{}
	for _, at := range []*atomic.Pointer[filled]{&k.ways, &k.meaning} {
		if is, _ := at.Load().now(); is.By != "" {
			all = append(all, is)
		}
	}
	return all
}

// HomesOf are the same for a project.
func (k *Keeper) HomesOf(project string) []HomeState {
	all := k.Homes()
	for i, one := range all {
		at := &k.ways
		if one.For == Meaning {
			at = &k.meaning
		}
		if at.Load().isWithout(project) {
			all[i] = HomeState{By: one.By, Name: one.Name, For: one.For, State: Without}
		}
	}
	return all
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
	f.blames(err)
	f.quiet()
	return f.silent()
}

func (f *filled) blames(err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.noModel = errors.Is(err, errNoModel)
}

func (f *filled) silent() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.noModel {
		return "The model that says what a text means does not answer. Only the words are compared."
	}
	return f.Name() + " does not answer. Agenity's own database is used instead."
}

// ready says whether a store has all of a project now, under which name, and what a person should know when it does not. One that
// lacks a change is not asked: the own database has it already, and the answer is the same as when nobody is behind.
func (k *Keeper) ready(ctx context.Context, f *filled, project string) (index, why string, is bool) {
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

// Fill keeps the other stores in step until ctx ends, and looks who does these jobs. For a job that nobody does any more nothing is
// noted from now on. One that cannot be used as it is stays: whoever repairs the address finds it as it was.
func (k *Keeper) Fill(ctx context.Context) {
	var all sync.WaitGroup
	for what, at := range map[string]*atomic.Pointer[filled]{Relations: &k.ways, Meaning: &k.meaning} {
		all.Go(func() {
			for ctx.Err() == nil {
				k.fillsNow(ctx, what, at.Load())
				if ctx.Err() == nil {
					k.changes(ctx, what, at)
				}
			}
		})
	}
	all.Wait()
}

// fillsNow returns as soon as somebody else does this job, or nobody any more.
func (k *Keeper) fillsNow(ctx context.Context, what string, f *filled) {
	now, end := context.WithCancel(ctx)
	var fills sync.WaitGroup
	fills.Go(func() {
		if k.forgets(now, f); f.Home != nil {
			k.keepsFilled(now, f)
		}
	})
	for each := time.NewTicker(looksEach); ; {
		select {
		case <-ctx.Done():
		case <-each.C:
			_, stands, without := k.whoDoes(what)
			if stands == f.stands {
				f.leaves(without)
				continue
			}
		}
		each.Stop()
		end()
		fills.Wait()
		return
	}
}

// forgets ends that changes are noted for a job that nobody does.
func (k *Keeper) forgets(ctx context.Context, f *filled) {
	if f.by != "" {
		return
	}
	if err := raw(k.o.Store).Forget(ctx, f.what); err != nil && ctx.Err() == nil {
		fmt.Fprintf(os.Stderr, "memory: changes are still noted for a store that is gone: %v\n", err)
	}
}

// leaves notes for which projects nobody does it now.
func (f *filled) leaves(without stores.Without) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.chosen.Is(without) {
		return
	}
	now := slices.Clone(without.Projects)
	for _, project := range f.without {
		if !slices.Contains(now, project) && without.Stays(project) {
			now = append(now, project)
		}
	}
	f.chosen, f.without, f.left = without, now, false
	select {
	case f.wake <- struct{}{}:
	default:
	}
}

// changes puts who does a job now in the place of who did. What another store was given is taken away there when it still answers, and
// whoever asks it at this moment gets their answer first.
func (k *Keeper) changes(ctx context.Context, what string, at *atomic.Pointer[filled]) {
	now := k.readies(what)
	was := at.Swap(now)
	if _, index := was.now(); was.Home != nil && was.by != now.by && index != "" {
		ctx, end := context.WithTimeout(ctx, dropsFor)
		if err := was.Drop(ctx, index); err != nil {
			fmt.Fprintf(os.Stderr, "memory: %s keeps what it was given: %v\n", was.Name(), err)
		}
		end()
	}
	was.close()
}

func (k *Keeper) keepsFilled(ctx context.Context, f *filled) {
	rest := restsFirst
	for asked := (time.Time{}); ctx.Err() == nil; {
		is, _ := f.now()
		again := time.Since(asked) >= asksEach || is.State == Quiet
		waits, err := k.fill(ctx, f, again)
		if errors.Is(err, errLeft) {
			continue
		}
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			if is.State != Quiet || rest == restsFirst { // it is said once, and not each time that it is asked again
				fmt.Fprintf(os.Stderr, "memory: %s cannot be filled: %v\n", f.Name(), err)
			}
			f.blames(err)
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
func (k *Keeper) fill(ctx context.Context, f *filled, again bool) (waits int, err error) {
	ctx, end := context.WithTimeout(ctx, f.step)
	defer end()
	store := raw(k.o.Store)
	_, index := f.now()
	_, _, without := k.whoDoes(f.what) // an agent that has just come can be of a project that goes without
	f.leaves(without)
	f.mu.Lock()
	again = again || !f.left
	f.mu.Unlock()
	if again {
		made, err := f.made(ctx)
		if err != nil {
			return 0, err
		}
		made = f.Made() + made
		is, err := store.Fill(ctx, f.key(), made, false)
		if err != nil {
			return 0, err
		}
		upTo, err := f.Begin(ctx, is.Index)
		if err != nil {
			return 0, err
		}
		if upTo < is.Taken || upTo > max(is.Taken, is.Given) { // it was played back, or this database was
			if is, err = store.Fill(ctx, f.key(), made, true); err != nil {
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
		left, err := store.Leave(ctx, f.key(), without.Projects, without.Stays)
		if err != nil {
			return 0, err
		}
		f.mu.Lock()
		if f.chosen.Is(without) {
			f.without, f.left = left, true
		}
		f.mu.Unlock()
		if is.Old != "" { // what is left of it, Begin of another day takes away
			if err := f.Drop(ctx, is.Old); err != nil {
				fmt.Fprintf(os.Stderr, "memory: %s keeps an old index: %v\n", f.Name(), err)
			}
		}
	}
	some, all, err := store.Waiting(ctx, f.key(), k.me, f.takes)
	if err != nil {
		return 0, err
	}
	if all == 0 {
		f.says(Connected, 0)
		return 0, nil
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
		state = Connected
	}
	f.says(state, left)
	return left, nil
}

// errLeft is that a project was switched on or off meanwhile. Nothing of the portion was taken then.
var errLeft = errors.New("for other projects now")

// held reads from the index what these sources are now. Those of a project without this store are gone for it, and no model hears of them.
func (k *Keeper) held(ctx context.Context, f *filled, changes []persistence.MemoryChange) (put, gone []Held, err error) {
	of := map[string][]string{}
	for _, c := range changes {
		address := k.onWay(c.Project, c.Address)
		if f.isWithout(c.Project) {
			gone = append(gone, Held{Project: c.Project, Address: address})
			continue
		}
		of[c.Project] = append(of[c.Project], address)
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
			if f.isWithout(project) {
				return nil, nil, errLeft
			}
			if err := f.reads(ctx, k, f, s, h.Set, &h); err != nil {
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
func readsWays(ctx context.Context, k *Keeper, _ *filled, s persistence.MemorySource, set int64, h *Held) error {
	all, err := raw(k.o.Store).Relations(ctx, []int64{set}, persistence.MemoryRelationQuery{Of: []int64{s.ID}})
	if err != nil {
		return err
	}
	slices.SortFunc(all, func(a, b persistence.MemoryRelation) int { return cmp.Compare(a.ID, b.ID) })
	p, _, _ := k.of(s.Project).now()
	for _, r := range all {
		to := p.onWay(r.Target)
		if to != h.Address && !slices.ContainsFunc(h.Says, func(o Says) bool { return o.Kind == r.Kind && o.Target == to }) {
			h.Says = append(h.Says, Says{ID: r.ID, Kind: r.Kind, Target: to, Sort: sortFor(r.Target, r.MadeBy)})
		}
	}
	return nil
}
