package runtime

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/ptyhost/session"
)

// asCodexThere stands for Codex, here and in a container, where whoever signs in types their address. At a sign-in it takes the
// file away and writes a new one, as the real one does.
const asCodexThere = `#!/bin/sh
at=${CODEX_HOME:-$HOME/.codex}
file=$at/auth.json
case "$(readlink "$file")" in /run/claude-login/*) file=$STAND_IN_LOGIN/auth.json ;; esac # here, as the container of a question has it
who() { cat "$file" 2>/dev/null; }
case "$*" in
--version) echo 'codex-cli 0.180.0'; exit ;;
"login status") [ -z "$(who)" ] || exit 0; echo 'Not logged in' >&2; exit 1 ;;
"-c cli_auth_credentials_store=file login --device-auth")
	printf 'Enter this one-time code: '
	read -r mail
	[ "$mail" = wrong ] && exit 1
	rm -f "$at/auth.json"
	printf %s "$mail" > "$at/auth.json"; exit ;;
logout) rm -f "$at/auth.json"; exit ;;
app-server)
	while read -r q; do case "$q" in
	*'"initialize"'*) echo '{"id":1,"result":{}}' ;;
	*account/read*)
		[ -n "$(who)" ] || { echo '{"id":2,"result":{"account":null,"requiresOpenaiAuth":true}}'; continue; }
		printf '{"id":2,"result":{"account":{"type":"chatgpt","email":"%s","planType":"plus"}}}\n' "$(who)" ;;
	*rateLimits/read*) echo '{"id":3,"result":{"rateLimits":{"primary":{"usedPercent":10,"windowDurationMins":300,"resetsAt":4000000000}}}}' ;;
	esac; done
	exit ;;
esac
grep -q '^forced_login_method = "chatgpt"' "$at/config.toml" || { echo no settings; exit 3; }
env > "$HOME/env-of-the-agent"
echo "I am $CHEPHERD_AGENT_NAME"
echo '› 1. Open restricted'
read -r enter
printf '\033[2J\033[H  ← for agents\n'
while read -r line; do echo "heard: $line"; done
`

// inTheCluster starts an agent on Codex there, with an account when one is named.
func (a *afar) inTheCluster(r *Runtime, name, account string) (*SessionInfo, *session.Session) {
	a.t.Helper()
	info, s, err := r.Spawn(SpawnSpec{Name: name, AgentSlug: "codex", Where: "kubernetes", RepoURL: a.git, ClaudeTokenID: account})
	if err != nil {
		a.t.Fatal(err)
	}
	return info, s
}

// emptyHome is what the next container begins with.
func (a *afar) emptyHome() {
	a.t.Helper()
	if err := errors.Join(os.RemoveAll(farHome), os.MkdirAll(farHome, 0o700)); err != nil {
		a.t.Fatal(err)
	}
}

func (a *afar) types(s *session.Session, text string) {
	a.t.Helper()
	a.shows(s, "one-time code")
	if _, err := s.Write([]byte(text + "\r")); err != nil {
		a.t.Fatal(err)
	}
}

// connectedToChatGPT is an account that somebody has signed in to here.
func (a *afar) connectedToChatGPT(id, mail string) {
	a.t.Helper()
	at := filepath.Join(a.state, accountsFolder, id)
	write(a.t, filepath.Join(at, ".codex", "auth.json"), mail)
	write(a.t, filepath.Join(at, "account.json"), fmt.Sprintf(`{"id":%q,"email":%q,"added":"2026-12-30T10:00:00Z"}`, id, mail))
}

