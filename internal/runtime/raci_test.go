package runtime

import (
	"context"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/persistence"
	"github.com/agenity-org/agenity/internal/rules"
)

func (m Raci) row(t *testing.T, work string) map[string]string {
	t.Helper()
	i := slices.IndexFunc(m.Rows, func(r RaciRow) bool { return r.Work == work })
	if i < 0 {
		t.Fatalf("no row %s in %+v", work, m.Rows)
	}
	return m.Rows[i].Parts
}

// The matrix is what the agents carry now: it changes when the lead gives a role away, and
// when the helper is gone.
func TestTheMatrixFollowsTheRoles(t *testing.T) {
	r := planHouse(t)
	lead := someLead(t, r)
	m := r.Raci("x")
	if m.Lead != "lead" || m.Goal != "Make it" || len(m.Who) != 2 || m.Who[0].Name != "person" || !m.Who[1].Leads || len(m.Rows) != len(rules.Works) {
		t.Fatalf("a lead alone: %+v", m)
	}
	for _, row := range m.Rows {
		want := map[string]string{"lead": "AR"}
		switch row.Work {
		case rules.WriteStories, rules.PutInOrder, rules.PutLive, "money":
			want = map[string]string{"person": "A", "lead": "R"}
		case "shape", "report":
			want["person"] = "I"
		}
		if !maps.Equal(row.Parts, want) {
			t.Errorf("%s of a lead alone: %v, want %v", row.Name, row.Parts, want)
		}
	}

	for name, carries := range map[string][]string{"back": {"backend-developer", "devops-sre"}, "eyes": {"code-reviewer", "qa-engineer"}} {
		if _, _, err := r.SpawnFor(lead, SpawnSpec{Name: name, Team: "x", AgentSlug: "coder", Carries: carries, StatSheet: AgentStatSheet{ModelTier: "house/small"}}); err != nil {
			t.Fatal(err)
		}
	}
	m = r.Raci("x")
	for work, want := range map[string]map[string]string{
		"code":             {"lead": "AR", "back": "R", "eyes": "I"}, // nobody else has the frontend
		rules.ReadAgain:    {"lead": "A", "eyes": "R", "back": "I"},
		rules.MergeIt:      {"lead": "AR", "eyes": "C", "back": "I"},
		rules.PutLive:      {"person": "A", "lead": "C", "back": "R"},
		rules.WriteStories: {"person": "A", "lead": "R", "eyes": "C"},
	} {
		if got := m.row(t, work); !maps.Equal(got, want) {
			t.Errorf("%s: %v, want %v", work, got, want)
		}
	}

	if err := r.Stop("back"); err != nil {
		t.Fatal(err)
	}
	if m = r.Raci("x"); m.row(t, rules.PutLive)["lead"] != "R" || len(m.Who) != 3 {
		t.Errorf("the role of a helper that is gone: %+v", m)
	}
	if m = r.Raci("nobody-here"); len(m.Rows) != 0 || len(m.Who) != 1 {
		t.Errorf("a project without agents: %+v", m)
	}
}

// A project whose agents are stopped keeps its goal, who did what, and the repository in which its tickets are.
func TestAStoppedProjectIsStillThere(t *testing.T) {
	r := planHouse(t)
	lead := someLead(t, r)
	if _, _, err := r.SpawnFor(lead, SpawnSpec{Name: "back", Team: "x", AgentSlug: "coder", Carries: []string{"devops-sre"}, StatSheet: AgentStatSheet{ModelTier: "house/small"}}); err != nil {
		t.Fatal(err)
	}
	repo := "https://git.example/x/shop"
	r.mu.Lock()
	r.desired[lead.ID].repo = &repo
	r.mu.Unlock()
	stop := func(name string) {
		t.Helper()
		if err := r.StopAndKeep(Doer{Actor: "operator"}, name); err != nil {
			t.Fatal(err)
		}
	}

	stop("lead")
	m := r.Raci("x")
	if got := m.row(t, rules.PutLive); m.Lead != "lead" || m.Goal != "Make it" || len(m.Who) != 3 || got["back"] != "R" || got["lead"] != "C" {
		t.Errorf("only the lead is stopped: %+v", m)
	}
	stop("back")
	m = r.Raci("x")
	if got := m.row(t, rules.PutLive); m.Lead != "lead" || m.Goal != "Make it" || len(m.Who) != 3 || got["back"] != "R" || got["lead"] != "C" {
		t.Errorf("all are stopped: %+v", m)
	}
	is, _ := r.Standing("lead")
	if got := r.TicketRepo(is); got != repo {
		t.Errorf("its tickets are looked for in %q", got)
	}
	for _, info := range r.Waiting() {
		if info.Name == "lead" && info.RepoURL != repo {
			t.Errorf("its board is looked for in %q", info.RepoURL)
		}
	}

	if _, err := r.Start("lead"); err != nil {
		t.Fatal(err)
	}
	if m = r.Raci("x"); len(m.Who) != 2 || m.row(t, rules.PutLive)["lead"] != "R" {
		t.Errorf("the lead works again, and its helper does not: %+v", m)
	}
}

