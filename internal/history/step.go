// Package history is what agents did, in one form for every program, and who did what (docs/adr/0069).
//
// A step is short: what it was, in a few words, and when. Each program writes a record of its own, and that raw record stays
// where it is. The steps are made of it while the agent works, so that the page of an agent is the same one while it works
// and after its end.
package history

import (
	"cmp"
	"maps"
	"net/url"
	"path"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/agenity-org/agenity/internal/credential"
)

// The kinds of a step.
const (
	Told    = "told"    // somebody has written to it
	Thought = "thought" // what it thinks, where its program says so, and what it is going to do
	Read    = "read"    // it has looked at something, and nothing is another one
	Called  = "called"  // a command, or a tool of somebody
	Made    = "made"    // a file, a ticket
	Said    = "said"    // its answer
	Gave    = "gave"    // work or a message to another agent
	Asked   = "asked"   // a question to a person
	Stopped = "stopped" // it was interrupted, or its model gave no answer
)

// What a step is of. The page has a word and a sign for each.
const (
	File    = "file"
	Search  = "search" // in the files
	Web     = "web"
	Ticket  = "ticket"
	Known   = "known" // what the project knows
	Command = "command"
	Agenity = "agenity" // one of its tools. The title is its name
	Tool    = "tool"    // of somebody else. More says of whom
	Plan    = "plan"
	Merge   = "merge"
	Lesson  = "lesson"
	Agent   = "agent"  // that it has started
	Helper  = "helper" // inside of its program
	Person  = "person"
	Hidden  = "hidden" // the words are for one person alone
)

// Step is one thing that an agent did.
type Step struct {
	N       int       `json:"n"`
	At      time.Time `json:"at"`
	Kind    string    `json:"kind"`
	Of      string    `json:"of,omitempty"`
	Title   string    `json:"title,omitempty"`
	More    string    `json:"more,omitempty"`
	By      string    `json:"by,omitempty"` // who has told it, or whom it told
	Ticket  int       `json:"ticket,omitempty"`
	Count   int       `json:"count,omitempty"` // so many of this one after the other, when it is more than one
	Added   int       `json:"added,omitempty"` // lines
	Removed int       `json:"removed,omitempty"`
	On      bool      `json:"on,omitempty"` // it goes on
	OK      *bool     `json:"ok,omitempty"` // nil while nobody knows
	Why     string    `json:"why,omitempty"`
	Took    int       `json:"took,omitempty"` // seconds

	rev int64 // of the talk, when it was changed last
}

// Thing is what an agent has made.
type Thing struct {
	Of      string    `json:"of"`
	Title   string    `json:"title"`
	Ticket  int       `json:"ticket,omitempty"`
	Count   int       `json:"count"` // how often it was at it
	Added   int       `json:"added,omitempty"`
	Removed int       `json:"removed,omitempty"`
	At      time.Time `json:"at"` // the last time
}

// Use is what an agent has called.
type Use struct {
	Of     string    `json:"of"`
	Title  string    `json:"title"`
	Count  int       `json:"count"`
	Failed int       `json:"failed,omitempty"`
	At     time.Time `json:"at"`
}

const (
	mostSteps  = 2000 // of one agent. With these its row has about 0.1 MB, packed
	goAtOnce   = 200  // so many are left out together
	mostThings = 500
	inTitle    = 200 // letters
	inMore     = 240
	inWords    = 600 // of an answer
)

// Talk is what an agent did, as far as its record was read.
type Talk struct {
	Steps  []Step         `json:"steps"`
	Last   int            `json:"last"`           // the number of the newest step
	Left   int            `json:"left,omitempty"` // so many are left out. The raw record has them
	Made   []Thing        `json:"made,omitempty"`
	Called []Use          `json:"called,omitempty"`
	First  string         `json:"first,omitempty"` // what it was told first
	Says   string         `json:"says,omitempty"`  // its last words
	Open   map[string]int `json:"open,omitempty"`  // the calls that go on, with the number of their step
	Hears  []string       `json:"hears,omitempty"` // those of them that bring a message
	Cwd    string         `json:"cwd,omitempty"`
	Aside  bool           `json:"aside,omitempty"` // it was told something for one person alone, and so its answer is too
	Owed   bool           `json:"owed,omitempty"`  // it has not answered that yet, and its turn goes on

	// Begins is when an agent came to the projects that this is about. Its record has what it did in others before, and that
	// is left out here.
	Begins time.Time `json:"begins,omitzero"`

	// Alone says that the words of a message are for one person, so that nobody reads them here.
	Alone func(message string) bool `json:"-"`

	until time.Time
	rev   int64
}

// Until is a copy of it for what was done before a moment: whatever its record says of later is left out.
func (t *Talk) Until(at time.Time) *Talk {
	is := *t
	is.Steps, is.Made, is.Called, is.Hears, is.Open, is.until = slices.Clone(t.Steps), slices.Clone(t.Made), slices.Clone(t.Called), slices.Clone(t.Hears), maps.Clone(t.Open), at
	return &is
}

