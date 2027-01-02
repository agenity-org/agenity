package runtimehttp

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/connectors"
	"github.com/agenity-org/agenity/internal/connectors/there/standin"
	"github.com/agenity-org/agenity/internal/signedin"
	"github.com/agenity-org/agenity/internal/vault"
)

// lake is a service that wants a sign-in, and the two people of an Agenity at localhost that connect it.
type lake struct {
	*twoPeople
	at    *standin.Service
	keys  *vault.Vault
	seen  []string // all that was answered here, and where a browser was sent
	stand string
}

func atTheLake(t *testing.T) *lake {
	t.Helper()
	h, v := connecting(t)
	l := &lake{twoPeople: h, at: standin.New(t), keys: v}
	k, err := signedin.Open(signedin.Options{Vault: v, Home: "http://localhost:9090", Item: connectors.Here.Get, Stores: h.person.StoresThere, Removes: h.person.RemovesThere})
	h.works("the keeper", err)
	h.person.There = k
	connectors.Here.Guests(k)
	t.Cleanup(func() {
		k.Close()
		connectors.Here.Guests(nil)
		for _, secret := range l.at.Secrets() {
			for _, one := range l.seen {
				if strings.Contains(one, secret) {
					t.Errorf("a secret is in %q", one)
				}
			}
		}
	})
	return l
}

func (l *lake) asks(who, method, path, body string, code int, into any) *httptest.ResponseRecorder {
	l.t.Helper()
	rec := answer(l.t, l.person, who, method, "/api/v1/connectors"+path, body, code, into)
	l.seen = append(l.seen, rec.Body.String(), rec.Header().Get("Location"))
	return rec
}

type triedThere struct {
	Found []struct {
		Came, Says string
		There      *shownDoor
	}
	Connector shownConnector
	There     *shownDoor
	Stands    string
}

const ofLakes = "version: agenity.org/v1\nkind: connector\nid: lake\nname: Lake\nabout: Boats.\ngives: [{kind: tools, address: \"AT\"}]\n"

// adds is Ada who types the address, tries it, and adds it. It gives what the try said.
func (l *lake) adds() (tried triedThere) {
	l.t.Helper()
	var read struct{ Sum string }
	l.asks(l.ada(), "POST", "/read", folder(map[string]string{"connector.yaml": strings.ReplaceAll(ofLakes, "AT", l.at.At)}), 200, &read)
	l.asks(l.ada(), "POST", "/trial", `{"sum":"`+read.Sum+`"}`, 200, &tried)
	l.asks(l.ada(), "POST", "", `{"sum":"`+read.Sum+`"}`, 200, nil)
	return tried
}

func (l *lake) is(who string) shownConnector {
	l.t.Helper()
	var all asConnectors
	l.asks(who, "GET", "", "", 200, &all)
	return all.one(l.t, "lake")
}

// yes is the body of a click on what was read.
func (d triedThere) yes(more map[string]string) string {
	all := map[string]string{"ask": d.There.Ask, "stands": d.Stands, "door": d.There.Door}
	for k, is := range more {
		all[k] = is
	}
	b, _ := json.Marshal(all)
	return string(b)
}

// looks is what a person reads before they go.
func (l *lake) looks(who string) (is triedThere) {
	l.t.Helper()
	l.asks(who, "POST", "/lake/there", `{"ask":"lake.account"}`, 200, &is)
	return is
}

// goes is the click. It gives the address where the browser goes, and the cookies that it has then.
func (l *lake) goes(who string) (address string, has []*http.Cookie) {
	l.t.Helper()
	var is struct{ Address string }
	rec := l.asks(who, "POST", "/lake/sign-in", l.looks(who).yes(nil), 200, &is)
	return is.Address, rec.Result().Cookies()
}

