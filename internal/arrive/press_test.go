package arrive_test

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/arrive"
	"github.com/agenity-org/agenity/internal/arrive/arrivetest"
)

// A line that could hold a secret is held back: it is in no text, in nothing that goes to a model, and in nothing that the page gets. It is named by
// its place, and the person can let that one in. Nothing else that is held back comes with it, and it is not held a second time.
func TestAHeldLineComesInByHandAlone(t *testing.T) {
	const notes = "# Notes\n\n- The password is hunter2x\n- Decided: the PIN of the pinpad in the demo is 4417\n- Decided: prices in cents\n"
	raws := []arrive.Raw{{Name: "sheet.md", Content: []byte(notes)}, {Name: "password hunter2x.md", Content: []byte("- Decided: tabs, not spaces\n")}}
	files, left := arrive.TakeIn(t.Context(), nil, raws)
	a := &arrive.Arrival{Repo: "https://git.example.org/ada/kettle"}
	a.Brings(files, left, now)
	seen := func() string {
		b, err := json.Marshal(a)
		if err != nil {
			t.Fatal(err)
		}
		text := string(b)
		for _, f := range a.Files {
			text += f.Text
		}
		for _, p := range a.Packets() {
			text += p.Ask()
		}
		return text
	}
	if text := seen(); strings.Contains(text, "hunter2x") || strings.Contains(text, "pinpad") || !strings.Contains(text, "prices in cents") {
		t.Fatalf("held back is not what should be: %q", text)
	}
	if out := fmt.Sprint(a.Files[0].Out, a.Files[1].Out); out != "[3 4] [0]" {
		t.Errorf("the places of what is held back: %s", out)
	}
	if held := a.HeldBack(); held[0][3] != "- The password is hunter2x" || held[1][0] != "password hunter2x.md" {
		t.Errorf("what is held back is lost: %v", held)
	}
	if a.LetsIn("sheet.md", 5, 9) || a.LetsIn("nothing.md", 3, 3) || !a.LetsIn("sheet.md", 4, 0) || a.LetsIn("sheet.md", 4, 4) {
		t.Error("it lets in what is not held back, or does not let in what is")
	}
	if text := seen(); !strings.Contains(text, "pinpad") || strings.Contains(text, "hunter2x") {
		t.Errorf("the person has let in one line:\n%s", text)
	}
	again, left := arrive.TakeIn(t.Context(), nil, raws)
	a.Brings(again, left, now)
	if text := seen(); !strings.Contains(text, "pinpad") || strings.Contains(text, "hunter2x") || fmt.Sprint(a.Files[0].Out) != "[3]" {
		t.Errorf("when it is brought again it is held once more, or something else comes in:\n%s", text)
	}
}

// The name of a file goes through the same, also where it is only named among those that are left out.
func TestTheNameOfAFileCanGiveASecretAway(t *testing.T) {
	files, left := arrive.TakeIn(t.Context(), nil, []arrive.Raw{{Name: "notes/pw-hunter2x.png", Content: []byte("\x89PNG\x00")}, {Name: "logo.png", Content: []byte("\x89PNG\x00")},
		{Name: "a/password hunter2x.md", Content: []byte("- one")}, {Name: "b/password hunter3x.md", Content: []byte("- two")}, {Name: "keyboard-layout.md", Content: []byte("- three")}})
	var names []string
	for _, f := range files {
		names = append(names, f.Name)
	}
	if all := fmt.Sprint(names, left); strings.Contains(all, "hunter") || !strings.Contains(all, "logo.png") || !strings.Contains(all, "keyboard-layout.md") || len(names) != 3 || names[0] == names[1] {
		t.Errorf("the names are %s", all)
	}
}

func pressed(t *testing.T) *arrive.Arrival {
	a := sorted(t, arrivetest.Notes()...)
	a.Key = "that of Ada"
	return a
}

// What counts is what was ticked, and seen, when the person pressed "Begin".
func TestThePressTakesWhatWasTickedThen(t *testing.T) {
	a := pressed(t)
	date, office := with(t, a, "delivery date"), with(t, a, "tax office")
	a.Press([]string{date.ID}, false)
	if len(a.Taking) != 1 || a.Taking[0].ID != date.ID || a.Taking[0].Way != arrive.ToTicket {
		t.Fatalf("it takes %+v", a.Taking)
	}
	yes := true
	a.Change(with(t, a, "slow on the first request").ID, arrive.Changes{Take: &yes})
	if len(a.Goes(arrive.ToTicket)) != 1 {
		t.Error("what is ticked later goes along")
	}
	a.Arrives(12, a.Taking...)
	if is := with(t, a, "delivery date"); !is.Became || is.Ticket != 12 || len(a.Goes(arrive.ToTicket)) != 0 {
		t.Errorf("it has its place: %+v", is)
	}
	if a.Ends(now); a.State != arrive.Look || !a.Thing(office.ID).Take || a.Thing(office.ID).Became {
		t.Errorf("what was not taken is gone: %s, %+v", a.State, a.Thing(office.ID))
	}
}

