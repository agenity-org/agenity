package runtime

import (
	"bytes"
	"crypto/rand"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// received is a repository that has all of another one, as the copy of a project does that Agenity keeps, and what an agent
// handed in on top of that.
func received(t *testing.T, server string, h Handed, pack []byte) (dir string) {
	t.Helper()
	dir = filepath.Join(t.TempDir(), "received.git")
	git(t, "/", "clone", "-q", "--bare", server, dir)
	if len(pack) == 0 {
		return dir
	}
	cmd := exec.Command("git", "-C", dir, "index-pack", "--stdin", "--fix-thin", "--strict")
	cmd.Stdin = bytes.NewReader(pack)
	if len(h.Roots) > 0 {
		cmd.Args = slices.DeleteFunc(cmd.Args, func(a string) bool { return a == "--strict" })
	}
	if said, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("what came is no pack: %v: %s", err, said)
	}
	return dir
}

// A box gets what lies in the folder of the agent, whether it is in a commit or not, and in the folder nothing changes.
func TestWhatLiesInTheFolderIsHandedIn(t *testing.T) {
	r, dir := aRepository(t)
	big := make([]byte, 3<<20)
	_, _ = rand.Read(big)
	write(t, filepath.Join(dir, "sub", "pic.bin"), string(big))
	write(t, filepath.Join(dir, "gone.txt"), "gone\n")
	write(t, filepath.Join(dir, ".gitignore"), "out/\n")
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-qm", "second")
	pushed := git(t, dir, "rev-parse", "HEAD")
	server := filepath.Join(t.TempDir(), "server.git")
	git(t, "/", "clone", "-q", "--bare", dir, server)

	hand := func(most int, known ...string) (Handed, []byte, error) {
		t.Helper()
		var out bytes.Buffer
		h, err := r.HandsIn(t.Context(), "mine", known, most, &out)
		return h, out.Bytes(), err
	}
	h, pack, err := hand(1<<10, pushed)
	if err != nil || h.Commit != pushed || len(pack) != 0 || !slices.Equal(h.Onto, []string{pushed}) {
		t.Fatalf("where nothing is new it hands in %+v and %d bytes: %v", h, len(pack), err)
	}

	write(t, filepath.Join(dir, "a.txt"), "one\n2\nthree\n")
	git(t, dir, "commit", "-qam", "not pushed")
	write(t, filepath.Join(dir, "b.txt"), "changed\n")
	write(t, filepath.Join(dir, "staged.txt"), "as it was staged\n")
	git(t, dir, "add", "staged.txt")
	write(t, filepath.Join(dir, "staged.txt"), "as it lies there\n")
	write(t, filepath.Join(dir, "sub", "new name\n.txt"), "new\n")
	write(t, filepath.Join(dir, "out", "made.txt"), "git leaves it out\n")
	write(t, filepath.Join(dir, "node_modules", "x", "index.js"), "made again\n")
	write(t, filepath.Join(dir, ".env"), "TOKEN=1\n")
	write(t, filepath.Join(dir, "sub", "server.pem"), "x\n")
	git(t, dir, "add", "sub/server.pem")
	if err := os.Remove(filepath.Join(dir, "gone.txt")); err != nil {
		t.Fatal(err)
	}
	// What an agent writes into its settings starts no program here.
	ran := filepath.Join(t.TempDir(), "ran")
	git(t, dir, "config", "filter.x.clean", "sh -c 'touch "+ran+"; cat'")
	git(t, dir, "config", "core.fsmonitor", "touch "+ran)
	write(t, filepath.Join(dir, ".gitattributes"), "* filter=x\n")
	was := all(t, filepath.Join(dir, ".git"))

	h, pack, err = hand(1<<10, pushed, strings.Repeat("ab", 20))
	if err != nil {
		t.Fatal(err)
	}
	if h.KB > 100 || !slices.Equal(h.Onto, []string{pushed}) {
		t.Errorf("of one large file that is there already %d KB go again, on %v", h.KB, h.Onto)
	}
	if want := []string{".env", "sub/server.pem"}; !slices.Equal(slices.Sorted(slices.Values(h.Left)), want) {
		t.Errorf("it says that %q stay, and not %q", h.Left, want)
	}
	if now := all(t, filepath.Join(dir, ".git")); now != was {
		t.Errorf("the repository of the agent has changed:\n%s\n%s", was, now)
	}
	if _, err := os.Stat(ran); err == nil {
		t.Error("a program of the agent's settings ran")
	}
	at := received(t, server, h, pack)
	if got, want := git(t, at, "ls-tree", "-r", "--name-only", h.Commit), ".gitattributes\n.gitignore\na.txt\nb.txt\nstaged.txt\n\"sub/new name\\n.txt\"\nsub/pic.bin"; got != want {
		t.Errorf("in the commit lie\n%s\nand not\n%s", got, want)
	}
	for name, want := range map[string]string{"a.txt": "one\n2\nthree", "b.txt": "changed", "staged.txt": "as it lies there"} {
		if got := git(t, at, "show", h.Commit+":"+name); got != want {
			t.Errorf("%s is %q and not %q", name, got, want)
		}
	}
	if got := git(t, at, "log", "--format=%s", h.Commit); got != "What is in no commit yet\nnot pushed\nsecond\nfirst" {
		t.Errorf("its history is\n%s", got)
	}

	if again, _, err := hand(1<<10, pushed); err != nil || again.Commit != h.Commit {
		t.Errorf("the same files are another commit the second time: %+v %v", again, err)
	}
	if _, _, err := hand(1 << 10); !errors.As(err, new(TooMuch)) {
		t.Errorf("3 MB with 1 allowed: %v", err)
	}
	r.UpsertSessionInfoForTest(&SessionInfo{ID: "id-mine", Name: "mine", Cwd: filepath.Join(dir, "sub"), folder: folder{at: dir, real: dir}})
	if h, _, err := hand(1<<10, pushed); err != nil || h.Folder != "sub" {
		t.Errorf("it works in %q: %v", h.Folder, err)
	}
	if _, err := r.HandsIn(t.Context(), "nobody", nil, 1, new(bytes.Buffer)); !errors.Is(err, ErrNoPlace) {
		t.Errorf("of an agent that is not there: %v", err)
	}
}