// Anew is one for what is done from that moment on. What was said last for one person alone still is: its answer can come yet.
func (t *Talk) Anew(at time.Time) *Talk {
	return &Talk{Cwd: t.Cwd, Aside: t.Aside, Owed: t.Owed, Hears: slices.Clone(t.Hears), Begins: at, rev: t.rev + 1}
}

// isOf says whether something that was done then belongs to it.
func (t *Talk) isOf(at time.Time) bool {
	return !at.Before(t.Begins) && (t.until.IsZero() || at.Before(t.until))
}

// Rev grows with each change.
func (t *Talk) Rev() int64 { return t.rev }

// Since are the steps that were changed after a revision.
func (t *Talk) Since(rev int64) (all []Step) {
	for i := len(t.Steps) - 1; i >= 0; i-- {
		if s := t.Steps[i]; s.rev > rev {
			all = append(all, s)
		} else if t.Last-s.N > 2*goAtOnce { // no call goes on behind so many others
			break
		}
	}
	slices.Reverse(all)
	return all
}

// Newest are the last steps.
func (t *Talk) Newest(n int) []Step { return slices.Clone(t.Steps[max(0, len(t.Steps)-n):]) }

// Counts are those of its list: all steps with those that are left out, what it has made and how often it has called.
func (t *Talk) Counts() (steps, made, called int) {
	for _, s := range t.Steps {
		steps += max(1, s.Count)
	}
	for _, u := range t.Called {
		called += u.Count
	}
	return steps + t.Left, len(t.Made), called
}

func (t *Talk) at(n int) *Step {
	i, is := slices.BinarySearchFunc(t.Steps, n, func(s Step, n int) int { return cmp.Compare(s.N, n) })
	if !is {
		return nil
	}
	return &t.Steps[i]
}

func (t *Talk) touch(s *Step) {
	t.rev++
	s.rev = t.rev
}

// adds takes in a step. call is the ID by which its end is told, "" for one that has none.
func (t *Talk) adds(s Step, call string) *Step {
	last := t.at(t.Last)
	alike := last != nil && last.Kind == s.Kind && last.Of == s.Of && (s.Kind == Read && s.Of == File || s.Kind == Made && s.Of == File && last.Title == s.Title)
	switch {
	case alike:
		last.Count = max(1, last.Count) + 1
		last.Added, last.Removed = last.Added+s.Added, last.Removed+s.Removed
		last.On = last.On || call != ""
	default:
		t.Last++
		s.N, s.On, s.At = t.Last, call != "", s.At.UTC()
		t.Steps = append(t.Steps, s)
		last = &t.Steps[len(t.Steps)-1]
	}
	if call != "" {
		if t.Open == nil {
			t.Open = map[string]int{}
		}
		t.Open[call] = last.N
	}
	t.touch(last)
	t.counts(s)
	if len(t.Steps) > mostSteps {
		t.leavesOut()
		last = t.at(t.Last)
	}
	return last
}

// ends notes how a call has ended.
func (t *Talk) ends(call string, at time.Time, ok bool, why string) *Step {
	n, is := t.Open[call]
	if !is {
		return nil
	}
	delete(t.Open, call)
	s := t.at(n)
	if s == nil {
		return nil
	}
	s.On = false
	for _, other := range t.Open {
		s.On = s.On || other == n
	}
	if s.Count <= 1 || !ok {
		s.OK = &ok
	}
	if took := int(at.Sub(s.At) / time.Second); took > 0 {
		s.Took = took
	}
	if !ok {
		s.Why = short(why, inTitle)
		if i := slices.IndexFunc(t.Called, func(u Use) bool { return u.Of == s.Of && u.Title == useOf(*s) }); i >= 0 && s.Kind == Called {
			t.Called[i].Failed++
		}
	}
	t.touch(s)
	return s
}

// nothingGoesOn is when its program has ended, or its turn.
func (t *Talk) nothingGoesOn() {
	for call, n := range t.Open {
		if s := t.at(n); s != nil && s.On {
			s.On = false
			t.touch(s)
		}
		delete(t.Open, call)
	}
	t.Hears = nil
}

// Ends is when whoever did all this has stopped: nothing goes on any more.
func (t *Talk) Ends() { t.nothingGoesOn() }

// Hides says whether something in it is for one person alone.
func (t *Talk) Hides() bool {
	return t.Aside || slices.ContainsFunc(t.Steps, func(s Step) bool { return s.Of == Hidden })
}

// Copy is for whoever reads it while its agent works.
func (t *Talk) Copy() *Talk {
	is := *t
	is.Steps, is.Made, is.Called = slices.Clone(t.Steps), slices.Clone(t.Made), slices.Clone(t.Called)
	is.Open, is.Hears, is.Alone = nil, nil, nil
	return &is
}

