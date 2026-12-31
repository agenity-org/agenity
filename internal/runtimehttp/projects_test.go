package runtimehttp

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/line"
	"github.com/agenity-org/agenity/internal/project"
)

type nobody struct{}

func (nobody) Lead(string) (string, bool)                                 { return "", false }
func (nobody) Tell(context.Context, string, string, string, string) error { return nil }
func (nobody) Record(string, string, string)                              {}
func (nobody) Holder(string, int) string                                  { return "" }

// What the page does with a project that nobody has joined. Two Agenities, with a hub, are in
// internal/e2e.
func TestThePersonMakesAProject(t *testing.T) {
	s, home, state := bareServer(t)
	server := httptest.NewServer(s.Handler())
	t.Cleanup(server.Close)
	ask := func(method, path, body string, code int, words string) (answer map[string]any) {
		t.Helper()
		r, err := http.NewRequestWithContext(t.Context(), method, server.URL+"/api/v1/projects"+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		resp, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		if err := json.NewDecoder(resp.Body).Decode(&answer); err != nil {
			t.Fatal(err)
		}
		if said, _ := answer["error"].(string); resp.StatusCode != code || !strings.Contains(said, words) {
			t.Errorf("%s %s %s: %d %v, want %d %q", method, path, body, resp.StatusCode, answer, code, words)
		}
		return answer
	}
	ask("GET", "", "", 503, "finds the reason in its log")

	var err error
	if s.Projects, err = project.New(project.Options{Dir: state + "/projects", Here: nobody{}}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Projects.Close)
	shown := func() map[string]any {
		t.Helper()
		if found := ask("GET", "", "", 200, "")["projects"].([]any); len(found) > 0 {
			return found[0].(map[string]any)
		}
		return nil
	}
	list := func() map[string]any {
		t.Helper()
		before := everythingKept(t, state, home+"/none.db")
		found := shown()
		after := everythingKept(t, state, home+"/none.db")
		for path := range after {
			if was, is := before[path]; !is || was != after[path] {
				t.Errorf("a GET has changed %s: before %q, now %q", path, was, after[path])
			}
		}
		for path := range before {
			if _, is := after[path]; !is {
				t.Errorf("a GET has removed %s", path)
			}
		}
		return found
	}
	if list() != nil {
		t.Error("there is a project")
	}
	ask("POST", "", "{", 400, "cannot be read")
	ask("POST", "", `{"name":"The Shop","repo":"https://git.example.org/ada/app","team":"crew","you":"ada"}`, 400, "small letters")
	ask("POST", "", `{"name":"shop","repo":"/home/ada/app","team":"crew","you":"ada"}`, 400, "the address of its repository")
	id, _ := ask("POST", "", `{"name":"shop","repo":"https://git.example.org/ada/app","team":"crew","you":"ada"}`, 200, "")["id"].(string)
	if p := list(); p["id"] != id || p["state"] != "led" || p["code"] != true || p["you"] != "ada" || p["people"] == nil || p["work"] == nil || p["messages"] == nil {
		t.Errorf("the project: %v", p)
	}
	ask("POST", "/"+id+"/invitations", "", 409, "hub")
	ask("PATCH", "/"+id, `{"code":false}`, 200, "")
	if p := list(); p["code"] != false || p["team"] != "crew" {
		t.Errorf("others may not see the code: %v", p)
	}
	ask("POST", "/"+id+"/invitations", "", 409, "nobody can join")
	ask("PATCH", "/"+id, `{"code":true,"team":"other"}`, 200, "")
	if p := list(); p["code"] != true || p["team"] != "other" {
		t.Errorf("changed: %v", p)
	}
	ask("POST", "/look", `{"link":"https://hub.example.org/join"}`, 400, "not an invitation")
	ask("POST", "/join", `{"id":"none","you":"ben","team":"crew"}`, 404, "no such project")
	ask("POST", "/messages", `{"to":"ben","text":"x"}`, 404, "nobody with this name")
	ask("POST", "/messages", `{"to":"ben@shop","text":"x"}`, 404, "Nobody in the project")
	ask("POST", "/"+id+"/wishes/1", `{"yes":true}`, 404, "")
	ask("POST", "/free", `{"project":"shop","number":1}`, 409, "No member has ticket #1")
	ask("DELETE", "/"+id+"/members/none", "", 404, "")
	ask("DELETE", "/none", "", 404, "no such project")
	ask("DELETE", "/"+id, "", 200, "")
	if shown() != nil {
		t.Error("it is still there")
	}
	// Its file says that it has ended. Agenity removes it by itself.
	file := filepath.Join(state, "projects", id+".json")
	for end := time.Now().Add(20 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if _, err := os.Stat(file); errors.Is(err, os.ErrNotExist) {
			break
		}
		if time.Now().After(end) {
			t.Fatal("the file of a project that has ended stays")
		}
	}
}

// Agenity was started with an invitation: the page hears of it until the person has answered.
func TestTheInvitationAtTheStart(t *testing.T) {
	s, _, state := bareServer(t)
	var err error
	if s.Projects, err = project.New(project.Options{Dir: state + "/projects", Here: nobody{}}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Projects.Close)
	waits := func() bool {
		rec := call(t, s, http.MethodGet, "/api/v1/projects", "")
		return strings.Contains(rec.Body.String(), `"invitation":`)
	}
	if waits() {
		t.Error("nobody has given one")
	}
	s.Invitation = "https://hub.example.org/join#x"
	if waits() {
		t.Error("the page asks about something that is no invitation")
	}
	door, _ := json.Marshal(line.Door{To: "hub+https://hub.example.org", Key: "SHA256:abc", As: "m1", Token: "t"})
	s.Invitation = "https://hub.example.org/join#" + base64.RawURLEncoding.EncodeToString(door)
	if !waits() {
		t.Fatal("the page does not hear of the invitation")
	}
	s.over("https://hub.example.org/join#another", true)
	s.over(s.Invitation, false)
	if !waits() {
		t.Error("it is gone, and nobody has answered it")
	}
	s.over(s.Invitation, true)
	if waits() {
		t.Error("the person said no, and is asked again")
	}
}
