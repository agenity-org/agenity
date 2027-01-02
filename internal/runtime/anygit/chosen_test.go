package anygit_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/builtin"
	"github.com/agenity-org/agenity/internal/connectors"
	"github.com/agenity-org/agenity/internal/connectors/connectorstest"
	"github.com/agenity-org/agenity/internal/persistence/sqlite"
	"github.com/agenity-org/agenity/internal/rules"
	"github.com/agenity-org/agenity/internal/runtime"
)

// installation is one Agenity that begins again and again, with what persons have chosen in it.
type installation struct {
	t     *testing.T
	dir   string
	store *sqlite.Store
	book  *rules.Book
}

func installed(t *testing.T) *installation {
	t.Helper()
	t.Setenv("CHEPHERD_FORCE_BAREEXEC", "1")
	t.Setenv("CHEPHERD_AGENTS_BESIDE", "1") // the agents of these tests have no container
	t.Setenv("PATH", os.Getenv("PATH"))     // no test beside this one
	runtime.QuickForTests()
	connectorstest.Brings(t, hamlet, orchard) // what they say about themselves is right
	i := &installation{t: t, dir: t.TempDir()}
	store, err := sqlite.NewStore(t.Context(), filepath.Join(i.dir, "agenity.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	i.store = store
	if i.book, err = rules.Open(t.Context(), store.Rules()); err != nil {
		t.Fatal(err)
	}
	return i
}

func (i *installation) chooses(connector string) {
	i.t.Helper()
	if err := i.book.LetDo(i.t.Context(), "ada", "", connectors.GitServer, connector); err != nil {
		i.t.Fatal(err)
	}
}

func (i *installation) begins() *runtime.Runtime {
	i.t.Helper()
	r, err := runtime.NewIn(i.dir, i.dir, i.store)
	if err != nil {
		i.t.Fatal(err)
	}
	i.t.Cleanup(r.Close)
	r.KeepRules(i.book)
	r.StartBuiltInGit(false)
	return r
}

// makes makes a project at the built-in Git server, and has its address.
func (i *installation) makes(name string) string {
	i.t.Helper()
	repo, err := runtime.EnsureBuiltInGit(i.dir, name)
	if err != nil {
		i.t.Fatal(err)
	}
	return repo.Address
}

// until waits for what goes on in the background.
func until(t *testing.T, what string, is func() bool) {
	t.Helper()
	for end := time.Now().Add(20 * time.Second); !is(); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal(what)
		}
	}
}

// Who has none of their own works at one that Agenity does not know by name: its project is made there, cloned, and the git of each agent
// gets the login of this one project.
func TestAGitServerOfSomebodyKeepsTheProjects(t *testing.T) {
	i := installed(t)
	i.chooses("orchard")
	r := i.begins()
	if by := r.BuiltInGitBy(); by != "orchard" || !r.ReachesBuiltInGit() {
		t.Fatalf("the built-in Git server is %q", by)
	}
	if _, starts, _ := barnOf("orchard", i.dir).is(); starts > 0 || r.BuiltInGit() != "" {
		t.Error("it starts before anybody needs it")
	}
	shop := i.makes("shop")
	if open, _, _ := barnOf("hamlet", i.dir).is(); open {
		t.Error("the other one starts too")
	}
	if !runtime.IsBuiltInGit(shop) || runtime.BuiltInKind(i.dir) != "orchard" {
		t.Errorf("%s is not taken for a project of it", shop)
	}
	dir := runtime.WorkspaceDir(i.dir, "embedded-shop")
	if err := r.CloneRepository("ada", dir, shop, "", "", false); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(dir, "README.md")); string(b) != "of the orchard" {
		t.Errorf("the clone holds %q, %v", b, err)
	}
	info, _, err := r.Spawn(runtime.SpawnSpec{Name: "ann", AgentSlug: "sovereign-shell", Cwd: dir, AgentArgs: []string{"-c", "sleep 60"}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Stop("ann") })
	if user, token, err := r.GitLoginFor(runtime.Caller{Name: "ann", ID: info.AgentID}, runtime.GitServer(shop)); err != nil || user != "hands-people/shop" || token != made(user) {
		t.Errorf("its git gets the login of %q, %v", user, err)
	}
	if b, err := os.ReadFile(filepath.Join(dir, ".git", "config")); err != nil || strings.Contains(string(b), "made-up") {
		t.Errorf("a login lies in the clone, or nobody can read its settings: %v", err)
	}
}

