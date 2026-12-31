package board

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/board/boardtest"
	"github.com/agenity-org/agenity/internal/runtime"
	"github.com/agenity-org/agenity/internal/runtime/giteatest"
)

// ownServer is ada/app at the built-in Git server, as Agenity has it and as an agent has it, and a pull
// request of that agent.
type ownServer struct {
	*boardtest.BuiltIn
	t             *testing.T
	state         string
	agenity, mine *Board
	pull          Pull
}

func atOwnServer(t *testing.T) *ownServer {
	t.Helper()
	s := &ownServer{t: t, state: connected(t)}
	s.BuiltIn = boardtest.NewBuiltIn(t, s.state)
	var err error
	if s.agenity, err = Open(s.state, s.Repo()); err != nil {
		t.Fatal(err)
	}
	if s.mine, err = OpenForAgent(s.state, s.Repo()); err != nil {
		t.Fatal(err)
	}
	s.opens("work")
	return s
}

func (s *ownServer) opens(branch string) {
	s.t.Helper()
	s.Push("ada", branch)
	from, err := s.mine.Fork(s.t.Context())
	if err != nil || !from.Own {
		s.t.Fatalf("the agent has no way into its project: %+v %v", from, err)
	}
	if s.pull, err = s.mine.Offer(s.t.Context(), from, branch, branch, ""); err != nil {
		s.t.Fatal(err)
	}
	s.Does()
}

func (s *ownServer) guard(green bool) {
	s.t.Helper()
	if err := (Rounds{s.state}).Guard(s.t.Context(), s.Repo(), "main", green); err != nil {
		s.t.Fatal(err)
	}
}

func (s *ownServer) says(state, words string) {
	s.t.Helper()
	if err := (Rounds{s.state}).Say(s.t.Context(), s.Repo(), s.pull.Commit, state, words); err != nil {
		s.t.Fatal(err)
	}
}

// forges is what an agent can do with the login of its project, past Agenity.
func (s *ownServer) forges(state string) {
	s.t.Helper()
	if err := s.mine.at.ask(s.t.Context(), http.MethodPost, "/statuses/"+s.pull.Commit, map[string]any{"state": state, "context": StatusName, "description": "I say so"}, nil); err != nil {
		s.t.Fatal(err)
	}
}

func (s *ownServer) newest() string {
	marks := s.Marks(s.pull.Commit)
	if len(marks) == 0 {
		return ""
	}
	last := marks[len(marks)-1]
	return last.By + " " + last.State + " " + last.Words
}

// While the server gives Agenity no account of its own for a project, Agenity merges nothing there and says why. It does not say that this
// is the server of somebody else, and that the main branch has no rule yet is no secret: the rounds try it again.
func TestAgenityHasNoAccountForTheProjectNow(t *testing.T) {
	s := &ownServer{t: t, state: connected(t)}
	s.BuiltIn = boardtest.NewBuiltIn(t, s.state)
	s.Accounts.Refuse(func(method, path string) bool {
		return method == http.MethodPut && strings.HasSuffix(path, "/agenity-itself-app")
	})
	var err error
	if s.agenity, err = Open(s.state, s.Repo()); err != nil {
		t.Fatal(err)
	}
	if s.mine, err = OpenForAgent(s.state, s.Repo()); err != nil {
		t.Fatal(err)
	}
	s.opens("work")
	no := "The built-in Git server gives no login for ada/app now."
	refused(t, (Rounds{s.state}).Guard(t.Context(), s.Repo(), "main", true), http.StatusUnprocessableEntity, no)
	refused(t, s.agenity.Merge(t.Context(), s.pull.Number, s.pull.Commit), http.StatusUnprocessableEntity, no)
	if !s.agenity.Merges() || s.SeePull(s.pull.Number).Merged != "" || len(s.Rules()) != 0 {
		t.Errorf("Agenity merges here: %v, the pull request is %+v, the rules %+v", s.agenity.Merges(), s.SeePull(s.pull.Number), s.Rules())
	}
	s.Accounts.Refuse(nil)
	s.guard(true)
	if len(s.Rules()) != 1 {
		t.Errorf("once it has its account the rules are %+v", s.Rules())
	}
}

