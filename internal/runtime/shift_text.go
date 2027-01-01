package runtime

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	guard "github.com/agenity-org/agenity/internal/credential"
)

// What the agents of a shift read. Each word of it is read by a model again and again, so it
// is as short as somebody needs who knows nothing.

// mostNote is one page, in characters.
const mostNote = 3000

// stateIs is what has to be known outside of a head, in a ticket and in a note.
const stateIs = "what is done, what comes next, what was decided and why, what you tried that did not work, and how to check it"

// toldAlone is for whoever writes a note where several people use Agenity.
const toldAlone = "Several people use this Agenity. What one of them has told you alone, as an answer to a question of yours, stands in the note with their name, and in no ticket, commit or file: everybody here reads those. "

// askText tells an agent to hand over. takes is the time that is kept free for it, and with the
// model that a person chose, "" when it is because of the subscription. far: it has a container of its own, and the
// next one gets another.
func askText(lead, far bool, takes time.Duration, with string, several bool) string {
	alone := ""
	if several {
		alone = toldAlone
	}
	minutes := max(int(takes.Minutes()/2), 1)
	why := "The subscription that you work on is nearly used up. An agent on another one "
	if with != "" {
		why = "The person wants this work to go on with " + with + ". A new agent on that "
	}
	if lead {
		return why + "becomes the lead in your place, and it knows nothing of this conversation. " +
			"Start nothing new and give out no more pieces. Write into the tickets what is not in them yet. " +
			fmt.Sprintf("Then, within %d minutes, call `agenity.hand_over` with a note of at most one page: what the person wants now, what was decided with them and why, what waits for an answer, where each piece stands when no ticket says it, and what comes next. ", minutes) + alone +
			"Then end your turn. Until the next one leads, you still answer the person, and it may ask you something."
	}
	where := "in the same folder and on the same branch"
	if far {
		where = "in a new container: your branch and your folder go along as they are then, also what is in no commit, and a program that you have started ends"
	}
	return why + "goes on with your work, " + where + ", and it knows nothing of this conversation. " +
		fmt.Sprintf("When you can finish your piece within %d minutes, finish it and hand it in as always. Else stop at the next good point: commit what you have, also when it is not finished, and write into your ticket with `agenity.write_ticket` %s. ", minutes, stateIs) +
		"Then call `agenity.hand_over` with a note of a few lines: where to begin, and what stands in no ticket and in no commit. " + alone + "Then end your turn, and start nothing new."
}

const (
	pauseText = "The subscription that you work on is nearly used up, and no other one takes over now. Stop at the next good point: commit what you have, write into your ticket where you are, and end your turn. You are told when the subscription is fresh again."
	goOnText  = "Your subscription is fresh again. Go on with your work where you stopped."
	noNote    = "It could not write a note any more. What is certain stands in the ticket, in the commits and in the folder."
	stoodNote = "It did not run when the person gave you its work, so it wrote no note. What is certain stands in the ticket, in the commits and in the folder."
	quietNote = "It ended its turn and wrote no note. What is certain stands in the ticket, in the commits and in the folder."

	beginText     = "Your briefing says what you go on with. Begin with it now."
	beginLeadText = "You take over the lead of this work. Your briefing says how. Begin with it now."
	staysText     = "The change does not happen, and you stay. Go on with your work where you stopped."
	stillText     = "Agenity was started again. Go on where you stopped."
)

