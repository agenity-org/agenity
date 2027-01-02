package runtime

import (
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/places"
)

// --- KeyringPreflight unit tests ---

func TestKeyringPreflight_ParseKeyUsers_NearLimit(t *testing.T) {
	content := "    0:      4 2/200 36/20000\n 1000:    160 160/200 14432/20000\n"
	res := parseKeyUsers(content, 1000)
	if res == nil {
		t.Fatal("expected result, got nil")
	}
	if res.Used != 160 {
		t.Errorf("used: want 160 got %d", res.Used)
	}
	if res.MaxKeys != 200 {
		t.Errorf("maxKeys: want 200 got %d", res.MaxKeys)
	}
	if !res.Warning {
		t.Error("expected Warning=true at 80% threshold")
	}
	if res.Exceeded {
		t.Error("expected Exceeded=false at 160/200")
	}
}

func TestKeyringPreflight_ParseKeyUsers_Exceeded(t *testing.T) {
	content := "    0:      4 2/200 36/20000\n 1000:    200 200/200 18000/20000\n"
	res := parseKeyUsers(content, 1000)
	if res == nil {
		t.Fatal("expected result, got nil")
	}
	if !res.Exceeded {
		t.Error("expected Exceeded=true at 200/200")
	}
	if !res.Warning {
		t.Error("expected Warning=true when Exceeded")
	}
}

func TestKeyringPreflight_ParseKeyUsers_Healthy(t *testing.T) {
	content := "    0:      4 2/200 36/20000\n 1000:     10 10/200 880/20000\n"
	res := parseKeyUsers(content, 1000)
	if res == nil {
		t.Fatal("expected result, got nil")
	}
	if res.Warning {
		t.Error("expected Warning=false at 5%")
	}
	if res.Exceeded {
		t.Error("expected Exceeded=false at 10/200")
	}
}

func TestKeyringPreflight_ParseKeyUsers_UIDNotFound(t *testing.T) {
	content := "    0:      4 2/200 36/20000\n"
	res := parseKeyUsers(content, 9999)
	if res != nil {
		t.Errorf("expected nil for unknown UID, got %+v", res)
	}
}

func TestKeyringPreflight_ParseKeyUsers_ExactlyAtWarningThreshold(t *testing.T) {
	// 80/100 = exactly 80% — should be Warning=true
	content := "    0:      4 2/200 36/20000\n 2000:     80 80/100 7000/10000\n"
	res := parseKeyUsers(content, 2000)
	if res == nil {
		t.Fatal("expected result, got nil")
	}
	if !res.Warning {
		t.Error("expected Warning=true at exactly 80%")
	}
}

// --- postSpawnContainerCheck unit tests ---

// probeStubRuntime extends fakeContainerRuntime with ProbeContainerRunning.
// We can't embed fakeContainerRuntime directly since it's defined in another
// test file (container_stop_test.go) — use a fresh stub here.
type probeStubRuntime struct {
	running  bool
	slow     int32 // so many questions before it runs
	asked    atomic.Int32
	ociErr   string
	probeErr error
	probed   chan string
	during   func() // happens while podman is asked
}

func (s *probeStubRuntime) Name() string             { return "stub" }
func (s *probeStubRuntime) Available() error         { return nil }
func (s *probeStubRuntime) SetInstanceUUID(_ string) {}
func (s *probeStubRuntime) AgentHomeDir(_, _ string) (string, error) {
	return "/tmp/stub-home", nil
}
func (s *probeStubRuntime) SpawnArgs(_, _, _, _ string, _ []Mount, argv []string, env []string) ([]string, []string) {
	return argv, env
}
func (s *probeStubRuntime) StopContainer(_ string) error           { return nil }
func (s *probeStubRuntime) ListAgentContainers() ([]string, error) { return nil, nil }
func (s *probeStubRuntime) ProbeContainerRunning(name string) (bool, string, error) {
	if s.probed != nil {
		s.probed <- name
	}
	if s.during != nil {
		s.during()
	}
	if n := s.asked.Add(1); s.slow > 0 && n > s.slow {
		return true, "", nil
	}
	return s.running, s.ociErr, s.probeErr
}