// comes is the browser that comes back. Nothing but its cookies says who it is.
func (l *lake) comes(has []*http.Cookie, with string) (to string, rec *httptest.ResponseRecorder) {
	l.t.Helper()
	r := httptest.NewRequest("GET", signedin.Back+"?"+with, nil)
	r.Header.Set("Sec-Fetch-Site", "cross-site")
	for _, c := range has {
		r.AddCookie(c)
	}
	rec = httptest.NewRecorder()
	l.person.Handler().ServeHTTP(rec, r)
	to = rec.Header().Get("Location")
	l.seen = append(l.seen, to, rec.Body.String())
	if rec.Code != 303 || rec.Header().Get("Cache-Control") != "no-store" || rec.Header().Get("Referrer-Policy") != "no-referrer" {
		l.t.Errorf("%d %v", rec.Code, rec.Header())
	}
	return to, rec
}

func (l *lake) signsIn(who string) {
	l.t.Helper()
	address, has := l.goes(who)
	if to, _ := l.comes(has, l.at.Yes(l.t, address).RawQuery); to != "/app/?there=yes#/connectors/lake" {
		l.t.Fatalf("it ends at %s", to)
	}
}

func (l *lake) tries(who string) string {
	l.t.Helper()
	var is triedThere
	l.asks(who, "POST", "/lake/try", "", 200, &is)
	return is.Found[0].Came
}

// Ada types an address, reads that it wants a sign-in, signs in there, and it is connected with an account of hers. Grace has one of her
// own once she may change what is for everybody, and neither changes anything of the other.
func TestAPersonSignsInAtAServiceTheyConnect(t *testing.T) {
	l := atTheLake(t)
	tried := l.adds()
	host, _ := url.Parse(l.at.Login)
	if f := tried.Found[0]; f.Came != connectors.WantsSignIn || f.There == nil || f.There.Host != host.Host || f.There.Typed || f.There.Nowhere != "" || f.Says != "It wants you to sign in." {
		t.Fatalf("the try says %+v %+v", f, f.There)
	}
	before := l.is(l.ada())
	if slices.Contains(before.Talks, l.at.Login) || !before.Asks[0].Implied || len(before.Accounts) != 0 {
		t.Errorf("before the click it is %+v", before)
	}
	if door := l.looks(l.ada()).There; len(door.Scopes) == 0 || door.Door != tried.Found[0].There.Door {
		t.Errorf("she reads %+v, and read %+v with the try", door, tried.Found[0].There)
	}
	l.signsIn(l.ada())
	is := l.is(l.ada())
	if len(is.Accounts) != 1 || !is.Accounts[0].Mine || is.Accounts[0].Kept != "there" || is.Accounts[0].Name != "Lake" || is.Accounts[0].At != host.Host || is.Accounts[0].Ended || !slices.Contains(is.Talks, l.at.Login) {
		t.Fatalf("with it, it is %+v", is)
	}
	if came := l.tries(l.ada()); came != connectors.Works {
		t.Errorf("her try says %s", came)
	}

	// Grace may not change what is for everybody, so she cannot try it either.
	l.asks(l.grace(), "POST", "/lake/try", "", 403, nil)
	graceRunsIt(t, l.twoPeople)
	l.signsIn(l.grace())
	if l.tries(l.grace()) != connectors.Works || len(l.is(l.grace()).Accounts) != 2 || l.at.Live() != 2 {
		t.Errorf("there are %+v, and %d sign-ins there", l.is(l.grace()).Accounts, l.at.Live())
	}
	of := is.Accounts[0].ID
	answer(t, l.person, l.grace(), "DELETE", "/api/v1/vault/"+of, "", 403, nil)
	l.asks(l.grace(), "POST", "/lake/account", `{"ask":"lake.account","account":"`+of+`","to":[]}`, 403, nil)

	// An account is no key that anybody types, and it goes to no other address.
	l.asks(l.ada(), "POST", "/lake/account", `{"ask":"lake.account","values":{"key":"typed"}}`, 409, nil)
	l.asks(l.ada(), "POST", "/lake/account", `{"ask":"lake.account","account":"`+of+`","to":["elsewhere.example"]}`, 409, nil)

	// The service ends it. She signs in again, and it is the same account.
	l.at.Ends()
	if came := l.tries(l.ada()); came != connectors.WantsSignIn && came != connectors.Fails || !l.is(l.ada()).one(of).Ended {
		t.Errorf("when the service has ended it: %s, %+v", came, l.is(l.ada()).one(of))
	}
	l.signsIn(l.ada())
	if is := l.is(l.ada()); is.one(of).Ended || len(is.Accounts) != 2 || l.tries(l.ada()) != connectors.Works {
		t.Errorf("signed in again: %+v", is.Accounts)
	}

	// She takes it away, and it is ended there too.
	n := l.at.Live()
	answer(t, l.person, l.ada(), "DELETE", "/api/v1/vault/"+of, "", 200, nil)
	l.person.There.Close()
	if l.at.Live() != n-1 || len(l.is(l.ada()).Accounts) != 1 {
		t.Errorf("there are %d of %d sign-ins there, and %+v", l.at.Live(), n, l.is(l.ada()).Accounts)
	}
	if came := l.tries(l.ada()); came != connectors.WantsSignIn {
		t.Errorf("without an account of hers it says %s, as if the one of Grace were hers", came)
	}
}