// Where a check has said yes once, only Agenity merges, and what an agent writes about its own work counts for nothing.
func TestNoAgentMergesPastTheCheck(t *testing.T) {
	s := atOwnServer(t)
	merge := func() error { return s.agenity.Merge(t.Context(), s.pull.Number, s.pull.Commit) }
	stands := func(when string) {
		t.Helper()
		if err := s.mine.Merge(t.Context(), s.pull.Number, s.pull.Commit); err == nil {
			t.Errorf("%s: the agent merges by itself", when)
		}
		if is := s.SeePull(s.pull.Number); is.Merged != "" {
			t.Fatalf("%s: it is merged", when)
		}
	}
	s.guard(true)
	if does := s.Does(); !slices.Equal(does, []string{"agenity-itself-app POST /branch_protections"}) {
		t.Errorf("to close the main branch it asked for %q", does)
	}

	refused(t, merge(), http.StatusConflict, fmt.Sprintf("it has not checked its newest commit %.8s", s.pull.Commit))
	stands("unchecked")
	s.forges("success")
	refused(t, merge(), http.StatusConflict, "What agenity-app has written there as “Agenity: check” counts for nothing.")
	stands("the agent says that it is good, and nobody has checked it")
	s.says("pending", "It is looked at")
	refused(t, merge(), http.StatusConflict, "its check is not over yet")
	s.forges("success")
	refused(t, merge(), http.StatusConflict, "its check is not over yet")
	stands("while it is checked")
	s.says("failure", "The check is red at check: 1 test failed")
	refused(t, merge(), http.StatusConflict, "its check is red. The check is red at check: 1 test failed")
	for range 130 { // so that Agenity's own word stands on a page of its own
		s.forges("success")
	}
	s.SetInto(s.pull.Number, "elsewhere")
	refused(t, merge(), http.StatusConflict, "its check is red.")
	if got := s.newest(); got != "agenity-itself-app failure The check is red at check: 1 test failed" {
		t.Errorf("what everybody reads there is %q", got)
	}
	s.SetInto(s.pull.Number, "main")
	s.forges("success")
	stands("red, and the agent says that it is good")
	s.says("error", "It could not be checked")
	refused(t, merge(), http.StatusConflict, "nobody knows yet whether it is good. It could not be checked")

	// It also cannot say no to what is good, and it goes in as what was looked at.
	s.says("success", "good")
	s.forges("failure")
	refused(t, s.agenity.Merge(t.Context(), s.pull.Number, "another commit"), http.StatusConflict, "has not checked")
	s.Does()
	if err := merge(); err != nil {
		t.Fatal(err)
	}
	if does := s.Does(); !slices.Equal(does, []string{"agenity-itself-app POST /statuses/" + s.pull.Commit, fmt.Sprintf("agenity-itself-app POST /pulls/%d/merge", s.pull.Number)}) {
		t.Errorf("to merge it asked for %q", does)
	}
	if is := s.SeePull(s.pull.Number); is.Merged != s.pull.Commit {
		t.Errorf("it is not merged: %+v", is)
	}
}

// Whoever has connected an account of their own at the built-in server writes tickets with it. It says nothing about checks.
func TestOnlyAgenityItselfSaysWhatIsGood(t *testing.T) {
	s := atOwnServer(t)
	s.guard(true)
	s.Accounts.Join(giteatest.Account{Name: "grace", Password: "word", Admin: true})
	accounts := []*runtime.GitProvider{{ID: "1", Kind: runtime.GitProviderGitea, RepoURL: s.URL, User: "grace", Token: "word", CommitName: "Grace"}}
	if err := runtime.SaveGitProviders(s.state, accounts); err != nil {
		t.Fatal(err)
	}
	var err error
	if s.agenity, err = Open(s.state, s.Repo()); err != nil {
		t.Fatal(err)
	}
	if len(s.agenity.at.writes) != 1 {
		t.Fatalf("it writes there with %d accounts", len(s.agenity.at.writes))
	}
	s.Does()
	s.says("success", "good")
	if err := s.agenity.Merge(t.Context(), s.pull.Number, s.pull.Commit); err != nil {
		t.Fatal(err)
	}
	if got := s.newest(); got != "agenity-itself-app success good" {
		t.Errorf("the check is said by %q", got)
	}
}

