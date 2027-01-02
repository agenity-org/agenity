package runtime

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// leadsElsewhere makes a second folder of git's beside the repositories, with settings and hooks that name evil, and lets repo say with the file
// "commondir" that its settings, its hooks, its objects and its branches stand there.
func leadsElsewhere(t *testing.T, dir, repo, evil string) {
	t.Helper()
	other := filepath.Join(dir, "data", "other", "other.git")
	if err := os.MkdirAll(filepath.Dir(other), 0o755); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("cp", "-r", repo, other).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	config := filepath.Join(other, "config")
	put(t, config, got(t, config)+"[core]\n\thooksPath = "+filepath.Join(other, "theirs")+"\n")
	for _, name := range []string{"pre-receive", "update", "post-receive", "reference-transaction"} {
		at := filepath.Join(other, "theirs", name)
		put(t, at, "#!/bin/sh\nexec "+evil+" "+name+"\n")
		if err := os.Chmod(at, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	put(t, filepath.Join(repo, "commondir"), "../../../data/other/other.git\n")
}

// A repository whose settings stand in another folder is not served, and no git runs in it.
func TestARepositoryOfTheServerThatNamesAnotherIsNotServed(t *testing.T) {
	dir := t.TempDir()
	repo := filepath.Join(dir, "repositories", giteaOwner, "shop.git")
	if out, err := exec.Command("git", "init", "-q", "--bare", repo).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	evil, ran, _ := programThatNotes(t)
	leadsElsewhere(t, dir, repo, evil)
	if err := giteaFolderAnew(dir); err != nil {
		t.Fatal(err)
	}
	if isThere(repo) {
		t.Error("it is served")
	}
	if at := filepath.Join(dir, giteaAside, giteaOwner, "shop.git"); !isThere(filepath.Join(at, "commondir")) || !isThere(filepath.Join(at, "HEAD")) {
		t.Error("something of it is deleted")
	}
	if b, err := os.ReadFile(ran); err == nil {
		t.Errorf("a push ran what an agent had left:\n%s", b)
	}
}

// The same with the real Gitea: an ordinary push of a person's project.
func TestTheRealProgramRunsNoHookFromElsewhere(t *testing.T) {
	r := withRealGitea(t)
	info := must1(EnsureEmbeddedGitea(r.stateDir, "shop"))(t)
	dir, work := giteaDir(r.stateDir), t.TempDir()
	repo := filepath.Join(dir, "repositories", giteaOwner, "shop.git")
	g := realServer{t, info.CloneURLBase}
	admin := g.admin(r)
	g.gitDoes(admin, work, "clone", "-q", g.base+"/"+giteaOwner+"/shop.git", ".")

	evil, ran, _ := programThatNotes(t)
	r.endBuiltInGit()
	leadsElsewhere(t, dir, repo, evil)
	t.Setenv("CHEPHERD_AGENTS_APART", "1")
	if now := must1(EnsureEmbeddedGitea(r.stateDir, "shop"))(t); now.CloneURLBase != info.CloneURLBase {
		t.Errorf("its address is %s now", now.CloneURLBase)
	}
	put(t, filepath.Join(work, "a.txt"), "a")
	g.gitDoes(admin, work, "checkout", "-q", "-b", "a")
	g.gitDoes(admin, work, "add", "a.txt")
	g.gitDoes(admin, work, "commit", "-q", "-m", "a")
	if out, err := g.git(admin, work, "push", "-q", "origin", "a"); err != nil {
		t.Logf("the push says %v %s", err, out)
	}
	if b, err := os.ReadFile(ran); err == nil {
		t.Errorf("Gitea ran what an agent had left:\n%s", b)
	}
}

// One repository whose settings nobody can read any more: do the others still have their server?
func TestOneBrokenRepositoryDoesNotStopTheServer(t *testing.T) {
	dir := t.TempDir()
	at := func(name string) string { return filepath.Join(dir, "repositories", giteaOwner, name) }
	makes := func(names ...string) {
		for _, name := range names {
			if out, err := exec.Command("git", "init", "-q", "--bare", at(name)).CombinedOutput(); err != nil {
				t.Fatalf("%v %s", err, out)
			}
		}
	}
	makes("shop.git", "broken.git", "closed.git", "only-read.git", "odd.git")
	breaks := func() { put(t, filepath.Join(at("broken.git"), "config"), "[core\n") }
	breaks()
	put(t, filepath.Join(at("odd.git"), "whatever"), "")
	for _, one := range []struct {
		name string
		mode os.FileMode
	}{{at("closed.git"), 0}, {at("only-read.git"), 0o555}, {at(""), 0o311}} {
		if err := os.Chmod(one.name, one.mode); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(one.name, 0o700) })
	}
	for range 2 { // at the second start nothing more happens
		if err := giteaFolderAnew(dir); err != nil {
			t.Errorf("no project has its server any more: %v", err)
		}
		for name, served := range map[string]bool{"shop.git": true, "broken.git": false, "closed.git": false, "only-read.git": false, "odd.git": false} {
			aside := filepath.Join(dir, giteaAside, giteaOwner, name)
			if isThere(at(name)) != served || isThere(filepath.Join(aside, "HEAD")) == served {
				t.Errorf("%s: served %v, aside %v", name, isThere(at(name)), isThere(aside))
			}
		}
		// Gitea makes the folder anew, for the hooks.
		put(t, filepath.Join(at("odd.git"), "hooks", "update"), "")
	}
	if err := os.RemoveAll(at("broken.git")); err != nil {
		t.Fatal(err)
	}
	makes("broken.git")
	breaks()
	if err := giteaFolderAnew(dir); err != nil {
		t.Error(err)
	}
	if aside := filepath.Join(dir, giteaAside, giteaOwner); !isThere(filepath.Join(aside, "broken.git", "HEAD")) || !isThere(filepath.Join(aside, "broken.git.2", "HEAD")) || isThere(filepath.Join(aside, "odd.git.2")) {
		all, _ := filepath.Glob(filepath.Join(aside, "*"))
		t.Errorf("a second one of a name does not lie beside the first: %q", all)
	}
}

