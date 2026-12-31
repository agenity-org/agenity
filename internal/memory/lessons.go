package memory

import (
	"cmp"
	"context"
	"maps"
	"math"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/agenity-org/agenity/internal/persistence"
)

// The lessons that the repository of a project has, and which of them fit a ticket (docs/adr/0036, 12). Who may write
// one and what became of it is in internal/lessons.

// Learned is a lesson as it stands in the repository.
type Learned struct {
	Thing
	Text    string // without its title
	Changed time.Time
	State   string   // Current, Old or Moved
	Moved   []string // lines that it rests on and that are not there any more
	About   []string // the files and folders that it names
	Fits    []string // of an answer to LessonsFor: the files and words by which it does
}

var titleLine = regexp.MustCompile(`^\s*#[ \t][^\n]*`)

const (
	// What the shared words have to weigh together. A word that one passage in n has weighs log n, so this is as much as two words
	// that each stand in one of forty. It does not grow with the project: measured against the rarest word that there is, every
	// other word weighed less with each text that a project wrote, and its lessons stayed away from the tickets that they fit.
	usualFit = 7.5
	// In a project with few texts no word can weigh much. There it is as much as one and a half words that stand nowhere else.
	fitOfFew = 1.5
	inTitle  = 1.5 // a word of its title, against one of its text
)

// Lessons are those that somebody may read, the newest change first.
func (k *Keeper) Lessons(ctx context.Context, who Reader) ([]Learned, error) {
	k, _, ids, err := k.sees(ctx, who)
	if err != nil || len(ids) == 0 {
		return nil, err
	}
	all, _, err := k.lessons(ctx, who, ids)
	return all, err
}

func (k *Keeper) lessons(ctx context.Context, who Reader, ids []int64) ([]Learned, [][]persistence.MemoryPassage, error) {
	sources, err := k.o.Store.Sources(ctx, ids, persistence.MemorySourceQuery{Kinds: []string{Lesson}})
	if err != nil || len(sources) == 0 {
		return nil, nil, err
	}
	states, err := k.states(ctx, ids, sources)
	if err != nil {
		return nil, nil, err
	}
	of := make([]int64, len(sources))
	for i, s := range sources {
		of[i] = s.ID
	}
	says, err := k.o.Store.Relations(ctx, ids, persistence.MemoryRelationQuery{Of: of})
	if err != nil {
		return nil, nil, err
	}
	p, _, _ := k.of(who.Project).now()
	all, texts := make([]Learned, len(sources)), make([][]persistence.MemoryPassage, len(sources))
	for i, s := range sources {
		l := Learned{Thing: k.thing(p, s), Changed: s.Changed, State: Current}
		if texts[i], err = k.o.Store.Passages(ctx, ids, nil, s.ID); err != nil {
			return nil, nil, err
		}
		var text []string
		for _, one := range texts[i] {
			text = append(text, one.Body)
		}
		l.Text = strings.TrimSpace(titleLine.ReplaceAllString(strings.Join(text, "\n\n"), ""))
		if is := states[s.Address]; is.name != "" {
			l.State, l.Moved = is.name, is.moved
		}
		for _, r := range says {
			if a, err := ParseAddress(r.Target); err == nil && r.Source == s.ID && a.Kind == File && !slices.Contains(l.About, a.Name) {
				l.About = append(l.About, a.Name)
			}
		}
		all[i] = l
	}
	return all, texts, nil
}

