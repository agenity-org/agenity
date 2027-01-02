package folders_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/connectors"
	"github.com/agenity-org/agenity/internal/sources"
	"github.com/agenity-org/agenity/internal/sources/folders"
	"github.com/agenity-org/agenity/internal/webdav"
)

// Every question of a walk and of a search asks for the way again. So nothing new is asked once the service is off, the account is gone or
// all rests, and the state says which. That can be over at any time, so the next round does not wait.
func TestNothingMoreIsAskedWhenTheWayHasEnded(t *testing.T) {
	const many = 40
	for state, c := range map[string]struct{ way, person error }{
		sources.Off:       {way: connectors.ErrNotOn},
		sources.NoAccount: {way: connectors.ErrNoAccount},
		sources.Resting:   {person: &sources.Trouble{State: sources.Resting}},
	} {
		t.Run(state, func(t *testing.T) {
			var asked atomic.Int64
			var over, ends atomic.Bool
			there := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				asked.Add(1)
				if ends.Load() {
					over.Store(true)
				}
				if r.Method == http.MethodHead {
					return
				}
				var b strings.Builder
				one := func(href, kind string) {
					fmt.Fprintf(&b, `<response><href>%s</href><propstat><prop><resourcetype>%s</resourcetype></prop><status>HTTP/1.1 200 OK</status></propstat></response>`, href, kind)
				}
				one(r.URL.Path, "<collection/>")
				if r.URL.Path == "/files/" {
					for n := range many {
						one(fmt.Sprintf("/files/year-%d/", n), "<collection/>")
					}
				} else {
					one(r.URL.Path+"a.md", "")
				}
				w.WriteHeader(http.StatusMultiStatus)
				_, _ = fmt.Fprintf(w, `<?xml version="1.0"?><multistatus xmlns="DAV:">%s</multistatus>`, b.String())
			}))
			defer there.Close()
			s := folders.Services{Way: func(string, string) (webdav.Server, error) {
				if over.Load() && c.way != nil {
					return webdav.Server{}, c.way
				}
				return webdav.Server{Address: there.URL + "/files", Client: &http.Client{Timeout: time.Minute}}, nil
			}}.As("meadow", "c", func() (string, error) {
				if over.Load() && c.person != nil {
					return "", c.person
				}
				return "ann", nil
			})

			ends.Store(true) // with the first question
			if _, err := s.Changes(t.Context(), "c", []string{"/"}, ""); sources.StateOf(err) != state || asked.Load() != 1 {
				t.Errorf("the walk ends with %v after %d questions", err, asked.Load())
			}
			ends.Store(false)
			over.Store(false)
			is, err := s.Changes(t.Context(), "c", []string{"/"}, "")
			if err != nil || len(is.Items) != 1+2*many {
				t.Fatalf("the next walk: %+v, %v", is, err)
			}

			asked.Store(0)
			ends.Store(true)
			refs := make([]sources.Ref, many)
			for i := range refs {
				refs[i] = sources.Ref{Drive: "c", In: fmt.Sprintf("/year-%d/", i), Name: "a.md"}
			}
			may, err := s.MayRead(t.Context(), refs)
			if sources.StateOf(err) != state || may != nil || asked.Load() > 5 { // those that were under way
				t.Errorf("a search: %v, %v after %d questions", may, err, asked.Load())
			}
		})
	}
}

// offThere is a transport that says in the middle of a call that the service is off, as that of an adapter does.
type offThere struct{}

func (offThere) RoundTrip(*http.Request) (*http.Response, error) { return nil, offThere{} }
func (offThere) Error() string                                   { return "off" }
func (offThere) ForPerson() string                               { return "off" }
func (offThere) Unwrap() error                                   { return connectors.ErrNotOn }

// Who was in the middle of a question reads that the place is switched off, and not that it does not answer.
func TestACallThatEndsWithTheSwitchSaysSo(t *testing.T) {
	s := folders.Services{Way: func(string, string) (webdav.Server, error) {
		return webdav.Server{Address: "http://files.example.com", Client: &http.Client{Transport: offThere{}}}, nil
	}}.As("meadow", "c", func() (string, error) { return "ann", nil })
	_, walk := s.Changes(t.Context(), "c", []string{"/"}, "")
	_, open := s.Open(t.Context(), sources.Ref{Drive: "c", In: "/", Name: "a.md"}, 100)
	if sources.StateOf(walk) != sources.Off || sources.StateOf(open) != sources.Off {
		t.Errorf("a walk: %v, a file: %v", walk, open)
	}
}
