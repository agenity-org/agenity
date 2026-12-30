package runtime

import (
	"path/filepath"
	"strings"
	"testing"
)

const someKey = "-----BEGIN OPENSSH PRIVATE KEY-----\nof-somebody\n"

// Whatever the file with a key is called, none goes to the Git server: nothing goes there that the agent has
// not committed. What looks like one stays in the folder, and the agent reads its name.
func TestNoKeyGoesToTheGitServer(t *testing.T) {
	m := newMovers(t)
	own := m.clones("ada")
	m.works("ada", own)
	m.says("ada", "remember pear", "noted")
	known := []string{".env", "production.env", ".envrc", ".npmrc", ".pypirc", "AuthKey_ABC123.p8", "terraform.tfvars", "kubeconfig", "server.pem", "id_ed25519_deploy", "notes-private.txt"}
	other := []string{"kubeconfig.yaml", "auth.json", "client_secret_1.json", "token.txt"}
	for _, name := range known {
		write(t, filepath.Join(own, name), someKey)
	}
	for _, name := range other {
		write(t, filepath.Join(own, name), "{\n  \"token\": \"of-somebody\"\n}\n")
	}
	write(t, filepath.Join(own, "half.go"), "package half\n")
	write(t, filepath.Join(own, "staged.key"), someKey)
	m.git1(own, "add", "staged.key", "token.txt")
	m.signsIn(m.r, "work", "max")
	m.looks("it has moved", m.settled("ada", "kubernetes"))
	for _, id := range strings.Fields(m.git1(m.bare, "cat-file", "--batch-all-objects", "--batch-check=%(objectname)")) {
		if text := m.git1(m.bare, "cat-file", "-p", id); strings.Contains(text, "of-somebody") || strings.Contains(text, "package half") {
			t.Errorf("at the Git server is %s", text)
		}
	}
	briefing := m.container("ada", `cat "$HOME/.claude/CLAUDE.md"`)
	there := "\n" + m.container("ada", "ls -A; cat token.txt half.go")
	for _, name := range append(known, "staged.key") {
		if strings.Contains(there, "\n"+name+"\n") || !strings.Contains(briefing, "- `"+name+"`\n") || !isThere(filepath.Join(own, name)) {
			t.Errorf("%s: its container has %s, and it reads %s", name, there, briefing)
		}
	}
	for _, name := range other {
		if !strings.Contains(there, "\n"+name+"\n") {
			t.Errorf("%s is not in its container: %s", name, there)
		}
	}
	if !strings.Contains(there, "of-somebody") || !strings.Contains(there, "package half\n") {
		t.Errorf("in its container is %s", there)
	}
}
