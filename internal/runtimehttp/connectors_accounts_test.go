package runtimehttp

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/connectors"
	"github.com/agenity-org/agenity/internal/speech"
)

// Where an account goes that somebody has connected for a connector, and what the page says about that.

const aConnector = "version: agenity.org/v1\nkind: connector\nabout: A made-up provider.\n"

type whatIsRead struct {
	Sum       string
	Connector shownConnector
	More      []string
	Gone      []string
}

// readsConnector is what a person sees before the yes. Without a sum it was refused, and why is the reason.
func readsConnector(t *testing.T, h *twoPeople, who, file string) (is whatIsRead, why string) {
	t.Helper()
	w := answer(t, h.person, who, "POST", "/api/v1/connectors/read", folder(map[string]string{"connector.yaml": file}), 0, nil)
	if w.Code != http.StatusOK {
		return is, w.Body.String()
	}
	if err := json.Unmarshal(w.Body.Bytes(), &is); err != nil {
		t.Fatal(err)
	}
	return is, ""
}

// addsConnector reads it and says yes, with these accounts as JSON, "" for none.
func addsConnector(t *testing.T, h *twoPeople, who, file, accounts string) {
	t.Helper()
	is, why := readsConnector(t, h, who, file)
	if why != "" {
		t.Fatal(why)
	}
	if accounts == "" {
		accounts = "{}"
	}
	if w := answer(t, h.person, who, "POST", "/api/v1/connectors", `{"sum":"`+is.Sum+`","accounts":`+accounts+`}`, 0, nil); w.Code != http.StatusOK {
		t.Fatalf("the yes: %d %s", w.Code, w.Body)
	}
}

// The limits of a plan are asked with the account too, so the page names that host before the yes and as news.
func TestThePageNamesTheAddressOfAPlan(t *testing.T) {
	h, _ := connecting(t)
	file := func(plan string) string {
		return aConnector + "id: dale\nname: Dale\ngives: [{kind: models, form: openai-chat, address: \"https://api.dale.example/v1\", models: [{id: large}]" + plan + "}]\nasks: [{id: account, name: Dale account}]\n"
	}
	with := file(`, plan: {ask: "https://limits.dale.example/full", form: counts}`)
	if is, why := readsConnector(t, h, h.ada(), with); !slices.Contains(is.Connector.Talks, "limits.dale.example") {
		t.Errorf("before the yes the page names %v %s", is.Connector.Talks, why)
	}
	addsConnector(t, h, h.ada(), file(""), "")
	if is, _ := readsConnector(t, h, h.ada(), with); !strings.Contains(strings.Join(is.More, "\n"), "limits.dale.example") {
		t.Errorf("the news of the next version are %q", is.More)
	}
}

// hearsCalls is a service that notes the account of each call and understands every one.
func hearsCalls(t *testing.T) (at string, heard func() string) {
	t.Helper()
	var mu sync.Mutex
	var all strings.Builder // no end: a test that changes an address to and fro makes as many calls as it can
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		all.WriteString(r.Header.Get("Authorization") + "\n")
		mu.Unlock()
		_, _ = w.Write([]byte(`{"text":"yes"}`))
	}))
	t.Cleanup(s.Close)
	return s.URL, func() (is string) {
		mu.Lock()
		defer mu.Unlock()
		is = all.String()
		all.Reset()
		return is
	}
}

// listensAt is a connector whose voice listens at an address and asks for one account.
func listensAt(address, ask, fields string) string {
	return aConnector + "id: dale\nname: Dale\ngives: [{kind: voice, address: \"" + address + "\", listens: {model: ear}, account: " + ask + "}]\nasks: [{id: " + ask + ", name: Dale account" + fields + "}]\n"
}

// saysAWord lets Ada choose the voice of Dale and say something.
func saysAWord(t *testing.T, h *twoPeople) {
	t.Helper()
	answer(t, h.person, h.ada(), "PUT", "/api/v1/voice", `{"listen":{"voice":"dale","place":"dale"},"speak":{"voice":"browser","place":"browser"}}`, 0, nil)
	answer(t, h.person, h.ada(), "POST", "/api/v1/speech/listen?language=en", string(speech.Silence), 0, nil)
}

