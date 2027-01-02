// Package connectors has the folders of the services that come with Agenity, one for each provider. They are what anybody
// can write (docs/PLUGINS.md): take a folder away, and Agenity builds and runs without that provider. A folder can have Go
// code of its own, which services.go brings in, and folders.go has the files of them all: "go generate ./connectors" writes both anew.
package connectors

//go:generate go run ./list
