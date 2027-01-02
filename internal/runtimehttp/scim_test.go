package runtimehttp

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/auth/signintest"
	"github.com/agenity-org/agenity/internal/rights"
	"github.com/agenity-org/agenity/internal/signin"
)

// sender is an Agenity with two people and their projects, and a service that sends its users. Ada, who was the first, is Grace there.
type sender struct {
	*twoPeople
	b       *byService
	address string
	key     string
}

func sends(t *testing.T, anybody bool) *sender {
	t.Helper()
	h := ownProjects(t, "link")
	h.keepsHistory()
	n := &sender{twoPeople: h, b: aServiceBeside(t, h.person, nil)}
	n.b.connects(anybody)
	n.newKey()
	return n
}

func (n *sender) newKey() {
	n.t.Helper()
	var is struct{ Address, Key string }
	n.b.browser().says("POST", "/push", "", 201, &is)
	if n.address, n.key = is.Address, is.Key; n.address != atHome+"/scim/v2" || len(n.key) < 50 {
		n.t.Fatalf("the service sends to %q with a key of %d letters", is.Address, len(is.Key))
	}
}

func scimCalls(t *testing.T, s *Server, method, path, body string, bearers ...string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(method, "/scim/v2"+path, strings.NewReader(body))
	for _, one := range bearers {
		r.Header.Add("Authorization", one)
	}
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, r)
	return rec
}

// says is a call of the service.
func (n *sender) says(method, path, body string, code int) (is map[string]any) {
	n.t.Helper()
	rec := scimCalls(n.t, n.person, method, path, body, "Bearer "+n.key)
	if rec.Code != code {
		n.t.Fatalf("%s %s: %d %s, want %d", method, path, rec.Code, rec.Body, code)
	}
	if code == 204 {
		if rec.Body.Len() > 0 {
			n.t.Errorf("%s %s says %s", method, path, rec.Body)
		}
		return nil
	}
	if kind := rec.Header().Get("Content-Type"); kind != "application/scim+json" {
		n.t.Errorf("%s %s answers as %q", method, path, kind)
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &is); err != nil {
		n.t.Fatalf("%s %s: %v", method, path, err)
	}
	return is
}

func aUser(id, name string) string {
	return fmt.Sprintf(`{"schemas":["urn:ietf:params:scim:schemas:core:2.0:User"],"externalId":%q,"userName":"%s@example.org","displayName":%q,"active":true,
		"emails":[{"primary":true,"type":"work","value":"%s@example.org"}],"roles":[{"value":"owner","primary":true}],"entitlements":["owner"],"groups":[{"value":"Owners"}]}`,
		id, strings.ToLower(name), name, strings.ToLower(name))
}

func (n *sender) sendsUser(id, name string) (here string) {
	n.t.Helper()
	here, _ = n.says("POST", "/Users", aUser(id, name), 201)["id"].(string)
	return here
}

func (n *sender) sendsGroup(name string, members ...string) (here string) {
	n.t.Helper()
	var all []string
	for _, one := range members {
		all = append(all, fmt.Sprintf(`{"value":%q}`, one))
	}
	here, _ = n.says("POST", "/Groups", fmt.Sprintf(`{"externalId":"there-%s","displayName":%q,"members":[%s]}`, name, name, strings.Join(all, ",")), 201)["id"].(string)
	return here
}

// sees is whether the project is among theirs.
func (n *sender) sees(token, project string) bool {
	n.t.Helper()
	_, is := n.projects(token)[project]
	return is
}

func patch(ops string) string {
	return `{"schemas":["urn:ietf:params:scim:api:messages:2.0:PatchOp"],"Operations":[` + ops + `]}`
}

// ids are the IDs of a list, and how many there are in all.
func (n *sender) ids(query string) (all []string, total int) {
	n.t.Helper()
	is := n.says("GET", query, "", 200)
	for _, one := range is["Resources"].([]any) {
		all = append(all, one.(map[string]any)["id"].(string))
	}
	return all, int(is["totalResults"].(float64))
}

