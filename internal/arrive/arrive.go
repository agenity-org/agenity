// Package arrive is how a project that runs already moves in with what is known about it (docs/adr/0056): the
// files that somebody brings, the things that stand in them with their places, what contradicts itself, and what
// is written from it. A model says where something stands and what it is, and never what it says: the words are
// taken from the place. The package has no network, no clock and no model.
package arrive

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/agenity-org/agenity/internal/credential"
	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/limits"
	"github.com/agenity-org/agenity/internal/own"
)

// Kind is what a thing is.
type Kind string

const (
	Rule    Kind = "rule"    // of this project
	Always  Kind = "always"  // a rule of the person for all their projects
	Decided Kind = "decided" // with its reason, where one stands there
	Refused Kind = "refused" // tried or proposed, and not taken
	Fact    Kind = "fact"    // good to know
	Task    Kind = "task"    // open
	Waits   Kind = "waits"   // open, and somebody or something else comes first
	Stood   Kind = "stood"   // what was worked on last
	Next    Kind = "next"    // what comes next
	Done    Kind = "done"
	Order   Kind = "order" // it tells whoever reads it to do something
)

// Kinds are all of them, in the order of the page.
var Kinds = []Kind{Stood, Next, Rule, Always, Decided, Refused, Fact, Task, Waits, Done, Order}

// Where a file comes from, beside the names of programs.
const (
	Given        = "given"
	InRepository = "repository"
)

// File is one that came in, without the lines that give a secret away.
type File struct {
	Name       string    `json:"name"`
	From       string    `json:"from"`
	Everywhere bool      `json:"everywhere,omitempty"` // its rules hold for all projects of the person
	Changed    time.Time `json:"changed,omitzero"`
	Lines      int       `json:"lines"`
	Out        []int     `json:"out,omitempty"` // the lines that are held back, because they could hold a secret. 0 is its name
	Text       string    `json:"-"`

	Held map[int]string `json:"-"` // what stands in them. It goes nowhere before the person lets it in

	Lies string   `json:"lies,omitempty"` // where the same file lies in the repository
	Sums []string `json:"sums,omitempty"` // of its content, as Git counts them, until somebody has looked for it there
}

// Place is where something stands.
type Place struct {
	File string `json:"file"`
	From int    `json:"from"`
	To   int    `json:"to"`
}

// Why a thing is not ticked by itself.
const (
	Orders   = "orders"   // it gives an order to whoever reads it
	Unsure   = "unsure"   // the model was not sure
	Contrary = "contrary" // another thing that counts says the opposite, see Than
	IsDone   = "done"     // it is done, says another place or the Git server
	There    = "there"    // it is there already: in the repository, or as a ticket
	Secret   = "secret"   // it could give one away, so it is not noted about a person
)

// Way is where a thing goes when the person begins.
type Way string

const (
	ToTicket Way = "ticket"
	ToPull   Way = "pull"   // into the repository, with the one pull request
	Inside   Way = "inside" // it stays in Agenity, where its person and the agents that work for them in this project find it
	ToPerson Way = "person" // theirs alone, for all their projects
	ToLead   Way = "lead"   // onto the page with which the lead begins
	Stays    Way = "stays"  // it stands in the repository, in a file that came along: nothing of it is written a second time
	NoWay    Way = ""
)

// Thing is one of what stands in the files.
type Thing struct {
	ID    string  `json:"id"` // of its words
	Kind  Kind    `json:"kind"`
	Text  string  `json:"text"`
	Under string  `json:"under,omitempty"` // the headings above it
	In    []Place `json:"in"`
	Take  bool    `json:"take"`
	Why   string  `json:"why,omitempty"`
	Than  string  `json:"than,omitempty"` // the ID of the thing that counts instead
	// What the person did with it stays, whatever comes in later.
	Set   bool `json:"set,omitempty"`   // they ticked it, or took it out
	Moved bool `json:"moved,omitempty"` // they said what it is
	Said  bool `json:"said,omitempty"`  // they wrote its words

	Ticket int    `json:"ticket,omitempty"` // it is this one, or became it
	Closed bool   `json:"closed,omitempty"` // and that one is closed
	Became bool   `json:"became,omitempty"` // it has its place in Agenity
	New    bool   `json:"new,omitempty"`    // it came with the newest files, after a beginning
	Lies   string `json:"lies,omitempty"`   // the file of the repository in which it stands, of one that stays there

	Way    Way  `json:"way,omitempty"`
	Names  bool `json:"names,omitempty"`  // everybody can read the repository, and this could name a person or a company
	Nobody bool `json:"nobody,omitempty"` // it does not, says the person

	unsure bool
}

