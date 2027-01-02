package memory

import (
	"cmp"
	"context"
	"errors"
	"regexp"
	"slices"
	"strconv"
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
	t := Thing{ID: addressOf(s).String(), Title: s.Title, Kind: s.Kind, Link: k.link(p, s, ""), There: true}
	if !s.Changed.IsZero() {
		t.When = &s.Changed
	}
	return t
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
	case a.Kind == Term:
		t.There = true
	}
	return t
}

// link is where a person can open something at the Git server.
func (k *Keeper) link(p Project, s persistence.MemorySource, place string) (its string) {
	if s.Link != "" || k.o.Server == nil || !strings.HasPrefix(p.Address, "http") {
		return s.Link
	}
	a, where := addressOf(s), k.git(p.Address).Links
	name := strings.NewReplacer("%", "%25", "#", "%23", "?", "%3F", " ", "%20").Replace(a.Name)
	link := ""
	switch a.Kind {
	case Change:
		link = where.Change
	case Commit:
		link = where.Commit
	case File:
		if link = where.File; a.Version == "" && where.Newest != "" {
			link = where.Newest
		}
		if lines := inLines.FindStringSubmatch(place); lines != nil {
			if place = where.Lines; lines[2] == "" { // one alone
				place, _, _ = strings.Cut(place, "{from}")
				place += lines[1]
			}
			place = strings.NewReplacer("{from}", lines[1], "{to}", lines[2]).Replace(place)
		}
		if place != "" && link != "" && !isWebpage(a.Name) && !isDocument(a.Name) { // the paragraphs of those have no name there
			defer func() { its += "#" + place }()
		}
	}
	if link == "" {
		return ""
	}
	commit := cmp.Or(a.Version, "HEAD")
	if a.Kind == Commit {
		commit = name
	}
	return p.Address + strings.NewReplacer("{number}", name, "{commit}", commit, "{path}", name).Replace(link)
}

// inLines is a place in a file that has lines.
var inLines = regexp.MustCompile(`^L(\d+)(?:-L(\d+))?$`)

// state is what became of a source since its text was written.
type state struct {
	name    string
	by      *replacing
	moved   []string
	changed []changing
}

// changing is a document that amends another one, the whole or a clause of it.
type changing struct {
	Thing
	clause string // of the one that it amends, "" for the whole
	place  string // where it says so
	quote  string
	source persistence.MemorySource
}

// at is the place where it says so.
func (c changing) at() *Thing {
	a, t := addressOf(c.source), c.Thing
	a.Place = c.place
	t.ID = a.String()
	return &t
}

