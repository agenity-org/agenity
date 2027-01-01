package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// A test that fails beside others gets a second time by itself, and no third. A data race gets none.
func TestWhatFailsBesideOthersRunsOnceMore(t *testing.T) {
	const counts = `
func times(t *testing.T) int {
	t.Helper()
	f, err := os.OpenFile("times", os.O_APPEND|os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	_, _ = f.WriteString("x")
	is, _ := f.Stat()
	return int(is.Size())
}
`
	for name, it := range map[string]struct {
		body  string
		race  bool
		ok    bool
		times int64
	}{
		"it passes by itself":      {body: "if times(t) == 1 { t.Fatal(\"too slow\") }", ok: true, times: 2},
		"it fails again":           {body: "times(t); t.Fatal(\"wrong\")", times: 2},
		"it ends its program":      {body: "if times(t) == 1 { os.Exit(3) }", ok: true, times: 2},
		"it passes":                {body: "times(t)", ok: true, times: 1},
		"one that races, for once": {body: "if times(t) == 1 { n := 0; c := make(chan int); go func() { n++; c <- 1 }(); n++; <-c; _ = n }", race: true, times: 1},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			for file, text := range map[string]string{
				"go.mod": "module example.org/once\n\ngo 1.24\n",
				"a_test.go": "package once\n\nimport (\n\t\"os\"\n\t\"testing\"\n)\n" + counts +
					"\nfunc TestIt(t *testing.T) { " + it.body + " }\n\nfunc TestBeside(t *testing.T) {}\n",
			} {
				if err := os.WriteFile(filepath.Join(dir, file), []byte(text), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			t.Chdir(dir)
			t.Setenv("GOFLAGS", "-mod=mod")
			ok, err := run(t.Context(), []string{"."}, it.race, 2, "1/1", "", 1, 5*time.Minute, 3)
			if err != nil || ok != it.ok {
				t.Errorf("it says %v, %v", ok, err)
			}
			if is, err := os.Stat("times"); err != nil || is.Size() != it.times {
				t.Errorf("it ran another number of times than %d: %v, %v", it.times, is, err)
			}
		})
	}
}