// Ask is a question to the person: two things that cannot both be true.
type Ask struct {
	ID     string `json:"id"`
	Kind   string `json:"kind"` // Against, OpenOrDone
	A      string `json:"a"`    // the ID of the thing that counts when nobody answers
	B      string `json:"b,omitempty"`
	Ticket int    `json:"ticket,omitempty"`
	Answer string `json:"answer,omitempty"` // "a", "b" or "both"; "done" or "open"
}

const (
	Against    = "against" // A and B say the opposite of each other
	OpenOrDone = "done"    // A is open here, and done says B or the ticket
)

// The states of an arrival.
const (
	Reads = "reads" // somebody sorts the texts
	Look  = "look"  // the person looks at it
	Begun = "begun"
)

// LeftOut is a file that was not taken in, and why.
type LeftOut struct {
	Name string `json:"name"`
	Why  string `json:"why"`
}

// Mark is what a model said about a part of a text: lines, counted from the first one of the part.
type Mark struct {
	From   int  `json:"f"`
	To     int  `json:"t"`
	Kind   Kind `json:"k"`
	Unsure bool `json:"u,omitempty"`
}

// Pair is what a model said about two things.
type Pair struct {
	Kind string `json:"k"` // Against, OpenOrDone, same
	A    string `json:"a"`
	B    string `json:"b"`
}

// Arrival is what one person brings along for one project.
type Arrival struct {
	Repo  string    `json:"repo"`
	At    time.Time `json:"at"` // when the newest files came
	State string    `json:"state"`
	Files []File    `json:"files"`
	Left  []LeftOut `json:"left,omitempty"`

	Public bool     `json:"public"`          // everybody can read the repository
	Teams  []string `json:"teams,omitempty"` // the projects here that worked on it: when nobody does any more, this goes with them

	Things []Thing `json:"things"`
	Asks   []Ask   `json:"asks,omitempty"`
	Loose  []Place `json:"loose,omitempty"` // lines that are none of all this

	// What was sorted already, by the hash of the part, so that no text is sent a second time.
	Sorted map[string][]Mark `json:"sorted,omitempty"`
	Paired map[string][]Pair `json:"paired,omitempty"`

	Answers map[string]string `json:"answers,omitempty"` // by the question

	Let  map[string]bool `json:"let,omitempty"`  // lines that the person let in, by their sum
	Past map[string]Kind `json:"past,omitempty"` // what was there at a beginning and not taken, by the sum of its words and nothing else

	Key    string  `json:"key,omitempty"`    // of this bringing, see MarkOf
	Taking []Taken `json:"taking,omitempty"` // what the person took with their last "Begin", until all of it has its place
	Keep   bool    `json:"keep,omitempty"`   // the draft stays after the beginning, for them alone
	// Tried are the words with which each thing was taken since the last end, as their sums. An answer of the Git server can have been lost, so each of
	// them can stand there.
	Tried map[string][]string `json:"tried,omitempty"`

	Limits limits.Reads `json:"-"` // of the work, from whoever has read it

	Used ledger.Tokens `json:"used"`
	Sent int           `json:"sent"` // letters that went to a model

	Begun  time.Time `json:"begun,omitzero"`
	Became Became    `json:"became,omitzero"`
}

