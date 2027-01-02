// Package asks keeps what the projects of one Agenity want of each other (docs/adr/0054).
//
// An ask belongs to two projects and not to their agents, so it stays when a lead changes, moves or begins anew. Here are its
// states, who can make which step, when two are the same, who has to hear of it next, and who waits for whom in a circle. It
// asks no agent, no network and no model.
package asks

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/agenity-org/agenity/internal/foryou"
	"github.com/agenity-org/agenity/internal/limits"
)

// State is how far an ask is.
type State string

const (
	Asked     State = "asked"
	Taken     State = "taken"      // the other project does it
	Answered  State = "answered"   // in words
	Delivered State = "delivered"  // with something to show
	Declined  State = "declined"   // with the reason
	TakenBack State = "taken back" // nobody needs it any more
	Gone      State = "gone"       // one of the two projects is not there any more
	Found     State = "found"      // nobody was asked: what the other project has written down may answer it
)

// Ask is what one project wants of another one.
type Ask struct {
	ID        string    `json:"id"`   // ask-7
	From      string    `json:"from"` // the projects
	To        string    `json:"to"`
	What      string    `json:"what"`
	Why       string    `json:"why,omitempty"`
	Meanwhile string    `json:"meanwhile,omitempty"`
	Ticket    int       `json:"ticket,omitempty"` // of the project that asks: it waits
	Repo      string    `json:"repo,omitempty"`   // of that ticket
	Need      time.Time `json:"need,omitzero"`    // it matters until then
	At        time.Time `json:"at"`
	State     State     `json:"state"`
	With      string    `json:"with,omitempty"` // the same was asked before by somebody else, in this one: both get one answer

	Took     time.Time `json:"took,omitzero"`
	TookBy   string    `json:"took_by,omitempty"` // the lasting ID of the agent
	Till     time.Time `json:"till,omitzero"`     // when they want to have done it
	Work     int       `json:"work,omitempty"`    // their ticket for it
	WorkRepo string    `json:"work_repo,omitempty"`

	Ended time.Time `json:"ended,omitzero"`
	Said  string    `json:"said,omitempty"`  // the answer, or the reason
	Shown string    `json:"shown,omitempty"` // what there is to look at

	Told    []Told    `json:"told,omitempty"`  // who heard of it in the project that is asked, since something is due
	Silent  time.Time `json:"silent,omitzero"` // the one who asked heard then that nothing comes
	Without time.Time `json:"person,omitzero"` // the one who asked heard then to go on without it. Before 0098 the person was asked
	Heard   time.Time `json:"heard,omitzero"`  // the one who asked heard how it ended
	Off     time.Time `json:"off,omitzero"`    // it was taken back, and the ones who did it heard that

	Read   []string `json:"read,omitempty"`   // other projects that got this answer
	Logged int      `json:"logged,omitempty"` // the log knows that the ticket waits (1), and that it waits no more (2)
}

// Told is one time that an agent heard of it.
type Told struct {
	By string    `json:"by"` // its lasting ID
	At time.Time `json:"at"`
}

// Open says whether something is still to come.
func (a Ask) Open() bool { return a.Ended.IsZero() }

// Waits says whether a ticket waits for it.
func (a Ask) Waits() bool { return a.Open() && a.Ticket > 0 && a.Without.IsZero() }

// Stops says whether those who do it have to hear that nobody needs it any more.
func (a Ask) Stops() bool {
	return (a.State == TakenBack || a.State == Gone) && !a.Took.IsZero() && a.Off.IsZero()
}

// IsQuestion says whether words can answer it. Nobody has to say so: models write the sign.
func (a Ask) IsQuestion() bool { return strings.ContainsAny(a.What, "?？؟") }

// Offer is what a project does for the others, and how one asks for it.
type Offer struct {
	Text string    `json:"text"`
	At   time.Time `json:"at"`
}

// Was is what became of an ask.
type Was int

const (
	New   Was = iota
	Same      // this project has asked it already, and it is open
	Known     // the answer is there
)

const (
	most       = 2000
	stillKnown = 7 * 24 * time.Hour // so long the answer that another project got counts
	justNow    = time.Hour          // and the one that this project got itself
	mostWords  = 4000               // letters of one text
)