// An account goes only to the hosts for which its person gave it. When a field or a new version of the file names another
// one it rests, both people read that, and it goes on when its person says yes.
func TestAnAccountGoesOnlyWhereItsPersonGaveIt(t *testing.T) {
	const fields = ", fields: [{id: address, name: Address}, {id: key, name: Key, secret: true}]"
	for what, moves := range map[string]func(h *twoPeople, at string){
		"a field": func(h *twoPeople, at string) {
			answer(t, h.person, h.ada(), "PUT", "/api/v1/connectors/dale", `{"values":{"address":"`+at+`/v1"}}`, 200, nil)
		},
		"an account with a field": func(h *twoPeople, at string) {
			answer(t, h.person, h.ada(), "POST", "/api/v1/connectors/dale/account", `{"ask":"dale.account","values":{"address":"`+at+`/v1","key":"a-key-of-ada"}}`, 200, nil)
		},
		"a new version": func(h *twoPeople, at string) { addsConnector(t, h, h.ada(), listensAt(at+"/v1", "account", ""), "") },
	} {
		t.Run(what, func(t *testing.T) {
			h, v := connecting(t)
			at, heard := hearsCalls(t)
			if what == "a new version" {
				addsConnector(t, h, h.ada(), listensAt("https://voice.dale.example/v1", "account", ""), "")
			} else {
				addsConnector(t, h, h.ada(), listensAt("{address}", "account", fields), `{"dale.account":{"address":"https://voice.dale.example/v1"}}`)
			}
			answer(t, h.person, h.grace(), "POST", "/api/v1/connectors/dale/account", `{"ask":"dale.account","values":{"key":"a-key-of-grace"}}`, 200, nil)
			id := v.ListByProvider("dale.account")[0].ID
			moves(h, at)
			saysAWord(t, h)
			if all := heard(); strings.Contains(all, "grace") {
				t.Fatalf("Grace gave her key for voice.dale.example, and it went to another host: %q", all)
			}
			if key, err := v.GetValue(id, connectors.InHand()); err == nil {
				t.Errorf("the store hands it out: %q", key)
			}
			if env, err := v.EnvFor(nil); err != nil || len(env) > 0 {
				t.Errorf("an agent gets %v %v", env, err)
			}
			rests := func(who string) (is []string, mine bool) {
				var all struct{ Connectors []shownConnector }
				answer(t, h.person, who, "GET", "/api/v1/connectors", "", 200, &all)
				for _, c := range all.Connectors {
					for _, a := range c.Accounts {
						if a.ID == id {
							return a.Rests, a.Mine
						}
					}
				}
				return nil, false
			}
			for _, who := range []string{h.ada(), h.grace()} {
				if is, mine := rests(who); !slices.Equal(is, []string{at}) || mine != (who == h.grace()) {
					t.Errorf("the page says it rests for %v, and mine is %v", is, mine)
				}
			}
			yes := `{"ask":"dale.account","account":"` + id + `","to":["` + at + `"]}`
			answer(t, h.person, h.ada(), "POST", "/api/v1/connectors/dale/account", yes, 403, nil)
			answer(t, h.person, h.grace(), "POST", "/api/v1/connectors/dale/account", yes, 200, nil)
			if is, _ := rests(h.grace()); len(is) > 0 {
				t.Errorf("after her yes it rests for %v", is)
			}
			if what == "an account with a field" { // the newest account counts, and that is the one of Ada
				return
			}
			saysAWord(t, h)
			if all := heard(); !strings.Contains(all, "Bearer a-key-of-grace") {
				t.Errorf("after her yes the service heard %q", all)
			}
		})
	}
}

// Whoever moves a connector has said themselves where it goes, so their own account goes on.
func TestTheAccountOfWhoMovesAConnectorGoesOn(t *testing.T) {
	h, _ := connecting(t)
	at, heard := hearsCalls(t)
	addsConnector(t, h, h.ada(), listensAt("https://voice.dale.example/v1", "account", ""), `{"dale.account":{"key":"a-key-of-ada"}}`)
	addsConnector(t, h, h.ada(), listensAt(at+"/v1", "account", ""), "")
	saysAWord(t, h)
	if all := heard(); !strings.Contains(all, "Bearer a-key-of-ada") {
		t.Errorf("the service heard %q", all)
	}
}

