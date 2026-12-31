package runtime

import (
	"os"

	"github.com/agenity-org/agenity/internal/places"
)

// Boxes is where each round of checks can get a container of its own (internal/delivery): the podman of
// this computer, or the program that starts Pods in the cluster in which Agenity runs. Where there is
// neither, why follows after "because". It is called after RunElsewhere.
func (r *Runtime) Boxes() (podman *places.Podman, cluster *places.Kubernetes, why string) {
	if os.Getenv("KUBERNETES_SERVICE_HOST") == "" {
		return &places.Podman{Command: podmanArgs(), Image: agentImage, Owner: r.instanceUUID, Flags: noHealthcheck}, nil, ""
	}
	r.mu.Lock()
	cluster, _ = r.far.places["kubernetes"].Place.(*places.Kubernetes)
	r.mu.Unlock()
	if cluster == nil || cluster.Address == "" {
		return nil, nil, "Agenity cannot start Pods here. Whoever runs it can switch that on in the Helm chart (elsewhere.kubernetes.enabled)"
	}
	return nil, cluster, ""
}