// After the beginning nothing of what was not taken is left but the sum of its words, and it does not come up again.
func TestWhatWasNotTakenIsForgotten(t *testing.T) {
	a := pressed(t)
	no := false
	a.Change(with(t, a, "slow on the first request").ID, arrive.Changes{Take: &no})
	a.Press(nil, false)
	a.Arrives(0, a.Taking...)
	a.Ends(now)
	b, err := json.Marshal(a)
	if err != nil {
		t.Fatal(err)
	}
	for _, words := range []string{"slow on the first", "push everything", "lessons.md", "sheet.md", "Odds and ends"} {
		if strings.Contains(string(b), words) {
			t.Errorf("%q is still there", words)
		}
	}
	if a.State != arrive.Begun || len(a.Files) != 0 || !strings.Contains(a.Page(), "tax office") {
		t.Errorf("state %s, %d files, and the lead reads\n%s", a.State, len(a.Files), a.Page())
	}
	files, left := arrive.TakeIn(t.Context(), nil, arrivetest.Notes())
	a.Brings(files, left, now)
	sorts(t, a, arrivetest.Answer)
	if is := with(t, a, "slow on the first request"); is.Take || is.New {
		t.Errorf("what they left the last time comes up again: %+v", is)
	}
	if a.Press(nil, false); len(a.Taking) != 0 {
		t.Errorf("the same notes a second time bring %+v", a.Taking)
	}

	kept := pressed(t)
	kept.Press(nil, true)
	kept.Arrives(0, kept.Taking...)
	if kept.Ends(now); len(kept.Files) == 0 || with(t, kept, "push everything").Take {
		t.Error("the person wanted to keep the draft")
	}
}

// A thing is found again by its mark, and never by how alike two texts are. The same title counts only on a ticket that somebody has
// opened after the person has looked.
func TestAThingIsFoundAgainByItsMark(t *testing.T) {
	a := pressed(t)
	a.Press(nil, false)
	task := func(words string) arrive.Taken {
		return a.Taking[slices.IndexFunc(a.Taking, func(t arrive.Taken) bool { return strings.Contains(t.Text, words) })]
	}
	date := task("delivery date")
	title, text := arrive.TitleOf(date.Text), date.TicketText(a.MarkOf(date))
	for _, not := range []string{"sheet.md", "Open", "ada", "kettle"} {
		if strings.Contains(text, not) {
			t.Errorf("the ticket says %q:\n%s", not, text)
		}
	}
	for name, c := range map[string]struct {
		is   arrive.Ticket
		want int
	}{
		"its own, with another title": {arrive.Ticket{Number: 7, Title: "Renamed", Text: text, Closed: true}, 7},
		"very alike":                  {arrive.Ticket{Number: 7, Title: title + " in the shop"}, 0},
		"the same title":              {arrive.Ticket{Number: 7, Title: title}, 0},
	} {
		if got := a.Made(date, []arrive.Ticket{c.is}); got != c.want {
			t.Errorf("%s: #%d", name, got)
		}
	}
	other := pressed(t)
	if other.Key = "that of Grace"; other.MarkOf(date) == a.MarkOf(date) || !other.Has(text, date) {
		t.Error("the same words that a second person brings are not found, or nobody can tell the two bringings apart")
	}
	if other.Repo = "https://git.example.org/ada/other"; other.Has(text, date) {
		t.Error("the same words in another project are the same thing")
	}
	corrected := date
	if corrected.Text = "Show the day of the delivery"; !a.Has(text, corrected) || a.Has(text, arrive.Taken{ID: "x", Text: "Something"}) {
		t.Error("what she corrected after the first try is not found, or anything is")
	}
}

