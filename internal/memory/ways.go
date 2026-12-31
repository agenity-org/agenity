package memory

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/agenity-org/agenity/internal/persistence"
)

// Far is a question over several steps: what does this belong to, though no text says both.
type Far struct {
	From string // as Related takes it
	// To is what is looked for: a kind of source (rule, decision, ticket …), a sort of name (company, law, number), or one thing by
	// its address or its name. A rule is also a law that is named and is not here.
	To string
	// Through is what the way has to go through: as To, "" for anything.
	Through string
	Kinds   []string // only relations of these kinds, none for all that say something about a text
	Steps   int      // at most, 0 for the usual
	Limit   int
}

// Journey is the answer.
type Journey struct {
	Thing Thing `json:"thing"`
	Ways  []Way `json:"ways"`
	More  int   `json:"more,omitempty"` // that many others were found, and there can be more than these
	// By is the store that has followed the relations.
	By     string   `json:"by"`
	Silent []Silent `json:"silent,omitempty"`
}

// Way is how something is reached: each step is a sentence with its source, its place and its page.
type Way struct {
	To      Thing  `json:"to"`
	Through *Thing `json:"through,omitempty"`
	Steps   []Line `json:"steps"`
}

const (
	usualSteps = 4
	MostSteps  = 6
	usualWays  = 8
	mostWays   = 200 // that are asked for, of which the best are shown
)

// ErrNoEnd is for a question whose end or middle nobody understands.
var ErrNoEnd = errors.New("say what is looked for: a kind (rule, decision, lesson, text, ticket, change, commit), a sort of name (company, law, number), or the id of one thing")

// far are the kinds of relations that are followed when nobody names any: those that say something about a text. A word that two
// contracts explain and a commit that changed twenty files bring everything together with everything.
var far = slices.DeleteFunc(slices.Clone(Kinds), func(kind string) bool {
	return kind == Defines || kind == Changes || kind == Shown || kind == Called
})

// Ways follows relations over several steps.
func (k *Keeper) Ways(ctx context.Context, who Reader, q Far) (*Journey, error) {
	k, _, ids, err := k.sees(ctx, who)
	if err != nil {
		return nil, err
	}
	p, _, _ := k.of(who.Project).now()
	a, ok := p.names(q.From)
	if !ok || len(ids) == 0 {
		return nil, ErrNotHere
	}
	if a, err = k.unnamed(ctx, ids, a); err != nil {
		return nil, err
	}
	s, err := k.one(ctx, ids, p.alias(a.Now()))
	if err != nil {
		return nil, err
	}
	out := &Journey{Thing: k.missing(p, a.Now()), Ways: []Way{}}
	if s != nil {
		out.Thing = k.thing(p, *s)
	} else {
		of, err := k.o.Store.Relations(ctx, ids, persistence.MemoryRelationQuery{To: p.alias(a.Now()), Limit: 1})
		if err != nil {
			return nil, err
		}
		if len(of) == 0 && (!out.Thing.There || a.Kind == Message) {
			return nil, ErrNotHere
		}
		if len(of) > 0 {
			out.Thing.Title = cmp.Or(labelOf(out.Thing.Title, of[0].Quote), out.Thing.Title)
			out.Thing.There = true
		}
	}
	w := Walk{Project: who.Project, From: p.onWay(a.Now()), Kinds: far, Limit: mostWays + 1} // one more, to know that these are not all
	if s != nil {
		w.From = p.onWay(s.Address)
	}
	if len(q.Kinds) > 0 {
		w.Kinds = slices.DeleteFunc(slices.Clone(q.Kinds), func(kind string) bool { return kind == Called })
	}
	q.Steps = min(cmp.Or(max(q.Steps, 0), usualSteps), MostSteps)
	q.Limit = min(cmp.Or(max(q.Limit, 0), usualWays), mostWays)
	w.Steps = q.Steps
	if w.Through, err = k.end(ctx, ids, p, q.Through); err != nil {
		return nil, err
	}
	if w.To, err = k.end(ctx, ids, p, q.To); err != nil {
		return nil, err
	}
	if w.To.none() {
		return nil, ErrNoEnd
	}
	asked := []Walk{w}
	if len(w.To.Kinds) == 1 && w.To.Kinds[0] == Rule { // a law that a document names is one too, also when its text is not here
		w.To = End{Sort: Law}
		asked = append(asked, w)
	}
	for _, w := range asked {
		ways, err := k.follow(ctx, ids, p, w, out)
		if err != nil {
			return nil, err
		}
		out.Ways = append(out.Ways, ways...)
	}
	if g, is := k.o.Store.(*gate); is {
		out.Silent = append(out.Silent, g.silent...)
	}
	// One of a law and one of its text are the same. The home has put them in their order.
	slices.SortStableFunc(out.Ways, func(a, b Way) int { return cmp.Compare(len(a.Steps), len(b.Steps)) })
	had := map[[2]string]bool{}
	out.Ways = slices.DeleteFunc(out.Ways, func(w Way) bool {
		is := [2]string{w.To.ID}
		if w.Through != nil {
			is[1] = w.Through.ID
		}
		twice := had[is]
		had[is] = true
		return twice
	})
	out.More = max(0, len(out.Ways)-q.Limit)
	out.Ways = out.Ways[:min(len(out.Ways), q.Limit)]
	return out, nil
}

