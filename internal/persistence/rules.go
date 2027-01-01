package persistence

import (
	"context"
	"time"
)

// RuleRepository keeps what persons have set otherwise than it is shipped (docs/adr/0075). What nobody has changed has no row.
type RuleRepository interface {
	// Rules are all of them.
	Rules(ctx context.Context) ([]RuleRow, error)
	// ChangeRules writes some and takes others out, all or none. Of those to take out only the area, the project and the key count.
	ChangeRules(ctx context.Context, set, gone []RuleRow) error
	// RenameRules gives those of a project to its new name, and EndRules takes them out.
	RenameRules(ctx context.Context, was, now string) error
	EndRules(ctx context.Context, project string) error
}

// RuleRow is one rule. At is kept to the millisecond.
type RuleRow struct {
	Area    string // the kind of rule, see internal/rules
	Project string // the name of the project, "" for the organization
	Key     string
	Value   string
	Was     string // what held before
	Shipped string // what Agenity brought when this was set
	By      string // the ID of the person, "" for the first one
	At      time.Time
}
