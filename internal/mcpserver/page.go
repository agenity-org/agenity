package mcpserver

import (
	"cmp"
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/agenity-org/agenity/internal/arrive"
	"github.com/agenity-org/agenity/internal/board"
	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/lessons"
	"github.com/agenity-org/agenity/internal/limits"
	"github.com/agenity-org/agenity/internal/memory"
	"github.com/agenity-org/agenity/internal/runtime"
	"github.com/agenity-org/agenity/internal/texts"
)

const (
	frameOfPage   = 300 // characters of a page that its frame needs, see runtime.WorkHooks
	leastOfTicket = 800 // for the text of the ticket, whatever else there is
	mostNeeds     = 8
	mostFiles     = 12
)

// Page is what an agent reads first in a conversation about a ticket (docs/adr/0071): the ticket, what it rests on and how that ended, the files
// that it names, the rules of the project, and what others have learned about such work. back is why it came back. It is "" when nobody can read the
// ticket now.
func (s *Server) Page(ctx context.Context, name string, t runtime.Ticket, back string) string {
	if s.Rounds != nil && s.rt.ReadsNow(name, t) { // it gets the ticket with the change (docs/adr/0085)
		return s.Rounds.HowToRead(t.Repo, t.Number) + "\n"
	}
	writes := s.writesTest(name, t) // and somebody else builds it (docs/adr/0072)
	issue, now := board.Issue{}, false
	if b, err := board.OpenForAgent(s.rt.StateDir(), t.Repo); err == nil {
		if issue, err = b.Read(ctx, t.Number); err != nil {
			fmt.Fprintf(os.Stderr, "mcp: the page about ticket #%d of %s: %v\n", t.Number, t.Repo, err)
		}
		now = err == nil
	}
	if !now {
		known := false
		if issue, known = s.Scribe.TicketOf(t.Repo, t.Number); !known && !writes {
			return ""
		}
	}
	project, all := runtime.RepoAddress(t.Repo), issue.Title+"\n\n"+issue.Text
	var rest strings.Builder // all but the text of the ticket
	part := func(title string, lines []string) {
		if len(lines) > 0 {
			fmt.Fprintf(&rest, "\n## %s\n- %s\n", title, strings.Join(lines, "\n- "))
		}
	}
	if back != "" {
		fmt.Fprintf(&rest, "\n## It came back twice, and this was said\n%s\nFind the cause before you change anything: what was tried until now has not repaired it.\n", back)
	}
	if !writes {
		part("What it needs", s.needs(ctx, t.Repo, issue.Text))
	}
	if s.Memory != nil {
		who := memory.Reader{Project: project}
		part("Files of this project that it names", s.Memory.FilesIn(who, all, mostFiles))
		if rules := s.Memory.Has(who, arrive.RuleFiles...); len(rules) > 0 {
			part("The rules of this project", []string{"They stand in " + strings.Join(rules, " and ") + ". Read what your program has not shown you of them."})
		}
	}
	if s.Lessons != nil && !writes {
		learned, err := s.Lessons.For(ctx, project, lessons.By{By: s.rt.By(name), Ticket: t.Number}, t.Number, all)
		if err != nil {
			fmt.Fprintf(os.Stderr, "mcp: the page about ticket #%d: which lessons fit cannot be read: %v\n", t.Number, err)
		}
		var lines []string
		for _, l := range learned {
			lines = append(lines, fmt.Sprintf("%s (%s)", cut(l.Title, 200), l.ID))
		}
		part("What others have learned here about such work (agenity.fetch gives the whole of one)", lines)
	}
	proven := ""
	if issue.Proven != "" {
		proven = "**Proven when:** " + issue.Proven
	}
	head := fmt.Sprintf("Your ticket is #%d “%s”, and this conversation is about that one alone. ", t.Number, cut(issue.Title, 200)) +
		s.rt.TextAt(t.Repo, texts.Builder, map[string]string{"number": strconv.Itoa(t.Number), "proven": proven}) + "\n"
	if test, _ := s.testOf(t); test.Red() {
		head += "\n" + test.ForBuilder(t.Number) + "\n"
	}
	if writes {
		head = s.testPage(t, issue)
	}
	text := strings.TrimSpace(board.Signature.ReplaceAllString(board.WithProvenWhen(issue.Text, ""), ""))
	after := ""
	if !now {
		after = "What it says cannot be read now. Read it with `agenity.ticket` before you begin.\n"
	} else if issue.Comments > 0 {
		after = fmt.Sprintf("It has %d comments, and `agenity.ticket` shows the newest.\n", issue.Comments)
	}
	most := s.rt.LimitAt(t.Repo, limits.FirstPage) - frameOfPage
	if room := max(most-utf8.RuneCountInString(head+after+rest.String())-len(fromOthers)-60, leastOfTicket); text != "" {
		if short := quoted(text); utf8.RuneCountInString(short) > room {
			text = string([]rune(text)[:room*9/10]) + " …"
			after = "That is not all of it. `agenity.ticket` has the rest, and its comments.\n"
		}
		head += "\n## What it says\n" + quoted(text) + "\n" + fromOthers + "\n"
	}
	return head + after + rest.String()
}

// quoted marks each line as one of somebody else.
func quoted(text string) string {
	return "> " + strings.ReplaceAll(text, "\n", "\n> ")
}

// needs are the tickets for which the work at a text had to wait, and how each of them ended, as the log knows it.
func (s *Server) needs(ctx context.Context, repo, text string) (lines []string) {
	numbers := board.Needed(text)
	if len(numbers) == 0 {
		return nil
	}
	stands := s.Scribe.Stands(ctx, repo)
	for _, n := range numbers[:min(len(numbers), mostNeeds)] {
		line := fmt.Sprintf("#%d", n)
		if title := s.Scribe.TitleOf(repo, n); title != "" {
			line += " “" + cut(title, 120) + "”"
		}
		t := stands[n]
		ended := map[string]string{
			ledger.Proven: "it is in, and somebody has seen it work", ledger.Unproven: "it is in, and nobody has seen it work yet", ledger.InReview: "handed in, and not in yet",
			ledger.InWork: "still in work", ledger.Parked: "set aside",
		}[t.Place()]
		if t.Gone {
			ended = "dropped"
		}
		line += ": " + cmp.Or(ended, "nobody has begun with it")
		if t.Who != "" {
			line += " (" + t.Who + ")"
		}
		lines = append(lines, line)
	}
	return lines
}
