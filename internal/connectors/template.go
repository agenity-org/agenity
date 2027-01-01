package connectors

import (
	"embed"
	"io/fs"
)

//go:embed template
var template embed.FS

// Template is a connector that works, for whoever writes one of their own.
func Template() (Files, error) {
	folder, err := fs.Sub(template, "template")
	if err != nil {
		return nil, err
	}
	return FilesOf(folder)
}
