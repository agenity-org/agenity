package foryou

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"slices"
	"time"
)

// What lies in the Inbox of a person (docs/adr/0065) are items of this list like the questions: here is what
// an item has since then, and how the daemon itself lays one there.

// Form is how the person answers an item. The page shows a form of its own for each.
type Form string

const (
	OneOf   Form = "one"    // one of Choices, or words
	SomeOf  Form = "many"   // at least one of Choices
	ANumber Form = "number" // see Number
	ADate   Form = "date"
	AFile   Form = "file"
	InWords Form = "text"
	AYes    Form = "yes"   // the first of Choices is the yes, and only that
	AProof  Form = "proof" // whether a ticket works
	ToKeep  Form = "keep"  // where something to look at stays, see kept.go
	ToRead  Form = "read"  // nothing is asked
)

// Forms are those that an agent can choose for a question or a task.
var Forms = []Form{OneOf, SomeOf, ANumber, ADate, AFile, InWords}

// FormFrom reads what a model wrote, "" when it is none.
func FormFrom(word string) Form {
	if f := Form(word); slices.Contains(Forms, f) {
		return f
	}
	return ""
}

// Fact is one line of what somebody has to know before they say yes: what it does, whom it reaches, the way back.
type Fact struct {
	Name  string `json:"name"`
	Text  string `json:"text"`
	Warns bool   `json:"warns,omitempty"` // something can go wrong here: the page shows it so
	Rows  []Fact `json:"rows,omitempty"`  // the same as Text, one by one: the page shows these instead
}

// Number is what the form for one starts with.
type Number struct {
	Is   float64  `json:"is"`
	Step float64  `json:"step,omitempty"`
	From *float64 `json:"from,omitempty"`
	To   *float64 `json:"to,omitempty"`
	Unit string   `json:"unit,omitempty"`
}

// Line is something that was said under an item while it stayed open.
type Line struct {
	ID   string    `json:"id"` // of the message
	From string    `json:"from,omitempty"`
	Me   bool      `json:"me,omitempty"` // the person said it
	Text string    `json:"text"`
	At   time.Time `json:"at"`
	// Private says who else reads it, as in Item. Whoever does not finds words of the daemon in its place.
	Private string `json:"private,omitempty"`
}

// FormOf is the form of an item, by what it is where nobody has chosen one.
func FormOf(i Item) Form {
	switch {
	case i.Kind == Approval, i.Kind == News && len(i.Choices) > 0: // news can offer something. Nothing waits for that
		return AYes
	case i.Kind == Look:
		return ToKeep
	case i.Kind != Question && i.Kind != Task:
		return ToRead
	case i.Proof:
		return AProof
	case i.Form == SomeOf && len(i.Choices) == 0, i.Form == OneOf && len(i.Choices) == 0:
		return InWords
	case i.Form != "":
		return i.Form
	case len(i.Choices) > 0:
		return OneOf
	}
	return InWords
}

// Sign is a sign of all that somebody reads of an item before they answer it. An answer names it: a yes counts for
// what was shown, and for nothing that took its place since.
func (i Item) Sign() string {
	var files []string
	for _, f := range i.Files {
		files = append(files, f.Name)
	}
	b, _ := json.Marshal([]any{i.Kind, FormOf(i), i.Title, i.Text, i.Facts, i.Choices, i.Number, i.Does, i.Exactly, files, i.Ticket})
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:8])
}

// YesOrNo is what there is to choose from under an approval that names nothing else.
func YesOrNo() []string { return []string{"Yes", "No"} }

// OursToRead is whether Agenity knows which of the choices is the yes: it has written them itself. In what order an agent puts
// its own nobody has looked at, so what was chosen there is said in its words, and never as a yes or a no.
func (i Item) OursToRead() bool {
	return i.Does != "" || slices.Equal(i.Choices, YesOrNo())
}

// Agreed is whether the person has said yes to an approval of which OursToRead holds, or to what news offers: the first choice is the yes there.
func (i Item) Agreed() bool {
	return (i.Kind == Approval || i.Kind == News) && i.How == Answered && len(i.Chose) == 1 && len(i.Choices) > 0 && i.Chose[0] == i.Choices[0]
}

// Acts is whether something is wanted from the person, and not only that they read it.
func (i Item) Acts() bool {
	return i.Kind == Question || i.Kind == Approval || i.Kind == Task || i.Kind == Look
}

// ReadBy is when a person has read it, zero while they have not.
func (i Item) ReadBy(person string) time.Time { return i.Reads[person] }

// Put lays something there that the daemon itself has made. With a key the same thing is there once for each person:
// what is open and has changed since is replaced in its place, and what was answered in these very words is not asked
// again. News with a key come once for good, but those that offer something.
func (l *List) Put(i Item) (Item, Was) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.loadLocked()
	if i.Key != "" && i.Kind == News && len(i.Choices) == 0 {
		if _, was := l.kept.Once[i.Key+" "+i.Person]; was {
			return i, Known
		}
		if l.kept.Once == nil {
			l.kept.Once = map[string]time.Time{}
		}
		l.kept.Once[i.Key+" "+i.Person] = i.At
	}
	for n, o := range slices.Backward(l.kept.Items) {
		if i.Key == "" || o.Key != i.Key || o.Person != i.Person || o.Kind != i.Kind || o.Team != i.Team {
			continue
		}
		same := o.Sign() == i.Sign()
		switch {
		case o.Open() && same:
			return o, Same
		case o.Open():
			i.ID, i.At, i.Thread, i.Asked, i.Times = o.ID, o.At, o.Thread, i.At, o.Times+1
			if i.Kind == News { // whoever has read it is not called again by each new number
				i.Reads = o.Reads
			}
			l.kept.Items[n] = i
			l.saveLocked()
			return i, Changed
		case same && o.How == Answered:
			return o, Known
		}
		break
	}
	i.Times++
	l.addLocked(i)
	return i, New
}

