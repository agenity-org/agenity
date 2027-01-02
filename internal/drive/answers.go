package drive

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// This file owns whom an answer is for. Several people can write to one agent, and what the second of them writes goes into the turn
// that the first one has begun. So a turn can have several answers, and each of them is somebody's.
//
// An answer is said to its end when the model says other words and has called no tool in between: a program goes on after words without a
// call only because a new message is there. Such an answer is an event of its own (said.all), stored before the first word of the next
// one. The last answer of a turn stands in its end.
//
// It is for everybody whose message the model had by then and who had no answer yet. When a message came while a tool ran, the
// next answer is for both, for it is the first one after both.

// words are an answer, or its beginning.
type words struct {
	about  string // its ID
	from   int64  // where it begins in all that has this ID: words before and behind a call can have the same one
	text   string
	size   int
	behind bool // a call of a tool has come behind it
	given  bool // it stands in an event said.all
}

// mostSaid is how much of an answer is kept beside the log, for the event that has all of it: its beginning.
const mostSaid = 64 << 10

// isNew is whether words with this ID are another answer than these.
func (w *words) isNew(id string) bool { return w.about != id || w.behind }

func (w *words) grows(text string) {
	if w.size == len(w.text) { // else it would go on behind a hole
		most := min(mostSaid-len(w.text), len(text))
		for most > 0 && most < len(text) && !utf8.RuneStart(text[most]) {
			most--
		}
		w.text += text[:most]
	}
	w.size += len(text)
}

func (w *words) data(who []Asker) AnswerData {
	d := AnswerData{For: who}
	if w.size > len(w.text) {
		d.Size = w.size
	}
	return d
}

// asks adds a message to those that wait for an answer. What Agenity itself says to an agent wants none, but the people do who wait for what
// comes of it: each of them is one that waits.
func (t *talk) asks(all []Asker, id string, from ToldData, read time.Time) []Asker {
	if from.From == "daemon" {
		for i, one := range from.For {
			all = t.asks(all, fmt.Sprintf("%s#%d", id, i+1), one, read)
		}
		return all
	}
	if from.From == "" || slices.ContainsFunc(all, func(a Asker) bool { return a.ID == id }) {
		return all
	}
	return append(slices.Clone(all), Asker{ID: id, ToldData: from, Read: cmp.Or(read, t.time())})
}

// of is whether somebody waits because of this message, see asks.
func (a Asker) of(id string) bool { return a.ID == id || strings.HasPrefix(a.ID, id+"#") }

// worksFor are those who wait for what the agent does at this moment: whom its next words are for, and whoever has written into the turn since.
func (t *talk) worksFor() []Asker {
	if t.st.Turn == nil {
		if len(t.st.Helpers) == 0 {
			return nil
		}
		return t.st.Helped
	}
	who := t.forWhom(t.maybeFor())
	for _, o := range t.st.Owes {
		if o.Stands == inTurn {
			who = t.asks(who, o.ID, o.data(), o.Went)
		}
	}
	return who
}

// isAsked notes who waits for an answer of a turn that begins.
func (t *talk) isAsked(on *turn, from ToldData) {
	if on.Own { // it speaks of what its helpers have found
		on.For = slices.Clone(t.st.Helped)
		return
	}
	on.For, t.st.Left = t.asks(t.st.Left, on.ID, from, t.time()), nil
}

// isHelped notes for whom a helper works that begins now.
func (t *talk) isHelped() {
	if len(t.st.Helpers) == 0 {
		t.st.Helped = nil
	}
	if on := t.st.Turn; on != nil {
		for _, a := range append(slices.Clone(on.Had), on.For...) {
			if !slices.ContainsFunc(t.st.Helped, func(is Asker) bool { return is.ID == a.ID }) {
				t.st.Helped = append(slices.Clone(t.st.Helped), a)
			}
		}
	}
}

// maybe are the messages in the turn of which nobody knows whether the model has them: those that went in before the newest words began,
// and all behind which anything new was said.
type maybe struct{ words, any []Asker }

func (t *talk) maybeFor() (is maybe) {
	for _, o := range t.st.Owes {
		if o.Stands != inTurn || !o.Since {
			continue
		}
		if is.any = t.asks(is.any, o.ID, o.data(), o.Went); o.At != "" && o.At == t.said.about {
			is.words = t.asks(is.words, o.ID, o.data(), o.Went)
		}
	}
	return is
}

// forWhom are those that the newest words are for: who waits for an answer, and who can have asked before they began. When there is nobody, those
// who had the one before. While the program is busy with a turn of its own, the words are not yet to the message that waits.
func (t *talk) forWhom(is maybe) []Asker {
	on := t.st.Turn
	who := on.For
	if on.Busy {
		who = slices.Clone(t.st.Helped)
		for _, a := range on.For {
			if !a.of(on.ID) {
				who = t.asks(who, a.ID, a.ToldData, a.Read)
			}
		}
	}
	for _, a := range is.words {
		who = t.asks(who, a.ID, a.ToldData, a.Read)
	}
	for _, others := range [][]Asker{is.any, on.Had} {
		if len(who) == 0 {
			who = others
		}
	}
	return who
}

// saidAll notes that the newest words are an answer that has come to its end.
func (t *talk) saidAll() {
	on := t.st.Turn
	if on == nil || !t.gives() {
		return
	}
	if on.Busy {
		on.For = slices.DeleteFunc(slices.Clone(on.For), func(a Asker) bool { return !a.of(on.ID) })
		return
	}
	on.Had, on.For = t.forWhom(t.maybeFor()), nil
}

// callsBehind notes that a call of a tool comes behind the newest words. They are the beginning of something then, and no answer. But when a message
// went into the turn they can also have been the whole answer to the one before, with a call for the new one behind them: nothing
// tells the two apart (docs/adr/0041). So whoever waits reads them, and waits on.
func (t *talk) callsBehind() {
	if t.said.about == "" || t.said.behind || t.replay != nil && t.replay.said != t.said.about {
		return
	}
	if t.replay == nil && t.st.Turn != nil && t.st.which(inTurn) >= 0 {
		t.gives()
	}
	t.said.behind = true
}

// gives puts the newest words into the log as an answer, once.
func (t *talk) gives() bool {
	if t.said.given || t.said.behind || strings.TrimSpace(t.said.text) == "" {
		return false
	}
	t.said.given = true
	t.add(SaidAll, fmt.Sprintf("all:%s:%d", t.said.about, t.said.from), t.said.about, t.said.text, t.said.data(t.forWhom(t.maybeFor())))
	return true
}

// lastWords are those of a turn that is over, and for whom they are. Words before the last call of a tool are the answer when none came
// behind it. Who has none when the turn was cut off or failed, has the next one.
func (t *talk) lastWords(reason string, is maybe) (text string, of AnswerData) {
	on := t.st.Turn
	if !t.said.given {
		text = t.said.text
	}
	of = t.said.data(t.forWhom(is))
	if reason == Cut || reason == Broke {
		t.st.Left = on.For
	}
	if on.Own && len(t.st.Helpers) == 0 {
		t.st.Helped = nil
	}
	return text, of
}
