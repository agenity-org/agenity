package foryou

import (
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
)

// What happens to an item while it lies in the Inbox: it is read, put off, somebody says something under it, and an answer
// comes to what the person has asked themselves.

const (
	mostLines = 100 // under one item
	mostTitle = 140 // letters
)

// TitleOf is the line by which an item is called, and what its text says after that. An agent gives a title or begins with one:
// the first line, or the first sentence of that, when it is short enough.
func TitleOf(i Item) (title, rest string) {
	text := strings.TrimSpace(i.Text)
	if i.Title != "" {
		return i.Title, text
	}
	line, more, _ := strings.Cut(text, "\n")
	title, rest = strings.TrimSpace(strings.Trim(strings.TrimLeft(line, "#> \t"), "*_ \t")), strings.TrimSpace(more)
	for at, c := range title {
		if after := title[at+len(string(c)):]; at > 20 && strings.ContainsRune(".?!。？！؟", c) && strings.HasPrefix(after, " ") {
			rest = strings.TrimSpace(strings.TrimSpace(after) + "\n\n" + rest)
			title = strings.TrimSuffix(title[:at+len(string(c))], ".")
			break
		}
	}
	title = strings.NewReplacer("**", "", "`", "").Replace(title)
	if letters := []rune(title); len(letters) > mostTitle {
		return strings.TrimSpace(string(letters[:mostTitle])) + "…", text // nothing of a long line is lost
	}
	return title, rest
}

// reads notes that a person has read it. The map is never changed in place: whoever has a copy of the item reads it.
func (i *Item) reads(person string, at time.Time) {
	i.Reads = maps.Clone(i.Reads)
	if i.Reads == nil {
		i.Reads = map[string]time.Time{}
	}
	i.Reads[person] = at
}

func (i *Item) says(line Line) bool {
	if slices.ContainsFunc(i.Thread, func(o Line) bool { return o.ID == line.ID && line.ID != "" }) {
		return false
	}
	i.Thread = append(slices.Clone(i.Thread), line)
	i.Thread = i.Thread[max(len(i.Thread)-mostLines, 0):]
	return true
}

// replied adds what came back under an item. To a question of the person it is the answer. seen is whether they were there:
// else it is new to them.
func (i *Item) replied(line Line, seen bool) {
	if !i.says(line) {
		return
	}
	switch i.Kind {
	case Asked:
		i.Ended, i.How, i.Said = line.At, Answered, line.Text
	case Answer:
		i.Text = line.Text
	}
	if i.Asked, i.Later = line.At, (time.Time{}); seen {
		i.reads(i.Person, line.At)
	} else {
		i.Reads = nil
	}
}

// Replied does so with one item.
func (l *List) Replied(id string, line Line, seen bool) bool {
	return l.changes(id, func(o *Item) { o.replied(line, seen) })
}

// Gets notes that the agent has read what the person has asked it.
func (l *List) Gets(message string, at time.Time) {
	l.each(func(o *Item) bool {
		if o.ID != message || o.Kind != Asked || !o.Got.IsZero() {
			return false
		}
		o.Got = at
		return true
	})
}

// Answers brings the answer of an agent to all that people have asked it, as far as it has read that, and to the message of:
// what it says at the end is about all of it. It returns those items, and none when nobody had asked.
func (l *List) Answers(by, of string, line Line, seen func(person string) bool) (all []Item) {
	l.each(func(o *Item) bool {
		if o.By != by || !(o.Kind == Asked && (o.ID == of || o.Open() && !o.Got.IsZero()) || o.Kind == Answer && o.Of == of && of != "") {
			return false
		}
		o.replied(line, seen(o.Person))
		all = append(all, *o)
		return true
	})
	return all
}

// Under is the item in which the person has said this, or which they have answered with it. said is whether it was said there, and
// was not the answer.
func (l *List) Under(message string) (_ Item, said, is bool) {
	if message == "" {
		return Item{}, false, false
	}
	for _, i := range l.All(func(i Item) bool {
		return slices.ContainsFunc(i.Thread, func(o Line) bool { return o.Me && o.ID == message })
	}) {
		return i, true, true
	}
	if i, is := l.One(message); is && i.Kind == Asked { // it asks something as well
		return i, false, false
	}
	i, is := l.One(l.To(message))
	return i, false, is && i.How == Answered
}

// Wrote adds what the person has said under an item. It stays open; a question of their own that had its answer waits again.
func (l *List) Wrote(id string, line Line) bool {
	line.Me = true
	return l.changes(id, func(o *Item) {
		if !o.says(line) {
			return
		}
		if o.Kind == Asked {
			o.Ended, o.How, o.Said = time.Time{}, "", ""
		}
		o.reads(o.Person, line.At)
	})
}

