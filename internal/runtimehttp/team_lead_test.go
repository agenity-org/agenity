package runtimehttp

import (
	"context"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/mcpserver"
	"github.com/agenity-org/agenity/internal/persistence/sqlite"
	"github.com/agenity-org/agenity/internal/templateregistry"
)

// asked lets the person start an agent as the wizard does.
func (h *household) asked(name, team, roleID string) {
	h.t.Helper()
	rec := h.ask(h.person.sessionsRoot, http.MethodPost, "/api/v1/sessions", map[string]any{
		"name": name, "agent": "sovereign-shell", "team": team, "role": "worker", "role_id": roleID, "cwd": filepath.Join(h.repos, "a")})
	if rec.Code != http.StatusCreated {
		h.t.Fatalf("%s: %d %s", name, rec.Code, rec.Body)
	}
	h.container()
}

func (h *household) leads(team, want, when string) {
	h.t.Helper()
	if got := h.person.resolveTeamLead(team); got != want {
		h.t.Errorf("%s: what the person writes to %s goes to %s, want %s", when, team, got, want)
	}
}

// wizardLeads is who gets what a person writes to a team, for each shape of the wizard.
var wizardLeads = map[string]string{
	"lead": "tech-lead", "solo": "generalist", "pair": "full-stack-developer", "trio": "tech-lead", "scrum": "scrum-master", "squad": "scrum-master",
	"solo-supervised": "tech-lead", "council": "architect", "custom": "qa-engineer",
}

// wizardTeams are the roles that the wizard starts for each shape, in its order.
func wizardTeams(t *testing.T) map[string][]string {
	t.Helper()
	store, err := templateregistry.NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	shapes, err := store.List(templateregistry.ListOpts{})
	if err != nil {
		t.Fatal(err)
	}
	teams := map[string][]string{}
	for _, shape := range shapes {
		var roles []string
		for _, slot := range shape.Slots {
			roles = append(roles, slot.RoleID)
		}
		if shape.ID == "custom" { // the person chooses
			roles = []string{"qa-engineer", "generalist", "code-reviewer", "product-owner"}
		}
		if len(roles) == 0 {
			continue
		}
		teams[shape.ID] = roles
		if wizardLeads[shape.ID] == "" {
			t.Errorf("nobody has decided who leads the shape %s", shape.ID)
		}
	}
	if len(teams) < len(wizardLeads) {
		t.Fatalf("only the shapes %v", teams)
	}
	return teams
}

// What a person writes to a team goes to the one who leads it. When nobody does, it goes
// to the agent that the person started first, in every team that the wizard makes. The
// helpers that these agents start change nothing about it.
func TestAHelperNeverTakesTheMessagesToATeam(t *testing.T) {
	for shape, roles := range wizardTeams(t) {
		t.Run(shape, func(t *testing.T) {
			h := newHousehold(t)
			want := wizardLeads[shape]
			for _, role := range roles {
				h.asked(role, "crew", role)
			}
			h.leads("crew", want, "at first")
			for _, role := range roles { // helpers whose names come before all others
				if answer, no := h.call(role, "spawn", map[string]any{"name": "a-" + role, "agent": "sovereign-shell"}); no {
					t.Fatal(answer)
				}
				h.container()
			}
			h.leads("crew", want, "with a helper of each")
			if want == "tech-lead" || want == "scrum-master" { // these may start one that designs
				if answer, no := h.call(want, "spawn", map[string]any{"name": "a-designer", "agent": "sovereign-shell", "role": "architect"}); no {
					t.Fatal(answer)
				}
				h.container()
				h.leads("crew", want, "with a helper that designs")
				if err := h.rt.Stop(want); err != nil {
					t.Fatal(err)
				}
				if got := h.person.resolveTeamLead("crew"); got[:2] == "a-" && len(roles) > 1 {
					t.Errorf("without the one that leads, %s gets the messages", got)
				}
				return
			}
			h.restarts(want)
			h.leads("crew", want, "after its restart")
		})
	}
}

// It stays so when Agenity is started again, and when a helper has become a member.
func TestTheFirstAgentOfAPersonGetsTheMessagesAfterARestart(t *testing.T) {
	h := newHousehold(t)
	store, err := sqlite.NewStore(context.Background(), filepath.Join(h.home, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	h.again(store)
	tools := mcpserver.New(h.rt)
	tools.SetAuthToken("person")
	if err := tools.StartHTTP("127.0.0.1:0"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(tools.Stop)
	if err := tools.AddHTTPListener("127.0.0.1:0"); err != nil {
		t.Fatal(err)
	}
	h.tools = "http://" + tools.ExtraListenerAddrs()[0] + "/mcp?token=person"

	h.asked("main", "crew", "generalist")
	h.asked("b-second", "crew", "full-stack-developer")
	if answer, no := h.call("main", "spawn", map[string]any{"name": "a-helper", "agent": "sovereign-shell"}); no {
		t.Fatal(answer)
	}
	h.container()
	h.leads("crew", "main", "before")
	if _, err := h.rt.JoinTeam("a-helper", "crew", "architect", ""); err != nil {
		t.Fatal(err)
	}
	h.leads("crew", "main", "with a helper that became a member")

	h.rt.Shutdown(10 * time.Second)
	h.again(store)
	for _, name := range []string{"a-helper", "b-second", "main"} {
		if rec := h.ask(h.person.sessionByName, http.MethodPost, "/api/v1/sessions/"+name+"/start", nil); rec.Code != http.StatusOK {
			t.Fatalf("%s: %d %s", name, rec.Code, rec.Body)
		}
		h.container()
	}
	h.leads("crew", "main", "after a restart of Agenity")
	for _, stop := range []struct{ name, next string }{{"main", "b-second"}, {"b-second", "a-helper"}} {
		if err := h.rt.Stop(stop.name); err != nil {
			t.Fatal(err)
		}
		h.leads("crew", stop.next, "without "+stop.name)
	}
	// A person can say that a helper leads.
	h.asked("new", "crew", "generalist")
	h.leads("crew", "new", "with a new one")
	if _, err := h.rt.JoinTeam("a-helper", "crew", "orchestrator", ""); err != nil {
		t.Fatal(err)
	}
	h.leads("crew", "a-helper", "with a helper that the person made an orchestrator")
}
