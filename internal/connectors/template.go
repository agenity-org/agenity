package connectors

import (
	"embed"
	"fmt"
	"io/fs"
	"strings"
)

//go:embed template template-code template-documents
var template embed.FS

// Templates are the kinds of service for which there is an example.
var Templates = []string{Voice, Code, Documents}

// Template is a connector that works, for whoever writes one of their own: an example of this kind.
func Template(kind string) (Files, error) {
	at := map[string]string{Voice: "template", Code: "template-code", Documents: "template-documents"}[kind]
	if at == "" {
		return nil, fmt.Errorf("there is no example for %q. There is one for %s", kind, strings.Join(Templates, ", "))
	}
	folder, err := fs.Sub(template, at)
	if err != nil {
		return nil, err
	}
	return FilesOf(folder)
}
