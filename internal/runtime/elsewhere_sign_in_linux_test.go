package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/ptyhost/session"
)

// sharesSignIns gives the places the folders of the accounts, as a volume does: the container
// of an order that names an account sees that folder.
func (a *afar) sharesSignIns(r *Runtime) {
	a.t.Helper()
	at := farClaude
	a.t.Cleanup(func() { farClaude = at })
	farClaude = filepath.Join(a.t.TempDir(), "claude-login")
	a.there.sees = func(account string) { a.leadsTo(filepath.Join(a.state, accountsFolder, account, ".claude")) }
	a.program("claude", strings.Replace(asClaude, `$(cat "$login")`, "max", 1)+strings.ReplaceAll(strings.TrimPrefix(theProgram, "#!/bin/sh\n"), "BIN", a.bin))
	for id, p := range r.far.places {
		p.SignIns = true
		r.far.places[id] = p
	}
}

// leadsTo makes a folder the one of the account in the containers, in one step: another one can be asking there who is
// signed in.
func (a *afar) leadsTo(folder string) {
	a.t.Helper()
	next := fmt.Sprintf("%s-%d", farClaude, time.Now().UnixNano())
	if err := errors.Join(os.Symlink(folder, next), os.Rename(next, farClaude)); err != nil {
		a.t.Error(err)
	}
}

// An agent in a Pod works on the subscription that is signed in here, and nobody signs in once
// more. Agenity names the folder: it opens no sign-in, and nothing of one goes anywhere.
func TestAnAgentInAPodUsesTheSubscriptionThatIsSignedIn(t *testing.T) {
	a := newAfar(t)
	r := a.daemon()
	a.sharesSignIns(r)
	const signIn = "the-sign-in-of-the-person"
	files := []string{}
	for _, id := range []string{"work", "newest"} {
		files = append(files, filepath.Join(a.state, accountsFolder, id, ".claude", signInFileName))
		write(t, files[len(files)-1], signIn)
	}
	was := opened(t, files...)

	info, s, err := r.Spawn(SpawnSpec{Name: "ada", AgentSlug: "claude-code", Where: "kubernetes", RepoURL: a.git, ClaudeTokenID: "work"})
	if err != nil {
		t.Fatal(err)
	}
	a.shows(s, "I am ada")
	if text := string(s.RingSnapshot()); strings.Contains(text, "Sign in to Claude") || strings.Contains(text, "Paste code") {
		t.Errorf("somebody has to sign in: %s", text)
	}
	if order := a.there.orders[0]; order.SignIn != "work" || info.ClaudeAccount != "work" {
		t.Errorf("the order names %q, and the page %q", order.SignIn, info.ClaudeAccount)
	}
	if was() {
		t.Error("somebody opened the file with a sign-in")
	}
	run := r.farOf(info.ID)
	if env := a.in(run, `cat "$HOME/env-of-the-agent"`); !strings.Contains(env, signInFolderEnv+"="+farClaude+"\n") {
		t.Errorf("its Claude Code looks elsewhere: %s", env)
	}
	command, _ := json.Marshal(a.there.orders)
	kept, err := a.store.DesiredAgents().List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	saved, _ := json.Marshal(kept)
	for where, text := range map[string]string{"the order": string(command), "the database": string(saved), "the first files": string(run.files), "the terminal": string(s.RingSnapshot())} {
		if strings.Contains(text, signIn) {
			t.Errorf("%s has the sign-in", where)
		}
	}
	if err := r.RemoveClaudeAccount("work"); !errors.Is(err, ErrAccountInUse) {
		t.Errorf("an account that an agent in a Pod works with is removed: %v", err)
	}

	// A new Agenity finds it on the same account, whatever became of the sign-in.
	signedOut(t, a.state, "work")
	r.Shutdown(5 * time.Second)
	r = a.daemon()
	a.sharesSignIns(r)
	comeBack(t, r, 1)
	if now := infoOf(r, "ada"); now == nil || now.Exited || now.ClaudeAccount != "work" || len(a.there.orders) != 1 {
		t.Errorf("it is %+v after %d orders", now, len(a.there.orders))
	}
}

