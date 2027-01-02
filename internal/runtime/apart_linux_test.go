package runtime

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/limits"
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

const onlyApart = "No agent runs in the container of Agenity itself"

// byDefault is an installation in a cluster that sets nothing. The other tests of this package say that agents may run beside Agenity, see
// TestMain.
func byDefault(t *testing.T) {
	t.Setenv("CHEPHERD_AGENTS_BESIDE", "")
	t.Setenv("KUBERNETES_SERVICE_HOST", "10.0.0.1")
}

// Every way to start an agent gives it a container of its own, or ends with a sentence. Nobody has to set anything for that.
func TestNoAgentBeginsBesideAgenity(t *testing.T) {
	m := newMovers(t)
	m.signsIn(m.r, "work", "max")
	byDefault(t)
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
		t.Fatalf("where the installation lets it: %v", err)
	}
	byDefault(t)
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
	byDefault(t)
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

// Agents ran beside Agenity, and the next Agenity lets none do so. They come back in containers of their own, with what was in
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

	byDefault(t)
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
	if m.chat("cyd does not run. Each agent has a container of its own") != 1 || m.chat(alone) != 1 {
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

// The model of an agent can have answered nothing when Agenity ended: its account was at its end, or wanted a new sign-in. And
// nobody can have signed in to that account in the cluster yet. That is no fault of the container that it gets now. It stays there and
// says what it needs, as it did before, and is not taken out again.
func TestWhoGetsNoAnswerKeepsItsContainer(t *testing.T) {
	now := time.Now().UTC()
	lasts := map[string]string{
		"it was answered":            "",
		"its account is at its end":  fmt.Sprintf(limited, now.Format(time.RFC3339Nano), now.Add(5*time.Hour).Unix()),
		"its account wants a person": fmt.Sprintf(ended, now.Format(time.RFC3339Nano)),
	}
	for what, last := range lasts {
		for _, signed := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s and signed in there is %v", what, signed), func(t *testing.T) {
				m := newMovers(t)
				if signed {
					m.signsIn(m.r, "work", "max")
				}
				m.lead()
				m.works("ada", m.clones("ada"))
				m.says("ada", "remember pear", "noted")
				m.r.mu.Lock()
				d := m.r.wantedLocked("ada")
				d.moves.Stays = true // it ran beside Agenity
				m.r.mu.Unlock()
				path, is := m.r.recordOf(d)
				if !is {
					t.Fatal("it has no record")
				}
				f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o600)
				if err == nil && last != "" {
					_, err = f.WriteString(last + "\n")
				}
				if err != nil {
					t.Fatal(err)
				}
				_ = f.Close()
				m.r.Shutdown(5 * time.Second)

				byDefault(t)
				m.starts(false)
				m.watches()
				bring(t, m.r)
				there := func() (id string) {
					m.r.mu.Lock()
					defer m.r.mu.Unlock()
					if d := m.r.wantedLocked("ada"); d.state == stateRuns && d.far != nil && (d.far.Begun || d.far.Asks) {
						return d.far.ID
					}
					return ""
				}
				m.looks("it is there", func() bool { return there() != "" })
				was := there()
				for limit := time.Now().Add(2 * time.Second); time.Now().Before(limit); time.Sleep(50 * time.Millisecond) {
					m.look()
				}
				if is := there(); is != was {
					t.Errorf("it had the container %q, and now %q", was, is)
				}
				if d := m.one("ada"); d.behind != "" || d.moves.Failed != 0 {
					t.Errorf("it is %q after %d tries", d.behind, d.moves.Failed)
				}
				asks := m.r.SignInsThere("")
				if waits := slices.ContainsFunc(asks, func(a SignInThere) bool { return slices.Contains(a.Waits, "ada") }); waits == signed {
					t.Errorf("the page asks %+v", asks)
				}
			})
		}
	}
}