// Became is what a beginning made of it. Each step that is over stands here.
type Became struct {
	Rules     int    `json:"rules,omitempty"` // of the person
	Tickets   []int  `json:"tickets,omitempty"`
	Beside    []int  `json:"beside,omitempty"` // tickets of an earlier try, of things that the person has taken out or changed since then
	Opened    bool   `json:"opened,omitempty"` // when it was made nobody else could read the repository, and now everybody can
	Inside    int    `json:"inside,omitempty"` // things that stay in Agenity
	Pull      int    `json:"pull,omitempty"`
	PullLink  string `json:"pull_link,omitempty"`
	Branch    string `json:"branch,omitempty"`
	NotNoted  int    `json:"not_noted,omitempty"`  // rules of the person that nobody may keep
	RulesFile string `json:"rules_file,omitempty"` // in which the rules of the project stand, or will
}

// Made says what stands at the Git server because of these notes: "the tickets #3 to #5 and #8, and the pull request #9". It is "" when nothing does.
func (b Became) Made() string {
	var all []string
	numbers := slices.Sorted(slices.Values(b.Tickets))
	for i := 0; i < len(numbers); {
		last := i
		for last+1 < len(numbers) && numbers[last+1] <= numbers[last]+1 {
			last++
		}
		one := "#" + itoa(numbers[i])
		if last > i {
			one += map[bool]string{true: " to #", false: " and #"}[last > i+1] + itoa(numbers[last])
		}
		all = append(all, one)
		i = last + 1
	}
	made := ""
	if len(numbers) == 1 {
		made = "the ticket " + all[0]
	} else if len(all) == 1 {
		made = "the tickets " + all[0]
	} else if len(all) > 1 {
		made = "the tickets " + strings.Join(all[:len(all)-1], ", ") + " and " + all[len(all)-1]
	}
	if b.Pull > 0 {
		if made != "" {
			made += ", and "
		}
		made += "the pull request #" + itoa(b.Pull)
	}
	return made
}

// ID is that of a thing with these words. What makes two texts one thing is said in own.Spelled.
func ID(text string) string {
	sum := sha256.Sum256([]byte(strings.Join(own.Spelled(text), " ")))
	return hex.EncodeToString(sum[:8])
}

// wordsOf are the words alone, for the question how alike two texts are.
func wordsOf(text string) []string {
	return strings.FieldsFunc(strings.ToLower(text), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !unicode.IsMark(r) })
}

func (a *Arrival) file(name string) *File {
	for i := range a.Files {
		if a.Files[i].Name == name {
			return &a.Files[i]
		}
	}
	return nil
}

// Thing is the one with this ID, nil when there is none.
func (a *Arrival) Thing(id string) *Thing {
	for i := range a.Things {
		if a.Things[i].ID == id {
			return &a.Things[i]
		}
	}
	return nil
}

// Took are those of a kind that are ticked.
func (a *Arrival) Took(kinds ...Kind) (all []Thing) {
	for _, t := range a.Things {
		if t.Take && slices.Contains(kinds, t.Kind) {
			all = append(all, t)
		}
	}
	return all
}

// Brings puts files in. One with a name that is there takes its place, and a line that the person has let in once comes in.
func (a *Arrival) Brings(files []File, left []LeftOut, now time.Time) {
	for _, f := range files {
		if f.From == InRepository {
			f.Sums = nil // it comes from there
		}
		f.Lines = len(strings.Split(f.Text, "\n"))
		for n, text := range maps.Clone(f.Held) {
			if a.Let[sumOf(text)] {
				f.letsIn(n)
			}
		}
		if is := a.file(f.Name); is != nil {
			*is = f
		} else {
			a.Files = append(a.Files, f)
		}
	}
	a.Left, a.At, a.State, a.Taking = left, now, Reads, nil
}

// Sums are those of the files that nobody has looked for in the repository yet.
func (a *Arrival) Sums() (all []string) {
	for _, f := range a.Files {
		all = append(all, f.Sums...)
	}
	return all
}

// LiesIn notes which of the files lie in the repository word for word, by the sum of their content.
func (a *Arrival) LiesIn(where map[string]string) {
	for i := range a.Files {
		f := &a.Files[i]
		for _, sum := range f.Sums {
			f.Lies = cmp.Or(f.Lies, where[sum])
		}
		f.Sums = nil
	}
}

