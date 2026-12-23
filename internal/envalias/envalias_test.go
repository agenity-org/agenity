package envalias

import (
	"os"
	"testing"
)

func TestApply(t *testing.T) {
	t.Setenv("AGENITY_ALIAS_ONLY_NEW", "new")
	t.Setenv("AGENITY_ALIAS_BOTH", "new")
	t.Setenv("CHEPHERD_ALIAS_BOTH", "old")
	t.Setenv("AGENITY_ALIAS_OLD_EMPTY", "new")
	t.Setenv("CHEPHERD_ALIAS_OLD_EMPTY", "")
	t.Cleanup(func() { _ = os.Unsetenv("CHEPHERD_ALIAS_ONLY_NEW") })
	apply()
	for name, want := range map[string]string{
		"CHEPHERD_ALIAS_ONLY_NEW":  "new",
		"CHEPHERD_ALIAS_BOTH":      "old",
		"CHEPHERD_ALIAS_OLD_EMPTY": "",
	} {
		if got := os.Getenv(name); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
}
