package mcpserver

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/board/boardtest"
	"github.com/agenity-org/agenity/internal/persistence"
	"github.com/agenity-org/agenity/internal/rules"
)

type noRows struct{}

func (noRows) Rules(context.Context) ([]persistence.RuleRow, error) { return nil, nil }
func (noRows) ChangeRules(context.Context, []persistence.RuleRow, []persistence.RuleRow) error {
	return nil
}
func (noRows) RenameRules(context.Context, string, string) error { return nil }
func (noRows) EndRules(context.Context, string) error            { return nil }

// Who may merge, put live and count points says the matrix, and a change holds at the next call.
func TestTheToolsFollowWhoDoesWhat(t *testing.T) {
	p := proving(t, "github")
	book, err := rules.Open(t.Context(), noRows{})
	if err != nil {
		t.Fatal(err)
	}
	p.rt.KeepRules(book)
	crew := p.rt.Crew("crew")
	give := func(name, work, part, last string) {
		t.Helper()
		id := func(name string) string {
			if i := slices.IndexFunc(crew, func(c rules.Column) bool { return c.Name == name }); i >= 0 {
				return crew[i].ID
			}
			return ""
		}
		if err := book.Give(t.Context(), "", "crew", crew, work, id(name), part, id(last)); err != nil {
			t.Fatal(err)
		}
	}
	merge, its := map[string]any{"branch": "work"}, "this project is at GitHub" // it may, and there it is not Agenity that merges
	fails(t, p.lead, "merge", merge, its)
	fails(t, p.hand, "merge", merge, "may not use agenity.merge", "the work of lead in this project")
	give("hand", rules.MergeIt, rules.Both, "")
	fails(t, p.hand, "merge", merge, its)
	give("lead", rules.MergeIt, rules.Asked, "")
	fails(t, p.lead, "merge", merge, "may not use agenity.merge", "the work of hand in this project")
	fails(t, p.eyes, "merge", merge, "the work of hand in this project")
	if err := book.Back(t.Context(), "crew", crew, "", ""); err != nil {
		t.Fatal(err)
	}
	fails(t, p.lead, "merge", merge, its)
	fails(t, p.hand, "merge", merge, "the work of lead in this project")

	fails(t, p.hand, "step", map[string]any{"name": "ship"}, "may not use agenity.step", "putting something live is the work of")

	p.h.Add(boardtest.Issue{Title: "A door", Text: "Proven when: it opens", Labels: []string{"agent/hand"}})
	p.h.Add(boardtest.Issue{Title: "A bell", Text: "Proven when: it rings"})
	size := map[string]any{"number": 2, "points": 3, "why": "the person said so"}
	fails(t, p.eyes, "write_ticket", size, "says how many points a ticket has in this project")
	give("eyes", rules.CountPoints, rules.Does, "")
	ok(t, p.eyes, "write_ticket", size, nil)
	if got := p.h.See(2).Labels; !slices.Contains(got, "points/3") {
		t.Errorf("who counts the points said 3, and the ticket has %v", got)
	}
	fails(t, p.eyes, "write_ticket", map[string]any{"number": 2, "points": 3, "title": "A horn"}, "says how many points a ticket has")
	fails(t, p.hand, "write_ticket", size, "says how many points a ticket has in this project")
}

// No tool changes a rule: only a person does, on the page.
func TestNoToolChangesARule(t *testing.T) {
	for name := range rights {
		if strings.Contains(name, "rule") {
			t.Errorf("there is a tool %s", name)
		}
	}
	p := proving(t, "github")
	for _, name := range []string{"rules", "set_rule", "change_rules", "who_does_what"} {
		fails(t, p.lead, name, map[string]any{"project": "crew", "work": "merge", "who": "hand", "part": "AR"}, "unknown tool")
	}
}
