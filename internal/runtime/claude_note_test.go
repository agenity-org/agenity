package runtime

import (
	"os"
	"path/filepath"
	"testing"
)

// The agent keeps its own settings at each start, and the daemon's note wins.
func TestTheNoteLeavesTheAgentsOwnSettings(t *testing.T) {
	const note = `{"bypassPermissionsModeAccepted":true,"hasCompletedOnboarding":true,"oauthAccount":{"id":"new"},"projects":{"/work":{"hasTrustDialogAccepted":true}}}`
	for name, c := range map[string]struct{ has, want string }{
		"no file yet":     {"", note},
		"a broken file":   {`{"mcpServers":`, note},
		"another content": {`null`, note},
		"tool servers and other settings stay": {
			`{"mcpServers":{"x":{"command":"x"}},"numStartups":12345678901234567890}`,
			`{"bypassPermissionsModeAccepted":true,"hasCompletedOnboarding":true,"mcpServers":{"x":{"command":"x"}},"numStartups":12345678901234567890,"oauthAccount":{"id":"new"},"projects":{"/work":{"hasTrustDialogAccepted":true}}}`},
		"what the note says wins, and no mix of two accounts": {
			`{"hasCompletedOnboarding":false,"oauthAccount":{"id":"old","name":"old"}}`, note},
		"other folders and the rest of this one stay": {
			`{"projects":{"/other":{"hasTrustDialogAccepted":false},"/work":{"hasTrustDialogAccepted":false,"mcpServers":{"y":{}}}}}`,
			`{"bypassPermissionsModeAccepted":true,"hasCompletedOnboarding":true,"oauthAccount":{"id":"new"},"projects":{"/other":{"hasTrustDialogAccepted":false},"/work":{"hasTrustDialogAccepted":true,"mcpServers":{"y":{}}}}}`},
		"broken projects": {`{"projects":[1]}`, note},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			from, file := filepath.Join(dir, "note"), filepath.Join(dir, "home", ".claude.json")
			write(t, from, note)
			if c.has != "" {
				write(t, file, c.has)
			} else if err := os.Mkdir(filepath.Dir(file), 0o755); err != nil {
				t.Fatal(err)
			}
			for range 2 { // each start does it again
				if err := MergeClaudeNote(from, file); err != nil {
					t.Fatal(err)
				}
			}
			if got := mustRead(t, file); got != c.want {
				t.Errorf("the agent has\n%s, want\n%s", got, c.want)
			}
			if st, err := os.Stat(file); err != nil || st.Mode().Perm() != 0o600 {
				t.Errorf("the file has the mode %v (%v), want 0600", st.Mode(), err)
			}
			if left, _ := os.ReadDir(filepath.Dir(file)); len(left) != 1 {
				t.Errorf("%d files are there, want one", len(left))
			}
		})
	}
	t.Run("a broken note changes nothing", func(t *testing.T) {
		from, file := filepath.Join(t.TempDir(), "note"), filepath.Join(t.TempDir(), ".claude.json")
		write(t, from, `{`)
		write(t, file, `{"a":1}`)
		if err := MergeClaudeNote(from, file); err == nil {
			t.Error("no error")
		}
		if got := mustRead(t, file); got != `{"a":1}` {
			t.Errorf("the agent has %s", got)
		}
	})
}
