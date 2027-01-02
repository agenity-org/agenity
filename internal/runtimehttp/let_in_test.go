package runtimehttp

import (
	"crypto/ed25519"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/agenity-org/agenity/internal/auth/signintest"
	"github.com/agenity-org/agenity/internal/connectors"
	"github.com/agenity-org/agenity/internal/line"
	"github.com/agenity-org/agenity/internal/rights"
	"github.com/agenity-org/agenity/internal/runtime"
	"github.com/agenity-org/agenity/internal/signin"
	"github.com/agenity-org/agenity/internal/vault"
)

// saysNotLetIn is how a page shows that somebody starts nothing before they are let in.
func saysNotLetIn(body string) bool { return strings.Contains(body, rights.ErrNotLetIn.Error()) }

// Everybody of the service may come in here, and agents run beside Agenity, where each can read what Agenity can. Whoever comes in sees
// nothing and starts nothing before somebody here has let them in. Then they start an agent, and their terminal is open to them.
func TestWhoeverComesInStartsNothingBeforeTheyAreLetIn(t *testing.T) {
	b := withAService(t) // without containers, see bareServer
	b.connects(true)
	b.there.Has(signintest.User{ID: "u-sam", Name: "Sam", Mail: "sam@example.org"})
	token, id := b.comesNew("u-sam")
	for _, one := range [][2]string{
		{"/api/v1/teams", `{"name":"hers"}`},
		{"/api/v1/sessions", `{"name":"dan","agent":"sovereign-shell","team":"hers"}`},
		{"/api/v1/sessions", `{"name":"dan","agent":"sovereign-shell","team":"default"}`},
		{"/api/v1/sessions", `{"name":"dan","agent":"sovereign-shell"}`},
	} {
		if rec := answer(t, b.s, token, "POST", one[0], one[1], 403, nil); !saysNotLetIn(rec.Body.String()) {
			t.Errorf("%v: %s", one, rec.Body)
		}
	}
	if b.s.rt.Exists("hers") || b.s.rt.Rights().Known("hers") {
		t.Error("there is a project of theirs")
	}

	b.letsIn(id)
	answer(t, b.s, token, "POST", "/api/v1/teams", `{"name":"hers"}`, 201, nil)
	answer(t, b.s, token, "POST", "/api/v1/sessions", `{"name":"dan","agent":"sovereign-shell","team":"hers"}`, 201, nil)
	b.opens(token, "dan").obeys()
}

// comesNew signs somebody in who comes for the first time.
func (b *byService) comesNew(user string) (token, id string) {
	b.t.Helper()
	signed, token, id := b.browser().signsIn(user)
	if signed != signin.Came {
		b.t.Fatal(user, signed)
	}
	return token, id
}

// letsIn gives somebody the smallest role, by the first person. What it returns takes it away again.
func (b *byService) letsIn(id string) (takesBack func()) {
	b.t.Helper()
	return hasRole(b.t, b.s, id, string(rights.Looks))
}

// hasRole gives somebody a role for everything, by the first person. What it returns takes it away again.
func hasRole(t *testing.T, s *Server, id, role string) (takesBack func()) {
	t.Helper()
	book := s.rt.Rights()
	_, is, err := book.Gives(rights.Grant{Kind: rights.ToPerson, Who: id, Role: role, Scope: rights.ForAll}, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	return func() {
		t.Helper()
		if _, err := book.TakesBack(is.ID, "", nil); err != nil {
			t.Fatal(err)
		}
	}
}

// changesAll lets somebody change what counts for everybody here.
func changesAll(t *testing.T, s *Server, id string) (takesBack func()) {
	t.Helper()
	role, err := s.rt.Rights().MakeRole("Changes what counts for all", rights.ChangeInstallation, "")
	if err != nil {
		t.Fatal(err)
	}
	return hasRole(t, s, id, role.ID)
}

// hasAnotherPlace sets up a place for agents that is not the computer of Agenity.
func (b *byService) hasAnotherPlace() {
	b.t.Helper()
	host, err := line.NewHost(ed25519.NewKeyFromSeed(make([]byte, 32)))
	if err != nil {
		b.t.Fatal(err)
	}
	b.t.Cleanup(host.Close)
	b.s.rt.RunElsewhere(host, map[string]runtime.FarPlace{"kubernetes": {Place: &computers{}, Door: "ws://daemon.example/line", Brought: true}})
}

// anOpenTerminal is that of an agent that somebody has open, or why they have none.
type anOpenTerminal struct {
	b      *byService
	socket *websocket.Conn
	no     error
}

func (b *byService) opens(token, agent string) anOpenTerminal {
	b.t.Helper()
	if err := os.WriteFile(b.s.TokenAt, []byte(firstToken+"\n"), 0o600); err != nil { // as the daemon does it, see cmd/sign_in.go
		b.t.Fatal(err)
	}
	door := httptest.NewServer(b.s.Handler())
	b.t.Cleanup(door.Close)
	socket, resp, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(door.URL, "http")+"/api/v1/sessions/"+agent+"/attach?token="+token, nil)
	if err == nil {
		_ = resp.Body.Close()
		b.t.Cleanup(func() { _ = socket.Close() })
	}
	return anOpenTerminal{b, socket, err}
}