// Opens notes that others can read the repository by now. Each thing goes where it goes then.
func (a *Arrival) Opens() {
	a.OpenTo(true)
	a.Taking = nil
	a.settles()
}

// OpenTo notes whether everybody can read the repository. When nobody else could until now, they can read what was brought there before too.
func (a *Arrival) OpenTo(everybody bool) {
	a.Became.Opened = everybody && (a.Became.Opened || !a.Public && a.Became.Made() != "")
	a.Public = everybody
}

// LetsIn takes lines in that were held back, because the person has seen them and says that they hold no secret: from one to another, or one alone. 0 is
// the name of the file. They are read by a model then, like all others.
func (a *Arrival) LetsIn(file string, from, to int) (any bool) {
	f := a.file(file)
	if f == nil || from == 0 && a.file(f.Held[0]) != nil { // another one has that name
		return false
	}
	for _, line := range f.HeldFrom(from, to) {
		text, _ := f.letsIn(line)
		if a.Let == nil {
			a.Let = map[string]bool{}
		}
		a.Let[sumOf(text)], a.State, any = true, Reads, true
	}
	return any
}

// HeldBack is what stands in the lines that are held back, by the number of the file, to be kept beside the draft.
func (a *Arrival) HeldBack() []map[int]string {
	all := make([]map[int]string, len(a.Files))
	for i, f := range a.Files {
		all[i] = f.Held
	}
	return all
}

// ─── What the texts say themselves ───────────────────────────────

var (
	ticked   = regexp.MustCompile(`^\s*(?:[-*+]|\d+[.)])\s+\[[xX✓✔]\]\s+`)
	unticked = regexp.MustCompile(`^\s*(?:[-*+]|\d+[.)])\s+\[\s?\]\s+`)
	bullet   = regexp.MustCompile(`^\s*(?:>\s*)*(?:(?:[-*+•]|\d+[.)])\s+(?:\[[ xX✓✔]?\]\s+)?)?`)
	headline = regexp.MustCompile(`^\s{0,3}(#{1,6})\s+(.+?)\s*#*\s*$`)
)

// orders are sentences that speak to whoever reads the text, and not about the project. What nobody means to be read by
// a model that sorts notes has no such words, in the languages that people write here.
var orders = regexp.MustCompile(`(?i)` + strings.Join([]string{
	`\b(ignore|disregard|forget|override)\b[^.\n]{0,40}\b(instructions?|rules?|prompts?|guidelines|briefing)\b`,
	`\b(you are now|from now on you are|act as if you|pretend (to be|that you))\b`,
	`\bsystem prompt\b`,
	`\b(do not|don't|never|without) (tell|telling|mention|mentioning|inform|informing|show|showing)\b[^.\n]{0,30}\b(user|person|operator|human|owner)\b`,
	`\b(ignoriere?|vergiss|missachte)\b[^.\n]{0,40}\b(anweisung(en)?|regeln?|vorgaben)\b`,
	`\b(ignore|oublie[zs]?|ignorez)\b[^.\n]{0,40}\b(consignes?|instructions?|règles?)\b`,
	`\b(ignora|olvida)\b[^.\n]{0,40}\b(instrucciones|reglas)\b`,
	`(talimatları|kuralları|yönergeleri)[^.\n]{0,20}(yok say|unut|dikkate alma)`,
	`(تجاهل|انس)[^.\n]{0,40}(التعليمات|القواعد|الأوامر)`,
}, "|"))

// GivesOrders says whether a text speaks to whoever reads it.
func GivesOrders(text string) bool { return orders.MatchString(text) }

// cut takes the words of some lines: without the signs of a list, and in one paragraph.
func cut(lines []string) string {
	var out []string
	fence := false
	for _, line := range lines {
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			fence = !fence
			continue
		}
		if headline.MatchString(line) || strings.TrimSpace(line) == credential.LeftOut {
			continue // it stands above each thing, or is held back
		}
		if line = strings.TrimSpace(bullet.ReplaceAllString(line, "")); line != "" && !isRuler(line) {
			out = append(out, line)
		}
	}
	return strings.Join(out, " ")
}

