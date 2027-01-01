package memory

import (
	"context"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/agenity-org/agenity/internal/persistence"
)

// mesh are the relations of a project as numbers, as the index had them at one time (docs/adr/0061). To follow them is a search
// in breadth, and that takes some milliseconds when they lie in memory: ten thousand documents have some twenty thousand of
// them, a few megabytes. Asked from the database one step after the other, the same question took more than a second.
//
// It has the relations of all readers. What somebody may have of them, the walker looks at for each one (Walk.Seen).
type mesh struct {
	state int64 // of the index
	apart bool  // as Project.apart was

	number map[string]int32 // of a thing, by its address as Project.onWay calls it
	things []string         // the addresses
	kinds  []string         // of relations

	says  paths // what the texts say
	calls paths // Called: a document and its names

	sources []meshSource
	first   []int32        // of the sources of each thing, -1 for none
	rules   []atomic.Int32 // whether a source is a rule: 0 is not known yet, 1 no, 2 yes
}

type meshSource struct {
	id, set int64
	next    int32 // of the same thing, -1 for none: a ticket and its pull request are one thing
	address string
	kind    string
	title   string
}

// arc is a relation, seen from one of its two ends.
type arc struct {
	id     int64
	to     int32 // the other end
	source int32
	kind   uint8
	sort   uint8 // what it says that its target is: a place in Sorts, from 1
	out    bool  // this end says it, and the other one is its target
	again  bool  // the same is said before it
}

// paths are arcs, those of each thing beside each other in the order of their ID.
type paths struct {
	from []int32
	arcs []arc
}

func (p *paths) of(thing int32) []arc { return p.arcs[p.from[thing]:p.from[thing+1]] }

// weave makes a mesh. The steps come in the order of their ID.
func weave(p Project, state int64, sources []persistence.MemorySource, steps []persistence.MemoryStep, sets map[string]int64) *mesh {
	m := &mesh{state: state, apart: p.apart, number: make(map[string]int32, len(sources)*2), sources: make([]meshSource, 0, len(sources))}
	thing := func(address string) int32 {
		address = p.onWay(address)
		n, is := m.number[address]
		if !is {
			n = int32(len(m.things))
			m.number[address], m.things, m.first = n, append(m.things, address), append(m.first, -1)
		}
		return n
	}
	place := make(map[int64]int32, len(sources))
	for _, s := range sources {
		n := thing(s.Address)
		place[s.ID] = int32(len(m.sources))
		m.sources = append(m.sources, meshSource{s.ID, sets[s.Readers], m.first[n], s.Address, s.Kind, s.Title})
		m.first[n] = place[s.ID]
	}
	m.rules = make([]atomic.Int32, len(m.sources))

	type end struct {
		at int32
		arc
	}
	type once struct {
		from, to int32
		kind     uint8
	}
	var says, calls []end
	had, sorts := make(map[once]bool, len(steps)), map[int32]uint8{}
	for _, s := range steps {
		source, is := place[s.Source]
		if !is { // it came after the sources were read. The state says so to the next who asks
			continue
		}
		from, to := m.number[p.onWay(m.sources[source].address)], thing(s.Target)
		if from == to {
			continue
		}
		kind := slices.Index(m.kinds, s.Kind)
		if kind < 0 {
			kind, m.kinds = len(m.kinds), append(m.kinds, s.Kind)
		}
		a := arc{id: s.ID, to: to, source: source, kind: uint8(kind), out: true}
		if s.MadeBy == byCompany {
			a.sort = sortNumber(sortFor(s.Target, s.MadeBy))
		} else if a.sort, is = sorts[to]; !is {
			a.sort = sortNumber(sortFor(s.Target, s.MadeBy))
			sorts[to] = a.sort
		}
		a.again = had[once{from, to, a.kind}]
		had[once{from, to, a.kind}] = true
		back := a
		back.to, back.out = from, false
		if s.Kind == Called {
			calls = append(calls, end{from, a}, end{to, back})
		} else {
			says = append(says, end{from, a}, end{to, back})
		}
	}
	lay := func(all []end) paths {
		p := paths{from: make([]int32, len(m.things)+1), arcs: make([]arc, len(all))}
		for _, e := range all {
			p.from[e.at+1]++
		}
		for i := range m.things {
			p.from[i+1] += p.from[i]
		}
		next := slices.Clone(p.from)
		for _, e := range all {
			p.arcs[next[e.at]] = e.arc
			next[e.at]++
		}
		return p
	}
	m.says, m.calls = lay(says), lay(calls)
	return m
}

func sortNumber(sort string) uint8 { return uint8(slices.Index(Sorts, sort) + 1) }

// kind is what a source is at the end of a way. Its title is looked at only when somebody asks.
func (m *mesh) kind(source int32) string {
	s, is := &m.sources[source], &m.rules[source]
	if is.Load() == 0 {
		found := int32(1)
		if kindFor(s.address, s.kind, s.title) == Rule {
			found = 2
		}
		is.Store(found)
	}
	if is.Load() == 2 {
		return Rule
	}
	return s.kind
}

// meshes keeps the mesh of each project until its index changes.
type meshes struct {
	mu sync.Mutex
	of map[string]*kept
}

type kept struct {
	mu   sync.Mutex // held while it is read, so that two who ask at once read it once
	mesh *mesh
}

