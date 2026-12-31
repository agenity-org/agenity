package colleague

import (
	"cmp"
	"mime"
	"path"
	"strings"
)

// Answer is what a task has brought: its words, and what the agent has made besides.
type Answer struct {
	Words string
	Made  []Made
}

// Made is one thing, with its files. A2A calls it an artifact.
type Made struct {
	Title, Says string
	Files       []File
	Elsewhere   []string // files that did not come themselves. Nobody fetches them: the address is from the agent, and not from a person
}

// File is one of its files.
type File struct {
	Name    string
	Content []byte
}

// inFile is a file as A2A 0.3 has it, in a field of its own. Version 1.0 has the same beside the text of a part.
type inFile struct {
	Name     string `json:"name,omitempty"`
	MimeType string `json:"mimeType,omitempty"`
	Bytes    []byte `json:"bytes,omitempty"`
	URI      string `json:"uri,omitempty"`
}

// The endings of what a person looks at. The table of the machine can have others, or none.
var endings = map[string]string{
	"text/html": ".html", "text/markdown": ".md", "text/plain": ".txt", "text/csv": ".csv", "application/pdf": ".pdf",
	"image/png": ".png", "image/jpeg": ".jpg", "image/gif": ".gif", "image/webp": ".webp", "image/svg+xml": ".svg",
}

// file is what a part carries besides words, and whether it is one: a text with a name of a file is a file too.
func (p part) file() (f File, at string, is bool) {
	name, kind, content, at := p.Filename, p.MediaType, p.Raw, p.URL
	if p.File != nil {
		name, kind, content, at = cmp.Or(name, p.File.Name), cmp.Or(kind, p.File.MimeType), p.File.Bytes, p.File.URI
	}
	if len(content) == 0 && at == "" && name != "" {
		content = []byte(p.Text)
	}
	if len(content) == 0 && at == "" {
		return f, "", false
	}
	if name = strings.TrimSpace(name); path.Ext(name) == "" {
		kind, _, _ = mime.ParseMediaType(kind)
		name = cmp.Or(name, "file") + endings[kind]
	}
	return File{name, content}, at, true
}

// answer divides the parts of a task into words and things.
func (t task) answer() (a Answer) {
	a.Words = t.words()
	for _, one := range t.Artifacts {
		m := Made{Title: strings.TrimSpace(one.Name), Says: strings.TrimSpace(one.Description)}
		m.adds(one.Parts)
		if len(m.Files)+len(m.Elsewhere) > 0 {
			a.Made = append(a.Made, m)
		}
	}
	return a
}

func (m *Made) adds(parts []part) {
	for _, p := range parts {
		switch f, at, is := p.file(); {
		case !is:
		case at != "" && len(f.Content) == 0:
			m.Elsewhere = append(m.Elsewhere, f.Name)
		default:
			m.Files = append(m.Files, f)
		}
	}
}
