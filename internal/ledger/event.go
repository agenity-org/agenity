// Package ledger is the one log of what happened to the work of a project, with its times. Every
// chart, price and date is counted from it, and from nothing else (docs/adr/0032).
//
// Events are only added. A correction is a new event. No money, no account, no name of a person
// and no text that somebody wrote stands in one: all of that stays where it is.
package ledger

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/agenity-org/agenity/internal/limits"
)

// Event is one thing that happened.
type Event struct {
	ID      string    `json:"id"`      // the same event has the same one, whoever tells it; see ServerID
	At      time.Time `json:"at"`      // when it happened
	Learned time.Time `json:"learned"` // when this Agenity came to know it
	By      By        `json:"by"`
	Project string    `json:"project"` // the address of its repository, as runtime.RepoAddress gives it
	Ticket  int       `json:"ticket,omitempty"`
	Kind    Kind      `json:"kind"`
	Data    Data      `json:"data"`
	From    string    `json:"from"` // who told it: Own, or the kind of the Git server
}

// Own is where the events come from that Agenity saw itself.
const Own = "agenity"

// By is who did it. All of it is empty when nobody knows.
type By struct {
	Agent  string `json:"agent,omitempty"`
	ID     string `json:"id,omitempty"` // of that agent, which stays when it gets another name
	Model  string `json:"model,omitempty"`
	Role   string `json:"role,omitempty"`   // because of which it runs on that model, by its ID: a person has chosen it for the role
	Person bool   `json:"person,omitempty"` // and not which one
}

// Kind says what happened.
type Kind string

const (
	TicketCreated  Kind = "ticket.created"  // Type, Cause, CausedBy
	TicketSized    Kind = "ticket.sized"    // Points, Was, How, Why
	TicketVoted    Kind = "ticket.voted"    // Cards, Points (0 when it goes back), Note, Sum
	TicketTyped    Kind = "ticket.typed"    // Type, WasType
	TicketSplit    Kind = "ticket.split"    // Into. They are created with the cause Split
	TicketParked   Kind = "ticket.parked"   // Back when it is taken up again
	TicketDropped  Kind = "ticket.dropped"  // Why
	TicketReopened Kind = "ticket.reopened" //
	TicketReady    Kind = "ticket.ready"    // its text says when it is proven. Back when it does not any more
	TicketNeeds    Kind = "ticket.needs"    // its text says what has to be there before the work can begin, or that nothing has. Back when it does not any more
	TicketOwn      Kind = "ticket.own"      // Agenity itself has put it there: nobody asked for it, and it counts apart
	TicketWaits    Kind = "ticket.waits"    // Project. Back when it waits for that one no more (docs/adr/0054)

	WorkStarted    Kind = "work.started"
	WorkHandedOver Kind = "work.handed_over" // To, ToID, ToModel, Why. A lead can have no ticket, and nobody can have had it
	WorkAnew       Kind = "work.anew"        // Why: Next or Back, WasTalk and Talk, and what the agent has used in WasTalk; How: Stays when it went on in that one (docs/adr/0071)
	WorkLaidDown   Kind = "work.laid_down"   // How: which label it has lost, or Back
	WorkSubmitted  Kind = "work.submitted"   // Pull; or How: Uat or Completed, the label that it got
	WorkBuilt      Kind = "work.built"       // Pull. It is merged

	ReviewPassed   Kind = "review.passed"
	ReviewReturned Kind = "review.returned"
	WorkTraced     Kind = "work.traced" // CausedBy: the repair of this ticket is in, and it changes what that one had built a few days before. 0 when there is none (docs/adr/0081)

	RoundGreen Kind = "round.green" // Commit. A push passed its round of checks. It can belong to no ticket. Why: see Walked
	RoundRed   Kind = "round.red"   // Commit, How: the step that failed. Why: see Walked

	StepAsked      Kind = "step.asked"    // Run. A step with a key, see docs/adr/0059
	StepAnswered   Kind = "step.answered" // Run, How: yes, itself or no
	StepBegan      Kind = "step.began"    // Run
	StepOver       Kind = "step.over"     // Run, How: done, failed, stopped, unknown or past
	DeployDone     Kind = "deploy.done"   // Tickets, Commit, How: ByStep with its Run, or ByTag. See docs/adr/0082
	DeployFailed   Kind = "deploy.failed"
	DeployRestored Kind = "deploy.restored" // Tickets, Run. What was released with them was taken back
	ProofsBegan    Kind = "proofs.began"    // from here on closing a ticket does not prove it (docs/adr/0035)
	ProofAsked     Kind = "proof.asked"     // To, or How: Person
	ProofPassed    Kind = "proof.passed"    // How, see Closed; Note
	ProofFailed    Kind = "proof.failed"    // Note; Back when it was proven until then

	FlowChosen     Kind = "flow.chosen"     // Hours and Zone, or Back when the person wants no sprints
	SprintOpened   Kind = "sprint.opened"   // Until, Hours, Zone, Tickets, Goal. At is an hour of the clock, or when the work began
	SprintPromised Kind = "sprint.promised" // Of, and the Tickets and the Goal that whoever leads has chosen
	SprintClosed   Kind = "sprint.closed"   // Of
	SprintReviewed Kind = "sprint.reviewed" // Of, and in Tickets the one for what is done in another way from now on

	EpicDone Kind = "epic.done" // Nr, the number of the epic at the Git server, and Tickets: each of them is proven (docs/adr/0067)

	TokensUsed   Kind = "tokens"        // Activity, Calls, In, Cached, Out; Account
	TicketCostly Kind = "tokens.costly" // Nr, the number of the ticket, and Times: it has used so many times what is usual. To is who has heard it, ToLead or ToPerson. It changes nothing at the ticket (docs/adr/0070)
	FilesRead    Kind = "files.read"    // Tries: so often an agent read a file whole, and Times: so often it had done that too often before (docs/adr/0081)
	BoxUsed      Kind = "box.used"      // Tries, Seconds, How: TryPassed or TryRed, the last one. So long boxes worked for an agent, away from it (docs/adr/0052)
	LimitReached Kind = "limit.reached" // Until
	LimitReset   Kind = "limit.reset"

	Measured    Kind = "measured"     // Measure. A commit was measured after its round of checks, by a program
	ScoresRuled Kind = "scores.ruled" // Version. From here on the scores are made by these rules, see scores.go
)

