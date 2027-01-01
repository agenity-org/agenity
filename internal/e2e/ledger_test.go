package e2e

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/agenity-org/agenity/internal/board/boardtest"
	"github.com/agenity-org/agenity/internal/ledger"
)

// The daemon as it is started keeps the log: what a person does on the Board is in it, the page
// gets the days, and what an agent has used is written before the daemon ends.
func TestTheDaemonKeepsTheLog(t *testing.T) {
	bin, tools := buildDaemon(t), t.TempDir()
	if out, err := exec.Command("go", "build", "-o", filepath.Join(tools, "claude"), "./testdata/claude").CombinedOutput(); err != nil {
		t.Fatalf("the stand-in for claude-code: %v\n%s", err, out)
	}
	answers := httptest.NewServer(&model{})
	defer answers.Close()
	git := boardtest.New(t, "gitea")
	git.Clock = time.Now
	git.Add(boardtest.Issue{Title: "The door does not open", Labels: []string{"points/3"}})

	home, state := t.TempDir(), t.TempDir()
	home, _ = filepath.EvalSymlinks(home)
	state, _ = filepath.EvalSymlinks(state)
	work := filepath.Join(home, "work")
	mkdir(t, work)
	mkdir(t, filepath.Join(home, ".claude"))
	if err := os.WriteFile(filepath.Join(home, ".claude", ".credentials.json"), []byte("made-up"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"init", "-q"}, {"remote", "add", "origin", git.Repo() + ".git"}} {
		if out, err := exec.Command("git", append([]string{"-C", work}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	d := startDaemon(t, bin, state, []string{"HOME=" + home, "CHEPHERD_AUTH_MODE=none", "ANTHROPIC_BASE_URL=" + answers.URL,
		"PATH=" + tools + string(os.PathListSeparator) + os.Getenv("PATH")})
	d.serves(d.http, "/healthz")
	ask := func(method, path, body string, into any) {
		t.Helper()
		req, err := http.NewRequest(method, "http://"+d.http+"/api/v1"+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("%v\n%s", err, d.output())
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		if resp.StatusCode >= 300 {
			t.Fatalf("%s %s: %d %s\n%s", method, path, resp.StatusCode, b, d.output())
		}
		if into != nil {
			if err := json.Unmarshal(b, into); err != nil {
				t.Fatalf("%s: %v", b, err)
			}
		}
	}
	ask(http.MethodPost, "/git-providers", fmt.Sprintf(`{"kind":"gitea","repo_url":%q,"token":%q}`, git.URL, git.Token), nil)
	ask(http.MethodPost, "/sessions", fmt.Sprintf(`{"name":"ada","agent":"claude-code","team":"shop","cwd":%q}`, work), nil)

	var got struct{ Days []ledger.Day }
	left := func(want int) {
		t.Helper()
		for limit := time.Now().Add(60 * time.Second); ; time.Sleep(200 * time.Millisecond) {
			got.Days = nil
			ask(http.MethodGet, "/teams/shop/course", "", &got)
			if len(got.Days) == 1 && got.Days[0].Scope == 3 && got.Days[0].Left == want {
				return
			}
			if time.Now().After(limit) {
				t.Fatalf("%d are not left: %+v\n%s", want, got.Days, d.output())
			}
		}
	}
	left(3)
	ask(http.MethodPost, "/kanban/move", fmt.Sprintf(`{"repo":%q,"issue_number":1,"status_label":"status/completed"}`, git.Repo()), nil)
	left(0)

	// Claude Code begins its conversation where the daemon let it, and writes down there what it uses.
	conn, _, err := websocket.DefaultDialer.Dial("ws://"+d.http+"/api/v1/sessions/ada/attach", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := conn.WriteMessage(websocket.BinaryMessage, []byte("The word is walnut\r")); err != nil {
		t.Fatal(err)
	}
	talk := ""
	for limit := time.Now().Add(60 * time.Second); talk == ""; time.Sleep(100 * time.Millisecond) {
		if time.Now().After(limit) {
			t.Fatalf("it has no conversation\n%s", d.output())
		}
		for _, in := range []string{home, state} {
			_ = filepath.WalkDir(in, func(path string, _ fs.DirEntry, err error) error {
				if b, _ := os.ReadFile(path); err == nil && strings.HasSuffix(path, ".jsonl") && strings.Contains(string(b), "walnut") {
					talk = path
				}
				return nil
			})
		}
	}
	line := fmt.Sprintf(`{"type":"assistant","timestamp":%q,"message":{"id":"a","model":"some-model","usage":{"input_tokens":7,"cache_read_input_tokens":3,"output_tokens":2}}}`+"\n",
		time.Now().UTC().Format(time.RFC3339Nano))
	at, err := os.OpenFile(talk, os.O_APPEND|os.O_WRONLY, 0o600)
	if err == nil {
		_, err = at.WriteString(line)
		err = errors.Join(err, at.Close())
	}
	if err != nil {
		t.Fatal(err)
	}
	d.stop()

	db, err := sql.Open("sqlite", filepath.Join(state, "chepherd.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	rows, err := db.Query("SELECT kind, who, data FROM ledger")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	var kinds []string
	for rows.Next() {
		var kind, who, data string
		if err := rows.Scan(&kind, &who, &data); err != nil {
			t.Fatal(err)
		}
		var by ledger.By
		var use ledger.Data
		if err := errors.Join(json.Unmarshal([]byte(who), &by), json.Unmarshal([]byte(data), &use)); err != nil {
			t.Fatal(err)
		}
		if ledger.Kind(kind) == ledger.TokensUsed && (by.Agent != "ada" || use.In != 10 || use.Cached != 3 || use.Out != 2) {
			t.Errorf("what it used: %s %s", who, data)
		}
		if ledger.Kind(kind) == ledger.ProofPassed && (!by.Person || use.How != ledger.Person) { // they have put it under Proven themselves
			t.Errorf("whose word it was: %s %s", who, data)
		}
		kinds = append(kinds, kind)
	}
	slices.Sort(kinds)
	if want := []string{"proof.passed", "proofs.began", "scores.ruled", "ticket.created", "ticket.sized", "tokens"}; rows.Err() != nil || !slices.Equal(kinds, want) {
		t.Errorf("the log has %v, and not %v (%v)\n%s", kinds, want, rows.Err(), d.output())
	}
}
