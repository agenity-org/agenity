package memory

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/persistence"
	"github.com/agenity-org/agenity/internal/persistence/sqlite"
)

// theirs says who may open a document where it lies.
type theirs struct {
	closed map[string][]string // the name of a document, and the persons who may not open it
	dead   bool
	asked  [][]string
}

func (r *theirs) May(_ context.Context, _ string, persons, names []string) ([]bool, string) {
	r.asked = append(r.asked, names)
	if r.dead {
		return nil, "OneDrive did not answer."
	}
	may := make([]bool, len(names))
	for i, n := range names {
		may[i] = !slices.ContainsFunc(persons, func(p string) bool { return slices.Contains(r.closed[n], p) })
	}
	return may, ""
}

func elsewhere(t *testing.T) (*Keeper, *theirs) {
	t.Helper()
	r := newRepo(t)
	r.commit("a plan", map[string]string{"docs/plan.md": "# Plan\n\nWe open the bakery in May. The Supply Agreement says what the flour costs.\n"})
	k, rights := keeper(aStore(t), map[string]*repo{shop: r}), &theirs{closed: map[string][]string{}}
	k.Behind(rights)
	k.mustRead(t, shop)
	contract := wordFile(t, para("Title", "Supply Agreement"), para("Heading1", "Price"), para("", "The heliotrope flour costs 41 dirhams for each sack."), para("Heading1", "Delay"), para("", "For a late delivery the seller pays 2 percent."))
	k.brings(t, Elsewhere{Name: "m/d/1", File: "Supply Agreement.docx", Content: contract, Readers: []string{"mira", "omar"}},
		Elsewhere{Name: "m/d/2", File: "First Amendment.md", Content: []byte("# First Amendment to the Supply Agreement\n\nClause 2 of the Supply Agreement is replaced: for a late delivery the seller pays 5 percent.\n"), Readers: []string{"mira"}},
		Elsewhere{Name: "m/d/3", File: "stamps 2027.tiff", Why: "picture", Readers: []string{"mira"}})
	return k, rights
}

func (k *Keeper) brings(t *testing.T, all ...Elsewhere) {
	t.Helper()
	for i := range all {
		all[i].Sum, all[i].Changed, all[i].Link = "s", time.Now(), "https://files.example.com/"+all[i].Name
	}
	if err := k.Bring(t.Context(), shop, all...); err != nil {
		t.Fatal(err)
	}
}

func TestADocumentIsFoundByWhoHasIt(t *testing.T) {
	k, _ := elsewhere(t)
	hits := k.ask(t, Reader{Project: shop, Person: "omar"}, "What does the flour cost?").Results
	i := slices.IndexFunc(hits, func(h Hit) bool { return h.ID == "document:m/d/1#art_1" })
	if i < 0 || !strings.Contains(hits[i].Text, "41 dirhams") || hits[i].Link != "https://files.example.com/m/d/1" {
		t.Fatalf("omar has the contract: %s", asJSON(t, hits))
	}
	for who, reader := range map[string]Reader{"nobody": {Project: shop}, "eva": {Project: shop, Person: "eva"}, "mir": {Project: shop, Person: "mir"}, "omar with eva": {Project: shop, Person: "omar eva"}} {
		if a := k.ask(t, reader, "What does the heliotrope flour cost?"); strings.Contains(asJSON(t, a), "document:") || !slices.Contains(a.Unknown, "heliotrope") && len(a.Results) == 0 {
			t.Errorf("%s has it not: %s", who, asJSON(t, a))
		}
		if _, err := k.Open(t.Context(), reader, "document:m/d/1"); err != ErrNotHere {
			t.Errorf("%s opens it: %v", who, err)
		}
	}
	if a := k.ask(t, Reader{Project: shop, Person: "omar mira"}, "What does the heliotrope flour cost?"); len(a.Results) == 0 {
		t.Error("both who read along have it")
	}
}

// Whatever kind of file it is, a hit opens at the words that were shown.
func TestAHitOpensAtItsWords(t *testing.T) {
	k, _ := elsewhere(t)
	k.brings(t, Elsewhere{Name: "m/d/4", File: "Rent.md", Content: []byte("# Rent\n\nBetween Ann and Ben.\n\n## 2. Term\n\nThe tuberose shop is rented until May.\nThen for a year.\n\n## 3. Rent\n\nThe rent is 900 a month.\n"), Readers: []string{"mira"}},
		Elsewhere{Name: "m/d/5", File: "Notes.txt", Content: []byte("The oven\n\nThe wisteria oven is new.\n\nIt needs a chimney.\n"), Readers: []string{"mira"}})
	mira := Reader{Project: shop, Person: "mira"}
	for words, want := range map[string]string{"What does the heliotrope flour cost?": "41 dirhams", "How long is the tuberose shop rented?": "until May", "Is the wisteria oven new?": "oven is new"} {
		hits := slices.DeleteFunc(k.ask(t, mira, words).Results, func(h Hit) bool { return !strings.Contains(h.Text, want) })
		if len(hits) != 1 {
			t.Errorf("%s: %s", words, asJSON(t, hits))
			continue
		}
		o, err := k.Open(t.Context(), mira, hits[0].ID)
		if err != nil {
			t.Fatal(err)
		}
		asked := slices.DeleteFunc(slices.Clone(o.Parts), func(p Passage) bool { return !p.Asked })
		if !slices.ContainsFunc(asked, func(p Passage) bool { return strings.Contains(p.Text, want) }) || len(asked) > 2 {
			t.Errorf("%s opens at %s", words, asJSON(t, o))
		}
	}
}