// kinds are all of them, true for those that are about one ticket.
var kinds = map[Kind]bool{
	TicketCreated: true, TicketSized: true, TicketVoted: true, TicketTyped: true, TicketSplit: true, TicketParked: true, TicketDropped: true, TicketReopened: true, TicketReady: true, TicketNeeds: true, TicketOwn: true, TicketWaits: true,
	WorkStarted: true, WorkHandedOver: false, WorkAnew: true, WorkLaidDown: true, WorkSubmitted: true, WorkBuilt: true, ReviewPassed: true, ReviewReturned: true, WorkTraced: true, RoundGreen: false, RoundRed: false,
	StepAsked: false, StepAnswered: false, StepBegan: false, StepOver: false,
	DeployDone: false, DeployFailed: false, DeployRestored: false, ProofsBegan: false, ProofAsked: true, ProofPassed: true, ProofFailed: true,
	FlowChosen: false, SprintOpened: false, SprintPromised: false, SprintClosed: false, SprintReviewed: false, EpicDone: false,
	TokensUsed: false, TicketCostly: false, FilesRead: false, BoxUsed: false, LimitReached: false, LimitReset: false, Measured: false, ScoresRuled: false,
}

// Data is what belongs to a kind. Words are single ones out of small sets: see Check.
type Data struct {
	Type     string `json:"type,omitempty"` // see Colour
	WasType  string `json:"was_type,omitempty"`
	Cause    string `json:"cause,omitempty"` // Plan, Found, Wish or Split; Fold knows what it is without one
	CausedBy int    `json:"caused_by,omitempty"`
	Into     []int  `json:"into,omitempty"`
	Back     bool   `json:"back,omitempty"`

	Points int    `json:"points,omitempty"` // 0 takes the size Was away
	Was    int    `json:"was,omitempty"`
	How    string `json:"how,omitempty"`
	Why    string `json:"why,omitempty"`
	Cards  []Card `json:"cards,omitempty"` // of poker, see poker.go
	Sum    string `json:"sum,omitempty"`   // of the text of the ticket that was voted on

	To      string `json:"to,omitempty"` // the name of an agent
	ToID    string `json:"to_id,omitempty"`
	ToModel string `json:"to_model,omitempty"`
	Project string `json:"project,omitempty"` // the name of another project, for which it waits
	Pull    int    `json:"pull,omitempty"`    // the number of a pull request
	Tickets []int  `json:"tickets,omitempty"`

	Hours int       `json:"hours,omitempty"` // one of limits.SprintLengths
	Zone  string    `json:"zone,omitempty"`
	Goal  int       `json:"goal,omitempty"` // one of Tickets
	Of    time.Time `json:"of,omitzero"`    // which sprint: when it began

	Activity string    `json:"activity,omitempty"`
	Calls    int64     `json:"calls,omitempty"`
	In       int64     `json:"in,omitempty"` // with Cached
	Cached   int64     `json:"cached,omitempty"`
	Out      int64     `json:"out,omitempty"`
	Until    time.Time `json:"until,omitzero"`
	Tries    int       `json:"tries,omitempty"`
	Times    int       `json:"times,omitempty"` // as much as usual
	Seconds  int64     `json:"seconds,omitempty"`
	// Account is the subscription that gave these tokens, by the ID that it has in this Agenity: a number that Agenity has drawn, and
	// no address and no name. What a person reads for it is looked up when they may see it (docs/adr/0066).
	Account string `json:"account,omitempty"`
	WasTalk string `json:"was_talk,omitempty"` // the conversation of an agent before, by its ID
	Talk    string `json:"talk,omitempty"`     // and the one that it has now

	Run       string `json:"run,omitempty"`       // the number of a run, or of one that a proof points to
	Shown     string `json:"shown,omitempty"`     // Picture, Link or Output: what others can look at
	Note      int64  `json:"note,omitempty"`      // the comment at the ticket that says it in words
	Nr        int64  `json:"nr,omitempty"`        // its number at the Git server, which counts them as they come
	Estimated bool   `json:"estimated,omitempty"` // the server has no history of it: this is what was found

	Commit  string   `json:"commit,omitempty"`  // in full
	Measure *Measure `json:"measure,omitempty"` // see measure.go
	Version int      `json:"version,omitempty"` // of Rules
}

