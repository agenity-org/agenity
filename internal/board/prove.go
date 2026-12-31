package board

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/runtime"
)

// How a ticket is proven (docs/adr/0035): somebody who did not build it has seen it work. The
// tool of the agents and the buttons of the person end here, and there is no other way.

// Looked is what somebody says who has looked whether a ticket works.
type Looked struct {
	Number  int
	By      ledger.By
	Holder  ledger.By // who has the ticket, whatever the log knows
	Passed  bool
	Seen    string // what they did, and what they saw
	Link    string // where others can look at it
	Output  string // what a program printed
	Check   string // the name of the one that holds it from now on
	Picture []byte
	Sign    func(string) string // puts the name of the writer under a text
}

// Judged is what came of it.
type Judged struct {
	Issue    Issue
	Builders []ledger.By
	Note     int64 // the comment that says it
}

// Builder is the refusal for the one who built it.
type Builder struct {
	Refusal
	Builders []ledger.By
}

const mostShown = 4000 // characters of what a program printed

// builders are all of a ticket: those of the log, and who has it now.
func builders(log []ledger.Event, number int, holder ledger.By) []ledger.By {
	who := ledger.Builders(log, number)
	if holder.Agent != "" && !ledger.Built(who, holder) {
		who = append(who, holder)
	}
	return who
}

// seen is a ticket as it is at this moment, with what the log says of it.
type seen struct {
	b     *Board
	issue Issue
	is    ledger.Ticket
	log   []ledger.Event
}

// sees reads one ticket, and what the log says of it. The server is asked first what is new there: whatever
// somebody did to it a moment ago counts here. The other tickets of the project have no part in it. Whoever calls it has
// the turn.
func (s *Scribe) sees(ctx context.Context, repo string, number int) (at seen, err error) {
	if at.b, at.issue, err = s.readsOne(ctx, runtime.RepoAddress(repo), number); err != nil {
		return at, err
	}
	at.is, at.log, err = s.Standing(ctx, repo, at.issue)
	if err == nil && at.is.Gone {
		err = Refusal{http.StatusConflict, fmt.Sprintf("Nobody wants ticket #%d any more: it was dropped.", number)}
	}
	return at, err
}

func conflict(words string, about ...any) error {
	return Refusal{http.StatusConflict, fmt.Sprintf(words, about...)}
}

func missing(words string, about ...any) error {
	return Refusal{http.StatusUnprocessableEntity, fmt.Sprintf(words, about...)}
}

// Prove writes down what somebody saw. A ticket that works is proven and closed, and one that does
// not goes back into work.
func (s *Scribe) Prove(ctx context.Context, repo string, l Looked) (Judged, error) {
	ends, err := s.turn(ctx, repo, l.Number)
	if err != nil {
		return Judged{}, err
	}
	defer ends()
	at, err := s.sees(ctx, repo, l.Number)
	if err != nil {
		return Judged{}, err
	}
	did, err := s.proves(ctx, repo, at, l)
	if err == nil {
		s.Look(ctx, repo, l.Number)
	}
	return did, err
}

func (s *Scribe) proves(ctx context.Context, repo string, at seen, l Looked) (Judged, error) {
	b, issue, is, log := at.b, at.issue, at.is, at.log
	who := builders(log, l.Number, l.Holder)
	if l.Link = strings.TrimSpace(l.Link); l.Link != "" && link(l.Link) == "" {
		return Judged{}, missing("“%s” is no address that others can open: it begins with https:// or http://.", l.Link)
	}
	switch {
	case l.Passed && is.Proven && is.Proof != ledger.Closed:
		return Judged{}, conflict("Ticket #%d is proven already.", l.Number)
	case !l.Passed && l.By.Person && strings.TrimSpace(l.Seen) == "":
		return Judged{}, missing("Say in a few words what does not work, so that it can be repaired.")
	case !l.By.Person:
		if err := mayProve(issue, is, log, who, l, time.Now()); err != nil {
			return Judged{}, err
		}
	}

	did := Judged{Issue: issue, Builders: who}
	var err error
	if strings.TrimSpace(l.Seen) != "" || l.shows() != "" { // the person needs no words where it works
		if did.Note, err = b.once(ctx, issue, l.Sign(l.words())); err != nil {
			return did, err
		}
	}
	e := ledger.Event{ID: ledger.NewID(), Ticket: l.Number, By: l.By, Kind: ledger.ProofFailed, Data: ledger.Data{Note: did.Note, Back: is.Proven, Shown: l.shows()}}
	if l.Passed {
		e.Kind, e.Data.Back, e.Data.How = ledger.ProofPassed, false, ledger.Seen
		if l.By.Person {
			e.Data.How = ledger.Person
		}
		err = s.close(ctx, b, repo, issue, l.By)
	} else {
		err = s.back(ctx, b, repo, issue, l)
	}
	if err != nil {
		return did, err
	}
	if len(l.Picture) > 0 {
		if err := s.hang(e.ID, l.Picture); err != nil {
			return did, err
		}
	}
	return did, s.Says(ctx, repo, e)
}

