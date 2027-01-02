package runtime

import (
	"cmp"
	"context"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/artifacts"
	"github.com/agenity-org/agenity/internal/foryou"
)

// Who the people are says internal/people (docs/adr/0029). Here a person is an ID, and "" is the first
// one: all that was written down before there were others is theirs.

// People is what the runtime has to know of them. Without it there is one person.
type People interface {
	NameOf(id string) string // how the others see somebody
	Several() bool
	IsHere(id string) bool // false for somebody who was taken out
	// WhoIs is who somebody is now who was written down at a time, "" for the first person.
	WhoIs(id string, at time.Time) string
	// WhoseSubscription is who has connected a subscription or stored a key. here is false when they were taken out.
	WhoseSubscription(id string) (person string, here bool)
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

// WhoIsPerson is who somebody is now who was written down at a time, see People.WhoIs. What waits for an agent can be from
// before the installation named somebody else as the first person.
func (r *Runtime) WhoIsPerson(id string, at time.Time) string {
	r.itself.mu.Lock()
	p := r.itself.people
	r.itself.mu.Unlock()
	if p == nil {
		return id
	}
	return p.WhoIs(id, at)
}

// nameOfGone is how somebody was called who was taken out, also when only one person is left.
func (r *Runtime) nameOfGone(id string) string {
	r.itself.mu.Lock()
	p := r.itself.people
	r.itself.mu.Unlock()
	if p == nil {
		return "Somebody"
	}
	return cmp.Or(p.NameOf(id), "Somebody")
}

// BetweenYou is what an agent reads behind something that one of several people has told it alone, and "" when there is
// only one. What it writes where everybody reads is found there by everybody, for good (docs/adr/0036).
func (r *Runtime) BetweenYou(person string) string {
	name := r.NameOfPerson(person)
	if name == "" {
		return ""
	}
	return fmt.Sprintf(" Only %s and you read this. Everybody here reads the tickets, the commits, the files and the team room: write there what follows for the work, and not what %[1]s has told you.", name)
}

func (r *Runtime) isHere(id string) bool { return r.hereNow()(id) }

// hereNow is isHere, to ask while mu is held.
func (r *Runtime) hereNow() func(id string) bool {
	r.itself.mu.Lock()
	p := r.itself.people
	r.itself.mu.Unlock()
	return func(id string) bool { return id == "" || p != nil && id != NoPerson && p.IsHere(id) }
}

func (r *Runtime) several() bool {
	r.itself.mu.Lock()
	defer r.itself.mu.Unlock()
	return r.itself.people != nil && r.itself.people.Several()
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

// startsWith is whose conversation the next start begins, and on whose subscription: that of whoever has waited
// longest, else the same one as before.
func (t *itself) startsWith() (with, on string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if next := slices.Concat(t.now, t.waits); len(next) > 0 {
		t.with, t.on = t.whoseLocked(next[0]), next[0].On
	}
	return t.with, t.on
}

// ─── on whose subscription Agenity itself answers ────────────────
//
// It answers each person on what is theirs, and an agent on what belongs to the person who ordered its work. So it
// begins anew when it goes from one to the next, as it does for their conversations.

// itselfBy is for whom it works now, or next.
func (r *Runtime) itselfBy() Order {
	r.itself.mu.Lock()
	defer r.itself.mu.Unlock()
	return itsOrder(r.itself.on)
}

// itselfCan says whether this person has something on which it can answer.
func (r *Runtime) itselfCan(person string) bool {
	r.itself.mu.Lock()
	runs := r.itself.hooks.Runs
	r.itself.mu.Unlock()
	if runs == nil {
		return false
	}
	_, _, ok := runs(person)
	return ok || r.canInstead(itsOrder(person))
}

// needsForItself is what somebody reads who has nothing on which Agenity itself could answer them.
const needsForItself = "I answer you on a subscription of your own, and none is connected that I can use. Connect one under your picture, My subscriptions, and I answer what you have written."

// putsAside keeps what nobody can answer now out of the way of what can be answered, and brings it back as soon as a
// subscription is there: what one person lacks holds up nobody else. An agent does not wait: it hears what it can do
// instead. It also notes who comes next.
func (r *Runtime) putsAside() {
	t := &r.itself
	t.mu.Lock()
	several, waiting := t.people != nil && t.people.Several(), slices.Concat(t.aside, t.waits)
	t.mu.Unlock()
	can := map[string]bool{}
	if several || len(waiting) > 0 && slices.ContainsFunc(waiting, func(h Heard) bool { return h.On != "" }) {
		for _, h := range waiting {
			if _, known := can[h.On]; !known {
				can[h.On] = r.itselfCan(h.On)
			}
		}
	}
	var tell []string
	var agents []Heard
	t.mu.Lock()
	var waits, aside []Heard
	comeBack := len(t.aside) > 0
	for _, h := range slices.Concat(t.aside, t.waits) {
		switch is, looked := can[h.On]; {
		case !looked || is:
			delete(t.asked, h.On)
			waits = append(waits, h)
		case !h.forPerson():
			agents = append(agents, h)
		default:
			if aside = append(aside, h); !t.asked[h.On] {
				if t.asked == nil {
					t.asked = map[string]bool{}
				}
				t.asked[h.On], tell = true, append(tell, h.On)
			}
		}
	}
	if comeBack { // see HearsItself
		slices.SortStableFunc(waits, func(a, b Heard) int { return int(asNumber(b.From == "") - asNumber(a.From == "")) })
	}
	t.waits, t.aside = waits, aside
	answer := t.hooks.Answer
	if len(t.now) == 0 && len(t.waits) > 0 && t.waits[0].On != t.on { // what one subscription has refused says nothing about the next one
		t.on = t.waits[0].On
		t.refused, t.instead.until, t.instead.away, t.instead.refuses, t.instead.told, t.why = nil, time.Time{}, time.Time{}, nil, false, ""
	}
	t.mu.Unlock()
	for _, person := range tell {
		r.itselfTells(person, "[note] "+needsForItself)
	}
	for _, h := range agents {
		if answer != nil {
			answer(h.From, fmt.Sprintf("I cannot pass this on: %s ordered your work and has no subscription on which I could answer you. Tell the person with agenity.send_to_session to \"operator\" what the other project has to know.", r.NameOfPerson(h.On)))
		}
	}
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
	theirs := func(h Heard) bool { return h.On == person || h.forPerson() && h.Person == person }
	t.waits, t.aside = slices.DeleteFunc(slices.Clone(t.waits), theirs), slices.DeleteFunc(slices.Clone(t.aside), theirs)
	if len(t.now) > 0 && theirs(t.now[0]) { // what it was about to do or to say on their word is for nobody
		t.now, t.did = nil, nil
	}
	if t.on == person {
		t.with, t.on = "", ""
	}
	delete(t.asked, person)
	delete(t.said, person)
	delete(t.clocks, person)
}

// Unanswered is an agent that waits for somebody who was taken out, and what it has to hear: else it waits for good.
type Unanswered struct{ Agent, Text string }

// PersonLeft is for somebody who was taken out. What they have said to the agents stays, but no yes of theirs holds that
// a lead has not noted yet.
func (r *Runtime) PersonLeft(person string) (waits []Unanswered) {
	if person == "" || person == NoPerson {
		return nil
	}
	defer r.endLoginsBy(person)() // they end now, and the cluster may take its time to take their containers away
	r.personLeavesItself(person)
	r.starsEnd(person)
	r.accountsLeave(person, func(string) bool { return true })
	defer r.wakeShifts() // nothing runs on their subscriptions any more, see leavesNotTheirs
	defer r.AsksAboutPlans()
	name := r.nameOfGone(person)
	return r.answersNoMore(person, name+" is not here any more.", func(string) bool { return true }, func(q foryou.Item) string {
		return fmt.Sprintf("%s, whom you asked something at %s, is not here any more, so no answer comes. When you still need it, ask again: it goes to somebody who is here.", name, clock(q.At))
	}, fmt.Sprintf("%s, who has written to you since you proposed your plan, is not here any more. Nobody who is here has said anything about it. Agenity asks somebody who is.", name))
}

// PersonPauses is for somebody who is blocked and keeps all that they have. Nothing more happens on their word until they are back,
// see TriesWaiting, and whoever waits for an answer of them hears that none comes.
func (r *Runtime) PersonPauses(person string) (waits []Unanswered) {
	if person == "" || person == NoPerson {
		return nil
	}
	defer r.endLoginsBy(person)()
	r.personLeavesItself(person)
	defer r.wakeShifts()
	defer r.AsksAboutPlans()
	name := r.nameOfGone(person)
	return r.answersNoMore(person, name+" is blocked for now.", func(string) bool { return true }, func(q foryou.Item) string {
		return fmt.Sprintf("%s, whom you asked something at %s, is not here for now, so no answer comes. When you still need it, ask again: it goes to somebody who is here.", name, clock(q.At))
	}, fmt.Sprintf("%s, who has written to you since you proposed your plan, is not here for now. Nobody who is here has said anything about it. Agenity asks somebody who is.", name))
}

// answersNoMore ends what the agents of some projects have asked a person who answers nothing there any more, and forgets
// what that one has said to a plan that is still open. why is for the page, asked and plan are what the agents hear.
func (r *Runtime) answersNoMore(person, why string, in func(team string) bool, asked func(foryou.Item) string, plan string) (waits []Unanswered) {
	r.libraryFollows("what waits for somebody who is gone", func(ctx context.Context, l *artifacts.Library) error { return l.NobodySays(ctx, person, in) })
	for _, q := range r.askedNoMore(person, why, func(i foryou.Item) bool { return in(i.Team) }) { // everybody reads what an agent hears, so it says when that was, and not what was asked
		if q.Plan != "" { // Agenity asks somebody who is here
			continue
		}
		waits = append(waits, Unanswered{q.By, asked(q)})
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, d := range r.desired {
		if is, _ := r.standingLocked(d.spec.Name); !in(is.Team) {
			continue
		}
		if slices.Contains(d.through, person) {
			d.through = without(d.through, person)
			_ = r.saveLocked(d)
		}
		if d.plan == nil || !slices.Contains(d.plan.Voices, person) {
			continue
		}
		p := *d.plan
		if p.Voices = without(p.Voices, person); len(p.Voices) == 0 {
			p.Heard = time.Time{}
			if p.State == PlanWaits || p.partly() {
				waits = append(waits, Unanswered{d.id, plan})
			}
		}
		_ = r.planLocked(d, &p)
	}
	return waits
}

// IsFirstNow is for somebody who was known here before the installation named them as the first person: what they have ordered
// under the ID of then goes on as theirs. It can be said again and changes nothing then.
func (r *Runtime) IsFirstNow(was string) { r.IsNow(was, "") }

// IsNow is the same for somebody who was here twice and is one person now, under the other of the two IDs. What they have chosen
// under that one stays as it is.
func (r *Runtime) IsNow(was, now string) {
	if was == "" || was == NoPerson || was == now || now == NoPerson {
		return
	}
	defer r.wakeShifts()
	r.starsGoTo(was, now)
	r.projectsGoTo(was, now)
	if _, chose := r.Setup().ItselfOf[was]; chose {
		if err := r.changeSetup(func(s *Setup) error {
			if is, chose := s.ItselfOf[was]; chose {
				if _, has := s.ItselfOf[now]; now == "" {
					s.Itself = &is
				} else if !has {
					s.ItselfOf[now] = is
				}
				delete(s.ItselfOf, was)
			}
			return nil
		}); err != nil {
			fmt.Fprintf(os.Stderr, "[people] on what Agenity answers a person cannot be written down: %v\n", err)
		}
	}
	t := &r.itself
	t.mu.Lock()
	for _, all := range [][]Heard{t.now, t.waits, t.aside} {
		for i := range all {
			if all[i].Person == was {
				all[i].Person = now
			}
			if all[i].On == was {
				all[i].On = now
			}
			all[i].only = onlyNow(all[i].only, was, now)
		}
	}
	t.only = onlyNow(t.only, was, now)
	if t.on == was {
		t.on = now
	}
	if t.with == was {
		t.with = now
	}
	t.mu.Unlock()
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, d := range r.desired {
		through, others, reads := slices.Contains(d.through, was), slices.Contains(d.others, was), d.only != nil && slices.Contains(*d.only, was)
		if d.spec.For != was && d.spec.with != was && d.wish.With != was && !through && !others && !reads {
			continue
		}
		d.only = onlyNow(d.only, was, now)
		if d.wish.With == was {
			d.wish.With = now
		}
		if d.spec.For == was {
			d.spec.For = now
		}
		if d.spec.with == was {
			d.spec.with = now
		}
		if through {
			d.through = append(without(without(d.through, was), now), now)
		}
		if others {
			d.others = append(without(without(d.others, was), now), now)
		}
		if err := r.saveLocked(d); err != nil {
			fmt.Fprintf(os.Stderr, "[people] what %q works on cannot be written down as that of the same person: %v\n", d.spec.Name, err)
		}
	}
}

// onlyNow is IsNow for the mark of only.go.
func onlyNow(only *[]string, was, now string) *[]string {
	if only == nil || !slices.Contains(*only, was) {
		return only
	}
	return new(append(without(without(*only, was), now), now))
}

// WasFirst is for whoever was the first person until the installation named somebody else, and goes on under this ID. Their
// projects go with them, and so does what they have ordered there: it runs on their subscriptions, which are theirs under the new
// ID too (docs/adr/0062). The agents that have heard them and have not answered yet answer them, their questions are theirs, and
// so is what they have said to a plan. Say it once, before the next one is here.
func (r *Runtime) WasFirst(id string) {
	r.itself.mu.Lock()
	people := r.itself.people
	r.itself.mu.Unlock()
	if id == "" || people == nil {
		return
	}
	r.starsGoTo("", id)
	r.projectsGoTo("", id)
	then := func(at time.Time) string { return people.WhoIs("", at) }
	r.forYou.WasFirst(then)
	r.mu.Lock()
	defer r.mu.Unlock()
	named := func(all []string, is string) []string {
		all = slices.Clone(all)
		for i := range all {
			if all[i] == "" {
				all[i] = is
			}
		}
		return all
	}
	var saidTo func(p *Plan) *Plan
	saidTo = func(p *Plan) *Plan {
		if p == nil {
			return nil
		}
		is := *p
		if len(is.Voices) == 0 && !is.Heard.IsZero() {
			is.Voices = []string{""} // a version before has not noted who, see hears
		}
		is.Voices = named(is.Voices, then(is.Heard))
		if is.Yes && is.By == "" {
			is.By = then(is.Heard)
		}
		is.Before = saidTo(is.Before)
		return &is
	}
	for _, d := range r.desired {
		if d.wish.Of != "" && d.wish.With == "" {
			d.wish.With = id
		}
		d.through, d.plan, d.others = named(d.through, id), saidTo(d.plan), named(d.others, id)
		if d.only != nil {
			d.only = new(named(*d.only, id))
		}
		if d.id != itselfID && d.spec.For == "" {
			d.spec.For = id
		}
		if err := r.saveLocked(d); err != nil {
			fmt.Fprintf(os.Stderr, "[people] whom %q answers cannot be written down: %v\n", d.spec.Name, err)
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
	_, runs, _ := r.ItselfState(person)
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
		if name == "" && slices.Contains(p.Voices, "") { // the others were taken out: only one is left who can have said it
			return "", nil
		}
		if strings.EqualFold(strings.TrimSpace(named), name) {
			return id, nil
		}
		names = append(names, fmt.Sprintf("%q", name))
	}
	return "", fmt.Errorf("who: several people have written to you since you proposed the plan. Whose answer is it? Name one of %s", strings.Join(names, ", "))
}
