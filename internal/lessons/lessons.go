// Package lessons is what the agents of a project have learned the hard way (docs/adr/0036, 12).
//
// A lesson that holds is a file in the repository, and internal/memory finds it like every other one. This package knows
// what the repository does not: what was learned and is not confirmed yet, who may confirm it, who got a lesson with a
// ticket, and what they said about it.
package lessons

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/agenity-org/agenity/internal/credential"
	"github.com/agenity-org/agenity/internal/foryou"
	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/limits"
	"github.com/agenity-org/agenity/internal/memory"
	"github.com/agenity-org/agenity/internal/persistence"
)

// The states of a lesson.
const (
	Draft     = "draft"     // nobody else has said that it is right
	Confirmed = "confirmed" // somebody has, and the lead brings it into the repository
	Holds     = "holds"     // it is in the repository
	Refused   = "refused"
	Leaves    = "leaves" // it does not hold any more, and the lead takes it out of the repository
	Gone      = "gone"   // it was taken away again
)

// What one says about a lesson.
const (
	Given    = "given" // it went with a ticket, which Agenity notes by itself
	Right    = "right" // of a draft: it becomes a lesson
	Helped   = "helped"
	Wrong    = "wrong"
	Outdated = "outdated"
)

// Verdicts are the words of agents and persons.
var Verdicts = []string{Right, Helped, Wrong, Outdated}

// In is the folder of the repository in which they lie.
const In = "docs/lessons/"

const (
	mostWords   = 120
	mostTitle   = 100 // letters
	mostSource  = 8
	comesWithin = 10 * time.Minute // so long after it was confirmed the repository may still be read as it was
)

// Refusal is an error whose words are for the one who asked.
type Refusal string

func (r Refusal) Error() string { return string(r) }

// Options are what it stands on.
type Options struct {
	Store  persistence.MemoryRepository
	Memory *memory.Keeper
	// Put lays a file into the repository of a project and says where, Remove takes one out.
	Put    func(ctx context.Context, project, path string, content []byte, message string) (at string, err error)
	Remove func(ctx context.Context, project, path, message string) error
	// NeedsPull says of an error of these two that the main branch takes nothing without a pull request.
	NeedsPull func(error) bool
	// Tell gives an agent a line that stands in no chat. nil tells nobody.
	Tell func(agent, text string) error
	Now  func() time.Time
	// Limits are those of the work, by the project.
	Limits limits.Reads
}

// Lessons are those of all projects.
type Lessons struct {
	o  Options
	mu sync.Mutex // held while one changes: whoever decides second hears what the first has decided
}

func New(o Options) *Lessons {
	if o.Now == nil {
		o.Now = time.Now
	}
	return &Lessons{o: o}
}

// By is who says something. Leads is true for an agent that leads.
type By struct {
	ledger.By
	Leads  bool
	Ticket int // at which it is at work, 0 when nobody knows
}

func (b By) name() string {
	if b.Person {
		return ""
	}
	return b.Agent
}

func (b By) called() string {
	if b.Person {
		return "a person"
	}
	return b.Agent
}

