package webdav_test

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/webdav"
	"github.com/agenity-org/agenity/internal/webdav/webdavtest"
)

func way(address, key string) webdav.Server {
	return webdav.Server{Address: address, Key: key, Client: &http.Client{Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

func paths(all []webdav.Entry) (p []string) {
	for _, e := range all {
		p = append(p, e.Path)
	}
	slices.Sort(p)
	return p
}

func TestAFolderIsListedAndReadBelowItsAddress(t *testing.T) {
	s := webdavtest.New(t, "ann:with:colons", "token:")
	s.Put("/plans/2027/Flour & co #1 50%, Müller?.md", "# Flour")
	s.Put("/plans/a.md", "one")
	s.Put("/beside.md", "two")
	for _, address := range []string{s.Address, s.Address + "/"} {
		at := way(address, "ann:with:colons")
		top, err := at.List(t.Context(), "/")
		if err != nil || !slices.Equal(paths(top), []string{"/beside.md", "/plans/"}) {
			t.Fatalf("%s: %v, %v", address, paths(top), err)
		}
		in, err := at.List(t.Context(), "/plans/")
		if err != nil || !slices.Equal(paths(in), []string{"/plans/2027/", "/plans/a.md"}) {
			t.Fatalf("%v, %v", paths(in), err)
		}
		deep, err := at.List(t.Context(), "/plans/2027/")
		if err != nil || len(deep) != 1 {
			t.Fatalf("%v, %v", deep, err)
		}
		e := deep[0]
		if e.Name() != "Flour & co #1 50%, Müller?.md" || e.In() != "/plans/2027/" || e.Folder || e.Size != 7 || e.Tag == "" || time.Since(e.Changed) > time.Hour {
			t.Errorf("%+v", e)
		}
		if text, err := at.Read(t.Context(), e.Path, 7); err != nil || string(text) != "# Flour" {
			t.Errorf("%q, %v", text, err)
		}
		if _, err := at.Read(t.Context(), e.Path, 6); !errors.Is(err, webdav.ErrLarge) {
			t.Errorf("one that is too long: %v", err)
		}
		if err := at.Opens(t.Context(), e.Path); err != nil {
			t.Error(err)
		}
	}
	if e := (webdav.Entry{Path: "/plans/"}); e.In() != "/" || e.Name() != "plans" {
		t.Errorf("%q in %q", e.Name(), e.In())
	}
}

func TestWhatOneMayNotOpenIsAStatus(t *testing.T) {
	s := webdavtest.New(t, "ann:good-and-long")
	s.Put("/private/diary.md", "mine")
	s.Put("/a.md", "one")
	s.Hide("ann", "/private/")
	at := way(s.Address, "ann:good-and-long")
	is := func(err error, code int) {
		t.Helper()
		if no := (webdav.Status{}); !errors.As(err, &no) || no.Code != code {
			t.Errorf("%v, and not %d", err, code)
		}
	}
	_, err := at.List(t.Context(), "/private/")
	is(err, http.StatusForbidden)
	is(at.Opens(t.Context(), "/private/diary.md"), http.StatusForbidden)
	is(at.Opens(t.Context(), "/b.md"), http.StatusNotFound)
	_, err = way(s.Address, "ann:wrong").List(t.Context(), "/")
	is(err, http.StatusUnauthorized)
	if _, err = at.List(t.Context(), "/a.md"); !errors.Is(err, webdav.ErrFile) {
		t.Errorf("a file is no folder: %v", err)
	}
	s.Close()
	if _, err = at.List(t.Context(), "/"); err == nil || strings.Contains(err.Error(), "http") {
		t.Errorf("nobody answers, and the address is not in the sentence: %v", err)
	}
}

// endless is a server whose listing begins somehow and goes on with the same part for ever. It counts what is taken of it.
type endless struct {
	begins, part string
	taken        int
}

func (e *endless) RoundTrip(*http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: http.StatusMultiStatus, Header: http.Header{}, Body: io.NopCloser(e)}, nil
}

func (e *endless) Read(p []byte) (int, error) {
	for i := range p {
		if at := e.taken - len(e.begins); at < 0 {
			p[i] = e.begins[e.taken]
		} else {
			p[i] = e.part[at%len(e.part)]
		}
		e.taken++
	}
	return len(p), nil
}

// A listing can be long, and nothing in it is: an answer ends where one thing in it is longer or deeper than that of a file can be, and
// what was not taken fills nothing here.
func TestOneEntryHasAnEnd(t *testing.T) {
	entry := begins + `<D:response><D:href>/dav/in/a.md</D:href>`
	for name, is := range map[string]endless{
		"very many properties":      {begins: entry, part: `<D:propstat/>`},
		"elements in elements":      {begins: entry, part: `<a>`},
		"the same beside the files": {begins: begins, part: `<a>`},
		"a name without an end":     {begins: begins + `<D:response><D:href>/dav/in/`, part: `a`},
		"a comment after another":   {begins: begins, part: `<!-- a -->`},
	} {
		_, err := webdav.Server{Address: "http://files.example.com/dav", Client: &http.Client{Transport: &is}}.List(t.Context(), "/in/")
		if !errors.Is(err, webdav.ErrWords) || is.taken > 1<<20 {
			t.Errorf("%s: %v, and %d bytes of it were taken", name, err, is.taken)
		}
	}

	var words string
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusMultiStatus)
		_, _ = io.WriteString(w, words)
	}))
	t.Cleanup(s.Close)
	deep := func(n int) string {
		return `<D:propstat><D:prop>` + strings.Repeat("<a>", n) + strings.Repeat("</a>", n) + `<D:getetag>"1"</D:getetag></D:prop></D:propstat>`
	}
	for name, c := range map[string]struct {
		more string
		many int
		goes bool
	}{
		"many entries that are together longer than one may be": {deep(1) + strings.Repeat("<!-- what else it knows of it -->", 20), 2000, true},
		"one with something of its own in it":                   {deep(20), 1, true},
		"one that goes down and down":                           {deep(60), 1, false},
	} {
		words = begins + strings.Repeat(has("/dav/in/a.md", c.more), c.many) + `</D:multistatus>`
		all, err := way(s.URL+"/dav", "").List(t.Context(), "/in/")
		if c.goes && (err != nil || len(all) != c.many || all[0].Tag != `"1"`) || !c.goes && !errors.Is(err, webdav.ErrWords) {
			t.Errorf("%s: %d, %v", name, len(all), err)
		}
	}
}

