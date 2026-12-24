package cmd

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/agenity-org/agenity/internal/daemon/rc"
)

// rcIn runs `agenity rc <args>` with home as the person's home. The flags start
// at their defaults, as in a new process.
func rcIn(t *testing.T, home string, args ...string) (string, error) {
	t.Helper()
	t.Setenv("HOME", home)
	for _, name := range []string{"relay", "mode", "signaling-self"} {
		flag := rcEnableCmd.Flags().Lookup(name)
		if err := flag.Value.Set(flag.DefValue); err != nil {
			t.Fatal(err)
		}
	}
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout := os.Stdout
	os.Stdout = w
	rootCmd.SetArgs(append([]string{"rc"}, args...))
	failed := rootCmd.Execute()
	rootCmd.SetArgs(nil)
	os.Stdout = stdout
	w.Close()
	out, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	return string(out), failed
}

func rcFile(home string) string { return filepath.Join(home, ".config", "chepherd", "rc.toml") }

func writeRC(t *testing.T, home, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(rcFile(home)), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(rcFile(home), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

// saysWhatToGive checks the one text for a relay that is missing.
func saysWhatToGive(t *testing.T, err error) {
	t.Helper()
	if err == nil {
		t.Fatal("no error")
	}
	for _, want := range []string{
		"agenity rc enable --relay https://",
		"https://github.com/agenity-org/agenity/tree/main/relay",
		"does not connect to a relay yet",
	} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("the error does not say %q:\n%v", want, err)
		}
	}
	if strings.Contains(err.Error(), "chepherd.org") {
		t.Errorf("the error names the old address:\n%v", err)
	}
}

func TestRemoteControlNeedsARelay(t *testing.T) {
	for name, args := range map[string][]string{
		"without --relay":      {"enable"},
		"with the old default": {"enable", "--relay", "https://relay.chepherd.org"},
	} {
		t.Run(name, func(t *testing.T) {
			home := t.TempDir()
			out, err := rcIn(t, home, args...)
			saysWhatToGive(t, err)
			if out != "" {
				t.Errorf("it prints as if it had worked:\n%s", out)
			}
			if _, err := os.Stat(rcFile(home)); !os.IsNotExist(err) {
				t.Errorf("settings were written: %v", err)
			}
		})
	}
}

func TestRemoteControlRefusesWhatIsNoAddress(t *testing.T) {
	for _, relay := range []string{"relay.example.com", "relay.example.com:9889", "10.0.0.7:9889", "https://"} {
		home := t.TempDir()
		if _, err := rcIn(t, home, "enable", "--relay", relay); err == nil || !strings.Contains(err.Error(), "https://relay.example.com") {
			t.Errorf("--relay %s: %v", relay, err)
		}
		if _, err := os.Stat(rcFile(home)); !os.IsNotExist(err) {
			t.Errorf("--relay %s: settings were written: %v", relay, err)
		}
	}
}

func TestRemoteControlKeepsTheRelayYouGive(t *testing.T) {
	home := t.TempDir()
	if _, err := rcIn(t, home, "enable", "--relay", "https://relay.example.com"); err != nil {
		t.Fatal(err)
	}
	out, err := rcIn(t, home, "status")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "enabled") || !strings.Contains(out, "https://relay.example.com") {
		t.Errorf("status says:\n%s", out)
	}
}

func TestSelfHostedSignalingNeedsNoRelay(t *testing.T) {
	home := t.TempDir()
	if _, err := rcIn(t, home, "enable", "--signaling-self"); err != nil {
		t.Fatal(err)
	}
	text, err := os.ReadFile(rcFile(home))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(text), "self_signal = true") || strings.Contains(string(text), "chepherd.org") {
		t.Errorf("the settings are:\n%s", text)
	}
	out, err := rcIn(t, home, "status")
	if err != nil || !strings.Contains(out, "enabled") {
		t.Errorf("status says %v:\n%s", err, out)
	}
}

func TestStatusOfOldSettings(t *testing.T) {
	const old = "# Written by 'chepherd rc enable' — do not edit by hand.\n\n" +
		"relay       = \"https://relay.chepherd.org\"\nmode        = \"privacy\"\n"

	home := t.TempDir()
	writeRC(t, home, old+"self_signal = false\n")
	out, err := rcIn(t, home, "status")
	saysWhatToGive(t, err)
	if !strings.Contains(err.Error(), rcFile(home)) {
		t.Errorf("the error does not name the file:\n%v", err)
	}
	if out != "" {
		t.Errorf("it prints as if there were a relay:\n%s", out)
	}

	home = t.TempDir()
	writeRC(t, home, old+"self_signal = true\n")
	out, err = rcIn(t, home, "status")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "enabled") || strings.Contains(out, "chepherd.org") {
		t.Errorf("status with self-hosted signaling says:\n%s", out)
	}

	out, err = rcIn(t, t.TempDir(), "status")
	if err != nil || !strings.Contains(out, "disabled") {
		t.Errorf("status without settings says %v:\n%s", err, out)
	}
}

