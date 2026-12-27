package runtimehttp

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/board/boardtest"
)

func saveAccount(t *testing.T, s *Server, kind, address, token string) *httptest.ResponseRecorder {
	t.Helper()
	body, _ := json.Marshal(map[string]string{"kind": kind, "repo_url": address, "token": token})
	return call(t, s, http.MethodPost, "/api/v1/git-providers", string(body))
}

func said(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var answer struct{ Error string }
	if err := json.Unmarshal(rec.Body.Bytes(), &answer); err != nil {
		t.Errorf("not JSON: %s", rec.Body)
	}
	return answer.Error
}

// The Board shows and moves the issues with the account that the person has connected.
// The answer has one form, whatever the server is.
func TestTheBoardAsksWithTheConnectedAccount(t *testing.T) {
	for kind, name := range map[string]string{"github": "GitHub", "gitlab": "GitLab", "gitea": "Gitea"} {
		t.Run(kind, func(t *testing.T) {
			s, _, _ := bareServer(t)
			t.Setenv("GITHUB_TOKEN", "")
			h := boardtest.New(t, kind)
			h.Token = leak
			h.Add(boardtest.Issue{Title: "The door does not open", Text: "A long text", Labels: []string{"status/uat", "bug"}})
			list := "/api/v1/kanban?state=open&repo=" + url.QueryEscape(h.Repo()+".git")

			// Without an account the person reads what to connect.
			rec := call(t, s, http.MethodGet, list, "")
			if words := said(t, rec); rec.Code != http.StatusUnprocessableEntity || !strings.Contains(words, "connect your account at 127.0.0.1:") {
				t.Errorf("without an account: %d %s", rec.Code, words)
			}
			if rec := saveAccount(t, s, kind, h.URL, leak); rec.Code >= 300 {
				t.Fatalf("the account: %d %s", rec.Code, rec.Body)
			}

			var got struct {
				Server string
				More   *bool
				Issues []map[string]any
			}
			rec = call(t, s, http.MethodGet, list, "")
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != http.StatusOK || len(got.Issues) != 1 || got.More == nil || *got.More || !strings.HasPrefix(got.Server, name+" at 127.0.0.1:") {
				t.Fatalf("the issues: %d %s", rec.Code, rec.Body)
			}
			i := got.Issues[0]
			if labels, _ := json.Marshal(i["labels"]); i["number"] != 1.0 || i["title"] != "The door does not open" || i["column"] != "uat" || i["text"] != nil ||
				!strings.EqualFold(string(labels), `[{"color":"00aabb","name":"status/uat"},{"color":"00aabb","name":"bug"}]`) {
				t.Errorf("an issue: %v", i)
			}

			// A page that was opened before the update names the labels to take away too.
			move := `{"repo":"` + h.Repo() + `","issue_number":1,"status_label":"status/in-progress","remove_labels":["status/uat","status/parked"]}`
			if rec := call(t, s, http.MethodPost, "/api/v1/kanban/move", move); rec.Code != http.StatusOK {
				t.Errorf("a move: %d %s", rec.Code, rec.Body)
			}
			if at := h.See(1).Labels; !slices.Equal(at, []string{"bug", "status/in-progress"}) {
				t.Errorf("after a move it has %q", at)
			}
			back := `{"repo":"` + h.Repo() + `","issue_number":1,"status_label":null}`
			if rec := call(t, s, http.MethodPost, "/api/v1/kanban/move", back); rec.Code != http.StatusOK || !slices.Equal(h.See(1).Labels, []string{"bug"}) {
				t.Errorf("back to the backlog: %d %s, %q", rec.Code, rec.Body, h.See(1).Labels)
			}

			// The page never gets a 401, at which it asks a person to sign in to Agenity
			// again, nor the server's own words.
			h.Fail(http.StatusUnauthorized)
			for _, rec := range []*httptest.ResponseRecorder{call(t, s, http.MethodGet, list, ""), call(t, s, http.MethodPost, "/api/v1/kanban/move", move)} {
				if words := said(t, rec); rec.Code != http.StatusUnprocessableEntity || !strings.HasPrefix(words, name+" at ") || !strings.Contains(words, "does not accept the stored token any more") {
					t.Errorf("a token that has ended: %d %s", rec.Code, words)
				}
			}
		})
	}
}
