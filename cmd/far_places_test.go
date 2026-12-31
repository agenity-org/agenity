package cmd

import (
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/runtime"
)

func TestTheSignInsOfTheCluster(t *testing.T) {
	for says, want := range map[string][2]bool{"": {false, false}, "yes": {true, false}, "account": {true, true}} {
		if are, apart := signInsThere(says); are != want[0] || apart != want[1] {
			t.Errorf("%q: %v and %v, want %v", says, are, apart, want)
		}
	}
}

// A container of the cluster calls at the address of Agenity there. While Agenity listens to its own
// computer only, nobody hears it, and that is said before one is ordered.
func TestWhoCallsWhereNobodyListens(t *testing.T) {
	const inCluster = "ws://agenity.apps.svc:9090/line"
	for _, c := range []struct {
		door, listen string
		heard        bool
	}{
		{inCluster, "127.0.0.1:9090", false},
		{inCluster, "localhost:9090", false},
		{inCluster, "[::1]:9090", false},
		{inCluster, "0.0.0.0:9090", true},
		{inCluster, ":9090", true},
		{inCluster, "10.1.2.3:9090", true},
		{"ws://127.0.0.1:9090/line", "127.0.0.1:9090", true},
		{"ws://localhost:9090/line", "127.0.0.1:9090", true},
		{"wss://agenity.example.org/line", "127.0.0.1:9090", true}, // something before Agenity takes it
		{"hub+wss://hub.example.org", "127.0.0.1:9090", true},
		{"", "127.0.0.1:9090", true}, // there is no place at all
	} {
		why := hearsNobody(c.door, c.listen)
		if (why == "") != c.heard {
			t.Errorf("%s with %s: %q", c.door, c.listen, why)
		}
		if why != "" && (!strings.Contains(why, "("+c.listen+")") || !strings.Contains(why, "find nobody at agenity.apps.svc:9090.") || !strings.Contains(why, "--mcp-listen=0.0.0.0:9090")) {
			t.Errorf("it says %q", why)
		}
	}

	t.Setenv("CHEPHERD_LINE_URL", inCluster)
	t.Setenv("CHEPHERD_PODS_URL", "http://127.0.0.1:1")
	for listen, heard := range map[string]bool{"127.0.0.1:9090": false, "0.0.0.0:9090": true} {
		rt, err := runtime.New(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		host, _, err := runElsewhere(rt, t.TempDir(), listen)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(host.Close)
		for _, p := range rt.Choices(runtime.Order{}).Places {
			if p.ID == "kubernetes" && strings.Contains(p.Missing, "listens only to its own computer") == heard {
				t.Errorf("with %s the page says %+v", listen, p)
			}
		}
	}
}
