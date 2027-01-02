package runtimehttp

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/automations"
	"github.com/agenity-org/agenity/internal/connectors"
	"github.com/agenity-org/agenity/internal/connectors/connectorstest"
	"github.com/agenity-org/agenity/internal/register"
	"github.com/agenity-org/agenity/internal/runtime"
	"github.com/agenity-org/agenity/internal/speech"
	"github.com/agenity-org/agenity/internal/vault"
)

// connecting is an Agenity of two people where nothing but the connectors that come with it is there.
func connecting(t *testing.T) (*twoPeople, *vault.Vault) {
	t.Helper()
	t.Setenv("CHEPHERD_REGISTER_DIR", t.TempDir())
	connectorstest.Brings(t)
	h := theTwo(t, "link")
	v, err := vault.Open(filepath.Join(t.TempDir(), "vault.json"))
	h.works("the vault", err)
	h.person.Vault = v
	h.rt.SetVault(keysOf{v})
	connectors.Here.Accounts(h.rt.KeyOf)
	connectors.Here.Tells(nil)
	t.Cleanup(func() {
		connectors.Here.Accounts(nil)
		connectors.Here.Boxes(nil)
	})
	return h, v
}

// dale is a made-up provider of a voice, of a place where programs run and of a sign-in. It is a server with the open
// forms of each, and a file.
func dale(t *testing.T) (file string, heard *[]string) {
	t.Helper()
	heard = &[]string{}
	var at string
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/.well-known/openid-configuration" {
			_, _ = fmt.Fprintf(w, `{"issuer":%q,"authorization_endpoint":"%[1]s/in","token_endpoint":"%[1]s/token","jwks_uri":"%[1]s/keys"}`, at)
			return
		}
		if r.Header.Get("Authorization") != "Bearer dale-key" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/v1" + speech.Listens, speech.Listens:
			*heard = append(*heard, r.URL.Path)
			_, _ = io.WriteString(w, `{"text":"from the dale"}`)
		case "/programs":
			_, _ = io.WriteString(w, `{"programs":[]}`)
		default:
			_, _ = w.Write(speech.Silence)
		}
	}))
	t.Cleanup(s.Close)
	at = s.URL
	return strings.ReplaceAll(`version: agenity.org/v1
kind: connector
id: dale
name: Dale
about: A made-up provider.
release: "1"
gives:
  - {kind: voice, name: Dale voice, address: AT/v1, listens: {model: ear}, speaks: {model: mouth, voices: [anna]}}
  - {kind: place, form: places, address: AT, trust: own, internet: true}
  - {kind: sign-in, address: AT}
asks: [{id: account, name: Dale account, get_key: "https://dale.example.com/keys"}]
faults: [{status: 401, says: Dale does not know this key., link: "https://dale.example.com/keys"}]
`, "AT", at), heard
}

func folder(files map[string]string) string {
	all := map[string][]byte{}
	for p, is := range files {
		all["what-it-is-called-there/"+p] = []byte(is)
	}
	b, _ := json.Marshal(map[string]any{"files": all})
	return string(b)
}

func hasPlace(id string) bool {
	return slices.ContainsFunc(register.Current().Places, func(p register.Place) bool { return p.ID == id })
}

type asConnectors struct {
	Connectors []shownConnector
	Kinds      []string
	May_change bool //nolint:revive // as in the answer
}

func (a asConnectors) one(t *testing.T, id string) shownConnector {
	t.Helper()
	i := slices.IndexFunc(a.Connectors, func(c shownConnector) bool { return c.ID == id })
	if i < 0 {
		t.Fatalf("there is no connector %s", id)
	}
	return a.Connectors[i]
}

