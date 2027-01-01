package runtime

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/artifacts"
	"github.com/agenity-org/agenity/internal/foryou"
	"github.com/agenity-org/agenity/internal/memory"
	"github.com/agenity-org/agenity/internal/own"
	"github.com/agenity-org/agenity/internal/persistence/sqlite"
)

const aReport = "<!doctype html><html><head><title>%s</title><link rel=stylesheet href=style.css></head><body><h1>What the shops sold</h1><p>In November the three shops sold more than in October, and the smallest one sold the most of all of them.</p></body></html>"

func report(title string) string { return strings.Replace(aReport, "%s", title, 1) }

// withLibrary gives a runtime a database, and so a library, and the agent mine a place in a project.
func withLibrary(t *testing.T, r *Runtime) *artifacts.Library {
	t.Helper()
	store, err := sqlite.NewStore(t.Context(), filepath.Join(t.TempDir(), "library.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	r.store = store
	r.opensLibrary(r.StateDir())
	r.mu.Lock()
	r.desired["a-mine"] = &desired{id: "a-mine", spec: SpawnSpec{Name: "mine", Team: "shop", AgentSlug: "codex"}, tickets: []Ticket{{Number: 17}}}
	r.info["id-mine"].Team, r.info["id-mine"].AgentID = "shop", "a-mine"
	r.mu.Unlock()
	return r.library
}

func inLibrary(t *testing.T, l *artifacts.Library, q artifacts.Query) (all []string) {
	t.Helper()
	list, err := l.List(t.Context(), q)
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range list {
		all = append(all, a.Title)
	}
	slices.Sort(all)
	return all
}

// After a step the net takes what was made for a person since then, also what the agent has committed already. What was there
// before stays out, and so does what a program needs, what holds a key and what nobody has touched.
func TestTheNet(t *testing.T) {
	r, dir := aRepository(t)
	l := withLibrary(t, r)
	write(t, filepath.Join(dir, "old.html"), report("An old one"))
	before := time.Now().Add(-time.Hour)
	if err := os.Chtimes(filepath.Join(dir, "old.html"), before, before); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dir, "reports/sales.html"), report("Sales in November"))
	write(t, filepath.Join(dir, "reports/style.css"), "h1 { color: teal }")
	git(t, dir, "add", "reports")
	git(t, dir, "commit", "-q", "-m", "the report")
	write(t, filepath.Join(dir, "reports/one two.csv"), "shop,sold\nHarbour,12\nMarket,9\n")
	write(t, filepath.Join(dir, "web/src/part.html"), report("A part of the program"))
	write(t, filepath.Join(dir, "reports/key.csv"), "name,token\nserver,ghp_"+strings.Repeat("aB3dE6", 6)+"\n")
	write(t, filepath.Join(dir, "main.go"), "package main\n")

	took := r.casts("mine", time.Now().Add(-time.Minute))
	if got := inLibrary(t, l, artifacts.Query{Teams: []string{"shop"}}); !slices.Equal(got, []string{"One two", "Sales in November"}) || len(took) != 2 {
		t.Fatalf("the net took %q, %d", got, len(took))
	}
	i := slices.IndexFunc(took, func(a artifacts.Artifact) bool { return a.Kind == artifacts.Page })
	page := took[i]
	if page.How != artifacts.ByNet || page.Program != "codex" || page.From != "mine" || page.By != "a-mine" || page.Ticket != 17 || page.Asked || page.Waits() {
		t.Errorf("it says of it: %+v", page)
	}
	all, err := l.Versions(t.Context(), page.ID)
	if err != nil || len(all) != 1 || len(all[0].Files) != 2 || all[0].Files[1].Name != "style.css" || all[0].Path != "reports/sales.html" {
		t.Errorf("it has %+v, %v", all, err)
	}
	if again := r.casts("mine", time.Now().Add(-time.Minute)); len(again) != 0 {
		t.Errorf("the same files came again: %+v", again)
	}
	write(t, filepath.Join(dir, "reports/sales.html"), strings.Replace(report("Sales in November"), "three", "four", 1))
	if next := r.casts("mine", time.Now().Add(-time.Minute)); len(next) != 1 || next[0].ID != page.ID || next[0].Version != 2 {
		t.Errorf("what it changed is no new version: %+v", next)
	}
	if len(r.ForYou().All(func(foryou.Item) bool { return true })) != 0 {
		t.Error("the person got a message about something for which nobody asked")
	}
}

