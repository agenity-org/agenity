package memory

import (
	"cmp"
	"context"
	"math"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/agenity-org/agenity/internal/persistence"
)

// Reader is who asks. The daemon knows it from the sign-in of a person or from the credential of an
// agent, and never from what they send.
type Reader struct {
	Project string // the one in which they ask, and which they may read
	// Person is the ID, "" when there is none: then it is what everybody sees who may read the project. When others read along it has
	// the IDs of all of them with a space between, as persistence.MemorySet.Who, and it is what every one of them may see.
	Person string
}

// sees are the sets of readers in which somebody is, and the Keeper that gives them only what they may open now. Whoever asks
// uses no other one from then on.
func (k *Keeper) sees(ctx context.Context, who Reader) (_ *Keeper, sets []persistence.MemorySet, ids []int64, err error) {
	if who.Project == "" {
		return k, nil, nil, nil
	}
	all, err := k.o.Store.Sets(ctx, who.Project)
	persons := strings.Fields(who.Person)
	for _, s := range all {
		in := strings.Fields(s.Who)
		if s.Who == persistence.Everybody || len(persons) > 0 && !slices.ContainsFunc(persons, func(p string) bool { return !slices.Contains(in, p) }) {
			sets, ids = append(sets, s), append(ids, s.ID)
		}
	}
	if g := k.gate(who, sets); len(g.closed) > 0 {
		k = k.behind(g)
	}
	return k, sets, ids, err
}

// Question is what somebody wants to know.
type Question struct {
	Words string
	Kinds []string // only sources of these kinds
	About []string // paths or addresses: what is about them comes first
	Limit int
}

// Answer has the passages, the best first. Without any, Unknown says which words no text has, and
// Near is what has only some of them: no answer, but maybe a way to one. Meant are passages that mean something near and are in
// neither list: maybe the answer in other words or in another language, and maybe nothing.
type Answer struct {
	Results []Hit      `json:"results"`
	Unknown []string   `json:"unknown,omitempty"`
	Near    []Hit      `json:"near,omitempty"`
	Meant   []Hit      `json:"meant,omitempty"`
	Silent  []Silent   `json:"not_asked,omitempty"`
	Read    *time.Time `json:"read,omitempty"` // when the repository was read the last time

	WordsAlone bool `json:"-"` // nobody finds here what says the same in other words
}

// Silent is a place that could not be asked.
type Silent struct {
	Source string `json:"source"`
	Why    string `json:"why"`
}

// Hit is a passage with its address.
type Hit struct {
	ID    string    `json:"id"`
	Title string    `json:"title"`
	Link  string    `json:"url,omitempty"`
	Kind  string    `json:"kind"`
	Head  string    `json:"head,omitempty"` // the headings above it
	Text  string    `json:"text"`
	Parts []Part    `json:"parts,omitempty"` // the same text, with the words that were asked for marked
	When  time.Time `json:"when,omitzero"`   // its source was last changed. Nothing when its source does not say so
	State string    `json:"state"`           // Current, Old, Amended or Moved
	By    *Thing    `json:"by,omitempty"`    // what holds now instead of it
	Moved []string  `json:"moved,omitempty"` // lines that it speaks of and that are not there any more
	Why   string    `json:"why,omitempty"`   // it is here though its words are not: the sentence that points to it
	Doubt string    `json:"doubt,omitempty"` // of a lesson: what speaks against it, see internal/lessons

	source persistence.MemorySource
}

// Part is a piece of a text.
type Part struct {
	Text string `json:"text"`
	Hit  bool   `json:"hit,omitempty"`
}

// States of a hit.
const (
	Current = "current"
	Old     = "replaced"
	Amended = "amended" // another document has changed this clause
	Moved   = "source-changed"
)

// The numbers of the ranking. k1 and b are the usual ones of BM25.
const (
	k1, b      = 1.2, 0.75
	headCounts = 2.5  // a word in a heading, against one in the text
	enough     = 0.5  // of the weight of the question a source has to have to be an answer
	budget     = 1500 // passages that are weighed
	closely    = 40   // of the best, whose words are looked at in their order
	pair       = 0.5  // what two words that stand together count, against one that stands alone
	deep       = 30   // sources whose relations are looked at
	cited      = 0.15 // what it counts to be named by the best hits, against 1 for the words of the best
	brought    = 0.3  // the same for a source that does not have the words itself
	shownText  = 400  // letters of a passage in an answer
	mostHits   = 20
	perSource  = 2 // passages of one source in an answer
)

