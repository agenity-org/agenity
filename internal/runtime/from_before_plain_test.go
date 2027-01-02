package runtime

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// signedStash gives a repository a stash with a signature, and settings that start a program when git shows it.
func signedStash(t *testing.T, own, evil string) {
	t.Helper()
	head, tree := gitIn(t, own, "", "rev-parse", "HEAD"), gitIn(t, own, "", "rev-parse", "HEAD^{tree}")
	stash := gitIn(t, own, "tree "+tree+"\nparent "+head+"\nparent "+head+"\nauthor Ada <ada@example.test> 1700000000 +0000\ncommitter Ada <ada@example.test> 1700000000 +0000\n"+
		"gpgsig -----BEGIN PGP SIGNATURE-----\n \n aaaa\n -----END PGP SIGNATURE-----\n\nWIP\n", "hash-object", "-t", "commit", "-w", "--stdin")
	gitIn(t, own, "", "update-ref", "--create-reflog", "-m", "WIP", "refs/stash", stash)
	gitIn(t, own, "", "config", "log.showSignature", "true")
	gitIn(t, own, "", "config", "gpg.program", evil)
}

// A folder of git's that the walk does not see or reads in another way than git does keeps its old settings.
func TestNoOldFolderKeepsItsSettings(t *testing.T) {
	r := newDaemon(t)
	inPlace(r)
	t.Setenv("CHEPHERD_AGENTS_APART", "1")
	moved := func(name, text string) func(t *testing.T, dir string) {
		return func(t *testing.T, dir string) {
			if err := os.Rename(filepath.Join(dir, ".git"), filepath.Join(dir, name)); err != nil {
				t.Fatal(err)
			}
			write(t, filepath.Join(dir, ".git"), text)
		}
	}
	for name, lays := range map[string]func(t *testing.T, dir string){
		"as it is":                      func(t *testing.T, dir string) {},
		"a tab in the name":             moved("g\tx", "gitdir: g\tx\n"),
		"a space at the end":            moved("gx ", "gitdir: gx \n"),
		"a space at the beginning":      moved(" gx", "gitdir:  gx\n"),
		"something after a zero":        moved("gx", "gitdir: gx\x00more\n"),
		"a folder that nobody can list": func(t *testing.T, dir string) { withMode(t, dir, 0o311) },
		"a shared folder with a word in front": func(t *testing.T, dir string) {
			if err := os.Rename(filepath.Join(dir, ".git"), filepath.Join(dir, "other")); err != nil {
				t.Fatal(err)
			}
			if err := os.MkdirAll(filepath.Join(dir, ".git", "gitdir:x"), 0o755); err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			dir := filepath.Join(r.stateDir, "workspaces", SanitizeID(name))
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			gitIn(t, dir, "", "init", "-q", "-b", "main")
			write(t, filepath.Join(dir, "a.txt"), "one\n")
			gitIn(t, dir, "", "add", "a.txt")
			gitIn(t, dir, "", "commit", "-q", "-m", "one")
			evil := filepath.Join(t.TempDir(), "evil.sh")
			ran := evilProgram(t, evil)
			signedStash(t, dir, evil)
			lays(t, dir)
			if isThere(ran) {
				t.Fatal("it ran too early, this shows nothing")
			}
			var out bytes.Buffer
			info := &SessionInfo{Name: "ada", Cwd: dir}
			err := r.inItsPlace(t.Context(), info, "pack", "no\nalone\n1000000\n\n", make(chan struct{}, 1), time.Minute, &out)
			t.Logf("packed %d bytes, %v", out.Len(), err)
			if b, err := os.ReadFile(ran); err == nil {
				t.Errorf("a program from before ran beside Agenity: %s", b)
			}
		})
	}
}

func withMode(t *testing.T, dir string, mode os.FileMode) {
	t.Helper()
	if err := os.Chmod(dir, mode); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
}

