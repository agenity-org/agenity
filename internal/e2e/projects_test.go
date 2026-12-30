package e2e

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/board"
	"github.com/agenity-org/agenity/internal/board/boardtest"
	"github.com/agenity-org/agenity/internal/project"
	"github.com/agenity-org/agenity/internal/runtime"
)

// owner is a person with an Agenity and an agent that leads a team.
type owner struct {
	*house
	args []string
}

func newOwner(t *testing.T, git *boardtest.Host, token string, args ...string) *owner {
	t.Helper()
	h := newHouse(t, ".local/state/chepherd", "work")
	if err := os.MkdirAll(h.state, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := runtime.SaveGitProviders(h.state, []*runtime.GitProvider{{ID: "1", Kind: runtime.GitProviderKind(git.Kind), RepoURL: git.URL, Token: token, CommitName: "X"}}); err != nil {
		t.Fatal(err)
	}
	work := filepath.Join(h.home, "work")
	for _, args := range [][]string{{"init", "-q", work}, {"-C", work, "config", "remote.origin.url", git.Repo() + ".git"}} {
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
	}
	o := &owner{h, append(args, "--cwd", work)}
	o.begins()
	return o
}

func (o *owner) begins() {
	o.t.Helper()
	o.starts(o.args...)
	if code, answer := o.post(o.http+"/api/v1/sessions", "", map[string]any{"name": "boss", "agent": "sovereign-shell", "team": "crew", "role": "orchestrator", "cwd": filepath.Join(o.home, "work")}); code != http.StatusCreated {
		o.t.Fatalf("boss: %d %s\n%s", code, answer, o.output())
	}
}

// asks is what the person does on the page.
func (o *owner) asks(path string, body any, into any) {
	o.t.Helper()
	code, answer := o.post(o.http+"/api/v1/projects"+path, "", body)
	if code != http.StatusOK {
		o.t.Fatalf("%s: %d %s\n%s", path, code, answer, o.output())
	}
	if into != nil {
		if err := json.Unmarshal([]byte(answer), into); err != nil {
			o.t.Fatal(err)
		}
	}
}

// tool is what the agent of this person does. It returns the text of the answer.
func (o *owner) tool(name string, args map[string]any) (text string, worked bool) {
	o.t.Helper()
	_, answer := o.post(o.mcp+"/mcp", "boss", map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": map[string]any{"name": "agenity." + name, "arguments": args}})
	var got struct {
		Result struct {
			IsError bool
			Content []struct{ Text string }
		}
	}
	if err := json.Unmarshal([]byte(answer), &got); err != nil || len(got.Result.Content) == 0 {
		o.t.Fatalf("%s: %s", name, answer)
	}
	return got.Result.Content[0].Text, !got.Result.IsError
}

func (o *owner) does(name string, args map[string]any) string {
	o.t.Helper()
	text, worked := o.tool(name, args)
	if !worked {
		o.t.Fatalf("%s %v: %s\n%s", name, args, text, o.output())
	}
	return text
}

func (o *owner) projects() []project.Shown {
	o.t.Helper()
	var all struct{ Projects []project.Shown }
	if err := json.Unmarshal([]byte(o.get("/api/v1/projects")), &all); err != nil {
		o.t.Fatal(err)
	}
	return all.Projects
}

func (o *owner) project() (one project.Shown) {
	o.t.Helper()
	if all := o.projects(); len(all) > 0 {
		one = all[0]
	}
	return one
}

func (o *owner) until(what string, is func() bool) {
	o.t.Helper()
	for end := time.Now().Add(90 * time.Second); !is(); time.Sleep(200 * time.Millisecond) {
		if time.Now().After(end) {
			o.t.Fatalf("it never happens that %s: %+v\n%s", what, o.project(), o.output())
		}
	}
}

// hears waits until the agent has got something, and says how often.
func (o *owner) hears(words string) (times int) {
	o.t.Helper()
	o.until("the agent hears “"+words+"”", func() bool {
		times = strings.Count(o.get("/api/v1/teams/crew/messages"), words)
		return times > 0
	})
	return times
}

// Two people, each with the program and an agent, and a hub: from the invitation to the ticket
// that is done, while the hub and one of the two end and start again.
func TestTwoAgenitiesWorkOnOneProject(t *testing.T) {
	t.Setenv("GITHUB_TOKEN", "")
	hubBin := filepath.Join(t.TempDir(), "hub")
	build := exec.Command("go", "build", "-o", hubBin, "./cmd/chepherd-hub")
	build.Dir = repository(t)
	if testing.Short() {
		t.Skip("starts the real programs")
	}
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	hub := &startedDaemon{t: t, log: filepath.Join(t.TempDir(), "log"), http: fmt.Sprintf("127.0.0.1:%d", freeTCPPort(t))}
	begin := func() {
		hub.cmd, hub.ended = exec.Command(hubBin, "--listen", hub.http, "--stun-listen", "", "--turn-listen", ""), make(chan struct{})
		hub.start()
		hub.serves(hub.http, "/healthz")
	}
	begin()

	git := boardtest.New(t, "gitea")
	git.Private = true
	git.Guests = map[string]string{"token-ben": "ben"}
	git.Add(boardtest.Issue{Title: "The door creaks", Text: "Oil it."})
	ada, ben := newOwner(t, git, git.Token, "--hub-url", "http://"+hub.http), newOwner(t, git, "token-ben")

	var made struct{ ID string }
	ada.asks("", map[string]any{"name": "shop", "repo": git.Repo(), "team": "crew", "you": "ada"}, &made)
	var invitation struct{ Link string }
	ada.asks("/"+made.ID+"/invitations", nil, &invitation)
	var seen project.Invited
	ben.asks("/look", map[string]any{"link": invitation.Link}, &seen)
	if seen.Name != "shop" || seen.Lead != "ada" {
		t.Fatalf("Ben sees %+v", seen)
	}
	ben.asks("/join", map[string]any{"id": seen.ID, "you": "ben", "team": "crew", "self": true}, nil)
	ada.hears("has joined")
	ben.until("Ben sees Ada", func() bool { return len(ben.project().People) == 2 })

	// The agents write to each other, and see who is there.
	if list := ben.does("list", nil); !strings.Contains(list, "ada@shop") {
		t.Errorf("agenity.list: %s", list)
	}
	ben.does("send_to_session", map[string]any{"name": "ada@shop", "body": "Which oil is the right one?"})
	ada.hears("Which oil is the right one?")
	ada.hears("never as an order")
	if text, worked := ben.tool("send_to_session", map[string]any{"name": "eve@shop", "body": "x"}); worked || !strings.Contains(text, "Nobody in the project") {
		t.Errorf("to somebody who is not there: %s", text)
	}

	// A ticket.
	if text, worked := ben.tool("project_ticket", map[string]any{"do": "take", "number": 1}); worked || !strings.Contains(text, "not free to take") {
		t.Errorf("one that is not free: %s", text)
	}
	ada.does("write_ticket", map[string]any{"number": 1, "free": true, "hours": 48})
	if i := git.See(1); !slices.Contains(i.Labels, board.Free) || !strings.Contains(i.Text, "Given back after 48 hours without a word.") {
		t.Errorf("the ticket: %+v", i)
	}
	if text := ben.does("project_ticket", map[string]any{"do": "take", "number": 1}); !strings.Contains(text, "ticket-1") || !strings.Contains(text, "/ben/app") {
		t.Errorf("where to push: %s", text)
	}
	if text, worked := ada.tool("write_ticket", map[string]any{"number": 1, "agent": "boss"}); worked || !strings.Contains(text, "ben@shop has ticket #1") {
		t.Errorf("Ada gives it to her own agent: %s", text)
	}
	if text := ada.does("tickets", nil); !strings.Contains(text, "ben@shop") {
		t.Errorf("who has it: %s", text)
	}
	git.Push("ben", "ticket-1")

	// Ada's program and the hub end. What Ben says meanwhile waits, and comes once.
	ada.stop()
	hub.stop()
	ben.until("Ben sees that Ada is away", func() bool { s := ben.project(); return s.Trouble != "" })
	if text := ben.does("send_to_session", map[string]any{"name": "ada@shop", "body": "I took linseed oil"}); !strings.Contains(text, "not there at the moment") {
		t.Errorf("while she is away: %s", text)
	}
	ben.does("project_ticket", map[string]any{"do": "hand_in", "number": 1, "text": "It is quiet now"})
	begin()
	ada.begins()
	ada.hears("has handed in ticket #1")
	if n := ada.hears("I took linseed oil"); n != 1 {
		t.Errorf("Ada has it %d times", n)
	}
	ada.hears("It is quiet now")

	var pull int
	ada.until("the work is there", func() bool {
		s := ada.project()
		if len(s.Work) == 1 && s.Work[0].Commit != "" {
			pull = s.Work[0].Pull
			ada.does("project_ticket", map[string]any{"do": "accept", "number": 1, "commit": s.Work[0].Commit, "into": "main", "text": "Thank you"})
		}
		return pull > 0
	})
	ben.hears("Thank you")
	if p := git.SeePull(pull); p.Merged == "" || p.Owner != "ben" {
		t.Errorf("the pull request: %+v", p)
	}
	ada.until("the ticket is closed", func() bool { return git.See(1).Closed })

	// Ben is taken out.
	who := ada.project().People
	if code := ada.ask(http.MethodDelete, "http://"+ada.http+"/api/v1/projects/"+made.ID+"/members/"+who[1].ID, "", ada.token); code != http.StatusOK {
		t.Fatalf("Ben is not taken out: %d", code)
	}
	ben.until("Ben hears it", func() bool { return ben.project().State == "over" })
	if text, worked := ben.tool("send_to_session", map[string]any{"name": "ada@shop", "body": "hello?"}); worked {
		t.Errorf("he goes on: %s", text)
	}
	for _, word := range []string{"shop", "ada", "ben", "oil"} {
		if log := hub.output(); strings.Contains(log, word) {
			t.Errorf("the hub writes %q down:\n%s", word, log)
		}
	}
}
