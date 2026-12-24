package cmd

import (
	"bytes"
	"strings"
	"testing"
)

// execute runs the program's command line and returns what it prints.
func execute(t *testing.T, args ...string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	rootCmd.SetArgs(args)
	rootCmd.SetOut(&out)
	rootCmd.SetErr(&out)
	t.Cleanup(func() {
		rootCmd.SetArgs(nil)
		rootCmd.SetOut(nil)
		rootCmd.SetErr(nil)
	})
	err := rootCmd.Execute()
	return out.String(), err
}

// The commands of the time when Agenity watched sessions in tmux are gone:
// `daemon` and `shadow` since v0.9.2 (#208), and the ones that only worked with
// their files. Each answers as any unknown word does, and no other command is
// proposed for it.
func TestCLIExcision_TheOldCommandsAreUnknown(t *testing.T) {
	// rootCmd is package-level mutable state. Don't t.Parallel.
	for _, verb := range []string{"daemon", "shadow", "dashboard", "new", "init", "live", "status", "setup"} {
		// Find first: a command that is back must not run here.
		if cmd, _, err := rootCmd.Find([]string{verb}); err == nil {
			t.Errorf("%q is a command: %q", verb, cmd.Short)
			continue
		}
		out, err := execute(t, verb)
		if err == nil || !strings.HasPrefix(err.Error(), `unknown command "`+verb+`"`) {
			t.Errorf("%q answers %v, want an unknown command", verb, err)
		}
		if strings.Contains(out, "Did you mean") {
			t.Errorf("%q proposes another command:\n%s", verb, out)
		}
	}
}

// Without a word the program prints its help, and the help begins with what it
// is and how to start it.
func TestTheBareCommandPrintsTheHelp(t *testing.T) {
	if rootCmd.Runnable() {
		t.Fatal("the command without a word does something of its own")
	}
	out, err := execute(t)
	if err != nil {
		t.Fatalf("it ends with an error: %v", err)
	}
	begin, _, _ := strings.Cut(out, "Usage:")
	if !strings.HasPrefix(begin, "Agenity is a runtime and dashboard") || !strings.Contains(begin, "\n  agenity run\n") {
		t.Errorf("the help begins with:\n%s", begin)
	}
}

// TestCLIExcision_RunIsCanonical — `chepherd run` IS registered (the
// single canonical entry per v0.9.2 architecture). This test is the
// positive-case complement to the excision test: if a
// future refactor accidentally removes runCmd registration, this
// fails. Together with the excision test, the pair pins the
// single-entry-point model.
//
// Refs #208.
func TestCLIExcision_RunIsCanonical(t *testing.T) {
	cmd, _, err := rootCmd.Find([]string{"run"})
	if err != nil {
		t.Fatalf("rootCmd.Find(\"run\") returned err = %v; run is the canonical entry", err)
	}
	if cmd == nil || cmd == rootCmd {
		t.Fatal("rootCmd.Find(\"run\") didn't resolve to a registered subcommand")
	}
	if cmd.Use != "run" {
		t.Errorf("cmd.Use = %q, want %q", cmd.Use, "run")
	}
}