// What the person can choose from when they are asked whether a ticket works.
const (
	Works    = "It works"
	WorksNot = "It does not work"
)

// Verdict reads the answer to that: whether it says so or so, and what they saw when it does not work.
// Other words are for whoever asked, and prove nothing.
func Verdict(answer string) (is, passed bool, seen string) {
	answer = strings.TrimSpace(answer)
	if strings.EqualFold(strings.TrimRight(answer, " .!"), Works) {
		return true, true, ""
	}
	if len(answer) < len(WorksNot) || !strings.EqualFold(answer[:len(WorksNot)], WorksNot) {
		return false, false, ""
	}
	if seen = strings.TrimSpace(strings.TrimLeft(answer[len(WorksNot):], " \n.:,;!")); len(seen) < 4 { // "It does not work yet"
		seen = answer
	}
	return true, false, seen
}

// mayProve is why the word of an agent does not count.
func mayProve(issue Issue, is ledger.Ticket, log []ledger.Event, who []ledger.By, l Looked, now time.Time) error {
	n, rule := l.Number, ledger.RuleOf(is.Type)
	switch {
	case ledger.Built(who, l.By):
		return Builder{Refusal{http.StatusForbidden, fmt.Sprintf("You have built ticket #%d, or a part of it, so you cannot prove it: somebody else has to see it work.", n)}, who}
	case len(who) == 0:
		return Refusal{http.StatusForbidden, fmt.Sprintf("Nobody knows who built ticket #%d, so no agent can prove it: it could be the one that built it. Give it to the one that did (agent), or ask the person to look (by: \"operator\").", n)}
	case !l.Passed && !is.Built && !is.Handed:
		return conflict("Ticket #%d is not handed in yet, so there is nothing to look at.", n)
	case l.Passed && !is.Built && is.Handed:
		return conflict("The pull request of ticket #%d is still open, so what people use does not have it yet. Look at it when it is merged.", n)
	case l.Passed && !is.Built:
		return conflict("Ticket #%d is not handed in yet, so there is nothing to look at.", n)
	case l.Passed && issue.Proven == "":
		return missing("Ticket #%d does not say when it is proven. That comes first: agenity.write_ticket with proven_when.", n)
	case saysNothing(l.Seen):
		return missing("Say in seen what you did and what you saw: where you were, what you pressed or called, and what came. “It works” says nothing that others could check.")
	case !l.Passed:
		return nil
	case rule.Shows && l.shows() == "":
		return missing("A ticket like #%d needs something that others can look at: picture (a file in your folder), link, or output (what the program printed). %s", n, rule.Says)
	case rule.Holds && strings.TrimSpace(l.Check) == "":
		return missing("Name the check that holds it from now on (check): the test or the watch that fails when it comes back. %s", rule.Says)
	case rule.After > 0:
		if since := builtAt(log, n); now.Sub(since) < rule.After {
			return conflict("Ticket #%d is in since %s UTC. %s Look at it again then.", n, since.UTC().Format("2 January 15:04"), rule.Says)
		}
	}
	return nil
}

// builtAt is since when a ticket is in.
func builtAt(log []ledger.Event, number int) (at time.Time) {
	for _, m := range ledger.Marks(log, number) {
		if m.Step == ledger.Merged || m.Step == ledger.Unproven {
			at = m.At
		}
	}
	return at
}