func (c shownConnector) one(id string) shownAccount {
	for _, a := range c.Accounts {
		if a.ID == id {
			return a
		}
	}
	return shownAccount{}
}

// Whoever comes back without what began, or a second time, connects nothing.
func TestWhoComesBackFromAService(t *testing.T) {
	l := atTheLake(t)
	graceRunsIt(t, l.twoPeople)
	l.adds()
	nothing := func(what, to string) {
		t.Helper()
		if strings.Contains(to, "there=yes") || len(l.keys.List()) != 0 {
			t.Fatalf("%s: %s, and %d accounts", what, to, len(l.keys.List()))
		}
	}
	for what, q := range map[string]string{"nothing": "", "a code of nobody": "code=x&state=y", "an error": "error=access_denied&state=y"} {
		to, _ := l.comes(nil, q)
		nothing(what, to)
	}
	address, has := l.goes(l.ada())
	with := l.at.Yes(t, address).RawQuery
	to, _ := l.comes(nil, with)
	nothing("another browser", to)
	_, others := l.goes(l.grace())
	to, rec := l.comes(others, with)
	nothing("another browser that has begun too", to)
	if len(rec.Result().Cookies()) != 0 {
		t.Error("what began in that browser is lost")
	}
	for _, c := range has {
		if !c.HttpOnly || c.SameSite != http.SameSiteLaxMode || strings.Contains(address, c.Value) {
			t.Errorf("the cookie is %+v", c)
		}
	}
	if to, rec = l.comes(has, with); to != "/app/?there=yes#/connectors/lake" || len(rec.Result().Cookies()) != 1 || rec.Result().Cookies()[0].MaxAge >= 0 {
		t.Errorf("the browser that began: %s, %v", to, rec.Result().Cookies())
	}
	if to, _ = l.comes(has, with); strings.Contains(to, "there=yes") || len(l.keys.ListByProvider("lake.account")) != 1 {
		t.Errorf("a second time: %s", to)
	}
	address, has = l.goes(l.grace())
	if to, _ = l.comes(has, l.at.No(t, address).RawQuery); to != "/app/?there=no#/connectors/lake" {
		t.Errorf("who says no there: %s", to)
	}

	// What Agenity is stands only where a service can read it.
	answer(t, l.person, "", "GET", signedin.Document, "", 404, nil)
}

