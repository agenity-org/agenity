package runtimehttp

import (
	"net/http"
	"path/filepath"
	"slices"
	"testing"

	"github.com/agenity-org/agenity/internal/persistence/sqlite"
	"github.com/agenity-org/agenity/internal/rules"
)

// A person gives an agent its roles. What it may do follows from them: only a person makes one
// that leads others.
func TestWhatAnAgentMayDoFollowsFromItsRoles(t *testing.T) {
	h := newHousehold(t)
	store, err := sqlite.NewStore(t.Context(), filepath.Join(t.TempDir(), "agenity.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	book, err := rules.Open(t.Context(), store.Rules())
	if err != nil {
		t.Fatal(err)
	}
	h.rt.KeepRules(book)
	made := func(name string) string {
		t.Helper()
		x := "x"
		id, err := book.NewRole(t.Context(), "", "", rules.ARole{Name: &name, What: &x, Text: &x})
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	path := made("UI/UX") // that is no name for a file or a role in a team
	starts := func(name, role string, ids []string) int {
		return h.ask(h.person.sessionsRoot, http.MethodPost, "/api/v1/sessions", map[string]any{
			"name": name, "agent": "sovereign-shell", "team": "crew", "role": role, "roles": ids, "cwd": filepath.Join(h.repos, "a")}).Code
	}
	for name, c := range map[string]struct {
		role string
		ids  []string
		want string
	}{
		"lead":     {"worker", []string{"backend-developer", "tech-lead"}, "tech-lead"},
		"dev":      {"worker", []string{"backend-developer", "qa-engineer"}, "worker"},
		"no-role":  {"", []string{"code-reviewer"}, "code-reviewer"},
		"mine":     {"worker", []string{made("Librarian")}, "worker"},
		"with-dir": {"worker", []string{path}, "worker"},
		"plain":    {"worker", nil, "worker"},
		"chosen":   {"tester", []string{"backend-developer"}, "tester"},
	} {
		if code := starts(name, c.role, c.ids); code != http.StatusCreated {
			t.Fatalf("%s: %d", name, code)
		}
		h.container()
		if _, info := h.rt.Get(name); info == nil || string(info.Role) != c.want || !slices.Equal(info.Roles, c.ids) {
			t.Errorf("%s runs as %+v, want %s", name, info, c.want)
		}
		if in := h.rt.ListMemberships(name, "crew"); len(in) != 1 || string(in[0].Role) != c.want {
			t.Errorf("%s is in the team as %+v, want %s", name, in, c.want)
		}
	}
	for name, ids := range map[string][]string{"a-skill": {"tdd"}, "a-path": {"../../auth"}, "twice": {"architect", "architect"}} {
		if code := starts(name, "worker", ids); code != http.StatusBadRequest {
			t.Errorf("%s starts with the roles %q: %d", name, ids, code)
		}
	}
	// Among them the one that leads gets the messages to the team.
	if got := h.person.resolveTeamLead("crew"); got != "lead" {
		t.Errorf("%s leads the team", got)
	}
}

// One more agent in a team works in the folder of the one that is there.
func TestAnAgentBesideAnotherOne(t *testing.T) {
	h := newHousehold(t)
	starts := func(body map[string]any) int {
		return h.ask(h.person.sessionsRoot, http.MethodPost, "/api/v1/sessions", body).Code
	}
	if code := starts(map[string]any{"name": "lead", "agent": "sovereign-shell", "team": "crew", "cwd": filepath.Join(h.repos, "a")}); code != http.StatusCreated {
		t.Fatal(code)
	}
	h.container()
	if code := starts(map[string]any{"name": "tester", "agent": "sovereign-shell", "team": "crew", "roles": []string{"qa-engineer"}, "beside": "lead"}); code != http.StatusCreated {
		t.Fatal(code)
	}
	h.container()
	_, lead := h.rt.Get("lead")
	if _, info := h.rt.Get("tester"); info == nil || info.Cwd != lead.Cwd || info.RepoURL != lead.RepoURL {
		t.Errorf("it works in %+v, the other one in %+v", info, lead)
	}
	if code := starts(map[string]any{"name": "nobody", "agent": "sovereign-shell", "team": "crew", "beside": "gone"}); code != http.StatusBadRequest {
		t.Errorf("beside nobody: %d", code)
	}
}