// Nobody but the service sends users, and only with the key that it was given last.
func TestOnlyTheServiceSendsUsers(t *testing.T) {
	n := sends(t, true)
	every := [][3]string{{"GET", "/Users", ""}, {"POST", "/Users", aUser("u-eve", "Eve")}, {"GET", "/ServiceProviderConfig", ""}, {"GET", "/Schemas", ""}, {"GET", "/nothing", ""},
		{"POST", "/Groups", `{"displayName":"Owners"}`}, {"DELETE", "/Users/" + n.graceID, ""}}
	refused := func(what string, bearers ...string) {
		t.Helper()
		for _, one := range every {
			rec := scimCalls(t, n.person, one[0], one[1], one[2], bearers...)

			if rec.Code != 401 || rec.Header().Get("WWW-Authenticate") == "" || !strings.Contains(rec.Body.String(), `"status":"401"`) {
				t.Errorf("%s: %s %s: %d %s", what, one[0], one[1], rec.Code, rec.Body)
			}
		}
	}
	old := n.key
	refused("no key")
	refused("an empty one", "Bearer ")
	refused("a wrong one", "Bearer "+old+"x")
	refused("the sign-in of the first person", "Bearer "+firstToken)
	refused("another way", "Basic "+old)
	refused("two of them", "Bearer "+old, "Bearer "+old)
	n.b.browser().asks(n.grace(), "POST", signInAt+"/push", "{}", 403, nil)
	n.b.browser().asks(n.grace(), "DELETE", signInAt+"/push", "", 403, nil)
	if rec := answer(t, n.person, old, "GET", "/api/v1/people", "", 401, nil); rec.Code != 401 {
		t.Error("the key of the service opens something else")
	}

	n.newKey()
	refused("the one of before", "Bearer "+old)
	n.says("GET", "/Users", "", 200)
	n.b.browser().says("DELETE", "/push", "", 200, nil)
	refused("one that is taken away", "Bearer "+n.key)
	n.newKey()
	n.b.browser().says("DELETE", "", "", 200, nil)
	refused("one of a service that is taken away", "Bearer "+n.key)
	n.b.browser().asks(firstToken, "POST", signInAt+"/push", "{}", 409, nil)
	if all := n.person.People.List(); len(all) != 2 {
		t.Errorf("somebody is here who was never sent: %+v", all)
	}
	all := strings.Join(n.recordsFor(n.ada(), ""), "\n")
	if strings.Contains(all, n.key) || strings.Contains(all, old) || !strings.Contains(all, "has made a new key with which Dale sends its users") {
		t.Errorf("the records:\n%s", all)
	}
}

// From the first one that the service sends, of those who are new only whom it sends comes in. Its key is taken away: that opens the door to
// nobody, and the answer and the page say who comes in from then on.
func TestTakingTheKeyAwayOpensNothing(t *testing.T) {
	n := sends(t, true)
	n.sendsUser("u-eve", "Eve")
	for _, one := range []string{"sam", "eve"} {
		n.b.there.Has(signintest.User{ID: "u-" + one, Name: one, Mail: one + "@example.org"})
	}
	if signed, _, _ := n.b.browser().signsIn("u-sam"); signed != signin.Unknown {
		t.Fatalf("whom it has not sent: %s", signed)
	}
	w := n.b.browser()
	var is struct{ Anybody *bool }
	w.says("DELETE", "/push", "", 200, &is)
	if is.Anybody == nil || *is.Anybody || w.about(firstToken).Anybody {
		t.Errorf("who comes in now: %v, %v", is.Anybody, w.about(firstToken).Anybody)
	}
	if signed, _, _ := n.b.browser().signsIn("u-sam"); signed != signin.Unknown {
		t.Errorf("the key is taken away, and whom nobody has sent or added hears %s", signed)
	}
	if signed, _, _ := n.b.browser().signsIn("u-eve"); signed != signin.Came {
		t.Errorf("whom it had sent hears %s", signed)
	}
	w.says("PUT", "", `"anybody":true,`, 200, nil)
	if signed, _, _ := n.b.browser().signsIn("u-sam"); signed != signin.Came {
		t.Errorf("the door is opened, and he hears %s", signed)
	}
}

