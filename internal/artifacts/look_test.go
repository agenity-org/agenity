package artifacts

import (
	"strings"
	"testing"
)

// TestWhatATileShows: a tile shows the first file itself only where that is worth it and the browser can bear it. Of all else it shows what was read here.
func TestWhatATileShows(t *testing.T) {
	page := "<!doctype html><title>Opening hours</title><h1>Opening hours</h1><p>From seven in the morning until the last loaf is sold.</p>"
	drawing := `<svg xmlns="http://www.w3.org/2000/svg"><rect width="9" height="9"/></svg>`
	for _, c := range []struct {
		what, name, content string
		kind, is            Kind
		words               string
		rows                int
	}{
		{"a page", "index.html", page, Page, Page, "From seven", 0},
		{"a page that is nothing without its script", "index.html", `<title>x</title><div id="root"></div><script>draws()</script>`, Page, "", "", 0},
		{"a page that would take long in every tile", "index.html", page + "<!--" + strings.Repeat("x", mostDrawn) + "-->", Page, "", "From seven", 0},
		{"a drawing", "Oven.SVG", drawing, Drawing, Drawing, "", 0},
		{"a drawing that no browser draws", "oven.excalidraw", `{"elements":[]}`, Drawing, "", "", 0},
		{"a table", "flour.csv", "Mill,Price\nNorth,41\n", Table, "", "", 2},
		{"a document", "plan.md", "# Plan\n\nThe oven comes first.", Document, "", "The oven comes first.", 0},
	} {
		l := LooksOf(t.Context(), nil, c.kind, c.name, []byte(c.content))
		if l.Is != c.is {
			t.Errorf("%s stands in the frame as %q, not %q", c.what, l.Is, c.is)
		}
		if !strings.Contains(l.Words, c.words) {
			t.Errorf("%s says %q", c.what, l.Words)
		}
		if len(l.Rows) != c.rows {
			t.Errorf("%s has %d rows", c.what, len(l.Rows))
		}
	}
}
