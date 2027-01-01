package runtimehttp

import (
	"fmt"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/auth/signintest"
	"github.com/agenity-org/agenity/internal/connectors/connectorstest"
	"github.com/agenity-org/agenity/internal/signin"
)

// stands is how a connector stood when its page was opened.
func (w *tab) stands(connector string) string {
	w.b.t.Helper()
	var is struct{ Connectors []shownConnector }
	w.asks(firstToken, "GET", "/api/v1/connectors", "", 200, &is)
	return is.Connectors[slices.IndexFunc(is.Connectors, func(c shownConnector) bool { return c.ID == connector })].Stands
}

// says changes how people sign in, as a page does it that has just shown it. more are the other fields.
func (w *tab) says(method, below, more string, code int, into any) *httptest.ResponseRecorder {
	w.b.t.Helper()
	return w.asks(firstToken, method, signInAt+below, fmt.Sprintf(`{%s"stands":%q}`, more, w.about(firstToken).Stands), code, into)
}

// Two pages are open, and in one of them another service is put into use. What the older one shows is gone, and no yes that is said
// there counts for the new one.
func TestAYesCountsForTheServiceThatWasShown(t *testing.T) {
	b := withAService(t)
	b.connects(false)
	old, now := b.browser(), b.browser()
	shown := old.about(firstToken).Stands
	if again := old.about(firstToken).Stands; shown == "" || again != shown {
		t.Fatalf("nothing has changed, and it stands as %q and %q", shown, again)
	}
	b.connects(false)
	now.asks(firstToken, "POST", signInAt+"/push", fmt.Sprintf(`{"stands":%q}`, now.about(firstToken).Stands), 201, nil)
	before := now.about(firstToken)
	for what, body := range map[string]string{
		"PUT " + signInAt: `{"anybody":true,"stands":%q}`, "DELETE " + signInAt: `{"stands":%q}`,
		"POST " + signInAt + "/push": `{"stands":%q}`, "DELETE " + signInAt + "/push": `{"stands":%q}`,
	} {
		method, path, _ := strings.Cut(what, " ")
		for _, stands := range []string{shown, ""} { // "" is a call that does not say what it means
			if rec := old.asks(firstToken, method, path, fmt.Sprintf(body, stands), 409, nil); !strings.Contains(rec.Body.String(), "has changed since this page was opened") {
				t.Errorf("%s with %q: %s", what, stands, rec.Body)
			}
		}
		if is := now.about(firstToken); is.Stands != before.Stands || is.Anybody || is.Service != "Dale" {
			t.Errorf("%s has changed it: %+v", what, is)
		}
	}
	shown = old.about(firstToken).Stands // it looks once more
	old.asks(firstToken, "PUT", signInAt, fmt.Sprintf(`{"anybody":true,"stands":%q}`, shown), 200, nil)
	old.asks(firstToken, "DELETE", signInAt+"/push", fmt.Sprintf(`{"stands":%q}`, shown), 200, nil)
	old.asks(firstToken, "DELETE", signInAt, fmt.Sprintf(`{"stands":%q}`, old.about(firstToken).Stands), 200, nil)
}

// Who ends a key ends the one that the page shows. That the service calls with it does not make it another one.
func TestAnOlderPageEndsNoNewerKey(t *testing.T) {
	n := sends(t, true)
	w := n.b.browser()
	shown := w.about(firstToken).Stands
	n.sendsUser("u-eve", "Eve")
	if is := w.about(firstToken).Stands; is != shown {
		t.Errorf("it has sent somebody, and stands as %q and %q", shown, is)
	}
	n.newKey()
	w.asks(firstToken, "DELETE", signInAt+"/push", fmt.Sprintf(`{"stands":%q}`, shown), 409, nil)
	n.says("GET", "/Users", "", 200)
	w.asks(firstToken, "DELETE", signInAt+"/push", fmt.Sprintf(`{"stands":%q}`, w.about(firstToken).Stands), 200, nil)
	n.says("GET", "/Users", "", 401)
}

// The secret of a client goes where the page has said. When somebody changes the connector meanwhile, nobody is sent anywhere.
func TestAServiceIsTriedAsThePageHasShownIt(t *testing.T) {
	b := withAService(t)
	w := b.browser()
	shown := w.stands("dale")
	tries := func(stands, address string, code int) string {
		t.Helper()
		return w.asks(firstToken, "POST", signInAt+"/try", fmt.Sprintf(`{"connector":"dale","stands":%q,"values":{%q:%q,"client":%q,"secret":%q}}`,
			stands, address, b.there.URL, signintest.Client, signintest.Secret), code, nil).Body.String()
	}
	connectorstest.Brings(t, strings.NewReplacer(`"{address}"`, `"https://other.example"`, "      - {id: address, name: Address}\n", "").Replace(aService))
	if why := tries(shown, "address", 409); !strings.Contains(why, "Dale has changed since this page was opened.") {
		t.Errorf("they read %s", why)
	}
	tries("", "address", 409) // who does not say what was shown has still typed into a field that there is not
	if is := w.about(firstToken).Trial; is != nil {
		t.Errorf("there is a trial: %+v", is)
	}
	connectorstest.Brings(t, aService)
	if again := w.stands("dale"); again != shown {
		t.Errorf("it is as before, and stands as %q and %q", shown, again)
	}
	tries(shown, "address", 200)
}

// A yes to what came of a trial is for this one. When another one has begun, or has been put into use, it counts for nothing.
func TestAYesToATrialIsForThatOne(t *testing.T) {
	b := withAService(t)
	old, now := b.browser(), b.browser()
	tries := func(w *tab) string {
		t.Helper()
		if signed := w.back(w.goes(firstToken, "/try", b.typed()), "u-grace"); signed != signin.Tried {
			t.Fatal(signed)
		}
		return w.about(firstToken).Trial.ID
	}
	first, second := tries(old), tries(now)
	yes := func(w *tab, trial string, anybody bool, code int) {
		t.Helper()
		w.asks(firstToken, "POST", signInAt+"/use", fmt.Sprintf(`{"trial":%q,"anybody":%v}`, trial, anybody), code, nil)
	}
	yes(old, first, true, 410)
	yes(now, second, false, 200)
	yes(old, second, true, 410)
	if is := now.about(firstToken); is.Anybody || is.Service != "Dale" {
		t.Errorf("an older page has opened it: %+v", is)
	}
}