// What was chosen holds from the next start on. What the one of before has stays in its folder, does not run any more, and comes back with it.
func TestAPersonChoosesTheGitServer(t *testing.T) {
	i := installed(t)
	r := i.begins()
	if is := r.BuiltInGitChoice(); is.By != "hamlet" || is.Chosen != "" || is.Next != nil || len(is.Can) < 2 {
		t.Errorf("before anybody chose: %+v", is)
	}
	shop := i.makes("shop")
	i.chooses("orchard")
	if is := r.BuiltInGitChoice(); is.By != "hamlet" || is.Chosen != "orchard" || is.Next == nil || *is.Next != "orchard" {
		t.Errorf("before the next start: %+v", is)
	}
	r.Close()

	r = i.begins()
	if is := r.BuiltInGitChoice(); is.By != "orchard" || is.Next != nil {
		t.Errorf("after it: %+v", is)
	}
	until(t, "the one of before runs on", func() bool { open, _, rested := barnOf("hamlet", i.dir).is(); return !open && rested == 1 })
	const why = "Hamlet, the built-in Git server that has this project, does not run: Orchard was chosen in its place on the page Connectors, under Code. Choose it there"
	if said := runtime.BuiltInGitSilent(shop); !strings.HasPrefix(said, why) || !strings.HasSuffix(said, "Nothing of it is deleted.") {
		t.Errorf("who works at the project of before reads %q", said)
	}
	if err := r.CloneRepository("ada", runtime.WorkspaceDir(i.dir, "embedded-shop"), shop, "", "", false); err == nil {
		t.Error("a project that rests is cloned")
	}
	if garden := i.makes("garden"); runtime.GitServer(garden) == runtime.GitServer(shop) || runtime.BuiltInGitSilent(garden) == "" || runtime.BuiltInGitRests(garden) != "" {
		t.Errorf("a new project is at %s", garden)
	}
	r.Close()

	i.chooses("")
	i.chooses("hamlet")
	r = i.begins()
	if is := r.BuiltInGitChoice(); is.By != "hamlet" {
		t.Errorf("chosen again: %+v", is)
	}
	if again := i.makes("shop"); again != shop || runtime.BuiltInGitRests(shop) != "" {
		t.Errorf("the project is at %s and was at %s; %q", again, shop, runtime.BuiltInGitRests(shop))
	}
	if err := r.CloneRepository("ada", runtime.WorkspaceDir(i.dir, "embedded-shop"), shop, "", "", false); err != nil {
		t.Error(err)
	}
}

// Nothing takes the place of what was chosen by itself.
func TestWithoutAGitServerNobodyWaitsForOne(t *testing.T) {
	for what, c := range map[string]struct{ chosen, says string }{
		"nobody is to do it":          {builtin.Nobody, "nobody was chosen to do it on the page Connectors, under Code. Choose it there"},
		"it was taken away":           {builtin.Gone, "what was chosen to do it is not there any more"},
		"this image does not have it": {"dry-well", "what was chosen to do it is not there any more"},
		"somebody switched it off":    {"orchard", "Orchard is switched off on the page Connectors. Switch it on there"},
	} {
		t.Run(what, func(t *testing.T) {
			i := installed(t)
			r := i.begins()
			shop := i.makes("shop") // from before, at the first of them
			r.Close()
			i.chooses(c.chosen)
			if what == "somebody switched it off" {
				if err := connectors.Here.Switch("orchard", connectors.GitServer, "orchard", false); err != nil {
					t.Fatal(err)
				}
			}
			r = i.begins()
			if by := r.BuiltInGitBy(); by != "" || r.ReachesBuiltInGit() {
				t.Errorf("the built-in Git server is %q", by)
			}
			if _, err := runtime.EnsureBuiltInGit(i.dir, "garden"); err == nil || !strings.HasPrefix(err.Error(), "The built-in Git server does not run: "+c.says) {
				t.Errorf("a new project is made, or nobody hears why not: %v", err)
			}
			if said := runtime.BuiltInGitSilent(shop); !strings.HasPrefix(said, "Hamlet, the built-in Git server that has this project, does not run: "+c.says) {
				t.Errorf("who works at the project of before reads %q", said)
			}
			until(t, "the one of before runs on", func() bool { open, _, _ := barnOf("hamlet", i.dir).is(); return !open })
			if open, starts, _ := barnOf("orchard", i.dir).is(); open || starts > 0 {
				t.Error("the other one starts")
			}
		})
	}
}

// One that does not start says so in words of its own, and nobody else takes its place.
func TestAGitServerOfSomebodyThatDoesNotStart(t *testing.T) {
	i := installed(t)
	i.chooses("orchard")
	barnOf("orchard", i.dir).shuts(t, "the gate is locked")
	i.begins()
	if _, err := runtime.EnsureBuiltInGit(i.dir, "shop"); err == nil || err.Error() != "The built-in Git server does not run: the gate is locked." {
		t.Errorf("who needs it hears %v", err)
	}
	if open, starts, _ := barnOf("hamlet", i.dir).is(); open || starts > 0 {
		t.Error("the other one starts")
	}
}