// Learn takes what an agent has learned, as a draft. When another lesson says the same, it gives that one back.
func (l *Lessons) Learn(ctx context.Context, project string, by By, title, text string, restsOn []string) (is persistence.MemoryLesson, there bool, err error) {
	title = strings.TrimSpace(strings.TrimLeft(strings.Join(strings.Fields(title), " "), "# "))
	text = strings.TrimSpace(text)
	switch n := len(strings.Fields(text)); {
	case len(strings.Fields(title)) < 3 || len([]rune(title)) > mostTitle:
		return is, false, Refusal(fmt.Sprintf("the title says the whole lesson in one line, with three words at least and %d letters at most", mostTitle))
	case n == 0:
		return is, false, Refusal("text is needed: what happens, why, and what to do instead")
	case n > mostWords:
		return is, false, Refusal(fmt.Sprintf("a lesson has %d words at most, and this has %d. Leave out how you found it", mostWords, n))
	case slices.ContainsFunc(strings.Split(text, "\n"), func(line string) bool { return strings.HasPrefix(strings.TrimSpace(line), "#") }):
		return is, false, Refusal("a lesson is one thing and has no headings. Write two of them, or leave the headings out")
	case credential.Written(title) || credential.Written(text):
		return is, false, Refusal("a password or a key stands in it, and a repository forgets nothing. Say it without")
	case len(restsOn) == 0 || len(restsOn) > mostSource:
		return is, false, Refusal(fmt.Sprintf("rests_on is needed: what shows that it is so, one to %d of them, such as internal/shop/order.go#L10-L24, a commit or #57", mostSource))
	}
	who := memory.Reader{Project: project}
	strange := true
	var sources []string
	for _, one := range restsOn {
		o, err := l.o.Memory.Open(ctx, who, strings.TrimSpace(one))
		if errors.Is(err, memory.ErrNotHere) {
			return is, false, Refusal(fmt.Sprintf("%q is not in this project. Name lines of a file on the main branch, such as internal/shop/order.go#L10-L24, a commit that is merged, or a ticket, such as #57", one))
		}
		if err != nil {
			return is, false, err
		}
		if !slices.Contains(sources, o.Source()) {
			sources = append(sources, o.Source())
		}
		strange = strange && memory.OfStrangers(o.ID)
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	drafts, err := l.o.Store.Lessons(ctx, project)
	if err != nil {
		return is, false, err
	}
	here, err := l.o.Memory.Lessons(ctx, who)
	if err != nil {
		return is, false, err
	}
	for _, o := range here {
		if memory.SameWords(title+"\n"+text, o.Title+"\n"+o.Text) {
			return persistence.MemoryLesson{ID: o.ID, State: Holds, Title: o.Title, Text: o.Text}, true, nil
		}
	}
	waits := 0
	for _, d := range drafts { // also what was refused or taken away: whoever comes next hears why
		if d.State == Holds {
			continue
		}
		if memory.SameWords(title+"\n"+text, d.Title+"\n"+d.Text) {
			return d, true, nil
		}
		if d.State == Draft {
			waits++
		}
	}
	if waits >= l.o.Limits.Of(project, limits.LessonsWait) {
		return is, false, Refusal(fmt.Sprintf("%d lessons of this project wait for somebody who confirms them, so no more are taken. Tell the lead", waits))
	}
	is = persistence.MemoryLesson{ID: uuid.NewString(), State: Draft, Title: title, Text: text, RestsOn: sources, Strange: strange, By: by.Agent, Model: by.Model, Ticket: by.Ticket, Made: l.o.Now().UTC().Truncate(time.Millisecond)}
	return is, false, l.o.Store.PutLesson(ctx, project, is)
}

// Waiting are the drafts, the oldest first, for whoever may confirm them.
func (l *Lessons) Waiting(ctx context.Context, project string, by By) ([]persistence.MemoryLesson, error) {
	all, err := l.o.Store.Lessons(ctx, project)
	all = slices.DeleteFunc(all, func(d persistence.MemoryLesson) bool { return d.State != Draft || mayConfirm(d, by) != nil })
	slices.Reverse(all)
	return all, err
}

// Carry is a file that somebody has to bring into the repository with a pull request, or, without a text, to take out.
type Carry struct {
	File string `json:"file"`
	Text string `json:"text,omitempty"`
	Out  bool   `json:"take_out,omitempty"`
}

// ToCarry is what was decided and is not in the repository yet, because its main branch takes nothing without a pull
// request.
func (l *Lessons) ToCarry(ctx context.Context, project string) (all []Carry, err error) {
	records, err := l.o.Store.Lessons(ctx, project)
	if err != nil || !slices.ContainsFunc(records, func(d persistence.MemoryLesson) bool { return d.State == Confirmed || d.State == Leaves }) {
		return nil, err
	}
	here, err := l.o.Memory.Lessons(ctx, memory.Reader{Project: project})
	if err != nil {
		return nil, err
	}
	for _, d := range records {
		there := slices.ContainsFunc(here, func(o memory.Learned) bool { return o.Title == d.Title })
		if d.State == Confirmed && !there {
			all = append(all, Carry{File: In + foryou.Called(d.Title) + ".md", Text: written(d)})
		}
	}
	for _, is := range here {
		if d := gone(is, records); d != nil && d.State == Leaves {
			all = append(all, Carry{File: d.File, Out: true})
		}
	}
	return all, nil
}

func mayConfirm(d persistence.MemoryLesson, by By) error {
	switch {
	case by.Person:
		return nil
	case !by.Leads:
		return Refusal("the lead or a person says whether a lesson is right")
	case d.By == by.Agent:
		return Refusal("nobody confirms their own lesson. A person can, on the page Library")
	case d.Strange:
		return Refusal("it rests only on what a stranger can have written: a document, a web page, a ticket. A person can confirm it, on the page Library. When a commit or lines of a file show it too, write it again with these")
	}
	return nil
}

// Outcome is what became of a word about a lesson.
type Outcome struct {
	ID    string `json:"id"` // of what is noted about it: with it a person takes their word back
	State string `json:"state"`
	File  string `json:"file,omitempty"` // where it lies in the repository
	// Text and Bring are there when the main branch takes nothing without a pull request: the file that the lead has to
	// bring in, or has to take out.
	Text  string `json:"text,omitempty"`
	Bring string `json:"next,omitempty"`
}

// Report takes the word of somebody about a lesson or a draft.
func (l *Lessons) Report(ctx context.Context, project string, by By, id, word, why string) (Outcome, error) {
	why = strings.Join(strings.Fields(why), " ")
	switch {
	case !slices.Contains(Verdicts, word):
		return Outcome{}, Refusal("verdict is one of " + strings.Join(Verdicts, ", "))
	case why == "" && !by.Person && word != Right && word != Helped:
		return Outcome{}, Refusal("why is needed: what you have seen that shows it")
	case credential.Written(why):
		return Outcome{}, Refusal("a password or a key stands in it. Say it without")
	}
	why = short(why, 500)
	l.mu.Lock()
	defer l.mu.Unlock()
	drafts, err := l.o.Store.Lessons(ctx, project)
	if err != nil {
		return Outcome{}, err
	}
	if i := slices.IndexFunc(drafts, func(d persistence.MemoryLesson) bool { return d.ID == strings.TrimSpace(id) }); i >= 0 {
		return l.judge(ctx, project, by, drafts[i], word, why)
	}
	here, err := l.o.Memory.Lessons(ctx, memory.Reader{Project: project})
	if err != nil {
		return Outcome{}, err
	}
	asked := fileOf(id)
	i := slices.IndexFunc(here, func(o memory.Learned) bool { return fileOf(o.ID) == asked })
	if i < 0 {
		return Outcome{}, Refusal("there is no such lesson in this project. Its id is in the answers of agenity.search and agenity.ticket")
	}
	if word == Right {
		word = Helped
	}
	if err := l.o.Store.PutLessonWord(ctx, project, persistence.MemoryLessonWord{Lesson: asked, Who: by.name(), Word: word, Ticket: by.Ticket, Why: why, At: l.o.Now()}); err != nil {
		return Outcome{}, err
	}
	if word == Helped {
		return Outcome{ID: here[i].ID, State: Holds, File: asked}, nil
	}
	words, err := l.o.Store.LessonWords(ctx, project)
	if err != nil {
		return Outcome{}, err
	}
	if !by.Person && !by.Leads && len(doubts(words, here[i])) < 2 {
		return Outcome{ID: here[i].ID, State: Holds, File: asked, Bring: "It stays for now, and whoever reads it sees your doubt. When another agent, the lead or a person says the same, it goes"}, nil
	}
	return l.takeAway(ctx, project, by, here[i], drafts, words, word, why)
}

// judge says of a draft whether it becomes a lesson. A person can also take a word back, their own or that of an agent.
func (l *Lessons) judge(ctx context.Context, project string, by By, d persistence.MemoryLesson, word, why string) (Outcome, error) {
	switch {
	case d.State == Draft || d.State == Confirmed && word != Right:
	case by.Person && word == Right && slices.Contains([]string{Refused, Leaves, Gone}, d.State):
	default:
		if d.State == Holds && d.File != "" {
			return Outcome{}, Refusal("it is confirmed already, and is " + d.File + " now")
		}
		return Outcome{}, Refusal("this was decided already: " + d.State)
	}
	if err := mayConfirm(d, by); err != nil && !(d.By == by.Agent && word != Right && word != Helped) { // who wrote it may take it back
		return Outcome{}, err
	}
	d.Judge, d.Person, d.Judged, d.Why = by.Agent, by.Person, l.o.Now().UTC().Truncate(time.Millisecond), why
	if word == Wrong || word == Outdated {
		d.State = Refused
		return Outcome{ID: d.ID, State: d.State}, l.o.Store.PutLesson(ctx, project, d)
	}
	if d.State == Leaves { // it is still there
		d.State = Holds
		return Outcome{ID: d.ID, State: d.State, File: d.File}, l.o.Store.PutLesson(ctx, project, d)
	}
	file, content := In+foryou.Called(d.Title)+".md", written(d)
	message := fmt.Sprintf("docs: learned: %s\n\n%s has learned this%s, and %s has confirmed it.\n", d.Title, d.By, atTicket(d.Ticket), by.called())
	if d.State == Gone {
		file, content = d.File, d.Text
		message = fmt.Sprintf("docs: it does hold: %s\n\nIt was taken away, and %s has brought it back.\n", d.Title, by.called())
	}
	at, err := l.o.Put(ctx, project, file, []byte(content), message)
	switch {
	case err != nil && l.o.NeedsPull != nil && l.o.NeedsPull(err):
		d.State = Confirmed
		return Outcome{ID: d.ID, State: d.State, File: file, Text: content, Bring: "The main branch takes nothing without a pull request. Put this file into yours; as soon as it is merged, everybody gets it"}, l.o.Store.PutLesson(ctx, project, d)
	case err != nil:
		return Outcome{}, err
	}
	d.State, d.File = Holds, at
	if err := l.o.Store.PutLesson(ctx, project, d); err != nil {
		return Outcome{}, err
	}
	l.o.Memory.Soon()
	return Outcome{ID: d.ID, State: d.State, File: at}, nil
}

// takeAway takes a lesson out of the repository and tells those who work by it.
func (l *Lessons) takeAway(ctx context.Context, project string, by By, is memory.Learned, records []persistence.MemoryLesson, words []persistence.MemoryLessonWord, word, why string) (Outcome, error) {
	file := fileOf(is.ID)
	said := word
	if why != "" {
		said += ": " + why
	}
	record := persistence.MemoryLesson{ID: uuid.NewString(), Made: is.Changed.UTC().Truncate(time.Millisecond)}
	if i := slices.IndexFunc(records, func(d persistence.MemoryLesson) bool { return d.File == file }); i >= 0 {
		record = records[i]
	}
	whole, err := l.o.Memory.Open(ctx, memory.Reader{Project: project}, is.ID)
	if err != nil {
		return Outcome{}, err
	}
	record.File, record.Title, record.Text = file, is.Title, strings.TrimSpace(whole.Text)+"\n" // as it stands there now, so that it can come back
	record.State, record.Judge, record.Person, record.Judged, record.Why = Gone, by.Agent, by.Person, l.o.Now().UTC().Truncate(time.Millisecond), said
	out := Outcome{ID: record.ID, State: Gone, File: file}
	err = l.o.Remove(ctx, project, file, fmt.Sprintf("docs: not so any more: %s\n\n%s says %s.\n", is.Title, by.called(), strings.TrimRight(said, ".")))
	switch {
	case err != nil && l.o.NeedsPull != nil && l.o.NeedsPull(err):
		record.State = Leaves
		out.State, out.Bring = Leaves, "The main branch takes nothing without a pull request. Take this file out with yours; until then whoever reads it sees that it does not hold any more"
	case err != nil:
		return Outcome{}, err
	default:
		l.o.Memory.Soon()
	}
	if err := l.o.Store.PutLesson(ctx, project, record); err != nil {
		return Outcome{}, err
	}
	if l.o.Tell != nil {
		told := map[string]bool{by.Agent: true}
		for _, w := range words {
			if w.Lesson != file || w.Word != Given || told[w.Who] || l.o.Now().Sub(w.At) > l.o.Limits.Long(project, limits.LessonsTold) { // nobody works by it any more
				continue
			}
			told[w.Who] = true
			if err := l.o.Tell(w.Who, fmt.Sprintf("A lesson that you got with ticket #%d does not hold any more: “%s”. %s says %s.", w.Ticket, is.Title, capital(by.called()), strings.TrimRight(said, "."))); err != nil {
				fmt.Fprintf(os.Stderr, "[lessons] %s does not hear that a lesson is gone: %v\n", w.Who, err)
			}
		}
	}
	return out, nil
}

// Title is a lesson as it goes with a ticket.
type Title struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Doubt string `json:"doubt,omitempty"`
}

