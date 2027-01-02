package sources_test

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/connectors"
	"github.com/agenity-org/agenity/internal/memory"
	"github.com/agenity-org/agenity/internal/pdf"
	"github.com/agenity-org/agenity/internal/pdf/pdftest"
	"github.com/agenity-org/agenity/internal/persistence"
	"github.com/agenity-org/agenity/internal/persistence/sqlite"
	"github.com/agenity-org/agenity/internal/sources"
	"github.com/agenity-org/agenity/internal/sources/sourcestest"
	"github.com/agenity-org/agenity/internal/vault"
)

const (
	shop = "https://git.example.org/ada/shop"
	back = "http://localhost:9090/api/v1/sources/callback"
)

// house is an Agenity with a made-up place of documents beside it.
type house struct {
	*testing.T
	*sources.Keeper
	at      *sourcestest.Service
	memory  *memory.Keeper
	vault   *vault.Vault
	store   *asked
	dir     string
	now     time.Time
	out     map[string]bool // persons who were taken out
	owns    map[string]string
	rests   bool
	without bool                            // the program does not know the place any more
	off     map[bool]bool                   // what is switched off: what is theirs (false), or what is of sites (true)
	front   func(sources.Kind) sources.Kind // what stands between Agenity and the place, nil for nothing
	items   func()                          // hears that somebody looks up what lies in a folder
	noted   []string

	services sources.Services
	pdf      func(string) (pdf.Reader, error) // who reads PDF files, nil for the tool of the image
}

// asked is the database, and lets something happen once between the answer who has a file and what is done with it.
type asked struct {
	persistence.SourceRepository
	then func()
}

func (a *asked) Holders(ctx context.Context, drive, item string) ([]string, error) {
	all, err := a.SourceRepository.Holders(ctx, drive, item)
	if then := a.then; then != nil {
		a.then = nil
		then()
	}
	return all, err
}

// listens says when the items of a place are read.
type listens struct {
	persistence.SourceRepository
	*house
}

func (l listens) Items(ctx context.Context, place string) ([]persistence.SourceItem, error) {
	if l.items != nil {
		l.items()
	}
	return l.SourceRepository.Items(ctx, place)
}

// owners is whose a connection is, as internal/people keeps it.
type owners struct{ *house }

func (o owners) Own(id, person string) error { o.owns[id] = person; return nil }
func (o owners) Disown(id string)            { delete(o.owns, id) }
func (o owners) Whose(id string) (string, bool) {
	person, noted := o.owns[id]
	return person, noted && !o.out[person]
}

func newHouse(t *testing.T) *house {
	t.Helper()
	h := &house{T: t, at: sourcestest.New("program"), dir: t.TempDir(), now: time.Now(), out: map[string]bool{}, owns: map[string]string{}}
	h.at.Back = back
	h.at.Size = 4
	h.at.Carries.Client = "program"
	h.starts()
	h.at.Drive("d", "Cabinet", "mira", "")
	h.at.Put("d", "work", "", "Work/", "")
	h.at.Put("d", "private", "", "Private/", "")
	h.at.Put("d", "diary", "private", "diary.md", "# Diary\n\nThe heliotrope is mine.")
	h.at.Put("d", "1", "work", "Supply Agreement.md", "# Supply Agreement\n\nThe flour costs 41 dirhams.")
	h.at.Put("d", "deep", "work", "2027/", "")
	h.at.Put("d", "2", "deep", "minutes.md", "# Minutes\n\nWe spoke of the oleander.")
	return h
}

// starts is a start of the program: only what lies in the folder and in the database is known.
func (h *house) starts() {
	h.Helper()
	store, err := sqlite.NewStore(h.Context(), filepath.Join(h.dir, "agenity.db"))
	if err != nil {
		h.Fatal(err)
	}
	h.Cleanup(func() { _ = store.Close() })
	if h.vault, err = vault.Open(filepath.Join(h.dir, "vault.json")); err != nil {
		h.Fatal(err)
	}
	var kind sources.Kind = h.at
	if h.front != nil {
		kind = h.front(h.at)
	}
	kinds := map[string]sources.Kind{sourcestest.Name: kind, "folder": onDisk{}}
	if h.without {
		delete(kinds, sourcestest.Name)
	}
	h.memory = memory.New(memory.Options{Store: store.Memory(), PDF: func(project string) (pdf.Reader, error) {
		if h.pdf == nil {
			return connectors.Here.PDFs("")
		}
		return h.pdf(project)
	}, Mirror: func(context.Context, string) (string, string, error) { return "", "", errors.New("no Git server") }})
	h.store = &asked{SourceRepository: listens{store.Sources(), h}}
	h.Keeper = sources.New(sources.Options{Store: h.store, Vault: h.vault, Memory: h.memory, Kinds: kinds, Services: h.services, Here: h.here,
		Now:    func() time.Time { return h.now },
		Owners: owners{h}, Rests: func() bool { return h.rests }, Noted: func(what, person string) { h.noted = append(h.noted, what+" "+person) }})
	h.memory.Behind(h.Keeper)
}

// here is the connector of the place, as a person switches it on and off.
func (h *house) here(kind string, sites bool) (name string, on bool) {
	return map[string]string{sourcestest.Name: "Cabinet"}[kind], !h.off[sites]
}

func (h *house) must(err error) {
	h.Helper()
	if err != nil {
		h.Fatal(err)
	}
}

func (h *house) connects(person string, w sources.Want) (how string) {
	h.Helper()
	w.Kind = sourcestest.Name
	address, key, err := h.Browser(h.Context(), person, w, back)
	h.must(err)
	at, err := h.at.Signs(address, person)
	h.must(err)
	u, _ := url.Parse(at)
	how, _ = h.Back(h.Context(), key, came(u.Query()))
	return how
}

func came(q url.Values) sources.Came {
	return sources.Came{State: q.Get("state"), Code: q.Get("code"), Error: q.Get("error"), Description: q.Get("error_description")}
}

func (h *house) view(person string) sources.View {
	h.Helper()
	all, err := h.Theirs(h.Context(), person, shop)
	h.must(err)
	if len(all) == 0 {
		return sources.View{}
	}
	return all[0]
}