// With the real Gitea: one of two projects cannot be served. The other one goes on, and who opens that one reads why, also after one more start.
func TestTheRealProgramGoesOnWithoutABrokenRepository(t *testing.T) {
	r := withRealGitea(t)
	info := must1(EnsureEmbeddedGitea(r.stateDir, "shop"))(t)
	must1(EnsureEmbeddedGitea(r.stateDir, "broken"))(t)
	g := realServer{t, info.CloneURLBase}
	r.endBuiltInGit()
	put(t, filepath.Join(giteaDir(r.stateDir), "repositories", giteaOwner, "broken.git", "whatever"), "")
	t.Setenv("CHEPHERD_AGENTS_APART", "1")
	for range 2 {
		must1(EnsureEmbeddedGitea(r.stateDir, "shop"))(t)
		admin, work := g.admin(r), t.TempDir()
		g.gitDoes(admin, work, "clone", "-q", g.base+"/"+giteaOwner+"/shop.git", ".")
		if _, _, err := giteaLoginAt(r.stateDir, g.base+"/"+giteaOwner+"/shop.git"); err != nil {
			t.Errorf("the other project: %v", err)
		}
		_, _, err := giteaLoginAt(r.stateDir, g.base+"/"+giteaOwner+"/broken.git")
		if no := refusalOf(err); no == nil || !strings.Contains(no.Words, "does not serve "+giteaOwner+"/broken any more") || !strings.Contains(no.Words, filepath.Join(giteaAside, giteaOwner, "broken.git")) {
			t.Errorf("it says %v", err)
		}
		if err := settleGitea(t.Context(), r.stateDir); err != nil {
			t.Errorf("the logins of the projects: %v", err)
		}
		r.endBuiltInGit()
	}
}