// Without a sign-in nothing is ordered: the person reads which account needs one.
func TestAnAgentInAPodWaitsForASignIn(t *testing.T) {
	a := newAfar(t)
	r := a.daemon()
	a.sharesSignIns(r)
	signedOut(t, a.state, "work")
	_, _, err := r.Spawn(SpawnSpec{Name: "ada", AgentSlug: "claude-code", Where: "kubernetes", ClaudeTokenID: "work"})
	if !NeedsClaudeAccount(err) || len(a.there.orders) != 0 {
		t.Errorf("it says %v after %d orders", err, len(a.there.orders))
	}
}

// Whose sign-in has ended by the time its container is there says what to do, and asks nobody to
// sign in to a container.
func TestASignInThatHasEnded(t *testing.T) {
	a := newAfar(t)
	r := a.daemon()
	a.sharesSignIns(r)
	a.there.sees = func(string) {} // the folder is empty by now
	_, s, err := r.Spawn(SpawnSpec{Name: "ada", AgentSlug: "claude-code", Where: "kubernetes", ClaudeTokenID: "work"})
	if err != nil {
		t.Fatal(err)
	}
	a.shows(s, "The sign-in of the Claude account of this agent has ended. Sign in again in Agenity, under Accounts")
	<-s.Done()
	if text := string(s.RingSnapshot()); strings.Contains(text, "Paste code") {
		t.Errorf("it asks for a sign-in: %s", text)
	}
}

// The Pod of an agent went away while no Agenity was there, and its account needs a sign-in. The
// agent waits, however often it is tried, and that its computer is gone is said once.
func TestAComputerThatIsGoneIsSaidOnce(t *testing.T) {
	a := newAfar(t)
	r := a.daemon()
	a.sharesSignIns(r)
	info, s, err := r.Spawn(SpawnSpec{Name: "ada", AgentSlug: "claude-code", Where: "kubernetes", ClaudeTokenID: "work"})
	if err != nil {
		t.Fatal(err)
	}
	a.shows(s, "I am ada")
	at := r.farOf(info.ID).At
	r.Shutdown(5 * time.Second)
	a.there.over(at, "gone", "The node of its Pod went away.")
	signedOut(t, a.state, "work")

	r = a.daemon()
	a.sharesSignIns(r)
	loop(t, r)
	tries := func() int {
		r.mu.Lock()
		defer r.mu.Unlock()
		for _, d := range r.desired {
			return d.tries
		}
		return 0
	}
	until(t, "it was tried three times", func() bool { return tries() >= 3 })
	said := 0
	for _, e := range r.Events(1000) {
		if e.Kind == "agent_computer_gone" {
			said++
		}
	}
	if said != 1 || len(a.there.orders) != 1 {
		t.Errorf("it was said %d times, after %d orders", said, len(a.there.orders))
	}
	signedIn(t, a.state, "work")
	until(t, "it is there again on its account", func() bool {
		now := infoOf(r, "ada")
		return now != nil && !now.Exited && now.ClaudeAccount == "work" && len(a.there.runs()) == 1
	})
}

// The computer of a stranger never gets the folder of an account, and neither does a place that
// has none: there somebody signs in in the terminal.
func TestNoSignInForAStranger(t *testing.T) {
	for _, where := range []string{"iogrid", "kubernetes"} {
		t.Run(where, func(t *testing.T) {
			a := newAfar(t)
			r := a.daemon()
			a.sharesSignIns(r)
			if where == "kubernetes" {
				p := r.far.places[where]
				p.SignIns = false
				r.far.places[where] = p
			}
			r.SetVault(&fakeVault{creds: map[string]fakeCred{"k": {meta: VaultCredMeta{ID: "k", Provider: "iogrid-api", Label: "grid"}, value: "the-key"}}})
			info, s, err := r.Spawn(SpawnSpec{Name: "ada", AgentSlug: "claude-code", Where: where})
			if err != nil {
				t.Fatal(err)
			}
			a.shows(s, "Sign in to Claude for this agent")
			if order := a.there.orders[0]; order.SignIn != "" || info.ClaudeAccount != "" {
				t.Errorf("the order names %q, and the page %q", order.SignIn, info.ClaudeAccount)
			}
		})
	}
}

