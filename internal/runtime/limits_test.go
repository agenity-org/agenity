package runtime

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	goruntime "runtime"
	"strings"
	"syscall"
	"testing"
	"time"
)

// long makes a file of this size. It takes no space on the disk.
func long(t *testing.T, path string, size int64, end string) {
	t.Helper()
	write(t, path, "")
	f, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := f.Truncate(size); err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteAt([]byte(end), size-int64(len(end))); err != nil {
		t.Fatal(err)
	}
}

// An agent can make a file of a terabyte in a moment. The daemon looks at the
// sign-in and into the conversation of each agent again and again.
func TestALongFileOfAnAgentTakesNoMemory(t *testing.T) {
	r := withContainers(t)
	home := os.Getenv("HOME") // the person's; an agent works there
	if err := r.worksIn(home); err != nil {
		t.Fatal(err)
	}
	const giant = 1 << 30
	agents := filepath.Join(r.stateDir, "agents/a/home")
	signedIn(t, r.stateDir, "work")
	long(t, filepath.Join(r.signInFolder("work"), signInFileName), giant, "}")
	long(t, filepath.Join(home, ".claude/projects/-x/talk.jsonl"), giant,
		"\n"+`{"message":{"model":"the-model","usage":{"input_tokens":7}}}`+"\n")
	r.mu.Lock()
	r.info["1"] = &SessionInfo{ID: "1", Name: "a", AgentSlug: "claude-code", ClaudeAccount: "work", AgentHomeDir: agents, Cwd: "/x"}
	r.mu.Unlock()
	takes := func(what string, do func()) {
		t.Helper()
		var before, after goruntime.MemStats
		goruntime.ReadMemStats(&before)
		do()
		goruntime.ReadMemStats(&after)
		if mib := (after.TotalAlloc - before.TotalAlloc) >> 20; mib > 64 {
			t.Errorf("%s takes %d MiB", what, mib)
		}
	}
	takes("the list of the accounts", func() { r.ClaudeAccounts() })
	takes("the list of agents", func() { r.List() })
	if got := r.claudeRuntimeExtras(&SessionInfo{AgentSlug: "claude-code", Cwd: "/x"}); got.Model != "the-model" || got.ContextTokens != 7 {
		t.Errorf("the end of the conversation was not read: %+v", got)
	}
	text := filepath.Join(home, "TEAM.md")
	long(t, text, giant, "x")
	if _, _, err := r.CreateTeam("crew", text, ""); err != nil {
		t.Fatal(err)
	}
	takes("the text of a team", func() {
		if _, _, err := r.TeamText("crew"); err == nil || !strings.Contains(err.Error(), "longer than 1 MiB") {
			t.Errorf("the text of a team: %v", err)
		}
	})
}

func TestAHandoffCopiesUpToALimit(t *testing.T) {
	for size, done := range map[int64]bool{3 * mostOfAFile: true, mostOfATalk + 1: false} {
		r, folder := withContainers(t), t.TempDir()
		info := map[string]*SessionInfo{}
		for _, name := range []string{"from", "to"} {
			i, _, err := r.Spawn(SpawnSpec{Name: name, AgentSlug: "sovereign-shell", Team: "crew", Role: RoleWorker, Cwd: folder})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = r.Stop(name) })
			r.mu.Lock()
			r.info[i.ID].ClaudeUUID = "talk-from"
			r.mu.Unlock()
			info[name] = i
		}
		original, copied := conversation(info["from"], "from"), conversation(info["to"], "from")
		long(t, original, size, "the end")
		_, err := r.Handoff(Doer{}, "from", "to")
		if done {
			if err != nil || mustRead(t, copied) != mustRead(t, original) {
				t.Errorf("a conversation of %d bytes was not copied whole: %v", size, err)
			}
			continue
		}
		if err == nil || !strings.Contains(err.Error(), "longer than 512 MiB") {
			t.Errorf("a conversation of %d bytes: %v", size, err)
		}
		if in, _ := os.ReadDir(filepath.Dir(copied)); len(in) > 0 {
			t.Errorf("a part of it stays: %v", in)
		}
		for _, name := range []string{"from", "to"} {
			if s, _ := r.Get(name); s == nil {
				t.Errorf("%s was stopped for it", name)
			}
		}
	}
}

// The daemon waits at no pipe, and a pipe, a socket or a folder is no file.
func TestOnlyAFileIsAFile(t *testing.T) {
	r := withContainers(t)
	work, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := r.worksIn(work); err != nil {
		t.Fatal(err)
	}
	pipe := filepath.Join(work, "TEAM.md")
	if err := syscall.Mkfifo(pipe, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := r.CreateTeam("crew", pipe, ""); err != nil {
		t.Fatal(err)
	}
	done := make(chan bool)
	go func() {
		defer close(done)
		if b, err := r.ReadFile(pipe); err == nil {
			t.Errorf("a pipe was read: %q", b)
		}
		if _, text, err := r.TeamText("crew"); err == nil {
			t.Errorf("the text of a team is a pipe: %q", text)
		}
		if err := r.SetTeamText("crew", "x"); err == nil {
			t.Error("the text of a team was written into a pipe")
		}
	}()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("the daemon waits at the pipe of an agent")
	}
}

// An agent may be able to change the link that a person named as the state folder.
func TestTheStateFolderIsFoundOnce(t *testing.T) {
	t.Setenv("CHEPHERD_FORCE_BAREEXEC", "1")
	top, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	real, name := filepath.Join(top, "disk/state"), filepath.Join(top, "home/state")
	write(t, filepath.Join(real, "agents/a/home/f"), "of the daemon")
	link(t, real, name)
	r, err := New(name)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(r.Close)
	if r.StateDir() != real || r.InstanceUUID() != instanceUUIDFromStateDir(name) {
		t.Errorf("the state folder is %s, want %s; the containers are named %s, want %s", r.StateDir(), real, r.InstanceUUID(), instanceUUIDFromStateDir(name))
	}
	if err := os.Remove(name); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(name, "agents/a/home/f"), "of an agent")
	if b, err := r.ReadFile(filepath.Join(name, "agents/a/home/f")); err != nil || string(b) != "of the daemon" {
		t.Errorf("a path from before the change: %q, %v", b, err)
	}
	if err := r.addPersonsFolder("/x"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(name, personsFolders)); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the daemon writes into the folder of the agent: %v", err)
	}
}