// What an agent lays into the folders that its program has for that comes in too, when the home is its own.
func TestTheNetInTheFoldersForIt(t *testing.T) {
	r, dir := aRepository(t)
	withLibrary(t, r)
	home := filepath.Dir(dir)
	write(t, filepath.Join(home, "artifacts/plan of the hall.html"), report("The hall"))
	write(t, filepath.Join(home, "artifacts/.hidden/secret.html"), report("Hidden"))
	write(t, filepath.Join(home, "elsewhere.html"), report("Elsewhere"))
	outside := filepath.Join(t.TempDir(), "x.html")
	write(t, outside, report("Outside"))
	if err := os.Symlink(outside, filepath.Join(home, "artifacts/link.html")); err != nil {
		t.Fatal(err)
	}
	since := time.Now().Add(-time.Minute)
	if all, err := r.newFiles(t.Context(), "mine", since, false); err != nil || len(all) != 0 {
		t.Errorf("with a home that others have too: %v, %v", all, err)
	}
	all, err := r.newFiles(t.Context(), "mine", since, true)
	if err != nil || !slices.Contains(all, artifacts.NewFile{Path: besideWork + "plan of the hall.html"}) || slices.ContainsFunc(all, func(f artifacts.NewFile) bool {
		return strings.Contains(f.Path, "elsewhere") || strings.Contains(f.Path, "link")
	}) {
		t.Errorf("it sees %v, %v", all, err)
	}
	f, err := r.bringsFrom(t.Context(), "mine", "there", "plan of the hall.html", artifacts.MostAll)
	if err != nil || f.Name != "plan of the hall.html" || string(f.Content) != report("The hall") {
		t.Errorf("it brings %q, %v", f.Name, err)
	}
	for _, not := range []string{"link.html", "../elsewhere.html", ".hidden/secret.html", "../demo/a.txt", "nothing.html", ""} {
		if f, err := r.bringsFrom(t.Context(), "mine", "there", not, artifacts.MostAll); err == nil {
			t.Errorf("%q comes in as %q", not, f.Name)
		}
	}

}

// A turn that ends calls the net, and one that never began does not.
func TestATurnThatEndsCallsTheNet(t *testing.T) {
	r, dir := aRepository(t)
	l := withLibrary(t, r)
	r.mu.Lock()
	d := r.desired["a-mine"]
	r.turnLocked(d, false)
	r.turnLocked(d, true)
	r.mu.Unlock()
	write(t, filepath.Join(dir, "reports/sales.html"), report("Sales"))
	r.turnEnds(Caller{ID: "a-mine", Name: "mine"})
	until(t, "the page is in the library", func() bool { return len(inLibrary(t, l, artifacts.Query{})) == 1 })

	// What an agent makes while a skill is tried is a sample, and nobody looks for it in the Library.
	r.mu.Lock()
	d.spec.Team = trialTeam
	r.mu.Unlock()
	write(t, filepath.Join(dir, "reports/trial.html"), report("A trial"))
	r.turnEnds(Caller{ID: "a-mine", Name: "mine"})
	time.Sleep(300 * time.Millisecond)
	if got := inLibrary(t, l, artifacts.Query{}); len(got) != 1 {
		t.Errorf("a trial lies in the library: %q", got)
	}
}

// What was made for a person is theirs when they have another ID: that of the first person is given on, and is written down for whoever had it.
func TestTheLibraryFollowsAPerson(t *testing.T) {
	r, _ := aRepository(t)
	l := withLibrary(t, r)
	gives := func(title, person string) string {
		t.Helper()
		a, _, err := l.Add(t.Context(), artifacts.New{Team: "shop", Person: person, Program: "codex", How: artifacts.ByTool, Title: title, Files: []artifacts.Incoming{{Name: title + ".md", Content: []byte("# " + title + "\n\nIt is made for a person.\n")}}})
		if err != nil {
			t.Fatal(err)
		}
		return a.ID
	}
	eves, gone, graces := gives("Of Eve", ""), gives("Also of Eve, and taken out", ""), gives("Of Grace", "p-1")
	if _, err := l.Asks(t.Context(), graces, "", artifacts.Organization); err != nil {
		t.Fatal(err)
	}
	if _, err := l.Leaves(t.Context(), gone); err != nil {
		t.Fatal(err)
	}
	before, _ := l.One(t.Context(), eves)
	r.projectsGoTo("", "p-eve")
	if a, err := l.One(t.Context(), eves); err != nil || a.Person != "p-eve" || !a.Changed.Equal(before.Changed) {
		t.Errorf("of Eve: %+v, %v", a, err)
	}
	if a, err := l.One(t.Context(), graces); err != nil || a.Person != "p-1" || a.Wants == nil || a.Wants.Person != "p-eve" {
		t.Errorf("of Grace, and Eve wants it for everybody: %+v, %v", a, err)
	}
	r.projectsGoTo("p-1", "")
	if a, _ := l.One(t.Context(), graces); a.Person != "" || a.Wants.Person != "p-eve" {
		t.Errorf("Grace is the first person now: %+v", a)
	}
}

