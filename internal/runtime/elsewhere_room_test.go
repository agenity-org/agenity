package runtime

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/places"
)

// withKey gives an Agenity a key for a model that costs per use.
func withKey(r *Runtime) SpawnSpec {
	r.SetVault(&fakeVault{creds: map[string]fakeCred{"k1": {meta: VaultCredMeta{ID: "k1", Provider: "deepseek-api", Label: "mine"}, value: "x"}}})
	return SpawnSpec{Name: "ada", AgentSlug: "opencode", ClaudeTokenID: "k1", StatSheet: AgentStatSheet{ModelTier: "deepseek/deepseek-v4-pro"}}
}

// In a cluster of this installation an agent gets a container of its own without anybody asking for
// it, when nobody has to sign in there and its code is on the git server.
func TestWhoGoesIntoAContainerOfItsOwn(t *testing.T) {
	a := newAfar(t)
	r := a.daemon()
	spec := withKey(r)
	goes := func() string {
		return r.PlaceFor("opencode") + "," + r.PlaceFor("claude-code") + "," + r.PlaceFor("codex")
	}
	says := func() string {
		for _, p := range r.Choices(Order{}).ForAgents().Places {
			if p.ID == "kubernetes" {
				return p.ByItself
			}
		}
		return ""
	}
	if got := goes(); got != "kubernetes,," {
		t.Errorf("OpenCode, Claude Code and Codex start at %q", got)
	}
	if got := says(); !strings.Contains(got, "OpenCode go there by themselves") || !strings.Contains(got, "Agents on Claude and ChatGPT stay in this installation") || !strings.Contains(got, "not sent to the Git server is lost") {
		t.Errorf("a person reads %q", got)
	}
	if r.OnlyElsewhere("opencode") {
		t.Error("it is here too")
	}

	alone := a.start2(r, "alone", "")
	a.folder = filepath.Join(a.state, "workspaces", "demo") // a clone of Agenity
	other := filepath.Join(a.folder, "part")
	write(t, filepath.Join(other, "x"), "")
	boss := a.start2(r, "boss", a.git)
	at := func(lead *SessionInfo, name, where, cwd string) string {
		t.Helper()
		one := spec
		one.Name, one.Where, one.Cwd = name, where, cwd
		info, _, err := r.SpawnFor(Caller{ID: lead.AgentID, Name: lead.Name}, one)
		if err != nil {
			t.Fatal(err)
		}
		if info.Far != nil && info.Far.Keeps != "It keeps a lot." {
			t.Errorf("the lead of %s reads %q", name, info.Far.Keeps)
		}
		if info.Far != nil { // the stand-in has one computer
			if err := r.Stop(name); err != nil {
				t.Fatal(err)
			}
		}
		return info.Where
	}
	a.there.keeps = "It keeps a lot."
	if got := at(boss, "abe", "", ""); got != "" {
		t.Errorf("one whose lead has no account for the repository starts at %q", got)
	}
	clones, _ := json.Marshal(map[string][]string{"demo": {GitServer(a.git)}})
	write(t, cloneServersPath(a.state), string(clones))
	if got := at(boss, "bob", "", ""); got != "kubernetes" {
		t.Errorf("one with a repository starts at %q", got)
	}
	if got := at(boss, "cid", "", a.folder); got != "kubernetes" {
		t.Errorf("one in the folder of its lead starts at %q", got)
	}
	if got := at(boss, "dan", "here", ""); got != "" {
		t.Errorf("one that was to stay here starts at %q", got)
	}
	if got := at(boss, "eve", "", other); got != "" {
		t.Errorf("one in another folder starts at %q", got)
	}
	if got := at(alone, "fay", "", ""); got != "" {
		t.Errorf("one without a repository starts at %q", got)
	}

	// With the sign-ins there Claude Code goes there too, and nobody when the person wants them here. Codex keeps its sign-in
	// where no other container sees it, so it needs a folder for each account.
	a.sharesSignIns(r)
	if got := goes(); got != "kubernetes,kubernetes," || !strings.Contains(says(), "Agents on ChatGPT stay in this installation: ") {
		t.Errorf("with the sign-ins they start at %q, and a person reads %q", got, says())
	}
	// So it does when the cluster has a folder of its own for each account, and a person reads that
	// somebody has to sign in there first.
	a.hasFoldersOfItsOwn(r)
	if got := goes(); got != "kubernetes,kubernetes,kubernetes" || !strings.Contains(says(), "One on Claude or ChatGPT goes there when you have signed in to its account there, once for each account. Until then it works in this installation.") {
		t.Errorf("with folders of its own there they start at %q, and a person reads %q", got, says())
	}
	if err := r.ChangeSetup(&[]string{"here"}, nil, nil); err != nil {
		t.Fatal(err)
	}
	if got := goes(); got != ",," {
		t.Errorf("when a person wants them here they start at %q", got)
	}
}

// A cluster that is full takes nobody from the list. A new agent is refused, and its lead reads what
// to do. One that was there is tried again until there is room, however often that is.
func TestAFullClusterLosesNobody(t *testing.T) {
	a := newAfar(t)
	r := a.daemon()
	spec := withKey(r)
	boss := a.start2(r, "boss", a.git)
	spec.Where, spec.RepoURL = "kubernetes", a.git
	info, s, err := r.Spawn(spec)
	if err != nil {
		t.Fatal(err)
	}
	a.shows(s, "I am ada")
	a.there.full.Store(true)
	second := spec
	second.Name = "bob"
	_, _, err = r.SpawnFor(Caller{ID: boss.AgentID, Name: "boss"}, second)
	if !places.IsFull(err) || !strings.Contains(err.Error(), "The cluster is full. There is room again when an agent ends. Do this piece yourself") {
		t.Errorf("a lead reads %v", err)
	}
	if infoOf(r, "bob") != nil {
		t.Error("one that was refused is in the list")
	}

	run := r.farOf(info.ID)
	r.Shutdown(5 * time.Second)
	a.there.over(run.At, places.Gone, "The node of its Pod went away.")
	r = a.daemon()
	withKey(r)
	loop(t, r)
	asked := func() int {
		a.there.mu.Lock()
		defer a.there.mu.Unlock()
		return len(a.there.orders)
	}
	before := asked()
	until(t, "it was tried more often than an agent that fails", func() bool { return asked() > before+maxAttempts+2 })
	if back := waiting(r, "ada"); back == nil || back.State == stateFailed || !strings.Contains(back.Reason, "The cluster is full") {
		t.Errorf("the list says %+v", back)
	}
	a.there.full.Store(false)
	until(t, "it is back", func() bool { return slices.Contains(running(r), "ada") })
}

// A Pod that no computer of the cluster has room for waits there, and longer than a container has
// time to call home. It is let in when it comes.
func TestAContainerWaitsForAComputer(t *testing.T) {
	a := newAfar(t)
	a.there.waits = make(chan struct{})
	r := a.daemon()
	r.far.pace.patience = 200 * time.Millisecond
	spec := withKey(r)
	spec.Where = "kubernetes"
	_, s, err := r.Spawn(spec)
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(700 * time.Millisecond)
	if says := farStateOf(r, "ada"); says.State != string(places.Waiting) || says.Says != "No computer has room." {
		t.Errorf("the page says %+v", says)
	}
	close(a.there.waits)
	a.shows(s, "I am ada")
}
