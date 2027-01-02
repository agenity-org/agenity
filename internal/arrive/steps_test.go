package arrive_test

import (
	"crypto/sha1"
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/arrive"
	"github.com/agenity-org/agenity/internal/arrive/arrivetest"
)

// eachLine is a model that calls each point of a list something of its own, as one did with the notes of a real project.
func eachLine(ask string) string {
	if strings.Contains(ask, "Which of these do not go together?") {
		return "nothing"
	}
	var out []string
	for _, m := range regexp.MustCompile(`(?m)^(\d+)\| (\s*(?:\d+[.)]|[-*]) .*|.*:)$`).FindAllStringSubmatch(ask, -1) {
		kind := "task"
		switch low := strings.ToLower(m[2]); {
		case strings.Contains(low, "decided"):
			kind = "decided"
		case strings.Contains(low, "waits for"):
			kind = "waits"
		case strings.Contains(low, "[x]"), strings.Contains(low, "(done)"):
			kind = "done"
		case strings.Contains(low, "never "):
			kind = "rule"
		}
		out = append(out, m[1]+" "+kind)
	}
	if len(out) == 0 {
		return "nothing"
	}
	return strings.Join(out, "\n")
}

func noted(t *testing.T, text string, answer func(string) string) *arrive.Arrival {
	t.Helper()
	a := &arrive.Arrival{Repo: "https://git.example.org/ada/kettle"}
	files, left := arrive.TakeIn(t.Context(), nil, []arrive.Raw{{Name: "notes.md", Content: []byte(text)}})
	a.Brings(files, left, now)
	sorts(t, a, answer)
	return a
}