// Read notes that a person has read all for which is says so, and whether one of them was new to them.
func (l *List) Read(person string, now time.Time, is func(Item) bool) (was bool) {
	return l.each(func(o *Item) bool {
		if _, read := o.Reads[person]; read || !is(*o) {
			return false
		}
		o.reads(person, now)
		return true
	})
}

// PutsOff lets an item come back at a time. Zero is now.
func (l *List) PutsOff(id string, until time.Time) bool {
	return l.changes(id, func(o *Item) { o.Later = until })
}

// ComesBack brings what was put off until now before the person again, and says whether there was something.
func (l *List) ComesBack(now time.Time) bool {
	return l.each(func(o *Item) bool {
		if o.Later.IsZero() || o.Later.After(now) || !o.Open() {
			return false
		}
		o.Later, o.Asked, o.Reads = time.Time{}, now, nil
		return true
	})
}

// LeavesChat lays into the Inbox what was asked in a conversation, because the person has left it without an answer.
func (l *List) LeavesChat(now time.Time, is func(Item) bool) bool {
	return l.each(func(o *Item) bool {
		if !o.Talking || !is(*o) {
			return false
		}
		o.Talking = false
		if !o.Open() {
			return false
		}
		o.Asked = now
		return true
	})
}

// each does something with all items, and keeps them when that has changed one.
func (l *List) each(do func(*Item) bool) (any bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.loadLocked()
	for i := range l.kept.Items {
		any = do(&l.kept.Items[i]) || any
	}
	if any {
		l.saveLocked()
	}
	return any
}

// Given is what the person has put into the form of an item.
type Given struct {
	Choices []string `json:"choices"`
	Number  *float64 `json:"number"`
	Date    string   `json:"date"` // 2027-01-08
	Text    string   `json:"text"`
	Shown   string   `json:"shown"` // the Sign of what they had before them
}

var (
	errEmpty = errors.New("The answer is empty, or it cannot be read.")
	errNoAsk = errors.New("This asks for no answer.")
)

// Reply says in words what the person has put into the form, or why that is no answer to this item. files are the names of
// what they gave with it. In every form but that of a yes they can answer in their own words.
func (i Item) Reply(g Given, files ...string) (Reply, error) {
	words, form := strings.TrimSpace(g.Text), FormOf(i)
	r := Reply{Sign: g.Shown, Text: words}
	for _, one := range g.Choices {
		if form != AProof && !slices.Contains(i.Choices, one) {
			return r, errors.New("That choice is not there any more. Look at it again.")
		}
	}
	with := func(what string) (Reply, error) {
		r.Text = what
		if words != "" {
			r.Text += "\n" + words
		}
		return r, nil
	}
	switch {
	case form == ToRead || form == ToKeep:
		return r, errNoAsk
	case form == AYes:
		if len(g.Choices) != 1 {
			return r, errors.New("Say yes or no: words alone do not count here.")
		}
		if r.Chose = g.Choices; g.Shown == "" {
			return r, errors.New("What was shown to you is not known, so the yes does not count. Load the page again.")
		}
		return with(g.Choices[0])
	case len(g.Choices) > 1 && form != SomeOf:
		return r, errors.New("Choose one of them.")
	case len(g.Choices) > 0:
		r.Chose = g.Choices
		return with(strings.Join(g.Choices, ", "))
	case form == ANumber && g.Number != nil:
		n := *g.Number
		if math.IsNaN(n) || math.IsInf(n, 0) {
			return r, errEmpty
		}
		if is := i.Number; is != nil && (is.From != nil && n < *is.From || is.To != nil && n > *is.To) {
			return r, fmt.Errorf("That number is not possible here: it goes from %s to %s.", plain(is.From), plain(is.To))
		}
		says := strconv.FormatFloat(n, 'f', -1, 64)
		if i.Number != nil && i.Number.Unit != "" {
			says += " " + i.Number.Unit
		}
		return with(says)
	case form == ADate && g.Date != "":
		day, err := time.Parse(time.DateOnly, g.Date)
		if err != nil {
			return r, errEmpty
		}
		return with(day.Format("Monday, 2 January 2006") + " (" + g.Date + ")")
	case len(files) > 0:
		return with("Here it is: " + strings.Join(files, ", "))
	case words == "":
		return r, errEmpty
	}
	return r, nil
}

func plain(n *float64) string {
	if n == nil {
		return "any"
	}
	return strconv.FormatFloat(*n, 'f', -1, 64)
}
