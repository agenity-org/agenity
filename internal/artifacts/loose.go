package artifacts

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/agenity-org/agenity/internal/persistence"
)

// What lies in no project is sorted into piles by plain rules over its words, and a person says yes once for each pile
// (docs/adr/0083). A yes moves the entries and no file, and keeps where each was, so it can be taken back.

// Why says what the things of a pile have in common.
type Why string

const (
	OfSomebodyGone Why = "gone"     // whoever had it made is not here any more
	NamesProject   Why = "name"     // the name of a project stands in its title or its path
	LikeTickets    Why = "tickets"  // it has two words or more of one ticket of a project
	WaitsForWord   Why = "waits"    // its person was asked where it stays
	IsOld          Why = "old"      // nobody has changed it for long
	Together       Why = "together" // they share a word that says something, and no project has it
	IsRest         Why = "rest"
)

const (
	aPile    = 3 // so many make a pile of their own
	wordsOne = 2 // so many words of one ticket, and it is about that
)

// About is what a project is called and what its tickets are about.
type About struct {
	Project string
	Titles  []string
}

// Pile is what one yes is for.
type Pile struct {
	Why     Why
	Project string // NamesProject, LikeTickets
	Word    string // Together
	Person  string // OfSomebodyGone
	Things  []Artifact
}

var wordsIn = regexp.MustCompile(`[\p{L}\p{N}]+`)

// saysNothing are words that stand in the titles of everything.
var saysNothing = func() map[string]bool {
	all := map[string]bool{}
	for _, w := range strings.Fields(`about after again agent agents also answer before below best better between both change check compare data date
		days document documents done draft draw each every file files final first from good have help here html idea ideas image images index into
		january february march april june july august september october november december monday tuesday wednesday thursday friday saturday sunday
		just last like line list look make many month more most much must name need next note notes number numbers only open other over overview
		page pages part picture pictures plan project projects report result results says second show shows some start summary table team test text
		than that their them then there these they thing things this three ticket tickets time title today tomorrow under until update used user
		version want week weeks were what when where which while will with without work works would year your yours`) {
		all[w] = true
	}
	return all
}()

// wordsOf are the words of a text in small letters, each once.
func wordsOf(text string) map[string]bool {
	all := map[string]bool{}
	for _, w := range wordsIn.FindAllString(strings.ToLower(text), -1) {
		all[w] = true
	}
	return all
}

func saysMuch(word string) bool { return len([]rune(word)) >= 4 && !saysNothing[word] }

// words are those by which one is sorted: its title, how it begins, and what its file is called.
func (a Artifact) words() map[string]bool {
	return wordsOf(a.Title + " " + a.Look.Words + " " + a.path)
}

