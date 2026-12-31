package ledger

import "time"

// marks is what the scores of a project are made of and no line of it says (scores.go). All of it counts tickets but walked and
// inVain. What Agenity itself has put there is in none of them, as in the lines.
type marks [everSaid + 1]int32

const (
	areOpen  = iota // not proven, not parked and not gone. Of these,
	sayProof        // so many say when they are proven,
	haveSize        // so many have a size,
	sayNeeds        // and so many say what they need, also when that is nothing
	wereOnce        // proven, also when they are not now. Of these,
	cameBack        // so many after that
	walked          // so often somebody who did not build it looked whether it works,
	inVain          // and so often it did not
	everSaid        // so many that ever came say what they need
)

// marked is what an event changed of them.
type marked struct {
	on time.Time
	by marks
}

// marks is what a ticket adds to them.
func (t *Ticket) marks() (n marks) {
	if t.Own || !t.Come {
		return n
	}
	one := func(is bool) int32 {
		if is {
			return 1
		}
		return 0
	}
	place := t.Place()
	open := place != "" && place != Parked && place != Proven
	return marks{
		areOpen: one(open), sayProof: one(open && t.Named), haveSize: one(open && t.Points > 0), sayNeeds: one(open && t.Needs),
		wereOnce: one(t.Once), cameBack: one(t.Undid), walked: int32(t.Walked), inVain: int32(t.Failed), everSaid: one(t.Needs),
	}
}

func (f *fold) mark(was, is *Ticket, on time.Time) {
	a, b := was.marks(), is.marks()
	if a == b {
		return
	}
	for i := range b {
		b[i] -= a[i]
	}
	f.marks = append(f.marks, marked{on, b})
}

// marksAt are the marks at several times in one go, the earliest first.
func (s *State) marksAt(times []time.Time) (all []marks) {
	var sum marks
	row := 0
	for _, t := range times {
		for ; row < len(s.marks) && !s.marks[row].on.After(t); row++ {
			for i, n := range s.marks[row].by {
				sum[i] += n
			}
		}
		all = append(all, sum)
	}
	return all
}

// ruled is from when on the scores are made by the rules of a version, see Rules.
type ruled struct {
	on      time.Time
	version int
}

// measured is a Measure of the main branch, from when on it counts.
type measured struct {
	on time.Time
	*Measure
}
