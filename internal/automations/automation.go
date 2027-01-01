// Package automations keeps the agents that come by the clock or with an event, do one thing and are
// gone (docs/adr/0060). It knows the rules: what starts a run, how many there are, what one may cost,
// what may come out of it, and what holds when Agenity ends in the middle. Who the agents are, what
// the log says and how a result gets to its place comes from outside, see Options.
package automations

import (
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/agenity-org/agenity/internal/limits"
)

// Automation is what somebody wants to happen again and again.
type Automation struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Project string `json:"project"` // the address of its repository, as runtime.RepoAddress gives it
	Owner   string `json:"owner"`   // the ID of the person, "" for the first one. It runs on what is theirs
	When    When   `json:"when"`
	Does    string `json:"does"`          // the task, in words
	On      On     `json:"on"`            // on what it runs
	May     []Kind `json:"may,omitempty"` // which ways its result may take. Without one it stands in the log only
	Limits  Limits `json:"limits"`

	Active   bool   `json:"active"`
	Proposed string `json:"proposed,omitempty"` // the name of the agent that proposed it, until a person switches it on
	Off      string `json:"off,omitempty"`      // why Agenity switched it off, for a person
	Fails    int    `json:"fails,omitempty"`    // in a row
	Tell     string `json:"tell,omitempty"`     // a line that its owner has not heard yet

	Made    time.Time `json:"made"`
	Since   time.Time `json:"since,omitzero"`   // when it was switched on: nothing from before starts it
	Planned time.Time `json:"planned,omitzero"` // the last time of its clock that was looked at
	Read    time.Time `json:"read,omitzero"`    // so far the log was read, by the time at which Agenity learned something
	Day     Day       `json:"day"`
}

// Day is what an automation has used on one day of its owner.
type Day struct {
	Date   string  `json:"date,omitempty"` // 2026-12-31
	Tokens int64   `json:"tokens,omitempty"`
	USD    float64 `json:"usd,omitempty"`
}

// When is what starts it: one of these.
type When struct {
	Clock *Clock `json:"clock,omitempty"`
	Event Event  `json:"event,omitempty"`
	Call  bool   `json:"call,omitempty"` // a signed call to an address of its own
	Zone  string `json:"zone,omitempty"` // where its owner is, such as Europe/Berlin. Its days begin there
}

// Event is something that starts an automation.
type Event string

const (
	TicketMade   Event = "ticket.made"
	TicketMerged Event = "ticket.merged"
	TicketProven Event = "ticket.proven"
	TicketWaits  Event = "ticket.waits" // nothing has happened at it for two days
	RoundRed     Event = "round.red"    // on the main branch
	PlanFull     Event = "plan.nearly_used"
	IssueOpened  Event = "issue.opened" // at the Git server, by somebody who is no agent here
	PullOpened   Event = "pull.opened"  // the same
)

// Events are all of them, with the words for a person.
var Events = []struct {
	Event Event  `json:"event"`
	Words string `json:"words"`
}{
	{TicketMade, "a ticket is made"}, {TicketMerged, "a ticket is merged"}, {TicketProven, "a ticket is proven"}, {TicketWaits, "nothing has happened at a ticket for two days"},
	{RoundRed, "the checks are red on the main branch"}, {PlanFull, "a plan is nearly used up"},
	{IssueOpened, "somebody opens an issue at the Git server"}, {PullOpened, "somebody opens a pull request at the Git server"},
}

func (e Event) words() string {
	for _, one := range Events {
		if one.Event == e {
			return one.Words
		}
	}
	return ""
}

// On is on what a run runs. All of it empty: Agenity takes the subscription of its owner with the most room.
type On struct {
	Program string `json:"program,omitempty"` // as the register has it
	Model   string `json:"model,omitempty"`
	Account string `json:"account,omitempty"`
	Agent   *Agent `json:"agent,omitempty"` // or an agent that belongs to others, over A2A
}

// Agent is one that belongs to others.
type Agent struct {
	Card string `json:"card"`           // the address of its card
	Name string `json:"name,omitempty"` // as the person calls it
}

// Limits are what one run and one day may take. What is 0 is as usual.
type Limits struct {
	Minutes   int     `json:"minutes"`
	Tokens    int64   `json:"tokens"`
	USD       float64 `json:"usd"`
	DayTokens int64   `json:"day_tokens"`
	DayUSD    float64 `json:"day_usd"`
}

// Usual are the limits of an automation for which nobody has said any.
func Usual(reads limits.Reads) Limits {
	of := func(id limits.ID) int { return reads.Of("", id) }
	return Limits{Minutes: of(limits.RunMinutes), Tokens: int64(of(limits.RunTokens)) * 1000, USD: float64(of(limits.RunCents)) / 100,
		DayTokens: int64(of(limits.DayTokens)) * 1000, DayUSD: float64(of(limits.DayMoney))}
}

