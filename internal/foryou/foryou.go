// Package foryou keeps what waits for the person, and what was done for them (docs/adr/0031).
//
// An agent says what kind its message is, and here is what follows from that. Only a question that
// is open counts: its number is the one that the page, the phone and the icon of the app show. The
// message itself stands in the chat with the agent; here is what the daemon has to know about it.
package foryou

import (
	"cmp"
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/agenity-org/agenity/internal/limits"
	"github.com/agenity-org/agenity/internal/persistence"
)

// Kind is what a message is for the person.
type Kind string

const (
	Question Kind = "question" // only the person can answer it
	Answer   Kind = "answer"   // to something that the person asked or wanted
	Decision Kind = "decision" // was made for them, and they can take it back
	Look     Kind = "look"     // something to look at, and to keep or not
	Finished Kind = "finished" // a piece of the work
	Problem  Kind = "problem"  // that the agents solve themselves
	Progress Kind = "progress" // is never a message to the person
	Approval Kind = "approval" // something that reaches people, costs money or deletes, and needs their yes
	Task     Kind = "task"     // only a person can do it
	News     Kind = "news"     // of Agenity itself, once: an epic is done, a date moves
	Asked    Kind = "asked"    // what the person has asked an agent. Its answer stands on it, see Replied
)

// OfOne says whether a message of this kind is for one person alone (docs/adr/0029): nobody else reads it, answers it
// or takes it back. All others of a project are for everybody there.
func OfOne(k Kind) bool {
	return k == Question || k == Decision || k == Look || k == Approval || k == Task || k == Asked
}

// Asks says whether somebody waits for an answer in words to one of this kind.
func Asks(k Kind) bool { return k == Question || k == Approval || k == Task }

// Kinds are all that an agent can name, in the order in which it reads them.
var Kinds = []Kind{Question, Approval, Task, Answer, Decision, Look, Finished, Problem, Progress}

// earlier are the names that the tool alert_human has had since before there were these kinds, and
// words that models write for them.
var earlier = map[string]Kind{
	"stuck": Question, "blocked": Question, "accomplishment": Finished, "done": Finished, "failure": Problem, "error": Problem,
	"status": Progress, "update": Progress, "artifact": Look, "reply": Answer, "permission": Approval, "todo": Task,
}

// KindOf reads what a model wrote. ok is false when that is no kind: then the message is one
// without, which stands in the chat and raises nothing.
func KindOf(word string) (kind Kind, ok bool) {
	word = strings.ToLower(strings.TrimSpace(word))
	if k := Kind(word); slices.Contains(Kinds, k) {
		return k, true
	}
	kind, ok = earlier[word]
	return kind, ok
}

// How something is over.
type How string

const (
	Answered  How = "answered"    // by the person, and it is certain that they meant this question
	InTheChat How = "in the chat" // they wrote to the agent while this was its only open question
	Found     How = "found"       // an agent found the answer, or the person gave it on another way
	Closed    How = "closed"      // the ticket that it was about is closed
	Gone      How = "gone"        // nobody is there any more who wanted to know it
	TakenBack How = "taken back"  // a decision, by the person
	Kept      How = "kept"        // something to look at, for the project
	KeptForMe How = "kept for me"
	NotKept   How = "not kept"
)

