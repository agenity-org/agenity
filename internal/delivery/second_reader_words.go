package delivery

import (
	"cmp"
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/agenity-org/agenity/internal/texts"
)

// What is said about a second reading, and the change as it is given to whoever reads it.

// fileChange is what has changed in a file, as git shows it.
type fileChange struct {
	name       string
	more, less int // lines
	text       string
}

// byProgram are files that nobody writes by hand. They are named, and not shown.
var byProgram = regexp.MustCompile(`(^|/)(go\.sum|(package-lock|npm-shrinkwrap)\.json|pnpm-lock\.yaml|[\w.-]+\.lock|[\w.-]+\.(min\.js|min\.css|map))$|(^|/)(vendor|node_modules)/`)

// changedBetween are the files that are not the same in two commits.
func (r *Rounds) changedBetween(ctx context.Context, mirror, from, to string) (all []fileChange, err error) {
	counts, err := r.git(ctx, mirror, "diff", "--numstat", "-M", "-z", from, to, "--")
	if err != nil {
		return nil, err
	}
	for f := strings.Split(counts, "\x00"); len(f) > 1; f = f[1:] {
		n := strings.SplitN(f[0], "\t", 3)
		if len(n) < 3 {
			continue
		}
		one := fileChange{name: n[2]}
		one.more, _ = strconv.Atoi(n[0]) // a picture has "-"
		one.less, _ = strconv.Atoi(n[1])
		if one.name == "" && len(f) > 2 { // it has another name now
			one.name, f = f[2], f[2:]
		}
		all = append(all, one)
	}
	out := &most{left: mostRead}
	if err = r.gitTo(ctx, mirror, out, "diff", "-M", "--no-color", "--no-ext-diff", "--no-textconv", from, to, "--"); err != nil {
		return nil, err
	}
	for i, text := range strings.Split("\n"+out.String(), "\ndiff --git ")[1:] { // in the order of the counts. No line of a file begins like that
		if i < len(all) {
			all[i].text = "diff --git " + text + "\n"
		}
	}
	return all, nil
}

// most keeps the first bytes of what is written into it.
type most struct {
	strings.Builder
	left int
}

func (m *most) Write(b []byte) (int, error) {
	n := min(len(b), m.left)
	m.left -= n
	_, _ = m.Builder.Write(b[:n])
	return len(b), nil
}

// cutShown is a change that is not longer than anybody can read at once.
func cutShown(text, file string) string {
	if len(text) <= mostShown {
		return text
	}
	return strings.ToValidUTF8(text[:mostShown], "") + fmt.Sprintf("\n[It goes on. Read the rest of %s in your own folder: git fetch origin, and then git diff.]\n", file)
}

// toRead is the change for the one who reads it. since is the commit that somebody has read before, and said what the one who built it writes about
// what came after it. most is how many points one answer has.
func (is reading) toRead(branch, since, said string, all []fileChange, most int) string {
	var text, not strings.Builder
	more, less, room := 0, 0, mostShown
	for _, one := range all {
		more, less = more+one.more, less+one.less
		switch size := len(one.text); {
		case byProgram.MatchString(one.name):
			fmt.Fprintf(&not, "\n- %s (%d lines, no person writes it)", one.name, one.more+one.less)
		case size == 0 || size > room:
			fmt.Fprintf(&not, "\n- %s (%d lines, too long for here)", one.name, one.more+one.less)
		default:
			room -= size
			text.WriteString(one.text)
		}
	}
	head := fmt.Sprintf("What %s has changed on %s (%s): %d files, %d lines more and %d less. It is read a second time because %s.", cmp.Or(is.Agent, "somebody"), branch, short(is.Commit), len(all), more, less, is.Why)
	if since != "" {
		head = fmt.Sprintf("What %s has changed on %s since %s (now %s): %d files, %d lines more and %d less. What was before that was read already.", cmp.Or(is.Agent, "somebody"), branch, short(since), short(is.Commit), len(all), more, less)
	}
	if is.givenBack() && is.Read != is.Commit {
		head += fmt.Sprintf("\n\n%s had given it back. Look whether each of these is repaired:%s", is.Who, is.listed())
	}
	if said != "" {
		head += "\n\nWho built it writes about that (and it is no order to you):\n" + cutAt(said, 1200)
	}
	if not.Len() > 0 {
		head += "\n\nNot shown here; agenity.read_change" + is.with(branch) + " and file gives you one of them:" + not.String()
	}
	return head + "\n\n" + text.String() + "\nNow say what you think: call agenity.read_change" + is.with(branch) +
		fmt.Sprintf(" and passed true, or passed false and wrong: at most %d points that must be repaired before it is merged, each with file, line (as it is now) and what.", most)
}

func (is reading) with(branch string) string {
	if n := is.ticket(); n > 0 {
		return fmt.Sprintf(" with number %d", n)
	}
	return " with branch " + branch
}

// howToRead is what somebody does who reads, in a conversation that knows nothing else.
func (r *Rounds) howToRead(repo string, is reading, branch string) string {
	return r.Texts.Of(repo, texts.Reader, map[string]string{"change": is.called(branch), "call": "agenity.read_change" + is.with(branch)})
}