const (
	mostMinutes = 60
	mostTokens  = 20_000_000
	mostUSD     = 100
	mostName    = 80
	mostDoes    = 8000
)

// Kind is a way that the result of a run takes.
type Kind string

const (
	Nothing  Kind = "nothing"  // there is nothing to tell. One line in the log, and silence everywhere else
	Ticket   Kind = "ticket"   // in the project
	Page     Kind = "page"     // to look at, and to keep in the Library or not
	Lead     Kind = "lead"     // a word to whoever leads the project
	Question Kind = "question" // to the owner
)

// Ways are those that a person can open.
var Ways = []Kind{Ticket, Page, Lead, Question}

// State is where a run is.
type State string

const (
	Waits   State = "waits"
	Runs    State = "runs"
	Said    State = "said" // its result is known, and on its way
	Done    State = "done"
	Failed  State = "failed"
	Stopped State = "stopped" // by a person
	Dropped State = "dropped" // it never began
)

// open are those that are not over.
var open = []State{Waits, Runs, Said}

// Run is one start of an automation, and what became of it.
type Run struct {
	ID         string    `json:"id"`
	Automation string    `json:"automation"`
	Cause      string    `json:"cause"` // its key, see docs/adr/0060, 3
	Why        string    `json:"why"`   // what started it, for a person
	State      State     `json:"state"`
	At         time.Time `json:"at"`
	Began      time.Time `json:"began,omitzero"`
	Ended      time.Time `json:"ended,omitzero"`
	Late       bool      `json:"late,omitempty"` // Agenity was away at its time

	What  string   `json:"what,omitempty"`  // what has happened, as it is given to the agent
	Talk  string   `json:"talk,omitempty"`  // the contextId of the agent of others that has called: its answer carries the same
	Chain []string `json:"chain,omitempty"` // the automations before it, the first one first
	// Ticket is the one that What is about, while its words are still to be added for an agent that cannot look it up.
	Ticket int `json:"ticket,omitempty"`

	Tries  int     `json:"tries,omitempty"` // how often it has begun
	On     string  `json:"on,omitempty"`    // on what it runs, for a person
	Tokens int64   `json:"tokens,omitempty"`
	USD    float64 `json:"usd,omitempty"`
	Using  Day     `json:"using,omitzero"` // what it has used until now while it works. It goes to Tokens, USD and the day at its end
	Steps  []Step  `json:"steps,omitempty"`

	Result *Result `json:"result,omitempty"`
	Says   string  `json:"says,omitempty"` // in one line, what came of it: also why it failed or was dropped
	Task   string  `json:"task,omitempty"` // at an agent of others, so that a run goes on there and does not begin twice
}

// Step is something that a run has done.
type Step struct {
	At   time.Time `json:"at"`
	What string    `json:"what"`
}

// Result is what a run has said.
type Result struct {
	Kind    Kind     `json:"kind"`
	Title   string   `json:"title,omitempty"`
	Text    string   `json:"text,omitempty"`
	Choices []string `json:"choices,omitempty"` // of a question
	Where   string   `json:"where,omitempty"`   // where it went, for a person
	Link    string   `json:"link,omitempty"`
	Ticket  int      `json:"ticket,omitempty"` // that it has made
}

const (
	mostTitle = 200
	mostText  = 20_000
	mostLine  = 300
	mostSteps = 60
	mostWhat  = 12_000

	keptRuns   = 100 // of one automation, and those that were dropped apart from them
	keptDrops  = 20
	waitsAtDay = 24 * time.Hour // so long a run waits for a subscription with room
)

// ErrNo is why an automation is not taken as somebody has written it.
type ErrNo struct{ Words string }

func (e ErrNo) Error() string { return e.Words }

func no(words string, about ...any) error { return ErrNo{fmt.Sprintf(words, about...)} }

// ErrNone is why nothing can be done to an automation or a run.
var ErrNone = errors.New("there is no such automation")

