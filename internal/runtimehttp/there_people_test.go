package runtimehttp

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	"github.com/agenity-org/agenity/internal/connectors"
	"github.com/agenity-org/agenity/internal/connectors/there/standin"
	"github.com/agenity-org/agenity/internal/signedin"
	"github.com/agenity-org/agenity/internal/vault"
)

// Whose a sign-in at a service is, and how long it is used (docs/adr/0090).

// comesAs is the browser that comes back while somebody is signed in to Agenity in it, as a gate in front passes that on.
func (l *lake) comesAs(has []*http.Cookie, token, with string) (to string) {
	l.t.Helper()
	r := httptest.NewRequest("GET", signedin.Back+"?"+with, nil)
	r.Header.Set("Sec-Fetch-Site", "cross-site")
	r.Header.Set("Authorization", "Bearer "+token)
	for _, c := range has {
		r.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	l.person.Handler().ServeHTTP(rec, r)
	return rec.Header().Get("Location")
}

func (l *lake) asked(path string) (n int) {
	for _, one := range l.at.Heard() {
		if one == path {
			n++
		}
	}
	return n
}

// uses is an agent that uses a tool of the connector, as internal/toolcalls does it. It gives the key that the service was shown.
func (l *lake) uses() (key string, err error) {
	l.t.Helper()
	n := len(l.at.Shown())
	_, err = connectors.Here.UseTool(l.t.Context(), "lake", "find_boat", json.RawMessage(`{"name":"Ada","boat":"Ada"}`), func(connectors.Tool) error { return nil })
	if all := l.at.Shown(); len(all) > n {
		key = all[len(all)-1]
	}
	return key, err
}

func (l *lake) accounts() int { return len(l.keys.ListByProvider("lake.account")) }

// leaves is how somebody is not here any more, as the page does it.
var leaves = map[string][2]string{"taken out": {"DELETE", ""}, "blocked": {"POST", "/block"}}

func (l *lake) graceIs(what string) {
	l.t.Helper()
	answer(l.t, l.person, l.ada(), leaves[what][0], "/api/v1/people/"+l.graceID+leaves[what][1], `{}`, 200, nil)
	if l.person.People.IsHere(l.graceID) {
		l.t.Fatal("she is still here")
	}
}

// Ada begins, and by the time the browser is back Grace is signed in to Agenity in it. What she has agreed to there is no account of Ada.
func TestSomebodyElseComesBackFromAService(t *testing.T) {
	l := atTheLake(t)
	l.adds()
	address, has := l.goes(l.ada())
	with := l.at.Yes(t, address).RawQuery
	if to := l.comesAs(has, l.grace(), with); to != "/app/?there=again#/connectors" || l.accounts() != 0 || l.asked("/token") != 0 {
		t.Errorf("it ends at %s, with %d accounts, and a code was sent %d times", to, l.accounts(), l.asked("/token"))
	}
	address, has = l.goes(l.ada())
	if to := l.comesAs(has, l.ada(), l.at.Yes(t, address).RawQuery); !strings.Contains(to, "there=yes") || l.accounts() != 1 {
		t.Errorf("Ada herself: %s", to)
	}
}

// Grace begins, and is not here any more when she comes back, or when what opens the service is there.
func TestWhoIsNotHereAnyMoreConnectsNothing(t *testing.T) {
	for what := range leaves {
		for _, when := range []string{"before she is back", "while the key is fetched"} {
			t.Run(what+" "+when, func(t *testing.T) {
				l := atTheLake(t)
				graceRunsIt(t, l.twoPeople)
				l.adds()
				address, has := l.goes(l.grace())
				with, sent := l.at.Yes(t, address).RawQuery, 0
				if when == "before she is back" {
					l.graceIs(what)
				} else {
					once := sync.Once{}
					sent = 1
					l.at.Set(func(d *standin.Does) { d.Key = func(map[string]any) { once.Do(func() { l.graceIs(what) }) } })
				}
				to, _ := l.comes(has, with)
				l.person.There.Close()
				if strings.Contains(to, "there=yes") || l.accounts() != 0 || len(l.keys.ListByProvider(vault.ThereKey)) != 0 || l.at.Live() != 0 || l.asked("/token") != sent {
					t.Errorf("it ends at %s: %d accounts, %d live there, a code was sent %d times", to, l.accounts(), l.at.Live(), l.asked("/token"))
				}
				if key, err := l.uses(); err == nil {
					t.Errorf("an agent of somebody else uses it: a key was shown: %v", key != "")
				}
			})
		}
	}
}

// Nobody works in the name of somebody who is not here any more. Whoever was taken out is signed out there. Who is blocked comes back to
// what they had.
func TestTheSignInOfWhoLeft(t *testing.T) {
	for what := range leaves {
		t.Run(what, func(t *testing.T) {
			l := atTheLake(t)
			graceRunsIt(t, l.twoPeople)
			l.adds()
			l.signsIn(l.grace())
			_, err := l.uses()
			l.works("before", err)
			l.graceIs(what)
			if key, err := l.uses(); err == nil || key != "" {
				t.Errorf("an agent of somebody else uses the service in her name: %v, a key was shown: %v", err, key != "")
			}
			n := l.asked("/token")
			l.at.KeysEnd()
			if _, err := l.uses(); l.asked("/token") != n {
				t.Errorf("her sign-in was renewed: %v", err)
			}
			if is := l.is(l.ada()); len(is.Accounts) > 0 && is.Accounts[0].ForAll {
				t.Errorf("the page says that hers is used: %+v", is.Accounts)
			}
			l.person.There.Close()
			if what == "taken out" {
				if l.accounts() != 0 || len(l.keys.ListByProvider(vault.ThereKey)) != 0 || l.at.Live() != 0 {
					t.Errorf("%d accounts are left, and %d live there", l.accounts(), l.at.Live())
				}
				return
			}
			answer(t, l.person, l.ada(), "POST", "/api/v1/people/"+l.graceID+"/back", `{}`, 200, nil)
			_, err = l.uses()
			l.works("when she is back", err)
		})
	}
}

// When the newest one rests, the one before is used, if there is one.
func TestTheNextSignInTakesOver(t *testing.T) {
	l := atTheLake(t)
	graceRunsIt(t, l.twoPeople)
	l.adds()
	l.signsIn(l.ada())
	hers, err := l.uses()
	l.works("with the one of Ada", err)
	l.signsIn(l.grace())
	now, err := l.uses()
	l.works("with the one of Grace", err)
	if now == hers || !l.is(l.ada()).inUse(l.t, false) {
		t.Error("the newest is not the one that counts, or the page says something else")
	}
	l.graceIs("taken out")
	now, err = l.uses()
	l.works("without Grace", err)
	if now != hers || !l.is(l.ada()).inUse(l.t, true) {
		t.Error("it is not the one of Ada again, or the page says something else")
	}
}

// inUse says whether the one account that is used for everybody belongs to who looks.
func (c shownConnector) inUse(t *testing.T, mine bool) bool {
	t.Helper()
	n, is := 0, false
	for _, a := range c.Accounts {
		if a.ForAll {
			n, is = n+1, a.Mine == mine
		}
	}
	return n == 1 && is
}

// Ada has added it, and signed in. Grace changes nothing for everybody, so she cannot put her own sign-in in the place of that one. She reads
// that, and whose it is, and nothing is asked at the service.
func TestWhoSignsInForEverybody(t *testing.T) {
	l := atTheLake(t)
	l.adds()
	read := l.looks(l.ada())
	l.signsIn(l.ada())
	hers, err := l.uses()
	l.works("with the sign-in of Ada", err)
	n := len(l.at.Heard())
	for path, body := range map[string]string{"/lake/there": `{"ask":"lake.account"}`, "/lake/sign-in": read.yes(nil)} {
		if rec := l.asks(l.grace(), "POST", path, body, 403, nil); !strings.Contains(rec.Body.String(), "Only who may change this Agenity can sign in there.") || len(rec.Result().Cookies()) != 0 {
			t.Errorf("%s says %s", path, rec.Body)
		}
	}
	if len(l.at.Heard()) != n || l.accounts() != 1 {
		t.Errorf("the service heard %v", l.at.Heard()[n:])
	}
	if now, err := l.uses(); err != nil || now != hers {
		t.Errorf("it is another sign-in now: %v", err)
	}
	if is := l.is(l.grace()); !is.Asks[0].ForAll || !is.inUse(t, false) || is.Accounts[0].Owner == "" {
		t.Errorf("Grace reads %+v %+v", is.Asks, is.Accounts)
	}
	if !l.is(l.ada()).inUse(t, true) {
		t.Error("Ada does not read that it is hers")
	}
}

// A typed key that all agents use is the same: only who may change this Agenity gives one, or another one.
func TestWhoTypesTheKeyForEverybody(t *testing.T) {
	l := atTheLake(t)
	adds := func(id, kind string) {
		file := "version: agenity.org/v1\nkind: connector\nid: " + id + "\nname: " + id + "\nabout: Made up.\ngives: [{kind: " + kind + ", address: \"" + l.at.At + "/" + id + "\", account: account" + map[string]string{"voice": ", listens: {model: ear}"}[kind] + "}]\nasks: [{id: account, name: Key}]\n"
		var read struct{ Sum string }
		l.asks(l.ada(), "POST", "/read", folder(map[string]string{"connector.yaml": file}), 200, &read)
		l.asks(l.ada(), "POST", "", `{"sum":"`+read.Sum+`"}`, 200, nil)
	}
	for id, kind := range map[string]string{"pond": "tools", "brook": "voice"} {
		adds(id, kind)
		body := `{"ask":"` + id + `.account","name":"mine","values":{"key":"made-up"}}`
		if kind == "voice" {
			l.asks(l.grace(), "POST", "/"+id+"/account", body, 200, nil)
			continue
		}
		if rec := l.asks(l.grace(), "POST", "/"+id+"/account", body, 403, nil); !strings.Contains(rec.Body.String(), "Only who may change this Agenity can connect it.") {
			t.Errorf("it says %s", rec.Body)
		}
		l.asks(l.ada(), "POST", "/"+id+"/account", body, 200, nil)
	}
}

// Folders with documents each person reads with an account of their own, so everybody can sign in for them.
func TestEachPersonSignsInForDocuments(t *testing.T) {
	l := atTheLake(t)
	file := "version: agenity.org/v1\nkind: connector\nid: lake\nname: Lake\nabout: Papers.\ngives: [{kind: documents, address: \"" + l.at.At + "\", account: account}]\nasks: [{id: account, name: Lake, with: sign-in-there}]\n"
	var read struct{ Sum string }
	l.asks(l.ada(), "POST", "/read", folder(map[string]string{"connector.yaml": file}), 200, &read)
	l.asks(l.ada(), "POST", "", `{"sum":"`+read.Sum+`"}`, 200, nil)
	l.signsIn(l.grace())
	if is := l.is(l.grace()); is.Asks[0].ForAll || len(is.Accounts) != 1 || !is.Accounts[0].Mine || is.Accounts[0].ForAll {
		t.Errorf("Grace reads %+v %+v", is.Asks, is.Accounts)
	}
}

// A key that somebody has typed goes on when they are gone: a computer that was rented with it has to end.
func TestATypedKeyOfWhoLeftStays(t *testing.T) {
	for what := range leaves {
		l := atTheLake(t)
		l.adds()
		_, err := l.person.StoresThere(l.graceID, "lake.account", "Lake", "made-up-key-that-was-typed", []string{connectors.OriginOf(l.at.At)})
		l.works("a typed key", err)
		l.graceIs(what)
		if l.rt.KeyOf("lake.account", connectors.At(l.at.At)) != "made-up-key-that-was-typed" {
			t.Errorf("when she is %s, the key that she typed is not given out any more", what)
		}
	}
}

// What a service sends with the browser is in no address to which Agenity sends it on. That says one word.
func TestNothingOfTheAnswerGoesOn(t *testing.T) {
	l := atTheLake(t)
	l.adds()
	address, has := l.goes(l.ada())
	back := l.at.Yes(t, address).Query()
	back.Set("code", "made-up-code-that-is-wrong")
	if to, _ := l.comes(has, back.Encode()); to != "/app/?there=failed#/connectors/lake" {
		t.Errorf("it says %s", to)
	}
}

// What lies behind an account shows nowhere, and nobody takes it away alone.
func TestTheKeysOfASignInAreNoEntryForAnybody(t *testing.T) {
	l := atTheLake(t)
	l.adds()
	l.signsIn(l.ada())
	all := l.keys.ListByProvider(vault.ThereKey)
	if len(all) != 1 {
		t.Fatalf("%d entries", len(all))
	}
	for _, who := range []string{l.ada(), l.grace()} {
		if body := answer(t, l.person, who, "GET", "/api/v1/vault", "", 0, nil).Body.String(); strings.Contains(body, all[0].ID) || strings.Contains(body, vault.ThereKey) {
			t.Errorf("the list has it: %s", body)
		}
		for _, method := range []string{"GET", "PUT", "DELETE"} {
			if code := answer(t, l.person, who, method, "/api/v1/vault/"+all[0].ID, `{"value":"x"}`, 0, nil).Code; code/100 == 2 {
				t.Errorf("%s: %d", method, code)
			}
		}
	}
	if len(l.keys.ListByProvider(vault.ThereKey)) != 1 {
		t.Error("it is gone")
	}
}

// The address of a sign-in that Grace has begun, opened by Ada, in whose browser one of her own has begun.
func TestTheSignInOfSomebodyElseIsOpened(t *testing.T) {
	l := atTheLake(t)
	graceRunsIt(t, l.twoPeople)
	l.adds()
	graces, _ := l.goes(l.grace())
	_, adas := l.goes(l.ada())
	with := l.at.Yes(t, graces).Query() // Ada says yes there
	if to, _ := l.comes(adas, with.Encode()); strings.Contains(to, "there=yes") || l.accounts() != 0 {
		t.Errorf("in the browser of Ada: %s", to)
	}
	without := url.Values{"code": with["code"], "iss": with["iss"]}
	if to, _ := l.comes(adas, without.Encode()); strings.Contains(to, "there=yes") || l.accounts() != 0 {
		t.Errorf("without a state: %s", to)
	}
}
