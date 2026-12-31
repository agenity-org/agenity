package ledger

import (
	"maps"
	"slices"
	"strconv"
	"strings"
)

// Bookmark is how much somebody has of a State: which counting gave it, and how much of each of its lists. They only grow
// at their end while a counting goes on, so whoever has a mark needs only what came behind it (docs/adr/0037).
type Bookmark struct {
	Of   string // State.Of
	Many [6]int // events, moments, days, and the rows of Checks, Cost and Took
}

// Bookmark is that of all of it.
func (s State) Bookmark() Bookmark {
	return Bookmark{s.Of, [...]int{s.Events, len(s.Course.Moments), len(s.Days), len(s.Checks.At), len(s.Cost.At), len(s.Took.At)}}
}

func (m Bookmark) String() string {
	is := m.Of
	for _, n := range m.Many {
		is += "." + strconv.Itoa(n)
	}
	return is
}

// ReadBookmark reads what String wrote. It comes back from outside: whatever is no mark is that of nothing.
func ReadBookmark(s string) Bookmark {
	parts := strings.Split(s, ".")
	m := Bookmark{Of: parts[0]}
	if len(parts) != 1+len(m.Many) {
		return Bookmark{}
	}
	for i := range m.Many {
		n, err := strconv.Atoi(parts[i+1])
		if err != nil || n < 0 {
			return Bookmark{}
		}
		m.Many[i] = n
	}
	return m
}

// Since is a state as it is to be written for somebody who has it until a mark: the moments and rows behind it, each day
// from the last one that they know, which was not over then, and all of each ticket to which something has happened. When it was
// counted anew since, what they have is no part of it: then it is all of it, and false.
func (s State) Since(m Bookmark) (State, bool) {
	is := s.Bookmark()
	if m.Of == "" || m.Of != is.Of || m.Many[2] == 0 {
		return s, false
	}
	for i, n := range m.Many {
		if n > is.Many[i] {
			return s, false
		}
	}
	s.Course.from, s.Days, s.Checks.from, s.Cost.from, s.Took.from = m.Many[1], s.Days[m.Many[2]-1:], m.Many[3], m.Many[4], m.Many[5]
	return s, true
}

// Names are those of the sums in the rows that are written.
func (s Tally) Names() []string {
	all := map[string]bool{}
	for _, by := range s.By[s.from:] {
		for name := range by {
			all[name] = true
		}
	}
	return slices.Sorted(maps.Keys(all))
}