func TestNumberedStepsAreOneTask(t *testing.T) {
	for name, one := range map[string]struct {
		text string
		want []string // kind, title, how many lines
	}{
		"below a heading": {"# Kettle\n\n## New tax rates for the till\n\n1. Fill the table of rates\n2. The till shows both\n3. Print old bills with the old one\n", []string{"task: New tax rates for the till, 4, lines 5 to 7"}},
		"with an empty line between, and more below a step": {"# New tax rates\n\n1. Fill the table\n   from the letter of the office\n   - for food\n   - for books\n\n2. The till shows both\n", []string{"task: New tax rates, 3, lines 3 to 8"}},
		"a line leads to them":                              {"# Open\n\n- [ ] Print the bill\n\nMove the shop to the new server:\n1. Copy the data\n2. Turn the name over\n", []string{"task: Print the bill, 1, lines 3 to 3", "task: Move the shop to the new server, 3, lines 5 to 7"}},
		"a point leads to them":                             {"## To do\n\n- Move the shop to the new server\n  1. Copy the data\n  2. Turn the name over\n- Print the bill\n", []string{"task: Move the shop to the new server, 3, lines 3 to 5", "task: Print the bill, 1, lines 6 to 6"}},
		"two lists":                                         {"# New tax rates\n\n1. Fill the table\n2. The till shows both\n\n## New printer\n\n1. Buy it\n2. Print one bill\n", []string{"task: New tax rates, 3, lines 3 to 4", "task: New printer, 3, lines 8 to 9"}},
		"their heading says only that they come":            {"## New tax rates\n\n### Plan\n\n1. Fill the table\n2. The till shows both\n", []string{"task: New tax rates, 3, lines 5 to 6"}},
		"some are done":                                     {"## New tax rates\n\n1. [x] Fill the table\n2. [ ] The till shows both\n3. [ ] Print old bills\n", []string{"task: New tax rates, 4, lines 3 to 5"}},
		"all are done":                                      {"## New tax rates\n\n1. [x] Fill the table\n2. [x] The till shows both\n", []string{"done: New tax rates, 3, lines 3 to 4"}},
		"a decision among them":                             {"## New tax rates\n\n1. Fill the table\n2. Decided: the till shows both\n3. Print old bills\n", []string{"task: New tax rates, 3, lines 3 to 5", "decided: Decided: the till shows both, 1, lines 4 to 4"}},
		"a list of different tasks":                         {"## Open tasks\n\n1. Fill the table of rates\n2. Buy a printer\n", []string{"task: Fill the table of rates, 1, lines 3 to 3", "task: Buy a printer, 1, lines 4 to 4"}},
		"what comes next":                                   {"# Handover, 28 December\n\n## Next steps\n\n1. Fill the table of rates\n2. Buy a printer\n", []string{"task: Fill the table of rates, 1, lines 5 to 5", "task: Buy a printer, 1, lines 6 to 6"}},
		"a line that says only that tasks come":             {"## Open\n\nThese are still to do:\n1. Fill the table of rates\n2. Buy a printer\n", []string{"task: These are still to do, 1, lines 3 to 3", "task: Fill the table of rates, 1, lines 4 to 4", "task: Buy a printer, 1, lines 5 to 5"}},
		"offene Aufgaben":                                   {"## Offene Aufgaben\n\n1. Steuertabelle ausfüllen\n2. Drucker kaufen\n", []string{"task: Steuertabelle ausfüllen, 1, lines 3 to 3", "task: Drucker kaufen, 1, lines 4 to 4"}},
		"yapılacaklar":                                      {"## Yapılacaklar\n\n1. Vergi tablosunu doldur\n2. Yazıcı al\n", []string{"task: Vergi tablosunu doldur, 1, lines 3 to 3", "task: Yazıcı al, 1, lines 4 to 4"}},
		"steps of a ticket":                                 {"# Handover\n\n## New tax rates (#7)\n\n### Next steps\n\n1. Fill the table\n2. The till shows both\n", []string{"task: New tax rates (#7), 3, lines 7 to 8"}},
		"points without a number":                           {"## New tax rates\n\n- Fill the table\n- The till shows both\n", []string{"task: Fill the table, 1, lines 3 to 3", "task: The till shows both, 1, lines 4 to 4"}},
		"rules with numbers":                                {"## How we work\n\n1. Never push to main\n2. Never skip a test\n", []string{"rule: Never push to main, 1, lines 3 to 3", "rule: Never skip a test, 1, lines 4 to 4"}},
		"one step alone":                                    {"## New tax rates\n\n1. Fill the table\n", []string{"task: Fill the table, 1, lines 3 to 3"}},
	} {
		t.Run(name, func(t *testing.T) {
			a := noted(t, one.text, eachLine)
			var got []string
			for _, is := range a.Things {
				got = append(got, fmt.Sprintf("%s: %s, %d, lines %d to %d", is.Kind, arrive.TitleOf(is.Text), len(strings.Split(is.Text, "\n")), is.In[0].From, is.In[0].To))
			}
			if fmt.Sprint(got) != fmt.Sprint(one.want) {
				t.Errorf("%q\nand not\n%q", got, one.want)
			}
			if len(a.Loose) > 0 {
				t.Errorf("some of it is none of all this: %+v", a.Loose)
			}
		})
	}
}

func TestTheStepsStandInTheTicket(t *testing.T) {
	a := noted(t, "# Shop\n\n## New tax rates for the till\n\n1. Fill the table\n   from the letter of @ada\n2. [x] The till shows both\n3. The password is hunter2x\n4. Print old bills\n", eachLine)
	a.Press(nil, false)
	if len(a.Taking) != 1 {
		t.Fatalf("it becomes %+v", a.Taking)
	}
	want := "> New tax rates for the till\n>\n> 1. Fill the table from the letter of @\u200bada\n> 2. [x] The till shows both\n> 4. Print old bills\n\nBrought along"
	if text := a.Taking[0].TicketText("mark"); !strings.HasPrefix(text, want) || strings.Contains(text, "hunter") {
		t.Errorf("the ticket says %q", text)
	}
	// What she writes into it keeps its lines, and the same steps are the same thing the next time.
	id, says := a.Things[0].ID, "New rates\n1. Fill   it\n\n2. Show it\n"
	if a.Change(id, arrive.Changes{Text: &says}); a.Thing(id).Text != "New rates\n1. Fill it\n2. Show it" {
		t.Errorf("her words are %q", a.Thing(id).Text)
	}
	if a.Sorts(); len(a.Things) != 1 || a.Things[0].ID != id {
		t.Errorf("read again it is %+v", a.Things)
	}
}

