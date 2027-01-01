package runtime

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/discovery"
	"github.com/agenity-org/agenity/internal/discovery/signintest"
	"github.com/agenity-org/agenity/internal/register"
)

const backHere = "https://agents.example.com/api/v1/git-accounts/callback"

// adaSignedIn is a daemon with the account of ada, who signed in at a stand-in.
func adaSignedIn(t *testing.T) (r *Runtime, state string, h *signintest.Host) {
	t.Helper()
	r, state = bareRuntime(t)
	h = signintest.New(t)
	h.Back = backHere
	dir := t.TempDir()
	secret := filepath.Join(dir, "secret")
	h.Secret = "made-up"
	put(t, secret, h.Secret+"\n")
	put(t, filepath.Join(dir, "git.yaml"), h.Entry("company", secret))
	t.Setenv("CHEPHERD_REGISTER_DIR", dir)
	register.Changed()
	t.Cleanup(register.Changed)
	signIn(t, state, h)
	return r, state, h
}

func signIn(t *testing.T, state string, h *signintest.Host) {
	t.Helper()
	client, err := GitClient(register.Current().Git[0], h.Back)
	if err != nil {
		t.Fatal(err)
	}
	verifier := discovery.NewVerifier()
	back, wrong := h.Agree(t, client.Consent("s", verifier))
	at, err := url.Parse(back)
	if err != nil || wrong != "" {
		t.Fatal(back, wrong, err)
	}
	pair, err := client.Exchange(at.Query().Get("code"), verifier)
	if err != nil {
		t.Fatal(err)
	}
	p := &GitProvider{Kind: GitProviderGitea, RepoURL: h.URL, Token: pair.Token, SignIn: GitSignIn{Refresh: pair.Refresh, Back: h.Back, Ends: pair.Ends}}
	if err := ConnectGitProvider(t.Context(), state, p); err != nil {
		t.Fatal(err)
	}
}

func theAccount(t *testing.T, state string) *GitProvider {
	t.Helper()
	all, err := LoadGitProviders(state)
	if err != nil || len(all) != 1 {
		t.Fatalf("the accounts are %+v, %v", all, err)
	}
	return all[0]
}

// endsIn says when the stored token ends.
func endsIn(t *testing.T, state string, d time.Duration) *GitProvider {
	t.Helper()
	p := theAccount(t, state)
	p.SignIn.Ends = time.Now().Add(d)
	if err := SaveGitProviders(state, []*GitProvider{p}); err != nil {
		t.Fatal(err)
	}
	return theAccount(t, state)
}

func refusalOf(err error) *GitRefusal {
	var no *GitRefusal
	errors.As(err, &no)
	return no
}

// Twenty agents need the token at the moment when it ends. A second renewal with the same
// refresh token would end the sign-in of the person.
func TestOneRenewalIsForAll(t *testing.T) {
	_, state, h := adaSignedIn(t)
	h.Slow(50 * time.Millisecond)
	first := endsIn(t, state, renewBefore-time.Second)
	h.First = func(token string) { // the pair is stored before it is used
		if now := theAccount(t, state); now.Token != token || now.SignIn.Refresh == first.SignIn.Refresh {
			t.Error("a token is used that is not stored")
		}
	}
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			p := *first
			if err := p.Fresh(state); err != nil || p.Token == first.Token {
				t.Errorf("one gets %q, %v", p.Token, err)
			} else if err := p.Look(t.Context()); err != nil {
				t.Errorf("the token of one: %v", err)
			}
		})
	}
	wg.Wait()
	if n := h.Renewals(); n != 1 {
		t.Errorf("%d renewals", n)
	}
	// One that has read the list before, and comes only now.
	if p := *first; p.Fresh(state) != nil || p.Token != theAccount(t, state).Token || h.Renewals() != 1 {
		t.Errorf("a late one gets %q after %d renewals", p.Token, h.Renewals())
	}
	// No second one was even tried: for that a host ends the whole sign-in.
	if err := endsIn(t, state, 0).Fresh(state); err != nil || h.Renewals() != 2 {
		t.Errorf("the next one: %v, %d renewals", err, h.Renewals())
	}
}

