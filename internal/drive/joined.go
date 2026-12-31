package drive

import (
	"fmt"
	"strings"
)

// A message that goes into a turn is read by the next call of the model, and nothing on the wire says when that begins.
// Afterwards the words say it. Each answer of a model has its own ID, so words with a new one belong to an answer
// that began after the one before, and any text after the last call of a tool has ended belongs to a new one too. What proves
// nothing: a call of a tool, because one answer can have several, and what the model thinks, because that has an ID of its own
// in the same answer. Until there is a proof a message counts as not read. When the turn ends before that, the
// message gets a turn of its own (docs/adr/0041).

// joined is a message that went into the turn that runs, and of which nothing shows yet that the model has read it.
type joined struct {
	Message
	At     string `json:"at,omitempty"`     // the words that went on after it had come, or the first ones since. "": none yet
	Since  bool   `json:"since,omitempty"`  // something new has come, be it of that answer or of another
	Called bool   `json:"called,omitempty"` // no call of a tool runs any more since then
}

// maybeKnown stands before a message that the program is given once more. Its model has all in its conversation, so it can
// tell what Agenity cannot.
const maybeKnown = "[agenity: You may have had this message before. It came while you worked on something that then ended. If you have done already what it says, say that in one line, and do nothing twice.]\n"

// again is a message as the program gets it once more.
func (m Message) again() Message {
	if !strings.HasPrefix(m.Text, maybeKnown) {
		m.Text = maybeKnown + m.Text
	}
	return m
}

// offer names this time that the message is put into a turn. The carrier gives on once what has one name, and
// the same message can be put into a later turn too.
func (m Message) offer() string {
	if m.Before == 0 {
		return m.ID
	}
	return fmt.Sprintf("%s#%d", m.ID, m.Before+1)
}

// writes notes a piece of a text: of words that the model says, or of what it thinks. id is "" when the program gives none, and
// begins is whether it is the first piece.
func (on *turn) writes(words bool, id string, begins bool) {
	words = words && id != ""
	if id != "" && !begins {
		for i, j := range on.Joined {
			if words && j.At == "" && !j.Since { // that answer has not ended yet, so it cannot be one to the message
				on.Joined[i].At = id
			}
		}
		return
	}
	var rest []joined
	for _, j := range on.Joined {
		if j.Called || words && j.At != "" && j.At != id {
			continue // it has read that
		}
		if j.Since = true; words {
			j.At = id
		}
		rest = append(rest, j)
	}
	on.Joined = rest
}

// calls notes that the model has called a tool (more), and that none runs any more (over).
func (on *turn) calls(more, over bool) {
	for i := range on.Joined {
		on.Joined[i].Since = on.Joined[i].Since || more
		on.Joined[i].Called = on.Joined[i].Called || over
	}
}

// unread are the messages that need a turn of their own when this one ends.
func (on *turn) unread(reason string) (all []Message) {
	for _, j := range on.Joined {
		// A turn that ends by itself has looked for messages after each answer. So only one that nothing has
		// followed came too late.
		if reason != Done || !j.Since {
			all = append(all, j.again())
		}
	}
	return all
}

// comeNext puts messages before all that waits.
func (t *talk) comeNext(all []Message) {
	var first []waiting
	for _, m := range all {
		first = append(first, waiting{Message: m})
	}
	t.st.Queue = append(first, t.st.Queue...)
}

// afterReplay looks what became of the messages that were put into a turn whose program has died. When that says all
// once more, it says it in the order in which its model has read it.
func (t *talk) afterReplay(was *replay) {
	var unread []Message
	if on := t.st.Turn; on != nil {
		for _, j := range on.Joined {
			if _, answered := was.has(j.Text); !answered {
				unread = append(unread, j.Message)
			}
		}
		on.Joined = nil
	}
	var rest []waiting
	for _, w := range t.st.Queue {
		if w.Joins { // nobody knows whether it went in
			if _, answered := was.has(w.Text); answered {
				t.add(SteeredNow, "joined:"+w.offer(), w.ID, "", ToldData{From: w.From, Talk: w.Talk, Person: w.Person})
				continue
			}
			unread = append(unread, w.Message)
			continue
		}
		rest = append(rest, w)
	}
	t.st.Queue = rest
	if t.st.How != "new" { // else the program knows nothing of all that
		for i := range unread {
			unread[i] = unread[i].again()
		}
	}
	t.comeNext(unread)
}

// has says whether the program has kept a message, and whether its model has said something after it.
func (r *replay) has(text string) (kept, answered bool) {
	if r == nil {
		return false, false
	}
	for i, one := range r.users {
		if one == clean(text) {
			return true, i < r.answered
		}
	}
	return false, false
}
