package discovery

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// A git server of one's own can have two addresses, and it names its repositories at the
// one that stands in its settings. An account is for the address that the person typed,
// so its repositories have that one here.
func TestRepositoriesAtTheAddressOfTheAccount(t *testing.T) {
	needs(t, KindGitLab)
	const named = "https://git.example.com"
	at := "" // where the server says that its repositories are
	answers := map[string]string{
		"/api/v1/user":                `{"id":7,"login":"ada"}`,
		"/api/v1/user/orgs":           `[]`,
		"/api/v1/repos/search":        `{"data":[{"name":"shop","full_name":"ada/shop","clone_url":"AT/ada/shop.git","owner":{"login":"ada"}}]}`,
		"/api/v1/user/repos":          `{"full_name":"ada/shop","clone_url":"AT/ada/shop.git"}`,
		"/api/v4/user":                `{"username":"ada"}`,
		"/api/v4/groups":              `[]`,
		"/api/v4/projects":            `[{"path":"shop","path_with_namespace":"ada/tools/shop","http_url_to_repo":"AT/ada/tools/shop.git","namespace":{"path":"tools"}}]`,
		"POST /api/v4/projects":       `{"path_with_namespace":"ada/shop","http_url_to_repo":"AT/ada/shop.git"}`,
		"/git/api/v1/user":            `{"id":7,"login":"ada"}`,
		"/git/api/v1/user/orgs":       `[]`,
		"/git/api/v1/repos/search":    `{"data":[{"name":"shop","full_name":"ada/shop","clone_url":"AT/git/ada/shop.git","owner":{"login":"ada"}}]}`,
		"POST /git/api/v1/user/repos": `{"full_name":"ada/shop","clone_url":"AT/git/ada/shop.git"}`,
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		said, ok := answers[r.Method+" "+r.URL.Path]
		if !ok {
			said, ok = answers[r.URL.Path]
		}
		if !ok {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(strings.ReplaceAll(said, "AT", at)))
	}))
	t.Cleanup(srv.Close)

	for _, c := range []struct {
		kind         Kind
		folder       string
		listed, made string
	}{
		{KindGitea, "", "/ada/shop.git", "/ada/shop.git"},
		{KindGitea, "/git", "/git/ada/shop.git", "/git/ada/shop.git"},
		{KindGitLab, "", "/ada/tools/shop.git", "/ada/shop.git"},
	} {
		for _, at = range []string{named, srv.URL, strings.ToUpper(srv.URL)} {
			name := string(c.kind) + c.folder + " that names " + at
			host, err := For(c.kind, srv.URL+c.folder+"/")
			if err != nil {
				t.Fatal(err)
			}
			list, err := host.Discover(t.Context(), "x")
			if err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			var listed []string
			for _, o := range list.Orgs {
				for _, r := range o.Repos {
					listed = append(listed, r.CloneURL)
				}
			}
			if len(listed) != 1 || !strings.EqualFold(listed[0], srv.URL+c.listed) {
				t.Errorf("%s: in the list %q, want %s", name, listed, srv.URL+c.listed)
			}
			made, err := Create(t.Context(), c.kind, srv.URL+c.folder+"/", "x", "shop", true)
			if err != nil || !strings.EqualFold(made.CloneURL, srv.URL+c.made) {
				t.Errorf("%s: the new one is at %q, %v, want %s", name, made.CloneURL, err, srv.URL+c.made)
			}
		}
	}
}

// A token goes to the API of its own server: github.com, one that a company runs itself, or
// one that GitHub runs for a company.
func TestWhereAGitHubAnswers(t *testing.T) {
	needs(t, KindGitHub)
	for address, api := range map[string]string{
		"https://github.com":             "https://api.github.com",
		"https://www.github.com/ada/":    "https://api.github.com",
		"https://github.example.com":     "https://github.example.com/api/v3",
		"https://github.example.com/ada": "https://github.example.com/api/v3",
		"https://example.ghe.com/":       "https://api.example.ghe.com",
		"https://ghe.com.example.com":    "https://ghe.com.example.com/api/v3",
		"github.example.com":             "",
	} {
		if got := API(KindGitHub, address); got != api {
			t.Errorf("%s answers at %q, want %q", address, got, api)
		}
	}
}