// An agent on Codex gets a container as one on Claude Code does: a person signs in there once for its account, and the sign-in
// is on the disk of that account alone. The one that is here stays here.
func TestAnAgentOnChatGPTInTheCluster(t *testing.T) {
	a := newAfar(t)
	r := a.daemon()
	disks := a.hasFoldersOfItsOwn(r)
	const account = "chatgpt-1"
	a.connectedToChatGPT(account, "ann@example.org")
	signIn := filepath.Join(disks, account, "auth.json")
	goes := func() string { return r.StartsIn("kubernetes", &SpawnSpec{AgentSlug: "codex", ByPerson: true}) }
	if got := r.PlaceFor("codex"); got != "kubernetes" {
		t.Errorf("the place of a new one is %q", got)
	}
	if got := goes(); got != "here" {
		t.Errorf("before anybody has signed in there, one goes to %q", got)
	}
	asks := func() (all string) {
		for _, one := range r.SignInsThere("") {
			all += one.Kind + " " + one.Account + " " + one.Label + ", "
		}
		return all
	}
	if got, want := asks(), "chatgpt chatgpt-1 ann@example.org, "; !strings.HasSuffix(got, want) {
		t.Errorf("the page asks %q", got)
	}

	// Somebody else's subscription is none for the agents of this account.
	_, s := a.inTheCluster(r, "ada", account)
	a.shows(s, "Sign in to ChatGPT here once, for all agents of this account in the cluster.")
	until(t, "the card says who has to do what", func() bool {
		now := infoOf(r, "ada")
		return now != nil && now.Far != nil && now.Far.Says == "Somebody has to sign in to ChatGPT in its terminal, once for all agents of its account in the cluster."
	})
	a.types(s, "bob@example.org")
	a.shows(s, "You signed in as bob@example.org")
	<-s.Done()
	if isThere(signIn) || r.signedInThere(account) || strings.Contains(string(s.RingSnapshot()), "I am ada") {
		t.Errorf("the sign-in of somebody else counts: %s", s.RingSnapshot())
	}
	if err := r.Stop("ada"); err != nil {
		t.Fatal(err)
	}

	// In the window of the account, and after it nobody is asked again.
	a.emptyHome()
	l := a.signsIn(r, account, "ann@example.org")
	if over, is := l.Over(); !over || !is || !strings.Contains(string(l.Session.RingSnapshot()), `Sign in to ChatGPT here once, for all agents of the account "ann@example.org" in the cluster.`) {
		t.Fatalf("over %v, signed in %v: %s", over, is, l.Session.RingSnapshot())
	}
	if got := mustRead(t, signIn); got != "ann@example.org" {
		t.Errorf("on the disk of the account is %q", got)
	}
	if got := goes(); got != "kubernetes" || strings.Contains(asks(), "chatgpt") {
		t.Errorf("after it one goes to %q, and the page asks %q", got, asks())
	}
	a.emptyHome()
	info, s := a.inTheCluster(r, "bob", "")
	a.shows(s, "I am bob")
	a.shows(s, "← for agents") // Agenity has answered what it asks about the folder
	if strings.Contains(string(s.RingSnapshot()), "one-time code") || info.ClaudeAccount != account {
		t.Errorf("the next one is on %q: %s", info.ClaudeAccount, s.RingSnapshot())
	}
	run := r.farOf(info.ID)
	if at := strings.TrimSpace(a.in(run, `readlink "$HOME/.codex/auth.json"`)); at != farClaude+"/auth.json" {
		t.Errorf("its sign-in is at %q", at)
	}
	env := "\n" + a.in(run, `cat "$HOME/env-of-the-agent"`)
	if !strings.Contains(env, "\nHTTPS_PROXY="+farAddress+"\n") || strings.Contains(env, "AGENITY_") || strings.Contains(env, "ann@example.org") {
		t.Errorf("it begins with %s", env)
	}
	settings := a.in(run, `cat "$HOME/.codex/config.toml"`)
	for _, want := range []string{farAddress + "/mcp", "\n[shell_environment_policy]\nexclude = [\"HTTPS_PROXY\", \"NO_PROXY\"]\n"} {
		if !strings.Contains(settings, want) {
			t.Errorf("its settings have no %q: %s", want, settings)
		}
	}
	if here := mustRead(t, filepath.Join(a.state, accountsFolder, account, ".codex", "auth.json")); here != "ann@example.org" {
		t.Errorf("the sign-in here is %q", here)
	}
}

// Where a cluster has no disk for each account, and on the computer of a stranger, somebody signs in for each agent, and that
// goes away with its computer. What lies here for the others goes nowhere.
func TestChatGPTWithoutADiskForItsAccount(t *testing.T) {
	a := newAfar(t)
	r := a.daemon()
	a.sharesSignIns(r)
	a.connectedToChatGPT("chatgpt-1", "ann@example.org")
	if got := r.PlaceFor("codex"); got != "" {
		t.Errorf("one that nobody sends there goes to %q", got)
	}
	info, s := a.inTheCluster(r, "ada", "")
	a.shows(s, "Sign in to ChatGPT for this agent. The sign-in stays on this computer and goes away with it.")
	a.types(s, "ann@example.org")
	a.shows(s, "I am ada")
	if o := a.there.orders[0]; o.SignIn != "" || info.ClaudeAccount != "" {
		t.Errorf("the order names %q, and the page %q", o.SignIn, info.ClaudeAccount)
	}
	if at := strings.TrimSpace(a.in(r.farOf(info.ID), `readlink "$HOME/.codex/auth.json"`)); at != farHome+"/.claude/auth.json" {
		t.Errorf("its sign-in is at %q", at)
	}
}

// Where nobody has signed in to ChatGPT here, the agents of one person in the cluster share one account there.
func TestTheFirstAccountOfChatGPTInTheCluster(t *testing.T) {
	a := newAfar(t)
	r := a.daemon()
	a.hasFoldersOfItsOwn(r)
	spec := SpawnSpec{AgentSlug: "codex"}
	if err := r.signInThere(&spec, r.far.places["kubernetes"]); err != nil || spec.account != "chatgpt" {
		t.Errorf("it is on %q, %v", spec.account, err)
	}
	for account, want := range map[string]*signer{"chatgpt": codexSigns, "chatgpt-lee": codexSigns, "claude": claudeSigns, "claude-lee": claudeSigns, "work": claudeSigns} {
		if signerOf(account) != want {
			t.Errorf("%s is no account of %s", account, want.maker)
		}
	}
	for person, want := range map[string]string{"": "chatgpt", "lee": "chatgpt-lee"} {
		if got := firstAccountOf(codexSigns, person); got != want {
			t.Errorf("that of %q is %q", person, got)
		}
	}
}
