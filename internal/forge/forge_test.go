package forge

import "testing"

// A name in a command stays one word, and a plain one reads as it is.
func TestANameInACommand(t *testing.T) {
	for name, want := range map[string]string{
		"origin/main": "origin/main", "fix/a-b_1.2": "fix/a-b_1.2",
		"main; touch x": "'main; touch x'", "$(touch x)": "'$(touch x)'", "it's": `'it'\''s'`, "a\nb": "'a\nb'", "": "''",
	} {
		if is := InShell(name); is != want {
			t.Errorf("%q: %s, want %s", name, is, want)
		}
	}
}
