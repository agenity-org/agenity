package runtime

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// opened says whether anybody opened one of the files since the last call.
func opened(t *testing.T, files ...string) func() bool {
	t.Helper()
	fd, err := syscall.InotifyInit1(syscall.IN_NONBLOCK | syscall.IN_CLOEXEC)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = syscall.Close(fd) })
	for _, file := range files {
		if _, err := syscall.InotifyAddWatch(fd, file, syscall.IN_OPEN); err != nil {
			t.Fatal(err)
		}
	}
	return func() bool {
		n, err := syscall.Read(fd, make([]byte, 4096))
		if err != nil && !errors.Is(err, syscall.EAGAIN) {
			t.Fatal(err)
		}
		return n > 0
	}
}

// Agenity never opens the file with a sign-in, not to look at it and not to copy it: not when it
// starts, in the background, for an agent, for the page, nor when it cleans up. The kernel says
// so. The claude here only looks whether the file is there.
func TestNobodyOpensASignIn(t *testing.T) {
	for _, mode := range []string{"in containers", "beside the daemon"} {
		t.Run(mode, func(t *testing.T) {
			t.Setenv("HOME", t.TempDir())
			state, store := t.TempDir(), openTestStore(t)
			host := machineSignIn(t)
			signedIn(t, state, "work")
			work := filepath.Join(state, accountsFolder, "work/.claude", signInFileName)
			was := opened(t, host, work)

			r := withFakeClaude(t, state, store)
			r.accountsEvery = 10 * time.Millisecond
			dir := notingClaude(t, strings.Replace(asClaude, `$(cat "$login")`, "max", 1))
			accounts := 1
			if mode == "beside the daemon" {
				inPlace(r)
				accounts = 2
			}
			r.ReapOrphanContainers()
			ctx, cancel := context.WithCancel(context.Background())
			done := make(chan struct{})
			go func() { defer close(done); r.FollowClaudeAccounts(ctx) }()
			for name, pick := range map[string]string{"a": "work", "b": ""} {
				if _, _, err := r.Spawn(SpawnSpec{Name: name, AgentSlug: "claude-code", ClaudeTokenID: pick, Cwd: t.TempDir()}); err != nil {
					t.Fatal(err)
				}
				startOfClaude(t, dir, name)
			}
			later := time.Now().Add(time.Minute) // Claude Code renews them
			for _, file := range []string{host, work} {
				if err := os.Chtimes(file, later, later); err != nil {
					t.Fatal(err)
				}
			}
			for _, id := range []string{"work", hostAccount}[:accounts] {
				until(t, "it is asked about "+id+" again", func() bool {
					is, _ := r.lastState(id)
					_, stamp := r.signInFileOf(id)
					return is.signedIn && is.stamp == stamp
				})
			}
			if _, err := r.Restart(Doer{}, "a"); err != nil {
				t.Fatal(err)
			}
			r.List()
			if all := r.ClaudeAccounts(); len(all) != accounts || all[0].Ended || all[0].Email == "" {
				t.Errorf("the accounts are %+v", all)
			}
			cancel()
			<-done
			if was() {
				t.Error("somebody opened the file with a sign-in")
			}
			for _, file := range []string{host, work} {
				if mustRead(t, file); !was() {
					t.Errorf("the test does not see who opens %s", file)
				}
			}
		})
	}
}
