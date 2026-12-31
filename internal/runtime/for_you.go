package runtime

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/foryou"
)

// What an agent tells the person has a kind (docs/adr/0031). The agent names it; what follows from
// it, who may ask the person and who hears of it, is decided here and in internal/mcpserver/person.go.

// ForYou is what waits for the person, and what was done for them.
func (r *Runtime) ForYou() *foryou.List { return r.forYou }

func newMessage(now time.Time) string { return fmt.Sprintf("msg-%d", now.UnixNano()) }

// forWhom is whom an agent asks: whoever has written to it and waits for its answer, else the person who ordered its
// work. When they were taken out it is the first person.
func (r *Runtime) forWhom(agent string) string {
	r.mu.Lock()
	person := ""
	if d := r.wantedLocked(agent); d != nil {
		if person = d.spec.For; d.wish.Owes && d.wish.Of != "" {
			person = d.wish.With
		}
	}
	r.mu.Unlock()
	if !r.isHere(person) {
		return ""
	}
	return person
}

// AsksPerson puts a question of this agent before a person, see forWhom. The same one of its project is there once.
func (r *Runtime) AsksPerson(from string, q foryou.Item) (foryou.Item, foryou.Was) {
	q = r.itemFrom(from, foryou.Question, q)
	q, was := r.forYou.Ask(q) // before the message: whoever hears of that finds the question
	if was == foryou.New {
		r.inbox(told{id: q.ID, from: from, person: q.Person, kind: foryou.Question, body: q.Text, heard: inFull(q)})
	}
	return q, was
}

// TellsPerson tells the person something that has a kind, and is no question.
func (r *Runtime) TellsPerson(from string, kind foryou.Kind, i foryou.Item) foryou.Item {
	i = r.itemFrom(from, kind, i)
	switch kind {
	case foryou.Answer: // it is only a message
	case foryou.Progress:
		r.forYou.Went(i.By, i.Text, i.At)
	default:
		r.forYou.Add(i)
	}
	r.inbox(told{id: i.ID, from: from, person: i.Person, kind: kind, body: i.Text, heard: "[" + string(kind) + "] " + i.Text})
	return i
}

// LastStep is what an agent has said last about its work.
func (r *Runtime) LastStep(agent string) foryou.Step {
	is, _ := r.Standing(agent)
	return r.forYou.LastStep(is.id)
}

func (r *Runtime) itemFrom(from string, kind foryou.Kind, i foryou.Item) foryou.Item {
	is, _ := r.Standing(from)
	i.Kind, i.From, i.By, i.Team, i.At = kind, from, is.id, is.Team, time.Now()
	i.ID = cmp.Or(i.ID, newMessage(i.At)) // the files of something to look at have it before
	if foryou.OfOne(kind) {
		i.Person = r.forWhom(from)
	}
	return i
}

// inFull is a question for somebody who only hears it.
func inFull(q foryou.Item) string {
	text := "[question] " + q.Text
	if len(q.Choices) > 0 {
		text += "\nThey can choose: " + strings.Join(q.Choices, " / ")
	}
	if q.Meanwhile != "" {
		text += "\nUntil then: " + q.Meanwhile
	}
	return text
}

// AnswersTo notes which message of which person an agent has read last: what it tells them next belongs to it.
func (r *Runtime) AnswersTo(by Caller, message, person string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if d := r.desired[by.ID]; d != nil {
		r.answersToLocked(d, message, person)
	}
}

func (r *Runtime) answersToLocked(d *desired, message, person string) {
	if message == "" {
		return
	}
	r.takesPartLocked(d, person)
	w := d.wish
	w.Of, w.With = message, person
	r.wishLocked(d, w)
}

// takesPart notes that a person has written to an agent, see sharedLocked.
func (r *Runtime) takesPart(by Caller, person string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if d := r.desired[by.ID]; d != nil {
		r.takesPartLocked(d, person)
	}
}

func (r *Runtime) takesPartLocked(d *desired, person string) {
	if person != d.spec.For && !slices.Contains(d.others, person) {
		d.others = append(slices.Clone(d.others), person)
		_ = r.saveLocked(d)
	}
}

// OwesPerson is whether an agent has read a message of the person and has told them nothing since.
func (r *Runtime) OwesPerson(agent string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	d := r.wantedLocked(agent)
	return d != nil && d.wish.Owes
}

