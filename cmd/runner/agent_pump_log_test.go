package main

import (
	"bytes"
	"log"
	"os"
	"strings"
	"testing"
)

// The arguments of an agent can hold a key (`--api-key …`).
func TestAgentStartLogLeavesOutTheArguments(t *testing.T) {
	var out bytes.Buffer
	log.SetOutput(&out)
	defer log.SetOutput(os.Stderr)

	sess, err := spawnAgentSession(&runnerConfig{
		agentSlug: "sovereign-shell",
		agentArgs: []string{"-c", "exit 0", "--api-key", "marker-key"},
	})
	if err != nil {
		t.Fatal(err)
	}
	<-sess.Done()

	got := out.String()
	if !strings.Contains(got, "agent PTY-session started") || !strings.Contains(got, "/bin/sh") {
		t.Errorf("the start is not in the log: %q", got)
	}
	if strings.Contains(got, "marker-key") {
		t.Errorf("an argument of the agent is in the log: %q", got)
	}
}
