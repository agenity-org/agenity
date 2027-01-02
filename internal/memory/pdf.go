package memory

import (
	"cmp"
	"context"
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/agenity-org/agenity/internal/pdf"
)

// Why a document with pictures of its pages has no text: they wait to be read, or were, and there is none on them.
var errScan, errEmpty = errors.New("scan"), errors.New("empty")

// paged reads a PDF. What a person does not see on the pages is not read. A page that is a picture is read later, for that
// takes long: then it is among those that were read from their pictures.
func paged(read reads, content []byte, scans scanned) (reading, error) {
	r := reading{left: left{}}
	var pages []pdf.Page
	named, count, err := read(context.Background(), content, func(p pdf.Page) {
		laid, strange := 0, 0
		for _, w := range p.Words {
			if w.Laid {
				laid++
			}
			if strings.ContainsRune(w.Text, '\ufffd') {
				strange++
			}
		}
		if 5*strange > len(p.Words) { // the file draws letters and does not say which ones they are
			p.Words, p.Drawn = nil, 1
		}
		switch {
		case 2*laid > len(p.Words):
			r.left["scanned"]++
		case len(p.Words) == 0 && p.Drawn > 0.002 || len(p.Words) < 10 && p.Pictures > 0 && p.Drawn > 0.1:
			s, is := scans[p.Nr]
			switch {
			case !is:
				r.left["scans"]++
				r.waits = append(r.waits, p.Nr)
			case s.Failed:
				r.left["failed"]++
			default:
				r.left["read"]++
				r.left["dark"] += s.Dark
				p = s.page(p.Nr)
			}
		default:
			r.left["pictures"] += p.Pictures
		}
		r.left["hidden"] += p.Hidden
		r.left["comments"] += p.Comments
		pages = append(pages, p)
	})
	switch {
	case errors.Is(err, pdf.ErrPassword):
		return r, errPassword
	case errors.Is(err, pdf.ErrBroken):
		return r, errBroken
	case err != nil || len(pages) == 0:
		return r, errLarge
	}
	r.left["pages"] = count - len(pages)
	for what, n := range r.left {
		if n == 0 {
			delete(r.left, what)
		}
	}
	title, blocks := layout(pages)
	if len(blocks) == 0 {
		switch {
		case r.left["scans"] > 0:
			return r, errScan
		case r.left["read"] > 0:
			return r, errEmpty
		case r.left["failed"] > 0:
			return r, errBroken
		}
		return r, nil
	}
	r.title, r.pieces = cmp.Or(titleOf(named, pages[0]), title), assemble(blocks)
	return r, nil
}

// titleOf is what the file calls itself, when a person reads the same on its first page. Else it is often the name of a
// template, or of another document.
func titleOf(named string, first pdf.Page) string {
	letters := func(s string) string {
		return strings.ToLower(strings.Join(strings.FieldsFunc(s, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }), ""))
	}
	var page strings.Builder
	for _, w := range first.Words {
		page.WriteString(letters(w.Text))
	}
	if named = strings.Join(strings.Fields(named), " "); utf8.RuneCountInString(named) < 8 || !strings.Contains(page.String(), letters(named)) {
		return ""
	}
	return short(named, 200)
}