// asked is a word of a question.
type asked struct {
	shown string
	forms []string
	extra bool // a second way to write the words after it: it helps and is not missed
	in    int  // how many passages have it
	idf   float64
	pairs [2]string // it with the word before it and after it in the question, also when that one is a small word
}

// wordsOf takes a question apart.
func wordsOf(text string) (all []asked) {
	raw := tokens(text, "")
	one := func(anyStops bool) {
		for i, t := range raw {
			plain := fold(text[t.from:t.to])
			extra := i+1 < len(raw) && raw[i+1].from < t.to
			if !extra && (stopsAnywhere(plain) || !anyStops && slices.Contains(asking, plain)) {
				continue
			}
			var pairs [2]string
			if i > 0 && raw[i-1].to <= t.from {
				pairs[0] = fold(text[raw[i-1].from:raw[i-1].to]) + " " + plain
			}
			if i+1 < len(raw) && !extra {
				pairs[1] = plain + " " + fold(text[raw[i+1].from:raw[i+1].to])
			}
			a := asked{pairs: pairs, shown: text[t.from:t.to], forms: forms(strings.ReplaceAll(text[t.from:t.to], "_", "")), extra: extra}
			if len(a.forms) > 0 && !slices.ContainsFunc(all, func(o asked) bool { return slices.Equal(o.forms, a.forms) }) {
				all = append(all, a)
			}
		}
	}
	if one(false); len(all) == 0 {
		one(true)
	}
	return all[:min(len(all), 24)]
}

// found is a source while it is weighed.
type found struct {
	source   int64
	passages []scored
	score    float64
	cover    float64
	why      string
	place    string // the clause that was asked for by its number
}

type scored struct {
	persistence.MemoryPassage
	score float64
	words float64 // of it, what the words count each for itself
	has   uint32  // the words of the question, a bit for each
}

// Search finds the passages that answer a question.
func (k *Keeper) Search(ctx context.Context, who Reader, q Question) (*Answer, error) {
	answer := &Answer{Results: []Hit{}}
	k, sets, ids, err := k.sees(ctx, who)
	if err != nil {
		return nil, err
	}
	if err := k.howNew(ctx, who, answer); err != nil {
		return nil, err
	}
	if q.Limit <= 0 {
		q.Limit = 5
	}
	q.Limit = min(q.Limit, mostHits)
	q.Words = short(clean(q.Words), 2000)
	p, _, _ := k.of(who.Project).now()

	// What the question names goes there directly.
	rest, named := q.Words, []Address{}
	for _, f := range slices.Backward(p.cites(Address{}, nil, q.Words, "", p.pointers(Address{}, q.Words))) {
		if f.at.Kind != Name && f.rule != "clause" { // the words of a name are looked for too
			rest = rest[:f.from] + " " + rest[f.to:]
		} else if f.at, err = k.unnamed(ctx, ids, f.at); err != nil {
			return nil, err
		}
		if f.at.Kind != Name {
			named = append([]Address{f.at}, named...)
		}
	}
	var about []string
	for _, a := range q.About {
		if at, ok := p.names(a); ok {
			about = append(about, at.Now())
		}
	}
	var words []asked
	var ranked []*found
	g, gated := k.o.Store.(*gate)
	for again := true; again; { // until nobody refuses one of the best
		words = wordsOf(rest)
		if ranked, err = k.weigh(ctx, sets, ids, words, q.Kinds); err != nil {
			return nil, err
		}
		if again = gated; gated {
			if again, err = g.first(ctx, ranked); err != nil {
				return nil, err
			}
		}
	}
	if gated {
		if err := g.vouches(ctx, words, ranked); err != nil {
			return nil, err
		}
		defer func() { answer.Silent = append(answer.Silent, g.silent...) }()
	}
	near, err := k.near(ctx, ids, who.Project, q.Words, q.Kinds, answer)
	if err != nil {
		return nil, err
	}
	lift(near, ranked)
	answers := slices.DeleteFunc(slices.Clone(ranked), func(f *found) bool { return f.cover < enough })
	for _, w := range words {
		if w.in == 0 && !w.extra {
			answer.Unknown = append(answer.Unknown, w.shown)
		}
	}
	if len(answers) > 0 || len(named) > 0 || len(about) > 0 {
		answers, err = k.relate(ctx, ids, p, answers, named, about, q.Kinds)
		if err != nil {
			return nil, err
		}
	}
	if len(answers) > 0 {
		answer.Unknown = nil
		answer.Results, err = k.show(ctx, ids, p, answers, words, q.Limit)
	} else {
		answer.Near, err = k.show(ctx, ids, p, ranked[:min(len(ranked), 3)], words, 3)
	}
	if err != nil {
		return nil, err
	}
	return answer, k.besides(ctx, ids, p, near, words, answer)
}

