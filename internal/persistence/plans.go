package persistence

import (
	"context"
	"time"
)

// PlanRepository keeps what a project was planned to be: its first plan, and each that was proposed after it
// (docs/adr/0066). What happened to the work stands in the log and never here.
type PlanRepository interface {
	// Plans are those of a project, in the order of their numbers.
	Plans(ctx context.Context, project string) ([]PlanRow, error)
	// Draw writes a plan. One with this project and number takes its place.
	Draw(ctx context.Context, p PlanRow) error
}

// PlanRow is one plan. All of its times are kept to the millisecond, and a zero one stays zero.
type PlanRow struct {
	Project string // the address of its repository
	Number  int    // 1 is the first plan
	State   string // what internal/board says of it
	Way     string // how it came to be
	Drawn   time.Time
	Scope   int
	Left    int
	Tickets int
	Ends    time.Time // zero while nobody can say
	Spread  time.Duration
	Dated   time.Time // when its end was said
	Asked   time.Time
	Said    time.Time // when the person answered
	Was     time.Time // the end of the plan that held when this one was proposed
}