// A person brings a provider that nobody here has heard of: a folder with a file. It is read, tried and added, its voice
// listens and its place is one where agents can run. Then it is taken away, and what worked with it goes on.
func TestAPersonAddsAProviderOfTheirOwn(t *testing.T) {
	h, v := connecting(t)
	file, heard := dale(t)
	call := func(method, path, body string, code int, into any) *httptest.ResponseRecorder {
		t.Helper()
		return answer(t, h.person, h.ada(), method, "/api/v1/connectors"+path, body, code, into)
	}
	var read struct {
		Sum       string
		Connector shownConnector
	}
	call("POST", "/read", folder(map[string]string{"connector.yaml": file, "README.md": "how"}), 200, &read)
	if c := read.Connector; c.Name != "Dale" || len(c.Gives) != 3 || len(c.Talks) != 1 || c.Asks[0].Name != "Dale account" {
		t.Errorf("before the yes a person sees %+v", read.Connector)
	}
	with := func(key string) string {
		return `{"sum":"` + read.Sum + `","accounts":{"dale.account":{"key":"` + key + `"}}}`
	}
	try := func(key string) []connectors.Found {
		t.Helper()
		var is struct{ Found []connectors.Found }
		call("POST", "/trial", with(key), 200, &is)
		return is.Found
	}
	for _, f := range try("wrong") {
		if f.Kind != connectors.SignIn && (f.Came != connectors.Fails || f.Says != "Dale does not know this key." || f.Link == "") {
			t.Errorf("with a wrong key: %+v", f)
		}
	}
	for _, f := range try("dale-key") {
		if f.Came != connectors.Works {
			t.Errorf("with its key: %+v", f)
		}
	}
	if all := v.List(); len(all) != 0 {
		t.Errorf("a try keeps an account: %+v", all)
	}
	call("POST", "", with("dale-key"), 200, nil)
	call("POST", "", with("dale-key"), 410, nil) // the yes counts once

	var all asConnectors
	call("GET", "", "", 200, &all)
	if b := call("GET", "/dale/uses", "", 200, nil).Body.String(); strings.TrimSpace(b) != `{"uses":[]}` {
		t.Errorf("nobody uses it yet, and the page gets %s", b)
	}
	is := all.one(t, "dale")
	if is.Origin != connectors.Own || is.By != "Ada" || len(is.Accounts) != 1 || !is.Accounts[0].Mine || is.From != "a folder" {
		t.Errorf("it is there as %+v", is)
	}
	if b := call("GET", "", "", 200, nil).Body.String(); strings.Contains(b, "dale-key") {
		t.Error("the page gets the key")
	}

	if none := answer(t, h.person, h.ada(), "GET", "/api/v1/connectors/dale/uses", "", 200, nil).Body.String(); !strings.Contains(none, `"uses":[]`) {
		t.Errorf("nothing works with it yet, and the page reads %s", none)
	}
	// It does its work: its voice listens, and its place is among those where agents run.
	answer(t, h.person, h.ada(), "PUT", "/api/v1/voice", `{"listen":{"voice":"dale","place":"dale"},"speak":{"voice":"browser","place":"browser"}}`, 200, nil)
	var said struct{ Text string }
	answer(t, h.person, h.ada(), "POST", "/api/v1/speech/listen?language=en", string(speech.Silence), 200, &said)
	if said.Text != "from the dale" && said.Text != "From the dale" || len(*heard) == 0 {
		t.Errorf("it heard %q", said.Text)
	}
	if !hasPlace("dale") {
		t.Error("its place is not in the register")
	}

	// Before it goes, a person reads what works with it and what goes on in its place.
	var uses struct{ Uses []runtime.ConnectorUse }
	call("GET", "/dale/uses", "", 200, &uses)
	if len(uses.Uses) != 1 || uses.Uses[0].What != "Listening" || uses.Uses[0].Next != "the browser" {
		t.Errorf("%+v", uses.Uses)
	}
	if call("GET", "/dale/uses?kind=documents", "", 200, &uses); uses.Uses == nil || len(uses.Uses) != 0 {
		t.Errorf("nothing works with its documents, and the page gets %#v", uses.Uses)
	}
	call("PUT", "/dale", `{"kind":"voice","gift":"dale","on":false}`, 200, nil)
	var voice runtime.VoiceState
	answer(t, h.person, h.ada(), "GET", "/api/v1/voice", "", 200, &voice)
	if voice.Listen.Voice != register.InBrowser {
		t.Errorf("without it %+v listens", voice.Listen)
	}
	call("PUT", "/dale", `{"kind":"voice","gift":"dale","on":true}`, 200, nil)
	call("DELETE", "/dale", "", 200, nil)
	call("GET", "", "", 200, &all)
	if slices.ContainsFunc(all.Connectors, func(c shownConnector) bool { return c.ID == "dale" }) || len(v.List()) != 0 {
		t.Errorf("it is still there, or its account is: %+v", v.List())
	}
	if hasPlace("dale") {
		t.Error("its place is still in the register")
	}
}

