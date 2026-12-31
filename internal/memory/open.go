package memory

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/agenity-org/agenity/internal/credential"
	"github.com/agenity-org/agenity/internal/persistence"
)

// ErrNotHere is for what is not there, and in the same words for what somebody may not see.
var ErrNotHere = errors.New("there is nothing with this address that you can read")

// Thing is a source, or a file that is known by its name alone.
type Thing struct {
	ID    string     `json:"id"`
	Title string     `json:"title"`
	Kind  string     `json:"kind"`
	Link  string     `json:"url,omitempty"`
	When  *time.Time `json:"when,omitempty"`
	There bool       `json:"there"` // false: a text names it, and it is not here
}

func (k *Keeper) thing(p Project, s persistence.MemorySource) Thing {
	return Thing{ID: addressOf(s).String(), Title: s.Title, Kind: s.Kind, Link: k.link(p, s, ""), When: &s.Changed, There: true}
}

// missing is a thing without a source: a file of code, or a gap.
func (k *Keeper) missing(p Project, address string) Thing {
	a, _ := ParseAddress(address)
	t := Thing{ID: address, Title: a.Name, Kind: a.Kind}
	switch {
	case a.Kind == File && p.files[a.Name]:
		t.Kind, t.There = Code, true
		t.Link = k.link(p, persistence.MemorySource{Address: address}, "")
	case a.Kind == Ticket || a.Kind == Change:
		t.Title = "#" + a.Name
	case a.Kind == Message: // it is there, and only the person can open it
		t.Title, t.There = "Message", true
	}
	return t
}

// link is where a person can open something at the Git server.
func (k *Keeper) link(p Project, s persistence.MemorySource, place string) string {
	if s.Link != "" || k.o.Server == nil || !strings.HasPrefix(p.Address, "http") {
		return s.Link
	}
	a := addressOf(s)
	server := k.o.Server(p.Address)
	at := cmp.Or(a.Version, "HEAD")
	home := p.Address
	if server == "gitlab" {
		home += "/-"
	}
	name := strings.NewReplacer("%", "%25", "#", "%23", "?", "%3F", " ", "%20").Replace(a.Name)
	switch a.Kind {
	case Change:
		return home + cmp.Or(map[string]string{"gitlab": "/merge_requests/", "gitea": "/pulls/"}[server], "/pull/") + a.Name
	case Commit:
		return home + "/commit/" + a.Name
	case File:
		if server == "gitlab" {
			place = strings.Replace(place, "-L", "-", 1)
		}
		if place != "" {
			place = "#" + place
		}
		if isWebpage(a.Name) { // its paragraphs have no name there
			place = ""
		}
		if server == "gitea" {
			if a.Version == "" {
				return home + "/src/" + name + place
			}
			return home + "/src/commit/" + at + "/" + name + place
		}
		return home + "/blob/" + at + "/" + name + place
	}
	return ""
}

// state is what became of a source since its text was written.
type state struct {
	name  string
	by    *replacing
	moved []string
}

type replacing struct {
	Thing
	Quote  string
	source persistence.MemorySource
}

// states looks at the moment of reading what of the sources holds no more.
func (k *Keeper) states(ctx context.Context, ids []int64, sources []persistence.MemorySource) (map[string]state, error) {
	states, own, err := k.replaced(ctx, ids, sources)
	if err != nil {
		return nil, err
	}
	for _, s := range sources {
		if moved := k.moved(ctx, s, own); len(moved) > 0 && states[s.Address].name == "" {
			states[s.Address] = state{name: Moved, moved: moved}
		}
	}
	return states, nil
}

