package runtime

import (
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/rules"
)

// A person chooses a model for a role: an agent that a lead starts with it runs on that, whatever the lead has named, and the log says
// that it is because of the role. Who already works goes on as it is.
func TestAHelperRunsOnWhatItsRoleHas(t *testing.T) {
	r := planHouse(t)
	book := ruled(t, r)
	lead := someLead(t, r)
	starts := func(name, role, model string) ledger.By {
		t.Helper()
		if _, _, err := r.SpawnFor(lead, SpawnSpec{Name: name, AgentSlug: "coder", Carries: []string{role}, StatSheet: AgentStatSheet{ModelTier: model}}); err != nil {
			t.Fatal(name, err)
		}
		t.Cleanup(func() { _ = r.Stop(name) })
		return r.By(name)
	}
	chooses := func(project, role, model string) {
		t.Helper()
		if err := book.ChangeRole(t.Context(), "p-ada", project, role, rules.ARole{Model: &model}); err != nil {
			t.Fatal(err)
		}
	}
	if by := starts("a", "code-reviewer", "house/small"); by.Model != "house/small" || by.Role != "" || r.WhyRunsOn("a") != "" {
		t.Errorf("nobody has chosen, and it is %+v", by)
	}
	chooses("", "code-reviewer", "coder house/big")
	if by := r.By("a"); by.Model != "house/small" || by.Role != "" {
		t.Errorf("it worked before that, and is %+v", by)
	}
	if by := starts("b", "code-reviewer", "house/small"); by.Model != "house/big" || by.Role != "code-reviewer" {
		t.Errorf("it is %+v", by)
	}
	if says := r.WhyRunsOn("b"); !strings.Contains(says, "a person has chosen that for the role Code Reviewer") {
		t.Errorf("the lead hears %q", says)
	}
	r.mu.Lock()
	row, err := r.rowLocked(r.wantedLocked("b"))
	r.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	if d, err := desiredOf(row); err != nil || d.role() != "code-reviewer" {
		t.Errorf("after a restart it is %+v: %v", d, err)
	}

	// The choices say it, for the project of whoever asks. A model that nobody can use changes nothing, and the lead hears that.
	for _, one := range r.Choices(Order{Team: "x"}).Roles {
		if (one.RunsOn != nil) != (one.ID == "code-reviewer") {
			t.Errorf("the choices say of %s %+v", one.ID, one.RunsOn)
		}
	}
	chooses("", "code-reviewer", "coder house/gone")
	if by := starts("c", "code-reviewer", "house/small"); by.Model != "house/small" || by.Role != "" {
		t.Errorf("it is %+v", by)
	}
	if says := r.WhyRunsOn("c"); !strings.Contains(says, "So it runs on what you have named") {
		t.Errorf("the lead hears %q", says)
	}

	// A lead begins on what the role of a lead has.
	if best, ok := r.Choices(Order{}).WhoLeads(); !ok || best.Model == "house/big" {
		t.Fatalf("it would be %+v", best)
	}
	chooses("", rules.Leading, "coder house/big")
	if best, _ := r.Choices(Order{}).WhoLeads(); best != (Choice{"coder", "house/big"}) {
		t.Errorf("it is %+v", best)
	}
	if _, _, err := r.Spawn(SpawnSpec{Name: "chief", AgentSlug: "coder", Team: "y", Role: Role(RoleMemberOrchestrator), Cwd: t.TempDir(), ByPerson: true, Goal: "x", StatSheet: AgentStatSheet{ModelTier: "house/big"}}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Stop("chief") })
	if by := r.By("chief"); by.Role != rules.Leading {
		t.Errorf("the lead is %+v", by)
	}

	// A plan names what its helpers will run on.
	chooses("", "code-reviewer", "coder house/big")
	plan, err := r.ProposePlan(lead, Plan{How: "x", Together: 1, USD: 3, Agents: []PlannedAgent{{Program: "coder", Model: "house/small", Does: "Reads", Roles: []string{"code-reviewer"}}}})
	if err != nil || plan.Agents[0].Model != "house/big" {
		t.Errorf("the plan is %+v: %v", plan, err)
	}
}