// LeadFor is who asks the person for this agent, "" when it does so itself: it leads, or nobody who
// could hear it leads its project.
func (r *Runtime) LeadFor(agent string) string {
	me, known := r.Standing(agent)
	if !known || me.Leads() || me.Itself() || me.Team == "" {
		return ""
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, a := range r.agentsInLocked(me.Team) {
		if is, _ := r.standingLocked(a.Name); a.Name != agent && is.Leads() && !is.Off && !is.Stopped && is.Led == "" && is.Takes == "" && KindOf(is.Role) != RoleMemberShepherd {
			return a.Name
		}
	}
	return ""
}

// passesKind is whether Agenity itself tells the person of a message in its own words, when they
// speak with this agent through it. What only stands on the first page nobody reads out, unless it
// is all that the person hears about what they wanted.
func passesKind(kind foryou.Kind, owed bool) bool {
	return kind == "" || kind == foryou.Question || kind == foryou.Answer || owed && kind != foryou.Progress
}

// TicketClosed ends the questions about a ticket: nobody needs their answer any more. It returns those that it has
// ended: whoever asked waits for the answer, so whoever calls this lets them hear that none comes.
func (r *Runtime) TicketClosed(repo string, number int) []foryou.Item {
	why := fmt.Sprintf("Ticket #%d is closed, so nobody needs the answer any more.", number)
	return r.endsAll(foryou.Closed, why, func(i foryou.Item) bool { return i.Ticket == number && i.Repo == repo })
}

// NoProof does so with the questions whether a ticket works, when it does not wait for that any more.
func (r *Runtime) NoProof(repo string, number int) []foryou.Item {
	return r.endsAll(foryou.Closed, NoProofNow(number), func(i foryou.Item) bool { return i.Proof && i.Ticket == number && i.Repo == repo })
}

// NoProofNow is why nobody needs to know any more whether a ticket works.
func NoProofNow(number int) string {
	return fmt.Sprintf("Ticket #%d does not wait for its proof any more.", number)
}

// NobodyAsks ends the questions of agents that are gone for good.
func (r *Runtime) NobodyAsks() {
	r.endsAll(foryou.Gone, "The agent that wanted to know it is gone.", func(i foryou.Item) bool { return i.By != "" && r.NameNow(i.By) == "" })
}

func (r *Runtime) endsAll(how foryou.How, why string, is func(foryou.Item) bool) (all []foryou.Item) {
	for _, q := range r.forYou.Waiting(foryou.Question) {
		if !is(q) {
			continue
		}
		if q, ended := r.forYou.End(q.ID, how, why, time.Now()); ended {
			r.wakeForPerson(q.Team)
			all = append(all, q)
		}
	}
	return all
}

// askedNoMore ends the questions to somebody who was taken out, and returns them: the agents that wait have to hear it.
func (r *Runtime) askedNoMore(person string) (all []foryou.Item) {
	why := r.nameOfGone(person) + " is not here any more."
	for _, i := range r.forYou.All(func(i foryou.Item) bool {
		return i.Person == person && i.Open() && (i.Kind == foryou.Question || i.Kind == foryou.Look)
	}) {
		if i, ended := r.forYou.End(i.ID, foryou.Gone, why, time.Now()); ended && i.Kind == foryou.Question {
			all = append(all, i)
		}
	}
	return all
}

// AnswerFound ends a question of a project without the person, and says which. id may be left out
// when there is only one.
func (r *Runtime) AnswerFound(by Caller, id, why string) (foryou.Item, error) {
	name := by.Name
	if by.ID != "" {
		name = r.NameNow(by.ID)
	}
	me, _ := r.Standing(name)
	whose := r.orderOf(by.ID).Person
	if q, _ := r.forYou.One(id); q.Plan != "" && q.Open() {
		return foryou.Item{}, fmt.Errorf("this one Agenity asks, and only the person answers it. It ends when you note what they said with agenity.plan_answered, or propose another plan")
	}
	mine := slices.DeleteFunc(r.forYou.Waiting(foryou.Question), func(q foryou.Item) bool {
		if q.Plan != "" {
			return true
		}
		own := r.NameNow(q.By) == name // a lead also closes those of others, but reads none that somebody else was asked
		return q.Team != me.Team || !own && (!me.Leads() || q.Person != whose)
	})
	at := slices.IndexFunc(mine, func(q foryou.Item) bool { return q.ID == id })
	switch {
	case at < 0 && len(mine) == 1 && id == "":
		at = 0
	case at < 0 && len(mine) == 0:
		return foryou.Item{}, fmt.Errorf("no question of your project waits for the person")
	case at < 0:
		var all []string
		for _, q := range mine {
			all = append(all, q.ID+": "+q.Text)
		}
		return foryou.Item{}, fmt.Errorf("which one? Say it with id. These wait for the person:\n%s", strings.Join(all, "\n"))
	}
	q, ended := r.forYou.End(mine[at].ID, foryou.Found, cmp.Or(strings.TrimSpace(why), "The agents have found the answer."), time.Now())
	if !ended {
		return q, fmt.Errorf("it does not wait any more: %s", q.Said)
	}
	r.wakeForPerson(q.Team)
	return q, nil
}

// wakeForPerson lets whoever shows it look again.
func (r *Runtime) wakeForPerson(team string) {
	r.mu.Lock()
	told := r.told
	r.mu.Unlock()
	if told != nil {
		told(team)
	}
}