// replaced are those of the sources of which another text or they themselves say that something came
// in their place. It gives also all that the sources say.
func (k *Keeper) replaced(ctx context.Context, ids []int64, sources []persistence.MemorySource) (states map[string]state, own []persistence.MemoryRelation, err error) {
	states = map[string]state{}
	var of []int64
	var addresses []string
	for _, s := range sources {
		of, addresses = append(of, s.ID), append(addresses, s.Address)
	}
	says, err := k.o.Store.Relations(ctx, ids, persistence.MemoryRelationQuery{To: addresses, Kinds: []string{Replaces}})
	if err != nil {
		return nil, nil, err
	}
	if own, err = k.o.Store.Relations(ctx, ids, persistence.MemoryRelationQuery{Of: of}); err != nil {
		return nil, nil, err
	}
	next := map[string]persistence.MemoryRelation{} // the old address, and what came
	for _, r := range own {
		if r.Kind == ReplacedBy {
			next[r.From] = persistence.MemoryRelation{From: r.Target, Quote: r.Quote}
		}
	}
	for _, r := range says {
		next[r.Target] = persistence.MemoryRelation{From: r.From, Quote: r.Quote}
	}
	if len(next) > 0 {
		var by []string
		for _, r := range next {
			by = append(by, r.From)
		}
		slices.Sort(by)
		newer, err := k.named(ctx, ids, slices.Compact(by))
		if err != nil {
			return nil, nil, err
		}
		for old, r := range next {
			at := replacing{Quote: r.Quote, Thing: Thing{ID: r.From, Title: r.From}}
			if i := slices.IndexFunc(newer, func(s persistence.MemorySource) bool { return s.Address == r.From }); i >= 0 {
				at.source = newer[i]
				at.Thing = k.thing(Project{}, newer[i])
			}
			states[old] = state{name: Old, by: &at}
		}
	}
	return states, own, nil
}

// moved are the lines that a source quotes from a file and that this file has no more. The lines may
// have wandered in it: what counts is whether they still stand there.
func (k *Keeper) moved(ctx context.Context, s persistence.MemorySource, says []persistence.MemoryRelation) (moved []string) {
	var cited []persistence.MemoryRelation
	for _, r := range says {
		if from, _ := linesOf(r.TargetPlace); r.Source == s.ID && from > 0 && strings.HasPrefix(r.Target, File+":") {
			cited = append(cited, r)
		}
	}
	if len(cited) == 0 {
		return nil
	}
	_, dir, commit := k.of(s.Project).now()
	if dir == "" || s.Version == "" {
		return nil
	}
	var objects []string
	for _, r := range cited {
		a, _ := ParseAddress(r.Target)
		objects = append(objects, s.Version+":"+a.Name, commit+":"+a.Name)
	}
	texts := make([]string, len(objects))
	if err := (repository{dir}).read(ctx, objects, func(i int, text []byte) { texts[i] = string(text) }); err != nil {
		return nil // it is said to be new only by what was looked at
	}
	for i, r := range cited {
		from, to := linesOf(r.TargetPlace)
		then := strings.Split(texts[2*i], "\n")
		if texts[2*i] == "" || to > len(then) {
			continue // it did not stand there when it was written: a mistake, and no change
		}
		if part := strings.Join(then[from-1:to], "\n"); strings.TrimSpace(part) != "" && !strings.Contains("\n"+texts[2*i+1]+"\n", "\n"+part+"\n") {
			a, _ := ParseAddress(r.Target)
			moved = append(moved, a.Name+"#"+r.TargetPlace)
		}
	}
	return moved
}

// Opened is a source with its text.
type Opened struct {
	Thing
	Text  string    `json:"text"`
	Place string    `json:"place,omitempty"` // that was asked for
	From  int       `json:"from,omitempty"`  // the line with which the text begins
	Cut   bool      `json:"cut,omitempty"`   // it is longer than this
	Part  bool      `json:"part,omitempty"`  // there is more above or below
	State string    `json:"state"`
	By    *Thing    `json:"by,omitempty"`
	Moved []string  `json:"moved,omitempty"`
	Newer *Thing    `json:"newer,omitempty"` // this is an old version of it
	Parts []Passage `json:"passages,omitempty"`
	Shown *Shows    `json:"shown,omitempty"` // of what was kept from a message
}

// Shows says which message something comes from, and what was said there.
type Shows struct {
	Message string `json:"message"` // its address
	Quote   string `json:"quote"`
}

// Passage is one of a ticket or a commit, by its place there.
type Passage struct {
	Place string `json:"place"`
	Text  string `json:"text"`
}

const longestOpen = 60000 // letters