func (h *house) chooses(person, drive, folder string) {
	h.Helper()
	h.must(h.Choose(h.Context(), person, h.view(person).ID, sources.Place{Project: shop, Drive: drive, Folder: folder, Title: folder}))
	h.must(h.Round(h.Context(), h.view(person).ID))
}

func (h *house) round(person string) {
	h.Helper()
	h.must(h.Round(h.Context(), h.view(person).ID))
}

func (h *house) finds(person, words string) bool {
	h.Helper()
	a, err := h.memory.Search(h.Context(), memory.Reader{Project: shop, Person: person}, memory.Question{Words: words})
	h.must(err)
	return slices.ContainsFunc(a.Results, func(i memory.Hit) bool {
		return strings.HasPrefix(i.ID, "document:") && strings.Contains(strings.ToLower(i.Text), strings.ToLower(words))
	})
}

func TestAPersonConnectsAndChooses(t *testing.T) {
	h := newHouse(t)
	if how := h.connects("mira", sources.Want{}); how != sources.Connected {
		t.Fatal(how)
	}
	v := h.view("mira")
	if v.Account != "mira@example.com" || len(v.Places) != 0 {
		t.Fatalf("nothing is chosen beforehand: %+v", v)
	}
	h.round("mira")
	if h.at.Count("delta") != 0 {
		t.Error("it asks for what lies there before a folder was chosen")
	}
	if err := h.Choose(t.Context(), "mira", v.ID, sources.Place{Project: shop, Drive: "d", Title: "all"}); !errors.Is(err, sources.ErrWhole) {
		t.Errorf("all of hers: %v", err)
	}
	h.chooses("mira", "d", "work")
	if !h.finds("mira", "flour") || !h.finds("mira", "oleander") || h.finds("mira", "heliotrope") {
		t.Error("what lies in the folder is found, and what lies beside it is not")
	}
	if p := h.view("mira").Places[0]; p.Files != 2 || p.Unread != 0 || p.New || p.Title != "Work" {
		t.Errorf("the folder: %+v", p)
	}
	if all, _ := h.Theirs(t.Context(), "omar", shop); len(all) != 0 {
		t.Error("omar sees the connection of mira")
	}
	for what, err := range map[string]error{"choose": h.Choose(t.Context(), "omar", v.ID, sources.Place{Project: shop, Drive: "d", Folder: "private"}), "look": h.Look(t.Context(), "omar", v.ID)} {
		if !errors.Is(err, sources.ErrNotTheirs) {
			t.Errorf("omar can %s: %v", what, err)
		}
	}
	if h.finds("omar", "flour") || h.finds("", "flour") {
		t.Error("somebody else finds it")
	}
	if n := h.at.Count("content"); n != 2 {
		t.Errorf("two files were fetched %d times", n)
	}
	h.round("mira")
	if h.at.Count("content") != 2 || h.at.Count("complete") != 1 {
		t.Errorf("a round without a change fetches nothing: %d files, %d complete rounds", h.at.Count("content"), h.at.Count("complete"))
	}
}

func TestOneWhoSlipsInASignIn(t *testing.T) {
	h := newHouse(t)
	address, key, err := h.Browser(t.Context(), "mira", sources.Want{Kind: sourcestest.Name}, back)
	h.must(err)
	at, err := h.at.Signs(address, "mira")
	h.must(err)
	u, _ := url.Parse(at)
	state, code := u.Query().Get("state"), u.Query().Get("code")
	for name, c := range map[string][3]string{"another browser": {"other", state, code}, "no cookie": {"", state, code}, "another state": {key, "other", code}} {
		if how, _ := h.Back(t.Context(), c[0], sources.Came{State: c[1], Code: c[2]}); how != sources.Late {
			t.Errorf("%s: %s", name, how)
		}
	}
	if how, err := h.Back(t.Context(), key, sources.Came{State: state, Code: code}); how != sources.Connected {
		t.Errorf("the right one: %s, %v", how, err)
	}
	if how, _ := h.Back(t.Context(), key, sources.Came{State: state, Code: code}); how != sources.Late {
		t.Errorf("a second time: %s", how)
	}
	h.now = h.now.Add(time.Hour)
	if how := h.connects("nobody", sources.Want{}); how != sources.Refused {
		t.Errorf("a no: %s", how)
	}
	if how := h.connects("mira", sources.Want{Sites: true}); how != sources.Admin {
		t.Errorf("an administrator has to allow it: %s", how)
	}
}