// Piles sorts what lies in no project. Each thing is in one pile, and with the same things the same piles come. gone says of a
// person that they are not here any more.
func Piles(all []Artifact, of []About, gone func(person string) bool, now time.Time, old time.Duration) []Pile {
	type about struct {
		project string
		name    map[string]bool
		titles  []map[string]bool
	}
	projects := make([]about, 0, len(of))
	for _, p := range of {
		is := about{project: p.Project, name: wordsOf(p.Project)}
		if allOf(is.name, func(w string) bool { return saysNothing[w] }) {
			is.name = nil // a project called "work" has no name that says something
		}
		for _, title := range p.Titles {
			is.titles = append(is.titles, wordsOf(title))
		}
		projects = append(projects, is)
	}
	var piles []Pile
	into := func(p Pile, a Artifact) {
		at := slices.IndexFunc(piles, func(q Pile) bool { return q.Why == p.Why && q.Project == p.Project && q.Person == p.Person })
		if at < 0 {
			piles, at = append(piles, p), len(piles)
		}
		piles[at].Things = append(piles[at].Things, a)
	}
	var left []Artifact
	for _, a := range all {
		if gone(a.Person) {
			into(Pile{Why: OfSomebodyGone, Person: a.Person}, a)
			continue
		}
		has, named, why, which, most, twice := a.words(), wordsOf(a.Title+" "+a.path), NamesProject, "", 0, false
		for _, p := range projects {
			if len(p.name) > 0 && allOf(p.name, func(w string) bool { return named[w] }) {
				if n := len(p.name); n > most {
					which, most, twice = p.project, n, false
				} else if n == most {
					twice = true
				}
			}
		}
		if which == "" {
			why = LikeTickets
			for _, p := range projects {
				n := 0
				for _, title := range p.titles {
					n = max(n, shares(has, title))
				}
				if n < wordsOne || n < most {
					continue
				}
				which, most, twice = p.project, n, n == most
			}
		}
		switch {
		case which != "" && !twice:
			into(Pile{Why: why, Project: which}, a)
		case a.Waits():
			into(Pile{Why: WaitsForWord}, a)
		case now.Sub(a.Changed) > old:
			into(Pile{Why: IsOld}, a)
		default:
			left = append(left, a)
		}
	}
	for len(left) >= aPile {
		word, n := mostCommon(left)
		if n < aPile {
			break
		}
		p := Pile{Why: Together, Word: word}
		left = slices.DeleteFunc(left, func(a Artifact) bool {
			if !wordsOf(a.Title)[word] {
				return false
			}
			p.Things = append(p.Things, a)
			return true
		})
		piles = append(piles, p)
	}
	if len(left) > 0 {
		piles = append(piles, Pile{Why: IsRest, Things: left})
	}
	// The biggest first. Behind them what stays with its person anyway.
	stays := func(p Pile) int { return slices.Index([]Why{WaitsForWord, IsRest}, p.Why) }
	slices.SortStableFunc(piles, func(a, b Pile) int {
		return cmp.Or(cmp.Compare(stays(a), stays(b)), cmp.Compare(len(b.Things), len(a.Things)), cmp.Compare(a.Project+a.Word, b.Project+b.Word))
	})
	return piles
}

// mostCommon is the word that stands in the titles of most of them.
func mostCommon(all []Artifact) (word string, n int) {
	in := map[string]int{}
	for _, a := range all {
		for w := range wordsOf(a.Title) {
			if saysMuch(w) {
				in[w]++
			}
		}
	}
	for w, m := range in {
		if m > n || m == n && w < word {
			word, n = w, m
		}
	}
	return word, n
}

func shares(a, b map[string]bool) (n int) {
	for w := range a {
		if b[w] && saysMuch(w) {
			n++
		}
	}
	return n
}

func allOf(words map[string]bool, is func(string) bool) bool {
	return !anyOf(words, func(w string) bool { return !is(w) })
}

func anyOf(words map[string]bool, is func(string) bool) bool {
	for w := range words {
		if is(w) {
			return true
		}
	}
	return false
}

// Place is where something lies. A yes fills in one of its three.
type Place struct {
	Team   string `json:"team,omitempty"`
	Repo   string `json:"repo,omitempty"`
	Person string `json:"person,omitempty"`
	Away   bool   `json:"away,omitempty"`
}

// Yes is what a person has said about a pile.
type Yes struct {
	ID   string    `json:"id"`
	By   string    `json:"by,omitempty"`
	At   time.Time `json:"at"`
	To   Place     `json:"to"`
	Were []Was     `json:"were"`
}

// Was is where one of them lay before.
type Was struct {
	ID     string `json:"id"`
	Sorted string `json:"sorted,omitempty"` // the yes that had put it there
	Place
}

// Loose are those that lie in no project, in no repository and not put away, the last changed first.
func (l *Library) Loose(ctx context.Context) ([]Artifact, error) {
	all, err := l.List(ctx, Query{Teams: persistence.NoProject, Here: true, Level: string(Project)})
	return slices.DeleteFunc(all, func(a Artifact) bool { return !a.isLoose() }), err
}

