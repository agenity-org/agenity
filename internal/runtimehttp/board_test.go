package runtimehttp

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/runtime"
)

// issueHost is a GitHub of a company, with one repository that asks for a token.
type issueHost struct {
	url     string
	asked   []string // method and path
	refuses int      // the status for a change of a label
}

func newIssueHost(t *testing.T, token string) *issueHost {
	t.Helper()
	h := &issueHost{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		h.asked = append(h.asked, strings.TrimSpace(r.Method+" "+r.URL.EscapedPath()+" "+string(body)))
		switch {
		case r.Header.Get("Authorization") != "Bearer "+token:
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"message":"Bad credentials","documentation_url":"https://docs.example.com"}`))
		case r.URL.Path == "/api/v3/user":
			_, _ = w.Write([]byte(`{"id":7,"login":"ada","name":"Ada Lovelace","email":null}`))
		case r.URL.Path == "/api/v3/repos/ada/app/issues" && r.URL.Query().Get("state") == "open":
			_, _ = w.Write([]byte(`[{"number":4,"title":"The door does not open","labels":[]}]`))
		case strings.HasPrefix(r.URL.Path, "/api/v3/repos/ada/app/issues/4/labels") && h.refuses != 0:
			w.WriteHeader(h.refuses)
			_, _ = w.Write([]byte(`{"message":"Resource not accessible by personal access token"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/v3/repos/ada/app/issues/4/labels":
			_, _ = w.Write([]byte(`[]`))
		case r.Method == http.MethodDelete && r.URL.Path == "/api/v3/repos/ada/app/issues/4/labels/status/uat":
			_, _ = w.Write([]byte(`[]`))
		default:
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"message":"Not Found"}`))
		}
	}))
	t.Cleanup(srv.Close)
	h.url = srv.URL
	return h
}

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

// The Board asks with the account that the person has connected, and not only with a
// variable of the daemon.
func TestTheBoardAsksWithTheConnectedAccount(t *testing.T) {
	s, _, _ := bareServer(t)
	t.Setenv("GITHUB_TOKEN", "")
	h := newIssueHost(t, leak)
	board := "/api/v1/kanban?state=open&repo=" + url.QueryEscape(h.url+"/ada/app.git")
	if rec := saveAccount(t, s, "github", h.url, leak); rec.Code >= 300 {
		t.Fatalf("the account: %d %s", rec.Code, rec.Body)
	}
	rec := call(t, s, http.MethodGet, board, "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "The door does not open") {
		t.Errorf("the issues: %d %s", rec.Code, rec.Body)
	}

	move, _ := json.Marshal(map[string]any{"repo": h.url + "/ada/app", "issue_number": 4, "status_label": "status/in-progress",
		"remove_labels": []string{"status/in-progress", "status/uat", "status/parked"}})
	h.asked = nil
	if rec := call(t, s, http.MethodPost, "/api/v1/kanban/move", string(move)); rec.Code != http.StatusOK {
		t.Errorf("a move: %d %s", rec.Code, rec.Body)
	}
	want := []string{
		`POST /api/v3/repos/ada/app/issues/4/labels {"labels":["status/in-progress"]}`,
		`DELETE /api/v3/repos/ada/app/issues/4/labels/status%2Fuat`,
		`DELETE /api/v3/repos/ada/app/issues/4/labels/status%2Fparked`,
	}
	if !slices.Equal(h.asked, want) {
		t.Errorf("a move asked\n%s\nwant\n%s", strings.Join(h.asked, "\n"), strings.Join(want, "\n"))
	}

	// A refused move takes no label away, and the person reads why.
	h.asked, h.refuses = nil, http.StatusForbidden
	rec = call(t, s, http.MethodPost, "/api/v1/kanban/move", string(move))
	if words := said(t, rec); rec.Code != http.StatusUnprocessableEntity || !strings.Contains(words, "(Ada Lovelace) may not change the issues") {
		t.Errorf("a refused move: %d %s", rec.Code, words)
	}
	if len(h.asked) != 1 {
		t.Errorf("a refused move asked %q", h.asked)
	}
}

// Without an account the Board says what to connect. It hands on neither GitHub's own
// words nor its 401, at which the page asks a person to sign in to Agenity again.
func TestTheBoardSaysWhatToConnect(t *testing.T) {
	s, _, state := bareServer(t)
	t.Setenv("GITHUB_TOKEN", "")
	h := newIssueHost(t, leak)
	for _, tc := range []struct{ name, token, repo, want string }{
		{"a token that has ended", "old", h.url + "/ada/app", "GitHub does not accept the stored token any more. Connect your GitHub account again when you start an agent, under “Where's the code?”."},
		{"another repository", leak, h.url + "/ada/other", "The connected GitHub account (Work) may not see the issues of this repository. Connect one that may, when you start an agent, under “Where's the code?”."},
		{"another server", leak, "https://git.example.org/ada/app", "The Board shows the issues of repositories on GitHub. This one is somewhere else."},
		{"no repository", leak, h.url, "The Board shows the issues of repositories on GitHub. This one is somewhere else."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_ = os.Remove(filepath.Join(state, "git-providers.json"))
			if err := runtime.SaveGitProviders(state, []*runtime.GitProvider{{ID: "g", Kind: runtime.GitProviderGitHub, RepoURL: h.url, Token: tc.token, DisplayName: "Work"}}); err != nil {
				t.Fatal(err)
			}
			rec := call(t, s, http.MethodGet, "/api/v1/kanban?repo="+url.QueryEscape(tc.repo), "")
			if words := said(t, rec); words != tc.want || rec.Code == http.StatusUnauthorized || rec.Code < 400 {
				t.Errorf("%d %s\nwant %s", rec.Code, words, tc.want)
			}
		})
	}

	repo := boardRepo{api: "https://api.github.com/repos/ada/app"}
	if got := repo.words(httpError(http.StatusNotFound), false).words; got != "To see the issues of this repository, connect your GitHub account when you start an agent, under “Where's the code?”." {
		t.Errorf("without an account: %s", got)
	}
	if got := repo.words(httpError(http.StatusUnauthorized), true).words; got != "To move an issue, connect your GitHub account when you start an agent, under “Where's the code?”." {
		t.Errorf("a move without an account: %s", got)
	}
}

// The token of one server goes to no other one.
func TestTheBoardKeepsATokenToItsServer(t *testing.T) {
	s, _, state := bareServer(t)
	t.Setenv("GITHUB_TOKEN", leak+"-of-the-daemon")
	if err := runtime.SaveGitProviders(state, []*runtime.GitProvider{
		{ID: "a", Kind: runtime.GitProviderGitHub, RepoURL: "https://github.com", Token: "of-github"},
		{ID: "b", Kind: runtime.GitProviderGitHub, RepoURL: "https://github.example.com", Token: "of-the-company"},
		{ID: "c", Kind: runtime.GitProviderGitLab, RepoURL: "https://gitlab.com", Token: "of-gitlab"},
	}); err != nil {
		t.Fatal(err)
	}
	for address, want := range map[string]boardRepo{
		"https://github.com/ada/app":             {"https://api.github.com/repos/ada/app", []boardKey{{token: "of-github"}, {token: leak + "-of-the-daemon"}}},
		"git@github.com:ada/app.git":             {"https://api.github.com/repos/ada/app", []boardKey{{token: "of-github"}, {token: leak + "-of-the-daemon"}}},
		"https://github.example.com/ada/app.git": {"https://github.example.com/api/v3/repos/ada/app", []boardKey{{token: "of-the-company"}}},
	} {
		got, err := s.boardRepo(address)
		if err != nil || got.api != want.api || !slices.Equal(got.keys, want.keys) {
			t.Errorf("%s: %+v %v\nwant %+v", address, got, err, want)
		}
	}
	for _, address := range []string{"https://gitlab.com/ada/app", "https://github.com.example.org/ada/app", "https://github.com/ada/app/../../user", "", "%"} {
		if got, err := s.boardRepo(address); err == nil {
			t.Errorf("%s: %+v", address, got)
		}
	}
}
