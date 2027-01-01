package board

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/agenity-org/agenity/internal/foryou"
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
	Before  string // what it printed before: with the fault planted, or at the start
	Output  string // what a program printed
	Check   string // the name of the one that holds it from now on
	Picture []byte
	Sign    func(string) string // puts the name of the writer under a text
}

// Judged is what came of it.
type Judged struct {
	Issue    Issue
	Builders []ledger.By
	Note     int64  // the comment that says it
	Unseen   string // what could not be looked up, "" when all was
	Outside  string // the branch that has its change, when it counts by the word of the person and the main branch does not have it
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

// waitsForAnother says whether another ticket would prove this one, and the log knows of none. sees asks the server
// about this one alone, so only a reading of the project can tell.
func (at seen) waitsForAnother() bool {
	return at.is.Built && !ledger.Through(at.log, at.is.Number, builtAt(at.log, at.is.Number)) &&
		slices.ContainsFunc(rulesOf(at.is, at.log), func(r ledger.Rule) bool { return r.Goes })
}

func conflict(words string, about ...any) error {
	return Refusal{http.StatusConflict, fmt.Sprintf(words, about...)}
}

func notHandedIn(n int) error {
	return conflict("Ticket #%d is not handed in yet, so there is nothing to look at. Whoever works at it pushes it and hands it in: agenity.write_ticket with its number and column uat.", n)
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
	if err == nil && l.Passed && !l.By.Person && at.waitsForAnother() { // its merge can be of a moment ago
		if err = s.Read(ctx, repo); err == nil {
			at.is, at.log, err = s.Standing(ctx, repo, at.issue)
		}
	}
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
	if l.Passed && is.Built {
		if did.Outside = s.outside(ctx, repo, log, l.Number); did.Outside != "" && !l.By.Person {
			return Judged{}, notIn(l.Number, did.Outside)
		}
	}
	var err error
	if l.Passed && !l.By.Person {
		if did.Unseen, err = s.looksUp(ctx, b, repo, rulesOf(is, log), log, l); err != nil {
			return Judged{}, err
		}
	}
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

// outside is the branch that has the change of a ticket while the main branch does not have it.
func (s *Scribe) outside(ctx context.Context, repo string, log []ledger.Event, number int) string {
	if s.Outside == nil {
		return ""
	}
	merged := time.Time{}
	for _, e := range log {
		if e.Ticket == number && e.Kind == ledger.WorkBuilt {
			merged = later(merged, e.At)
		}
	}
	return s.Outside(ctx, runtime.RepoAddress(repo), number, merged)
}

// NotIn is the same as it is known at this moment.
func (s *Scribe) NotIn(ctx context.Context, repo string, number int) string {
	return s.outside(ctx, repo, s.standing(repo).events, number)
}

func notIn(number int, branch string) error {
	return conflict("The change of ticket #%d lies on the branch %s, and the main branch does not have it, so what people use does not have it either. Whoever leads merges it, or deletes that branch at the Git server when nobody needs it. Look at it after that.", number, branch)
}

// CountsOutside is what the person reads before they say that such a ticket works.
func CountsOutside(branch string) string {
	return fmt.Sprintf("Its change is not in the main branch yet: it lies on “%s”. If you say that it works, the ticket counts as proven, and the lead is told to take the change in.", branch)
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
	n := l.Number
	switch {
	case ledger.Built(who, l.By):
		return Builder{Refusal{http.StatusForbidden, fmt.Sprintf("You have built ticket #%d, or a part of it, so you cannot prove it: somebody else has to see it work.", n)}, who}
	case len(who) == 0:
		return Refusal{http.StatusForbidden, fmt.Sprintf("Nobody knows who built ticket #%d, so no agent can prove it: it could be the one that built it. Give it to the one that did (agent), or ask the person to look (by: \"operator\").", n)}
	case !l.Passed && !is.Built && !is.Handed:
		return notHandedIn(n)
	case l.Passed && !is.Built && is.Handed:
		return conflict("The pull request of ticket #%d is still open, so what people use does not have it yet. Look at it when it is merged.", n)
	case l.Passed && !is.Built:
		return notHandedIn(n)
	case l.Passed && issue.Proven == "":
		return missing("Ticket #%d does not say when it is proven. That comes first: agenity.write_ticket with proven_when.", n)
	case saysNothing(l.Seen):
		return missing("Say in seen what you did and what you saw: where you were, what you pressed or called, and what came. “It works” says nothing that others could check.")
	case !l.Passed:
		return nil
	}
	since := builtAt(log, n)
	in := fmt.Sprintf("Ticket #%d is in since %s UTC.", n, since.UTC().Format("2 January 15:04"))
	for i, rule := range rulesOf(is, log) {
		why, out := "", strings.TrimSpace(l.Output)
		if i > 0 {
			why = " It had another type when the work began, and whoever builds a ticket does not choose what proves it: so it needs this too."
		}
		switch {
		case rule.Was != "" && (strings.TrimSpace(l.Before) == "" || out == ""), rule.Written && l.Link == "" && out == "", rule.Shows && l.shows() == "":
			return missing("A ticket like #%d needs %s. %s%s", n, rule.Needs(), rule.Says, why)
		case rule.Was != "" && strings.Join(strings.Fields(l.Before), " ") == strings.Join(strings.Fields(out), " "):
			return missing("What you give as before and as output is the same, so it shows nothing. %s%s", rule.Says, why)
		case rule.Moves && (len(numbers(l.Before)) == 0 || slices.Equal(numbers(l.Before), numbers(out))):
			return missing("The number has not moved, or there is none in before and output. %s%s", rule.Says, why)
		case rule.Holds && strings.TrimSpace(l.Check) == "":
			return missing("Name the check that holds it from now on (check): the test or the watch that fails when it comes back. %s%s", rule.Says, why)
		case rule.Goes && !ledger.Through(log, n, since):
			return conflict("%s No other change was merged since then, and no push of one had a green round. %s Look at it again then.%s", in, rule.Says, why)
		case rule.After > 0 && now.Sub(since) < rule.After:
			return conflict("%s %s Look at it again then.%s", in, rule.Says, why)
		}
	}
	return nil
}

// rulesOf are those that a ticket has to keep: that of its type, and that of the one with which the work began.
func rulesOf(is ledger.Ticket, log []ledger.Event) []ledger.Rule {
	rules := []ledger.Rule{ledger.RuleOf(is.Type)}
	if began := ledger.RuleOf(ledger.Began(log, is.Number)); began != rules[0] {
		rules = append(rules, began)
	}
	return rules
}

// numbers are those in a text, as they stand there.
func numbers(text string) []string {
	return strings.FieldsFunc(text, func(r rune) bool { return !unicode.IsDigit(r) })
}

const mostNamed = 20 // tickets of a review that the server is asked for

// looksUp is why a proof does not count although it says all that it has to: something that it names is not there.
// unseen is what nobody could look at.
func (s *Scribe) looksUp(ctx context.Context, b *Board, repo string, rules []ledger.Rule, log []ledger.Event, l Looked) (unseen string, err error) {
	if slices.ContainsFunc(rules, func(r ledger.Rule) bool { return r.Lists }) {
		known, asked := ledger.Tickets(log), map[int]bool{l.Number: true}
		for _, m := range aNumber.FindAllStringSubmatch(l.Seen+"\n"+l.Output, -1) {
			n, _ := strconv.Atoi(m[1])
			if _, is := known[n]; is || asked[n] || len(asked) > mostNamed {
				continue
			}
			asked[n] = true
			if _, err := b.Read(ctx, n); err != nil {
				if no := (Refusal{}); errors.As(err, &no) && no.Status == http.StatusNotFound {
					return "", missing("There is no ticket #%d, so nobody finds what became of that finding. Name those that there are.", n)
				}
				return "", err
			}
		}
	}
	if l.Link != "" || !slices.ContainsFunc(rules, func(r ledger.Rule) bool { return r.Holds }) {
		return "", nil
	}
	name, names := inOneLine(l.Check), checkNames(l.Check)
	if len(names) == 0 {
		return "", missing("“%s” is no name of a check. Say what the test is called in the code, or its file. For a watch elsewhere say link too.", name)
	}
	if s.Librarian == nil || s.Librarian.Memory == nil {
		return fmt.Sprintf("Nobody looked whether there is a check “%s”: this Agenity reads no code.", name), nil
	}
	switch is, err := s.Librarian.Memory.Named(ctx, runtime.RepoAddress(repo), names); {
	case err != nil:
		return fmt.Sprintf("Nobody looked whether there is a check “%s”: the code could not be read.", name), nil
	case !is:
		return "", missing("Nothing in the code of the main branch is called “%s”. Say what the test is called there, or its file. For a watch elsewhere say link too.", name)
	}
	return "", nil
}

// checkNames are the ways in which a check can stand in the code: as it was said, and each part of it that looks like
// a name. A single plain word is none, for it stands everywhere.
func checkNames(check string) (names []string) {
	const quotes = "`'\"“”‘’"
	whole := strings.Trim(inOneLine(check), quotes+" .")
	parts := strings.FieldsFunc(whole, func(r rune) bool { return unicode.IsSpace(r) || strings.ContainsRune(quotes+"/›>#:,;()[]", r) })
	words := 0
	for _, p := range parts {
		p = strings.Trim(p, ".-")
		if !empty[strings.ToLower(p)] {
			words++
		}
		inner := strings.IndexFunc(p, func(r rune) bool { return r == '_' || r == '.' || r == '-' }) > 0
		for i, r := range p {
			inner = inner || i > 0 && unicode.IsUpper(r) && strings.ToUpper(p) != p
		}
		if inner && len(p) > 5 {
			names = append(names, p)
		}
	}
	if len(parts) > 1 && words > 1 && !slices.Contains(names, whole) {
		names = append(names, whole)
	}
	return names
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
	if was := printed(l.Before); was != "" {
		said = append(said, "Before:", was, "Now:")
	}
	if out := printed(l.Output); out != "" {
		said = append(said, out)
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

// printed is what a program said, as it stands in a comment.
func printed(text string) string {
	out := []rune(strings.TrimSpace(lineEnds.Replace(text)))
	if len(out) == 0 {
		return ""
	}
	if text = string(out); len(out) > mostShown {
		text = string(out[:mostShown]) + "\n…"
	}
	fence := "```"
	for strings.Contains(text, fence) {
		fence += "`"
	}
	return fence + "\n" + text + "\n" + fence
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
		return issue, notHandedIn(number)
	case !to.Person && issue.Proven == "":
		return issue, missing("Ticket #%d does not say when it is proven. That comes first: agenity.write_ticket with proven_when.", number)
	case !to.Person && ledger.Built(who, to):
		return issue, Builder{Refusal{http.StatusForbidden, fmt.Sprintf("%s has built ticket #%d, or a part of it, and cannot prove it.", to.Agent, number)}, who}
	case to.Person && by.Agent != runtime.Itself && saysNothing(why): // Agenity says what is known, also when that is little
		return issue, missing("Say in why what only the person can see there, and where they look: they read that and nothing else.")
	}
	if !to.Person || by.Agent != runtime.Itself { // Agenity says it to them, see CountsOutside
		if branch := s.outside(ctx, repo, at.log, number); branch != "" {
			return issue, notIn(number, branch)
		}
	}
	e := ledger.Event{Ticket: number, By: by, Kind: ledger.ProofAsked, Data: ledger.Data{To: to.Agent, ToID: to.ID}}
	if to.Person {
		e.Data.How = ledger.Person
		if e.Data.Note, err = b.once(ctx, issue, sign(theyLook+" "+strings.TrimSpace(why))); err != nil {
			return issue, err
		}
	}
	return issue, s.Says(ctx, repo, e)
}

// AsksThem is the question to the person whether a ticket works, the same whoever asks it. Their answer is its proof, see Verdict.
func AsksThem(repo string, is Issue, why string) foryou.Item {
	return foryou.Item{Text: fmt.Sprintf("Ticket %d, %s: does it work?", is.Number, is.Title), Why: strings.TrimSpace(why), Choices: []string{Works, WorksNot},
		Ticket: is.Number, Repo: runtime.RepoAddress(repo), Proof: true, Shut: is.Closed}
}

// AsksToLook is what an agent reads that is asked to look whether a ticket works, the same whoever asks it.
func AsksToLook(is Issue, why string) string {
	rule := ledger.RuleOf(is.Type)
	text := fmt.Sprintf("Look whether ticket #%d “%s” works. You did not build it, so your word counts.\nProven when: %s\nWhat a ticket like this needs: %s\nUse it where people use it and as they do; reading its code is not enough. Then call agenity.prove with number %d, passed (true or false) and seen (what you did and what you saw). When it does not work, say so: that is worth as much.",
		is.Number, is.Title, is.Proven, rule.Says, is.Number)
	if needs := rule.Needs(); needs != "" {
		text += " When it works, it needs " + needs + "."
	}
	if why = strings.TrimSpace(why); why != "" {
		text += "\n" + why
	}
	return text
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

// Unproven are the tickets that are in, and that nobody was asked to look at. It is what is known at this moment. The server is
// asked only when somebody did something there a moment ago: an agent hands in and ends its step in one breath.
func (s *Scribe) Unproven(repo string) (numbers []int) {
	if s == nil {
		return nil
	}
	k := s.of(runtime.RepoAddress(repo))
	s.mu.Lock()
	soon := !k.wished.IsZero()
	s.mu.Unlock()
	if soon {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		_ = s.Read(ctx, repo) // it says so itself, and what was known counts
		cancel()
	}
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

// ToProve is a ticket that is in, and that nobody has seen work.
type ToProve struct {
	Number int
	Asked  ledger.By // who was asked to look, nobody when it names nobody
	Since  time.Time // when they were asked, zero when nobody was
	Them   bool      // the person was asked since it is in
	In     time.Time // since when it is in
	From   time.Time // before that nobody can say it: a chore is proven after a day. Zero for all that can be said at once
	Agents bool      // an agent can say it, see mayProve. Else only the person can
}

// ToProve are all of them but those that Agenity itself has put there, by their numbers. It asks no server, but the log: whoever has
// asked somebody a moment ago stands there.
func (s *Scribe) ToProve(ctx context.Context, repo string) (all []ToProve) {
	if s == nil {
		return nil
	}
	project := runtime.RepoAddress(repo)
	k := s.of(project)
	_, _ = s.events(ctx, project, k)
	k.book.Lock()
	issues := slices.Collect(maps.Values(k.tickets))
	k.book.Unlock()
	known := s.standing(repo)
	for _, i := range issues {
		is := known.now(i)
		if is.Place() != ledger.Unproven || is.Own {
			continue
		}
		one := ToProve{Number: i.Number, In: builtAt(known.events, i.Number), Agents: len(ledger.Builders(known.events, i.Number)) > 0}
		for _, e := range known.events {
			if e.Ticket == i.Number && e.Kind == ledger.ProofAsked {
				one.Since = later(one.Since, e.At)
				one.Them = one.Them || e.Data.How == ledger.Person && e.At.After(one.In) // the log puts it behind that, also when the clock of the server is ahead
			}
		}
		if is.Asked == "" {
			one.Since = time.Time{}
		} else {
			if one.Asked = (ledger.By{Agent: is.Asked, ID: is.AskedID}); is.Asked == ledger.Person {
				one.Asked = ledger.By{Person: true}
			}
		}
		if one.In.IsZero() { // the server shows it, and the log has not heard it yet
			one.In = i.Updated
		}
		for _, rule := range rulesOf(is, known.events) {
			if rule.After > 0 {
				one.From = later(one.From, one.In.Add(rule.After))
			}
			if rule.Goes && !ledger.Through(known.events, i.Number, one.In) {
				one.From, one.Agents = later(one.From, one.In.Add(24*time.Hour)), false // perhaps no other change comes
			}
		}
		all = append(all, one)
	}
	slices.SortFunc(all, func(a, b ToProve) int { return a.Number - b.Number })
	return all
}

// Builders are those of a ticket, with whoever has it now.
func (s *Scribe) Builders(repo string, number int, holder ledger.By) []ledger.By {
	return builders(s.standing(repo).events, number, holder)
}

// AnotherBetween says whether another ticket was handed in, merged or proven between two moments: then what was said at the one
// can be about that one.
func (s *Scribe) AnotherBetween(repo string, number int, a, b time.Time) bool {
	if a.After(b) {
		a, b = b, a
	}
	known := s.standing(repo)
	return slices.ContainsFunc(known.events, func(e ledger.Event) bool {
		is := known.tickets[e.Ticket]
		return e.Ticket != 0 && e.Ticket != number && !is.Own && e.At.After(a) && e.At.Before(b) && (e.Kind == ledger.WorkSubmitted || e.Kind == ledger.WorkBuilt || e.Kind == ledger.ProofPassed)
	})
}
