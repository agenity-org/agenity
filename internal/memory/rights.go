package memory

import (
	"context"
	"slices"
	"strings"

	"github.com/agenity-org/agenity/internal/persistence"
)

// Rights is the second key to a document that lies elsewhere (docs/adr/0050, 7).
type Rights interface {
	// May asks the place where the documents lie whether every one of these persons may open them now, by their names and at
	// most RightsAtOnce at once. What is not a yes is a no. silent is a sentence for a person when that place gave no answer.
	May(ctx context.Context, project string, persons, names []string) (may []bool, silent string)
}

const (
	// RightsAtOnce is how many documents are asked for in one step.
	RightsAtOnce = 20
	// So often the best of a ranking are asked for, and so often anything is in one question. Of the rest nobody says that it is there.
	rightsBest, rightsAsked = 3, 8
)

// Documents is the origin of what lies elsewhere, in Answer.Silent.
const Documents = "documents"

// Behind lets nobody have a document before rights has said yes. Until it is called no document is found by anybody.
func (k *Keeper) Behind(rights Rights) { k.rights.Store(&rights) }

// gate stands between the database and whoever asks. Nothing of a document leaves it before the source has said yes, in this one
// question: no title, no sentence, no relation. What the source refuses is for all that comes after as if it were not here.
type gate struct {
	persistence.MemoryRepository
	rights Rights
	who    Reader
	open   []int64          // the sets that everybody sees
	closed []int64          // the sets of persons
	may    map[int64]bool   // of each source of which it is known
	names  map[int64]string // the documents that were seen
	best   int              // how often the best of a ranking can be asked for still
	left   int              // and anything
	silent []Silent
}

func (k *Keeper) gate(who Reader, sets []persistence.MemorySet) *gate {
	g := &gate{MemoryRepository: k.o.Store, who: who, may: map[int64]bool{}, names: map[int64]string{}, best: rightsBest, left: rightsAsked}
	if r := k.rights.Load(); r != nil {
		g.rights = *r
	}
	for _, s := range sets {
		if s.Who == persistence.Everybody {
			g.open = append(g.open, s.ID)
		} else {
			g.closed = append(g.closed, s.ID)
		}
	}
	return g
}

// behind is the Keeper with what one reader may have.
func (k *Keeper) behind(g *gate) *Keeper {
	o := k.o
	o.Store = g
	return &Keeper{o: o, all: k.all}
}

// WhoMay are the persons who may open all of these documents now, as Reader.Person names them. The ids are those of an answer to who,
// so everybody in it may. Of the others it is whoever has them by their own connection, when the source says yes once more.
func (k *Keeper) WhoMay(ctx context.Context, who Reader, ids []string) ([]string, error) {
	persons := strings.Fields(who.Person)
	var addresses, names []string
	for _, id := range ids {
		if a, err := ParseAddress(id); err != nil {
			return persons, nil
		} else if !slices.Contains(names, a.Name) {
			addresses, names = append(addresses, a.Now()), append(names, a.Name)
		}
	}
	_, _, sets, err := k.sees(ctx, who)
	if err != nil {
		return nil, err
	}
	found, err := k.o.Store.Sources(ctx, sets, persistence.MemorySourceQuery{Addresses: addresses})
	rights := k.rights.Load()
	if err != nil || rights == nil || len(found) == 0 || len(found) < len(addresses) { // one was taken away meanwhile
		return persons, err
	}
	for _, other := range strings.Fields(found[0].Readers) {
		may := !slices.Contains(persons, other) && !slices.ContainsFunc(found, func(s persistence.MemorySource) bool { return !slices.Contains(strings.Fields(s.Readers), other) })
		for some := range slices.Chunk(names, RightsAtOnce) {
			if may {
				yes, _ := (*rights).May(ctx, who.Project, []string{other}, some)
				may = len(yes) == len(some) && !slices.Contains(yes, false)
			}
		}
		if may {
			persons = append(persons, other)
		}
	}
	return persons, nil
}

// raw is the database without the gate, for what is only counted and never given to anybody.
func raw(r persistence.MemoryRepository) persistence.MemoryRepository {
	if g, is := r.(*gate); is {
		return g.MemoryRepository
	}
	return r
}

