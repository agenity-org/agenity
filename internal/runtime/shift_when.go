package runtime

import (
	"cmp"
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/limits"
)

// When the agents of a subscription hand over to those of another one.
//
// Too early wastes what the person has paid for, and too late there is nothing left to hand
// over with. So nothing happens below a number of per cent (limits.HandOver). From there it is the last
// safe moment: how fast the last minutes used the subscription up, against how long a hand-over takes.

// ShiftRules are the numbers. An installation sets others with AGENITY_SHIFT_RULES, for
// example "from=92 takes=8m".
type ShiftRules struct {
	From  float64       // per cent used. Below that nobody hands over
	Full  float64       // per cent used. By then a hand-over has to be done
	Takes time.Duration // how long one takes, as long as none was measured
	Care  float64       // so many times the longest of the last ones are planned
	Each  float64       // per cent that one agent uses in a minute, as long as that is not measured
	Look  time.Duration // how far back the speed is measured
}

var usualShiftRules = ShiftRules{From: shipped(limits.HandOver), Full: shipped(limits.HandedOver), Takes: 4 * time.Minute, Care: 1.5, Each: 0.5, Look: 10 * time.Minute}

func shipped(id limits.ID) float64 { return float64(limits.Reads(nil).Of("", id)) }

// shiftRules reads the numbers of the installation. One that cannot be is left out, with a
// word about it.
func shiftRules(set string) ShiftRules {
	rules := usualShiftRules
	for _, one := range strings.Fields(set) {
		name, value, _ := strings.Cut(one, "=")
		number, err := strconv.ParseFloat(value, 64)
		length, err2 := time.ParseDuration(value)
		switch {
		case name == "from" && err == nil && number >= usualShiftRules.From && number < 100:
			rules.From = number
		case name == "full" && err == nil && number > usualShiftRules.From && number <= 100:
			rules.Full = number
		case name == "care" && err == nil && number >= 1:
			rules.Care = number
		case name == "each" && err == nil && number > 0:
			rules.Each = number
		case name == "takes" && err2 == nil && length > 0:
			rules.Takes = length
		case name == "look" && err2 == nil && length > 0:
			rules.Look = length
		default:
			fmt.Fprintf(os.Stderr, "[agenity-shifts] AGENITY_SHIFT_RULES: %q cannot be, and the usual number stays. Nobody hands over below %g per cent\n", one, usualShiftRules.From)
		}
	}
	rules.Full = max(rules.Full, rules.From)
	return rules
}

// quota is one limit of a subscription, that of five hours or that of the week.
type quota struct {
	Seen  []reading `json:"seen,omitempty"` // the newest one last
	Reset time.Time `json:"reset,omitzero"` // then it is fresh again
}

// reading is how full it was.
type reading struct {
	At     time.Time `json:"at"`
	Used   float64   `json:"used"`   // per cent
	Agents int       `json:"agents"` // so many worked on it
}

// used is how full a quota is, false when nobody said so yet.
func (q quota) used(now time.Time) (percent float64, known bool) {
	switch {
	case len(q.Seen) == 0:
		return 0, false
	case !now.Before(q.Reset):
		return 0, true
	}
	return q.Seen[len(q.Seen)-1].Used, true
}

// mostReadings is how many are kept of each quota.
const mostReadings = 60

// add takes a new reading. A quota that began anew has no speed yet.
func (q *quota) add(at time.Time, percent float64, reset time.Time, agents int, look time.Duration) {
	if q.Reset.Sub(reset).Abs() > 5*time.Minute { // the service may round it
		q.Seen = nil
	}
	q.Reset = reset
	if n := len(q.Seen); n > 0 {
		last := q.Seen[n-1]
		if !at.After(last.At) || percent == last.Used && at.Sub(last.At) < 30*time.Second {
			return
		}
	}
	q.Seen = append(q.Seen, reading{at, percent, agents})
	for len(q.Seen) > 2 && (at.Sub(q.Seen[1].At) > look || len(q.Seen) > mostReadings) {
		q.Seen = q.Seen[1:]
	}
}

// speed is how many per cent go in a minute with so many agents. The fastest part of the last
// minutes counts. Some meters show whole per cents only: so up to one more was used than they
// show. While too little was measured, the guess counts when it is more.
func (s ShiftRules) speed(now time.Time, seen []reading, agents int) float64 {
	fastest, longest, together := 0.0, 0.0, 0
	last := len(seen) - 1
	for i := last - 1; i >= 0; i-- {
		together += max(seen[i].Agents, 1)
		if now.Sub(seen[i].At) > s.Look && longest > 0 {
			break
		}
		minutes, used := seen[last].At.Sub(seen[i].At).Minutes(), seen[last].Used-seen[i].Used
		if minutes < 1 {
			continue
		}
		more := float64(max(agents, 1)) * float64(last-i) / float64(together) // more agents now than then
		if minutes >= 3 && minutes > longest {
			longest = minutes
			fastest = max(fastest, more*(used+1)/minutes)
		}
		fastest = max(fastest, more*used/minutes)
	}
	if longest == 0 {
		fastest = max(fastest, s.Each*float64(max(agents, 1)))
	}
	return fastest
}

// planned is the time that is kept free for a hand-over. measured are the last ones.
func (s ShiftRules) planned(measured []time.Duration) time.Duration {
	longest := time.Duration(0)
	for _, one := range measured {
		longest = max(longest, one)
	}
	return time.Duration(s.Care * float64(max(cmp.Or(longest, s.Takes), time.Minute)))
}

// HandOver says whether the agents of a subscription hand over now. takes is the time that is
// planned for it, see planned. It is not the moment when the subscription is fresh again
// before it would be used up, or before the hand-over would be done.
func (s ShiftRules) HandOver(now time.Time, quotas []quota, agents int, takes time.Duration) bool {
	for _, q := range quotas {
		used, known := q.used(now)
		if !known || used < s.From || agents == 0 {
			continue
		}
		speed, fresh := s.speed(now, q.Seen, agents), q.Reset.Sub(now).Minutes()
		lasts := func(until float64) float64 { return math.Max(until-used, 0) / speed }
		if fresh > takes.Minutes() && lasts(100) < fresh && lasts(s.Full) <= takes.Minutes() {
			return true
		}
	}
	return false
}
