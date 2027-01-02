package memory

import (
	"context"
	"strings"
	"unicode/utf8"
)

// Glance is the title of a file and how its text begins, for whoever only wants to see what it is. Both are "" for one that
// nobody can read here.
func Glance(ctx context.Context, by PDFs, name string, content []byte, most int) (title, begins string) {
	if !Readable(name, int64(len(content))) {
		return "", ""
	}
	r, text, err := read(ctx, by, name, content, nil)
	if err != nil {
		return "", ""
	}
	if formatOf(name) != nil {
		var b strings.Builder
		for _, p := range r.pieces {
			if b.Len() > most {
				break
			}
			if p.head != "" && p.head != r.title && !strings.HasPrefix(p.body, p.head) {
				b.WriteString(p.head + "\n")
			}
			b.WriteString(p.body + "\n")
		}
		text = b.String()
	}
	if text = strings.TrimSpace(text); len(text) > most {
		for text = text[:most]; text != "" && !utf8.ValidString(text); {
			text = text[:len(text)-1]
		}
	}
	return strings.TrimSpace(r.title), text
}
