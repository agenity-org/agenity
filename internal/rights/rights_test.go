package rights

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/agenity-org/agenity/internal/persistence"
	"github.com/agenity-org/agenity/internal/persistence/sqlite"
)

// The database, which can be out of order.
type disk struct {
	persistence.ProjectPeopleRepository
	broken  atomic.Bool // also read by the clock of the book
	answers error       // instead of nothing, after it has written
}

var errDisk = errors.New("no space is left on the disk")

func (d *disk) Put(ctx context.Context, all map[string][]persistence.ProjectPerson, changes []persistence.ProjectChange, given ...persistence.AccessChange) error {
	if d.broken.Load() {
		return errDisk
	}
	return errors.Join(d.ProjectPeopleRepository.Put(ctx, all, changes, given...), d.answers)
}

func (d *disk) Rename(ctx context.Context, was, now string) error {
	if d.broken.Load() {
		return errDisk
	}
	return errors.Join(d.ProjectPeopleRepository.Rename(ctx, was, now), d.answers)
}

func (d *disk) LooksEnd(ctx context.Context, ids []string, at time.Time) error {
	if d.broken.Load() {
		return errDisk
	}
	return d.ProjectPeopleRepository.LooksEnd(ctx, ids, at)
}

func (d *disk) Look(ctx context.Context, is persistence.ProjectLook) error {
	if d.broken.Load() {
		return errDisk
	}
	return d.ProjectPeopleRepository.Look(ctx, is)
}