// Reply is what the person answers to an item.
type Reply struct {
	Chose []string // of its Choices
	Text  string   // the same in words, as the page and the agent read it
	Sign  string   // of what was shown to them, see Item.Sign
}

// Took is what became of a reply.
type Took int

const (
	Counts  Took = iota
	Over         // on another device, or it is over
	Another      // it has changed since it was shown
	Absent
)

// Says ends an item with the answer of the person. Of two devices only one gives it.
func (l *List) Says(id string, r Reply, now time.Time) (Item, Took) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.loadLocked()
	at := l.atLocked(id)
	if at < 0 {
		return Item{}, Absent
	}
	o := &l.kept.Items[at]
	switch {
	case !o.Open():
		return *o, Over
	case o.Sign() != r.Sign:
		return *o, Another
	}
	o.Ended, o.How, o.Said, o.Chose, o.Trouble = now, Answered, r.Text, r.Chose, ""
	o.Owes = o.By != "" && o.Does == "" && o.Over != ByAsking
	l.saveLocked()
	return *o, Counts
}

// Did notes that what follows from an answer is done, or lets the item wait again and say why it could not be.
func (l *List) Did(id string, err error, now time.Time) {
	l.changes(id, func(o *Item) {
		if err == nil {
			o.Did = now
			return
		}
		o.waitsAgain()
		o.Trouble = err.Error()
	})
}

// Why something must not begin that cannot be done twice.
var (
	ErrBegun     = errors.New("it was made already")
	ErrUnwritten = errors.New("it could not be written down that it begins")
)

// Begins is for what follows from an answer and cannot be done twice. Without an error it may be done now: that it begins stands in the
// store then, and after a start nobody begins it again. After ErrUnwritten it can be tried once more.
func (l *List) Begins(id string, now time.Time) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.loadLocked()
	at := l.atLocked(id)
	if at < 0 || !l.kept.Items[at].Began.IsZero() {
		return ErrBegun
	}
	l.kept.Items[at].Began = now
	if !l.saveLocked() {
		l.kept.Items[at].Began = time.Time{}
		return ErrUnwritten
	}
	return nil
}

// Comes notes what came of it.
func (l *List) Comes(id, words string) { l.changes(id, func(o *Item) { o.Came = words }) }

// Reached notes that nobody is owed the answer any more: Agenity itself has done what it means.
func (l *List) Reached(id string) {
	l.changes(id, func(o *Item) { o.Owes = false })
}

// NotReached is why an answer waits again after a start.
const NotReached = "Agenity ended before your answer got to the agent. Please give it once more."

// owesLocked lets the answers wait again that no agent has got: Agenity ended between writing one down and sending it. It is asked
// when the list is read, so none of them is on its way. To send it from here could be the second time.
func (l *List) owesLocked() {
	for n := range l.kept.Items {
		if o := &l.kept.Items[n]; o.Owes && !o.Open() {
			o.waitsAgain()
			o.Trouble = NotReached
		}
	}
}

// Undone are the answers from which something follows that is not done yet: Agenity ended in the middle.
func (l *List) Undone(does string) []Item {
	return l.All(func(i Item) bool { return i.Does == does && does != "" && i.How == Answered && i.Did.IsZero() })
}

// TakesBack ends what was laid there with this key, because nobody needs it any more.
func (l *List) TakesBack(key, why string, now time.Time) []Item {
	return l.EndsAll(func(i Item) bool { return i.Key == key && key != "" && (i.Acts() || len(i.Choices) > 0) }, Closed, cmp.Or(why, "Nobody needs it any more."), now)
}

// changes does something with the item that has this ID, and is false when there is none.
func (l *List) changes(id string, do func(*Item)) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.loadLocked()
	at := l.atLocked(id)
	if at < 0 {
		return false
	}
	do(&l.kept.Items[at])
	l.saveLocked()
	return true
}

// apart is whether an item came to the person by itself. Then it stands in the Inbox alone: nothing jumps into a conversation (docs/adr/0065).
// Those of the versions before say no way on which they came, and stay in the history of the conversation in which they were read.
func (i Item) apart() bool {
	return i.Over != "" && !i.InChat && (Asks(i.Kind) || i.Kind == Look || i.Kind == News)
}

// Apart are the messages of such items that no conversation shows: the item itself, what was said below it, and the answer that was given there.
func (l *List) Apart() map[string]bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.loadLocked()
	all, given := map[string]bool{}, map[string]bool{}
	for _, i := range l.kept.Items {
		if !i.apart() {
			continue
		}
		all[i.ID], given[i.ID] = true, i.How == Answered
		for _, line := range i.Thread {
			all[line.ID] = true
		}
	}
	for message, to := range l.kept.Of {
		if given[to] {
			all[message] = true
		}
	}
	return all
}
