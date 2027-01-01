package e2e

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/agenity-org/agenity/internal/delivery"
	"github.com/agenity-org/agenity/internal/runtime"
	"github.com/agenity-org/agenity/internal/safety"
	"github.com/agenity-org/agenity/internal/safety/standin"
)

// pair is a lead with two helpers, each in a copy of its clone, and a project whose check runs its Go tests.
type pair struct {
	*house
	git *forge
	env []string
}

func newPair(t *testing.T, files map[string]string) *pair {
	t.Helper()
	tools := t.TempDir()
	if out, err := exec.Command("go", "build", "-o", filepath.Join(tools, "claude"), "./testdata/hired").CombinedOutput(); err != nil {
		t.Fatalf("the stand-in for claude-code: %v\n%s", err, out)
	}
	t.Setenv("PATH", tools+string(os.PathListSeparator)+os.Getenv("PATH"))
	mise := "#!/bin/sh\nif [ \"$1\" = -C ]; then cd \"$2\" && shift 2 || exit 1; fi\nexport PATH=$MISE_DATA_DIR/bin:$PATH\n" +
		"case $1 in run) exec sh \"tasks/$2\" ;; exec) shift 2; exec \"$@\" ;; esac\n"
	if err := os.WriteFile(filepath.Join(tools, "mise"), []byte(mise), 0o755); err != nil {
		t.Fatal(err)
	}
	p := &pair{newHouse(t, ".local/state/chepherd", ".claude", ".local/state/chepherd"), newForge(t, nil), nil}
	p.env = []string{"HOME=" + p.home, "CHEPHERD_MISE=" + filepath.Join(tools, "mise")}
	if err := errors.Join(os.Mkdir(filepath.Join(p.state, "safety"), 0o700), os.Symlink(standin.Programs(t, safety.VersionOf), filepath.Join(p.state, "safety/programs"))); err != nil {
		t.Fatal(err)
	}
	if err := runtime.SaveGitProviders(p.state, []*runtime.GitProvider{{ID: "1", Kind: runtime.GitProviderKind(p.git.Kind), RepoURL: p.git.URL, Token: p.git.Token, CommitName: "ada", CommitEmail: "ada@example.org"}}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(p.home, ".claude/.credentials.json"), []byte("made-up"), 0o600); err != nil {
		t.Fatal(err)
	}
	// The tools of its rounds are the Go that runs this test.
	root, err := exec.Command("go", "env", "GOROOT").Output()
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte(p.git.Repo()))
	its := filepath.Join(p.state, "rounds", "app-"+hex.EncodeToString(sum[:4]))
	if err := errors.Join(os.MkdirAll(its, 0o700), os.Symlink(strings.TrimSpace(string(root)), filepath.Join(its, "tools"))); err != nil {
		t.Fatal(err)
	}
	work := filepath.Join(t.TempDir(), "work")
	p.git.git("clone", "-q", p.git.repository("ada"), work)
	for name, text := range files {
		if err := errors.Join(os.MkdirAll(filepath.Dir(filepath.Join(work, name)), 0o700), os.WriteFile(filepath.Join(work, name), []byte(text), 0o600)); err != nil {
			t.Fatal(err)
		}
		p.git.git("-C", work, "add", name)
	}
	p.git.git("-C", work, "commit", "-q", "-m", "A shop with a check")
	p.git.git("-C", work, "push", "-q", "origin", "main")
	p.opens()
	p.git.git("clone", "-q", "-c", "user.name=Ada", "-c", "user.email=ada@example.org", "-c", "http.extraHeader=Authorization: Basic "+base64.StdEncoding.EncodeToString([]byte("ada:"+p.git.Token)), p.git.Repo()+".git", p.clone())
	body := map[string]any{"name": "lead", "agent": "claude-code", "claude_token_id": "host", "team": "crew", "role": "orchestrator", "cwd": p.clone()}
	if code, answer := p.post(p.http+"/api/v1/sessions", "", body); code != http.StatusCreated {
		t.Fatalf("the lead: %d %s\n%s", code, answer, p.output())
	}
	for _, name := range []string{"ann", "ben"} {
		p.git.git("-C", p.clone(), "worktree", "add", "-q", ".agenity/work/"+name, "-b", name)
		p.says("spawn", map[string]any{"name": name, "agent": "claude-code", "cwd": filepath.Join(p.clone(), ".agenity/work", name)})
	}
	return p
}