func TestASignInOutlivesTheDaemon(t *testing.T) {
	_, state, h := adaSignedIn(t)
	text := got(t, gitProvidersPath(state))
	if strings.Contains(text, "leakme") || !strings.Contains(text, `"refresh_cipher"`) {
		t.Errorf("the file has %s", text)
	}
	for n := 1; n <= 3; n++ { // each time from the file alone, as a daemon that has just started
		p := endsIn(t, state, 0)
		if err := p.Fresh(state); err != nil || h.Renewals() != n {
			t.Fatalf("renewal %d: %v, %d at the host", n, err, h.Renewals())
		}
		if err := theAccount(t, state).Look(t.Context()); err != nil {
			t.Fatalf("after renewal %d: %v", n, err)
		}
	}
}

func TestARenewalThatIsRefusedEndsTheSignIn(t *testing.T) {
	_, state, h := adaSignedIn(t)
	h.TakeBack()
	p := endsIn(t, state, renewBefore/2) // also when the token would still last
	for range 2 {
		if no := refusalOf(p.Fresh(state)); no == nil || !strings.Contains(no.Words, "has ended. Sign in there again") {
			t.Errorf("it says %v", no)
		}
	}
	if !theAccount(t, state).SignIn.Ended {
		t.Error("the list does not say that it has ended")
	}
	signIn(t, state, h)
	if p := theAccount(t, state); p.SignIn.Ended || p.Fresh(state) != nil {
		t.Errorf("after a new sign-in it is %+v", p.SignIn)
	}
}

func TestANetworkThatIsGoneEndsNothing(t *testing.T) {
	_, state, h := adaSignedIn(t)
	h.Silent(true)
	p := endsIn(t, state, time.Minute)
	if was := p.Token; p.Fresh(state) != nil || p.Token != was {
		t.Error("a token that lasts for a minute is not used")
	}
	p = endsIn(t, state, 0)
	if no := refusalOf(p.Fresh(state)); no == nil || no.Private || !strings.Contains(no.Words, "Try again in a few minutes") {
		t.Errorf("it says %v", no)
	}
	h.Silent(false)
	if err := p.Fresh(state); err != nil || theAccount(t, state).SignIn.Ended {
		t.Errorf("when the network is there again: %v", err)
	}
	// So does a client whose secret does not fit any more: that is no word about the person.
	put(t, register.Current().Git[0].ClientSecretFile, "another")
	if no := refusalOf(endsIn(t, state, 0).Fresh(state)); no == nil || theAccount(t, state).SignIn.Ended {
		t.Errorf("with a wrong secret it says %v", no)
	}
}