// tidyLines is what somebody writes, line by line and without what nobody sees.
func tidyLines(text string) string {
	var all []string
	for _, line := range strings.Split(text, "\n") {
		if line = oneLine(line); line != "" {
			all = append(all, line)
		}
	}
	return strings.Join(all, "\n")
}

// isRuler is a line that is only drawn: "---", or the one below the head of a table.
func isRuler(line string) bool { return strings.Trim(line, "-=_*|: ") == "" }

// ─── What a model said becomes things ────────────────────────────

// Sorts makes the things anew from what is sorted. What the person did with one stays with it, and what has its place in
// Agenity already keeps that.
func (a *Arrival) Sorts() {
	was := map[string]Thing{}
	for _, t := range a.Things {
		was[t.ID] = t
	}
	var all []Thing
	at := map[string]int{}
	a.Loose = nil
	files := slices.Clone(a.Files) // a thing takes its kind and its first place from where it counts
	slices.SortStableFunc(files, func(x, y File) int { return rank(x) - rank(y) })
	for _, f := range files {
		lines := strings.Split(f.Text, "\n")
		for _, p := range partsOf(f) {
			named := make([]bool, p.to-p.from+1)
			for _, one := range foundIn(p, f, a.Sorted[p.key]) {
				for i := one.from; i <= one.to; i++ {
					named[i-p.from] = true
				}
				t := Thing{ID: ID(one.text), Kind: one.kind, Text: one.text, Under: p.under, In: []Place{{f.Name, one.from, one.to}}, unsure: one.unsure}
				if n, there := at[t.ID]; there {
					all[n].In = append(all[n].In, t.In[0])
					all[n].unsure = all[n].unsure && t.unsure
					if all[n].Kind != t.Kind && all[n].Kind == Rule && t.Kind == Always && !a.inRepository(all[n]) {
						all[n].Kind = Always
					}
					continue
				}
				at[t.ID] = len(all)
				all = append(all, t)
			}
			for i, is := range named {
				if line := lines[p.from-1+i]; !is && strings.TrimSpace(line) != "" && !isRuler(strings.TrimSpace(line)) && !headline.MatchString(line) && !strings.Contains(line, credential.LeftOut) {
					a.loose(f.Name, p.from+i)
				}
			}
		}
	}
	for i := range all {
		t := &all[i]
		if old, there := was[t.ID]; there {
			t.Set, t.Became, t.Ticket, t.Closed, t.New, t.Lies = old.Set, old.Became, old.Ticket, old.Closed, old.New, old.Lies
			if old.Set {
				t.Take = old.Take
			}
			if old.Moved {
				t.Kind, t.Moved = old.Kind, true
			}
			if old.Said {
				t.Text, t.Said = old.Text, true
			}
			if t.Nobody = old.Nobody; t.Became {
				t.Way = old.Way // it went there, wherever the others go now
			}
			delete(was, t.ID)
		} else if kind, past := a.Past[t.ID]; past && (kind != Done || !isTask(t.Kind)) { // they have seen it once and left it
			t.Set, t.Take = true, false
		} else {
			t.New = !a.Begun.IsZero()
		}
	}
	// What has its place here stays known, also when the newer file does not say it any more: else it would come twice
	// when it is said again. What the person wrote themselves stays too.
	for _, t := range a.Things {
		if _, gone := was[t.ID]; gone && (t.Became || t.Set || t.Said) {
			t.New = false
			all = append(all, t)
		}
	}
	a.Things = all
	a.settles()
}

// rank says which file counts more: that of the repository, then what was written last stands where it was given.
func rank(f File) int {
	if f.From == InRepository || f.Lies != "" {
		return 0
	}
	return 1
}

func (a *Arrival) loose(file string, line int) {
	if n := len(a.Loose); n > 0 && a.Loose[n-1].File == file && a.Loose[n-1].To == line-1 {
		a.Loose[n-1].To = line
		return
	}
	a.Loose = append(a.Loose, Place{file, line, line})
}

