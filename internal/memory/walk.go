package memory

import (
	"cmp"
	"context"
	"regexp"
	"slices"
	"strings"

	"github.com/agenity-org/agenity/internal/persistence"
)

// Relations over several steps (docs/adr/0061): which rules touch this contract, through which suppliers. Who follows them is
// a home: Agenity's own database, which is here, or a Neo4j that is filled from it. Both understand the same Walk and give
// the same ways. Neither says a sentence: that is read from the own database, for whoever asks.

// The sorts of a name. What a document names it by a rule, and the rule says which sort it is.
const (
	Company = "company"
	Law     = "law"
	Number  = "number" // of a contract, an order, an invoice
)

// Sorts are all of them.
var Sorts = []string{Company, Law, Number}

// Walk is a question to a home. Addresses are without version and place, and a pull request is called as its ticket.
type Walk struct {
	Index   string // under which another store keeps what it was given
	Project string
	From    string
	Through End // something on the way, neither its begin nor its end. None when it is empty
	To      End
	Kinds   []string // of relations. That a document has a name is always one of them
	Steps   int      // at most. A thing and its name are one, so it is no step from one to the other
	Limit   int
	Seen    Seen
}

// End is what a way leads to, by one of these.
type End struct {
	Kinds []string // of sources, as kindFor says it
	Sort  string   // of a name, as one of the relations to it says it
	At    []string // addresses
}

func (e End) none() bool { return len(e.Kinds) == 0 && e.Sort == "" && len(e.At) == 0 }

// Seen is what may be used for the answer: what these sets see and these sources, but none of Not. It is part of the question, so
// that nothing else has a part in the answer, not even in how the ways are ordered.
type Seen struct {
	Sets []int64
	May  []int64
	Not  []int64
}

func (s Seen) uses(source int64) bool { return !slices.Contains(s.Not, source) }

// Trail is one of the shortest ways to an end: its relations in their order. There is one for each end and each thing on the way.
type Trail struct {
	Through string // an address, "" when none was asked for
	To      string
	Way     []int64
}

// Ways follows relations. The nearest end is first, then what is named least on the way.
type Ways interface {
	Ways(ctx context.Context, w Walk) ([]Trail, error)
}

// MostThrough are the things on the way that are looked at: the nearest, and of them those that are named least. A company that
// stands in every contract says little.
const MostThrough = 50

// rulesOf are the titles of documents that tell somebody what to do. They are rules as much as AGENTS.md is one.
var rulesOf = regexp.MustCompile(`(?i)\b(?:act|law|directive|regulations?|polic(?:y|ies)|guidelines?|codes? of (?:conduct|practice)|rules|rulebook|bylaws|charter|requirements|standards?|\p{L}*gesetz|\p{L}*verordnung|\p{L}*richtlinien?|\p{L}*ordnung|\p{L}*satzung|\p{L}*vorschrift(?:en)?|\p{L}*politika(?:sı)?|kanunu?|yönetmeli(?:k|ği)|yönerge(?:si)?)(?:\P{L}|$)|(?:^|\P{L})(?:ال)?(?:قانون|لائحة|نظام|سياسة|ضوابط|تعليمات)(?:\P{L}|$)`)

// toldIn are texts that speak of a rule, and are none.
var toldIn = regexp.MustCompile(`(?i)^\s*(?:minutes|notes?|reports?|letter|summary|comments?|review|protokoll|bericht|notiz(?:en)?|brief|rapor|محضر|تقرير)\b`)

// kindFor is what a source is at the end of a way.
func kindFor(address, kind, title string) string {
	if kind == Text && !strings.HasPrefix(address, Ticket+":") && rulesOf.MatchString(title) && !toldIn.MatchString(title) {
		return Rule
	}
	return kind
}

// lawKey is how calledIn writes the name of a law.
var lawKey = regexp.MustCompile(`^(?:eu \d+/\d+|tr \d+|.+ (?:act|code|law) \d{4}|\p{Arabic}+ \d+/\d{4})$`)

// sortFor is what a relation says that its end is.
func sortFor(target, madeBy string) string {
	a, _ := ParseAddress(target)
	switch {
	case a.Kind != Name:
	case madeBy == "rule:company":
		return Company
	case strings.HasPrefix(a.Name, "no. "):
		return Number
	case lawKey.MatchString(a.Name):
		return Law
	}
	return ""
}

// onWay is an address as it is called on a way. The numbers of tickets and pull requests are one row at most servers.
func (p Project) onWay(address string) string {
	if n, is := strings.CutPrefix(address, Change+":"); is && !p.apart {
		return Ticket + ":" + n
	}
	return address
}

// own follows the relations in Agenity's own database, step by step.
type own struct {
	store   persistence.MemoryRepository // without a gate: Walk.Seen says what may be used
	project func(address string) Project
}