func (a Artifact) isLoose() bool {
	return a.InNoProject() && a.Level == Project && a.Where == "" && !a.Away && a.left.IsZero()
}

// Puts does with one yes what it says for all of them that still lie in no project and about which whoever said it may say it. The
// things and the yes are written in one step.
func (l *Library) Puts(ctx context.Context, by string, ids []string, may func(Artifact) bool, to Place) (yes Yes, err error) {
	id, err := uuid.NewV7()
	if err != nil {
		return yes, err
	}
	yes = Yes{ID: "yes-" + id.String(), By: by, At: l.now().UTC(), To: to}
	in := make(map[string]bool, len(ids))
	for _, id := range ids {
		in[id] = true
	}
	err = l.sorts(ctx, Query{Teams: persistence.NoProject, Here: true}, func(a *Artifact) bool {
		if !in[a.ID] || !a.isLoose() || !may(*a) {
			return false
		}
		yes.Were = append(yes.Were, Was{ID: a.ID, Sorted: a.Sorted, Place: Place{a.Team, a.Repo, a.Person, a.Away}})
		switch a.Sorted = yes.ID; {
		case to.Away:
			a.Away = true
		case to.Team != "":
			a.Team, a.Repo = to.Team, to.Repo
		default:
			a.Person = to.Person
		}
		return true
	}, func(c *persistence.LibraryChange) error {
		if len(yes.Were) > 0 {
			c.Yeses = []persistence.LibraryYesRow{yes.row()}
		}
		return nil
	})
	return yes, err
}

// TakesBack puts back what a yes has moved and nobody has touched since: what was thrown out, kept in the repository, given to
// everybody or moved again stays where it is, and so does what whoever asks may not take out of its project any more. n is how many
// lie again where they were.
func (l *Library) TakesBack(ctx context.Context, by, id string, may func(Artifact) bool) (n int, err error) {
	all, err := l.Yeses(ctx, by)
	if err != nil {
		return 0, err
	}
	at := slices.IndexFunc(all, func(y Yes) bool { return y.ID == id })
	if at < 0 {
		return 0, ErrNotThere
	}
	were := map[string]Was{}
	for _, w := range all[at].Were {
		were[w.ID] = w
	}
	err = l.sorts(ctx, Query{}, func(a *Artifact) bool {
		w, is := were[a.ID]
		if !is || a.Sorted != id || a.Level != Project || a.Where != "" || !may(*a) {
			return false
		}
		a.Team, a.Repo, a.Person, a.Away, a.Sorted = w.Team, w.Repo, w.Person, w.Away, w.Sorted
		n++
		return true
	}, func(c *persistence.LibraryChange) error { c.Undone = []string{id}; return nil })
	return n, err
}

// Yeses are those of a person that were not taken back, the newest first.
func (l *Library) Yeses(ctx context.Context, by string) ([]Yes, error) {
	rows, err := l.store.Yeses(ctx, by)
	if err != nil {
		return nil, err
	}
	all := make([]Yes, len(rows))
	for i, r := range rows {
		if err := json.Unmarshal(r.Body, &all[i]); err != nil {
			return nil, fmt.Errorf("the yes %s cannot be read: %w", r.ID, err)
		}
	}
	return all, nil
}

func (y Yes) row() persistence.LibraryYesRow {
	return persistence.LibraryYesRow{ID: y.ID, Person: y.By, At: y.At.UnixNano(), Body: inJSON(y)}
}

// yesesBecome gives what somebody has said yes to, and what it was about, to the ID that they have from now on. The caller holds mu.
func (l *Library) yesesBecome(ctx context.Context, was, now string, c *persistence.LibraryChange) error {
	all, err := l.Yeses(ctx, was)
	for _, y := range all {
		y.By = now
		for i := range y.Were {
			if y.Were[i].Person == was {
				y.Were[i].Person = now
			}
		}
		c.Yeses = append(c.Yeses, y.row())
	}
	return err
}
