package scrummaster

import (
	"os"
	"path/filepath"
	"testing"
)

// The judge is a model with every right. Where only Agenity runs in its container nobody starts one (docs/adr/0094).
func TestNobodyJudgesBesideAgenity(t *testing.T) {
	dir := t.TempDir()
	ran, prompt := filepath.Join(dir, "ran"), filepath.Join(dir, "judge.md")
	for path, text := range map[string]string{filepath.Join(dir, "claude"): "#!/bin/sh\n: >'" + ran + "'\n", prompt: "judge"} {
		if err := os.WriteFile(path, []byte(text), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir+":/usr/bin:/bin")
	t.Setenv("CHEPHERD_AGENTS_APART", "1")
	if _, err := CallJudge(JudgeConfig{SystemPromptPath: prompt}, "what was written"); err == nil {
		t.Error("it judges")
	}
	if _, err := os.Stat(ran); err == nil {
		t.Error("a program began")
	}
}