// obeys types into it, and wants to see what comes of that.
func (is anOpenTerminal) obeys() {
	is.b.t.Helper()
	if out := is.types("echo $((20+3))-here\n", "23-here", time.Minute); out != "" {
		is.b.t.Errorf("they type and nothing comes of it: %s", out)
	}
}

// obeysNot types into it what would show the sign-in token of the first person, and wants that nothing comes of it.
func (is anOpenTerminal) obeysNot() {
	is.b.t.Helper()
	if is.types("echo $((40+4))-$(cat "+is.b.s.TokenAt+")\n", "44-"+firstToken, 5*time.Second) == "" {
		is.b.t.Error("somebody whom nobody has let in reads what Agenity can read")
	}
}

// types waits until the terminal shows something. What it returns is why that has not come.
func (is anOpenTerminal) types(keys, shows string, within time.Duration) string {
	if is.no != nil {
		return fmt.Sprintf("they see no terminal: %v", is.no)
	}
	if err := is.socket.WriteMessage(websocket.BinaryMessage, []byte(keys)); err != nil {
		return err.Error()
	}
	_ = is.socket.SetReadDeadline(time.Now().Add(within))
	var all strings.Builder
	for !strings.Contains(all.String(), shows) {
		_, part, err := is.socket.ReadMessage()
		if err != nil {
			return fmt.Sprintf("it has not come: %v\n%s", err, all.String())
		}
		all.Write(part)
	}
	return ""
}

// touches are the aims of a call as the server reads them, see inWhich.
func (h *apartment) touches(route, person string, c sentCall) (all []aim) {
	h.t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc(route, func(_ http.ResponseWriter, r *http.Request) { all = inWhich[route](&aCall{Request: r, s: h.person}) })
	r := httptest.NewRequest(c.method, c.path, strings.NewReader(c.body))
	mux.ServeHTTP(httptest.NewRecorder(), r.WithContext(h.person.inNameOf(r.Context(), person)))
	return all
}

// startsSomething says whether what a call does there runs, now or later: it begins a project, or gives work in one.
func startsSomething(one aim) bool {
	return one.what == begins || one.what != here && one.needs.Has(rights.OrderWork)
}

// namesNothing says whether a call would find nothing by its name too if its person were let in.
func (h *apartment) namesNothing(all []aim, person string, stranger *bool) bool {
	*stranger = false
	defer func() { *stranger = true }()
	return slices.ContainsFunc(all, func(one aim) bool {
		why := h.person.may(h.person.inNameOf(h.t.Context(), person), one)
		return why != nil && why.status == http.StatusNotFound
	})
}

// runsNow are the agents that run, with the run of each: one that was started again has another one.
func (h *apartment) runsNow() (all []string) {
	for _, one := range h.rt.List() {
		if !one.Exited && one.Name != runtime.Itself {
			all = append(all, one.Name+" "+one.ID)
		}
	}
	slices.Sort(all)
	return all
}

// changesSomething says whether a call does more there than read.
func changesSomething(one aim) bool {
	return one.what == begins || one.what != eachOwn && one.needs&^rights.Reading != 0
}

