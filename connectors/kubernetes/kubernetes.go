// Package kubernetes starts the containers of the agents in the cluster in which Agenity itself runs.
package kubernetes

import (
	_ "embed"

	"github.com/agenity-org/agenity/connectors/kubernetes/pods"
	"github.com/agenity-org/agenity/internal/places"
)

//go:embed connector.yaml
var file []byte

func init() {
	places.BringCluster(file, places.Cluster{
		Switch: "elsewhere.kubernetes.enabled", Most: "elsewhere.kubernetes.most", Command: command,
		Knows: func(own string) places.Knows { return &pods.Proved{TokenFile: own} },
	})
}
