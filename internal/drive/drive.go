// Package drive lets Agenity talk with the program of an agent (docs/adr/0041).
//
// A Driver runs conversations. What happens in one is a row of events, and each of them is in the
// log before anything follows from it. There are two drivers: ACP, which speaks with the program, and the
// terminal, which types and can do only a part of this.
package drive

import (
	"context"
	"encoding/json"
	"errors"
	"time"
)

// Driver runs one conversation of one program. ACP can do all of it, the terminal a part.
type Driver interface {
	// Open begins a conversation, or goes on with the one that the ID names.
	Open(ctx context.Context, s Spec) (Conversation, error)
	// Send returns when the message is in the log. The program gets it as soon as it can take it,
	// and the end of its turn is an event.
	Send(ctx context.Context, c Conversation, m Message) error
	// Steer is the same for a turn that runs. It is ErrNotOffered where there is none, or where the
	// program cannot do that.
	Steer(ctx context.Context, c Conversation, m Message) error
	// Cancel ends the turn that runs.
	Cancel(ctx context.Context, c Conversation) error
	// Answer answers a question of the program that no rule answers.
	Answer(ctx context.Context, c Conversation, request string, a Answer) error
	// Set changes an option of the conversation, such as its model.
	Set(ctx context.Context, c Conversation, option, value string) error
	// Events are those after a number, and then each new one, until ctx ends.
	Events(ctx context.Context, c Conversation, after int64) (<-chan Event, error)
	// Can is what the program has said that it can do, not what we hope.
	Can(c Conversation) Abilities
}

// Conversation is its ID.
type Conversation string

var (
	ErrNotOffered = errors.New("the program does not offer that")
	ErrNoneSuch   = errors.New("there is no such conversation")
	ErrClosed     = errors.New("the conversation is closed")
	ErrNoCarrier  = errors.New("what carries the conversation has not begun")
	ErrOpensNone  = errors.New("the program opens no conversation") // it speaks ACP, and yet nobody can speak with it
)

// Message is what somebody tells an agent.
type Message struct {
	ID   string // of the message in Agenity. The same one is told once
	From string // an agent, a person ("operator"), "daemon" for Agenity itself, or "" when the same step goes on with it
	Talk string // the conversation in the chat that it belongs to
	// Person is which person wrote it, by their ID, "" for the first one.
	Person string `json:",omitempty"`
	// Told is when it came. The driver sets it: who Person is can depend on it.
	Told time.Time `json:",omitzero"`
	// Text is what the program reads. It names the ID: after a crash the program says what it was told,
	// and two equal texts could not be told apart.
	Text string
	Says string // what stands in the chat, when that is not the same
	// Before is how often it was offered to the turn that ran. The driver counts that.
	Before int `json:",omitempty"`
	// For are the people who wait for what comes of a message of Agenity itself. The answer to it is theirs.
	For []ToldData `json:",omitempty"`
}

// Answer is that to a question of the program.
type Answer struct {
	Option string // the ID of one that it offers, "" to refuse
	By     string // "rule", or who
	Why    string
}

// Abilities are what a program has said.
type Abilities struct {
	Resume bool `json:"resume,omitempty"` // it goes on with an earlier conversation
	Replay bool `json:"replay,omitempty"` // and says it all again
	Steer  bool `json:"steer,omitempty"`  // a message gets into a turn that runs
	Set    bool `json:"set,omitempty"`    // its options can change
}

// Who is what an event carries of the agent at that moment.
type Who struct {
	Agent   string `json:"agent,omitempty"`
	Role    string `json:"role,omitempty"`
	Project string `json:"project,omitempty"`
	Ticket  string `json:"ticket,omitempty"`
	Program string `json:"program,omitempty"`
	Version string `json:"version,omitempty"`
	Model   string `json:"model,omitempty"`
}

// The kinds of events.
const (
	Opened     = "opened"      // the program takes messages. Data: session, abilities, resumed
	Closed     = "closed"      // it has ended. Data: code
	Told       = "told"        // somebody wrote something. Data: from
	TurnBegan  = "turn.began"  // the program is given a message
	Said       = "said"        // a piece of an answer
	SaidAll    = "said.all"    // an answer is said to its end, and its turn goes on. Text is all of it, and the data say for whom it is
	Thought    = "thought"     // a piece of what it thinks
	Plan       = "plan"        // what it is going to do. Data: steps
	ToolBegan  = "tool.began"  // Data: name, kind, title, input, paths
	ToolEnded  = "tool.ended"  // Data: ok, title. Text is what came out, or its beginning
	Asks       = "asks"        // the program wants to know something. Data: options
	Answered   = "answered"    // Data: option, by, why
	Used       = "used"        // Data: tokens of a turn
	Limit      = "limit"       // the maker of the model gives nothing now, or gives again. Data: until, status, over
	Helper     = "helper"      // it has started a helper of its own, or that one has ended
	Compacted  = "compacted"   // it has made its conversation shorter
	TurnEnded  = "turn.ended"  // Data: reason. Text is the last answer, and the data say for whom that is
	Failed     = "failed"      // Data: class
	Noted      = "noted"       // what Agenity saw that belongs to none of these: rubbish, a line that was too long
	NotTaken   = "not.taken"   // a message that the program was never given
	TakenBack  = "taken.back"  // the same, and somebody brings it another way, see TakeBack
	SteeredNow = "turn.joined" // a message went into the turn that ran
	WasRead    = "read"        // the model has read one that went into a turn
)