// Starting says of all that a project has that it could not be asked, because its Git server starts.
func Starting() []Silent {
	const why = "The Git server of this project is starting. What it has is read in a moment."
	return []Silent{{Repository, why}, {Tickets, why}}
}

// howNew says what was not asked, and when the rest was read.
func (k *Keeper) howNew(ctx context.Context, who Reader, answer *Answer) error {
	if who.Project == "" {
		return nil
	}
	origins, err := k.o.Store.Origins(ctx, who.Project)
	if err == nil {
		k.wanted(who.Project, origins)
	}
	if k.starts(who.Project) {
		answer.Silent = append(answer.Silent, Starting()...)
		return err
	}
	for _, from := range []string{Repository, Tickets} {
		if !slices.ContainsFunc(origins, func(o persistence.MemoryOrigin) bool { return o.Origin == from }) {
			answer.Silent = append(answer.Silent, Silent{from, "It has not been read yet."})
		}
	}
	for _, o := range origins {
		if o.Said != "" {
			answer.Silent = append(answer.Silent, Silent{o.Origin, o.Said})
		}
		if o.Origin == Repository && !o.Learned.IsZero() {
			answer.Read = &o.Learned
		}
	}
	return err
}

// names is what an agent or a person calls a source: its address, or the path of a file.
func (p Project) names(said string) (Address, bool) {
	if a, err := ParseAddress(said); err == nil {
		return a, true
	}
	if a := p.file(strings.TrimSpace(said)); a.Name != "" {
		return a, true
	}
	if found := p.cites(Address{}, nil, said, "", nil); len(found) == 1 { // "clause 7.3 of the Supply Agreement"
		return found[0].at, true
	}
	return Address{}, false
}

// weigh ranks the sources by the words of the question. All that it counts is what these sets see.
func (k *Keeper) weigh(ctx context.Context, sets []persistence.MemorySet, ids []int64, words []asked, kinds []string) (ranked []*found, err error) {
	passages, size := 0, 0
	for _, s := range sets {
		passages, size = passages+s.Passages, size+s.Size
	}
	if passages == 0 || len(words) == 0 {
		return nil, nil
	}
	var all []string
	for _, w := range words {
		all = append(all, w.forms...)
	}
	in, err := k.o.Store.Words(ctx, ids, all)
	if err != nil {
		return nil, err
	}
	total, half, index := 0.0, float64(size)/float64(passages), map[string]int{}
	for i := range words {
		w := &words[i]
		for _, f := range w.forms {
			w.in += in[f]
			if _, is := index[f]; !is || !w.extra {
				index[f] = i
			}
		}
		w.in = min(w.in, passages)
		w.idf = math.Log(1 + (float64(passages-w.in)+0.5)/(float64(w.in)+0.5))
		if !w.extra {
			total += w.idf
		}
	}
	candidates, err := k.candidates(ctx, ids, words)
	if err != nil {
		return nil, err
	}
	by := map[int64]*found{}
	above, below := make([]int, len(words)), make([]int, len(words))
	for _, c := range candidates {
		clear(above)
		clear(below)
		count := above
		for term := range strings.FieldsSeq(c.Terms) {
			if term == between {
				count = below
			} else if i, is := index[term]; is {
				count[i]++
			}
		}
		s := scored{MemoryPassage: c}
		for i, w := range words {
			if above[i]+below[i] == 0 {
				continue
			}
			tf := float64(below[i])/(1-b+b*float64(c.Size)/max(half, 1)) + headCounts*float64(min(above[i], 1))
			s.score += w.idf * tf * (k1 + 1) / (tf + k1)
			s.has |= 1 << i
		}
		s.words = s.score
		if by[c.Source] == nil {
			by[c.Source] = &found{source: c.Source}
			ranked = append(ranked, by[c.Source])
		}
		by[c.Source].passages = append(by[c.Source].passages, s)
	}
	if err := k.inOrder(ctx, ids, ranked, words); err != nil {
		return nil, err
	}
	for _, f := range ranked {
		slices.SortStableFunc(f.passages, func(a, b scored) int {
			return cmp.Or(cmp.Compare(b.score, a.score), cmp.Compare(a.ID, b.ID))
		})
		f.score = f.passages[0].score
		var has uint32
		for i, p := range f.passages[:min(len(f.passages), 3)] {
			if has |= p.has; i > 0 {
				f.score += 0.1 * p.score
			}
		}
		for i, w := range words {
			if !w.extra && has&(1<<i) != 0 {
				f.cover += w.idf / total
			}
		}
	}
	slices.SortStableFunc(ranked, func(a, b *found) int {
		return cmp.Or(cmp.Compare(b.score, a.score), cmp.Compare(b.source, a.source))
	})
	if len(kinds) > 0 {
		return k.only(ctx, ids, ranked, kinds)
	}
	return ranked, nil
}

