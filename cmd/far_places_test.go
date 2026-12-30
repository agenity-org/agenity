package cmd

import "testing"

func TestTheSignInsOfTheCluster(t *testing.T) {
	for says, want := range map[string][2]bool{"": {false, false}, "yes": {true, false}, "account": {true, true}} {
		if are, apart := signInsThere(says); are != want[0] || apart != want[1] {
			t.Errorf("%q: %v and %v, want %v", says, are, apart, want)
		}
	}
}
