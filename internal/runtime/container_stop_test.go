// internal/runtime/container_stop_test.go — pins the #258 invariants:
//
//  1. Runtime.Stop invokes containerRuntime.StopContainer with the
//     session's agent name, even when the underlying PTY close
//     succeeds. Pre-#258 the function only closed the PTY which left
//     `podman run --rm` cleanup unreliable (operator counted 19
//     zombies on `podman ps -a`).
//
//  2. Runtime.ReapOrphanContainers calls ListAgentContainers, then
//     StopContainer on every name that ISN'T in the live registry,
//     and SKIPS names that ARE in the registry (no spurious teardown
//     of live agents on chepherd boot).
//
// Refs #258.
package runtime

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/ptyhost/session"
	"github.com/google/uuid"
)

// newTestRuntime constructs a minimally-initialised *Runtime
// sufficient for Stop / ReapOrphanContainers tests — no spawner,
// no vault, no persistence. broadcast() requires r.cond which
// hangs off r.mu so we mint both here.
func newTestRuntime(t *testing.T, cr ContainerRuntime) *Runtime {
	t.Helper()
	rt := &Runtime{
		stateDir:         t.TempDir(),
		containerRuntime: cr,
		sessions:         map[string]*session.Session{},
		byName:           map[string]string{},
		info:             map[string]*SessionInfo{},
		sessionToAgent:   map[string]uuid.UUID{},
	}
	rt.cond = sync.NewCond(&rt.mu)
	return rt
}

// fakeContainerRuntime implements ContainerRuntime for tests. Records
// every StopContainer call + serves a controllable ListAgentContainers
// response.
type fakeContainerRuntime struct {
	mu          sync.Mutex
	stopped     []string
	listReturns []string
	listErr     error
	during      func() // happens while a container stops
}

func (f *fakeContainerRuntime) Name() string     { return "fake" }
func (f *fakeContainerRuntime) Available() error { return nil }
func (f *fakeContainerRuntime) AgentHomeDir(agentName, stateDir string) (string, error) {
	dir := agentHome(agentName, stateDir)
	return dir, os.MkdirAll(dir, 0o755)
}
func (f *fakeContainerRuntime) SpawnArgs(agentName, agentHomeDir, agentSecretsDir, cwd string, mounts []Mount, argv []string, env []string) ([]string, []string) {
	// Its programs run on this machine, so claude-code gets the folders by their names here.
	env = slices.Clone(env)
	for _, m := range mounts {
		if m.At == signInAt { // for the stand-in for Codex, whose link leads there
			env = append(env, "STAND_IN_LOGIN="+m.From)
		}
	}
	for i, kv := range env {
		if name, at, _ := strings.Cut(kv, "="); name == configFolderEnv || name == signInFolderEnv || name == codexHomeEnv {
			for _, m := range append(mounts, Mount{agentHomeDir, "/home/agent", "rw"}) {
				if inside(at, m.At) {
					env[i] = name + "=" + m.From + strings.TrimPrefix(at, m.At)
				}
			}
		}
	}
	return argv, env
}

// #270 — interface compliance; existing tests don't assert on UUID.
func (f *fakeContainerRuntime) SetInstanceUUID(string) {}
func (f *fakeContainerRuntime) StopContainer(name string) error {
	if !ofAnAgent(name) {
		return nil
	}
	f.mu.Lock()
	f.stopped = append(f.stopped, name)
	during := f.during
	f.mu.Unlock()
	if during != nil {
		during()
	}
	return nil
}
func (f *fakeContainerRuntime) ListAgentContainers() ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string{}, f.listReturns...), f.listErr
}
func (f *fakeContainerRuntime) ProbeContainerRunning(string) (bool, string, error) {
	return true, "", nil
}
func (f *fakeContainerRuntime) stoppedNames() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string{}, f.stopped...)
}

// TestStopCallsContainerStop pins the post-#258 invariant: Runtime.Stop
// invokes containerRuntime.StopContainer with the session's agent
// name. Pre-#258 the function returned without touching the container
// layer at all (PTY-close-only).
func TestStopCallsContainerStop(t *testing.T) {
	fcr := &fakeContainerRuntime{}
	rt := newTestRuntime(t, fcr)
	// Register a fake session so Stop has something to look up. The
	// nil *session.Session is fine — Stop's `if s != nil` guards the
	// Close call.
	rt.byName["unit-test-agent"] = "sess-1"
	rt.sessions["sess-1"] = nil
	rt.info["sess-1"] = &SessionInfo{Name: "unit-test-agent"}

	if err := rt.Stop("unit-test-agent"); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	names := fcr.stoppedNames()
	if len(names) != 1 || names[0] != "unit-test-agent" {
		t.Fatalf("expected StopContainer(\"unit-test-agent\") exactly once, got %v", names)
	}
}

// TestReapOrphanContainersSkipsLive pins the post-#258 startup helper:
// only containers whose agent-name is NOT in the live registry get
// torn down. Operators who restart chepherd with running agents must
// not lose them.
func TestReapOrphanContainersSkipsLive(t *testing.T) {
	fcr := &fakeContainerRuntime{
		// Both a live agent AND an orphan container are present.
		listReturns: []string{
			"chepherd-agent-alive-one",
			"chepherd-agent-orphan-one",
			"chepherd-agent-orphan-two",
		},
	}
	rt := newTestRuntime(t, fcr)
	rt.byName["alive-one"] = "sess-A"
	rt.info["sess-A"] = &SessionInfo{Name: "alive-one"}
	reaped := rt.ReapOrphanContainers()
	if reaped != 2 {
		t.Errorf("expected 2 reaped, got %d", reaped)
	}
	names := fcr.stoppedNames()
	if len(names) != 2 {
		t.Fatalf("expected 2 StopContainer calls, got %d (%v)", len(names), names)
	}
	for _, n := range names {
		if n == "alive-one" {
			t.Errorf("orphan reap MUST NOT kill live agents — got %v", names)
		}
		if !strings.HasPrefix(n, "orphan-") {
			t.Errorf("unexpected reaped name %q (wanted orphan-*)", n)
		}
	}
}