// Item is a message of an agent that stays something after it was read.
type Item struct {
	ID     string `json:"id"` // of the message
	Kind   Kind   `json:"kind"`
	Person string `json:"person,omitempty"` // for whom it is, "" for the first person
	// Private says who else reads it, as in a2a.Message; "" is as its kind says.
	Private string `json:"private,omitempty"`
	Team    string `json:"team"`
	By      string `json:"by"`   // the lasting ID of the agent
	From    string `json:"from"` // its name when it wrote this
	Text    string `json:"text"`
	Ticket  int    `json:"ticket,omitempty"`
	Repo    string `json:"repo,omitempty"`   // of that ticket, and where something to look at can be kept
	Proof   bool   `json:"proof,omitempty"`  // the question is whether that ticket works, and what they answer is its proof (docs/adr/0035)
	Plan    string `json:"plan,omitempty"`   // the question is whether this plan of the agent may hold, see AsksAboutPlans in internal/runtime
	Checks  string `json:"checks,omitempty"` // the question is whether what this check found may stay as it is (docs/adr/0049)

	Ask string `json:"ask,omitempty"` // the question is what to do about this ask, of which nothing comes (docs/adr/0054)

	// Of a question about a proof (docs/adr/0057). With is the one that was open when it came: both stand on one card, and
	// it does not ring. Opens is what there is to open, a file or an address. Shut: its ticket was closed before anybody was asked.
	With  string   `json:"with,omitempty"`
	Opens []string `json:"opens,omitempty"`
	Shut  bool     `json:"shut,omitempty"`

	// Of a question: why nobody else can answer it, what there is to choose from, and what the
	// agents do until the answer is there.
	Why       string    `json:"why,omitempty"`
	Choices   []string  `json:"choices,omitempty"`
	Meanwhile string    `json:"meanwhile,omitempty"`
	At        time.Time `json:"at"`    // it waits since then
	Asked     time.Time `json:"asked"` // the last time that it came before the person
	Times     int       `json:"times,omitempty"`

	Ended time.Time `json:"ended,omitzero"`
	How   How       `json:"how,omitempty"`
	Said  string    `json:"said,omitempty"` // the answer, or why it needs none

	// Of something to look at: what came with it, and where it is kept since then. See kept.go.
	Files []File `json:"files,omitempty"`
	Where string `json:"where,omitempty"` // in words for the person
	Link  string `json:"link,omitempty"`

	// Of the Inbox (docs/adr/0065), see inbox.go.
	Title   string               `json:"title,omitempty"` // Text begins with it where nobody has given one
	Form    Form                 `json:"form,omitempty"`  // see FormOf
	Facts   []Fact               `json:"facts,omitempty"`
	Lasts   string               `json:"lasts,omitempty"` // what a yes means that holds for more than this once, in a sentence for the person
	Number  *Number              `json:"number,omitempty"`
	Over    string               `json:"over,omitempty"`    // the way on which it came, see ByRule
	Key     string               `json:"key,omitempty"`     // the same thing is there once, see Put
	Does    string               `json:"does,omitempty"`    // what follows from the answer, by its name: see WhenSaid in internal/runtime
	Exactly json.RawMessage      `json:"exactly,omitempty"` // what it is done with
	Chose   []string             `json:"chose,omitempty"`   // of Choices, when it is answered
	Trouble string               `json:"trouble,omitempty"` // why what they answered could not be done
	Did     time.Time            `json:"did,omitzero"`      // since then it is
	Began   time.Time            `json:"began,omitzero"`    // of what cannot be done twice: since then it is on its way, see Begins
	Came    string               `json:"came,omitempty"`    // what came of it, in a sentence for the person
	Owes    bool                 `json:"owes,omitempty"`    // it is answered, and the agent that asked has not got the answer yet
	Due     time.Time            `json:"due,omitzero"`
	Later   time.Time            `json:"later,omitzero"`  // the person has put it off until then
	Reads   map[string]time.Time `json:"reads,omitempty"` // when each person has read it
	Thread  []Line               `json:"thread,omitempty"`
	Of      string               `json:"of,omitempty"` // of an answer: the message of the person that it answers
	Got     time.Time            `json:"got,omitzero"` // of what the person has asked: when the agent has read it
	// Talking: it was asked while they were in that conversation, and stands there until they leave it. Nobody is in one after a start.
	Talking bool `json:"-"`
	// InChat: it was asked in a conversation, so its words belong there. What came by itself stands in the Inbox alone, see Apart.
	InChat bool `json:"in_chat,omitempty"`
	// Artifact is what there is to look at in the Library: then its files lie there, and not here.
	Artifact *Artifact `json:"artifact,omitempty"`
}

