package runtime

import (
	"cmp"
	"context"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/a2a"
	"github.com/agenity-org/agenity/internal/foryou"
	"github.com/agenity-org/agenity/internal/rights"
)

// What an agent tells the person has a kind (docs/adr/0031). The agent names it; what follows from
// it, who may ask the person and who hears of it, is decided here and in internal/mcpserver/person.go.

// ForYou is what waits for the person, and what was done for them.
func (r *Runtime) ForYou() *foryou.List { return r.forYou }

func newMessage(now time.Time) string { return fmt.Sprintf("msg-%d", now.UnixNano()) }

// forWhom is whom an agent asks: whoever has written to it and waits for its answer, else the person who ordered its
// work. When they were taken out, or are not in its project any more, it is an owner of that. With a mark of only.go it is
// somebody who reads what the agent says, as long as there is one.
func (r *Runtime) forWhom(agent string) string {
	r.mu.Lock()
	person, orders, only := "", "", (*[]string)(nil)
	is, _ := r.standingLocked(agent)
	if d := r.wantedLocked(agent); d != nil {
		if person, orders, only = d.spec.For, d.spec.For, d.only; d.wish.Owes && d.wish.Of != "" {
			person = d.wish.With
		}
	}
	r.mu.Unlock()
	if is.id == itselfID {
		is.Team = ""
	}
	all := []string{person}
	if only != nil {
		all = append(append(all, orders), *only...)
	}
	return r.whoIn(is.Team, only, all...)
}

// whoIn is the first of these persons who is here and in this project, else an owner of it. "" is no project, and the first person.
// With a mark of only.go it is somebody who reads it, as long as there is one: when nobody is left who does they see that there is something.
func (r *Runtime) whoIn(team string, only *[]string, persons ...string) string {
	book := r.rights.Load()
	if book != nil {
		persons = append(slices.Clone(persons), book.Owners(team)...)
	}
	for _, who := range []*[]string{only, nil} {
		for _, p := range persons {
			if r.readsIn(team, who, p) {
				return p
			}
		}
	}
	return ""
}

// readsIn is whether this person is here, sees the project and may read what has such a mark. "" is no project.
func (r *Runtime) readsIn(team string, only *[]string, person string) bool {
	book := r.rights.Load()
	return mayRead(only, person) && r.isHere(person) && (book == nil || team == "" || book.In(team, person).Has(rights.SeeProject))
}

