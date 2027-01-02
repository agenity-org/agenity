package folders_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/sources"
	"github.com/agenity-org/agenity/internal/sources/folders"
	"github.com/agenity-org/agenity/internal/webdav"
)

// Folders lie beside each other, each with a thousand things in it. However much that is together: as soon as a limit is passed nobody
// asks for more.
func TestAWalkEndsWhereItsLimitIs(t *testing.T) {
	const each = 1000
	for name, c := range map[string]struct {
		beside int
		called string // one of them, with its number
		more   string // what the server says of it
		asked  int64  // so many questions are enough to know it
	}{
		"200,000 files are in 200 of 1,000 folders":       {1000, "invoice-%06d-of-the-year-2026.pdf", `<getetag>"1"</getetag><getcontentlength>1000</getcontentlength>`, 230},
		"20,000 folders are in 20 of 300 folders":         {300, "customer-%06d/", `<resourcetype><collection/></resourcetype>`, 50},
		"the names of 40,000 files are as long as can be": {100, "%06d-" + strings.Repeat("x", 1800), `<getetag>"1"</getetag>`, 70},
	} {
		t.Run(name, func(t *testing.T) {
			var asked atomic.Int64
			there := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				asked.Add(1)
				var b strings.Builder
				b.WriteString(`<?xml version="1.0"?><multistatus xmlns="DAV:">`)
				one := func(href, more string) {
					fmt.Fprintf(&b, `<response><href>%s</href><propstat><prop>%s</prop><status>HTTP/1.1 200 OK</status></propstat></response>`, href, more)
				}
				const folder = `<resourcetype><collection/></resourcetype>`
				one(r.URL.Path, folder)
				switch strings.Count(r.URL.Path, "/") {
				case 2:
					for n := range c.beside {
						one(fmt.Sprintf("/files/year-%05d/", n), folder)
					}
				case 3:
					for n := range each {
						one(r.URL.Path+fmt.Sprintf(c.called, n), c.more)
					}
				}
				b.WriteString(`</multistatus>`)
				w.WriteHeader(http.StatusMultiStatus)
				_, _ = w.Write([]byte(b.String()))
			}))
			defer there.Close()
			s := folders.Services{Way: func(string, string) (webdav.Server, error) {
				return webdav.Server{Address: there.URL + "/files", Client: &http.Client{Timeout: time.Minute}}, nil
			}}.As("meadow", "c", func() (string, error) { return "ann", nil })
			if _, err := s.Changes(t.Context(), "c", []string{"/"}, ""); sources.StateOf(err) != sources.TooMany {
				t.Errorf("it ends with %v", err)
			}
			if n := asked.Load(); n > c.asked {
				t.Errorf("%d folders were asked for, and %d are enough", n, c.asked)
			}
		})
	}
}
