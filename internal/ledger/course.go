package ledger

import (
	"encoding/json"
	"maps"
	"slices"
	"sort"
	"time"
)

// Course is a project at every moment: each one at which something happened, with how things
// stood from then on. Whoever has it can go to any moment and only has to look things up
// (docs/adr/0037).
type Course struct {
	Moments []Moment // in their order
	Ways    []*Way   // by the numbers of the tickets
	Begun   int      // the moment at which the first work began, by its place, -1 while none has
	from    int      // the first moment that is written, see State.Since
}

// Moment is one at which something happened.
type Moment struct {
	// At is from when on it counted: when it was learned, and for all that the log learned when
	// it opened, when it happened. What a person saw then is what they see when they go back.
	At    time.Time
	Event *Event // what happened, at Event.At
	Lines
}

// Way is where a ticket stood, one step after the other.
type Way struct {
	Number int
	Type   string // as it is now
	Own    bool   // see Ticket
	Begun  int    // the moment at which the work at it began, by its place, -1 while nobody saw that
	Steps  []Step

	waited  waited
	into    []int // it was cut into these
	apart   int   // the moment from which on it counts apart, see Ticket.Own, -1 while it does not
	touched int   // so many moments there were before the last event of it, which can be none itself
}

// Step is how a ticket stood from a moment on.
type Step struct {
	From       int    // the moment, by its place in Course.Moments
	Place      string // see Ticket.Place
	Points     int    // that it counts
	Guessed    bool   // nobody has sized it
	Mends      bool   // it repairs our own work, so these points bring nothing, see Lines.Mends
	Back       int    // how often it came back
	Who, Model string // the agent that has it, or had it last
}

// told are the kinds that a person hears about also when they move no ticket and no line.
var told = map[Kind]bool{
	WorkHandedOver: true, ReviewPassed: true, ReviewReturned: true, ProofFailed: true,
	DeployDone: true, DeployFailed: true, DeployRestored: true, LimitReached: true, LimitReset: true,
	SprintOpened: true, SprintClosed: true,
}

func (t *Ticket) stands() Step {
	c := t.counts()
	return Step{Place: t.Place(), Points: c.scope + c.own + c.mends, Guessed: t.Points == 0, Mends: c.mends > 0, Back: t.Back, Who: t.Who, Model: t.Model}
}

// step notes the moment of an event of a ticket, unless nothing is different after it.
func (f *fold) step(e *Event, k *known, was Ticket, on time.Time) {
	if !k.Come {
		return
	}
	is, moments := k.stands(), f.Course.Moments
	moves := !was.Come || is != was.stands()
	if !moves && !told[e.Kind] && len(moments) > 0 && moments[len(moments)-1].Lines == f.now {
		return
	}
	f.tell(e, on)
	w := f.ways[k.Number]
	if w == nil {
		w = &Way{Number: k.Number, Begun: -1, apart: -1, waited: k.waited}
		f.ways[k.Number] = w
	}
	if w.Begun < 0 && !k.begun.IsZero() {
		w.Begun = len(moments)
	}
	if w.apart < 0 && k.Own {
		w.apart = len(moments)
	}
	if moves {
		is.From = len(moments)
		w.Steps = append(w.Steps, is)
	}
}

// tell notes a moment.
func (f *fold) tell(e *Event, on time.Time) {
	f.Course.Moments = append(f.Course.Moments, Moment{on, e, f.now})
}

// At is the last moment until a time, by its place, -1 before the first.
func (c Course) At(t time.Time) int {
	return sort.Search(len(c.Moments), func(i int) bool { return c.Moments[i].At.After(t) }) - 1
}

// LeftUntil is what was left from the first moment until a time, looked at so many times at even distances, the last time
// at that time: enough for a line of a few pixels. It is empty while there was nothing.
func (c Course) LeftUntil(t time.Time, times int) []int {
	if len(c.Moments) == 0 || !c.Moments[0].At.Before(t) {
		return nil
	}
	from, left := c.Moments[0].At, make([]int, times)
	step := t.Sub(from) / time.Duration(times-1)
	for i := range left {
		left[i] = c.Moments[c.At(from.Add(step*time.Duration(i)))].Left
	}
	left[times-1] = c.Moments[c.At(t)].Left
	return left
}

// Models are the IDs of the models of those who had a ticket or did something, each once.
func (c Course) Models() []string {
	all := map[string]bool{}
	for _, m := range c.Moments {
		if m.Event != nil {
			all[m.Event.By.Model] = true
		}
	}
	for _, w := range c.Ways {
		for _, s := range w.Steps {
			all[s.Model] = true
		}
	}
	delete(all, "")
	return slices.Sorted(maps.Keys(all))
}

// At is how the ticket stood at a moment, by its place in Course.Moments.
func (w *Way) At(moment int) Step {
	n := sort.Search(len(w.Steps), func(i int) bool { return w.Steps[i].From > moment })
	if n == 0 {
		return Step{}
	}
	return w.Steps[n-1]
}