// inOrder looks at the best passages once more: two words that stand together in the question and in a passage say more
// than two that stand somewhere, also when one of them is a small word ("days off", "part of the shop"). What nearly all
// of these passages have says nothing.
func (k *Keeper) inOrder(ctx context.Context, ids []int64, ranked []*found, words []asked) error {
	var best []*scored
	for _, f := range ranked {
		for i := range f.passages {
			best = append(best, &f.passages[i])
		}
	}
	slices.SortStableFunc(best, func(a, b *scored) int { return cmp.Or(cmp.Compare(b.score, a.score), cmp.Compare(a.ID, b.ID)) })
	best = best[:min(len(best), closely)]
	in, has := map[string]int{}, make([][]string, len(best))
	for _, w := range words {
		for _, p := range w.pairs {
			if p != "" {
				in[p] = 0
			}
		}
	}
	if len(best) == 0 || len(in) == 0 {
		return nil
	}
	of := make([]int64, len(best))
	for i, s := range best {
		of[i] = s.ID
	}
	texts, err := raw(k.o.Store).Passages(ctx, ids, of, 0)
	if err != nil {
		return err
	}
	for _, p := range texts {
		i, before := slices.Index(of, p.ID), ""
		for _, t := range tokens(p.Body, "") {
			word := fold(p.Body[t.from:t.to])
			both := before + " " + word
			before = word
			if _, asked := in[both]; asked && !slices.Contains(has[i], both) {
				has[i] = append(has[i], both)
				in[both]++
			}
		}
	}
	for i, s := range best {
		for _, p := range has[i] {
			s.score += pair * math.Log(float64(len(best)+1)/float64(in[p]))
		}
	}
	return nil
}

// only keeps the sources of these kinds.
func (k *Keeper) only(ctx context.Context, ids []int64, ranked []*found, kinds []string) (kept []*found, err error) {
	for some := range slices.Chunk(ranked, 200) {
		var of []int64
		for _, f := range some {
			of = append(of, f.source)
		}
		sources, err := raw(k.o.Store).Sources(ctx, ids, persistence.MemorySourceQuery{IDs: of, Kinds: kinds})
		if err != nil {
			return nil, err
		}
		for _, f := range some {
			if slices.ContainsFunc(sources, func(s persistence.MemorySource) bool { return s.ID == f.source }) {
				kept = append(kept, f)
			}
		}
		if len(kept) >= deep {
			break
		}
	}
	return kept, nil
}

// candidates are the passages worth weighing: those with all words, and those with the rare ones. A
// word that stands nearly everywhere says little, and reading all its passages would take long.
func (k *Keeper) candidates(ctx context.Context, ids []int64, words []asked) (all []persistence.MemoryPassage, err error) {
	var here []asked
	for _, w := range words {
		if w.in > 0 {
			here = append(here, w)
		}
	}
	slices.SortStableFunc(here, func(a, b asked) int { return cmp.Compare(a.in, b.in) })
	has := map[int64]bool{}
	find := func(atMost int, groups ...[]string) error {
		some, err := k.o.Store.Find(ctx, ids, groups, atMost)
		for _, p := range some {
			if !has[p.ID] {
				has[p.ID] = true
				all = append(all, p)
			}
		}
		return err
	}
	if len(here) == 0 {
		return nil, nil
	}
	var rare []string
	sum := 0
	for _, w := range here {
		if sum += w.in; sum > budget {
			break
		}
		rare = append(rare, w.forms...)
	}
	if len(rare) > 0 {
		if err := find(budget, rare); err != nil {
			return nil, err
		}
	}
	if sum <= budget { // these were all
		return all, nil
	}
	var together [][]string
	for _, w := range here {
		if !w.extra {
			together = append(together, w.forms)
		}
	}
	if len(together) > 1 {
		if err := find(budget/5, together...); err != nil {
			return nil, err
		}
	}
	for i := range min(len(here), 4) {
		for j := range i {
			if err := find(budget/5, here[j].forms, here[i].forms); err != nil {
				return nil, err
			}
		}
	}
	if len(all) == 0 {
		err = find(budget/5, here[0].forms)
	}
	return all, err
}

