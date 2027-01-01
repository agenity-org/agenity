package connectors

import (
	"cmp"
	"maps"
	"strings"
	"testing"
)

const aSignIn = `version: agenity.org/v1
kind: connector
id: dale-sign-in
name: Dale
about: A made-up sign-in.
gives:
  - kind: sign-in
    address: "https://{tenant}.dale.example/v2"
    client_id: "{client}"
    scopes: [groups]
    with: {prompt: login}
    people: {push: true, id: oid, page: "https://{tenant}.dale.example/users"}
asks:
  - id: dale-sign-in
    name: Dale
    fields:
      - {id: tenant, name: Tenant}
      - {id: client, name: Client ID}
      - {id: secret, name: Client secret, secret: true, optional: true}
      - {id: name, name: On the button, optional: true}
`

func TestASignInComesFromItsFile(t *testing.T) {
	c, err := Parse([]byte(aSignIn))
	if err != nil {
		t.Fatal(err)
	}
	it := Item{Connector: c}
	it.Values = map[string]string{"tenant": "of-somebody-else", "client": "theirs"}
	typed := map[string]string{"tenant": "ours", "client": " agenity "}
	is, err := it.SignsIn(typed)
	if err != nil {
		t.Fatal(err)
	}
	if is.Name != "Dale" || is.Address != "https://ours.dale.example/v2" || is.Client != "agenity" || len(is.Scopes) != 1 || !maps.Equal(is.With, map[string]string{"prompt": "login"}) {
		t.Errorf("%+v", is)
	}
	if p := it.PeopleOf(typed); !p.Push || p.ID != "oid" || p.Page != "https://ours.dale.example/users" {
		t.Errorf("people come by %+v", p)
	}
	if p := it.PeopleOf(nil); p.Page != "" {
		t.Errorf("without the tenant one is sent to %s", p.Page)
	}
	if typed["client"] != " agenity " {
		t.Error("what was typed has changed")
	}
	if is, err = it.SignsIn(map[string]string{"tenant": "ours", "client": "agenity", "name": "Our company"}); err != nil || is.Name != "Our company" {
		t.Errorf("%+v, %v", is, err)
	}
	for what, values := range map[string]map[string]string{
		"nothing typed, and the values of somebody else are there": nil,
		"no client":                   {"tenant": "ours"},
		"a field that there is not":   {"tenant": "ours", "client": "x", "issuer": "https://other.example"},
		"the secret":                  {"tenant": "ours", "client": "x", "secret": "x"},
		"a name of a person in front": {"tenant": "ada:pass@other.example/", "client": "x"},
		"a name that nobody sees":     {"tenant": "ours", "client": "x", "name": "Our\u202ecompany"},
		"a name without an end":       {"tenant": "ours", "client": "x", "name": strings.Repeat("x", 41)},
	} {
		if is, err := it.SignsIn(values); err == nil {
			t.Errorf("%s: %+v", what, is)
		}
	}
	if !it.OnlySignsIn("dale-sign-in") || it.OnlySignsIn("other") {
		t.Error("the account is for the sign-in and for nothing else")
	}
}

// The services whose address has a certain form. What people copy of it is what they have.
func TestWhatComesWithAgenityHasASignIn(t *testing.T) {
	alone(t)
	s, are := &Shelf{}, 0
	all := map[string]struct {
		values map[string]string
		want   string
	}{
		"any-openid-connect": {map[string]string{"name": "Our company", "address": "https://sign-in.example.com/", "client": "x"}, "https://sign-in.example.com/"},
		"keycloak-sign-in":   {map[string]string{"address": "https://sign-in.example.com/", "realm": "ours", "client": "x"}, "https://sign-in.example.com/realms/ours"},
		"microsoft-entra":    {map[string]string{"tenant": "1", "client": "x"}, "https://login.microsoftonline.com/1/v2.0"},
		"google-sign-in":     {map[string]string{"client": "x"}, "https://accounts.google.com"},
		"okta":               {map[string]string{"domain": "https://example.okta.com/", "client": "x"}, "https://example.okta.com"},
		"openova":            {map[string]string{"sign_in": "https://sign-in.example.com/realms/ours", "client": "x"}, "https://sign-in.example.com/realms/ours"},
	}
	for id, c := range all {
		it, there := s.Get(id)
		if !there {
			continue
		}
		are++
		if is, err := it.SignsIn(c.values); err != nil || is.Address != c.want || is.Client != "x" || is.Name == "" {
			t.Errorf("%s: %+v, %v", id, is, err)
		}
	}
	if are != len(all) && are != 0 { // none: scripts/without-providers.sh takes their folders away
		t.Errorf("%d of %d come with Agenity", are, len(all))
	}
}

func TestAWrongSignInIsNotRead(t *testing.T) {
	for what, c := range map[string][2]string{
		"a client from a secret":         {`client_id: "{client}"`, `client_id: "{secret}"`},
		"a client from no field":         {`client_id: "{client}"`, `client_id: "{other}"`},
		"a scope that is two":            {"scopes: [groups]", `scopes: ["groups offline"]`},
		"what the service reads":         {"with: {prompt: login}", `with: {"redirect uri": x}`},
		"no people at all":               {"", "people: {}"},
		"a form of people":               {"", "people: {form: ldap}"},
		"a push from an address":         {"", `people: {push: true, address: "https://dale.example"}`},
		"a list from nowhere":            {"", "people: {form: list}"},
		"a list at an unknown address":   {"", `people: {form: scim, address: "https://{other}"}`},
		"a list with an unknown account": {"", `people: {form: scim, address: "https://dale.example", account: other}`},
		"new ones in a plain list":       {"", `people: {form: list, address: "https://dale.example", adds: true}`},
		"an ID that one can change":      {"", "people: {push: true, id: email}"},
		"an ID that is none":             {"", `people: {push: true, id: "a b"}`},
		"a page without https":           {"", `people: {push: true, page: "http://dale.example"}`},
		"a page from a secret":           {"", `people: {push: true, page: "https://{secret}.example"}`},
		"a hint that hides something":    {"", `people: {push: true, hint: "a\u202eb"}`},
	} {
		people := `people: {push: true, id: oid, page: "https://{tenant}.dale.example/users"}`
		if !strings.Contains(aSignIn, people) || !strings.Contains(aSignIn, c[0]) {
			t.Fatalf("%s: that is not in the file", what)
		}
		if _, err := Parse([]byte(strings.Replace(aSignIn, cmp.Or(c[0], people), c[1], 1))); err == nil {
			t.Errorf("%s: it was read", what)
		}
	}
}
