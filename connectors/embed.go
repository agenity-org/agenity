// Package connectors has the folders of the services that come with Agenity, one for each provider. They are what anybody
// can write (docs/PLUGINS.md): take a folder away, and Agenity builds and runs without that provider. A folder can have Go
// code of its own, which services.go brings in: "go generate ./connectors" writes that file anew.
package connectors

//go:generate go run ./list

import "embed"

//go:embed */connector.yaml */*.svg
var Folders embed.FS