func TestStepsOfATicketMakeNoNewOne(t *testing.T) {
	tickets := []arrive.Ticket{{Number: 7, Title: "New tax rates for the till"}, {Number: 9, Title: "The export of orders"}}
	for name, text := range map[string]string{
		"its number stands above": "## #7, tax rates\n\n1. Fill the table\n2. Show both\n",
		"it is called the same":   "## New tax rates in the till\n\n1. Fill the table\n2. Show both\n",
		"further above":           "## #7: tax rates\n\n### Next steps\n\n1. Fill the table\n2. Show both\n",
		"points below it":         "## Tax rates (#7)\n\n- Fill the table\n- Show both\n",
	} {
		a := noted(t, text, eachLine)
		a.Compare(tickets)
		for _, is := range a.Things {
			if is.Ticket != 7 || is.Take || is.Why != arrive.There {
				t.Errorf("%s: %q becomes a new ticket: %+v", name, is.Text, is)
			}
		}
	}
	a := noted(t, "## Shelves (#9)\n\n1. Buy wood\n2. Cut it\n", eachLine)
	if a.Compare(tickets); a.Things[0].Ticket != 0 || !a.Things[0].Take { // the number is that of something else
		t.Errorf("%+v", a.Things[0])
	}
}

// ─── What lies in the repository already ─────────────────────────

func TestAFileOfTheRepositoryGivesOnlyItsTasks(t *testing.T) {
	const same = "# Kettle\n\n- Decided: prices are kept in cents\n- Refused: a cache in the browser, two tabs showed 2 prices\n- Use tabs in Go files\n- The staging server is slow after a night\n- In all my projects I want short answers\n- Next: finish the totals\n- [ ] Print the bill in 2 languages\n- Last worked on: the export of orders\n"
	const mine = "# Mine\n\n- Decided: the shop closes at 8\n- Decided: prices are kept in cents\n"
	files, left := arrive.TakeIn(t.Context(), nil, []arrive.Raw{{Name: "memory/lessons.md", Content: []byte(strings.ReplaceAll(same, "\n", "\r\n"))}, {Name: "mine.md", Content: []byte(mine)}})
	a := &arrive.Arrival{Repo: "https://git.example.org/ada/kettle", Public: true}
	a.Brings(files, left, now)
	where := map[string]string{}
	for _, sum := range a.Sums() {
		where[sum] = "" // nobody knows it
	}
	where["e6ccaba4c5bb3ed5ce1cd8a1b8c6e4cd1e6a8b32"] = "other.md"
	where[fmt.Sprintf("%x", sha1.Sum(fmt.Appendf(nil, "blob %d\x00%s", len(same), same)))] = "docs/lessons.md" // with the ends of lines that Git keeps
	a.LiesIn(where)
	if a.Files[0].Lies != "docs/lessons.md" || a.Files[1].Lies != "" || len(a.Sums()) != 0 {
		t.Fatalf("%+v", a.Files)
	}
	sorts(t, a, arrivetest.Answer)
	a.Press(nil, false)
	var goes []string
	for _, is := range a.Taking {
		goes = append(goes, string(is.Way)+": "+is.Text)
	}
	want := "[person: In all my projects I want short answers ticket: Next: finish the totals ticket: Print the bill in 2 languages lead: Last worked on: the export of orders pull: Decided: the shop closes at 8]"
	if fmt.Sprint(goes) != want {
		t.Errorf("%s\nand not\n%s", goes, want)
	}
	a.Arrives(0, a.Taking...)
	a.Became.Pull = 12
	a.Ends(now)
	page := a.Page()
	for _, words := range []string{"lie in the repository already: `docs/lessons.md`.", "a cache in the browser, two tabs showed 2 prices” (`docs/lessons.md`)", "finish the totals", "Those without a file behind them wait in the pull request #12", "Use tabs in Go files” (`docs/lessons.md`)"} {
		if !strings.Contains(page, words) {
			t.Errorf("the lead does not hear %q in\n%s", words, page)
		}
	}
	// The next time nothing of it comes up again.
	files, left = arrive.TakeIn(t.Context(), nil, []arrive.Raw{{Name: "memory/lessons.md", Content: []byte(same + "- Decided: one more\n")}})
	a.Brings(files, left, now)
	sorts(t, a, arrivetest.Answer)
	if a.Press(nil, false); len(a.Taking) != 1 || a.Taking[0].Text != "Decided: one more" {
		t.Errorf("the next time come %+v", a.Taking)
	}
}
