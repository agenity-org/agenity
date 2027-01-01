package history

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/persistence"
)

// The records say who did what, people and agents in one list. What happened to the work stands in the ledger and is read
// there. All else that somebody changes is written here, once, as a sentence without its subject: "has stopped Ada".

// The kinds of records.
const (
	OfWork        = "work"        // tickets, proofs, checks, deliveries: from the ledger
	OfAgents      = "agents"      // started, stopped, changed, told
	OfPeople      = "people"      // who may come in, and what they may do
	OfAnswers     = "answers"     // what a person has decided
	OfAutomations = "automations" //
	OfSettings    = "settings"    //
	OfRaw         = "raw"         // somebody has read or taken out a record
	FromOutside   = "outside"     // calls of agents that belong to others
)

// RecordKinds are all of them, in the order of a list to choose from.
var RecordKinds = []string{OfWork, OfAgents, OfPeople, OfAnswers, OfAutomations, OfSettings, OfRaw, FromOutside}

// Act is something that somebody did.
type Act struct {
	ID      string    `json:"-"`
	At      time.Time `json:"-"`
	Project string    `json:"-"`
	Team    string    `json:"-"`
	Kind    string    `json:"-"`
	Who     string    `json:"-"` // ByPerson, ByAgent, or "" for Agenity itself

	Does   string   `json:"does"`
	About  string   `json:"about,omitempty"`
	Ticket int      `json:"ticket,omitempty"`
	Agent  string   `json:"agent,omitempty"` // its history, by the ID
	Also   []string `json:"also,omitempty"`  // the projects beside Team that it was in
}

const (
	aPerson = "person:"
	anAgent = "agent:"
)

// ByPerson and ByAgent are who did something.
func ByPerson(id string) string  { return aPerson + id }
func ByAgent(name string) string { return anAgent + name }

// WhoIs takes such a text apart.
func WhoIs(who string) (person bool, name string) {
	if id, is := strings.CutPrefix(who, aPerson); is {
		return true, id
	}
	return false, strings.TrimPrefix(who, anAgent)
}

// Note writes something down. name is how the others see who did it, so that they find it by that.
func (b Book) Note(ctx context.Context, name string, a Act) error {
	a.Does, a.About = line(a.Does, 300), line(a.About, 200)
	body, err := json.Marshal(a)
	if err != nil {
		return err
	}
	if a.At.IsZero() {
		a.At = time.Now()
	}
	words := name + " " + a.Does + " " + a.About + " " + a.Team
	if a.Ticket > 0 {
		words += " #" + strconv.Itoa(a.Ticket)
	}
	return b.Store.AddActs(ctx, persistence.ActRow{ID: cmp.Or(a.ID, "act-"+rand.Text()), At: a.At, Project: a.Project, Team: a.Team, Kind: a.Kind, Who: a.Who,
		Words: strings.ToLower(words), Body: body})
}

// Place is a project whose records somebody may read.
type Place struct {
	Team, Project string
	Titles        map[int]string // of its tickets
}

// The groups of those who did something.
const (
	People = "people"
	Agents = "agents"
	Itself = "agenity"
)

// AskRecords picks records. What is empty picks nothing out.
type AskRecords struct {
	Places []Place
	Common bool           // also what belongs to no project
	Own    string         // and of that only what this one did, see ByPerson
	Every  bool           // of what people and agents have changed all there is, also in projects that are gone
	Sees   func(Act) bool // whether somebody may see one that is in a place of theirs, nil when they see each
	Who    string         // ByPerson, ByAgent, or a group
	Only   bool           // there is one person. The ledger does not say which one something was, and then it is known
	Kind   string
	Words  string

	Since, Until time.Time
	Before       string
	Limit        int
	// Outside gives the calls from outside until a time, the newest first, nil when somebody may not see them.
	Outside func(ctx context.Context, since, until time.Time, limit int) ([]Act, error)
}

