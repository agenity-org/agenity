package artifacts

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"
)

func anybody(Artifact) bool { return true }

// Each thing lies in one pile, by rules that can be read: whose it was, which project it names, what its tickets are about, how
// old it is, which word they share.
func TestPiles(t *testing.T) {
	const month = 30 * 24 * time.Hour
	now := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	is := func(title, person string, days int, how ...func(*Artifact)) Artifact {
		a := Artifact{ID: title, Title: title, Person: person, Level: Project, Changed: now.AddDate(0, 0, -days)}
		for _, h := range how {
			h(&a)
		}
		return a
	}
	asked := func(a *Artifact) { a.Asked = true }
	all := []Artifact{
		is("Prices of the bakery", "", 1),
		is("Opening hours for the long weekend", "", 2),
		is("Hours", "", 1),                            // one word is not enough
		is("The bakery in the harbour office", "", 1), // it names two projects
		is("A letter", "", 40),
		is("A question", "", 41, asked),
		is("Garden in spring", "", 1), is("Water for the garden", "", 2), is("Seeds, garden, autumn", "", 3),
		is("Left behind", "p-gone", 1),
		is("The plan for the project", "", 1), // words that stand everywhere
	}
	of := []About{{Project: "bakery", Titles: []string{"Longer opening hours at the weekend"}}, {Project: "harbour-office"}, {Project: "office"}, {Project: "project"}}
	gone := func(person string) bool { return person == "p-gone" }
	says := func(piles []Pile) string {
		var b strings.Builder
		for _, p := range piles {
			fmt.Fprintf(&b, "%s %s%s%s:", p.Why, p.Project, p.Word, p.Person)
			for _, a := range p.Things {
				b.WriteString(" " + a.Title + ";")
			}
			b.WriteString("\n")
		}
		return b.String()
	}
	const want = `together garden: Garden in spring; Water for the garden; Seeds, garden, autumn;
old : A letter;
gone p-gone: Left behind;
name bakery: Prices of the bakery;
tickets bakery: Opening hours for the long weekend;
name harbour-office: The bakery in the harbour office;
waits : A question;
rest : Hours; The plan for the project;
`
	if got := says(Piles(all, of, gone, now, month)); got != want {
		t.Errorf("sorted into\n%swant\n%s", got, want)
	}
	if got := Piles(nil, of, gone, now, month); len(got) != 0 {
		t.Errorf("of nothing: %+v", got)
	}
	two := []About{{Project: "north"}, {Project: "south"}}
	if got := says(Piles([]Artifact{is("North and south", "", 1)}, two, gone, now, month)); got != "rest : North and south;\n" {
		t.Errorf("what is as much of one as of the other goes to neither: %s", got)
	}
}

// A yes moves what it says and nothing else, and taking it back puts back what nobody has touched since.
func TestAYesCanBeTakenBack(t *testing.T) {
	l, _, _ := library(t)
	ctx := t.Context()
	lies := func(name, person string) Artifact {
		n := one(name+".md", "# "+name+"\n\nOf "+person)
		n.Team, n.Person, n.By = "default", person, "agent-"+name
		a, _ := gives(t, l, n)
		return a
	}
	cake, bread, tea := lies("Cake", "ada"), lies("Bread", "ada"), lies("Tea", "grace")
	elsewhere, _ := gives(t, l, one("costs.md", "# Costs\n"))
	loose := func() (all []string) {
		t.Helper()
		list, err := l.Loose(ctx)
		if err != nil {
			t.Fatal(err)
		}
		for _, a := range list {
			all = append(all, a.Title)
		}
		return all
	}
	puts := func(to Place, ids ...string) Yes {
		t.Helper()
		yes, err := l.Puts(ctx, "ada", ids, func(a Artifact) bool { return a.Person == "ada" }, to)
		if err != nil {
			t.Fatal(err)
		}
		return yes
	}
	back := func(yes Yes, want int) {
		t.Helper()
		if n, err := l.TakesBack(ctx, "ada", yes.ID, anybody); err != nil || n != want {
			t.Errorf("taken back: %d, %v, want %d", n, err, want)
		}
	}
	now := func(id string) Artifact {
		t.Helper()
		a, err := l.One(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		return a
	}

	yes := puts(Place{Team: "reader", Repo: "r"}, cake.ID, bread.ID, tea.ID, elsewhere.ID, "art-none")
	if len(yes.Were) != 2 || now(cake.ID).Team != "reader" || now(cake.ID).Repo != "r" || now(tea.ID).Team != "default" {
		t.Errorf("the first yes: %+v", yes)
	}
	if !now(cake.ID).Changed.Equal(cake.Changed) {
		t.Error("whoever sorts it has not changed it")
	}
	if got := loose(); !reflect.DeepEqual(got, []string{"Tea"}) {
		t.Errorf("left are %q", got)
	}
	if _, err := l.Leaves(ctx, bread.ID); err != nil { // somebody throws it out there
		t.Fatal(err)
	}
	back(yes, 1)
	if is := now(cake.ID); is.Team != "default" || is.Repo != cake.Repo || is.Sorted != "" {
		t.Errorf("it lies again where it was: %+v", is)
	}
	if _, err := l.TakesBack(ctx, "ada", yes.ID, anybody); err != ErrNotThere {
		t.Errorf("once more: %v", err)
	}

	// Away, until its agent brings a new version. Then the yes moves nothing back any more that is not there.
	away := puts(Place{Away: true}, cake.ID)
	if got := loose(); !reflect.DeepEqual(got, []string{"Tea"}) {
		t.Errorf("one is away, and there are %q", got)
	}
	if all, err := l.List(ctx, Query{Title: "cake"}); err != nil || len(all) != 1 {
		t.Errorf("a search finds %+v, %v", all, err)
	}
	back(away, 1)
	puts(Place{Away: true}, cake.ID)
	n := one("Cake.md", "# Cake\n\nWith plums")
	n.Team, n.Person, n.By = "default", "ada", "agent-Cake"
	if a, came := gives(t, l, n); came != Next || a.ID != cake.ID || a.Away {
		t.Errorf("its agent goes on with it: %s %+v", came, a)
	}

	// To a person, who sorts it on. What was moved again stays there.
	given := puts(Place{Person: "grace"}, cake.ID)
	if _, err := l.Puts(ctx, "grace", []string{cake.ID}, anybody, Place{Team: "reader"}); err != nil {
		t.Fatal(err)
	}
	back(given, 0)
	if is := now(cake.ID); is.Team != "reader" || is.Person != "grace" {
		t.Errorf("Grace has sorted it on: %+v", is)
	}

	// Whoever has another ID from now on has said it still.
	if err := l.Becomes(ctx, "grace", "p-1"); err != nil {
		t.Fatal(err)
	}
	all, err := l.Yeses(ctx, "p-1")
	if err != nil || len(all) != 1 || all[0].Were[0].Person != "p-1" {
		t.Errorf("said by the one who was Grace: %+v, %v", all, err)
	}
	if old, _ := l.Yeses(ctx, "grace"); len(old) != 0 {
		t.Errorf("and still by Grace: %+v", old)
	}
}