// empty are the words with which somebody says that it works, and nothing else.
var empty = func() map[string]bool {
	all := map[string]bool{}
	for _, w := range strings.Fields("a all and are as been check checked checks confirmed correct correctly done everything expected feature fine good great green has have i is it lgtm looks no now of ok okay passed passes perfectly problem problems properly proven successfully test tested tests that the this ticket verified very well were with work worked working works yes") {
		all[w] = true
	}
	return all
}()

// saysNothing is true for words that would fit to any ticket.
func saysNothing(words string) bool {
	left := 0
	for _, w := range strings.FieldsFunc(strings.ToLower(words), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		if !empty[w] {
			left += 1 + len([]rune(w))/12 // some languages write long words, and few of them
		}
	}
	return left < 4
}

func (l Looked) shows() string {
	switch {
	case len(l.Picture) > 0:
		return ledger.Picture
	case l.Link != "":
		return ledger.Link
	case strings.TrimSpace(l.Output) != "":
		return ledger.Output
	}
	return ""
}

// words is the comment.
func (l Looked) words() string {
	said := []string{itWorks + " " + strings.TrimSpace(l.Seen)}
	if !l.Passed {
		said[0] = itDoesNot + " " + strings.TrimSpace(l.Seen)
	}
	if l.Link != "" {
		said = append(said, l.Link)
	}
	if out := []rune(strings.TrimSpace(lineEnds.Replace(l.Output))); len(out) > 0 {
		text := string(out)
		if len(out) > mostShown {
			text = string(out[:mostShown]) + "\n…"
		}
		fence := "```"
		for strings.Contains(text, fence) {
			fence += "`"
		}
		said = append(said, fence+"\n"+text+"\n"+fence)
	}
	if check := inOneLine(l.Check); check != "" {
		said = append(said, "The check that holds it: "+check)
	}
	if len(l.Picture) > 0 {
		said = append(said, hangsHere)
	}
	for i := range said {
		said[i] = strings.TrimSpace(said[i])
	}
	return strings.Join(said, "\n\n")
}

// once writes a comment, unless it stands there: then somebody does again what broke off.
func (b *Board) once(ctx context.Context, issue Issue, text string) (int64, error) {
	if issue.Comments > 0 {
		all, err := b.Comments(ctx, issue)
		if err != nil {
			return 0, err
		}
		for _, c := range slices.Backward(all) {
			if same := strings.TrimSpace(lineEnds.Replace(c.Text)); same == strings.TrimSpace(text) && time.Since(c.Created) < time.Hour {
				return c.ID, nil
			}
		}
	}
	return b.Comment(ctx, issue.Number, text)
}

// close closes a ticket. The label of its column goes: a ticket that is closed lies in none.
func (s *Scribe) close(ctx context.Context, b *Board, repo string, issue Issue, by ledger.By) error {
	if yes := true; !issue.Closed {
		s.Closes(repo, issue.Number, true, by)
		if err := b.Change(ctx, issue.Number, Change{Closed: &yes}); err != nil {
			return err
		}
	}
	if issue.Column != Columns[0].ID {
		if err := b.Move(ctx, issue.Number, ""); err != nil {
			fmt.Fprintf(os.Stderr, "board: #%d is closed, and its label stays: %v\n", issue.Number, err)
		}
	}
	return nil
}

// back puts a ticket back into work.
func (s *Scribe) back(ctx context.Context, b *Board, repo string, issue Issue, l Looked) error {
	if no := false; issue.Closed {
		s.Closes(repo, issue.Number, false, l.By)
		if err := b.Change(ctx, issue.Number, Change{Closed: &no}); err != nil {
			return err
		}
	}
	if issue.Column == Columns[1].ID {
		return nil
	}
	s.Moves(repo, issue.Number, Columns[1].Label, l.Holder)
	return b.Move(ctx, issue.Number, Columns[1].Label)
}