// What a stranger may write is a list, and everything else is refused before its route sees it: the voice with which Agenity hears everybody,
// a key, an account, a phone. So this sends nothing that makes sense, and the answer is the sentence all the same.
func TestAStrangerWritesOnlyWhatStandsInTheList(t *testing.T) {
	b := withAService(t)
	b.connects(true)
	_, id := b.comesNew("u-ada")
	asks := func(to *routes, c sentCall) *httptest.ResponseRecorder { // not by her session: to sign out is one of the calls
		w, r := httptest.NewRecorder(), httptest.NewRequest(c.method, c.path, strings.NewReader(c.body))
		to.ServeMux.ServeHTTP(w, r.WithContext(b.s.inNameOf(r.Context(), id)))
		return w
	}
	called, listed := 0, map[string]bool{}
	for what, to := range map[string]*routes{"page": b.s.routes(), "phone": b.s.whatAPhoneAsks()} {
		for _, route := range to.all {
			if whoMay[route] == anybody || whoMay[route] == theFirst || route == "/" {
				continue
			}
			method, path, named := strings.Cut(route, " ")
			methods := []string{method}
			if !named {
				methods, path = []string{"POST", "PUT", "PATCH"}, route
			}
			path = strings.NewReplacer("{$}", "", "{name}", "x", "{id}", "x", "{what}", "x", "{run}", "x", "{place}", "x", "{number}", "1", "{who}", "x", "{mail}", "x").Replace(path)
			for _, method := range methods {
				if method == "GET" || method == "DELETE" {
					continue
				}
				c := sentCall{method, path, `{}`}
				w := asks(to, c)
				called++
				if refused := w.Code == 403 && saysNotLetIn(w.Body.String()); refused == strangersMay[route] {
					t.Errorf("%s (%s): %d %.200s", c, what, w.Code, w.Body)
				}
				listed[route] = strangersMay[route]
			}
		}
	}
	if called < 130 {
		t.Errorf("only %d calls", called)
	}
	for route := range strangersMay {
		if !listed[route] {
			t.Errorf("there is no %s", route)
		}
	}
	b.letsIn(id)
	if w := asks(b.s.routes(), sentCall{"PUT", "/api/v1/voice", `{}`}); saysNotLetIn(w.Body.String()) {
		t.Errorf("she is let in, and may not: %s", w.Body)
	}
}

