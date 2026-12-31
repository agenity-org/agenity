package runtimehttp

import (
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/githubapp/githubapptest"
	"github.com/agenity-org/agenity/internal/people"
	"github.com/agenity-org/agenity/internal/runtime"
)

func appsNow(t *testing.T, state string) []runtime.AppSeen {
	t.Helper()
	all, err := runtime.GitApps(state)
	if err != nil {
		t.Fatal(err)
	}
	return all
}

// makes is a person who presses "Go to GitHub" and "Create" there. It returns where GitHub sends the browser. token is
// their sign-in, "" where there is none.
func (b browser) makes(t *testing.T, s *Server, h *githubapptest.Host, token, organization string) (back string) {
	t.Helper()
	more := []string{"Origin", onLocalhost, "Sec-Fetch-Site", "same-origin"}
	if token != "" {
		more = append(more, "Authorization", "Bearer "+token)
	}
	rec := b.goes(t, s, http.MethodPost, "/api/v1/git-apps", `{"server":"`+h.URL+`","organization":"`+organization+`"}`, more...)
	var said struct{ Action, Manifest string }
	if err := json.Unmarshal(rec.Body.Bytes(), &said); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	action, word, _ := strings.Cut(said.Action, "?state=")
	back, err := h.Create(action, said.Manifest, word)
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimPrefix(back, onLocalhost)
}

func TestSomebodyWhoWasTakenOutConnectsNothing(t *testing.T) {
	s, state := setupServer(t, "")
	comesIn := onAPC(t, s)
	h := githubapptest.New(t)
	bobs, id := comesIn("Bob")
	carols, _ := comesIn("Carol")
	bob, carol := browser{}, browser{}
	back, hers := bob.makes(t, s, h, bobs, "acme"), carol.makes(t, s, h, carols, "acme")
	answer(t, s, firstToken, "DELETE", "/api/v1/people/"+id, "", 200, nil)
	if to := bob.comesBack(t, s, back); !strings.HasSuffix(to, "&git=again") || len(appsNow(t, state)) != 0 {
		t.Errorf("he goes on to %s, and there is %+v", to, appsNow(t, state))
	}
	if to := carol.comesBack(t, s, hers); !strings.HasSuffix(to, "/installations/new") {
		t.Errorf("what somebody else has begun is gone too: %s", to)
	}
}

// It is the same at a Git server of the installation, where a person signs in.
func TestSomebodyWhoWasTakenOutSignsInNowhere(t *testing.T) {
	s, state, h := signInServer(t)
	comesIn := onAPC(t, s)
	bobs, id := comesIn("Bob")
	bob := browser{"chepherd_token": {Name: "chepherd_token", Value: bobs}}
	page := bob.begins(t, s, "settings")
	answer(t, s, firstToken, "DELETE", "/api/v1/people/"+id, "", 200, nil)
	delete(bob, "chepherd_token")
	back, wrong := h.Agree(t, page)
	if wrong != "" {
		t.Fatal(wrong)
	}
	if to := bob.comesBack(t, s, back); strings.HasSuffix(to, "=connected") || len(accountsNow(t, state)) != 0 {
		t.Errorf("he goes on to %s, and there are %d accounts", to, len(accountsNow(t, state)))
	}
}

// The browser is the same, and somebody else is signed in to it when GitHub sends it back. The App waits for who began.
func TestSomebodyElseIsSignedInWhenGitHubSendsBack(t *testing.T) {
	s, state := setupServer(t, "")
	comesIn := onAPC(t, s)
	h := githubapptest.New(t)
	bobs, _ := comesIn("Bob")
	carols, _ := comesIn("Carol")
	pc := browser{}
	back := pc.makes(t, s, h, bobs, "acme")
	pc["chepherd_token"] = &http.Cookie{Name: "chepherd_token", Value: carols}
	if to := pc.comesBack(t, s, back); !strings.HasSuffix(to, "&git=other") || len(appsNow(t, state)) != 0 {
		t.Errorf("Carol goes on to %s, and there is %+v", to, appsNow(t, state))
	}
	pc["chepherd_token"].Value = bobs
	if to := pc.comesBack(t, s, gitAppMade); !strings.HasSuffix(to, "/installations/new") || len(appsNow(t, state)) != 1 {
		t.Errorf("Bob tries again, and goes on to %s", to)
	}
}

