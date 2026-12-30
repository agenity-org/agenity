package runtime

import (
	"os"

	"github.com/agenity-org/agenity/internal/places"
)

// Boxes is the podman of this computer, in which each round of checks gets a container of its own
// (internal/delivery). Where there can be none it is nil, and why follows after "because".
func (r *Runtime) Boxes() (boxes *places.Podman, why string) {
	if os.Getenv("KUBERNETES_SERVICE_HOST") != "" {
		return nil, "Agenity cannot give them a Pod of their own yet"
	}
	return &places.Podman{Command: podmanArgs(), Image: agentImage, Owner: r.instanceUUID, Flags: noHealthcheck}, ""
}
