package main

import (
	"os"
	"os/exec"
	"testing"
)

// A mistyped option can be the one that says who may come in. The test runs itself, because an
// option like that ends the program.
func TestAnUnknownOptionStartsNoHub(t *testing.T) {
	if option := os.Getenv("HUB_OPTION"); option != "" {
		parseFlags([]string{option})
		os.Exit(9) // it would start now
	}
	for option, want := range map[string]int{"--help": 0, "--alowed-orgs=acme": 2, "--listen=:1": 9} {
		cmd := exec.Command(os.Args[0], "-test.run=^TestAnUnknownOptionStartsNoHub$")
		cmd.Env = append(os.Environ(), "HUB_OPTION="+option)
		_ = cmd.Run()
		if got := cmd.ProcessState.ExitCode(); got != want {
			t.Errorf("%s ends with %d, want %d", option, got, want)
		}
	}
}
