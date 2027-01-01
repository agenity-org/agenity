package ledger

import (
	"encoding/json"
	"maps"
	"slices"
	"sort"
	"strconv"
	"time"
)

// Tally are numbers that move no line of the project: how the checks of the pushes ended, what the work
// cost, and how long tickets took. They have times of their own, so that tokens are no moment to which somebody can go. Each row is
// what one event changed, so they can be looked up at any time (docs/adr/0037).
type Tally struct {
	At   []time.Time // in order: when it counted, as Moment.At
	By   []map[string]int64
	from int // the first row that is written, see State.Since
}

func (s *Tally) add(at time.Time, by map[string]int64) {
	maps.DeleteFunc(by, func(_ string, n int64) bool { return n == 0 })
	if len(by) > 0 {
		s.At, s.By = append(s.At, at), append(s.By, by)
	}
}

func (s Tally) clip() Tally { return Tally{At: slices.Clip(s.At), By: slices.Clip(s.By)} }

// Until is each sum as it stood at a time.
func (s Tally) Until(t time.Time) map[string]int64 { return s.sum(0, s.rowsAt(t)) }

// between is how much each sum grew after a time and until another one.
func (s Tally) between(from, until time.Time) map[string]int64 {
	first := s.rowsAt(from)
	return s.sum(first, max(first, s.rowsAt(until)))
}

// rowsAt is how many rows counted at a time.
func (s Tally) rowsAt(t time.Time) int {
	return sort.Search(len(s.At), func(i int) bool { return s.At[i].After(t) })
}

func (s Tally) sum(from, to int) map[string]int64 {
	sums := map[string]int64{}
	for _, by := range s.By[from:to] {
		for name, n := range by {
			sums[name] += n
		}
	}
	return sums
}

// MarshalJSON writes them for web/src/lib/course.js: the names, and for each row the seconds since the one
// before it, and then in pairs a name by its place and how much it changed.
func (s Tally) MarshalJSON() ([]byte, error) {
	names, rows, last := listed[string](), make([][]int64, len(s.At)-s.from), int64(0)
	if s.from > 0 {
		last = seconds(s.At[s.from-1])
	}
	for i, at := range s.At[s.from:] {
		row := []int64{seconds(at) - last}
		last = seconds(at)
		for _, name := range slices.Sorted(maps.Keys(s.By[s.from+i])) {
			row = append(row, int64(names.of(name)), s.By[s.from+i][name])
		}
		rows[i] = row
	}
	return json.Marshal(struct {
		Names []string  `json:"names"`
		Rows  [][]int64 `json:"rows"`
	}{append([]string{}, names.list...), rows})
}

// The names of State.Checks. A push is a first try unless the one before it, of the same agent for the same
// ticket, was red: then it is the next try of that. After Red comes the step that failed.
const (
	Pushes = "pushes"
	Green  = "green"
	Firsts = "firsts" // tries, and of them:
	Right  = "right"
	Red    = "red."
)

type try struct {
	ticket int
	agent  string
}

// check notes how the checks of a push ended.
func (f *fold) check(e *Event, on time.Time) {
	by, of, green := map[string]int64{Pushes: 1}, try{e.Ticket, e.By.Agent}, e.Kind == RoundGreen
	if green {
		by[Green] = 1
	} else {
		by[Red+e.Data.How] = 1
	}
	if !f.red[of] {
		by[Firsts] = 1
		by[Right] = by[Green]
	}
	f.red[of] = !green
	f.Checks.add(on, by)
}

// The names of State.Cost. All are tokens but Points: in and out, as Hand.All and the costs count them. A
// ticket has its tokens in one of the first three, by how it stands.
const (
	OnProven  = "proven"
	OnOpen    = "open"
	OnDropped = "dropped"
	OnNone    = "none"   // of no ticket: planning, and speaking with the person
	Points    = "points" // that are proven and of which the tokens are known. The others are not known, and never 0

	FromCache  = "cached"    // of all of them, what a program read again out of its cache
	ByActivity = "activity." // and what they were used for
	// Of proven tickets, by the model that did all the work at them, without a name when there were several.
	ByModel       = "model."
	PointsByModel = "points."
)