// List is all of them, in one small file.
type List struct {
	path   string
	Limits limits.Reads // of the work. It is set before anybody uses the list

	mu    sync.Mutex
	known bool
	moved int
	kept  struct {
		Asks   []Ask            `json:"asks"` // the oldest first
		Last   int              `json:"last"` // the number of the newest one
		Offers map[string]Offer `json:"offers,omitempty"`
	}
}

// In is the list that lies in this folder.
func In(dir string) *List { return &List{path: filepath.Join(dir, "asks.json")} }

// same says whether both want the same of the same project.
func same(a, b Ask) bool { return a.To == b.To && foryou.Meaning(a.What) == foryou.Meaning(b.What) }

// Before is what is known of an ask before anybody is asked: it is open already, or its answer is there. New says that nothing
// is. seen says that what the other project has written down was shown to this one, and did not answer it.
func (l *List) Before(a Ask) (is Ask, was Was, seen bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.loadLocked()
	i, was, seen := l.beforeLocked(a)
	if i < 0 {
		return Ask{}, was, seen
	}
	o := &l.kept.Asks[i]
	if was == Known && o.From != a.From { // it is shown once: whoever asks again wants another one
		o.Read = append(o.Read, a.From)
		l.saveLocked()
	}
	return *o, was, seen
}

func (l *List) beforeLocked(a Ask) (at int, was Was, seen bool) {
	for i, o := range slices.Backward(l.kept.Asks) {
		if !same(o, a) {
			continue
		}
		mine := o.From == a.From
		switch {
		case mine && o.Open() && (o.Ticket == a.Ticket || o.Ticket == 0 || a.Ticket == 0):
			return i, Same, seen
		case mine && o.State == Found:
			seen = seen || a.At.Sub(o.Ended) < stillKnown
		case mine && (o.State == Answered || o.State == Delivered || o.State == Declined) && (o.Heard.IsZero() || a.At.Sub(o.Ended) < justNow):
			return i, Known, seen // it has not heard that yet, or has begun anew and forgotten it
		case !mine && o.State == Answered && slices.Contains(o.Read, a.From):
			return -1, New, seen // it knows that one, and those before it are older
		case !mine && o.State == Answered && a.At.Sub(o.Ended) < stillKnown:
			return i, Known, seen
		}
	}
	return -1, New, seen
}

// Add asks. The same one that is open already is that one, with the ticket that is named now.
func (l *List) Add(a Ask) (Ask, Was) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.loadLocked()
	if i, was, _ := l.beforeLocked(a); was == Same {
		if o := &l.kept.Asks[i]; o.Ticket == 0 && a.Ticket > 0 {
			o.Ticket, o.Repo = a.Ticket, a.Repo
			l.saveLocked()
		}
		return l.kept.Asks[i], Same
	}
	a.State = Asked
	for _, o := range l.kept.Asks {
		if o.Open() && o.With == "" && o.State == Asked && same(o, a) {
			a.With = o.ID
		}
	}
	return l.addLocked(a), New
}

// Found notes that what the other project has written down was shown to this one, and that nobody was asked.
func (l *List) Found(a Ask, said string) Ask {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.loadLocked()
	a.State, a.Ended, a.Heard, a.Said, a.Ticket, a.Repo = Found, a.At, a.At, said, 0, ""
	return l.addLocked(a)
}

func (l *List) addLocked(a Ask) Ask {
	l.kept.Last++
	a.ID, a.What, a.Why, a.Meanwhile = fmt.Sprintf("ask-%d", l.kept.Last), cut(a.What), cut(a.Why), cut(a.Meanwhile)
	over := func(o Ask) bool { return !o.Open() && !o.Heard.IsZero() } // what somebody still has to hear stays
	l.kept.Asks = append(slices.DeleteFunc(l.kept.Asks, func(o Ask) bool { return over(o) && a.At.Sub(o.Ended) > l.Limits.Long("", limits.AsksKept) }), a)
	for n := len(l.kept.Asks) - most; n > 0; n-- {
		i := slices.IndexFunc(l.kept.Asks, over)
		if i < 0 {
			break
		}
		l.kept.Asks = slices.Delete(l.kept.Asks, i, i+1)
	}
	l.saveLocked()
	return a
}

func cut(text string) string {
	text = strings.TrimSpace(text)
	if letters := []rune(text); len(letters) > mostWords {
		return string(letters[:mostWords]) + " …"
	}
	return text
}