func TestADocumentIsOpenedByItsClause(t *testing.T) {
	k, _ := elsewhere(t)
	mira := Reader{Project: shop, Person: "mira"}
	hits := k.ask(t, mira, "What does the seller pay for a late delivery?").Results
	if got := names(hits); len(got) < 2 || got[0] != "document:m/d/2" {
		t.Fatalf("what was changed stands behind what changed it: %v", got)
	}
	i := slices.IndexFunc(hits, func(h Hit) bool { return strings.HasPrefix(h.ID, "document:m/d/1") })
	if hits[i].State != Amended || hits[i].By == nil {
		t.Errorf("clause 2 was changed: %s", asJSON(t, hits[i]))
	}
	o, err := k.Open(t.Context(), mira, hits[i].ID)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(o.Parts, func(p Passage) bool { return p.Asked && strings.Contains(p.Text, "2 percent") }) ||
		!slices.ContainsFunc(o.Parts, func(p Passage) bool { return p.Asked && p.By != nil }) || !strings.Contains(o.Text, "41 dirhams") || o.Link == "" {
		t.Errorf("a quote opens its clause in the document: %s", asJSON(t, o))
	}
	text, err := k.Open(t.Context(), mira, "document:m/d/2")
	if err != nil || !strings.Contains(text.Text, "5 percent") || text.Title != "First Amendment to the Supply Agreement" {
		t.Errorf("a plain text: %s, %v", asJSON(t, text), err)
	}
	picture, err := k.Open(t.Context(), mira, "document:m/d/3")
	if err != nil || picture.Unread != "picture" || picture.Title != "stamps 2027.tiff" {
		t.Errorf("one that nobody can read has a name: %s, %v", asJSON(t, picture), err)
	}
	around, err := k.Related(t.Context(), mira, "document:m/d/1", nil, 10)
	if err != nil || !strings.Contains(asJSON(t, around.Down), "document:m/d/2") || !strings.Contains(asJSON(t, around.Down), "docs/plan.md") {
		t.Errorf("the plan names it, and the amendment changes it: %s, %v", asJSON(t, around), err)
	}
}

// Whatever is asked, an answer must be the same as if the document that is closed there were not here at all.
func TestAClosedDocumentIsAsIfItWereNotHere(t *testing.T) {
	k, rights := elsewhere(t)
	mira := Reader{Project: shop, Person: "mira"}
	all := func() string {
		var is strings.Builder
		for _, q := range []string{"heliotrope", "heliotrope dirhams sack", "percent late delivery", "bakery May percent", "stamps 2027.tiff", "clause 2 of the Supply Agreement", "First Amendment"} {
			fmt.Fprintf(&is, "%s: %s\n", q, asJSON(t, k.ask(t, mira, q)))
		}
		for _, id := range []string{"document:m/d/1", "document:m/d/2", "document:m/d/3", "document:m/d/9", "docs/plan.md", "clause 2 of the Supply Agreement", "name:supply%20agreement"} {
			o, err := k.Open(t.Context(), mira, id)
			fmt.Fprintf(&is, "%s: %s %v\n", id, asJSON(t, o), err)
			r, err := k.Related(t.Context(), mira, id, nil, 10)
			fmt.Fprintf(&is, "%s: %s %v\n", id, asJSON(t, r), err)
		}
		l, err := k.Library(t.Context(), mira)
		fmt.Fprintf(&is, "%s %v\n", asJSON(t, l), err)
		return is.String()
	}
	open := all()
	rights.closed = map[string][]string{"m/d/1": {"mira"}, "m/d/2": {"mira"}, "m/d/3": {"mira"}}
	closed := all()
	if err := k.TakeAway(t.Context(), shop, "m/d/1", "m/d/2", "m/d/3"); err != nil {
		t.Fatal(err)
	}
	if gone := all(); closed != gone {
		t.Errorf("closed and gone differ:\n%s", difference(closed, gone))
	}
	if open == closed || strings.Contains(closed, "41 dirhams") {
		t.Error("the questions do not reach the documents")
	}
}

