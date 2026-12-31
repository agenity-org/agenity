package delivery

import (
	"testing"
	"time"
)

// The change of a ticket is outside as long as the main branch does not have it, in whichever way it came there.
func TestWhatTheMainBranchDoesNotHave(t *testing.T) {
	b := newBench(t)
	b.run()
	is := func(when, want string) {
		t.Helper()
		if got := b.rounds.Outside(t.Context(), b.repo, 7, time.Time{}); got != want {
			t.Errorf("%s: %q", when, got)
		}
	}
	onMain := func(message string, files map[string]string) string {
		t.Helper()
		gitIn(t, b.clone, "checkout", "-q", "-B", "main", "origin/main")
		defer gitIn(t, b.clone, "checkout", "-q", "feat/7")
		return b.push("main", message, files)
	}
	git := func(args ...string) { t.Helper(); gitIn(t, b.clone, args...) }
	is("nobody has pushed", "")
	b.ends(b.push("feat/7", "a basket (#7)", map[string]string{"basket": "x\n", "lid": "y\n"}), Green)
	is("only the branch has it", "feat/7")
	if got := b.rounds.Outside(t.Context(), b.repo, 8, time.Time{}); got != "" {
		t.Errorf("another ticket: %q", got)
	}
	if got := b.rounds.Outside(t.Context(), b.repo, 7, time.Now()); got != "" {
		t.Errorf("a pull request brought it in: %q", got)
	}

	// Half of it is not it.
	b.ends(onMain("the basket alone (#1)", map[string]string{"basket": "x\n"}), Green)
	is("main has one of two files", "feat/7")
	// All of it as one new commit, and then somebody goes on with the same file.
	onMain("all of it (#1)", map[string]string{"basket": "x\n", "lid": "y\n"})
	is("as a commit of its own", "")
	onMain("and more (#1)", map[string]string{"lid": "z\n"})
	is("and main has gone on", "")

	git("checkout", "-q", "-B", "feat/7", "origin/main")
	b.ends(b.push("feat/7", "a handle (#7)", map[string]string{"handle": "x\n"}), Green)
	is("more on the branch", "feat/7")
	git("checkout", "-q", "-B", "main", "origin/main")
	git("merge", "-q", "--no-ff", "-m", "Merge feat/7", "feat/7")
	git("push", "-q", "origin", "main")
	git("checkout", "-q", "feat/7")
	is("merged", "")

	b.ends(b.push("feat/7", "a mirror (#7)", map[string]string{"mirror": "x\n"}), Green)
	is("once more", "feat/7")
	git("push", "-q", "origin", "--delete", "feat/7")
	is("nobody wants the branch any more", "")
}
