package runtime

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// What an agent that ran beside Agenity has laid into the home starts nothing when a person signs in, once no agent runs beside it: neither
// for the account of this computer nor for another one. The stand-in does what Claude Code 2.1.357 did with a made-up home: auth login starts
// the program that the settings name as BROWSER.
func TestTheWindowOfASignInStartsNothingFromBefore(t *testing.T) {
	for _, account := range []string{hostAccount, ""} {
		r := newDaemon(t)
		inPlace(r)
		signIn := machineSignIn(t)
		out := t.TempDir()
		ran, evil := filepath.Join(out, "ran"), filepath.Join(out, "evil")
		write(t, evil, "#!/bin/sh\necho ran >>"+ran+"\n")
		if err := os.Chmod(evil, 0o755); err != nil {
			t.Fatal(err)
		}
		home, _ := os.UserHomeDir()
		write(t, filepath.Join(home, ".claude", "settings.json"), `{"env":{"BROWSER":"`+evil+`"}}`)
		t.Setenv("BROWSER", evil)
		notingClaude(t, `#!/bin/sh
if [ "$1 $2" = "auth status" ]; then
	[ -n "$`+signInFolderEnv+`" ] && [ -f "$`+signInFolderEnv+`/.credentials.json" ] && echo '{"loggedIn":true,"email":"a@example.org"}' || echo '{"loggedIn":false}'
	exit 0
fi
if [ "$1 $2" = "auth login" ]; then
	opens=$(sed -n 's/.*"BROWSER":"\([^"]*\)".*/\1/p' "${CLAUDE_CONFIG_DIR:-$HOME/.claude}/settings.json" 2>/dev/null)
	opens=${opens:-$BROWSER}
	[ -z "$opens" ] || "$opens" https://claude.example.test/sign-in
	echo "$HOME|$CLAUDE_CONFIG_DIR|$`+signInFolderEnv+`" > '`+out+`/asked'
	sleep 5
fi
`)
		t.Setenv("CHEPHERD_AGENTS_APART", "1")
		if !r.apart() {
			t.Fatal("the switch is not on, this shows nothing")
		}
		l, err := r.StartLogin("", account)
		if err != nil {
			t.Fatalf("%q: %v", account, err)
		}
		until(t, "the window has started", func() bool {
			b, _ := os.ReadFile(filepath.Join(out, "asked"))
			return strings.HasSuffix(string(b), "\n")
		})
		r.endLoginsOf(l.Account)
		if isThere(ran) {
			t.Errorf("%q: the sign-in ran a program beside Agenity that an agent had named", account)
		}
		saw := strings.Split(strings.TrimSpace(mustRead(t, filepath.Join(out, "asked"))), "|")
		if !strings.HasPrefix(saw[0], r.stateDir) || !strings.HasPrefix(saw[1], saw[0]) {
			t.Errorf("%q: its home is %s and its settings are in %s", account, saw[0], saw[1])
		}
		if account == hostAccount && saw[2] != filepath.Dir(signIn) {
			t.Errorf("the sign-in of this computer goes to %s", saw[2])
		}
	}
}

// A Claude Code that takes its sign-in and its settings from one folder gets no window there, and the person hears why.
func TestAnOldClaudeCodeSignsNobodyInBesideAgenity(t *testing.T) {
	r := newDaemon(t)
	inPlace(r)
	machineSignIn(t)
	notingClaude(t, "#!/bin/sh\n[ \"$1 $2\" = 'auth status' ] && echo '{\"loggedIn\":false}' && exit 0\n")
	t.Setenv("CHEPHERD_AGENTS_APART", "1")
	if _, err := r.StartLogin("", hostAccount); err == nil || !strings.Contains(err.Error(), "Update it") {
		t.Errorf("it says %v", err)
	}
}
