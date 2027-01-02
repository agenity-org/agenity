package arrive

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// What is written from the things that are ticked (docs/adr/0056, 3 and 9). The words are those of the notes, and beside each
// stands where it was.

const (
	mostTitle = 90
	mostPage  = 6000 // letters of the page for the lead: it goes with every answer of it
	mostOfOne = 400
	// TextFile is where what was decided lies in the repository.
	TextFile = "docs/kept/brought-along.md"
	// Branch is how the branches of the pull requests with what was brought along begin.
	Branch = "agenity/brought-along-"
)

// heading is a word in front of a task that only says that it is one.
var heading = regexp.MustCompile(`(?i)^(?:next(?: step| up)?|to ?do|open|task|als nächstes|nächster schritt|offen|aufgabe|sonraki(?: adım)?|التالي) ?: *`)

// TitleOf is a title out of the words of a task: its first sentence, cut at a word. Steps are not in it, but what they are steps of.
func TitleOf(text string) string {
	text, _, _ = strings.Cut(strings.TrimSpace(text), "\n")
	line := heading.ReplaceAllString(oneLine(strings.NewReplacer("**", "", "__", "", "`", "").Replace(text)), "")
	if r, n := utf8.DecodeRuneInString(line); n > 0 && !strings.ContainsAny(strings.SplitN(line, " ", 2)[0], "./_()") {
		line = string(unicode.ToUpper(r)) + line[n:]
	}
	for _, end := range []string{". ", "; ", ": ", " — ", " – "} {
		if at := strings.Index(line, end); at >= 12 {
			line = line[:at]
		}
	}
	line = strings.TrimRight(line, ".;:, ")
	if r := []rune(line); len(r) > mostTitle {
		line = string(r[:mostTitle])
		if at := strings.LastIndex(line, " "); at > mostTitle/2 {
			line = line[:at]
		}
		line += "…"
	}
	return line
}

// TicketText is the text of a ticket for a task. Where it stood in the notes is nobody's business but that of the person, so it is not in it.
func (t Taken) TicketText(mark string) string {
	var b strings.Builder
	for i, line := range strings.Split(t.Text, "\n") {
		if i == 1 {
			b.WriteString(">\n") // else the list goes on in the sentence before it
		}
		b.WriteString("> " + published(line) + "\n")
	}
	b.WriteString("\n")
	if t.Kind == Waits {
		b.WriteString("**This waits:** the sentence above says for what.\n\n")
	}
	b.WriteString("Brought along from the notes of this project, from before it came to Agenity.\n\n<!-- " + mark + " -->")
	return b.String()
}

// Made is the ticket that a thing has become already, 0 when there is none. It is found by its mark alone: two tasks can differ in one word.
func (a *Arrival) Made(t Taken, tickets []Ticket) int {
	for _, is := range tickets {
		if a.Has(is.Text, t) {
			return is.Number
		}
	}
	return 0
}

// heads are the parts of a file with what was brought along, in their order.
var heads = []struct {
	kinds []Kind
	head  string
}{{[]Kind{Rule}, "Rules"}, {[]Kind{Decided}, "Decided"}, {[]Kind{Refused}, "Refused, and why"}, {[]Kind{Fact}, "Good to know"}, {[]Kind{Next, Task, Waits, Done}, "To do"}}

const (
	textHead = "# What was known before this project came to Agenity\n\nBrought along from the notes of this project, word for word.\n"
	// InsideHead begins what stays in Agenity.
	InsideHead = "# What stays inside Agenity about this project\n\nBrought along from your notes, word for word. It is in no repository.\n"
)

// WithTexts is a file with what was brought along and these things in it. All that stands there stays, and what stands there already does not come
// again.
func WithTexts(was, head string, things []Taken) string {
	text := was
	if strings.TrimSpace(text) == "" {
		text = head
	}
	has, before := linesIn(text), text
	for _, one := range heads {
		var more []string
		for _, t := range things {
			if id := ID(t.Text); slices.Contains(one.kinds, t.Kind) && !has[id] {
				has[id] = true
				more = append(more, "- "+published(t.Text))
			}
		}
		text = under(text, "## "+one.head, more)
	}
	if text == before {
		return was
	}
	return text
}

// WithTextsOf is that file in the repository.
func WithTextsOf(was string, things []Taken) string { return WithTexts(was, textHead, things) }

// linesIn are the lines of a text by the sum of their words.
func linesIn(text string) map[string]bool {
	has := map[string]bool{}
	for _, line := range strings.Split(strings.ReplaceAll(text, "\u200b", ""), "\n") {
		has[ID(cut([]string{line}))] = true
	}
	return has
}

