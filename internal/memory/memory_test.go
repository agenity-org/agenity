package memory

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"github.com/agenity-org/agenity/internal/credential"
	"github.com/agenity-org/agenity/internal/forge/forgetest"
	"github.com/agenity-org/agenity/internal/persistence"
	"github.com/agenity-org/agenity/internal/persistence/postgres"
	"github.com/agenity-org/agenity/internal/persistence/sqlite"
)

const shop = "https://git.example.org/ada/shop"

// inBoth runs a test on an empty SQLite, and on an empty PostgreSQL when there is one.
func inBoth(t *testing.T, do func(t *testing.T, store persistence.Store)) {
	t.Run("SQLite", func(t *testing.T) {
		store, err := sqlite.NewStore(t.Context(), filepath.Join(t.TempDir(), "memory.db"))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = store.Close() })
		do(t, store)
	})
	dsn := os.Getenv("AGENITY_TEST_POSTGRES")
	if dsn == "" {
		return
	}
	t.Run("PostgreSQL", func(t *testing.T) {
		do(t, inPostgres(t, dsn))
	})
}

// inPostgres is a store in a database of its own: tests of other packages use the one that dsn names.
func inPostgres(t testing.TB, dsn string) persistence.Store {
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	name := fmt.Sprintf("memory_%d", time.Now().UnixNano())
	if _, err := db.Exec(`CREATE DATABASE ` + name); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = db.Exec(`DROP DATABASE ` + name + ` WITH (FORCE)`)
		_ = db.Close()
	})
	begin, query, _ := strings.Cut(dsn, "?")
	store, err := postgres.NewStore(context.Background(), begin[:strings.LastIndex(begin, "/")+1]+name+"?"+query)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return store
}

// repo is a repository of a test.
type repo struct {
	t   testing.TB
	dir string
	day int
}

func newRepo(t testing.TB) *repo {
	r := &repo{t: t, dir: t.TempDir()}
	r.git("init", "-q", "-b", "main")
	return r
}

