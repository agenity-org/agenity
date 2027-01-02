package drive

import (
	"cmp"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"
)

// This file owns each message from the moment that somebody has written it until something proves that the program has read it.
// state.Owes is the one list of them, in the order in which they came, and nothing outside of this file changes it. A message leaves
// it only through settles, and then the log says why: the end of the turn that it began, read, or not.taken. When the whole conversation is
// given up, givesUp takes all of them out.
//
//	stands   what happens                                      then
//	waits    no turn runs                                      began
//	         a turn runs that takes messages, and it says
//	         something or a call runs                          offered
//	offered  the program says that it went in                  in
//	         it says no, or that no turn runs                  waits
//	         the program dies: it says all again               read, or waits (once more)
//	in       words that prove it                               read
//	         the turn ends by itself, and a call ended since   read
//	         the turn ends in another way, or without one      waits (once more)
//	         a turn of the program's own can have ended        waits (once more)
//	         the program dies: it says all again               read, or waits (once more)
//	began    the turn ends                                     the log has its end
//	         the program was busy with a turn of its own       began, and is given again when that is over
//	         the program dies, and has kept or answered it     the log has its end (cut)
//	         the program dies, and has not                     began, and is given again; not.taken after the third time
//	each     Agenity or the line dies                          the same: the list lies in the log, and the program is asked again
//	         no program opens the conversation any more        the log has its end (cut) when words had come, else taken.back
//
// While an offer has no answer no turn begins. So what went in always went into the turn that runs, whatever dies in between.
//
// A message that goes into a turn is read by the next call of the model, and nothing on the wire says when that begins.
// So it goes in only while an answer is there: the next call then begins after it. Before the first word it would be open whether that
// answer is one to the message, and waiting costs nothing, because the model has been asked by then.
// Afterwards the words say it. Each answer of a model has its own ID, so words with a new one belong to an answer
// that began after the one before, and any text after the last call of a tool has ended belongs to a new one too. What proves
// nothing: a call of a tool, because one answer can have several, and what the model thinks, because that has an ID of its own
// in the same answer. Nor do the first words of an answer: the program can have said them before the message came, because its
// yes to an offer overtakes the words that are on their way (docs/adr/0041).

// Where a message stands.
const (
	waits     = ""        // the program does not have it, or is to have it once more
	isOffered = "offered" // it is being put into the turn that runs
	inTurn    = "in"      // it went into that, and nothing proves yet that the model has read it
	began     = "began"   // the turn that runs began with it
)

// owed is a message that nothing proves to be read.
type owed struct {
	Message
	Stands string `json:"stands,omitempty"`
	Again  int    `json:"again,omitempty"` // so often it was given before, and nobody knows whether it was read

	// Of one that went into a turn.
	At     string    `json:"at,omitempty"`     // the words that went on after it had come, or the first ones since. "": none yet
	Sure   bool      `json:"sure,omitempty"`   // those were still being said after it had come, so the next answer is one to it too
	Since  bool      `json:"since,omitempty"`  // something new has come, be it of that answer or of another
	Ended  bool      `json:"ended,omitempty"`  // since then the model was asked once more, be it with this message or just before it
	Called bool      `json:"called,omitempty"` // no call of a tool runs any more, and the last one has ended after the message came
	Went   time.Time `json:"went,omitzero"`    // when it went in
}

// overtakes is how long the yes of a program to an offer can be ahead of what it had done before. What ended within that time can have
// ended before the message came.
var overtakes = time.Second

// surely is whether what we hear now has happened after the message went in. What the carrier had already when Agenity came, or when its
// line was back, can be older than its coming says.
func (t *talk) surely(o *owed) bool {
	return (t.expect == 0 || t.expect-1 > t.older) && t.time().Sub(o.Went) > overtakes
}

// MaybeKnown stands before a message that the program is given once more. Its model has all in its conversation, so it can
// tell what Agenity cannot.
const MaybeKnown = "[agenity: You may have had this message before. It came while you worked on something that then ended. If you have done already what it says, say that in one line, and do nothing twice.]\n"

// given is a message as the program gets it. Each time has words of its own, because after a death the program says its messages
// again without a name of ours, and then nothing else tells one time from the other.
func (o owed) given() string {
	switch {
	case o.Again == 0:
		return o.Text
	case o.Again == 1:
		return MaybeKnown + o.Text
	}
	return strings.Replace(MaybeKnown, "[agenity:", fmt.Sprintf("[agenity, time %d:", o.Again+1), 1) + o.Text
}

