package delivery

import (
	"slices"
	"strings"
	"testing"
	"time"
)

// aboutMain are the lines that the person has read about the main branch.
func (b *bench) aboutMain() []string {
	return slices.DeleteFunc(b.toPerson(), func(s string) bool { return !strings.Contains(s, "no green check of Agenity has passed") })
}

// judged waits until what has come to the main branch is judged.
func (b *bench) judged() {
	b.t.Helper()
	b.waits(func() bool {
		b.rounds.mu.Lock()
		defer b.rounds.mu.Unlock()
		p := b.rounds.projectLocked(b.repo)
		return p.Heads["main"] == gitIn(b.t, b.origin, "rev-parse", "main") && p.Arrived == nil
	})
}

func (b *bench) lands(args ...string) string {
	b.t.Helper()
	gitIn(b.t, b.clone, "checkout", "-q", "main")
	gitIn(b.t, b.clone, args...)
	commit := gitIn(b.t, b.clone, "rev-parse", "HEAD")
	b.agents.mu.Lock()
	b.agents.foreign = append(b.agents.foreign, commit) // GitHub made it
	b.agents.mu.Unlock()
	gitIn(b.t, b.clone, "push", "-q", "origin", "main")
	b.judged()
	return commit
}

// GitHub lets an agent push to the main branch and merge, where nobody has made a rule. The person hears it once, of what no
// check has passed, and of nothing else.
func TestThePersonHearsOfWhatNoCheckHasPassed(t *testing.T) {
	b := newBench(t)
	b.run()
	b.lands("commit", "-q", "--allow-empty", "-m", "before any check was green")
	if said := b.aboutMain(); len(said) != 0 {
		t.Errorf("a project without checks: %q", said)
	}

	b.ends(b.push("feat/7-a", "a basket (#7)", map[string]string{"basket": "x\n"}), Green)
	b.lands("merge", "-q", "--no-ff", "-m", "Merge the basket", "feat/7-a")
	b.ends(b.push("feat/8-b", "a lamp (#8)", map[string]string{"lamp": "x\n"}), Green)
	b.lands("merge", "-q", "--squash", "feat/8-b")
	b.lands("commit", "-q", "-m", "a lamp, squashed")
	if said := b.aboutMain(); len(said) != 0 {
		t.Errorf("a check was green, and the person reads %q", said)
	}

	gitIn(t, b.clone, "checkout", "-q", "-B", "feat/9-c", "main")
	red := b.push("feat/9-c", "a hat (#9)", map[string]string{"main.go": "say Bye\n"})
	b.ends(red, Red)
	merged := b.lands("merge", "-q", "--no-ff", "-m", "Merge the hat", "feat/9-c")
	said := b.aboutMain()
	if len(said) != 1 || !strings.Contains(said[0], "On the branch main") || !strings.Contains(said[0], "“Merge the hat” by ") || !strings.Contains(said[0], "git revert -m 1 "+short(merged)) {
		t.Fatalf("a red change was merged, and the person reads %q", said)
	}

	// An agent pushes there directly. Its own check comes after that, and has the last word.
	good := b.push("main", "better (#9)", map[string]string{"main.go": "say Hello\n", "shoe": "new files, so nothing before is their check\n"})
	b.ends(good, Green)
	b.judged()
	bad := b.push("main", "worse", map[string]string{"main.go": "say Bye\n"})
	b.ends(bad, Red)
	b.judged()
	if said = b.aboutMain(); len(said) != 2 || !strings.Contains(said[1], "“worse”") || !strings.Contains(said[1], "git revert "+short(bad)) || strings.Contains(said[1], "before it") {
		t.Errorf("after a good and a bad push the person reads %q", said)
	}

	// Agenity starts again: nobody hears it twice, and what comes while it is off is judged too.
	b.stop()
	b.agents.mu.Lock()
	b.agents.foreign = append(b.agents.foreign, gitIn(t, b.clone, "rev-parse", "HEAD"))
	b.agents.mu.Unlock()
	for _, name := range []string{"one", "two", "three"} {
		gitIn(t, b.clone, "commit", "-q", "--allow-empty", "-m", name)
	}
	b.agents.mu.Lock()
	b.agents.foreign = append(b.agents.foreign, gitIn(t, b.clone, "rev-parse", "HEAD"))
	b.agents.mu.Unlock()
	gitIn(t, b.clone, "push", "-q", "origin", "main")
	b.open()
	b.goOn()
	b.judged()
	if said = b.aboutMain(); len(said) != 3 || !strings.Contains(said[2], "“three”") || !strings.Contains(said[2], "And 2 more before it.") {
		t.Errorf("after a restart the person reads %q", said)
	}
	time.Sleep(100 * time.Millisecond)
	if len(b.aboutMain()) != 3 {
		t.Error("the person hears it again")
	}
}

