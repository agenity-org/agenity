package e2e

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/agenity-org/agenity/internal/board/boardtest"
	"github.com/agenity-org/agenity/internal/ledger"
)

// shop is a project in the installed program: a lead, one who builds and one who looks, and a Git
// server with their tickets.
type shop struct {
	*house
	git *boardtest.Host
	own map[string]string // the credential of each agent, as its programs have it
	ago atomic.Int64      // how far the clock of the Git server is behind
}

func newShop(t *testing.T) *shop {
	t.Helper()
	s := &shop{house: newHouse(t, "state"), git: boardtest.New(t, "gitea"), own: map[string]string{}}
	s.git.Clock = func() time.Time { return time.Now().Add(-time.Duration(s.ago.Load())) }
	s.opens()
	s.does(http.MethodPost, "/git-providers", fmt.Sprintf(`{"kind":"gitea","repo_url":%q,"token":%q}`, s.git.URL, s.git.Token), nil)
	for _, name := range []string{"lead", "ann", "eyes"} {
		s.starting(name)
	}
	return s
}

func (s *shop) opens() {
	s.t.Helper()
	s.startedDaemon = startDaemon(s.t, s.bin, s.state, []string{"HOME=" + s.home}, "--no-shepherd")
	s.serves(s.http, "/healthz")
	token, err := os.ReadFile(filepath.Join(s.state, "auth.printed"))
	if err != nil {
		s.t.Fatal(err)
	}
	s.token = string(token)
}