// Where nobody is asked who they are, and where a gate is in front, nobody sends anybody.
func TestNobodySendsUsersWithoutAService(t *testing.T) {
	alone := withAService(t)
	if rec := scimCalls(t, alone.s, "GET", "/Users", "", "Bearer "); rec.Code != 401 {
		t.Errorf("nothing is connected: %d", rec.Code)
	}
	alone.connects(true)
	if rec := scimCalls(t, alone.s, "GET", "/Users", "", "Bearer "); rec.Code != 401 {
		t.Errorf("there is no key: %d", rec.Code)
	}
	gate, _, _ := bareServer(t)
	_, comes := atACompany(t, gate, "")
	token := comes("ada")
	page := answer(t, gate, "", "GET", "/nothing-of-this", "", 0, nil)
	if rec := scimCalls(t, gate, "GET", "/Users", "", "Bearer "+token); rec.Code != page.Code || rec.Body.String() != page.Body.String() {
		t.Errorf("behind a gate: %d %s", rec.Code, rec.Body)
	}
	answer(t, gate, token, "POST", signInAt+"/push", "{}", 409, nil)
}

// A group has a role before anybody of it has signed in. Then somebody of it signs in, and has what the group has.
func TestAUserHasTheRoleOfTheirGroupWhenTheyComeIn(t *testing.T) {
	n := sends(t, true)
	eve := n.sendsUser("u-eve", "Eve")
	group := n.sendsGroup("Bakers", eve, "p-nobody", n.graceID)
	n.give(n.ada(), map[string]any{"kind": "group", "who": group, "role": "orders", "scope": "project", "project": "shop"}, 200)
	if in := n.says("GET", "/Groups/"+group, "", 200)["members"].([]any); len(in) != 1 || in[0].(map[string]any)["value"] != eve {
		t.Errorf("whom it has not sent is in its group: %v", in)
	}
	if got := n.person.People.IsHere(eve); got {
		t.Error("she is here before she has signed in")
	}

	n.b.there.Has(signintest.User{ID: "u-eve", Name: "Eve", Mail: "eve@example.org"})
	n.b.there.Has(signintest.User{ID: "u-sam", Name: "Sam", Mail: "sam@example.org"})
	signed, token, id := n.b.browser().signsIn("u-eve")
	if signed != signin.Came || id != eve {
		t.Fatalf("%s as %s, want %s", signed, id, eve)
	}
	if got := n.projects(token); len(got) != 1 || !n.sees(token, "shop") {
		t.Errorf("she has %v", got)
	}
	// From the first one that it has sent on, only whom it sends comes in of those who are new, whatever was said before.
	if signed, _, _ := n.b.browser().signsIn("u-sam"); signed != signin.Unknown {
		t.Errorf("somebody whom it has not sent: %s", signed)
	}
	n.sendsUser("u-sam", "Sam")
	if signed, _, _ := n.b.browser().signsIn("u-sam"); signed != signin.Came {
		t.Errorf("somebody whom it has sent: %s", signed)
	}

	// Out of the group is out of the project.
	n.says("PATCH", "/Groups/"+group, patch(`{"op":"Remove","path":"members[value eq \"`+eve+`\"]"}`), 204)
	if got := n.projects(token); len(got) != 0 {
		t.Errorf("she still has %v", got)
	}
	n.says("PATCH", "/Groups/"+group, patch(`{"op":"Add","path":"members","value":[{"value":"`+eve+`"}]}`), 204)
	if got := n.projects(token); !n.sees(token, "shop") {
		t.Errorf("she has %v", got)
	}
	n.says("DELETE", "/Groups/"+group, "", 204)
	n.says("GET", "/Groups/"+group, "", 404)
	if got := n.projects(token); len(got) != 0 {
		t.Errorf("the group is gone, and she has %v", got)
	}
	all := strings.Join(n.recordsFor(n.ada(), "?kind=people"), "\n")
	for _, line := range []string{"Dale has sent Eve, who can sign in here from now on", "Dale has sent the group Bakers, and has put Eve into the group Bakers",
		"Dale has taken Eve out of the group Bakers", "Dale has removed the group Bakers"} {
		if !strings.Contains(all, line) {
			t.Errorf("the records do not say %q:\n%s", line, all)
		}
	}
	if strings.Contains(strings.ReplaceAll(all, "I (Grace (grace@example.org))", ""), "example.org") {
		t.Errorf("an address stands in the records:\n%s", all)
	}
}

