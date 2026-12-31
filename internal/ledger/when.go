package ledger

import (
	"math"
	"math/rand/v2"
	"slices"
	"time"
)

// When is what can be said about the end of a project: when as much is proven as is left now. It is
// counted from what the project really proved in the hours of its last days, and from nothing that
// anybody promises. Work that waited for the person was slow in these hours too, so that is in it as
// it was. What comes in later moves the date, as it should.
//
// Such a date is a claim, so the same is asked for the hours that are over, for all that was left then
// and for parts of it, and compared with what happened. As late as those dates came true, the safe one
// is moved; and where too few of the safe ones held, there is none. How this was chosen, and how often it
// holds, stands in docs/adr/0037.
type When struct {
	At     time.Time `json:"at,omitzero"`     // the full hour at which it was said
	Likely time.Time `json:"likely,omitzero"` // half of all possible courses end by then
	Safe   time.Time `json:"safe,omitzero"`
	Ends   []int     `json:"ends,omitempty"`  // of all courses, in hours after the full hour, the earliest first
	Late   float64   `json:"late,omitempty"`  // as late as this the dates before came true, 1 for in time; Safe is moved by it
	Held   int       `json:"held,omitempty"`  // so many of the last safe dates that have come due held
	Of     int       `json:"of,omitempty"`    // of so many. Untested: so many have come due. Uneven: 0 when that is not the reason
	No     string    `json:"no,omitempty"`    // why there is no date: Early, Quiet, Untested or Uneven
	Hours  int       `json:"hours,omitempty"` // Early: so long the project is there
	Day    int       `json:"day,omitempty"`   // Early: and so long it has to be, 0 when that is not what is missing
	Done   int       `json:"done,omitempty"`  // Early: so many tickets are proven
	Need   int       `json:"need,omitempty"`  // Early: so many have to be, 0 when they are. Untested: so many dates have to have come due
	Since  time.Time `json:"since,omitzero"`  // Quiet: when something was proven the last time
}

// Why there is no date.
const (
	Early    = "early"    // too little has happened
	Quiet    = "quiet"    // nothing is being proven
	Untested = "untested" // too few dates could be compared with what happened
	Uneven   = "uneven"   // too many of them were wrong, or it would be further away than anybody can see
)

// What a date needs.
const (
	NeedHours = 24
	NeedDone  = 5 // tickets
	NeedTried = 8 // dates that have come due
)

const (
	piece     = 8       // hours. A course is made of pieces like the last ones
	drawFrom  = 7 * 24  // so old is the oldest of them
	quietFor  = 24      // so long nothing was proven, then there is no date
	eachHours = 6       // so often a date is compared with what happened
	lookBack  = 60 * 24 // and for so long
	tooFar    = 90 * 24 // what ends later is no date
	courses   = 200
	lastDates = 20
	lateness  = 95 // of 100 earlier dates came true after as much of their time
	fewDates  = 5  // say nothing yet of how good they are
	heldOf    = 80 // of 100 have to have held
)

// holds says whether enough of the last safe dates held, or whether there are too few to say that.
func holds(held, of int) bool { return of < fewDates || held*100 >= heldOf*of }

// parts of what is left: an eighth, a quarter, a half and all of it. A part comes due while there is still
// something left to foretell.
var parts = []int{8, 4, 2, 1}

// hourly is a project at the end of each full hour.
type hourly struct {
	first              int64 // the hour since 1970 with which the first entry ends
	proven, left, done []int
	last               []int // the hour until then in which something was proven, -1 before that
}

// The last one is the last full hour before a time, so what is said does not change with every minute. But when
// something was proven since then, or came back, it is the hour that runs: nobody waits for the clock to see that.
func (c Course) hourly(until time.Time) hourly {
	ends := func(t time.Time) int64 { return (t.UnixNano() + int64(time.Hour) - 1) / int64(time.Hour) }
	now, full := c.At(until), until.Unix()/3600
	if i := c.At(time.Unix(full*3600, 0)); i < 0 || c.Moments[i].Proven != c.Moments[now].Proven {
		full++
	}
	h, at, last := hourly{first: ends(c.Moments[0].At)}, 0, -1
	for hour := h.first; hour <= full; hour++ {
		for at < now && ends(c.Moments[at+1].At) <= hour {
			at++
		}
		is := &c.Moments[at].Lines
		if n := len(h.proven); n > 0 && is.Proven > h.proven[n-1] || n == 0 && is.Proven > 0 {
			last = n
		}
		h.proven, h.left, h.done, h.last = append(h.proven, is.Proven), append(h.left, is.Left), append(h.done, is.Done), append(h.last, last)
	}
	return h
}

