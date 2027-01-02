package languagego

import (
	"testing"

	"github.com/agenity-org/agenity/internal/kits"
)

// What its runner writes, as it has written it.
func TestWhatTheRunnerSays(t *testing.T) {
	one := func(file, name string) kits.Test { return kits.Test{File: file, Name: name} }
	for name, it := range map[string]struct {
		tests []kits.Test
		said  string
		want  []kits.Colour
		ended bool
	}{
		"each on its own": {[]kits.Test{one("a_test.go", "TestA"), one("a_test.go", "TestB"), one("a_test.go", "TestC"), one("b/a_test.go", "TestA"), one("c/a_test.go", "TestA")},
			"=== RUN   TestA\nhere: --- PASS: TestA (0.00s)\n=== RUN   TestB\n=== RUN   TestB/x\n    --- FAIL: TestB/x (0.00s)\n--- FAIL: TestB (0.00s)\n=== RUN   TestC\n--- SKIP: TestC (0.00s)\nFAIL\nFAIL\texample.org/x\t0.003s\n" +
				"FAIL\texample.org/x/b [build failed]\n=== RUN   TestA\n--- PASS: TestA (0.00s)\nPASS\nok  \texample.org/x/c\t0.002s\nFAIL\n",
			[]kits.Colour{kits.Green, kits.Red, kits.NobodyKnows, kits.NobodyKnows, kits.Green}, false},
		"one takes all with it": {[]kits.Test{one("a_test.go", "TestA"), one("a_test.go", "TestB"), one("a_test.go", "TestC")},
			"=== RUN   TestA\n--- PASS: TestA (0.00s)\n=== RUN   TestB\npanic: broken\n\ngoroutine 9 [running]:\nFAIL\texample.org/x\t0.003s\nFAIL\n", []kits.Colour{kits.Green, kits.Red, kits.NobodyKnows}, true},
	} {
		t.Run(name, func(t *testing.T) {
			heard := read(kits.Asked{Program: kits.Program{Texts: map[string]string{"go.mod": "module example.org/x\n"}}, Dir: ".", Ones: it.tests}, it.said)
			for i, one := range it.tests {
				if heard.Colours[i] != it.want[i] || len(heard.Spared) > 0 {
					t.Errorf("%s of %s is %d, and not %d (%v)", one.Name, one.File, heard.Colours[i], it.want[i], heard.Spared)
				}
			}
			if heard.Ended != it.ended {
				t.Errorf("a fault ended it: %v", heard.Ended)
			}
		})
	}
}