// What the service says of somebody never makes them more here, and never touches whose Agenity it is.
func TestTheServiceMakesNobodyAnOwner(t *testing.T) {
	n := sends(t, true)
	first := n.sendsUser("u-grace", "Grace") // who set it up
	if first != n.person.People.First() {
		t.Errorf("the first person is %s, and another one was sent", n.person.People.First())
	}
	eve := n.sendsUser("u-eve", "Eve")
	n.sendsGroup("Owner", eve, first)
	n.sendsGroup("Owners", eve)
	n.b.there.Has(signintest.User{ID: "u-eve", Name: "Eve", Mail: "eve@example.org", Groups: []string{"Owner"}})
	_, token, _ := n.b.browser().signsIn("u-eve")
	var given whatIsGiven
	answer(t, n.person, token, "GET", accessAt, "", 200, &given)
	if len(given.Can) != 0 || len(n.projects(token)) != 0 {
		t.Errorf("she can %v in %v", given.Can, n.projects(token))
	}
	for _, body := range []string{`{"op":"replace","path":"active","value":false}`, `{"op":"replace","path":"userName","value":"someone"},{"op":"replace","path":"externalId","value":"u-eve-2"}`} {
		n.says("PATCH", "/Users/"+first, patch(body), 200)
	}
	n.says("DELETE", "/Users/"+first, "", 204)
	if n.person.People.First() != first || !n.person.People.IsHere(first) {
		t.Error("the service has taken out whose Agenity it is")
	}
	answer(t, n.person, firstToken, "GET", "/api/v1/people", "", 200, nil)
	n.says("DELETE", "/Users/"+n.graceID, "", 404) // who came by a link is not its affair
	n.says("GET", "/Users/"+n.graceID, "", 404)
	n.says("PUT", "/Users/"+n.graceID, aUser("u-x", "X"), 404)
}

