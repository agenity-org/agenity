package runtime

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/register"
)

// watched keeps the names of those whose process begins beside Agenity and is none of Agenity itself.
type watched struct {
	AgentSpawner
	mu   sync.Mutex
	here []string
}

func (w *watched) Spawn(ctx context.Context, req SpawnRequest) (*SpawnArtifact, error) {
	is, err := w.AgentSpawner.Spawn(ctx, req)
	if err == nil && !req.Own {
		w.mu.Lock()
		w.here = append(w.here, req.Name)
		w.mu.Unlock()
	}
	return is, err
}

func (m *movers) watches() *watched {
	w := &watched{AgentSpawner: m.r.spawner}
	m.r.spawner = w
	m.t.Cleanup(func() {
		w.mu.Lock()
		defer w.mu.Unlock()
		if len(w.here) != 0 {
			m.t.Errorf("beside Agenity began %q", w.here)
		}
	})
	return w
}

const onlyApart = "no agent runs in the container of Agenity itself"

// Where an installation says that only Agenity runs in its container, every way to start an agent gives it a container of its own, or ends
// with a sentence.
func TestNoAgentBeginsBesideAgenity(t *testing.T) {
	m := newMovers(t)
	m.signsIn(m.r, "work", "max")
	t.Setenv("CHEPHERD_AGENTS_APART", "1")
	m.watches()
	boss := m.far("boss")
	by := Caller{ID: boss.AgentID, Name: "boss"}
	ann, s, err := m.r.SpawnFor(by, SpawnSpec{Name: "ann", AgentSlug: "claude-code", Team: "crew", ClaudeTokenID: "work"})
	if err != nil || ann.Where != "kubernetes" {
		t.Fatalf("a helper: %+v, %v", ann, err)
	}
	m.shows(s, "bypass permissions on")

	person := func(spec SpawnSpec) func(string) (*SessionInfo, error) {
		return func(name string) (*SessionInfo, error) {
			spec.Name, spec.Team, spec.ByPerson, spec.Anyway, spec.Lets = name, "crew", true, true, LetsRead
			if spec.AgentSlug == "" {
				spec.AgentSlug, spec.ClaudeTokenID = "claude-code", "work"
			}
			info, _, err := m.r.Spawn(spec)
			return info, err
		}
	}
	agent := func(by Caller, spec SpawnSpec) func(string) (*SessionInfo, error) {
		return func(name string) (*SessionInfo, error) {
			spec.Name, spec.Team, spec.ClaudeTokenID = name, "crew", "work"
			if spec.AgentSlug == "" {
				spec.AgentSlug = "claude-code"
			}
			info, _, err := m.r.SpawnFor(by, spec)
			return info, err
		}
	}
	type start struct {
		how  string
		does func(name string) (*SessionInfo, error)
		no   string // "" when it starts in the cluster
	}
	all := []start{
		{"a person who names no place", person(SpawnSpec{RepoURL: m.git}), ""},
		{"and has no repository", person(SpawnSpec{}), ""},
		{"with the clone that Agenity made for it", person(SpawnSpec{RepoURL: m.git, Cwd: m.clones("cloned")}), ""},
		{"a person who says here", person(SpawnSpec{RepoURL: m.git, Where: here}), onlyApart},
		{"who names a folder of here", person(SpawnSpec{Cwd: t.TempDir()}), onlyApart},
		{"who gives it arguments", person(SpawnSpec{RepoURL: m.git, AgentArgs: []string{"--resume", "x"}}), onlyApart},
		{"a lead", agent(by, SpawnSpec{}), ""},
		{"a lead that says here", agent(by, SpawnSpec{Where: here}), onlyApart},
		{"a helper", agent(Caller{ID: ann.AgentID, Name: "ann"}, SpawnSpec{}), ""},
		{"a helper that says here", agent(Caller{ID: ann.AgentID, Name: "ann"}, SpawnSpec{Where: here}), onlyApart},
	}
	for _, p := range register.Current().Programs {
		if no := p.Name + " cannot run in a container of its own yet"; !runsElsewhere(p) {
			all = append(all, start{"a person, on " + p.ID, person(SpawnSpec{RepoURL: m.git, AgentSlug: p.ID}), no},
				start{"a lead, on " + p.ID, agent(by, SpawnSpec{AgentSlug: p.ID}), no})
		}
	}
	for _, c := range all {
		name := "a" + strings.NewReplacer(" ", "-", ",", "").Replace(c.how)
		info, err := c.does(name)
		if c.no != "" {
			if err == nil || !strings.Contains(err.Error(), c.no) {
				t.Errorf("%s: %v", c.how, err)
			}
		} else if err != nil || info.Where != "kubernetes" {
			t.Errorf("%s: %+v, %v", c.how, info, err)
		}
		if info != nil {
			_ = m.r.Stop(name)
		}
	}

	if err := m.r.MoveTo("boss", here, LetsRead); err == nil || !strings.Contains(err.Error(), onlyApart) {
		t.Errorf("a move: %v", err)
	}
	if err := m.r.begin(usedModel{program: "claude-code"}, nil); err == nil || !strings.Contains(err.Error(), "runs only on other machines here") {
		t.Errorf("an agent that measures a skill: %v", err)
	}
	places := []string{here}
	if err := m.r.ChangeSetup(&places, nil, nil); err == nil || !strings.Contains(err.Error(), onlyApart) {
		t.Errorf("a person chooses the place again: %v", err)
	}

	// What an Agenity before this one has noted for it: it goes back here, with the same model and with another one.
	for _, to := range []Onto{{}, {Choice: Choice{Program: "claude-code", Model: "claude-opus-5-5"}, Account: "work"}} {
		m.r.mu.Lock()
		d := m.r.wantedLocked("boss")
		if to.Program == "" {
			to = d.runsOnto()
		}
		d.shift = &shift{To: &wanted{Onto: to, Where: here}, Note: "x", Made: true, Begin: true, Asked: time.Now()}
		m.r.mu.Unlock()
		for range 5 {
			m.look()
		}
		if d := m.one("boss"); d.spec.Where != "kubernetes" || d.state != stateRuns {
			t.Errorf("a shift to %+v: it is %s in %q", to, d.state, d.spec.Where)
		}
	}
	if !m.r.AgentsAreContained() {
		t.Error("one could read what Agenity keeps")
	}
}

