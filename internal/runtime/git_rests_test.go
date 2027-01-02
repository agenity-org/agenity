package runtime

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/connectors"
	"github.com/agenity-org/agenity/internal/connectors/connectorstest"
	"github.com/agenity-org/agenity/internal/forge"
)

const daleFile = `version: agenity.org/v1
kind: connector
id: dale
name: Dale
about: The code of the dale.
picture: sign.svg
release: 1.0.0
gives:
  - {kind: code, by: adapter, address: "{address}", service: {rights: to write, tokens: [DALE_TOKEN]}}
asks:
  - {id: dale, name: Dale account, fields: [{id: address, name: Address}, {id: key, name: Token, secret: true}]}
adapter: run
reaches: ["{address}"]
`

const (
	atDale     = "https://git.dale.example"
	tokenThere = "made-up-secret-of-ada"
)

// dale is a Git service that a connector of a person brings.
func dale(t *testing.T) forge.Entry {
	t.Helper()
	connectorstest.Adds(t, connectors.Files{"connector.yaml": []byte(daleFile), "sign.svg": []byte("<svg/>"), "run": []byte("#!/bin/bash\n")}, map[string]string{"address": atDale})
	its, there := forge.Of("dale")
	if !there || its.Mark == "" {
		t.Fatalf("%v %+v", there, its)
	}
	return its
}

// everyWay says by which ways the token of the account at Dale leaves Agenity now: an agent that starts, one that works and
// pushes, a clone, and what Agenity does there itself.
func everyWay(t *testing.T, r *Runtime, by Caller, dir string) (ways []string) {
	t.Helper()
	has := func(way, token string) {
		if strings.Contains(token, tokenThere) {
			ways = append(ways, way)
		}
	}
	address := atDale + "/ada/app"
	accounts := must1(LoadGitProviders(r.stateDir))(t)
	if len(accounts) != 1 || !accounts[0].Connected() {
		t.Fatalf("the account is not there any more: %+v", accounts)
	}
	has("list", accounts[0].Token+accounts[0].APIToken())
	has("start", strings.Join(r.prepareWorkspace(dir), " "))
	_, password, _ := r.GitLoginFor(by, atDale)
	has("push", password)
	var refused error
	for way, ask := range map[string]func() ([]*GitProvider, error){
		"board": func() ([]*GitProvider, error) { return GitAccounts(r.stateDir, address) },
		"clone": func() ([]*GitProvider, error) { return r.Accounts(address, "") },
	} {
		_, err := r.whoMay(must1(ask())(t), address, func(_, token string) error {
			has(way, token)
			if token == "" {
				return &GitRefusal{Private: true, Words: "Nobody reads it without an account."}
			}
			return nil
		})
		if err != nil {
			refused = err
		}
	}
	if (len(ways) == 0) != (refused != nil) {
		t.Errorf("the token goes by %q, and the refusal is %v", ways, refused)
	}
	if refused != nil && refused.Error() != accounts[0].WhyRests() {
		t.Errorf("the person reads %q, want %q", refused, accounts[0].WhyRests())
	}
	slices.Sort(ways)
	return ways
}

func TestAnAccountThatRestsGoesNowhere(t *testing.T) {
	noPerson(t)
	its := dale(t)
	r, state := bareRuntime(t)
	gives := func(mark string) *GitProvider {
		t.Helper()
		account := &GitProvider{ID: "dale:" + atDale, Kind: "dale", RepoURL: atDale, Token: tokenThere, User: "ada", Login: "ada", For: mark, RegisteredAt: time.Now()}
		if err := SaveGitProviders(state, []*GitProvider{account}); err != nil {
			t.Fatal(err)
		}
		return account
	}
	account := gives(its.Mark)
	ada, dir := inAProject(t, r, "ada", "app", origin(atDale+"/ada/app"), account.login())
	if settings := got(t, filepath.Join(dir, ".git", "config")); !strings.Contains(settings, GitLoginCommand) || strings.Contains(settings, tokenThere) {
		t.Errorf("git asks Agenity each time, and its settings are %s", settings)
	}
	// An agent that starts has no token of a service whose program can be switched off. It asks for it at each push.
	all := []string{"board", "clone", "list", "push"}
	expects := func(what string, want ...string) {
		t.Helper()
		if ways := everyWay(t, r, ada, dir); !slices.Equal(ways, want) {
			t.Errorf("%s: the token goes by %q, want %q", what, ways, want)
		}
	}
	expects("on", all...)

	if err := connectors.Here.Switch("dale", connectors.Code, "dale", false); err != nil {
		t.Fatal(err)
	}
	expects("switched off")
	// A change of the list does not lose what rests.
	if err := changeGitAccounts(state, []GitProviderKind{"dale"}, func(p *GitProvider) (bool, error) { p.CommitName = "Ada"; return true, nil }); err != nil {
		t.Fatal(err)
	}
	expects("switched off, and the list is written")
	if err := connectors.Here.Switch("dale", connectors.Code, "dale", true); err != nil {
		t.Fatal(err)
	}
	expects("on again", all...)

	gives("the-mark-of-another-program")
	expects("for another program")
	if err := GitServicesGoOn(state, "", "dale"); err != nil {
		t.Fatal(err)
	}
	expects("after the yes of its person", all...)
}

// The same token that is typed again changes nothing about an account that rests, and it does not begin to go anywhere.
func TestWhatIsTypedForAnAccountThatRests(t *testing.T) {
	noPerson(t)
	dale(t)
	_, state := bareRuntime(t)
	if err := SaveGitProviders(state, []*GitProvider{{ID: "dale:" + atDale, Kind: "dale", RepoURL: atDale, Token: tokenThere, User: "ada", Login: "ada", For: "another", RegisteredAt: time.Now()}}); err != nil {
		t.Fatal(err)
	}
	l, err := keepGitLogin(state, atDale+"/ada/app", "ada", tokenThere, "")
	if err != nil || l.password != "" {
		t.Errorf("%+v, %v", l, err)
	}
	if all := must1(LoadGitProviders(state))(t); len(all) != 1 || !all[0].Rests() || all[0].Login != "ada" {
		t.Errorf("%+v", all)
	}
}

// What the installation or this build does not know any more rests too, and says so.
func TestAnAccountWithoutItsService(t *testing.T) {
	_, state := bareRuntime(t)
	if err := SaveGitProviders(state, []*GitProvider{{ID: "gone:" + atDale, Kind: "gone", RepoURL: atDale, Token: tokenThere, RegisteredAt: time.Now()}}); err != nil {
		t.Fatal(err)
	}
	p := must1(LoadGitProviders(state))(t)[0]
	if err := p.Fresh(state); p.Token != "" || !p.Connected() || err == nil || !strings.HasSuffix(err.Error(), "is switched off, or it is not there any more.") {
		t.Errorf("%+v, %v", p, err)
	}
	if logins := gitLogins(state); slices.ContainsFunc(logins, func(l gitLogin) bool { return l.id == p.ID }) {
		t.Errorf("%+v", logins)
	}
}