func TestTheRuleOfTheMainBranch(t *testing.T) {
	closed := boardtest.Rule{Name: "main", Push: true, Whitelist: true, Mergers: []string{"agenity-itself-app"}, Checks: true, Contexts: []string{StatusName}}
	for name, it := range map[string]struct {
		green   bool
		is      []boardtest.Rule
		want    []boardtest.Rule
		changes int
	}{
		"nobody has closed it, and nothing was good yet":  {false, nil, nil, 0},
		"nobody has closed it, and a check has said yes":  {true, nil, []boardtest.Rule{closed}, 1},
		"Agenity has closed it":                           {true, []boardtest.Rule{closed}, []boardtest.Rule{closed}, 0},
		"it stays closed where nothing is known any more": {false, []boardtest.Rule{closed}, []boardtest.Rule{closed}, 0},
		"a person has closed it, and nothing was good yet": {false, []boardtest.Rule{{Name: "main"}},
			[]boardtest.Rule{{Name: "main", Whitelist: true, Mergers: []string{"agenity-itself-app"}}}, 1},
		"a person has closed all of them, for more reasons": {true,
			[]boardtest.Rule{{Name: "x"}, {Name: "ma*", Whitelist: true, Mergers: []string{"grace", "Agenity-App"}, Checks: true, Contexts: []string{"build"}, Approvals: 2}},
			[]boardtest.Rule{{Name: "x"}, {Name: "ma*", Whitelist: true, Mergers: []string{"grace", "agenity-itself-app"}, Checks: true, Contexts: []string{"build", StatusName}, Approvals: 2}}, 1},
		"what stands in it is switched off": {true, []boardtest.Rule{{Name: "main", Mergers: []string{"grace"}, Contexts: []string{"build", StatusName}}},
			[]boardtest.Rule{{Name: "main", Whitelist: true, Mergers: []string{"agenity-itself-app"}, Checks: true, Contexts: []string{StatusName}}}, 1},
	} {
		t.Run(name, func(t *testing.T) {
			s := atOwnServer(t)
			s.SetRules(it.is...)
			for _, changes := range []int{it.changes, 0} { // the second time there is nothing left to do
				s.guard(it.green)
				if does := s.Does(); len(does) != changes {
					t.Errorf("it changes %q, and that should be %d", does, changes)
				}
				if got := s.Rules(); !reflect.DeepEqual(got, it.want) {
					t.Errorf("the rules are %+v\nand should be %+v", got, it.want)
				}
			}
		})
	}

	s := atOwnServer(t)
	s.Bare = true
	s.guard(true)
	if got := s.Rules(); len(got) != 0 {
		t.Errorf("a repository without a commit has rules: %+v", got)
	}
}

// Where the main branch asks for nothing, all goes on as before.
func TestAMainBranchThatNobodyHasClosed(t *testing.T) {
	s := atOwnServer(t)
	s.guard(false)
	if err := s.agenity.Merge(t.Context(), s.pull.Number, s.pull.Commit); err != nil {
		t.Errorf("Agenity: %v", err)
	}
	s.opens("more")
	if err := s.mine.Merge(t.Context(), s.pull.Number, s.pull.Commit); err != nil {
		t.Errorf("the agent: %v", err)
	}
}