const begins = `<?xml version="1.0"?><D:multistatus xmlns:D="DAV:"><D:response><D:href>/dav/in/</D:href><D:propstat><D:prop><D:resourcetype><D:collection/></D:resourcetype></D:prop><D:status>HTTP/1.1 200 OK</D:status></D:propstat></D:response>`

func has(href, more string) string {
	return `<D:response><D:href>` + href + `</D:href>` + more + `</D:response>`
}

// Whatever a server says: nobody takes a folder for empty because of it, and nobody is led anywhere else.
func TestAListingThatIsNone(t *testing.T) {
	var words, goes string
	status := http.StatusMultiStatus
	elsewhere := 0
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { elsewhere++ }))
	t.Cleanup(other.Close)
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if goes != "" {
			w.Header().Set("Location", goes)
		}
		w.Header().Set("Retry-After", "90")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, words)
	}))
	t.Cleanup(s.Close)
	at := way(s.URL+"/dav", "a-token-of-ann")
	file := `<D:propstat><D:prop><D:getetag>"1"</D:getetag></D:prop><D:status>HTTP/1.1 200 OK</D:status></D:propstat>`

	for name, is := range map[string]string{
		"it breaks off":                  begins + has("/dav/in/a.md", file),
		"it is not about this folder":    `<?xml version="1.0"?><D:multistatus xmlns:D="DAV:">` + has("/dav/other/a.md", file) + `</D:multistatus>`,
		"it has nothing in it":           `<?xml version="1.0"?><D:multistatus xmlns:D="DAV:"></D:multistatus>`,
		"it is a page":                   `<!doctype html><p>Sign in`,
		"it is empty":                    ``,
		"an address in it is none":       begins + has("http://[", file) + `</D:multistatus>`,
		"it says itself that it is half": begins + has("/dav/in/b/", `<D:status>HTTP/1.1 507 Insufficient Storage</D:status>`) + `</D:multistatus>`,
	} {
		if words = is; true {
			if all, err := at.List(t.Context(), "/in/"); err == nil {
				t.Errorf("%s: %v", name, all)
			}
		}
	}

	words = begins + has("/dav/in/a%20b.md", file) + has(s.URL+"/dav/in/c.md", file) + has(other.URL+"/dav/in/d.md", file) +
		has("/dav/in/../../secret.md", file) + has("/dav/in/x%2Fy.md", file) + has("/elsewhere/e.md", file) + has("/dav/in/deep/f.md", file) +
		has("/dav/in/g.md", `<D:status>HTTP/1.1 403 Forbidden</D:status>`) + `</D:multistatus>`
	all, err := at.List(t.Context(), "/in/")
	if err != nil || !slices.Equal(paths(all), []string{"/in/a b.md", "/in/c.md", "/in/d.md"}) {
		t.Errorf("only the paths below the folder count: %v, %v", paths(all), err)
	}

	status, goes = http.StatusMovedPermanently, other.URL
	if _, err := at.List(t.Context(), "/in/"); err == nil {
		t.Error("it went to another address")
	}
	if _, err := at.Read(t.Context(), "/in/a.md", 100); err == nil {
		t.Error("it read at another address")
	}
	if elsewhere != 0 {
		t.Errorf("another server was asked %d times", elsewhere)
	}
	status, goes = http.StatusServiceUnavailable, ""
	no := webdav.Status{}
	if err := at.Opens(t.Context(), "/in/a.md"); !errors.As(err, &no) || no.Code != status || no.After != 90*time.Second {
		t.Errorf("it asks to wait: %v, %v", err, no.After)
	}
}

func TestWhatIsAPath(t *testing.T) {
	for p, is := range map[string]bool{"/": true, "/a.md": true, "/a/": true, "/a/b c.md": true, "": false, "a": false, "//": false, "/a//b": false, "/a//": false, "/../a": false, "/a/..": false, "/a/./b": false, "/a\nb": false, "/\xff": false, "/" + strings.Repeat("a", 2000): false} {
		if webdav.Fits(p) != is {
			t.Errorf("%q", p)
		}
	}
	if _, err := way("https://files.example.com", "").List(t.Context(), "/../"); !errors.Is(err, webdav.ErrPath) {
		t.Error(err)
	}
}
