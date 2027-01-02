package runtime

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/places"
)

// onTheScreen is what the terminal of the daemon shows while f runs.
func onTheScreen(t *testing.T, f func()) string {
	t.Helper()
	path, stderr := filepath.Join(t.TempDir(), "screen"), os.Stderr
	screen, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer screen.Close()
	os.Stderr = screen
	defer func() { os.Stderr = stderr }()
	f()
	return got(t, path)
}

// Millions of files take longer than a short command of podman may. The start says before
// it what it waits for, and does not call it failed.
func TestAStartWithVeryManyFilesIsNoFailedOne(t *testing.T) {
	command, reply, limit := TakeBackCommand, places.Replies, takeBackTime
	t.Cleanup(func() { TakeBackCommand, places.Replies, takeBackTime = command, reply, limit })
	TakeBackCommand = []string{"/the/program", "take-back"}
	asPerson(t, os.Getuid()+1, os.Getgid()) // so what lies here is somebody else's
	const (
		before = "Agenity makes you the owner of the files that agents of an earlier version left in "
		failed = "could not change that"
		later  = "The next start of Agenity goes on with those that are left"
	)
	for _, c := range []struct {
		name, unshare string
		limit         time.Duration
		says          []string
		not           []string
	}{
		{"it takes long", "sleep 1", 30 * time.Second, []string{before}, []string{failed, later}},
		{"it takes too long", "exec sleep 20", 300 * time.Millisecond, []string{before, "not done after 0 minutes,", later}, []string{failed}},
		{"it fails", "echo no >&2; exit 1", 30 * time.Second, []string{before, failed}, []string{later}},
	} {
		t.Run(c.name, func(t *testing.T) {
			state := t.TempDir()
			put(t, filepath.Join(state, "agents/ann/home/x"), "")
			done := filepath.Join(t.TempDir(), "done")
			enginesDoing(t, map[string]string{"podman": `[ "$1" = unshare ] || exit 0; ` + c.unshare + `; echo yes > '` + done + `'`})
			places.Replies, takeBackTime = 5*time.Second, c.limit
			r := &Runtime{stateDir: state, containerRuntime: inPodman()}
			if c.name == "it takes long" {
				places.Replies = 200 * time.Millisecond // it is no short command
			}
			said := onTheScreen(t, r.takeBack)
			for _, want := range c.says {
				if !strings.Contains(said, want) {
					t.Errorf("without %q it says %s", want, said)
				}
			}
			for _, wrong := range c.not {
				if strings.Contains(said, wrong) {
					t.Errorf("with %q it says %s", wrong, said)
				}
			}
			if _, err := os.Stat(done); (err == nil) != (c.name == "it takes long") {
				t.Errorf("podman came to its end: %v", err)
			}
		})
	}
	// Nothing is somebody else's: no word, for there is no wait.
	asPerson(t, os.Getuid(), os.Getgid())
	r := &Runtime{stateDir: t.TempDir(), containerRuntime: inPodman()}
	put(t, filepath.Join(r.stateDir, "agents/ann/home/x"), "")
	if said := onTheScreen(t, r.takeBack); said != "" {
		t.Errorf("it says %s", said)
	}
}

// Podman's own words do not always say what is missing when it cannot make the image ready.
// The disk is named only when it is full.
func TestWhyPodmanCannotCopyTheImage(t *testing.T) {
	was := *numbersIn
	t.Cleanup(func() { *numbersIn = was })
	asPerson(t, 1001, 100)
	dir := t.TempDir()
	mine, others, named := filepath.Join(dir, "subuid"), filepath.Join(dir, "subgid"), filepath.Join(dir, "named")
	put(t, named, "eve:100000:65536\n"+personsName()+":200000:65536\n")
	put(t, mine, "eve:100000:65536\n1001:200000:65536\n")
	put(t, others, "eve:100000:65536\n10010:200000:65536\n")
	const disk, numbers = "as much free room on the disk", "you have none in "
	for _, c := range []struct {
		name, podman string
		files        []string
		says, not    string
	}{
		{"the disk is full", "no space left on device", []string{others}, disk, numbers},
		{"no numbers", "cannot set up namespace", []string{mine, others}, numbers + others + ".", disk},
		{"numbers by name", "cannot set up namespace", []string{mine, named}, "cannot set up namespace", numbers},
		{"neither", "something else", []string{mine}, "something else", numbers},
	} {
		*numbersIn = c.files
		enginesDoing(t, map[string]string{"podman": `[ "$1" != create ] || { echo '` + c.podman + `' >&2; exit 125; }`})
		err := inPodman().ready()
		if err == nil || !strings.Contains(err.Error(), c.says) || !strings.Contains(err.Error(), c.podman) || strings.Contains(err.Error(), c.not) {
			t.Errorf("%s: it says %v", c.name, err)
		}
	}
}

// The end of agents that do not listen takes five seconds or more. Without a word a person takes it
// for a program that hangs, and presses Ctrl-C again.
func TestTheEndSaysThatItWaits(t *testing.T) {
	const waits = "Waiting until the agents have ended, 20s at most."
	for _, takes := range []time.Duration{0, 1500 * time.Millisecond} {
		r := newTestRuntime(t, &fakeContainerRuntime{during: func() { time.Sleep(takes) }})
		r.UpsertSessionInfoForTest(&SessionInfo{ID: "one", Name: "ann"})
		if said := onTheScreen(t, func() { r.Shutdown(20 * time.Second) }); strings.Contains(said, waits) != (takes > 0) || strings.Contains(said, "not every agent ended") {
			t.Errorf("the agent takes %s, and it says %s", takes, said)
		}
	}
}

// An agent whose container does not end holds the end of Agenity up only until the limit.
func TestTheEndDoesNotWaitForEver(t *testing.T) {
	ends, ended := make(chan struct{}), make(chan struct{})
	r := newTestRuntime(t, &fakeContainerRuntime{during: func() { <-ends }})
	r.UpsertSessionInfoForTest(&SessionInfo{ID: "one", Name: "ann"})
	go func() { r.Shutdown(100 * time.Millisecond); close(ended) }()
	select {
	case <-ended:
	case <-time.After(20 * time.Second):
		t.Error("it still waits")
	}
	close(ends)
	<-ended
}
