package automations

import (
	"testing"
	"time"
)

func at(t *testing.T, zone, text string) time.Time {
	t.Helper()
	in, err := time.LoadLocation(zone)
	if err != nil {
		t.Fatal(err)
	}
	is, err := time.ParseInLocation("2006-01-02 15:04", text, in)
	if err != nil {
		t.Fatal(err)
	}
	return is
}

func TestTheClockOfAPerson(t *testing.T) {
	const berlin, muscat = "Europe/Berlin", "Asia/Muscat"
	for _, c := range []struct {
		name             string
		clock            Clock
		zone, now        string
		last, next       string
		lastUTC, nextUTC string // where the clock on the wall says too little
	}{
		{name: "before its hour it was yesterday", clock: Clock{At: "08:00"}, zone: muscat, now: "2026-12-31 07:59", last: "2026-12-30 08:00", next: "2026-12-31 08:00"},
		{name: "at its minute it is now", clock: Clock{At: "08:00"}, zone: muscat, now: "2026-12-31 08:00", last: "2026-12-31 08:00", next: "2027-01-01 08:00"},
		{name: "some days", clock: Clock{At: "08:00", Days: []string{"mon", "fri"}}, zone: muscat, now: "2026-12-31 12:00", last: "2026-12-28 08:00", next: "2027-01-01 08:00"},
		{name: "one day a week, on that day before its hour", clock: Clock{At: "08:00", Days: []string{"thu"}}, zone: muscat, now: "2026-12-31 07:00", last: "2026-12-24 08:00", next: "2026-12-31 08:00"},
		{name: "every six hours", clock: Clock{At: "08:00", Every: 6}, zone: muscat, now: "2026-12-31 14:30", last: "2026-12-31 14:00", next: "2026-12-31 20:00"},
		{name: "every six hours, over midnight", clock: Clock{At: "08:00", Every: 6}, zone: muscat, now: "2026-12-31 01:00", last: "2026-12-30 20:00", next: "2026-12-31 02:00"},
		// On 28 March 2027 the clocks of Berlin go from 02:00 to 03:00, and on 31 October from 03:00 back to 02:00.
		{name: "an hour that the day does not have", clock: Clock{At: "02:30"}, zone: berlin, now: "2027-03-28 12:00", last: "2027-03-28 03:30", next: "2027-03-29 02:30"},
		{name: "the day before it", clock: Clock{At: "02:30"}, zone: berlin, now: "2027-03-27 12:00", last: "2027-03-27 02:30", next: "2027-03-28 03:30"},
		{name: "an hour that the day has twice", clock: Clock{At: "02:30"}, zone: berlin, now: "2027-10-31 12:00", lastUTC: "2027-10-31 00:30", next: "2027-11-01 02:30"},
		{name: "the same hour of the day after a change", clock: Clock{At: "08:00"}, zone: berlin, now: "2027-03-28 07:00", last: "2027-03-27 08:00", next: "2027-03-28 08:00"},
	} {
		t.Run(c.name, func(t *testing.T) {
			now := at(t, c.zone, c.now)
			is := func(what string, got time.Time, wall, utc string) {
				t.Helper()
				var want time.Time
				if utc != "" {
					want = at(t, "UTC", utc)
				} else {
					want = at(t, c.zone, wall)
				}
				if !got.Equal(want) {
					t.Errorf("%s is %s, and not %s", what, got, want)
				}
			}
			is("the last one", c.clock.last(now, now.Location()), c.last, c.lastUTC)
			is("the next one", c.clock.next(now, now.Location()), c.next, c.nextUTC)
		})
	}

	for text, c := range map[string]Clock{"every day at 08:00": {At: "8:00"}, "every working day at 08:00": {At: "08:00", Days: []string{"Friday", "mon", "tue", "WED", "thu", "mon"}},
		"every Monday at 08:00": {At: "08:00", Days: []string{"mon"}}, "every 6 hours, counted from 08:00": {At: "08:00", Every: 6}} {
		if is, err := c.checked(); err != nil || is.words() != text {
			t.Errorf("%+v is %q, %v, and not %q", c, is.words(), err, text)
		}
	}
	for _, c := range []Clock{{}, {At: "25:00"}, {At: "08:00", Every: 5}, {At: "08:00", Every: 24}, {At: "08:00", Every: -1}, {At: "08:00", Days: []string{"someday"}}} {
		if _, err := c.checked(); err == nil {
			t.Errorf("%+v is taken", c)
		}
	}
}
