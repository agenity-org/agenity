package cmd

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/cgi"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/deploy"
	"github.com/agenity-org/agenity/internal/board"
	"github.com/agenity-org/agenity/internal/board/boardtest"
	"github.com/agenity-org/agenity/internal/connectors"
	"github.com/agenity-org/agenity/internal/connectors/connectorstest"
	"github.com/agenity-org/agenity/internal/delivery"
	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/persistence/sqlite"
	"github.com/agenity-org/agenity/internal/runtime"
	"github.com/agenity-org/agenity/internal/runtimehttp"
	"github.com/agenity-org/agenity/internal/safety"
	"github.com/agenity-org/agenity/internal/safety/standin"
	"github.com/agenity-org/agenity/internal/vault"
)

// servesGit lets git itself answer for the repository of a stand-in, to its token and no other, and gives git as ada calls it.
func servesGit(t *testing.T, h *boardtest.Host) (root string, git func(dir string, args ...string) string) {
	t.Helper()
	root = t.TempDir()
	git = func(dir string, args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=ben", "-c", "user.email=ben@example.org", "-c", "commit.gpgsign=false", "-c", "credential.helper=",
			"-c", `credential.helper=!f() { echo username=ada; echo "password=` + h.Token + `"; }; f`}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1", "GIT_TERMINAL_PROMPT=0")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	git(root, "init", "-q", "--bare", "-b", "main", "ada/app.git")
	git(filepath.Join(root, "ada/app.git"), "config", "http.receivepack", "true")
	backend := &cgi.Handler{Path: filepath.Join(git(root, "--exec-path"), "git-http-backend"), Env: []string{"GIT_PROJECT_ROOT=" + root, "GIT_HTTP_EXPORT_ALL=1"}}
	both := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/ada/app.git/") {
			h.ServeHTTP(w, r)
			return
		}
		if _, password, _ := r.BasicAuth(); password != h.Token {
			w.Header().Set("WWW-Authenticate", `Basic realm="git"`)
			http.Error(w, "sign in", http.StatusUnauthorized)
			return
		}
		backend.ServeHTTP(w, r)
	}))
	t.Cleanup(both.Close)
	h.URL = both.URL
	return root, git
}

