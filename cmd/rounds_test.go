package cmd

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	boxjobs "github.com/agenity-org/agenity/connectors/podman"
	"github.com/agenity-org/agenity/internal/buildings"
	"github.com/agenity-org/agenity/internal/delivery"
	"github.com/agenity-org/agenity/internal/line"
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
	podman  places.Jobs
	cluster *places.Starter
	why     string
}

func (t theirs) Boxes() (places.Jobs, *places.Starter, string) {
	return t.podman, t.cluster, t.why
}

// What a person can choose for the checks are the clusters that call, and what is known of their lines.
func TestTheClustersForTheChecks(t *testing.T) {
	key := func(n byte) ed25519.PrivateKey { return ed25519.NewKeyFromSeed(bytes.Repeat([]byte{n}, 32)) }
	all, err := buildings.Open(t.TempDir(), key(1), func(s string) { t.Log(s) })
	if err != nil {
		t.Fatal(err)
	}
	all.LetIn()
	srv := httptest.NewServer(all.Host())
	t.Cleanup(func() { all.Host().Close(); srv.Close() })
	is := func() delivery.Cluster {
		t.Helper()
		known := clustersForBoxes(all)
		if len(known) != 1 || known[0].Name != "Cellar" || known[0].Kind != delivery.InBuilding || known[0].Door != buildings.ForBoxes || known[0].Patience != boxWaits {
			t.Fatalf("%+v", known)
		}
		return known[0]
	}
	becomes := func(here bool) {
		t.Helper()
		for range 1500 {
			if is().Here == here {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatalf("its line is not %v", here)
	}

	one, door, err := all.Add("Cellar", "ws"+strings.TrimPrefix(srv.URL, "http")+"/building")
	if err != nil {
		t.Fatal(err)
	}
	if c := is(); c.Boxes != nil || c.Here || c.ID != one.ID { // no Boxes, also none that are a nil of their kind
		t.Errorf("before its first call: %+v", c)
	}
	ctx, cancel := context.WithCancel(t.Context())
	over := make(chan struct{})
	post := &line.Post{Door: door, Key: key(7), Say: t.Logf, Orders: http.NotFoundHandler()}
	go func() { defer close(over); _ = post.Run(ctx) }()
	becomes(true)
	at := is().Boxes
	if at == nil {
		t.Fatal("it has called, and nothing can be started there")
	}
	cancel()
	<-over
	becomes(false)
	if c := is(); c.Boxes != at || c.Since.IsZero() {
		t.Errorf("its line is down: %+v", c)
	}
	if _, err := all.Remove(one.ID); err != nil || len(clustersForBoxes(all)) != 0 {
		t.Errorf("it is taken out: %+v, %v", clustersForBoxes(all), err)
	}
}

func TestWhereTheBoxesOfTheChecksAre(t *testing.T) {
	podman, cluster := &boxjobs.Jobs{}, &places.Starter{Address: "http://pods:9091"}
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
