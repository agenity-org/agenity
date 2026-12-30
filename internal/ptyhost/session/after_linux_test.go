package session

import (
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"testing"
)

// A program that comes after this one has a lower priority, with all that it starts. This process
// keeps its own, in each of its threads: what it starts later begins as before.
func TestAProgramThatComesAfter(t *testing.T) {
	own := func() int {
		out, err := exec.Command("nice").Output()
		n, bad := strconv.Atoi(strings.TrimSpace(string(out)))
		if err != nil || bad != nil {
			t.Fatalf("the priority of this process: %q, %v, %v", out, err, bad)
		}
		return n
	}
	of := func(after int) string {
		s, err := New("own", Spec{Command: []string{"/bin/sh", "-c", "nice; sh -c 'nice & wait'"}, After: after})
		if err != nil {
			t.Fatal(err)
		}
		<-s.Done()
		return strings.Join(strings.Fields(string(s.RingSnapshot())), " ")
	}
	before := own()
	twice := func(n int) string { return fmt.Sprintf("%d %[1]d", min(n, 19)) } // it, and what it starts
	for range 20 {                                                             // a thread that is slow and comes back would be taken for one of these
		if got := of(7); got != twice(before+7) {
			t.Fatalf("after this one: %q, want %q", got, twice(before+7))
		}
		if got := of(0); got != twice(before) {
			t.Fatalf("beside this one: %q, want %q", got, twice(before))
		}
		if now := own(); now != before {
			t.Fatalf("this process starts programs with %d now, and with %d before", now, before)
		}
	}
	if got := of(40); got != twice(19) {
		t.Errorf("more than there is: %q, want %q", got, twice(19))
	}
	if _, err := New("own", Spec{Command: []string{"/no/such/program"}, After: 7}); err == nil {
		t.Error("a program that is not there, and nobody says so")
	}
}