// Somebody has forgotten a way: the spawner itself begins none.
func TestTheSpawnerBeginsNoneBesideAgenity(t *testing.T) {
	one := &LocalRuntimeSpawner{cr: &BareExecRuntime{}}
	if _, err := one.Spawn(t.Context(), SpawnRequest{Name: "ada", Argv: []string{"true"}}); err != nil {
		t.Fatalf("without the setting: %v", err)
	}
	t.Setenv("CHEPHERD_AGENTS_APART", "1")
	if _, err := one.Spawn(t.Context(), SpawnRequest{Name: "ada", Argv: []string{"true"}}); err == nil || !strings.Contains(err.Error(), onlyApart) {
		t.Errorf("an agent: %v", err)
	}
	if _, err := one.Spawn(t.Context(), SpawnRequest{Name: Itself, Argv: []string{"true"}, Own: true}); err != nil {
		t.Errorf("Agenity itself: %v", err)
	}
	if _, err := (&LocalRuntimeSpawner{cr: &DockerRuntime{}}).Spawn(t.Context(), SpawnRequest{Name: "ada", Argv: []string{"true"}}); err != nil {
		t.Errorf("with a container for each: %v", err)
	}
}

// Nobody is signed in to the account in the cluster. The agent starts there all the same and asks in its terminal.
func TestAnAgentAsksForItsSignInThere(t *testing.T) {
	m := newMovers(t)
	t.Setenv("CHEPHERD_AGENTS_APART", "1")
	m.watches()
	info, _, err := m.r.Spawn(SpawnSpec{Name: "ada", AgentSlug: "claude-code", RepoURL: m.git, ClaudeTokenID: "work", Team: "crew", ByPerson: true})
	if err != nil || info.Where != "kubernetes" {
		t.Fatalf("%+v, %v", info, err)
	}
	until(t, "it asks", func() bool {
		d := m.one("ada")
		m.r.mu.Lock()
		defer m.r.mu.Unlock()
		return d.far != nil && d.far.Asks
	})
}