// useOf is by what the calls of a command or a tool are counted together: "npm test" is one, whatever stands behind it.
func useOf(s Step) string {
	if s.Of != Command {
		return s.Title
	}
	words := strings.Fields(cmp.Or(s.More, s.Title))
	for len(words) > 1 && (strings.Contains(words[0], "=") || slices.Contains([]string{"cd", "env", "sudo", "time"}, words[0])) {
		if words[0] == "cd" { // cd x && npm test
			i := slices.Index(words, "&&")
			if i < 0 || i+1 >= len(words) {
				break
			}
			words = words[i+1:]
			continue
		}
		words = words[1:]
	}
	if len(words) == 0 {
		return ""
	}
	name := path.Base(words[0])
	if len(words) > 1 && !strings.HasPrefix(words[1], "-") && !strings.ContainsAny(words[1], "/.\"'$|&<>=*") {
		name += " " + words[1]
	}
	return short(name, 60)
}

func (t *Talk) counts(s Step) {
	switch s.Kind {
	case Made:
		i := slices.IndexFunc(t.Made, func(m Thing) bool {
			return m.Of == s.Of && (s.Ticket != 0 && m.Ticket == s.Ticket || s.Ticket == 0 && m.Title == s.Title)
		})
		if i < 0 {
			if len(t.Made) >= mostThings {
				return
			}
			t.Made = append(t.Made, Thing{Of: s.Of, Title: s.Title, Ticket: s.Ticket})
			i = len(t.Made) - 1
		}
		m := &t.Made[i]
		m.Count, m.Added, m.Removed, m.At = m.Count+1, m.Added+s.Added, m.Removed+s.Removed, s.At
		m.Title = cmp.Or(s.Title, m.Title)
	case Called:
		what := useOf(s)
		i := slices.IndexFunc(t.Called, func(u Use) bool { return u.Of == s.Of && u.Title == what })
		if i < 0 {
			if len(t.Called) >= mostThings {
				return
			}
			t.Called = append(t.Called, Use{Of: s.Of, Title: what})
			i = len(t.Called) - 1
		}
		t.Called[i].Count++
		t.Called[i].At = s.At
	}
}

// leavesOut makes room. What an agent has read and thought goes first, and of all that the oldest.
func (t *Talk) leavesOut() {
	go1, old := 0, len(t.Steps)-goAtOnce
	for _, kinds := range [][]string{{Read, Thought}, {Read, Thought, Called, Gave}, nil} {
		kept := t.Steps[:0]
		for i, s := range t.Steps {
			if go1 < goAtOnce && i < old && !s.On && (kinds == nil || slices.Contains(kinds, s.Kind)) {
				go1++
				t.Left += max(1, s.Count)
				continue
			}
			kept = append(kept, s)
		}
		t.Steps, old = kept, len(kept)-goAtOnce
		if go1 >= goAtOnce {
			return
		}
	}
}

// line is a text as one line without what gives a secret away.
func line(text string, letters int) string {
	if len(text) > 4000 { // it is cut anyway, and the rules read all of it
		text = strings.ToValidUTF8(text[:4000], "")
	}
	text = credential.Without(text)
	var b strings.Builder
	space := false
	for _, r := range text {
		if unicode.IsSpace(r) || unicode.IsControl(r) {
			space = b.Len() > 0
			continue
		}
		if !unicode.IsPrint(r) {
			continue
		}
		if space {
			b.WriteByte(' ')
			space = false
		}
		b.WriteRune(r)
		if b.Len() > 4*letters+8 {
			break
		}
	}
	return short(b.String(), letters)
}

// firstLine is the first one with something in it.
func firstLine(text string) string {
	for l := range strings.Lines(text) {
		if l = strings.TrimSpace(l); l != "" {
			return l
		}
	}
	return ""
}

func short(text string, letters int) string {
	if utf8.RuneCountInString(text) <= letters {
		return text
	}
	return strings.TrimSpace(string([]rune(text)[:letters-1])) + "…"
}

// fileIn is a file as somebody in the folder of the work calls it. One somewhere else keeps its last two names: where it lies
// on that computer is nobody's business.
func (t *Talk) fileIn(name string) string {
	name = strings.TrimSpace(name)
	if t.Cwd != "" {
		if in, is := strings.CutPrefix(name, strings.TrimSuffix(t.Cwd, "/")+"/"); is {
			return line(in, inTitle)
		}
	}
	if strings.HasPrefix(name, "/") || strings.HasPrefix(name, "~") {
		name = path.Join(path.Base(path.Dir(name)), path.Base(name))
	}
	return line(strings.TrimPrefix(name, "./"), inTitle)
}

// siteOf is where an address leads, without what somebody has put behind it.
func siteOf(address string) string {
	u, err := url.Parse(strings.TrimSpace(address))
	if err != nil || u.Host == "" {
		return line(address, inTitle)
	}
	return line(u.Host+strings.TrimSuffix(u.Path, "/"), inTitle)
}

func lines(text string) int {
	if text == "" {
		return 0
	}
	return strings.Count(strings.TrimSuffix(text, "\n"), "\n") + 1
}