// LessonsFor finds the lessons that fit a text, such as a ticket, the best first: they name the same file, or they share
// words with it that few other texts of the project have. It gives none rather than one that only comes near.
func (k *Keeper) LessonsFor(ctx context.Context, who Reader, text string, most int) ([]Learned, error) {
	k, sets, ids, err := k.sees(ctx, who)
	if err != nil || len(ids) == 0 {
		return nil, err
	}
	all, passages, err := k.lessons(ctx, who, ids)
	if err != nil || len(all) == 0 {
		return nil, err
	}
	p, _, _ := k.of(who.Project).now()
	text = short(clean(text), 20000)
	var files []string
	for _, at := range p.pointers(Address{}, text) {
		if at.at.Kind == File {
			files = append(files, at.at.Name)
		}
	}
	asks := map[string]bool{}
	for _, t := range tokens(text, "") {
		if word := text[t.from:t.to]; utf8.RuneCountInString(word) > 2 && !stopsAnywhere(fold(word)) {
			for _, f := range forms(strings.ReplaceAll(word, "_", "")) {
				asks[f] = true
			}
		}
	}
	shared, terms := make([]map[string]float64, len(all)), []string{}
	for i, l := range all {
		shared[i] = map[string]float64{}
		title := map[string]bool{}
		for _, t := range termsOf(l.Title, "") {
			title[t] = true
		}
		for _, one := range passages[i] {
			for t := range strings.FieldsSeq(one.Terms) {
				if asks[t] && shared[i][t] == 0 {
					if shared[i][t] = 1; title[t] {
						shared[i][t] = inTitle
					}
					terms = append(terms, t)
				}
			}
		}
	}
	slices.Sort(terms)
	terms = slices.Compact(terms)
	in, err := k.o.Store.Words(ctx, ids, terms)
	if err != nil {
		return nil, err
	}
	total := 0.0
	for _, s := range sets {
		total += float64(s.Passages)
	}
	weight := func(n int) float64 { return math.Log(1 + (total-float64(n)+0.5)/(float64(n)+0.5)) }
	needs, scores := min(usualFit, fitOfFew*weight(1)), map[string]float64{}
	var fit []Learned
	for i, l := range all {
		score := 0.0
		for t, counts := range shared[i] {
			score += counts * weight(in[t])
		}
		for _, f := range l.About {
			if slices.ContainsFunc(files, func(o string) bool { return f == o || under(f, o) || under(o, f) }) {
				l.Fits = append(l.Fits, f)
			}
		}
		if len(l.Fits) == 0 && (score < needs || len(shared[i]) < 2) {
			continue
		}
		for _, t := range slices.SortedFunc(maps.Keys(shared[i]), func(a, b string) int {
			return cmp.Or(cmp.Compare(shared[i][b]*weight(in[b]), shared[i][a]*weight(in[a])), cmp.Compare(a, b))
		}) {
			l.Fits = append(l.Fits, t)
		}
		scores[l.ID] = score + needs*float64(min(len(l.Fits)-len(shared[i]), 1))
		if l.State != Current {
			scores[l.ID] /= 2
		}
		fit = append(fit, l)
	}
	slices.SortStableFunc(fit, func(a, b Learned) int { return cmp.Compare(scores[b.ID], scores[a.ID]) })
	return fit[:min(len(fit), most)], nil
}

// under says whether a file lies in a folder.
func under(file, folder string) bool {
	return path.Ext(folder) == "" && strings.HasPrefix(file, strings.TrimSuffix(folder, "/")+"/")
}

// Source is the address of what was opened, with the place that was asked for and without a version: what a lesson that
// rests on it names.
func (o *Opened) Source() string {
	a, err := ParseAddress(o.ID)
	if err != nil {
		return o.ID
	}
	a.Version, a.Place = "", o.Place
	return a.String()
}

// OfStrangers says whether anybody can have written what is at this address, and not only who may write to the
// repository: a ticket, a pull request, and a document that somebody was given.
func OfStrangers(address string) bool {
	a, err := ParseAddress(address)
	return err != nil || a.Kind != Commit && (a.Kind != File || formatOf(a.Name) != nil || strings.HasPrefix(a.Name, KeptIn))
}

// InText writes an address so that a person can read it and the memory finds it again: a path, #57, a commit.
func InText(address string) string {
	a, err := ParseAddress(address)
	switch {
	case err != nil:
		return address
	case a.Kind == Ticket:
		return "#" + a.Name
	case a.Kind == Change:
		return "pull request #" + a.Name
	case a.Kind == Commit:
		return "commit " + a.Name
	}
	if a.Place != "" {
		a.Name += "#" + a.Place
	}
	return "`" + a.Name + "`"
}

// SameWords says whether two short texts say the same, by their words: three quarters of the one with fewer are in the other.
func SameWords(a, b string) bool {
	words := func(text string) map[string]bool {
		all := map[string]bool{}
		for _, t := range tokens(text, "") {
			if word := text[t.from:t.to]; !stopsAnywhere(fold(word)) {
				all[t.term] = true
			}
		}
		return all
	}
	one, other := words(a), words(b)
	n := min(len(one), len(other))
	return n > 0 && both(one, other)*4 >= n*3
}