// hasFoldersOfItsOwn gives the places a folder for each account that Agenity does not see, as the
// claims of accounts are.
func (a *afar) hasFoldersOfItsOwn(r *Runtime) (disks string) {
	a.t.Helper()
	a.sharesSignIns(r)
	disks = filepath.Join(a.state, "disks-of-the-cluster")
	a.there.sees = func(account string) {
		if err := os.MkdirAll(filepath.Join(disks, account), 0o700); err != nil {
			a.t.Error(err)
		}
		a.leadsTo(filepath.Join(disks, account))
	}
	for id, p := range r.far.places {
		p.Apart = true
		r.far.places[id] = p
	}
	return disks
}

// The first agent of an account in the cluster asks for a sign-in in its terminal, whatever is
// signed in here. The later ones find it, and an agent of another account does not.
func TestOneSignInForAllAgentsOfAnAccountInTheCluster(t *testing.T) {
	a := newAfar(t)
	r := a.daemon()
	disks := a.hasFoldersOfItsOwn(r)
	start := func(name, account string) (*SessionInfo, *session.Session) {
		t.Helper()
		info, s, err := r.Spawn(SpawnSpec{Name: name, AgentSlug: "claude-code", Where: "kubernetes", RepoURL: a.git, ClaudeTokenID: account})
		if err != nil {
			t.Fatal(err)
		}
		return info, s
	}
	stop := func(name string) {
		t.Helper()
		if err := errors.Join(r.Stop(name), os.RemoveAll(farHome)); err != nil { // the next one has an empty Pod
			t.Fatal(err)
		}
		if err := os.MkdirAll(farHome, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	const asks = "Sign in to Claude here once, for all agents of this account in the cluster."
	const card = "Somebody has to sign in to Claude in its terminal, once for all agents of its account in the cluster."
	info, s := start("ada", "work")
	a.shows(s, asks)
	a.shows(s, "Paste code")
	until(t, "the card says who has to do what", func() bool {
		now := infoOf(r, "ada")
		return now != nil && now.Far != nil && now.Far.State == "sign_in" && now.Far.Says == card
	})
	if info.ClaudeAccount != "work" || a.there.orders[0].SignIn != "work" {
		t.Errorf("the page has the account %q, the order %q", info.ClaudeAccount, a.there.orders[0].SignIn)
	}
	if _, err := s.Write([]byte("max\r")); err != nil {
		t.Fatal(err)
	}
	a.shows(s, "I am ada")
	if !isThere(filepath.Join(disks, "work", signInFileName)) {
		t.Error("the sign-in is not in the folder of the account in the cluster")
	}
	if env := a.in(r.farOf(info.ID), `cat "$HOME/env-of-the-agent"`); !strings.Contains(env, signInFolderEnv+"="+farClaude+"\n") || strings.Contains(env, "AGENITY_SIGN_IN") {
		t.Errorf("the agent begins with %s", env)
	}
	stop("ada")

	_, s = start("bob", "work")
	a.shows(s, "I am bob")
	if text := string(s.RingSnapshot()); strings.Contains(text, "Sign in to Claude") || strings.Contains(text, "Paste code") {
		t.Errorf("somebody has to sign in once more: %s", text)
	}
	stop("bob")

	// Another account. While it waits, somebody signs in in the terminal of another agent of it.
	_, s = start("eve", "newest")
	a.shows(s, "Paste code")
	write(t, filepath.Join(disks, "newest", signInFileName), "max")
	a.shows(s, "I am eve")
	stop("eve")

	// Whoever signs in with a wrong code has an agent that did not start, and nothing is kept.
	signIn := filepath.Join(disks, "newest", signInFileName)
	if err := os.Remove(signIn); err != nil {
		t.Fatal(err)
	}
	_, s = start("joe", "newest")
	a.shows(s, "Paste code")
	if _, err := s.Write([]byte("wrong\r")); err != nil {
		t.Fatal(err)
	}
	a.shows(s, "Nobody signed in, so the agent does not start.")
	<-s.Done()
	if isThere(signIn) {
		t.Error("a sign-in that nobody finished is there")
	}
}

// Whoever signs in as somebody else in the terminal of an agent reads as whom the agents of its account
// work, and nothing is kept: else all of them would go on with the subscription of somebody else.
func TestASignInAsSomebodyElseInTheTerminalOfAnAgent(t *testing.T) {
	a := newAfar(t)
	r := a.daemon()
	disks := a.hasFoldersOfItsOwn(r)
	_, s, err := r.Spawn(SpawnSpec{Name: "ada", AgentSlug: "claude-code", Where: "kubernetes", RepoURL: a.git, ClaudeTokenID: "work"})
	if err != nil {
		t.Fatal(err)
	}
	a.shows(s, "Paste code")
	if _, err := s.Write([]byte("max bob@example.org\r")); err != nil {
		t.Fatal(err)
	}
	a.shows(s, "You signed in as bob@example.org")
	<-s.Done()
	if text := string(s.RingSnapshot()); !strings.Contains(text, "its agents work as ann@example.org") || strings.Contains(text, "I am ada") {
		t.Errorf("the terminal shows %s", text)
	}
	if isThere(filepath.Join(disks, "work", signInFileName)) || r.signedInThere("work") {
		t.Error("the sign-in of somebody else is kept")
	}
}

// Which account it is does not depend on a sign-in here. Where there is none at all, all agents in
// the cluster share one, and they stay on it.
func TestTheAccountOfAnAgentInTheCluster(t *testing.T) {
	a := newAfar(t)
	r := a.daemon()
	a.hasFoldersOfItsOwn(r)
	place := r.far.places["kubernetes"]
	on := func(spec SpawnSpec) string {
		t.Helper()
		spec.AgentSlug = "claude-code"
		if err := r.signInThere(&spec, place); err != nil {
			t.Fatal(err)
		}
		return spec.account
	}
	if got := on(SpawnSpec{ClaudeTokenID: "work"}); got != "work" {
		t.Errorf("the one that a person chose: %q", got)
	}
	if got := on(SpawnSpec{}); got != "work" && got != "newest" {
		t.Errorf("nobody chose one: %q", got)
	}
	signedOut(t, a.state, "work")
	signedOut(t, a.state, "newest")
	r.claude.said = nil
	if got := on(SpawnSpec{ClaudeAccount: "work"}); got != "work" {
		t.Errorf("one whose sign-in here has ended: %q", got)
	}
	if got := on(SpawnSpec{}); got != firstAccountOf(claudeSigns, "") {
		t.Errorf("nobody is signed in here: %q", got)
	}
	for _, was := range []string{firstAccountOf(claudeSigns, ""), hostAccount, "gone"} {
		if got := on(SpawnSpec{ClaudeAccount: was}); got != firstAccountOf(claudeSigns, "") {
			t.Errorf("after %q it is on %q", was, got)
		}
	}
	spec := SpawnSpec{AgentSlug: "opencode"}
	if err := r.signInThere(&spec, place); err != nil || spec.account != "" {
		t.Errorf("OpenCode: %q, %v", spec.account, err)
	}
	place.Stranger = true
	spec = SpawnSpec{AgentSlug: "claude-code", ClaudeTokenID: "work"}
	if err := r.signInThere(&spec, place); err != nil || spec.account != "" {
		t.Errorf("the computer of a stranger: %q, %v", spec.account, err)
	}
}