// For gives the lessons that fit a ticket, and notes who got them.
func (l *Lessons) For(ctx context.Context, project string, by By, ticket int, text string) ([]Title, error) {
	fit, err := l.o.Memory.LessonsFor(ctx, memory.Reader{Project: project}, text, l.o.Limits.Of(project, limits.LessonsGiven))
	if err != nil || len(fit) == 0 {
		return nil, err
	}
	words, records, err := l.noted(ctx, project)
	if err != nil {
		return nil, err
	}
	var all []Title
	for _, is := range fit {
		if gone(is, records) != nil {
			continue
		}
		file := fileOf(is.ID)
		all = append(all, Title{ID: is.ID, Title: is.Title, Doubt: against(is, words, records)})
		if !by.Person {
			if err := l.o.Store.PutLessonWord(ctx, project, persistence.MemoryLessonWord{Lesson: file, Who: by.name(), Word: Given, Ticket: ticket, At: l.o.Now()}); err != nil {
				return nil, err
			}
		}
	}
	return all, nil
}

// noted is what is known of the lessons of a project beside the repository.
func (l *Lessons) noted(ctx context.Context, project string) (words []persistence.MemoryLessonWord, records []persistence.MemoryLesson, err error) {
	if words, err = l.o.Store.LessonWords(ctx, project); err == nil {
		records, err = l.o.Store.Lessons(ctx, project)
	}
	return words, records, err
}

