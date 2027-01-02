package boardtest

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/agenity-org/agenity/internal/runtime/giteatest"
)

// BuiltIn is the built-in Git server with the repository ada/app: a Host, the accounts of giteatest, and
// what decides at a Gitea who merges: rules of branches and statuses. It refuses what Gitea 28.5.0 refuses
// there, which TestNoAgentMergesPastTheCheckAtARealGitea shows with the program itself.
type BuiltIn struct {
	*Host
	Accounts *giteatest.Host

	mu    sync.Mutex
	rules []*Rule
	marks map[string][]Mark // by the commit, the oldest first
	last  int64
	does  []string
}

// Rule is that of a branch. https://gitea.com/swagger.v1.json, BranchProtection
type Rule struct {
	Name      string   `json:"rule_name"`
	Push      bool     `json:"enable_push"`
	Whitelist bool     `json:"enable_merge_whitelist"`
	Mergers   []string `json:"merge_whitelist_usernames"`
	Checks    bool     `json:"enable_status_check"`
	Contexts  []string `json:"status_check_contexts"`
	Approvals int      `json:"required_approvals"`
}

// Mark is a status at a commit.
type Mark struct {
	ID    int64
	By    string
	State string `json:"state"`
	Name  string `json:"context"`
	Words string `json:"description"`
}

// NewBuiltIn starts it, with the made-up login of its administrator in the state folder.
func NewBuiltIn(t testing.TB, stateDir string) *BuiltIn {
	t.Helper()
	b := &BuiltIn{Host: New(t, "gitea"), Accounts: giteatest.Open("", "ada", "made-up"), marks: map[string][]Mark{}}
	b.Accounts.Make("ada/app", true)
	srv := giteatest.Serve(b)
	t.Cleanup(srv.Close)
	b.URL = srv.URL
	dir := filepath.Join(stateDir, "embedded-gitea")
	err := os.MkdirAll(dir, 0o700)
	if err == nil {
		err = os.WriteFile(filepath.Join(dir, "credentials.json"), fmt.Appendf(nil, `{"clone_url_base":%q,"admin_user":"ada","admin_pass":"made-up"}`, b.URL), 0o600)
	}
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// Rules are those that are there.
func (b *BuiltIn) Rules() (all []Rule) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, one := range b.rules {
		r := *one
		r.Mergers, r.Contexts = slices.Clone(r.Mergers), slices.Clone(r.Contexts)
		all = append(all, r)
	}
	return all
}

// SetRules makes them, as a person does it who may.
func (b *BuiltIn) SetRules(all ...Rule) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.rules = nil
	for _, one := range all {
		b.rules = append(b.rules, &one)
	}
}

// Marks are the statuses of a commit, the oldest first.
func (b *BuiltIn) Marks(commit string) []Mark {
	b.mu.Lock()
	defer b.mu.Unlock()
	return slices.Clone(b.marks[commit])
}

// Mark puts a status at a commit, as somebody.
func (b *BuiltIn) Mark(by, commit, state, name, words string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.mark(commit, Mark{By: by, State: state, Name: name, Words: words})
}

func (b *BuiltIn) mark(commit string, m Mark) Mark {
	b.last++
	m.ID = b.last
	b.marks[commit] = append(b.marks[commit], m)
	return m
}

// Does is who has asked for which change of the repository since the last time: "ada POST /pulls/1/merge".
func (b *BuiltIn) Does() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	does := b.does
	b.does = nil
	return does
}

func (b *BuiltIn) ruleOf(branch string) *Rule {
	for _, one := range b.rules { // without a sign for others first, as Gitea does
		if one.Name == branch {
			return one
		}
	}
	for _, one := range b.rules {
		if fits, _ := filepath.Match(one.Name, branch); fits {
			return one
		}
	}
	return nil
}

var mergePath = regexp.MustCompile(`^/pulls/(\d+)/merge$`)