// Its account, its money or its model can be at the end when it gets its container, or a moment later. It stays in it with each of
// them, and is there when that is over. Only when its program does not run it has no container.
func TestWhoIsHaltedKeepsItsContainer(t *testing.T) {
	for _, kind := range []string{HaltSignIn, HaltLimit, HaltModel, HaltPlan, HaltDay, HaltMoney, "refused"} {
		t.Run(kind, func(t *testing.T) {
			m := newMovers(t)
			m.signsIn(m.r, "work", "max")
			m.lead()
			m.works("ada", m.clones("ada"))
			m.says("ada", "remember pear", "noted")
			m.r.mu.Lock()
			m.r.wantedLocked("ada").moves.Stays = true // it ran beside Agenity
			m.r.mu.Unlock()
			m.r.Shutdown(5 * time.Second)

			byDefault(t)
			m.starts(false)
			m.watches()
			bring(t, m.r)
			halted := func(is bool) (id string) {
				m.r.mu.Lock()
				defer m.r.mu.Unlock()
				d := m.r.wantedLocked("ada")
				if d.state != stateRuns || d.far == nil || !d.far.Begun && !d.far.Asks {
					return ""
				}
				until := time.Now().Add(time.Hour)
				switch d.halt, d.refused = nil, ""; {
				case is && kind == "refused":
					d.refused = "the model does not answer"
				case is:
					d.halt = &Halt{Kind: kind, Until: &until, at: time.Now()}
				}
				return d.far.ID
			}
			was := ""
			m.looks("it is there", func() bool { was = halted(true); return was != "" })
			for limit := time.Now().Add(time.Second); time.Now().Before(limit); time.Sleep(50 * time.Millisecond) {
				halted(true)
				m.look()
			}
			if is := halted(false); is != was {
				t.Fatalf("it had the container %q, and now %q", was, is)
			}
			if d := m.one("ada"); d.behind != "" || d.moves.Failed != 0 {
				t.Errorf("it is %q after %d tries", d.behind, d.moves.Failed)
			}
			m.looks("nothing of the move is left", m.settled("ada", "kubernetes"))
			m.says("ada", "what do you know", "ada knows [pear]")
		})
	}
}

// Who got no container as often as it is tried is tried again with the next start of Agenity: what was wrong can be repaired with it.
func TestWhoGotNoContainerIsTriedAgainAfterAStart(t *testing.T) {
	m := newMovers(t)
	m.signsIn(m.r, "work", "max")
	m.lead()
	m.works("ada", m.clones("ada"))
	m.says("ada", "remember pear", "noted")
	m.r.mu.Lock()
	m.r.wantedLocked("ada").moves.Stays = true // it ran beside Agenity
	m.r.mu.Unlock()
	m.r.Shutdown(5 * time.Second)

	byDefault(t)
	write(t, filepath.Join(m.bin, "breaks"), "")
	m.starts(false)
	m.watches()
	ctx, cancel := context.WithCancel(t.Context())
	ends := make(chan struct{})
	go func() { defer close(ends); m.r.BringBack(ctx) }()
	tries := m.r.Limit("", limits.MoveFails)
	later := func() { // the next look is the one after the pause. The clock itself stays: who runs for a minute has arrived
		m.r.mu.Lock()
		defer m.r.mu.Unlock()
		for _, name := range []string{"boss", "ada"} {
			m.r.wantedLocked(name).moves.Later = time.Time{}
		}
	}
	m.ahead = 0
	for n := range tries {
		later()
		m.looks(fmt.Sprintf("they were tried %d times", n+1), func() bool {
			return m.one("ada").moves.Failed == n+1 && m.one("boss").moves.Failed == n+1
		})
	}
	orders := m.ordered()
	later()
	for range 5 {
		m.look()
	}
	if got := m.ordered(); got != orders {
		t.Errorf("it got %d more containers", got-orders)
	}
	if got := m.chat("ada does not run. Each agent has a container of its own"); got != 1 {
		t.Errorf("the person has read it %d times: %q", got, m.heard())
	}
	cancel()
	<-ends
	m.r.Shutdown(5 * time.Second)
	if err := os.Remove(filepath.Join(m.bin, "breaks")); err != nil {
		t.Fatal(err)
	}

	m.ahead = 2 * time.Minute
	m.starts(false)
	m.watches()
	bring(t, m.r)
	m.looks("it runs there", m.settled("ada", "kubernetes"))
	m.says("ada", "what do you know", "ada knows [pear]")
}