// tellToBegin types the first word into an agent that goes on with the work of another one:
// nobody else tells it that something is open. It is typed after each start until it works.
func (r *Runtime) tellToBegin(d *desired, info *SessionInfo) {
	r.saying.Lock()
	r.mu.Lock()
	if d.took == nil || d.took.Worked || d.took.Anew != nil {
		anew := d.took != nil && !d.took.Worked
		r.mu.Unlock()
		r.saying.Unlock()
		if anew {
			r.tellsPage(d, info)
		}
		return
	}
	t, on, asRole := *d.took, d.runsOnto(), d.chosen == nil
	tells := t.Back != nil && !t.Told && t.Moved == nil
	r.mu.Unlock()
	if tells { // before its own first sentence, and once also when it is started again
		r.tellPerson(d, r.begun(on, t.Back.Program, t.Wrote, asRole))
		r.mu.Lock()
		if d.took != nil && d.took.Back != nil {
			d.took.Told = true
			_ = r.saveLocked(d)
		}
		r.mu.Unlock()
	}
	r.saying.Unlock()
	text := ""
	switch {
	case t.Moved != nil:
		text = t.Moved.begins(t.Begin, r.cameSince(info.Name, t.Since, ""))
	case t.Again:
		text = againBegins + r.cameSince(info.Name, t.Since, "")
	case t.From == "":
		first := beginText
		if t.Told && info.Resumed { // it knows its work, and is not to say its first sentence again
			first = stillText
		}
		if text = r.cameSince(info.Name, t.Since, ""); text != "" || t.Begin {
			text = first + text
		}
	case info.Resumed:
		text = stillText
	default:
		text = beginLeadText
	}
	if text != "" {
		r.typeTo(info.ID, text)
	}
}

// inQuotes is text of somebody else in a briefing. No password goes on with it.
func inQuotes(text string) string {
	return "> " + strings.ReplaceAll(strings.TrimSpace(guard.Without(text)), "\n", "\n> ") + "\n\n"
}

func ticketsText(all []Ticket) string {
	var numbers []string
	for _, t := range all {
		numbers = append(numbers, fmt.Sprintf("#%d", t.Number))
	}
	return strings.Join(numbers, ", ")
}

const lookBackText = "Its conversation is not yours. When something is missing that you cannot find elsewhere, look for it there with `agenity.look_back` and a few words.\n\n"

// helperText is what the briefing of a helper says that goes on with the work of another one.
func (r *Runtime) helperText(n *desired) string {
	if n.took.Moved != nil {
		return n.moveText()
	}
	first := "Read `git status` and `git log`: they show what is there."
	if len(n.tickets) > 0 {
		first = "Read your ticket " + ticketsText(n.tickets) + " with `agenity.ticket`, then `git status` and `git log`."
	}
	at, are := "in this folder", "are as it left them"
	if n.spec.Where != "" {
		at, are = "in another container", "came along as it left them, also what is in no commit"
	}
	why, says := fmt.Sprintf("worked %s, on the subscription %s. That one is nearly used up, so you go on. ", at, n.took.On), ""
	if n.took.Back != nil {
		why, says = "worked "+at+". The person gave its work to you. ", tellFirst
	}
	return "## You go on with the work of another agent\n\n" +
		"Another agent had your name until now and " + why + "The folder, the branch and the ticket " + are + ". " +
		first + " Do not do again what is done." + says + " This is its note:\n\n" + inQuotes(n.took.Note) + lookBackText
}

// tellFirst is for an agent that a person chose: they want to see that it knows the work.
const tellFirst = " Then tell the person with `agenity.send_to_session`, the name `operator` and the kind `finished`, in one or two short sentences, what is done and what is next. After that go on; when nothing is open, wait."

// againText is what the briefing says of an agent that goes on with its own work, because the one
// after it did not start.
func againText(with, why, note string) string {
	return "## You go on with your own work\n\n" +
		fmt.Sprintf("The person wanted %s to go on in your place, but that did not start: %s. Nothing has changed meanwhile, so go on where you stopped. The note that you left, or what Agenity wrote in its place:\n\n", with, why) + inQuotes(note)
}

const againBegins = "The one that was to go on in your place did not start, so you stay. Go on with your work where you stopped."