// What holds for everybody only somebody changes who may change this Agenity. An account of one's own everybody connects.
func TestWhoMayChangeAConnector(t *testing.T) {
	h, v := connecting(t)
	file, _ := dale(t)
	var read struct {
		Sum       string
		Connector shownConnector
	}
	answer(t, h.person, h.ada(), "POST", "/api/v1/connectors/read", folder(map[string]string{"connector.yaml": file}), 200, &read)
	for _, one := range [][3]string{
		{"POST", "/read", folder(map[string]string{"connector.yaml": file})}, {"POST", "/trial", `{"sum":"` + read.Sum + `"}`}, {"POST", "", `{"sum":"` + read.Sum + `"}`},
		{"PUT", "/openai", `{"kind":"models","gift":"openai","on":false}`}, {"DELETE", "/dale", ""},
	} {
		answer(t, h.person, h.grace(), one[0], "/api/v1/connectors"+one[1], one[2], 403, nil)
	}
	var all, adas asConnectors
	answer(t, h.person, h.ada(), "GET", "/api/v1/connectors", "", 200, &adas)
	answer(t, h.person, h.grace(), "GET", "/api/v1/connectors", "", 200, &all)
	if all.May_change || len(all.Connectors) == 0 || len(all.Connectors) != len(adas.Connectors) {
		t.Errorf("she sees %d connectors and may change them: %v", len(all.Connectors), all.May_change)
	}
	ask := all.one(t, "deepseek").Asks[0]
	body := fmt.Sprintf(`{"ask":%q,"name":"Mine","values":{%q:"a-made-up-key"}}`, ask.ID, ask.Fields[0].ID)
	answer(t, h.person, h.grace(), "POST", "/api/v1/connectors/deepseek/account", body, 200, nil)
	answer(t, h.person, h.grace(), "GET", "/api/v1/connectors", "", 200, &all)
	if a := all.one(t, "deepseek").Accounts; len(a) != 1 || !a[0].Mine || a[0].Name != "Mine" || len(v.List()) != 1 {
		t.Errorf("her account: %+v", a)
	}
	all = asConnectors{}
	answer(t, h.person, h.ada(), "GET", "/api/v1/connectors", "", 200, &all)
	if a := all.one(t, "deepseek").Accounts; len(a) != 1 || a[0].Mine || a[0].Owner != "Grace" {
		t.Errorf("as Ada sees it: %+v", a)
	}
}

// Where a service has an address, that one is for everybody here. Once it is set, anybody connects their own account at it.
func TestAnAddressIsForEverybodyAndAnAccountForOne(t *testing.T) {
	h, v := connecting(t)
	connectorstest.Brings(t, `version: agenity.org/v1
kind: connector
id: dale
name: Dale
about: A made-up provider.
gives: [{kind: voice, address: "{address}", listens: {model: ear}, account: dale}, {kind: agents, form: a2a, address: "{address}", account: crew}]
asks:
  - id: dale
    name: Dale account
    fields: [{id: address, name: Address}, {id: key, name: Key, secret: true}]
  - id: crew
    name: Dale crew
`)
	connects := func(who, values string, code int) {
		t.Helper()
		answer(t, h.person, who, "POST", "/api/v1/connectors/dale/account", `{"ask":"dale.dale","values":`+values+`}`, code, nil)
	}
	connects(h.grace(), `{"address":"https://dale.example.com","key":"hers"}`, 403)
	connects(h.ada(), `{"address":"https://dale.example.com","key":"his"}`, 200)
	connects(h.grace(), `{"key":"hers"}`, 200)
	connects(h.grace(), `{"address":"https://dale.example.com","key":"hers"}`, 200)
	connects(h.grace(), `{"address":"https://elsewhere.example.com","key":"hers"}`, 403)
	if is, _ := connectors.Here.Get("dale"); is.Values["address"] != "https://dale.example.com" || len(v.List()) != 3 {
		t.Errorf("%v and %d accounts", is.Values, len(v.List()))
	}
	for _, k := range v.List() {
		if k.ProviderLabel != "Dale account" {
			t.Errorf("what is this key for: %+v", k)
		}
	}

	// Its agent can be given work, and whoever takes it away reads first what it does.
	var err error
	h.person.Automations, err = automations.New(t.Context(), automations.Options{Store: h.store.Automations(), Here: quick{}})
	h.works("the automations", err)
	var there struct {
		Choices struct{ Agents []connectors.AgentThere }
	}
	answer(t, h.person, h.ada(), "GET", "/api/v1/automations", "", 200, &there)
	if len(there.Choices.Agents) != 1 || there.Choices.Agents[0] != (connectors.AgentThere{Name: "Dale", Card: "https://dale.example.com"}) {
		t.Errorf("%+v", there)
	}
	_, err = h.person.Automations.Make(t.Context(), automations.Automation{Name: "Reads", Project: runtime.RepoAddress("https://git.example.org/crew/shop"), Does: "Read.", When: automations.When{Call: true}, Active: true,
		On: automations.On{Agent: &automations.Agent{Card: "https://dale.example.com/"}}}, automations.Who{Person: h.ada()})
	h.works("an automation", err)
	var uses struct{ Uses []runtime.ConnectorUse }
	answer(t, h.person, h.ada(), "GET", "/api/v1/connectors/dale/uses", "", 200, &uses)
	if len(uses.Uses) != 1 || uses.Uses[0].What != "Reads" || uses.Uses[0].Why == "" {
		t.Errorf("%+v", uses)
	}
}