func TestPostSpawnContainerCheck_Running_NoInbox(t *testing.T) {
	probed := make(chan string, 1)
	stub := &probeStubRuntime{running: true, probed: probed}
	rt := newTestRuntime(t, stub)

	go rt.postSpawnContainerCheck(&SessionInfo{}, "alpha", 0)
	select {
	case <-probed:
	case <-time.After(time.Second):
		t.Fatal("ProbeContainerRunning not called within 1s")
	}
	time.Sleep(10 * time.Millisecond)

	rt.mu.Lock()
	inbox := rt.humanInbox
	rt.mu.Unlock()
	if len(inbox) != 0 {
		t.Errorf("expected empty inbox for healthy container, got %d entries", len(inbox))
	}
}

func TestPostSpawnContainerCheck_NotRunning_InboxEntry(t *testing.T) {
	probed := make(chan string, 1)
	stub := &probeStubRuntime{
		running: false,
		ociErr:  "EDQUOT: kernel keyring quota exceeded",
		probed:  probed,
	}
	rt := newTestRuntime(t, stub)

	go rt.postSpawnContainerCheck(&SessionInfo{}, "beta", 0)
	select {
	case <-probed:
	case <-time.After(time.Second):
		t.Fatal("ProbeContainerRunning not called within 1s")
	}
	time.Sleep(10 * time.Millisecond)

	rt.mu.Lock()
	inbox := rt.humanInbox
	rt.mu.Unlock()
	if len(inbox) != 1 {
		t.Fatalf("expected 1 inbox entry for failed container, got %d", len(inbox))
	}
	if !strings.Contains(inbox[0].Body, "beta") {
		t.Errorf("inbox body should mention agent name 'beta': %q", inbox[0].Body)
	}
	if !strings.Contains(inbox[0].Body, "EDQUOT") {
		t.Errorf("inbox body should include OCI error: %q", inbox[0].Body)
	}
}

func TestPostSpawnContainerCheck_InspectError_NoInbox(t *testing.T) {
	// The client has ended, and nobody knows its container: no word of a failure.
	probed := make(chan string, 1)
	stub := &probeStubRuntime{
		running:  false,
		probeErr: errors.New("container not found"),
		probed:   probed,
	}
	rt := newTestRuntime(t, stub)

	go rt.postSpawnContainerCheck(&SessionInfo{Exited: true}, "gamma", 0)
	select {
	case <-probed:
	case <-time.After(time.Second):
		t.Fatal("ProbeContainerRunning not called within 1s")
	}
	time.Sleep(10 * time.Millisecond)

	rt.mu.Lock()
	inbox := rt.humanInbox
	rt.mu.Unlock()
	if len(inbox) != 0 {
		t.Errorf("expected no inbox entry for inspect error (transient), got %d", len(inbox))
	}
}

// Whoever stops an agent right after its start is not told that its container
// failed to start, and podman is not asked about a container that is gone.
func TestPostSpawnContainerCheck_StoppedAgent(t *testing.T) {
	for _, during := range []bool{false, true} {
		t.Run(fmt.Sprintf("stopped during the check: %v", during), func(t *testing.T) {
			stub := &probeStubRuntime{probed: make(chan string, 1)}
			rt := newTestRuntime(t, stub)
			first := &SessionInfo{ID: "first", Name: "worker"}
			rt.UpsertSessionInfoForTest(first)
			replace := func() {
				if err := rt.Stop("worker"); err != nil {
					t.Error(err)
				}
				rt.UpsertSessionInfoForTest(&SessionInfo{ID: "second", Name: "worker"})
			}
			if during {
				stub.during = replace
			} else {
				replace()
			}
			rt.postSpawnContainerCheck(first, "worker", 0)
			if asked := len(stub.probed) == 1; asked != during {
				t.Errorf("podman was asked: %v, want %v", asked, during)
			}
			if inbox := rt.Inbox(); len(inbox) != 0 {
				t.Errorf("the person is told about an agent that was stopped: %v", inbox)
			}
		})
	}
}

// Podman's client can end with code 0 although the container never ran. Such an
// agent is taken off the list at once, and this check is all that tells of it.
func TestPostSpawnContainerCheck_ClientEndedWithCodeZero(t *testing.T) {
	rt := newTestRuntime(t, &probeStubRuntime{})
	info := &SessionInfo{ID: "first", Name: "worker"}
	rt.UpsertSessionInfoForTest(info)
	rt.markExited("first")
	if _, there := rt.info["first"]; there {
		t.Fatal("the agent is still on the list, so this test proves nothing")
	}
	rt.postSpawnContainerCheck(info, "worker", 0)
	if inbox := rt.Inbox(); len(inbox) != 1 || !strings.Contains(inbox[0].Body, "failed to start") {
		t.Errorf("the person reads %v, want one line that the container failed to start", inbox)
	}
}