// This walks over all routes, those of a phone too. Grace has a project with an agent in it, and a role with all that one can give, and nobody
// here has let her in any more. Each call that begins a project or gives work is refused with the same sentence, whatever it is: an agent, a
// shell, a message, a round of checks, an automation. So is each that changes something: a text, a rule, a right, a user, a connector. And no
// other call starts anything either.
func TestAStrangerOnlyReadsOnAnyRoute(t *testing.T) {
	h := livesApart(t, "link")
	h.graces.round, h.person.Rounds = "r1", theirRounds{someRounds{t.TempDir()}, h.graces.repo} // one of hers
	book, stranger := h.rt.Rights(), true
	everything, err := book.MakeRole("Everything", rights.Givable, "")
	h.works("a role", err)
	code, _, err := h.person.People.Invite("", "")
	h.works("a link", err)
	var mallory struct{ ID string }
	answer(t, h.person, "", "POST", "/api/v1/people/come-in", `{"code":"`+code+`","name":"Mallory"}`, 201, &mallory)
	is := rights.Grant{Kind: rights.ToPerson, Who: mallory.ID, Role: everything.ID, Scope: rights.ForAll}
	_, hers, err := book.Gives(is, "", nil) // none of the projects that are here: not all are the first person's
	h.works("a right", err)
	is.Who, is.By = h.graceID, mallory.ID
	_, _, err = book.Gives(is, "", nil)
	h.works("a right of somebody else", err)
	_, err = book.TakesBack(hers.ID, "", nil)
	h.works("to take it back", err)
	book.Strangers(func(person string) bool { return stranger && (person == h.graceID || person == mallory.ID) })
	var others []func() string
	before, grace, n := h.runsNow(), h.grace(), 0
	for _, phone := range []bool{false, true} {
		all := h.person.routes().all
		if phone {
			all = h.phone.all
		}
		for _, route := range all {
			if whoMay[route] == anybody || inWhich[route] == nil {
				continue
			}
			for _, c := range h.graces.calls(t, route) {
				aims := h.touches(route, h.graceID, c)
				if !slices.ContainsFunc(aims, changesSomething) {
					others = append(others, func() string {
						code, body := h.asks(grace, h.graceID, phone, c)
						return fmt.Sprintf("%s (phone: %v): %d %.200s", c, phone, code, body)
					})
					continue
				}
				code, body := h.asks(grace, h.graceID, phone, c)
				if code == 404 && h.namesNothing(aims, h.graceID, &stranger) {
					continue
				}
				n++
				if code != 403 || slices.ContainsFunc(aims, startsSomething) && !saysNotLetIn(body) {
					t.Errorf("%s (phone: %v): %d %.300s", c, phone, code, body)
				}
			}
		}
	}
	if n < 150 {
		t.Errorf("only %d calls change something", n)
	}
	if now := h.runsNow(); !slices.Equal(now, before) {
		t.Errorf("what runs has changed from %v to %v", before, now)
	}
	runs := map[string]bool{}
	for _, one := range before {
		runs[one] = true
	}
	for _, asks := range others {
		known := len(h.rt.AllProjects()) // one may get another name
		how := asks()
		for _, one := range h.runsNow() {
			if !runs[one] {
				t.Errorf("%s has started %s", how, one)
				runs[one] = true
			}
		}
		if now := h.rt.AllProjects(); len(now) > known {
			t.Errorf("%s has begun a project, there are %v", how, now)
		}
	}

	stranger = false // somebody has let her in
	if code, body := h.asks(grace, h.graceID, false, sentCall{"POST", "/api/v1/teams", `{"name":"orchard"}`}); code != 201 {
		t.Errorf("she is let in, and begins nothing: %d %s", code, body)
	}
}

// What counts as being let in, and what does not.
func TestWhatLetsSomebodyIn(t *testing.T) {
	n := sends(t, true)
	book := n.person.rt.Rights()
	book.Strangers(n.person.People.ByOpenDoor)
	makers := n.group(n.ada(), "Makers")
	for what, one := range map[string]struct {
		lets func(id string) // after they have come
		in   bool
	}{
		"nothing": {func(string) {}, false},
		"a role": {func(id string) {
			n.give(n.ada(), map[string]any{"kind": "person", "who": id, "role": "looks", "scope": "project", "project": "shop"}, 200)
		}, true},
		"a group without a role": {func(id string) {
			n.sends(n.ada(), "PATCH", accessAt+"/groups/"+makers, map[string]any{"in": []string{id}}, 200, nil)
		}, false},
	} {
		t.Run(what, func(t *testing.T) {
			user := "u-" + strings.ReplaceAll(what, " ", "-")
			n.sendsUser(user, "Sam "+what)
			n.b.there.Has(signintest.User{ID: user, Name: "Sam " + what, Mail: user + "@example.org"})
			signed, token, id := n.b.browser().signsIn(user)
			if signed != signin.Came {
				t.Fatal(signed)
			}
			one.lets(id)
			if got := !book.StartsNothing(id); got != one.in {
				t.Errorf("let in: %v, want %v", got, one.in)
			}
			var setup struct{ Waits string }
			answer(t, n.person, token, "GET", "/api/v1/setup", "", 200, &setup)
			if (setup.Waits == "") != one.in {
				t.Errorf("their first steps say %q", setup.Waits)
			}
			code := map[bool]int{true: 201, false: 403}[one.in]
			answer(t, n.person, token, "POST", "/api/v1/teams", fmt.Sprintf(`{"name":%q}`, strings.ReplaceAll(what, " ", "-")), code, nil)
		})
	}
	// Who was added here, and who came by a link, is let in, whoever they sign in as.
	boss, err := n.person.People.Prepare("Boss", "boss@example.org")
	if err != nil {
		t.Fatal(err)
	}
	for what, id := range map[string]string{"added": boss.ID, "by a link": n.graceID, "the first person": ""} {
		if book.StartsNothing(id) {
			t.Errorf("%s is a stranger", what)
		}
	}
}