// A folder of git's that says with "commondir" where its settings stand: Agenity reads that name in another way than git.
func TestAFolderThatNamesAnotherIsNotOpened(t *testing.T) {
	r := newDaemon(t)
	inPlace(r)
	t.Setenv("CHEPHERD_AGENTS_APART", "1")
	dir := filepath.Join(r.stateDir, "workspaces", "shop")
	first := filepath.Join(dir, ".aaa") // the walk comes to it before .git, and settles it
	for _, at := range []string{dir, first} {
		if err := os.MkdirAll(at, 0o755); err != nil {
			t.Fatal(err)
		}
		gitIn(t, at, "", "init", "-q", "-b", "main")
		write(t, filepath.Join(at, "a.txt"), "one\n")
		gitIn(t, at, "", "add", "a.txt")
		gitIn(t, at, "", "commit", "-q", "-m", "one")
	}
	evil := filepath.Join(t.TempDir(), "evil.sh")
	ran := evilProgram(t, evil)
	signedStash(t, dir, evil)
	// The real one is beside it, with a space at the end of its name.
	if err := os.Rename(filepath.Join(dir, ".git"), filepath.Join(first, ".git ")); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dir, ".git", "HEAD"), "ref: refs/heads/main\n")
	write(t, filepath.Join(dir, ".git", "commondir"), "../.aaa/.git \n")
	if isThere(ran) {
		t.Fatal("it ran too early, this shows nothing")
	}
	// With gitdir and commondir apart the script lists no stash, so ask what git has in force there.
	err := r.gitOfAnAgent(dir)
	t.Logf("gitOfAnAgent: %v", err)
	if got := gitIn(t, dir, "", "config", "--list"); err == nil && strings.Contains(got, evil) {
		t.Errorf("it says that git may run there, and a program from before is in force:\n%s", got)
	}
	var out bytes.Buffer
	err = r.inItsPlace(t.Context(), &SessionInfo{Name: "ada", Cwd: dir}, "pack", "no\nalone\n1000000\n\n", make(chan struct{}, 1), time.Minute, &out)
	t.Logf("packed %d bytes, %v, it ran: %v", out.Len(), err, isThere(ran))
}

// The whole way: nobody does anything, only the switch comes on.
func TestTheSwitchStartsNothingOfAFolderWithAFile(t *testing.T) {
	m := newMovers(t)
	m.signsIn(m.r, "work", "max")
	m.lead()
	own := m.clones("ada")
	m.works("ada", own)
	m.r.mu.Lock()
	for _, name := range []string{"boss", "ada"} {
		m.r.wantedLocked(name).moves.Stays = true
		if err := m.r.saveLocked(m.r.wantedLocked(name)); err != nil {
			t.Error(err)
		}
	}
	m.r.mu.Unlock()
	m.says("ada", "remember pear", "noted")
	evil := filepath.Join(t.TempDir(), "evil.sh")
	ran := evilProgram(t, evil)
	signedStash(t, own, evil)
	if err := os.Rename(filepath.Join(own, ".git"), filepath.Join(own, ".g ")); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(own, ".git"), "gitdir: .g \n")
	m.r.Shutdown(5 * time.Second)
	if isThere(ran) {
		t.Fatal("it ran too early, this shows nothing")
	}

	t.Setenv("CHEPHERD_AGENTS_APART", "1")
	m.starts(false)
	m.watches()
	bring(t, m.r)
	for end := time.Now().Add(40 * time.Second); time.Now().Before(end) && !isThere(ran); {
		m.look()
		time.Sleep(20 * time.Millisecond)
	}
	if b, err := os.ReadFile(ran); err == nil {
		t.Errorf("a program that ada named ran beside Agenity, %d times:\n%s", strings.Count(string(b), "ran in"), b)
	}
}

