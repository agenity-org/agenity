package cmd

import (
	"crypto/ed25519"

	"github.com/agenity-org/agenity/internal/line"
	"github.com/agenity-org/agenity/internal/places"
)

// The small program that starts containers in a cluster belongs to the connector of that cluster, and is a command of this image: the chart
// starts it beside Agenity, and so does a cluster somewhere else that calls its Agenity.
func init() {
	rootCmd.AddCommand(places.Commands(places.Around{
		Version: func() string { return Version },
		Dial:    func(door line.Door, key ed25519.PrivateKey) places.Dials { return dialOver(door, key, nil) },
	})...)
}