// relate joins what the relations say with what the words have found: what several hits point to, what
// is about the things that were named, and the decision that holds now before the one that it replaced.
func (k *Keeper) relate(ctx context.Context, ids []int64, p Project, ranked []*found, named []Address, about, kinds []string) ([]*found, error) {
	ranked = ranked[:min(len(ranked), deep)]
	by := map[int64]*found{}
	points := map[int64]float64{}
	var sources []int64
	for _, f := range ranked { // the best has 1
		by[f.source] = f
		sources = append(sources, f.source)
		points[f.source] = f.score / ranked[0].score
	}
	bring := func(id int64, with float64, why string) {
		if by[id] == nil {
			by[id] = &found{source: id, why: why}
			ranked = append(ranked, by[id])
		}
		points[id] += with
	}
	// Those that were named come first, in their order.
	for i, a := range named {
		at, err := k.one(ctx, ids, p.alias(a.Now()))
		if err != nil {
			return nil, err
		}
		if at != nil {
			bring(at.ID, 2+float64(len(named)-i), "")
			by[at.ID].place = cmp.Or(by[at.ID].place, a.Place)
		}
	}
	// Then what speaks of the things that it is about, decisions before commits.
	if len(about) > 0 {
		says, err := k.o.Store.Relations(ctx, ids, persistence.MemoryRelationQuery{To: about, Limit: 400})
		if err != nil {
			return nil, err
		}
		weight := map[int64]float64{}
		for i, r := range says {
			worth := 1.0
			if r.Kind == Changes {
				worth = 0.1
			}
			if weight[r.Source] == 0 {
				bring(r.Source, worth-float64(i)*1e-5, r.Quote)
			}
			weight[r.Source] = worth
		}
	}
	if len(sources) > 0 {
		says, err := k.o.Store.Relations(ctx, ids, persistence.MemoryRelationQuery{Of: sources, Limit: 3000})
		if err != nil {
			return nil, err
		}
		// What the best name counts more than what the others do.
		slices.SortStableFunc(says, func(a, b persistence.MemoryRelation) int { return cmp.Compare(points[b.Source], points[a.Source]) })
		type vote struct {
			from  []int64
			worth float64
			quote string
		}
		votes, most := map[string]*vote{}, 0.0
		var order []string
		names, err := k.byName(ctx, ids, targets(says))
		if err != nil {
			return nil, err
		}
		for _, r := range says {
			if is := names[r.Target]; len(is) == 1 && r.Kind != Called {
				r.Target = is[0]
			}
			if a, _ := ParseAddress(r.Target); a.Kind == Name || a.Kind == Term {
				continue
			}
			v := votes[r.Target]
			if v == nil {
				v = &vote{quote: r.Quote}
				votes[r.Target] = v
				order = append(order, r.Target)
			}
			if r.Kind != Changes && !slices.Contains(v.from, r.Source) {
				v.from = append(v.from, r.Source)
				v.worth += points[r.Source] * points[r.Source]
				most = max(most, v.worth)
			}
		}
		targets, err := k.named(ctx, ids, order)
		if err != nil {
			return nil, err
		}
		for _, t := range targets {
			switch v := votes[t.Address]; {
			case v.worth == 0:
			case by[t.ID] != nil:
				bring(t.ID, cited*v.worth/most, "")
			case len(v.from) > 1: // what only one of them names is not an answer to the question
				bring(t.ID, brought*v.worth/most, v.quote)
			}
		}
	}
	slices.SortStableFunc(ranked, func(a, b *found) int { return cmp.Compare(points[b.source], points[a.source]) })
	if len(kinds) > 0 {
		return k.only(ctx, ids, ranked, kinds)
	}
	return ranked, nil
}

