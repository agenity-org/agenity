package runtime

import (
	_ "embed"
	"fmt"
	"strings"
	"testing"
)

//go:embed testdata/claude-words.txt
var claudeSays string

// The rule that tells an answer beside a call from a remark, counted with sentences that we made up. Those of the set b were written with the
// others and played no part when the rule was made.
func TestAnAnswerBesideACallIsNoRemark(t *testing.T) {
	type count struct{ remarks, shown, answers, missed int }
	counts := map[string]*count{"a": {}, "b": {}}
	for line := range strings.Lines(claudeSays) {
		head, words, is := strings.Cut(strings.TrimSpace(line), ": ")
		f := strings.Fields(head)
		if !is || strings.HasPrefix(line, "#") || len(f) != 3 {
			continue
		}
		words = strings.ReplaceAll(words, `\n`, "\n")
		got, want := isAnswer(words, f[1] != "later"), f[2] == "answer"
		c := counts[f[0]]
		if want {
			c.answers++
		} else {
			c.remarks++
		}
		if got == want {
			continue
		}
		if want {
			c.missed++
		} else {
			c.shown++
		}
		t.Logf("%s: taken for the other: %s", head, words)
	}
	for set, most := range map[string]count{"a": {}, "b": {shown: 2}} {
		c := *counts[set]
		says := fmt.Sprintf("set %s: %d of %d remarks shown, %d of %d answers missed", set, c.shown, c.remarks, c.missed, c.answers)
		if t.Log(says); c.remarks < 20 || c.answers < 15 || c.shown > most.shown || c.missed > most.missed {
			t.Errorf("RED: %s", says)
		}
	}
}