// The click holds for what the person has read. What changed meanwhile, they read again.
func TestTheClickHoldsForWhatWasRead(t *testing.T) {
	l := atTheLake(t)
	l.adds()
	began := func() (n int) {
		for _, one := range l.at.Heard() {
			if one == "/register" {
				n++
			}
		}
		return n
	}
	read := l.looks(l.ada())
	l.at.Set(func(d *standin.Does) { d.Scopes = append(d.Scopes, "everything") })
	var is triedThere
	l.asks(l.ada(), "POST", "/lake/sign-in", read.yes(nil), 409, &is)
	if is.There == nil || !slices.Contains(is.There.Scopes, "everything") || is.There.Door == read.There.Door || began() != 0 {
		t.Errorf("it says %+v, and %d began", is.There, began())
	}
	l.asks(l.ada(), "POST", "/lake/sign-in", read.yes(map[string]string{"stands": "another"}), 409, nil)
	l.asks(l.ada(), "POST", "/lake/sign-in", read.yes(map[string]string{"ask": "lake.other"}), 409, nil)

	// At another address, which the service would not come back to, nothing begins.
	r := httptest.NewRequest("POST", "http://127.0.0.1:9090/api/v1/connectors/lake/sign-in", strings.NewReader(l.looks(l.ada()).yes(nil)))
	r.Header.Set("Authorization", "Bearer "+l.ada())
	r.Header.Set("Origin", "http://127.0.0.1:9090")
	rec := httptest.NewRecorder()
	l.person.Handler().ServeHTTP(rec, r)
	if rec.Code != 409 || !strings.Contains(rec.Body.String(), "http://localhost:9090") || len(rec.Result().Cookies()) != 0 || began() != 0 {
		t.Errorf("at another address: %d %s", rec.Code, rec.Body)
	}
}

// A service that takes no program it does not know gets a client that the person has registered there.
func TestAPersonTypesAClientOfTheService(t *testing.T) {
	l := atTheLake(t)
	l.at.Set(func(d *standin.Does) {
		d.Login = func(is map[string]any) { delete(is, "registration_endpoint") }
	})
	l.adds()
	is := l.looks(l.ada())
	if !is.There.Typed || is.There.Back != "http://localhost:9090"+signedin.Back {
		t.Fatalf("she reads %+v", is.There)
	}
	l.asks(l.ada(), "POST", "/lake/sign-in", is.yes(nil), 409, nil)
	l.at.Knows("boats", "registered-secret", is.There.Back)
	var goes struct{ Address string }
	rec := l.asks(l.ada(), "POST", "/lake/sign-in", is.yes(map[string]string{"client": " boats ", "secret": "registered-secret"}), 200, &goes)
	if to, _ := l.comes(rec.Result().Cookies(), l.at.Yes(t, goes.Address).RawQuery); to != "/app/?there=yes#/connectors/lake" {
		t.Errorf("it ends at %s", to)
	}
	if l.tries(l.ada()) != connectors.Works {
		t.Error("it does not work")
	}
	// Grace signs in with the same client, and nobody asks her for it.
	graceRunsIt(t, l.twoPeople)
	if is := l.looks(l.grace()); is.There.Typed {
		t.Errorf("Grace reads %+v", is.There)
	}
}

// A service from outside says all these addresses. What does not fit ends in a sentence, and nobody is sent anywhere.
func TestAServiceThatLiesConnectsNothing(t *testing.T) {
	for what, does := range map[string]func(*standin.Does){
		"another issuer": func(d *standin.Does) { d.Login = func(is map[string]any) { is["issuer"] = "https://other.example" } },
		"no PKCE": func(d *standin.Does) {
			d.Login = func(is map[string]any) { delete(is, "code_challenge_methods_supported") }
		},
		"another service": func(d *standin.Does) {
			d.About = func(is map[string]any) { is["resource"] = "https://other.example/mcp" }
		},
		"an address to which nobody goes": func(d *standin.Does) {
			d.Login = func(is map[string]any) { is["token_endpoint"] = "http://169.254.169.254/token" }
		},
		"another way back": func(d *standin.Does) {
			d.Register = func(is map[string]any) { is["redirect_uris"] = []string{"https://other.example/back"} }
		},
	} {
		t.Run(what, func(t *testing.T) {
			l := atTheLake(t)
			l.adds()
			read := l.looks(l.ada())
			l.at.Set(does)
			rec := l.asks(l.ada(), "POST", "/lake/sign-in", read.yes(nil), 502, nil)
			var is struct{ Error, Address string }
			if err := json.Unmarshal(rec.Body.Bytes(), &is); err != nil || is.Error == "" || is.Address != "" || strings.Contains(is.Error, "{") || len(rec.Result().Cookies()) != 0 {
				t.Errorf("%s", rec.Body)
			}
			if slices.Contains(l.at.Heard(), "/token") || len(l.keys.ListByProvider("lake.account")) != 0 {
				t.Errorf("it heard %v", l.at.Heard())
			}
		})
	}
}
