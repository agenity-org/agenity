package runtime

import (
	"net"
	"os"
	"time"

	"github.com/agenity-org/agenity/internal/delivery"
	"github.com/agenity-org/agenity/internal/places"
)

// BoxListen is where the boxes of the cluster call, "" when no port is open for them. It is a port of
// its own: code of an agent can call there too.
func BoxListen() string { return os.Getenv("CHEPHERD_BOX_LISTEN") } // AGENITY_BOX_LISTEN

// Boxes is where each round of checks gets a container of its own (internal/delivery): the podman of
// this computer, or the cluster in which Agenity runs. Where there can be none it has no Boxes, and
// why follows after "because". It is called after RunElsewhere.
// tools is where Agenity's own tools listen, which no box may reach.
func (r *Runtime) Boxes(tools string) (at delivery.Site, why string) {
	if os.Getenv("KUBERNETES_SERVICE_HOST") == "" {
		return delivery.Site{Kind: delivery.OnComputer, Boxes: &places.Podman{Command: podmanArgs(), Image: agentImage, Owner: r.instanceUUID, Flags: noHealthcheck}}, ""
	}
	r.mu.Lock()
	cluster, _ := r.far.places["kubernetes"].Place.(*places.Kubernetes)
	r.mu.Unlock()
	own := os.Getenv("CHEPHERD_POD_IP") // AGENITY_POD_IP
	_, port, err := net.SplitHostPort(BoxListen())
	_, wall, _ := net.SplitHostPort(tools)
	switch {
	case cluster == nil || cluster.Address == "":
		return at, "Agenity cannot start Pods here. Whoever runs it can switch that on in the Helm chart (elsewhere.kubernetes.enabled)"
	case err != nil || net.ParseIP(own) == nil:
		return at, "the Helm chart of this installation is from before Agenity had boxes"
	}
	// By its address: a box asks nobody for a name, and does not outlive this Pod.
	return delivery.Site{Kind: delivery.InCluster, Boxes: cluster, Door: "ws://" + net.JoinHostPort(own, port) + delivery.DoorPath,
		Wall: net.JoinHostPort(own, wall), Patience: 15 * time.Minute}, ""
}