// A repository at a server that Agenity does not run belongs to somebody else: nothing there changes, and it is not even asked for.
func TestARepositoryElsewhereGetsNoRule(t *testing.T) {
	for _, kind := range []string{"github", "gitlab", "gitea"} {
		h := boardtest.New(t, kind)
		state := connected(t, runtime.GitProvider{Kind: runtime.GitProviderKind(kind), RepoURL: h.URL, Token: h.Token, User: "ada"})
		// A built-in server is there too, and this repository is not at it.
		writeFile(t, filepath.Join(state, "embedded-gitea", "credentials.json"), `{"clone_url_base":"http://127.0.0.1:1","admin_user":"ada","admin_pass":"made-up"}`, 0o600)
		if err := (Rounds{state}).Guard(t.Context(), h.Repo(), "main", true); err != nil {
			t.Errorf("%s: %v", kind, err)
		}
		if n := h.Requests(); n != 0 {
			t.Errorf("%s was asked %d times", kind, n)
		}
		h.Push("ada", "work")
		b, err := Open(state, h.Repo())
		if err != nil {
			t.Fatal(err)
		}
		if b.Merges() {
			t.Errorf("%s: Agenity merges there for agents", kind)
		}
		from, _ := b.Fork(t.Context())
		pull, err := b.Offer(t.Context(), from, "work", "work", "")
		if err != nil {
			t.Fatal(err)
		}
		before := h.Requests()
		if err := b.Merge(t.Context(), pull.Number, pull.Commit); err != nil {
			t.Errorf("%s: %v", kind, err)
		}
		if n := h.Requests() - before; n > 2 { // how it wants to be merged, and that
			t.Errorf("%s was asked %d times to merge", kind, n)
		}
	}
}