// Whoever is not active at the service is out at once: what they have open ends, and what they alone own has an owner.
func TestWhoeverIsNotActiveThereIsOutHere(t *testing.T) {
	n := sends(t, true)
	eve := n.sendsUser("u-eve", "Eve")
	n.b.there.Has(signintest.User{ID: "u-eve", Name: "Eve", Mail: "eve@example.org"})
	_, token, _ := n.b.browser().signsIn("u-eve")
	book := n.person.rt.Rights()
	n.works("her project", book.Let("oven", rights.Who{Person: eve, May: rights.Owns, By: rights.Nobody}))
	n.give(n.ada(), inShop(eve, "looks"), 200)
	n.starts(eve, "oven", "dan", map[string]any{"roles": []string{"tech-lead"}, "goal": "Bake rolls", "cwd": t.TempDir()})
	stream := n.streams(token)

	n.says("PATCH", "/Users/"+eve, patch(`{"op":"Replace","path":"active","value":"False"}`), 200)
	n.closes("her stream", stream)
	answer(t, n.person, token, "GET", "/api/v1/people", "", 401, nil)
	if signed, _, _ := n.b.browser().signsIn("u-eve"); signed != signin.Out {
		t.Errorf("she signs in again: %s", signed)
	}
	if got := n.projects(n.ada()); got["oven"] != "owns" {
		t.Errorf("nobody owns her project: %v", got)
	}
	if all := strings.Join(n.lines(n.ada()), "\n"); !strings.Contains(all, "Dale says that Eve is not active there any more. Nobody else owned oven") {
		t.Errorf("the first person hears %s", all)
	}
	n.sends(n.ada(), "POST", "/api/v1/people/"+eve+"/back", nil, 409, nil) // that is said there

	n.says("PATCH", "/Users/"+eve, patch(`{"op":"replace","value":{"active":true}}`), 200)
	_, token, _ = n.b.browser().signsIn("u-eve")
	if got := n.projects(token); got["shop"] != "looks" || got["oven"] != "owns" {
		t.Errorf("she is back with %v", got)
	}

	stream = n.streams(token)
	n.says("DELETE", "/Users/"+eve, "", 204)
	n.closes("her stream", stream)
	answer(t, n.person, token, "GET", "/api/v1/people", "", 401, nil)
	n.says("GET", "/Users/"+eve, "", 404)
	if got := n.projects(n.ada()); got["oven"] != "owns" {
		t.Errorf("nobody owns her project: %v", got)
	}
	if book.Set("shop", eve) != rights.None {
		t.Error("what she was given is still hers")
	}
	all := strings.Join(n.recordsFor(n.ada(), "?kind=people"), "\n")
	for _, line := range []string{"Dale says that Eve is not active there any more", "Dale has let Eve in again", "Dale has taken Eve out"} {
		if !strings.Contains(all, line) {
			t.Errorf("the records do not say %q:\n%s", line, all)
		}
	}
}

// Two who were two here and are one now: the service goes on with the ID that it knows.
func TestTheServiceKnowsSomebodyByAnOlderID(t *testing.T) {
	n := sends(t, true)
	sent := n.sendsUser("u-eve", "Eve")
	group := n.sendsGroup("Bakers", sent)
	n.b.there.Has(signintest.User{ID: "u-eve", Name: "Eve", Mail: "eve@example.org"})
	w := n.b.browser()
	if signed := w.back(w.goes(n.grace(), "/join", "{}"), "u-eve"); signed != signin.Joined {
		t.Fatal(signed)
	}
	in := func() []any { t.Helper(); return n.says("GET", "/Groups/"+group, "", 200)["members"].([]any) }
	if is := n.says("GET", "/Users/"+sent, "", 200); is["id"] != sent || is["userName"] != "eve@example.org" || len(in()) != 1 {
		t.Errorf("she is %v, and in the group %v", is, in())
	}
	n.says("PATCH", "/Groups/"+group, patch(`{"op":"remove","path":"members[value eq \"`+sent+`\"]"}`), 204)
	if len(in()) != 0 {
		t.Errorf("still in the group: %v", in())
	}
	n.says("PATCH", "/Groups/"+group, patch(`{"op":"add","path":"members","value":[{"value":"`+sent+`"}]}`), 204)
	n.says("PATCH", "/Groups/"+group, patch(`{"op":"remove","path":"members","value":[{"value":"`+sent+`"}]}`), 204)
	if len(in()) != 0 {
		t.Errorf("still in the group: %v", in())
	}
}