// written is a Course as it goes to the page. A project of a year has 50,000 moments, so each
// line is a list of its own, and each number the difference to the one before it: most of them are 0.
// web/src/lib/course.js reads it. For somebody who has the moments before Course.from it holds those behind them, and the ways
// of the tickets to which something has happened since.
type written struct {
	From   int64            `json:"from"`            // the first of these moments, in seconds since 1970
	At     []int64          `json:"at"`              // seconds since the one before
	Late   []int64          `json:"late,omitempty"`  // in pairs: a moment, by its place in these lists, and how many seconds before it that happened
	Ticket []int            `json:"ticket"`          // 0 when it is about none
	Kind   []int            `json:"kind"`            // by its place in Kinds
	By     []int            `json:"by"`              // by its place in Names
	Lines  map[string][]int `json:"lines"`           // by the names of Lines
	Ways   [][]int          `json:"ways"`            // number, type, then for each step: moments since the one before, place, points, guessed, back, who
	Own    []int            `json:"own,omitempty"`   // the numbers of those that Agenity itself has put there
	Mends  []int            `json:"mends,omitempty"` // in pairs: the number of one that repairs our own work, and the moment from which on that was known

	Begun []int `json:"begun"` // for each of Ways: Way.Begun
	First int   `json:"first"` // Course.Begun

	Kinds  []Kind      `json:"kinds"`
	Names  [][2]string `json:"names"` // of an agent and its model. The first is nobody, the second a person
	Types  []string    `json:"types"`
	Places []string    `json:"places"`
}

// words gives each word its place in a list.
type words[T comparable] struct {
	list []T
	at   map[T]int
}

func listed[T comparable](first ...T) *words[T] {
	w := &words[T]{at: map[T]int{}}
	for _, f := range first {
		w.of(f)
	}
	return w
}

func (w *words[T]) of(word T) int {
	at, there := w.at[word]
	if !there {
		at = len(w.list)
		w.at[word], w.list = at, append(w.list, word)
	}
	return at
}

// thePerson is what By names when it was one.
const thePerson = "\x00person"

// seconds is a time in whole ones, the next one when it is between two: so nothing is there too early.
func seconds(t time.Time) int64 { return t.Add(time.Second - 1).Unix() }

// The names of Lines as they are written, and what each one is.
var lineNames = [...]string{"scope", "left", "ready", "work", "review", "built", "proven", "new", "keep", "repair", "learn", "guessed", "tickets", "done", "first", "half", "usual", "own", "own_left", "mends"}

func (l *Lines) each() [len(lineNames)]int {
	return [...]int{l.Scope, l.Left, l.Ready, l.Work, l.Review, l.Built, l.Proven, l.New, l.Keep, l.Repair, l.Learn, l.Guessed, l.Tickets, l.Done, l.First, l.Half, l.Usual, l.Own, l.OwnLeft, l.Mends}
}

// MarshalJSON writes it for the page.
func (c Course) MarshalJSON() ([]byte, error) {
	kinds, types := listed[Kind](), listed("")
	names := listed([2]string{}, [2]string{thePerson})
	places := listed("", Wishes, Ready, InWork, InReview, Unproven, Proven, Parked)
	moments := c.Moments[c.from:]
	n := len(moments)
	w := written{
		At: make([]int64, n), Ticket: make([]int, n), Kind: make([]int, n), By: make([]int, n), Ways: [][]int{}, Begun: []int{}, First: c.Begun,
		Lines: make(map[string][]int, len(lineNames)),
	}
	var lines [len(lineNames)][]int
	var before [len(lineNames)]int
	if c.from > 0 {
		before = c.Moments[c.from-1].each()
	}
	last := int64(0)
	for l, name := range lineNames {
		lines[l] = make([]int, n)
		w.Lines[name] = lines[l]
	}
	for i := range moments {
		m := &moments[i]
		at := seconds(m.At)
		if i == 0 {
			w.From, last = at, at
		}
		w.At[i], last = at-last, at
		if late := at - seconds(m.Event.At); late > 0 {
			w.Late = append(w.Late, int64(i), late)
		}
		w.Ticket[i], w.Kind[i] = m.Event.Ticket, kinds.of(m.Event.Kind)
		if m.Event.By.Agent != "" {
			w.By[i] = names.of([2]string{m.Event.By.Agent, m.Event.By.Model})
		} else if m.Event.By.Person {
			w.By[i] = 1
		}
		is := m.each()
		for l := range is {
			lines[l][i] = is[l] - before[l]
		}
		before = is
	}
	for _, way := range c.Ways {
		if way.touched < c.from {
			continue
		}
		line, from := []int{way.Number, types.of(way.Type)}, 0
		for _, s := range way.Steps {
			guessed := 0
			if s.Guessed {
				guessed = 1
			}
			line = append(line, s.From-from, places.of(s.Place), s.Points, guessed, s.Back, names.of([2]string{s.Who, s.Model}))
			from = s.From
		}
		w.Ways, w.Begun = append(w.Ways, line), append(w.Begun, way.Begun)
		if way.Own {
			w.Own = append(w.Own, way.Number)
		}
		if since := slices.IndexFunc(way.Steps, func(s Step) bool { return s.Mends }); since >= 0 {
			w.Mends = append(w.Mends, way.Number, way.Steps[since].From)
		}
	}
	names.list[1] = [2]string{}
	w.Kinds, w.Names, w.Types, w.Places = kinds.list, names.list, types.list, places.list
	return json.Marshal(w)
}