// offer names this time that the message is put into a turn. The carrier gives on once what has one name, and
// the same message can be put into a later turn too.
func (m Message) offer() string { return nthName(m.ID, m.Before) }

func nthName(id string, before int) string {
	if before == 0 {
		return id
	}
	return fmt.Sprintf("%s#%d", id, before+1)
}

func (m Message) data() ToldData {
	return ToldData{From: m.From, Talk: m.Talk, Person: m.Person, At: m.Told, For: m.For}
}

// takes puts a message of somebody into the list. The same one comes in once.
func (t *talk) takes(m Message) {
	if t.told[m.ID] {
		return
	}
	t.told[m.ID] = true
	m.Text, m.Says = clean(m.Text), clean(m.Says)
	if !strings.Contains(m.Text, m.ID) { // the program says its messages again without a name of ours, and two people can write the same words
		m.Text = "[message " + m.ID + "]\n" + m.Text
	}
	e := Event{ID: "told:" + m.ID, At: t.time(), Kind: Told, About: m.ID, Text: m.Text}
	d := m.data()
	d.Says, m.Says, m.Told = m.Says, "", cmp.Or(m.Told, e.At) // one that an earlier conversation still owed keeps its time
	e.Data, _ = json.Marshal(d)
	t.events = append(t.events, e)
	t.st.Owes = append(t.st.Owes, owed{Message: m})
}

// which is the first message that stands so, -1 when none does.
func (st *state) which(stands string) int {
	return slices.IndexFunc(st.Owes, func(o owed) bool { return o.Stands == stands })
}

// waiting is how many the program does not have yet.
func (st *state) waiting() (n int) {
	for _, o := range st.Owes {
		if o.Stands == waits || o.Stands == isOffered {
			n++
		}
	}
	return n
}

// stands notes where a message stands from now on. What was known of the turn before says nothing about the next one.
func (t *talk) stands(i int, where string) {
	t.st.Owes[i] = owed{Message: t.st.Owes[i].Message, Stands: where, Again: t.st.Owes[i].Again}
	t.changed = true
}

// settles takes a message out. why is the kind of the event that says it, "" for the one that began a turn: there it is the end of that.
func (t *talk) settles(i int, why, says string) {
	if m := t.st.Owes[i].Message; why != "" {
		d := m.data()
		if why == NotTaken { // somebody has to be told which one that was
			d.Says = t.a.wrote(t.id, m)
		}
		if t.add(why, why+":"+m.ID, m.ID, says, d); why == WasRead && t.st.Turn != nil {
			t.st.Turn.For = t.asks(t.st.Turn.For, m.ID, m.data(), t.st.Owes[i].Went)
		}
	}
	t.st.Owes, t.changed = slices.Delete(t.st.Owes, i, i+1), true
}

// each goes through those that stand so. do says whether that one was settled.
func (t *talk) each(stands string, do func(i int) (settled bool)) {
	for i := 0; i < len(t.st.Owes); {
		if t.st.Owes[i].Stands != stands || !do(i) {
			i++
		}
	}
}

// givesNext gives the program the next message, when it can take one.
func (t *talk) givesNext() {
	i := t.st.which(waits)
	if t.st.Stage != stageOpen || i < 0 || t.st.which(isOffered) >= 0 {
		return
	}
	switch on := t.st.Turn; {
	case on == nil:
		m := t.st.Owes[i].Message
		t.stands(i, began)
		t.beginTurn(&turn{ID: m.ID}, m.data())
		t.prompts()
	case t.st.Can.Steer && on.Says && (on.Own || on.Took) && !on.Busy && !on.Over && !on.Off && on.Faults < mostFaults:
		t.stands(i, isOffered)
		t.offers(t.st.Owes[i])
	}
}

// prompts gives the program the message that began the turn.
func (t *talk) prompts() {
	if i := t.st.which(began); i >= 0 {
		id := t.st.Turn.call()
		t.tell(id, call(id, "session/prompt", map[string]any{"sessionId": t.st.Session, "prompt": textBlock(t.st.Owes[i].given())}))
	}
}

// offers puts a message into the turn that runs, or asks again what became of it: the program gets it once.
func (t *talk) offers(o owed) {
	id := "steer:" + o.offer()
	t.tell(id, call(id, steering, map[string]any{"sessionId": t.st.Session, "prompt": textBlock(o.given())}))
}