// Who ran beside Agenity and does not run any more can commit, push and delete nothing. So no state of its folder keeps it from its container:
// what is too large stays there, and where git is in the middle of something the files go along as they lie.
func TestNoFolderKeepsAnAgentFromItsContainer(t *testing.T) {
	for what, makes := range map[string]func(m *movers, own string){
		"too large": func(m *movers, own string) {
			f, err := os.Create(filepath.Join(own, ".agenity", "tmp.bin"))
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			if err := syscall.Fallocate(int(f.Fd()), 0, 0, (mostLuggage<<10)+1<<20); err != nil {
				t.Fatal(err)
			}
		},
		"a merge": func(m *movers, own string) {
			m.git1(own, "checkout", "-q", "-b", "side")
			write(t, filepath.Join(own, "README.md"), "of the side\n")
			m.git1(own, "commit", "-qam", "side")
			m.git1(own, "checkout", "-q", "-")
			write(t, filepath.Join(own, "README.md"), "of the agent\n")
			m.git1(own, "commit", "-qam", "agent")
			if err := exec.Command("git", "-C", own, "-c", "user.name=x", "-c", "user.email=x@example.org", "merge", "side").Run(); err == nil {
				t.Fatal("the merge has no conflict")
			}
		},
	} {
		t.Run(what, func(t *testing.T) {
			m := newMovers(t)
			m.signsIn(m.r, "work", "max")
			m.lead()
			own := m.clones("ada")
			m.works("ada", own)
			m.says("ada", "remember pear", "noted")
			m.r.mu.Lock()
			m.r.wantedLocked("ada").moves.Stays = true // it ran beside Agenity
			m.r.mu.Unlock()
			m.r.Shutdown(5 * time.Second)
			write(t, filepath.Join(own, ".agenity", "state.md"), "what is open\n")
			write(t, filepath.Join(own, "new.go"), "package new\n")
			makes(m, own)

			byDefault(t)
			m.starts(false)
			m.watches()
			bring(t, m.r)
			m.looks("it runs there", m.settled("ada", "kubernetes"))
			m.says("ada", "what do you know", "ada knows [pear]")
			if got := m.container("ada", "cat .agenity/state.md new.go; ls .agenity"); !strings.HasPrefix(got, "what is open\npackage new\n") || strings.Contains(got, "tmp.bin") {
				t.Errorf("there is %q", got)
			}
			stayed := map[string]string{"too large": ".agenity/tmp.bin", "a merge": "what git keeps there, with each commit that was sent nowhere"}[what]
			if got := m.chat("These files did not go along: " + stayed + ". They are where they were, in " + own); got != 1 {
				t.Errorf("the person has read it %d times: %q", got, m.heard())
			}
			if what == "too large" && !isThere(filepath.Join(own, ".agenity", "tmp.bin")) || !isThere(filepath.Join(own, ".git")) {
				t.Error("something is gone from its old folder")
			}
		})
	}
}

