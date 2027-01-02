package e2e

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/cgi"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/board"
	"github.com/agenity-org/agenity/internal/board/boardtest"
	"github.com/agenity-org/agenity/internal/ledger"
)

// holds lays files into the main branch of the repository, where git gets them.
func (s *shop) holds(files map[string]string) {
	s.t.Helper()
	served, work := s.t.TempDir(), s.t.TempDir()
	git := func(args ...string) string {
		out, err := exec.Command("git", append([]string{"-C", work, "-c", "user.name=Ada", "-c", "user.email=ada@example.org", "-c", "commit.gpgsign=false"}, args...)...).CombinedOutput()
		if err != nil {
			s.t.Fatalf("git %v: %v: %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	bare := filepath.Join(served, "ada", "app.git")
	git("init", "-q", "--bare", "-b", "main", bare)
	git("init", "-q", "-b", "main")
	for name, text := range files {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(work, name)), 0o755); err != nil {
			s.t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(work, name), []byte(text), 0o600); err != nil {
			s.t.Fatal(err)
		}
		git("add", name)
	}
	git("commit", "-q", "-m", "the shop")
	git("push", "-q", bare, "main")
	var code http.Handler = &cgi.Handler{Path: filepath.Join(git("--exec-path"), "git-http-backend"), Env: []string{"GIT_PROJECT_ROOT=" + served, "GIT_HTTP_EXPORT_ALL=1"}}
	s.git.Code.Store(&code)
}

// One ticket of each type goes its way in the installed program. Whoever built it proves none of them, and words alone
// prove none where a program can look.
func TestATicketOfEachTypeIsProven(t *testing.T) {
	s := newShop(t)
	s.holds(map[string]string{"web/order.spec.ts": "test('a guest orders at night', () => {});\n", "README.md": "Run TestOnlyInTheReadme.\n"})
	raw, err := base64.StdEncoding.DecodeString(aDot)
	if err != nil {
		t.Fatal(err)
	}
	for _, who := range []string{"ann", "eyes"} {
		if err := os.WriteFile(filepath.Join(s.home, "work", who, "dot.png"), raw, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	must := func(who, tool string, args map[string]any) (is struct{ Number int }) {
		t.Helper()
		words, done := s.calls(who, tool, args)
		if err := json.Unmarshal([]byte(words), &is); !done || err != nil {
			t.Fatalf("%s, %s %v: %s", who, tool, args, words)
		}
		return is
	}
	number, points := 0, 0
	handedIn := func(kind string) {
		t.Helper()
		number = must("lead", "agenity.write_ticket", map[string]any{"title": fmt.Sprintf("The %s after #%d", kind, number), "text": "What it is about.", "proven_when": "a guest sees it", "type": kind, "points": 1}).Number
		must("lead", "agenity.write_ticket", map[string]any{"number": number, "agent": "ann"})
		must("ann", "agenity.write_ticket", map[string]any{"number": number, "column": "in-progress"})
		must("ann", "agenity.write_ticket", map[string]any{"number": number, "column": "uat"})
		s.does(http.MethodGet, "/teams/shop/tickets/1", "", nil)
	}
	const saw = "I opened the shop on a phone, ordered the rye bread for 07:30, and the bakery had it at once."
	proves := func(who string, more map[string]any) (string, bool) {
		args := map[string]any{"number": number, "passed": true, "seen": saw}
		for k, v := range more {
			args[k] = v
		}
		return s.calls(who, "agenity.prove", args)
	}
	merged := func() { // another change: it belongs to the first ticket
		t.Helper()
		b, err := board.Open(s.state, s.git.Repo())
		if err != nil {
			t.Fatal(err)
		}
		time.Sleep(1100 * time.Millisecond) // a server counts in seconds
		s.git.Push("ada", "ticket-1-more")
		where, err := b.Fork(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		pull, err := b.Offer(t.Context(), where, "ticket-1-more", "More", "Refs #1.")
		if err != nil {
			t.Fatal(err)
		}
		if err := b.Merge(t.Context(), pull.Number, pull.Commit); err != nil {
			t.Fatal(err)
		}
		s.does(http.MethodGet, "/teams/shop/tickets/1", "", nil)
	}
	yesterday := func() { // the same, a day and an hour ago
		s.ago.Store(int64(25 * time.Hour))
		handedIn("chore")
		s.ago.Store(0)
	}

	type words = map[string]any
	const look, again = "needs something that others can look at", "Look at it again then"
	for _, c := range []struct {
		kind   string
		lazy   map[string]words // by what the refusal says
		before func()           // what has to happen until it is proven
		right  words
	}{
		{"story", map[string]words{look: {}}, nil, words{"picture": "dot.png"}},
		{"bug", map[string]words{
			look:                    {"check": "order.spec.ts"},
			"Name the check":        {"output": "sold"},
			"is no name of a check": {"output": "sold", "check": "all the tests"},
			"Nothing in the code":   {"output": "sold", "check": "TestOnlyInTheReadme"},
		}, nil, words{"output": "sold", "check": "order.spec.ts › a guest orders at night"}},
		{"task", map[string]words{look: {}}, nil, words{"link": "https://shop.example.org/list"}},
		{"chore", map[string]words{again: {"output": "all of it"}}, yesterday, words{}},
		{"spike", map[string]words{"needs link (where it stands)": {"picture": "dot.png"}}, nil, words{"output": "The oven can be asked, once a minute."}},
		{"test", map[string]words{"needs before": {"output": "ok"}, "is the same": {"before": "ok  1 test", "output": "ok 1 test"}}, nil, words{"before": "FAIL: 07:30 and not 08:30", "output": "ok"}},
		{"document", map[string]words{look: {}}, nil, words{"output": "The till printed the first receipt."}},
		{"review", map[string]words{"needs link": {}, "There is no ticket #99": {"output": "1. No price: #99"}}, nil, words{"output": "1. No price: #1\n2. The grey: it stays, the person chose it."}},
		{"pipeline", map[string]words{"No other change was merged": {"output": "green"}}, merged, words{}},
		{"deployment", map[string]words{look: {}}, nil, words{"link": "https://shop.example.org/"}},
		{"incident", map[string]words{"Name the check": {"output": "200"}}, nil, words{"output": "200", "check": "the watch of the shop", "link": "https://watch.example.org/shop"}},
		{"security", map[string]words{look: {}}, nil, words{"output": "Known vulnerabilities: 0. The version 4.17.21 stands in the lock file."}},
		{"debt", map[string]words{"needs before": {"output": "880 lines"}, "has not moved": {"before": "1204 lines", "output": "1204 lines, and nicer"}}, nil, words{"before": "1204 lines", "output": "880 lines"}},
	} {
		handedIn(c.kind)
		s.comes(number, ledger.Unproven, points)
		for want, args := range c.lazy {
			if said, done := proves("eyes", args); done || !strings.Contains(said, want) {
				t.Errorf("a %s with %v is proven: %v, %s", c.kind, args, done, said)
			}
		}
		if c.before != nil {
			c.before()
		}
		if said, done := proves("ann", c.right); done || !strings.Contains(said, "You have built") {
			t.Errorf("whoever built a %s proves it: %v, %s", c.kind, done, said)
		}
		if said, done := proves("eyes", c.right); !done || strings.Contains(said, "Nobody looked") {
			t.Errorf("a %s is not proven: %s", c.kind, said)
		}
		points++
		s.comes(number, ledger.Proven, points)
	}

	// Another label at the Git server makes no easier rule, and one that leads and does not build it can choose the type.
	handedIn("bug")
	s.git.Edit(number, func(i *boardtest.Issue) { i.Labels = append(without(i.Labels, "type/bug"), "type/spike") })
	s.does(http.MethodGet, "/teams/shop/tickets/1", "", nil)
	answer := words{"output": "It came from the clock."}
	if said, done := proves("eyes", answer); done || !strings.Contains(said, "It had another type when the work began") {
		t.Errorf("a bug that is called a spike: %v, %s", done, said)
	}
	must("lead", "agenity.write_ticket", map[string]any{"number": number, "type": "task"})
	must("lead", "agenity.write_ticket", map[string]any{"number": number, "type": "spike"})
	if said, done := proves("eyes", answer); !done {
		t.Errorf("whoever leads made it a spike: %s", said)
	}
}

func without(labels []string, one string) (left []string) {
	for _, l := range labels {
		if l != one {
			left = append(left, l)
		}
	}
	return left
}
