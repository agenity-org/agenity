package runtimehttp

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/agenity-org/agenity/internal/rights"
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

// Whoever may change what counts for everybody can choose the voice, also at a service of their own. It hears nobody any more as soon as they
// have no role here.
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
			takesBack := changesAll(t, b.s, id)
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

// The voice is one for all: whoever has no role here does not choose it, and no more does somebody whose role is for projects.
func TestTheVoiceOfEverybodyIsNotChosenByWhoeverIsHere(t *testing.T) {
	b := withAService(t)
	b.connects(true)
	t.Setenv("CHEPHERD_REGISTER_DIR", noVoiceOutside(t))
	token, id := b.comesNew("u-ada")
	choice, heard := anEar(t)
	if no := answer(t, b.s, token, "PUT", "/api/v1/voice", choice, 403, nil); !saysNotLetIn(no.Body.String()) {
		t.Errorf("without a role: %s", no.Body)
	}
	hasRole(t, b.s, id, string(rights.Owns))
	if no := answer(t, b.s, token, "PUT", "/api/v1/voice", choice, 403, nil); !strings.Contains(no.Body.String(), "Everybody here speaks with this voice") {
		t.Errorf("with a role for projects: %s", no.Body)
	}
	if answer(t, b.s, firstToken, "POST", "/api/v1/speech/listen?language=en", string(speech.Silence), 0, nil); heard.Load() != 0 {
		t.Errorf("it hears %d times", heard.Load())
	}
}

// Who may choose the voice of everybody may also lose that right. Then their own service hears nobody any more, also when a smaller role stays.
func TestAnOwnVoiceEndsWithTheRightToChooseIt(t *testing.T) {
	for name, stays := range map[string]bool{"no role stays": false, "a smaller role stays": true} {
		t.Run(name, func(t *testing.T) {
			b := withAService(t)
			b.connects(true)
			t.Setenv("CHEPHERD_REGISTER_DIR", noVoiceOutside(t))
			token, id := b.comesNew("u-ada")
			if stays {
				b.letsIn(id)
			}
			takesBack := changesAll(t, b.s, id)
			choice, heard := anEar(t)
			speaks := func() int32 {
				before := heard.Load()
				answer(t, b.s, firstToken, "POST", "/api/v1/speech/listen?language=en", string(speech.Silence), 0, nil)
				return heard.Load() - before
			}
			answer(t, b.s, token, "PUT", "/api/v1/voice", choice, 200, nil)
			if speaks() == 0 {
				t.Fatal("with the right it hears nobody")
			}
			takesBack()
			if n := speaks(); n != 0 {
				t.Errorf("without the right it still hears, %d times", n)
			}
		})
	}
}