// Marks says of the lessons among some hits and of an open one what speaks against them. A text that was found or opened
// is shown also when that is not known.
func (l *Lessons) Marks(ctx context.Context, project string, o *memory.Opened, all ...[]memory.Hit) {
	lesson := func(kind string) bool { return kind == memory.Lesson }
	if (o == nil || !lesson(o.Kind)) && !slices.ContainsFunc(all, func(hits []memory.Hit) bool {
		return slices.ContainsFunc(hits, func(h memory.Hit) bool { return lesson(h.Kind) })
	}) {
		return
	}
	here, err := l.o.Memory.Lessons(ctx, memory.Reader{Project: project})
	words, records, no := l.noted(ctx, project)
	if err = errors.Join(err, no); err != nil {
		fmt.Fprintf(os.Stderr, "[lessons] what speaks against a lesson cannot be read: %v\n", err)
		return
	}
	doubt := map[string]string{}
	for _, is := range here {
		doubt[fileOf(is.ID)] = against(is, words, records)
	}
	if o != nil && lesson(o.Kind) {
		o.Doubt = doubt[fileOf(o.ID)]
	}
	for _, hits := range all {
		for i, h := range hits {
			if lesson(h.Kind) {
				hits[i].Doubt = doubt[fileOf(h.ID)]
			}
		}
	}
}