// TestReapOrphanContainersNoCrashOnEmpty pins the "no agents to reap"
// case — startup helper must not crash when the operator has zero
// chepherd-agent-* containers (the happy path on a fresh install).
func TestReapOrphanContainersNoCrashOnEmpty(t *testing.T) {
	fcr := &fakeContainerRuntime{listReturns: nil}
	rt := newTestRuntime(t, fcr)
	if got := rt.ReapOrphanContainers(); got != 0 {
		t.Errorf("expected 0 reaped on empty, got %d", got)
	}
}

// The client of podman ends on SIGTERM and leaves the agent to StopContainer, over the
// socket of the machine as on the machine itself. The flag against a health check that
// nobody asked for goes only to a podman of the machine that needs it.
func TestSpawnArgs_TheFlagsOfTheClient(t *testing.T) {
	for _, c := range []struct {
		name, server string // what the podman of the machine says when it is asked
		beside       bool
		health       bool
	}{
		{"on the machine", "4.9.3", false, false},
		{"over the socket, 4.0", "4.0.0", true, true},
		{"over the socket, 5.4", "5.4.2", true, true},
		{"over the socket, 5.5", "5.5.0", true, false},
		{"over the socket, 6.2", "6.2.1", true, false},
		{"over the socket, no answer", "Error: no", true, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			engines(t, c.server, "")
			if c.beside {
				inTheContainer(t)
			}
			args, _ := inPodman().SpawnArgs("ann", t.TempDir(), "", "/w", nil, []string{"agent"}, nil)
			args = args[:slices.Index(args, agentImage)]
			if !slices.Contains(args, "--sig-proxy=false") {
				t.Errorf("it hands signals on: %q", args)
			}
			if got := slices.Contains(args, "--no-healthcheck"); got != c.health {
				t.Errorf("--no-healthcheck: %v, want %v", got, c.health)
			}
		})
	}
}

// An agent that ended by itself leaves its container, and docker gives the name to no
// other one while that is there.
func TestDockerRemovesTheContainerThatIsLeft(t *testing.T) {
	calls := filepath.Join(t.TempDir(), "calls")
	enginesDoing(t, map[string]string{"docker": `echo "$*" >> ` + calls})
	args, _ := (&Containers{engine: engineOf("docker"), instanceUUID: "i"}).SpawnArgs("ann", t.TempDir(), "", "/w", nil, []string{"agent"}, nil)
	name := args[slices.Index(args, "--name")+1]
	if got, _ := os.ReadFile(calls); !slices.Contains(strings.Split(string(got), "\n"), "rm -f "+name) {
		t.Errorf("before it starts %s, docker was told:\n%s", name, got)
	}
}

// An agent has 5 seconds between its first SIGTERM and SIGKILL, in every way in which it
// ends. `docker stop` is short only where docker's client has handed the signal on and
// stayed for them.
func TestDockerGivesAnAgentItsTime(t *testing.T) {
	box := t.TempDir()
	calls := filepath.Join(box, "calls")
	enginesDoing(t, map[string]string{"docker": "[ \"$1\" = stop ] && echo \"$3 $4\" >> " + calls + "; [ \"$1\" != ps ] || echo chepherd-agent-i-orphan"})
	rt := newTestRuntime(t, &Containers{engine: engineOf("docker"), instanceUUID: "i"})
	rt.instanceUUID = "i"
	for _, c := range []struct{ name, client string }{
		{"stays", `trap "" TERM; : > ready; sleep 30`},
		{"ends-at-once", `: > ready; exec sleep 30`}, // as docker 27.0
		{"has-ended", `: > ready`},
	} {
		dir := t.TempDir()
		s, err := session.New(c.name, session.Spec{Command: []string{"/bin/sh", "-c", c.client}, Cwd: dir})
		if err != nil {
			t.Fatal(err)
		}
		for limit := time.Now().Add(20 * time.Second); ; time.Sleep(10 * time.Millisecond) {
			if _, err := os.Stat(filepath.Join(dir, "ready")); err == nil {
				break
			} else if time.Now().After(limit) {
				t.Fatal(err)
			}
		}
		if c.name == "has-ended" {
			<-s.Done()
		}
		rt.sessions[c.name], rt.byName[c.name], rt.info[c.name] = s, c.name, &SessionInfo{Name: c.name}
		if err := rt.Stop(c.name); err != nil {
			t.Error(err)
		}
	}
	rt.ReapOrphanContainers() // what an Agenity that was killed left
	want := "1 chepherd-agent-i-stays\n5 chepherd-agent-i-ends-at-once\n5 chepherd-agent-i-has-ended\n5 chepherd-agent-i-orphan\n"
	if got, _ := os.ReadFile(calls); string(got) != want {
		t.Errorf("docker stop had these seconds:\n%swant:\n%s", got, want)
	}
}