// Agents ran beside Agenity, and the installation begins to say that none may. They come back in containers of their own, with what was in
// no commit and with what they knew, also one that a person had kept here. What cannot go along is said to the person, who decides.
func TestWhoRanBesideAgenityGetsAContainerOfItsOwn(t *testing.T) {
	m := newMovers(t)
	m.signsIn(m.r, "work", "max")
	m.lead()
	own, alone := m.clones("ada"), t.TempDir()
	m.r.mu.Lock()
	m.r.wantedLocked("boss").moves.Stays = true // and so does nobody that it leads
	m.r.mu.Unlock()
	m.works("ada", own)
	m.works("bob", m.folder)
	m.works("cyd", alone)
	m.r.mu.Lock()
	m.r.wantedLocked("cyd").spec.RepoURL = ""
	for _, name := range []string{"ada", "bob", "cyd"} {
		m.r.wantedLocked(name).moves.Stays = true
		if err := m.r.saveLocked(m.r.wantedLocked(name)); err != nil {
			t.Error(err)
		}
	}
	m.r.mu.Unlock()
	for name, word := range map[string]string{"boss": "plum", "ada": "pear", "bob": "fig", "cyd": "quince"} {
		m.says(name, "remember "+word, "noted")
	}
	write(t, filepath.Join(own, "new.go"), "package new\n")
	write(t, filepath.Join(own, ".env"), "KEY=of-somebody\n")
	write(t, filepath.Join(alone, "notes.md"), "of cyd\n")
	m.r.Shutdown(5 * time.Second)

	t.Setenv("CHEPHERD_AGENTS_APART", "1")
	m.starts(false)
	m.watches()
	bring(t, m.r)
	m.looks("those with a repository run there", func() bool {
		return m.settled("boss", "kubernetes")() && m.settled("ada", "kubernetes")() && m.settled("bob", "kubernetes")()
	})
	for name, word := range map[string]string{"boss": "plum", "ada": "pear", "bob": "fig"} {
		m.says(name, "what do you know", name+" knows ["+word+"]")
	}
	if got := m.container("ada", "cat new.go; git branch --show-current; ls -a"); !strings.HasPrefix(got, "package new\nagenity/ada\n") || strings.Contains(got, ".env") {
		t.Errorf("in its container is %s", got)
	}
	if m.chat(".env") != 1 {
		t.Errorf("of the file that stayed the person has read %q", m.heard())
	}

	for range 5 {
		m.look()
	}
	waits := waiting(m.r, "cyd")
	if waits == nil || !strings.Contains(waits.Reason, alone) || !strings.Contains(waits.Without, alone) {
		t.Fatalf("who has no repository is %+v", waits)
	}
	if m.chat("cyd does not run. In this installation each agent has a container of its own") != 1 || m.chat(alone) != 1 {
		t.Errorf("the person has read %q", m.heard())
	}
	if _, err := m.r.StartNow(itDoes, "cyd", true, true, LetsRead); err == nil || !strings.Contains(err.Error(), alone) {
		t.Errorf("they start it: %v", err)
	}
	if info, err := m.r.StartNow(itDoes, "cyd", false, true); err != nil || info.Where != "kubernetes" {
		t.Errorf("they let it begin anew: %+v, %v", info, err)
	}
	if b, err := os.ReadFile(filepath.Join(alone, "notes.md")); string(b) != "of cyd\n" {
		t.Errorf("its file is %q, %v", b, err)
	}
	if all := running(m.r); !slices.Contains(all, "cyd") {
		t.Errorf("there run %q", all)
	}
}