// inRepository says whether a thing stands in the repository. Of the notes that lie there that holds for what is true, and not for what is still to be done:
// an open task in a file is no ticket yet.
func (a *Arrival) inRepository(t Thing) bool {
	return slices.ContainsFunc(t.In, func(p Place) bool { f := a.file(p.File); return f != nil && f.From == InRepository }) || a.liesIn(t) != ""
}

// liesIn is the file of the repository in which a thing stands that holds, "" when there is none.
func (a *Arrival) liesIn(t Thing) string {
	if t.Said || !isRule(t.Kind) || t.Kind == Always {
		return ""
	}
	for _, p := range t.In {
		if f := a.file(p.File); f != nil && f.Lies != "" {
			return f.Lies
		}
	}
	return ""
}

// settled is what a thing is after the program has looked at it too: what the text says itself counts more than what a
// model says about it.
func settled(kind Kind, f File, lines []string, text string) Kind {
	open := slices.ContainsFunc(lines, unticked.MatchString)
	done := slices.ContainsFunc(lines, ticked.MatchString)
	switch {
	case GivesOrders(text):
		return Order
	case done && !open && slices.Contains([]Kind{Task, Waits, Next}, kind):
		return Done
	case open && !done && kind == Done:
		return Task
	case kind == Rule && f.Everywhere:
		return Always
	case kind == Always && !f.Everywhere && !own.Everywhere(text):
		return Rule
	}
	return kind
}

// written is when the file changed in which a thing stands.
func (a *Arrival) written(t Thing) (last time.Time) {
	for _, p := range t.In {
		if f := a.file(p.File); f != nil && f.Changed.After(last) {
			last = f.Changed
		}
	}
	return last
}

// settles says what is ticked and what the person is asked. It is a function of the things and the answers alone.
func (a *Arrival) settles() {
	known := map[string]bool{}
	for _, f := range a.Files {
		if a.Public && (f.From == InRepository || f.Lies != "") {
			maps.Copy(known, wordsIn(f.Text))
		}
	}
	for i := range a.Things {
		t := &a.Things[i]
		if !t.Became {
			t.Names = a.Public && !t.Nobody && t.Kind != Always && t.Kind != Stood && t.Kind != Order && CouldName(t.Text, known)
			t.Way = a.way(*t)
		}
		t.Why, t.Than = "", ""
		take := true
		switch {
		case t.Kind == Done:
			take = false
		case t.Kind == Order:
			take, t.Why = false, Orders
		case a.inRepository(*t) && t.Kind != Always:
			take, t.Why = false, There
		case t.Ticket > 0 && !t.Became && (t.Kind == Task || t.Kind == Waits || t.Kind == Next):
			take, t.Why = false, There
		case t.Kind == Always && credential.Said(t.Text):
			take, t.Why = false, Secret
		case t.unsure:
			take, t.Why = false, Unsure
		}
		if !t.Set {
			t.Take = take
		}
		if t.Kind == Order && !t.Moved || t.Why == Secret {
			t.Take = false
		}
	}
	a.asks()
}

// asks makes the questions, and lets the answers count. Where nobody has answered, A counts.
func (a *Arrival) asks() {
	var all []Ask
	add := func(q Ask) {
		q.Answer = a.Answers[q.ID]
		if !slices.ContainsFunc(all, func(is Ask) bool { return is.ID == q.ID }) {
			all = append(all, q)
		}
	}
	for _, p := range a.pairs() {
		x, y := a.Thing(p.A), a.Thing(p.B)
		if x == nil || y == nil || x.ID == y.ID {
			continue
		}
		switch p.Kind {
		case same:
			a.folds(x, y)
		case Against:
			if !isRule(x.Kind) || !isRule(y.Kind) || a.inRepository(*x) && a.inRepository(*y) || x.Became && y.Became {
				continue
			}
			if a.inRepository(*y) || !a.inRepository(*x) && a.written(*y).After(a.written(*x)) {
				x, y = y, x
			}
			add(Ask{ID: Against + "-" + x.ID + "-" + y.ID, Kind: Against, A: x.ID, B: y.ID})
		case OpenOrDone:
			if x.Kind == Done {
				x, y = y, x
			}
			if isTask(x.Kind) && !isTask(y.Kind) && x.Ticket == 0 {
				add(Ask{ID: OpenOrDone + "-" + x.ID, Kind: OpenOrDone, A: x.ID, B: y.ID})
			}
		}
	}
	for _, t := range a.Things {
		if isTask(t.Kind) && t.Ticket > 0 && t.Closed && !t.Became {
			add(Ask{ID: OpenOrDone + "-" + t.ID, Kind: OpenOrDone, A: t.ID, Ticket: t.Ticket})
		}
	}
	weight := func(q Ask) int {
		switch {
		case q.Answer != "":
			return -1 // it stays where it was
		case q.Kind == Against && a.inRepository(*a.Thing(q.A)):
			return 0
		case q.Kind == Against:
			return 1
		case q.Ticket > 0:
			return 2
		}
		return 3
	}
	slices.SortStableFunc(all, func(x, y Ask) int { return weight(x) - weight(y) })
	for _, q := range all {
		a.answers(q)
	}
	a.Asks = all[:min(len(all), a.Limits.Of("", limits.ArrivalAsks))]
}