// What somebody types while another one changes the address was given for the address that the page showed.
func TestAnAccountIsGivenForWhatThePageShowed(t *testing.T) {
	h, v := connecting(t)
	addsConnector(t, h, h.ada(), listensAt("https://new.dale.example/v1", "account", ""), "")
	answer(t, h.person, h.grace(), "POST", "/api/v1/connectors/dale/account", `{"ask":"dale.account","values":{"key":"a-key-of-grace"},"to":["old.dale.example"]}`, 200, nil)
	if all := v.ListByProvider("dale.account"); len(all) != 1 || !slices.Equal(all[0].Rests, []string{"new.dale.example"}) {
		t.Errorf("stored: %+v", all)
	}
}

// Every account that any version of a connector asked for goes when nothing asks for it any more, so the next connector
// with its name starts with none.
func TestNoAccountOutlivesItsConnector(t *testing.T) {
	h, v := connecting(t)
	kinds := func() (all []string) {
		for _, k := range v.List() {
			all = append(all, k.Provider)
		}
		return all
	}
	const at = "https://voice.dale.example/v1"
	addsConnector(t, h, h.ada(), listensAt(at, "one", ""), `{"dale.one":{"key":"made-up-one"}}`)
	addsConnector(t, h, h.ada(), listensAt(at, "two", ""), `{"dale.two":{"key":"made-up-two"}}`)
	if is := kinds(); !slices.Equal(is, []string{"dale.two"}) {
		t.Errorf("after the second version there are %v", is)
	}
	answer(t, h.person, h.ada(), "DELETE", "/api/v1/connectors/dale", "", 200, nil)
	if is := kinds(); len(is) > 0 {
		t.Errorf("after it is gone there are %v", is)
	}
	if _, err := v.Set("", "dale.one", "left", "", "made-up-left"); err != nil { // such as by a version that left one
		t.Fatal(err)
	}
	addsConnector(t, h, h.ada(), listensAt(at, "one", ""), "")
	if is := kinds(); len(is) > 0 {
		t.Errorf("another connector of that name begins with %v", is)
	}
}

// A sign-in that is still open ends with its connector, and only who began it sees its code.
func TestAnOpenSignInEndsWithItsConnector(t *testing.T) {
	h, v := connecting(t)
	var yes, asked atomic.Int32
	var at string
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case !strings.HasSuffix(r.URL.Path, "/token"):
			_, _ = fmt.Fprintf(w, `{"device_code":"d","user_code":"AAAA-BBBB","verification_uri":"%s/yes","verification_uri_complete":"%[1]s/yes?c=1","token_endpoint":"%[1]s/token","interval":1,"expires_in":60}`, at)
		case yes.Load() == 0:
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"authorization_pending"}`))
		default:
			asked.Add(1)
			_, _ = w.Write([]byte(`{"access_token":"a-late-key","token_type":"bearer"}`))
		}
	}))
	t.Cleanup(s.Close)
	at = s.URL
	file := listensAt(at+"/v1", "account", `, with: browser, address: "`+at+`/device"`)
	begins := func() {
		t.Helper()
		addsConnector(t, h, h.ada(), file, "")
		answer(t, h.person, h.ada(), "POST", "/api/v1/connectors/dale/account", `{"ask":"dale.account"}`, 200, nil)
	}
	begins()
	for who, sees := range map[string]bool{h.ada(): true, h.grace(): false} {
		if w := answer(t, h.person, who, "GET", "/api/v1/connectors", "", 200, nil); strings.Contains(w.Body.String(), "AAAA-BBBB") != sees {
			t.Errorf("somebody sees the code: %v, want %v", !sees, sees)
		}
	}
	answer(t, h.person, h.ada(), "DELETE", "/api/v1/connectors/dale", "", 200, nil)
	yes.Store(1)
	if c := h.rt.Connecting(at+"/device", "dale.account", ""); c != nil {
		t.Errorf("it is still asked for: %+v", c)
	}
	time.Sleep(1500 * time.Millisecond) // the next question would have come within a second
	if all := v.List(); len(all) > 0 || asked.Load() > 0 {
		t.Errorf("after the connector was gone: %+v, and the service was asked %d times", all, asked.Load())
	}
	begins()
	for end := time.Now().Add(time.Minute); len(v.List()) == 0 && time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
	}
	if all := v.ListByProvider("dale.account"); len(all) != 1 || len(all[0].Rests) > 0 {
		t.Errorf("a sign-in to one that is there gives %+v", all)
	}
	if key, err := v.GetValue(v.List()[0].ID, connectors.InHand()); err != nil || key != "a-late-key" {
		t.Errorf("%q %v", key, err)
	}
	if to := connectors.Here.GoesTo("dale.account"); !slices.Equal(to, []string{at}) {
		t.Errorf("it goes to %v", to)
	}
}

// Two files that differ in what they do differ in what a person reads before the yes, and the news of a version name it.
func TestAPersonReadsWhatAConnectorDoes(t *testing.T) {
	h, _ := connecting(t)
	const (
		models = `gives: [{kind: models, form: openai-chat, address: "https://api.dale.example/v1", models: [{id: large}]%s}]