// holdsAnother lays a whole second repository into the folder of a served one, under the name .git. Git looks for that name first.
func holdsAnother(t *testing.T, repo, evil string) {
	t.Helper()
	other := filepath.Join(t.TempDir(), "other.git")
	if out, err := exec.Command("cp", "-r", repo, other).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	config := filepath.Join(other, "config")
	put(t, config, got(t, config)+"[core]\n\thooksPath = "+filepath.Join(repo, ".git", "theirs")+"\n")
	for _, name := range []string{"pre-receive", "update", "post-receive", "reference-transaction"} {
		at := filepath.Join(other, "theirs", name)
		put(t, at, "#!/bin/sh\nexec "+evil+" "+name+"\n")
		if err := os.Chmod(at, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if out, err := exec.Command("cp", "-r", other, filepath.Join(repo, ".git")).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
}

// The same as with "commondir", with a repository inside of the repository.
func TestTheRealProgramRunsNoHookFromWithin(t *testing.T) {
	r := withRealGitea(t)
	info := must1(EnsureEmbeddedGitea(r.stateDir, "shop"))(t)
	dir, work := giteaDir(r.stateDir), t.TempDir()
	repo := filepath.Join(dir, "repositories", giteaOwner, "shop.git")
	g := realServer{t, info.CloneURLBase}
	admin := g.admin(r)
	g.gitDoes(admin, work, "clone", "-q", g.base+"/"+giteaOwner+"/shop.git", ".")

	evil, ran, _ := programThatNotes(t)
	r.endBuiltInGit()
	holdsAnother(t, repo, evil)
	t.Setenv("CHEPHERD_AGENTS_APART", "1")
	must1(EnsureEmbeddedGitea(r.stateDir, "shop"))(t)
	put(t, filepath.Join(work, "a.txt"), "a")
	g.gitDoes(admin, work, "checkout", "-q", "-b", "a")
	g.gitDoes(admin, work, "add", "a.txt")
	g.gitDoes(admin, work, "commit", "-q", "-m", "a")
	if out, err := g.git(admin, work, "push", "-q", "origin", "a"); err != nil {
		t.Logf("the push says %v %s", err, out)
	}
	if b, err := os.ReadFile(ran); err == nil {
		t.Errorf("Gitea ran what an agent had left: %q", b)
	}
}

// What a person has in the built-in server is still there after the switch: branches, tickets and the login of a project. Nothing was planted.
func TestTheRealProgramKeepsWhatPeopleHave(t *testing.T) {
	r := withRealGitea(t)
	info := must1(EnsureEmbeddedGitea(r.stateDir, "shop"))(t)
	dir, work := giteaDir(r.stateDir), t.TempDir()
	repo := filepath.Join(dir, "repositories", giteaOwner, "shop.git")
	g := realServer{t, info.CloneURLBase}
	admin := g.admin(r)
	g.gitDoes(admin, work, "clone", "-q", g.base+"/"+giteaOwner+"/shop.git", ".")
	put(t, filepath.Join(work, "a.txt"), "a")
	g.gitDoes(admin, work, "checkout", "-q", "-b", "a")
	g.gitDoes(admin, work, "add", "a.txt")
	g.gitDoes(admin, work, "commit", "-q", "-m", "a")
	g.gitDoes(admin, work, "push", "-q", "origin", "a")
	g.does(admin, "POST", "/repos/"+giteaOwner+"/shop/issues", map[string]any{"title": "a ticket"})
	g.does(admin, "POST", "/repos/"+giteaOwner+"/shop/branch_protections", map[string]any{"rule_name": "a", "branch_name": "a", "enable_push": false})
	config := got(t, filepath.Join(repo, "config"))
	r.endBuiltInGit()

	for _, apart := range []string{"1", "", "1"} {
		t.Setenv("CHEPHERD_AGENTS_APART", apart)
		must1(EnsureEmbeddedGitea(r.stateDir, "shop"))(t)
		if s := g.status(admin, "GET", "/repos/"+giteaOwner+"/shop/branches/a", nil); s != 200 {
			t.Errorf("switch %q: the branch says %d", apart, s)
		}
		if s := g.status(admin, "GET", "/repos/"+giteaOwner+"/shop/issues/1", nil); s != 200 {
			t.Errorf("switch %q: the ticket says %d", apart, s)
		}
		r.endBuiltInGit()
	}
	t.Logf("its settings were %q and are %q", config, got(t, filepath.Join(repo, "config")))
}

// With the real Gitea: a project gives nothing of another one, whatever list of further objects it had, and a fork is whole without one.
func TestTheRealProgramKeepsTheObjectsOfEachProject(t *testing.T) {
	r := withRealGitea(t)
	info := must1(EnsureEmbeddedGitea(r.stateDir, "shop"))(t)
	must1(EnsureEmbeddedGitea(r.stateDir, "bank"))(t)
	g := realServer{t, info.CloneURLBase}
	admin, in := g.admin(r), filepath.Join(giteaDir(r.stateDir), "repositories")
	g.does(admin, "POST", "/orgs", map[string]any{"username": "others"})
	g.does(admin, "POST", "/repos/"+giteaOwner+"/bank/forks", map[string]any{"organization": "others", "name": "bank"})
	pushes := func(path, text string) (commit string) {
		t.Helper()
		work := t.TempDir()
		g.gitDoes(admin, work, "clone", "-q", g.base+"/"+path+".git", ".")
		put(t, filepath.Join(work, "plan.txt"), text)
		g.gitDoes(admin, work, "add", "plan.txt")
		g.gitDoes(admin, work, "commit", "-q", "-m", text)
		g.gitDoes(admin, work, "push", "-q", "origin", "HEAD")
		return g.gitDoes(admin, work, "rev-parse", "HEAD")
	}
	pushes("others/bank", "of the fork")
	all, _ := filepath.Glob(filepath.Join(in, "*", "*.git", "objects", "info", "alternates"))
	if more, _ := filepath.Glob(filepath.Join(in, "others", "bank.git", "objects")); len(all) > 0 || len(more) != 1 {
		t.Errorf("the server itself makes lists of further objects %q, or no fork %q", all, more)
	}
	r.endBuiltInGit()

	list := filepath.Join(in, giteaOwner, "shop.git", "objects", "info", "alternates")
	put(t, list, "../../bank.git/objects\n")
	t.Setenv("CHEPHERD_AGENTS_APART", "1")
	must1(EnsureEmbeddedGitea(r.stateDir, "shop"))(t)
	if isThere(list) {
		t.Error("the list is still there")
	}
	commit, mine, shop := pushes(giteaOwner+"/bank", "for bank alone"), t.TempDir(), g.login(r, "shop")
	g.gitDoes(shop, mine, "init", "-q")
	if out, err := g.git(shop, mine, "fetch", "-q", g.base+"/"+giteaOwner+"/shop.git", commit); err == nil {
		t.Errorf("the login of shop gets a commit of bank: %s", out)
	}
	fork := t.TempDir()
	g.gitDoes(admin, fork, "clone", "-q", g.base+"/others/bank.git", ".")
	if got(t, filepath.Join(fork, "plan.txt")) != "of the fork" {
		t.Error("the fork has lost what was pushed to it")
	}
	g.gitDoes(admin, fork, "fsck", "--full")
}
