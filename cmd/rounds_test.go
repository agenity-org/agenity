package cmd

import (
	"net"
	"slices"
	"testing"

	"github.com/agenity-org/agenity/internal/delivery"
	"github.com/agenity-org/agenity/internal/places"
)

func TestPortsHere(t *testing.T) {
	got := portsHere("127.0.0.1:9090", ":8080", "", "[::]:8443", "http://localhost:3000", "http://127.0.0.1:3000/ada", "https://git.example.org", "http://172.17.0.2:3000", "nonsense")
	if !slices.Equal(got, []int{9090, 8080, 8443, 3000}) {
		t.Errorf("%v", got)
	}
}

// theirs are the places of a runtime.
type theirs struct {
	podman  *places.Podman
	cluster *places.Kubernetes
	why     string
}

func (t theirs) Boxes() (*places.Podman, *places.Kubernetes, string) {
	return t.podman, t.cluster, t.why
}

func TestWhereTheBoxesOfTheChecksAre(t *testing.T) {
	podman, cluster := &places.Podman{}, &places.Kubernetes{Address: "http://pods:9091"}
	for name, c := range map[string]struct {
		has             theirs
		own, listen     string
		kind, door, not string
	}{
		"podman on this computer": {has: theirs{podman: podman}, kind: delivery.OnComputer},
		"nothing starts Pods":     {has: theirs{why: "nobody starts them"}, own: "10.0.0.7", listen: ":9092", not: "nobody starts them"},
		"the cluster":             {has: theirs{cluster: cluster}, own: "10.0.0.7", listen: ":9092", kind: delivery.InCluster, door: "ws://10.0.0.7:9092/box"},
		"by an address of IPv6":   {has: theirs{cluster: cluster}, own: "fd00::7", listen: ":9092", kind: delivery.InCluster, door: "ws://[fd00::7]:9092/box"},
		"an older chart":          {has: theirs{cluster: cluster}, not: "the Helm chart of this installation is from before Agenity had boxes"},
		"without its address":     {has: theirs{cluster: cluster}, listen: ":9092", not: "the Helm chart of this installation is from before Agenity had boxes"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("CHEPHERD_POD_IP", c.own)
			t.Setenv("CHEPHERD_BOX_LISTEN", c.listen)
			at, not := siteOfBoxes(c.has, "0.0.0.0:9090")
			if at.Kind != c.kind || at.Door != c.door || not != c.not || (at.Boxes == nil) != (c.not != "") {
				t.Errorf("%+v, %q", at, not)
			}
			if c.door != "" && at.Wall != net.JoinHostPort(c.own, "9090") {
				t.Errorf("the wall that is tried: %q", at.Wall)
			}
		})
	}
}
