package cmd

import (
	"os/exec"
	"strings"
	"testing"
)

func TestLineSeesAGitLab(t *testing.T) {
	for address, file := range map[string]string{
		"":                               ".github/workflows/agenity.yml",
		"https://github.com/ada/app.git": ".github/workflows/agenity.yml",
		"https://gitlab.com/ada/app.git": ".gitlab-ci.yml",
	} {
		dir := t.TempDir()
		if out, err := exec.Command("git", "init", "-q", dir).CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		if address != "" {
			if out, err := exec.Command("git", "-C", dir, "remote", "add", "origin", address).CombinedOutput(); err != nil {
				t.Fatalf("%v: %s", err, out)
			}
		}
		var out strings.Builder
		if err := writeLine(&out, dir, "go", false); err != nil {
			t.Fatal(err)
		}
		if text := out.String(); !strings.Contains(text, file) || !strings.Contains(text, "none yet: walk, deploy, undo") || !strings.Contains(text, "agenity mise run check") {
			t.Errorf("%q: %s", address, text)
		}
	}
	if err := writeLine(&strings.Builder{}, t.TempDir(), "", false); err == nil {
		t.Error("an empty folder without a stack got a line")
	}
}