func spent(d *Data) int64 { return d.In + d.Out }

// uses takes in what an agent used for a ticket.
func (k *known) uses(e *Event) {
	if k.used == nil {
		k.used = map[string]int64{}
	}
	n, checks := spent(&e.Data), checksOf(&e.Data)
	k.used[e.By.Model] += n
	if k.all, k.checks = k.all+n, k.checks+checks; k.redoing {
		k.again += n - checks
	}
}

// costs is what a ticket adds to the sums of the cost, nil while nobody told of any tokens.
func (k *known) costs() map[string]int64 {
	if k.used == nil {
		return nil
	}
	all, model := int64(0), ""
	for m, n := range k.used {
		all, model = all+n, m
	}
	if len(k.used) > 1 {
		model = ""
	}
	var is map[string]int64
	switch c := k.counts(); {
	case k.Own: // no point of the project has cost it
		is = map[string]int64{OnNone: all}
	case c.place == Proven && k.Mends > 0: // no model pays for what another one has built
		is = map[string]int64{OnProven: all, ByModel: all}
	case c.place == Proven:
		is = map[string]int64{OnProven: all, Points: int64(c.scope), ByModel + model: all, PointsByModel + model: int64(c.scope)}
	case k.Gone:
		is = map[string]int64{OnDropped: all}
	default:
		is = map[string]int64{OnOpen: all}
	}
	switch {
	case k.Mends > 0:
		is[Mending] = all
	default:
		if k.checks > 0 {
			is[Checking] = k.checks
		}
		if k.again > 0 {
			is[DoneAgain] = k.again
		}
	}
	return is
}

// cost notes what changed the cost of a ticket.
func (f *fold) cost(on time.Time, was, is map[string]int64, used *Event) {
	by := maps.Clone(is)
	if by == nil {
		by = map[string]int64{}
	}
	for name, n := range was {
		by[name] -= n
	}
	if used != nil {
		by[ByActivity+used.Data.Activity] += spent(&used.Data)
		by[FromCache] += used.Data.Cached
		if used.Data.Account != "" {
			by[OnAccount+used.Data.Account] += spent(&used.Data)
		}
	}
	f.Cost.add(on, by)
}

// The names of State.Took. It is of the proven tickets of which somebody saw the beginning, as Lines.Usual, and
// one that comes back leaves it until its next proof.
const (
	Within = "within." // and one of spans in seconds: how many took no longer than that, but longer than the span before it; 0 is longer than all
	OfSize = "size."   // and points: how many of that size there are
	Middle = "middle." // and points: half of that size took no more than so many seconds, 0 while there are fewer than NeedOfSize
	Handed = "handed." // and Limit, Chosen or Given: how often the work at a ticket went over to another agent
)

// NeedOfSize is how many of a size have to be proven before something is said of that size.
const NeedOfSize = 3

// The names are made once: they are asked for with each proof of a long history.
var (
	spans          = []int{1, 4, 8, 24, 48, 72, 7 * 24} // hours
	within         [8]string                            // for each of them, and the last for all that is longer
	ofSize, middle [MostPoints + 1]string
)

func init() {
	for i, hours := range spans {
		within[i] = Within + strconv.Itoa(hours*3600)
	}
	within[len(spans)] = Within + "0"
	for points := range ofSize {
		ofSize[points], middle[points] = OfSize+strconv.Itoa(points), Middle+strconv.Itoa(points)
	}
}

func spanOf(took int) string {
	i := slices.IndexFunc(spans, func(hours int) bool { return took <= hours*3600 })
	if i < 0 {
		i = len(spans)
	}
	return within[i]
}

func middleOf(took []int) int64 {
	if len(took) < NeedOfSize {
		return 0
	}
	return int64(took[(len(took)+1)/2-1])
}