// The ways on which something comes to a person.
const (
	ByTool   = "mcp"
	ByAsking = "acp" // the program itself asks for a permission
	ByAgent  = "a2a"
	ByRule   = "rule" // of Agenity itself
)

// Open is whether it waits for the person.
func (i Item) Open() bool { return i.Ended.IsZero() }

// Was is what became of a question that an agent asked.
type Was int

const (
	New     Was = iota
	Same        // it stands there already
	Known       // the person has just answered it
	Changed     // it stood there with other words, see Put
)

const (
	most      = 2000
	mostLinks = 4000
	// stillKnown is how long an answer counts for the same question. Later it can be another one:
	// "shall it go online now?"
	stillKnown = time.Hour
)

// List is all of it, in memory and in the database, see kept_in.go.
type List struct {
	in  persistence.InboxRepository // nil where there is no database: then it holds until the program ends
	dir string                      // of this Agenity

	Limits limits.Reads // of the work. It is set before anybody uses the list

	mu    sync.Mutex
	known bool
	wrote map[string]map[string]string // what stands in the database, by what it is and its ID
	kept  struct {
		Items []Item `json:"items"` // the oldest first
		// Of is which message another one belongs to: an answer to what was asked.
		Of map[string]string `json:"of,omitempty"`
		// Late are the newest keys of Of last, so that the oldest can go.
		Late   []string                 `json:"late,omitempty"`
		Steps  map[string]Step          `json:"steps,omitempty"`  // by the ID of the agent
		Visits map[string]Visit         `json:"visits,omitempty"` // see visitOf
		Firsts map[string]First         `json:"firsts,omitempty"` // by the message of the person, see First
		Once   map[string]time.Time     `json:"once,omitempty"`   // the keys of news, see Put
		Tells  map[string]map[Kind]Tell `json:"tells,omitempty"`  // by the person, see tells.go
	}
}

// First is what the person read at once under a question, because the agent was in the middle of a step. The
// answer of the agent comes later.
type First struct {
	Text string    `json:"text"`
	By   string    `json:"by,omitempty"` // Agenity itself, "" for the words of the daemon
	At   time.Time `json:"at"`
}

// Step is what an agent has said last about its work.
type Step struct {
	Text    string    `json:"text"`
	At      time.Time `json:"at"`
	Private string    `json:"private,omitempty"` // as in Item
}

// Visit is when the person was at a page last, and the time before.
type Visit struct {
	Before time.Time `json:"before,omitzero"`
	Last   time.Time `json:"last"`
}

// In is the list of the Agenity that lies in this folder.
func In(dir string, in persistence.InboxRepository) *List {
	return &List{in: in, dir: dir}
}

// Ask puts a question before a person. The same one of a project is there only once for each of them: it
// returns that one then, and what it was.
func (l *List) Ask(q Item) (Item, Was) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.loadLocked()
	if !Asks(q.Kind) {
		q.Kind = Question
	}
	words := meaning(q.Text)
	for i, o := range slices.Backward(l.kept.Items) {
		if q.Plan != "" { // each plan is asked about once, whatever words it has
			if o.Plan == q.Plan && o.Team == q.Team && (o.Open() || o.How == Answered || o.How == InTheChat) {
				return o, Known
			}
			continue
		}
		if o.Kind != q.Kind || o.Plan != "" || o.Checks != q.Checks || o.Team != q.Team || o.Person != q.Person || meaning(o.Text) != words || q.Kind == Approval && o.Sign() != q.Sign() {
			continue
		}
		switch {
		case o.Open():
			l.kept.Items[i].Times++
			l.saveLocked()
			return l.kept.Items[i], Same
		case o.How == Answered && q.Kind == Question && !q.Proof && q.Checks == "" && q.At.Sub(o.Ended) < stillKnown: // what was repaired is looked at again
			return o, Known
		case o.How == InTheChat && q.At.Sub(o.Ended) < stillKnown:
			// What the person wrote was no answer to it. So it has waited all the time.
			q.Asked, q.At, q.Times = q.At, o.At, o.Times
			l.kept.Items = slices.Delete(l.kept.Items, i, i+1)
		}
		break
	}
	q.Times++
	if q.Proof {
		q.With = l.cardLocked(q)
	}
	l.addLocked(q)
	return q, New
}