func difference(a, b string) string {
	one, two := strings.Split(a, "\n"), strings.Split(b, "\n")
	for i := range min(len(one), len(two)) {
		if one[i] != two[i] {
			return strings.Join(one[max(0, i-12):min(len(one), i+4)], "\n") + "\n---- and ----\n" + strings.Join(two[max(0, i-3):min(len(two), i+4)], "\n")
		}
	}
	return "one is longer"
}

func TestOnlyTheAmendmentIsClosed(t *testing.T) {
	k, rights := elsewhere(t)
	rights.closed["m/d/2"] = []string{"mira"}
	mira := Reader{Project: shop, Person: "mira"}
	o, err := k.Open(t.Context(), mira, "document:m/d/1")
	if err != nil {
		t.Fatal(err)
	}
	if text := asJSON(t, o); strings.Contains(text, "m/d/2") || strings.Contains(text, "First Amendment") || len(o.Changed) > 0 {
		t.Errorf("the contract says what the closed one changes: %s", text)
	}
	if hits := k.ask(t, mira, "What does the seller pay for a late delivery?").Results; len(hits) == 0 || strings.Contains(asJSON(t, hits), "m/d/2") || hits[0].State != Current {
		t.Errorf("the closed one shows in the open one: %s", asJSON(t, hits))
	}
}

func TestNoAnswerIsNo(t *testing.T) {
	k, rights := elsewhere(t)
	rights.dead = true
	mira := Reader{Project: shop, Person: "mira"}
	a := k.ask(t, mira, "What does the heliotrope flour cost?")
	if text := asJSON(t, a.Results) + asJSON(t, a.Near); strings.Contains(text, "document:") {
		t.Errorf("a document without a yes: %s", text)
	}
	if i := slices.IndexFunc(a.Silent, func(s Silent) bool { return s.Source == Documents }); i < 0 || a.Silent[i].Why != "OneDrive did not answer." {
		t.Errorf("it says that the source did not answer: %+v", a.Silent)
	}
	if len(rights.asked) != 1 {
		t.Errorf("one that does not answer was asked %d times", len(rights.asked))
	}
	if _, err := k.Open(t.Context(), mira, "document:m/d/1"); err != ErrNotHere {
		t.Errorf("it opens: %v", err)
	}
	k.Behind(nil)
	if text := asJSON(t, k.ask(t, mira, "What does the heliotrope flour cost?")); strings.Contains(text, "document:") {
		t.Errorf("nobody can be asked, and it is found: %s", text)
	}
}

// Of a hundred documents that all have the word, those behind the closed ones are found, with few questions.
func TestTheNextOnesAreAskedFor(t *testing.T) {
	k, rights := elsewhere(t)
	var many []Elsewhere
	for i := range 100 {
		d := Elsewhere{Name: fmt.Sprintf("m/d/n%02d", i), File: fmt.Sprintf("minutes %d.md", i), Readers: []string{"mira"}, Content: []byte(fmt.Sprintf("# Minutes %d\n\nWe spoke of the oleander%s.\n", i, strings.Repeat(" and of many other things", i)))}
		if many = append(many, d); i < 30 {
			rights.closed[d.Name] = []string{"mira"}
		}
	}
	k.brings(t, many...)
	mira := Reader{Project: shop, Person: "mira"}
	hits := k.ask(t, mira, "oleander").Results
	if len(hits) != 5 || strings.Contains(asJSON(t, hits), "Minutes 29") || !strings.Contains(asJSON(t, hits), "Minutes 30") {
		t.Errorf("the best thirty are closed: %s", asJSON(t, hits))
	}
	if len(rights.asked) > rightsAsked || slices.ContainsFunc(rights.asked, func(n []string) bool { return len(n) > RightsAtOnce }) {
		t.Errorf("%d questions", len(rights.asked))
	}
	for _, d := range many {
		rights.closed[d.Name] = []string{"mira"}
	}
	rights.asked = nil
	if a := k.ask(t, mira, "oleander"); len(a.Results)+len(a.Near) > 0 || !slices.Equal(a.Unknown, []string{"oleander"}) || len(rights.asked) > rightsBest {
		t.Errorf("all are closed, and after %d questions it says %s", len(rights.asked), asJSON(t, a))
	}
}

func TestWhatIsWorthToFetch(t *testing.T) {
	for _, c := range []struct {
		file string
		size int64
		why  string
	}{{"a.docx", 1000, ""}, {"a.pdf", 2 << 30, "large"}, {"A.PDF", 1000, ""}, {"notes.txt", 500, ""}, {"notes.md", 2e6, "large"}, {"scan.JPG", 5, "scan"}, {"old.doc", 5, "older"}, {"film.mp4", 5, "other"}, {"nothing", 5, "other"}} {
		if _, why := Fetched(c.file, c.size); why != c.why {
			t.Errorf("%s of %d: %q", c.file, c.size, why)
		}
	}
}

func aStore(t *testing.T) persistence.Store {
	t.Helper()
	s, err := sqlite.NewStore(t.Context(), filepath.Join(t.TempDir(), "memory.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}