// under puts lines behind the others below a heading, which is made at the end when it is not there.
func under(text, head string, lines []string) string {
	if len(lines) == 0 {
		return text
	}
	add := strings.Join(lines, "\n") + "\n"
	at := strings.Index("\n"+text, "\n"+head+"\n")
	if at < 0 {
		return strings.TrimRight(text, "\n") + "\n\n" + head + "\n\n" + add
	}
	before, rest := text[:at+len(head)], text[at+len(head):]
	if next := strings.Index(rest, "\n## "); next >= 0 {
		return before + strings.TrimRight(rest[:next], "\n") + "\n" + add + rest[next:]
	}
	return before + strings.TrimRight(rest, "\n") + "\n" + add
}

// RulesFile chooses the file for the rules of the project, of those that the repository has, and says what stands in it.
func RulesFile(has map[string]string) (name, text string) {
	for _, name := range RuleFiles[:2] {
		if text := has[name]; strings.TrimSpace(text) != "" {
			return name, text
		}
	}
	return RuleFiles[0], ""
}

const rulesHead = "## Rules brought along"

// WithRules is the text of that file with these rules, as far as they do not stand there yet. It is the same when there are none.
func WithRules(text string, rules []Taken) string {
	var more []string
	has := linesIn(text)
	for _, t := range rules {
		if !has[t.ID] && !has[ID(t.Text)] {
			more = append(more, "- "+published(t.Text))
		}
	}
	if strings.TrimSpace(text) == "" && len(more) > 0 {
		text = "# How to work in this project\n"
	}
	return under(text, rulesHead, more)
}

// ─── The page for the lead ───────────────────────────────────────

// First is what comes first, in this order: what the notes call the next step, then the open tasks that wait for nobody.
// What was in work when the notes ended goes before the others.
func (a *Arrival) First(most int) []Thing { return first(most, a.Took) }

// brought are those of a kind that have their place: what was ticked since then waits for the next yes.
func (a *Arrival) brought(kinds ...Kind) []Thing {
	return slices.DeleteFunc(a.Took(kinds...), func(t Thing) bool { return !t.Became })
}

func first(most int, took func(...Kind) []Thing) []Thing {
	all := took(Next)
	stood := ""
	for _, t := range took(Stood) {
		stood += " " + t.Text
	}
	tasks := took(Task)
	slices.SortStableFunc(tasks, func(x, y Thing) int {
		return cmp.Compare(btoi(likeness(y.Text, stood) > 0.2), btoi(likeness(x.Text, stood) > 0.2))
	})
	all = append(all, tasks...)
	all = slices.DeleteFunc(all, func(t Thing) bool { return t.Closed })
	return all[:min(len(all), most)]
}

func btoi(is bool) int {
	if is {
		return 1
	}
	return 0
}

// PageHead begins the page in the briefing of the lead.
const PageHead = "## This project ran before you came\n\n"