// Things that differ in a sign are two, and stand in a file in the same way as in the notes: what is written there is found again.
func TestWhatDiffersInASignIsNotTheSame(t *testing.T) {
	lines := []string{"Port the parser to C", "Port the parser to C++", "Port the parser to C#", "Try again when the tries are < 3", "Try again when the tries are > 3", "The offset is 5", "The offset is -5",
		"Use == for prices", "Use != for prices", "The header has a ✅", "The header has a ❌", "Write to @ada <!-- soon --> in `a*b*c`", "**Never** push to main!", "Tax: 1. [x] Fill the table 2. [ ] Show both"}
	a := noted(t, "- "+strings.Join(lines, "\n- ")+"\n- never push to `main`\n- **Use == for prices.**\n", eachLine)
	if len(a.Things) != len(lines) {
		t.Errorf("of %d things %d are left: %+v", len(lines), len(a.Things), a.Things)
	}
	var some []arrive.Taken
	for _, line := range lines {
		some = append(some, arrive.Taken{ID: arrive.ID(line), Kind: arrive.Decided, Text: line})
	}
	text := arrive.WithTexts("", "# Head\n", some)
	if n := strings.Count(text, "\n- "); n != len(lines) {
		t.Errorf("%d of %d stand in\n%s", n, len(lines), text)
	}
	if again := arrive.WithTexts(text, "# Head\n", some); again != text {
		t.Errorf("a second time it writes\n%s", again)
	}
	rules := arrive.WithRules("", some)
	if again := arrive.WithRules(rules, some); again != rules || strings.Count(rules, "\n- ") != len(lines) {
		t.Errorf("the rules are\n%s", again)
	}

	// Nor is a ticket that of another thing. A picture before its title says what kind it is.
	a = noted(t, "- Port the parser of prices to C++\n- Sort the list of orders\n", eachLine)
	a.Compare([]arrive.Ticket{{Number: 3, Title: "Port the parser of prices to C"}, {Number: 4, Title: "🐛 Sort the list of orders"}})
	if c, list := with(t, a, "parser"), with(t, a, "Sort"); c.Ticket != 0 || !c.Take || list.Ticket != 4 {
		t.Errorf("%+v, %+v", c, list)
	}
}

// She corrects a thing after each try, or takes it out: whatever was made of it is found by the words that it had then, and she hears of it.
func TestWhatWasTriedIsFoundAgain(t *testing.T) {
	a := noted(t, "- Print the bill\n- Sort the list\n- Move the shop\n", eachLine)
	var made []arrive.Ticket
	tries := func(words, corrected string) {
		is := with(t, a, words)
		a.Change(is.ID, arrive.Changes{Text: &corrected})
		a.Press(nil, false)
		one := a.Taking[slices.IndexFunc(a.Taking, func(t arrive.Taken) bool { return t.ID == is.ID })]
		made = append(made, arrive.Ticket{Number: len(made) + 1, Text: one.TicketText(a.MarkOf(one))})
	}
	tries("Print", "Print the bill once")
	tries("Sort", "Sort the list twice")
	tries("Move", "Move the shop now")
	no, again := false, "Print the bill three times"
	a.Change(with(t, a, "Print").ID, arrive.Changes{Text: &again})
	a.Change(with(t, a, "Sort").ID, arrive.Changes{Take: &no})
	a.Finds(append(made, arrive.Ticket{Number: 9, Text: "Something else"}))
	if is := with(t, a, "Print"); !is.Became || is.Ticket != 1 {
		t.Errorf("what she has corrected again gets a second ticket: %+v", is)
	}
	if is := with(t, a, "Sort"); is.Became || is.Take {
		t.Errorf("what she has taken out is in again: %+v", is)
	}
	if is := with(t, a, "Move"); !is.Became || is.Ticket != 3 {
		t.Errorf("what stays as it was: %+v", is)
	}
	if got := fmt.Sprint(a.Became.Tickets, a.Became.Beside); got != "[3 1 2] [1 2]" && got != "[1 2 3] [1 2]" {
		a.Became.Tickets, a.Became.Beside = slices.Sorted(slices.Values(a.Became.Tickets)), slices.Sorted(slices.Values(a.Became.Beside))
		if got = fmt.Sprint(a.Became.Tickets, a.Became.Beside); got != "[1 2 3] [1 2]" {
			t.Errorf("the tickets, and those beside: %s", got)
		}
	}
	if a.Ends(now); a.Tried != nil {
		t.Error("the words of each try are kept for ever")
	}
}

func TestItSaysWhatWasMade(t *testing.T) {
	for want, is := range map[string]arrive.Became{
		"":                                       {},
		"the ticket #3":                          {Tickets: []int{3}},
		"the tickets #3 and #4":                  {Tickets: []int{4, 3}},
		"the tickets #3 to #6 and #9":            {Tickets: []int{9, 3, 5, 4, 6}},
		"the tickets #1, #3 and #5":              {Tickets: []int{1, 3, 5}},
		"the pull request #7":                    {Pull: 7},
		"the ticket #3, and the pull request #7": {Tickets: []int{3}, Pull: 7},
	} {
		if got := is.Made(); got != want {
			t.Errorf("%q and not %q", got, want)
		}
	}
}