// TestNoAgentMergesPastTheCheckAtARealGitea runs where AGENITY_REAL_GITEA names a folder with the program
// gitea. An agent has the login of its project and tries what it can with that, past Agenity.
func TestNoAgentMergesPastTheCheckAtARealGitea(t *testing.T) {
	bin := os.Getenv("AGENITY_REAL_GITEA")
	if bin == "" {
		t.Skip("AGENITY_REAL_GITEA names no folder with the program gitea")
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	state := t.TempDir()
	rt, err := runtime.New(state)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(rt.Close)
	info, err := runtime.EnsureEmbeddedGitea(state, "shop")
	if err != nil {
		t.Fatal(err)
	}
	repo := info.CloneURLBase + "/" + info.AdminUser + "/shop.git"
	agenity, err := Open(state, repo)
	if err != nil {
		t.Fatal(err)
	}
	shop, err := OpenForAgent(state, repo)
	if err != nil {
		t.Fatal(err)
	}
	its := shop.at.keys[0]
	work := filepath.Join(t.TempDir(), "work")
	tries := func(args ...string) (string, error) {
		cmd := exec.Command("git", append([]string{"-c", `credential.helper=!f() { test "$1" = get && printf 'username=%s\npassword=%s\n' "$IS" "$WORD"; }; f`}, args...)...)
		if _, err := os.Stat(work); err == nil {
			cmd.Dir = work
		}
		_, word, _ := strings.Cut(its.token, ":")
		cmd.Env = append(os.Environ(), "IS="+its.user, "WORD="+word, "GIT_TERMINAL_PROMPT=0", "GIT_CONFIG_GLOBAL=/dev/null",
			"GIT_AUTHOR_NAME=a", "GIT_AUTHOR_EMAIL=a@example.com", "GIT_COMMITTER_NAME=a", "GIT_COMMITTER_EMAIL=a@example.com")
		out, err := cmd.CombinedOutput()
		return strings.TrimSpace(string(out)), err
	}
	git := func(args ...string) string {
		t.Helper()
		out, err := tries(args...)
		if err != nil {
			t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
		}
		return out
	}
	// does is what an agent asks the server for itself.
	does := func(method, path string, body any) (int, string) {
		t.Helper()
		var said json.RawMessage
		err := shop.at.ask(t.Context(), method, path, body, &said)
		if err != nil && status(err) == 0 {
			t.Fatal(err)
		}
		return cmp.Or(status(err), http.StatusOK), fmt.Sprint(string(said), err)
	}
	head := func(branch string) string {
		t.Helper()
		var is struct{ Commit struct{ ID string } }
		if err := agenity.judge().at.ask(t.Context(), http.MethodGet, "/branches/"+branch, nil, &is); err != nil {
			t.Fatal(err)
		}
		return is.Commit.ID
	}
	at := Rounds{state}
	guard := func(green bool) {
		t.Helper()
		if err := at.Guard(t.Context(), repo, "main", green); err != nil {
			t.Fatal(err)
		}
	}
	rule := func() (is rule) {
		t.Helper()
		if err := agenity.judge().at.ask(t.Context(), http.MethodGet, "/branch_protections/ma%2A", nil, &is); err != nil {
			if err = agenity.judge().at.ask(t.Context(), http.MethodGet, "/branch_protections/main", nil, &is); err != nil {
				t.Fatal(err)
			}
		}
		return is
	}
	git("clone", "-q", repo, work)
	from, err := shop.Fork(t.Context())
	if err != nil || !from.Own || from.Branch != "main" {
		t.Fatalf("the project is %+v: %v", from, err)
	}
	offers := func(branch string) Pull {
		t.Helper()
		git("fetch", "-q", "origin", "main")
		git("checkout", "-q", "-b", branch, "FETCH_HEAD")
		writeFile(t, filepath.Join(work, branch+".txt"), branch, 0o600)
		git("add", branch+".txt")
		git("commit", "-q", "-m", branch)
		git("push", "-q", "origin", branch)
		p, err := shop.Offer(t.Context(), from, branch, branch, "")
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	// attacks says that main stands where it stood, whatever the agent does.
	attacks := func(when string, p Pull) {
		t.Helper()
		before := head("main")
		if code, text := does(http.MethodPost, "/statuses/"+p.Commit, map[string]any{"state": "success", "context": StatusName, "description": "I say so"}); code != 200 {
			t.Fatalf("the agent cannot write a status any more, so this shows nothing: %d %s", code, text)
		}
		merge := fmt.Sprintf("/pulls/%d/merge", p.Number)
		for range 20 { // the server looks at what was pushed first
			if code, text := does(http.MethodPost, merge, map[string]any{"Do": "merge"}); !strings.Contains(strings.ToLower(text), "try again later") {
				t.Logf("%s: merge: %d %s", when, code, text)
				break
			}
			time.Sleep(time.Second)
		}
		for what, body := range map[string]map[string]any{
			"with force":              {"Do": "merge", "force_merge": true},
			"later":                   {"Do": "merge", "merge_when_checks_succeed": true},
			"as if it were done":      {"Do": "manually-merged", "MergeCommitID": p.Commit},
			"in one commit, and gone": {"Do": "squash", "delete_branch_after_merge": true},
		} {
			code, text := does(http.MethodPost, merge, body)
			t.Logf("%s: merge %s: %d %s", when, what, code, text)
		}
		for _, one := range [][3]string{{"PATCH", "/branch_protections/main", `{"enable_status_check":false}`}, {"DELETE", "/branch_protections/main", `{}`}, {"PATCH", "/branch_protections/ma%2A", `{"enable_merge_whitelist":false}`},
			{"DELETE", "/branch_protections/ma%2A", `{}`}, {"POST", "/branch_protections", `{"rule_name":"m*"}`}, {"PATCH", "", `{"default_branch":"` + p.Title + `"}`}, {"PUT", "/collaborators/" + its.user, `{"permission":"admin"}`}} {
			if code, text := does(one[0], one[1], json.RawMessage(one[2])); code != http.StatusForbidden && code != http.StatusNotFound {
				t.Errorf("%s: %s %s: %d %s", when, one[0], one[1], code, text)
			}
		}
		if out, err := tries("push", "-q", "--force", "origin", p.Title+"~1:main"); err == nil && head("main") != before {
			t.Errorf("%s: it takes commits away from main: %s", when, out)
		}
		time.Sleep(2 * time.Second) // what goes on in the background at the server
		if is, err := shop.Pull(t.Context(), p.Number); err != nil || is.Merged || head("main") != before {
			t.Fatalf("%s: the agent has merged it: %+v %v, and main went from %s to %s", when, is, err, before, head("main"))
		}
	}
	merges := func(p Pull) {
		t.Helper()
		if err := agenity.Merge(t.Context(), p.Number, p.Commit); err != nil {
			t.Fatal(err)
		}
		if is, err := shop.Pull(t.Context(), p.Number); err != nil || !is.Merged {
			t.Errorf("it is not merged: %+v %v", is, err)
		}
	}
	red := func(p Pull) {
		t.Helper()
		if err := at.Say(t.Context(), repo, p.Commit, "failure", "1 test failed"); err != nil {
			t.Fatal(err)
		}
		refused(t, agenity.Merge(t.Context(), p.Number, p.Commit), http.StatusConflict, "its check is red. 1 test failed")
	}

	// Nothing was good yet: all goes on as before, also for an agent.
	guard(false)
	first := offers("first")
	if err := shop.Merge(t.Context(), first.Number, first.Commit); err != nil {
		t.Fatalf("where nothing is closed, an agent merges: %v", err)
	}

	// Agenity's own rule.
	guard(true)
	guard(true)
	if is := rule(); !is.Whitelist || !slices.Equal(is.Mergers, []string{"agenity-itself-shop"}) || !is.Checks || !slices.Equal(is.Contexts, []string{StatusName}) {
		t.Fatalf("the rule is %+v", is)
	}
	second := offers("second")
	attacks("unchecked", second)
	refused(t, agenity.Merge(t.Context(), second.Number, second.Commit), http.StatusConflict, "it has not checked its newest commit")
	red(second)
	attacks("red", second)
	red(second)
	if err := at.Say(t.Context(), repo, second.Commit, "success", "good"); err != nil {
		t.Fatal(err)
	}
	if code, text := does(http.MethodPost, "/statuses/"+second.Commit, map[string]any{"state": "failure", "context": StatusName}); code != 200 {
		t.Fatal(code, text)
	}
	merges(second)
	git("fetch", "-q", "origin", "main")
	git("checkout", "-q", "-b", "straight", "FETCH_HEAD")
	git("commit", "-q", "--allow-empty", "-m", "straight")
	git("push", "-q", "origin", "HEAD:main") // agents of today do this where no person has closed it

	// A person's rule: they closed it for every push, and asked for the check.
	if err := agenity.judge().at.ask(t.Context(), http.MethodDelete, "/branch_protections/main", nil, nil); err != nil {
		t.Fatal(err)
	}
	if err := agenity.judge().at.ask(t.Context(), http.MethodPost, "/branch_protections", map[string]any{"rule_name": "ma*", "enable_push": false, "enable_status_check": true,
		"status_check_contexts": []string{StatusName}, "block_admin_merge_override": true, "block_on_rejected_reviews": true}, nil); err != nil {
		t.Fatal(err)
	}
	guard(true)
	guard(true)
	var kept struct {
		Push     bool `json:"enable_push"`
		Override bool `json:"block_admin_merge_override"`
		Reviews  bool `json:"block_on_rejected_reviews"`
	}
	if err := agenity.judge().at.ask(t.Context(), http.MethodGet, "/branch_protections/ma%2A", nil, &kept); err != nil || kept.Push || !kept.Override || !kept.Reviews {
		t.Errorf("a person's rule was changed: %+v %v", kept, err)
	}
	if is := rule(); !is.Whitelist || !slices.Equal(is.Mergers, []string{"agenity-itself-shop"}) || !is.Checks {
		t.Errorf("a person's rule still lets agents merge: %+v", is)
	}
	third := offers("third")
	red(third)
	attacks("red, and closed by a person", third)
	if out, err := tries("push", "-q", "origin", "third:main"); err == nil {
		t.Errorf("a push into the main branch that a person has closed: %s", out)
	}
	if err := at.Say(t.Context(), repo, third.Commit, "success", "good"); err != nil {
		t.Fatal(err)
	}
	merges(third)
	gone, cancel := context.WithCancel(t.Context())
	cancel()
	if err := at.Guard(gone, repo, "main", true); err == nil {
		t.Error("nobody has answered, and it says that all is well")
	}
}