// A computer without podman and Docker, and a cluster in which Agenity may make no containers: nobody starts, and everybody who asks reads
// what is needed. Who ran there before waits, and the person reads that once for all. With the word of whoever runs the installation they
// run there again, and the page says what that means.
func TestWhereNobodyGetsAContainerNoAgentStarts(t *testing.T) {
	m := newMovers(t)
	m.signsIn(m.r, "work", "max")
	m.lead()
	m.works("ada", m.clones("ada"))
	if !m.r.AgentsBeside() {
		t.Error("the installation allows it, and nobody says that agents run beside Agenity")
	}
	m.r.Shutdown(5 * time.Second)

	t.Setenv("CHEPHERD_AGENTS_BESIDE", "")
	if m.r.AgentsBeside() {
		t.Error("no agent can run beside Agenity, and somebody says that they do")
	}
	m.starts(false)
	m.r.PlacesElsewhere(nil)
	m.watches()
	bring(t, m.r)
	for range 5 {
		m.look()
	}
	for _, where := range []struct{ cluster, needs string }{
		{"", "this computer has neither podman nor Docker. Install one of them and start Agenity again"},
		{"10.0.0.1", "this installation may start none in its cluster. Whoever runs it allows that in the Helm chart (elsewhere.kubernetes.enabled)"},
	} {
		t.Setenv("KUBERNETES_SERVICE_HOST", where.cluster)
		for how, starts := range map[string]func() error{
			"a new one": func() error {
				_, _, err := m.r.Spawn(SpawnSpec{Name: "new", AgentSlug: "claude-code", RepoURL: m.git, Team: "crew", ClaudeTokenID: "work", ByPerson: true, Lets: LetsRead})
				return err
			},
			"one that ran before":  func() error { _, err := m.r.StartNow(itDoes, "ada", true, true, LetsRead); return err },
			"one that begins anew": func() error { _, err := m.r.StartNow(itDoes, "ada", false, true, LetsRead); return err },
			"a move":               func() error { return m.r.MoveTo("ada", here, LetsRead) },
		} {
			if err := starts(); err == nil || !strings.Contains(err.Error(), where.needs) {
				t.Errorf("%q, %s: %v", where.cluster, how, err)
			}
		}
		c := m.r.Choices(Order{})
		if at := c.Places[slices.IndexFunc(c.Places, func(p PlaceChoice) bool { return p.ID == here })]; at.Ready || !strings.Contains(at.Missing, where.needs) {
			t.Errorf("%q: the page says %v, %q", where.cluster, at.Ready, at.Missing)
		}
	}
	if all := running(m.r); len(all) != 0 {
		t.Errorf("there run %q", all)
	}
	if got := m.heard(); m.chat("Your agents do not run. Each has a container of its own, and it gets none here: this computer has neither podman nor Docker") != 1 || len(got) != 1 {
		t.Errorf("the person has read %q", got)
	}
	m.r.Shutdown(5 * time.Second)

	t.Setenv("KUBERNETES_SERVICE_HOST", "")
	t.Setenv("CHEPHERD_AGENTS_BESIDE", "1")
	m.starts(false)
	m.r.PlacesElsewhere(nil)
	bring(t, m.r)
	m.looks("they run beside Agenity", func() bool { return m.settled("boss", "")() && m.settled("ada", "")() })
	c := m.r.Choices(Order{})
	if at := c.Places[slices.IndexFunc(c.Places, func(p PlaceChoice) bool { return p.ID == here })]; !at.Ready || !strings.Contains(at.ByItself, "without a container of their own") {
		t.Errorf("the page says %v, %q, %q", at.Ready, at.Missing, at.ByItself)
	}
	if got := besideSays(m.r.containerRuntime); !strings.Contains(got, "AGENITY_AGENTS_BESIDE") || besideSays(&PodmanRuntime{}) != "" {
		t.Errorf("the log says %q", got)
	}
}

// Agenity says what is missing on this computer, and not always the same.
func TestWhatIsMissingForAContainerOnThisComputer(t *testing.T) {
	t.Setenv("CHEPHERD_FORCE_BAREEXEC", "")
	for _, c := range []struct {
		there []string
		why   string
	}{
		{nil, noPodman},
		{[]string{"podman"}, noImage},
		{[]string{"podman", "docker"}, noImage},
		{[]string{"docker"}, noDocker},
	} {
		bin := t.TempDir()
		for _, name := range c.there {
			if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\nexit 1\n"), 0o700); err != nil {
				t.Fatal(err)
			}
		}
		t.Setenv("PATH", bin)
		if bare, is := DetectRuntime().(*BareExecRuntime); !is || bare.Why != c.why {
			t.Errorf("with %q it says %+v", c.there, bare)
		}
	}
}