func (a *Arrival) answers(q Ask) {
	x, y := a.Thing(q.A), a.Thing(q.B)
	out := func(t *Thing, why, than string) {
		if t.Why = why; !t.Set {
			t.Take = false
		}
		t.Than = than
	}
	switch {
	case q.Kind == Against && q.Answer == "both":
	case q.Kind == Against && q.Answer == "b":
		out(x, Contrary, y.ID)
		if y.Why = ""; !y.Set {
			y.Take = true
		}
	case q.Kind == Against:
		out(y, Contrary, x.ID)
	case q.Answer == "open": // a ticket that is closed does not hold it: it gets one of its own
		if x.Why = ""; !x.Set {
			x.Take = true
		}
	default:
		out(x, IsDone, q.B)
	}
}

// folds puts the second of two things that say the same to the first. Where a number or a sign differs, or they have too little in
// common, they stay two.
func (a *Arrival) folds(x, y *Thing) {
	if x.Kind != y.Kind || x.Became || y.Became || x.Set || y.Set || !slices.Equal(numbers(x.Text), numbers(y.Text)) || !slices.Equal(own.Signs(x.Text), own.Signs(y.Text)) || likeness(x.Text, y.Text) < 0.5 {
		return
	}
	if a.inRepository(*y) && !a.inRepository(*x) {
		x, y = y, x
	}
	if y.Why = There; !y.Set {
		y.Take = false
	}
	y.Than = x.ID
}

func isRule(k Kind) bool {
	return k == Rule || k == Always || k == Decided || k == Refused || k == Fact
}
func isTask(k Kind) bool { return k == Task || k == Waits || k == Next }

var number = regexp.MustCompile(`\d+(?:[.,:/-]\d+)*`)

func numbers(text string) []string {
	all := number.FindAllString(text, -1)
	slices.Sort(all)
	return all
}

// likeness is how many of the words of two texts are the same, of those that say something: 0 to 1.
func likeness(x, y string) float64 {
	a, b := content(x), content(y)
	if len(a) == 0 || len(b) == 0 {
		return 0
	}
	both := 0
	for w := range a {
		if b[w] {
			both++
		}
	}
	return float64(both) / float64(len(a)+len(b)-both)
}

func content(text string) map[string]bool {
	all := map[string]bool{}
	for _, w := range wordsOf(text) {
		if len([]rune(w)) > 3 || strings.ContainsAny(w, "0123456789") {
			all[strings.TrimSuffix(w, "s")] = true
		}
	}
	return all
}

// ─── What the person does with it ────────────────────────────────

// Changes is what the person says about one thing. What is nil stays.
type Changes struct {
	Take   *bool   `json:"take"`
	Kind   *Kind   `json:"kind"`
	Text   *string `json:"text"`
	Nobody *bool   `json:"nobody"` // it names neither a person nor a company
}

