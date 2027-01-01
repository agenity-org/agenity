// Package connectors has the folders of the services that come with Agenity, one for each provider. They are what anybody
// can write (docs/PLUGINS.md): take a folder away, and Agenity builds and runs without that provider.
package connectors

import "embed"

//go:embed */connector.yaml */*.svg
var Folders embed.FS