// How something was released: a step with a key did it (docs/adr/0059), or somebody has put a tag on a commit.
const (
	ByStep = "step"
	ByTag  = "tag"
)

// How the last try of an agent went, in a box of its own (docs/adr/0052).
const (
	TryPassed = "passed"
	TryRed    = "failed"
)

// Walked is Why of a round in which the running program was used as its user does: the step "walk" of the project has run.
const Walked = "walked"

// How a proof passed.
const (
	Seen   = "seen"   // by an agent that did not build it
	Person = "person" // by the person
	Checks = "check"  // by a program
	Closed = "closed" // by nobody: the ticket was closed. That counts until ProofsBegan, see apply
)

// What a proof shows.
const (
	Picture = "picture" // it is in Agenity, by the ID of the event
	Link    = "link"
	Output  = "output"
)

// Automated is How a ticket came that is Agenity's own because an automation has made it, of this Agenity or of another one
// that works on the same project.
const Automated = "automation"

// The labels of a column as the log names them, and Back for a card that somebody has put back.
const (
	Uat       = "uat"       // whoever built it says that it is ready to be looked at
	Completed = "completed" // it is in
	Back      = "back"
)

// Asked is Why a size changes after the work has begun: what was asked for is another thing now.
// That it was more work than somebody thought is no reason (docs/adr/0032).
const Asked = "asked"

// Why the work of an agent goes on in a new conversation: it got its next ticket, or this one came back to it (Back). And How,
// when that could not be.
const (
	Next  = "next"
	Stays = "stays"
)

// Why the work of an agent goes on with another one.
const (
	Limit  = "limit"  // its subscription is used up
	Chosen = "chosen" // the person wanted another model
	Given  = "given"  // the lead gave the ticket to another one
)

// What an agent uses its tokens for.
const (
	Build    = "build"
	Rework   = "rework" // of what was handed in or closed before
	Review   = "review"
	Proving  = "proof"
	Poker    = "poker"
	Planning = "planning" // that, and all that belongs to no ticket
)

var activities = []string{Build, Rework, Review, Proving, Poker, Planning}

// MostPoints is the biggest size.
const MostPoints = 100

var (
	aWord     = regexp.MustCompile(`^[a-z_]{0,30}$`)
	anAccount = regexp.MustCompile(`^([a-z]{1,20}:)?[A-Za-z0-9_-]{0,64}$`) // "installation:" stands before one that the installation brings
)

// IsAccount says whether the log takes this as the ID of a subscription.
func IsAccount(id string) bool { return anAccount.MatchString(id) }