// What an agent hands in has the title that it says, and is for the person who works with it. What it hands in under that
// title again is the next version. Files that did not come are named with the reason.
func TestAnAgentHandsSomethingIn(t *testing.T) {
	r, dir := aRepository(t)
	l := withLibrary(t, r)
	write(t, filepath.Join(dir, "sales.html"), report("Something else"))
	write(t, filepath.Join(dir, "style.css"), "h1 { color: teal }")
	a, came, not, err := r.Makes(t.Context(), "mine", Made{Files: []string{"sales.html"}, Title: "What we sold", Says: "All three shops.", Asked: true})
	if err != nil || came != artifacts.First || len(not) != 0 || a.Title != "What we sold" || a.How != artifacts.ByTool || !a.Waits() || a.Ticket != 17 {
		t.Fatalf("%+v, %q, %q, %v", a, came, not, err)
	}
	write(t, filepath.Join(dir, "sales.html"), strings.Replace(report("Something else"), "three", "four", 1))
	b, came, not, err := r.Makes(t.Context(), "mine", Made{Files: []string{"sales.html", "nothing.png"}, Title: "What we sold"})
	if err != nil || came != artifacts.Next || b.ID != a.ID || b.Version != 2 || !slices.Equal(not, []string{"nothing.png: there is no such file in your folder"}) {
		t.Fatalf("%+v, %q, %q, %v", b, came, not, err)
	}
	if _, _, not, err := r.Makes(t.Context(), "mine", Made{Files: []string{"nothing.png"}}); err != artifacts.ErrNothing || len(not) != 1 {
		t.Errorf("nothing at all: %q, %v", not, err)
	}
	if err := r.DeleteTeam("", "shop"); err == nil { // it holds an agent, or nobody knows it: the library is not touched then
		t.Log("the project went")
	}
	if got := inLibrary(t, l, artifacts.Query{}); len(got) != 1 {
		t.Errorf("it holds %q", got)
	}
}

// The net takes nothing of an agent that has read what not everybody may open, what it hands in waits for its person, and where
// that person may not open it either nothing goes in.
func TestWhatAnAgentMakesOfClosedDocuments(t *testing.T) {
	r, dir := aRepository(t)
	l := withLibrary(t, r)
	mine := Caller{Name: "mine", ID: "a-mine"}
	if err := r.Opens(mine, []string{"", "p-grace"}); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dir, "sales.html"), report("Sales in November"))
	if took := r.casts("mine", time.Now().Add(-time.Minute)); len(took) != 0 {
		t.Errorf("the net took %+v", took)
	}
	if a, _, _, err := r.Makes(t.Context(), "mine", Made{Files: []string{"sales.html"}}); err != nil || !a.Closed || !a.Waits() || a.Person != "" {
		t.Errorf("it hands in %+v, %v", a, err)
	}
	if err := r.Opens(mine, []string{"p-grace"}); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dir, "costs.html"), report("Costs"))
	if _, _, _, err := r.Makes(t.Context(), "mine", Made{Files: []string{"costs.html"}}); err != ErrOthersRead {
		t.Errorf("its person may not open it: %v", err)
	}
	if got := inLibrary(t, l, artifacts.Query{}); len(got) != 1 {
		t.Errorf("it holds %q", got)
	}
}