// cardLocked is the question whose card another one about a proof joins, "" when none of that agent is open.
func (l *List) cardLocked(q Item) string {
	for _, o := range l.kept.Items {
		if o.Kind == Question && o.Proof && o.Open() && o.Team == q.Team && o.Person == q.Person && o.By == q.By {
			return cmp.Or(o.With, o.ID)
		}
	}
	return ""
}

// Add notes something that is no question.
func (l *List) Add(i Item) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.loadLocked()
	l.addLocked(i)
}

// keeps is how long something lies here after its end.
func (l *List) keeps() time.Duration { return l.Limits.Long("", limits.InboxKept) }

func (l *List) addLocked(i Item) {
	if i.Asked.IsZero() {
		i.Asked = i.At
	}
	old := func(o Item) bool {
		at := o.Ended
		if !o.Acts() { // nobody ends the others
			at = o.At
		}
		return !at.IsZero() && i.Asked.Sub(at) > l.keeps()
	}
	l.kept.Items = append(slices.DeleteFunc(l.kept.Items, old), i)
	for over := len(l.kept.Items) - most; over > 0; over-- {
		at := slices.IndexFunc(l.kept.Items, func(o Item) bool { return !o.Acts() || !o.Open() })
		if at < 0 {
			break
		}
		l.kept.Items = slices.Delete(l.kept.Items, at, at+1)
	}
	l.saveLocked()
}

// End says how something is over, and whether it still waited: of two devices only one gives the answer.
func (l *List) End(id string, how How, said string, now time.Time) (Item, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.loadLocked()
	i := l.atLocked(id)
	if i < 0 {
		return Item{}, false
	}
	o := &l.kept.Items[i]
	if !o.Open() {
		return *o, false
	}
	o.Ended, o.How, o.Said = now, how, said
	l.saveLocked()
	return *o, true
}

// EndsAll ends all that still waits and for which is says so, and returns it.
func (l *List) EndsAll(is func(Item) bool, how How, said string, now time.Time) (all []Item) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.loadLocked()
	for i := range l.kept.Items {
		if o := &l.kept.Items[i]; o.Open() && is(*o) {
			o.Ended, o.How, o.Said = now, how, said
			all = append(all, *o)
		}
	}
	if len(all) > 0 {
		l.saveLocked()
	}
	return all
}

// Again lets it wait as before, because the answer did not get to the agent.
func (l *List) Again(id string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.loadLocked()
	if i := l.atLocked(id); i >= 0 {
		l.kept.Items[i].waitsAgain()
		l.saveLocked()
	}
}

func (i *Item) waitsAgain() {
	i.Ended, i.How, i.Said, i.Chose, i.Reads, i.Did, i.Owes = time.Time{}, "", "", nil, nil, time.Time{}, false
}

func (l *List) atLocked(id string) int {
	return slices.IndexFunc(l.kept.Items, func(o Item) bool { return o.ID == id })
}

// One is the item with this ID.
func (l *List) One(id string) (Item, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.loadLocked()
	if i := l.atLocked(id); i >= 0 {
		return l.kept.Items[i], true
	}
	return Item{}, false
}

// WasFirst writes down who the first person was when an item came that names nobody: somebody else is it from now on.
func (l *List) WasFirst(then func(at time.Time) string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.loadLocked()
	for i := range l.kept.Items {
		if o := &l.kept.Items[i]; o.Person == "" {
			o.Person = then(o.At)
		}
	}
	l.saveLocked()
}

// All are those for which is says so, the oldest first. None is an empty list, for the answers that carry it.
func (l *List) All(is func(Item) bool) []Item {
	all := []Item{}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.loadLocked()
	for _, i := range l.kept.Items {
		if is(i) {
			all = append(all, i)
		}
	}
	return all
}