// one is the first source that is there of these addresses, nil for none.
func (k *Keeper) one(ctx context.Context, ids []int64, names []string) (*persistence.MemorySource, error) {
	some, err := k.named(ctx, ids, names)
	if err != nil || len(some) == 0 {
		return nil, err
	}
	slices.SortFunc(some, func(a, b persistence.MemorySource) int {
		return cmp.Compare(slices.Index(names, a.Address), slices.Index(names, b.Address))
	})
	return &some[0], nil
}

// named are the sources with these addresses. To the store no address would mean every source.
func (k *Keeper) named(ctx context.Context, ids []int64, addresses []string) ([]persistence.MemorySource, error) {
	if len(addresses) == 0 {
		return nil, nil
	}
	return k.o.Store.Sources(ctx, ids, persistence.MemorySourceQuery{Addresses: addresses})
}

// alias are the addresses that a text can mean with one. Most Git servers count tickets and pull requests
// together, and a text calls both #57.
func (p Project) alias(address string) []string {
	if p.apart {
		return []string{address}
	}
	if n, is := strings.CutPrefix(address, Ticket+":"); is {
		return []string{address, Change + ":" + n}
	}
	if n, is := strings.CutPrefix(address, Change+":"); is {
		return []string{address, Ticket + ":" + n}
	}
	return []string{address}
}

// show makes hits of the best sources: their passages with the text around the words.
func (k *Keeper) show(ctx context.Context, ids []int64, p Project, ranked []*found, words []asked, limit int) ([]Hit, error) {
	all := ranked
	ranked = ranked[:min(len(ranked), limit)]
	hits := []Hit{}
	if len(ranked) == 0 {
		return hits, nil
	}
	var of, passages []int64
	for _, f := range ranked {
		of = append(of, f.source)
		for _, s := range f.passages[:min(len(f.passages), perSource)] {
			passages = append(passages, s.ID)
		}
	}
	sources, err := k.o.Store.Sources(ctx, ids, persistence.MemorySourceQuery{IDs: of})
	if err != nil {
		return nil, err
	}
	texts, err := k.o.Store.Passages(ctx, ids, passages, 0)
	if err != nil {
		return nil, err
	}
	states, err := k.states(ctx, ids, sources)
	if err != nil {
		return nil, err
	}
	want := map[string]bool{}
	for _, w := range words {
		for _, f := range w.forms {
			want[f] = true
		}
	}
	has := map[string]bool{}
	var add func(s persistence.MemorySource, f *found) error
	add = func(s persistence.MemorySource, f *found) error {
		if has[s.Address] {
			return nil
		}
		has[s.Address] = true
		state := states[s.Address]
		// The one that holds now stands before the one that it replaced.
		if state.by != nil && state.by.source.ID != 0 && !has[state.by.source.Address] {
			newer := &found{source: state.by.source.ID, why: state.by.Quote}
			if i := slices.IndexFunc(all, func(o *found) bool { return o.source == newer.source }); i >= 0 {
				newer.passages = all[i].passages
			}
			if err := add(state.by.source, newer); err != nil {
				return err
			}
		}
		var some []persistence.MemoryPassage
		best := func(of []persistence.MemoryPassage) {
			for _, w := range f.passages[:min(len(f.passages), perSource)] {
				if i := slices.IndexFunc(of, func(t persistence.MemoryPassage) bool { return t.ID == w.ID }); i >= 0 && (len(some) == 0 || w.words >= f.passages[0].words*2/3) {
					some = append(some, of[i])
				}
			}
		}
		if f.place == "" {
			best(texts)
		}
		if len(some) == 0 { // it came by a relation, with the words of the question or without them
			whole, err := k.o.Store.Passages(ctx, ids, nil, s.ID)
			if err != nil {
				return err
			}
			some = at(whole, f.place)
		}
		if len(some) == 0 && f.place != "" {
			best(texts)
		}
		if len(some) == 0 {
			whole, err := k.o.Store.Passages(ctx, ids, nil, s.ID)
			if err != nil {
				return err
			}
			if best(whole); len(some) == 0 && len(whole) > 0 {
				some = whole[:1]
			}
		}
		for _, t := range some {
			h := k.hit(p, s, t, want)
			h.State, h.Moved, h.Why = cmp.Or(state.name, Current), state.moved, f.why
			if state.by != nil {
				h.By = &state.by.Thing
			}
			// What changed this clause stands before it, with the sentence that says so.
			for _, c := range state.changed {
				if state.by == nil && c.of(t.Place) {
					h.State, h.By = Amended, c.at()
					if err := add(c.source, &found{source: c.source.ID, why: c.quote, place: c.place}); err != nil {
						return err
					}
				}
			}
			hits = append(hits, h)
		}
		return nil
	}
	for _, f := range ranked {
		if i := slices.IndexFunc(sources, func(s persistence.MemorySource) bool { return s.ID == f.source }); i >= 0 {
			if err := add(sources[i], f); err != nil {
				return nil, err
			}
		}
	}
	return hits, nil
}

