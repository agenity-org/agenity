package drivetest

import (
	"os"
	"testing"
)

// A program that is killed while it writes leaves the half of a line. The next one that it keeps can be read all the same.
func TestTheHalfOfALine(t *testing.T) {
	p := &made{dir: t.TempDir(), session: "ses"}
	p.keep(Kept{Kind: "said", ID: "a", Text: "one"})
	whole, err := os.ReadFile(p.file())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p.file(), append(whole, whole[:len(whole)/2]...), 0o600); err != nil {
		t.Fatal(err)
	}
	p.keep(Kept{Kind: "user", ID: "b", Text: "two", Over: "began"})
	if all := KeptBy(p.file()); len(all) != 2 || all[1].Text != "two" {
		t.Errorf("it has kept %+v", all)
	}
}
