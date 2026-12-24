package runtimehttp

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"testing"

	"github.com/agenity-org/agenity/internal/persistence/sqlite"
	"github.com/agenity-org/agenity/internal/runtime"
)

// The dashboard asks for the talk of a new team long before somebody writes, and that
// stores nothing. The first message then reaches the one who leads, in every team that
// the wizard makes, and stands in the talk.
func TestTheFirstMessageToANewTeamReachesItsLead(t *testing.T) {
	h := newHousehold(t)
	store, err := sqlite.NewStore(t.Context(), filepath.Join(t.TempDir(), "agenity.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	deliverer := runtime.NewA2ADeliverer(h.rt)
	deliverer.SetTaskStore(store.Tasks(), "daemon")
	deliverer.OnMessage(RememberMembers(h.rt, store.Channels()))
	h.person.ChannelStore, h.person.TaskStore, h.person.Deliverer = store.Channels(), store.Tasks(), deliverer
	server := httptest.NewServer(h.person.Handler())
	t.Cleanup(server.Close)

	teams := wizardTeams(t)
	for shape, roles := range teams {
		for _, role := range roles {
			h.asked(shape+"-"+role, shape, role)
		}
	}
	for shape, roles := range teams {
		lead := shape + "-" + wizardLeads[shape]
		_, members, bodies := talk(t, server.URL, shape)
		if len(members) != len(roles)+1 || len(bodies) != 0 {
			t.Errorf("%s, before the first message: members %q, messages %q", shape, members, bodies)
		}
		if ch, _ := store.Channels().GetByName(t.Context(), "#"+shape); ch != nil {
			t.Errorf("%s has a channel, and nobody has written", shape)
		}
		rec := h.ask(h.person.teamMessagesHandler, http.MethodPost, "/api/v1/teams/"+shape+"/messages", map[string]any{"body": "first for " + shape})
		var got struct{ Recipients, Delivered, Undelivered []string }
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != http.StatusCreated {
			t.Fatalf("%s: %d %s", shape, rec.Code, rec.Body)
		}
		if !slices.Equal(got.Recipients, []string{lead}) || !slices.Equal(got.Delivered, []string{lead}) || len(got.Undelivered) > 0 {
			t.Errorf("the first message to %s goes to %q, reaches %q and not %q; want %s", shape, got.Recipients, got.Delivered, got.Undelivered, lead)
		}
		if _, _, bodies := talk(t, server.URL, shape); !slices.Contains(bodies, "first for "+shape) {
			t.Errorf("%s, after the first message: %q", shape, bodies)
		}
	}
}
