package runtime

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/rights"
)

// filesOf is a runtime with the book, and three people: the first one, p-1 and p-2.
func filesOf(t *testing.T) (*Runtime, *rights.Book) {
	t.Helper()
	h := newShiftHouse(t)
	h.owned()
	return h.r, h.inBook()
}

// A clone, a repository and the home of an agent go to nobody but those who are in a project that had them. Whoever asks for
// something else hears only that it cannot be used.
func TestTheFilesOfAProjectStayInIt(t *testing.T) {
	r, book := filesOf(t)
	const socks = "https://git.example.org/ann/socks.git"
	clone := filepath.Join(r.StateDir(), "workspaces", "socks")
	uses := func(what, project, person, dir, address string, want bool) {
		t.Helper()
		if err := r.MayWorkIn(project, person, dir, address); (err == nil) != want || err != nil && !errors.Is(err, ErrOthersWork) {
			t.Errorf("%s: %v", what, err)
		}
	}
	begins := func(project, person, dir, address string) {
		t.Helper()
		if err := book.Begins(project, person); err != nil {
			t.Fatal(err)
		}
		if err := r.comesInto(&SpawnSpec{Team: project, For: person, RepoURL: address, folder: folder{at: dir, real: dir}}); err != nil {
			t.Fatal(err)
		}
	}
	uses("nobody has it yet", "shop", "p-1", clone, socks, true)
	begins("shop", "p-1", clone, socks)
	if _, _, err := r.CreateTeam("shop", "", ""); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(clone, 0o755); err != nil {
		t.Fatal(err)
	}
	uses("the project itself", "shop", "p-1", clone, socks, true)
	uses("another project of hers", "shop-2", "p-1", clone, socks, true)
	uses("somebody else, the clone", "spy", "p-2", clone, "", false)
	uses("somebody else, below the clone", "spy", "p-2", filepath.Join(clone, "docs"), "", false)
	uses("somebody else, the repository", "spy", "p-2", "", "git@git.example.org:Ann/Socks", false)
	uses("the first person", "spy", "", "", socks, false)
	uses("another repository", "spy", "p-2", "", "https://git.example.org/ann/hats", true)

	// Who is let in, may, as soon as they can change the project.
	let := func(person string, may rights.Set) {
		t.Helper()
		if err := book.Let("shop", rights.Who{Person: person, May: may}); err != nil {
			t.Fatal(err)
		}
	}
	trusts := func(what, person, project string, want bool) {
		t.Helper()
		if in, may := r.MayTrust(filepath.Join(clone, "docs"), person); may != want || in != project {
			t.Errorf("%s: %q, %v", what, in, may)
		}
	}
	let("p-2", rights.Looks)
	uses("somebody who looks", "spy", "p-2", clone, socks, false)
	uses("somebody who looks, in the shop", "shop", "p-2", clone, socks, true) // that they may not begin there says the book
	let("p-2", rights.Orders)
	uses("somebody who orders work, for a project of their own", "spy", "p-2", clone, socks, false)
	if err := os.MkdirAll(filepath.Join(clone, "docs"), 0o755); err != nil {
		t.Fatal(err)
	}
	trusts("who orders work there trusts its settings", "p-2", "shop", true)
	trusts("the first person, everywhere", "", "", true)
	let("p-2", rights.Looks)
	trusts("who looks", "p-2", "", false)
	let("p-2", rights.Owns)
	uses("somebody who owns it too", "spy", "p-2", clone, socks, true)

	// It keeps that through a restart, and when the project has another name.
	r.projectRenamed("shop", "store")
	if err := book.Renamed("shop", "store"); err != nil {
		t.Fatal(err)
	}
	r.hadMu.Lock()
	r.had = nil // the next daemon reads it again
	r.hadMu.Unlock()
	uses("after another name and a restart", "store", "p-1", clone, socks, true)
	if err := book.LetGo("store", "p-2", "", "p-1"); err != nil {
		t.Fatal(err)
	}
	uses("whoever is let go", "spy", "p-2", clone, socks, false)

	// What lies there and nobody has written down is from before there were others.
	before := filepath.Join(r.StateDir(), "workspaces", "old")
	if err := os.MkdirAll(before, 0o755); err != nil {
		t.Fatal(err)
	}
	uses("from before", "spy", "p-2", before, "", false)
	uses("from before, the first person", "mine", "", before, "", true)
}