// looks finds out which of these sources are documents, and gives those of which nobody knows yet whether they may be read.
func (g *gate) looks(ctx context.Context, sources []int64) (open []int64, err error) {
	var fresh []int64
	for _, id := range sources {
		_, known := g.may[id]
		if _, is := g.names[id]; !known && !is && !slices.Contains(fresh, id) {
			fresh = append(fresh, id)
		}
	}
	for some := range slices.Chunk(fresh, 200) {
		found, err := g.MemoryRepository.Sources(ctx, g.closed, persistence.MemorySourceQuery{IDs: some})
		if err != nil {
			return nil, err
		}
		for _, id := range some {
			g.may[id] = true
		}
		for _, s := range found {
			if a, _ := ParseAddress(s.Address); a.Kind == Document {
				delete(g.may, s.ID)
				g.names[s.ID] = a.Name
			}
		}
	}
	for _, id := range sources {
		if _, known := g.may[id]; !known && !slices.Contains(open, id) {
			open = append(open, id)
		}
	}
	return open, nil
}

// asks sends one question for the first of these documents, and gives the others back.
func (g *gate) asks(ctx context.Context, documents []int64) (rest []int64) {
	some := documents[:min(len(documents), RightsAtOnce)]
	names := make([]string, len(some))
	for i, id := range some {
		names[i], g.may[id] = g.names[id], false
	}
	g.left--
	may, silent := g.rights.May(ctx, g.who.Project, strings.Fields(g.who.Person), names)
	for i := range min(len(some), len(may)) {
		g.may[some[i]] = may[i]
	}
	if silent != "" { // one that does not answer is not asked again for this
		g.silent, g.left = append(g.silent, Silent{Documents, silent}), 0
	}
	return documents[len(some):]
}

// ask finds out about all of them. Those for which there is no question left are a no.
func (g *gate) ask(ctx context.Context, sources []int64) error {
	open, err := g.looks(ctx, sources)
	if err != nil {
		return err
	}
	for len(open) > 0 && g.left > 0 && g.rights != nil {
		open = g.asks(ctx, open)
	}
	for _, id := range open {
		g.may[id] = false
	}
	return nil
}

// first asks for the best of a ranking, and says whether some were refused: then the ranking is another one.
func (g *gate) first(ctx context.Context, ranked []*found) (refused bool, err error) {
	ids := make([]int64, len(ranked))
	for i, f := range ranked {
		ids[i] = f.source
	}
	best, err := g.looks(ctx, ids[:min(len(ids), RightsAtOnce)])
	if err != nil || len(best) == 0 {
		return false, err
	}
	open, err := g.looks(ctx, ids)
	if err != nil {
		return false, err
	}
	if g.best > 0 && g.left > 0 && g.rights != nil {
		g.best--
		open = open[:len(open)-len(g.asks(ctx, open))]
	} else {
		for _, id := range open {
			g.may[id] = false
		}
	}
	return slices.ContainsFunc(open, func(id int64) bool { return !g.may[id] }), nil
}

// settled asks another store with all that could be for this reader, and the source for each document of others in what comes
// back, until none is left of which nobody knows. It gives what may be used for the answer: what everybody sees and the documents
// for which there was a yes. So many questions as keep are left for what comes after.
func (g *gate) settled(ctx context.Context, keep int, ask func(Seen) (sources []int64, err error)) (Seen, error) {
	for again := true; again; {
		sources, err := ask(Seen{Sets: slices.Concat(g.open, g.closed), Not: g.known(false)})
		if err != nil {
			return Seen{}, err
		}
		fresh, err := g.looks(ctx, sources)
		if err != nil {
			return Seen{}, err
		}
		again = false
		for len(fresh) > 0 && g.left > keep && g.rights != nil {
			fresh, again = g.asks(ctx, fresh), true
		}
	}
	return Seen{Sets: g.open, May: g.known(true)}, nil
}

// vouches takes back that a word is known, when only documents have it for which nobody has said yes.
func (g *gate) vouches(ctx context.Context, words []asked, ranked []*found) error {
	for i := range words {
		w := &words[i]
		if w.in == 0 || slices.ContainsFunc(ranked, func(f *found) bool {
			return g.may[f.source] && slices.ContainsFunc(f.passages, func(s scored) bool { return s.has&(1<<i) != 0 })
		}) {
			continue
		}
		in, err := g.MemoryRepository.Words(ctx, g.open, w.forms)
		if err != nil {
			return err
		}
		if len(in) == 0 {
			w.in = 0
		}
	}
	return nil
}

