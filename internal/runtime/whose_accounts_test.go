package runtime

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/forge/forgetest"
	"github.com/agenity-org/agenity/internal/rights"
)

// accountsHouse has a Git server with a repository in which Grace (p-1) has work done in the project shop.
type accountsHouse struct {
	t       *testing.T
	r       *Runtime
	book    *rights.Book
	server  string
	address string
	dir     string // the clone of the shop
}

func newAccountsHouse(t *testing.T) *accountsHouse {
	t.Helper()
	t.Setenv("CHEPHERD_FORCE_BAREEXEC", "1")
	r, book := filesOf(t)
	server := twoPeople(t, map[string]string{"a1": "ada", "g1": "grace", "g2": "grace", "e1": "eve"})
	h := &accountsHouse{t, r, book, server, server + "/o/r.git", ""}
	h.dir = h.clone("r", h.address)
	return h
}

func (h *accountsHouse) clone(name, address string) string {
	h.t.Helper()
	return oldClone(h.t, h.r.StateDir(), name, "[remote \"origin\"]\n\turl = "+address+"\n")
}

func (h *accountsHouse) connects(person, token string) *GitProvider {
	h.t.Helper()
	p := &GitProvider{Kind: GitProviderGitea, RepoURL: h.server, Token: token, Person: person}
	if err := ConnectGitProvider(h.t.Context(), h.r.StateDir(), p); err != nil {
		h.t.Fatal(err)
	}
	return p
}

func (h *accountsHouse) begins(project, person, dir, address string) {
	h.t.Helper()
	if err := h.book.Begins(project, person); err != nil {
		h.t.Fatal(err)
	}
	if err := h.r.comesInto(&SpawnSpec{Team: project, For: person, RepoURL: address, folder: folder{at: dir, real: dir}}); err != nil {
		h.t.Fatal(err)
	}
}

// beginsAnew is begins with a clone that somebody makes for it: the one that lies there is from before, and the first person's.
func (h *accountsHouse) beginsAnew(project, person string) {
	h.t.Helper()
	if err := os.RemoveAll(h.dir); err != nil {
		h.t.Fatal(err)
	}
	if err := h.r.MayWorkIn(project, person, h.dir, h.address); err != nil {
		h.t.Fatal(err)
	}
	h.clone("r", h.address)
	h.begins(project, person, h.dir, h.address)
}

// gets is the password of the server that an agent in the clone starts with.
func (h *accountsHouse) gets(what, want string) {
	h.t.Helper()
	env, got := h.r.prepareWorkspace(h.dir), ""
	if len(env) > 0 {
		got = env[0][strings.LastIndex(env[0], ":")+1:]
	}
	if len(env) > 1 || got != want {
		h.t.Errorf("%s: an agent of the project gets %q, want %q", what, env, want)
	}
}

// asks is with which accounts the board and the tickets of a repository ask.
func (h *accountsHouse) asks(what, address string, want ...string) {
	h.t.Helper()
	all, err := GitAccounts(h.r.StateDir(), address)
	var got []string
	for _, p := range all {
		got = append(got, p.Token)
	}
	if err != nil || !slices.Equal(got, want) {
		h.t.Errorf("%s: asked with %q, %v, want %q", what, got, err, want)
	}
}

func (h *accountsHouse) lets(person string, may rights.Set) {
	h.t.Helper()
	if err := h.book.Let("shop", rights.Who{Person: person, May: may}); err != nil {
		h.t.Fatal(err)
	}
}

