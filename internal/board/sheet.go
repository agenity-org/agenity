package board

import (
	"context"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/runtime"
)

// Sheet is all that there is to say about one ticket: from the log what happened, and from its Git
// server the words. What the server does not say now is missing, and Said says why.
type Sheet struct {
	Repo   string           `json:"repo"`
	Server string           `json:"server"`
	Card   Card             `json:"card"`
	Epic   *Epic            `json:"epic,omitempty"` // that it belongs to
	Epics  []EpicName       `json:"epics"`          // the open ones of the project, by their names: it can be put into each
	Text   string           `json:"text,omitempty"` // without the line below
	Proven string           `json:"proven_when,omitempty"`
	Rule   string           `json:"rule"` // what a ticket of this type needs
	Way    []ledger.Mark    `json:"way"`
	Looked []ledger.Measure `json:"looked,omitempty"` // what its last commit has that is not safe, see ledger.Looked
	Out    *Out             `json:"out,omitempty"`    // the release that has it
	Steps  []string         `json:"steps"`            // that a ticket of this project can go through, in their order
	Hands  []ledger.Hand    `json:"hands"`
	Proofs []Proof          `json:"proofs"` // the newest first
	Asked  *Ask             `json:"asked,omitempty"`
	Counts string           `json:"counts,omitempty"` // what happens when the person says that it works, where that is not all: see CountsOutside
	Poker  *Poker           `json:"poker,omitempty"`  // how it got its size, nil when nobody has voted
	Yours  bool             `json:"yours,omitempty"`  // its size is the word of the person
	Pulls  []Pull           `json:"pulls"`
	Again  *ledger.Anew     `json:"again,omitempty"`    // for the so manieth time it is done, and what that has cost. nil while nobody has begun
	Waited int              `json:"waited,omitempty"`   // so many seconds for other projects, which are no work at it
	Talk   []Remark         `json:"talk"`               // the comments, the oldest first, without those of the proofs and the cards
	Older  int              `json:"older,omitempty"`    // so many older ones are only at the server
	Said   string           `json:"error,omitempty"`    // why the words are not here
	NoPull string           `json:"no_pulls,omitempty"` // why the pull requests are not
}

// Out is a release that has the ticket.
type Out struct {
	How    string    `json:"how"`            // ledger.ByStep or ledger.ByTag
	Run    string    `json:"run,omitempty"`  // of the step, or the name of the tag
	Step   string    `json:"step,omitempty"` // its name, and its place, where somebody still knows them
	Place  string    `json:"place,omitempty"`
	Commit string    `json:"commit,omitempty"`
	At     time.Time `json:"at"`
}

// Proof is what somebody saw who has looked.
type Proof struct {
	ID     string    `json:"id"`
	At     time.Time `json:"at"`
	By     ledger.By `json:"by"`
	Passed bool      `json:"passed"`
	How    string    `json:"how,omitempty"`   // see ledger.Closed
	Shown  string    `json:"shown,omitempty"` // a ledger.Picture is served by its ID
	Words  string    `json:"words,omitempty"`
}

// Ask is who is to look, and why.
type Ask struct {
	To    string    `json:"to"` // see ledger.Ticket.Asked
	By    ledger.By `json:"by"`
	At    time.Time `json:"at"`
	Words string    `json:"words,omitempty"`
}

// Poker is the last vote about a ticket.
type Poker struct {
	At      time.Time `json:"at"`
	Points  int       `json:"points"` // what came out, 0 when it went back
	Cards   []Cast    `json:"cards"`  // the first round before the second one
	Missing []string  `json:"missing,omitempty"`
	Like    int       `json:"like,omitempty"` // it is proven, and in the end it was like one of so many points: see ledger.WasLike
}

// Cast is a card with its reason.
type Cast struct {
	ledger.Card
	Because string `json:"because,omitempty"`
}

// Remark is a comment. Agent wrote it, or else Author, whose account all agents of a project share.
type Remark struct {
	ID     int64     `json:"id"`
	At     time.Time `json:"at"`
	Agent  string    `json:"agent,omitempty"`
	Author string    `json:"author,omitempty"`
	Text   string    `json:"text"`
}

const (
	itWorks    = "**Proven.**"
	itDoesNot  = "**It does not work yet.**"
	theyLook   = "**The person is asked to look.**"
	hangsHere  = "The picture of it is in Agenity."
	mostPulls  = 5 // that the server is asked for: the newest
	mostRemark = 100
)