// phrases are what the kinds of the ledger mean. The words of a kind are what somebody can search for.
var phrases = map[ledger.Kind]struct {
	words string
	says  func(d ledger.Data) string
}{
	ledger.TicketCreated: {"has written the ticket", nil},
	ledger.TicketSized: {"has sized it with points, has taken the size away", func(d ledger.Data) string {
		if d.Points == 0 {
			return "has taken the size away"
		}
		return "has sized it with " + count(d.Points, "point")
	}},
	ledger.TicketVoted:    {"has voted on the size", nil},
	ledger.TicketTyped:    {"has made it a story bug task chore spike test document review pipeline deployment incident security debt", func(d ledger.Data) string { return "has made it a " + cmp.Or(d.Type, "task") }},
	ledger.TicketSplit:    {"has split it into tickets", func(d ledger.Data) string { return "has split it into " + count(len(d.Into), "ticket") }},
	ledger.TicketParked:   {"has put it aside, has taken it up again", func(d ledger.Data) string { return either(d.Back, "has taken it up again", "has put it aside") }},
	ledger.TicketDropped:  {"has dropped it", nil},
	ledger.TicketReopened: {"has opened it again", nil},
	ledger.TicketReady: {"has written when it is proven, has taken out when it is proven", func(d ledger.Data) string {
		return either(d.Back, "has taken out when it is proven", "has written when it is proven")
	}},
	ledger.TicketNeeds: {"has written what has to be there before, has taken out what has to be there before", func(d ledger.Data) string {
		return either(d.Back, "has taken out what has to be there before", "has written what has to be there before")
	}},
	ledger.TicketWaits: {"has let it wait for another project, has let it go on", func(d ledger.Data) string {
		return either(d.Back, "has let it go on", "has let it wait for "+cmp.Or(line(d.Project, 60), "another project"))
	}},
	ledger.WorkStarted:    {"has begun to work on it", nil},
	ledger.WorkHandedOver: {"has handed it over to", func(d ledger.Data) string { return "has handed it over to " + cmp.Or(line(d.To, 60), "somebody else") }},
	ledger.WorkAnew: {"has begun a new conversation for it, has gone on with it in its conversation", func(d ledger.Data) string {
		return either(d.How == ledger.Stays, "has gone on with it in its conversation", "has begun a new conversation for it")
	}},
	ledger.WorkLaidDown: {"has laid it down", nil},
	ledger.WorkSubmitted: {"has handed it in with the pull request", func(d ledger.Data) string {
		return either(d.Pull > 0, "has handed it in with the pull request "+strconv.Itoa(d.Pull), "has handed it in")
	}},
	ledger.WorkBuilt: {"has merged the pull request", func(d ledger.Data) string {
		return either(d.Pull > 0, "has merged the pull request "+strconv.Itoa(d.Pull), "has merged it")
	}},
	ledger.ReviewPassed:   {"has read the change and says yes", nil},
	ledger.ReviewReturned: {"has read the change and wants it otherwise", nil},
	ledger.RoundGreen:     {"has passed the checks", nil},
	ledger.RoundRed: {"has failed the checks at", func(d ledger.Data) string {
		return either(d.How != "", "has failed the checks at "+strings.ReplaceAll(d.How, "_", " "), "has failed the checks")
	}},
	ledger.DeployDone:     {"has delivered", nil},
	ledger.DeployFailed:   {"has failed to deliver", nil},
	ledger.DeployRestored: {"has the delivery at work again", nil},
	ledger.ProofsBegan:    {"has asked for a proof of each ticket from here on", nil},
	ledger.ProofAsked: {"has asked a person for the proof", func(d ledger.Data) string {
		return "has asked " + cmp.Or(line(d.To, 60), "a person") + " for the proof"
	}},
	ledger.ProofPassed: {"has proven it", nil},
	ledger.ProofFailed: {"has seen that it does not work", nil},
	ledger.FlowChosen: {"has chosen sprints of hours, has turned the sprints off", func(d ledger.Data) string {
		return either(d.Back, "has turned the sprints off", "has chosen sprints of "+count(d.Hours, "hour"))
	}},
	ledger.SprintOpened: {"has opened a sprint", nil},
	ledger.SprintPromised: {"has promised tickets for the sprint", func(d ledger.Data) string {
		return "has promised " + count(len(d.Tickets), "ticket") + " for the sprint"
	}},
	ledger.SprintClosed:   {"has closed the sprint", nil},
	ledger.SprintReviewed: {"has looked back at the sprint", nil},
	ledger.LimitReached:   {"has used up its subscription for now", nil},
	ledger.LimitReset:     {"has its subscription back", nil},
}