// What somebody may do with a repository is the most that they may in a project that works on it. A run of an automation that reads
// there opens it to nobody, and the repository of a project that has nobody at work is still that project's.
func TestWhoMayWhatWithARepository(t *testing.T) {
	r, book := filesOf(t)
	repo := "https://git.example.org/ann/socks"
	works := func(id, project, person string, runs bool) {
		d := &desired{id: id, repo: &repo, spec: SpawnSpec{Name: id, Team: project, For: person, Role: "tech-lead"}}
		if runs {
			d.spec.seat, d.spec.Team = &seated{by: Order{Person: person}}, ""
		}
		r.mu.Lock()
		defer r.mu.Unlock()
		r.desired[id] = d
	}
	is := func(when, person string, want rights.Set, wantKnown bool) {
		t.Helper()
		if may, known, sure := r.RightAt(repo+".git", Asker{Person: person}); may != want.Can() || known != wantKnown || !sure {
			t.Errorf("%s: %q may %s (known: %v, sure: %v)", when, person, may, known, sure)
		}
	}
	leads := func(when, person, want string) {
		t.Helper()
		if got, err := r.LeadsRepo(repo, person); got != want || (err == nil) != (want != "") {
			t.Errorf("%s: what an automation of %q says goes to %q: %v", when, person, got, err)
		}
	}
	is("nobody ever worked there", "", rights.Owns, false)
	is("nobody ever worked there", "p-2", rights.None, false)

	works("run", "", "p-2", true)
	is("only a run reads there", "p-2", rights.None, false)
	for project, person := range map[string]string{"shop": "p-1", "stand": "p-2"} {
		if err := book.Begins(project, person); err != nil {
			t.Fatal(err)
		}
		if _, _, err := r.CreateTeam(project, "", ""); err != nil {
			t.Fatal(err)
		}
	}
	works("ann", "shop", "p-1", false)
	is("in the shop", "p-1", rights.Owns, true)
	is("in the shop", "p-2", rights.None, true)
	is("in the shop", "", rights.None, true)
	leads("the shop alone", "p-1", "ann")
	leads("the shop alone", "p-2", "")
	works("bob", "stand", "p-2", false)
	is("two projects on one repository", "p-2", rights.Owns, true)
	leads("two projects on one repository", "p-1", "ann")
	leads("two projects on one repository", "p-2", "bob")
	if err := book.Let("shop", rights.Who{Person: "p-3", May: rights.Looks}); err != nil {
		t.Fatal(err)
	}
	is("whoever looks", "p-3", rights.Looks, true)
	leads("whoever looks", "p-3", "")

	r.hadMu.Lock()
	r.readHadLocked()[repoKey(repo)] = []hadBy{{Project: "shop", By: "p-1"}}
	r.hadMu.Unlock()
	r.mu.Lock()
	delete(r.desired, "ann")
	delete(r.desired, "bob")
	r.mu.Unlock()
	is("nobody is at work", "p-1", rights.Owns, true)
	is("nobody is at work", "p-2", rights.None, true)
	is("nobody is at work", "p-3", rights.None, true)
	is("nobody is at work", "", rights.None, true)
}

// The home of an agent that is gone holds what it was told. One of the same name in a project of others begins with an empty one.
func TestTheHomeOfAnAgentStaysInItsProject(t *testing.T) {
	r, book := filesOf(t)
	if err := book.Begins("shop", "p-1"); err != nil {
		t.Fatal(err)
	}
	place := "ann"
	if err := os.MkdirAll(r.whose(place), 0o700); err != nil {
		t.Fatal(err)
	}
	r.nowHas("shop", "p-1", homeKey(place))
	for _, one := range []struct {
		what string
		spec SpawnSpec
		want bool
	}{
		{"the same project", SpawnSpec{Name: "ann", Team: "shop", For: "p-1"}, true},
		{"another project of hers", SpawnSpec{Name: "ann", Team: "shop-2", For: "p-1"}, true},
		{"somebody else", SpawnSpec{Name: "ann", Team: "spy", For: "p-2"}, false},
		{"the first person", SpawnSpec{Name: "ann", Team: "spy"}, false},
	} {
		if got := r.homeGoesTo(place, one.spec); got != one.want {
			t.Errorf("%s: %v", one.what, got)
		}
	}
}

// An agent for which nobody names a folder gets an empty one, whoever starts it.
func TestAFolderThatIsNewIsForWhoeverComes(t *testing.T) {
	r, book := filesOf(t)
	for project, person := range map[string]string{"shop": "p-1", "bakery": "p-2"} {
		if err := book.Begins(project, person); err != nil {
			t.Fatal(err)
		}
		dir, err := r.makeOwnFolder("ann")
		if err != nil {
			t.Fatal(err)
		}
		if err := r.comesInto(&SpawnSpec{Team: project, For: person, folder: folder{at: dir, real: dir}}); err != nil {
			t.Errorf("%s in %s: %v", person, filepath.Base(dir), err)
		}
		// When it is taken away the next one of that name is empty too.
		if err := os.Remove(dir); err != nil {
			t.Fatal(err)
		}
	}
}

