package register

import (
	"strings"
	"testing"
)

// What a person reads for a model is made here once. No page and no sentence of the daemon makes another one.
func TestNameOf(t *testing.T) {
	for id, name := range map[string]string{
		"claude-opus-5-6":           "Opus 5.6",
		"claude-opus-5-6[1m]":       "Opus 5.6",
		"claude/claude-sonnet-5-6":  "Sonnet 5.6",
		"claude-haiku-4-5-20251001": "Haiku 4.5",
		"opus":                      "Opus",
		"gpt-5":                     "GPT-5",
		"gpt-5.5-codex":             "GPT-5.5 Codex",
		"glm-5.2":                   "GLM-5.2",
		"kimi-k2.5":                 "Kimi K2.5",
		"gemini-2.5-pro":            "Gemini 2.5 Pro",
		"deepseek-v4-pro":           "DeepSeek V4 Pro",
		"our-models/qwen2.5:32b":    "our-models/qwen2.5:32b", // no rule, so it is the only name there is
		"":                          "",
	} {
		if got := NameOf(id); got != name {
			t.Errorf("%q is called %q, not %q", id, got, name)
		}
	}
}

func TestEachModelHasAName(t *testing.T) {
	Added(t.TempDir())
	t.Setenv("CHEPHERD_REGISTER_DIR", t.TempDir())
	n := 0
	for _, p := range Current().Providers {
		for _, m := range p.Models {
			if n++; m.Name == "" || m.Name == m.ID || strings.HasPrefix(m.Name, "claude-") {
				t.Errorf("%s of %s is shown as %q", m.ID, p.ID, m.Name)
			}
		}
	}
	if n < 15 {
		t.Errorf("only %d models", n)
	}
}