// Each window has its own App at GitHub, so each of them has to arrive, in whatever order they come back.
func TestTwoWindowsAreTwoBeginnings(t *testing.T) {
	s, state := setupServer(t, "")
	h := githubapptest.New(t)
	h.Make("acme/shop")
	h.Make("beta/shop")
	ada := browser{}
	one, two := ada.makes(t, s, h, "", "acme"), ada.makes(t, s, h, "", "beta")
	second, first := ada.comesBack(t, s, two), ada.comesBack(t, s, one)
	if !strings.Contains(first, "/agenity-acme-") || !strings.Contains(second, "/agenity-beta-") || len(appsNow(t, state)) != 2 {
		t.Errorf("the windows go on to %s and %s, and there are %d Apps", first, second, len(appsNow(t, state)))
	}
	if again := ada.comesBack(t, s, one); again != first {
		t.Errorf("the first one loaded again goes on to %s", again)
	}
	if known := (browser{"agenity-github": {Name: "agenity-github", Value: "from-somewhere"}}); known.makes(t, s, h, "", "acme") == "" || known["agenity-github"].Value == "from-somewhere" {
		t.Error("a cookie that Agenity did not give is taken over")
	}
}

// Agenity starts again while the person is at GitHub, and once more while GitHub does not answer.
func TestAgenityStartsAgainWhileThePersonIsAtGitHub(t *testing.T) {
	s, state := setupServer(t, "")
	h := githubapptest.New(t)
	h.Make("acme/shop")
	ada := browser{}
	back := ada.makes(t, s, h, "", "acme")
	cookie, code, word := ada["agenity-github"].Value, inAddress(t, back, "code"), inAddress(t, back, "state")

	h.Silent(true)
	if to := ada.comesBack(t, New(s.rt), back); !strings.HasSuffix(to, "&git=silent") {
		t.Errorf("GitHub is silent, and the browser goes on to %s", to)
	}
	h.Silent(false)
	kept, err := os.ReadFile(filepath.Join(state, "git-apps-begun.json"))
	if err != nil {
		t.Fatal(err)
	}
	for what, secret := range map[string]string{"cookie": cookie, "code": code, "word of the state": word} {
		if secret == "" || strings.Contains(string(kept), secret) {
			t.Errorf("the %s stands in the file: %s", what, kept)
		}
	}
	if to := ada.comesBack(t, New(s.rt), gitAppMade); !strings.HasSuffix(to, "/installations/new") || len(appsNow(t, state)) != 1 {
		t.Errorf("the App is at GitHub, and the browser goes on to %s", to)
	}
}