// steering is what OpenCode and the adapter of Codex call it.
const steering = "_session/steering"

// joined is what the program says to an offer.
func (t *talk) joined(offer string, says message) {
	i := slices.IndexFunc(t.st.Owes, func(o owed) bool { return o.Stands == isOffered && o.offer() == offer })
	if i < 0 {
		return // it was said already
	}
	var is struct {
		Outcome string `json:"outcome"`
	}
	_ = fits(says.Result, &is)
	t.st.Owes[i].Before++ // the next one is another offer
	switch m := t.st.Owes[i].Message; {
	case says.Error != nil && says.Error.Code == noSuchMethod:
		t.stands(i, waits)
		t.st.Can.Steer = false
	case says.Error != nil: // nobody knows whether it has kept it. After some of them the message has a turn of its own
		t.onceMore(i)
		if t.st.Turn != nil {
			t.st.Turn.Faults++
		}
	case is.Outcome == "injected":
		if t.st.Turn == nil { // the program has begun one by itself, and has not said a word in it
			t.begins()
		}
		t.stands(i, inTurn)
		t.st.Owes[i].Went = t.time()
		t.add(SteeredNow, "joined:"+offer, m.ID, "", m.data())
	default:
		if t.stands(i, waits); t.st.Turn != nil && (t.st.Turn.Own || t.st.Turn.Busy) {
			t.st.Turn.Over = true // its last words can still be on their way. When nothing comes any more, the program is asked, see looks
			return
		}
		t.isFree()
	}
}

// writes notes a piece of a text: of words that the model says, or of what it thinks. id is "" when the program gives none, and
// begins is whether it is the first piece.
func (t *talk) writes(words bool, id string, begins bool) {
	t.st.Turn.Says = true
	words = words && id != ""
	t.each(inTurn, func(i int) bool {
		o := &t.st.Owes[i]
		switch {
		case id != "" && !begins:
			if words && o.At == "" && !o.Since { // that answer has not ended yet, so it cannot be one to the message
				o.At = id
			}
			o.Sure = o.Sure || words && o.At == id && t.surely(o)
			return false
		case o.Called || words && o.Sure && o.At != id:
			t.settles(i, WasRead, "")
			return true
		}
		if o.Since = true; words { // the call for these can have begun just before the message came, but not the one behind them
			o.Ended = o.Ended || o.At != "" && o.At != id
			o.At, o.Sure = id, o.Ended
		}
		return false
	})
}

// hasCalled notes that the model has called a tool (more), and that a call has ended.
func (t *talk) hasCalled(more, ended bool) {
	t.st.Turn.Says = !ended || len(t.st.Open) > 0 // else the model is asked, and has not said a word yet
	t.each(inTurn, func(i int) bool {
		o := &t.st.Owes[i]
		o.Since, o.Ended = o.Since || more, o.Ended || ended
		o.Called = o.Called || ended && len(t.st.Open) == 0 && t.surely(o)
		return false
	})
}

// passes looks at what went into a turn that is over. What comes out of a call goes to the model, together with all messages that are
// there. So one that a call has followed was read, when the turn ended by itself. For any other one nobody knows: the program looks for
// the last time before it ends, and a message can come just after that, and still before we hear the last words.
func (t *talk) passes(byItself bool) {
	t.each(inTurn, func(i int) bool {
		if byItself && t.st.Owes[i].Ended {
			t.settles(i, WasRead, "")
			return true
		}
		t.onceMore(i)
		return false
	})
}

// mayBeAnother is for a turn that the program began by itself. It says neither its end nor the beginning of the next one. So where one can
// have ended, words that come later prove nothing about what went in before.
func (t *talk) mayBeAnother() {
	if on := t.st.Turn; on != nil && (on.Own || on.Busy) {
		t.passes(false)
	}
}

func (t *talk) onceMore(i int) {
	t.st.Owes[i].Again++
	t.stands(i, waits)
}

