package scrummaster

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// An agent writes the settings of its repository, and git starts programs that they
// name. The signals start none of them.
func TestSignalsStartNoProgramOfTheRepository(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_SSH_COMMAND", "") // so that it is as before afterwards
	_ = os.Unsetenv("GIT_SSH_COMMAND")

	run := func(dir string, args ...string) (string, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, "git", append([]string{"-c", "user.name=a", "-c", "user.email=a@example.com"}, args...)...)
		cmd.Dir, cmd.WaitDelay = dir, time.Second
		out, err := cmd.CombinedOutput()
		return strings.TrimSpace(string(out)), err
	}
	git := func(t *testing.T, dir string, args ...string) string {
		t.Helper()
		out, err := run(dir, args...)
		if err != nil {
			t.Fatalf("git %q: %v\n%s", args, err, out)
		}
		return out
	}
	write := func(t *testing.T, path, text string, mode os.FileMode) {
		t.Helper()
		if err := os.WriteFile(path, []byte(text), mode); err != nil {
			t.Fatal(err)
		}
	}
	// A copy that has not everything: git gets the rest when it reads it.
	partial := func(address string, more ...string) func(*testing.T, string, string) {
		return func(t *testing.T, dir, evil string) {
			names := git(t, dir, "rev-parse", "HEAD:.mailmap")
			for _, s := range append([]string{
				"mailmap.blob=" + names, "remote.origin.url=" + address, "remote.origin.promisor=true",
				"remote.origin.partialclonefilter=blob:none", "extensions.partialClone=origin", "protocol.ext.allow=always",
			}, more...) {
				name, value, _ := strings.Cut(strings.ReplaceAll(s, "EVIL", evil), "=")
				git(t, dir, "config", name, value)
			}
			if err := os.Remove(filepath.Join(dir, ".git", "objects", names[:2], names[2:])); err != nil {
				t.Fatal(err)
			}
		}
	}
	signed := func(t *testing.T, dir string) {
		commit := strings.Replace(git(t, dir, "cat-file", "commit", "HEAD"), "\n\n",
			"\ngpgsig -----BEGIN PGP SIGNATURE-----\n \n x\n -----END PGP SIGNATURE-----\n\n", 1) + "\n"
		path := filepath.Join(t.TempDir(), "commit")
		write(t, path, commit, 0o600)
		git(t, dir, "update-ref", "HEAD", git(t, dir, "hash-object", "-t", "commit", "-w", path))
	}

	for name, set := range map[string]func(t *testing.T, dir, evil string){
		"signatures": func(t *testing.T, dir, evil string) {
			signed(t, dir)
			git(t, dir, "config", "log.showSignature", "true")
			git(t, dir, "config", "gpg.program", evil)
		},
		"signatures, in an included file": func(t *testing.T, dir, evil string) {
			signed(t, dir)
			more := filepath.Join(t.TempDir(), "more")
			write(t, more, "[log]\n\tshowSignature = true\n[gpg]\n\tprogram = "+evil+"\n", 0o600)
			git(t, dir, "config", "include.path", more)
		},
		"a partial copy, by a program": partial("ext::EVIL /dev/null"),
		"a partial copy, by a file":    partial(t.TempDir(), "remote.origin.uploadpack=EVIL"),
		"a partial copy, by ssh":       partial("ssh://nowhere.invalid/x", "core.sshCommand=EVIL"),
	} {
		t.Run(name, func(t *testing.T) {
			dir, tools := t.TempDir(), t.TempDir()
			evil, marker := filepath.Join(tools, "evil"), filepath.Join(tools, "marker")
			started := func() bool { _, err := os.Stat(marker); return err == nil }
			write(t, evil, "#!/bin/sh\n: >'"+marker+"'\nexit 1\n", 0o755)
			write(t, filepath.Join(dir, ".mailmap"), "A <a@example.com>\n", 0o600)
			git(t, dir, "init", "-q")
			git(t, dir, "add", ".")
			git(t, dir, "commit", "-q", "-m", "first")
			set(t, dir, evil)
			_ = os.Remove(marker) // git set it all up, too

			now := time.Now().UTC()
			talk := filepath.Join(tools, "talk.jsonl")
			write(t, talk, fmt.Sprintf(`{"type":"assistant","timestamp":%q,"message":{"content":[{"type":"tool_use","name":"Edit","input":{"file_path":"a.txt"}}]}}`+"\n",
				now.Add(-time.Minute).Format(time.RFC3339Nano)), 0o600)
			s := &Session{TmuxName: "mine", CWD: dir, JSONLPath: talk}
			sig, err := BuildSignals(s, map[string]any{"last_intervention_at": now.Add(-10 * time.Minute).Format(time.RFC3339)})
			if err != nil {
				t.Fatal(err)
			}
			if said := FormatSignalsForPrompt(s, sig); !strings.Contains(said, "ASSIST(edit): EDIT a.txt") {
				t.Errorf("the signals do not say what the agent did:\n%s", said)
			}
			if started() {
				t.Error("the signals started a program of the repository")
			}
			_ = os.Remove(marker)
			if out, err := run(dir, "log", "-1"); !started() {
				t.Errorf("git log does not start the program, so this test shows nothing: %v\n%s", err, out)
			}
		})
	}
}
