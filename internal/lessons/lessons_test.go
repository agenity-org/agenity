package lessons

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/limits"
	"github.com/agenity-org/agenity/internal/memory"
	"github.com/agenity-org/agenity/internal/persistence/sqlite"
)

const shop = "https://git.example.org/ada/shop"

var errGuarded = errors.New("the main branch takes nothing without a pull request")

// place is a project with its repository and its lessons.
type place struct {
	*Lessons
	t       *testing.T
	dir     string
	knows   *memory.Keeper
	now     time.Time
	guarded bool
	quiet   bool // what is written now is not read yet
	told    []string
}

func newPlace(t *testing.T) *place {
	store, err := sqlite.NewStore(t.Context(), filepath.Join(t.TempDir(), "a.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	p := &place{t: t, dir: t.TempDir(), now: time.Date(2027, 1, 11, 9, 0, 0, 0, time.UTC)}
	p.git("init", "-q", "-b", "main")
	p.knows = memory.New(memory.Options{Store: store.Memory(), Server: func(string) string { return "github" }, Mirror: func(context.Context, string) (string, string, error) {
		return p.dir, p.git("rev-parse", "HEAD"), nil
	}})
	p.Lessons = New(Options{Store: store.Memory(), Memory: p.knows, NeedsPull: func(err error) bool { return errors.Is(err, errGuarded) }, Now: func() time.Time { return p.now },
		Tell: func(agent, text string) error {
			p.told = append(p.told, agent+": "+text)
			return nil
		},
		Put: func(_ context.Context, _, path string, content []byte, message string) (string, error) {
			if p.guarded {
				return "", errGuarded
			}
			p.commit(message, map[string]string{path: string(content)})
			return path, nil
		},
		Remove: func(_ context.Context, _, path, message string) error {
			if p.guarded {
				return errGuarded
			}
			p.commit(message, map[string]string{path: ""})
			return nil
		}})
	p.commit("feat: invoices", map[string]string{
		"billing/invoice.go": "package billing\n\n// Next is the number of the next invoice.\nfunc Next() int {\n\treturn last + 1\n}\n",
		"docs/terms.html":    "<h1>Terms</h1><p>Each invoice has a number of its own, by law.</p>",
		"docs/billing.md":    "# Billing\n\nInvoices go out on the first day of the month, and the tax service rounds per line.\n",
		"README.md":          "# Shop\n\nBread and cakes. Customers order in the page and pay at the door.\n",
	})
	return p
}

func (p *place) git(args ...string) string {
	p.t.Helper()
	cmd := exec.Command("git", append([]string{"-C", p.dir, "-c", "user.name=Ada", "-c", "user.email=ada@example.org", "-c", "commit.gpgsign=false"}, args...)...)
	at := p.now.Format(time.RFC3339)
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_DATE="+at, "GIT_COMMITTER_DATE="+at)
	out, err := cmd.CombinedOutput()
	if err != nil {
		p.t.Fatalf("git %v: %v: %s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func (p *place) commit(message string, files map[string]string) {
	p.t.Helper()
	for name, text := range files {
		at := filepath.Join(p.dir, name)
		if text == "" {
			if err := os.Remove(at); err != nil {
				p.t.Fatal(err)
			}
			continue
		}
		if err := errors.Join(os.MkdirAll(filepath.Dir(at), 0o755), os.WriteFile(at, []byte(text), 0o644)); err != nil {
			p.t.Fatal(err)
		}
	}
	p.git("add", "-A")
	p.git("commit", "-q", "-m", message)
	p.now = p.now.Add(time.Minute)
	if !p.quiet {
		if err := p.knows.Read(p.t.Context(), shop); err != nil {
			p.t.Fatal(err)
		}
	}
}

var (
	kim    = By{By: ledger.By{Agent: "kim", Model: "kimi-k2"}, Ticket: 57}
	lead   = By{By: ledger.By{Agent: "lead", Model: "opus"}, Leads: true}
	bo     = By{By: ledger.By{Agent: "bo", Model: "codex"}, Ticket: 60}
	person = By{By: ledger.By{Person: true}}
)

const (
	title = "Invoice numbers must have no gaps"
	text  = "Take the number in the same transaction as the invoice. Two at once got the same one, and the tax office wants them without a hole."
	lines = "billing/invoice.go#L3-L6"
)

func (p *place) learns(by By, title, text string, restsOn ...string) string {
	p.t.Helper()
	is, there, err := p.Learn(p.t.Context(), shop, by, title, text, restsOn)
	if err != nil || there || is.State != Draft {
		p.t.Fatalf("%s: %+v, there already: %v, %v", title, is, there, err)
	}
	return is.ID
}

func (p *place) says(by By, id, word, why string) Outcome {
	p.t.Helper()
	out, err := p.Report(p.t.Context(), shop, by, id, word, why)
	if err != nil {
		p.t.Fatalf("%s says %s: %v", by.called(), word, err)
	}
	return out
}

func (p *place) refuses(what string, err error, words string) {
	p.t.Helper()
	if no := Refusal(""); !errors.As(err, &no) || !strings.Contains(string(no), words) {
		p.t.Errorf("%s: %v, and not %q", what, err, words)
	}
}

func (p *place) finds(words string) []memory.Hit {
	p.t.Helper()
	a, err := p.knows.Search(p.t.Context(), memory.Reader{Project: shop}, memory.Question{Words: words})
	if err != nil {
		p.t.Fatal(err)
	}
	p.Marks(p.t.Context(), shop, nil, a.Results, a.Near)
	return a.Results
}

const ticket = "Customers want to pay by invoice\n\nEach order gets an invoice with a number, and they pay within fourteen days."

func (p *place) with(by By, nr int) []Title {
	p.t.Helper()
	all, err := p.For(p.t.Context(), shop, by, nr, ticket)
	if err != nil {
		p.t.Fatal(err)
	}
	return all
}

func (p *place) all() []Lesson {
	p.t.Helper()
	all, err := p.All(p.t.Context(), shop)
	if err != nil {
		p.t.Fatal(err)
	}
	return all
}

// What one agent has learned reaches another one with its ticket, once the lead has said that it is right.
func TestALessonGoesFromOneAgentToAnother(t *testing.T) {
	p := newPlace(t)
	id := p.learns(kim, title, text, lines, "docs/billing.md")
	if got := p.with(bo, 60); len(got) != 0 {
		t.Fatalf("a draft went with a ticket: %+v", got)
	}
	if a, err := p.knows.Search(t.Context(), memory.Reader{Project: shop}, memory.Question{Words: "gaps in the numbers of invoices"}); err != nil || slices.ContainsFunc(a.Results, func(h memory.Hit) bool { return strings.Contains(h.Text, "transaction") }) {
		t.Fatalf("a draft is found: %+v, %v", a, err)
	}
	if waits, err := p.Waiting(t.Context(), shop, lead); err != nil || len(waits) != 1 || waits[0].Title != title {
		t.Fatalf("what waits for the lead: %+v, %v", waits, err)
	}
	for _, by := range []By{kim, bo} {
		if waits, err := p.Waiting(t.Context(), shop, by); err != nil || len(waits) != 0 {
			t.Errorf("%s is asked to confirm: %+v, %v", by.Agent, waits, err)
		}
		_, err := p.Report(t.Context(), shop, by, id, Right, "")
		p.refuses(by.Agent+" confirms", err, "the lead or a person")
	}
	out := p.says(lead, id, Right, "")
	if want := (Outcome{ID: id, State: Holds, File: "docs/lessons/invoice-numbers-must-have-no-gaps.md"}); out != want {
		t.Fatalf("confirmed: %+v", out)
	}
	file, _ := os.ReadFile(filepath.Join(p.dir, out.File))
	if want := "# " + title + "\n\n" + text + "\n\nIt rests on `billing/invoice.go#L3-L6`, `docs/billing.md`.\n"; string(file) != want {
		t.Errorf("the file: %s", file)
	}
	if got := p.git("log", "-1", "--format=%B"); got != "docs: learned: "+title+"\n\nkim has learned this at ticket #57, and lead has confirmed it." {
		t.Errorf("the commit: %s", got)
	}
	got := p.with(bo, 60)
	if len(got) != 1 || got[0].Title != title || got[0].Doubt != "" || !strings.HasPrefix(got[0].ID, "file:"+out.File+"@") {
		t.Fatalf("with the ticket of another agent: %+v", got)
	}
	p.says(bo, got[0].ID, Helped, "")
	p.says(bo, got[0].ID, Helped, "") // once more is not one more
	if all := p.all(); len(all) != 1 || all[0].State != Holds || all[0].By != "kim" || all[0].Judge != "lead" || all[0].Ticket != 57 || all[0].Given != 1 || all[0].Helped != 1 || all[0].Quiet || len(all[0].Doubt) != 0 {
		t.Errorf("on the page: %+v", all)
	}
	_, err := p.Report(t.Context(), shop, person, id, Right, "")
	p.refuses("confirmed twice", err, "it is confirmed already")
	if other, err := p.For(t.Context(), "https://git.example.org/ada/other", bo, 60, ticket); err != nil || len(other) != 0 {
		t.Errorf("in another project: %+v, %v", other, err)
	}
	p.now = p.now.Add(91 * 24 * time.Hour)
	if all := p.all(); !all[0].Quiet {
		t.Error("nobody has got it for 91 days, and nothing says so")
	}
}

func TestWhatIsNoLesson(t *testing.T) {
	p := newPlace(t)
	long := strings.Repeat("word ", mostWords+1)
	for what, one := range map[string]struct {
		title, text, words string
		rests              []string
	}{
		"no title":                   {"Gaps", text, "the title says the whole lesson", []string{lines}},
		"a long title":               {strings.Repeat("very long ", 12), text, "100 letters at most", []string{lines}},
		"no text":                    {title, " \n", "text is needed", []string{lines}},
		"a long text":                {title, long, "has 120 words at most, and this has 121", []string{lines}},
		"headings":                   {title, "One.\n\n## Two\n\nThree.", "has no headings", []string{lines}},
		"a password":                 {title, "The password of the tax service is: hunter2-Xy7", "a repository forgets nothing", []string{lines}},
		"without a source":           {title, text, "rests_on is needed", nil},
		"a file that is not there":   {title, text, `"billing/none.go#L1" is not in this project`, []string{lines, "billing/none.go#L1"}},
		"a ticket that is not there": {title, text, `"#4711" is not in this project`, []string{"#4711"}},
	} {
		_, _, err := p.Learn(t.Context(), shop, kim, one.title, one.text, one.rests)
		p.refuses(what, err, one.words)
	}
	if all := p.all(); len(all) != 0 {
		t.Fatalf("something was noted: %+v", all)
	}
	id := p.learns(kim, title, text, lines)
	again := func(what, state string) {
		t.Helper()
		if is, there, err := p.Learn(t.Context(), shop, bo, "Numbers of invoices have no gaps", text+" Really.", []string{lines}); err != nil || !there || is.Title != title || is.State != state {
			t.Errorf("%s: %+v, %v, %v", what, is, there, err)
		}
	}
	again("the same while it waits", Draft)
	p.says(lead, id, Right, "")
	again("the same when it holds", Holds)
	p.learns(kim, "The tax service rounds per line", "Add up the rounded lines and not the exact ones, or the sum differs by a cent.", "docs/billing.md")
	for i := range limits.Reads(nil).Of("", limits.LessonsWait) - 1 {
		p.learns(kim, fmt.Sprintf("Thing number%d breaks here", i), fmt.Sprintf("apple%d pear%d plum%d cherry%d", i, i, i, i), lines)
	}
	_, _, err := p.Learn(t.Context(), shop, kim, "One more than fits here", "Nobody reads so many of them in a row.", []string{lines})
	p.refuses("too many wait", err, "30 lessons of this project wait")
}

// A text that anybody can have written makes no rule without a person, and nobody confirms what they wrote themselves.
func TestWhoConfirms(t *testing.T) {
	p := newPlace(t)
	strange := p.learns(kim, "Each invoice has a number by law", "So says the text of the terms.", "docs/terms.html")
	if waits, _ := p.Waiting(t.Context(), shop, lead); len(waits) != 0 {
		t.Errorf("the lead is asked about the text of a stranger: %+v", waits)
	}
	_, err := p.Report(t.Context(), shop, lead, strange, Right, "")
	p.refuses("the lead confirms the text of a stranger", err, "only on what a stranger can have written")
	if out := p.says(person, strange, Right, ""); out.State != Holds {
		t.Errorf("a person confirms it: %+v", out)
	}
	if got := p.git("log", "-1", "--format=%B"); !strings.Contains(got, "and a person has confirmed it") {
		t.Errorf("the commit: %s", got)
	}
	own := p.learns(lead, title, text, lines, "docs/terms.html") // the lines show it too
	_, err = p.Report(t.Context(), shop, lead, own, Right, "")
	p.refuses("the lead confirms its own", err, "nobody confirms their own")
	if out := p.says(lead, own, Wrong, "I had looked at the wrong file"); out.State != Refused {
		t.Errorf("it takes its own back: %+v", out)
	}
	_, err = p.Report(t.Context(), shop, bo, own, Right, "")
	p.refuses("what was refused", err, "decided already: refused")
	if is, there, _ := p.Learn(t.Context(), shop, kim, title, text, []string{lines}); !there || is.State != Refused || is.Why != "I had looked at the wrong file" {
		t.Errorf("the same once more: %+v", is)
	}
}

// One doubt marks a lesson, the second takes it away, and who works by it hears so.
func TestALessonThatIsWrong(t *testing.T) {
	p := newPlace(t)
	out := p.says(lead, p.learns(kim, title, text, lines), Right, "")
	for _, by := range []By{bo, kim, {By: ledger.By{Agent: "late"}}} {
		p.with(by, 60)
	}
	_, err := p.Report(t.Context(), shop, bo, out.File, Wrong, " ")
	p.refuses("a doubt without a reason", err, "why is needed")
	_, err = p.Report(t.Context(), shop, bo, out.File, "bad", "x")
	p.refuses("a word that nobody knows", err, "verdict is one of right, helped, wrong, outdated")
	_, err = p.Report(t.Context(), shop, bo, "docs/lessons/other.md", Wrong, "x")
	p.refuses("a lesson that is not there", err, "there is no such lesson")
	for range 2 { // the same one twice is one doubt
		if got := p.says(bo, out.File, Outdated, "the law was changed in May"); got.State != Holds || got.Bring == "" {
			t.Fatalf("one doubt: %+v", got)
		}
	}
	const doubt = "Bo says outdated: the law was changed in May"
	if got := p.with(bo, 61); len(got) != 1 || got[0].Doubt != doubt {
		t.Errorf("it comes without the doubt: %+v", got)
	}
	if hits := p.finds("gaps in the numbers of invoices"); len(hits) == 0 || hits[0].Doubt != doubt {
		t.Errorf("found without the doubt: %+v", hits)
	}
	if o, err := p.knows.Open(t.Context(), memory.Reader{Project: shop}, out.File); err != nil {
		t.Error(err)
	} else if p.Marks(t.Context(), shop, o); o.Doubt != doubt {
		t.Errorf("opened without the doubt: %q", o.Doubt)
	}
	if all := p.all(); !slices.Equal(all[0].Doubt, []Word{{By: "bo", Word: Outdated, Why: "the law was changed in May"}}) {
		t.Errorf("on the page: %+v", all)
	}
	if len(p.told) != 0 {
		t.Errorf("somebody was told: %q", p.told)
	}
	if got := p.says(By{By: ledger.By{Agent: "eve"}}, out.File, Wrong, "gaps are allowed when they are explained."); got.State != Gone {
		t.Fatalf("the second doubt: %+v", got)
	}
	if _, err := os.Stat(filepath.Join(p.dir, out.File)); !os.IsNotExist(err) {
		t.Errorf("it is still in the repository: %v", err)
	}
	if got := p.git("log", "-1", "--format=%B"); got != "docs: not so any more: "+title+"\n\neve says wrong: gaps are allowed when they are explained." {
		t.Errorf("the commit: %s", got)
	}
	if got := p.with(bo, 62); len(got) != 0 || len(p.all()) != 0 {
		t.Errorf("it still comes: %+v", got)
	}
	slices.Sort(p.told)
	const words = ": A lesson that you got with ticket #60 does not hold any more: “Invoice numbers must have no gaps”. Eve says wrong: gaps are allowed when they are explained."
	if want := []string{"bo" + words, "kim" + words, "late" + words}; !slices.Equal(p.told, want) {
		t.Errorf("told: %q", p.told)
	}

	// Its text was changed since: the old doubt was about another text. The word of a person is enough.
	p.told = nil
	next := p.says(lead, p.learns(kim, "The tax service rounds per line", "Add up the rounded lines and not the exact ones.", "docs/billing.md"), Right, "")
	p.says(bo, next.File, Wrong, "it rounds the sum")
	p.commit("docs: say it better", map[string]string{next.File: "# The tax service rounds per line\n\nIt rounds each line, since version 4.\n"})
	if all := p.all(); len(all) != 1 || len(all[0].Doubt) != 0 {
		t.Errorf("a doubt about a text that is not there any more: %+v", all)
	}
	if got := p.says(bo, next.File, Wrong, "not in version 5"); got.State != Holds {
		t.Errorf("one doubt about the new text: %+v", got)
	}
	if got := p.says(person, next.File, Wrong, ""); got.State != Gone {
		t.Errorf("a person says wrong: %+v", got)
	}
	if got := p.git("log", "-1", "--format=%B"); !strings.HasSuffix(got, "a person says wrong.") {
		t.Errorf("the commit: %s", got)
	}
}

// What a person took away by mistake comes back with one word, as it stood there; what they have refused too.
func TestAPersonTakesTheirWordBack(t *testing.T) {
	p := newPlace(t)
	out := p.says(lead, p.learns(kim, title, text, lines), Right, "")
	better := "# " + title + "\n\n" + text + " Somebody has said it better.\n\nIt rests on `billing/invoice.go#L3-L6`.\n"
	p.commit("docs: say it better", map[string]string{out.File: better})
	gone := p.says(person, out.File, Wrong, "")
	if gone.State != Gone || len(p.all()) != 0 {
		t.Fatalf("taken away: %+v", gone)
	}
	if is, there, err := p.Learn(t.Context(), shop, bo, title, text, []string{lines}); err != nil || !there || is.State != Gone || is.Why != Wrong {
		t.Errorf("an agent learns once more what a person has taken away: %+v, %v", is, err)
	}
	_, err := p.Report(t.Context(), shop, lead, gone.ID, Right, "")
	p.refuses("the lead brings back what a person took away", err, "decided already: gone")
	p.quiet = true // the repository is not read again yet
	if back := p.says(person, gone.ID, Right, ""); back.State != Holds || back.File != out.File {
		t.Errorf("brought back: %+v", back)
	}
	if file, _ := os.ReadFile(filepath.Join(p.dir, out.File)); string(file) != better {
		t.Errorf("it came back as %s", file)
	}
	if all := p.all(); len(all) != 1 || all[0].State != Holds || all[0].By != "kim" {
		t.Errorf("before the repository is read again: %+v", all)
	}
	p.quiet = false
	p.commit("docs: another thing", map[string]string{"docs/other.md": "# Other\n"})
	if all := p.all(); len(all) != 1 || all[0].State != Holds || len(p.with(bo, 60)) != 1 {
		t.Errorf("after it: %+v", all)
	}
	no := p.learns(kim, "Doors want oil in winter", "The hinges stick below five degrees.", "README.md")
	p.says(person, no, Wrong, "")
	if back := p.says(person, no, Right, ""); back.State != Holds || back.File != "docs/lessons/doors-want-oil-in-winter.md" {
		t.Errorf("a draft that was refused: %+v", back)
	}
}

// Where the main branch takes nothing without a pull request, the lead brings a lesson in, and takes it out.
func TestAMainBranchThatIsGuarded(t *testing.T) {
	p := newPlace(t)
	p.guarded = true
	id := p.learns(kim, title, text, lines)
	out := p.says(lead, id, Right, "")
	if out.State != Confirmed || out.ID != id || out.File != "docs/lessons/invoice-numbers-must-have-no-gaps.md" || !strings.HasPrefix(out.Text, "# "+title) || !strings.Contains(out.Bring, "pull request") {
		t.Fatalf("confirmed: %+v", out)
	}
	if all := p.all(); len(all) != 1 || all[0].State != Confirmed || all[0].Judge != "lead" {
		t.Errorf("while it waits: %+v", all)
	}
	carries := func(want ...Carry) {
		t.Helper()
		if got, err := p.ToCarry(t.Context(), shop); err != nil || !slices.Equal(got, want) {
			t.Errorf("the lead has to carry %+v, %v, want %+v", got, err, want)
		}
	}
	carries(Carry{File: out.File, Text: out.Text})
	p.commit("feat: numbers (#58)", map[string]string{out.File: out.Text})
	carries()
	if all := p.all(); len(all) != 1 || all[0].State != Holds || all[0].By != "kim" || all[0].Judge != "lead" {
		t.Errorf("after the merge: %+v", all)
	}
	p.with(bo, 60)
	got := p.says(lead, out.File, Outdated, "the law was changed")
	if got.State != Leaves || !strings.Contains(got.Bring, "Take this file out") {
		t.Errorf("taken away: %+v", got)
	}
	if got := p.with(bo, 61); len(got) != 0 {
		t.Errorf("it goes with a ticket until it is merged: %+v", got)
	}
	if hits := p.finds("gaps in the numbers of invoices"); len(hits) == 0 || hits[0].Doubt != "It does not hold any more: outdated: the law was changed" {
		t.Errorf("found until it is merged: %+v", hits)
	}
	if all := p.all(); len(all) != 1 || all[0].State != Leaves || all[0].ID != got.ID {
		t.Errorf("on the page until it is merged: %+v", all)
	}
	carries(Carry{File: out.File, Out: true})
	if back := p.says(person, got.ID, Right, ""); back.State != Holds || len(p.with(bo, 63)) != 1 {
		t.Errorf("a person says that it holds: %+v", back)
	}
	carries()
	if len(p.told) != 1 {
		t.Errorf("told: %q", p.told)
	}
}

// A lesson about lines that have changed says so.
func TestLinesThatHaveChanged(t *testing.T) {
	p := newPlace(t)
	p.says(lead, p.learns(kim, title, text, lines), Right, "")
	p.commit("fix: in one step", map[string]string{"billing/invoice.go": "package billing\n\nfunc Next(tx Tx) int { return tx.Next() }\n"})
	if all := p.all(); len(all) != 1 || !slices.Equal(all[0].Moved, []string{lines}) {
		t.Errorf("%+v", all)
	}
}