func (r *repo) git(args ...string) string {
	r.t.Helper()
	at := time.Date(2027, 1, 1, 9, 0, 0, 0, time.UTC).AddDate(0, 0, r.day).Format(time.RFC3339)
	cmd := exec.Command("git", append([]string{"-C", r.dir, "-c", "user.name=Ada", "-c", "user.email=ada@example.org", "-c", "commit.gpgsign=false"}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_DATE="+at, "GIT_COMMITTER_DATE="+at)
	out, err := cmd.CombinedOutput()
	if err != nil {
		r.t.Fatalf("git %v: %v: %s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// commit writes files, "" takes one away, and returns the short name of the commit. Each is a day later.
func (r *repo) commit(message string, files map[string]string) string {
	r.t.Helper()
	r.day++
	for name, text := range files {
		at := filepath.Join(r.dir, name)
		if text == "" {
			if err := os.Remove(at); err != nil {
				r.t.Fatal(err)
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
			r.t.Fatal(err)
		}
		if err := os.WriteFile(at, []byte(text), 0o644); err != nil {
			r.t.Fatal(err)
		}
	}
	r.git("add", "-A")
	r.git("commit", "-q", "--allow-empty", "-m", message)
	return shortHash(r.git("rev-parse", "HEAD"))
}

// keeper reads these repositories, by the address of their project.
func keeper(store persistence.Store, repos map[string]*repo) *Keeper {
	return New(Options{Store: store.Memory(), Server: func(string) string { return "github" }, Mirror: func(_ context.Context, project string) (string, string, error) {
		r := repos[project]
		if r == nil {
			return "", "", fmt.Errorf("the Git server does not answer")
		}
		return r.dir, r.git("rev-parse", "HEAD"), nil
	}})
}

func (k *Keeper) mustRead(t testing.TB, project string) {
	t.Helper()
	if err := k.Read(t.Context(), project); err != nil {
		t.Fatal(err)
	}
}

func (k *Keeper) ask(t testing.TB, who Reader, words string) *Answer {
	t.Helper()
	a, err := k.Search(t.Context(), who, Question{Words: words})
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func names(hits []Hit) (all []string) {
	for _, h := range hits {
		a, _ := ParseAddress(h.ID)
		if name := a.Now(); !slices.Contains(all, name) {
			all = append(all, name)
		}
	}
	return all
}

func asJSON(t testing.TB, v any) string {
	t.Helper()
	b, err := json.MarshalIndent(v, "", " ")
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

var decided = map[string]string{
	"docs/adr/0001-store.md":    "# 0001: Orders lie in a file\n\n- Status: superseded by [0003](0003-store.md)\n\nWe keep the orders in one file, because one process writes them.\n",
	"docs/adr/0002-colours.md":  "# 0002: The colours of the shop\n\nThe page is green. It builds on [0001](0001-store.md) in nothing.\n",
	"docs/adr/0003-store.md":    "# 0003: Orders lie in PostgreSQL\n\nSupersedes [0001](0001-store.md).\n\nTwo processes write orders at the same time since #7, and a file loses one of them. See `internal/order/write.go:2-3`.\n",
	"docs/how.md":               "# How to begin\n\nThe rules for orders are in docs/adr/0003-store.md. Start with `make run`.\n",
	"internal/order/write.go":   "package order\n\nfunc write() {\n\tlock()\n}\n",
	"node_modules/x/readme.md":  "# Orders of somebody else\n",
	"LICENSE.md":                "# Licence of the orders\n",
	"docs/lessons/two-tests.md": "# Never run two tests on one database\n\nThey delete the rows of each other.\n",
}

func TestReadsARepositoryAndAnswers(t *testing.T) {
	forgetest.Needs(t, "github") // the links are its
	inBoth(t, func(t *testing.T, store persistence.Store) {
		r := newRepo(t)
		r.commit("feat: begin\n\nCo-Authored-By: Somebody <somebody@example.org>", decided)
		k := keeper(store, map[string]*repo{shop: r})
		k.mustRead(t, shop)
		everybody := Reader{Project: shop}

		a := k.ask(t, everybody, "Why do the orders lie in PostgreSQL?")
		if len(a.Results) == 0 || names(a.Results)[0] != "file:docs/adr/0003-store.md" || !strings.Contains(a.Results[0].Text, "at the same time") && !strings.Contains(asJSON(t, a.Results), "at the same time") {
			t.Fatalf("the decision with its reason: %s", asJSON(t, a))
		}
		h := a.Results[0]
		if h.Kind != Decision || h.State != Current || !strings.Contains(h.ID, "@"+shortHash(r.git("rev-parse", "HEAD"))+"#L") || !strings.HasPrefix(h.Link, shop+"/blob/") || a.Read == nil {
			t.Errorf("a hit without its source: %s", asJSON(t, h))
		}

		// The one that was replaced comes after the one that holds now, and says so.
		a = k.ask(t, everybody, "orders in one file because one process writes")
		got := names(a.Results)
		if i, j := slices.Index(got, "file:docs/adr/0001-store.md"), slices.Index(got, "file:docs/adr/0003-store.md"); i < 0 || j < 0 || j > i {
			t.Errorf("the replaced decision is not behind the new one: %v", got)
		}
		for _, h := range a.Results {
			if strings.HasPrefix(h.ID, "file:docs/adr/0001") && (h.State != Old || h.By == nil || h.By.Title != "0003: Orders lie in PostgreSQL") {
				t.Errorf("a replaced decision looks current: %s", asJSON(t, h))
			}
		}

		// Direct ways, without a search.
		for question, want := range map[string]string{
			"What does ADR 2 say?":              "file:docs/adr/0002-colours.md",
			"docs/how.md":                       "file:docs/how.md",
			"what is internal/order/write.go":   "", // code has no text here, but what speaks of it is found by about
			"never two tests on one database":   "file:docs/lessons/two-tests.md",
			"somebody else":                     "",
			"Co-Authored-By somebody@example":   "",
			"licence of the orders and invoice": "",
		} {
			got := ""
			if a := k.ask(t, everybody, question); len(a.Results) > 0 {
				got = names(a.Results)[0]
			}
			if got != want {
				t.Errorf("%q leads to %q, want %q", question, got, want)
			}
		}
		about, err := k.Search(t.Context(), everybody, Question{Words: "", About: []string{"internal/order/write.go"}})
		if err != nil || len(about.Results) == 0 || names(about.Results)[0] != "file:docs/adr/0003-store.md" || about.Results[0].Why == "" {
			t.Errorf("what is about a file: %s %v", asJSON(t, about), err)
		}

		// No text has it: this is said, with the words that stand nowhere.
		a = k.ask(t, everybody, "How do customers get a refund for orders?")
		if len(a.Results) != 0 || !slices.Equal(a.Unknown, []string{"customers", "refund"}) {
			t.Errorf("nothing about refunds: %s", asJSON(t, a))
		}
	})
}

func TestAnswersFollowTheRepository(t *testing.T) {
	inBoth(t, func(t *testing.T, store persistence.Store) {
		r := newRepo(t)
		first := r.commit("feat: begin", decided)
		k := keeper(store, map[string]*repo{shop: r})
		k.mustRead(t, shop)
		who := Reader{Project: shop}
		if a := k.ask(t, who, "Two processes write orders at the same time"); len(a.Results) == 0 || a.Results[0].State != Current || a.Results[0].Moved != nil {
			t.Fatalf("before the change: %s", asJSON(t, a))
		}

		// The lines wander: what is quoted still stands there. Then they are changed.
		r.commit("refactor: a comment above", map[string]string{"internal/order/write.go": "package order\n\n// write is slow.\n\nfunc write() {\n\tlock()\n}\n", "docs/x.md": "An empty page"})
		k.mustRead(t, shop)
		if a := k.ask(t, who, "Two processes write orders at the same time"); a.Results[0].State != Current {
			t.Errorf("lines that only wandered count as changed: %s", asJSON(t, a.Results[0]))
		}
		second := r.commit("fix: write without a lock\n\nCloses #7", map[string]string{"internal/order/write.go": "package order\n\nfunc writeAll() {\n}\n", "docs/how.md": "", "docs/adr/0002-colours.md": "# 0002: The colours\n\nThe page is violet now.\n"})
		k.mustRead(t, shop)
		a := k.ask(t, who, "Two processes write orders at the same time")
		if len(a.Results) == 0 || a.Results[0].State != Moved || !slices.Equal(a.Results[0].Moved, []string{"internal/order/write.go#L2-L3"}) {
			t.Errorf("a changed source is not marked: %s", asJSON(t, a))
		}
		if a := k.ask(t, who, "make run"); len(a.Results) != 0 {
			t.Errorf("a file that is gone is still found: %s", asJSON(t, a))
		}
		if a := k.ask(t, who, "green"); len(a.Results) != 0 {
			t.Errorf("a text that was changed is still found: %s", asJSON(t, a))
		}

		// The address of before opens the text of before, and says that there is a newer one.
		o, err := k.Open(t.Context(), who, "file:docs/adr/0002-colours.md@"+first)
		if err != nil || !strings.Contains(o.Text, "green") || o.Newer == nil {
			t.Errorf("the old version: %s %v", asJSON(t, o), err)
		}
		o, err = k.Open(t.Context(), who, "file:docs/adr/0002-colours.md")
		if err != nil || !strings.Contains(o.Text, "violet") || o.Newer != nil || !strings.Contains(o.ID, "@"+second) {
			t.Errorf("the version of now: %s %v", asJSON(t, o), err)
		}
		// A commit is a source too, and what it ended hangs on the ticket.
		around, err := k.Related(t.Context(), who, "#7", nil, 0)
		if err != nil || len(around.Down) != 2 || around.Down[0].Kind != Implements || around.Down[0].From.ID != "commit:"+second || around.Down[1].Quote == "" {
			t.Errorf("what hangs on a ticket that nobody has read: %s %v", asJSON(t, around), err)
		}

		// A history that was written anew, as after a forced push.
		r.git("reset", "-q", "--hard", first)
		r.commit("feat: another way", map[string]string{"docs/new.md": "# Turquoise\n\nAnother way.\n"})
		k.mustRead(t, shop)
		if a := k.ask(t, who, "violet"); len(a.Results) != 0 {
			t.Errorf("a text of a history that is gone: %s", asJSON(t, a))
		}
		if a := k.ask(t, who, "turquoise"); len(a.Results) == 0 {
			t.Error("the new history is not read")
		}
	})
}

func TestAnIndexThatIsDeletedComesBack(t *testing.T) {
	inBoth(t, func(t *testing.T, store persistence.Store) {
		r := newRepo(t)
		r.commit("feat: begin", decided)
		k := keeper(store, map[string]*repo{shop: r})
		k.mustRead(t, shop)
		who := Reader{Project: shop}
		before := asJSON(t, k.ask(t, who, "orders in a file").Results)
		sources, err := store.Memory().Sources(t.Context(), []int64{1}, persistence.MemorySourceQuery{})
		if err != nil || len(sources) == 0 {
			t.Fatal(sources, err)
		}
		var all []string
		for _, s := range sources {
			all = append(all, s.Address)
		}
		if err := store.Memory().Remove(t.Context(), shop, all); err != nil {
			t.Fatal(err)
		}
		if err := store.Memory().SetOrigin(t.Context(), shop, persistence.MemoryOrigin{Origin: Repository}); err != nil {
			t.Fatal(err)
		}
		if a := k.ask(t, who, "orders in a file"); len(a.Results) != 0 {
			t.Fatal("the index was not deleted")
		}
		k = keeper(store, map[string]*repo{shop: r})
		k.mustRead(t, shop)
		if after := asJSON(t, k.ask(t, who, "orders in a file").Results); after != before {
			t.Errorf("before:\n%s\nafter:\n%s", before, after)
		}
	})
}

func TestTicketsAndPullRequests(t *testing.T) {
	inBoth(t, func(t *testing.T, store persistence.Store) {
		r := newRepo(t)
		r.commit("feat: begin", decided)
		k := keeper(store, map[string]*repo{shop: r})
		k.mustRead(t, shop)
		at := time.Date(2027, 1, 20, 10, 0, 0, 0, time.UTC)
		talks := []Talk{
			{Kind: Ticket, Number: 7, Title: "An order is lost", Text: "Two people pay in the same second.", Link: shop + "/issues/7", Changed: at,
				Comments: []Said{{at.Add(-time.Hour), "The till of the bakery shows it too."}, {at, "Decided: a queue would be too much, see docs/adr/0003-store.md"}}},
			{Kind: Change, Number: 9, Title: "feat: orders in PostgreSQL", Text: "Closes #7", Link: shop + "/pull/9", Changed: at},
		}
		if err := k.Hear(t.Context(), shop, talks, ""); err != nil {
			t.Fatal(err)
		}
		who := Reader{Project: shop}
		a := k.ask(t, who, "the till of the bakery")
		if len(a.Results) == 0 || a.Results[0].ID != "ticket:7#comment-20270120T090000" || a.Results[0].Link != shop+"/issues/7" {
			t.Errorf("a comment is found by its place: %s", asJSON(t, a))
		}
		if a := k.ask(t, who, "What is #9 about?"); len(a.Results) == 0 || names(a.Results)[0] != "change:9" {
			t.Errorf("a number of a pull request: %s", asJSON(t, a))
		}
		o, err := k.Open(t.Context(), who, "#7")
		if err != nil || len(o.Parts) != 3 || o.Parts[2].Place != "comment-20270120T100000" {
			t.Errorf("a ticket opens with what was said: %s %v", asJSON(t, o), err)
		}
		around, err := k.Related(t.Context(), who, "ticket:7", nil, 0)
		if err != nil || len(around.Up) != 1 || around.Up[0].To.Title != "0003: Orders lie in PostgreSQL" || len(around.Down) != 2 || around.Down[0].Kind != Implements {
			t.Errorf("how a ticket belongs to the rest: %s %v", asJSON(t, around), err)
		}
		// The server is silent: what is known stays, and the answer says that it was not asked.
		if err := k.Hear(t.Context(), shop, nil, "it does not answer"); err != nil {
			t.Fatal(err)
		}
		if a := k.ask(t, who, "the till of the bakery"); len(a.Results) == 0 || len(a.Silent) != 1 || a.Silent[0].Source != Tickets {
			t.Errorf("a silent server: %s", asJSON(t, a))
		}
		if err := k.Gone(t.Context(), shop, 7); err != nil {
			t.Fatal(err)
		}
		if a := k.ask(t, who, "the till of the bakery"); len(a.Results) != 0 {
			t.Errorf("a ticket that was deleted: %s", asJSON(t, a))
		}
	})
}

var aTime = regexp.MustCompile(`\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(\.\d+)?(Z|[+-]\d\d:\d\d)`)

// Somebody has written a password into a file, a page and a ticket. The memory finds all around it, and never says it:
// not to a search, not when the file is opened, and not in its database.
func TestNoSecretComesIntoIt(t *testing.T) {
	inBoth(t, func(t *testing.T, store persistence.Store) {
		r := newRepo(t)
		logins := excelFile(t, []string{"Shop"}, textRows([]string{"Logins of the shop"}, []string{"Who", "Password"}, []string{"ada", "crocus"}, []string{"ben", "lavender"}))
		letter := wordFile(t, para("Heading1", "The shop"), para("", "The bell rings twice."), para("", "The password of the shop is edelweiss."), wordTable([]string{"Who", "PIN"}, []string{"ada", "7301"}))
		house := wordFile(t, para("Title", "House rules"), para("", "1. Keys"), para("", "1.1 The password of the gate in docs/till.md is hollyhock."), para("", "1.2 The password of the cellar is:"), para("", "snapdragon7"),
			para("", "2. Guests"), para("", "2.1 Guests ring the bell of docs/till.md."), para("", "2.2 They leave by the garden."))
		r.commit("docs: the till", map[string]string{
			"docs/house.docx":     string(house),
			"docs/till.md":        "# The till\n\nIt opens at nine.\n\nThe password of the till is sunflower.\n\nIt closes at six.\n",
			"docs/wall.md":        "# PIN: 8405\n\n## Password: daffodil\n\nIt hangs on the wall.\n",
			"docs/logins.xlsx":    string(logins),
			"docs/shop.docx":      string(letter),
			"docs/kept/safe.html": "<title>The safe</title><h1>Password: marigold</h1><p>The safe has a drawer.</p><p>Its password is <b>hyacinth</b>.</p><table><tr><th>Who</th><th>Password</th></tr><tr><td>ada</td><td>crocus</td></tr></table>",
		})
		k := keeper(store, map[string]*repo{shop: r})
		k.mustRead(t, shop)
		at := time.Date(2027, 1, 20, 10, 0, 0, 0, time.UTC)
		talk := Talk{Kind: Ticket, Number: 7, Title: "The scanner", Text: "It beeps twice.\nPassword: tulip", Link: shop + "/issues/7", Changed: at, Version: "v1", Comments: []Said{{at, "Its token is `x8Hs72kQpLm41`."}}}
		if err := k.Hear(t.Context(), shop, []Talk{talk}, ""); err != nil {
			t.Fatal(err)
		}
		who, all := Reader{Project: shop}, ""
		says := func(v any, err error) string {
			t.Helper()
			if err != nil {
				t.Fatal(err)
			}
			all += asJSON(t, v)
			return asJSON(t, v)
		}
		secrets := []string{"sunflower", "marigold", "hyacinth", "tulip", "x8Hs72kQpLm41", "daffodil", "8405", "crocus", "lavender", "edelweiss", "7301", "hollyhock", "snapdragon7"}
		for _, words := range append([]string{"What is the password of the till?", "password", "token of the scanner", "What hangs on the wall?"}, secrets...) {
			says(k.ask(t, who, words).Results, nil) // and not the question itself
		}
		for _, near := range []string{"When does the till close?", "Which safe has a drawer?", "beeps twice", "What hangs on the wall?", "Logins of the shop", "Does the bell ring?"} {
			if a := k.ask(t, who, near); len(a.Results) == 0 {
				t.Errorf("%q finds nothing any more", near)
			}
		}
		if o := says(k.Open(t.Context(), who, "file:docs/till.md")); !strings.Contains(o, "It closes at six.") || !strings.Contains(o, credential.LeftOut) {
			t.Errorf("the file: %s", o)
		}
		if o := says(k.Open(t.Context(), who, "file:docs/kept/safe.html")); !strings.Contains(o, "The safe has a drawer.") {
			t.Errorf("the page: %s", o)
		}
		for _, file := range []struct {
			name, near string
			content    []byte
		}{{"docs/logins.xlsx", "| Who | Password |", logins}, {"docs/shop.docx", "The bell rings twice.", letter}, {"docs/house.docx", "2.1 Guests ring the bell of docs/till.md.", house}} {
			if o := says(k.Open(t.Context(), who, "file:"+file.name)); !strings.Contains(o, file.near) || !strings.Contains(o, credential.LeftOut) {
				t.Errorf("%s: %s", file.name, o)
			}
			if !HasSecret(t.Context(), nil, file.name, file.content) || HasSecret(t.Context(), nil, file.name, file.content[:len(file.content)/2]) {
				t.Errorf("%s may be kept, or a broken one may not", file.name)
			}
		}
		says(k.Open(t.Context(), who, "file:docs/house.docx#art_1__para_1"))
		says(k.Open(t.Context(), who, "file:docs/house.docx#art_1__para_2"))
		if o := says(k.Related(t.Context(), who, "file:docs/house.docx", nil, 0)); !strings.Contains(o, "Guests ring the bell") {
			t.Errorf("what belongs together in it: %s", o)
		}
		if o := says(k.Open(t.Context(), who, "#7")); !strings.Contains(o, "It beeps twice.") {
			t.Errorf("the ticket: %s", o)
		}
		says(k.Library(t.Context(), who))
		ids, err := k.everything(t.Context(), shop)
		if err != nil {
			t.Fatal(err)
		}
		sources, err := store.Memory().Sources(t.Context(), ids, persistence.MemorySourceQuery{})
		if says(sources, err); len(sources) < 4 {
			t.Errorf("there are %d", len(sources))
		}
		all = aTime.ReplaceAllString(all, "a time") // one of 58.840555 seconds has a PIN in it, too
		for _, no := range secrets {
			if i := strings.Index(all, no); i >= 0 {
				t.Errorf("it says %s: …%s", no, all[max(0, i-200):i+20])
			}
		}

		// Tickets that were read before the rules were as they are now are read again, once.
		if is, err := k.Talks(t.Context(), shop); err != nil || is["ticket:7"] != "v1" {
			t.Errorf("read now: %v, %v", is, err)
		}
		before := talkSource(Project{}, talk)
		for _, old := range []string{"v1", "v1" + readBy + "2"} {
			before.Version = old
			if err := store.Memory().Put(t.Context(), shop, []persistence.MemorySource{before}); err != nil {
				t.Fatal(err)
			}
			if is, err := k.Talks(t.Context(), shop); err != nil || len(is) != 1 || is["ticket:7"] != "" {
				t.Errorf("read before, %q: %v, %v", old, is, err)
			}
		}
	})
}

// Two projects and three persons: whatever way somebody asks, what they may not see is as if it were not there.
func TestNobodySeesWhatIsNotTheirs(t *testing.T) {
	const other = "https://git.example.org/bob/bank"
	hidden := func(address, who string) persistence.MemorySource {
		text := "The codeword is heliotrope. Orders of heliotrope go to docs/adr/0003-store.md and #7."
		title, pieces := markdown("# Heliotrope orders\n\n" + text)
		at, _ := ParseAddress(address)
		p := NewProject(shop, []string{"docs/adr/0003-store.md"})
		return source(p, at, Text, title, "", text, pieces, time.Date(2028, 1, 1, 0, 0, 0, 0, time.UTC), time.Now(), who)
	}
	inBoth(t, func(t *testing.T, store persistence.Store) {
		open, closed := newRepo(t), newRepo(t)
		open.commit("feat: begin", decided)
		closed.commit("feat: heliotrope", map[string]string{"docs/adr/0003-store.md": "# 0003: Orders of heliotrope\n\nThe vault opens at nine, see #7.\n", "vault.go": "package vault\n"})
		k := keeper(store, map[string]*repo{shop: open, other: closed})
		k.mustRead(t, shop)

		ways := map[string]func(who Reader) any{}
		for _, q := range []string{"heliotrope", "orders", "What is the codeword?", "the orders of heliotrope", "0003", "#7", "ticket:900", "vault opens at nine"} {
			ways["search "+q] = func(who Reader) any {
				a, err := k.Search(t.Context(), who, Question{Words: q, Limit: 20})
				return []any{a, fmt.Sprint(err)}
			}
		}
		for _, id := range []string{"ticket:900", "ticket:901", "#7", "file:docs/adr/0003-store.md", "docs/adr/0001-store.md", "file:vault.go", "vault.go"} {
			ways["open "+id] = func(who Reader) any { a, err := k.Open(t.Context(), who, id); return []any{a, fmt.Sprint(err)} }
			ways["related "+id] = func(who Reader) any {
				a, err := k.Related(t.Context(), who, id, nil, 50)
				return []any{a, fmt.Sprint(err)}
			}
		}
		ways["about"] = func(who Reader) any {
			a, err := k.Search(t.Context(), who, Question{About: []string{"docs/adr/0003-store.md", "ticket:900"}, Limit: 20})
			return []any{a, fmt.Sprint(err)}
		}
		ways["library"] = func(who Reader) any { a, err := k.Library(t.Context(), who); return []any{a, fmt.Sprint(err)} }
		all := func(who Reader) map[string]string {
			said := map[string]string{}
			for name, ask := range ways {
				said[name] = asJSON(t, ask(who))
			}
			return said
		}
		bob, agent, nobody := Reader{shop, "bob"}, Reader{Project: shop}, Reader{}
		before := map[Reader]map[string]string{bob: all(bob), agent: all(agent), nobody: all(nobody)}

		// Now somebody else's texts come, in the same project and in another one.
		if err := store.Memory().Put(t.Context(), shop, []persistence.MemorySource{hidden("ticket:900", "ada"), hidden("ticket:901", "ada carol")}); err != nil {
			t.Fatal(err)
		}
		k.mustRead(t, other)
		for who, said := range before {
			for name, now := range all(who) {
				if now != said[name] {
					t.Errorf("%+v, %s: what is hidden shows.\nbefore: %s\nafter: %s", who, name, said[name], now)
				}
			}
		}
		// And those who may see it do.
		for _, who := range []Reader{{shop, "ada"}, {shop, "carol"}, {Project: other}} {
			if a := k.ask(t, who, "heliotrope"); len(a.Results) == 0 {
				t.Errorf("%+v does not find what is theirs", who)
			}
		}
		if a := k.ask(t, Reader{shop, "carol"}, "heliotrope"); slices.Contains(names(a.Results), "ticket:900") {
			t.Error("carol sees what is only ada's")
		}
		if a := k.ask(t, Reader{shop, "ad"}, "heliotrope"); len(a.Results) != 0 {
			t.Error("a part of a name opens what is ada's")
		}
	})
}

// While the Git server of a project starts, nobody asks it, and nobody says of it what went wrong the last
// time. What was read before is found all the same. A project that was never read is read when somebody looks.
func TestAServerThatStarts(t *testing.T) {
	r := newRepo(t)
	r.commit("Orders", map[string]string{"docs/adr/0001-orders.md": "# 0001: Orders close at 18:00\n\nThe oven needs the night.\n"})
	const shop, bank = "https://git.example.org/ann/shop", "https://git.example.org/bob/bank"
	asked, starts, answers := 0, false, false
	store, err := sqlite.NewStore(t.Context(), filepath.Join(t.TempDir(), "memory.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	var forTickets []string
	k := New(Options{Store: store.Memory(), AskTickets: func(project string) { forTickets = append(forTickets, project) }, Starts: func(project string) bool { return starts && project == shop }, Mirror: func(context.Context, string) (string, string, error) {
		if asked++; !answers {
			return "", "", fmt.Errorf("it does not answer")
		}
		return r.dir, r.git("rev-parse", "HEAD"), nil
	}})
	who := Reader{Project: shop}
	library := func() *Library {
		t.Helper()
		is, err := k.Library(t.Context(), who)
		if err != nil {
			t.Fatal(err)
		}
		return is
	}
	rung := func() bool {
		select {
		case <-k.soon:
			return true
		default:
			return false
		}
	}

	if library(); !rung() || !slices.Equal(forTickets, []string{shop}) {
		t.Errorf("somebody looks at a project that was never read, and it waits for the clock; the tickets are asked for of %q", forTickets)
	}
	if library(); rung() || len(forTickets) != 1 {
		t.Error("each look rings again")
	}
	if k.Read(t.Context(), shop) == nil || library().Sources[0].Said != "it does not answer" {
		t.Errorf("why it was not read: %+v", library())
	}

	starts, asked = true, 0
	if err := k.Read(t.Context(), shop); err != nil || asked != 0 {
		t.Errorf("a server that starts was asked %d times: %v", asked, err)
	}
	if is := library(); !is.Starts || is.Sources[0].Said != "" {
		t.Errorf("while it starts the page gets %+v", is)
	}
	if a := k.ask(t, who, "When do orders close?"); len(a.Results) != 0 || len(a.Silent) != 2 || !strings.Contains(a.Silent[0].Why, "is starting") {
		t.Errorf("while it starts an agent gets %+v", a)
	}
	if _ = k.Read(t.Context(), bank); asked != 1 {
		t.Error("another server waits for this one")
	}

	// It stands, and what is new there is not read yet: neither the repository nor the tickets.
	starts, answers = false, true
	k.Waits(shop, Tickets)
	if !library().Starts {
		t.Error("what was not read since its start counts as looked through")
	}
	k.mustRead(t, shop)
	if !library().Starts {
		t.Error("the tickets are not read yet")
	}
	if err := k.Hear(t.Context(), shop, nil, ""); err != nil {
		t.Fatal(err)
	}
	if is := library(); is.Starts || is.Sources[0].Said != "" || is.Sources[0].Read.IsZero() {
		t.Errorf("it stands and was read, and the page gets %+v", is)
	}
	// Of a project that the clock has read before anybody looked, only the tickets can still be missing.
	k.mustRead(t, bank)
	if _, err := k.Library(t.Context(), Reader{Project: bank}); err != nil || !slices.Equal(forTickets, []string{shop, bank}) {
		t.Errorf("the tickets are asked for of %q, %v", forTickets, err)
	}
	starts = true
	if a := k.ask(t, who, "When do orders close?"); len(a.Results) != 1 || len(a.Silent) != 2 {
		t.Errorf("what was read before: %+v", a)
	}
}