// Open gives a source, or a part of it: "#L10-L40" are these lines, with some around them.
func (k *Keeper) Open(ctx context.Context, who Reader, id string) (*Opened, error) {
	_, ids, err := k.sees(ctx, who)
	if err != nil {
		return nil, err
	}
	p, dir, commit := k.of(who.Project).now()
	a, ok := p.names(id)
	if !ok || len(ids) == 0 {
		return nil, ErrNotHere
	}
	s, err := k.one(ctx, ids, p.alias(a.Now()))
	if err != nil {
		return nil, err
	}
	if s == nil && (a.Kind != File || !p.files[a.Name]) {
		return nil, ErrNotHere
	}
	o := &Opened{Place: a.Place, State: Current}
	if s == nil { // code: agents ask for it by the way, and a person by a line of the map
		o.Thing = k.missing(p, a.Now())
	} else {
		o.Thing = k.thing(p, *s)
		states, err := k.states(ctx, ids, []persistence.MemorySource{*s})
		if err != nil {
			return nil, err
		}
		if state := states[s.Address]; state.name != "" {
			o.State, o.Moved = state.name, state.moved
			if state.by != nil {
				o.By = &state.by.Thing
			}
		}
	}
	if a.Kind == File && dir != "" {
		version := cmp.Or(a.Version, commit)
		if strings.HasPrefix(version, "-") {
			return nil, ErrNotHere
		}
		var text []byte
		if err := (repository{dir}).read(ctx, []string{version + ":" + a.Name}, func(_ int, t []byte) { text = t }); err != nil {
			return nil, err
		}
		if text == nil {
			return nil, ErrNotHere
		}
		if s != nil && a.Version != "" && a.Version != s.Version {
			if changed, err := k.differs(ctx, dir, a.Name, a.Version, s.Version); err != nil {
				return nil, err
			} else if changed {
				now := o.Thing
				o.Newer = &now
			}
			o.ID = Address{Kind: File, Name: a.Name, Version: a.Version}.String()
		}
		if strings.HasPrefix(a.Name, KeptIn) {
			if o.Shown, err = k.shown(ctx, ids, a.Now()); err != nil {
				return nil, err
			}
		}
		switch {
		case !utf8.Valid(text) || strings.Contains(string(text), "\x00"):
			o.Text = "This file is no text."
		case isWebpage(a.Name):
			if _, pieces := webpage(clean(string(text))); len(pieces) > 0 {
				for i := range pieces {
					pieces[i].head, pieces[i].body = credential.Without(pieces[i].head), credential.Without(pieces[i].body)
				}
				o.paragraphs(pieces)
			} else {
				o.Text = "There is nothing to read on this page."
			}
		default:
			o.part(credential.Without(clean(string(text))))
		}
		return o, nil
	}
	if s == nil {
		return nil, ErrNotHere
	}
	passages, err := k.o.Store.Passages(ctx, ids, nil, s.ID)
	if err != nil {
		return nil, err
	}
	var whole strings.Builder
	for i, t := range passages {
		if whole.Len() > longestOpen {
			o.Cut = true
			break
		}
		if n := len(o.Parts); n > 0 && o.Parts[n-1].Place == t.Place {
			o.Parts[n-1].Text += "\n\n" + t.Body
		} else {
			o.Parts = append(o.Parts, Passage{t.Place, t.Body})
		}
		if i > 0 {
			whole.WriteString("\n\n")
		}
		whole.WriteString(t.Body)
	}
	o.Text = whole.String()
	return o, nil
}

// KeptIn is the folder of a repository in which lies what a person has kept for the project
// (docs/adr/0031).
const KeptIn = "docs/kept/"

// shown finds the message from which a file was kept: the commit that brought the file names it.
func (k *Keeper) shown(ctx context.Context, ids []int64, address string) (*Shows, error) {
	commits, err := k.o.Store.Relations(ctx, ids, persistence.MemoryRelationQuery{To: []string{address}, Kinds: []string{Changes}, Limit: mostLines})
	if err != nil || len(commits) == 0 {
		return nil, err
	}
	of := make([]int64, len(commits))
	for i, r := range commits {
		of[i] = r.Source
	}
	says, err := k.o.Store.Relations(ctx, ids, persistence.MemoryRelationQuery{Of: of, Kinds: []string{Shown}, Limit: 1})
	if err != nil || len(says) == 0 {
		return nil, err
	}
	return &Shows{Message: says[0].Target, Quote: says[0].Quote}, nil
}

// differs says whether a file is another one in two commits.
func (k *Keeper) differs(ctx context.Context, dir, name, one, two string) (bool, error) {
	var texts [2][]byte
	err := repository{dir}.read(ctx, []string{one + ":" + name, two + ":" + name}, func(i int, t []byte) { texts[i] = t })
	return string(texts[0]) != string(texts[1]), err
}