// WaitersOf are the people who wait for what this agent does now: their message has begun its turn or has come into it. It is nobody in a turn
// that another agent, a ticket or Agenity itself has begun. What comes later, when that turn is over, goes to them with Message.For.
func (r *Runtime) WaitersOf(by Caller) (all []a2a.Waiter) {
	r.mu.Lock()
	d := r.desired[by.ID]
	if d == nil {
		r.mu.Unlock()
		return nil
	}
	w, session := d.wish, r.byName[d.spec.Name]
	r.mu.Unlock()
	o := r.overOf(session)
	if o == nil {
		if w.Asked && w.Of != "" {
			all = append(all, a2a.Waiter{Talk: w.Of, Person: w.With, At: time.Now()})
		}
		return all
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	who, err := r.spoken.acp.WorksFor(ctx, o.conv)
	if err != nil {
		fmt.Fprintf(os.Stderr, "[agenity-acp] for whom %s works cannot be read: %v\n", by.Name, err)
	}
	for _, a := range who {
		if IsPerson(a.From) {
			all = append(all, a2a.Waiter{Talk: a.Talk, Person: a.Person, At: a.At})
		}
	}
	return all
}

// stillWait are those of them who may still read what this agent answers: they are here, in its project, and its mark of only.go names them.
func (r *Runtime) stillWait(agent string, all []a2a.Waiter) (still []a2a.Waiter) {
	if len(all) == 0 {
		return nil
	}
	r.mu.Lock()
	if info := r.info[agent]; info != nil { // by its session
		agent = info.Name
	}
	is, _ := r.standingLocked(agent)
	only := (*[]string)(nil)
	if d := r.wantedLocked(agent); d != nil {
		only = d.only
	}
	r.mu.Unlock()
	for _, w := range all {
		if w.Person, w.At = r.WhoIsPerson(w.Person, w.At), time.Now(); r.readsIn(is.Team, only, w.Person) {
			still = append(still, w)
		}
	}
	return still
}

// HeardFor is HeardPerson and AnswersTo for a message of Agenity itself for which these people wait.
func (r *Runtime) HeardFor(by Caller, all []a2a.Waiter) {
	r.HeardPerson(by)
	for _, w := range all {
		r.AnswersTo(by, w.Talk, r.WhoIsPerson(w.Person, w.At))
	}
}

// TellThem is how an agent in its terminal answers them.
const TellThem = `Tell them with agenity.send_to_session to "operator".`

// WhoWaits says to an agent who waits for what comes of a message of Agenity itself, "" when that is nobody.
func (r *Runtime) WhoWaits(all []a2a.Waiter) string {
	var names []string
	for _, w := range all {
		if name := r.NameOfPerson(r.WhoIsPerson(w.Person, w.At)); name != "" && !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	switch {
	case len(all) == 0:
		return ""
	case len(names) == 0:
		return "The person waits for what comes of it."
	case len(names) == 1:
		return names[0] + ", one of the people here, waits for what comes of it."
	}
	return strings.Join(names, " and ") + " wait for what comes of it."
}

// AsksPerson puts a question of this agent before a person, see forWhom, or an approval or a task. The same one of its project is there once.
func (r *Runtime) AsksPerson(from string, q foryou.Item) (foryou.Item, foryou.Was) {
	if !foryou.Asks(q.Kind) {
		q.Kind = foryou.Question
	}
	if q.Kind == foryou.Approval && len(q.Choices) < 2 { // nobody could say no
		q.Choices = foryou.YesOrNo()
	}
	q = r.itemFrom(from, q.Kind, q)
	at, _ := foryou.Goes(foryou.Happens{Kind: q.Kind, Asks: true, Here: r.IsWith(q.Person, q.By), Looks: q.Proof || q.Checks != ""})
	q.Talking = at == foryou.InChat
	q.InChat = q.Talking
	q, was := r.forYou.Ask(q) // before the message: whoever hears of that finds the question
	if was == foryou.New {
		r.inbox(told{id: q.ID, from: from, person: q.Person, kind: q.Kind, body: q.Text, heard: inFull(q)})
	}
	return q, was
}

// AsksInPlaceOf puts questions whether tickets work before the person in the name of the one who leads, because that one has not asked
// (docs/adr/0057). All of them are one message, and none when their card is there already. For the agent nothing is different by that:
// what the person has asked it is still open, and it waits for no answer.
func (r *Runtime) AsksInPlaceOf(lead string, all []foryou.Item) {
	var first foryou.Item
	var more []string
	for _, q := range all {
		q, was := r.forYou.Ask(r.itemInstead(lead, foryou.Question, q))
		switch {
		case was != foryou.New:
		case first.ID == "":
			first = q
		default:
			more = append(more, q.Text)
		}
	}
	switch {
	case first.ID == "":
		return
	case first.With != "":
		r.wakeForPerson(first.Team)
		return
	}
	heard := inFull(first)
	if len(more) > 0 {
		heard += "\nThe same is asked about these, and each has its own answer:\n" + strings.Join(more, "\n")
	}
	r.inbox(told{id: first.ID, from: lead, person: first.Person, kind: foryou.Question, body: first.Text, heard: heard, instead: true})
}

// TellsPerson tells the person something that has a kind, and is no question.
func (r *Runtime) TellsPerson(from string, kind foryou.Kind, i foryou.Item) foryou.Item {
	i = r.itemFrom(from, kind, i)
	switch kind {
	case foryou.Answer: // it is only a message
	case foryou.Progress:
		r.forYou.Went(i.By, foryou.Step{Text: i.Text, At: i.At, Private: i.Private})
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
	i.Private = r.PrivateOf(from)
	i.ID = cmp.Or(i.ID, newMessage(i.At)) // the files of something to look at have it before
	i.Over = cmp.Or(i.Over, foryou.ByTool)
	if foryou.OfOne(kind) {
		i.Person = r.forWhom(from)
	}
	return i
}

// itemInstead is itemFrom for words of the daemon in the name of an agent: a mark of that one says nothing about them.
func (r *Runtime) itemInstead(from string, kind foryou.Kind, i foryou.Item) foryou.Item {
	i = r.itemFrom(from, kind, i)
	i.Private = ""
	return i
}

// inFull is a question for somebody who only hears it.
func inFull(q foryou.Item) string {
	text := "[" + string(cmp.Or(q.Kind, foryou.Question)) + "] " + q.Text
	for _, f := range q.Facts {
		text += "\n" + f.Name + ": " + f.Text
	}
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
	r.forYou.Gets(message, time.Now())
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
	return kind == "" || foryou.Asks(kind) || kind == foryou.Answer || owed && kind != foryou.Progress
}

// TicketClosed ends the questions about a ticket: nobody needs their answer any more. It returns those that it has
// ended: whoever asked waits for the answer, so whoever calls this lets them hear that none comes.
func (r *Runtime) TicketClosed(repo string, number int) []foryou.Item {
	r.nobodyWaitsFor(Ticket{Repo: repo, Number: number})
	return r.endsAll(foryou.Closed, closedNow(number), func(i foryou.Item) bool { return i.Ticket == number && i.Repo == repo })
}

// TicketShut does so when somebody has closed it at the Git server. That proves nothing: a question whether it works that came
// when it was closed already goes on.
func (r *Runtime) TicketShut(repo string, number int) []foryou.Item {
	return r.endsAll(foryou.Closed, closedNow(number), func(i foryou.Item) bool { return i.Ticket == number && i.Repo == repo && !i.Shut })
}

func closedNow(number int) string {
	return fmt.Sprintf("Ticket #%d is closed, so nobody needs the answer any more.", number)
}

// NoProof does so with the questions whether a ticket works, when it does not wait for that any more.
func (r *Runtime) NoProof(repo string, number int) []foryou.Item {
	return r.endsAll(foryou.Closed, NoProofNow(number), func(i foryou.Item) bool { return i.Proof && i.Ticket == number && i.Repo == repo })
}

// NoProofNow is why nobody needs to know any more whether a ticket works.
func NoProofNow(number int) string {
	return fmt.Sprintf("Ticket #%d does not wait for its proof any more.", number)
}

// NoCheckAsks ends a question about a change of the checks that needs no answer any more: it is gone, somebody else has
// said yes, or there is a newer question about it. Whoever wrote it hears that from the checks (internal/delivery).
func (r *Runtime) NoCheckAsks(id string) {
	r.endsAll(foryou.Found, "It needs no yes any more, or there is a newer question about it.", func(i foryou.Item) bool { return i.ID == id })
}

// NobodyAsks ends the questions of agents that are gone for good.
func (r *Runtime) NobodyAsks() {
	gone := map[string]bool{} // looked up before the list is locked: whoever holds mu can want the list
	for _, i := range r.forYou.All(func(i foryou.Item) bool { return i.Open() && i.By != "" && i.By != itselfID }) {
		if _, known := gone[i.By]; !known {
			gone[i.By] = r.NameNow(i.By) == ""
		}
	}
	r.endsAll(foryou.Gone, "The agent that wanted to know it is gone.", func(i foryou.Item) bool { return gone[i.By] })
	for _, i := range r.forYou.EndsAll(func(i foryou.Item) bool { return i.Kind == foryou.Asked && gone[i.By] }, foryou.Gone, "The agent that you asked is gone.", time.Now()) {
		r.wakeForPerson(i.Team)
	}
}

// NoProject ends what waits for somebody in projects that are gone: their questions, what there is to look at, and the
// decisions that nobody can take back any more.
func (r *Runtime) NoProject() {
	is := r.KnownProjects()
	r.endsWith(func(team string) bool { return !is(team) })
}

func (r *Runtime) endsWith(gone func(team string) bool) {
	told := map[string]bool{}
	for _, i := range r.forYou.EndsAll(func(i foryou.Item) bool { return foryou.OfOne(i.Kind) && gone(i.Team) }, foryou.Gone, "The project is deleted.", time.Now()) {
		if !told[i.Team] {
			told[i.Team] = true
			r.wakeForPerson(i.Team)
		}
	}
}

// KnownProjects says of a name whether there is a team that is called so now, or still somebody who works in it. Those who are in
// no team are always there.
func (r *Runtime) KnownProjects() (is func(name string) bool) {
	all := map[string]bool{"": true, "default": true, Itself: true}
	r.mu.Lock()
	defer r.mu.Unlock()
	for name := range r.teams {
		all[name] = true
	}
	for _, a := range r.agentsLocked() {
		all[a.Team] = true
	}
	return func(name string) bool { return all[name] }
}

// asked is what waits for the answer of a person to an agent. What Agenity itself has laid there it takes back itself.
func (r *Runtime) asked() []foryou.Item {
	return r.forYou.All(func(i foryou.Item) bool { return i.Open() && foryou.Asks(i.Kind) && i.Key == "" })
}

func (r *Runtime) endsAll(how foryou.How, why string, is func(foryou.Item) bool) (all []foryou.Item) {
	for _, q := range r.asked() {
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

// askedNoMore ends the questions of some agents to somebody who does not answer them any more, and returns them: the
// agents that wait have to hear it.
func (r *Runtime) askedNoMore(person, why string, of func(foryou.Item) bool) (all []foryou.Item) {
	for _, i := range r.forYou.All(func(i foryou.Item) bool {
		return i.Person == person && of(i) && i.Open() && (i.Acts() || i.Kind == foryou.Asked)
	}) {
		if i, ended := r.forYou.End(i.ID, foryou.Gone, why, time.Now()); ended && foryou.Asks(i.Kind) && i.Key == "" {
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
	mine := slices.DeleteFunc(r.asked(), func(q foryou.Item) bool {
		if q.Plan != "" {
			return true
		}
		own := r.NameNow(q.By) == name // a lead also closes those of others, but reads none that somebody else was asked
		return q.Team != me.Team || !own && (!me.Leads() || q.Person != whose)
	})
	at := slices.IndexFunc(mine, func(q foryou.Item) bool { return q.ID == id })
	if at < 0 && len(mine) == 1 && id == "" {
		at = 0
	}
	switch {
	case at >= 0 && mine[at].Proof:
		return foryou.Item{}, fmt.Errorf("whether ticket #%d works says somebody who has looked, and then this question ends by itself: you with agenity.prove (number, passed, seen) when you did not build it, or the person", mine[at].Ticket)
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
