package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// sharesSignIns gives the places the folders of the accounts, as a volume does: the container
// of an order that names an account sees that folder.
func (a *afar) sharesSignIns(r *Runtime) {
	a.t.Helper()
	at := farClaude
	a.t.Cleanup(func() { farClaude = at })
	farClaude = filepath.Join(a.t.TempDir(), "claude-login")
	a.there.sees = func(account string) {
		_ = os.Remove(farClaude)
		if err := os.Symlink(filepath.Join(a.state, accountsFolder, account, ".claude"), farClaude); err != nil {
			a.t.Error(err)
		}
	}
	write(a.t, filepath.Join(a.bin, "claude"), strings.Replace(asClaude, `$(cat "$login")`, "max", 1)+strings.ReplaceAll(strings.TrimPrefix(theProgram, "#!/bin/sh\n"), "BIN", a.bin))
	for id, p := range r.far.places {
		p.SignIns = true
		r.far.places[id] = p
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