// Says is what a kind of the ledger means, without who did it, and "" for one that is no record.
func Says(kind ledger.Kind, d ledger.Data) string {
	of := phrases[kind]
	if of.says != nil {
		return of.says(d)
	}
	return of.words
}

func count(n int, one string) string {
	if n == 1 {
		return "1 " + one
	}
	return strconv.Itoa(n) + " " + one + "s"
}

func either(is bool, a, b string) string {
	if is {
		return a
	}
	return b
}

// logKinds are those of the ledger that are records. What was measured and what tokens were used are none: nobody did it.
var logKinds = func() (all []string) {
	for k := range phrases {
		all = append(all, string(k))
	}
	slices.Sort(all)
	return all
}()

func actOf(r persistence.LedgerRow, at Place, only bool) (Act, error) {
	a := Act{ID: r.ID, At: r.At, Project: r.Project, Team: at.Team, Kind: OfWork, Ticket: r.Ticket, About: at.Titles[r.Ticket]}
	var by ledger.By
	var d ledger.Data
	if err := cmp.Or(json.Unmarshal(r.Who, &by), json.Unmarshal(r.Data, &d)); err != nil {
		return a, fmt.Errorf("an event of the log: %w", err)
	}
	switch {
	case by.Agent != "":
		a.Who, a.Agent = ByAgent(by.Agent), by.ID
	case by.Person && only:
		a.Who = ByPerson("")
	case by.Person:
		a.Who = ByPerson("?")
	}
	a.Does = Says(ledger.Kind(r.Kind), d)
	return a, nil
}

// inLog finds what of the ledger of one project fits. The database knows no phrases and no titles, so it gets what they lead to.
func (b Book) inLog(ctx context.Context, a AskRecords, at Place, before persistence.Moment, most int) ([]Act, error) {
	q := persistence.LoggedQuery{Projects: []string{at.Project}, Kinds: logKinds, Since: a.Since, Until: a.Until, Before: before, Limit: most}
	switch {
	case at.Project == "", a.Kind != "" && a.Kind != OfWork, a.Who == Itself:
		return nil, nil
	case a.Who == People, a.Who == ByPerson("") && a.Only:
		q.Person = true
	case a.Who == Agents:
		q.AnyAgent = true
	case a.Who != "":
		person, name := WhoIs(a.Who)
		if person {
			return nil, nil // the ledger does not say which one
		}
		q.Agent = name
	}
	for _, w := range wordsOf(a.Words) {
		word := persistence.LoggedWord{Word: w}
		for k, of := range phrases {
			if strings.Contains(of.words, w) {
				word.Kinds = append(word.Kinds, string(k))
			}
		}
		if n, err := strconv.Atoi(strings.TrimPrefix(w, "#")); err == nil {
			word.Tickets = append(word.Tickets, n)
		}
		for n, title := range at.Titles {
			if len(word.Tickets) < 500 && strings.Contains(strings.ToLower(title), w) {
				word.Tickets = append(word.Tickets, n)
			}
		}
		if strings.Contains(strings.ToLower(at.Team), w) {
			continue // all of this project have it
		}
		q.Words = append(q.Words, word)
	}
	rows, err := b.Store.Logged(ctx, q)
	if err != nil {
		return nil, err
	}
	acts := make([]Act, len(rows))
	for i, r := range rows {
		if acts[i], err = actOf(r, at, a.Only); err != nil {
			return nil, err
		}
	}
	return acts, nil
}