// at are the passages of a clause.
func at(whole []persistence.MemoryPassage, place string) (some []persistence.MemoryPassage) {
	if place == "" {
		return nil
	}
	pieces := make([]piece, len(whole))
	for i, t := range whole {
		pieces[i].place = t.Place
	}
	for _, asked := range []string{place, nearest(pieces, place)} {
		for _, t := range whole {
			if asked != "" && len(some) < perSource && covers(t.Place, asked) {
				some = append(some, t)
			}
		}
		if len(some) > 0 {
			break
		}
	}
	return some
}

func (k *Keeper) hit(p Project, s persistence.MemorySource, t persistence.MemoryPassage, want map[string]bool) Hit {
	a := addressOf(s)
	a.Place = t.Place
	head := strings.TrimPrefix(strings.TrimPrefix(t.Head, s.Title), " › ")
	h := Hit{ID: a.String(), Title: s.Title, Link: k.link(p, s, t.Place), Kind: s.Kind, Head: head, When: s.Changed, source: s}
	h.Parts = around(t.Body, s.Language, want)
	for _, part := range h.Parts {
		h.Text += part.Text
	}
	return h
}

func addressOf(s persistence.MemorySource) Address {
	a, _ := ParseAddress(s.Address)
	if a.Kind == File {
		a.Version = s.Version
	}
	return a
}

// around is the part of a text with the most words of the question, and where they stand in it.
func around(text, language string, want map[string]bool) (parts []Part) {
	var marks []token
	for _, t := range tokens(text, language) {
		if want[t.term] && (len(marks) == 0 || t.from >= marks[len(marks)-1].to) {
			marks = append(marks, t)
		}
	}
	from, to := 0, len(text)
	if len([]rune(text)) > shownText {
		best, most := 0, 0
		for i := range marks {
			seen := map[string]bool{}
			for _, m := range marks[i:] {
				if m.to-marks[i].from > shownText*3/4 {
					break
				}
				seen[m.term] = true
			}
			if len(seen) > most {
				best, most = i, len(seen)
			}
		}
		if len(marks) > 0 {
			from = lineStart(text, marks[best].from)
		}
		to = from
		for n := 0; n < shownText && to < len(text); n++ {
			to++
			for to < len(text) && text[to]&0xC0 == 0x80 {
				to++
			}
		}
		if to < len(text) {
			if i := strings.LastIndexFunc(text[from:to], unicode.IsSpace); i > shownText/2 {
				to = from + i
			}
		}
	}
	put := func(s string, hit bool) {
		if s != "" {
			parts = append(parts, Part{s, hit})
		}
	}
	if from > 0 {
		put("… ", false)
	}
	at := from
	for _, m := range marks {
		if m.from >= at && m.to <= to {
			put(text[at:m.from], false)
			put(text[m.from:m.to], true)
			at = m.to
		}
	}
	put(text[at:to], false)
	if to < len(text) {
		put(" …", false)
	}
	return parts
}

// lineStart goes back to where a line or a sentence begins, a little way.
func lineStart(text string, at int) int {
	const back = 160
	near := max(0, at-back)
	for near < at && text[near]&0xC0 == 0x80 {
		near++
	}
	if i := strings.LastIndex(text[near:at], "\n"); i >= 0 {
		return near + i + 1
	}
	if i := strings.LastIndex(text[near:at], ". "); i >= 0 {
		return near + i + 2
	}
	if near == 0 {
		return 0
	}
	if i := strings.Index(text[near:at], " "); i >= 0 {
		return near + i + 1
	}
	return at
}
