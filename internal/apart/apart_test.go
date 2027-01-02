package apart

import "testing"

// Without any setting nothing runs beside Agenity, and one word alone lets it. The older word wins over that one. What lies in the home from
// before counts for nothing only where the home is that of Agenity alone.
func TestNothingRunsBesideAgenityUntilSomebodySaysSo(t *testing.T) {
	for _, c := range []struct {
		apart, beside, cluster string
		only, anew             bool
	}{
		{"", "", "", true, false},
		{"", "", "10.0.0.1", true, true},
		{"", "0", "10.0.0.1", true, true},
		{"", "false", "", true, false},
		{"", "no", "", true, false}, // nobody has to guess what opens it
		{"0", "", "", true, false},  // what nobody asks for any more does not open it
		{"false", "", "10.0.0.1", true, true},
		{"", "1", "", false, false},
		{"", "true", "10.0.0.1", false, false},
		{"0", "1", "10.0.0.1", false, false},
		{"1", "", "", true, true},
		{"1", "1", "", true, true},
		{"1", "1", "10.0.0.1", true, true},
		{"yes", "true", "", true, true},
	} {
		t.Setenv("CHEPHERD_AGENTS_APART", c.apart)
		t.Setenv("CHEPHERD_AGENTS_BESIDE", c.beside)
		t.Setenv("KUBERNETES_SERVICE_HOST", c.cluster)
		if Only() != c.only || Anew() != c.anew {
			t.Errorf("apart %q, beside %q, cluster %q: nothing runs beside it %v, nothing of before counts %v", c.apart, c.beside, c.cluster, Only(), Anew())
		}
	}
}
