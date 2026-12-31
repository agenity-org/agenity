package persistence

import (
	"context"
	"time"
)

// AutomationRepository keeps the automations and their runs (docs/adr/0060). internal/automations owns
// the shape of what stands in a body, and is the only one that writes here.
type AutomationRepository interface {
	// Automations are all of them, in the order of their IDs.
	Automations(ctx context.Context) ([]AutomationRow, error)
	// Runs returns runs, the newest first.
	Runs(ctx context.Context, q AutomationRunQuery) ([]AutomationRunRow, error)
	// Change writes all of it in one step, or nothing. A second run for a cause that its automation has had is
	// an error, and so is one of an automation that is gone.
	Change(ctx context.Context, c AutomationChange) error
}

type AutomationRow struct {
	ID      string
	Project string // the address of its repository
	Body    []byte // JSON
}

type AutomationRunRow struct {
	ID         string
	Automation string
	Cause      string // what started it, by a name that this cause has each time
	State      string
	At         time.Time // when it came
	Body       []byte    // JSON
}

// AutomationRunQuery picks runs. What is empty picks nothing out.
type AutomationRunQuery struct {
	Automation string
	Causes     []string
	States     []string
	Limit      int // 0 for all
}

// AutomationChange is what is written in one step. Each row takes the place of the one with its ID.
type AutomationChange struct {
	Automations []AutomationRow
	Runs        []AutomationRunRow
	Remove      []string // automations, each with all its runs
	Forget      []string // runs
}