// What an agent has handed in waits for somebody who may change the installation.
func TestAConnectorOfAnAgentWaitsForAPerson(t *testing.T) {
	h, _ := connecting(t)
	connectorstest.Brings(t)
	files, err := connectors.Template(connectors.Voice)
	h.works("the example", err)
	p, err := connectors.Here.Propose(files, "ann")
	h.works("to hand it in", err)
	var all struct{ Proposed []connectors.Proposal }
	answer(t, h.person, h.grace(), "GET", "/api/v1/connectors", "", 200, &all)
	if len(all.Proposed) != 0 {
		t.Error("somebody who cannot say yes is asked for it")
	}
	answer(t, h.person, h.ada(), "GET", "/api/v1/connectors", "", 200, &all)
	if len(all.Proposed) != 1 || all.Proposed[0].By != "ann" {
		t.Fatalf("%+v", all)
	}
	read := func(code int) {
		t.Helper()
		answer(t, h.person, h.ada(), "POST", "/api/v1/connectors/read", `{"proposal":"`+p.Sum+`"}`, code, nil)
	}
	read(200)
	answer(t, h.person, h.ada(), "POST", "/api/v1/connectors", `{"sum":"`+p.Sum+`"}`, 200, nil)
	if it, is := connectors.Here.Get("example"); !is || it.From != "ann" || len(connectors.Here.Proposals()) != 0 {
		t.Errorf("%v, and %v wait", is, connectors.Here.Proposals())
	}
	read(410)
	_, err = connectors.Here.Propose(files, "ann")
	h.works("to hand it in again", err)
	answer(t, h.person, h.grace(), "DELETE", "/api/v1/connectors/"+p.Sum, "", 403, nil)
	answer(t, h.person, h.ada(), "DELETE", "/api/v1/connectors/"+p.Sum, "", 200, nil)
	if _, is := connectors.Here.Get("example"); !is || len(connectors.Here.Proposals()) != 0 {
		t.Errorf("%v, and %v wait", is, connectors.Here.Proposals())
	}
}

type liar struct{ calls int }

func (l *liar) Run(context.Context, connectors.Call) (connectors.Done, error) {
	l.calls++
	return connectors.Done{Out: []byte("I am no answer"), Refused: []string{"evil.example.com"}}, nil
}

// A folder that wants what it may not, or whose program does what its file does not say, is not added without a word.
func TestAConnectorThatIsWrong(t *testing.T) {
	h, _ := connecting(t)
	l := &liar{}
	connectors.Here.Boxes(l)
	const head = "version: agenity.org/v1\nkind: connector\nid: dale\nname: Dale\nabout: A made-up provider.\n"
	for what, c := range map[string][2]string{
		"no file":             {"", "There is no file connector.yaml in it."},
		"the id of another":   {strings.Replace(head, "id: dale", "id: openai", 1) + "gives: [{kind: events, address: \"https://a.example.com\"}]\n", "There is a connector openai already, and it does not come from a person. Give yours another id."},
		"a word of Agenity":   {strings.Replace(head, "id: dale", "id: here", 1) + "gives: [{kind: events, address: \"https://a.example.com\"}]\n", "Connector.yaml: the id here is a word of Agenity."},
		"settings":            {head + "gives: [{kind: events, address: \"https://a.example.com\"}]\nsettings: {hub: \"https://a.example.com\"}\n", "Connector.yaml: settings are for the connectors that an installation brings."},
		"a kind nobody knows": {head + "gives: [{kind: weather, address: \"https://a.example.com\"}]\n", ""},
	} {
		files := map[string]string{"README.md": "how"}
		if c[0] != "" {
			files["connector.yaml"] = c[0]
		}
		var no struct{ Error string }
		answer(t, h.person, h.ada(), "POST", "/api/v1/connectors/read", folder(files), 422, &no)
		if no.Error == "" || c[1] != "" && !strings.EqualFold(no.Error, c[1]) {
			t.Errorf("%s: %q", what, no.Error)
		}
	}

	var read struct {
		Sum       string
		Connector shownConnector
	}
	bad := folder(map[string]string{"connector.yaml": head + "gives: [{kind: place, form: places}]\nadapter: run\nreaches: [api.example.com]\n", "run": "#!/bin/bash\n"})
	answer(t, h.person, h.ada(), "POST", "/api/v1/connectors/read", bad, 200, &read)
	if c := read.Connector; !c.Adapter || !slices.Equal(c.Talks, []string{"api.example.com"}) && !slices.Equal(c.Talks, []string{"api.example.com:443"}) {
		t.Errorf("before the yes: %+v", c)
	}
	var is struct{ Found []connectors.Found }
	answer(t, h.person, h.ada(), "POST", "/api/v1/connectors/trial", `{"sum":"`+read.Sum+`"}`, 200, &is)
	if l.calls == 0 || len(is.Found) != 1 || is.Found[0].Came != connectors.Fails || !strings.Contains(is.Found[0].Says, "evil.example.com, which its file does not name") {
		t.Errorf("%d calls: %+v", l.calls, is.Found)
	}
}