func TestTheServiceLooksForWhomItHasSent(t *testing.T) {
	n := sends(t, false)
	if all, total := n.ids("/Users"); len(all) != 0 || total != 0 {
		t.Errorf("it sees people whom it has not sent: %v", all)
	}
	n.group(n.ada(), "Here", n.graceID)
	eve, ben := n.sendsUser("u-eve", "Eve"), n.sendsUser("", "Ben")
	bakers := n.sendsGroup("Bakers", eve)
	filter := func(kind, f string) string { return "/" + kind + "?filter=" + url.QueryEscape(f) }
	for query, want := range map[string][]string{
		"/Users": {eve, ben},
		filter("Users", `userName eq "EVE@example.org"`):                                            {eve},
		filter("Users", `externalId eq "u-eve"`):                                                    {eve},
		filter("Users", `externalId eq "u-nobody"`):                                                 nil,
		filter("Users", `emails.value eq "ben@example.org"`):                                        {ben},
		filter("Users", `id eq "`+ben+`"`):                                                          {ben},
		filter("Users", `urn:ietf:params:scim:schemas:core:2.0:User:userName eq "ben@example.org"`): {ben},
		"/Users?startIndex=2&count=5":                                                               {ben},
		"/Users?startIndex=9":                                                                       nil,
		"/Users?startIndex=-3&count=1":                                                              {eve},
		"/Users?count=0":                                                                            nil,
		"/Groups":                                                                                   {bakers},
		filter("Groups", `displayName eq "bakers"`):                                                 {bakers},
		filter("Groups", `displayName eq "Here"`):                                                   nil,
		filter("Groups", `externalId eq "there-Bakers"`) + "&excludedAttributes=members":            {bakers},
	} {
		if all, total := n.ids(query); !slices.Equal(all, want) || strings.Contains(query, "startIndex") && total != 2 || strings.HasSuffix(query, "count=0") && total != 2 {
			t.Errorf("%s: %v of %d, want %v", query, all, total, want)
		}
	}
	for what, one := range map[string]struct {
		method, path, body string
		code               int
		says               string
	}{
		"a filter of nobody":      {"GET", filter("Users", `password eq "x"`), "", 400, "invalidFilter"},
		"a filter that is none":   {"GET", filter("Users", `userName co "x"`), "", 400, "invalidFilter"},
		"the same name again":     {"POST", "/Users", aUser("u-other", "Eve"), 409, "uniqueness"},
		"the same ID again":       {"POST", "/Users", aUser("u-eve", "Evelyn"), 409, "uniqueness"},
		"the same group again":    {"POST", "/Groups", `{"displayName":"Bakers"}`, 409, "uniqueness"},
		"a user without a name":   {"POST", "/Users", `{"externalId":"u-1"}`, 400, "invalidValue"},
		"no JSON":                 {"POST", "/Users", `<user/>`, 400, "invalidSyntax"},
		"too much":                {"POST", "/Users", `{"userName":"` + strings.Repeat("x", 1<<20) + `"}`, 413, "too long"},
		"nobody":                  {"GET", "/Users/p-nobody", "", 404, ""},
		"a change of nobody":      {"PATCH", "/Users/p-nobody", patch(`{"op":"replace","path":"active","value":false}`), 404, ""},
		"a change that is none":   {"PATCH", "/Users/" + eve, patch(`{"op":"move","path":"active"}`), 400, "invalidSyntax"},
		"all of them go":          {"DELETE", "/Users", "", 405, ""},
		"a group from here":       {"DELETE", "/Groups/g-nothing", "", 404, ""},
		"what there is not":       {"POST", "/Bulk", "{}", 404, ""},
		"changes of its settings": {"POST", "/ServiceProviderConfig", "{}", 405, ""},
	} {
		if is := n.says(one.method, one.path, one.body, one.code); !strings.Contains(fmt.Sprint(is), one.says) || is["status"] != fmt.Sprint(one.code) {
			t.Errorf("%s: %v", what, is)
		}
	}
	if is := n.says("GET", "/Groups/"+bakers+"?excludedAttributes=members", "", 200); is["members"] != nil || is["externalId"] != "there-Bakers" {
		t.Errorf("a group without its members: %v", is)
	}

	// The whole user again is no news, and leaving out their ID takes it from nobody.
	n.person.rt.RecordsWritten()
	before := len(n.recordsFor(n.ada(), "?kind=people"))
	n.says("PUT", "/Users/"+eve, aUser("u-eve", "Eve"), 200)
	if after := len(n.recordsFor(n.ada(), "?kind=people")); after != before {
		t.Errorf("the same again makes %d records", after-before)
	}
	is := n.says("PUT", "/Users/"+eve, `{"userName":"eve@example.org","displayName":"Evelyn","name":{"givenName":"Eve"},"emails":[{"value":"eve@example.org"}]}`, 200)
	meta, _ := is["meta"].(map[string]any)
	if is["externalId"] != "u-eve" || is["displayName"] != "Evelyn" || is["active"] != true || meta["location"] != atHome+"/scim/v2/Users/"+eve || meta["resourceType"] != "User" {
		t.Errorf("she is %v", is)
	}

	config := n.says("GET", "/ServiceProviderConfig", "", 200)
	if config["patch"].(map[string]any)["supported"] != true || config["filter"].(map[string]any)["supported"] != true {
		t.Errorf("what it can: %v", config)
	}
	n.says("GET", "/ResourceTypes/User", "", 200)
	n.says("GET", "/Schemas/urn:ietf:params:scim:schemas:core:2.0:Group", "", 200)
	n.says("GET", "/Schemas/urn:nothing", "", 404)
}

