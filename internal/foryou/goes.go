package foryou

// Where something stands that a person could hear of is decided here and at no other place (docs/adr/0065). An agent
// says what its message is, or forgets it; no model decides whether that calls somebody.

// Place is where it stands.
type Place string

const (
	InChat    Place = "chat"    // they are talking with it, and it goes on there
	InInbox   Place = "inbox"   // it stays until they have dealt with it
	OnBoard   Place = "board"   // progress: no message. Home, the Board and the Team show it
	InLibrary Place = "library" // a file on the way to a result
	InTeam    Place = "team"    // what agents write each other
)

// Happens is something that a person could hear of, as the daemon knows it.
type Happens struct {
	Kind  Kind // what the agent has called it, "" when it has not
	Asks  bool // its words end with a question
	Owed  bool // the person has asked for it or ordered it, and nobody has told them anything since
	Here  bool // they are in this conversation now, at a page or a phone
	Looks bool // they have to go and look at something before they can say it: whether a ticket works, whether a check may change
	File  bool // it is a file
	Among bool // agents write it to each other
}

// Goes says where something stands, and what it is there. First: are they talking with it right now? Then the chat. Else: does it
// need them, or have they asked for it? Then the Inbox. Neither: no message. A yes to something that reaches people, costs money
// or deletes, and what only a person can do, stand in the Inbox also while they talk. So does a question that they answer
// somewhere else than in the conversation.
func Goes(h Happens) (Place, Kind) {
	kind := h.Kind
	switch {
	case h.Among:
		return InTeam, kind
	case h.Owed && (kind == Finished || kind == Problem || kind == Decision):
		kind = Answer
	case kind != "":
	case h.File:
		return InLibrary, kind
	case h.Owed:
		kind = Answer
	case h.Asks:
		kind = Question
	}
	switch kind {
	case Approval, Task, Look, News:
		return InInbox, kind
	case Question, Answer:
		if h.Here && !h.Looks {
			return InChat, kind
		}
		return InInbox, kind
	}
	return OnBoard, kind
}
