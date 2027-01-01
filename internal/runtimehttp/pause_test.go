package runtimehttp

import (
	"strings"
	"testing"
	"time"
)

// Whoever orders work in a project pauses it. The others read in the list and on Home who it was, and nobody starts an agent there meanwhile.
func TestAProjectIsPausedByWhoOrdersWorkThere(t *testing.T) {
	h := livesApart(t, "link")
	answer(t, h.person, h.ada(), "POST", "/api/v1/teams/coppermine/people", `{"who":"`+h.graceID+`","may":"looks"}`, 200, nil)
	pause := func(token, project, body string, code int) {
		t.Helper()
		answer(t, h.person, token, "POST", "/api/v1/teams/"+project+"/pause", body, code, nil)
	}
	pause(h.grace(), "coppermine", `{"paused":true}`, 403) // she only looks
	pause(h.ada(), "coppermine", `{}`, 400)
	pause(h.ada(), "nosuchplace", `{"paused":true}`, 404)
	pause(h.ada(), "coppermine", `{"paused":true}`, 200)

	type team struct {
		Name   string
		Paused *struct {
			By    string
			Since time.Time
		}
	}
	reads := func(token string) (is team, says string) {
		t.Helper()
		var list struct{ Teams []team }
		answer(t, h.person, token, "GET", "/api/v1/teams", "", 200, &list)
		for _, one := range list.Teams {
			if one.Name == "coppermine" {
				is = one
			}
		}
		var home struct{ Projects []struct{ Name, Says string } }
		answer(t, h.person, token, "GET", "/api/v1/home", "", 200, &home)
		for _, p := range home.Projects {
			if p.Name == "coppermine" {
				says = p.Says
			}
		}
		return is, says
	}
	ada, _ := reads(h.ada())
	if ada.Paused == nil || ada.Paused.By == "" || time.Since(ada.Paused.Since) > time.Minute {
		t.Errorf("the list says %+v", ada.Paused)
	}
	if _, says := reads(h.grace()); !strings.Contains(says, "Paused by "+ada.Paused.By+", since ") {
		t.Errorf("Grace reads on Home: %q", says)
	}
	if _, says := reads(h.ada()); !strings.Contains(says, "Paused since ") {
		t.Errorf("Ada reads on Home: %q", says)
	}
	code, body := h.asks(h.ada(), "", false, sentCall{method: "POST", path: "/api/v1/sessions", body: `{"name":"pearl","team":"coppermine","agent":"claude-code","roles":["backend-developer"],"cwd":"` + h.repos + `/a"}`})
	if code != 409 || !strings.Contains(body, "The project coppermine is paused") {
		t.Errorf("one more agent: %d %s", code, body)
	}

	pause(h.ada(), "coppermine", `{"paused":false}`, 200)
	if is, says := reads(h.ada()); is.Paused != nil || strings.Contains(says, "aused") {
		t.Errorf("it goes on, and the page says %+v, %q", is.Paused, says)
	}
}