// opens starts the program, and its agents come back.
func (p *pair) opens() {
	p.t.Helper()
	p.startedDaemon = startDaemon(p.t, p.bin, p.state, p.env, "--no-shepherd", "--hub-url", "")
	p.serves(p.http, "/healthz")
	token, err := os.ReadFile(filepath.Join(p.state, "auth.printed"))
	if err != nil {
		p.t.Fatal(err)
	}
	p.token = string(token)
}

func (p *pair) until(what string, is func() bool) {
	p.t.Helper()
	for end := time.Now().Add(2 * time.Minute); !is(); time.Sleep(100 * time.Millisecond) {
		if time.Now().After(end) {
			p.t.Logf("%s\n%s", p.output(), p.get("/api/v1/rounds?repo="+p.git.Repo()))
			all, _ := filepath.Glob(filepath.Join(p.home, "heard/*"))
			for _, one := range all {
				text, _ := os.ReadFile(one)
				p.t.Logf("%s: %s", filepath.Base(one), text)
			}
			p.t.Fatalf("it never happens that %s", what)
		}
	}
}

// says is a call of the lead.
func (p *pair) says(tool string, args map[string]any) (answer string) {
	p.t.Helper()
	_, answer = p.post(p.mcp+"/mcp", "lead", map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": map[string]any{"name": "agenity." + tool, "arguments": args}})
	var got struct {
		Result struct {
			IsError bool
			Content []struct{ Text string }
		}
	}
	if err := json.Unmarshal([]byte(answer), &got); err != nil || len(got.Result.Content) == 0 || got.Result.IsError {
		p.t.Fatalf("%s: %s", tool, answer)
	}
	return got.Result.Content[0].Text
}

// heard is the message with these words that an agent has read, "" before that.
func (p *pair) heard(name, words string) string {
	all, _ := filepath.Glob(filepath.Join(p.home, "heard", name+" *"))
	for _, one := range all {
		if text, _ := os.ReadFile(one); strings.Contains(string(text), words) {
			return string(text)
		}
	}
	return ""
}

// clone is the folder of the lead, with the account of the Git server.
func (p *pair) clone() string { return filepath.Join(p.home, "work/app") }

// pushed is whether the Git server has a file of a branch.
func (p *pair) pushed(branch, file string) bool {
	p.git.mu.Lock()
	defer p.git.mu.Unlock()
	return exec.Command("git", "--git-dir", p.git.repository("ada"), "cat-file", "-e", branch+":"+file).Run() == nil
}

func (p *pair) rounds() []delivery.Round {
	p.t.Helper()
	var is delivery.Shown
	if err := json.Unmarshal([]byte(p.get("/api/v1/rounds?repo="+p.git.Repo())), &is); err != nil {
		p.t.Fatal(err)
	}
	return is.Rounds
}

// Two tickets go all the way, each with a test of the one that does not build it. The program ends in between, and both go on. What the two
// read for that is small.
func TestTheTestOfATicketComesBeforeItsCode(t *testing.T) {
	if testing.Short() {
		t.Skip("it starts the program twice")
	}
	p := newPair(t, map[string]string{
		"go.mod": "module example.org/shop\n\ngo 1.24\n", "shop.go": "package shop\n", "tasks/setup": "true\n", "tasks/check": "go vet ./... && go test ./...\n",
		delivery.CommandsFile: "[tasks.setup]\nrun = \"sh tasks/setup\"\n[tasks.check]\nrun = \"sh tasks/check\"\n",
	})
	p.git.git("-C", p.clone(), "switch", "-q", "-c", "begin")
	p.git.git("-C", p.clone(), "commit", "-q", "--allow-empty", "-m", "Begin")
	p.git.git("-C", p.clone(), "push", "-q", "origin", "begin")
	p.until("a check is green", func() bool {
		return slices.ContainsFunc(p.rounds(), func(one delivery.Round) bool { return one.State == delivery.Green })
	})

	gives := func(title, kind, to, file, name, is, want string) (number int, note string) {
		t.Helper()
		var made struct {
			Number int
			Note   string
		}
		answer := p.says("write_ticket", map[string]any{"title": title, "type": kind, "proven_when": name + "(2) is " + want, "agent": to, "points": 1,
			"text": "Write into the file " + file + ".go: package shop | func " + name + "(n int) int { | return " + is + " | }\n" +
				"Write into the test " + file + "_test.go: package shop | import \"testing\" | func Test" + name + "(t *testing.T) { | if " + name + "(2) != " + want + " { | t.Fatal(\"it is not " + want + "\") | } | }"})
		if err := json.Unmarshal([]byte(answer), &made); err != nil {
			t.Fatal(err)
		}
		return made.Number, made.Note
	}
	one, note := gives("Twice as much", "story", "ann", "twice", "Twice", "2 * n", "4")
	if !strings.Contains(note, "ben writes its test first. ann begins with #") {
		t.Errorf("the lead hears: %s", note)
	}
	two, note := gives("Three times as much", "bug", "ben", "thrice", "Thrice", "3 * n", "6")
	if !strings.Contains(note, "ann writes its test first.") {
		t.Errorf("the lead hears: %s", note)
	}
	p.until("a test is pushed", func() bool { return p.pushed(fmt.Sprintf("test-%d", one), "twice_test.go") })
	p.stop()
	p.opens()
	built := fmt.Sprintf("has written the test of ticket #%d", one)
	for _, it := range []struct {
		number int
		of, by string
		name   string
	}{{one, "ben", "ann", "Twice"}, {two, "ann", "ben", "Thrice"}} {
		p.until(fmt.Sprintf("#%d is built", it.number), func() bool {
			return slices.ContainsFunc(p.rounds(), func(r delivery.Round) bool {
				return slices.Contains(r.Tickets, it.number) && r.ForTest == 0 && r.State == delivery.Green && r.Agent == it.by && strings.HasPrefix(r.Words, fmt.Sprintf("The test of ticket #%d is green.", it.number))
			})
		})
		if page := p.heard(it.by, fmt.Sprintf("%s has written the test of ticket #%d, and Agenity has seen it red: Test%s", it.of, it.number, it.name)); page == "" {
			t.Errorf("%s has no page that names the test of %s", it.by, it.of)
		}
		p.until("it is handed in", func() bool { return slices.Contains(p.git.See(it.number).Labels, "status/uat") })
	}

	// What both read, beside the page of a ticket that has no such step.
	plain, _ := gives("Four times as much", "chore", "ann", "four", "Four", "4 * n", "8")
	p.until("the page of a chore is read", func() bool { return p.heard("ann", fmt.Sprintf("Your ticket is #%d ", plain)) != "" })
	size := func(text string) int { return utf8.RuneCountInString(text) }
	writer, builder, before := size(p.heard("ben", fmt.Sprintf("You write the test of ticket #%d,", one))), size(p.heard("ann", built)), size(p.heard("ann", fmt.Sprintf("Your ticket is #%d ", plain)))
	t.Logf("characters: whoever writes the test reads %d, whoever builds it %d, and %d without a test", writer, builder, before)
	if writer == 0 || writer > 4000 || builder-before > 700 {
		t.Errorf("that is too much")
	}
}