// all is what lies in a folder, with what is in it.
func all(t *testing.T, dir string) string {
	t.Helper()
	out, err := exec.Command("sh", "-c", `cd "$1" && find . -type f | sort | xargs md5sum`, "sh", dir).Output()
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

// In the middle of a merge the files go as they lie there, marks and all: the agent wants to know whether it builds. A copy without its
// history says where that begins.
func TestAMergeInTheMiddleAndAShallowCopy(t *testing.T) {
	r, dir := aRepository(t)
	first := git(t, dir, "rev-parse", "HEAD")
	git(t, dir, "checkout", "-qb", "side")
	write(t, filepath.Join(dir, "a.txt"), "side\n")
	git(t, dir, "commit", "-qam", "side")
	git(t, dir, "checkout", "-q", "main")
	write(t, filepath.Join(dir, "a.txt"), "main\n")
	git(t, dir, "commit", "-qam", "main")
	server := filepath.Join(t.TempDir(), "server.git")
	git(t, "/", "clone", "-q", "--bare", dir, server)
	if out, err := asAgent(dir, "merge", "side"); err == nil {
		t.Fatalf("that merge has no conflict: %s", out)
	}
	var out bytes.Buffer
	h, err := r.HandsIn(t.Context(), "mine", []string{first}, 1<<10, &out)
	if err != nil {
		t.Fatal(err)
	}
	if got := git(t, received(t, server, h, out.Bytes()), "show", h.Commit+":a.txt"); !strings.Contains(got, "<<<<<<<") || !strings.Contains(got, "side") {
		t.Errorf("the file with the conflict is %q", got)
	}

	shallow := filepath.Join(t.TempDir(), "shallow")
	git(t, "/", "clone", "-q", "--depth=1", "file://"+server, shallow)
	write(t, filepath.Join(shallow, "b.txt"), "shallow\n")
	worksIn(r, "mine", shallow)
	tip := git(t, shallow, "rev-parse", "HEAD")
	out.Reset()
	if h, err = r.HandsIn(t.Context(), "mine", []string{first}, 1<<10, &out); err != nil || !slices.Equal(h.Roots, []string{tip}) || len(h.Onto) != 0 {
		t.Errorf("of a copy without its history it says %+v: %v", h, err)
	}
	out.Reset()
	if h, err = r.HandsIn(t.Context(), "mine", []string{tip}, 1<<10, &out); err != nil || len(h.Roots) != 0 || !slices.Equal(h.Onto, []string{tip}) {
		t.Errorf("where Agenity has that commit it says %+v: %v", h, err)
	}
	if got := git(t, received(t, server, h, out.Bytes()), "show", h.Commit+":b.txt"); got != "shallow" {
		t.Errorf("of a copy without its history came %q", got)
	}

	empty := t.TempDir() // a repository without a commit
	git(t, empty, "init", "-q")
	write(t, filepath.Join(empty, "a.txt"), "new\n")
	worksIn(r, "mine", empty)
	out.Reset()
	if h, err = r.HandsIn(t.Context(), "mine", nil, 1<<10, &out); err != nil || h.Commit == "" || out.Len() == 0 {
		t.Errorf("of a repository without a commit it says %+v: %v", h, err)
	}
	worksIn(r, "mine", t.TempDir())
	if _, err = r.HandsIn(t.Context(), "mine", nil, 1<<10, &out); err == nil || !strings.Contains(err.Error(), "no repository") {
		t.Errorf("without a repository it says %v", err)
	}
}