// The daemon does not connect to a relay yet, so no text may promise that
// somebody can reach it.
func TestNoTextPromisesAConnection(t *testing.T) {
	const yet = "does not connect to a relay yet"
	for _, c := range []*cobra.Command{rcCmd, rcEnableCmd, rcDisableCmd, rcStatusCmd} {
		for _, promise := range []string{"accepting", "accepts incoming", "listening", "peer count", "connection state", "egister"} {
			if strings.Contains(c.Short+c.Long, promise) {
				t.Errorf("the help of %q promises %q", c.CommandPath(), promise)
			}
		}
	}
	for _, c := range []*cobra.Command{rcCmd, rcEnableCmd} {
		if !strings.Contains(c.Long, yet) {
			t.Errorf("the help of %q does not say %q:\n%s", c.CommandPath(), yet, c.Long)
		}
	}

	home := t.TempDir()
	for _, args := range [][]string{{"enable", "--relay", "https://relay.example.com"}, {"status"}} {
		if out, err := rcIn(t, home, args...); err != nil || !strings.Contains(out, yet) {
			t.Errorf("rc %s does not say %q: %v\n%s", args[0], yet, err, out)
		}
	}
}

func TestEnableKeepsWhatAPersonWrote(t *testing.T) {
	const mine = "mode = \"relayed\"\nself_signal = false\nbastion_id = \"attic\"\nauth_token = \"mine\"\n"
	const own, other, old = "https://relay.example.com", "https://other.example.com", "https://relay.chepherd.org"
	for name, c := range map[string]struct {
		before string
		args   []string
		want   rc.Config
	}{
		"self-hosted signaling": {own, []string{"--signaling-self"}, rc.Config{RelayURL: own, SelfSignal: true, AuthToken: "mine"}},
		"the same relay":        {own, []string{"--relay", own}, rc.Config{RelayURL: own, AuthToken: "mine"}},
		// A token is for the relay it was made for, and no other one may see it.
		"another relay":   {own, []string{"--relay", other}, rc.Config{RelayURL: other}},
		"the old default": {old, []string{"--signaling-self"}, rc.Config{SelfSignal: true, AuthToken: "mine"}},
	} {
		t.Run(name, func(t *testing.T) {
			home := t.TempDir()
			writeRC(t, home, "relay = \""+c.before+"\"\n"+mine)
			out, err := rcIn(t, home, append([]string{"enable"}, c.args...)...)
			if err != nil {
				t.Fatal(err)
			}
			got, err := rc.LoadConfig(rcFile(home))
			if err != nil {
				t.Fatal(err)
			}
			if got.RelayURL != c.want.RelayURL || got.SelfSignal != c.want.SelfSignal || got.AuthToken != c.want.AuthToken || got.BastionID != "attic" {
				t.Errorf("the settings are now %+v, want %+v of attic", *got, c.want)
			}
			if gone := c.want.AuthToken == ""; strings.Contains(out, "auth_token") != gone {
				t.Errorf("the token is gone: %v, but the command says:\n%s", gone, out)
			}
		})
	}
}

func TestEnableReadsALineWithAComment(t *testing.T) {
	const own = "https://relay.example.com"
	home := t.TempDir()
	writeRC(t, home, "relay = \""+own+"\" # in the \"attic\"\nauth_token = \"mine\"\n")
	for _, args := range [][]string{{"--signaling-self"}, {"--signaling-self"}, {"--relay", own}} {
		if _, err := rcIn(t, home, append([]string{"enable"}, args...)...); err != nil {
			t.Fatal(err)
		}
		if got, err := rc.LoadConfig(rcFile(home)); err != nil || got.RelayURL != own || got.AuthToken != "mine" {
			t.Errorf("after rc enable %v the settings are %+v (%v)", args, got, err)
		}
	}
}

// Without --relay nothing changes, and the error does not deny the relay that
// the settings hold.
func TestEnableWithoutARelayOverSettings(t *testing.T) {
	const mine = "relay = \"https://relay.example.com\"\nauth_token = \"mine\"\n"
	home := t.TempDir()
	writeRC(t, home, mine)
	_, err := rcIn(t, home, "enable", "--mode", "relayed")
	saysWhatToGive(t, err)
	if strings.Contains(err.Error(), "no relay is set") {
		t.Errorf("there is one, but the error says:\n%v", err)
	}
	if text, err := os.ReadFile(rcFile(home)); err != nil || string(text) != mine {
		t.Errorf("the settings are now (%v):\n%s", err, text)
	}
}

// What the file does not say is not made up, and what cannot be read is not
// overwritten.
func TestEnableAddsNothing(t *testing.T) {
	home := t.TempDir()
	writeRC(t, home, "relay = \"https://relay.example.com\"\n")
	if _, err := rcIn(t, home, "enable", "--signaling-self"); err != nil {
		t.Fatal(err)
	}
	if text, err := os.ReadFile(rcFile(home)); err != nil || strings.Contains(string(text), "bastion_id") {
		t.Errorf("the settings are (%v):\n%s", err, text)
	}

	if os.Geteuid() == 0 {
		return // root reads every file
	}
	if err := os.Chmod(rcFile(home), 0o200); err != nil {
		t.Fatal(err)
	}
	if _, err := rcIn(t, home, "enable", "--relay", "https://other.example.com"); err == nil {
		t.Error("settings that cannot be read are overwritten")
	}
}