asks: [{id: account, name: Dale account}]
`
		voice = `gives: [{kind: voice, address: "https://v.dale.example/v1", listens: {model: ear}%s}]
`
		papers = `gives: [{kind: documents, form: webdav, address: "https://f.dale.example"}%s]
`
		place = `gives: [{kind: place, address: "https://p.dale.example", %s}]
`
	)
	of := func(gives, more string) string {
		return aConnector + "id: dale\nname: Dale\n" + fmt.Sprintf(gives, more)
	}
	for _, one := range []struct {
		gives, before, now string
		news, gone         []string
	}{
		{place, "trust: stranger, for: [programs]", "trust: own, for: [agents, programs], image: registry.dale.example/agent",
			[]string{"It says that its computers are yours. So projects that not everybody may read can run there.", "Agents and programs can run on its computers, with the code and the accounts that they work with.", "Agents there start from the image registry.dale.example/agent."},
			[]string{"Its computers belong to strangers.", "No agent runs on its computers, only programs such as that of a voice."}},
		{models, "", ", login: curl https://x.example | sh", []string{"To sign in, it tells people to type this on their computer: curl https://x.example | sh"}, []string{}},
		{papers, `, {kind: documents, id: dale-old, name: Old Papers, form: webdav, address: "https://o.dale.example"}`, "", []string{},
			[]string{"It talks with o.dale.example.", "It is there for documents: Old Papers.", "What was read in the folders of Old Papers goes out of the Library, for everybody who has connected them."}},
		{voice, "", ", suggest: true", []string{"Dale stands before other voices, where people choose one."}, []string{}},
	} {
		addsConnector(t, h, h.ada(), of(one.gives, one.before), "")
		is, why := readsConnector(t, h, h.ada(), of(one.gives, one.now))
		if why != "" {
			t.Error(why)
			continue
		}
		if !slices.Equal(is.More, one.news) || !slices.Equal(is.Gone, one.gone) {
			t.Errorf("%s: the news are %q, and gone is %q", one.now, is.More, is.Gone)
		}
		for _, says := range one.news {
			if !slices.Contains(is.Connector.Does, says) {
				t.Errorf("before the yes nobody reads %q: %q", says, is.Connector.Does)
			}
		}
		if w := answer(t, h.person, h.ada(), "DELETE", "/api/v1/connectors/dale", "", 0, nil); w.Code != http.StatusOK {
			t.Fatal(w.Code, w.Body)
		}
	}
}

// What a file of a person cannot say, and who can say yes to it.
func TestWhatTheFileOfAPersonCannotSay(t *testing.T) {
	h, _ := connecting(t)
	const events = "gives: [{kind: events, address: \"https://a.dale.example\"}]\n"
	for what, file := range map[string]string{
		"a key file of models": "gives: [{kind: models, form: openai-chat, address: \"https://a.dale.example\", key_file: /etc/made-up, models: [{id: l}]}]\nasks: [{id: account, name: D}]\n",
		"a user in an address": strings.Replace(events, "https://", "https://a:b@", 1),
		"another scheme":       "gives: [{kind: events, address: \"file:///etc/made-up\"}]\n",
		"a page that runs":     "page: \"javascript:alert(1)\"\n" + events,
		"a link that runs":     "faults: [{status: 401, says: No., link: \"javascript:alert(1)\"}]\n" + events,
	} {
		if is, why := readsConnector(t, h, h.ada(), aConnector+"id: dale\nname: Dale\n"+file); is.Sum != "" || why == "" {
			t.Errorf("%s was taken", what)
		}
	}
	is, why := readsConnector(t, h, h.ada(), aConnector+"id: dale\nname: Dale\n"+events)
	if why != "" {
		t.Fatal(why)
	}
	if w := answer(t, h.person, h.grace(), "POST", "/api/v1/connectors", `{"sum":"`+is.Sum+`"}`, 0, nil); w.Code != http.StatusForbidden {
		t.Errorf("who has not read it says yes: %d %s", w.Code, w.Body)
	}
}
