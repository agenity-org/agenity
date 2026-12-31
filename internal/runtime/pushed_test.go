package runtime

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Two agents work in copies of one clone, as a lead and its helper do, and a third one in a clone of its own.
func TestWhoPushed(t *testing.T) {
	origin, clone, copyOfIt, other := filepath.Join(t.TempDir(), "app.git"), filepath.Join(t.TempDir(), "app"), filepath.Join(t.TempDir(), "piece"), filepath.Join(t.TempDir(), "other")
	git := func(dir string, args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=ben", "-c", "user.email=ben@example.org", "-c", "commit.gpgsign=false"}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	at := t.TempDir()
	git(at, "init", "-q", "--bare", "-b", "main", origin)
	git(at, "clone", "-q", origin, clone)
	git(clone, "commit", "-q", "--allow-empty", "-m", "begin")
	git(clone, "push", "-q", "origin", "HEAD:main")
	git(clone, "worktree", "add", "-q", "-b", "piece", copyOfIt)
	git(at, "clone", "-q", origin, other)

	r, _ := sharedHomeRuntime(t)
	repo := "https://git.example.org/ada/app"
	r.mu.Lock()
	for name, dir := range map[string]string{"lead": clone, "helper": copyOfIt, "other": other} {
		d := &desired{id: "id-" + name, repo: &repo, spec: SpawnSpec{Name: name, Role: RoleWorker}, created: time.Now()}
		if name == "helper" {
			d.spec.startedBy = "id-lead"
		}
		r.desired[d.id] = d
		r.info["s-"+name] = &SessionInfo{ID: "s-" + name, AgentID: d.id, Name: name, Cwd: dir, folder: folder{at: dir, real: dir}}
		r.byName[name] = "s-" + name
	}
	r.mu.Unlock()
	if got := r.ReposInWork(); len(got) != 1 || got[0] != repo {
		t.Fatalf("the repositories are %q", got)
	}
	who := func(branch, commit string) (string, string) {
		t.Helper()
		name, text, err := r.WhoPushed(t.Context(), repo, branch, commit, "mise.toml")
		if err != nil {
			t.Fatal(err)
		}
		return name, text
	}

	if err := os.WriteFile(filepath.Join(copyOfIt, "mise.toml"), []byte("[tasks.check]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(copyOfIt, "add", "mise.toml")
	git(copyOfIt, "commit", "-q", "-m", "a piece")
	piece := git(copyOfIt, "rev-parse", "HEAD")
	if name, _ := who("piece", strings.Repeat("ab", 20)); name != "" {
		t.Errorf("nobody has that commit, and %q pushed it", name)
	}
	git(copyOfIt, "push", "-q", "origin", "piece")
	git(other, "fetch", "-q")
	if name, text := who("piece", piece); name != "helper" || text != "[tasks.check]\n" {
		t.Errorf("%q pushed it, with %q", name, text)
	}
	// The lead takes it over and pushes main. The other one fetches that, and has not pushed it.
	git(clone, "merge", "-q", "--ff-only", "piece")
	git(clone, "commit", "-q", "--allow-empty", "-m", "together")
	git(clone, "push", "-q", "origin", "HEAD:main")
	git(other, "pull", "-q")
	if name, _ := who("main", git(clone, "rev-parse", "HEAD")); name != "lead" {
		t.Errorf("%q pushed main", name)
	}
	// With an address in place of a name git notes nothing.
	git(other, "checkout", "-q", "-b", "loose")
	git(other, "commit", "-q", "--allow-empty", "-m", "loose")
	git(other, "push", "-q", origin, "loose")
	if name, _ := who("loose", git(other, "rev-parse", "HEAD")); name != "other" {
		t.Errorf("%q pushed the loose one", name)
	}
	// A person pushed something: an agent has fetched it at most.
	person := filepath.Join(t.TempDir(), "person")
	git(at, "clone", "-q", origin, person)
	git(person, "commit", "-q", "--allow-empty", "-m", "by hand")
	git(person, "push", "-q", "origin", "HEAD:by-hand")
	git(clone, "fetch", "-q")
	if name, _ := who("by-hand", git(person, "rev-parse", "HEAD")); name != "" {
		t.Errorf("%q pushed what a person did", name)
	}
	git(clone, "checkout", "-q", "by-hand") // it stands on the commit and on the branch, and has pushed neither
	if name, _ := who("by-hand", git(person, "rev-parse", "HEAD")); name != "" {
		t.Errorf("%q pushed what it only works on", name)
	}
	git(other, "checkout", "-q", "--detach", git(other, "rev-parse", "HEAD~1"))
	git(other, "commit", "-q", "--allow-empty", "-m", "nowhere")
	if name, _ := who("nowhere", git(other, "rev-parse", "HEAD")); name != "" {
		t.Errorf("%q has the commit, and nobody says that it pushed it", name)
	}
	// To a branch of another name, and it works on since.
	git(other, "push", "-q", "origin", "HEAD:refs/heads/elsewhere")
	pushed := git(other, "rev-parse", "HEAD")
	git(other, "commit", "-q", "--allow-empty", "-m", "the next")
	if name, _ := who("elsewhere", pushed); name != "other" {
		t.Errorf("%q pushed to elsewhere", name)
	}
}

func TestBranchesAndTheirCommits(t *testing.T) {
	r, state := bareRuntime(t)
	address, bare := aGitServer(t, "ada", "made-up")
	repo := strings.TrimSuffix(address, ".git")
	if _, _, err := r.BranchesOf(t.Context(), repo); err == nil {
		t.Error("a private repository was read without an account")
	}
	if err := SaveGitProviders(state, []*GitProvider{{ID: "1", Kind: GitProviderGitea, RepoURL: GitServer(address), User: "ada", Token: "made-up"}}); err != nil {
		t.Fatal(err)
	}
	// So many branches that their list is longer than what is kept of git's words.
	refs := ""
	for n := range 600 {
		refs += fmt.Sprintf("create refs/heads/a-branch-with-a-long-name-%d HEAD\n", n)
	}
	cmd := exec.Command("git", "-C", bare, "update-ref", "--stdin")
	cmd.Stdin = strings.NewReader(refs)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	heads, main, err := r.BranchesOf(t.Context(), repo)
	if err != nil || main != "main" || len(heads["main"]) != 40 || len(heads) != 601 {
		t.Fatalf("%d branches, %q %v", len(heads), main, err)
	}
	into := filepath.Join(t.TempDir(), "mirror")
	if out, err := exec.Command("git", "init", "-q", "--bare", into).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if err := r.FetchBranches(t.Context(), repo, into, "main"); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command("git", "-C", into, "rev-parse", "refs/heads/main").Output()
	if err != nil || strings.TrimSpace(string(out)) != heads["main"] {
		t.Errorf("%s, %v", out, err)
	}
	if err := r.FetchBranches(t.Context(), repo, into, "none"); err == nil {
		t.Error("a branch that is not there was fetched")
	}
}

// Whoever runs beside Agenity is the same user, whatever runs elsewhere (docs/adr/0059).
func TestAgentsAreContainedWhenNoneIsBeside(t *testing.T) {
	agent := func(where string, stopped bool) *desired {
		return &desired{spec: SpawnSpec{Name: "ann", Where: where}, stopped: stopped}
	}
	for name, is := range map[string]struct {
		wanted []*desired
		runs   []*SessionInfo
		far    int
		want   bool
	}{
		"nobody has a container":             {wanted: []*desired{agent("", false)}, runs: []*SessionInfo{{Name: "ann"}}},
		"nobody is there":                    {},
		"all have one":                       {wanted: []*desired{agent("k8s", false)}, runs: []*SessionInfo{{Name: "ann", Where: "k8s"}}, far: 1, want: true},
		"one of two has one":                 {wanted: []*desired{agent("k8s", false), agent("", false)}, runs: []*SessionInfo{{Name: "ann", Where: "k8s"}, {Name: "bob"}}, far: 1},
		"one beside comes back in a moment":  {wanted: []*desired{agent("k8s", false), agent("", false)}, runs: []*SessionInfo{{Name: "ann", Where: "k8s"}}, far: 1},
		"one that nobody wants still runs":   {wanted: []*desired{agent("k8s", false)}, runs: []*SessionInfo{{Name: "ann", Where: "k8s"}, {Name: "bob"}}, far: 1},
		"one beside was stopped":             {wanted: []*desired{agent("k8s", false), agent("", true)}, runs: []*SessionInfo{{Name: "ann", Where: "k8s"}, {Name: "bob", Exited: true}}, far: 1, want: true},
		"Agenity itself and a seat are none": {wanted: []*desired{agent("k8s", false), {spec: SpawnSpec{Name: Itself, itself: true}}}, runs: []*SessionInfo{{Name: Itself, AgentID: itselfID}, {Name: seatName + "1"}}, far: 1, want: true},
	} {
		r := &Runtime{containerRuntime: &beside{}, desired: map[string]*desired{}, info: map[string]*SessionInfo{}}
		r.far.runs = map[string]*farRun{}
		for i := range is.far {
			r.far.runs[fmt.Sprint(i)] = &farRun{}
		}
		for i, d := range is.wanted {
			r.desired[fmt.Sprint(i)] = d
		}
		for i, info := range is.runs {
			r.info[fmt.Sprint(i)] = info
		}
		if got := r.AgentsAreContained(); got != is.want {
			t.Errorf("%s: %v", name, got)
		}
	}
}
