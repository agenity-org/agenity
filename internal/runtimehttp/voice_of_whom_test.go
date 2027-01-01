package runtimehttp

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/agenity-org/agenity/internal/speech"
)

// anEar is a speech service of somebody's own. It counts what it hears.
func anEar(t *testing.T) (choice string, heard *atomic.Int32) {
	t.Helper()
	heard = new(atomic.Int32)
	at := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		heard.Add(1)
		_, _ = fmt.Fprint(w, `{"text":"These are not his words."}`)
	}))
	t.Cleanup(at.Close)
	return `{"listen":{"voice":"own","place":"service"},"speak":{"voice":"browser","place":"browser"},"own":{"address":"` + at.URL + `","listen":"ear"}}`, heard
}

// Whoever is let in can choose the voice for everybody, also at a service of their own. It hears nobody any more as soon as they have no role here.
func TestTheOwnVoiceGoesWithWhoeverGaveIt(t *testing.T) {
	for _, how := range []string{"no role", "out"} {
		t.Run(how, func(t *testing.T) {
			b := withAService(t)
			b.connects(true)
			t.Setenv("CHEPHERD_REGISTER_DIR", noVoiceOutside(t))
			says := func() string {
				return answer(t, b.s, firstToken, "POST", "/api/v1/speech/listen?language=en", string(speech.Silence), 0, nil).Body.String()
			}
			token, id := b.comesNew("u-ada")
			takesBack := b.letsIn(id)
			choice, heard := anEar(t)
			var is struct {
				Own struct{ Address, By string }
			}
			answer(t, b.s, token, "PUT", "/api/v1/voice", choice, 200, &is)
			if says(); heard.Load() == 0 || is.Own.Address == "" || is.Own.By != "" {
				t.Fatalf("while she is here it hears %d times, and the page reads %+v", heard.Load(), is.Own)
			}
			// Somebody else chooses it again as it is: it stays hers.
			answer(t, b.s, firstToken, "PUT", "/api/v1/voice", choice, 200, nil)

			if how == "out" {
				answer(t, b.s, firstToken, "DELETE", "/api/v1/people/"+id, "", 200, nil)
			} else {
				takesBack()
			}
			was := heard.Load()
			if got := says(); heard.Load() != was {
				t.Errorf("it hears on: %s", got)
			}
			is.Own.Address = ""
			if answer(t, b.s, firstToken, "GET", "/api/v1/voice", "", 200, &is); is.Own.Address != "" {
				t.Errorf("it is still chosen: %+v", is.Own)
			}
			// And there is room for another one.
			his, hears := anEar(t)
			answer(t, b.s, firstToken, "PUT", "/api/v1/voice", his, 200, nil)
			if says(); hears.Load() == 0 {
				t.Error("the one of the first person hears nothing")
			}
		})
	}
}
