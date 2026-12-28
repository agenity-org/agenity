package places

import "testing"

// Without the program that starts Pods the place refuses an order in words for a person, and
// has nothing that could be running: that is no trouble to write about at each start.
func TestKubernetesThatIsNotSwitchedOn(t *testing.T) {
	k := &Kubernetes{}
	if all, err := k.List(t.Context()); err != nil || len(all) != 0 {
		t.Errorf("what runs there: %v, %v", all, err)
	}
	if err := k.Offers(t.Context(), Order{}); CodeOf(err) != NotPossible {
		t.Errorf("an order: %v", err)
	}
}