// edge is a relation on the way.
type edge struct {
	id       int64
	from, to string
	kind     string
	sort     string
}

func (e edge) other(at string) string {
	if e.from == at {
		return e.to
	}
	return e.from
}

type walker struct {
	own
	p     Project
	w     Walk
	at    map[string][]edge // what is known of a thing: its relations, from it and to it
	calls map[string][]edge // and its names, or who has this name
	kinds map[string]string // of the sources that were seen
	all   []int64           // every set of the project, for Walk.Seen.May
}

func (o own) Ways(ctx context.Context, w Walk) ([]Trail, error) {
	w.Kinds = slices.DeleteFunc(slices.Clone(w.Kinds), func(kind string) bool { return kind == Called })
	k := &walker{own: o, p: o.project(w.Project), w: w, at: map[string][]edge{}, calls: map[string][]edge{}, kinds: map[string]string{}}
	if len(w.Seen.May) > 0 {
		sets, err := o.store.Sets(ctx, w.Project)
		if err != nil {
			return nil, err
		}
		for _, s := range sets {
			k.all = append(k.all, s.ID)
		}
	}
	if w.Through.none() {
		ends, err := k.goes(ctx, w.From, nil, w.Steps, w.Limit, w.To)
		if err != nil {
			return nil, err
		}
		trails := make([]Trail, 0, len(ends))
		for _, e := range ends[:min(len(ends), w.Limit)] {
			trails = append(trails, Trail{To: e.thing, Way: ids(e.way)})
		}
		return trails, nil
	}
	through, err := k.goes(ctx, w.From, nil, w.Steps-1, MostThrough, w.Through)
	if err != nil {
		return nil, err
	}
	things := make([]string, len(through))
	for i, t := range through {
		things[i] = t.thing
	}
	if err := k.ask(ctx, things, false); err != nil {
		return nil, err
	}
	type ranked struct {
		Trail
		steps, common int
	}
	named := map[string]int{}
	for _, t := range things {
		for _, e := range k.at[t] {
			if e.to == t {
				named[t]++
			}
		}
	}
	slices.SortStableFunc(through, func(a, b reached) int {
		return cmp.Or(cmp.Compare(a.steps, b.steps), cmp.Compare(named[a.thing], named[b.thing]), cmp.Compare(a.thing, b.thing))
	})
	var all []ranked
	for _, t := range through[:min(len(through), MostThrough)] {
		before, at := []string{w.From}, w.From
		for _, e := range t.way[:len(t.way)-1] {
			at = e.other(at)
			before = append(before, at)
		}
		ends, err := k.goes(ctx, t.thing, before, w.Steps-t.steps, w.Limit, w.To)
		if err != nil {
			return nil, err
		}
		for _, e := range ends {
			all = append(all, ranked{Trail{t.thing, e.thing, ids(slices.Concat(t.way, e.way))}, t.steps + e.steps, named[t.thing]})
		}
	}
	slices.SortStableFunc(all, func(a, b ranked) int {
		return cmp.Or(cmp.Compare(a.steps, b.steps), cmp.Compare(a.common, b.common), cmp.Compare(a.Through, b.Through), cmp.Compare(a.To, b.To))
	})
	trails := make([]Trail, 0, len(all))
	for _, r := range all[:min(len(all), w.Limit)] {
		trails = append(trails, r.Trail)
	}
	return trails, nil
}

func ids(way []edge) []int64 {
	all := make([]int64, len(way))
	for i, e := range way {
		all[i] = e.id
	}
	return all
}

// reached is an end with its way.
type reached struct {
	thing string
	way   []edge
	steps int // the relations on it without the names
}

// goes looks around a thing, one step further each time, and gives the nearest things that are an end, at least so many
// when there are. Nothing of not lies on the way.
func (k *walker) goes(ctx context.Context, from string, not []string, steps, limit int, end End) (all []reached, err error) {
	type hop struct {
		before string
		by     edge
	}
	came := map[string]hop{from: {}}
	for _, n := range not {
		came[n] = hop{}
	}
	way := func(to string) (way []edge) {
		for at := to; at != from; at = came[at].before {
			way = append(way, came[at].by)
		}
		slices.Reverse(way)
		return way
	}
	// also adds what is the same as these things: the names of a document, and the document that has a name when it is the only one.
	also := func(level []string) ([]string, error) {
		for i := 0; i < len(level); {
			fresh := level[i:]
			i = len(level)
			if err := k.ask(ctx, fresh, true); err != nil {
				return nil, err
			}
			var names []string
			for _, at := range fresh {
				for _, e := range k.calls[at] {
					names = append(names, e.to)
				}
			}
			if err := k.ask(ctx, names, true); err != nil {
				return nil, err
			}
			for _, at := range fresh {
				for _, e := range k.calls[at] {
					to := e.other(at)
					if _, was := came[to]; !was && len(k.calls[e.to]) == 1 { // a name of two says of neither that it is the one
						came[to] = hop{at, e}
						level = append(level, to)
					}
				}
			}
		}
		return level, nil
	}
	level, err := also([]string{from})
	if err != nil {
		return nil, err
	}
	for step := 1; len(level) > 0 && step <= steps && len(all) < limit; step++ {
		if err := k.ask(ctx, level, false); err != nil {
			return nil, err
		}
		var next []string
		for _, at := range level {
			for _, e := range k.at[at] {
				to := e.other(at)
				if _, was := came[to]; !was {
					came[to] = hop{at, e}
					next = append(next, to)
				}
			}
		}
		if level, err = also(next); err != nil {
			return nil, err
		}
		is, err := k.ends(ctx, end, level)
		if err != nil {
			return nil, err
		}
		var here []reached
		for _, to := range level {
			if is(to) {
				here = append(here, reached{to, way(to), step})
			}
		}
		slices.SortFunc(here, func(a, b reached) int { return cmp.Compare(a.thing, b.thing) })
		all = append(all, here...)
	}
	return all, nil
}