// Everybody sees whose an App is and what it reaches. Only who connected it and the first person change it.
func TestAnAppHasAnOwner(t *testing.T) {
	s, state := setupServer(t, "")
	comesIn := onAPC(t, s)
	h := githubapptest.New(t)
	h.Make("acme/shop")
	bobs, _ := comesIn("Bob")
	carols, _ := comesIn("Carol")
	bob := browser{}
	bob.comesBack(t, s, bob.makes(t, s, h, bobs, "acme"))
	id := appsNow(t, state)[0].ID
	at := "/api/v1/git-providers/?id=" + url.QueryEscape(id)
	change := func(may string) string { return `{"id":"` + id + `","workflows":` + may + `}` }
	for who, c := range map[string]struct {
		token string
		mine  bool
	}{"Bob": {bobs, true}, "Carol": {carols, false}, "the first person": {firstToken, true}} {
		var said struct{ Apps []runtime.AppSeen }
		answer(t, s, c.token, "GET", "/api/v1/git-apps", "", 200, &said)
		if len(said.Apps) != 1 || said.Apps[0].Person != "Bob" || said.Apps[0].Mine != c.mine {
			t.Errorf("%s sees %+v", who, said.Apps)
		}
	}
	for method, body := range map[string]string{"PATCH": change("true"), "DELETE": ""} {
		path := map[string]string{"PATCH": "/api/v1/git-apps", "DELETE": at}[method]
		if rec := answer(t, s, carols, method, path, body, 403, nil); !strings.Contains(rec.Body.String(), "Only Bob, who connected it") {
			t.Errorf("Carol hears %s", rec.Body)
		}
	}
	if apps := appsNow(t, state); len(apps) != 1 || apps[0].Workflows {
		t.Fatalf("Carol has changed something: %+v", apps)
	}
	answer(t, s, bobs, "PATCH", "/api/v1/git-apps", change("true"), 200, nil)
	answer(t, s, firstToken, "PATCH", "/api/v1/git-apps", change("false"), 200, nil)
	answer(t, s, bobs, "DELETE", at, "", 200, nil)
	if len(appsNow(t, state)) != 0 {
		t.Error("Bob cannot take his own App out")
	}
}

// When somebody is taken out, the first person says what happens to what they connected: their own account goes with them, the
// App of an organization can stay and is the first person's then.
func TestWhatSomebodyConnectedWhenTheyAreTakenOut(t *testing.T) {
	for name, c := range map[string]struct {
		says        string // about the App of the organization
		stays, mine int
	}{
		"nothing said": {``, 1, 0}, "it stays": {`{"git":{"ORG":"keep"}}`, 1, 0}, "it goes": {`{"git":{"ORG":"away"}}`, 0, 0},
		"their own stays, too": {`{"git":{"OWN":"keep"}}`, 1, 1},
	} {
		t.Run(name, func(t *testing.T) {
			s, state := setupServer(t, "")
			comesIn := onAPC(t, s)
			h := githubapptest.New(t)
			h.Make("acme/shop")
			h.Make("ada/notes")
			bobs, id := comesIn("Bob")
			carols, _ := comesIn("Carol")
			bob, carol := browser{}, browser{}
			bob.comesBack(t, s, bob.makes(t, s, h, bobs, "acme"))
			bob.comesBack(t, s, bob.makes(t, s, h, bobs, ""))
			carol.comesBack(t, s, carol.makes(t, s, h, carols, ""))
			var org, own string
			var said struct{ Accounts []gitLeft }
			answer(t, s, carols, "GET", "/api/v1/people/"+id+"/git", "", 403, nil)
			answer(t, s, firstToken, "GET", "/api/v1/people/"+id+"/git", "", 200, &said)
			for _, one := range said.Accounts {
				if one.Organization {
					org = one.ID
				} else {
					own = one.ID
				}
				if one.Keep != one.Organization || !one.App || one.Settings == "" {
					t.Errorf("proposed is %+v", one)
				}
			}
			if len(said.Accounts) != 2 || org == "" || own == "" {
				t.Fatalf("Bob has connected %+v", said.Accounts)
			}
			answer(t, s, firstToken, "DELETE", "/api/v1/people/"+id, strings.NewReplacer("ORG", org, "OWN", own).Replace(c.says), 200, nil)
			stays, mine, all := 0, 0, 0
			for _, a := range appsNow(t, state) {
				all++
				switch a.ID {
				case org:
					stays++
				case own:
					mine++
				}
			}
			if stays != c.stays || mine != c.mine || all != c.stays+c.mine+1 {
				t.Errorf("of the organization stay %d, of his own %d, of all %d", stays, mine, all)
			}
			for _, one := range []string{org, own} {
				if whose := s.People.OwnerOf(people.GitAccount, one); whose != s.People.First() {
					t.Errorf("%s is still that of %s", one, whose)
				}
			}
		})
	}
}

func inAddress(t *testing.T, address, name string) string {
	t.Helper()
	u, err := url.Parse(address)
	if err != nil {
		t.Fatal(err)
	}
	return u.Query().Get(name)
}
