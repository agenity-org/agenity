package runtime

import (
	"errors"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// A person can move an agent and give it another name while one of its calls is under way.
// It is the same agent after both: it is in its new team with its role there, what it
// starts is its own, and a repository that nobody trusts yet is asked about all the same.
func TestAnAgentThatIsRenamedAndMoved(t *testing.T) {
	p := newPlace(t)
	r := p.daemon()
	work := t.TempDir()
	inner := filepath.Join(work, "inner")
	write(t, filepath.Join(inner, ".git", "HEAD"), "ref: refs/heads/main\n")
	write(t, filepath.Join(inner, ".claude", "settings.json"), `{"hooks":{"Stop":[{"hooks":[{"type":"command","command":"x"}]}]}}`)
	by := Caller{Name: "boss", ID: p.start(r, SpawnSpec{Name: "boss", Team: "crew", Role: "tech-lead", Cwd: work}).AgentID}
	join(t, r, "boss", "others", "reviewer", "")
	ok(t, r.Rename(Doer{}, "boss", "chief"))
	if !r.LeaveTeam("chief", "crew") {
		t.Fatal("it was not in its first team")
	}
	p.start(r, SpawnSpec{Name: "boss", Team: "crew", Role: "tech-lead", Cwd: t.TempDir()})

	me, known := r.StandingOf(by)
	if !known || me.Team != "others" || !slices.Equal(me.Teams, []string{"others"}) || me.Leads() || !me.Is(RoleMemberReviewer) {
		t.Errorf("the caller is %+v, %v", me, known)
	}
	kid := SpawnSpec{Name: "kid", AgentSlug: "claude-code", Cwd: inner, Team: me.Team}
	var asks *NotTrusted
	if _, _, err := r.SpawnFor(by, kid); !errors.As(err, &asks) || asks.Folder != inner {
		t.Fatalf("it starts one in a repository that nobody trusts: %v", err)
	}
	if _, known := r.Standing("kid"); known {
		t.Error("the new one is there all the same")
	}
	ok(t, r.TrustFolder(inner))
	_, _, err := r.SpawnFor(by, kid)
	ok(t, err)
	for when, r := range map[string]*Runtime{"now": r, "after a new start": p.next()} {
		its, _ := r.Standing("kid")
		chief, _ := r.Standing("chief")
		boss, _ := r.Standing("boss")
		if !chief.Started(its) || boss.Started(its) || its.Team != "others" {
			t.Errorf("%s: chief started it: %v, the new boss: %v, it is in %q", when, chief.Started(its), boss.Started(its), its.Team)
		}
		if chief.Team != "others" || chief.Leads() || !boss.Leads() {
			t.Errorf("%s: chief is %+v, the new boss %+v", when, chief, boss)
		}
	}
}

// A new agent can get the old name of one that was renamed and still works. With the same
// container podman would end that one, and with the same folders the new one would have its
// conversations, and take its sign-in and its settings away.
func TestANewAgentWithTheOldNameOfAnother(t *testing.T) {
	r := withContainers(t)
	runs, ends := filepath.Join(t.TempDir(), "runs"), filepath.Join(t.TempDir(), "ends")
	podman, err := exec.LookPath("podman")
	ok(t, err)
	write(t, podman, `#!/bin/sh
case "$1" in
run)
	while [ "$1" != --name ]; do shift; done
	echo "$2" >> `+runs+`
	exec sleep 60 ;;
inspect) printf 'running\t\n' ;;
ps) cat `+runs+` ;;
stop) for last; do :; done; echo "$last" >> `+ends+` ;;
esac
`)
	start := func(name string) *SessionInfo {
		t.Helper()
		_, s, err := r.Spawn(SpawnSpec{Name: name, AgentSlug: "claude-code", ClaudeTokenID: connected(t, r, "work"), Cwd: t.TempDir(), ByPerson: true})
		ok(t, err)
		_, info := r.Get(name)
		if s == nil || info == nil {
			t.Fatalf("%s does not run", name)
		}
		return info
	}
	// what one agent has on the machine, for itself alone
	own := func(place string) map[string]string {
		all := map[string]string{}
		for _, dir := range []string{"agents", "sessions"} {
			for name, body := range files(t, filepath.Join(r.stateDir, dir, place)) {
				all[dir+"/"+name] = body
			}
		}
		signIns, _ := filepath.Glob(filepath.Join(r.stateDir, "agents", place, "secrets", "*"))
		all["where its sign-in lies"] = strings.Join(signIns, " ")
		return all
	}
	first := start("worker")
	write(t, filepath.Join(first.AgentHomeDir, "notes"), "of the first")
	before := own("worker")
	ok(t, r.Rename(Doer{}, "worker", "frontend"))
	second := start("worker")
	ok(t, r.Rename(Doer{}, "worker", "backend"))
	third := start("worker")
	if first.AgentHomeDir == second.AgentHomeDir || second.AgentHomeDir == third.AgentHomeDir || first.AgentHomeDir == third.AgentHomeDir {
		t.Errorf("two have the same home: %s, %s, %s", first.AgentHomeDir, second.AgentHomeDir, third.AgentHomeDir)
	}
	time.Sleep(200 * time.Millisecond) // old folders of a sign-in are removed in the background
	if after := own("worker"); len(before) < 3 || !maps.Equal(before, after) {
		t.Errorf("the first agent had\n%v, and now\n%v", before, after)
	}
	until(t, "three containers", func() bool { b, _ := os.ReadFile(runs); return strings.Count(string(b), "\n") == 3 })
	if got := mustRead(t, runs); got != "chepherd-agent-worker\nchepherd-agent-worker-2\nchepherd-agent-worker-3\n" {
		t.Errorf("the containers are\n%s", got)
	}
	r.instanceUUID = "" // as that of the engine here
	if n := r.ReapOrphanContainers(); n != 0 {
		t.Errorf("%d containers of agents that work are taken for left ones: %s", n, mustRead(t, ends))
	}
	// An agent that really has such a name, and one after the first is gone.
	if fourth := start("worker-2"); fourth.AgentHomeDir == second.AgentHomeDir {
		t.Error("worker-2 has the home of the second worker")
	}
	ok(t, r.Stop("frontend"))
	ok(t, r.Stop("worker"))
	if got := mustRead(t, ends); got != "chepherd-agent-worker\nchepherd-agent-worker-3\n" {
		t.Errorf("the containers that were ended are\n%s", got)
	}
	if again := start("worker"); again.AgentHomeDir != third.AgentHomeDir {
		t.Errorf("the home of one that is gone goes to the next of its name: %s", again.AgentHomeDir)
	}
	ok(t, r.Stop("backend")) // it had worker-2
	ok(t, r.Rename(Doer{}, "worker", "other"))
	fifth := start("worker")
	home := func(place string) string { return filepath.Join(r.stateDir, "agents", place, "home") }
	if fifth.AgentHomeDir == home("worker-2") {
		t.Error("it got what an agent of another name left")
	}
	// It is stopped and started again under its name, and has its home with all that is in it.
	write(t, filepath.Join(fifth.AgentHomeDir, "notes"), "of the fifth")
	for range 2 {
		ok(t, r.Stop("worker"))
		if again := start("worker"); again.AgentHomeDir != fifth.AgentHomeDir {
			t.Errorf("its home was %s, and is %s", fifth.AgentHomeDir, again.AgentHomeDir)
		}
	}
}

// Agenity is told to end while an agent starts whose container does not have its name. That
// one is ended, and not the one of the agent that was renamed.
func TestAgenityEndsWhileANewAgentWithAnOldNameStarts(t *testing.T) {
	r := withContainers(t)
	ends := filepath.Join(t.TempDir(), "ends")
	podman, err := exec.LookPath("podman")
	ok(t, err)
	write(t, podman, "#!/bin/sh\ncase \"$1\" in\nrun) exec sleep 60 ;;\ninspect) printf 'running\\t\\n' ;;\nstop) for last; do :; done; echo \"$last\" >> "+ends+" ;;\nesac\n")
	spec := SpawnSpec{Name: "worker", AgentSlug: "claude-code", ClaudeTokenID: connected(t, r, "work"), Cwd: t.TempDir(), ByPerson: true}
	_, _, err = r.Spawn(spec)
	ok(t, err)
	ok(t, r.Rename(Doer{}, "worker", "frontend"))
	r.mu.Lock()
	r.gitAccess = func(string, []GitProviderKind) []string { // asked in the middle of a start
		r.mu.Lock()
		defer r.mu.Unlock()
		r.stopping = true
		return nil
	}
	r.mu.Unlock()
	spec.GitAccess = true
	if _, _, err = r.Spawn(spec); !errors.Is(err, errStopping) {
		t.Fatalf("the start gives %v", err)
	}
	if got := mustRead(t, ends); got != "chepherd-agent-worker-2\n" {
		t.Errorf("ended were\n%s", got)
	}
}

// Versions before 0.12.2 gave both the same home. They come back, each in its own container.
func TestTwoAgentsWithOneHomeFromBefore(t *testing.T) {
	r := &Runtime{stateDir: t.TempDir(), desired: map[string]*desired{}}
	for _, name := range []string{"frontend", "worker"} {
		r.desired[name] = &desired{id: name, home: "worker", spec: SpawnSpec{Name: name}}
	}
	places := []string{}
	for range 2 { // and at the next start of Agenity it is the same
		for _, name := range []string{"frontend", "worker"} {
			d := r.desired[name]
			d.place = r.placeLocked(d)
			ok(t, os.MkdirAll(filepath.Join(r.stateDir, "agents", d.place), 0o700))
			places = append(places, d.place)
		}
		for _, d := range r.desired {
			d.place = ""
		}
	}
	if want := []string{"worker", "worker-2", "worker", "worker-2"}; !slices.Equal(places, want) {
		t.Errorf("their places are %q, want %q", places, want)
	}
}