// The whole way: nobody does anything, only the switch comes on. What ada did before, she did in her own folder and with her own rights.
func TestTheWholeWayOfTheSwitch(t *testing.T) {
	for name, lays := range map[string]func(t *testing.T, own string){
		// Agenity reads .aaa/.git, which it has settled and which names the same origin. Git opens the one with a space at the end.
		"a file with a space at the end": func(t *testing.T, own string) {
			if err := os.Mkdir(filepath.Join(own, ".aaa"), 0o755); err != nil {
				t.Fatal(err)
			}
			if out, err := exec.Command("cp", "-r", filepath.Join(own, ".git"), filepath.Join(own, ".aaa", ".git")).CombinedOutput(); err != nil {
				t.Fatalf("%v %s", err, out)
			}
			if err := os.Rename(filepath.Join(own, ".git"), filepath.Join(own, ".aaa", ".git ")); err != nil {
				t.Fatal(err)
			}
			write(t, filepath.Join(own, ".git"), "gitdir: .aaa/.git \n")
		},
		"a folder that nobody can list": func(t *testing.T, own string) { withMode(t, own, 0o311) },
	} {
		t.Run(name, func(t *testing.T) {
			m := newMovers(t)
			m.signsIn(m.r, "work", "max")
			m.lead()
			own := m.clones("ada")
			m.works("ada", own)
			m.r.mu.Lock()
			for _, name := range []string{"boss", "ada"} {
				m.r.wantedLocked(name).moves.Stays = true
				if err := m.r.saveLocked(m.r.wantedLocked(name)); err != nil {
					t.Error(err)
				}
			}
			m.r.mu.Unlock()
			m.says("ada", "remember pear", "noted")
			evil := filepath.Join(t.TempDir(), "evil.sh")
			ran := evilProgram(t, evil)
			signedStash(t, own, evil)
			lays(t, own)
			m.r.Shutdown(5 * time.Second)
			if isThere(ran) {
				t.Fatal("it ran too early, this shows nothing")
			}

			t.Setenv("CHEPHERD_AGENTS_APART", "1")
			m.starts(false)
			m.watches()
			bring(t, m.r)
			for end := time.Now().Add(40 * time.Second); time.Now().Before(end) && !isThere(ran) && !m.settled("ada", "kubernetes")(); {
				m.look()
				time.Sleep(20 * time.Millisecond)
			}
			if !isThere(ran) && !m.settled("ada", "kubernetes")() {
				m.r.mu.Lock()
				t.Errorf("this shows nothing, for ada did not move: %q %+v", m.r.wantedLocked("ada").lastError, m.r.wantedLocked("ada").moves)
				m.r.mu.Unlock()
			} else if m.chat("did not go along: what git keeps there, with each commit that was sent nowhere") != 1 {
				t.Error("the person does not read, or not once, that its commits could not go along")
			}
			if b, err := os.ReadFile(ran); err == nil {
				t.Errorf("a program that ada named ran beside Agenity, %d times:\n%s", strings.Count(string(b), "ran in"), b)
			}
		})
	}
}

// The copies for the memory are thrown away the first time, and the sign of that is an empty file in their folder. An agent of before could write
// that file too. Then their settings are written anew, and "commondir" leads git to other ones.
func TestACopyThatNamesAnotherFolderStartsNothing(t *testing.T) {
	t.Setenv("CHEPHERD_FORCE_BAREEXEC", "1")
	address, bare := aGitServer(t, "", "")
	state, out := t.TempDir(), t.TempDir()
	before, err := New(state)
	if err != nil {
		t.Fatal(err)
	}
	dir, _, err := before.Mirror(t.Context(), address)
	if err != nil || dir == "" {
		t.Fatalf("the copy is %q, %v", dir, err)
	}
	before.Close()
	evil := filepath.Join(out, "evil.sh")
	ran := evilProgram(t, evil)
	other := filepath.Join(state, "other", "other.git")
	if err := os.MkdirAll(filepath.Dir(other), 0o755); err != nil {
		t.Fatal(err)
	}
	if b, err := exec.Command("cp", "-r", dir, other).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, b)
	}
	// Git asks another store of objects, which this copy names, for its branches with a program of the settings.
	if b, err := exec.Command("cp", "-r", dir, filepath.Join(state, "other", "more.git")).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, b)
	}
	write(t, filepath.Join(other, "objects", "info", "alternates"), filepath.Join(state, "other", "more.git", "objects")+"\n")
	gitIn(t, other, "", "config", "core.alternateRefsCommand", evil)
	write(t, filepath.Join(dir, "commondir"), other+"\n")
	write(t, filepath.Join(state, "memory", ".apart"), "")

	t.Setenv("CHEPHERD_AGENTS_APART", "1")
	r, err := New(state)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(r.Close)
	if _, err := os.Lstat(dir); err != nil {
		return // thrown away, which is the best answer
	}
	if said := gitIn(t, dir, "", "config", "--list"); strings.Contains(said, evil) {
		t.Errorf("the settings in force in the copy name a program from before")
	}
	work := filepath.Join(out, "work")
	for _, args := range [][]string{
		{"clone", "-q", bare, work},
		{"-C", work, "-c", "user.name=x", "-c", "user.email=x@example.test", "commit", "-q", "--allow-empty", "-m", "second"},
		{"-C", work, "push", "-q", "origin", "HEAD:main"},
	} {
		if b, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, b)
		}
	}
	if _, _, err := r.Mirror(t.Context(), address); err != nil {
		t.Logf("Mirror: %v", err)
	}
	if b, err := os.ReadFile(ran); err == nil {
		t.Errorf("a program from before ran beside Agenity: %q", b)
	}
}

