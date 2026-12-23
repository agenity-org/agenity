package cmd

import "testing"

func TestCommandName(t *testing.T) {
	for arg0, want := range map[string]string{
		"/usr/local/bin/agenity": "agenity",
		"agenity":                "agenity",
		"/usr/bin/chepherd":      "chepherd",
		"/tmp/cmd.test":          "chepherd",
	} {
		if got := commandName(arg0); got != want {
			t.Errorf("commandName(%q) = %q, want %q", arg0, got, want)
		}
	}
}
