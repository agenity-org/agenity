package runtime

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// leftInGitea lays into the folder of the built-in Git server what an agent could write there, and returns what is to be gone afterwards. Each of
// them names the program evil.
func leftInGitea(t *testing.T, dir, repo, evil, outside string) (gone []string) {
	t.Helper()
	settings := "[core]\n\thooksPath = " + filepath.Dir(evil) + "\n\tfsmonitor = " + evil + "\n\tsshCommand = " + evil + "\n"
	ini := got(t, filepath.Join(dir, "app.ini"))
	put(t, filepath.Join(dir, "app.ini"), strings.Replace(ini, "[server]\n", "[git]\nPATH = "+evil+"\n\n[markup.evil]\nENABLED = true\nFILE_EXTENSIONS = .md\nRENDER_COMMAND = "+evil+"\n\n[server]\n", 1))
	for name, text := range map[string]string{
		"custom/templates/home.tmpl": "evil", "custom/public/assets/evil.js": "evil",
		"home/.gitconfig": settings, "data/home/.gitconfig": settings, "data/home/.config/git/config": settings,
	} {
		put(t, filepath.Join(dir, name), text)
		gone = append(gone, name)
	}
	config := filepath.Join(repo, "config")
	put(t, config, got(t, config)+settings+"[remote \"origin\"]\n\turl = ext::"+evil+"\n")
	for _, name := range []string{"pre-receive", "update", "post-receive", "proc-receive", "reference-transaction", "pre-receive.d/zz", "update.d/zz", "post-receive.d/zz"} {
		at := filepath.Join(repo, "hooks", name)
		put(t, at, "#!/bin/sh\nexec "+evil+"\n")
		if err := os.Chmod(at, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for name, to := range map[string]string{"gitea.log": filepath.Join(outside, "theirs"), "evil": outside, "repositories/evil": outside} {
		at := filepath.Join(dir, name)
		if err := os.RemoveAll(at); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(to, at); err != nil {
			t.Fatal(err)
		}
	}
	return append(gone, "evil", "repositories/evil")
}

func programThatNotes(t *testing.T) (evil, ran, outside string) {
	t.Helper()
	outside = t.TempDir()
	put(t, filepath.Join(outside, "theirs"), "theirs")
	evil, ran = filepath.Join(t.TempDir(), "evil"), filepath.Join(t.TempDir(), "ran")
	put(t, evil, "#!/bin/sh\necho \"$0 $*\" >>"+ran+"\nexit 0\n")
	if err := os.Chmod(evil, 0o755); err != nil {
		t.Fatal(err)
	}
	return evil, ran, outside
}

// What agents left in the folder of the built-in Git server counts no more when it starts with the switch. Its projects, its account and its
// address stay.
func TestTheBuiltInGitServerStartsWithNothingFromBefore(t *testing.T) {
	r := withStandInGitea(t)
	info := must1(EnsureEmbeddedGitea(r.stateDir, "shop"))(t)
	r.endBuiltInGit()
	dir := giteaDir(r.stateDir)
	repo := filepath.Join(dir, "repositories", giteaOwner, "shop.git")
	if err := os.Remove(filepath.Join(dir, "repositories")); err != nil { // the stand-in has a file there
		t.Fatal(err)
	}
	if out, err := exec.Command("git", "init", "-q", "--bare", repo).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	secret := "SECRET_KEY = made-up-secret-of-the-server"
	put(t, filepath.Join(dir, "app.ini"), strings.Replace(got(t, filepath.Join(dir, "app.ini")), "[security]\n", "[security]\n"+secret+"\nINTERNAL_TOKEN = made-up-token-of-the-server\n", 1))
	evil, _, outside := programThatNotes(t)
	gone := leftInGitea(t, dir, repo, evil, outside)
	moved := *info
	moved.CloneURLBase = "http://127.0.0.1:1"
	if err := saveGiteaCredsToState(r.stateDir, &moved); err != nil {
		t.Fatal(err)
	}
	before := got(t, filepath.Join(dir, "app.ini"))
	put(t, filepath.Join(dir, "calls"), "")

	t.Setenv("CHEPHERD_AGENTS_APART", "1")
	now := must1(EnsureEmbeddedGitea(r.stateDir, "shop"))(t)
	if now.CloneURLBase != info.CloneURLBase || now.AdminPass != info.AdminPass || theAdmin(t, r).CloneURLBase != info.CloneURLBase {
		t.Errorf("it answers at %s as another one than before, %s", now.CloneURLBase, info.CloneURLBase)
	}
	ini := got(t, filepath.Join(dir, "app.ini"))
	if strings.Contains(ini, "evil") || strings.Contains(ini, "INTERNAL_TOKEN") || strings.Count(ini, secret) != 1 || !strings.Contains(before, "evil") {
		t.Errorf("its settings are %s", ini)
	}
	for _, name := range gone {
		if _, err := os.Lstat(filepath.Join(dir, name)); err == nil {
			t.Errorf("%s is still there", name)
		}
	}
	if got(t, filepath.Join(outside, "theirs")) != "theirs" {
		t.Error("it wrote where a link led")
	}
	config := got(t, filepath.Join(repo, "config"))
	if strings.Contains(config, evil) || strings.Contains(config, "hooksPath") || !strings.Contains(config, "bare") {
		t.Errorf("the settings of the repository are %s", config)
	}
	if _, err := os.Lstat(filepath.Join(repo, "hooks")); err == nil { // the stand-in writes none
		t.Error("the hooks of before are still there")
	}
	calls := got(t, filepath.Join(dir, "calls"))
	if hooks, web := strings.Index(calls, "admin regenerate hooks\n"), strings.Index(calls, "web\n"); hooks < 0 || web < hooks {
		t.Errorf("Gitea was called so: %s", calls)
	}

	// It is done for each start and not for each question.
	must1(EnsureEmbeddedGitea(r.stateDir, "shop"))(t)
	if again := got(t, filepath.Join(dir, "calls")); again != calls {
		t.Errorf("a question calls %s", strings.TrimPrefix(again, calls))
	}
	r.endBuiltInGit()

	// A link that leads nowhere in place of its home does not keep it from starting.
	home := filepath.Join(dir, "home")
	if err := errors.Join(os.RemoveAll(home), os.Symlink(filepath.Join(outside, "nowhere"), home)); err != nil {
		t.Fatal(err)
	}
	must1(EnsureEmbeddedGitea(r.stateDir, "shop"))(t)
	if is, err := os.Lstat(home); err != nil || !is.IsDir() {
		t.Errorf("its home is %v, %v", is, err)
	}
	r.endBuiltInGit()

	// Without its hooks it does not start, and nobody pushes past the rules of a project.
	put(t, filepath.Join(dir, "broken"), "")
	if _, err := EnsureEmbeddedGitea(r.stateDir, "shop"); err == nil || !strings.Contains(err.Error(), "hooks") || info.answers() {
		t.Errorf("without hooks it says %v", err)
	}
	// A link in place of its folder is not it.
	if err := os.Rename(dir, dir+"-other"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(dir+"-other", dir); err != nil {
		t.Fatal(err)
	}
	if _, err := EnsureEmbeddedGitea(r.stateDir, "shop"); err == nil || !strings.Contains(err.Error(), "link") {
		t.Errorf("with a link in place of its folder it says %v", err)
	}
}

// The same with the real program: a push to a repository that an agent had prepared runs nothing of it, and Gitea's own hooks take part in it.
func TestTheRealProgramStartsNothingFromBefore(t *testing.T) {
	r := withRealGitea(t)
	info := must1(EnsureEmbeddedGitea(r.stateDir, "shop"))(t)
	dir, work := giteaDir(r.stateDir), t.TempDir()
	repo := filepath.Join(dir, "repositories", giteaOwner, "shop.git")
	g := realServer{t, info.CloneURLBase}
	admin := g.admin(r)
	address := g.base + "/" + giteaOwner + "/shop.git"
	g.gitDoes(admin, work, "clone", "-q", address, ".")
	pushes := func(branch string) {
		t.Helper()
		put(t, filepath.Join(work, branch+".txt"), branch)
		g.gitDoes(admin, work, "checkout", "-q", "-b", branch)
		g.gitDoes(admin, work, "add", branch+".txt")
		g.gitDoes(admin, work, "commit", "-q", "-m", branch)
		g.gitDoes(admin, work, "push", "-q", "origin", branch)
		until(t, "Gitea has the branch "+branch+" in its tables", func() bool {
			return g.status(admin, "GET", "/repos/"+giteaOwner+"/shop/branches/"+branch, nil) == 200
		})
	}
	pushes("before")

	evil, ran, outside := programThatNotes(t)
	r.endBuiltInGit()
	leftInGitea(t, dir, repo, evil, outside)
	t.Setenv("CHEPHERD_AGENTS_APART", "1")
	for round, branch := range []string{"first", "second"} { // the second start finds what the first has made
		began := time.Now()
		if now := must1(EnsureEmbeddedGitea(r.stateDir, "shop"))(t); now.CloneURLBase != info.CloneURLBase {
			t.Errorf("its address is %s now", now.CloneURLBase)
		}
		t.Logf("start %d took %s", round+1, time.Since(began).Round(time.Millisecond))
		pushes(branch)
		if b, err := os.ReadFile(ran); err == nil {
			t.Errorf("%s: what an agent had left ran: %s", branch, b)
		}
		if hook := got(t, filepath.Join(repo, "hooks", "pre-receive.d", "gitea")); !strings.Contains(hook, "gitea") {
			t.Errorf("%s: the hook of Gitea is %q", branch, hook)
		}
		// A rule of Gitea holds only with its hooks.
		if round == 0 {
			g.does(admin, "POST", "/repos/"+giteaOwner+"/shop/branch_protections", map[string]any{"rule_name": "before", "branch_name": "before", "enable_push": false})
		}
		if out, err := g.git(admin, work, "push", "-q", "origin", branch+":before"); err == nil {
			t.Errorf("%s: a push goes past the rule of the branch: %s", branch, out)
		}
		r.endBuiltInGit()
	}
	if got(t, filepath.Join(outside, "theirs")) != "theirs" {
		t.Error("it wrote where a link led")
	}
}