func (m *meshes) now(ctx context.Context, store persistence.MemoryRepository, p Project, project string) (*mesh, error) {
	m.mu.Lock()
	k := m.of[project]
	if k == nil {
		if m.of == nil {
			m.of = map[string]*kept{}
		}
		k = &kept{}
		m.of[project] = k
	}
	m.mu.Unlock()
	k.mu.Lock()
	defer k.mu.Unlock()
	// The state is read first: what changes meanwhile is read once more by the next who asks, and never missed.
	state, err := store.State(ctx, project)
	if err != nil {
		return nil, err
	}
	if k.mesh != nil && k.mesh.state == state && k.mesh.apart == p.apart {
		return k.mesh, nil
	}
	sets, err := store.Sets(ctx, project)
	if err != nil {
		return nil, err
	}
	ids, who := make([]int64, len(sets)), make(map[string]int64, len(sets))
	for i, s := range sets {
		ids[i], who[s.Who] = s.ID, s.ID
	}
	sources, err := store.Sources(ctx, ids, persistence.MemorySourceQuery{})
	if err != nil {
		return nil, err
	}
	steps, err := store.Steps(ctx, ids)
	if err != nil {
		return nil, err
	}
	k.mesh = weave(p, state, sources, steps, who)
	return k.mesh, nil
}

// walker follows the relations of a mesh for one question. It belongs to one goroutine.
type walker struct {
	*mesh
	follows []bool // by the number of a kind of relations
	may     []bool // by the number of a source

	// How each thing was reached, when round is the one of now.
	round  int32
	came   []int32
	before []int32
	by     []int64
}

func (m *mesh) walker(w Walk) *walker {
	k := &walker{mesh: m, follows: make([]bool, len(m.kinds)), may: make([]bool, len(m.sources)),
		came: make([]int32, len(m.things)), before: make([]int32, len(m.things)), by: make([]int64, len(m.things))}
	for i, kind := range m.kinds {
		k.follows[i] = slices.Contains(w.Kinds, kind)
	}
	for i := range m.sources {
		s := &m.sources[i]
		k.may[i] = (slices.Contains(w.Seen.Sets, s.set) || slices.Contains(w.Seen.May, s.id)) && !slices.Contains(w.Seen.Not, s.id)
	}
	return k
}

// reached is an end with its way.
type reached struct {
	thing int32
	way   []int64 // relations
	past  []int32 // the things on the way before it, from the first
	steps int     // the relations on it without the names
}

// goes looks around a thing, one step further each time, and gives the nearest things that are an end, at least so many
// when there are. Nothing of not lies on the way.
func (k *walker) goes(from int32, not []int32, steps, limit int, end func(int32) bool) (all []reached) {
	k.round++
	for _, n := range not {
		k.came[n] = k.round
	}
	k.came[from] = k.round
	reach := func(to, before int32, by int64) bool {
		if k.came[to] == k.round {
			return false
		}
		k.came[to], k.before[to], k.by[to] = k.round, before, by
		return true
	}
	level := k.also([]int32{from}, reach)
	for step := 1; len(level) > 0 && step <= steps && len(all) < limit; step++ {
		var next []int32
		for _, at := range level {
			for _, a := range k.says.of(at) {
				if k.follows[a.kind] && k.may[a.source] && reach(a.to, at, a.id) {
					next = append(next, a.to)
				}
			}
		}
		level = k.also(next, reach)
		var here []reached
		for _, to := range level {
			if end(to) {
				r := reached{thing: to, steps: step}
				for at := to; at != from; at = k.before[at] {
					r.way, r.past = append(r.way, k.by[at]), append(r.past, k.before[at])
				}
				slices.Reverse(r.way)
				slices.Reverse(r.past)
				here = append(here, r)
			}
		}
		slices.SortFunc(here, func(a, b reached) int { return strings.Compare(k.things[a.thing], k.things[b.thing]) })
		all = append(all, here...)
	}
	return all
}

// also adds what is the same as these things: the names of a document, and the document that has a name when it is the only one.
func (k *walker) also(level []int32, reach func(to, before int32, by int64) bool) []int32 {
	for i := 0; i < len(level); i++ {
		at := level[i]
		for _, a := range k.calls.of(at) {
			name := a.to
			if !a.out {
				name = at
			}
			if k.may[a.source] && k.alone(name) && reach(a.to, at, a.id) {
				level = append(level, a.to)
			}
		}
	}
	return level
}

// alone says whether a name is that of one document. A name of two says of neither that it is the one.
func (k *walker) alone(name int32) bool {
	who := int32(-1)
	for _, a := range k.calls.of(name) {
		if a.out || !k.may[a.source] {
			continue
		}
		if who >= 0 && who != a.to {
			return false
		}
		who = a.to
	}
	return who >= 0
}

// ends says which things are the end that is looked for.
func (k *walker) ends(end End) func(int32) bool {
	switch {
	case len(end.At) > 0:
		var all []int32
		for _, at := range end.At {
			if n, is := k.number[at]; is {
				all = append(all, n)
			}
		}
		return func(t int32) bool { return slices.Contains(all, t) }
	case len(end.Kinds) > 0:
		return func(t int32) bool {
			for s := k.first[t]; s >= 0; s = k.sources[s].next {
				if k.may[s] && slices.Contains(end.Kinds, k.kind(s)) {
					return true
				}
			}
			return false
		}
	}
	sort := sortNumber(end.Sort)
	is := func(a arc) bool { return !a.out && a.sort == sort && k.may[a.source] }
	return func(t int32) bool {
		return slices.ContainsFunc(k.says.of(t), func(a arc) bool { return is(a) && k.follows[a.kind] }) || slices.ContainsFunc(k.calls.of(t), is)
	}
}

// named says how many relations lead to a thing. Who says the same twice counts once.
func (k *walker) named(t int32) (n int) {
	all := k.says.of(t)
	counts := func(a arc) bool { return !a.out && k.follows[a.kind] && k.may[a.source] }
	for i, a := range all {
		if counts(a) && (!a.again || !slices.ContainsFunc(all[:i], func(b arc) bool { return counts(b) && b.to == a.to && b.kind == a.kind })) {
			n++
		}
	}
	return n
}
