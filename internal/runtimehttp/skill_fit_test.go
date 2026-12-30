package runtimehttp

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/runtime"
)

// The page with the skills: what each one asks, the switch, and what is refused.
func TestThePageWithTheSkills(t *testing.T) {
	s, _, _ := bareServer(t)
	read := func(method, path, body string, want int) (f runtime.SkillFit) {
		t.Helper()
		rec := call(t, s, method, path, body)
		if rec.Code != want {
			t.Fatalf("%s %s %s: %d %s", method, path, body, rec.Code, rec.Body)
		}
		if want == http.StatusOK {
			if err := json.Unmarshal(rec.Body.Bytes(), &f); err != nil {
				t.Fatal(err)
			}
			return f
		}
		if !strings.Contains(rec.Body.String(), `"error"`) {
			t.Errorf("%s %s says no without a reason: %s", method, path, rec.Body)
		}
		return f
	}

	f := read(http.MethodGet, "/api/v1/skill-fit", "", http.StatusOK)
	practices, exercises := 0, 0
	for _, k := range f.Skills {
		if k.Full == "" {
			t.Errorf("%s has no text", k.ID)
		}
		if !k.Everybody {
			practices++
			if k.Asks == "" || k.Light == "" {
				t.Errorf("%s: what good work has %q, light %q", k.ID, k.Asks, k.Light)
			}
		}
		if k.Measurable {
			exercises++
		}
	}
	if practices != 8 || exercises != practices || !f.Checks || f.Trial != nil || f.Models == nil {
		t.Errorf("%d practices, %d with an exercise, checks %v, trial %v, models %v", practices, exercises, f.Checks, f.Trial, f.Models)
	}

	if f = read(http.MethodPut, "/api/v1/skill-fit", `{"checks":false}`, http.StatusOK); f.Checks {
		t.Error("the switch is still on")
	}
	if f = read(http.MethodGet, "/api/v1/skill-fit", "", http.StatusOK); f.Checks {
		t.Error("the switch was not kept")
	}

	read(http.MethodPut, "/api/v1/skill-fit", `{"skill":"tdd","program":"opencode","model":"m/one","level":"light"}`, http.StatusOK)
	read(http.MethodPut, "/api/v1/skill-fit", `{"skill":"tdd","program":"opencode","model":"m/one","level":""}`, http.StatusOK)
	for _, body := range []string{
		`{"skill":"tdd","program":"opencode","model":"m/one","level":"huge"}`,
		`{"skill":"tdd","program":"opencode","level":"light"}`,
		`{"skill":"nothing","program":"opencode","model":"m/one","level":"light"}`,
		`{"skill":"token-economy","program":"opencode","model":"m/one","level":"none"}`, // no model can know it
		`no json`,
	} {
		read(http.MethodPut, "/api/v1/skill-fit", body, http.StatusBadRequest)
	}
	read(http.MethodPost, "/api/v1/skill-fit/measure", `{"program":"opencode","model":"m/one"}`, http.StatusConflict) // nobody uses it
}