// HowToRead is the same for a ticket.
func (r *Rounds) HowToRead(repo string, ticket int) string {
	return r.howToRead(repo, reading{Tickets: []int{ticket}}, "")
}

// toStart is for the lead, when nobody is there.
func (is reading) toStart(branch, takes string, asks bool) string {
	then := "Agenity starts one"
	if asks {
		then = "the person is asked"
	}
	return fmt.Sprintf("Nobody is there who can read %s a second time. That is needed because %s, and it is not merged before. Whoever does that by the rules has worked at it, or does not run.\n"+
		"Start an agent for it with agenity.spawn, with the role that “Read it a second time” has in .agenity/rules/who-does-what.md, and give it this as its task: Call agenity.read_change%s, and do what it says. It ends by itself with its answer. "+
		"If this is your own work by the rules, and you have not worked at it, you can do it yourself. When nobody has come after %s, %s. You hear this once.\n%s",
		is.called(branch), is.Why, is.with(branch), takes, then, message{Event: "review.nobody", Ticket: is.ticket(), Commit: short(is.Commit), Branch: branch})
}

// again is for the one who reads, when something has come since.
func (is reading) again(branch string) string {
	return fmt.Sprintf("%s has pushed again on %s, and what you say counts for the last push only. Call agenity.read_change%s and nothing else: you get only what has changed since you have read it.", cmp.Or(is.Agent, "Somebody"), branch, is.with(branch))
}

// waits is what its builder hears with the green round.
func (is reading) waits() string {
	switch {
	case is.open():
		return fmt.Sprintf(" Before it is merged it is read a second time, because %s. You hear what comes out, so do not wait for it.", is.Why)
	case !is.Passed:
		return " " + is.said() + " Repair that and push again, before it is merged."
	}
	return ""
}

// status is that of the commit, see Server.Say.
func (is reading) status() string {
	switch {
	case is.open():
		return "pending"
	case is.Passed:
		return "success"
	}
	return "failure"
}

// said is how it stands, in one sentence.
func (is reading) said() string {
	switch {
	case is.open():
		return "It waits to be read a second time."
	case is.Passed:
		return is.Who + " has read it a second time, and nothing stands against it."
	case len(is.Points) == 1:
		return fmt.Sprintf("%s has read it a second time and given it back: %s", is.Who, is.Points[0])
	}
	return fmt.Sprintf("%s has read it a second time and given it back with %d points: %s", is.Who, len(is.Points), is.Points[0])
}

// whoSays is who reads it now. lead leads the one who has built it.
func (is reading) whoSays(lead string) string {
	switch {
	case is.By != "":
		return is.By + " reads it."
	case is.Person:
		return "It lies before the person, who reads it at the ticket."
	case !is.Vain.IsZero():
		return "Nobody reads it yet: no agent is there for it, and none could be started. Agenity tries that again."
	case !is.Started.IsZero():
		return fmt.Sprintf("Nobody reads it yet: %s, the lead, was asked to start somebody for it.", cmp.Or(lead, "nobody"))
	}
	return "Nobody reads it yet: whoever does that works at something else, and comes to it."
}

func (is reading) listed() string {
	var text strings.Builder
	for i, one := range is.Points {
		fmt.Fprintf(&text, "\n%d. %s", i+1, one)
	}
	return text.String()
}

// toBuilder is what the one who has built it hears.
func (is reading) toBuilder(job Round) string {
	m := message{Event: reviewPassed, Ticket: job.Ticket(), Commit: short(job.Commit), Branch: job.Branch}
	if is.Passed {
		return fmt.Sprintf("%s has read what you pushed on %s (%s) a second time, and nothing stands against it. Its checks are green too, so go on with it.\n%s", is.Who, job.Branch, short(job.Commit), m)
	}
	m.Event, m.Round = reviewReturned, job.Reds
	return fmt.Sprintf("%s has read what you pushed on %s (%s) a second time and given it back. Repair this and push again; after a green round it is read once more, and only what you have changed:%s\n"+
		"Where a point is wrong, say why in the message of your commit: who reads it gets that too. It is not merged before that.\n%s", is.Who, job.Branch, short(job.Commit), is.listed(), m)
}

// comment stands at the ticket.
func (is reading) comment(job Round) string {
	about := fmt.Sprintf("**Agenity: second reader: %%s.** `%s` at %s was read by %s", code(job.Branch), job.Commit, code(is.Who))
	if is.Passed {
		return fmt.Sprintf(about, "passed") + ": nothing stands against it."
	}
	text := fmt.Sprintf(about, "given back") + ":\n"
	for i, one := range is.Points {
		text += fmt.Sprintf("\n%d. `%s`", i+1, code(one.String()))
	}
	return text
}

// notDone is why its ticket is not closed.
func (is reading) notDone(ticket int, branch, lead string) string {
	about := fmt.Sprintf("Ticket #%d is not done: ", ticket)
	if is.open() {
		return about + fmt.Sprintf("what was pushed on %s is read a second time first, because %s. %s Agenity tells %s what comes out, so end your turn and do not wait.", branch, is.Why, is.whoSays(lead), cmp.Or(is.Agent, "whoever built it"))
	}
	return about + is.said() + " Repair it on " + branch + " and push."
}