// gone is what is noted of a lesson that is still in the repository and does not hold any more, nil when it holds.
func gone(is memory.Learned, records []persistence.MemoryLesson) *persistence.MemoryLesson {
	for i, r := range records {
		if (r.State == Gone || r.State == Leaves) && r.File == fileOf(is.ID) && r.Judged.After(is.Changed) {
			return &records[i]
		}
	}
	return nil
}

func against(is memory.Learned, words []persistence.MemoryLessonWord, records []persistence.MemoryLesson) string {
	if r := gone(is, records); r != nil {
		return "It does not hold any more: " + r.Why
	}
	if against := doubts(words, is); len(against) > 0 {
		w := against[len(against)-1]
		return capital(By{By: ledger.By{Agent: w.Who, Person: w.Who == ""}}.called()) + " says " + w.Word + ": " + w.Why
	}
	if len(is.Moved) > 0 {
		return "What it rests on has changed since: " + strings.Join(is.Moved, ", ")
	}
	return ""
}

// doubts are the last words of all who say that it does not hold, one for each of them. What was said before its text
// was changed was about another text.
func doubts(words []persistence.MemoryLessonWord, is memory.Learned) (all []persistence.MemoryLessonWord) {
	last := map[string]persistence.MemoryLessonWord{}
	for _, w := range words {
		if w.Lesson == fileOf(is.ID) && w.Word != Given && w.At.After(is.Changed) {
			last[w.Who] = w
		}
	}
	for _, w := range last {
		if w.Word == Wrong || w.Word == Outdated {
			all = append(all, w)
		}
	}
	slices.SortFunc(all, func(a, b persistence.MemoryLessonWord) int { return a.At.Compare(b.At) })
	return all
}

// Word is what somebody has said against a lesson.
type Word struct {
	By   string `json:"by,omitempty"` // "" for a person
	Word string `json:"word"`
	Why  string `json:"why,omitempty"`
}

// Lesson is one as the page shows it.
type Lesson struct {
	ID      string    `json:"id"`
	Title   string    `json:"title"`
	Text    string    `json:"text"`
	State   string    `json:"state"`
	RestsOn []string  `json:"rests_on,omitempty"`
	Strange bool      `json:"strange,omitempty"` // only a person can confirm it
	By      string    `json:"by,omitempty"`
	Ticket  int       `json:"ticket,omitempty"`
	When    time.Time `json:"when"`
	Judge   string    `json:"judge,omitempty"`
	Person  bool      `json:"person,omitempty"` // it was a person who has confirmed it
	Moved   []string  `json:"moved,omitempty"`  // lines that it rests on have changed
	Doubt   []Word    `json:"doubt,omitempty"`
	Given   int       `json:"given"`           // with so many tickets
	Helped  int       `json:"helped"`          // so many said so
	Quiet   bool      `json:"quiet,omitempty"` // nobody has got it for a long time
}