// Number reads an ID in the forms in which models write it: "ask-7", "ask 7", "#7", "7".
func Number(id string) string {
	id = strings.TrimLeft(strings.ToLower(strings.TrimSpace(id)), "ask-_ #")
	if n, err := strconv.Atoi(id); err == nil && n > 0 {
		return fmt.Sprintf("ask-%d", n)
	}
	return ""
}

// one is the ask that a project means, on its side of it: the one with this ID, or the only one when it names none.
func (l *List) oneLocked(id, project string, asked bool) (int, error) {
	side := func(a Ask) string {
		if asked {
			return a.To
		}
		return a.From
	}
	var open []int
	for i, a := range l.kept.Asks {
		if side(a) != project || a.State == Found {
			continue
		}
		if Number(id) == a.ID {
			if !a.Open() {
				return -1, fmt.Errorf("%s is over since %s: it is %s. Nothing was changed, and nobody waits for a word about it", a.ID, a.Ended.UTC().Format("15:04 UTC on 2 January"), a.State)
			}
			return i, nil
		}
		if a.Open() && (!asked || a.With == "") {
			open = append(open, i)
		}
	}
	switch {
	case strings.TrimSpace(id) == "" && len(open) == 1:
		return open[0], nil
	case len(open) == 0 && asked:
		return -1, errors.New("no other project waits for something of yours, so nothing was changed")
	case len(open) == 0:
		return -1, errors.New("your project waits for no other one, so nothing was changed")
	}
	var all []string
	for _, i := range open {
		all = append(all, fmt.Sprintf("%s: %s", l.kept.Asks[i].ID, Short(l.kept.Asks[i].What, 100)))
	}
	return -1, fmt.Errorf("which one? Say it with id. Nothing was changed. Open are:\n%s", strings.Join(all, "\n"))
}

// alongLocked are the places of an ask and of those that were asked with it.
func (l *List) alongLocked(i int) []int {
	all, head := []int{i}, cmp.Or(l.kept.Asks[i].With, l.kept.Asks[i].ID)
	for n, a := range l.kept.Asks {
		if n != i && a.Open() && (a.ID == head || a.With == head) {
			all = append(all, n)
		}
	}
	return all
}

// Take is what the asked project says when it does it.
type Take struct {
	By     string // the lasting ID of the agent
	Ticket int
	Repo   string
	Till   time.Time
}

// Takes notes that a project does what it was asked for. Again changes the time or the ticket.
func (l *List) Takes(id, project string, t Take, now time.Time) (Ask, error) {
	return l.step(id, project, true, func(a *Ask) {
		if a.State != Taken {
			a.Took = now
		}
		a.State, a.TookBy, a.Till = Taken, t.By, t.Till
		if t.Ticket > 0 {
			a.Work, a.WorkRepo = t.Ticket, t.Repo
		}
		a.Told, a.Silent = nil, time.Time{}
	})
}

// Answers ends it: with what somebody can look at it is delivered, else it is answered in words.
func (l *List) Answers(id, project, said, shown string, now time.Time) (Ask, error) {
	if strings.TrimSpace(said)+strings.TrimSpace(shown) == "" {
		return Ask{}, errors.New("text is needed: the answer, or what was done")
	}
	return l.step(id, project, true, func(a *Ask) {
		a.State, a.Ended, a.Said, a.Shown = Answered, now, cut(said), cut(shown)
		if a.Shown != "" {
			a.State = Delivered
		}
	})
}

// Declines ends it with the reason.
func (l *List) Declines(id, project, why string, now time.Time) (Ask, error) {
	if strings.TrimSpace(why) == "" {
		return Ask{}, errors.New("why is needed, so that they can do something else. Nothing was changed")
	}
	return l.step(id, project, true, func(a *Ask) { a.State, a.Ended, a.Said = Declined, now, cut(why) })
}

func (l *List) step(id, project string, asked bool, does func(*Ask)) (Ask, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.loadLocked()
	i, err := l.oneLocked(id, project, asked)
	if err != nil {
		return Ask{}, err
	}
	for _, n := range l.alongLocked(i) {
		does(&l.kept.Asks[n])
	}
	l.saveLocked()
	return l.kept.Asks[i], nil
}

// TakesBack ends an ask of a project that it does not need any more. Others that asked the same go on.
func (l *List) TakesBack(id, project, why string, now time.Time) (Ask, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.loadLocked()
	i, err := l.oneLocked(id, project, false)
	if err != nil {
		return Ask{}, err
	}
	l.endLocked(i, TakenBack, why, now)
	l.kept.Asks[i].Heard = now // whoever says it knows it
	l.saveLocked()
	return l.kept.Asks[i], nil
}