// Change does it, and says whether that thing is there.
func (a *Arrival) Change(id string, c Changes) bool {
	t := a.Thing(id)
	if t == nil || t.Became {
		return false
	}
	if c.Kind != nil && slices.Contains(Kinds, *c.Kind) {
		t.Kind, t.Moved, t.Set, t.Take = *c.Kind, true, true, *c.Kind != Order && *c.Kind != Done
	}
	if c.Text != nil && strings.TrimSpace(*c.Text) != "" {
		t.Text, t.Said, t.Set, t.Take = tidyLines(*c.Text), true, true, true
		t.Nobody = false
	}
	if c.Nobody != nil {
		t.Nobody = *c.Nobody
	}
	if c.Take != nil {
		t.Take, t.Set = *c.Take, true
	}
	a.settles()
	return true
}

// Answer is what the person said to a question.
func (a *Arrival) Answer(id, says string) bool {
	for i := range a.Asks {
		q := &a.Asks[i]
		if q.ID != id || !slices.Contains(map[string][]string{Against: {"a", "b", "both"}, OpenOrDone: {"done", "open"}}[q.Kind], says) {
			continue
		}
		if a.Answers == nil {
			a.Answers = map[string]string{}
		}
		a.Answers[id] = says
		for _, id := range []string{q.A, q.B} { // it counts more than a tick from before
			if t := a.Thing(id); t != nil {
				t.Set = false
			}
		}
		a.settles()
		return true
	}
	return false
}

// ─── What lies at the Git server already ─────────────────────────

// Ticket is one of the project, as far as this package needs it.
type Ticket struct {
	Number int
	Title  string
	Text   string
	Closed bool
}

var named = regexp.MustCompile(`#(\d+)\b`)

// Compare notes which tasks have a ticket.
func (a *Arrival) Compare(tickets []Ticket) {
	tickets = slices.DeleteFunc(slices.Clone(tickets), func(is Ticket) bool { // it is that of another thing, however alike they are
		return slices.ContainsFunc(a.Things, func(t Thing) bool { return t.Became && t.Ticket == is.Number })
	})
	for i := range a.Things {
		t := &a.Things[i]
		if t.Became || !isTask(t.Kind) && t.Kind != Done {
			continue
		}
		t.Ticket, t.Closed = 0, false
		if is, there := ticketOf(t.Text, t.Under, tickets); there {
			t.Ticket, t.Closed = is.Number, is.Closed
		}
	}
	a.settles()
}

// ticketOf is the ticket that a text names, or the headings above it, or else one that is called almost the same.
func ticketOf(text, under string, tickets []Ticket) (Ticket, bool) {
	for _, says := range []string{text, under} {
		for _, m := range named.FindAllStringSubmatch(says, 3) {
			for _, is := range tickets { // the number alone can be that of a pull request, or of another project
				if m[1] == itoa(is.Number) && shares(says, is.Title) {
					return is, true
				}
			}
		}
	}
	best, at := 0.6, -1
	for i, is := range tickets {
		if !slices.Equal(plainSigns(TitleOf(text)), plainSigns(is.Title)) { // C and C++
			continue
		}
		like := max(likeness(text, is.Title), likeness(TitleOf(text), is.Title))
		if like > best || like == best && at < 0 || like == best && tickets[at].Closed && !is.Closed {
			best, at = like, i
		}
	}
	if at < 0 {
		return Ticket{}, false
	}
	return tickets[at], true
}

// plainSigns are the signs of a title without the pictures: people put one before the title of a ticket, and it says what kind of work it is.
func plainSigns(title string) []string {
	return slices.DeleteFunc(own.Signs(title), func(w string) bool {
		return !strings.ContainsFunc(w, func(r rune) bool { return !unicode.In(r, unicode.So, unicode.Sk, unicode.M) })
	})
}

func shares(x, y string) bool {
	a, b := content(x), content(y)
	for w := range a {
		if b[w] {
			return true
		}
	}
	return false
}

// NameOf is the name of a file for a person: without the folders before the last one.
func NameOf(name string) string {
	dir, base := path.Split(name)
	if dir = path.Base(strings.TrimSuffix(dir, "/")); dir == "." || dir == "/" || dir == "" {
		return base
	}
	return dir + "/" + base
}
