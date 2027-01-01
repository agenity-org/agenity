package runtime

import (
	"regexp"
	"slices"
	"strings"
	"time"
)

// While an agent is in the middle of a step it reads nothing, and the person waits. So Agenity gives a
// first answer out of what the daemon knows (docs/adr/0031). Here is what the runtime has for that: how
// long the steps of an agent take, measured, and the way to Agenity itself and back.

const (
	// keepsSteps is how many of the last steps count, and fewSteps from how many on a person hears how long they take.
	keepsSteps = 20
	fewSteps   = 3
)

// Pace is how long the steps of an agent take.
type Pace struct {
	Since time.Time     // the one that runs now began then, zero when none does or when its program does not say it
	Takes time.Duration // the middle one of the last ones, 0 while there are not enough
	Of    int           // of so many
}

// PaceOf is that of an agent, as its program has said it. The person never hears a time that was not measured.
func (r *Runtime) PaceOf(agent string) (p Pace) {
	r.mu.Lock()
	defer r.mu.Unlock()
	d := r.wantedLocked(agent)
	if d == nil {
		return p
	}
	p.Since = d.work.Turn
	if p.Of = len(d.lasted); p.Of >= fewSteps {
		all := slices.Sorted(slices.Values(d.lasted))
		p.Takes = all[len(all)/2]
	}
	return p
}

// tookLocked notes how long the step was that ends now. A question that is answered in a moment is no step.
func tookLocked(d *desired) {
	if long := time.Since(d.work.Turn); !d.work.Turn.IsZero() && long >= 5*time.Second {
		d.lasted = append(d.lasted, long)
		d.lasted = d.lasted[max(len(d.lasted)-keepsSteps, 0):]
	}
}

// AsksItselfFirst lets Agenity itself answer what a person has just asked an agent that is at work.
// facts is all that it may say, in one line. said gets its words, or "-" when it has nothing to say. It
// gets none when Agenity ends, or comes to the question only after the time that it has. The words stand
// in no chat by themselves. false when there is nobody to ask. That is so, too, while it speaks with somebody else: it
// would have to begin a conversation of this person's, and that takes longer than they wait.
func (r *Runtime) AsksItselfFirst(person, agent, question, facts string, within time.Duration, said func(words string)) bool {
	if on, runs, _ := r.ItselfState(person); !on || !runs || !r.itselfIsWith(person) {
		return false
	}
	is, _ := r.Standing(agent)
	h := Heard{From: agent, Lead: is.Leads(), Team: is.Team, Text: question, At: r.PersonsClock(person), Person: person, first: &first{facts, time.Now().Add(within), said}}
	if persons, only := r.OnlyFor(agent); only && slices.Contains(persons, person) { // else facts has none of its words
		h.only = &persons
	}
	r.HearsItself(h)
	return true
}

func (r *Runtime) itselfIsWith(person string) bool {
	if !r.several() || r.onInstead() {
		return true
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	d := r.desired[itselfID]
	return d != nil && d.spec.with == person && d.spec.For == person
}

// first is what belongs to a question that Agenity answers in place of an agent.
type first struct {
	facts string
	until time.Time // later nobody waits for it any more
	said  func(words string)
}

// asks are the marks that end a question, and words that begin one: what somebody says aloud has no marks.
var asks = regexp.MustCompile(`(?i)[?？؟](?:[\s"'”»)*_]|$)|^\W*(?:how|what|when|why|who|where|which|is|are|does|did|can|could|would|has|shall|should|do (?:you|we|they|i)|(?:have|may|will) (?:you|we|they|i|it))\b`)

// IsQuestion is whether the person asks something, so that they wait for an answer.
func IsQuestion(text string) bool { return asks.MatchString(strings.TrimSpace(text)) }
