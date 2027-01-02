package runtime

import (
	"cmp"

	"github.com/agenity-org/agenity/internal/places"
)

// Boxes is where each round of checks can get a container of its own (internal/delivery): an engine of
// this computer that can start one without a network, or the program that starts Pods in the cluster in which Agenity runs. Where there is
// neither, why follows after "because". It is called after RunElsewhere.
func (r *Runtime) Boxes() (here places.Jobs, cluster *places.Starter, why string) {
	if !places.InCluster() {
		engines, why := mayStart("") // who starts the agents is another question
		for _, e := range engines {
			if jobs := e.Jobs(agentImage, r.instanceUUID); jobs != nil {
				return jobs, nil, ""
			}
		}
		return nil, nil, cmp.Or(why, "no connector that is switched on here gives a check a container on a computer")
	}
	r.mu.Lock()
	for id, far := range r.far.places {
		if places.IsCluster(id) {
			cluster, _ = far.Place.(*places.Starter)
		}
	}
	r.mu.Unlock()
	if cluster == nil || cluster.Address == "" {
		return nil, nil, "Agenity cannot start Pods here. " + places.OwnCluster().Allows()
	}
	return nil, cluster, ""
}