// leadText is what the briefing of the next lead says. The caller holds mu.
func (r *Runtime) leadText(n, old *desired) string {
	var b strings.Builder
	name := old.spec.Name
	byPerson := old.shift != nil && old.shift.To != nil
	b.WriteString(leadHead)
	if byPerson {
		fmt.Fprintf(&b, "`%s` leads this work, and the person wants you to lead it.", name)
	} else {
		fmt.Fprintf(&b, "`%s` leads this work, on the subscription %s, which is nearly used up.", name, n.took.On)
	}
	b.WriteString(" You become the lead in its place and get its name. What counts is in the tickets, in the plan and in its note.\n\n")
	b.WriteString("1. Read the open tickets with `agenity.tickets`, and those that the note names. Where there are none, read `.agenity/state.md` in your folder.\n")
	fmt.Fprintf(&b, "2. What is still open, ask `%s` with `agenity.send_to_session`. It answers as long as it can.\n", name)
	b.WriteString("3. Call `agenity.take_over`. From then on you are the lead. Before that you start nobody, tell the person nothing and change no ticket.\n")
	if byPerson {
		b.WriteString("4. The person goes on in the same conversation. Tell them there first, in one or two short sentences, what is done and what is next. Then answer what is open, look after the helpers, and go on.\n\n")
	} else {
		b.WriteString("4. The person goes on in the same conversation, which says already that a new lead goes on. So do not introduce yourself. Answer what is open, look after the helpers, and go on.\n\n")
	}
	b.WriteString(r.leadStands(old))
	b.WriteString("Its note:\n\n" + inQuotes(n.took.Note) + lookBackText)
	return b.String()
}

const leadHead = "## You take over the lead\n\n"

// leadStands is the plan of a lead and who works for it, for the next one. The caller holds mu.
func (r *Runtime) leadStands(old *desired) string {
	var b strings.Builder
	if p := old.plan.holds(); p != nil {
		fmt.Fprintf(&b, "This plan holds, for you too: %s\n", strings.TrimSpace(guard.Without(p.How)))
		for _, a := range p.Agents {
			fmt.Fprintf(&b, "- %s: `%s` %s", a.Does, a.Program, a.Model)
			if len(a.Skills) > 0 {
				fmt.Fprintf(&b, ", skills %s", strings.Join(a.Skills, ", "))
			}
			b.WriteString("\n")
		}
		fmt.Fprintf(&b, "\nAt most %d helpers work at the same time.", p.Together)
		if p.USD > 0 {
			fmt.Fprintf(&b, " All of it may cost $%.2f, and $%.2f are used.", p.USD, old.spent.USD+old.below.USD)
		}
		b.WriteString("\n\n")
	}
	switch {
	case old.plan == nil:
	case old.plan.State == PlanStopped:
		b.WriteString("The person said no to the last plan. Nobody new starts before you have noted another one with `agenity.propose_plan`.\n\n")
	case old.plan.partly():
		fmt.Fprintf(&b, "`%s` has asked the person for more: %s. Work on without it. When they answer, note it with `agenity.plan_answered`.\n\n", old.spec.Name, old.plan.limits())
	case old.plan.State == PlanWaits:
		fmt.Fprintf(&b, "Another plan waits for the person's answer. It will come to you; note it with `agenity.plan_answered`. The plan: %s\n\n", strings.TrimSpace(guard.Without(old.plan.How)))
	}
	var helpers []string
	for _, d := range r.desired {
		if slices.Contains(d.above(), old.id) {
			one := "`" + d.spec.Name + "`"
			if len(d.tickets) > 0 {
				one += " (" + ticketsText(d.tickets) + ")"
			}
			helpers = append(helpers, one)
		}
	}
	if slices.Sort(helpers); len(helpers) > 0 {
		b.WriteString("The helpers: " + strings.Join(helpers, ", ") + ".\n\n")
	}
	return b.String()
}

// tookOverSince stands behind leadText once the agent leads.
const tookOverSince = "**You have taken over: points 1 to 3 are done, and you are the lead.**\n\n"