// The first person gives the group of the service in which everybody is a role for everything. So each of them works, also who comes later, and
// whoever is not in it only reads.
func TestARoleOfTheGroupOfEverybodyLetsEachOfThemWork(t *testing.T) {
	b := withAService(t)
	b.connects(true)
	for user, groups := range map[string][]string{"u-eve": {"everyone"}, "u-dan": {"everyone"}, "u-sam": nil} {
		b.there.Has(signintest.User{ID: user, Name: user, Mail: user + "@example.org", Groups: groups})
	}
	eve, _ := b.comesNew("u-eve") // so the group is known here
	b.refuses(eve, "/api/v1/teams", `{"name":"of-eve"}`)
	groups := b.s.rt.Rights().Groups()
	if len(groups) != 1 {
		t.Fatalf("there are %+v", groups)
	}
	answer(t, b.s, firstToken, "POST", accessAt+"/grants", fmt.Sprintf(`{"kind":"group","who":%q,"role":"looks","scope":"all"}`, groups[0].ID), 200, nil)
	answer(t, b.s, eve, "POST", "/api/v1/teams", `{"name":"of-eve"}`, 201, nil)
	dan, _ := b.comesNew("u-dan")
	answer(t, b.s, dan, "POST", "/api/v1/teams", `{"name":"of-dan"}`, 201, nil)
	sam, _ := b.comesNew("u-sam")
	b.refuses(sam, "/api/v1/teams", `{"name":"of-sam"}`)
}

// refuses wants that somebody hears that nobody has let them in yet.
func (b *byService) refuses(token, path, body string) {
	b.t.Helper()
	if rec := answer(b.t, b.s, token, "POST", path, body, 403, nil); !saysNotLetIn(rec.Body.String()) {
		b.t.Errorf("%s %s: %s", path, body, rec.Body)
	}
}

// Agents run on the computer of Agenity, and there is another place for them too. That changes nothing for somebody whom nobody has let in:
// they begin no project and start nothing, here or there. Whoever is let in starts an agent in each project in which they give work.
func TestAnotherPlaceForAgentsLetsNobodyIn(t *testing.T) {
	b := withAService(t)
	b.connects(true)
	b.hasAnotherPlace()
	token, id := b.comesNew("u-ada")
	b.refuses(token, "/api/v1/teams", `{"name":"hers"}`)
	for _, place := range []string{"here", "kubernetes"} {
		b.refuses(token, "/api/v1/sessions", fmt.Sprintf(`{"name":"dan","agent":"sovereign-shell","team":"hers","place":%q}`, place))
	}
	w := b.browser()
	if !w.about(firstToken).Beside || w.about(token).Beside {
		t.Errorf("the page says what everybody there means to the first person: %v, and to somebody else: %v", w.about(firstToken).Beside, w.about(token).Beside)
	}

	takesBack := b.letsIn(id)
	answer(t, b.s, token, "POST", "/api/v1/teams", `{"name":"hers"}`, 201, nil)
	gwen, gwenID := b.comesIn("Gwen")
	if err := b.s.rt.Rights().Let("hers", rights.Who{Person: gwenID, May: rights.Orders, By: id}); err != nil {
		t.Fatal(err)
	}
	rounds := func(walls bool) {
		t.Helper()
		if b.s.rt.SomeAreContained() != walls {
			t.Errorf("a round of checks beside Agenity needs walls: %v, want %v", !walls, walls)
		}
	}
	rounds(false)
	takesBack()
	rounds(true) // what they have pushed meanwhile is checked later too
	answer(t, b.s, gwen, "POST", "/api/v1/sessions", `{"name":"eve","agent":"sovereign-shell","team":"hers","place":"here"}`, 201, nil)
	b.opens(gwen, "eve").obeys()
	b.opens(token, "eve").obeysNot()
}