func (b *BuiltIn) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	rest, there := strings.CutPrefix(r.URL.EscapedPath(), base["gitea"])
	if !there || strings.HasPrefix(rest, "/collaborators") || rest == "" && r.Method != http.MethodGet {
		b.Accounts.ServeHTTP(w, r)
		return
	}
	a := answer{w: w, kind: "gitea"}
	name, word, _ := r.BasicAuth()
	may := b.Accounts.May(name, word, "ada/app")
	switch {
	case may == "":
		a.no(404)
		return
	case r.Method != http.MethodGet && may == "read", strings.HasPrefix(rest, "/branch_protections") && may != "admin":
		a.no(403)
		return
	}
	body, _ := io.ReadAll(r.Body)
	r.Body = io.NopCloser(bytes.NewReader(body))
	b.mu.Lock()
	defer b.mu.Unlock()
	if r.Method != http.MethodGet {
		b.does = append(b.does, name+" "+r.Method+" "+rest)
	}
	if m := mergePath.FindStringSubmatch(rest); m != nil {
		number, _ := strconv.Atoi(m[1])
		if why := b.mayNotMerge(name, b.SeePull(number)); why != "" {
			a.say(http.StatusMethodNotAllowed, map[string]any{"message": why})
			return
		}
	}
	if b.judges(a, r, name, may, rest, body) {
		return
	}
	r.Header.Set("Authorization", "token "+b.Token)
	b.Host.ServeHTTP(w, r)
}

// mayNotMerge has the words of Gitea.
func (b *BuiltIn) mayNotMerge(name string, p Pull) string {
	rule := b.ruleOf(p.Into)
	switch {
	case rule == nil:
		return ""
	case rule.Whitelist && !slices.Contains(rule.Mergers, name):
		return "User not allowed to merge PR"
	}
	for _, want := range rule.Contexts {
		state := ""
		for _, m := range b.marks[p.Commit] { // the newest one counts, whoever wrote it
			if m.Name == want {
				state = m.State
			}
		}
		if rule.Checks && state != "success" {
			return "Not all required status checks successful"
		}
	}
	return ""
}

// judges answers what is about rules and statuses, and says whether that was it.
func (b *BuiltIn) judges(a answer, r *http.Request, name, may, rest string, body []byte) bool {
	parts := strings.Split(strings.TrimPrefix(rest, "/"), "/")
	last, _ := url.PathUnescape(parts[len(parts)-1])
	switch {
	case parts[0] == "branches" && len(parts) == 2 && r.Method == http.MethodGet:
		if last != "main" || b.Bare {
			a.no(404)
			return true
		}
		says := map[string]any{"name": last, "protected": false, "enable_status_check": false, "status_check_contexts": []string{}, "effective_branch_protection_name": ""}
		if rule := b.ruleOf(last); rule != nil {
			says["protected"], says["enable_status_check"], says["status_check_contexts"] = true, rule.Checks, rule.Contexts
			if may == "admin" {
				says["effective_branch_protection_name"] = rule.Name
			}
		}
		a.say(200, says)
	case parts[0] == "branch_protections" && len(parts) == 1 && r.Method == http.MethodPost:
		one := &Rule{}
		if json.Unmarshal(body, one) != nil || one.Name == "" || slices.ContainsFunc(b.rules, func(is *Rule) bool { return is.Name == one.Name }) {
			a.w.WriteHeader(http.StatusForbidden)
			_, _ = io.WriteString(a.w, `{"message":"Branch protection already exist"}`)
			return true
		}
		b.rules = append(b.rules, one)
		a.say(201, one)
	case parts[0] == "branch_protections" && len(parts) == 2:
		at := slices.IndexFunc(b.rules, func(is *Rule) bool { return is.Name == last })
		switch {
		case at < 0:
			a.no(404)
		case r.Method == http.MethodPatch:
			var said map[string]json.RawMessage
			_ = json.Unmarshal(body, &said)
			delete(said, "rule_name")
			body, _ = json.Marshal(said)
			changed := Rule{}
			was, _ := json.Marshal(b.rules[at])
			_ = json.Unmarshal(was, &changed)
			_ = json.Unmarshal(body, &changed) // what it does not name stays
			b.rules[at] = &changed
			a.say(200, changed)
		case r.Method == http.MethodGet:
			a.say(200, b.rules[at])
		default:
			a.no(405)
		}
	case parts[0] == "statuses" && len(parts) == 2 && r.Method == http.MethodPost:
		m := Mark{By: name}
		_ = json.Unmarshal(body, &m)
		a.say(201, map[string]any{"id": b.mark(last, m).ID})
	case parts[0] == "commits" && len(parts) == 3 && last == "statuses" && r.Method == http.MethodGet:
		all := []any{}
		for _, m := range slices.Backward(b.marks[parts[1]]) {
			all = append(all, map[string]any{"id": m.ID, "status": m.State, "context": m.Name, "description": m.Words, "creator": map[string]any{"login": m.By}})
		}
		a.say(200, page(a.w, r, "limit", 50, all))
	default:
		return false
	}
	return true
}