func onDisk(t *testing.T) *disk {
	store, err := sqlite.NewStore(t.Context(), filepath.Join(t.TempDir(), "rights.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return &disk{ProjectPeopleRepository: store.ProjectPeople()}
}

func aBook(t *testing.T, on *disk) *Book {
	t.Helper()
	b, err := Open(t.Context(), on)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// is compares who is in a project, as "ada owns, eve@example.org looks", now and after a restart.
func is(t *testing.T, b *Book, project, want string) {
	t.Helper()
	again := aBook(t, b.repo.(*disk))
	for when, b := range map[string]*Book{"now": b, "after a restart": again} {
		var all []string
		for _, one := range b.People(project) {
			all = append(all, one.Person+one.Mail+" "+string(one.May))
		}
		slices.Sort(all)
		if got := strings.Join(all, ", "); got != want {
			t.Errorf("%s %s has %q, want %q", when, project, got, want)
		}
	}
}

func ok(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestAProjectFromBeforeIsTheFirstPersons(t *testing.T) {
	b := aBook(t, onDisk(t))
	for person, want := range map[string]Set{"": Owns, "ada": None, Nobody: None} {
		if got := b.Of("old", person); got != want.Can() {
			t.Errorf("%q has %q in it, want %q", person, got, want.Can())
		}
	}
	is(t, b, "old", " owns")
	ok(t, b.Let("old", Who{Person: "ada", May: Orders}))
	is(t, b, "old", " owns, ada orders")
}

func TestTheRightsOfAProject(t *testing.T) {
	b := aBook(t, onDisk(t))
	ok(t, b.Begins("shop", "ada"))
	if b.Set("shop", "") != None {
		t.Error("the first person is in a project that somebody else has made")
	}
	ok(t, b.Let("shop", Who{Person: "bob", May: Looks, By: "ada"}))
	ok(t, b.Let("shop", Who{Person: "bob", May: Orders, By: "ada"}))
	ok(t, b.Let("shop", Who{Mail: " Eve@Example.org ", May: Looks, By: "ada"}))
	is(t, b, "shop", "ada owns, bob orders, eve@example.org looks")
	if b.Set("shop", "") != None {
		t.Error("somebody who has not come yet counts as the first person")
	}

	for what, err := range map[string]error{
		"the last owner goes":            b.LetGo("shop", "ada", "", "ada"),
		"the last owner has less":        b.Let("shop", Who{Person: "ada", May: Orders}),
		"the only owner has not come":    errors.Join(b.Let("shop", Who{Mail: "eve@example.org", May: Owns}), b.LetGo("shop", "ada", "", "ada")),
		"the last owner is not the last": b.Let("shop", Who{Person: "ada", May: Looks}),
	} {
		if !errors.Is(err, ErrLast) {
			t.Errorf("%s: %v", what, err)
		}
	}
	if err := b.LetGo("shop", "carl", "", "ada"); !errors.Is(err, ErrNotIn) {
		t.Errorf("somebody goes who is not in it: %v", err)
	}
	for _, wrong := range []Who{{Person: "x"}, {Person: "x", May: "all"}, {Person: Nobody, May: Looks}, {Person: "x", Mail: "x@example.org", May: Looks}} {
		if b.Let("shop", wrong) == nil {
			t.Errorf("%+v is a right", wrong)
		}
	}
	ok(t, b.Let("shop", Who{Person: "bob", May: Owns}))
	ok(t, b.LetGo("shop", "ada", "", "ada"))
	ok(t, b.LetGo("shop", "", "EVE@example.org", "ada"))
	is(t, b, "shop", "bob owns")
}

func TestANameIsNotGivenToSomebodyElse(t *testing.T) {
	b := aBook(t, onDisk(t))
	ok(t, b.Begins("shop", "ada"))
	ok(t, b.Let("shop", Who{Person: "bob", May: Orders}))
	ok(t, b.Let("shop", Who{Mail: "eve@example.org", May: Looks}))
	ok(t, b.Ends("shop", "ada"))
	is(t, b, "shop", "ada owns")
	for _, other := range []string{"bob", ""} {
		if err := b.Begins("shop", other); !errors.Is(err, ErrTaken) {
			t.Errorf("%q begins a project with the name of an old one: %v", other, err)
		}
	}
	ok(t, b.Begins("shop", "ada"))

	ok(t, b.Renamed("shop", "store"))
	is(t, b, "store", "ada owns")
	is(t, b, "shop", "ada owns") // the talk of before stands there
	ok(t, b.Renamed("never written down", "store"))
	is(t, b, "store", " owns")

	ok(t, b.Let("shop", Who{Person: "bob", May: Owns}))
	ok(t, b.Ends("shop", "ada"))
	is(t, b, "shop", "ada owns, bob owns")
	ok(t, b.Begins("shop", "bob"))
	is(t, b, "shop", "bob owns")
	if err := b.Begins("some", Nobody); !errors.Is(err, ErrTaken) {
		t.Errorf("a project of nobody: %v", err)
	}
	b.Before = func(project string) bool { return project == "ancient" }
	if err := b.Begins("ancient", "bob"); !errors.Is(err, ErrTaken) {
		t.Errorf("somebody gets what is left of a project of before: %v", err)
	}
	ok(t, b.Begins("ancient", ""))
	ok(t, b.Begins("modern", "bob"))
}

func TestWhoHadWorkInAProjectOfBeforeGoesOnThere(t *testing.T) {
	b := aBook(t, onDisk(t))
	ok(t, b.Begins("shop", "ada"))
	ok(t, b.FromBefore(map[string][]string{"old": {"bob", Nobody}, "shop": {"bob"}}))
	is(t, b, "old", " owns, bob orders")
	is(t, b, "shop", "ada owns")
	ok(t, b.LetGo("old", "bob", "", "ada"))
	ok(t, b.FromBefore(map[string][]string{"old": {"bob"}}))
	is(t, b, "old", " owns")
}

func TestSomebodyComesWhoWasAskedIn(t *testing.T) {
	b := aBook(t, onDisk(t))
	for _, project := range []string{"shop", "bank", "club", "farm"} {
		ok(t, b.Begins(project, "ada"))
	}
	ok(t, b.Let("shop", Who{Mail: "eve@example.org", May: Orders, By: "ada"}))
	ok(t, b.Let("bank", Who{Mail: "eve@example.org", May: Looks, By: "ada"}))
	ok(t, b.Let("bank", Who{Person: "eve", May: Orders, By: "ada"}))
	ok(t, b.Let("farm", Who{Mail: "eve@example.org", May: Owns, By: "ada"}))
	ok(t, b.Let("farm", Who{Person: "eve", May: Looks, By: "ada"}))
	for _, mail := range []string{"", "bob@example.org"} {
		if into, err := b.Came("bob", mail); err != nil || into != nil {
			t.Errorf("%q brings them into %v, %v", mail, into, err)
		}
	}
	into, err := b.Came("eve", "Eve@example.org")
	ok(t, err)
	if want := []string{"farm", "shop"}; !slices.Equal(into, want) {
		t.Errorf("they come into %v, want %v", into, want)
	}
	is(t, b, "shop", "ada owns, eve orders")
	is(t, b, "bank", "ada owns, eve orders")
	is(t, b, "farm", "ada owns, eve owns")
	is(t, b, "club", "ada owns")
	if into, err := b.Came("mallory", "eve@example.org"); err != nil || into != nil {
		t.Errorf("an address counts twice: %v, %v", into, err)
	}
}

func TestSomebodyElseIsTheFirstPerson(t *testing.T) {
	b := aBook(t, onDisk(t))
	ok(t, b.Begins("shop", ""))
	ok(t, b.Let("shop", Who{Person: "ada", May: Looks}))
	ok(t, b.Begins("bank", "ada"))
	ok(t, b.Becomes("", "p-old")) // the first person goes on as somebody else
	ok(t, b.Becomes("ada", ""))
	is(t, b, "shop", " looks, p-old owns")
	is(t, b, "bank", " owns")
	is(t, b, "never written down", " owns")

	ok(t, b.Let("shop", Who{Person: "ada", May: Orders}))
	ok(t, b.Becomes("ada", "")) // two of one person
	is(t, b, "shop", " orders, p-old owns")
	ok(t, b.Becomes("", ""))
	is(t, b, "shop", " orders, p-old owns")
	if !b.Several("shop") || b.Several("bank") || b.Several("never written down") {
		t.Error("several people are in the wrong projects")
	}
}

func TestWhatIsTakenAwayHoldsWithoutTheDisk(t *testing.T) {
	d := onDisk(t)
	b := aBook(t, d)
	ok(t, b.Begins("shop", "ada"))
	ok(t, b.Let("shop", Who{Person: "bob", May: Orders}))
	ok(t, b.Let("shop", Who{Person: "carl", May: Orders}))
	d.broken.Store(true)
	if err := b.Let("shop", Who{Person: "bob", May: Looks}); !errors.Is(err, ErrNotKept) || b.Set("shop", "bob") != Looks {
		t.Errorf("less: %v, %v", err, b.Of("shop", "bob"))
	}
	if err := b.LetGo("shop", "carl", "", "ada"); !errors.Is(err, ErrNotKept) || b.Set("shop", "carl") != None {
		t.Errorf("out: %v, %v", err, b.Of("shop", "carl"))
	}
	if err := b.Let("shop", Who{Person: "bob", May: Orders}); !errors.Is(err, errDisk) || b.Set("shop", "bob") != Looks {
		t.Errorf("more: %v, %v", err, b.Of("shop", "bob"))
	}
	if err := b.Begins("new", "bob"); !errors.Is(err, errDisk) || b.Known("new") {
		t.Errorf("a new project: %v", err)
	}
	if _, err := b.Look("shop", "", "why"); !errors.Is(err, errDisk) || b.Set("shop", "") != None {
		t.Errorf("a look that is not written down: %v, %v", err, b.Of("shop", ""))
	}
}

func TestWhatIsOpenEnds(t *testing.T) {
	b := aBook(t, onDisk(t))
	ok(t, b.Begins("shop", "ada"))
	ok(t, b.Let("shop", Who{Person: "bob", May: Orders}))
	may := func(person string, needs Can) context.Context {
		ctx, stop := b.While(t.Context(), func() bool { return b.Of("shop", person).Has(needs) })
		t.Cleanup(stop)
		return ctx
	}
	adas, bobs, types, never := may("ada", SeeProject), may("bob", SeeProject), may("bob", OrderWork), may("carl", SeeProject)
	open := func(want string) {
		t.Helper()
		if got := fmt.Sprint(adas.Err() == nil, bobs.Err() == nil, types.Err() == nil, never.Err() == nil); got != want {
			t.Errorf("open are %s, want %s", got, want)
		}
	}
	open("true true true false")
	ok(t, b.Let("shop", Who{Person: "bob", May: Looks}))
	open("true true false false")
	ok(t, b.Ends("shop", "ada"))
	<-bobs.Done()
	open("true false false false")
	ctx, stop := b.While(t.Context(), func() bool { return true })
	stop()
	if ctx.Err() == nil || len(b.open) != 4 {
		t.Errorf("one that is over is still kept: %v, %d", ctx.Err(), len(b.open))
	}
}

func TestALookIsNotedAndIsOver(t *testing.T) {
	d := onDisk(t)
	synctest.Test(t, func(t *testing.T) {
		b := aBook(t, d)
		ok(t, b.Begins("shop", "ada"))
		l, err := b.Look("shop", "", "a question of the police")
		ok(t, err)
		ctx, stop := b.While(t.Context(), func() bool { return b.Of("shop", "").Has(SeeProject) })
		defer stop()
		if b.Of("shop", "") != Reading || b.In("shop", "") != 0 || b.Of("shop", "bob") != 0 || ctx.Err() != nil {
			t.Errorf("a look gives %v to the first person, %v to somebody else", b.Of("shop", ""), b.Of("shop", "bob"))
		}
		if again := aBook(t, d); again.Of("shop", "") != Reading {
			t.Error("a look ends with a restart")
		}
		time.Sleep(time.Hour + time.Second)
		synctest.Wait()
		if b.Of("shop", "") != 0 || ctx.Err() == nil {
			t.Errorf("a look lasts: %v, %v", b.Of("shop", ""), ctx.Err())
		}
		all, err := b.Looked("shop")
		ok(t, err)
		if len(all) != 1 || all[0].Why != l.Why || !all[0].At.Equal(l.At) || !all[0].Until.Equal(l.Until) {
			t.Errorf("noted are %+v, want %+v", all, l)
		}
	})
}

func TestAnUnknownRightIsNoRight(t *testing.T) {
	for _, word := range []string{"", "all", "Owns"} {
		if got, known := Named(word); known || got != None {
			t.Errorf("%q is %v", word, got)
		}
	}
	d := onDisk(t)
	ok(t, d.ProjectPeopleRepository.Put(t.Context(), map[string][]persistence.ProjectPerson{"shop": {{Kind: persistence.ByPerson, Who: "bob", May: "all"}}}, nil))
	if _, err := Open(t.Context(), d); err == nil {
		t.Error("the book opens with a right that nobody knows")
	}
}

// noted compares the changes that are written down, the oldest first, as "ada: bob orders, given".
func noted(t *testing.T, b *Book, project string, want ...string) {
	t.Helper()
	changes, err := b.Changes(project)
	ok(t, err)
	var got []string
	for _, c := range slices.Backward(changes) {
		who := c.Mail
		if who == "" {
			who = c.Person
		}
		got = append(got, fmt.Sprintf("%s: %s %s, %s", c.By, who, strings.TrimPrefix(string(c.Was)+">"+string(c.Now), ">"), c.Why))
	}
	if !slices.Equal(got, want) {
		t.Errorf("%s changed so: %q, want %q", project, got, want)
	}
}

func TestEachChangeIsNoted(t *testing.T) {
	d := onDisk(t)
	b := aBook(t, d)
	after := func(err error) { // each has a time of its own
		t.Helper()
		ok(t, err)
		time.Sleep(2 * time.Millisecond)
	}
	after(b.Begins("shop", "ada"))
	after(b.Let("shop", Who{Mail: "eve@example.org", May: Looks, By: "ada"}))
	after(b.Let("shop", Who{Person: "bob", May: Orders, By: "ada"}))
	after(b.Let("shop", Who{Person: "bob", May: Orders, By: "ada"})) // changes nothing
	after(b.Let("shop", Who{Person: "bob", May: Looks, By: "ada"}))
	after(b.LetGo("shop", "bob", "", "bob"))
	after(b.Let("shop", Who{Person: "carl", May: Orders, By: "ada"}))
	after(b.Renamed("shop", "store"))
	after(b.LetGo("store", "", "eve@example.org", "ada"))
	after(b.Ends("store", "ada"))
	noted(t, b, "store", "ada: ada owns, begun", "ada: eve@example.org looks, given", "ada: bob orders, given", "ada: bob orders>looks, given",
		"bob: bob looks>, taken", "ada: carl orders, given", "ada: eve@example.org looks>, taken", "ada: carl orders>, ended")
}

// Whoever only looks has what they need to look, and each set all that is in the one before it.
func TestTheSetsThatAreBuiltIn(t *testing.T) {
	for set, want := range map[Set]string{
		None:   "",
		Looks:  "project.see history.read project.comment",
		Orders: "project.see history.read project.comment work.order",
		Owns:   "project.see history.read project.comment work.order project.change people.change",
	} {
		if got := set.Can().String(); got != want {
			t.Errorf("%q is %q, want %q", set, got, want)
		}
	}
	if Owns.Can().Has(0) || Can(0).Has(0) {
		t.Error("somebody has what nobody has named")
	}
	if InProject&InInstallation != 0 || Owns.Can().Has(ChangeInstallation) {
		t.Error("a project gives a right in the installation")
	}
}

// An owner says who is in a project as long as she is one: what she may is asked in the step in which it is written down.
func TestAChangeIsAskedAndMadeInOneStep(t *testing.T) {
	b := aBook(t, onDisk(t))
	ok(t, b.Begins("shop", "ada"))
	ok(t, b.Let("shop", Who{Person: "bob", May: Owns}))
	asked, gone := make(chan struct{}), make(chan error, 1)
	bobs := func() error {
		if !b.In("shop", "bob").Has(ChangePeople) {
			return ErrNotIn
		}
		select {
		case <-asked:
		default:
			close(asked)
			go func() { gone <- b.LetGo("shop", "bob", "", "ada") }()
			time.Sleep(20 * time.Millisecond) // time in which he could be let go between the answer and what follows from it
		}
		if !b.In("shop", "bob").Has(ChangePeople) {
			t.Error("the book has changed between the question and the change")
		}
		return nil
	}
	ok(t, b.Let("shop", Who{Person: "bob", May: Owns, By: "bob"}, bobs))
	ok(t, <-gone)
	is(t, b, "shop", "ada owns")
	if err := b.Let("shop", Who{Person: "bob", May: Owns, By: "bob"}, bobs); !errors.Is(err, ErrNotIn) {
		t.Errorf("he puts himself back: %v", err)
	}
	if err := b.LetGo("shop", "ada", "", "bob", bobs); !errors.Is(err, ErrNotIn) {
		t.Errorf("he takes her out: %v", err)
	}
	is(t, b, "shop", "ada owns")
}

// Whoever changes the book can hold a lock for which a check waits that says whether something stays open.
func TestAChangeWaitsForNoCheck(t *testing.T) {
	b := aBook(t, onDisk(t))
	ok(t, b.Begins("shop", "ada"))
	for _, less := range []func() error{
		func() error { return b.Let("shop", Who{Person: "bob", May: Looks}) },
		func() error { return b.LetGo("shop", "bob", "", "ada") },
	} {
		ok(t, b.Let("shop", Who{Person: "bob", May: Orders}))
		var agents sync.Mutex
		ctx, stop := b.While(t.Context(), func() bool {
			agents.Lock()
			defer agents.Unlock()
			return b.Of("shop", "bob").Has(OrderWork)
		})
		agents.Lock()
		changed, begun := make(chan error, 1), make(chan error, 1)
		go func() { changed <- less() }()
		for b.Of("shop", "bob").Has(OrderWork) {
			time.Sleep(time.Millisecond)
		}
		go func() { begun <- b.Begins("bank", "ada") }()
		select {
		case err := <-begun:
			ok(t, err)
		case <-time.After(5 * time.Second):
			t.Error("the one waits for the other")
		}
		agents.Unlock()
		ok(t, <-changed)
		if ctx.Err() == nil {
			t.Error("what he had open there is still open")
		}
		stop()
	}
}

// A look is of whoever this Agenity belonged to then, and into the project that had the name then.
func TestALookGoesToNobodyElse(t *testing.T) {
	d := onDisk(t)
	b := aBook(t, d)
	for what, changes := range map[string]func() error{
		"somebody else is the first person": func() error { return errors.Join(b.Becomes("", "p-old"), b.Becomes("ada", "")) },
		"another project has the name":      func() error { return errors.Join(b.Ends("bakery", "cat"), b.Begins("bakery", "cat")) },
	} {
		if !b.Known("bakery") {
			ok(t, b.Begins("bakery", "cat"))
		}
		_, err := b.Look("bakery", "", "I look for a fault")
		ok(t, err)
		ok(t, changes())
		for when, b := range map[string]*Book{"now": b, "after a restart": aBook(t, d)} {
			if b.Of("bakery", "") != 0 || b.Of("bakery", "p-old") != 0 {
				t.Errorf("%s, %s: the look is still open", what, when)
			}
		}
	}
	if _, err := b.Look("bakery", "cat", "why not"); !errors.Is(err, ErrIn) {
		t.Errorf("somebody looks into her own project: %v", err)
	}
	all, err := b.Looked("bakery")
	if ok(t, err); len(all) != 2 || !all[0].Until.Before(all[0].At.Add(time.Hour)) {
		t.Errorf("what is written down of them: %+v", all)
	}
}
