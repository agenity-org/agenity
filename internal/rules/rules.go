// Package rules keeps how the agents work where a person can say so (docs/adr/0075). Agenity brings a value for each rule, a
// person sets another one for all projects or for one of them, and can go back. The nearest one holds: that of the project, else
// that of the organization, else the shipped one.
//
// Only what a person has set is kept, so a new version of Agenity brings its better values to everybody who has not chosen.
package rules

import (
	"context"
	"fmt"
	"maps"
	"os"
	"sync"
	"time"

	"github.com/agenity-org/agenity/internal/limits"
	"github.com/agenity-org/agenity/internal/persistence"
)

// Rule is what a person has set.
type Rule struct {
	Value, Was, Shipped string
	By                  string // the ID of the person
	At                  time.Time
}

// Refusal is why a rule stays as it is, for whoever wanted to change it.
type Refusal string

func (r Refusal) Error() string { return string(r) }

// Book are all rules that persons have set. A nil one has none, and then everything is as shipped.
type Book struct {
	repo persistence.RuleRepository
	now  func() time.Time
	turn sync.Mutex // one change after the other: each is made from what holds
	mu   sync.RWMutex
	all  map[place]Rule
	hear []func(project string)

	ships map[limits.ID]int // what this installation brings, see Ships
}

// Tells says to somebody after each change what it was for: a project, or "" for all. It is called before anybody changes something.
func (b *Book) Tells(hears func(project string)) { b.hear = append(b.hear, hears) }

type place struct{ area, project, key string }

// Open reads what was set.
func Open(ctx context.Context, repo persistence.RuleRepository) (*Book, error) {
	rows, err := repo.Rules(ctx)
	if err != nil {
		return nil, err
	}
	b := &Book{repo: repo, now: time.Now, all: map[place]Rule{}}
	for _, one := range rows {
		b.all[place{one.Area, one.Project, one.Key}] = Rule{one.Value, one.Was, one.Shipped, one.By, one.At}
	}
	return b, nil
}

// own are the rules of one kind that were set for a project, or with "" for the organization.
func (b *Book) own(area, project string) map[string]Rule {
	all := map[string]Rule{}
	if b == nil {
		return all
	}
	b.mu.RLock()
	defer b.mu.RUnlock()
	for at, one := range b.all {
		if at.area == area && at.project == project {
			all[at.key] = one
		}
	}
	return all
}

// Projects are those that have rules of their own.
func (b *Book) Projects() []string {
	if b == nil {
		return nil
	}
	b.mu.RLock()
	defer b.mu.RUnlock()
	seen, all := map[string]bool{"": true}, []string{}
	for at := range b.all {
		if !seen[at.project] {
			seen[at.project], all = true, append(all, at.project)
		}
	}
	return all
}

// write sets some rules of one kind and takes others out, all or none. The caller holds turn.
func (b *Book) write(ctx context.Context, area, project string, set map[string]Rule, gone []string) error {
	in, out := map[place]Rule{}, []place{}
	for key, one := range set {
		in[place{area, project, key}] = one
	}
	for _, key := range gone {
		out = append(out, place{area, project, key})
	}
	return b.writes(ctx, project, in, out)
}

// writes is the same for rules of several kinds, all of them of one project or of the organization.
func (b *Book) writes(ctx context.Context, project string, set map[place]Rule, gone []place) error {
	var rows, out []persistence.RuleRow
	for at, one := range set {
		rows = append(rows, persistence.RuleRow{Area: at.area, Project: at.project, Key: at.key, Value: one.Value, Was: one.Was, Shipped: one.Shipped, By: one.By, At: one.At})
	}
	for _, at := range gone {
		out = append(out, persistence.RuleRow{Area: at.area, Project: at.project, Key: at.key})
	}
	if len(rows)+len(out) == 0 {
		return nil
	}
	if err := b.repo.ChangeRules(ctx, rows, out); err != nil {
		return err
	}
	b.mu.Lock()
	for _, at := range gone {
		delete(b.all, at)
	}
	maps.Copy(b.all, set)
	b.mu.Unlock()
	for _, hears := range b.hear {
		hears(project)
	}
	return nil
}

// Renamed gives the rules of a project to its new name, and Ends takes out those of one that is gone. When that cannot be written
// down they hold as long as Agenity runs, and it says so.
func (b *Book) Renamed(was, now string) {
	b.follows(was, now, func(ctx context.Context) error { return b.repo.RenameRules(ctx, was, now) })
}

func (b *Book) Ends(project string) {
	b.follows(project, "", func(ctx context.Context) error { return b.repo.EndRules(ctx, project) })
}

func (b *Book) follows(was, now string, write func(context.Context) error) {
	if b == nil || was == "" {
		return
	}
	b.turn.Lock()
	defer b.turn.Unlock()
	b.mu.Lock()
	for at, one := range b.all {
		if at.project == was {
			delete(b.all, at)
			if now != "" {
				b.all[place{at.area, now, at.key}] = one
			}
		}
	}
	b.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := write(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "[rules] the rules of %q could not follow it: %v\n", was, err)
	}
}
