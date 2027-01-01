package artifacts

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"image"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf16"

	"github.com/agenity-org/agenity/internal/limits"
	"github.com/agenity-org/agenity/internal/persistence"
	"github.com/agenity-org/agenity/internal/persistence/sqlite"
)

type forOne map[string][]string // person → "ID version title content"

func (f forOne) Takes(person string, a Artifact, v Version, files [][]byte) error {
	f[person] = append(f[person], a.ID+" "+string(rune('0'+v.N))+" "+a.Title+" "+string(files[0]))
	return nil
}

func library(t *testing.T) (*Library, forOne, string) {
	t.Helper()
	dir := t.TempDir()
	store, err := sqlite.NewStore(t.Context(), filepath.Join(dir, "a.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	own := forOne{}
	return Open(dir, store.Library(), own, nil), own, filepath.Join(dir, "library")
}

func gives(t *testing.T, l *Library, n New) (Artifact, Came) {
	t.Helper()
	a, came, err := l.Add(t.Context(), n)
	if err != nil {
		t.Fatal(err)
	}
	return a, came
}

func one(path, content string) New {
	return New{Team: "reader", By: "a1", From: "lead", Program: "codex", How: ByTool, Path: path, Files: []Incoming{{Name: filepath.Base(path), Content: []byte(content)}}}
}

func TestAnArtifactHasItsVersions(t *testing.T) {
	l, _, _ := library(t)
	first, came := gives(t, l, one("costs.html", "<html><title>Costs</title><body>old words"))
	if came != First || first.Title != "Costs" || first.Kind != Page || first.Version != 1 || first.Level != Project || first.Look.Words != "old words" {
		t.Fatalf("the first: %s %+v", came, first)
	}
	if _, came := gives(t, l, one("costs.html", "<html><title>Costs</title><body>old words")); came != Known {
		t.Errorf("the same once more: %s", came)
	}
	second, came := gives(t, l, one("costs.html", "<html><body>new words"))
	if came != Next || second.ID != first.ID || second.Version != 2 || second.Versions != 2 || second.Title != "Costs" {
		t.Fatalf("the next: %s %+v", came, second)
	}
	// Another agent has a file of that name too, and one that works on the same ticket goes on with it.
	n := one("costs.html", "<html><body>of another")
	n.By, n.Ticket = "a2", 7
	other, came := gives(t, l, n)
	if came != First || other.ID == first.ID {
		t.Errorf("of another agent: %s %+v", came, other)
	}
	n = one("costs.html", "<html><body>gone on")
	n.By, n.Ticket = "a3", 7
	if goesOn, came := gives(t, l, n); came != Next || goesOn.ID != other.ID {
		t.Errorf("on the same ticket: %s", came)
	}
	n = one("elsewhere.html", "<html><body>by its name")
	n.Replaces = "Costs"
	if named, came := gives(t, l, n); came != Next || named.ID != first.ID || named.Version != 3 {
		t.Errorf("by its title: %s %+v", came, named)
	}
	n.Replaces, n.Files[0].Content = "Nothing", []byte("x")
	if _, _, err := l.Add(t.Context(), n); !errors.Is(err, ErrNotThere) {
		t.Errorf("of nothing: %v", err)
	}
	if back, err := l.Shows(t.Context(), first.ID, 1); err != nil || back.Version != 1 || back.Look.Words != "old words" || back.Last != 3 {
		t.Errorf("back to the first: %+v %v", back, err)
	}
	f, name, err := l.File(t.Context(), first.ID, 2, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if b, _ := io.ReadAll(f); string(b) != "<html><body>new words" || name != "costs.html" {
		t.Errorf("the file of the second: %q %s", b, name)
	}
	if all, err := l.List(t.Context(), Query{Teams: []string{"reader"}}); err != nil || len(all) != 2 {
		t.Errorf("there are %d, %v", len(all), err)
	}
}

func TestTheNetGoesOnWithTheSameTitle(t *testing.T) {
	l, _, _ := library(t)
	n := one("costs-1.html", "<title>Costs</title>1")
	n.How = ByNet
	first, _ := gives(t, l, n)
	n = one("costs-2.html", "<title>Costs</title>2")
	n.How = ByNet
	if next, came := gives(t, l, n); came != Next || next.ID != first.ID {
		t.Errorf("costs-2.html: %s", came)
	}
	n = one("costs-3.html", "<title>Costs</title>3") // handed in: it says itself what it is
	if _, came := gives(t, l, n); came != First {
		t.Errorf("handed in: %s", came)
	}
	// It is found, and then the agent hands the same in because a person has asked for it.
	n = one("costs-2.html", "<title>Costs</title>2")
	n.Title, n.Asked, n.Person = "Costs of May", true, "p1"
	if a, came := gives(t, l, n); came != Known || a.Title != "Costs of May" || !a.Waits() || a.Person != "p1" {
		t.Errorf("found and handed in: %s %+v", came, a)
	}
}

func TestSecretsStayOut(t *testing.T) {
	l, _, dir := library(t)
	key := "-----BEGIN " + "PRIVATE KEY-----\n" + strings.Repeat("MIIEvQIBADANBgkqhkiG9w0BAQEFAASC", 4) + "\n-----END " + "PRIVATE KEY-----"
	var is Secret
	if _, _, err := l.Add(t.Context(), one("costs.html", "<html><body>"+key)); !errors.As(err, &is) || is.In != "costs.html" {
		t.Errorf("a key in a page: %v", err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Errorf("something was written: %v", err)
	}
}

func TestThereAreLimits(t *testing.T) {
	l, _, dir := library(t)
	var a Artifact
	mostVersions := l.Limits.Of("", limits.Versions)
	for i := range mostVersions + 2 {
		a, _ = gives(t, l, one("costs.csv", "a,b\n1,"+strings.Repeat("x", i)))
	}
	all, err := l.Versions(t.Context(), a.ID)
	if err != nil || len(all) != mostVersions || all[0].N != 1 || all[1].N != 4 || a.Versions != mostVersions || a.Last != mostVersions+2 {
		t.Errorf("%d versions, %d and %d first, %+v, %v", len(all), all[0].N, all[1].N, a, err)
	}
	if there, _ := os.ReadDir(filepath.Join(dir, a.ID)); len(there) != mostVersions {
		t.Errorf("%d folders", len(there))
	}
	if _, _, err := l.Add(t.Context(), New{Team: "reader"}); !errors.Is(err, ErrNothing) {
		t.Errorf("no file: %v", err)
	}
}

func TestOnePersonTakesItForThemselves(t *testing.T) {
	l, own, dir := library(t)
	costs := func(n string) New {
		is := one("costs.html", "<title>Costs</title>"+n)
		is.Person = "p1"
		return is
	}
	a, _ := gives(t, l, costs("1"))
	gives(t, l, costs("2"))
	if _, err := l.Takes(t.Context(), a.ID, "p1"); err != nil || len(own["p1"]) != 2 || own["p1"][1] != a.ID+" 2 Costs <title>Costs</title>2" {
		t.Fatalf("%v %q", err, own)
	}
	if all, _ := l.List(t.Context(), Query{}); len(all) != 0 {
		t.Errorf("it is still in the list: %+v", all)
	}
	if _, err := l.One(t.Context(), a.ID); !errors.Is(err, ErrNotThere) {
		t.Errorf("by its ID: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, a.ID)); !os.IsNotExist(err) {
		t.Errorf("its files are still here: %v", err)
	}
	rows, _ := l.store.Artifacts(t.Context(), Query{Any: true})
	if len(rows) != 1 || bytes.Contains(rows[0].Body, []byte("osts")) || rows[0].Title != "" || strings.Contains(rows[0].Path, "costs") {
		t.Errorf("what stays here says what it is: %+v %s", rows, rows[0].Body)
	}
	// The next version goes the same way, and once it was thrown out nothing comes any more.
	if _, came := gives(t, l, costs("3")); came != Next || len(own["p1"]) != 3 {
		t.Errorf("the next version: %s %q", came, own["p1"])
	}
	if err := l.Forgets(t.Context(), a.ID); err != nil {
		t.Fatal(err)
	}
	n := costs("4")
	n.How = ByNet
	if _, came := gives(t, l, n); came != Known || len(own["p1"]) != 3 {
		t.Errorf("after it was thrown out: %s", came)
	}
}

// Two agents work in one folder on one ticket, each for another person. What waits for one of them, or is theirs, gets no
// version from the other agent, is not told to it, and the net does not show it to everybody.
func TestNobodyGoesOnWithWhatIsOfAnother(t *testing.T) {
	l, _, _ := library(t)
	made := func(n New, by, person, words string) (Artifact, Came, error) {
		n.By, n.Person, n.Team, n.Ticket, n.Path = by, person, "shop", 7, cmp.Or(n.Path, "ring.html")
		n.Files = []Incoming{{Name: "ring.html", Content: []byte("<!doctype html><title>The ring</title><p>" + words + "</p>")}}
		return l.Add(t.Context(), n)
	}
	first, _, err := made(New{How: Shown, Asked: true}, "ann", "ada", "with pearls")
	if err != nil {
		t.Fatal(err)
	}
	for _, words := range []string{"with pearls", "with diamonds"} { // the same files, and changed ones
		if a, came, err := made(New{How: ByNet}, "dora", "grace", words); err != nil || came != Known || a.ID != "" {
			t.Errorf("the net at the other agent, %s: %+v %s %v", words, a, came, err)
		}
	}
	for _, name := range []string{first.ID, first.Title} {
		if a, _, err := made(New{How: ByTool, Replaces: name}, "dora", "grace", "with "+name); !errors.Is(err, ErrNotThere) || a.ID != "" {
			t.Errorf("a version for %q: %+v %v", name, a, err)
		}
	}
	for _, words := range []string{"with pearls", "with gold"} {
		if a, came, err := made(New{How: Shown, Asked: true, Path: words + "/ring.html"}, "dora", "grace", words); err != nil || came != First || a.ID == first.ID || a.Person != "grace" {
			t.Errorf("shown to the other person, %s: %+v %s %v", words, a, came, err)
		}
	}
	if is, err := l.One(t.Context(), first.ID); err != nil || is.Versions != 1 || is.Person != "ada" {
		t.Errorf("what waits for Ada: %+v %v", is, err)
	}
	if _, came, err := made(New{How: Shown, Asked: true}, "ann", "ada", "with opals"); err != nil || came != Next {
		t.Errorf("its own agent goes on with it: %s %v", came, err)
	}
}

func TestWhatIsTakenOutGoesAndDoesNotComeBack(t *testing.T) {
	l, _, dir := library(t)
	n := one("costs.html", "<title>Costs</title>1")
	n.How = ByNet
	a, _ := gives(t, l, n)
	if _, err := l.Leaves(t.Context(), a.ID); err != nil {
		t.Fatal(err)
	}
	if _, came := gives(t, l, n); came != Known {
		t.Errorf("the same: %s", came)
	}
	n.Files[0].Content = []byte("<title>Costs</title>2")
	if _, came := gives(t, l, n); came != Known {
		t.Errorf("a new version: %s", came)
	}
	if err := l.Sweep(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, a.ID)); err != nil {
		t.Errorf("gone at once: %v", err)
	}
	l.now = func() time.Time { return time.Now().Add(l.Limits.Long("", limits.LibraryKept) + time.Hour) }
	if err := l.Sweep(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, a.ID)); !os.IsNotExist(err) {
		t.Errorf("still there: %v", err)
	}
	if rows, _ := l.store.Artifacts(t.Context(), Query{Any: true}); len(rows) != 1 || rows[0].Title != "" {
		t.Errorf("what is left of it: %+v", rows)
	}
	// Whoever hands it in again means it.
	n.How = ByTool
	if _, came := gives(t, l, n); came != First {
		t.Errorf("handed in again: %s", came)
	}
}

func TestOneGoesUpWhenTheOwnerSaysYes(t *testing.T) {
	l, _, _ := library(t)
	a, _ := gives(t, l, one("costs.html", "1"))
	b, _ := gives(t, l, one("other.html", "2"))
	if a, err := l.Asks(t.Context(), a.ID, "p1", Organization); err != nil || a.Level != Project || a.Wants == nil || a.Wants.Person != "p1" {
		t.Fatalf("%+v %v", a, err)
	}
	if all, _ := l.List(t.Context(), Query{Wants: string(Organization)}); len(all) != 1 {
		t.Errorf("%d wait", len(all))
	}
	if a, err := l.Raises(t.Context(), a.ID, Organization, 2, true); !errors.Is(err, ErrNewer) {
		t.Fatalf("a yes to a version that is not there: %+v %v", a, err)
	}
	if a, err := l.Raises(t.Context(), a.ID, Organization, 1, true); err != nil || a.Level != Organization || a.Wants != nil {
		t.Fatalf("%+v %v", a, err)
	}
	// What its agent makes later waits for a yes of its own.
	next := one("costs.html", "1 and more")
	next.Title = "All that we know"
	if is, came := gives(t, l, next); came != Next || is.ID != a.ID || is.Version != 1 || is.Last != 2 || is.Title == next.Title || is.Wants == nil || is.Wants.Version != 2 {
		t.Fatalf("a later version: %s %+v", came, is)
	}
	if is, err := l.Raises(t.Context(), a.ID, Organization, 1, true); !errors.Is(err, ErrNewer) {
		t.Fatalf("a yes to the one that they have: %+v %v", is, err)
	}
	if is, err := l.Raises(t.Context(), a.ID, Organization, 2, true); err != nil || is.Version != 2 || is.Wants != nil || is.Level != Organization {
		t.Fatalf("the later one: %+v %v", is, err)
	}
	if is, err := l.Offers(t.Context(), a.ID, "p1", 1); err != nil || is.Version != 2 || is.Wants == nil || is.Wants.Version != 1 {
		t.Fatalf("back to the first one: %+v %v", is, err)
	}
	if is, err := l.Raises(t.Context(), a.ID, Organization, 0, false); err != nil || is.Version != 2 || is.Wants != nil || is.Level != Organization {
		t.Fatalf("the owner says no: %+v %v", is, err)
	}
	if err := l.ProjectEnds(t.Context(), "reader"); err != nil {
		t.Fatal(err)
	}
	if all, _ := l.List(t.Context(), Query{}); len(all) != 1 || all[0].ID != a.ID {
		t.Errorf("after the project: %+v", all)
	}
	if _, err := l.One(t.Context(), b.ID); !errors.Is(err, ErrNotThere) {
		t.Errorf("the other: %v", err)
	}
}

func TestASmallPictureIsMade(t *testing.T) {
	l, _, _ := library(t)
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 2000, 1000))); err != nil {
		t.Fatal(err)
	}
	n := one("chart.png", b.String())
	a, _ := gives(t, l, n)
	if a.Kind != Picture || !a.Look.Picture {
		t.Fatalf("%+v", a)
	}
	f, err := l.Small(context.Background(), a.ID, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if is, _, err := image.DecodeConfig(f); err != nil || is.Width != 640 || is.Height != 320 {
		t.Errorf("%+v %v", is, err)
	}
	// One that says it has a billion points is not unpacked.
	bomb := append([]byte{}, b.Bytes()...)
	copy(bomb[16:24], []byte{0, 1, 0, 0, 0, 1, 0, 0})
	if a, _ := gives(t, l, one("big.png", string(bomb))); a.Look.Picture {
		t.Error("a picture of 65536 x 65536 was unpacked")
	}
}

// What an agent makes that has read what not everybody may open is seen by its person alone until they say where it stays,
// also when nobody has asked for it. It is no version of what others read, and leaves with that person.
func TestWhatNotEverybodyMayReadWaitsForItsPerson(t *testing.T) {
	l, _, _ := library(t)
	open, _ := gives(t, l, one("costs.md", "# Costs\n\nWhat everybody knows.\n"))
	closed := func(content string) New {
		n := one("costs.md", content)
		n.Person, n.Closed = "p-grace", true
		return n
	}

	a, came := gives(t, l, closed("# Costs\n\nAlso what stands in the contract.\n"))
	if came != First || a.ID == open.ID || !a.Closed || !a.Waits() || a.Person != "p-grace" {
		t.Fatalf("beside what others read: %s %+v", came, a)
	}
	again := closed("# Costs\n\nWhat everybody knows.\n")
	again.Title = "What stands in the contract"
	if _, came := gives(t, l, again); came != Known {
		t.Errorf("what lies there already: %s", came)
	}
	if was, _ := l.One(t.Context(), open.ID); was.Title != "Costs" || was.Waits() || was.Versions != 1 {
		t.Errorf("what others read is another one now: %+v", was)
	}
	if b, came := gives(t, l, closed("# Costs\n\nAlso all that stands in the contract.\n")); came != Next || b.ID != a.ID || !b.Closed {
		t.Errorf("the next version of what waits: %s %+v", came, b)
	}

	if _, err := l.Stays(t.Context(), a.ID, "", ""); err != nil {
		t.Fatal(err)
	}
	c, came := gives(t, l, closed("# Costs\n\nAnd what stands in the second contract.\n"))
	if came != First || c.ID == a.ID || !c.Waits() {
		t.Fatalf("they have said it of the first one alone: %s %+v", came, c)
	}
	n := one("hall.md", "# The hall\n\nIt has room for sixty.\n")
	n.Person, n.Asked = "p-grace", true
	asked, _ := gives(t, l, n)
	if err := l.NobodySays(t.Context(), "p-grace", func(string) bool { return true }); err != nil {
		t.Fatal(err)
	}
	if _, err := l.One(t.Context(), c.ID); !errors.Is(err, ErrNotThere) {
		t.Errorf("Grace is gone, and it is still there: %v", err)
	}
	if asked, _ = l.One(t.Context(), asked.ID); asked.Left() || asked.Waits() {
		t.Errorf("what everybody may read stays with the project: %+v", asked)
	}
}

// A project that is full takes no version of what is there either, and says so.
func TestAFullLibraryTakesNoMoreVersions(t *testing.T) {
	l, _, _ := library(t)
	a, _ := gives(t, l, one("costs.csv", "a,b\n1,2"))
	row, err := l.one(t.Context(), a.ID)
	if err != nil {
		t.Fatal(err)
	}
	row.bytes = mostBytes - 10
	if err := l.store.Change(t.Context(), persistence.LibraryChange{Artifacts: []persistence.LibraryRow{row.row()}}); err != nil {
		t.Fatal(err)
	}
	for _, n := range []New{one("other.csv", "a,b\n3,4,5,6,7"), one("costs.csv", "a,b\n1,2,3,4,5")} {
		if is, came, err := l.Add(t.Context(), n); !errors.Is(err, ErrFull) {
			t.Errorf("%s: %s %+v %v", n.Path, came, is, err)
		}
	}
	if _, came, err := l.Add(t.Context(), one("costs.csv", "a,b\n1,3")); err != nil || came != Next {
		t.Errorf("what has room: %s %v", came, err)
	}
}

// However a file is written and whatever it is called: with a key in it nothing of it is stored.
func TestAKeyIsFoundInEveryWriting(t *testing.T) {
	l, _, _ := library(t)
	key := "ghp" + "_" + strings.Repeat("aB3dE5", 6)
	page := func(mark, script string) string {
		return "<!doctype html><html><head><title>Caf" + mark + "</title></head><body><p>" + strings.Repeat("The menu of the week with all its prices. ", 6) + "</p><script>" + script + "</script></body></html>"
	}
	wide := func(text string, big, mark bool) string {
		b := []byte{}
		if text = strings.ToValidUTF8(text, ""); mark {
			text = "\ufeff" + text
		}
		for _, w := range utf16.Encode([]rune(text)) {
			if big {
				b = append(b, byte(w>>8), byte(w))
			} else {
				b = append(b, byte(w), byte(w>>8))
			}
		}
		return string(b)
	}
	asks := "fetch('/x',{headers:{Authorization:'token " + key + "'}})"
	for name, n := range map[string]New{
		"UTF-8":                 one("a.html", page("\u00e9", asks)),
		"Latin-1":               one("b.html", page("\xe9", asks)),
		"UTF-16":                one("c.csv", wide("name,token\nshop,"+key+"\n", false, true)),
		"UTF-16, big end first": one("i.csv", wide("name,token\nshop,"+key+"\n", true, true)),
		"UTF-16 without a mark": one("j.csv", wide("name,token\nshop,"+key+"\n", false, false)),
		"a drawing in Latin-1":  one("d.svg", "<svg xmlns='http://www.w3.org/2000/svg'><!-- "+key+" \xe9 --><text>hello</text></svg>"),
		"in the name of a file": one(key+".csv", "a,b\n1,2"),
	} {
		var is Secret
		if a, came, err := l.Add(t.Context(), n); !errors.As(err, &is) || strings.Contains(err.Error(), key) {
			t.Errorf("%s: %s %+v %v", name, came, a, err)
		}
	}
	if a, _, err := l.Add(t.Context(), one("menu.html", page("\xe9", "const bread = 'Sourdough'"))); err != nil {
		t.Errorf("a page in Latin-1 without a key: %+v %v", a, err)
	}
}