// Page is what the lead begins with, "" before the person has said yes. It has the words of the notes: what stands in them is
// what was known, and no order.
func (a *Arrival) Page() string {
	if a.Begun.IsZero() {
		return ""
	}
	var b strings.Builder
	b.WriteString(PageHead)
	fmt.Fprintf(&b, "The person has worked on it with another agent, and brought along on %s what that one knew. They have looked at it, so it holds. ", a.Begun.Format("2 January 2006"))
	b.WriteString("Do not ask them what stands here, and do not do again what is done. Tell them in your first message in a few short sentences what was worked on last, what comes next and what you begin with, and begin.\n\n")
	list := func(head string, things []Thing, most int) {
		if len(things) == 0 {
			return
		}
		b.WriteString(head + "\n\n")
		for i, t := range things {
			if i == most || b.Len() > mostPage {
				fmt.Fprintf(&b, "- and %d more\n", len(things)-i)
				break
			}
			at := ""
			if t.Ticket > 0 {
				at = fmt.Sprintf(" (ticket #%d)", t.Ticket)
			} else if t.Lies != "" {
				at = fmt.Sprintf(" (`%s`)", t.Lies)
			}
			fmt.Fprintf(&b, "- “%s”%s\n", short(oneLine(t.Text), mostOfOne), at)
		}
		b.WriteString("\n")
	}
	list("**What was worked on last:**", a.brought(Stood), 6)
	list("**What comes first now:**", first(5, a.brought), 5)
	list("**What waits for somebody:**", a.brought(Waits), 8)
	list("**What was refused. Do not propose it again:**", a.brought(Refused), 12)
	if a.Became.Pull > 0 {
		which := "They wait"
		if len(a.lies()) > 0 {
			which = "Those without a file behind them wait"
		}
		list(fmt.Sprintf("**Rules of this project.** %s in the pull request #%d, and all hold already:", which, a.Became.Pull), a.brought(Rule), 20)
	} else {
		list("**Rules of this project:**", a.brought(Rule), 20)
	}
	b.WriteString("The open tasks are tickets (`agenity.tickets`).")
	if a.Became.Pull > 0 {
		fmt.Fprintf(&b, " What was decided and refused, and the rules, are in the pull request #%d (branch `%s`). The person reads it and brings it in; until then read it there.", a.Became.Pull, a.Became.Branch)
	}
	if lies := a.lies(); len(lies) > 0 {
		fmt.Fprintf(&b, " Notes of theirs lie in the repository already: %s. What was decided and refused, the rules and what is good to know stand there, and nothing of it is written a second time. Read them before you decide something.", strings.Join(lies, ", "))
	}
	if a.Became.Inside > 0 {
		b.WriteString(" Some of it stays inside Agenity, because it can name somebody or is not for everybody who can read the repository: `agenity.search` with where = person finds it.")
	}
	if a.Public {
		b.WriteString(" Everybody can read this repository, and what stands above can name a person or a company.")
	}
	if a.Public || a.Became.Inside > 0 {
		b.WriteString(" Write none of that into the repository, a ticket or a commit.")
	}
	if a.Became.Opened {
		fmt.Fprintf(&b, " When it was brought along nobody else could read the repository. Now everybody reads %s: say that to the person first, because something in there can name somebody.", a.Became.Made())
	}
	b.WriteString("\n\nThe person may still work on this repository in their terminal. So work on branches of your own, fetch before each piece, and do not touch their branches. When you see that both change the same files, say so to them before you go on.\n\n")
	b.WriteString("**The checks of this project:** when it has no `setup` and `check` for Agenity yet, its ticket about them comes before the first change. Put the two around the commands that the project has already, and change no line of its product code for that.\n\n")
	return b.String()
}

// lies are the files of the repository in which something of it stands.
func (a *Arrival) lies() (all []string) {
	for _, t := range a.Things {
		if at := "`" + t.Lies + "`"; t.Lies != "" && !slices.Contains(all, at) && len(all) < 20 {
			all = append(all, at)
		}
	}
	return all
}

// ─── The way back ────────────────────────────────────────────────

// Out is what is written when somebody takes along what is known here. Open and Closed are the tickets as they are now.
type Out struct {
	Project string
	Rules   map[string]string // the files of rules that the repository has, by their name
	Texts   map[string]string // what was decided, by the name of the file
	Always  []string          // the person's own rules for all projects
	Open    []OutTicket
	Done    []OutTicket
	Stands  []string // what the lead says about where it stands, the newest first
}

// OutTicket is one of them. Decided are the lines in which somebody wrote down what was decided.
type OutTicket struct {
	Number  int
	Title   string
	Decided []string
}

// Files are they, by their name. They are of the kind that comes in: who brings them gets the same things again.
func (o Out) Files(now time.Time) map[string]string {
	all := map[string]string{}
	for name, text := range o.Rules {
		all[name] = text
	}
	for name, text := range o.Texts {
		all[name] = text
	}
	if len(o.Always) > 0 {
		all["rules-for-all-my-projects.md"] = "# Rules for all my projects\n\n- " + strings.Join(o.Always, "\n- ") + "\n"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# Where %s stands, %s\n", o.Project, now.Format("2 January 2006"))
	if len(o.Stands) > 0 {
		b.WriteString("\n## Where the work stands\n\n")
		for _, s := range o.Stands {
			b.WriteString("- " + oneLine(s) + "\n")
		}
	}
	list := func(head, box string, tickets []OutTicket) {
		if len(tickets) == 0 {
			return
		}
		b.WriteString("\n## " + head + "\n\n")
		for _, t := range tickets {
			fmt.Fprintf(&b, "- [%s] %s (#%d)\n", box, oneLine(t.Title), t.Number)
		}
	}
	list("Open", " ", o.Open)
	list("Done", "x", o.Done)
	all["sheet.md"] = b.String()
	var d strings.Builder
	for _, t := range slices.Concat(o.Open, o.Done) {
		for _, line := range t.Decided {
			fmt.Fprintf(&d, "- %s (#%d)\n", oneLine(line), t.Number)
		}
	}
	if d.Len() > 0 {
		all["decided.md"] = "# What was decided in the tickets\n\n## Decided\n\n" + d.String()
	}
	return all
}