// end reads what somebody calls the end of a way.
func (k *Keeper) end(ctx context.Context, ids []int64, p Project, said string) (e End, err error) {
	switch said = strings.TrimSpace(said); {
	case said == "":
	case said == Text:
		e.Kinds = []string{Text, Rule}
	case slices.Contains([]string{Decision, Lesson, Rule, Ticket, Change, Commit}, said):
		e.Kinds = []string{said}
	case slices.Contains(Sorts, said):
		e.Sort = said
	default:
		a, is := p.names(said)
		if !is {
			return e, ErrNoEnd
		}
		if a, err = k.unnamed(ctx, ids, a); err != nil {
			return e, err
		}
		e.At = []string{p.onWay(a.Now())}
	}
	return e, nil
}

// follow asks one home, and reads what the relations say that it has found.
func (k *Keeper) follow(ctx context.Context, ids []int64, p Project, w Walk, out *Journey) ([]Way, error) {
	home, index, why := k.waysHome(ctx, w.Project, w.Steps)
	w.Index = index
	if home != nil {
		ways, whole, err := k.allowed(ctx, ids, p, home, w)
		if err == nil && whole {
			out.By = home.Name()
			return ways, nil
		}
		if err != nil {
			if ctx.Err() != nil {
				return nil, err
			}
			why = k.ways.fails(err)
		}
	}
	if why != "" && !slices.ContainsFunc(out.Silent, func(s Silent) bool { return s.Why == why }) {
		out.Silent = append(out.Silent, Silent{Relations, why})
	}
	out.By = OwnStore
	ways, _, err := k.allowed(ctx, ids, p, own{raw(k.o.Store), func(address string) Project { is, _, _ := k.of(address).now(); return is }}, w)
	return ways, err
}

// Relations is the origin in Journey.Silent, and OwnStore is Agenity's own database in Journey.By.
const (
	Relations = "relations"
	OwnStore  = "Agenity's own database"
)

