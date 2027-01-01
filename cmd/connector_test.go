package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// commanded runs a command as a person types it.
func commanded(t *testing.T, args ...string) (string, error) {
	t.Helper()
	var out strings.Builder
	rootCmd.SetOut(&out)
	rootCmd.SetErr(&out)
	rootCmd.SetArgs(args)
	defer rootCmd.SetArgs(nil)
	err := rootCmd.Execute()
	return out.String(), err
}

// The example works as it is written, so whoever begins with it changes something that works.
func TestTheExampleOfAConnectorWorks(t *testing.T) {
	folder := filepath.Join(t.TempDir(), "mine")
	if says, err := commanded(t, "connector", "new", folder); err != nil {
		t.Fatal(says, err)
	}
	says, err := commanded(t, "connector", "try", folder)
	if err != nil || !strings.Contains(says, "It talks with api.example.com.") || !strings.Contains(says, "works") || !strings.Contains(says, "It says a word and writes it down.") {
		t.Fatalf("%v\n%s", err, says)
	}
	if says, err := commanded(t, "connector", "new", folder); err == nil {
		t.Error("it wrote over what somebody has changed:", says)
	}
}

// What is wrong is named, and the command ends with an error, so the pipeline of its author is red.
func TestAConnectorThatDoesNotWorkIsNamed(t *testing.T) {
	try := func(change func(folder string)) (string, error) {
		folder := filepath.Join(t.TempDir(), "mine")
		if says, err := commanded(t, "connector", "new", folder); err != nil {
			t.Fatal(says, err)
		}
		change(folder)
		return commanded(t, "connector", "try", folder)
	}
	writes := func(file, text string) func(string) {
		return func(folder string) {
			if err := os.WriteFile(filepath.Join(folder, file), []byte(text), 0o700); err != nil {
				t.Fatal(err)
			}
		}
	}
	replaces := func(old, new string) func(string) {
		return func(folder string) {
			b, err := os.ReadFile(filepath.Join(folder, "connector.yaml"))
			if err != nil || !strings.Contains(string(b), old) {
				t.Fatal(err, old)
			}
			writes("connector.yaml", strings.Replace(string(b), old, new, 1))(folder)
		}
	}
	elsewhere := strings.Join([]string{
		"#!/usr/bin/env python3", "import urllib.request", "try:", "    urllib.request.urlopen('https://elsewhere.example.com')", "except OSError:", "    pass",
		"print('Content-Type: audio/wav\\n\\nsound')"}, "\n")
	for what, one := range map[string]struct {
		change func(string)
		bad    bool
		says   string
	}{
		"a slip in the file":      {replaces("about:", "abuot:"), true, "abuot"},
		"an adapter that ends":    {writes("adapter.py", "#!/bin/bash\necho no such thing >&2\nexit 3\n"), true, "ended with an error (3). no such thing"},
		"a host outside its file": {writes("adapter.py", elsewhere), true, "wanted to reach elsewhere.example.com, which its file does not name."},
		"an account is missing":   {replaces(", optional: true", ""), false, "Not set: ACCOUNT_KEY (Example account, Key)."},
	} {
		says, err := try(one.change)
		if (err != nil) != one.bad || !strings.Contains(says+errorText(err), one.says) {
			t.Errorf("%s: %v\n%s", what, err, says)
		}
	}
	t.Setenv("ACCOUNT_KEY", "a-secret")
	if says, err := try(replaces(", optional: true", "")); err != nil || strings.Contains(says, "a-secret") || strings.Contains(says, "Not set") {
		t.Errorf("%v\n%s", err, says)
	}
}

func errorText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
