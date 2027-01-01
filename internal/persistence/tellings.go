package persistence

import (
	"context"
	"time"
)

// TellingRepository keeps who has yet to hear of an event of the log (docs/adr/0086). LedgerRepository.Append writes them, together with
// the event. All times are kept to the millisecond.
type TellingRepository interface {
	// FirstTellings are those that wait, of each hearer and repository the oldest one alone: the next one goes after it.
	FirstTellings(ctx context.Context) ([]Telling, error)
	// TellingArrived notes that one was heard. Of each hearer the last one stays.
	TellingArrived(ctx context.Context, nr int64, at time.Time) error
	// TellingWaits notes that one was not heard, why, and when it is tried again.
	TellingWaits(ctx context.Context, nr int64, next time.Time, fault string, at time.Time) error
	// TellingAside lays one aside, so that the next one can go. Those of its hearer that were laid aside before a time go with it.
	TellingAside(ctx context.Context, nr int64, fault string, at, before time.Time) error
	// TellingOver takes out one that waits, and with it those of the same hearer and repository that began to wait before a time.
	TellingOver(ctx context.Context, nr int64, before time.Time) error
	// TellAgain lets all that were laid aside for a hearer wait once more, and those that wait go now.
	TellAgain(ctx context.Context, hearer string, now time.Time) error
	// EndTellings takes out what has not been heard: of a hearer, or of one repository for it. With gone also what was.
	EndTellings(ctx context.Context, hearer, repo string, gone bool) error
	// Told says how it stands with a hearer.
	Told(ctx context.Context, hearer string) (Told, error)
}

// Telling is one event for one hearer.
type Telling struct {
	Nr     int64  // in the order in which the events came
	Hearer string // the service of a connector
	Event  LedgerRow
	Since  time.Time // when it began to wait
	Tries  int       // how often it was not heard
	Next   time.Time // not before this time
}

// Told is how it stands with a hearer.
type Told struct {
	Last    time.Time // when it heard the last one
	Waits   int
	Aside   int
	Fault   string // of the last one that it did not hear, "" when nothing is open
	FaultAt time.Time
	Next    time.Time // when the next try is, zero when none is due
}