// Ends is what the daemon does with those for which is says so.
func (l *List) Ends(state State, why, shown string, now time.Time, is func(Ask) bool) (ended []Ask) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.loadLocked()
	for i := range l.kept.Asks {
		if a := &l.kept.Asks[i]; a.Open() && is(*a) {
			a.Shown = shown
			l.endLocked(i, state, why, now)
			ended = append(ended, *a)
		}
	}
	if ended != nil {
		l.saveLocked()
	}
	return ended
}

func (l *List) endLocked(i int, state State, why string, now time.Time) {
	a := &l.kept.Asks[i]
	a.State, a.Ended, a.Said = state, now, cut(why)
	if a.With != "" {
		return
	}
	next := "" // of those that asked the same one goes first now
	for n := range l.kept.Asks {
		if o := &l.kept.Asks[n]; o.With == a.ID && o.Open() {
			if o.With = next; next == "" {
				next = o.ID
				o.Told, o.Silent = a.Told, a.Silent
				l.kept.Asks[i].Off = now // it is still needed
			}
		}
	}
}

// Change changes one, which has to be there.
func (l *List) Change(id string, how func(*Ask)) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.loadLocked()
	if i := slices.IndexFunc(l.kept.Asks, func(a Ask) bool { return a.ID == id }); i >= 0 {
		how(&l.kept.Asks[i])
		l.saveLocked()
	}
}

// All are those for which is says so, the oldest first.
func (l *List) All(is func(Ask) bool) []Ask {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.loadLocked()
	all := []Ask{}
	for _, a := range l.kept.Asks {
		if is(a) {
			all = append(all, a)
		}
	}
	return all
}

// One is the ask with this ID.
func (l *List) One(id string) (Ask, bool) {
	all := l.All(func(a Ask) bool { return a.ID == id })
	return append(all, Ask{})[0], len(all) > 0
}

// Offers says what a project does for the others, "" when nothing any more.
func (l *List) Offers(project, text string, now time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.loadLocked()
	if text = Short(strings.Join(strings.Fields(text), " "), 300); text == "" {
		delete(l.kept.Offers, project)
	} else {
		if l.kept.Offers == nil {
			l.kept.Offers = map[string]Offer{}
		}
		l.kept.Offers[project] = Offer{text, now}
	}
	l.saveLocked()
}

// Offered is what the projects do for each other, by their names.
func (l *List) Offered() map[string]Offer {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.loadLocked()
	all := make(map[string]Offer, len(l.kept.Offers))
	for project, offer := range l.kept.Offers {
		all[project] = offer
	}
	return all
}

// Renamed gives everything of a project to its new name.
func (l *List) Renamed(from, to string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.loadLocked()
	for i := range l.kept.Asks {
		if a := &l.kept.Asks[i]; a.From == from {
			a.From = to
		} else if a.To == from {
			a.To = to
		}
	}
	if offer, is := l.kept.Offers[from]; is {
		delete(l.kept.Offers, from)
		l.kept.Offers[to] = offer
	}
	l.saveLocked()
}

// Moved is a number that is another one after each change, for whoever shows it.
func (l *List) Moved() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.moved
}

// Short is a text in one line, not longer than that.
func Short(text string, letters int) string {
	text = strings.Join(strings.Fields(text), " ")
	if all := []rune(text); len(all) > letters {
		return string(all[:letters]) + " …"
	}
	return text
}

// ─── the file ────────────────────────────────────────────────────

func (l *List) loadLocked() {
	if l.known {
		return
	}
	l.known = true
	b, err := os.ReadFile(l.path)
	if err == nil {
		err = json.Unmarshal(b, &l.kept)
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		fmt.Fprintf(os.Stderr, "[asks] what the projects want of each other is not known any more: %v\n", err)
	}
}

// saveLocked writes it down. When that does not work, it holds until the daemon ends, and the log says why.
func (l *List) saveLocked() {
	l.moved++
	b, err := json.Marshal(l.kept)
	if err == nil {
		if err = os.WriteFile(l.path+".tmp", b, 0o600); err == nil {
			err = os.Rename(l.path+".tmp", l.path)
		}
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "[asks] what the projects want of each other cannot be noted: %v\n", err)
	}
}
