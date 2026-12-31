package runtime

import (
	"slices"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/roles"
)

func (m Raci) row(t *testing.T, role string) map[string]string {
	t.Helper()
	i := slices.IndexFunc(m.Rows, func(r RaciRow) bool { return r.Role == role })
	if i < 0 {
		t.Fatalf("no row %s in %+v", role, m.Rows)
	}
	return m.Rows[i].Parts
}

// The matrix is what the agents carry now: it changes when the lead gives a role away, and
// when the helper is gone.
func TestTheMatrixFollowsTheRoles(t *testing.T) {
	r := planHouse(t)
	lead := someLead(t, r)
	m := r.Raci("x")
	if m.Lead != "lead" || m.Goal != "Make it" || len(m.Who) != 2 || m.Who[0].Name != "person" || !m.Who[1].Leads || len(m.Rows) != len(roles.Names()) {
		t.Fatalf("a lead alone: %+v", m)
	}
	for _, row := range m.Rows {
		want := map[string]string{"lead": "AR"}
		switch row.Role {
		case "product-owner":
			want = map[string]string{"person": "A", "lead": "R"}
		case "tech-lead", "scrum-master", "finance-manager":
			want["person"] = "I"
		}
		if len(row.Parts) != len(want) || row.Parts["lead"] != want["lead"] || row.Parts["person"] != want["person"] {
			t.Errorf("%s of a lead alone: %v, want %v", row.Role, row.Parts, want)
		}
	}

	for name, carries := range map[string][]string{"back": {"backend-developer", "devops-sre"}, "eyes": {"code-reviewer", "qa-engineer"}} {
		if _, _, err := r.SpawnFor(lead, SpawnSpec{Name: name, Team: "x", AgentSlug: "coder", Carries: carries, StatSheet: AgentStatSheet{ModelTier: "house/small"}}); err != nil {
			t.Fatal(err)
		}
	}
	m = r.Raci("x")
	for role, want := range map[string]map[string]string{
		"backend-developer":  {"lead": "A", "back": "R", "eyes": "I"},
		"code-reviewer":      {"lead": "A", "eyes": "R", "back": "I"},
		"frontend-developer": {"lead": "AR", "back": "C", "eyes": "I"},
		"product-owner":      {"person": "A", "lead": "R", "eyes": "I"},
		"tech-lead":          {"lead": "AR", "person": "I"},
	} {
		got := m.row(t, role)
		if len(got) != len(want) {
			t.Errorf("%s: %v, want %v", role, got, want)
		}
		for name, part := range want {
			if got[name] != part {
				t.Errorf("%s: %s has %q, want %q", role, name, got[name], part)
			}
		}
	}
	for _, row := range m.Rows {
		var last, does int
		for _, part := range row.Parts {
			last += strings.Count(part, "A")
			does += strings.Count(part, "R")
		}
		if last != 1 || does < 1 {
			t.Errorf("%s has %d with the last word and %d who do it: %v", row.Role, last, does, row.Parts)
		}
	}

	if err := r.Stop("back"); err != nil {
		t.Fatal(err)
	}
	if m = r.Raci("x"); m.row(t, "backend-developer")["lead"] != "AR" || len(m.Who) != 3 {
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
	if _, _, err := r.SpawnFor(lead, SpawnSpec{Name: "back", Team: "x", AgentSlug: "coder", Carries: []string{"backend-developer"}, StatSheet: AgentStatSheet{ModelTier: "house/small"}}); err != nil {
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
	if got := m.row(t, "backend-developer"); m.Lead != "lead" || m.Goal != "Make it" || len(m.Who) != 3 || got["back"] != "R" || got["lead"] != "A" {
		t.Errorf("only the lead is stopped: %+v", m)
	}
	stop("back")
	m = r.Raci("x")
	if got := m.row(t, "backend-developer"); m.Lead != "lead" || m.Goal != "Make it" || len(m.Who) != 3 || got["back"] != "R" || got["lead"] != "A" {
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
	if m = r.Raci("x"); len(m.Who) != 2 || m.row(t, "backend-developer")["lead"] != "AR" {
		t.Errorf("the lead works again, and its helper does not: %+v", m)
	}
}

// Whom to ask and whom to tell is in the briefing too, so the matrix is not only a picture.
func TestAHelperKnowsWhomToAskAndToTell(t *testing.T) {
	spec := SpawnSpec{Name: "eyes", roles: []roles.Role{}}
	for _, one := range (&Runtime{stateDir: t.TempDir()}).roleLibrary() {
		if one.ID == "code-reviewer" || one.ID == "backend-developer" {
			spec.roles = append(spec.roles, one)
		}
		for _, id := range append(slices.Clone(one.Asks), one.Tells...) {
			if roles.Names()[id] == "" && id != roles.Person {
				t.Errorf("%s asks or tells %q, which is no role", one.ID, id)
			}
		}
		if one.ReadOnly && (len(one.Asks) == 0 || len(one.Tells) == 0) {
			t.Errorf("%s asks or tells nobody", one.ID)
		}
	}
	text := rolesText(spec)
	if !strings.Contains(text, "Ask before you decide something that is theirs: Architect, Frontend Developer.") || !strings.Contains(text, "Tell when it is done: QA Engineer, DevOps") {
		t.Error(text)
	}
	if spec.Goal = "x"; strings.Contains(rolesText(spec), "Ask before") {
		t.Error("a lead is told whom to ask")
	}
}