// What the service says of somebody is changed there and not here, from the moment in which it has sent them.
func TestWhomTheServiceSendsIsNotRenamedHere(t *testing.T) {
	n := sends(t, true)
	eve, w := n.sendsUser("u-eve", "Eve"), n.b.browser()
	keeps := func() {
		t.Helper()
		for _, body := range []string{`{"name":"Another"}`, `{"mail":"another@example.org"}`, `{"name":"Another","mail":"another@example.org"}`} {
			if why := w.asks(firstToken, "PATCH", "/api/v1/people/"+eve, body, 409, nil).Body.String(); !strings.Contains(why, "come from the sign-in service") {
				t.Errorf("%s: %s", body, why)
			}
		}
		w.asks(firstToken, "POST", "/api/v1/people/links", `{"for":"`+eve+`"}`, 409, nil)
		var is struct {
			Service string
			People  []seenPerson
		}
		w.asks(firstToken, "GET", "/api/v1/people", "", 200, &is)
		at := slices.IndexFunc(is.People, func(p seenPerson) bool { return p.ID == eve })
		if at < 0 || is.People[at].Name != "Eve" || is.People[at].Mail != "eve@example.org" || !is.People[at].There || is.Service != "Dale" {
			t.Errorf("the page reads %+v", is)
		}
	}
	keeps()
	n.b.there.Has(signintest.User{ID: "u-eve", Name: "Eve", Mail: "eve@example.org"})
	if _, _, id := n.b.browser().signsIn("u-eve"); id != eve {
		t.Fatalf("they come in as %q, and were sent as %q", id, eve)
	}
	keeps()
}

// The page says how users come here: what the first person needs for it, and to others only what concerns them.
func TestThePageSaysHowUsersCome(t *testing.T) {
	n := sends(t, true)
	var is struct{ Come map[string]any }
	w := n.b.browser()
	w.asks(firstToken, "GET", signInAt+"/about", "", 200, &is)
	if is.Come["push"] != true || is.Come["sends"] != true || is.Come["since"] == nil || is.Come["brought"] != nil || is.Come["heard"] != nil || is.Come["at"] != n.address {
		t.Errorf("before it has sent anybody: %v", is.Come)
	}
	n.sendsUser("u-eve", "Eve")
	rec := w.asks(firstToken, "GET", signInAt+"/about", "", 200, &is)
	if is.Come["brought"] != true || is.Come["heard"] == nil || strings.Contains(rec.Body.String(), n.key) {
		t.Errorf("after the first one: %s", rec.Body)
	}
	is.Come = nil
	w.asks(n.grace(), "GET", signInAt+"/about", "", 200, &is)
	if is.Come["since"] != nil || is.Come["hint"] != nil || is.Come["at"] != nil {
		t.Errorf("somebody else reads %v", is.Come)
	}
}