// checked is an automation as it is kept, or why it is not taken. usual are the limits that it gets where nobody has said any.
func checked(a Automation, usual Limits) (Automation, error) {
	a.Name, a.Does = inOneLine(a.Name), strings.TrimSpace(a.Does)
	switch {
	case a.Name == "":
		return a, no("It needs a name.")
	case utf8.RuneCountInString(a.Name) > mostName:
		return a, no("Its name can have %d characters.", mostName)
	case a.Does == "":
		return a, no("Say what it does.")
	case utf8.RuneCountInString(a.Does) > mostDoes:
		return a, no("What it does can have %d characters.", mostDoes)
	case a.Project == "":
		return a, no("It belongs to a project that has a repository at a Git server.")
	}
	ways := 0
	for _, is := range []bool{a.When.Clock != nil, a.When.Event != "", a.When.Call} {
		if is {
			ways++
		}
	}
	if ways != 1 {
		return a, no("One thing starts it: the clock, an event or a call. For two, make two automations.")
	}
	a.When.Zone = strings.TrimSpace(a.When.Zone)
	if a.When.Zone == "" {
		a.When.Zone = "UTC"
	}
	if _, err := time.LoadLocation(a.When.Zone); err != nil || a.When.Zone == "Local" {
		return a, no("Nobody knows the time zone %q. One is for example Europe/Berlin.", a.When.Zone)
	}
	if c := a.When.Clock; c != nil {
		of, err := c.checked()
		if err != nil {
			return a, err
		}
		a.When.Clock = &of
	}
	if a.When.Event != "" && a.When.Event.words() == "" {
		return a, no("Nobody knows the event %q.", string(a.When.Event))
	}
	var may []Kind
	for _, k := range Ways {
		if slices.Contains(a.May, k) {
			may = append(may, k)
		}
	}
	for _, k := range a.May {
		if !slices.Contains(Ways, k) {
			return a, no("A result can become a ticket, a page, a word to the lead or a question, and not %q.", string(k))
		}
	}
	a.May = may
	if by := a.On.Agent; by != nil {
		at, err := url.Parse(strings.TrimSpace(by.Card))
		if a.On.Program != "" || a.On.Model != "" || a.On.Account != "" {
			return a, no("It runs on a program here or on an agent of others, and not on both.")
		}
		if err != nil || at.Scheme != "http" && at.Scheme != "https" || at.Host == "" || at.User != nil {
			return a, no("The address of the card of that agent cannot be read. It begins with https://, and has no password in it.")
		}
		a.On.Agent = &Agent{Card: at.String(), Name: cut(inOneLine(by.Name), mostName)}
	} else if (a.On.Program == "") != (a.On.Model == "") {
		return a, no("A program goes with a model. Leave both out, and Agenity chooses.")
	}
	return a, a.Limits.settle(usual)
}

func (l *Limits) settle(usual Limits) error {
	if *l == (Limits{}) {
		usual.DayTokens, usual.DayUSD = max(usual.DayTokens, usual.Tokens), max(usual.DayUSD, usual.USD)
		*l = usual
	}
	if l.Minutes == 0 {
		l.Minutes = usual.Minutes
	}
	if l.Tokens == 0 {
		l.Tokens = usual.Tokens
	}
	if l.USD == 0 {
		l.USD = usual.USD
	}
	if l.DayTokens == 0 {
		l.DayTokens = max(usual.DayTokens, l.Tokens)
	}
	if l.DayUSD == 0 {
		l.DayUSD = max(usual.DayUSD, l.USD)
	}
	switch {
	case l.Minutes < 1 || l.Minutes > mostMinutes:
		return no("One run lasts from 1 to %d minutes.", mostMinutes)
	case l.Tokens < 1000 || l.DayTokens < l.Tokens || l.DayTokens > mostTokens:
		return no("One run has at least 1000 tokens, a day at least as many as one run, and at most %d.", mostTokens)
	case l.USD < 0.01 || l.DayUSD < l.USD || l.DayUSD > mostUSD:
		return no("One run may cost at least $0.01, a day at least as much as one run, and at most $%d.", mostUSD)
	}
	return nil
}

// zone is where its days begin.
func (a Automation) zone() *time.Location {
	if at, err := time.LoadLocation(a.When.Zone); err == nil {
		return at
	}
	return time.UTC
}

// today is what it has used until now.
func (a Automation) today(now time.Time) Day {
	if date := now.In(a.zone()).Format(time.DateOnly); a.Day.Date != date {
		return Day{Date: date}
	}
	return a.Day
}

// Starts says in words what starts it.
func (a Automation) Starts() string {
	switch {
	case a.When.Clock != nil:
		return a.When.Clock.words()
	case a.When.Call:
		return "a call to its address"
	}
	return a.When.Event.words()
}

// inOneLine is a text without anything that a line of a page or a log cannot have.
func inOneLine(text string) string {
	return strings.Join(strings.Fields(strings.Map(func(c rune) rune {
		if unicode.IsControl(c) || unicode.Is(unicode.Bidi_Control, c) {
			return ' '
		}
		return c
	}, strings.ToValidUTF8(text, ""))), " ")
}

// cut is the beginning of a text.
func cut(text string, most int) string {
	if letters := []rune(text); len(letters) > most {
		return strings.TrimSpace(string(letters[:most])) + " …"
	}
	return text
}