// A Git service that nobody here has heard of is a folder with a file and an adapter. A person adds it, connects their account
// and begins a project there. An agent pushes, what its round found stands at the commit, and its ticket goes the whole way
// to merged. Only the service is a stand-in, and mise: the API, git, the round and the program of the adapter are real.
func TestTheWholeWayAtAGitServiceOfAConnector(t *testing.T) {
	h := boardtest.New(t, "gitea")
	_, git := servesGit(t, h)
	t.Setenv("CHEPHERD_FORCE_BAREEXEC", "1")
	t.Setenv("HOME", t.TempDir())
	mise := filepath.Join(t.TempDir(), "mise")
	t.Setenv("CHEPHERD_MISE", mise)
	works := func(what string, err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("%s: %v", what, err)
		}
	}
	works("mise", os.WriteFile(mise, []byte("#!/bin/sh\n[ $1 = install ] || exec sh tasks/$2\n"), 0o755))
	connectorstest.Brings(t)
	connectors.Here.Boxes(connectorstest.Unboxed{Folder: t.TempDir()})
	t.Cleanup(func() { connectors.Here.Boxes(nil) })

	state := t.TempDir()
	rt, err := runtime.New(state)
	works("the runtime", err)
	t.Cleanup(rt.Close)
	store, err := sqlite.NewStore(t.Context(), filepath.Join(state, "persistence.db"))
	works("the store", err)
	t.Cleanup(func() { _ = store.Close() })
	log := ledger.Open(store.Ledger())
	rt.KeepLog(log)
	clusters, err := openBuildings(t.Context(), state, "", "https://agenity.example.org", "", "", deploy.Images{})
	works("the clusters", err)
	t.Cleanup(clusters.Host().Close)
	works("the folder of the programs", os.Mkdir(filepath.Join(state, "safety"), 0o700))
	works("the programs", os.Symlink(standin.Programs(t, safety.VersionOf), filepath.Join(state, "safety", "programs")))
	t.Setenv("CHEPHERD_SAFE_DATA", "http://127.0.0.1:1")
	told := make(chan string, 20)
	rounds := openRounds(rt, func(agent, text string) error { told <- agent + ": " + text; return nil }, clusters.Buildings, state, h.URL)
	if rounds == nil {
		t.Fatal("no rounds")
	}
	rounds.Look = 100 * time.Millisecond
	pages := runtimehttp.New(rt)
	pages.Vault, err = vault.Open(filepath.Join(state, "vault.json"))
	works("the vault", err)
	pages.Scribe, pages.Rounds, pages.ChannelStore = board.NewScribe(state, log, rt.Holding), rounds, store.Channels()
	page := httptest.NewServer(pages.Handler())
	t.Cleanup(page.Close)
	calls := func(method, path string, sent, into any) {
		t.Helper()
		body, _ := json.Marshal(sent)
		r, err := http.NewRequestWithContext(t.Context(), method, page.URL+"/api/v1/"+path, strings.NewReader(string(body)))
		works(path, err)
		is, err := http.DefaultClient.Do(r)
		works(path, err)
		defer is.Body.Close()
		var raw json.RawMessage
		err = json.NewDecoder(is.Body).Decode(&raw)
		if is.StatusCode >= 300 {
			t.Fatalf("%s %s: %s %s", method, path, is.Status, raw)
		}
		if into != nil && err == nil {
			err = json.Unmarshal(raw, into)
		}
		works(path, err)
	}

	// The folder, the yes, and the account with it.
	files, err := connectors.Template(connectors.Code)
	works("the example", err)
	folder := map[string][]byte{}
	for name, text := range files {
		folder["example/"+name] = text
	}
	var read struct{ Sum string }
	calls("POST", "connectors/read", map[string]any{"files": folder}, &read)
	calls("POST", "connectors", map[string]any{"sum": read.Sum, "accounts": map[string]any{"example-git.example-git": map[string]string{"address": h.URL, "key": h.Token}}}, nil)
	kept, err := runtime.LoadGitProviders(state)
	works("the accounts", err)
	if kept[0].Kind != "example-git" || kept[0].ID != "example-git:"+h.URL+"#ada" || kept[0].For == "" {
		t.Fatalf("its account: %d, %s of %q for %q", len(kept), kept[0].ID, kept[0].User, kept[0].For)
	}

	// A project begins there.
	account := "example-git:" + h.URL + "#ada"
	var made struct {
		Repo struct {
			CloneURL string `json:"clone_url"`
		}
	}
	calls("POST", "repositories", map[string]any{"account": account, "name": "app", "private": true}, &made)
	if strings.TrimSuffix(made.Repo.CloneURL, ".git") != h.Repo() {
		t.Fatalf("the new repository is %+v", made)
	}
	var seen json.RawMessage
	calls("GET", "discovery/repos?token-id="+url.QueryEscape(account), nil, &seen)
	if !strings.Contains(string(seen), "ada/app") {
		t.Errorf("the repositories there: %s", seen)
	}
	ticket := h.Add(boardtest.Issue{Title: "A greeting", Text: "Proven when: it says Hello", Labels: []string{"points/3", "status/in-progress"}})
	clone := filepath.Join(t.TempDir(), "app")
	works("the clone", rt.CloneSignedIn("", clone, h.Repo()+".git", kept[0]))
	push := func(branch, message string, files map[string]string) string {
		t.Helper()
		git(clone, "checkout", "-q", "-B", branch)
		for name, text := range files {
			at := filepath.Join(clone, name)
			works(name, os.MkdirAll(filepath.Dir(at), 0o755))
			works(name, os.WriteFile(at, []byte(text), 0o644))
			git(clone, "add", name)
		}
		git(clone, "commit", "-q", "-m", message)
		git(clone, "push", "-q", "origin", branch)
		commit := git(clone, "rev-parse", "HEAD")
		h.Pushed("ada", branch, commit)
		return commit
	}
	push("main", "begin", map[string]string{
		delivery.CommandsFile: "[tasks.setup]\nrun = \"sh tasks/setup\"\n[tasks.check]\nrun = \"sh tasks/check\"\n",
		"tasks/setup":         "true\n", "tasks/check": "grep -q '^say Hello$' main.go\n", "main.go": "say Hello\n",
	})
	_, _, err = rt.Spawn(runtime.SpawnSpec{Name: "ben", AgentSlug: "sovereign-shell", Team: "shop", Cwd: clone, ByPerson: true})
	works("the agent", err)
	t.Cleanup(func() { _ = rt.Stop("ben") })
	over := make(chan struct{})
	ctx := t.Context() // it ends before what is cleaned up
	go func() { rounds.Run(ctx); close(over) }()
	t.Cleanup(func() { <-over })
	for range 100 { // the first look, which only notes what is there
		if rounds.MayClose(ctx, h.Repo(), ticket.Number); len(rt.ReposInWork()) == 1 {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if got := rt.ReposInWork(); !slices.Equal(got, []string{h.Repo()}) {
		t.Fatalf("agents work in %q", got)
	}

	// Its push, the result of the checks at the commit, and its pull request.
	hears := func(commit, how string) {
		t.Helper()
		for end := time.After(2 * time.Minute); ; {
			select {
			case is := <-told:
				if strings.Contains(is, commit[:8]) {
					if !strings.HasPrefix(is, "ben: The round of your push is "+how) {
						t.Errorf("it hears %s", is)
					}
					return
				}
			case <-end:
				t.Fatalf("nobody hears of %s: %+v", commit, rounds.Show(""))
			}
		}
	}
	bad := push("ticket-1-greet", "another word (#1)", map[string]string{"main.go": "say Bye\n"})
	hears(bad, "red")
	good := push("ticket-1-greet", "the right word (#1)", map[string]string{"main.go": "say Hello\n", "more": "x\n"})
	hears(good, "green")
	changes := strings.Join(h.Changes(), "\n")
	for commit, state := range map[string]string{bad: "failure", good: "success"} {
		if want := "POST /statuses/" + commit + ` {"state": "` + state + `", "context": "Agenity: check"`; !strings.Contains(changes, want) {
			t.Errorf("%s was not said at the Git service:\n%s", want, changes)
		}
	}
	there, err := board.Open(state, h.Repo())
	works("the board", err)
	from, err := there.Fork(ctx)
	works("where it offers from", err)
	pull, err := there.Offer(ctx, from, "ticket-1-greet", "Say Hello", "Refs #1.")
	works("the pull request", err)
	if pull.Commit != good || !strings.HasPrefix(pull.URL, h.Repo()+"/pulls/") {
		t.Errorf("it is offered as %+v", pull)
	}
	works("the merge", there.Merge(ctx, pull.Number, pull.Commit))
	works("the board", pages.Scribe.Read(ctx, h.Repo()))
	var table board.Table
	calls("GET", "kanban?repo="+url.QueryEscape(h.Repo()), nil, &table)
	if len(table.Cards) != 1 || table.Cards[0].Column != ledger.Unproven {
		t.Errorf("the board after the merge: %+v", table.Cards)
	}
	calls("POST", "kanban/move", map[string]any{"repo": h.Repo(), "number": 1, "to": ledger.Proven}, nil)
	if is := h.See(1); !is.Closed {
		t.Errorf("its ticket there is %+v", is)
	}

	// Nothing of it lies where somebody could read the account.
	works("the folder of Agenity", filepath.WalkDir(filepath.Join(state, "rounds"), func(path string, d os.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() {
			if text, _ := os.ReadFile(path); strings.Contains(string(text), h.Token) {
				err = fmt.Errorf("%s has the account", path)
			}
		}
		return err
	}))
}
