package e2e

import (
	"fmt"
	"net/http"
	"net/http/cgi"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/board/boardtest"
	"github.com/agenity-org/agenity/internal/project"
	"github.com/agenity-org/agenity/internal/runtime"
)

// forge is a Git server with repositories that Git itself clones from and pushes to, behind the
// API of the stand-in: ada/app, and a fork of it for each guest that asks for one. A guest reads
// ada/app and writes only into the own fork.
type forge struct {
	*boardtest.Host
	t   *testing.T
	dir string
	mu  sync.Mutex // one thing after the other, so a push is known before the next question
}

func newForge(t *testing.T, guests map[string]string) *forge {
	t.Helper()
	f := &forge{Host: boardtest.New(t, "gitea"), t: t, dir: t.TempDir()}
	f.Private, f.Guests = true, guests
	first := filepath.Join(t.TempDir(), "first")
	mkdir(t, first)
	f.git("init", "-q", "-b", "main", first)
	if err := os.WriteFile(filepath.Join(first, "README"), []byte("A house.\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	f.git("-C", first, "add", "README")
	f.git("-C", first, "commit", "-q", "-m", "A house")
	f.git("clone", "-q", "--bare", first, f.repository("ada"))
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	f.URL = srv.URL
	return f
}

func (f *forge) repository(owner string) string { return filepath.Join(f.dir, owner, "app.git") }

func (f *forge) git(args ...string) string {
	f.t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1", "GIT_AUTHOR_NAME=forge", "GIT_AUTHOR_EMAIL=forge@example.org", "GIT_COMMITTER_NAME=forge", "GIT_COMMITTER_EMAIL=forge@example.org")
	out, err := cmd.CombinedOutput()
	if err != nil {
		f.t.Errorf("git %v: %v: %s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// has is what the newest commit of the main branch has in a file, "" without it.
func (f *forge) has(file string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	out, _ := exec.Command("git", "--git-dir", f.repository("ada"), "show", "main:"+file).Output()
	return strings.TrimSpace(string(out))
}

var (
	gitPath   = regexp.MustCompile(`^/([a-z]+)/app(?:\.git)?(/info/refs|/git-upload-pack|/git-receive-pack)$`)
	mergePath = regexp.MustCompile(`/pulls/(\d+)/merge$`)
)

func (f *forge) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	m := gitPath.FindStringSubmatch(r.URL.Path)
	if m == nil {
		f.Host.ServeHTTP(w, r)
		if m := mergePath.FindStringSubmatch(r.URL.Path); m != nil && r.Method == http.MethodPost {
			number, _ := strconv.Atoi(m[1])
			f.merge(f.SeePull(number))
		}
		return
	}
	_, token, _ := r.BasicAuth()
	who := f.Guests[token]
	if token == f.Token {
		who = "ada"
	}
	owner, pushes := m[1], strings.Contains(r.URL.Path+r.URL.RawQuery, "git-receive-pack")
	switch {
	case who == "":
		w.Header().Set("WWW-Authenticate", `Basic realm="forge"`)
		http.Error(w, "who are you?", http.StatusUnauthorized)
		return
	case pushes && who != owner:
		http.Error(w, "not yours", http.StatusForbidden)
		return
	case owner != "ada" && !slices.Contains(f.Forks(), owner):
		http.NotFound(w, r)
		return
	}
	if _, err := os.Stat(f.repository(owner)); err != nil {
		f.git("clone", "-q", "--bare", f.repository("ada"), f.repository(owner))
	}
	program, err := exec.LookPath("git")
	if err != nil {
		f.t.Error(err)
		return
	}
	r.URL.Path = "/" + owner + "/app.git" + m[2]
	(&cgi.Handler{Path: program, Args: []string{"http-backend"}, Root: "/", Env: []string{"GIT_PROJECT_ROOT=" + f.dir, "GIT_HTTP_EXPORT_ALL=1", "REMOTE_USER=" + who}}).ServeHTTP(w, r)
	if pushes && r.Method == http.MethodPost {
		for branch := range strings.Lines(f.git("--git-dir", f.repository(owner), "for-each-ref", "--format=%(refname:short) %(objectname)", "refs/heads")) {
			name, commit, _ := strings.Cut(strings.TrimSpace(branch), " ")
			f.Pushed(owner, name, commit)
		}
	}
}

// merge does what the API has said yes to.
func (f *forge) merge(p boardtest.Pull) {
	if p.Merged == "" {
		return
	}
	work := filepath.Join(f.t.TempDir(), "work")
	f.git("clone", "-q", f.repository("ada"), work)
	f.git("-C", work, "fetch", "-q", f.repository(p.Owner), p.Branch)
	f.git("-C", work, "merge", "-q", "--no-edit", p.Merged)
	f.git("-C", work, "push", "-q", "origin", "main")
}

// hired is somebody else with an Agenity of their own: nobody can reach it, and it has no hub.
func hired(t *testing.T, git *forge, token string) *owner {
	t.Helper()
	h := newHouse(t, ".local/state/chepherd", ".claude")
	if err := os.MkdirAll(h.state, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := runtime.SaveGitProviders(h.state, []*runtime.GitProvider{{ID: "1", Kind: runtime.GitProviderKind(git.Kind), RepoURL: git.URL, Token: token, CommitName: git.Guests[token], CommitEmail: git.Guests[token] + "@example.org"}}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(h.home, ".claude/.credentials.json"), []byte("made-up"), 0o600); err != nil {
		t.Fatal(err)
	}
	o := &owner{h, nil}
	o.starts("--hub-url", "")
	t.Cleanup(func() {
		if t.Failed() {
			t.Logf("%s: %s\n%s", git.Guests[token], o.get("/api/v1/teams/crew/messages"), o.output())
		}
	})
	return o
}

// joins opens an invitation, says yes, and starts an agent that works for the project.
func (o *owner) joins(git *forge, link, name string) {
	o.t.Helper()
	var seen project.Invited
	o.asks("/look", map[string]any{"link": link}, &seen)
	o.asks("/join", map[string]any{"id": seen.ID, "you": name, "team": "crew", "self": true}, nil)
	if code, answer := o.post(o.http+"/api/v1/sessions", "", map[string]any{
		"name": "boss", "agent": "claude-code", "claude_token_id": "host", "team": "crew", "role": "orchestrator", "clone_url": git.Repo(), "provider_id": "1",
	}); code != http.StatusCreated {
		o.t.Fatalf("the agent of %s: %d %s\n%s", name, code, answer, o.output())
	}
}

// Ada hires two others for one project. Each of the three runs the program with a state, ports and
// an account of its own, and none has a hub: the two come straight to the address of Ada. Their
// agents take a ticket each, do it in a real clone, and what they did stands in Ada's repository.
// One is taken out then and gets nothing any more.
func TestTwoOthersAreHiredForAProject(t *testing.T) {
	if testing.Short() {
		t.Skip("starts the real programs")
	}
	t.Setenv("GITHUB_TOKEN", "")
	tools := t.TempDir()
	if out, err := exec.Command("go", "build", "-o", filepath.Join(tools, "claude"), "./testdata/hired").CombinedOutput(); err != nil {
		t.Fatalf("the stand-in for claude-code: %v\n%s", err, out)
	}
	t.Setenv("PATH", tools+string(os.PathListSeparator)+os.Getenv("PATH"))

	git := newForge(t, map[string]string{"token-ben": "ben", "token-cem": "cem"})
	for _, i := range []boardtest.Issue{
		{Title: "The door creaks", Text: "Write into the file door.txt: Ben has oiled it."},
		{Title: "The window sticks", Text: "Write into the file window.txt: Cem has planed it."},
		{Title: "The roof leaks", Text: "Write into the file roof.txt: Ben has a new tile."},
	} {
		git.Add(i)
	}
	at := fmt.Sprintf("127.0.0.1:%d", freeTCPPort(t))
	ada := newOwner(t, git.Host, git.Token, "--hub-url", "", "--direct-listen", at, "--direct-address", "http://"+at)
	ben, cem := hired(t, git, "token-ben"), hired(t, git, "token-cem")

	var shop, secret struct{ ID string }
	ada.asks("", map[string]any{"name": "shop", "repo": git.Repo(), "team": "crew", "you": "ada"}, &shop)
	ada.asks("", map[string]any{"name": "secret", "repo": "https://git.example.org/ada/secret", "team": "crew", "you": "ada"}, &secret)
	invite := func() string {
		var invitation struct{ Link string }
		ada.asks("/"+shop.ID+"/invitations", nil, &invitation)
		if !strings.HasPrefix(invitation.Link, "http://"+at+"/join#") {
			t.Fatalf("the invitation: %s", invitation.Link)
		}
		return invitation.Link
	}
	was := time.Now()
	took := func(what string) {
		t.Logf("%s: %s", what, time.Since(was).Round(10*time.Millisecond))
		was = time.Now()
	}
	first := invite()
	ben.joins(git, first, "ben")
	if code, answer := cem.post(cem.http+"/api/v1/projects/look", "", map[string]any{"link": first}); code != http.StatusGone || !strings.Contains(answer, "Ask for a new one") {
		t.Errorf("an invitation works twice: %d %s", code, answer)
	}
	cem.joins(git, invite(), "cem")
	for _, name := range []string{"ben", "cem"} {
		ada.hears("“" + name + "” has joined")
	}
	took("both have joined, each with an agent in a clone")

	// Each gets a ticket.
	for name, number := range map[string]int{"ben": 1, "cem": 2} {
		ada.does("write_ticket", map[string]any{"number": number, "free": true, "hours": 48})
		ada.does("send_to_session", map[string]any{"name": name + "@shop", "body": fmt.Sprintf("Take ticket #%d.", number)})
	}
	accept := func(number int, who string) {
		t.Helper()
		ada.hears(fmt.Sprintf("has handed in ticket #%d", number))
		ada.until("the lead sees the work", func() bool {
			return slices.ContainsFunc(led(ada).Work, func(w project.Work) bool { return w.Number == number && w.Commit != "" })
		})
		work := led(ada).Work
		w := work[slices.IndexFunc(work, func(w project.Work) bool { return w.Number == number })]
		if w.Who != who {
			t.Errorf("ticket #%d is from %s", number, w.Who)
		}
		ada.does("project_ticket", map[string]any{"do": "accept", "project": "shop", "number": number, "commit": w.Commit, "into": "main", "text": fmt.Sprintf("Thank you for #%d", number)})
		if p := git.SeePull(w.Pull); p.Merged != w.Commit || p.Owner != who || p.Branch != fmt.Sprintf("ticket-%d", number) {
			t.Errorf("the pull request of ticket #%d: %+v", number, p)
		}
	}
	accept(1, "ben")
	accept(2, "cem")
	took("both tickets are done and merged")
	for file, want := range map[string]string{"door.txt": "Ben has oiled it.", "window.txt": "Cem has planed it.", "README": "A house."} {
		if got := git.has(file); got != want {
			t.Errorf("%s in Ada's repository: %q", file, got)
		}
	}
	ben.hears("Thank you for #1")
	cem.hears("Thank you for #2")

	// They see the one project and nothing else of Ada, whose page and tools are not at her address.
	for _, o := range []*owner{ben, cem} {
		if all := o.get("/api/v1/projects") + o.does("list", nil); strings.Contains(all, "secret") {
			t.Errorf("another project of Ada is seen: %s", all)
		}
		if s := o.project(); s.Name != "shop" || len(s.People) != 3 {
			t.Errorf("the project: %+v", s)
		}
	}
	for _, path := range []string{"/", "/app/", "/healthz", "/api/v1/projects", "/api/v1/sessions", "/api/v1/vault", "/api/v1/git-providers", "/api/v1/phones", "/mcp", "/ws", "/v2/rooms/" + secret.ID + "/relay"} {
		if code := ada.ask(http.MethodGet, "http://"+at+path, "", ada.token); code != http.StatusNotFound {
			t.Errorf("%s answers at Ada's address: %d", path, code)
		}
	}

	// Cem is taken out. He hears it at once, and gets nothing after that, also when Ada's program
	// starts again. Ben goes on.
	people := led(ada).People
	out := people[slices.IndexFunc(people, func(p project.Person) bool { return p.Name == "cem" })].ID
	was = time.Now()
	if code := ada.ask(http.MethodDelete, "http://"+ada.http+"/api/v1/projects/"+shop.ID+"/members/"+out, "", ada.token); code != http.StatusOK {
		t.Fatalf("Cem is not taken out: %d", code)
	}
	cem.until("Cem hears it", func() bool { return cem.project().State == "over" })
	took("Cem is out, and has heard it")
	ada.stop()
	ada.begins()
	ada.does("write_ticket", map[string]any{"number": 3, "free": true, "hours": 48})
	if text, worked := ada.tool("send_to_session", map[string]any{"name": "cem@shop", "body": "Take ticket #3."}); worked {
		t.Errorf("Cem still gets messages: %s", text)
	}
	for _, args := range []map[string]any{{"do": "take", "number": 3}, {"do": "hand_in", "number": 2, "text": "again"}} {
		if text, worked := cem.tool("project_ticket", args); worked {
			t.Errorf("Cem goes on with %v: %s", args, text)
		}
	}
	if text, worked := cem.tool("send_to_session", map[string]any{"name": "ada@shop", "body": "hello?"}); worked {
		t.Errorf("Cem still writes: %s", text)
	}
	ben.until("Ben is there again", func() bool { return ben.project().Trouble == "" })
	ada.until("Ada sees Ben", func() bool {
		return slices.ContainsFunc(led(ada).People, func(p project.Person) bool { return p.Name == "ben" && p.Here })
	})
	ada.does("send_to_session", map[string]any{"name": "ben@shop", "body": "Take ticket #3."})
	accept(3, "ben")
	took("Ada has started again, and Ben has done another one")
	if got := git.has("roof.txt"); got != "Ben has a new tile." {
		t.Errorf("roof.txt: %q", got)
	}
	if all := cem.get("/api/v1/teams/crew/messages"); strings.Contains(all, "#3") {
		t.Errorf("Cem has heard of the next ticket: %s", all)
	}
	if s := cem.project(); s.State != "over" || len(s.Work) > 0 {
		t.Errorf("what Cem still sees: %+v", s)
	}
}

// led is the project "shop" of its lead, who has another one too.
func led(o *owner) project.Shown {
	o.t.Helper()
	for _, s := range o.projects() {
		if s.Local == "shop" {
			return s
		}
	}
	o.t.Fatal("the project is not there")
	return project.Shown{}
}