// paragraphs takes the pieces of a page: those around the place, or all.
func (o *Opened) paragraphs(pieces []piece) {
	const around = 3
	begin, end := 0, len(pieces)
	if from, to := countedOf(o.Place); from > 0 {
		at := slices.IndexFunc(pieces, func(p piece) bool { _, last := countedOf(p.place); return last >= from })
		if at >= 0 {
			last := at
			for last+1 < len(pieces) && firstOf(pieces[last+1].place) <= to {
				last++
			}
			begin, end = max(0, at-around), min(len(pieces), last+around+1)
			o.Place = pieces[at].place
		}
	}
	o.Part = begin > 0 || end < len(pieces)
	size := 0
	for i, p := range pieces[begin:end] {
		if size += len(p.body); size > longestOpen && i > 0 {
			o.Cut = true
			end = begin + i
			break
		}
		o.Parts = append(o.Parts, Passage{p.place, p.body})
	}
	o.Text = wholeOf(pieces[begin:end])
}

func firstOf(place string) int { from, _ := countedOf(place); return from }

// part takes the lines of the place, with a few around them, or all.
func (o *Opened) part(text string) {
	const around = 20
	all := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	begin, end := 1, len(all)
	if from, to := linesOf(o.Place); from > 0 && from <= len(all) {
		begin, end = max(1, from-around), min(len(all), to+around)
	}
	o.From, o.Part = begin, begin > 1 || end < len(all)
	text = strings.Join(all[begin-1:end], "\n")
	if o.Text = short(text, longestOpen); o.Text != text {
		o.Cut = true
	}
}

// Line is a relation as somebody reads it: from one thing to another, with the sentence that says so.
type Line struct {
	Kind  string `json:"kind"`
	From  Thing  `json:"from"`
	To    Thing  `json:"to"`
	Quote string `json:"quote"`
	Place string `json:"place,omitempty"` // where the sentence stands: an address
	State string `json:"state"`
}

// Around is a thing with what it rests on and what hangs on it.
type Around struct {
	Thing Thing  `json:"thing"`
	Up    []Line `json:"up"`   // what it says itself
	Down  []Line `json:"down"` // what others say about it
	More  int    `json:"more,omitempty"`
}

// The order in which a person reads them.
var weight = map[string]int{Replaces: 0, ReplacedBy: 0, Repeals: 1, BasedOn: 2, Implements: 3, Refers: 4, Shown: 5, Changes: 6}

const mostLines = 200 // that are looked at, for one thing

// Related gives the relations of a thing, one step in both directions.
func (k *Keeper) Related(ctx context.Context, who Reader, id string, kinds []string, limit int) (*Around, error) {
	_, ids, err := k.sees(ctx, who)
	if err != nil {
		return nil, err
	}
	p, _, _ := k.of(who.Project).now()
	a, ok := p.names(id)
	if !ok || len(ids) == 0 {
		return nil, ErrNotHere
	}
	s, err := k.one(ctx, ids, p.alias(a.Now()))
	if err != nil {
		return nil, err
	}
	out := &Around{Thing: k.missing(p, a.Now()), Up: []Line{}, Down: []Line{}}
	var up []persistence.MemoryRelation
	if s != nil {
		out.Thing = k.thing(p, *s)
		if up, err = k.o.Store.Relations(ctx, ids, persistence.MemoryRelationQuery{Of: []int64{s.ID}, Kinds: kinds, Limit: mostLines}); err != nil {
			return nil, err
		}
	}
	down, err := k.o.Store.Relations(ctx, ids, persistence.MemoryRelationQuery{To: p.alias(a.Now()), Kinds: kinds, Limit: mostLines})
	if err != nil {
		return nil, err
	}
	if s == nil && len(down) == 0 && (!out.Thing.There || a.Kind == Message) {
		return nil, ErrNotHere
	}
	// All that they name, in one question.
	var addresses []string
	for _, r := range slices.Concat(up, down) {
		addresses = append(addresses, p.alias(r.Target)...)
		addresses = append(addresses, r.From)
	}
	slices.Sort(addresses)
	some, err := k.named(ctx, ids, slices.Compact(addresses))
	if err != nil {
		return nil, err
	}
	by := map[string]persistence.MemorySource{}
	for _, s := range some {
		by[s.Address] = s
	}
	thing := func(address string) (Thing, time.Time) {
		for _, name := range p.alias(address) {
			if s, is := by[name]; is {
				return k.thing(p, s), s.Changed
			}
		}
		return k.missing(p, address), time.Time{}
	}
	limit = cmp.Or(max(limit, 0), 8)
	draw := func(all []persistence.MemoryRelation, other func(persistence.MemoryRelation) string) []Line {
		type dated struct {
			Line
			when time.Time
		}
		var lines []dated
		for _, r := range all {
			from, _ := thing(r.From)
			to, _ := thing(r.Target)
			_, when := thing(other(r))
			if says, is := by[r.From]; is {
				at := addressOf(says)
				at.Place = r.Place
				lines = append(lines, dated{Line{r.Kind, from, to, r.Quote, at.String(), r.State}, when})
			}
		}
		rank := func(d dated) int {
			n := weight[d.Kind] * 2
			if end := d.To; end.Kind == Code || !end.There {
				n++ // a name of a file says less than a reason
			}
			return n
		}
		slices.SortStableFunc(lines, func(a, b dated) int { return cmp.Or(cmp.Compare(rank(a), rank(b)), b.when.Compare(a.when)) })
		out.More += max(0, len(lines)-limit)
		cut := []Line{}
		for _, d := range lines[:min(len(lines), limit)] {
			cut = append(cut, d.Line)
		}
		return cut
	}
	out.Up = draw(up, func(r persistence.MemoryRelation) string { return r.Target })
	out.Down = draw(down, func(r persistence.MemoryRelation) string { return r.From })
	return out, nil
}

