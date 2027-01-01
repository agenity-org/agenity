package rules

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/agenity-org/agenity/internal/limits"
)

// The limits of the work (docs/adr/0080): internal/limits says what each of them is, and here is what persons have set.

// InLimits is the area of these rules, with the ID of the limit as the key.
const InLimits = "limits"

// LimitIn is a limit as it holds in a layer.
type LimitIn struct {
	limits.Limit
	Is  int
	Set *Setting // it was changed in this layer, and what holds without that
	Org *Rule    // in a project where it was not: it was set for all projects
}

// Loose is why a change waits: it lets a limit loose, and the person has not read yet what that means.
type Loose struct {
	Means string
	To    string // the value, in words
}

func (l Loose) Error() string { return l.Means }

// Ships notes what this installation brings in the place of what Agenity ships. It is called before anybody reads a limit.
func (b *Book) Ships(id limits.ID, value int) {
	if l, is := limits.Of(id); is && l.Can(value) {
		if b.ships == nil {
			b.ships = map[limits.ID]int{}
		}
		b.ships[id] = value
	}
}

func (b *Book) brings(id limits.ID) bool {
	if b == nil {
		return false
	}
	_, is := b.ships[id]
	return is
}

func (b *Book) shipped(l limits.Limit) int {
	if b.brings(l.ID) {
		return b.ships[l.ID]
	}
	return l.Shipped
}

// limitLocked is what a person has set for a limit in one layer. What a newer version takes no more does not count. The caller holds mu.
func (b *Book) limitLocked(project string, l limits.Limit) (value int, is bool) {
	rule, is := b.all[place{InLimits, project, string(l.ID)}]
	if !is {
		return 0, false
	}
	value, err := strconv.Atoi(rule.Value)
	return value, err == nil && l.Can(value)
}

// Limit is the value of a limit now in a project, or with "" for what belongs to none. It is a limits.Reads.
func (b *Book) Limit(project string, id limits.ID) int {
	value, _ := b.LimitSet(project, id)
	return value
}

// LimitSet is the same, and whether a person has set it.
func (b *Book) LimitSet(project string, id limits.ID) (value int, set bool) {
	l, is := limits.Of(id)
	if !is {
		return 0, false
	}
	if b != nil {
		b.mu.RLock()
		defer b.mu.RUnlock()
		if project != "" && !l.All {
			if value, set = b.limitLocked(project, l); set {
				return value, true
			}
		}
		if value, set = b.limitLocked("", l); set {
			return value, true
		}
	}
	return b.shipped(l), false
}

// LimitsDiffer says whether a project has a value of its own for a limit, so that who knows only its repository need not look for its name.
func (b *Book) LimitsDiffer(id limits.ID) bool {
	if b == nil {
		return false
	}
	b.mu.RLock()
	defer b.mu.RUnlock()
	for at := range b.all {
		if at.area == InLimits && at.project != "" && at.key == string(id) {
			return true
		}
	}
	return false
}

// Limits are all of them as they hold in a project, or with "" in all. What an installation has to bring and does not is not in it.
func (b *Book) Limits(project string) (all []LimitIn) {
	own, org := b.own(InLimits, project), b.own(InLimits, "")
	for _, l := range limits.Register {
		if l.Brought && !b.brings(l.ID) {
			continue
		}
		one := LimitIn{Limit: l, Is: b.shipped(l)}
		if project != "" {
			one.Is = b.Limit("", l.ID)
		}
		if rule, is := own[string(l.ID)]; is && (project == "" || !l.All) {
			if value, err := strconv.Atoi(rule.Value); err == nil && l.Can(value) {
				one.Set, one.Is = &Setting{Is: rule.Value, Base: strconv.Itoa(one.Is), Rule: rule}, value
			}
		}
		if rule, is := org[string(l.ID)]; is && project != "" && one.Set == nil {
			one.Org = &rule
		}
		all = append(all, one)
	}
	return all
}

func (b *Book) limitIn(project, id string) (one LimitIn, err error) {
	all := b.Limits(project)
	i := slices.IndexFunc(all, func(l LimitIn) bool { return string(l.ID) == id })
	switch {
	case i < 0:
		return one, Refusal("There is no such limit.")
	case all[i].All && project != "":
		return one, Refusal("This one holds for all projects, so it is changed for all of them.")
	}
	return all[i], nil
}