func TestSignInWithACode(t *testing.T) {
	h := newHouse(t)
	e, err := h.WithCode(t.Context(), "mira", sources.Want{Kind: sourcestest.Name})
	h.must(err)
	if _, err := h.Entered("omar", e.ID); !errors.Is(err, sources.ErrNotTheirs) {
		t.Errorf("omar sees the code: %v", err)
	}
	h.at.Entered(e.Code, "mira")
	for range 100 {
		if e, err = h.Entered("mira", e.ID); err != nil || e.How != "" {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if err != nil || e.How != sources.Connected || h.view("mira").Account != "mira@example.com" {
		t.Errorf("%+v, %v", e, err)
	}
}

func TestWhatChangesThereChangesHere(t *testing.T) {
	h := newHouse(t)
	h.connects("mira", sources.Want{})
	h.chooses("mira", "d", "work")
	h.at.Put("d", "1", "work", "Supply Agreement.md", "# Supply Agreement\n\nThe flour costs 55 dirhams.")
	h.at.Put("d", "3", "work", "new.md", "# New\n\nThe jasmine is new.")
	h.at.Put("d", "2", "deep", "minutes.md", "# Minutes\n\nWe spoke of the oleander.")
	h.round("mira")
	if h.finds("mira", "41 dirhams") || !h.finds("mira", "55 dirhams") || !h.finds("mira", "jasmine") {
		t.Error("one was changed and one is new")
	}
	if n := h.at.Count("content"); n != 4 || h.at.Count("complete") != 1 {
		t.Errorf("only the two that are others were fetched, and not all asked for: %d files, %d complete rounds", n, h.at.Count("complete"))
	}
	h.at.Move("d", "3", "private")
	h.at.Delete("d", "1")
	h.round("mira")
	if h.finds("mira", "jasmine") || h.finds("mira", "flour") || !h.finds("mira", "oleander") {
		t.Error("one was moved out of the folder, one deleted, and one is still there")
	}
	if p := h.view("mira").Places[0]; p.Files != 1 {
		t.Errorf("the folder has %d files", p.Files)
	}
	h.at.Put("d", "2", "deep", "what we said.md", "# Minutes\n\nWe spoke of the oleander.")
	h.round("mira")
	a, _ := h.memory.Search(t.Context(), memory.Reader{Project: shop, Person: "mira"}, memory.Question{Words: "oleander"})
	if len(a.Results) != 1 {
		t.Errorf("a new name: %+v", a)
	}
}

// A service can say of a folder that was moved only that itself has moved.
func TestAFolderThatIsMoved(t *testing.T) {
	h := newHouse(t)
	h.at.Put("d", "far", "private", "Far/", "")
	h.at.Put("d", "farther", "far", "Farther/", "")
	h.at.Put("d", "f1", "far", "one.md", "# One\n\nThe jasmine.")
	h.at.Put("d", "f2", "farther", "two.md", "# Two\n\nThe magnolia.")
	h.connects("mira", sources.Want{})
	h.chooses("mira", "d", "work")
	h.at.Move("d", "far", "deep")
	h.round("mira")
	if !h.finds("mira", "jasmine") || !h.finds("mira", "magnolia") {
		t.Error("what lies in a folder that came in is not found")
	}
	h.at.Move("d", "deep", "")
	h.round("mira")
	if h.finds("mira", "oleander") || h.finds("mira", "magnolia") || !h.finds("mira", "flour") {
		t.Error("what lies in a folder that went out is found")
	}
	if h.at.Count("complete") != 2 {
		t.Errorf("%d complete rounds: one at first, and one for the folder that came in", h.at.Count("complete"))
	}
}

func TestAFolderThatIsDeleted(t *testing.T) {
	for _, quiet := range []bool{false, true} {
		h := newHouse(t)
		h.at.Quiet = quiet
		h.connects("mira", sources.Want{})
		h.chooses("mira", "d", "work")
		h.at.Move("d", "2", "work") // out of it, before it goes
		h.at.Put("d", "4", "deep", "gone.md", "# Gone\n\nThe jasmine.")
		h.round("mira")
		h.at.Delete("d", "deep")
		h.round("mira")
		if h.finds("mira", "jasmine") || !h.finds("mira", "oleander") {
			t.Errorf("quiet %t: what lay in it is gone, and what was moved out of it before is not", quiet)
		}
		if want := map[bool]int{false: 1, true: 2}[quiet]; h.at.Count("complete") != want {
			t.Errorf("quiet %t: %d complete rounds and not %d", quiet, h.at.Count("complete"), want)
		}
	}
}

func TestAMarkThatIsTooOld(t *testing.T) {
	h := newHouse(t)
	h.connects("mira", sources.Want{})
	h.chooses("mira", "d", "work")
	h.at.Delete("d", "1")
	h.at.Put("d", "3", "work", "new.md", "# New\n\nThe jasmine.")
	h.at.Forget("d")
	h.round("mira")
	if h.at.Count("410") != 1 || h.view("mira").Places[0].Files != 2 || h.finds("mira", "flour") || !h.finds("mira", "jasmine") || !h.finds("mira", "oleander") {
		t.Error("after a 410 it goes through all, and compares at the end")
	}
	if n := h.at.Count("content"); n != 3 {
		t.Errorf("what is as it was is not fetched again: %d", n)
	}
}

func TestOnceADayAllOfIt(t *testing.T) {
	h := newHouse(t)
	h.connects("mira", sources.Want{})
	h.chooses("mira", "d", "work")
	h.at.Only("d", "1", "omar") // the feed says nothing of a right
	h.round("mira")
	if p := h.view("mira").Places[0]; p.Files != 2 {
		t.Fatalf("the feed says nothing of it: %+v", p)
	}
	if h.finds("mira", "flour") {
		t.Error("it is closed there, and it is found here")
	}
	h.now = h.now.Add(25 * time.Hour)
	h.round("mira")
	if p := h.view("mira").Places[0]; p.Files != 1 || h.at.Count("complete") != 2 {
		t.Errorf("after a day: %+v", p)
	}
}

// The first half of a round broke off: what was not seen is still there.
func TestNothingIsDeletedBecauseNothingWasSeen(t *testing.T) {
	h := newHouse(t)
	h.connects("mira", sources.Want{})
	h.chooses("mira", "d", "work")
	h.now = h.now.Add(25 * time.Hour)
	h.at.Dead(true)
	if err := h.Round(t.Context(), h.view("mira").ID); sources.StateOf(err) != sources.Silent {
		t.Fatal(err)
	}
	if v := h.view("mira"); v.State != sources.Silent || v.Places[0].Files != 2 {
		t.Errorf("%+v", v)
	}
	if h.finds("mira", "flour") {
		t.Error("nobody can say that mira may open it, and it is found")
	}
	h.at.Dead(false)
	h.round("mira")
	if v := h.view("mira"); v.State != "" || !h.finds("mira", "flour") || h.at.Count("content") != 2 {
		t.Errorf("it is back, and nothing was fetched again: %+v", v)
	}
}

func TestMuchThatGoesAtOnceIsAQuestion(t *testing.T) {
	h := newHouse(t)
	for i := range 20 {
		h.at.Put("d", fmt.Sprintf("m%02d", i), "work", fmt.Sprintf("m%d.md", i), fmt.Sprintf("# M%d\n\nThe jasmine %d.", i, i))
	}
	h.connects("mira", sources.Want{})
	h.chooses("mira", "d", "work")
	for i := range 6 {
		h.at.Delete("d", fmt.Sprintf("m%02d", i))
	}
	h.round("mira")
	v := h.view("mira")
	if p := v.Places[0]; p.State != sources.Many || p.Goes != 6 || p.Of != 22 || p.Files != 22 {
		t.Fatalf("six of twenty-two: %+v", p)
	}
	h.round("mira")
	if p := h.view("mira").Places[0]; p.State != sources.Many || p.Goes != 6 {
		t.Errorf("a quiet round does not answer for the person: %+v", p)
	}
	h.at.Delete("d", "m06")
	h.round("mira")
	if p := h.view("mira").Places[0]; p.State != sources.Many || p.Files != 22 {
		t.Errorf("nothing goes before the person has answered: %+v", p)
	}
	h.must(h.Answer(t.Context(), "mira", v.ID, v.Places[0].ID, false))
	h.round("mira")
	if p := h.view("mira").Places[0]; p.State != sources.Many || p.Files != 22 {
		t.Errorf("looked again, and it is the same: %+v", p)
	}
	h.must(h.Answer(t.Context(), "mira", v.ID, v.Places[0].ID, true))
	h.round("mira")
	if p := h.view("mira").Places[0]; p.State != "" || p.Files != 15 {
		t.Errorf("the person has said that they are gone: %+v", p)
	}
	h.at.Delete("d", "m07")
	h.at.Delete("d", "m08")
	h.round("mira")
	if p := h.view("mira").Places[0]; p.State != "" || p.Files != 13 {
		t.Errorf("two are no question: %+v", p)
	}
	h.at.Delete("d", "work")
	h.round("mira")
	if p := h.view("mira").Places[0]; p.State != sources.Vanished || p.Files != 13 || p.Goes != 13 {
		t.Errorf("the folder itself: %+v", p)
	}
	h.must(h.Answer(t.Context(), "mira", v.ID, v.Places[0].ID, true))
	h.round("mira")
	if v := h.view("mira"); len(v.Places) != 0 {
		t.Errorf("the person said that it is gone: %+v", v)
	}
}

func TestWhoMayNotOpenItThere(t *testing.T) {
	h := newHouse(t)
	h.at.Drive("s", "Contracts", "", "/sites/legal")
	h.at.Put("s", "a", "", "price.md", "# Price\n\nThe saffron costs 900.")
	h.at.Put("s", "b", "", "secret.md", "# Secret\n\nThe tuberose is for mira alone.", "mira")
	h.at.Allow("/sites/legal")
	for _, person := range []string{"mira", "omar"} {
		if how := h.connects(person, sources.Want{Sites: true}); how != sources.Connected {
			t.Fatal(how)
		}
		h.chooses(person, "s", "")
	}
	if err := h.Choose(t.Context(), "mira", h.view("mira").ID, sources.Place{Project: shop, Drive: "d", Title: "all"}); !errors.Is(err, sources.ErrWhole) {
		t.Errorf("all of her own, with a sign-in for sites: %v", err)
	}
	h.round("mira") // it reads again what omar has too
	for _, c := range []struct {
		who, words string
		want       bool
	}{{"mira", "saffron", true}, {"omar", "saffron", true}, {"mira", "tuberose", true}, {"omar", "tuberose", false}, {"mira omar", "saffron", true}, {"mira omar", "tuberose", false}, {"eva", "saffron", false}} {
		if got := h.finds(c.who, c.words); got != c.want {
			t.Errorf("%s finds %s: %t", c.who, c.words, got)
		}
	}
	h.at.Only("s", "a", "omar") // now, and the feed has not said it
	if h.finds("mira", "saffron") || !h.finds("omar", "saffron") || h.finds("mira omar", "saffron") {
		t.Error("a right that was taken away counts at once, and for this person")
	}
	// omar goes, and mira keeps what she has.
	h.at.Only("s", "a")
	r, err := h.Disconnect(t.Context(), "omar", h.view("omar").ID)
	h.must(err)
	if r.Documents != 1 || r.Folders != 1 || !r.Key {
		t.Errorf("the receipt: %+v", r)
	}
	if h.finds("omar", "saffron") {
		t.Error("omar has taken it away, and finds it")
	}
	h.round("mira")
	if !h.finds("mira", "saffron") || !h.finds("mira", "tuberose") {
		t.Error("mira has it still")
	}
}

// The rounds of two persons run side by side. The one that asked first who has a file can be the one that writes it last.
func TestTwoWhoReadTheSameFileAtOnce(t *testing.T) {
	h := newHouse(t)
	h.at.Drive("s", "Contracts", "", "/sites/legal")
	h.at.Put("s", "a", "", "price.md", "# Price\n\nThe saffron costs 900.")
	h.at.Allow("/sites/legal")
	for _, person := range []string{"mira", "omar"} {
		h.connects(person, sources.Want{Sites: true})
		h.must(h.Choose(t.Context(), person, h.view(person).ID, sources.Place{Project: shop, Drive: "s", Title: "Contracts"}))
	}
	h.store.then = func() { h.round("omar") }
	h.round("mira")
	for _, who := range []string{"mira", "omar", "mira omar"} {
		if !h.finds(who, "saffron") {
			t.Errorf("%s does not find it", who)
		}
	}
}

func TestWhatWasTakenAwayIsGone(t *testing.T) {
	h := newHouse(t)
	h.connects("mira", sources.Want{})
	h.chooses("mira", "d", "work")
	id, place := h.view("mira").ID, h.view("mira").Places[0].ID
	if _, err := h.Disconnect(t.Context(), "omar", id); !errors.Is(err, sources.ErrNotTheirs) {
		t.Fatalf("omar takes it away: %v", err)
	}
	if gone, err := h.Leave(t.Context(), "mira", id, place); err != nil || gone != 2 || len(h.view("mira").Places) != 0 {
		t.Errorf("a folder: %d, %v", gone, err)
	}
	h.chooses("mira", "d", "work")
	r, err := h.Disconnect(t.Context(), "mira", id)
	h.must(err)
	if r.Documents != 2 || len(h.vault.List()) != 0 || h.view("mira").ID != "" {
		t.Errorf("%+v, %d keys", r, len(h.vault.List()))
	}
	h.must(h.Round(t.Context(), id)) // one that was on its way
	db, err := os.ReadFile(filepath.Join(h.dir, "agenity.db"))
	h.must(err)
	wal, _ := os.ReadFile(filepath.Join(h.dir, "agenity.db-wal"))
	_ = wal
	if strings.Contains(string(db), "renewal-") || strings.Contains(string(wal), "renewal-") || strings.Contains(string(wal), "access-") {
		t.Error("the database has a key")
	}
	if !slices.Equal(h.noted, []string{"connected mira", "disconnected mira"}) {
		t.Errorf("noted is %v", h.noted)
	}
}

func TestAPersonWhoWasTakenOut(t *testing.T) {
	h := newHouse(t)
	h.connects("mira", sources.Want{})
	h.chooses("mira", "d", "work")
	id := h.view("mira").ID
	h.out["mira"] = true
	if h.finds("mira", "flour") {
		t.Error("before the next round")
	}
	h.must(h.Round(t.Context(), id))
	h.out["mira"] = false
	if h.view("mira").ID != "" || len(h.vault.List()) != 0 {
		t.Error("their connection and its key are still there")
	}
}

func TestTheKeyIsRenewed(t *testing.T) {
	h := newHouse(t)
	h.connects("mira", sources.Want{})
	h.chooses("mira", "d", "work")
	if got := h.vault.List(); len(got) != 1 || got[0].Provider != sources.TokenKind {
		t.Fatalf("the vault has %+v", got)
	}
	if env, err := h.vault.EnvFor(nil); err != nil || len(env) != 0 {
		t.Errorf("an agent gets it: %v, %v", len(env), err)
	}
	first, _ := h.vault.GetValue(h.vault.List()[0].ID, connectors.InHand())
	h.starts() // no access token is known any more
	h.must(h.Settles(t.Context()))
	h.round("mira")
	second, _ := h.vault.GetValue(h.vault.List()[0].ID, connectors.InHand())
	if first == second || second == "" || len(h.vault.List()) != 1 {
		t.Error("a renewal token is used once")
	}
	if !h.finds("mira", "flour") || h.at.Count("content") != 2 {
		t.Error("after a start all is there, and nothing was fetched again")
	}
	h.at.Out("mira", true)
	h.now = h.now.Add(2 * time.Hour)
	if err := h.Round(t.Context(), h.view("mira").ID); sources.StateOf(err) != sources.SignedOut {
		t.Fatal(err)
	}
	asked := h.at.Count("token")
	h.round("mira")
	a, _ := h.memory.Search(t.Context(), memory.Reader{Project: shop, Person: "mira"}, memory.Question{Words: "flour"})
	if v := h.view("mira"); v.State != sources.SignedOut || h.at.Count("token") != asked || len(a.Results) != 0 || !strings.Contains(fmt.Sprint(a.Silent), "signs in again") {
		t.Errorf("it waits for the person, and says so: %+v, %+v", v, a.Silent)
	}
	h.at.Out("mira", false)
	if how := h.connects("omar", sources.Want{Again: ""}); how != sources.Connected {
		t.Fatal(how)
	}
	address, key, err := h.Browser(t.Context(), "mira", sources.Want{Kind: sourcestest.Name, Again: h.view("mira").ID}, back)
	h.must(err)
	at, _ := h.at.Signs(address, "omar")
	u, _ := url.Parse(at)
	if how, _ := h.Back(t.Context(), key, came(u.Query())); how != sources.Other {
		t.Errorf("again with the account of omar: %s", how)
	}
	if how := h.connects("mira", sources.Want{Again: h.view("mira").ID}); how != sources.Connected {
		t.Fatal(how)
	}
	h.round("mira")
	if v := h.view("mira"); v.State != "" || !h.finds("mira", "flour") || h.at.Count("content") != 2 {
		t.Errorf("signed in again: %+v", v)
	}
}

// between stands between Agenity and the place: a renewal takes as long as the test wants, and some files do not open.
type between struct {
	sources.Kind
	begun, on chan struct{} // of the next renewal, nil for none
	bad       map[string]error
	all       error // of every file
	asked     map[string]int
	mu        sync.Mutex
}

func (b *between) Renew(ctx context.Context, a sources.Ask, renewal string) (*sources.Grant, error) {
	g, err := b.Kind.Renew(ctx, a, renewal)
	if b.on != nil { // the place has answered, and the answer is on its way
		close(b.begun)
		<-b.on
	}
	return g, err
}

func (b *between) As(access func(context.Context, bool) (string, error)) sources.Source {
	return &betweenSource{b.Kind.As(access), b}
}

type betweenSource struct {
	sources.Source
	b *between
}

func (s *betweenSource) Open(ctx context.Context, r sources.Ref, most int64) ([]byte, error) {
	s.b.mu.Lock()
	s.b.asked[r.ID]++
	err := cmp.Or(s.b.bad[r.ID], s.b.all)
	s.b.mu.Unlock()
	if err != nil {
		return nil, err
	}
	return s.Source.Open(ctx, r, most)
}

// again is a new start with something between.
func (h *house) again() *between {
	b := &between{bad: map[string]error{}, asked: map[string]int{}}
	h.front = func(k sources.Kind) sources.Kind { b.Kind = k; return b }
	h.starts()
	return b
}

func TestARenewalThatComesAfterTheEnd(t *testing.T) {
	h := newHouse(t)
	h.connects("mira", sources.Want{})
	b := h.again()
	b.begun, b.on = make(chan struct{}), make(chan struct{})
	id := h.view("mira").ID
	done := make(chan error, 1)
	go func() { _, err := h.Drives(t.Context(), "mira", id, ""); done <- err }()
	<-b.begun
	r, err := h.Disconnect(t.Context(), "mira", id)
	h.must(err)
	close(b.on)
	if err := <-done; !errors.Is(err, sources.ErrNotTheirs) {
		t.Errorf("whoever waited for it hears %v", err)
	}
	if keys := h.vault.List(); !r.Key || len(keys) != 0 {
		t.Errorf("the receipt says %+v, and the vault has %d keys", r, len(keys))
	}
}

// What was taken away stands in no file of the database any more, not in its log and not in what is free there.
func TestWhatWasTakenAwayIsNotOnTheDisk(t *testing.T) {
	h := newHouse(t)
	h.at.Put("d", "pay", "", "Pay/", "")
	for i := range 60 {
		h.at.Put("d", fmt.Sprintf("x%02d", i), []string{"work", "pay"}[i%2], fmt.Sprintf("Salary %02d.md", i), fmt.Sprintf("# Salary %02d\n\nThe wisteria allowance of person number %02d is 7,341 dirhams each month, and nobody else may hear of it.", i, i))
	}
	h.connects("mira", sources.Want{})
	h.chooses("mira", "d", "work")
	h.chooses("mira", "d", "pay")
	lies := func(what ...string) (all []string) {
		t.Helper()
		files, err := filepath.Glob(filepath.Join(h.dir, "agenity.db*"))
		h.must(err)
		for _, name := range files {
			b, err := os.ReadFile(name)
			h.must(err)
			for _, w := range what {
				if n := bytes.Count(b, []byte(w)); n > 0 {
					all = append(all, fmt.Sprintf("%d times %q in %s", n, w, filepath.Base(name)))
				}
			}
		}
		return all
	}
	if len(lies("person number 07", "Salary 07.md", "person number 08")) < 3 {
		t.Fatal("the test looks in the wrong place")
	}
	v := h.view("mira")
	pay := slices.IndexFunc(v.Places, func(p sources.PlaceView) bool { return p.Title == "Pay" })
	_, err := h.Leave(t.Context(), "mira", v.ID, v.Places[pay].ID)
	h.must(err)
	if left := lies("person number 07", "Salary 07.md"); len(left) > 0 {
		t.Errorf("a folder was taken away: %v", left)
	}
	_, err = h.Disconnect(t.Context(), "mira", v.ID)
	h.must(err)
	if left := lies("7,341 dirhams", "wisteria", "Salary", "Supply Agreement", "mira@example.com"); len(left) > 0 {
		t.Errorf("it is disconnected: %v", left)
	}
}

// dale is a made-up tool elsewhere that reads PDF files.
type dale struct {
	silent error
	asked  atomic.Int32
}

func (d *dale) Read(_ context.Context, _ []byte, each func(pdf.Page)) (string, int, error) {
	if d.asked.Add(1); d.silent == nil {
		each(pdf.Page{Nr: 1, Width: 595, Height: 842, Words: []pdf.Word{{Text: "marjoram", Left: 72, Right: 140, Base: 90, Size: 12}}})
	}
	return "", 1, d.silent
}

func (d *dale) Draw(context.Context, []byte, int) (*image.RGBA, float64, float64, error) {
	return nil, 0, 0, pdf.ErrBroken
}

// A PDF file that nobody reads now is no file that was read: it comes again in each round, until somebody does.
func TestAPDFFileWaitsForSomebodyWhoReadsIt(t *testing.T) {
	h, is := newHouse(t), &dale{silent: errors.New("it is away")}
	h.pdf = func(string) (pdf.Reader, error) { return pdf.Reader{}, errors.New("it is switched off") }
	h.at.Put("d", "3", "work", "herbs.pdf", "%PDF-1.7 a")
	h.at.Put("d", "4", "work", "spices.pdf", "%PDF-1.7 b")
	h.connects("mira", sources.Want{})
	h.chooses("mira", "d", "work")
	if !h.finds("mira", "flour") || h.finds("mira", "marjoram") {
		t.Error("the other files are read, and these are not")
	}
	h.pdf = func(string) (pdf.Reader, error) { return pdf.Reader{ID: "dale", Name: "Dale", Tool: is}, nil }
	h.round("mira")
	if n := is.asked.Swap(0); n < 1 || h.finds("mira", "marjoram") {
		t.Errorf("it does not answer, and was asked %d times", n)
	}
	is.silent = nil
	h.round("mira")
	if n := is.asked.Swap(0); n != 2 || !h.finds("mira", "marjoram") {
		t.Errorf("it answers, and was asked %d times", n)
	}
	h.round("mira")
	if n := is.asked.Load(); n != 0 {
		t.Errorf("nothing is new, and it was asked %d times", n)
	}
}

// One who signs in again while the same connection is taken away has nothing left either.
func TestDisconnectWhileAFileIsRead(t *testing.T) {
	if _, err := connectors.Here.PDFs(""); err != nil {
		t.Skip(err)
	}
	h := newHouse(t)
	h.at.Put("d", "0", "work", "endless.pdf", string(pdftest.Endless()))
	h.connects("mira", sources.Want{})
	id := h.view("mira").ID
	h.must(h.Choose(t.Context(), "mira", id, sources.Place{Project: shop, Drive: "d", Folder: "work", Title: "work"}))
	round := make(chan error, 1)
	go func() { round <- h.Round(t.Context(), id) }()
	select {
	case err := <-round:
		t.Fatalf("the file has an end: %v", err)
	case <-time.After(2 * time.Second): // it is read by now, for more than four seconds on the fastest machine
	}
	from := time.Now()
	if _, err := h.Disconnect(t.Context(), "mira", id); err != nil || time.Since(from) > time.Second {
		t.Errorf("it takes %s: %v", time.Since(from), err)
	}
	select {
	case <-round:
	case <-time.After(time.Second):
		t.Error("the round goes on")
	}
	if keys := h.vault.ListByProvider(sources.TokenKind); len(keys) != 0 || h.view("mira").ID != "" || h.finds("mira", "flour") {
		t.Errorf("something is left, and %d keys", len(keys))
	}
}

func TestASignInWhileItIsTakenAway(t *testing.T) {
	h := newHouse(t)
	h.connects("mira", sources.Want{})
	h.chooses("mira", "d", "work")
	how := ""
	h.items = func() { // the key is destroyed already
		h.items = nil
		how = h.connects("mira", sources.Want{Again: h.view("mira").ID})
	}
	_, err := h.Disconnect(t.Context(), "mira", h.view("mira").ID)
	h.must(err)
	if how != sources.Connected || h.view("mira").ID != "" || len(h.vault.List()) != 0 || len(h.owns) != 0 {
		t.Errorf("the sign-in was %q, and the vault has %d keys of %v", how, len(h.vault.List()), h.owns)
	}
}

// A file that does not open is the trouble of this file, and not of the source: what lies beside it is read, and it is asked for again later.
func TestOneFileThatDoesNotOpen(t *testing.T) {
	h := newHouse(t)
	h.at.Put("d", "0", "work", "locked.md", "# Locked\n\nThe wisteria is in somebody's hands.")
	h.at.Put("d", "other", "", "Other/", "")
	h.at.Put("d", "z", "other", "z.md", "# Z\n\nThe freesia stands in another folder.")
	h.connects("mira", sources.Want{})
	b := h.again()
	b.bad["0"] = &sources.Trouble{State: sources.Silent, Says: "423 locked"}
	id := h.view("mira").ID
	for _, folder := range []string{"work", "other"} {
		h.must(h.Choose(t.Context(), "mira", id, sources.Place{Project: shop, Drive: "d", Folder: folder, Title: folder}))
	}
	h.round("mira")
	if !h.finds("mira", "flour") || !h.finds("mira", "freesia") {
		t.Error("what lies beside it, or in another folder, is not read")
	}
	if v := h.view("mira"); v.State != "" || v.Read.IsZero() || v.Places[0].Unread != 1 {
		t.Errorf("the page says %+v", v)
	}
	for range 5 { // it is not asked for each time
		h.now = h.now.Add(time.Minute)
		h.round("mira")
	}
	if b.asked["0"] != 1 {
		t.Errorf("it was asked for %d times in five minutes", b.asked["0"])
	}
	delete(b.bad, "0")
	h.now = h.now.Add(time.Hour)
	h.round("mira")
	if v := h.view("mira"); !h.finds("mira", "wisteria") || v.Places[0].Unread != 0 {
		t.Errorf("it opens again, and %+v", v)
	}
}

// When file after file does not open it is the source. It is not asked for each of them, and when it answers again nothing waits.
func TestASourceWhoseFilesDoNotOpen(t *testing.T) {
	h := newHouse(t)
	for i := range 60 {
		h.at.Put("d", fmt.Sprintf("n%02d", i), "work", fmt.Sprintf("n%02d.md", i), fmt.Sprintf("# N\n\nThis is the word jasmine%02d.", i))
	}
	h.connects("mira", sources.Want{})
	b := h.again()
	b.all = &sources.Trouble{State: sources.Silent, Says: "502"}
	id := h.view("mira").ID
	h.must(h.Choose(t.Context(), "mira", id, sources.Place{Project: shop, Drive: "d", Folder: "work", Title: "work"}))
	for range 3 {
		if err := h.Round(t.Context(), id); sources.StateOf(err) != sources.Silent || h.view("mira").State != sources.Silent {
			t.Fatalf("%v, %+v", err, h.view("mira"))
		}
		h.now = h.now.Add(5 * time.Minute)
	}
	n := 0
	for _, times := range b.asked {
		n += times
	}
	if n < 15 || n > 27 {
		t.Errorf("files were asked for %d times in three rounds", n)
	}
	b.all = nil
	h.round("mira") // some of them wait still, until the first one opens
	h.round("mira")
	if v := h.view("mira"); v.State != "" || v.Places[0].Unread != 0 {
		t.Errorf("it answers again: %+v", v)
	}
}

// While agents of several persons could read it, no sign-in is made or used. What was read stays, and nobody finds it.
func TestItRests(t *testing.T) {
	h := newHouse(t)
	h.connects("mira", sources.Want{})
	h.chooses("mira", "d", "work")
	id := h.view("mira").ID
	address, key, err := h.Browser(t.Context(), "mira", sources.Want{Kind: sourcestest.Name}, back)
	h.must(err)
	code, err := h.WithCode(t.Context(), "omar", sources.Want{Kind: sourcestest.Name})
	h.must(err)

	h.rests = true
	token := h.at.Count("token")
	if _, _, err := h.Browser(t.Context(), "mira", sources.Want{Kind: sourcestest.Name}, back); sources.StateOf(err) != sources.Resting {
		t.Errorf("a sign-in begins: %v", err)
	}
	at, err := h.at.Signs(address, "mira")
	h.must(err)
	u, _ := url.Parse(at)
	if how, _ := h.Back(t.Context(), key, came(u.Query())); how != sources.Resting {
		t.Errorf("one that was begun before ends with %q", how)
	}
	h.at.Entered(code.Code, "omar")
	for how := ""; how != sources.Resting; time.Sleep(20 * time.Millisecond) {
		is, err := h.Entered("omar", code.ID)
		h.must(err)
		if how = is.How; how != "" && how != sources.Resting {
			t.Fatalf("one with a code ends with %q", how)
		}
	}
	if len(h.vault.List()) != 1 {
		t.Errorf("the vault has %d keys", len(h.vault.List()))
	}
	before := h.at.Count("delta")
	h.at.Put("d", "9", "work", "new.md", "# New\n\nThe jasmine came meanwhile.")
	h.round("mira")
	if _, err := h.Folders(t.Context(), "mira", id, "d", ""); sources.StateOf(err) != sources.Resting {
		t.Errorf("her folders are shown: %v", err)
	}
	a, err := h.memory.Search(t.Context(), memory.Reader{Project: shop, Person: "mira"}, memory.Question{Words: "flour"})
	h.must(err)
	if len(a.Results) != 0 || !strings.Contains(fmt.Sprint(a.Silent), "rests") {
		t.Errorf("a question gets %+v, %v", a.Results, a.Silent)
	}
	if h.at.Count("delta") != before || h.at.Count("token") > token+2 { // the two sign-ins that were on their way
		t.Error("the place is asked")
	}
	if v := h.view("mira"); v.State != sources.Resting || v.Places[0].Files != 2 {
		t.Errorf("the page says %+v", v)
	}

	h.rests = false // each agent has a container of its own
	h.round("mira")
	if v := h.view("mira"); v.State != "" || !h.finds("mira", "flour") || !h.finds("mira", "jasmine") {
		t.Errorf("it goes on by itself: %+v", v)
	}
	h.rests = true
	if _, err := h.Disconnect(t.Context(), "mira", id); err != nil || len(h.vault.List()) != 0 {
		t.Errorf("one that rests can be taken away: %v", err)
	}
}

// A connection is that of a human. The ID under which this Agenity knows them can become another one.
func TestItGoesWithTheHuman(t *testing.T) {
	h := newHouse(t)
	h.connects("mira", sources.Want{})
	h.chooses("mira", "d", "work")
	id := h.view("mira").ID
	h.owns[id] = "mira-2" // the next one is known by the ID that she had
	if v := h.view("mira"); v.ID != "" || h.finds("mira", "flour") {
		t.Errorf("whoever has her old ID has %+v", v)
	}
	if err := h.Look(t.Context(), "mira", id); !errors.Is(err, sources.ErrNotTheirs) {
		t.Error(err)
	}
	h.round("mira-2")
	if v := h.view("mira-2"); v.ID != id || !h.finds("mira-2", "flour") || h.finds("mira", "flour") {
		t.Errorf("she has %+v", v)
	}
	if len(h.vault.List()) != 1 {
		t.Error("her key is gone")
	}
}

// A project can go, and what was connected for it is still that of the person: they see it by name wherever they are, and take it away.
func TestWhatBelongsToAnotherProject(t *testing.T) {
	h := newHouse(t)
	h.connects("mira", sources.Want{})
	h.chooses("mira", "d", "work")
	all, err := h.Theirs(t.Context(), "mira", "https://git.example.org/ada/another")
	h.must(err)
	if b := all[0].Beside; len(all[0].Places) != 0 || len(b) != 1 || b[0].Title == "" || b[0].Project != shop || b[0].Files != 2 {
		t.Fatalf("%+v", all[0])
	}
	if gone, err := h.Leave(t.Context(), "mira", all[0].ID, all[0].Beside[0].ID); err != nil || gone != 2 || h.finds("mira", "flour") {
		t.Errorf("%d, %v", gone, err)
	}
	if v := h.view("mira"); len(v.Places) != 0 {
		t.Errorf("%+v", v)
	}
}

func TestItWaitsWhenItIsAskedTo(t *testing.T) {
	h := newHouse(t)
	h.connects("mira", sources.Want{})
	h.must(h.Choose(t.Context(), "mira", h.view("mira").ID, sources.Place{Project: shop, Drive: "d", Folder: "work", Title: "Work"}))
	h.at.Busy(3*time.Minute, time.Hour)
	for range 3 {
		_ = h.Round(t.Context(), h.view("mira").ID)
	}
	v := h.view("mira")
	if v.State != sources.Busy || v.Until.Sub(h.now) < 2*time.Minute || h.at.Rude != 0 || !v.Places[0].New {
		t.Fatalf("%+v, %d rude requests", v, h.at.Rude)
	}
	h.at.Busy(0, -time.Second)
}

func TestAFileOfTwoGigabytes(t *testing.T) {
	h := newHouse(t)
	h.at.Large("d", "big", "work", "drawings of the bakery.pdf", 2<<30)
	h.at.Put("d", "film", "work", "opening.mp4", "x")
	h.connects("mira", sources.Want{})
	h.chooses("mira", "d", "work")
	if n := h.at.Count("content"); n != 2 {
		t.Errorf("%d files were fetched", n)
	}
	o, err := h.memory.Open(t.Context(), memory.Reader{Project: shop, Person: "mira"}, memory.DocumentAddress(sources.Name(sourcestest.Name, "d", "big")))
	if err != nil || o.Unread != "large" || o.Link == "" {
		t.Errorf("it is known by its name: %+v, %v", o, err)
	}
}

// onDisk is a second kind of source: a folder on this computer. It has no feed, no registration and other names for all, and
// the rest of the package does not notice.
type onDisk struct{ sources.Kind }

type folder struct{}

func (onDisk) At() string                    { return "https://folder.dale.example" }
func (onDisk) Carried() sources.Registration { return sources.Registration{} }
func (onDisk) Abilities() sources.Abilities  { return sources.Abilities{} }
func (onDisk) As(func(ctx context.Context, refused bool) (string, error)) sources.Source {
	return folder{}
}
func (onDisk) Browser(_ sources.Ask, _, state, _ string) string { return state }
func (onDisk) Redeem(_ context.Context, _ sources.Ask, _, code, _ string) (*sources.Grant, error) {
	return &sources.Grant{Access: "none", Renewal: "none", Ends: time.Now().Add(time.Hour), Account: sources.Account{Key: code, Name: code}}, nil
}

func (folder) Changes(_ context.Context, drive string, _ []string, _ string) (*sources.Changes, error) {
	c := &sources.Changes{}
	return c, filepath.WalkDir(drive, func(at string, e os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := e.Info()
		if err != nil {
			return err
		}
		c.Items = append(c.Items, sources.Item{ID: strings.TrimPrefix(at, drive), Parent: strings.TrimPrefix(filepath.Dir(at), drive), Name: e.Name(), Folder: e.IsDir(), Top: at == drive, Size: info.Size(), Sum: fmt.Sprint(info.ModTime().UnixNano()), Changed: info.ModTime()})
		return nil
	})
}

func (folder) Open(_ context.Context, r sources.Ref, _ int64) ([]byte, error) {
	return os.ReadFile(r.Drive + r.ID)
}

func (folder) MayRead(_ context.Context, items []sources.Ref) ([]bool, error) {
	may := make([]bool, len(items))
	for i, r := range items {
		_, err := os.ReadFile(r.Drive + r.ID)
		may[i] = err == nil
	}
	return may, nil
}

func (folder) Drives(context.Context, string) ([]sources.Drive, error)           { return nil, nil }
func (folder) Folders(context.Context, string, string) ([]sources.Folder, error) { return nil, nil }

func TestThePortIsNotMadeForOneService(t *testing.T) {
	h := newHouse(t)
	at := t.TempDir()
	h.must(os.MkdirAll(filepath.Join(at, "work", "deep"), 0o755))
	h.must(os.WriteFile(filepath.Join(at, "work", "deep", "plan.md"), []byte("# Plan\n\nThe narcissus."), 0o644))
	h.must(os.WriteFile(filepath.Join(at, "beside.md"), []byte("# Beside\n\nThe hyacinth."), 0o644))
	state, key, err := h.Browser(t.Context(), "mira", sources.Want{Kind: "folder"}, back)
	h.must(err)
	if how, err := h.Back(t.Context(), key, sources.Came{State: state, Code: "mira"}); how != sources.Connected {
		t.Fatal(how, err)
	}
	h.chooses("mira", at, "/work")
	if !h.finds("mira", "narcissus") || h.finds("mira", "hyacinth") {
		t.Error("the chosen folder is found, and nothing beside it")
	}
	h.must(os.Remove(filepath.Join(at, "work", "deep", "plan.md")))
	if h.finds("mira", "narcissus") {
		t.Error("it cannot be opened any more, and is found")
	}
	h.round("mira")
	if p := h.view("mira").Places[0]; p.Files != 0 {
		t.Errorf("%+v", p)
	}
}

func TestTheKeyIsInNoText(t *testing.T) {
	g := &sources.Grant{Access: "access-1", Renewal: "renewal-1"}
	body, _ := json.Marshal(sources.Connection{Token: "document-source-1"})
	if text := fmt.Sprintf("%v %+v %#v %s", g, g, g, body); strings.Contains(text, "access-1") || strings.Contains(text, "renewal-1") {
		t.Error(text)
	}
}
