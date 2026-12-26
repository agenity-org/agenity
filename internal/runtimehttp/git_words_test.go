package runtimehttp

import (
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/discovery"
	"github.com/agenity-org/agenity/internal/runtime"
)

func httpError(status int) error {
	return &discovery.HTTPError{Kind: discovery.KindGitHub, Status: status, Path: "/x", Said: `{"message":"Bad credentials"}`}
}

// An account that does not work is not saved, and the person reads why in a sentence.
func TestAnAccountIsSavedOnlyWhenItWorks(t *testing.T) {
	s, _, state := bareServer(t)
	other := newIssueHost(t, leak)
	answers := func(status int, body string) string {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if status == http.StatusFound {
				w.Header().Set("Location", other.url+r.URL.Path)
			}
			w.WriteHeader(status)
			_, _ = w.Write([]byte(body))
		}))
		t.Cleanup(srv.Close)
		return srv.URL
	}
	gone, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	silent := "http://" + gone.Addr().String()
	_ = gone.Close()

	for _, tc := range []struct{ name, kind, address, want string }{
		{"nobody answers", "gitea", silent, "This address does not answer. Check it and try again."},
		{"no such server", "gitlab", "https://nowhere.invalid", "This address does not answer. Check it and try again."},
		{"a refused token", "gitea", answers(401, `{"message":"user does not exist [uid: 0]"}`), "Gitea does not accept this token. Make a new one there and paste it here."},
		{"a token that may too little", "gitlab", answers(403, `{"error":"insufficient_scope"}`), "GitLab does not let this token read your account and your repositories. Make one that may, and paste it here."},
		{"another website", "gitea", answers(200, "<html>Welcome</html>"), "There is no Gitea at this address. Enter the address of its start page, for example https://git.example.com."},
		{"a page that is not there", "gitea", answers(404, "Not Found"), "There is no Gitea at this address. Enter the address of its start page, for example https://git.example.com."},
		{"another server", "github", answers(302, ""), "This address leads on to another server. Enter the address of that one."},
		{"a fault of the server", "gitlab", answers(502, "<html>Bad gateway</html>"), "GitLab has a problem at the moment. Try again in a few minutes."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := saveAccount(t, s, tc.kind, tc.address, leak)
			if words := said(t, rec); words != tc.want {
				t.Errorf("%d %s\nwant %s", rec.Code, words, tc.want)
			}
			// At a 401 the page asks a person to sign in to Agenity again.
			if rec.Code < 400 || rec.Code == http.StatusUnauthorized {
				t.Errorf("status %d", rec.Code)
			}
			if b, _ := os.ReadFile(filepath.Join(state, "git-providers.json")); strings.Contains(string(b), tc.address) {
				t.Errorf("it was saved: %s", b)
			}
		})
	}
	if len(other.asked) != 0 {
		t.Errorf("the token went on to another server: %q", other.asked)
	}

	if rec := saveAccount(t, s, "github", other.url, leak); rec.Code >= 300 {
		t.Errorf("an account that works: %d %s", rec.Code, rec.Body)
	}
	saved, err := runtime.LoadGitProviders(state)
	if err != nil || len(saved) != 1 || saved[0].CommitName != "Ada Lovelace" {
		t.Errorf("saved %+v %v", saved, err)
	}
	// The wizard says whose name the commits carry.
	if rec := call(t, s, http.MethodGet, "/api/v1/git-providers", ""); !strings.Contains(rec.Body.String(), `"commit_name":"Ada Lovelace"`) || strings.Contains(rec.Body.String(), leak) {
		t.Errorf("the page gets %s", rec.Body)
	}
}