func TestADiskThatIsFullCostsNoPair(t *testing.T) {
	_, state, h := adaSignedIn(t)
	p := endsIn(t, state, time.Minute)
	was := p.Token
	if err := os.Mkdir(gitProvidersPath(state)+".tmp", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := p.Fresh(state); err != nil || p.Token != was || h.Renewals() != 0 {
		t.Errorf("it has %q after %d renewals, %v", p.Token, h.Renewals(), err)
	}
}

// An account with a token stays as it was, in both directions between the versions.
func TestTheListOfAnEarlierVersion(t *testing.T) {
	_, state, h := adaSignedIn(t)
	var old []struct {
		ID          string `json:"id"`
		TokenCipher string `json:"token_cipher"`
	}
	if err := json.Unmarshal([]byte(got(t, gitProvidersPath(state))), &old); err != nil || len(old) != 1 || old[0].TokenCipher == "" {
		t.Errorf("an earlier version reads %+v, %v", old, err)
	}
	p := theAccount(t, state)
	p.SignIn = GitSignIn{}
	if err := SaveGitProviders(state, []*GitProvider{p}); err != nil {
		t.Fatal(err)
	}
	if text := got(t, gitProvidersPath(state)); strings.Contains(text, "sign_in") {
		t.Errorf("an account with a token has %s", text)
	}
	if p := theAccount(t, state); p.SignedIn() || p.Fresh(state) != nil || p.login().signedIn != nil || h.Renewals() != 0 {
		t.Errorf("an account with a token is %+v", p)
	}
}

// inAProject starts an agent in a clone of the daemon, with the account of the project.
func inAProject(t *testing.T, r *Runtime, name, clone, config string, account ...gitLogin) (Caller, string) {
	t.Helper()
	dir := filepath.Join(r.stateDir, "workspaces", clone)
	put(t, filepath.Join(dir, ".git", "config"), config)
	if _, err := prepareClone(r.stateDir, dir, account...); err != nil {
		t.Fatal(err)
	}
	info, _, err := r.Spawn(SpawnSpec{Name: name, AgentSlug: "sovereign-shell", Cwd: dir, AgentArgs: []string{"-c", "sleep 60"}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Stop(name) })
	return Caller{Name: name, ID: info.AgentID}, dir
}

// Only the agents of the project get its login, and only for its server.
func TestWhoGetsTheLoginOfASignIn(t *testing.T) {
	r, state, h := adaSignedIn(t)
	account := theAccount(t, state)
	other := httptest.NewServer(http.NotFoundHandler())
	defer other.Close()

	ada, dir := inAProject(t, r, "ada", "one", "[remote \"origin\"]\n\turl = "+h.Repository()+"\n", account.login())
	config := got(t, filepath.Join(dir, ".git", "config"))
	if !strings.Contains(config, GitLoginCommand) || strings.Contains(config, "leakme") {
		t.Errorf("the settings of the clone are %s", config)
	}
	if env := r.prepareWorkspace(dir); len(env) != 1 || strings.Contains(env[0], "leakme") || !strings.HasSuffix(env[0], "="+r.agentsProgram()) {
		t.Errorf("an agent gets %q", env)
	}
	if user, password, err := r.GitLoginFor(ada, h.URL); err != nil || user != "oauth2" || password != account.Token {
		t.Errorf("the agent of the project gets %q %q, %v", user, password, err)
	}

	// Its project is at another server, and it writes the one of ada into its clone.
	bob, dir := inAProject(t, r, "bob", "two", "[remote \"origin\"]\n\turl = "+other.URL+"/o/r.git\n")
	put(t, filepath.Join(dir, ".git", "config"), config)
	r.prepareWorkspace(dir)
	for what, get := range map[string]func() (string, string, error){
		"an agent of another project":         func() (string, string, error) { return r.GitLoginFor(bob, h.URL) },
		"the agent of the project, elsewhere": func() (string, string, error) { return r.GitLoginFor(ada, other.URL) },
		"an agent that is gone":               func() (string, string, error) { return r.GitLoginFor(Caller{Name: "ada", ID: "x"}, h.URL) },
		"nobody":                              func() (string, string, error) { return r.GitLoginFor(Caller{Name: "ada"}, h.URL) },
	} {
		if user, password, err := get(); err == nil || user+password != "" {
			t.Errorf("%s gets %q %q", what, user, password)
		}
	}
	// The person disconnects the account.
	if err := DeleteGitProvider(state, account.ID, ""); err != nil {
		t.Fatal(err)
	}
	if user, password, err := r.GitLoginFor(ada, h.URL); err == nil || user+password != "" {
		t.Errorf("without the account the agent gets %q %q", user, password)
	}
}

// Somebody clones with the token of the sign-in in the address: that is no other account.
func TestTheTokenOfASignInIsNoOtherAccount(t *testing.T) {
	_, state, h := adaSignedIn(t)
	p := theAccount(t, state)
	if l, err := keepGitLogin(state, h.Repository(), "ada", p.Token, ""); err != nil || l.id != p.ID || theAccount(t, state).SignIn.Refresh != p.SignIn.Refresh {
		t.Errorf("it is kept as %q, %v", l.id, err)
	}
}

// An agent may ask for the token and write it into the address of its remote. Later that one has
// ended, and the next agent starts in the clone: the project keeps the account.
func TestAnEarlierTokenInTheRemote(t *testing.T) {
	r, state, h := adaSignedIn(t)
	ada, dir := inAProject(t, r, "ada", "one", "[remote \"origin\"]\n\turl = "+h.Repository()+"\n", theAccount(t, state).login())
	_, token, err := r.GitLoginFor(ada, h.URL)
	if err != nil {
		t.Fatal(err)
	}
	config := filepath.Join(dir, ".git", "config")
	put(t, config, strings.Replace(got(t, config), "url = http://", "url = http://oauth2:"+token+"@", 1))
	endsIn(t, state, 0)
	if _, now, err := r.GitLoginFor(ada, h.URL); err != nil || now == token {
		t.Fatalf("the token was not renewed: %v", err)
	}
	r.prepareWorkspace(dir)
	account := theAccount(t, state) // it is the only one
	if _, now, err := r.GitLoginFor(ada, h.URL); err != nil || now != account.Token || !account.SignedIn() {
		t.Errorf("the agent gets the earlier token: %v, %v", now == token, err)
	}
	if text := got(t, config); strings.Contains(text, token) || !strings.Contains(text, "url = "+h.Repository()) {
		t.Errorf("the settings of the clone are %s", text)
	}
}

// An account that needs a new sign-in, or cannot be renewed for the moment, hides no other one.
func TestAnAccountWithoutATokenHidesNoOther(t *testing.T) {
	r, state, h := adaSignedIn(t)
	theirs := theAccount(t, state).Token
	signIn(t, state, h)
	put(t, register.Current().Git[0].ClientSecretFile, "another")
	for _, ended := range []bool{false, true} {
		ada := theAccount(t, state)
		ada.SignIn.Ends, ada.SignIn.Ended = time.Now().Add(-time.Minute), ended
		bob := &GitProvider{ID: "gitea:" + h.URL + "#bob", Kind: GitProviderGitea, RepoURL: h.URL, Token: theirs, Login: "bob", RegisteredAt: ada.RegisteredAt.Add(-time.Hour)}
		if err := SaveGitProviders(state, []*GitProvider{ada, bob}); err != nil {
			t.Fatal(err)
		}
		if a, err := r.RepositoryAccess(h.Repository(), ""); err != nil || a == nil || a.Login != "bob" {
			t.Errorf("ended %v: %+v, %v", ended, a, err)
		}
		if err := SaveGitProviders(state, []*GitProvider{ada}); err != nil {
			t.Fatal(err)
		}
	}
}

func TestACloneWithASignIn(t *testing.T) {
	r, state, h := adaSignedIn(t)
	endsIn(t, state, 0)
	account, err := r.RepositoryAccess(h.Repository(), "")
	if err != nil || account == nil || h.Renewals() != 1 {
		t.Fatalf("the repository can be had with %+v, %v, after %d renewals", account, err, h.Renewals())
	}
	dir := WorkspaceDir(state, h.Repository())
	if err := r.CloneSignedIn("", dir, h.Repository(), account); err != nil {
		t.Fatal(err)
	}
	if projects, err := readProjects(state); err != nil || len(projects[filepath.Base(dir)].Accounts) != 1 || projects[filepath.Base(dir)].Accounts[0].ID != account.ID {
		t.Errorf("the projects are %+v, %v", projects, err)
	}
	if theAccount(t, state).ID != account.ID { // it fails when there are two
		t.Error("the account is another one")
	}
	// What is there needs no server.
	h.TakeBack()
	if err := r.CloneSignedIn("", dir, h.Repository(), endsIn(t, state, 0)); err != nil {
		t.Errorf("the clone cannot be opened again: %v", err)
	}
	if no := refusalOf(r.CloneSignedIn("", dir+"-2", h.Repository(), endsIn(t, state, 0))); no == nil || !strings.Contains(no.Words, "Sign in there again") {
		t.Errorf("a second clone says %v", no)
	}
}