// On a busy machine a container starts later than the first question, also the one of
// an agent that comes back. It has not failed while podman's client is there and names
// no error, also while podman does not know the container or does not answer. After ten
// questions the person hears that it takes long, and then how it went.
func TestPostSpawnContainerCheck_SlowStart(t *testing.T) {
	const slow, unseen, failed = "does not run yet", "cannot see yet whether its container runs", "failed to start"
	unknown := errors.New("no such container")
	for _, c := range []struct {
		what  string
		stub  *probeStubRuntime
		ends  int32 // the client, at this question
		stops int32 // the person the agent, at this question
		asked int32
		reads []string
	}{
		{"it starts slowly", &probeStubRuntime{slow: 4}, 0, 0, 5, nil},
		{"it starts very slowly", &probeStubRuntime{slow: 12}, 0, 0, 13, []string{slow, "runs now"}},
		{"it starts very slowly, and somebody stops it", &probeStubRuntime{slow: 12}, 0, 13, 13, []string{slow}},
		{"podman does not know it yet", &probeStubRuntime{slow: 4, probeErr: unknown}, 0, 0, 5, nil},
		{"podman does not know it for long", &probeStubRuntime{slow: 12, probeErr: unknown}, 0, 0, 13, []string{unseen, "runs now"}},
		{"podman never knows it, and then the client ends", &probeStubRuntime{probeErr: unknown}, 12, 0, 12, []string{unseen, "never saw its container run (no such container)"}},
		{"podman never knows it, and somebody stops it", &probeStubRuntime{probeErr: unknown}, 0, 12, 12, []string{unseen}},
		{"podman never knows it, and the client ends at once", &probeStubRuntime{probeErr: unknown}, 1, 0, 1, nil},
		{"it never runs, and then the client ends", &probeStubRuntime{}, 12, 0, 12, []string{slow, failed}},
		{"podman names an error", &probeStubRuntime{ociErr: "Disk quota exceeded"}, 0, 0, 1, []string{failed}},
		{"the client has ended", &probeStubRuntime{}, 1, 0, 1, []string{failed}},
	} {
		rt := newTestRuntime(t, c.stub)
		info := &SessionInfo{}
		c.stub.during = func() {
			rt.mu.Lock()
			defer rt.mu.Unlock()
			n := c.stub.asked.Load() + 1
			info.Exited, info.stopped = c.ends != 0 && n >= c.ends, c.stops != 0 && n >= c.stops
		}
		rt.postSpawnContainerCheck(info, "worker", 2*time.Millisecond)
		if asked := c.stub.asked.Load(); asked != c.asked {
			t.Errorf("%s: podman was asked %d times, want %d", c.what, asked, c.asked)
		}
		inbox := rt.Inbox()
		if len(inbox) != len(c.reads) {
			t.Errorf("%s: the person reads %v", c.what, inbox)
			continue
		}
		for i, want := range c.reads {
			if !strings.Contains(inbox[i].Body, want) {
				t.Errorf("%s: line %d is %q, without %q", c.what, i, inbox[i].Body, want)
			}
		}
	}
}

// Nobody waits for a podman or docker that hangs.
func TestAnEngineThatHangsIsAnAnswerToo(t *testing.T) {
	was := places.Replies
	places.Replies = 100 * time.Millisecond
	t.Cleanup(func() { places.Replies = was })
	enginesDoing(t, map[string]string{"podman": "exec sleep 20", "docker": "exec sleep 20"})
	for _, engine := range []ContainerRuntime{inPodman(), inDocker()} {
		if runs, _, err := engine.ProbeContainerRunning("ann"); runs || !errors.Is(err, places.ErrNoReply) {
			t.Errorf("%s: %v, %v", engine.Name(), runs, err)
		}
	}
}

// What podman or docker says of a container that it does not know reaches the person.
func TestWhyNobodySeesTheContainer(t *testing.T) {
	enginesDoing(t, map[string]string{
		"podman": `echo "Error: no such object" >&2; exit 125`,
		"docker": `echo "Cannot connect to the Docker daemon" >&2; exit 1`,
	})
	for engine, says := range map[ContainerRuntime]string{inPodman(): "no such object", inDocker(): "Cannot connect"} {
		if runs, _, err := engine.ProbeContainerRunning("ann"); runs || err == nil || !strings.Contains(err.Error(), says) {
			t.Errorf("%s: %v, %v", engine.Name(), runs, err)
		}
	}
}
