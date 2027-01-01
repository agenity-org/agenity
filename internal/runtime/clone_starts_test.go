package runtime

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/register"
	"github.com/agenity-org/agenity/internal/runtime/giteatest"
)

const itStarts = "The built-in Git server is starting. This takes a moment."

// startsNow makes h a built-in Git server that starts until stands is called. asked is how often somebody
// has asked it meanwhile.
func startsNow(t *testing.T, r *Runtime, h *giteatest.Host) (asked func() int, stands func()) {
	t.Helper()
	var n atomic.Int64
	h.Refuse(func(string, string) bool { n.Add(1); return true })
	giteaAt.Store(GitServer(h.URL))
	giteaComes.Store(true)
	t.Cleanup(func() { giteaComes.Store(false); giteaAt.Store("") })
	return func() int { return int(n.Load()) }, func() {
		t.Helper()
		h.Refuse(nil)
		if err := noteGitea(r.stateDir, nil); err != nil {
			t.Fatal(err)
		}
	}
}

func standing(t *testing.T, r *Runtime, name string) Standing {
	t.Helper()
	is, known := r.Standing(name)
	if !known {
		t.Fatalf("there is no agent %q", name)
	}
	return is
}

// A person starts an agent in a clone that nobody has noted, while the built-in Git server starts. Nobody can
// tell its project then, so everybody says that and nothing is given, and nobody says that it has none.
// Once the server stands the agent has its project, and all that happened meanwhile is in the log.
func TestAnOldCloneWhileTheServerStarts(t *testing.T) {
	r, _ := bareRuntime(t)
	h := builtInFromBefore(t, r, "shop", "blog")
	shop := h.URL + "/" + its("shop") + ".git"
	asked, stands := startsNow(t, r, h)
	log := &someLog{}
	r.KeepLog(log)
	ada, dir := inAProject(t, r, "ada", "embedded-shop", origin(shop))
	eve, itsDir := inAProject(t, r, "eve", "embedded-blog", origin(h.URL+"/"+its("blog")+".git"))
	bob, _ := inAProject(t, r, "bob", "elsewhere", origin("https://git.example.org/o/app"))
	r.mu.Lock()
	d := r.desired[ada.ID]
	r.mu.Unlock()
	before := time.Now()
	r.CountModel(ModelCall{Model: register.Model{ID: "big"}, agent: ada.ID}, Spent{In: 100, Out: 5})
	r.limit(ledger.LimitReset, []*desired{d})
	r.UsedBox("ada", 0, 30*time.Second, "")
	r.BookUse()
	until := time.Now()

	refused := func(what string, err error) {
		t.Helper()
		if err == nil || !strings.Contains(err.Error(), itStarts) {
			t.Errorf("%s: %v", what, err)
		}
	}
	ticket := Ticket{Repo: normalizeRepoURL(shop), Number: 7}
	repo, err := r.WhichRepo(standing(t, r, "ada"))
	if refused("its repository", err); repo != "" {
		t.Errorf("its repository is %s", repo)
	}
	refused("a ticket", r.GiveTicket("ada", ticket))
	_, _, err = r.GitLoginFor(ada, h.URL)
	refused("a login", err)
	_, _, _, err = r.farRepositoryFor("ada")
	refused("what one that it starts elsewhere works on", err)
	_, _, _, err = r.Beside("ada")
	refused("what one beside it works on", err)
	_, _, err = r.WhoPushed(t.Context(), ticket.Repo, "main", strings.Repeat("a", 40), "")
	refused("who has pushed", err)
	_, err = r.ticketsNow(t.Context(), WorkHooks{Tickets: func(context.Context, string) ([]TicketNow, error) { return nil, nil }}, standing(t, r, "ada"))
	refused("its tickets", err)
	_, err = r.specThere(SpawnSpec{}, "ada", "a-cluster")
	refused("its move", err)
	if _, _, err := r.WhoPushed(t.Context(), "https://git.example.org/o/app", "main", strings.Repeat("a", 40), ""); err != nil && strings.Contains(err.Error(), itStarts) {
		t.Errorf("who has pushed to another server: %v", err)
	}
	if repo, err := r.WhichRepo(standing(t, r, "bob")); err != nil || !SameRepository(repo, "https://git.example.org/o/app") {
		t.Errorf("one at another server has %q, %v", repo, err)
	}
	if _, _, err := r.SpawnFor(ada, SpawnSpec{Name: "kid", AgentSlug: "sovereign-shell", Role: RoleWorker, Where: "here", AgentArgs: []string{"-c", "sleep 60"}}); err != nil {
		t.Errorf("one in its own folder: %v", err)
	}
	t.Cleanup(func() { _ = r.Stop("kid") })
	put(t, filepath.Join(itsDir, ".git", "config"), origin(shop)) // an agent wants the other project
	expect(t, "while it starts", log.has())
	if n := asked(); n != 0 {
		t.Errorf("a server that starts was asked %d times", n)
	}

	stands()
	r.BookUse()
	log.mu.Lock()
	for _, e := range log.events {
		if e.Kind == ledger.LimitReset && (e.At.Before(before) || e.At.After(until)) {
			t.Errorf("the log says that %s was at %s, and it was between %s and %s", e.Kind, e.At, before, until)
		}
		if !SameRepository(e.Project, shop) {
			t.Errorf("%s is in the log of %q", e.Kind, e.Project)
		}
	}
	log.mu.Unlock()
	expect(t, "what happened meanwhile", log.has(), "#0 box.used by ada", "#0 limit.reset by ada", "#0 tokens by ada on big: planning 1 100 0 5")
	r.BookUse()
	expect(t, "once more", log.has())
	for _, name := range []string{"ada", "kid"} {
		if repo, err := r.WhichRepo(standing(t, r, name)); err != nil || !SameRepository(repo, shop) {
			t.Errorf("%s has %q, %v", name, repo, err)
		}
	}
	if err := r.GiveTicket("ada", ticket); err != nil {
		t.Error(err)
	}
	if to, why := mayPush(t, r, h, ada, "shop", "blog"); !slices.Equal(to, []string{"shop"}) {
		t.Errorf("it pushes to %q, %s", to, why)
	}
	if to, _ := mayPush(t, r, h, eve, "shop", "blog"); len(to) > 0 {
		t.Errorf("one that has written another address into its clone meanwhile pushes to %q", to)
	}
	if repo, err := r.WhichRepo(standing(t, r, "eve")); repo != "" || err != nil {
		t.Errorf("and has the tickets of %q, %v", repo, err)
	}
	if err := r.GiveTicket("eve", ticket); err == nil {
		t.Error("and gets a ticket there")
	}
	if to, _ := mayPush(t, r, h, bob, "shop", "blog"); len(to) > 0 {
		t.Errorf("one of another server pushes to %q", to)
	}

	// What an agent writes into its clone changes nothing any more, and the clone has its project also later.
	forgets(r)
	h.Refuse(func(string, string) bool { return true })
	if repo, err := r.WhichRepo(standing(t, r, "ada")); err != nil || !SameRepository(repo, shop) {
		t.Errorf("when the server does not answer later it has %q, %v", repo, err)
	}
	put(t, filepath.Join(dir, ".git", "config"), origin(h.URL+"/"+its("blog")+".git"))
	if repo, err := r.WhichRepo(standing(t, r, "ada")); err != nil || !SameRepository(repo, shop) {
		t.Errorf("with another address in its clone it has %q, %v", repo, err)
	}
}