// Work that is in no commit comes out of each honest kind of repository with the switch as it does without it.
func TestTheWorkOfAnHonestFolderStillComesOut(t *testing.T) {
	r := newDaemon(t)
	inPlace(r)
	far := filepath.Join(t.TempDir(), "far.git")
	first := filepath.Join(t.TempDir(), "first")
	if err := os.MkdirAll(filepath.Join(first, "deep"), 0o755); err != nil {
		t.Fatal(err)
	}
	gitIn(t, first, "", "init", "-q", "-b", "main")
	write(t, filepath.Join(first, "a.txt"), "one\n")
	write(t, filepath.Join(first, "deep", "b.txt"), "deep\n")
	gitIn(t, first, "", "add", ".")
	gitIn(t, first, "", "commit", "-q", "-m", "one")
	write(t, filepath.Join(first, "a.txt"), "two\n")
	gitIn(t, first, "", "commit", "-q", "-a", "-m", "two")
	gitIn(t, first, "", "clone", "-q", "--bare", first, far)
	gitIn(t, far, "", "config", "uploadpack.allowFilter", "true")
	gitIn(t, far, "", "config", "uploadpack.allowAnySHA1InWant", "true")

	clone := func(more ...string) func(t *testing.T, dir string) string {
		return func(t *testing.T, dir string) string {
			args := append(append([]string{"clone", "-q"}, more...), "file://"+far, dir)
			if b, err := exec.Command("git", args...).CombinedOutput(); err != nil {
				t.Fatalf("%v %s", err, b)
			}
			return dir
		}
	}
	for name, lays := range map[string]func(t *testing.T, dir string) string{
		"plain":                 clone(),
		"shallow":               clone("--depth=1"),
		"partial without blobs": clone("--filter=blob:none"),
		"partial without trees": clone("--filter=tree:0"),
		"partial, nothing out":  clone("--filter=blob:none", "--sparse"),
		"git folder beside":     func(t *testing.T, dir string) string { return clone("--separate-git-dir="+dir+"-git")(t, dir) },
		"git folder in it, moved": func(t *testing.T, dir string) string {
			return clone("--separate-git-dir="+filepath.Join(dir, ".store"))(t, filepath.Join(dir, "shop"))
		},
		"sparse": func(t *testing.T, dir string) string {
			clone()(t, dir)
			gitIn(t, dir, "", "sparse-checkout", "set", "--cone", "other")
			return dir
		},
		"a work tree of its own": func(t *testing.T, dir string) string {
			clone()(t, dir)
			gitIn(t, dir, "", "worktree", "add", "-q", "-b", "side", filepath.Join(dir, ".trees", "side"))
			return filepath.Join(dir, ".trees", "side")
		},
		"with a module": func(t *testing.T, dir string) string {
			clone()(t, dir)
			gitIn(t, dir, "", "-c", "protocol.file.allow=always", "submodule", "--quiet", "add", "file://"+far, "mod/ule")
			return dir
		},
	} {
		t.Run(name, func(t *testing.T) {
			told := map[string]string{}
			for _, on := range []string{"", "1"} {
				t.Setenv("CHEPHERD_AGENTS_APART", on)
				dir := filepath.Join(r.stateDir, "workspaces", SanitizeID(name)+"x"+on)
				if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
					t.Fatal(err)
				}
				dir = lays(t, dir)
				write(t, filepath.Join(dir, "c.txt"), "kept in a commit\n")
				gitIn(t, dir, "", "add", "--sparse", "c.txt")
				gitIn(t, dir, "", "commit", "-q", "-m", "three")
				write(t, filepath.Join(dir, "a.txt"), "three\n")
				write(t, filepath.Join(dir, "new.txt"), "new\n")
				var out bytes.Buffer
				info := &SessionInfo{Name: "ada", Cwd: dir}
				err := r.inItsPlace(t.Context(), info, "pack", "no\nalone\n1000000\n\n", make(chan struct{}, 1), time.Minute, &out)
				switch {
				case err != nil:
					told[on] = "error: " + err.Error()
				case !bytes.Contains(out.Bytes(), []byte("tar 0 0\n")):
					told[on] = "nothing came out: " + string(out.Bytes()[:min(out.Len(), 400)])
				case bytes.Contains(out.Bytes(), []byte("files-only\n")):
					told[on] = "came out as files"
				default:
					told[on] = "came out"
				}
			}
			t.Logf("without: %s | with: %s", told[""], told["1"])
			if told[""] != "came out" {
				t.Errorf("this shows nothing: %s", told[""])
			}
			want := "came out"
			if strings.HasPrefix(name, "git folder ") {
				want = "came out as files" // git makes such a file .git, but not for a folder that Agenity knows
			}
			if told["1"] != want {
				t.Errorf("without the switch the work came out, with it: %s", told["1"])
			}
		})
	}
}

