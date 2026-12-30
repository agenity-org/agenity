package runtime

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

// Who the people are says internal/people (docs/adr/0029). Here a person is an ID, and "" is the first
// one: all that was written down before there were others is theirs.

// People is what the runtime has to know of them. Without it there is one person.
type People interface {
	NameOf(id string) string // how the others see somebody
	Several() bool
}

// NoPerson has the conversation of Agenity itself with the agents, as soon as there are several people. It
// is the ID of nobody.
const NoPerson = "-"

// KnowPeople says who they are.
func (r *Runtime) KnowPeople(p People) {
	r.itself.mu.Lock()
	defer r.itself.mu.Unlock()
	r.itself.people = p
}

// NameOfPerson is how a person is called when there are several, else "".
func (r *Runtime) NameOfPerson(id string) string {
	r.itself.mu.Lock()
	p := r.itself.people
	r.itself.mu.Unlock()
	if p == nil || id == NoPerson || !p.Several() {
		return ""
	}
	return p.NameOf(id)
}

// Each person has their own conversation with Agenity itself. It stands in a Talk of its own, and is private: a
// Talk of a project everybody reads.

// ItselfTeam is the Talk of that. No team can have such a name, see CheckName.
func ItselfTeam(person string) string {
	if person == "" {
		return Itself
	}
	return Itself + "/" + person
}

// ItselfTalkOf says whose conversation with Agenity itself stands in a Talk. private is false for every other Talk.
func ItselfTalkOf(team string) (person string, private bool) {
	if team == Itself {
		return "", true
	}
	return strings.CutPrefix(team, Itself+"/")
}

// whoseLocked is in whose conversation Agenity hears something. What agents write to it belongs to nobody's as soon as
// there are several people: its answer goes to an agent, and must hold no word of a person. The caller holds
// itself.mu.
func (t *itself) whoseLocked(h Heard) string {
	if !h.forPerson() && t.people != nil && t.people.Several() {
		return NoPerson
	}
	return h.Person
}

// ItselfSpeaksFor is on whose word it does something now, NoPerson when it is an agent's.
func (r *Runtime) ItselfSpeaksFor() string {
	r.itself.mu.Lock()
	defer r.itself.mu.Unlock()
	return r.itself.nowLocked()
}

// nowLocked is whose turn runs, NoPerson when it is nobody's.
func (t *itself) nowLocked() string {
	if len(t.now) > 0 {
		return t.whoseLocked(t.now[0])
	}
	return t.whoseLocked(Heard{From: Itself})
}

// speaksWithLocked is who hears what Agenity has to say about itself: whom it answers, or is about to.
func (t *itself) speaksWithLocked() string {
	for _, h := range slices.Concat(t.now, t.waits) {
		if h.forPerson() {
			return h.Person
		}
	}
	return ""
}

func (t *itself) speaksWith() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.speaksWithLocked()
}

// startsWith is whose conversation the next start begins: that of whoever has waited longest, else the same one as
// before.
func (t *itself) startsWith() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	if next := slices.Concat(t.now, t.waits); len(next) > 0 {
		t.with = t.whoseLocked(next[0])
	}
	return t.with
}

// ItselfScreen is the ID of the run of Agenity itself, when it is the conversation of this person. ok is false when
// it speaks with somebody else: its screen shows their words.
func (r *Runtime) ItselfScreen(person string) (run string, ok bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	d := r.desired[itselfID]
	return r.itselfRunsLocked(), d == nil || d.spec.with == person || d.spec.with == NoPerson
}

// personLeavesItself forgets what somebody who was taken out has said to Agenity: nothing more happens on their word.
func (r *Runtime) personLeavesItself(person string) {
	t := &r.itself
	t.mu.Lock()
	defer t.mu.Unlock()
	t.waits = slices.DeleteFunc(slices.Clone(t.waits), func(h Heard) bool { return h.forPerson() && h.Person == person })
	delete(t.said, person)
	delete(t.clocks, person)
}

// PersonLeft is for somebody who was taken out. What they have said to the agents stays.
func (r *Runtime) PersonLeft(person string) {
	if person == "" || person == NoPerson {
		return
	}
	r.personLeavesItself(person)
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, d := range r.desired {
		if slices.Contains(d.through, person) {
			d.through = without(d.through, person)
			_ = r.saveLocked(d)
		}
	}
}

// ─── whom an agent answers through Agenity ───────────────────────

// AnswersThroughItself notes that this person has written to this agent through Agenity itself:
// until they write to it directly, Agenity hears what it tells the person and tells them in short.
func (r *Runtime) AnswersThroughItself(agent, person string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if d := r.wantedLocked(agent); d != nil && !slices.Contains(d.through, person) {
		d.through = append(slices.Clone(d.through), person)
		_ = r.saveLocked(d)
	}
}

// ToldThroughItself says whether Agenity itself tells this person what this agent writes.
func (r *Runtime) ToldThroughItself(agent, person string) bool {
	_, runs, _ := r.ItselfState()
	r.mu.Lock()
	defer r.mu.Unlock()
	d := r.wantedLocked(agent)
	return runs && d != nil && slices.Contains(d.through, person)
}

// savedThrough is how that is saved. A version before knows the first person alone.
func (d *desired) savedThrough() (first bool, others []string) {
	return slices.Contains(d.through, ""), without(d.through, "")
}

func (s savedSpec) throughOf() (all []string) {
	if s.Through {
		all = []string{""}
	}
	return append(all, s.ThroughOf...)
}

// ─── who said yes ────────────────────────────────────────────────

// hears notes that somebody has written to the lead since it proposed the plan.
func (p *Plan) hears(person string) {
	if p.Heard.IsZero() {
		p.Heard = time.Now().UTC()
	} else if len(p.Voices) == 0 {
		p.Voices = []string{""} // a version before has heard the first person, and there was no other
	}
	if !slices.Contains(p.Voices, person) {
		p.Voices = append(slices.Clone(p.Voices), person)
	}
}

// whoAnswers is who has answered a plan. Of several who have written to the lead since it proposed the plan, the lead
// says who it was, by the name that stands at the message: it can name nobody else.
func (r *Runtime) whoAnswers(p *Plan, named string) (string, error) {
	switch len(p.Voices) {
	case 0:
		if p.Heard.IsZero() {
			return NoPerson, nil // the lead notes a no, or fewer helpers, and nobody has written to it
		}
		return "", nil // in a version before there was only the first person
	case 1:
		return p.Voices[0], nil
	}
	var names []string
	for _, id := range p.Voices {
		name := r.NameOfPerson(id)
		if name == "" { // the others were taken out: only one is left who can have said it
			return "", nil
		}
		if strings.EqualFold(strings.TrimSpace(named), name) {
			return id, nil
		}
		names = append(names, fmt.Sprintf("%q", name))
	}
	return "", fmt.Errorf("who: several people have written to you since you proposed the plan. Whose answer is it? Name one of %s", strings.Join(names, ", "))
}