// Whoever connects an account at a Git server has it for themselves. In a project they share, it is the project's.
func TestAGitAccountIsOfWhoeverConnectedIt(t *testing.T) {
	h := newAccountsHouse(t)
	ada, grace, eve := h.connects("", "a1"), h.connects("p-1", "g1"), h.connects("p-2", "e1")
	same := h.connects("p-2", "g2") // Eve has a token of the same account
	if same.ID == grace.ID || same.ID == "" {
		t.Fatalf("Eve's entry took the place of Grace's: %s", same.ID)
	}
	h.connects("p-1", "g1")
	shows := func(person string, want ...string) {
		t.Helper()
		all, err := h.r.GitAccountsOf(person)
		var got []string
		for _, p := range all {
			got = append(got, p.ID)
		}
		slices.Sort(got)
		slices.Sort(want)
		if err != nil || !slices.Equal(got, want) {
			t.Errorf("%q sees the accounts %q, %v, want %q", person, got, err, want)
		}
	}
	shows("", ada.ID)
	shows("p-1", grace.ID)
	shows("p-2", eve.ID, same.ID)
	shows(NoPerson)

	// Before anybody has work done in it, a repository is asked for with the accounts of the first person alone.
	h.asks("a repository that nobody has noted", h.server+"/o/other.git", "a1")
	h.beginsAnew("shop", "p-1")
	h.asks("the repository of the shop", h.address, "g1")
	h.gets("begun by Grace", "g1")

	takes := func(what, person, account, address string, want bool) {
		t.Helper()
		p, err := h.r.GitAccountOf(person, account, address)
		if err != nil || (p != nil) != want {
			t.Errorf("%s: %v, %v", what, p, err)
		}
		listed, err := h.r.Accounts(address, person)
		if address != "" && (err != nil || slices.ContainsFunc(listed, func(p *GitProvider) bool { return p.ID == account }) != want) {
			t.Errorf("%s, in the list for the repository: %v, %v", what, listed, err)
		}
	}
	if err := h.r.CloneRepository("p-1", h.dir, h.address, "", "g1", true); err != nil {
		t.Fatal(err)
	}
	takes("Grace takes hers", "p-1", grace.ID, h.address, true)
	takes("Eve names Grace's", "p-2", grace.ID, h.address, false)
	takes("the first person names Grace's", "", grace.ID, h.address, false)
	takes("Grace names that of the first person", "p-1", ada.ID, h.address, false)
	h.lets("p-2", rights.Looks)
	takes("Eve looks at the shop", "p-2", grace.ID, h.address, false)
	h.lets("p-2", rights.Orders)
	takes("Eve orders work in the shop", "p-2", grace.ID, h.address, true)
	takes("Eve orders work in the shop, and names it for another repository", "p-2", grace.ID, h.server+"/o/other.git", false)
	takes("Eve orders work in the shop, and names it for none", "p-2", grace.ID, "", false)

	// Nobody takes away what is not theirs.
	if err := DeleteGitProvider(h.r.StateDir(), grace.ID, "p-2"); err != nil {
		t.Fatal(err)
	}
	h.gets("Eve has tried to remove it", "g1")

	// Grace is let go: her account goes with her, and nobody else's takes its place by itself.
	h.lets("p-2", rights.Owns)
	if err := h.book.LetGo("shop", "p-1", "", "p-2"); err != nil {
		t.Fatal(err)
	}
	h.r.LeftProject("shop", "p-1")
	h.gets("Grace is let go", "")
	h.asks("Grace is let go", h.address)
	takes("Grace is let go", "p-2", grace.ID, h.address, false)
	shows("p-1", grace.ID)
	h.begins("shop", "p-2", h.dir, h.address)
	h.gets("Eve goes on, with the one that she connected first", "e1")
}

// The account of somebody who is taken out stays, as the first person's. A project in which that one orders work goes on with
// it, one of others does not.
func TestAnAccountThatStaysIsTheFirstPersons(t *testing.T) {
	for name, c := range map[string]struct {
		may  rights.Set
		want string
	}{"the first person orders work there": {rights.Orders, "g1"}, "the first person looks at it": {rights.Looks, ""}, "the first person is not in it": {rights.None, ""}} {
		t.Run(name, func(t *testing.T) {
			h := newAccountsHouse(t)
			grace := h.connects("p-1", "g1")
			h.beginsAnew("shop", "p-1")
			if err := h.r.CloneRepository("p-1", h.dir, h.address, "", "g1", true); err != nil {
				t.Fatal(err)
			}
			h.gets("Grace is there", "g1")
			h.lets("p-2", rights.Owns)
			if c.may != rights.None {
				h.lets("", c.may)
			}
			if err := h.r.GitStays(grace.ID, "p-2"); err != nil {
				t.Fatal(err)
			}
			h.gets("somebody says it of an account that is not theirs", "g1")
			if err := h.r.GitStays(grace.ID, "p-1"); err != nil {
				t.Fatal(err)
			}
			h.r.PersonLeft("p-1")
			h.gets("Grace is taken out", c.want)
			if all, err := h.r.GitAccountsOf(""); err != nil || len(all) != 1 || all[0].ID != grace.ID {
				t.Errorf("the first person has %v, %v", all, err)
			}
		})
	}
}