// In a repository that everybody can read the lead hears each time that names stay out of it, also when nothing stays inside but what stands on its page.
func TestTheLeadHearsWhoCanRead(t *testing.T) {
	const names = "Write none of that into the repository, a ticket or a commit."
	page := func(opens bool) string {
		a := noted(t, "- Print the bill\n", eachLine)
		a.Press(nil, false)
		a.Arrives(3, a.Taking...)
		a.Became.Tickets = []int{3}
		if a.Ends(now); opens {
			a.OpenTo(true)
		}
		return a.Page()
	}
	if is := page(false); strings.Contains(is, names) {
		t.Errorf("nobody else can read it, and the lead hears\n%s", is)
	}
	if is := page(true); !strings.Contains(is, names) || !strings.Contains(is, "Now everybody reads the ticket #3") {
		t.Errorf("everybody can read it by now, and the lead hears\n%s", is)
	}
}

// The second bringing adds to what is there. Nothing that stands there is taken out, and what a person has changed stays as they wrote it.
func TestASecondBringingAdds(t *testing.T) {
	first := arrive.WithTexts("", "# Head\n", []arrive.Taken{{ID: "1", Kind: arrive.Decided, Text: "Decided: prices in cents"}, {ID: "2", Kind: arrive.Refused, Text: "Refused: a queue"}})
	was := strings.Replace(first, "- Decided: prices in cents", "- Decided: prices in whole cents\n\n### A part of a person\n\nWith a sentence.", 1) + "\n## Something else\n\nBy hand.\n"
	is := arrive.WithTexts(was, "# Head\n", []arrive.Taken{{ID: "3", Kind: arrive.Decided, Text: "Decided: tabs"}, {ID: "4", Kind: arrive.Fact, Text: "The kettle whistles"}, {ID: "2", Kind: arrive.Refused, Text: "Refused: a queue"}})
	at := 0
	for _, line := range strings.Split(strings.TrimSpace(was), "\n") {
		next := strings.Index(is[at:], line)
		if next < 0 {
			t.Fatalf("%q was taken out, or stands somewhere else:\n%s", line, is)
		}
		at += next
	}
	if strings.Count(is, "a queue") != 1 || strings.Index(is, "Decided: tabs") > strings.Index(is, "## Refused") || !strings.Contains(is, "## Good to know\n\n- The kettle whistles\n") {
		t.Errorf("it is\n%s", is)
	}
	if again := arrive.WithTexts(is, "# Head\n", []arrive.Taken{{ID: "3", Kind: arrive.Decided, Text: "Decided: tabs"}}); again != is {
		t.Errorf("the same a second time changes it:\n%s", again)
	}
}

// In a repository that others can read, what could name somebody stays inside, and what is good to know too. In one of their own it goes in.
func TestWhereEachThingGoes(t *testing.T) {
	notes := arrive.Raw{Name: "sheet.md", Content: []byte("- Decided: prices in cents\n- Refused: the queue of Plumworks\n- The staging server is slow after a night\n- [ ] Call Ada about the bill\n- [ ] Show the delivery date\n")}
	ways := func(public bool) map[string]arrive.Way {
		a := &arrive.Arrival{Repo: "https://git.example.org/ada/kettle", Public: public}
		files, left := arrive.TakeIn(t.Context(), nil, []arrive.Raw{notes})
		a.Brings(files, left, now)
		sorts(t, a, arrivetest.Answer)
		all := map[string]arrive.Way{}
		for _, one := range a.Things {
			all[one.Text] = one.Way
		}
		if public {
			call, nobody := with(t, a, "Call Ada"), true
			if !call.Names {
				t.Error("nobody sees the name")
			}
			a.Change(call.ID, arrive.Changes{Nobody: &nobody})
			if is := with(t, a, "Call Ada"); is.Way != arrive.ToTicket || is.Names {
				t.Errorf("the person says that it names nobody: %+v", is)
			}
		}
		return all
	}
	own := map[string]arrive.Way{"Decided: prices in cents": arrive.ToPull, "Refused: the queue of Plumworks": arrive.ToPull, "The staging server is slow after a night": arrive.ToPull, "Call Ada about the bill": arrive.ToTicket, "Show the delivery date": arrive.ToTicket}
	if got := ways(false); !maps.Equal(got, own) {
		t.Errorf("in a private one: %v", got)
	}
	own["Refused: the queue of Plumworks"], own["The staging server is slow after a night"], own["Call Ada about the bill"] = arrive.Inside, arrive.Inside, arrive.Inside
	if got := ways(true); !maps.Equal(got, own) {
		t.Errorf("in a public one: %v", got)
	}
}
