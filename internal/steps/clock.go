package steps

import "time"

// Moment is a time as the clock of the computer says it, and beside it how long the computer has been running. The first
// can be set by hand or by a server, the second cannot: a yes that holds for an hour is counted with it.
type Moment struct {
	Wall time.Time     `json:"wall"`
	Boot string        `json:"boot,omitempty"` // which start of the computer, "" where nobody says it
	Up   time.Duration `json:"up,omitempty"`
}

// since is how long ago m was. sure is false when nobody can know that: the computer has started anew, and its clock
// says that m has not come yet.
func (m Moment) since(now Moment) (d time.Duration, sure bool) {
	if m.Boot != "" && m.Boot == now.Boot {
		return now.Up - m.Up, true
	}
	d = now.Wall.Sub(m.Wall)
	return max(d, 0), d >= 0
}

// within says whether m can still be less than d ago. When nobody knows, it can.
func (m Moment) within(d time.Duration, now Moment) bool {
	ago, sure := m.since(now)
	return !sure || ago < d
}

// surely says whether m was less than d ago for certain.
func (m Moment) surely(d time.Duration, now Moment) bool {
	ago, sure := m.since(now)
	return sure && ago < d
}