// ChangeLimit sets a limit for a project, or with "" for all. What holds without that is going back. known says that the person has read
// what it means to let it loose: without that a change that does so is a Loose.
func (b *Book) ChangeLimit(ctx context.Context, by, project, id string, value int, known bool) error {
	b.turn.Lock()
	defer b.turn.Unlock()
	one, err := b.limitIn(project, id)
	if err != nil {
		return err
	}
	switch {
	case !one.Can(value) && len(one.Choices) > 0:
		return Refusal("This is none of the choices.")
	case !one.Can(value):
		return Refusal(fmt.Sprintf("This is a number from %d to %d.", one.Least, one.Most))
	case value == one.Is:
		return nil
	case one.Loosens(one.Is, value) && !known:
		return Loose{one.Means, one.Says(value)}
	}
	base := one.Is
	if one.Set != nil {
		base, _ = strconv.Atoi(one.Set.Base)
	}
	c := b.changes(by, project)
	if value == base {
		c.out(InLimits, id)
	} else {
		c.set(InLimits, id, strconv.Itoa(value), strconv.Itoa(one.Is), strconv.Itoa(b.shipped(one.Limit)))
	}
	return c.write(ctx)
}

// LimitBack takes the change of a layer back, or with no ID all of them. That can let something loose too.
func (b *Book) LimitBack(ctx context.Context, by, project, id string, known bool) error {
	b.turn.Lock()
	defer b.turn.Unlock()
	if id == "" {
		return b.limitsBack(ctx, by, project, known)
	}
	one, err := b.limitIn(project, id)
	if err != nil {
		return err
	}
	if one.Set == nil {
		return Refusal("This one was not changed here.")
	}
	if base, _ := strconv.Atoi(one.Set.Base); one.Loosens(one.Is, base) && !known {
		return Loose{one.Means, one.Says(base)}
	}
	c := b.changes(by, project)
	c.out(InLimits, id)
	return c.write(ctx)
}

func (b *Book) limitsBack(ctx context.Context, by, project string, known bool) error {
	c, means := b.changes(by, project), []string{}
	for _, one := range b.Limits(project) {
		if one.Set == nil {
			continue
		}
		c.out(InLimits, string(one.ID))
		if base, _ := strconv.Atoi(one.Set.Base); one.Loosens(one.Is, base) && !slices.Contains(means, one.Means) {
			means = append(means, one.Means)
		}
	}
	if len(means) > 0 && !known {
		return Loose{Means: strings.Join(means, " ")}
	}
	return c.write(ctx)
}

// TakesLimits takes over what persons had set at another place before, for all projects or for one. Nobody is named for it, and what was set
// here since then stays.
func (b *Book) TakesLimits(ctx context.Context, project string, old map[limits.ID]int) error {
	b.turn.Lock()
	defer b.turn.Unlock()
	c, own := b.changes("", project), b.own(InLimits, project)
	for _, id := range slices.Sorted(maps.Keys(old)) {
		l, is := limits.Of(id)
		if _, set := own[string(id)]; !is || set || !l.Can(old[id]) || old[id] == b.Limit(project, id) {
			continue
		}
		c.set(InLimits, string(id), strconv.Itoa(old[id]), "", strconv.Itoa(b.shipped(l)))
	}
	return c.write(ctx)
}

// LimitsText are the limits of a project that are not as shipped, to read.
func (b *Book) LimitsText(project string) string {
	var t strings.Builder
	t.WriteString("# The limits of the work\n\nAgenity writes this file. The page Rules counts, under “Limits”: what is changed here changes nothing there. " +
		"Only what is not as shipped stands here.\n\n| Limit | Here | As shipped |\n|---|---|---|\n")
	for _, one := range b.Limits(project) {
		if shipped := b.shipped(one.Limit); one.Is != shipped {
			fmt.Fprintf(&t, "| %s | %s | %s |\n", inTable(one.Name), inTable(one.Says(one.Is)), inTable(one.Says(shipped)))
		}
	}
	return t.String()
}