// All are the lessons of a project: first what waits for somebody who confirms it, then what holds, the newest first.
func (l *Lessons) All(ctx context.Context, project string) ([]Lesson, error) {
	records, err := l.o.Store.Lessons(ctx, project)
	if err != nil {
		return nil, err
	}
	here, err := l.o.Memory.Lessons(ctx, memory.Reader{Project: project})
	if err != nil {
		return nil, err
	}
	words, err := l.o.Store.LessonWords(ctx, project)
	if err != nil {
		return nil, err
	}
	// What was confirmed a moment ago holds, also before the repository was read again.
	for _, r := range records {
		if r.State == Holds && l.o.Now().Sub(r.Judged) < comesWithin && !slices.ContainsFunc(here, func(o memory.Learned) bool { return fileOf(o.ID) == r.File }) {
			here = slices.Insert(here, 0, memory.Learned{Thing: memory.Thing{ID: memory.Address{Kind: memory.File, Name: r.File}.String(), Title: r.Title}, Text: r.Text, Changed: r.Judged})
		}
	}
	all := []Lesson{}
	for _, state := range []string{Draft, Confirmed} {
		for _, r := range records {
			brought := slices.ContainsFunc(here, func(o memory.Learned) bool { return o.Title == r.Title })
			if r.State == state && !brought {
				all = append(all, Lesson{ID: r.ID, Title: r.Title, Text: r.Text, State: r.State, RestsOn: r.RestsOn, Strange: r.Strange, By: r.By, Ticket: r.Ticket, When: r.Made, Judge: r.Judge, Person: r.Person})
			}
		}
	}
	for _, is := range here {
		file := fileOf(is.ID)
		one := Lesson{ID: is.ID, Title: is.Title, Text: is.Text, State: Holds, When: is.Changed, Moved: is.Moved, Doubt: []Word{}}
		for _, w := range doubts(words, is) {
			one.Doubt = append(one.Doubt, Word{By: w.Who, Word: w.Word, Why: w.Why})
		}
		if r := gone(is, records); r != nil {
			if r.State == Gone {
				continue // the repository is read again in a moment
			}
			one.ID, one.State = r.ID, Leaves
		}
		for _, r := range records {
			if r.File == file && r.State == Holds || r.State == Confirmed && r.Title == is.Title {
				one.By, one.Ticket, one.Judge, one.Person, one.RestsOn = r.By, r.Ticket, r.Judge, r.Person, r.RestsOn
			}
		}
		tickets, last := map[int]bool{}, is.Changed
		for _, w := range words {
			switch {
			case w.Lesson != file:
			case w.Word == Given:
				tickets[w.Ticket] = true
				last = later(last, w.At)
			case w.Word == Helped:
				one.Helped++
				last = later(last, w.At)
			}
		}
		one.Given, one.Quiet = len(tickets), l.o.Now().Sub(last) > l.o.Limits.Long(project, limits.LessonsQuiet)
		all = append(all, one)
	}
	return all, nil
}

func later(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}

// written is the file of a lesson. What it rests on is written as the memory finds it in every text.
func written(d persistence.MemoryLesson) string {
	var rests []string
	for _, s := range d.RestsOn {
		rests = append(rests, memory.InText(s))
	}
	return "# " + d.Title + "\n\n" + d.Text + "\n\nIt rests on " + strings.Join(rests, ", ") + ".\n"
}

// fileOf is the path of a lesson in the repository, of its address or of the path itself.
func fileOf(id string) string {
	id = strings.TrimSpace(id)
	if a, err := memory.ParseAddress(id); err == nil && a.Kind == memory.File {
		return a.Name
	}
	return id
}

func atTicket(n int) string {
	if n == 0 {
		return ""
	}
	return fmt.Sprintf(" at ticket #%d", n)
}

func capital(s string) string {
	if s == "" {
		return s
	}
	r := []rune(s)
	return strings.ToUpper(string(r[:1])) + string(r[1:])
}

func short(s string, most int) string {
	if r := []rune(s); len(r) > most {
		return strings.TrimSpace(string(r[:most-1])) + "…"
	}
	return s
}
