package discovery

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
)

// Each server has its own words for a new repository, and for a name that is taken.
func TestCreate(t *testing.T) {
	for _, c := range []struct {
		kind          Kind
		token, signIn string
		path          string
		asks          map[string]any
		answer        string
		want          Repo
		taken         int
		says          string
	}{
		{KindGitHub, "x", "Bearer x", "/user/repos", map[string]any{"name": "shop", "private": true, "auto_init": true},
			`{"full_name":"ada/shop","clone_url":"https://github.com/ada/shop.git"}`,
			Repo{Name: "shop", FullName: "ada/shop", CloneURL: "https://github.com/ada/shop.git", DefaultBranch: "main", Visibility: "private"},
			422, `{"message":"Repository creation failed.","errors":[{"message":"name already exists on this account"}]}`},
		{KindGitea, "x", "token x", "/user/repos", map[string]any{"name": "shop", "private": true, "auto_init": true, "default_branch": "main"},
			`{"full_name":"ada/shop","clone_url":"https://gitea.example.com/ada/shop.git"}`,
			Repo{Name: "shop", FullName: "ada/shop", CloneURL: "https://gitea.example.com/ada/shop.git", DefaultBranch: "main", Visibility: "private"},
			409, `{"message":"The repository with the same name already exists."}`},
		{KindGitLab, "x", "Bearer x", "/projects", map[string]any{"name": "shop", "path": "shop", "visibility": "private", "initialize_with_readme": true},
			`{"path_with_namespace":"ada/shop","http_url_to_repo":"https://gitlab.com/ada/shop.git"}`,
			Repo{Name: "shop", FullName: "ada/shop", CloneURL: "https://gitlab.com/ada/shop.git", DefaultBranch: "main", Visibility: "private"},
			400, `{"message":{"name":["has already been taken"]}}`},
		{KindBitbucket, "ada:x", "Basic YWRhOng=", "/repositories/people/shop", map[string]any{"scm": "git", "is_private": true},
			`{"full_name":"people/shop","links":{"clone":[{"name":"ssh","href":"git@bitbucket.org:people/shop.git"},{"name":"https","href":"https://ada@bitbucket.org/people/shop.git"}]}}`,
			Repo{Name: "shop", FullName: "people/shop", CloneURL: "https://bitbucket.org/people/shop.git", DefaultBranch: "main", Visibility: "private"},
			400, `{"error":{"message":"Repository with this Slug and Owner already exists."}}`},
	} {
		t.Run(string(c.kind), func(t *testing.T) {
			service := needs(t, c.kind)
			status, answer := http.StatusCreated, c.answer
			var asks map[string]any
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if got := r.Header.Get("Authorization"); got != c.signIn {
					t.Errorf("signed in with %q, want %q", got, c.signIn)
				}
				if r.URL.Path == "/workspaces" {
					_, _ = w.Write([]byte(`{"values":[{"slug":"people"}]}`))
					return
				}
				if r.Method != http.MethodPost || r.URL.Path != c.path {
					t.Errorf("%s %s, want POST %s", r.Method, r.URL.Path, c.path)
				}
				asks = nil
				_ = json.NewDecoder(r.Body).Decode(&asks)
				w.WriteHeader(status)
				_, _ = w.Write([]byte(answer))
			}))
			t.Cleanup(srv.Close)
			got, err := create(t.Context(), service, serverAt(c.kind, srv.URL, c.token), "shop", true)
			if err != nil || !reflect.DeepEqual(got, c.want) || !reflect.DeepEqual(asks, c.asks) {
				t.Errorf("made %+v, %v, asked for %v", got, err, asks)
			}
			status, answer = c.taken, c.says
			if _, err := create(t.Context(), service, serverAt(c.kind, srv.URL, c.token), "shop", true); !errors.Is(err, ErrNameTaken) {
				t.Errorf("a name that is taken: %v", err)
			}
			status, answer = http.StatusBadRequest, `{"message":"something else"}`
			if _, err := create(t.Context(), service, serverAt(c.kind, srv.URL, c.token), "shop", true); err == nil || errors.Is(err, ErrNameTaken) {
				t.Errorf("another refusal: %v", err)
			}
			status, answer = http.StatusCreated, `{}`
			if _, err := create(t.Context(), service, serverAt(c.kind, srv.URL, c.token), "shop", true); !errors.Is(err, ErrNoAnswer) {
				t.Errorf("an answer without an address: %v", err)
			}
		})
	}
}