// AsksForProof notes who is to look whether a ticket works: an agent, or the person with what they
// are to look at. It says what the one who is asked has to know.
func (s *Scribe) AsksForProof(ctx context.Context, repo string, number int, by, to, holder ledger.By, why string, sign func(string) string) (Issue, error) {
	ends, err := s.turn(ctx, repo, number)
	if err != nil {
		return Issue{}, err
	}
	defer ends()
	at, err := s.sees(ctx, repo, number)
	b, issue, is := at.b, at.issue, at.is
	if err != nil {
		return issue, err
	}
	who := builders(at.log, number, holder)
	switch {
	case is.Proven && is.Proof != ledger.Closed:
		return issue, conflict("Ticket #%d is proven already.", number)
	case !is.Built && is.Handed:
		return issue, conflict("The pull request of ticket #%d is still open. Ask when it is merged, and what people use has it.", number)
	case !is.Built:
		return issue, conflict("Ticket #%d is not handed in yet, so there is nothing to look at.", number)
	case !to.Person && issue.Proven == "":
		return issue, missing("Ticket #%d does not say when it is proven. That comes first: agenity.write_ticket with proven_when.", number)
	case !to.Person && ledger.Built(who, to):
		return issue, Builder{Refusal{http.StatusForbidden, fmt.Sprintf("%s has built ticket #%d, or a part of it, and cannot prove it.", to.Agent, number)}, who}
	case to.Person && saysNothing(why):
		return issue, missing("Say in why what only the person can see there, and where they look: they read that and nothing else.")
	}
	e := ledger.Event{Ticket: number, By: by, Kind: ledger.ProofAsked, Data: ledger.Data{To: to.Agent}}
	if to.Person {
		e.Data.How = ledger.Person
		if e.Data.Note, err = b.once(ctx, issue, sign(theyLook+" "+strings.TrimSpace(why))); err != nil {
			return issue, err
		}
	}
	return issue, s.Says(ctx, repo, e)
}

// ─── pictures ────────────────────────────────────────────────────

const picturesIn = "proofs" // in the state folder, each by the ID of its event

func (s *Scribe) hang(id string, picture []byte) error {
	dir := filepath.Join(s.stateDir, picturesIn)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	at := filepath.Join(dir, filepath.Base(id))
	if err := os.WriteFile(at+".new", picture, 0o600); err != nil {
		return err
	}
	return os.Rename(at+".new", at)
}

// Picture is what was seen at a proof of this ticket, by the ID of its event in the log.
func (s *Scribe) Picture(ctx context.Context, repo string, number int, id string) ([]byte, error) {
	if s == nil || id == "" || id != filepath.Base(id) || !filepath.IsLocal(id) {
		return nil, os.ErrNotExist
	}
	project := runtime.RepoAddress(repo)
	log, err := s.events(ctx, project, s.of(project))
	if err != nil {
		return nil, err
	}
	if !slices.ContainsFunc(log, func(e ledger.Event) bool { return e.ID == id && e.Ticket == number }) {
		return nil, os.ErrNotExist
	}
	return os.ReadFile(filepath.Join(s.stateDir, picturesIn, id))
}

// Place is where a ticket stands as it is known at this moment, "" where nobody keeps a log.
func (s *Scribe) Place(repo string, i Issue) string {
	if s == nil {
		return ""
	}
	is := s.standing(repo).now(i)
	return is.Place()
}

// Looks is who is asked to look whether a ticket works, "" for nobody. It is what is known at this moment: no
// server is asked, and it can be a moment behind.
func (s *Scribe) Looks(repo string, number int) string {
	k := s.of(runtime.RepoAddress(repo))
	k.book.Lock()
	issue := k.tickets[number]
	k.book.Unlock()
	is := s.standing(repo).now(issue)
	return is.Looks()
}

// Unproven are the tickets that are in, and that nobody was asked to look at. It is what is known at
// this moment: no server is asked.
func (s *Scribe) Unproven(repo string) (numbers []int) {
	if s == nil {
		return nil
	}
	k := s.of(runtime.RepoAddress(repo))
	k.book.Lock()
	issues := make([]Issue, 0, len(k.tickets))
	for _, i := range k.tickets {
		issues = append(issues, i)
	}
	k.book.Unlock()
	known := s.standing(repo)
	for _, i := range issues {
		if is := known.now(i); is.Place() == ledger.Unproven && is.Asked == "" {
			numbers = append(numbers, i.Number)
		}
	}
	slices.Sort(numbers)
	return numbers
}