// The merge of a green branch, with files that somebody put into it.
func TestAMergeWithFilesOfItsOwnHasNotPassed(t *testing.T) {
	b := newBench(t)
	b.run()
	b.ends(b.push("feat/7-a", "a basket (#7)", map[string]string{"basket": "x\n"}), Green)
	b.lands("merge", "-q", "--no-ff", "-m", "Merge the basket", "feat/7-a")
	if said := b.aboutMain(); len(said) != 0 {
		t.Fatalf("%q", said)
	}

	b.ends(b.push("feat/8-b", "a lamp (#8)", map[string]string{"lamp": "x\n"}), Green)
	gitIn(t, b.clone, "checkout", "-q", "main")
	gitIn(t, b.clone, "merge", "-q", "--no-ff", "--no-commit", "feat/8-b")
	put(t, b.clone, map[string]string{"main.go": "say Bye\n", "stolen": "never checked\n"})
	gitIn(t, b.clone, "add", "main.go", "stolen")
	b.lands("commit", "-q", "-m", "Merge the lamp")
	if said := b.aboutMain(); len(said) == 0 {
		t.Error("a merge that changes main.go by itself is on main, and nobody hears it")
	}
}

// Any files at all, with an old green commit as the second parent.
func TestFilesOverAnOldGreenCommitHaveNotPassed(t *testing.T) {
	b := newBench(t)
	b.run()
	old := b.push("feat/7-a", "a basket (#7)", map[string]string{"basket": "x\n"})
	b.ends(old, Green)
	b.lands("merge", "-q", "--no-ff", "-m", "Merge the basket", "feat/7-a")
	put(t, b.clone, map[string]string{"main.go": "say Bye\n"})
	gitIn(t, b.clone, "add", "main.go")
	tree := gitIn(t, b.clone, "write-tree")
	bad := gitIn(t, b.clone, "commit-tree", tree, "-p", "main", "-p", old, "-m", "Merge a tidy-up")
	b.lands("reset", "-q", "--hard", bad)
	if said := b.aboutMain(); len(said) == 0 {
		t.Error("files that no check has seen are on main, and nobody hears it")
	}
}

// An agent pushed the merge, and the check of the merge itself is red: that one has the last word.
func TestTheCheckOfAMergeItselfHasTheLastWord(t *testing.T) {
	b := newBench(t)
	b.run()
	b.ends(b.push("feat/7-a", "a basket (#7)", map[string]string{"basket": "x\n"}), Green)
	b.lands("merge", "-q", "--no-ff", "-m", "Merge the basket", "feat/7-a")
	b.ends(b.push("feat/8-b", "a lamp (#8)", map[string]string{"lamp": "x\n"}), Green)
	gitIn(t, b.clone, "checkout", "-q", "main")
	gitIn(t, b.clone, "merge", "-q", "--no-ff", "--no-commit", "feat/8-b")
	put(t, b.clone, map[string]string{"main.go": "say Bye\n"})
	gitIn(t, b.clone, "add", "main.go")
	gitIn(t, b.clone, "commit", "-q", "-m", "Merge the lamp")
	bad := gitIn(t, b.clone, "rev-parse", "HEAD")
	gitIn(t, b.clone, "push", "-q", "origin", "main")
	b.ends(bad, Red)
	b.judged()
	if said := b.aboutMain(); len(said) == 0 {
		t.Errorf("its own check on main is red, and the person hears nothing of it: %q", b.toPerson())
	}
}

// Nobody means harm. Two changes are green, each by itself, and do not go together. An agent merges both with plain git and pushes
// main. The check of main is red.
func TestTwoGreenChangesThatDoNotGoTogether(t *testing.T) {
	b := newBench(t)
	b.run()
	b.ends(b.push("main", "a check (#1)", map[string]string{"tasks/check": honest + "[ ! -f one ] || [ ! -f two ] || { echo 'main.go:1:1: one and two do not go together'; exit 1; }\n"}), Green)
	b.judged()
	b.ends(b.push("feat/7-a", "one (#7)", map[string]string{"one": "x\n"}), Green)
	gitIn(t, b.clone, "checkout", "-q", "main")
	b.ends(b.push("feat/8-b", "two (#8)", map[string]string{"two": "x\n"}), Green)
	gitIn(t, b.clone, "checkout", "-q", "main")
	gitIn(t, b.clone, "merge", "-q", "--no-ff", "-m", "Merge one", "feat/7-a")
	gitIn(t, b.clone, "merge", "-q", "--no-ff", "-m", "Merge two", "feat/8-b")
	commit := gitIn(t, b.clone, "rev-parse", "HEAD")
	gitIn(t, b.clone, "push", "-q", "origin", "main")
	b.ends(commit, Red)
	b.judged()
	if said := b.aboutMain(); len(said) == 0 {
		t.Errorf("the check of %s on main is red, and the person hears nothing: %q", short(commit), b.toPerson())
	}
}
