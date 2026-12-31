package board

import (
	"fmt"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/agenity-org/agenity/internal/board/boardtest"
	"github.com/agenity-org/agenity/internal/runtime"
	"github.com/agenity-org/agenity/internal/runtime/giteatest"
)

// At the built-in Git server the pages, the log and the rounds read a project with its own login, so an
// address opens nothing but what it names. What a person does, and what a round says, goes with one of
// Agenity itself: so it is not the word of an agent. That is for this project too, so nothing of what is
// written with it, often in the words of an agent, reaches another one.
func TestTheBuiltInGitIsReadAsTheProject(t *testing.T) {
	h, accounts := boardtest.New(t, "gitea"), giteatest.Open("", "ada", "made-up")
	accounts.Make("ada/app", true)
	accounts.Make("ada/bank", true)
	var mu sync.Mutex
	asked := map[string]bool{}
	srv := giteatest.Serve(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, word, _ := r.BasicAuth()
		if !strings.HasPrefix(r.URL.Path, "/api/v1/repos/ada/app/") || strings.Contains(r.URL.Path, "/collaborators") {
			accounts.ServeHTTP(w, r)
			return
		}
		does := "writes"
		if r.Method == http.MethodGet {
			does = "reads"
		}
		if user == "" && does == "reads" { // that is tried last, for a repository that is open to all
			w.WriteHeader(http.StatusNotFound)
			return
		}
		mu.Lock()
		asked[fmt.Sprintf("%s as %s, who may %q here and %q in the bank", does, user, accounts.May(user, word, "ada/app"), accounts.May(user, word, "ada/bank"))] = true
		mu.Unlock()
		r.Header.Set("Authorization", "token "+h.Token)
		h.ServeHTTP(w, r)
	}))
	defer srv.Close()
	h.URL = srv.URL
	state := connected(t, runtime.GitProvider{Kind: runtime.GitProviderGitea, RepoURL: srv.URL, User: "ann", Token: "made-up"}) // of a person, who may be in several projects
	writeFile(t, filepath.Join(state, "embedded-gitea", "credentials.json"), fmt.Sprintf(`{"clone_url_base":%q,"admin_user":"ada","admin_pass":"made-up"}`, srv.URL), 0o600)
	who := func(want ...string) {
		t.Helper()
		mu.Lock()
		defer mu.Unlock()
		for one := range asked {
			if !slices.Contains(want, one) {
				t.Errorf("it %s", one)
			}
		}
		for _, one := range want {
			if !asked[one] {
				t.Errorf("nobody %s", one)
			}
		}
		clear(asked)
	}

	// While the server does not make the login of Agenity, a person reads the project, and nothing is
	// written there with another one.
	accounts.Refuse(func(_, path string) bool { return strings.HasSuffix(path, "/collaborators/agenity-itself-app") })
	b, err := Open(state, h.Repo())
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := b.List(t.Context(), ""); err != nil {
		t.Errorf("without a login of Agenity itself nobody reads: %v", err)
	}
	for _, err := range []error{b.Remark(t.Context(), 1, "a"), b.Free(t.Context(), 1, true), b.Merge(t.Context(), 1, "a"), Rounds{state}.Say(t.Context(), h.Repo(), "a", "success", "a")} {
		refused(t, err, http.StatusUnprocessableEntity, "The built-in Git server gives no login for ada/app now.")
	}
	who(`reads as agenity-app, who may "write" here and "" in the bank`)

	accounts.Refuse(nil)
	if b, err = Open(state, h.Repo()); err != nil {
		t.Fatal(err)
	}
	walk(t, b, "ada")
	who(`reads as agenity-app, who may "write" here and "" in the bank`, `writes as agenity-itself-app, who may "admin" here and "" in the bank`)
	if b, err = OpenForAgent(state, h.Repo()); err != nil {
		t.Fatal(err)
	}
	walk(t, b, "ada")
	who(`reads as agenity-app, who may "write" here and "" in the bank`, `writes as agenity-app, who may "write" here and "" in the bank`)

	// A project that the server does not have any more has no login. The page says so, and nothing is
	// asked in another way.
	for what, open := range map[string]func(state, address string) (*Board, error){"a person": Open, "an agent": OpenForAgent} {
		b, err := open(state, srv.URL+"/ada/former")
		if err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		if b.Server == "" {
			t.Errorf("%s does not read which server it is", what)
		}
		_, _, err = b.List(t.Context(), "")
		refused(t, err, http.StatusUnprocessableEntity, "The built-in Git server has no project ada/former any more.")
		_, _, err = b.Keep(t.Context(), "docs/a.md", []byte("a"), "keep")
		refused(t, err, http.StatusUnprocessableEntity, "The built-in Git server has no project ada/former any more.")
		for _, err := range []error{b.Merge(t.Context(), 1, "a"), b.Free(t.Context(), 1, true), b.Remark(t.Context(), 1, "a"), Rounds{state}.Say(t.Context(), srv.URL+"/ada/former", "a", "success", "a")} {
			refused(t, err, http.StatusUnprocessableEntity, "The built-in Git server has no project ada/former any more.")
		}
	}
	who()
	b, err = Open(state, srv.URL+"/ada/another") // it has no login yet
	if err != nil {
		t.Fatal(err)
	}
	srv.Close()
	_, _, err = b.Keep(t.Context(), "docs/a.md", []byte("a"), "keep")
	refused(t, err, http.StatusBadGateway, "")
}