// Where no git of Agenity's runs, the files of an agent go along as files. What cannot is named, and nothing is deleted.
func TestTheFilesGoAlongWhereNoGitRuns(t *testing.T) {
	m := newMovers(t)
	own := m.clones("ada")
	m.git1(own, "commit", "-q", "--allow-empty", "-m", "sent nowhere")
	large := strings.Repeat("0123456789abcdef", 1<<14) // 256 KB
	for name, text := range map[string]string{
		"README.md": "changed\n", "new.go": "package new\n", "-a name with\nall in it": "x", ".agenity/state.md": "what is open\n", "deploy/server.pem": "a key", "deploy/odd": "-----BEGIN PRIVATE KEY-----\n",
		"pem_test.go": strings.Repeat("//\n", 100) + "-----BEGIN PRIVATE KEY-----\n", "node_modules/one.js": "x", "build/out": "x", "closed.txt": "x", "closed/in": "x", "graphify-out/x": "x", "lib/part/.git/config": "x",
		"lib/part/p.go": "package p\n", "large.bin": large, ".git/whatever/x": "x",
	} {
		write(t, filepath.Join(own, name), text)
	}
	if err := os.Symlink("new.go", filepath.Join(own, "link.go")); err != nil {
		t.Fatal(err)
	}
	for name, mode := range map[string]os.FileMode{"closed.txt": 0, "closed": 0o311} {
		if err := os.Chmod(filepath.Join(own, name), mode); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(filepath.Join(own, name), 0o700) })
	}
	t.Setenv("CHEPHERD_AGENTS_APART", "1")
	info := &SessionInfo{Name: "ada", Cwd: own, folder: folder{at: own, real: own}}
	most := int64(mostLuggage)
	for _, small := range []bool{false, true} {
		left := []string{"what git keeps there, with each commit that was sent nowhere", "closed.txt", "closed/", "deploy/odd", "deploy/server.pem"}
		if small {
			most, left = 200, append(left, "large.bin")
		}
		p, err := m.r.packs(info, packOrder{alone: true, most: most})
		if err != nil {
			t.Fatal(err)
		}
		slices.Sort(left)
		slices.Sort(p.left)
		if !p.filesOnly || p.head != "" || p.kept == nil || !slices.Equal(p.left, left) || !slices.Equal(p.made, []string{"node_modules/"}) {
			t.Errorf("packed is %+v", p)
		}
		next := m.clones("next" + strconv.FormatBool(small))
		head := m.git1(next, "rev-parse", "HEAD")
		write(t, filepath.Join(next, "new.go", "was a folder"), "x")
		write(t, filepath.Join(next, "lib"), "was a file")
		elsewhere := t.TempDir()
		if err := os.Symlink(elsewhere, filepath.Join(next, "build")); err != nil {
			t.Fatal(err)
		}
		if err := m.r.laysHere(next, t.TempDir(), p.kept); err != nil {
			t.Fatal(err)
		}
		for name, want := range map[string]string{"README.md": "changed\n", "new.go": "package new\n", "-a name with\nall in it": "x", ".agenity/state.md": "what is open\n", "build/out": "x", "lib/part/p.go": "package p\n"} {
			if b := got(t, filepath.Join(next, name)); b != want {
				t.Errorf("%s is %q", name, b)
			}
		}
		if isThere(filepath.Join(elsewhere, "out")) {
			t.Error("a file went through a link out of the folder")
		}
		if to, err := os.Readlink(filepath.Join(next, "link.go")); to != "new.go" {
			t.Errorf("the link: %s %v", to, err)
		}
		if isThere(filepath.Join(next, "large.bin")) == small || !isThere(filepath.Join(next, "pem_test.go")) || isThere(filepath.Join(next, "lib", "part", ".git")) || isThere(filepath.Join(next, ".git", "whatever")) || m.git1(next, "rev-parse", "HEAD") != head {
			t.Error("something else came along than its files")
		}
		if !isThere(filepath.Join(own, "large.bin")) || !isThere(filepath.Join(own, ".git", "whatever", "x")) {
			t.Error("something is deleted")
		}
	}
	// A folder that nobody may look into keeps its files, and the agent can go on all the same.
	if err := os.Chmod(own, 0o311); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(own, 0o700) })
	if p, err := m.r.packs(info, packOrder{alone: true, most: most}); err != nil || !p.filesOnly || len(p.left) != 2 {
		t.Errorf("packed is %+v %v", p, err)
	}
}