// An agent of a shop that names another repository in the settings of its clone hears nothing of that one's tickets.
func TestTheRepositoryOfAnAgentIsNotWhatItWrites(t *testing.T) {
	h := newAccountsHouse(t)
	h.begins("bakery", "", "", h.server+"/o/bread.git")
	for _, one := range []struct {
		what, address string
		want          bool
	}{
		{"its own", h.address, true},
		{"its own, written in another way", strings.TrimSuffix(h.address, ".git") + "/", true},
		{"that of others", h.server + "/o/bread.git", false},
		{"that of others, written in another way", h.server + "/O/x/../%62read", false},
	} {
		h.r.isMade(cloneKey(h.dir))
		h.r.nowHas("shop", "p-1", cloneKey(h.dir), repoKey(h.address))
		if got := h.r.fallsTo(repoKey(one.address), nil, true, "shop", "p-1"); got != one.want {
			t.Errorf("%s: %v", one.what, got)
		}
	}
}

// A server takes many ways to write the address of one repository. They are one for whoever asks whose it is.
func TestOneRepositoryHasOneKey(t *testing.T) {
	forgetest.Needs(t, "github", "gitlab")
	const want = "repository:git.example.org/ann/socks"
	for _, address := range []string{
		"https://git.example.org/ann/socks", "https://git.example.org/ann/socks.git", "http://git.example.org/ann/socks/", "https://GIT.example.org/Ann/Socks.git/",
		"git@git.example.org:ann/socks.git", "ssh://git@git.example.org/ann/socks", "https://www.git.example.org/ann/socks", "https://git.example.org:443/ann//socks",
		"https://git.example.org/x/../ann/socks", "https://git.example.org/ann/%73ocks", "https://git.example.org/ann/socks.wiki.git", "https://ann:word@git.example.org/ann/socks",
		"HTTPS://git.example.org/ann/socks", "https://git.example.org./ann/socks", "https://git.example.org:0443/ann/socks", "https://git.example.org/ann/socks?x", "https://git.example.org/ann/socks.git#x",
		"git://git.example.org/ann/socks", "ssh://git.example.org:2222/ann/socks.git", "org-1@git.example.org:ann/socks", "git.example.org/ann/socks", "git.example.org:ann/socks",
	} {
		if got := repoKey(address); got != want {
			t.Errorf("%s is %q", address, got)
		}
	}
	for _, address := range []string{"https://git.example.org/ann/hats", "https://git.example.org:8443/ann/socks"} {
		if got := repoKey(address); got == want || got == "" {
			t.Errorf("%q is %q", address, got)
		}
	}
	for _, address := range []string{"", "socks", "/ann/socks", "../ann/socks", "file:///ann/socks", "https:///ann/socks", "https://git.example.org/", "https://git.example.org"} {
		if got := repoKey(address); got != "" {
			t.Errorf("%q is a repository of a server: %q", address, got)
		}
	}
	for _, one := range [][]string{
		{"https://github.com/ann/socks", "ssh://git@ssh.github.com:443/ann/socks.git", "git@github.com:ann/socks"},
		{"https://gitlab.com/ann/socks", "ssh://git@altssh.gitlab.com:443/ann/socks.git"},
		{"http://localhost:3000/ann/socks", "http://127.0.0.1:3000/ann/socks", "http://[::1]:3000/ann/socks", "http://127.1:3000/ann/socks", "http://0x7f000001:3000/ann/socks",
			"http://0177.0.0.1:3000/ann/socks", "http://2130706433:3000/ann/socks", "http://0.0.0.0:3000/ann/socks", "http://git.localhost:3000/ann/socks"},
	} {
		for _, address := range one[1:] {
			if repoKey(address) != repoKey(one[0]) {
				t.Errorf("%s is %q, and %s is %q", address, repoKey(address), one[0], repoKey(one[0]))
			}
		}
	}
}