// allowed asks a home with what this reader may have as a part of the question. For documents that lie elsewhere the source is
// asked first (docs/adr/0050): those on the ways that there could be. The last question names only documents for which it has said
// yes, so the answer is the same as if the others were not here. whole is false when the home has given something that does not
// hold any more.
func (k *Keeper) allowed(ctx context.Context, ids []int64, p Project, home Ways, w Walk) (ways []Way, whole bool, err error) {
	g, gated := k.o.Store.(*gate)
	if w.Seen = (Seen{Sets: ids}); gated {
		if err := g.along(ctx, home, &w); err != nil {
			return nil, false, err
		}
	}
	trails, err := home.Ways(ctx, w)
	if err != nil {
		return nil, false, err
	}
	var all []int64
	for _, t := range trails {
		all = append(all, t.Way...)
	}
	says := map[int64]persistence.MemoryRelation{}
	slices.Sort(all)
	for some := range slices.Chunk(slices.Compact(all), 500) {
		found, err := k.o.Store.Relations(ctx, ids, persistence.MemoryRelationQuery{IDs: some})
		if err != nil {
			return nil, false, err
		}
		for _, r := range found {
			says[r.ID] = r
		}
	}
	var held [][]persistence.MemoryRelation
	var through []string
	var used []persistence.MemoryRelation
	whole = true
	for _, t := range trails {
		way, is := p.holds(w, t, says)
		if whole = whole && is; is {
			held, through, used = append(held, way), append(through, t.Through), append(used, way...)
		}
	}
	by, err := k.byName(ctx, ids, targets(used))
	if err != nil {
		return nil, false, err
	}
	shows, err := k.pen(ctx, ids, p, by, used)
	if err != nil {
		return nil, false, err
	}
	for i, way := range held {
		one := Way{}
		at := w.From
		for _, r := range way {
			from := p.onWay(r.From) == at
			next, here := r.From, r.Target
			if from {
				next, here = r.Target, r.From
			}
			if through[i] == at {
				t, _ := shows.thing(here, r)
				one.Through = &t
			}
			one.To, _ = shows.thing(next, r)
			if at = p.onWay(next); r.Kind == Called {
				continue // both are the same thing
			}
			line, is := shows.line(r)
			if !is {
				return nil, false, fmt.Errorf("a relation without its source: %d", r.ID)
			}
			one.Steps = append(one.Steps, line)
		}
		if len(one.Steps) > 0 {
			ways = append(ways, one)
		}
	}
	return ways, whole, nil
}

// holds checks a way against what the texts say now: each relation begins where the one before it has ended, from the thing that
// was asked for to the end. A home says only numbers, and one that is behind can say wrong ones.
func (p Project) holds(w Walk, t Trail, says map[int64]persistence.MemoryRelation) (way []persistence.MemoryRelation, is bool) {
	at, passed := w.From, t.Through == ""
	for i, id := range t.Way {
		r, there := says[id]
		if !there || r.Kind != Called && !slices.Contains(w.Kinds, r.Kind) {
			return nil, false
		}
		switch from, to := p.onWay(r.From), p.onWay(r.Target); at {
		case from:
			at = to
		case to:
			at = from
		default:
			return nil, false
		}
		passed = passed || i < len(t.Way)-1 && at == t.Through
		way = append(way, r)
	}
	return way, passed && len(way) > 0 && at == t.To
}

// along asks for the documents of others on all ways that there could be.
func (g *gate) along(ctx context.Context, home Ways, w *Walk) error {
	possible := *w
	seen, err := g.settled(ctx, 0, func(seen Seen) (sources []int64, err error) {
		possible.Seen = seen
		trails, err := home.Ways(ctx, possible)
		if err != nil {
			return nil, err
		}
		var all []int64
		for _, t := range trails {
			all = append(all, t.Way...)
		}
		slices.Sort(all)
		for some := range slices.Chunk(slices.Compact(all), 500) {
			says, err := g.MemoryRepository.Relations(ctx, seen.Sets, persistence.MemoryRelationQuery{IDs: some})
			if err != nil {
				return nil, err
			}
			for _, r := range says {
				sources = append(sources, r.Source)
			}
		}
		return sources, nil
	})
	w.Seen = seen
	return err
}

// known are the sources of which it is known that this reader may have them, or may not.
func (g *gate) known(may bool) (all []int64) {
	for id, is := range g.may {
		if is == may {
			all = append(all, id)
		}
	}
	slices.Sort(all)
	return all
}
