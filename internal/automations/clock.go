package automations

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

// Clock starts an automation at certain times of the day, in the zone of its owner.
type Clock struct {
	At    string   `json:"at"`              // 08:00
	Every int      `json:"every,omitempty"` // hours, from At on. 0 for once a day
	Days  []string `json:"days,omitempty"`  // mon, tue, ... Without one it is every day
}

var weekdays = []string{"sun", "mon", "tue", "wed", "thu", "fri", "sat"} // as time.Weekday counts

func (c Clock) checked() (Clock, error) {
	at, err := time.Parse("15:04", strings.TrimSpace(c.At))
	if err != nil {
		return c, no("The time %q cannot be read. One is for example 08:00.", c.At)
	}
	c.At = at.Format("15:04")
	if c.Every < 0 || c.Every > 0 && (c.Every > 12 || 24%c.Every != 0) {
		return c, no("It can start every 1, 2, 3, 4, 6, 8 or 12 hours, or once a day.")
	}
	var days []string
	for _, day := range c.Days {
		short := strings.ToLower(strings.TrimSpace(day))
		if len(short) > 3 {
			short = short[:3]
		}
		if !slices.Contains(weekdays, short) {
			return c, no("%q is no day of the week.", day)
		}
		days = append(days, short)
	}
	slices.SortFunc(days, func(a, b string) int { return slices.Index(weekdays, a) - slices.Index(weekdays, b) })
	if c.Days = slices.Compact(days); len(c.Days) == len(weekdays) {
		c.Days = nil
	}
	return c, nil
}

// last is the newest planned time that is not after now. An hour that the day does not have, because
// the clocks went forward, is the one after it; one that it has twice is the first of the two.
func (c Clock) last(now time.Time, zone *time.Location) (at time.Time) {
	c.each(now.In(zone), -1, func(t time.Time) {
		if !t.After(now) && t.After(at) {
			at = t
		}
	})
	return at
}

// next is the first planned time after now.
func (c Clock) next(now time.Time, zone *time.Location) (at time.Time) {
	c.each(now.In(zone), 1, func(t time.Time) {
		if t.After(now) && (at.IsZero() || t.Before(at)) {
			at = t
		}
	})
	return at
}

// each goes through the planned times of today and of the seven days before it (-1) or after it (1).
func (c Clock) each(today time.Time, way int, do func(time.Time)) {
	begins, err := time.Parse("15:04", c.At)
	if err != nil {
		return
	}
	starts := 1
	if c.Every > 0 {
		starts = 24 / c.Every
	}
	year, month, day := today.Date()
	for d := range 8 {
		on := day + way*d
		if len(c.Days) > 0 && !slices.Contains(c.Days, weekdays[time.Date(year, month, on, 12, 0, 0, 0, time.UTC).Weekday()]) {
			continue
		}
		for n := range starts {
			do(onTheWall(year, month, on, (begins.Hour()+n*c.Every)%24, begins.Minute(), today.Location()))
		}
	}
}

// onTheWall is when a clock on the wall shows this for the first time on that day. When it never does, because the
// clocks went forward over it, it is as much later as they went. time.Date promises neither of the two.
func onTheWall(year int, month time.Month, day, hour, minute int, zone *time.Location) time.Time {
	shows := time.Date(year, month, day, hour, minute, 0, 0, time.UTC)
	_, before := time.Date(year, month, day-1, hour, minute, 0, 0, zone).Zone()
	first := shows.Add(-time.Duration(before) * time.Second).In(zone)
	if first.Hour() == hour && first.Minute() == minute {
		return first
	}
	if at := time.Date(year, month, day, hour, minute, 0, 0, zone); at.Hour() == hour && at.Minute() == minute {
		return at
	}
	return first
}

func (c Clock) words() string {
	days := "every day"
	if len(c.Days) > 0 {
		var all []string
		for _, d := range c.Days {
			all = append(all, time.Weekday(slices.Index(weekdays, d)).String())
		}
		days = "every " + strings.Join(all, ", ")
		if slices.Equal(c.Days, weekdays[1:6]) {
			days = "every working day"
		}
	}
	if c.Every > 0 {
		hours := fmt.Sprintf("every %d hours", c.Every)
		if c.Every == 1 {
			hours = "every hour"
		}
		if len(c.Days) == 0 {
			return hours + ", counted from " + c.At
		}
		return hours + ", counted from " + c.At + ", " + days
	}
	return days + " at " + c.At
}