// Check says in a sentence why the log does not take an event, nil when it does.
func Check(e Event) error {
	about, known := kinds[e.Kind]
	d := e.Data
	switch {
	case !known:
		return fmt.Errorf("the log knows no event of the kind %q", e.Kind)
	case about && e.Ticket < 1:
		return fmt.Errorf("an event of the kind %q is about a ticket, and this one names none", e.Kind)
	case e.Ticket < 0:
		return fmt.Errorf("%d is no number of a ticket", e.Ticket)
	case e.ID == "", e.Project == "", e.From == "":
		return errors.New("an event needs an id, a project, and who told it")
	case e.At.IsZero():
		return errors.New("an event needs the time at which it happened")
	case d.Points < 0 || d.Points > MostPoints || d.Was < 0:
		return fmt.Errorf("a ticket has from 1 to %d points, or 0 when its size is taken away, and not %d", MostPoints, d.Points)
	case d.Type != "" && Colour(d.Type) == "":
		return fmt.Errorf("there is no type of ticket %q", d.Type)
	case !slices.Contains([]string{"", Plan, Found, Wish, Split}, d.Cause):
		return fmt.Errorf("a ticket comes from %s, %s, %s or %s, and not from %q", Plan, Found, Wish, Split, d.Cause)
	case !aWord.MatchString(d.How), !aWord.MatchString(d.Why), !aWord.MatchString(d.WasType), !aWord.MatchString(d.Shown):
		return errors.New("how and why are one word each: what somebody wrote stays at the ticket")
	case !IsAccount(d.Account):
		return errors.New("a subscription is named by the ID that it has in Agenity, never by an address")
	case d.Commit != "" && !aCommit.MatchString(d.Commit):
		return errors.New("an event names its commit in full")
	case !anAccount.MatchString(d.WasTalk), !anAccount.MatchString(d.Talk):
		return errors.New("a conversation is named by its ID")
	case e.Kind == EpicDone && (d.Nr < 1 || len(d.Tickets) == 0):
		return errors.New("an epic that is done has a number and tickets")
	case e.Kind == TicketCostly && (d.Nr < 1 || d.Times < 1):
		return errors.New("a ticket that is costly has a number, and how many times as much as usual it has used")
	case e.Kind == TokensUsed && !slices.Contains(activities, d.Activity):
		return fmt.Errorf("tokens are used for %s, and not for %q", strings.Join(activities, ", "), d.Activity)
	case e.Kind == TicketVoted && checkCards(d) != nil:
		return checkCards(d)
	case e.Kind == Measured:
		return checkMeasure(e)
	case e.Kind == ScoresRuled && d.Version < 1:
		return errors.New("the rules of the scores have a version")
	case (e.Kind == SprintOpened || e.Kind == FlowChosen && !d.Back) && !slices.Contains(limits.SprintLengths, d.Hours):
		return fmt.Errorf("a sprint lasts %s, and not %d", limits.SprintsLast, d.Hours)
	case e.Kind == SprintOpened && !d.Until.After(e.At):
		return errors.New("a sprint ends after it has begun")
	case (e.Kind == SprintPromised || e.Kind == SprintClosed || e.Kind == SprintReviewed) && d.Of.IsZero():
		return fmt.Errorf("an event of the kind %q says of which sprint it is", e.Kind)
	case d.Zone != "" && !isZone(d.Zone):
		return fmt.Errorf("nobody knows the time zone %q", d.Zone)
	case e.Kind == WorkTraced && (d.CausedBy < 0 || d.CausedBy == e.Ticket):
		return errors.New("a repair changes what another ticket has built, or nothing that is known")
	case e.Kind == FilesRead && (d.Tries < 1 || d.Times < 0 || d.Times > d.Tries):
		return errors.New("of the times that a file was read whole some were too many, and not more than there are")
	case min(d.Calls, d.In, d.Cached, d.Out, d.Seconds, int64(d.Tries)) < 0:
		return errors.New("nobody uses less than no tokens")
	}
	return nil
}

// ServerID is the ID of something that a Git server tells: the same for everybody who reads it
// there, and each time. what names it at the server and never changes.
func ServerID(project string, what ...any) string {
	return fmt.Sprintf("s-%x", sha256.Sum256(fmt.Appendf(nil, "%q %q", project, fmt.Sprintln(what...))))[:34]
}

// NewID is that of something that Agenity saw itself.
func NewID() string { return uuid.Must(uuid.NewV7()).String() }
