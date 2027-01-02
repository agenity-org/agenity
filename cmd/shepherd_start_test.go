package cmd

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/runtime"
)

// The daemon's own shepherd gets no message while a person has to answer what
// claude-code asks, and when it ends there, nobody waits for it.
func TestTheDaemonsShepherdThatIsNotReadyGetsNothing(t *testing.T) {
	if _, err := os.Stat("/usr/bin/claude"); err == nil {
		t.Skip("a real claude-code lies at /usr/bin/claude and would run in place of the script")
	}
	var recorded map[string][][2]string
	b, err := os.ReadFile("../internal/runtime/testdata/claude_first_questions.json")
	if err != nil || json.Unmarshal(b, &recorded) != nil || len(recorded["2.1.357 two-tool-servers"]) == 0 {
		t.Fatalf("no recording: %v", err)
	}
	dir := t.TempDir()
	for name, text := range map[string]string{
		"question": recorded["2.1.357 two-tool-servers"][0][1],
		"claude":   "#!/bin/sh\n[ \"$1\" = auth ] && { echo '{\"loggedIn\": true}'; exit; }\ncd '" + dir + "'; stty raw -echo min 0 time 20; cat question; cat > keys\n", // it ends after 2 s without a key
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("HOME", t.TempDir())
	t.Setenv("CHEPHERD_FORCE_BAREEXEC", "1")
	rt, err := runtime.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	_, sess, err := rt.Spawn(runtime.SpawnSpec{Name: runFlagScrumMasterName, AgentSlug: "claude-code", Role: runtime.RoleShepherd, Cwd: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rt.Stop(runFlagScrumMasterName) })
	loop := make(chan struct{})
	go func() { bootstrapShepherd(rt, sess); close(loop) }()
	select {
	case <-loop:
	case <-time.After(20 * time.Second):
		t.Error("its loop still runs")
	}
	if b, err := os.ReadFile(filepath.Join(dir, "keys")); err != nil || len(b) > 0 {
		t.Errorf("the shepherd got %q (%v)", b, err)
	}
	for _, info := rt.Get(runFlagScrumMasterName); info != nil; _, info = rt.Get(runFlagScrumMasterName) {
		time.Sleep(20 * time.Millisecond) // its end is still being written into the test's folder
	}
}

// An agent image without the label is from before 0.9.8. No image is no fault only where agents may run without a container, and in a cluster.
func TestDoctorKnowsAnOldAgentImage(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	// The last one stays: podman without the image.
	for _, one := range []struct {
		says      string
		there, ok bool
	}{{"echo 2.1.357", true, true}, {"echo", true, false}, {"echo '<no value>'", true, false}, {"exit 1", false, false}} {
		if err := os.WriteFile(filepath.Join(dir, "podman"), []byte("#!/bin/sh\n"+one.says+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		if c, there := checkAgentImage(); there != one.there || there && c.ok != one.ok || there && !c.ok && c.hint == "" {
			t.Errorf("%s: %+v, there: %v", one.says, c, there)
		}
	}

	t.Setenv("CHEPHERD_AGENTS_BESIDE", "")
	t.Setenv("KUBERNETES_SERVICE_HOST", "")
	if err := os.WriteFile(filepath.Join(dir, "podman"), []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if c, there := checkAgentImage(); !there || c.ok || !strings.Contains(c.hint, "none starts here. Build it with `make agent-image`") {
		t.Errorf("podman without the image: %+v, there: %v", c, there)
	}
	if err := os.Remove(filepath.Join(dir, "podman")); err != nil {
		t.Fatal(err)
	}
	if c, there := checkAgentImage(); !there || c.ok || !strings.Contains(c.hint, "One of these is needed: podman, Docker. Install it") {
		t.Errorf("neither podman nor Docker: %+v, there: %v", c, there)
	}
	t.Setenv("KUBERNETES_SERVICE_HOST", "10.0.0.1")
	if c, there := checkAgentImage(); there {
		t.Errorf("in a cluster: %+v", c)
	}
}