// stateText says how to keep the state of the work outside of a head. An agent that belongs to
// nobody's plan has no use for it.
func stateText(spec SpawnSpec) string {
	if spec.Goal == "" && spec.startedBy == "" {
		return ""
	}
	return "## Somebody else must be able to go on at any time\n\n" +
		"An agent on another subscription can take your place, and it knows only what is written down. So after each step that is finished make a commit on the branch of the piece, and bring its ticket up to date: " + stateIs + ". " +
		"Write it for somebody who knows nothing: a few short lines, the names of files and commands, no story. When you are told to hand over, `agenity.hand_over` takes a note of the same kind.\n\n"
}

const (
	mostLookedBack  = 16 << 20 // of each conversation
	mostExcerpts    = 8
	excerptIsAtMost = 400 // characters
)

// LookBack looks for words in the conversations of those whose work an agent goes on with, and
// returns short excerpts, the newest first. The whole of it would cost what the hand-over saves.
func (r *Runtime) LookBack(by Caller, words string) ([]string, error) {
	r.mu.Lock()
	var before []earlier
	if d := r.desired[by.ID]; d != nil && by.ID != "" {
		before = slices.Clone(d.before)
		if d.took != nil && r.desired[d.took.From] != nil { // that one still leads, and can have opened something since
			if err := r.opensLocked(d, r.desired[d.took.From].only); err != nil {
				r.mu.Unlock()
				return nil, err
			}
		}
	}
	r.mu.Unlock()
	look := strings.Fields(strings.ToLower(words))
	if len(before) == 0 {
		return nil, errors.New("nobody worked on this before you")
	} else if len(look) == 0 {
		return nil, errors.New("find: name a few words that stand in what you look for")
	}
	var found []string
	for _, e := range before {
		if e.Talk == "" {
			continue
		}
		home := agentHome(e.Home, r.stateDir)
		if r.sharedHome() {
			home = ""
		}
		home = r.claudeHome(&desired{claudeHome: e.ClaudeHome}, home)
		path, err := r.transcript(home, e.Talk, e.Cwd, folder{at: e.At, real: e.Real})
		if err != nil || path == "" {
			continue
		}
		text, err := r.readEnd(path, mostLookedBack)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			return nil, err
		}
		lines := strings.Split(string(text), "\n")
		for i := len(lines) - 1; i >= 0; i-- {
			who, said := spoken(lines[i])
			if part := excerpt(guard.Without(said), look); part != "" {
				if found = append(found, who+": "+part); len(found) == mostExcerpts {
					return found, nil
				}
			}
		}
	}
	return found, nil
}

// spoken is the text of one line of a conversation, without what tools were given and gave.
func spoken(line string) (who, said string) {
	var one struct {
		Type    string `json:"type"`
		Message struct {
			Content json.RawMessage `json:"content"`
		} `json:"message"`
	}
	if json.Unmarshal([]byte(line), &one) != nil || one.Type != "user" && one.Type != "assistant" {
		return "", ""
	}
	who = "it said"
	if one.Type == "user" {
		who = "it was told"
	}
	if json.Unmarshal(one.Message.Content, &said) == nil {
		return who, said
	}
	var parts []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	_ = json.Unmarshal(one.Message.Content, &parts)
	for _, part := range parts {
		if part.Type == "text" {
			said += part.Text + "\n"
		}
	}
	return who, said
}

// excerpt is the part of text around the first word, "" when not all words are in it.
func excerpt(text string, words []string) string {
	text = strings.Join(strings.Fields(text), " ")
	low := strings.ToLower(text)
	for _, word := range words {
		if !strings.Contains(low, word) {
			return ""
		}
	}
	if utf8.RuneCountInString(text) <= excerptIsAtMost {
		return text
	}
	at := utf8.RuneCountInString(low[:strings.Index(low, words[0])])
	all := []rune(text)
	from := max(min(at-excerptIsAtMost/4, len(all)-excerptIsAtMost), 0)
	return "..." + string(all[from:min(from+excerptIsAtMost, len(all))]) + "..."
}