// Asking are the open questions, approvals and tasks, the oldest first: an agent waits for each of them.
func (l *List) Asking() []Item {
	return l.All(func(i Item) bool { return Asks(i.Kind) && i.Open() })
}

// Waiting are the open ones of a kind, the oldest first.
func (l *List) Waiting(kind Kind) []Item {
	return l.All(func(i Item) bool { return i.Kind == kind && i.Open() })
}

// GoesTo notes which one a message answers before it goes out, for an agent can answer at once. That it has got there says Belongs.
func (l *List) GoesTo(message, to string) { l.links(message, to, false) }

// Belongs notes that a message is the answer to another one.
func (l *List) Belongs(message, to string) { l.links(message, to, true) }

func (l *List) links(message, to string, there bool) {
	if message == "" || to == "" {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.loadLocked()
	if l.kept.Of == nil {
		l.kept.Of = map[string]string{}
	}
	if _, was := l.kept.Of[message]; !was {
		l.kept.Late = append(l.kept.Late, message)
	}
	l.kept.Of[message] = to
	if i := l.atLocked(to); i >= 0 && there {
		l.kept.Items[i].Owes = false
	}
	for len(l.kept.Late) > mostLinks {
		delete(l.kept.Of, l.kept.Late[0])
		l.kept.Late = l.kept.Late[1:]
	}
	l.saveLocked()
}

// AnsweredFirst keeps a first answer with the message of the person.
func (l *List) AnsweredFirst(message string, a First) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.loadLocked()
	if l.kept.Firsts == nil {
		l.kept.Firsts = map[string]First{}
	}
	maps.DeleteFunc(l.kept.Firsts, func(_ string, o First) bool { return a.At.Sub(o.At) > l.keeps() })
	l.kept.Firsts[message] = a
	l.saveLocked()
}

// First is the first answer to a message, nil when there was none.
func (l *List) First(message string) *First {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.loadLocked()
	if a, there := l.kept.Firsts[message]; there {
		return &a
	}
	return nil
}

// To is the message that this one answers, "" when it answers none.
func (l *List) To(message string) string {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.loadLocked()
	return l.kept.Of[message]
}

// Went notes what an agent says about its work.
func (l *List) Went(agent string, is Step) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.loadLocked()
	if l.kept.Steps == nil {
		l.kept.Steps = map[string]Step{}
	}
	for id, s := range l.kept.Steps {
		if is.At.Sub(s.At) > l.keeps() {
			delete(l.kept.Steps, id)
		}
	}
	l.kept.Steps[agent] = is
	l.saveLocked()
}

// LastStep is what an agent has said last about its work.
func (l *List) LastStep(agent string) Step {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.loadLocked()
	return l.kept.Steps[agent]
}

// aVisit is how long somebody is away before their next look is another visit. What is new stays so
// while they load the page again.
const aVisit = 30 * time.Minute

// visitOf is how a visit of a person is noted: by the project, "/" for all of them, and who it was, when it was not
// the first person. No project has a space in its name.
func visitOf(person, project string) string {
	if person == "" {
		return project
	}
	return person + " " + project
}

// Visits notes that a person is at the page of a project now, and returns when their last visit
// ended: what came after it is new to them. It is zero at the first one.
func (l *List) Visits(person, project string, now time.Time) time.Time {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.loadLocked()
	project = visitOf(person, project)
	v := l.kept.Visits[project]
	before := v
	if now.Sub(v.Last) > aVisit {
		v.Before = v.Last
	}
	if v.Before != before.Before || now.Sub(v.Last) > time.Minute { // a page asks every few seconds
		v.Last = now
		if l.kept.Visits == nil {
			l.kept.Visits = map[string]Visit{}
		}
		l.kept.Visits[project] = v
		l.saveLocked()
	}
	return v.Before
}

// Since is what Visits would return now, and notes nothing.
func (l *List) Since(person, project string, now time.Time) time.Time {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.loadLocked()
	v := l.kept.Visits[visitOf(person, project)]
	if now.Sub(v.Last) > aVisit {
		return v.Last
	}
	return v.Before
}

