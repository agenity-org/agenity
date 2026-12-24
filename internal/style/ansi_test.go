package style

import "testing"

func TestSprint(t *testing.T) {
	was := ansiEnabled
	t.Cleanup(func() { ansiEnabled = was })
	for _, c := range []struct {
		ansi       bool
		text, bold string
	}{
		{true, "\033[38;2;95;158;160mx\033[0m", "\033[1m\033[38;2;95;158;160mx\033[0m"},
		{false, "x", "x"},
	} {
		ansiEnabled = c.ansi
		if got := Sprint(Ambient, "x"); got != c.text {
			t.Errorf("Sprint with colours %v = %q, want %q", c.ansi, got, c.text)
		}
		if got := SprintBold(Ambient, "x"); got != c.bold {
			t.Errorf("SprintBold with colours %v = %q, want %q", c.ansi, got, c.bold)
		}
	}
}