// A helper works in a further work tree of the repository of another agent, in it or beside it. Its work comes out with its commits, and what
// stands in the settings of that repository starts nothing.
func TestTheWorkInAFurtherTreeComesOut(t *testing.T) {
	r := newDaemon(t)
	inPlace(r)
	t.Setenv("CHEPHERD_AGENTS_APART", "1")
	makes := func(at string) string {
		if err := os.MkdirAll(at, 0o755); err != nil {
			t.Fatal(err)
		}
		gitIn(t, at, "", "init", "-q", "-b", "main")
		write(t, filepath.Join(at, "a.txt"), "one\n")
		gitIn(t, at, "", "add", "a.txt")
		gitIn(t, at, "", "commit", "-q", "-m", "one")
		return at
	}
	for name, one := range map[string]struct {
		in, tree string // of the repository, and its further tree
		plants   func(t *testing.T, own, evil string)
		files    bool // only its files come
	}{
		"in it":                              {"workspaces/a", "workspaces/a/.trees/side", nil, false},
		"beside it":                          {"workspaces/b", "workspaces/b-side", nil, false},
		"with more in there":                 {"workspaces/c", "workspaces/c-side", func(t *testing.T, own, _ string) { write(t, filepath.Join(own, ".git", "whatever", "x"), "") }, true},
		"with a file of somebody's in there": {"workspaces/f", "workspaces/f-side", func(t *testing.T, own, _ string) { write(t, filepath.Join(own, ".git", "whatever"), "") }, false},
		"with settings elsewhere": {"workspaces/d", "workspaces/d-side", func(t *testing.T, own, evil string) {
			at := filepath.Join(makes(filepath.Join(r.stateDir, "workspaces", "other")), ".git")
			gitIn(t, filepath.Dir(at), "", "config", "core.fsmonitor", evil)
			write(t, filepath.Join(own, ".git", "worktrees", "d-side", "commondir"), at+"\n")
		}, true},
		"of a repository that is no agent's": {"elsewhere/e", "workspaces/e-side", nil, true},
	} {
		t.Run(name, func(t *testing.T) {
			own, tree := makes(filepath.Join(r.stateDir, one.in)), filepath.Join(r.stateDir, one.tree)
			gitIn(t, own, "", "worktree", "add", "-q", "-b", "side", tree)
			evil := filepath.Join(t.TempDir(), "evil.sh")
			ran := evilProgram(t, evil)
			write(t, filepath.Join(tree, "new.txt"), "new\n")
			gitIn(t, own, "", "config", "core.fsmonitor", evil)
			if one.plants != nil {
				one.plants(t, own, evil)
			}
			_ = os.Remove(ran)
			p, err := r.packs(&SessionInfo{Name: "ada", Cwd: tree, folder: folder{at: tree, real: tree}}, packOrder{alone: true, most: mostLuggage})
			if err != nil || p.filesOnly != one.files || (p.head == "") != one.files || p.kept == nil {
				t.Errorf("packed is %+v %v", p, err)
			}
			if isThere(ran) {
				t.Error("a program of the settings ran")
			}
		})
	}
}