// afterDeath looks what became of the messages that the last program was given while a turn ran. When the new one says all
// once more, it says it in the order in which its model has read it.
func (t *talk) afterDeath(was *replay) {
	for _, stands := range []string{inTurn, isOffered} {
		t.each(stands, func(i int) bool {
			o := t.st.Owes[i]
			_, answered := was.has(o.given())
			switch {
			case answered:
				if stands == isOffered {
					t.add(SteeredNow, "joined:"+o.offer(), o.ID, "", o.data())
				}
				t.settles(i, WasRead, "")
			case t.st.How == "new": // that program knows nothing of all that
				t.stands(i, waits)
			default:
				t.onceMore(i)
			}
			return answered
		})
	}
}

// begunBefore looks what became of the turn that ran when the last program died, and says how it ended, "" when it goes on.
func (t *talk) begunBefore(was *replay) (reason string) {
	on, i := t.st.Turn, t.st.which(began)
	if i < 0 {
		return Cut // the program began it by itself
	}
	kept, _ := was.has(t.st.Owes[i].given())
	// It had the message, and it can have done half of it. A copy of the conversation that came along with a new container can be from
	// before that: whoever hears that it was cut off hears its order once more, with the reason.
	if kept || t.st.answers() {
		if on.Off && !on.Busy { // it was to end, and nobody wants the agent to go on
			return Cancelled
		}
		return Cut
	}
	if on.Took && !on.Busy { // else it cannot have died of it
		on.Tries++
	}
	if on.Tries >= mostTries { // it dies of it
		t.settles(i, NotTaken, fmt.Sprintf("My program has ended %d times when it was given this, so other words can help.", on.Tries))
		return Broke
	}
	if on.Shown || was == nil && on.Took { // nobody can know what it has done: it was in a turn of its own, or can have been
		t.st.Owes[i].Again++
	}
	on.Took, on.Busy, on.Over, on.Shown, on.Says, on.Off = false, false, false, false, false, false
	t.prompts()
	return ""
}

// answers is whether the program has said something to the message that began the turn. That it took it alone says nothing: a program that
// is dying takes a message too, and nobody reads it. And while it is in a turn of its own, or can be, what it says can be of that one.
func (st *state) answers() bool {
	on := st.Turn
	return on.Shown && on.Took && !on.Busy && !st.Stirs
}

// isFree is said by the program: no turn runs there.
func (t *talk) isFree() {
	switch on := t.st.Turn; {
	case on == nil:
	case on.Own:
		t.endTurn(Done)
	case on.Busy: // its own is over, and it has not taken the message that is to begin this one
		t.passes(false)
		t.said.behind = false // nothing comes behind the last call, so these words are its answer
		t.saidAll()
		t.said = words{}
		on.Busy, on.Took, on.Off, on.Over, on.Shown, on.Says = false, false, false, false, false, false
		on.Before++
		t.prompts()
	default: // the end is on its way
		on.Over = true
		t.hasToEnd()
	}
	t.changed = true
}

// has says whether the program has kept a message, and whether its model has said something after it.
func (r *replay) has(text string) (kept, answered bool) {
	if r == nil {
		return false, false
	}
	i := slices.Index(r.users, clean(text))
	return i >= 0, i >= 0 && i < r.answered
}

// userSaid looks whether a message that is said again is one of those of which we do not know
// whether the program got them.
func (t *talk) userSaid() {
	r := t.replay
	text := r.user.text
	r.user.id, r.user.text = "", ""
	if text != "" && slices.ContainsFunc(t.st.Owes, func(o owed) bool { return o.Stands != waits && o.given() == text }) {
		r.users = append(r.users, text)
	}
}

// givesUp leaves nothing open in a conversation with which no program goes on: its agent works on another way. all are the messages to which
// the program has said nothing, for somebody who brings them there. cut is whether it was working on something. That ends here, and the agent
// has to hear that it was cut off.
func (t *talk) givesUp() (all []Message, cut bool) {
	t.losesHelpers()
	if on := t.st.Turn; on != nil && (on.Own || t.st.answers()) {
		if cut = !on.Off; cut {
			t.endTurn(Cut)
		} else {
			t.endTurn(Cancelled) // nobody wants it to go on
		}
	}
	for _, o := range t.st.Owes {
		t.add(TakenBack, TakenBack+":"+o.ID, o.ID, "It gets that in its terminal.", o.data())
		o.Text, o.Says = o.given(), t.a.wrote(t.id, o.Message)
		all = append(all, o.Message)
	}
	t.st.Turn, t.st.Owes, t.st.Left, t.st.Helped, t.changed = nil, nil, nil, nil, true // whoever waits gets the answer from there
	return all, cut
}