// One that an agent of such a clone starts works here then, when nobody named a place. In a place that has to get the
// code from the Git server none starts before the server can tell which code that is.
func TestWhereAHelperStartsWhileTheServerStarts(t *testing.T) {
	a := newAfar(t)
	r := a.daemon()
	spec := withKey(r)
	h := builtInFromBefore(t, r, "shop")
	_, stands := startsNow(t, r, h)
	a.folder = filepath.Join(a.state, "workspaces", "embedded-shop")
	put(t, filepath.Join(a.folder, ".git", "config"), origin(h.URL+"/"+its("shop")+".git"))
	boss := a.start2(r, "boss", "")
	at := func(name, where string) (string, error) {
		one := spec
		one.Name, one.Where = name, where
		info, _, err := r.SpawnFor(Caller{ID: boss.AgentID, Name: boss.Name}, one)
		if err != nil {
			return "", err
		}
		if info.Far != nil { // the stand-in has one computer
			must1(t, r.Stop(name))
		}
		return info.Where, nil
	}
	if where, err := at("abe", ""); where != "" || err != nil {
		t.Errorf("where nobody named a place it starts at %q, %v", where, err)
	}
	if where, err := at("bob", "kubernetes"); err == nil || !strings.Contains(err.Error(), itStarts) {
		t.Errorf("one that was to start elsewhere starts at %q, %v", where, err)
	}
	stands()
	if where, err := at("cid", ""); where != "kubernetes" || err != nil {
		t.Errorf("as soon as the server stands it starts at %q, %v", where, err)
	}
}

// Before it starts anew it does not answer: that is said in its words, and counts no longer than until it stands.
func TestAnOldCloneWhileTheServerDoesNotAnswer(t *testing.T) {
	r, _ := bareRuntime(t)
	h := builtInFromBefore(t, r, "shop")
	shop := h.URL + "/" + its("shop") + ".git"
	_, stands := startsNow(t, r, h)
	giteaComes.Store(false)
	inAProject(t, r, "ada", "embedded-shop", origin(shop))
	says := func(want string) {
		t.Helper()
		if repo, err := r.WhichRepo(standing(t, r, "ada")); repo != "" || err == nil || err.Error() != want {
			t.Errorf("it has %q, %v", repo, err)
		}
	}
	says("The built-in Git server does not answer now. Try again in a minute.")
	giteaTrouble.Store("The built-in Git server does not run: the disk is full.")
	t.Cleanup(func() { giteaTrouble.Store("") })
	forgets(r)
	says("The built-in Git server does not run: the disk is full.")
	giteaTrouble.Store("")
	giteaComes.Store(true)
	stands()
	if repo, err := r.WhichRepo(standing(t, r, "ada")); err != nil || !SameRepository(repo, shop) {
		t.Errorf("as soon as it stands it has %q, %v", repo, err)
	}
}

// That a clone is of no project there is certain in these cases, whether the server answers or not, so nobody waits.
func TestAFolderOfNoProjectAtTheBuiltInServer(t *testing.T) {
	r, _ := bareRuntime(t)
	h := builtInFromBefore(t, r, "shop")
	_, stands := startsNow(t, r, h)
	inAProject(t, r, "ada", "my-own-name", origin(h.URL+"/"+its("shop")+".git"))
	inAProject(t, r, "bob", "embedded-shop", origin(""))
	inAProject(t, r, "eve", "embedded-shop-2", origin(h.URL+"/a/b/c"))
	for _, when := range []string{"while it starts", "when it stands"} {
		for _, name := range []string{"ada", "bob", "eve"} {
			if repo, err := r.WhichRepo(standing(t, r, name)); repo != "" || err != nil {
				t.Errorf("%s %s has %q, %v", when, name, repo, err)
			}
		}
		stands()
	}
}
