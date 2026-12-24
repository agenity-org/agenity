package runtimehttp

import (
	"net/http"
	"path/filepath"
	"testing"

	"github.com/agenity-org/agenity/internal/roles"
)

// The wizard sends the role "worker" for every agent and names the real one beside it.
// The real one is what the agent is, as a session and in its team.
func TestAnAgentOfTheWizardHasItsRealRole(t *testing.T) {
	h := newHousehold(t)
	made := func(name string) string {
		t.Helper()
		role, err := h.person.roles.Create(roles.Role{Name: name, PrimaryPrompt: "x"})
		if err != nil {
			t.Fatal(err)
		}
		return role.ID
	}
	path := made("UI/UX") // that is no name for a role in a team
	for name, c := range map[string]struct{ role, id, want string }{
		"lead":     {"worker", "tech-lead", "tech-lead"},
		"dev":      {"worker", "full-stack-developer", "full-stack-developer"},
		"no-role":  {"", "code-reviewer", "code-reviewer"},
		"mine":     {"worker", made("Librarian"), "Librarian"},
		"with-dir": {"worker", path, path},
		"plain":    {"worker", "", "worker"},
		"a-skill":  {"worker", "tdd", "worker"},
		"a-path":   {"worker", "../../auth", "worker"},
		"chosen":   {"tester", "generalist", "tester"},
	} {
		rec := h.ask(h.person.sessionsRoot, http.MethodPost, "/api/v1/sessions", map[string]any{
			"name": name, "agent": "sovereign-shell", "team": "crew", "role": c.role, "role_id": c.id, "cwd": filepath.Join(h.repos, "a")})
		if rec.Code != http.StatusCreated {
			t.Fatalf("%s: %d %s", name, rec.Code, rec.Body)
		}
		h.container()
		if _, info := h.rt.Get(name); info == nil || string(info.Role) != c.want {
			t.Errorf("%s runs as %+v, want %s", name, info, c.want)
		}
		if in := h.rt.ListMemberships(name, "crew"); len(in) != 1 || string(in[0].Role) != c.want {
			t.Errorf("%s is in the team as %+v, want %s", name, in, c.want)
		}
	}
	// Among them the one that leads gets the messages to the team.
	if got := h.person.resolveTeamLead("crew"); got != "lead" {
		t.Errorf("%s leads the team", got)
	}
}