// draws says how many hours after hour t so many more points are proven in each course, the shortest
// first; nil when nothing was proven that one could be made of. A course is a row of pieces, each one drawn
// from the last days before t. The seed comes from the log, so everybody sees the same date.
func (h *hourly) draws(t, points int) []int {
	many := min(drawFrom, t) / piece
	from := t - many*piece
	if many < 2 || h.proven[t] <= h.proven[from] {
		return nil
	}
	var all, most [drawFrom / piece]int // what a piece proved in the end, and the most it had: a ticket can come back
	for p := range many {
		begin := from + p*piece
		for i := 1; i <= piece; i++ {
			all[p] = h.proven[begin+i] - h.proven[begin]
			most[p] = max(most[p], all[p])
		}
	}
	r := rand.New(rand.NewPCG(uint64(h.first)+uint64(t), uint64(points)))
	ends := make([]int, courses)
	for n := range ends {
		left, hours := points, 0
		for ; hours < tooFar; hours += piece {
			p := r.IntN(many)
			if most[p] < left {
				left -= all[p]
				continue
			}
			for begin := from + p*piece; ; {
				if hours++; h.proven[begin+1+(hours-1)%piece]-h.proven[begin] >= left {
					break
				}
			}
			break
		}
		ends[n] = min(hours, tooFar)
	}
	slices.Sort(ends)
	return ends
}

// likely and safe are the hours by which half of the courses end, and 85 of 100.
func likely(ends []int) int { return ends[len(ends)/2] }
func safe(ends []int) int   { return ends[len(ends)*85/100] }

// date is one that could be said at an hour, for so many points.
type date struct {
	at, points int
	safe       int // hours after it
	said       int // the same moved by what was known of others then, 0 when there was none to say
	real       int // when it came true, 0 when it did not yet
}

// due says whether a date can be compared with what happened until hour t.
func (d *date) due(t, after int) bool { return d.real > 0 && d.at+d.real <= t || d.at+after < t }

// late is after how much of their time the earlier dates came true that have come due by hour t, 1 for those
// that were kept, and how many these are. It is 0 when too few are due, and endless when too many never came true.
func late(dates []date, t int) (by float64, many int) {
	var all []float64
	for i := range dates {
		if d := &dates[i]; d.due(t, d.safe) {
			by := math.Inf(1)
			if d.real > 0 && d.at+d.real <= t {
				by = float64(d.real) / float64(d.safe)
			}
			all = append(all, by)
		}
	}
	if len(all) < NeedTried {
		return 0, len(all)
	}
	slices.Sort(all)
	return max(1, all[len(all)*lateness/100]), len(all)
}

// can says whether a date can be thought of at an hour: enough has happened, and something still does.
func (h *hourly) can(t int) (enough, moves bool) {
	return t >= NeedHours && h.done[t] >= NeedDone, h.last[t] > t-quietFor
}

// When says when all is done that is known of at a time. It is the zero When while nothing is left.
func (c Course) When(now time.Time) When { return c.when(now, map[[2]int]int{}) }

// when is When. drawn keeps the safe hours of what was drawn for an hour and so many points: they are the same whenever
// somebody asks, and to draw them is most of the work.
func (c *Course) when(now time.Time, drawn map[[2]int]int) (w When) {
	i := c.At(now)
	if i < 0 || c.Moments[i].Left == 0 {
		return w
	}
	left, h := c.Moments[i].Left, c.hourly(now)
	last := len(h.left) - 1
	hour := func(t int) time.Time { return time.Unix((h.first+int64(t))*3600, 0).In(now.Location()) }
	switch enough, moves := h.can(last); {
	case !enough:
		w = When{No: Early, Hours: last, Done: h.done[last]}
		if last < NeedHours {
			w.Day = NeedHours
		}
		if w.Done < NeedDone {
			w.Need = NeedDone
		}
		return w
	case !moves:
		return When{No: Quiet, Since: hour(h.last[last])}
	}

	var dates []date
	for t := max(NeedHours, last-lookBack); t < last; t++ {
		if enough, moves := h.can(t); (h.first+int64(t))%eachHours != 0 || !enough || !moves {
			continue
		}
		by, _ := late(dates, t)
		points := 0
		for _, part := range parts {
			d := date{at: t, points: (h.left[t] + part - 1) / part}
			if d.points == points { // of a small rest several parts are the same
				continue
			}
			points = d.points
			hours, there := drawn[[2]int{t, points}]
			if !there {
				hours = tooFar
				if ends := h.draws(t, points); ends != nil {
					hours = safe(ends)
				}
				drawn[[2]int{t, points}] = hours
			}
			if hours >= tooFar {
				continue
			}
			d.safe = hours
			if said := math.Ceil(by * float64(d.safe)); said < tooFar {
				d.said = int(said)
			}
			for i := t + 1; i <= last && d.real == 0; i++ {
				if h.proven[i]-h.proven[t] >= d.points {
					d.real = i - t
				}
			}
			dates = append(dates, d)
		}
	}

	by, tried := late(dates, last)
	if by == 0 {
		return When{No: Untested, Of: tried, Need: NeedTried}
	}
	ends := h.draws(last, left)
	no := ends == nil || by*float64(safe(ends)) >= tooFar
	for _, d := range slices.Backward(dates) {
		after := d.said
		if no { // it is about why nothing can be said
			after = d.safe
		}
		if w.Of < lastDates && after > 0 && d.due(last, after) {
			w.Of++
			if d.real > 0 && d.real <= after {
				w.Held++
			}
		}
	}
	if no || !holds(w.Held, w.Of) {
		if holds(w.Held, w.Of) {
			w.Held, w.Of = 0, 0
		}
		w.No = Uneven
		return w
	}
	w.At, w.Ends, w.Late = hour(last), ends, by
	w.Likely, w.Safe = hour(last+likely(ends)), hour(last+int(math.Ceil(by*float64(safe(ends)))))
	return w
}