// Whoever is asked where something stays is asked about its newest version, also when the net has found that one.
func TestTheQuestionIsAboutTheNewestVersion(t *testing.T) {
	r, dir := aRepository(t)
	withLibrary(t, r)
	write(t, filepath.Join(dir, "sales.html"), report("Sales in November"))
	i, _, err := r.Shows(t.Context(), "mine", "Is it right so?", 17, []string{"sales.html"})
	if err != nil {
		t.Fatal(err)
	}
	i.Text = "Is it right so?"
	r.TellsPerson("mine", foryou.Look, i)
	write(t, filepath.Join(dir, "sales.html"), report("Sales in November and December"))
	if took := r.casts("mine", time.Now().Add(-time.Minute)); len(took) != 1 || took[0].Version != 2 {
		t.Fatalf("the net took %+v", took)
	}
	if all := r.ForYou().Waiting(foryou.Look); len(all) != 1 || all[0].Artifact.Version != 2 || all[0].Text != "Is it right so?" {
		t.Errorf("they are asked about %+v", all)
	}
}

// What comes with a message lies in the library and not beside the message, and what the person takes for themselves goes
// into their own place with all versions: the next one finds the way there, and nothing of it stays behind.
func TestAPersonTakesItForThemselves(t *testing.T) {
	r, dir := aRepository(t)
	l := withLibrary(t, r)
	secret := filepath.Join(t.TempDir(), "secret")
	write(t, secret, strings.Repeat("k", 40))
	r.KeepOwn(own.Open(r.StateDir(), own.Places(r.StateDir(), secret, func(string) bool { return false })))

	write(t, filepath.Join(dir, "notes.md"), "# The hall\n\nIt has room for sixty **oranges**.\n")
	i, not, err := r.Shows(t.Context(), "mine", "Is it right so?", 17, []string{"notes.md"})
	if err != nil || len(not) != 0 || i.Artifact == nil || i.Artifact.Version != 1 || i.Artifact.Title != "The hall" || !slices.Equal(i.Files, []foryou.File{{Name: "notes.md", Size: 47}}) {
		t.Fatalf("%+v, %+v, %q, %v", i, i.Artifact, not, err)
	}
	if _, err := os.Stat(r.ForYou().Folder(i.ID)); err == nil {
		t.Error("its files lie with the message too")
	}
	id := i.Artifact.ID
	if _, err := l.Takes(t.Context(), id, ""); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dir, "notes.md"), "# The hall\n\nIt has room for sixty **lemons**.\n")
	if a, came, _, err := r.Makes(t.Context(), "mine", Made{Files: []string{"notes.md"}, Title: "The hall"}); err != nil || came != artifacts.Next || a.ID != id {
		t.Fatalf("%+v, %q, %v", a, came, err)
	}

	mine, err := r.Own().All("")
	if err != nil || len(mine) != 1 || len(mine[0].Files) != 2 {
		t.Fatalf("their place holds %+v, %v", mine, err)
	}
	held, is := HeldIn(mine[0])
	if !is || held.Is.Title != "The hall" || held.Is.Version != 2 || held.Is.Versions != 2 || held.Is.Last != 2 || held.Is.Level != artifacts.Mine || !slices.Equal(held.Begins, []int{0, 1}) {
		t.Errorf("of it stands there %+v", held)
	}
	finds := func(words string) int {
		answer, err := r.Own().Search(t.Context(), own.Who{}, memory.Question{Words: words})
		if err != nil {
			t.Fatal(err)
		}
		return len(answer.Results)
	}
	if finds("oranges") != 0 || finds("lemons") != 1 {
		t.Error("their search finds an earlier version, or not the current one")
	}
	if err := r.ShowsMine("", id, 1); err != nil {
		t.Fatal(err)
	}
	if finds("oranges") != 1 || finds("lemons") != 0 {
		t.Error("the version that they made the current one is not what their search finds")
	}
	if err := r.ShowsMine("", id, 7); err == nil {
		t.Error("a version that is not there became the current one")
	}
	for n, want := range []string{"oranges", "lemons"} {
		if _, b, err := r.Own().File("", id, n); err != nil || !strings.Contains(string(b), want) {
			t.Errorf("version %d: %q, %v", n+1, b, err)
		}
	}
	_ = filepath.WalkDir(filepath.Join(r.StateDir(), "library"), func(path string, e os.DirEntry, _ error) error {
		if e != nil && !e.IsDir() {
			t.Errorf("%s stayed behind", path)
		}
		return nil
	})
	if a, err := l.One(t.Context(), id); err != artifacts.ErrNotThere {
		t.Errorf("the library still shows everybody %+v, %v", a, err)
	}
}
