package rules

import (
	"context"
	"fmt"
	"slices"
	"strconv"

	"github.com/agenity-org/agenity/internal/fit"
)

// The numbers that move a skill from one state to the next (docs/adr/0016, docs/adr/0079). They hold in all projects, as what was
// measured of a model does.

// InLife is the area of these rules. OfLife begins what one is called where a person takes it back, beside the fields of a role.
const (
	InLife = "skill-life"
	OfLife = "life/"
)

// Number is one of them.
type Number struct {
	ID              string
	Is, Least, Most int
	Set             *Setting // a person has changed it
}

var numbers = []struct {
	id          string
	least, most int
	of          func(*fit.Numbers) *int
}{
	{"more", 1, 50, func(n *fit.Numbers) *int { return &n.More }},
	{"days", 1, 365, func(n *fit.Numbers) *int { return &n.Days }},
	{"cents", 1, 100, func(n *fit.Numbers) *int { return &n.Cents }},
}

// Life are all of them.
func (b *Book) Life() (all []Number) {
	own, usual := b.own(InLife, ""), fit.Usual
	for _, one := range numbers {
		n := Number{ID: one.id, Is: *one.of(&usual), Least: one.least, Most: one.most}
		if set, is := own[one.id]; is {
			if value, err := strconv.Atoi(set.Value); err == nil {
				n.Set, n.Is = &Setting{Is: set.Value, Base: strconv.Itoa(n.Is), Rule: set}, value
			}
		}
		all = append(all, n)
	}
	return all
}

// Numbers are the same for whoever measures.
func (b *Book) Numbers() (is fit.Numbers) {
	for i, n := range b.Life() {
		*numbers[i].of(&is) = n.Is
	}
	return is
}

// ChangeLife sets a number. The one that Agenity brings is going back.
func (b *Book) ChangeLife(ctx context.Context, by, id string, value int) error {
	b.turn.Lock()
	defer b.turn.Unlock()
	all := b.Life()
	i := slices.IndexFunc(all, func(n Number) bool { return n.ID == id })
	if i < 0 {
		return Refusal("There is no such number.")
	}
	n, usual := all[i], fit.Usual
	if value < n.Least || value > n.Most {
		return Refusal(fmt.Sprintf("This is a number from %d to %d.", n.Least, n.Most))
	}
	c := b.changes(by, "")
	switch shipped := *numbers[i].of(&usual); value {
	case n.Is:
		return nil
	case shipped:
		c.out(InLife, id)
	default:
		c.set(InLife, id, strconv.Itoa(value), strconv.Itoa(n.Is), strconv.Itoa(shipped))
	}
	return c.write(ctx)
}