// The reasons for the end of a turn.
const (
	Done      = "done"      // it has said all that it wanted to say
	Cancelled = "cancelled" // somebody ended it
	Cut       = "cut"       // the program died in it
	Refused   = "refused"   // the model does not want to
	Longest   = "longest"   // the model came to the end of what it may write or do in one turn
	Broke     = "failed"    // see the event failed before it
)

// The classes of a failure.
const (
	OfLimit  = "limit"   // nothing left for now
	OfSignIn = "sign-in" // the maker does not know who asks
	OfModel  = "model"   // this model is not there, or not for this account
	OfRoom   = "room"    // the conversation is too long for the model
	OfMaker  = "maker"   // the maker of the model has a fault
	OfUs     = "program" // the program has one
)

// Event is one thing that happened.
type Event struct {
	Conversation Conversation    `json:"conversation"`
	N            int64           `json:"n"` // the log gives it: 1, 2, 3 and so on in one conversation
	ID           string          `json:"id"`
	At           time.Time       `json:"at"`
	Kind         string          `json:"kind"`
	Turn         string          `json:"turn,omitempty"`  // the ID of the message that began it
	About        string          `json:"about,omitempty"` // the message, the call or the question that it belongs to
	Who          Who             `json:"who"`
	Text         string          `json:"text,omitempty"`
	Data         json.RawMessage `json:"data,omitempty"`
}

// Read puts the data of an event into v. What does not fit stays empty.
func (e Event) Read(v any) { _ = json.Unmarshal(e.Data, v) }

// Data of the events, by the names that stand at the kinds above.
type (
	OpenedData struct {
		Session string    `json:"session"`
		Run     string    `json:"run"`
		Can     Abilities `json:"can"`
		Resumed bool      `json:"resumed,omitempty"` // it knows what was said before
		Again   bool      `json:"again,omitempty"`   // it has not stopped at all: only Agenity was away
	}
	ClosedData struct {
		Code int `json:"code"`
	}
	ToldData struct {
		From   string `json:"from,omitempty"`
		Talk   string `json:"talk,omitempty"`
		Says   string `json:"says,omitempty"`
		Person string `json:"person,omitempty"` // as Message.Person
		// At is when the message came, in an event about it that is later than that.
		At  time.Time  `json:"at,omitzero"`
		For []ToldData `json:"for,omitempty"` // as Message.For
	}
	ToolData struct {
		Name  string          `json:"name,omitempty"`
		Kind  string          `json:"kind,omitempty"` // read, edit, delete, move, search, execute, think, fetch, other
		Title string          `json:"title,omitempty"`
		Input json.RawMessage `json:"input,omitempty"`
		Paths []string        `json:"paths,omitempty"`
		OK    bool            `json:"ok,omitempty"`
		Size  int             `json:"size,omitempty"` // of what came out, when Text is only its beginning
	}
	Option struct {
		ID   string `json:"id"`
		Name string `json:"name,omitempty"`
		Kind string `json:"kind,omitempty"` // allow_once, allow_always, reject_once, reject_always
	}
	AsksData struct {
		Tool    ToolData `json:"tool"`
		Call    string   `json:"call,omitempty"`
		Options []Option `json:"options,omitempty"`
	}
	AnsweredData struct {
		Option string `json:"option,omitempty"`
		By     string `json:"by"`
		Why    string `json:"why,omitempty"`
	}
	UsedData struct {
		In      int64   `json:"in,omitempty"`
		Out     int64   `json:"out,omitempty"`
		Cached  int64   `json:"cached,omitempty"`
		Thought int64   `json:"thought,omitempty"`
		Total   int64   `json:"total,omitempty"`
		Context int64   `json:"context,omitempty"` // so much of the room is full
		Room    int64   `json:"room,omitempty"`
		USD     float64 `json:"usd,omitempty"` // as the program counts it
	}
	LimitData struct {
		Until  time.Time `json:"until,omitzero"`
		Status int       `json:"status,omitempty"`
		Over   bool      `json:"over,omitempty"`
	}
	EndedData struct {
		Reason  string `json:"reason"`
		Helpers int    `json:"helpers,omitempty"` // that it has started and that still work
		AnswerData
	}
	// AnswerData is of the words that an event has.
	AnswerData struct {
		For  []Asker `json:"for,omitempty"`  // nobody, when the program speaks by itself
		Size int     `json:"size,omitempty"` // of all of them, when Text is only their beginning
	}
	// Asker is a message that the model has and that somebody waits for an answer to.
	Asker struct {
		ID string `json:"id"`
		ToldData
		Read time.Time `json:"read,omitzero"` // since then it has it
	}
	HelperData struct {
		Parent string `json:"parent,omitempty"`
		Title  string `json:"title,omitempty"`
		State  string `json:"state"` // created, running, completed and so on, as the program says it
		Left   int    `json:"left"`  // that work now
	}
	FailedData struct {
		Class  string        `json:"class"`
		Status int           `json:"status,omitempty"`
		After  time.Duration `json:"after,omitempty"` // it can be tried again then
	}
	Step struct {
		Text  string `json:"text"`
		State string `json:"state,omitempty"` // pending, in_progress, completed
	}
	PlanData struct {
		Steps []Step `json:"steps"`
	}
)