// Somebody of the service has a role, and an agent of theirs runs beside Agenity. When the role is taken away again it hears nothing more of
// them, also in a terminal that is open since before, whether there is another place for agents or not.
func TestWithTheRoleGoesTheWordToAnAgentThatRuns(t *testing.T) {
	for what, other := range map[string]bool{"no other place": false, "another place": true} {
		t.Run(what, func(t *testing.T) {
			b := withAService(t)
			b.connects(true)
			if other {
				b.hasAnotherPlace()
			}
			token, id := b.comesNew("u-ada")
			takesBack := b.letsIn(id)
			answer(t, b.s, token, "POST", "/api/v1/teams", `{"name":"hers"}`, 201, nil)
			answer(t, b.s, token, "POST", "/api/v1/sessions", `{"name":"dan","agent":"sovereign-shell","team":"hers","place":"here"}`, 201, nil)
			open := b.opens(token, "dan")
			open.obeys()
			takesBack()
			open.obeysNot()
			b.opens(token, "dan").obeysNot()
			b.refuses(token, "/api/v1/sessions/dan/restart", "")
			if _, runs := b.s.rt.Get("dan"); runs == nil || runs.Exited {
				t.Error("what it was doing has ended")
			}
			b.letsIn(id)
			b.opens(token, "dan").obeys()
		})
	}
}

// Sam of the service gives a group of it the right to order work in a project, while he has one there. He is taken out of the project, and
// somebody of the group comes for the first time after that: nobody who is let in has let them in, so the agent of the first person that
// runs there beside Agenity hears nothing of them.
func TestWhatSomebodyGaveWhoIsNotInAnyMoreLetsNobodyIn(t *testing.T) {
	b := withAService(t)
	b.connects(true)
	b.hasAnotherPlace()
	book := b.s.rt.Rights()
	answer(t, b.s, firstToken, "POST", "/api/v1/teams", `{"name":"shop"}`, 201, nil)
	answer(t, b.s, firstToken, "POST", "/api/v1/sessions", `{"name":"kim","agent":"sovereign-shell","team":"shop","place":"here"}`, 201, nil)
	b.there.Has(signintest.User{ID: "u-sam", Name: "Sam", Mail: "sam@example.org"})
	b.there.Has(signintest.User{ID: "u-eve", Name: "Eve", Mail: "eve@example.org", Groups: []string{"makers"}})
	_, sam := b.comesNew("u-sam")
	b.comesNew("u-eve") // so the group is known here
	gives := func(is rights.Grant) {
		t.Helper()
		is.Scope, is.Project = rights.ForProject, "shop"
		if _, _, err := book.Gives(is, "", []string{"shop"}); err != nil {
			t.Fatal(err)
		}
	}
	gives(rights.Grant{Kind: rights.ToPerson, Who: sam, Role: string(rights.Owns)})
	gives(rights.Grant{Kind: rights.ToGroup, Who: book.Groups()[0].ID, Role: string(rights.Orders), By: sam})
	if err := book.LetGo("shop", sam, "", ""); err != nil {
		t.Fatal(err)
	}
	token, id := b.comesNew("u-ada")
	b.opens(token, "kim").obeysNot()
	b.refuses(token, "/api/v1/sessions/kim/restart", "")
	b.letsIn(id)
	b.opens(token, "kim").obeys()
}

// A place where computers are rented has one key for everybody, the newest. One that somebody stored who is not let in any more is not it.
func TestTheKeyForEverybodyIsNoneOfAStranger(t *testing.T) {
	b := withAService(t)
	b.connects(true)
	if b.s.Vault == nil {
		v, err := vault.Open(filepath.Join(t.TempDir(), "vault.json"))
		if err != nil {
			t.Fatal(err)
		}
		b.s.Vault = v
	}
	b.s.rt.SetVault(keysOf{b.s.Vault})
	now := func(want string) {
		t.Helper()
		if is := b.s.rt.KeyOf("mill-api", connectors.InHand()); is != want {
			t.Errorf("the key for everybody is %q, want %q", is, want)
		}
	}
	answer(t, b.s, firstToken, "POST", "/api/v1/vault", `{"provider":"mill-api","label":"ours","value":"of-the-first"}`, 200, nil)
	now("of-the-first")
	token, id := b.comesNew("u-ada")
	takesBack := b.letsIn(id)
	answer(t, b.s, token, "POST", "/api/v1/vault", `{"provider":"mill-api","label":"hers","value":"of-ada"}`, 200, nil)
	now("of-ada")
	takesBack()
	now("of-the-first")
}