// Sources implements persistence.MemoryRepository, and the others below do so too.
func (g *gate) Sources(ctx context.Context, sets []int64, q persistence.MemorySourceQuery) ([]persistence.MemorySource, error) {
	all, err := g.MemoryRepository.Sources(ctx, sets, q)
	return through(ctx, g, all, err, func(s persistence.MemorySource) int64 { return s.ID })
}

func (g *gate) Passages(ctx context.Context, sets, ids []int64, source int64) ([]persistence.MemoryPassage, error) {
	all, err := g.MemoryRepository.Passages(ctx, sets, ids, source)
	return through(ctx, g, all, err, func(p persistence.MemoryPassage) int64 { return p.Source })
}

func (g *gate) Relations(ctx context.Context, sets []int64, q persistence.MemoryRelationQuery) ([]persistence.MemoryRelation, error) {
	return asMany(q.Limit, func(limit int) (all []persistence.MemoryRelation, full bool, err error) {
		q.Limit = limit
		all, err = g.MemoryRepository.Relations(ctx, sets, q)
		full = len(all) == limit
		all, err = through(ctx, g, all, err, func(r persistence.MemoryRelation) int64 { return r.Source })
		return all, full, err
	})
}

// asMany gives as many of the first as are wanted, 0 is all. What is refused takes the place of none: then there is asked for more.
func asMany[T any](limit int, ask func(limit int) (may []T, full bool, err error)) ([]T, error) {
	if limit == 0 {
		all, _, err := ask(0)
		return all, err
	}
	for more := max(limit, RightsAtOnce); ; more *= 4 {
		if all, full, err := ask(more); err != nil || !full || len(all) >= limit {
			return all[:min(len(all), limit)], err
		}
	}
}

func (g *gate) Reading(ctx context.Context, sets []int64, source int64) ([]byte, error) {
	if err := g.ask(ctx, []int64{source}); err != nil || !g.may[source] {
		return nil, err
	}
	return g.MemoryRepository.Reading(ctx, sets, source)
}

func through[T any](ctx context.Context, g *gate, all []T, err error, source func(T) int64) ([]T, error) {
	if err != nil {
		return nil, err
	}
	of := make([]int64, len(all))
	for i, t := range all {
		of[i] = source(t)
	}
	if err := g.ask(ctx, of); err != nil {
		return nil, err
	}
	return slices.DeleteFunc(all, func(t T) bool { return !g.may[source(t)] }), nil
}

// Steps is for whoever follows relations, and that one says itself which documents may be read, see walk.go.
func (g *gate) Steps(ctx context.Context, project string, sets, sources []int64, addresses, kinds []string) ([]persistence.MemoryStep, error) {
	all, err := g.MemoryRepository.Steps(ctx, project, sets, sources, addresses, kinds)
	return through(ctx, g, all, err, func(s persistence.MemoryStep) int64 { return s.Source })
}

// Find gives passages without their text, for the ranking. So nobody is asked for them, and only what was refused is left out.
func (g *gate) Find(ctx context.Context, sets []int64, groups [][]string, limit int) ([]persistence.MemoryPassage, error) {
	return asMany(limit, func(limit int) (all []persistence.MemoryPassage, full bool, err error) {
		all, err = g.MemoryRepository.Find(ctx, sets, groups, limit)
		full = len(all) == limit
		return slices.DeleteFunc(all, func(p persistence.MemoryPassage) bool { may, known := g.may[p.Source]; return known && !may }), full, err
	})
}

// Words counts without what was refused.
func (g *gate) Words(ctx context.Context, sets []int64, words []string) (map[string]int, error) {
	in, err := g.MemoryRepository.Words(ctx, sets, words)
	if err != nil {
		return nil, err
	}
	for id, may := range g.may {
		if may {
			continue
		}
		passages, err := g.MemoryRepository.Passages(ctx, sets, nil, id)
		if err != nil {
			return nil, err
		}
		for _, p := range passages {
			terms := strings.Fields(p.Terms)
			for _, w := range words {
				if in[w] > 0 && slices.Contains(terms, w) {
					if in[w]--; in[w] == 0 {
						delete(in, w)
					}
				}
			}
		}
	}
	return in, nil
}
