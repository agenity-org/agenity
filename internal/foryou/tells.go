package foryou

import (
	"maps"
	"slices"
	"time"
)

// Tell is where a person hears of one kind of thing: on Home, with the bell of the page, and with a sound of the phone. In the
// Inbox it stands in any case.
type Tell struct {
	Home  bool `json:"home"`
	Bell  bool `json:"bell"`
	Phone bool `json:"phone"`
}

// tellsFirst is how it is until a person changes it: what is wanted from them, and the answer for which they wait, calls them everywhere.
var tellsFirst = map[Kind]Tell{
	Question: {true, true, true}, Approval: {true, true, true}, Task: {true, true, true}, Answer: {true, true, true},
	Look: {true, true, false}, News: {true, true, false},
}

// Tells is what a person has chosen, with all kinds there are.
func (l *List) Tells(person string) map[Kind]Tell {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.loadLocked()
	all := maps.Clone(tellsFirst)
	maps.Copy(all, l.kept.Tells[person])
	return all
}

// SetTells keeps what a person chooses, for the kinds that they name.
func (l *List) SetTells(person string, to map[Kind]Tell) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.loadLocked()
	all := maps.Clone(l.kept.Tells[person])
	if all == nil {
		all = map[Kind]Tell{}
	}
	for kind, tell := range to {
		if _, is := tellsFirst[kind]; is {
			all[kind] = tell
		}
	}
	put(&l.kept.Tells, person, all)
	l.saveLocked()
}

// Unsaid takes a line away again that could not be kept as a message.
func (l *List) Unsaid(id, line string) {
	l.changes(id, func(o *Item) {
		left := make([]Line, 0, len(o.Thread))
		for _, one := range o.Thread {
			if one.ID != line {
				left = append(left, one)
			}
		}
		o.Thread = left
		for n := len(left) - 1; o.Kind == Asked && o.Open() && n >= 0; n-- { // it had its answer
			if !left[n].Me {
				o.Ended, o.How, o.Said = left[n].At, Answered, left[n].Text
				break
			}
		}
	})
}

// Calling is what calls a person now, with a sound of the phone when they want that: what is wanted from them, and answers and news that
// they have not read. What they have put off does not, nor what stands in the conversation in which they are.
func (l *List) Calling(person string, now time.Time, is func(Item) bool) []Item {
	tells := l.Tells(person)
	return l.All(func(i Item) bool {
		kind, calls := i.Kind, i.Open() && Asks(i.Kind)
		switch i.Kind {
		case Asked:
			kind, calls = Answer, i.How == Answered && i.ReadBy(person).IsZero()
		case Answer, News, Look:
			calls = i.Open() && i.ReadBy(person).IsZero()
		}
		return calls && tells[kind].Phone && !i.Talking && !i.Later.After(now) && i.With == "" && is(i)
	})
}

// Forgets takes something away as if it had never been: it could not be kept.
func (l *List) Forgets(id string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.loadLocked()
	if at := l.atLocked(id); at >= 0 {
		l.kept.Items = slices.Delete(l.kept.Items, at, at+1)
		l.saveLocked()
	}
}
