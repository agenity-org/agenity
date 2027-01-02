package gitlab

import "testing"

func TestNoTextIsACommand(t *testing.T) {
	for text, want := range map[string]string{
		"/close":                    `\/close`,
		"a\n/close\n  /move x/y\nb": "a\n\\/close\n  \\/move x/y\nb",
		"a\r\n/close":               "a\n\\/close",
		"a\n\r/close":               "a\n\n\\/close",
		"see a/b and /c":            "see a/b and /c",
		"```\n/close\n```":          "```\n\\/close\n```",
	} {
		if got := noCommand(text); got != want {
			t.Errorf("%q became %q, want %q", text, got, want)
		}
	}
}
