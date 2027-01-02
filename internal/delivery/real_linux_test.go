package delivery

import (
	"strings"
	"testing"
	"time"
)

// A whole round with the real mise and the real tools, for each stack: green as it begins, red with
// the right first error for a planted fault, and red for a check that checks nothing.
func TestARoundOfEachStack(t *testing.T) {
	tools, _ := realTools(t)
	for _, stack := range Stacks(allKits) {
		t.Run(stack, func(t *testing.T) {
			b := newBench(t)
			t.Setenv("CHEPHERD_MISE", "")
			gitIn(t, b.clone, "rm", "-rq", ".")
			if _, err := WriteLine(b.clone, Wanted{Stack: stack}); err != nil {
				t.Fatal(err)
			}
			gitIn(t, b.clone, "add", "-A")
			b.limit = 5 * time.Minute
			r := b.open()
			r.Launchers = tools
			r.look(t.Context(), b.repo)
			b.goOn()
			good := b.ends(b.push("feat/line", "The line stands (#1)", nil), Green)
			t.Logf("green in %s: %s", good.Over.Sub(*good.Began), sentence(good))
			f := faults[stack]
			bad := b.ends(b.push("feat/line", "a fault (#1)", map[string]string{f.file: strings.Replace(read(t, b.clone, f.file), f.was, f.is, 1)}), Red)
			t.Logf("red in %s: %s", bad.Over.Sub(*bad.Began), bad.First)
			if bad.Step != "check" || !strings.Contains(bad.First, strings.TrimSuffix(f.says, ":")) || !strings.Contains(bad.First, "Hello, Ada") {
				t.Errorf("the first error is %q", bad.First)
			}
			line := read(t, b.clone, toRun.File)
			lazy := b.ends(b.push("feat/line", "quiet (#1)", map[string]string{toRun.File: strings.Replace(line, taskOf(line, "check"), "\ndepends = [\"setup\"]\nrun = \"ls && echo 1 passed\"\n", 1)}), Red)
			if lazy.Words != hollow {
				t.Errorf("a check that checks nothing: %+v", lazy)
			}
		})
	}
}
