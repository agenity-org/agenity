package cmd

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/cgi"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/agenity-org/agenity/deploy"
	"github.com/agenity-org/agenity/internal/board"
	"github.com/agenity-org/agenity/internal/board/boardtest"
	"github.com/agenity-org/agenity/internal/delivery"
	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/persistence/sqlite"
	"github.com/agenity-org/agenity/internal/runtime"
	"github.com/agenity-org/agenity/internal/runtimehttp"
	"github.com/agenity-org/agenity/internal/safety"
	"github.com/agenity-org/agenity/internal/safety/standin"
)

// An agent pushes to a private repository at a Gitea, and hears what came out. All of it is real but
// the Git server's tickets and mise: the runtime, the agent's process, git over http, the box.
func TestAnAgentPushesAndHearsOfItsRound(t *testing.T) {
	h := boardtest.New(t, "gitea")
	root := t.TempDir()
	git := func(dir string, args ...string) string {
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
	defer both.Close()
	h.URL = both.URL
	ticket := h.Add(boardtest.Issue{Title: "A greeting"})

	// The daemon, and an agent in its clone.
	t.Setenv("CHEPHERD_FORCE_BAREEXEC", "1")
	t.Setenv("HOME", t.TempDir())
	mise := filepath.Join(t.TempDir(), "mise")
	t.Setenv("CHEPHERD_MISE", mise)
	if err := os.WriteFile(mise, []byte("#!/bin/sh\n[ $1 = install ] || exec sh tasks/$2\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	state := t.TempDir()
	rt, err := runtime.New(state)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(rt.Close)
	if err := runtime.SaveGitProviders(state, []*runtime.GitProvider{{ID: "1", Kind: "gitea", RepoURL: h.URL, User: "ada", Token: h.Token}}); err != nil {
		t.Fatal(err)
	}
	clone := filepath.Join(t.TempDir(), "app")
	git(root, "clone", "-q", h.Repo()+".git", clone)
	push := func(branch, message string, files map[string]string) string {
		t.Helper()
		git(clone, "checkout", "-q", "-B", branch)
		for name, text := range files {
			at := filepath.Join(clone, name)
			if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(at, []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
			git(clone, "add", name)
		}
		git(clone, "commit", "-q", "-m", message)
		git(clone, "push", "-q", "origin", branch)
		return git(clone, "rev-parse", "HEAD")
	}
	push("main", "begin", map[string]string{
		delivery.CommandsFile: "[tasks.setup]\nrun = \"sh tasks/setup\"\n[tasks.check]\nrun = \"sh tasks/check\"\n",
		"tasks/setup":         "true\n", "tasks/check": "env\ngrep -q '^say Hello$' main.go || { echo 'main.go:1:1: it does not say Hello'; exit 1; }\n", "main.go": "say Hello\n",
	})
	if _, _, err := rt.Spawn(runtime.SpawnSpec{Name: "ben", AgentSlug: "sovereign-shell", Team: "shop", Cwd: clone, ByPerson: true}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rt.Stop("ben") })

	clusters, err := openBuildings(t.Context(), state, "", "https://agenity.example.org", "", "", deploy.Images{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(clusters.Host().Close)
	var mu sync.Mutex
	var told []string
	// The programs that look for what is not safe are stand-ins, and nothing is known of libraries.
	if err := os.Mkdir(filepath.Join(state, "safety"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(standin.Programs(t, safety.VersionOf), filepath.Join(state, "safety", "programs")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CHEPHERD_SAFE_DATA", "http://127.0.0.1:1")
	store, err := sqlite.NewStore(t.Context(), filepath.Join(state, "persistence.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	log := ledger.Open(store.Ledger())
	rt.KeepLog(log)
	rounds := openRounds(rt, func(agent, text string) error {
		mu.Lock()
		defer mu.Unlock()
		told = append(told, agent+": "+text)
		return nil
	}, clusters.Buildings, state, h.URL)
	if rounds == nil {
		t.Fatal("no rounds")
	}
	rounds.Look = 100 * time.Millisecond
	ctx, cancel := context.WithCancel(t.Context())
	over := make(chan struct{})
	go func() { rounds.Run(ctx); close(over) }()
	t.Cleanup(func() { cancel(); <-over })
	hears := func(commit string) string {
		t.Helper()
		for end := time.Now().Add(90 * time.Second); time.Now().Before(end); {
			mu.Lock()
			at := slices.IndexFunc(told, func(s string) bool { return strings.Contains(s, commit[:8]) })
			if at >= 0 {
				defer mu.Unlock()
				return told[at]
			}
			mu.Unlock()
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatalf("nobody hears of %s: %+v", commit, rounds.Show(""))
		return ""
	}
	for range 100 { // the first look, which only notes what is there
		if rounds.MayClose(ctx, h.Repo(), ticket.Number); len(rt.ReposInWork()) == 1 {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if got := rt.ReposInWork(); !slices.Equal(got, []string{h.Repo()}) {
		t.Fatalf("agents work in %q", got)
	}

	// A cluster that a person has asked for can be chosen from its first call on.
	one, _, err := clusters.Add("Cellar", clusters.To)
	if err != nil {
		t.Fatal(err)
	}
	if err := rounds.Set(delivery.Settings{At: one.ID}); err == nil || err.Error() != "The cluster Cellar has not called yet." {
		t.Errorf("a cluster that has not called: %v", err)
	}

	// What the agent begins and uses goes into the log at its ticket, as the board and the runtime write it there.
	notes := func(kind ledger.Kind, data ledger.Data) {
		t.Helper()
		if err := log.Append(ctx, ledger.Event{ID: ledger.NewID(), At: time.Now(), Project: runtime.RepoAddress(h.Repo()), Ticket: 1, By: rt.By("ben"), Kind: kind, From: ledger.Own, Data: data}); err != nil {
			t.Fatal(err)
		}
	}
	uses := func(tokens int64) {
		t.Helper()
		notes(ledger.TokensUsed, ledger.Data{Activity: ledger.Build, Calls: 1, In: tokens})
	}
	notes(ledger.WorkStarted, ledger.Data{})
	uses(600)
	bad := push("feat/greet", "another word (#1)", map[string]string{"main.go": "say Bye\n"})
	if got := hears(bad); !strings.HasPrefix(got, "ben: The round of your push is red.") || !strings.Contains(got, `"first_error":"main.go:1:1: it does not say Hello"`) || !strings.Contains(got, `"ticket":1`) {
		t.Errorf("it hears %s", got)
	}
	if got := rounds.MayClose(ctx, h.Repo(), ticket.Number); !strings.Contains(got, "is red at check") {
		t.Errorf("its ticket: %q", got)
	}
	uses(300)
	worse := push("feat/greet", "a third word (#1)", map[string]string{"main.go": "say Hallo\n"})
	if got := hears(worse); !strings.HasPrefix(got, "ben: The round of your push is red.") {
		t.Errorf("it hears %s", got)
	}
	uses(100)
	good := push("feat/greet", "the right word (#1)", map[string]string{"main.go": "say Hello\n", "more": "x\n"})
	if got := hears(good); !strings.HasPrefix(got, "ben: The round of your push is green") {
		t.Errorf("it hears %s", got)
	}
	if got := rounds.MayClose(ctx, h.Repo(), ticket.Number); got != "" {
		t.Errorf("its ticket: %q", got)
	}

	// Red twice, then green: the number of the project, its sprint and the ticket say the same (docs/adr/0081).
	uses(1000)
	scribe := board.NewScribe(state, log, rt.Holding)
	if err := scribe.Read(ctx, h.Repo()); err != nil {
		t.Fatal(err)
	}
	pages := runtimehttp.New(rt)
	pages.Scribe, pages.Rounds, pages.ChannelStore = scribe, rounds, store.Channels()
	page := httptest.NewServer(pages.Handler())
	defer page.Close()
	shows := func(path string, in any) {
		t.Helper()
		r, err := http.Get(page.URL + "/api/v1/" + path)
		if err != nil {
			t.Fatal(err)
		}
		defer r.Body.Close()
		if err := json.NewDecoder(r.Body).Decode(in); err != nil || r.StatusCode != http.StatusOK {
			t.Fatalf("%s: %s %v", path, r.Status, err)
		}
	}
	type number struct {
		ledger.Once
		Last []ledger.Stretch
		List []ledger.Anew
	}
	var project struct{ Projects []struct{ Once number } }
	shows("progress?project=shop", &project)
	var its struct{ Again ledger.Anew }
	shows("teams/shop/tickets/1", &its)
	want := ledger.Once{First: 1600, Again: 400}
	if len(project.Projects) != 1 || project.Projects[0].Once.Once != want {
		t.Errorf("the number of the project is made of %+v", project)
	} else if once := project.Projects[0].Once; len(once.Last) == 0 || once.Last[len(once.Last)-1].Once != want || len(once.List) != 1 || once.List[0].Ticket != 1 || once.List[0].Cost() != 400 {
		t.Errorf("its sprint and its list: %+v", once)
	} else if share, _ := once.Share(); share != 80 {
		t.Errorf("of 100 tokens %d were not used twice", share)
	}
	if its.Again.Times != 3 || its.Again.Tokens != 400 {
		t.Errorf("the ticket: %+v", its.Again)
	}

	changes := strings.Join(h.Changes(), "\n")
	for _, want := range []string{"POST /statuses/" + bad + ` {"context":"Agenity: check"`, `"state":"failure"`, "POST /statuses/" + good, `"state":"success"`} {
		if !strings.Contains(changes, want) {
			t.Errorf("%s was not said at the Git server:\n%s", want, changes)
		}
	}
	// What was measured of a commit stands in the log of the project, and a push with a secret does not get in.
	unsafe := push("feat/key", "a key (#1)", map[string]string{"src/key.ts": "const key = '" + standin.Secret(1) + "';\n"})
	if got := hears(unsafe); !strings.Contains(got, `"step":"safe"`) || !strings.Contains(got, "src/key.ts:1: A secret stands here (github-pat).") {
		t.Errorf("it hears %s", got)
	}
	events, err := log.Read(ctx, h.Repo(), time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(events, func(e ledger.Event) bool {
		return e.Kind == ledger.Measured && e.Data.Measure.Commit == unsafe && e.Data.Measure.Name == ledger.Secrets && e.Data.Measure.Value == 1 && e.From == ledger.Own
	}) {
		t.Errorf("the log has no measurement: %+v", events)
	}
	if is := h.See(ticket.Number); len(is.Comments) != 4 || !strings.Contains(is.Comments[0], "red at check") {
		t.Errorf("at the ticket: %q", is.Comments)
	}
	for _, one := range rounds.Show(h.Repo()).Rounds {
		if text, err := os.ReadFile(rounds.LogFile(one.ID)); err != nil || strings.Contains(string(text), h.Token) || strings.Contains(string(text), "CHEPHERD_") {
			t.Errorf("the log of %s, %v:\n%s", one.ID, err, text)
		}
	}
}