// of says whether it amends what stands at this place.
func (c changing) of(place string) bool {
	place, _, _ = strings.Cut(place, "-")
	return c.clause != "" && place != "" && (placeIn([]string{place}, c.clause) != "" || placeIn([]string{c.clause}, place) != "")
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
			states[s.Address] = state{name: Moved, moved: moved, changed: states[s.Address].changed}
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
	if own, err = k.o.Store.Relations(ctx, ids, persistence.MemoryRelationQuery{Of: of}); err != nil {
		return nil, nil, err
	}
	var names []string // theirs, and those of what came in their place
	for _, r := range own {
		if a, _ := ParseAddress(r.Target); a.Kind == Name && (r.Kind == Called || r.Kind == ReplacedBy) {
			names = append(names, r.Target)
		}
	}
	by, err := k.byName(ctx, ids, names)
	if err != nil {
		return nil, nil, err
	}
	for name, is := range by {
		if len(is) == 1 && slices.Contains(addresses, is[0]) {
			addresses = append(addresses, name)
		}
	}
	says, err := k.o.Store.Relations(ctx, ids, persistence.MemoryRelationQuery{To: addresses, Kinds: []string{Replaces, Amends}})
	if err != nil {
		return nil, nil, err
	}
	is := func(address string) string {
		if has := by[address]; len(has) == 1 {
			return has[0]
		}
		return address
	}
	next := map[string]persistence.MemoryRelation{} // the old address, and what came
	for _, r := range own {
		if r.Kind == ReplacedBy {
			next[r.From] = persistence.MemoryRelation{From: is(r.Target), Quote: r.Quote}
		}
	}
	var amends []persistence.MemoryRelation
	for _, r := range says {
		if r.Kind == Amends {
			amends = append(amends, r)
			continue
		}
		next[is(r.Target)] = persistence.MemoryRelation{From: r.From, Quote: r.Quote}
	}
	if len(next)+len(amends) > 0 {
		var by []string
		for _, r := range next {
			by = append(by, r.From)
		}
		for _, r := range amends {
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
		for _, r := range amends {
			if i := slices.IndexFunc(newer, func(s persistence.MemorySource) bool { return s.Address == r.From }); i >= 0 {
				old := states[is(r.Target)]
				old.changed = append(old.changed, changing{k.thing(Project{}, newer[i]), r.TargetPlace, r.Place, r.Quote, newer[i]})
				states[is(r.Target)] = old
			}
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
	Left  left      `json:"left,omitempty"`  // what the document has and this text does not
	// Unread says why Agenity cannot read this file, "" when it can: password, broken, large, or what it is.
	Unread string `json:"unread,omitempty"`
	// Scans says how far its pages that are a picture are read, nil when it has none.
	Scans *Scans `json:"scans,omitempty"`
	// Changed are the documents that have changed this one, with the place where they say so.
	Changed []Thing `json:"changed,omitempty"`
	Doubt   string  `json:"doubt,omitempty"` // of a lesson: what speaks against it, see internal/lessons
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
	Asked bool   `json:"asked,omitempty"` // it lies in the place that was asked for
	By    *Thing `json:"by,omitempty"`    // another document has changed this clause
	Page  int    `json:"page,omitempty"`  // on which it begins, when the document has pages
}

const longestOpen = 60000 // letters

// Open gives a source, or a part of it: "#L10-L40" are these lines, with some around them.
func (k *Keeper) Open(ctx context.Context, who Reader, id string) (*Opened, error) {
	k, _, ids, err := k.sees(ctx, who)
	if err != nil {
		return nil, err
	}
	p, dir, commit := k.of(who.Project).now()
	a, ok := p.names(id)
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
	if s == nil && (a.Kind != File || !p.files[a.Name]) {
		return nil, ErrNotHere
	}
	o := &Opened{Place: a.Place, State: Current}
	var changed []changing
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
		changed = states[s.Address].changed
		for _, c := range changed {
			if !slices.ContainsFunc(o.Changed, func(t Thing) bool { return t.ID == c.ID }) {
				o.Changed = append(o.Changed, c.Thing)
			}
		}
	}
	if a.Kind == Document {
		return o, k.document(ctx, ids, *s, o, changed)
	}
	if a.Kind == File && dir != "" {
		version := cmp.Or(a.Version, commit)
		if strings.HasPrefix(version, "-") {
			return nil, ErrNotHere
		}
		kept, why, is, err := k.kept(ctx, ids, dir, version, a.Name, s)
		if err != nil {
			return nil, err
		}
		var text []byte
		if !is {
			if err := (repository{dir}).read(ctx, []string{version + ":" + a.Name}, func(_ int, t []byte) { text = t }); err != nil {
				return nil, err
			}
			if text == nil {
				return nil, ErrNotHere
			}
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
		switch format := formatOf(a.Name); {
		case s != nil && strings.HasPrefix(s.Kind, Unread) && format == nil:
			o.Unread = strings.TrimPrefix(s.Kind, Unread)
		case format != nil && (isWebpage(a.Name) || isDocument(a.Name)):
			r, err := kept, error(nil)
			switch {
			case is:
			case len(text) > mostOf(a.Name):
				err = errLarge
			default:
				var pages scanned
				if s != nil && slow(a.Name) && o.Newer == nil {
					if pages, err = k.pagesOf(ctx, who.Project, s.Sum); err != nil {
						return nil, err
					}
				}
				r, err = apart(ctx, a.Name, text, pages)
			}
			if why != "" {
				o.Unread = why
			} else if its, is := whyNot(err); is {
				o.Unread = its
			} else if err != nil {
				return nil, err
			} else if len(r.pieces) == 0 {
				o.Text = "There is nothing to read on this page."
			} else {
				o.Left = r.left
				o.paragraphs(withoutSecrets(r.pieces))
				o.by(changed)
			}
		case !utf8.Valid(text) || strings.Contains(string(text), "\x00"):
			o.Text = "This file is no text."
		default:
			o.part(credential.Without(clean(string(text))))
		}
		if s != nil && slow(a.Name) && o.Newer == nil {
			if o.Scans, err = k.scans(ctx, who.Project, s.Sum); err != nil {
				return nil, err
			}
		}
		if o.Unread != "" {
			o.Text = "Agenity cannot read this file, so it knows only its name (" + o.Unread + ")."
			if o.Unread == "scan" {
				o.Text = "The pages of this file are pictures, and none of them is read yet. Agenity reads them behind everything else, so ask again later, or open the file itself."
			}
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
			o.Parts = append(o.Parts, Passage{Place: t.Place, Text: t.Body})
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

// paragraphs takes the pieces of a document: those around the place, or all.
func (o *Opened) paragraphs(pieces []piece) {
	const around = 3
	pieces = byPart(pieces)
	begin, end, first, last := 0, len(pieces), -1, -1
	for i, p := range pieces {
		if o.Place != "" && covers(p.place, o.Place) {
			if last = i; first < 0 {
				first = i
			}
		}
	}
	if first < 0 && o.Place != "" { // cited as "Section 7.3", and written as a clause; or the paragraph is not there any more
		if other := nearest(pieces, o.Place); other != "" {
			o.Place = other
			o.paragraphs(pieces)
			return
		}
	}
	if first >= 0 {
		begin, end = max(0, first-around), min(len(pieces), last+around+1)
		if countedPlace(o.Place) {
			o.Place = pieces[first].place
		}
	}
	o.Part = begin > 0 || end < len(pieces)
	size, shown := 0, []piece{}
	for i, p := range pieces[begin:end] {
		if size += len(p.body); size > longestOpen && i > 0 {
			o.Cut = true
			break
		}
		asked := first >= 0 && begin+i >= first && begin+i <= last
		if n := len(shown); n > 0 && o.Parts[n-1].Asked == asked {
			if one, is := oneTable(shown[n-1], p); is {
				shown[n-1], o.Parts[n-1].Place, o.Parts[n-1].Text = one, one.place, one.body
				continue
			}
		}
		shown = append(shown, p)
		o.Parts = append(o.Parts, Passage{Place: p.place, Text: p.body, Asked: asked, Page: p.page(0)})
	}
	o.Text = wholeOf(shown)
}

// oneTable puts two parts of a sheet together that follow each other. Each has the head rows for the search, and who
// reads the sheet needs them once.
func oneTable(a, b piece) (one piece, is bool) {
	sheet, from, isA := rangeOf(a.place)
	other, to, isB := rangeOf(b.place)
	if !isA || !isB || sheet != other || from[0] != to[0] || from[2] != to[2] || from[3]+1 != to[1] {
		return a, false
	}
	head := func(p piece) string {
		lines := strings.SplitAfterN(p.body, "\n", 3)
		if len(lines) < 3 || !strings.HasPrefix(lines[1], "|---") {
			return ""
		}
		return lines[0] + lines[1]
	}
	if head(a) == "" || head(a) != head(b) {
		return a, false
	}
	last := b.place[strings.LastIndex(b.place, ":")+1:]
	return piece{place: a.place[:strings.LastIndex(a.place, ":")+1] + last, head: a.head, body: a.body + "\n" + strings.TrimPrefix(b.body, head(b))}, true
}

// by marks the clauses that another document has changed, each once.
func (o *Opened) by(changed []changing) {
	for _, c := range changed {
		for i, p := range o.Parts {
			if c.clause != "" && placeIn([]string{p.Place}, c.clause) != "" {
				o.Parts[i].By = c.at()
				break
			}
		}
	}
}

func countedPlace(place string) bool { from, _ := countedOf(place); return from > 0 }

// covers says whether the place of a paragraph lies in one that was asked for. Both can be a range.
func covers(place, asked string) bool {
	if strings.HasPrefix(asked, "L") && strings.HasPrefix(place, "L") { // lines of a plain text that lies elsewhere
		if from, to := linesOf(asked); from > 0 {
			first, last := linesOf(place)
			return first > 0 && last >= from && first <= to
		}
	}
	if from, to := countedOf(asked); from > 0 {
		first, last := countedOf(place)
		return first > 0 && last >= from && first <= to
	}
	if sheet, of, is := rangeOf(asked); is {
		other, at, too := rangeOf(place)
		return too && other == sheet && at[1] <= of[3] && of[1] <= at[3] && at[0] <= of[2] && of[0] <= at[2]
	}
	if from, to, two := strings.Cut(asked, "-"); two {
		return within(place, from) || within(place, to) || amid(from, place, to)
	}
	if from, to, two := strings.Cut(place, "-"); two {
		return covers(asked, place) || within(from, asked) || within(to, asked)
	}
	return within(place, asked)
}

// amid says whether a clause stands between two others beside it: (c) between (b) and (d), and 10 between 9 and 11.
func amid(from, place, to string) bool {
	cut := func(s string) (above, id string) {
		i := strings.LastIndex(s, "_")
		return s[:i+1], s[i+1:]
	}
	above, first := cut(from)
	last, is := "", ""
	if other, id := cut(to); other == above {
		last = id
	}
	if rest, in := strings.CutPrefix(place, above); in {
		is, _, _ = strings.Cut(rest, "__")
	}
	less := func(a, b string) bool { return len(a) < len(b) || len(a) == len(b) && a < b }
	return last != "" && is != "" && less(first, is) && less(is, last)
}

// nearest is the place in these pieces that comes nearest to one that is not there: the same number under another
// name, else what lies above it. "" when there is none.
func nearest(pieces []piece, asked string) string {
	has := func(place string) bool {
		return slices.ContainsFunc(pieces, func(p piece) bool { return within(p.place, place) })
	}
	if from, _, two := strings.Cut(asked, "-"); two && !strings.Contains(asked, "!") {
		asked = from
	}
	places := make([]string, len(pieces))
	for i, p := range pieces {
		places[i], _, _ = strings.Cut(p.place, "-")
	}
	for place := asked; place != ""; place = place[:max(strings.LastIndex(place, "__"), 0)] {
		if other := placeIn(places, place); other != "" && other != asked {
			return other
		}
		if place != asked && has(place) {
			return place
		}
	}
	return ""
}

var cellRange = regexp.MustCompile(`^(.+)!([A-Z]{1,3})(\d+)(?::([A-Z]{1,3})(\d+))?$`)

// rangeOf reads the place of cells: Prices!A4:D9 is the first column and row and the last ones.
func rangeOf(place string) (sheet string, at [4]int, is bool) {
	m := cellRange.FindStringSubmatch(place)
	if m == nil {
		return "", at, false
	}
	row := func(s string) int { n, _ := strconv.Atoi(s); return n }
	at = [4]int{columnOf(m[2]), row(m[3]), columnOf(m[2]), row(m[3])}
	if m[4] != "" {
		at[2], at[3] = columnOf(m[4]), row(m[5])
	}
	return m[1], at, true
}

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
	At    string `json:"at,omitempty"`   // the clause that it means, in the document where it stands: an address
	Page  int    `json:"page,omitempty"` // of the sentence, when its document has pages
}

// Around is a thing with what it rests on and what hangs on it.
type Around struct {
	Thing Thing  `json:"thing"`
	Up    []Line `json:"up"`   // what it says itself
	Down  []Line `json:"down"` // what others say about it
	More  int    `json:"more,omitempty"`
	// Alike are texts that speak of the same, though none of them says so.
	Alike []Alike `json:"alike,omitempty"`
}

// The order in which a person reads them.
var weight = map[string]int{Replaces: 0, ReplacedBy: 0, Amends: 0, Repeals: 1, BasedOn: 2, Implements: 3, Refers: 4, Shown: 5, Names: 6, Changes: 7, Defines: 8}

const mostLines = 200 // that are looked at, for one thing

// Related gives the relations of a thing, one step in both directions. When a clause of a document is asked for, what
// concerns that clause comes first, also from the document itself.
func (k *Keeper) Related(ctx context.Context, who Reader, id string, kinds []string, limit int) (*Around, error) {
	k, sets, ids, err := k.sees(ctx, who)
	if err != nil {
		return nil, err
	}
	p, _, _ := k.of(who.Project).now()
	a, ok := p.names(id)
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
	out := &Around{Thing: k.missing(p, a.Now()), Up: []Line{}, Down: []Line{}}
	to := p.alias(a.Now())
	var up []persistence.MemoryRelation
	if s != nil {
		out.Thing = k.thing(p, *s)
		if up, err = k.o.Store.Relations(ctx, ids, persistence.MemoryRelationQuery{Of: []int64{s.ID}, Kinds: kinds, Limit: mostOwn}); err != nil {
			return nil, err
		}
		calls, err := k.o.Store.Relations(ctx, ids, persistence.MemoryRelationQuery{Of: []int64{s.ID}, Kinds: []string{Called}})
		if err != nil {
			return nil, err
		}
		by, err := k.byName(ctx, ids, targets(calls))
		if err != nil {
			return nil, err
		}
		for name, is := range by { // one that others have too says nothing about this one
			if len(is) == 1 {
				to = append(to, name)
			}
		}
	}
	down, err := k.o.Store.Relations(ctx, ids, persistence.MemoryRelationQuery{To: to, Kinds: kinds, Limit: mostLines})
	if err != nil {
		return nil, err
	}
	if s == nil && len(down) == 0 && (!out.Thing.There || a.Kind == Message) {
		return nil, ErrNotHere
	}
	clause := (a.Kind == Document || formatOf(a.Name) != nil && a.Kind == File) && a.Place != ""
	concerns := func(r persistence.MemoryRelation) bool { // the clause that was asked for
		return clause && (s != nil && r.Source == s.ID && covers(r.Place, a.Place) || slices.Contains(to, r.Target) && r.TargetPlace != "" && placeIn([]string{r.TargetPlace}, a.Place) != "")
	}
	own := func(r persistence.MemoryRelation) bool {
		return s != nil && r.Source == s.ID && slices.Contains(to, r.Target)
	}
	up = slices.DeleteFunc(up, func(r persistence.MemoryRelation) bool {
		return r.Kind == Called || own(r) && !(clause && covers(r.Place, a.Place))
	})
	down = slices.DeleteFunc(down, func(r persistence.MemoryRelation) bool {
		return r.Kind == Called && s != nil || own(r) && !concerns(r) || own(r) && covers(r.Place, a.Place)
	})
	by, err := k.byName(ctx, ids, targets(up))
	if err != nil {
		return nil, err
	}
	if len(kinds) == 0 {
		if up, err = k.shared(ctx, ids, up, by); err != nil {
			return nil, err
		}
	}
	if s != nil {
		for _, name := range to {
			by[name] = []string{s.Address}
		}
	}
	shows, err := k.pen(ctx, ids, p, by, slices.Concat(up, down))
	if err != nil {
		return nil, err
	}
	limit = cmp.Or(max(limit, 0), 8)
	draw := func(all []persistence.MemoryRelation, other func(persistence.MemoryRelation) string) []Line {
		type dated struct {
			Line
			when     time.Time
			concerns bool
		}
		var lines []dated
		for _, r := range all {
			if line, is := shows.line(r); is {
				_, when := shows.thing(other(r), r)
				lines = append(lines, dated{line, when, concerns(r)})
			}
		}
		rank := func(d dated) int {
			n := weight[d.Kind] * 2
			if end := d.To; end.Kind == Code || !end.There {
				n++ // a name of a file says less than a reason
			}
			if d.concerns {
				n -= 100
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
	if s == nil && a.Kind == Name && len(down) > 0 {
		out.Thing, _ = shows.thing(a.Now(), down[0])
		out.Thing.There = true // it is a name, and here are those who use it
	}
	if s != nil && (a.Kind == File || a.Kind == Document) && len(kinds) == 0 && !strings.HasPrefix(s.Kind, Unread) {
		linked := map[string]bool{s.Address: true}
		for address := range shows.here {
			linked[address] = true
		}
		out.Alike, err = k.alike(ctx, sets, p, *s, linked)
	}
	return out, err
}

const mostOwn = 400 // relations of one source: all of them

// pen writes relations down as somebody reads them.
type pen struct {
	k    *Keeper
	p    Project
	here map[string]persistence.MemorySource
	by   map[string][]string // the documents that have a name
}

// pen asks for all that these relations name, in one question.
func (k *Keeper) pen(ctx context.Context, ids []int64, p Project, by map[string][]string, all []persistence.MemoryRelation) (pen, error) {
	var addresses []string
	for _, r := range all {
		addresses = append(addresses, p.alias(r.Target)...)
		addresses = append(addresses, r.From)
		addresses = append(addresses, by[r.Target]...)
	}
	slices.Sort(addresses)
	some, err := k.named(ctx, ids, slices.Compact(addresses))
	here := map[string]persistence.MemorySource{}
	for _, s := range some {
		here[s.Address] = s
	}
	return pen{k, p, here, by}, err
}

// thing is what stands at an address that a relation names, and when it changed.
func (w pen) thing(address string, r persistence.MemoryRelation) (Thing, time.Time) {
	names := w.p.alias(address)
	if is := w.by[address]; len(is) == 1 {
		names = is
	}
	for _, name := range names {
		if s, is := w.here[name]; is {
			return w.k.thing(w.p, s), s.Changed
		}
	}
	t := w.k.missing(w.p, address)
	if t.Kind == Name || t.Kind == Term {
		t.Title = cmp.Or(labelOf(t.Title, r.Quote), t.Title)
		t.There = t.There || r.Kind == Names || r.Kind == Called || len(w.by[address]) > 1
	}
	return t, time.Time{}
}

func (w pen) line(r persistence.MemoryRelation) (line Line, is bool) {
	says, is := w.here[r.From]
	if !is {
		return line, false
	}
	from, _ := w.thing(r.From, r)
	to, _ := w.thing(r.Target, r)
	at := addressOf(says)
	at.Place = r.Place
	line = Line{Kind: r.Kind, From: from, To: to, Quote: r.Quote, Place: at.String(), State: r.State, Page: r.Page}
	if means, _ := ParseAddress(to.ID); (means.Kind == File || means.Kind == Document) && r.TargetPlace != "" && to.There {
		means.Place = r.TargetPlace
		line.At = means.String()
	}
	return line, true
}

func targets(all []persistence.MemoryRelation) (names []string) {
	for _, r := range all {
		if a, _ := ParseAddress(r.Target); a.Kind == Name && !slices.Contains(names, r.Target) {
			names = append(names, r.Target)
		}
	}
	return names
}

// byName are the documents that have these names, of those that these sets see.
func (k *Keeper) byName(ctx context.Context, ids []int64, names []string) (map[string][]string, error) {
	by := map[string][]string{}
	if len(names) == 0 {
		return by, nil
	}
	says, err := k.o.Store.Relations(ctx, ids, persistence.MemoryRelationQuery{To: names, Kinds: []string{Called}})
	for _, r := range says {
		if !slices.Contains(by[r.Target], r.From) {
			by[r.Target] = append(by[r.Target], r.From)
		}
	}
	return by, err
}

// unnamed is the document that has a name, and the name itself when none or more than one has it.
func (k *Keeper) unnamed(ctx context.Context, ids []int64, a Address) (Address, error) {
	if a.Kind != Name {
		return a, nil
	}
	by, err := k.byName(ctx, ids, []string{a.Now()})
	if is := by[a.Now()]; len(is) == 1 {
		one, _ := ParseAddress(is[0])
		one.Place = a.Place
		return one, err
	}
	return a, err
}

// shared leaves out what leads nowhere: a company or a term that no other source has, and a title that no document has.
func (k *Keeper) shared(ctx context.Context, ids []int64, up []persistence.MemoryRelation, by map[string][]string) ([]persistence.MemoryRelation, error) {
	var names []string
	for _, r := range up {
		if r.Kind == Names || r.Kind == Defines {
			names = append(names, r.Target)
		}
	}
	others := map[string]bool{}
	if len(names) > 0 {
		says, err := k.o.Store.Relations(ctx, ids, persistence.MemoryRelationQuery{To: names, Kinds: []string{Names, Defines}, Limit: 4000})
		if err != nil {
			return nil, err
		}
		for _, r := range says {
			others[r.Target] = others[r.Target] || r.Source != up[0].Source
		}
	}
	return slices.DeleteFunc(up, func(r persistence.MemoryRelation) bool {
		return (r.Kind == Names || r.Kind == Defines) && !others[r.Target] || r.MadeBy == "rule:title" && len(by[r.Target]) == 0
	}), nil
}

// Library is what a project has: from where, how much, how new.
type Library struct {
	Starts  bool    `json:"starts,omitempty"` // the Git server starts now, and is read as soon as it stands
	Sources []From  `json:"sources"`
	Newest  []Thing `json:"newest"`           // decisions that hold, the newest first
	Center  string  `json:"center,omitempty"` // the one of which others speak most
	Scans   *Scans  `json:"scans,omitempty"`  // how far the pages that are a picture are read, nil when there are none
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
	who.Person = "" // what lies elsewhere stands with the connection of the person, see internal/sources
	k, _, ids, err := k.sees(ctx, who)
	if err != nil {
		return nil, err
	}
	out := &Library{Starts: k.starts(who.Project), Sources: []From{}, Newest: []Thing{}}
	origins, err := k.o.Store.Origins(ctx, who.Project)
	if err != nil {
		return nil, err
	}
	k.wanted(who.Project, origins)
	if out.Scans, err = k.scans(ctx, who.Project, ""); err != nil {
		return nil, err
	}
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