// starting starts an agent of the project in a clone of its own.
func (s *shop) starting(name string) {
	s.t.Helper()
	folder := filepath.Join(s.home, "work", name)
	for _, args := range [][]string{{"init", "-q", folder}, {"-C", folder, "remote", "add", "origin", s.git.Repo() + ".git"}} {
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			s.t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	s.does(http.MethodPost, "/sessions", fmt.Sprintf(`{"name":%q,"agent":"sovereign-shell","team":"shop","role":%q,"cwd":%q}`, name, map[bool]string{true: "orchestrator", false: "worker"}[name == "lead"], folder), nil)
	s.shows(name)
}

// shows lets the shell of an agent write down the credential that it has.
func (s *shop) shows(name string) {
	s.t.Helper()
	conn, _, err := websocket.DefaultDialer.Dial("ws://"+s.http+"/api/v1/sessions/"+name+"/attach?token="+s.token, nil)
	if err != nil {
		s.t.Fatalf("the terminal of %s: %v\n%s", name, err, s.output())
	}
	defer func() { _ = conn.Close() }()
	file := filepath.Join(s.home, "credential-of-"+name)
	if err := conn.WriteMessage(websocket.BinaryMessage, []byte("printf '%s\\n' \"$CHEPHERD_TOKEN\" > "+file+"\r")); err != nil {
		s.t.Fatal(err)
	}
	for limit := time.Now().Add(20 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		b, _ := os.ReadFile(file)
		if own, whole := strings.CutSuffix(string(b), "\n"); whole {
			s.own[name] = own
			return
		}
		if time.Now().After(limit) {
			s.t.Fatalf("%s has no credential\n%s", name, s.output())
		}
	}
}

// does what the page does.
func (s *shop) does(method, path, body string, into any) {
	s.t.Helper()
	req, err := http.NewRequest(method, "http://"+s.http+"/api/v1"+path, strings.NewReader(body))
	if err != nil {
		s.t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+s.token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		s.t.Fatal(err)
	}
	defer resp.Body.Close()
	var answer json.RawMessage
	err = json.NewDecoder(resp.Body).Decode(&answer)
	if err == nil && into != nil {
		err = json.Unmarshal(answer, into)
	}
	if err != nil || resp.StatusCode >= 300 {
		s.t.Fatalf("%s %s: %d %s %v\n%s", method, path, resp.StatusCode, answer, err, s.output())
	}
}

// calls is a call of an agent. It gives the words of the answer, and whether it was done.
func (s *shop) calls(agent, tool string, args map[string]any) (words string, done bool) {
	s.t.Helper()
	person := s.token
	s.token = s.own[agent]
	defer func() { s.token = person }()
	_, answer := s.post(s.mcp+"/mcp", agent, map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": map[string]any{"name": tool, "arguments": args}})
	var is struct {
		Error  any
		Result struct {
			IsError bool
			Content []struct{ Text string }
		}
	}
	if err := json.Unmarshal([]byte(answer), &is); err != nil || is.Error != nil || len(is.Result.Content) == 0 {
		s.t.Fatalf("%s calls %s: %v %s", agent, tool, err, answer)
	}
	return is.Result.Content[0].Text, !is.Result.IsError
}

// stands is where a ticket stands on the board, and what is proven of all points.
func (s *shop) stands(number int) (column string, proven int) {
	s.t.Helper()
	var table struct {
		Columns []struct {
			ID     string
			Points int
		}
		Cards []struct {
			Number int
			Column string
		}
	}
	s.does(http.MethodGet, "/kanban?all=1&repo="+s.git.Repo(), "", &table)
	for _, c := range table.Columns {
		if c.ID == ledger.Proven {
			proven = c.Points
		}
	}
	for _, c := range table.Cards {
		if c.Number == number {
			column = c.Column
		}
	}
	return column, proven
}

func (s *shop) comes(number int, column string, proven int) {
	s.t.Helper()
	for limit := time.Now().Add(20 * time.Second); ; time.Sleep(100 * time.Millisecond) {
		at, points := s.stands(number)
		if at == column && points == proven {
			return
		}
		if time.Now().After(limit) {
			s.t.Fatalf("ticket #%d stands under %q with %d points proven, and not under %q with %d\n%s", number, at, points, column, proven, s.output())
		}
	}
}

const aDot = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg=="

// In the installed program whoever built a ticket gets it under Proven by no way: not with a tool, not
// with a label at the Git server, and not by closing it there. Another one does, with what they saw,
// and the person can take it back.
func TestWhoeverBuiltATicketCannotProveIt(t *testing.T) {
	s := newShop(t)
	words, done := s.calls("lead", "agenity.write_ticket", map[string]any{"title": "Order bread", "text": "A guest orders a bread.", "proven_when": "a guest orders a bread on a phone", "type": "story", "points": 8})
	if !done {
		t.Fatal(words)
	}
	s.comes(1, ledger.Ready, 0)
	for _, step := range []struct {
		who  string
		what map[string]any
	}{{"lead", map[string]any{"number": 1, "agent": "ann"}}, {"ann", map[string]any{"number": 1, "column": "in-progress"}}, {"ann", map[string]any{"number": 1, "column": "uat"}}} {
		if words, done = s.calls(step.who, "agenity.write_ticket", step.what); !done {
			t.Fatal(words)
		}
	}
	s.comes(1, ledger.Unproven, 0)

	const saw = "I opened the shop on a phone 390 wide, chose the rye bread and 07:30, and the bakery had the order at once."
	for way, call := range map[string]map[string]any{
		"agenity.prove":                      {"number": 1, "passed": true, "seen": saw, "output": "order 1: rye, 07:30"},
		"agenity.write_ticket":               {"number": 1, "column": "completed"},
		"agenity.write_ticket and closes it": {"number": 1, "closed": true},
	} {
		tool, _, _ := strings.Cut(way, " ")
		if words, done := s.calls("ann", tool, call); done {
			t.Errorf("whoever built it proves it with %s: %s", way, words)
		}
	}
	s.git.Edit(1, func(i *boardtest.Issue) { i.Labels = append(slices.Clone(i.Labels), "status/completed") })
	s.does(http.MethodGet, "/teams/shop/tickets/1", "", nil) // it is read again
	s.comes(1, ledger.Unproven, 0)
	s.git.Edit(1, func(i *boardtest.Issue) { i.Closed = true })
	s.does(http.MethodGet, "/teams/shop/tickets/1", "", nil)
	s.comes(1, ledger.Unproven, 0)

	if words, done = s.calls("lead", "agenity.prove", map[string]any{"number": 1, "by": "ann"}); done {
		t.Errorf("whoever built it is asked to prove it: %s", words)
	}
	if words, done = s.calls("lead", "agenity.prove", map[string]any{"number": 1, "by": "eyes"}); !done {
		t.Fatalf("nobody else can be asked: %s", words)
	}
	picture := filepath.Join(s.home, "work", "eyes", "order.png")
	raw, err := base64.StdEncoding.DecodeString(aDot)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(picture, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	if words, done = s.calls("eyes", "agenity.prove", map[string]any{"number": 1, "passed": true, "seen": saw, "picture": picture}); !done {
		t.Fatalf("somebody else cannot prove it: %s", words)
	}
	s.comes(1, ledger.Proven, 8)
	var sheet struct {
		Proofs []struct {
			ID, Words, Shown string
			Passed           bool
			By               ledger.By
		}
		Hands []struct {
			Agent string
			Built bool
		}
	}
	s.does(http.MethodGet, "/teams/shop/tickets/1", "", &sheet)
	if p := sheet.Proofs; len(p) != 1 || !p[0].Passed || p[0].By.Agent != "eyes" || p[0].Words != saw || p[0].Shown != ledger.Picture {
		t.Errorf("the sheet has the proofs %+v", p)
	}
	if h := sheet.Hands; len(h) == 0 || h[0].Agent != "ann" || !h[0].Built {
		t.Errorf("the sheet says that these worked on it: %+v", h)
	}

	// The person says that it does not work, and whoever built it gets their words.
	var put struct{ Column, Told string }
	s.does(http.MethodPost, "/kanban/move", fmt.Sprintf(`{"repo":%q,"number":1,"to":"work","said":"On my phone the button is under the clock."}`, s.git.Repo()), &put)
	if put.Column != ledger.InWork || put.Told != "ann" {
		t.Errorf("the person says that it does not work: %+v", put)
	}
	s.comes(1, ledger.InWork, 0)
	// After a new start it says the same.
	s.stop()
	s.opens()
	s.comes(1, ledger.InWork, 0)
}