// ends says which of these things are the end that is looked for.
func (k *walker) ends(ctx context.Context, end End, things []string) (is func(string) bool, err error) {
	switch {
	case len(end.At) > 0:
		return func(t string) bool { return slices.Contains(end.At, t) }, nil
	case len(end.Kinds) > 0:
		return func(t string) bool { return slices.Contains(end.Kinds, k.kinds[t]) }, k.kindsOf(ctx, things)
	}
	names := slices.DeleteFunc(slices.Clone(things), func(t string) bool { return !strings.HasPrefix(t, Name+":") })
	is = func(t string) bool {
		of := func(e edge) bool { return e.to == t && e.sort == end.Sort }
		return slices.ContainsFunc(k.at[t], of) || slices.ContainsFunc(k.calls[t], of)
	}
	return is, k.ask(ctx, names, false)
}

// ask reads the relations of these things: with names what they are called and who is called so, or else all others.
func (k *walker) ask(ctx context.Context, things []string, names bool) error {
	into, kinds := k.at, k.w.Kinds
	if names {
		into, kinds = k.calls, []string{Called}
	}
	var addresses []string
	fresh := map[string]bool{}
	for _, t := range things {
		if _, known := into[t]; !known && !fresh[t] {
			fresh[t] = true
			addresses = append(addresses, k.p.alias(t)...)
		}
	}
	if len(addresses) == 0 {
		return nil
	}
	steps, err := k.store.Steps(ctx, k.w.Project, k.w.Seen.Sets, k.w.Seen.May, addresses, kinds)
	if err != nil {
		return err
	}
	slices.SortFunc(steps, func(a, b persistence.MemoryStep) int { return cmp.Compare(a.ID, b.ID) })
	type once struct {
		at       string
		from, to string
		kind     string
	}
	had := map[once]bool{} // a source can say the same twice: its first sentence counts
	for t := range fresh {
		into[t] = nil
	}
	for _, s := range steps {
		e := edge{s.ID, k.p.onWay(s.From), k.p.onWay(s.Target), s.Kind, sortFor(s.Target, s.MadeBy)}
		if e.from == e.to || !k.w.Seen.uses(s.Source) {
			continue
		}
		k.kinds[e.from] = kindFor(s.From, s.Is, s.Title)
		for _, at := range []string{e.from, e.to} {
			if o := (once{at, e.from, e.to, e.kind}); fresh[at] && !had[o] {
				had[o] = true
				into[at] = append(into[at], e)
			}
		}
	}
	return nil
}

// kindsOf finds out what these things are that no relation has said yet: whoever says something is known already.
func (k *walker) kindsOf(ctx context.Context, things []string) error {
	var addresses []string
	for _, t := range things {
		if _, known := k.kinds[t]; known {
			continue
		}
		k.kinds[t] = "" // a name, or a file that is no source
		if a, _ := ParseAddress(t); a.Kind != Name && a.Kind != Term {
			addresses = append(addresses, k.p.alias(t)...)
		}
	}
	if len(addresses) == 0 {
		return nil
	}
	note := func(sets []int64, may func(id int64) bool) error {
		for some := range slices.Chunk(addresses, 500) {
			found, err := k.store.Sources(ctx, sets, persistence.MemorySourceQuery{Addresses: some})
			if err != nil {
				return err
			}
			for _, s := range found {
				if may(s.ID) && k.w.Seen.uses(s.ID) {
					k.kinds[k.p.onWay(s.Address)] = kindFor(s.Address, s.Kind, s.Title)
				}
			}
		}
		return nil
	}
	if err := note(k.w.Seen.Sets, func(int64) bool { return true }); err != nil || len(k.w.Seen.May) == 0 {
		return err
	}
	return note(k.all, func(id int64) bool { return slices.Contains(k.w.Seen.May, id) })
}
