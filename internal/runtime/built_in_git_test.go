package runtime

import (
	"testing"

	gitea "github.com/agenity-org/agenity/connectors/gitea/server"
)

// The tests of the built-in Git server have the one that comes with Agenity today, and ask it too for what only its own code knows.

// builtIn is that of a state folder.
func builtIn(stateDir string) *gitea.Server { return gitServerHere(stateDir).Server.(*gitea.Server) }

// stands starts it, with a repository of this name unless that is "", and has its address with the login of its administrator.
func stands(t *testing.T, r *Runtime, name string) *gitea.Login {
	t.Helper()
	if _, err := EnsureBuiltInGit(r.stateDir, name); err != nil {
		t.Fatal(err)
	}
	return theAdmin(t, r)
}

// startsAnew is a new start of Agenity: it knows of the server only what is on the disk.
func startsAnew(r *Runtime) {
	ownGits.Lock()
	defer ownGits.Unlock()
	delete(ownGits.of, r.stateDir)
}