// Sheet reads one ticket.
func (s *Scribe) Sheet(ctx context.Context, repo string, number int) (Sheet, error) {
	if s == nil {
		return Sheet{}, noLog
	}
	b, err := Open(s.stateDir, repo)
	if err != nil {
		return Sheet{}, err
	}
	project := runtime.RepoAddress(repo)
	k := s.of(project)
	log, err := s.events(ctx, project, k)
	if err != nil {
		return Sheet{}, err
	}

	// The server is asked for everything at once.
	var (
		issue    Issue
		comments []Comment
		unread   error
		asked    sync.WaitGroup
	)
	numbers := pullsOf(log, number)
	pulls, refused := make([]Pull, len(numbers)), make([]error, len(numbers))
	asked.Go(func() {
		if issue, unread = b.Read(ctx, number); unread == nil && issue.Comments > 0 {
			comments, unread = b.Comments(ctx, issue)
		}
	})
	for i, n := range numbers {
		asked.Go(func() { pulls[i], refused[i] = b.Pull(ctx, n) })
	}
	asked.Wait()

	sheet := Sheet{Repo: project, Server: b.Server, Proofs: []Proof{}, Pulls: []Pull{}, Talk: []Remark{}, Hands: []ledger.Hand{}, Way: []ledger.Mark{}}
	if issue.Number == 0 { // what it was when it was read last
		k.book.Lock()
		known, there := k.tickets[number]
		k.book.Unlock()
		if !there {
			return Sheet{}, unread
		}
		issue = known
	}
	if unread != nil {
		sheet.Said = unread.Error()
	}
	is, log, err := s.Standing(ctx, repo, issue)
	if err != nil {
		return Sheet{}, err
	}
	sheet.Card = issue.card(is, s.holders(project)[number].Agent)
	sheet.Epic, sheet.Epics = issue.Epic, k.openEpics()
	sheet.Text, sheet.Proven, sheet.Rule = WithProvenWhen(issue.Text, ""), issue.Proven, ledger.RuleOf(is.Type).Says
	sheet.Way, sheet.Steps = append(sheet.Way, ledger.Marks(log, number)...), ledger.Steps(log)
	sheet.Card.Passed = ledger.Behind(sheet.Way)
	sheet.Looked = ledger.Looked(log, number)
	if e, out := ledger.OutWith(log, number); out {
		sheet.Out = &Out{How: e.Data.How, Run: e.Data.Run, Commit: e.Data.Commit, At: e.At}
	}
	sheet.Hands = append(sheet.Hands, ledger.Hands(log, number)...)
	sheet.Waited = int(ledger.Waited(log, number, time.Now()).Truncate(time.Minute) / time.Second) // the same answer for a minute
	k.book.Lock()
	if state := k.fold(time.Now()); state.Tickets[number].Started {
		again := state.AnewOf(number, time.Now())
		sheet.Again = &again
	}
	k.book.Unlock()
	for i, err := range refused {
		if err != nil {
			sheet.NoPull = err.Error()
			continue
		}
		sheet.Pulls = append(sheet.Pulls, pulls[i])
	}
	sheet.words(is, log, comments)
	if is.Built && (!is.Proven || is.Proof == ledger.Closed) {
		soon, cancel := context.WithTimeout(ctx, 5*time.Second) // a Git server that takes long holds up no page
		if branch := s.outside(soon, repo, log, number); branch != "" {
			sheet.Counts = CountsOutside(branch)
		}
		cancel()
	}
	if sheet.Poker != nil {
		sheet.Poker.Like, _ = ledger.WasLike(log, s.standing(project).tickets, number)
	}
	if sheet.Older = max(0, issue.Comments-len(comments)); unread != nil {
		sheet.Older = 0
	}
	if len(sheet.Talk) > mostRemark {
		sheet.Older += len(sheet.Talk) - mostRemark
		sheet.Talk = sheet.Talk[len(sheet.Talk)-mostRemark:]
	}
	return sheet, nil
}

// words puts the comments to what they belong to. The log names the comment of a proof, so words
// that only look like one are part of the talk.
func (sheet *Sheet) words(is ledger.Ticket, log []ledger.Event, comments []Comment) {
	texts, used := map[int64]string{}, map[int64]bool{0: true}
	for _, c := range comments {
		texts[c.ID] = strings.TrimSpace(Signature.ReplaceAllString(lineEnds.Replace(c.Text), ""))
	}
	take := func(note int64, begins ...string) string {
		text := texts[note]
		used[note] = true
		for _, b := range begins {
			text = strings.TrimSpace(strings.TrimPrefix(text, b))
		}
		return strings.TrimSpace(strings.TrimSuffix(text, hangsHere))
	}
	sheet.Yours = !sheet.Card.Guessed && ledger.PersonSaid(log, sheet.Card.Number) == sheet.Card.Points
	vote := ledger.Votes(log)[sheet.Card.Number]
	if vote.ID != "" {
		because, missing := readsVote(take(vote.Data.Note), vote.Data.Cards)
		sheet.Poker = &Poker{At: vote.At, Points: vote.Data.Points, Missing: missing}
		for i, c := range vote.Data.Cards {
			sheet.Poker.Cards = append(sheet.Poker.Cards, Cast{c, because[i]})
		}
	}
	for _, e := range log {
		switch {
		case e.Ticket != sheet.Card.Number:
		case e.Kind == ledger.ProofFailed, e.Kind == ledger.ProofPassed && e.Data.How != ledger.Closed:
			sheet.Proofs = append(sheet.Proofs, Proof{ID: e.ID, At: e.At, By: e.By, Passed: e.Kind == ledger.ProofPassed, How: e.Data.How, Shown: e.Data.Shown, Words: take(e.Data.Note, itWorks, itDoesNot)})
		case e.Kind == ledger.ProofAsked && is.Looks() != "":
			sheet.Asked = &Ask{To: is.Looks(), By: e.By, At: e.At, Words: take(e.Data.Note, theyLook)}
		}
	}
	slices.SortStableFunc(sheet.Proofs, func(a, b Proof) int { return b.At.Compare(a.At) })
	for _, c := range comments {
		if !used[c.ID] {
			sheet.Talk = append(sheet.Talk, Remark{ID: c.ID, At: c.Created, Agent: WrittenBy(c.Text), Author: c.Author, Text: texts[c.ID]})
		}
	}
}

// pullsOf are the pull requests of a ticket, the newest first.
func pullsOf(log []ledger.Event, number int) (all []int) {
	for _, e := range log {
		if e.Ticket == number && e.Data.Pull > 0 && !slices.Contains(all, e.Data.Pull) {
			all = append(all, e.Data.Pull)
		}
	}
	slices.Sort(all)
	slices.Reverse(all)
	return all[:min(len(all), mostPulls)]
}