// Day is how much a person was needed on one day.
type Day struct {
	Day   string  `json:"day"` // 2026-12-31
	Asked int     `json:"asked"`
	Hours float64 `json:"hours"` // of this day in which at least one of them waited
}

// Days are the last so many, today last, on the clock of now: how many of these questions came, and for how long
// something waited. Two that wait side by side wait the same hour.
func (l *List) Days(is func(Item) bool, now time.Time, days int) []Day {
	asked := l.All(func(i Item) bool { return i.Kind == Question && is(i) })
	slices.SortStableFunc(asked, func(a, b Item) int { return a.At.Compare(b.At) })
	all := make([]Day, days)
	for n := range all {
		from := time.Date(now.Year(), now.Month(), now.Day()-(days-1-n), 0, 0, 0, 0, now.Location())
		to := time.Date(now.Year(), now.Month(), now.Day()-(days-2-n), 0, 0, 0, 0, now.Location())
		if to.After(now) {
			to = now
		}
		day, counted := Day{Day: from.Format(time.DateOnly)}, from
		for _, q := range asked {
			until := q.Ended
			if q.Open() || until.After(to) {
				until = to
			}
			begins := q.At
			if !begins.Before(from) && begins.Before(to) {
				day.Asked++
			}
			if begins.Before(counted) {
				begins = counted
			}
			if until.After(begins) {
				day.Hours += until.Sub(begins).Hours()
				counted = until
			}
		}
		all[n] = day
	}
	return all
}

// GoesOn gives what agents have asked, what people have asked them and their last steps to those who have their place now: by the
// lasting ID of the one before, that of the one who has it. Done once more it changes nothing.
func (l *List) GoesOn(now map[string]string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.loadLocked()
	changed := false
	for i := range l.kept.Items {
		if o := &l.kept.Items[i]; now[o.By] != "" {
			o.By, changed = now[o.By], true
		}
	}
	for was, is := range now {
		if step, there := l.kept.Steps[was]; there {
			if delete(l.kept.Steps, was); step.At.After(l.kept.Steps[is].At) {
				l.kept.Steps[is] = step
			}
			changed = true
		}
	}
	if changed {
		l.saveLocked()
	}
}

// Renamed gives everything of a project to its new name.
func (l *List) Renamed(from, to string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.loadLocked()
	for i := range l.kept.Items {
		if l.kept.Items[i].Team == from {
			l.kept.Items[i].Team = to
		}
	}
	for at, v := range maps.Clone(l.kept.Visits) {
		if person, _, others := strings.Cut(at, " "); at == from || others && at == visitOf(person, from) {
			delete(l.kept.Visits, at)
			l.kept.Visits[strings.TrimSuffix(at, from)+to] = v
		}
	}
	l.saveLocked()
}

// ─── the same question ───────────────────────────────────────────

// noWeight are the words that two askers of the same question put in another way.
var noWeight = strings.Fields("a an the this that these those it its is are was be do does did has have shall should must can could may might will would want wants like need needs " +
	"i we you me us my our your or and of to for in on at with by as if so please what which whether there here then now them they")

// meaning are the words of a question that carry weight, each once and in one order. Two questions
// are the same only when all of them are: "which colour has the header" and "which colour has the
// footer" are two.
func meaning(text string) string { return Meaning(text) }

// Meaning is that for whoever else has to know when two texts ask the same (internal/asks).
func Meaning(text string) string {
	words := strings.FieldsFunc(strings.ToLower(text), func(c rune) bool { return !unicode.IsLetter(c) && !unicode.IsNumber(c) && !unicode.IsMark(c) })
	var weigh []string
	for _, w := range words {
		if slices.Contains(noWeight, w) {
			continue
		}
		if len(w) > 2 { // "it gets", "shall it get"
			w = strings.TrimSuffix(w, "s")
		}
		weigh = append(weigh, w)
	}
	if len(weigh) == 0 { // "shall we?"
		weigh = words
	}
	slices.Sort(weigh)
	return strings.Join(slices.Compact(weigh), " ")
}