// Records gives those that fit, the newest first, and where the list goes on, "" at its end.
func (b Book) Records(ctx context.Context, a AskRecords) (all []Act, next string, err error) {
	before, err := momentOf(a.Before)
	if err != nil {
		return nil, "", err
	}
	most := limit(a.Limit, 100)
	for _, at := range a.Places {
		found, err := b.inLog(ctx, a, at, before, most+1)
		if err != nil {
			return nil, "", err
		}
		all = append(all, found...)
	}
	if a.Kind != OfWork && a.Kind != FromOutside {
		q := persistence.ActQuery{Teams: []string{}, Words: wordsOf(a.Words), Since: a.Since, Until: a.Until, Before: before, Limit: most + 1}
		for _, at := range a.Places {
			q.Teams = append(q.Teams, at.Team)
		}
		if a.Common && a.Own == "" {
			q.Teams = append(q.Teams, "")
		} else if a.Common {
			q.Own = a.Own
		}
		if a.Every {
			q.Teams = nil
		}
		if a.Kind != "" {
			q.Kinds = []string{a.Kind}
		}
		switch a.Who {
		case People:
			q.WhoBegins = aPerson
		case Agents:
			q.WhoBegins = anAgent
		case Itself:
			q.Itself = true
		default:
			q.Who = a.Who
		}
		rows, err := b.Store.Acts(ctx, q)
		if err != nil {
			return nil, "", err
		}
		for _, r := range rows {
			act := Act{}
			if err := json.Unmarshal(r.Body, &act); err != nil {
				return nil, "", fmt.Errorf("a record: %w", err)
			}
			act.ID, act.At, act.Project, act.Team, act.Kind, act.Who = r.ID, r.At, r.Project, r.Team, r.Kind, r.Who
			all = append(all, act)
		}
	}
	if a.Outside != nil && (a.Kind == "" || a.Kind == FromOutside) && a.Who == "" {
		calls, err := a.Outside(ctx, a.Since, earlier(a.Until, before.At), 1000)
		if err != nil {
			return nil, "", err
		}
		for _, one := range calls {
			has := strings.ToLower(one.Does + " " + one.About)
			fits := !slices.ContainsFunc(wordsOf(a.Words), func(w string) bool { return !strings.Contains(has, w) })
			if fits && (before.At.IsZero() || later(Act{At: before.At, ID: before.ID}, one) < 0) {
				all = append(all, one)
			}
		}
	}
	slices.SortFunc(all, later)
	if len(all) > most {
		all = all[:most]
		next = textOf(all[most-1].At, all[most-1].ID)
	}
	if a.Sees != nil { // last, so that the list goes on at its place
		all = slices.DeleteFunc(all, func(one Act) bool { return !a.Sees(one) })
		if len(all) == 0 && next != "" {
			a.Before = next
			return b.Records(ctx, a)
		}
	}
	return all, next, nil
}

func later(a, b Act) int { return cmp.Or(b.At.Compare(a.At), strings.Compare(b.ID, a.ID)) }

func earlier(a, b time.Time) time.Time {
	if a.IsZero() || !b.IsZero() && b.Before(a) {
		return b
	}
	return a
}

// inTable is a text for a cell of a table. One that begins as a formula would be worked out by the program that opens it.
func inTable(text string) string {
	if text != "" && strings.ContainsRune("=+-@\t\r", rune(text[0])) {
		return "'" + text
	}
	return text
}

const mostTakenOut = 50_000

// TakeOut writes the records that fit as a table. name is how whoever reads it sees somebody.
func (b Book) TakeOut(ctx context.Context, w io.Writer, a AskRecords, name func(who string) string) error {
	out := csv.NewWriter(w)
	_ = out.Write([]string{"time", "who", "kind of who", "what", "ticket", "about", "project", "kind"})
	a.Limit, a.Before = mostAtOnce, ""
	for n := 0; n < mostTakenOut; n += mostAtOnce {
		all, next, err := b.Records(ctx, a)
		if err != nil {
			return err
		}
		for _, r := range all {
			side, ticket := Itself, ""
			if person, _ := WhoIs(r.Who); person {
				side = "person"
			} else if r.Who != "" {
				side = "agent"
			}
			if r.Ticket > 0 {
				ticket = strconv.Itoa(r.Ticket)
			}
			_ = out.Write([]string{r.At.UTC().Format(time.RFC3339), inTable(name(r.Who)), side, inTable(r.Does), ticket, inTable(r.About), inTable(r.Team), r.Kind})
		}
		if next == "" {
			break
		}
		a.Before = next
	}
	out.Flush()
	return out.Error()
}