// Library is what a project has: from where, how much, how new.
type Library struct {
	Starts  bool    `json:"starts,omitempty"` // the Git server starts now, and is read as soon as it stands
	Sources []From  `json:"sources"`
	Newest  []Thing `json:"newest"`           // decisions that hold, the newest first
	Center  string  `json:"center,omitempty"` // the one of which others speak most
}

// From is a place where sources come from.
type From struct {
	Source  string         `json:"source"` // Repository or Tickets
	Count   map[string]int `json:"count"`  // by the kind
	Read    time.Time      `json:"read,omitzero"`
	Version string         `json:"version,omitempty"`
	Said    string         `json:"said,omitempty"` // why it could not be read
}

// Library says what somebody can ask about here.
func (k *Keeper) Library(ctx context.Context, who Reader) (*Library, error) {
	_, ids, err := k.sees(ctx, who)
	if err != nil {
		return nil, err
	}
	out := &Library{Starts: k.starts(who.Project), Sources: []From{}, Newest: []Thing{}}
	origins, err := k.o.Store.Origins(ctx, who.Project)
	if err != nil {
		return nil, err
	}
	k.wanted(who.Project, origins)
	kinds := map[string]string{Ticket: Tickets, Change: Tickets}
	for _, o := range origins {
		_, version, _ := strings.Cut(o.Version, ":")
		if out.Starts {
			o.Said = "" // of the last time that it was asked
		}
		out.Sources = append(out.Sources, From{Source: o.Origin, Count: map[string]int{}, Read: o.Learned, Version: version, Said: o.Said})
	}
	counts, err := k.o.Store.Counts(ctx, ids)
	if err != nil {
		return nil, err
	}
	for kind, n := range counts {
		for i := range out.Sources {
			if out.Sources[i].Source == cmp.Or(kinds[kind], Repository) {
				out.Sources[i].Count[kind] = n
			}
		}
	}
	p, _, _ := k.of(who.Project).now()
	decided, err := k.o.Store.Sources(ctx, ids, persistence.MemorySourceQuery{Kinds: []string{Decision}, Limit: 60})
	if err != nil || len(decided) == 0 {
		return out, err
	}
	old, _, err := k.replaced(ctx, ids, decided)
	if err != nil {
		return nil, err
	}
	if decided = slices.DeleteFunc(decided, func(s persistence.MemorySource) bool { return old[s.Address].name != "" }); len(decided) == 0 {
		return out, nil
	}
	addresses := make([]string, len(decided))
	for i, s := range decided {
		addresses[i] = s.Address
		if i < 3 {
			out.Newest = append(out.Newest, k.thing(p, s))
		}
	}
	says, err := k.o.Store.Relations(ctx, ids, persistence.MemoryRelationQuery{To: addresses, Kinds: []string{Refers, BasedOn, Replaces, ReplacedBy, Implements}, Limit: 5000})
	if err != nil {
		return nil, err
	}
	n, most := map[string]int{}, 0
	for _, r := range says {
		n[r.Target]++
	}
	for _, s := range decided {
		if n[s.Address] > most {
			most, out.Center = n[s.Address], addressOf(s).String()
		}
	}
	out.Center = cmp.Or(out.Center, addressOf(decided[0]).String())
	return out, nil
}