// What stands in the matrix is what the agents read, and what Agenity lets them do. A change holds at once.
func TestWhatTheRulesSayIsWhatTheAgentsHearAndMay(t *testing.T) {
	r := planHouse(t)
	lead := someLead(t, r)
	book, err := rules.Open(t.Context(), noRows{})
	if err != nil {
		t.Fatal(err)
	}
	r.KeepRules(book)
	for name, carries := range map[string][]string{"back": {"backend-developer"}, "eyes": {"code-reviewer"}} {
		if _, _, err := r.SpawnFor(lead, SpawnSpec{Name: name, Team: "x", AgentSlug: "coder", Carries: carries, StatSheet: AgentStatSheet{ModelTier: "house/small"}}); err != nil {
			t.Fatal(err)
		}
	}
	reads := func(name string) string {
		return renderAgentClaudeMD(r.asItIs(SpawnSpec{Name: name, AgentSlug: "coder"}), nil)
	}
	hears := func(name string, yes bool, texts ...string) {
		t.Helper()
		all := reads(name)
		for _, text := range texts {
			if strings.Contains(all, text) != yes {
				t.Errorf("%s hears %q: %v, want %v", name, text, !yes, yes)
			}
		}
	}
	may := func(name string, want bool) {
		t.Helper()
		is, _ := r.Standing(name)
		if got, who := r.MayDo(is, rules.MergeIt); got != want {
			t.Errorf("%s may merge: %v, want %v. Who does is %q", name, got, want, who)
		}
	}
	merges := "`agenity.merge` brings"
	hears("lead", true, leadMerges, merges)
	hears("lead", false, "The person has set who does this here")
	hears("back", true, "- **Write the code**: you and lead. Told after: eyes. The last word: lead.", "Into the main branch lead brings your work")
	hears("back", false, merges, "**Merge it**")
	hears("eyes", true, "- **Read it a second time**: you. Told after: back. The last word: lead.", "Into the main branch lead brings")
	may("lead", true)
	may("back", false)
	may("eyes", false)

	crew := r.Crew("x")
	eyes := crew[slices.IndexFunc(crew, func(c rules.Column) bool { return c.Name == "eyes" })].ID
	if err := book.Give(t.Context(), "", "x", crew, rules.MergeIt, eyes, rules.Both, ""); err != nil {
		t.Fatal(err)
	}
	if err := book.Give(t.Context(), "", "x", crew, rules.MergeIt, crew[0].ID, "", ""); err != nil {
		t.Fatal(err)
	}
	may("lead", false)
	may("back", false)
	may("eyes", true)
	hears("eyes", true, merges, "- **Merge it**: you. The last word: you.")
	hears("lead", true, "The person has set who does this here", "- **Merge it**: eyes. The last word: eyes.", "Into the main branch eyes brings each one")
	hears("lead", false, leadMerges, merges)
	hears("back", true, "Into the main branch eyes brings your work")
	if got := r.WhoDoes("lead", rules.MergeIt); got != "eyes" {
		t.Errorf("who merges is %q", got)
	}
	if got := r.DoersFirst("x", rules.ReadAgain, []string{"back", "lead", "eyes"}); !slices.Equal(got, []string{"eyes", "lead", "back"}) {
		t.Errorf("who reads it again: %v", got)
	}
}

// What a person changes in a role is what the agents with it read. When it is removed they are who took over.
func TestTheAgentsHearTheRolesAsTheyAre(t *testing.T) {
	r := planHouse(t)
	lead := someLead(t, r)
	book, err := rules.Open(t.Context(), noRows{})
	ok(t, err)
	r.KeepRules(book)
	if _, _, err := r.SpawnFor(lead, SpawnSpec{Name: "eyes", Team: "x", AgentSlug: "coder", Carries: []string{"code-reviewer"}, StatSheet: AgentStatSheet{ModelTier: "house/small"}}); err != nil {
		t.Fatal(err)
	}
	reads := func(texts ...string) {
		t.Helper()
		says(t, renderAgentClaudeMD(r.asItIs(SpawnSpec{Name: "eyes", AgentSlug: "coder"}), nil), texts...)
	}
	text, name, what := "You read for the sea.", "Diver", "Dives"
	ok(t, book.ChangeRole(t.Context(), "", "x", "code-reviewer", rules.ARole{Text: &text}))
	reads("**Code Reviewer**", text)
	id, err := book.NewRole(t.Context(), "", "code-reviewer", rules.ARole{Name: &name, What: &what, Text: &name})
	ok(t, err)
	if got := r.Carriers("x")["code-reviewer"]; !slices.Equal(got, []string{"eyes"}) || len(r.Carriers("y")) != 0 {
		t.Errorf("who has it: %v", got)
	}
	ok(t, book.RemoveRole(t.Context(), "", "code-reviewer", id, true))
	reads("**Diver**")
	if _, _, err := r.SpawnFor(lead, SpawnSpec{Name: "late", Team: "x", AgentSlug: "coder", Carries: []string{"code-reviewer"}, StatSheet: AgentStatSheet{ModelTier: "house/small"}}); err == nil {
		t.Error("an agent was given a role that there is no more")
	}
	ok(t, book.RoleBack(t.Context(), "", "", "code-reviewer", rules.Removed))
	reads("**Code Reviewer**", text)
}

// noRows keeps rules for a test.
type noRows struct{}

func (noRows) Rules(context.Context) ([]persistence.RuleRow, error)            { return nil, nil }
func (noRows) ChangeRules(_ context.Context, _, _ []persistence.RuleRow) error { return nil }
func (noRows) RenameRules(_ context.Context, _, _ string) error                { return nil }
func (noRows) EndRules(_ context.Context, _ string) error                      { return nil }