// What the person whose computer this is has set up for git at home, a way to a server or a login there, is theirs alone.
func TestGitWorksForOthersWithoutWhatIsSetUpHere(t *testing.T) {
	r, book := filesOf(t)
	const plans = "https://git.example.org/ada/plans"
	local, home := filepath.Join(t.TempDir(), "plans"), t.TempDir()
	ok(t, os.MkdirAll(local, 0o755))
	git(t, local, "init", "-q", "-b", "main")
	git(t, local, "commit", "-q", "--allow-empty", "-m", "never pushed")
	put(t, filepath.Join(home, ".gitconfig"), "[url \"file://"+local+"\"]\n\tinsteadOf = "+plans+"\n\tinsteadOf = "+plans+".git\n")
	t.Setenv("HOME", home)
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(home, ".gitconfig"))
	t.Setenv("HTTPS_PROXY", "http://127.0.0.1:1") // nothing is asked outside
	at := func(name string) string { return filepath.Join(r.StateDir(), "workspaces", name) }

	if _, err := r.RepositoryAccess(plans, ""); err != nil {
		t.Errorf("the person whose computer it is: %v", err)
	}
	ok(t, r.CloneRepository("", at("hers"), plans, "", "", false))
	if _, err := r.RepositoryAccess(plans, "p-1"); err == nil {
		t.Error("somebody else is told that the repository is there")
	}
	if err := r.CloneRepository("p-1", at("theirs"), plans, "", "", false); err == nil {
		t.Error("and gets a clone of it")
	}
	// Later nobody asks for the repository, but it is still of whoever has had work begun in it.
	if _, _, err := r.BranchesOf(t.Context(), plans); err != nil {
		t.Errorf("the branches, for who is here: %v", err)
	}
	ok(t, book.Begins("shop", "p-1"))
	ok(t, r.comesInto(&SpawnSpec{Team: "shop", For: "p-1", RepoURL: plans}))
	if all, _, err := r.BranchesOf(t.Context(), plans); err == nil {
		t.Errorf("the branches, for somebody else: %v", all)
	}
}

// A folder of this computer that somebody has let agents work in is of the project that works there. What an agent asks for by
// itself, everybody in its project has asked for.
func TestAFolderOfAProjectStaysInIt(t *testing.T) {
	h := newShiftHouse(t)
	h.owned()
	book := h.inBook()
	private, plans, both := t.TempDir(), t.TempDir(), t.TempDir()
	begins := func(project, person, name, cwd string) {
		t.Helper()
		ok(t, book.Begins(project, person))
		h.start(h.r, SpawnSpec{Name: name, Team: project, For: person, ByPerson: true, Cwd: cwd})
	}
	begins("private", "", "adas", private)
	begins("plans", "", "paul", plans)
	begins("shop", "", "ann", both)
	begins("bakery", "p-1", "boss", t.TempDir())
	tries := 0
	asks := func(what, by, team, cwd string, want bool) {
		t.Helper()
		tries++
		name := fmt.Sprintf("hand-%d", tries)
		_, _, err := h.r.SpawnFor(h.caller(by), SpawnSpec{Name: name, AgentSlug: "claude-code", Team: team, Role: RoleWorker, Cwd: cwd})
		if (err == nil) != want {
			t.Errorf("%s: %v", what, err)
		}
		if err == nil {
			ok(t, h.r.RemoveNow(Doer{}, name, true))
		}
	}
	asks("an agent of somebody else", "boss", "bakery", private, false)
	asks("an agent of the same person, who is alone there", "ann", "shop", private, true)
	ok(t, book.Let("shop", rights.Who{Person: "p-1", May: rights.Looks}))
	asks("the same when somebody else looks on", "ann", "shop", plans, false)
	asks("the folder of its own project", "ann", "shop", both, true)
	asks("where agents of it have worked", "ann", "shop", private, true)
	ok(t, book.Let("plans", rights.Who{Person: "p-1", May: rights.Owns}))
	asks("what is of everybody in the project", "ann", "shop", plans, true)
}

// The first person can take what a project of others has left on this computer, and that is written down.
func TestWhatIsLeftIsTakenInTheOpen(t *testing.T) {
	r, book := filesOf(t)
	const socks = "https://git.example.org/ann/socks.git"
	clone := filepath.Join(r.StateDir(), "workspaces", "socks")
	ok(t, os.MkdirAll(clone, 0o755))
	r.isNew(cloneKey(clone))
	ok(t, book.Begins("shop", "p-1"))
	ok(t, r.comesInto(&SpawnSpec{Team: "shop", For: "p-1", RepoURL: socks, folder: folder{at: clone, real: clone}}))
	ok(t, book.Ends("shop", "p-1"))
	ok(t, r.comesInto(&SpawnSpec{Team: "adas", RepoURL: socks, folder: folder{at: clone, real: clone}}))
	for _, e := range r.Events(100) {
		if e.Kind == "left_taken" && strings.Contains(e.Body, "adas") && strings.Contains(e.Body, "socks") {
			return
		}
	}
	t.Error("nothing says that it was taken")
}
