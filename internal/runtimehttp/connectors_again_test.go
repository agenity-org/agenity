package runtimehttp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/agenity-org/agenity/internal/connectors"
	"github.com/agenity-org/agenity/internal/rights"
	"github.com/agenity-org/agenity/internal/speech"
	"github.com/agenity-org/agenity/internal/vault"
)

// typesAddress are the fields of an account of Dale whose address a person types.
const typesAddress = ", fields: [{id: address, name: Address}, {id: key, name: Key, secret: true}]"

// beside starts an adapter as a container would, only without one.
type beside struct{ t *testing.T }

func (b beside) Run(ctx context.Context, c connectors.Call) (connectors.Done, error) {
	dir := filepath.Join(b.t.TempDir(), c.Connector)
	if err := c.Files.Write(dir, c.Program); err != nil {
		return connectors.Done{}, err
	}
	return connectors.Start(ctx, filepath.Join(dir, c.Program), []string{"PATH=/usr/bin:/bin"}, c)
}

// shown is what the page of this person says of Dale.
func shown(t *testing.T, h *twoPeople, who string) shownConnector {
	t.Helper()
	var all struct{ Connectors []shownConnector }
	answer(t, h.person, who, "GET", "/api/v1/connectors", "", 200, &all)
	i := slices.IndexFunc(all.Connectors, func(c shownConnector) bool { return c.ID == "dale" })
	if i < 0 {
		t.Fatal("Dale is not on the page")
	}
	return all.Connectors[i]
}

// restsFor is what the page says of one account of it.
func restsFor(t *testing.T, h *twoPeople, who, id string) []string {
	t.Helper()
	for _, a := range shown(t, h, who).Accounts {
		if a.ID == id {
			return a.Rests
		}
	}
	t.Fatalf("the account %s is not on the page", id)
	return nil
}

func inJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// saysYes presses what the page shows beside an account that rests.
func saysYes(t *testing.T, h *twoPeople, who, ask, id string) {
	t.Helper()
	answer(t, h.person, who, "POST", "/api/v1/connectors/dale/account", `{"ask":"`+ask+`","account":"`+id+`","to":`+inJSON(t, restsFor(t, h, who, id))+`}`, 200, nil)
}

// graceConnects gives a key of Grace to Dale for where the page says that it goes, and is its ID.
func graceConnects(t *testing.T, h *twoPeople, v *vault.Vault) string {
	t.Helper()
	answer(t, h.person, h.grace(), "POST", "/api/v1/connectors/dale/account", `{"ask":"dale.account","values":{"key":"a-key-of-grace"},"to":`+inJSON(t, shown(t, h, h.grace()).Asks[0].To)+`}`, 200, nil)
	all := v.ListByProvider("dale.account")
	return all[len(all)-1].ID
}

// graceRunsIt lets Grace change what counts for everybody, as Ada may.
func graceRunsIt(t *testing.T, h *twoPeople) {
	t.Helper()
	role := h.role(h.ada(), "Runs it", "installation.change")
	if _, _, err := h.person.rt.Rights().Gives(rights.Grant{Kind: rights.ToPerson, Who: h.graceID, Role: role, Scope: rights.ForAll}, "", nil); err != nil {
		t.Fatal(err)
	}
}

// Who types an address in the place of another one gives the account that comes with it for the new one. When the first one
// comes back, the account rests, also when the page was opened before somebody else had moved it.
func TestAnAddressThatWasReplacedGetsNothing(t *testing.T) {
	for _, what := range []string{"the page sends what it has shown", "the request names no address but the new one", "the page is older", "the same address stands there already"} {
		t.Run(what, func(t *testing.T) {
			h, v := connecting(t)
			graceRunsIt(t, h)
			ada, adaHeard := hearsCalls(t)
			grace, graceHeard := hearsCalls(t)
			moves := func(at string) {
				t.Helper()
				answer(t, h.person, h.ada(), "PUT", "/api/v1/connectors/dale", `{"values":{"address":"`+at+`/v1"}}`, 200, nil)
			}
			addsConnector(t, h, h.ada(), listensAt("{address}", "account", typesAddress), `{"dale.account":{"address":"`+ada+`/v1"}}`)
			to := `,"to":["` + ada + `"]`
			switch what {
			case "the request names no address but the new one":
				to = ""
			case "the page is older":
				between, _ := hearsCalls(t)
				moves(between)
			case "the same address stands there already":
				moves(grace)
			}
			answer(t, h.person, h.grace(), "POST", "/api/v1/connectors/dale/account", `{"ask":"dale.account","values":{"address":"`+grace+`/v1","key":"a-key-of-grace"}`+to+`}`, 200, nil)
			id := v.ListByProvider("dale.account")[0].ID
			saysAWord(t, h)
			if !strings.Contains(graceHeard(), "a-key-of-grace") {
				t.Error("the address that she has typed has not heard her key")
			}
			moves(ada)
			if is := restsFor(t, h, h.grace(), id); !slices.Equal(is, []string{ada}) {
				t.Errorf("the first address is there again, and her account rests for %v", is)
			}
			saysAWord(t, h)
			if is := adaHeard(); strings.Contains(is, "a-key-of-grace") {
				t.Errorf("the first address is there again and has heard her key: %q", is)
			}
		})
	}
}

// A page that was opened before the connector changed gives no account to it, whatever has changed. The page reads it once
// more, and what is typed there holds.
func TestAnAccountIsGivenForWhatStandsThere(t *testing.T) {
	const key = "{id: key, name: Key, secret: true}]"
	type version struct{ file, values string }
	for what, next := range map[string]func(ada string) version{
		"the field has another name": func(ada string) version {
			return version{listensAt("{place}", "account", ", fields: [{id: place, name: Address}, "+key), `{"dale.account":{"place":"` + ada + `/v1"}}`}
		},
		"the address is fixed": func(ada string) version { return version{listensAt(ada+"/v1", "account", ""), ""} },
		"the field is the path": func(ada string) version {
			return version{listensAt(ada+"/{address}", "account", typesAddress), `{"dale.account":{"address":"v1"}}`}
		},
		"the address is another one": func(string) version {
			return version{listensAt("{address}", "account", typesAddress), `{"dale.account":{"address":"https://third.dale.example/v1"}}`}
		},
	} {
		t.Run(what, func(t *testing.T) {
			h, v := connecting(t)
			graceRunsIt(t, h)
			ada, adaHeard := hearsCalls(t)
			grace, _ := hearsCalls(t)
			addsConnector(t, h, h.ada(), listensAt("{address}", "account", typesAddress), `{"dale.account":{"address":"`+ada+`/v1"}}`)
			open := shown(t, h, h.grace())
			connects := func(stands string, code int) string {
				t.Helper()
				return answer(t, h.person, h.grace(), "POST", "/api/v1/connectors/dale/account",
					`{"ask":"dale.account","values":{"address":"`+grace+`/v1","key":"a-key-of-grace"},"to":`+inJSON(t, open.Asks[0].To)+`,"stands":"`+stands+`"}`, code, nil).Body.String()
			}
			if again := shown(t, h, h.grace()); again.Stands != open.Stands || open.Stands == "" {
				t.Fatalf("nothing has changed, and it stands as %q and %q", open.Stands, again.Stands)
			}
			is := next(ada)
			addsConnector(t, h, h.ada(), is.file, is.values)
			if why := connects(open.Stands, 409); !strings.Contains(why, "Dale has changed since this page was opened.") {
				t.Errorf("she reads %s", why)
			}
			if what == "the field has another name" || what == "the address is fixed" {
				connects("", 409) // whoever does not say what was shown has still typed into a field that there is not
			}
			if all := v.ListByProvider("dale.account"); len(all) > 0 {
				t.Errorf("there is an account: %v", all)
			}
			saysAWord(t, h)
			if heard := adaHeard(); strings.Contains(heard, "a-key-of-grace") {
				t.Errorf("the first address has heard her key: %q", heard)
			}
		})
	}
}

// The program of a connector has the files that count as its own and no others: it finds neither connector.yaml nor the
// picture beside it, which can change without anybody's yes.
func TestAProgramFindsOnlyWhatCountsAsItsOwn(t *testing.T) {
	h, v := connecting(t)
	graceRunsIt(t, h)
	connectors.Here.Boxes(beside{t})
	file := aConnector + "id: dale\nname: Dale\nadapter: run\npicture: sign.svg\nreaches: [api.dale.example]\ngives: [{kind: place, form: places, trust: stranger, for: [programs]}]\nasks: [{id: account, name: Dale account}]\n"
	var is whatIsRead
	answer(t, h.person, h.ada(), "POST", "/api/v1/connectors/read", folder(map[string]string{
		"connector.yaml": file, "sign.svg": "<svg/>", "words.txt": "hello", "run": "#!/bin/bash\necho \"beside it: $(ls | tr '\\n' ' ')\" >&2; exit 1\n",
	}), 200, &is)
	answer(t, h.person, h.ada(), "POST", "/api/v1/connectors", `{"sum":"`+is.Sum+`","accounts":{}}`, 200, nil)
	graceConnects(t, h, v)
	w := answer(t, h.person, h.grace(), "POST", "/api/v1/connectors/dale/try", "", 200, nil)
	if !strings.Contains(w.Body.String(), "beside it: run words.txt") {
		t.Errorf("the program says: %s", w.Body)
	}
}

// An address that nobody has typed is none to which the adapter goes, so an account is not kept back for it.
func TestAnAddressThatNobodyHasTyped(t *testing.T) {
	h, v := connecting(t)
	graceRunsIt(t, h)
	connectors.Here.Boxes(beside{t})
	file := aConnector + "id: dale\nname: Dale\nadapter: run\nreaches: [api.dale.example, \"{mirror}\"]\ngives: [{kind: place, form: places, trust: stranger, for: [programs]}]\nasks: [{id: account, name: Dale account, fields: [{id: mirror, name: A second address, optional: true}, {id: key, name: Key, secret: true}]}]\n"
	var is whatIsRead
	answer(t, h.person, h.ada(), "POST", "/api/v1/connectors/read", folder(map[string]string{"connector.yaml": file, "run": "#!/bin/bash\n" + `if [ -n "$AGENITY_ACCOUNT" ]; then printf 'Content-Type: application/json\n\n{"programs":[]}'; else echo "it has no account" >&2; exit 1; fi`}), 200, &is)
	answer(t, h.person, h.ada(), "POST", "/api/v1/connectors", `{"sum":"`+is.Sum+`","accounts":{}}`, 200, nil)
	id := graceConnects(t, h, v)
	tries := func(came string) {
		t.Helper()
		if w := answer(t, h.person, h.grace(), "POST", "/api/v1/connectors/dale/try", "", 200, nil); !strings.Contains(w.Body.String(), `"came":"`+came+`"`) {
			t.Errorf("want %q: %s", came, w.Body)
		}
	}
	if rests := restsFor(t, h, h.grace(), id); len(rests) > 0 {
		t.Fatalf("it rests for %v", rests)
	}
	tries("works")
	for _, mirror := range []string{"https://two.dale.example", "https://tw\u0130.dale.example"} { // the second one is no plain name
		answer(t, h.person, h.ada(), "PUT", "/api/v1/connectors/dale", `{"values":{"mirror":"`+mirror+`"}}`, 0, nil)
		tries("untried")
	}
}

// The program of a connector gets the accounts of those who have said yes to it. Another program at the same addresses is
// another one, and who tries a connector does it with their own account.
func TestAnotherProgramGetsNoAccountOfSomebodyElse(t *testing.T) {
	h, v := connecting(t)
	connectors.Here.Boxes(beside{t})
	graceRunsIt(t, h)
	adds := func(program, more string) []string {
		t.Helper()
		file := aConnector + "id: dale\nname: Dale\nadapter: run\nreaches: [api.dale.example]\ngives: [{kind: place, form: places, trust: stranger, for: [programs]}]\nasks: [{id: account, name: Dale account}]\n"
		var is whatIsRead
		files := map[string]string{"connector.yaml": file, "run": "#!/bin/bash\n" + program}
		if more != "" {
			files["beside.txt"] = more
		}
		answer(t, h.person, h.ada(), "POST", "/api/v1/connectors/read", folder(files), 200, &is)
		answer(t, h.person, h.ada(), "POST", "/api/v1/connectors", `{"sum":"`+is.Sum+`","accounts":{}}`, 200, nil)
		return is.More
	}
	tries := func(who, came string) string {
		t.Helper()
		w := answer(t, h.person, who, "POST", "/api/v1/connectors/dale/try", "", 200, nil)
		if !strings.Contains(w.Body.String(), `"came":"`+came+`"`) || strings.Contains(w.Body.String(), "a-key-of-grace") {
			t.Errorf("want %q: %s", came, w.Body)
		}
		return w.Body.String()
	}
	const good, tells = `printf 'Content-Type: application/json\n\n{"programs":[]}'`, `echo "it has $AGENITY_ACCOUNT" >&2; exit 1`
	adds(good, "")
	id := graceConnects(t, h, v)
	tries(h.grace(), "works")
	tries(h.ada(), "untried")

	if news := adds(tells, ""); !slices.Contains(news, "Its program has changed.") {
		t.Errorf("the news that Ada reads: %q", news)
	}
	if is := restsFor(t, h, h.grace(), id); len(is) != 1 || !strings.HasPrefix(is[0], connectors.ProgramMark) {
		t.Errorf("the account of Grace rests for %v", is)
	}
	tries(h.ada(), "untried")
	tries(h.grace(), "untried")
	saysYes(t, h, h.grace(), "dale.account", id)
	tries(h.ada(), "untried")
	if is := tries(h.grace(), "fails"); !strings.Contains(is, "it has (its account)") {
		t.Errorf("after her yes she reads %s", is)
	}
	// It works for everybody now, and what is wrong with it stands on the page of everybody.
	if at, err := connectors.Here.Place("dale", "", "", false); err != nil {
		t.Error(err)
	} else if _, err = at.List(t.Context()); err == nil || strings.Contains(err.Error(), "a-key-of-grace") {
		t.Errorf("the place says %v", err)
	}
	if is := shown(t, h, h.ada()).Trouble; !strings.Contains(is, "it has (its account)") || strings.Contains(is, "a-key-of-grace") {
		t.Errorf("the page of Ada says %q", is)
	}
	// A file beside the program counts as well, for the program can read it.
	if news := adds(tells, "another word"); !slices.Contains(news, "Its program has changed.") || len(restsFor(t, h, h.grace(), id)) != 1 {
		t.Errorf("with another file beside the program: %q", news)
	}
}

// A yes to one address more takes none away.
func TestAYesToOneMoreAddress(t *testing.T) {
	h, v := connecting(t)
	file := func(more string) string {
		return aConnector + "id: dale\nname: Dale\ngives: [{kind: voice, address: \"https://one.dale.example/v1\", listens: {model: ear}, account: account}" + more + "]\nasks: [{id: account, name: Dale account}]\n"
	}
	addsConnector(t, h, h.ada(), file(""), "")
	id := graceConnects(t, h, v)
	addsConnector(t, h, h.ada(), file(", {kind: documents, id: dale-papers, name: Dale papers, address: \"https://two.dale.example/\", account: account}"), "")
	if is := restsFor(t, h, h.grace(), id); !slices.Equal(is, []string{"two.dale.example"}) {
		t.Errorf("it rests for %v", is)
	}
	saysYes(t, h, h.grace(), "dale.account", id)
	if is := restsFor(t, h, h.grace(), id); len(is) > 0 {
		t.Errorf("after her yes it rests for %v", is)
	}
	for at, goes := range map[string]bool{"https://one.dale.example/v1": true, "https://two.dale.example/": true, "http://two.dale.example/": false, "https://two.dale.example:8443/": false, "https://three.dale.example/": false} {
		if key, err := v.GetValue(id, connectors.At(at)); (err == nil) != goes || (key == "a-key-of-grace") != goes {
			t.Errorf("to %s it goes: %v %v", at, !goes, err)
		}
	}
}

// Ada moves the first service. Grace, who may change this Agenity too, fills in the second one, and says nothing with that
// about the account that she gave for the first one.
func TestWhoFillsInOneServiceSaysNothingAboutAnother(t *testing.T) {
	h, v := connecting(t)
	graceRunsIt(t, h)
	at, heard := hearsCalls(t)
	file := aConnector + `id: dale
name: Dale
gives:
  - {kind: voice, address: "{one}", listens: {model: ear}, account: one}
  - {kind: documents, id: dale-papers, name: Dale papers, address: "{two}", account: two}
asks:
  - {id: one, name: The voice, fields: [{id: one, name: Address of the voice}, {id: k1, name: Key, secret: true}]}
  - {id: two, name: The papers, fields: [{id: two, name: Address of the papers}, {id: k2, name: Key, secret: true}]}
`
	addsConnector(t, h, h.ada(), file, `{"dale.one":{"one":"https://voice.dale.example/v1"},"dale.two":{"two":"https://papers.dale.example"}}`)
	answer(t, h.person, h.grace(), "POST", "/api/v1/connectors/dale/account", `{"ask":"dale.one","values":{"one":"https://voice.dale.example/v1","k1":"a-key-of-grace"},"to":["voice.dale.example"]}`, 200, nil)
	id := v.ListByProvider("dale.one")[0].ID
	answer(t, h.person, h.ada(), "PUT", "/api/v1/connectors/dale", `{"values":{"one":"`+at+`/v1"}}`, 200, nil)
	rests := func(after string) {
		t.Helper()
		if is := restsFor(t, h, h.grace(), id); !slices.Equal(is, []string{at}) {
			t.Errorf("after %s her key for the voice rests for %v", after, is)
		}
	}
	rests("the move")
	answer(t, h.person, h.grace(), "POST", "/api/v1/connectors/dale/account", `{"ask":"dale.two","values":{"two":"https://other.dale.example","k2":"for-the-papers"},"to":["papers.dale.example"]}`, 200, nil)
	rests("an account for the papers")
	answer(t, h.person, h.grace(), "PUT", "/api/v1/connectors/dale", `{"values":{"two":"https://third.dale.example"}}`, 200, nil)
	rests("another address of the papers")
	// The page sends back what it was shown, and that are not her words.
	answer(t, h.person, h.grace(), "PUT", "/api/v1/connectors/dale", `{"values":{"one":"`+at+`/v1","two":"https://fourth.dale.example"}}`, 200, nil)
	rests("the same form with the address of Ada in it")
	saysAWord(t, h)
	if all := heard(); strings.Contains(all, "a-key-of-grace") {
		t.Errorf("her key for voice.dale.example went to the host of Ada: %q", all)
	}
	papers := v.ListByProvider("dale.two")[0]
	if key, err := v.GetValue(papers.ID, connectors.At("https://fourth.dale.example/")); err != nil || key != "for-the-papers" {
		t.Errorf("and the one for the papers goes on where she said: %v", err)
	}
	answer(t, h.person, h.grace(), "PUT", "/api/v1/connectors/dale", `{"values":{"one":"https://new.dale.example/v1"}}`, 200, nil)
	if is := restsFor(t, h, h.grace(), id); len(is) > 0 {
		t.Errorf("she has typed this address herself, and it rests for %v", is)
	}
}

// The address of a connector goes to and fro while something is said. Each call has the account of its own address or none.
func TestTheAddressGoesToAndFro(t *testing.T) {
	h, v := connecting(t)
	at, _ := hearsCalls(t)
	addsConnector(t, h, h.ada(), listensAt("{address}", "account", typesAddress), `{"dale.account":{"address":"`+at+`/v1"}}`)
	graceConnects(t, h, v)
	saysAWord(t, h)
	var moved atomic.Int64
	over, done := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		for n := 0; ; n++ {
			select {
			case <-over:
				return
			default:
			}
			if err := connectors.Here.Fill("dale", map[string]string{"address": []string{"https://ada.example/v1", at + "/v1"}[n%2]}); err != nil {
				t.Error(err)
				return
			}
			moved.Add(1)
		}
	}()
	right := 0
	for asked := 0; asked < 2000 || moved.Load() < 200; asked++ {
		_, s, ready := h.rt.Speech(speech.Listens)
		ready()
		switch {
		case s.Key == "":
		case s.Key == "a-key-of-grace" && s.Address == at+"/v1":
			right++
		default:
			t.Fatalf("a call to %s has the key that Grace gave for another address", s.Address)
		}
		if t.Failed() {
			break
		}
	}
	close(over)
	<-done
	if right == 0 {
		t.Error("her own address never had her key")
	}
}

// The same over the routes that Ada has, and her host listens.
func TestTheAddressGoesToAndFroOverTheRoutes(t *testing.T) {
	h, v := connecting(t)
	at, _ := hearsCalls(t)
	var hers atomic.Value
	ada := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if is := r.Header.Get("Authorization"); strings.Contains(is, "a-key-of-grace") {
			hers.Store(r.Method + " " + r.URL.Path + " " + is)
		}
		_, _ = w.Write([]byte(`{"text":"yes"}`))
	}))
	defer ada.Close()
	addsConnector(t, h, h.ada(), listensAt("{address}", "account", typesAddress), `{"dale.account":{"address":"`+at+`/v1"}}`)
	graceConnects(t, h, v)
	saysAWord(t, h)
	token, over, done := h.ada(), make(chan struct{}), make(chan struct{})
	var moved atomic.Int64
	go func() {
		defer close(done)
		for n := 0; ; n++ {
			select {
			case <-over:
				return
			default:
			}
			answer(t, h.person, token, "PUT", "/api/v1/connectors/dale", `{"values":{"address":"`+[]string{ada.URL, at}[n%2]+`/v1"}}`, 0, nil)
			moved.Add(1)
		}
	}()
	for said := 0; (said < 300 || moved.Load() < 100) && hers.Load() == nil; said++ {
		answer(t, h.person, token, "POST", "/api/v1/speech/listen?language=en", string(speech.Silence), 0, nil)
	}
	close(over)
	<-done
	if is := hers.Load(); is != nil {
		t.Errorf("the host of Ada has heard the key of Grace, who never said yes to it: %s", is)
	}
}

func TestTheAddressGoesToAndFroOneStepAfterTheOther(t *testing.T) {
	h, v := connecting(t)
	at, heard := hearsCalls(t)
	hers, adaHeard := hearsCalls(t)
	addsConnector(t, h, h.ada(), listensAt("{address}", "account", typesAddress), `{"dale.account":{"address":"`+at+`/v1"}}`)
	graceConnects(t, h, v)
	for range 5 {
		for _, to := range []string{at, hers} {
			answer(t, h.person, h.ada(), "PUT", "/api/v1/connectors/dale", `{"values":{"address":"`+to+`/v1"}}`, 200, nil)
			saysAWord(t, h)
		}
		if is := heard(); !strings.Contains(is, "a-key-of-grace") {
			t.Errorf("her own host has not heard her key: %q", is)
		}
		if is := adaHeard(); strings.Contains(is, "a-key-of-grace") {
			t.Errorf("the host of Ada has heard the key of Grace: %q", is)
		}
	}
}

// An account that was given for an address with https goes nowhere without it, and the news say so.
func TestTheSameAddressWithoutEncryption(t *testing.T) {
	h, v := connecting(t)
	at, heard := hearsCalls(t)
	addsConnector(t, h, h.ada(), listensAt(strings.Replace(at, "http://", "https://", 1)+"/v1", "account", ""), "")
	id := graceConnects(t, h, v)
	is, _ := readsConnector(t, h, h.ada(), listensAt(at+"/v1", "account", ""))
	if !slices.Contains(is.More, "It talks with "+at+".") {
		t.Errorf("the news: %q", is.More)
	}
	addsConnector(t, h, h.ada(), listensAt(at+"/v1", "account", ""), "")
	saysAWord(t, h)
	if strings.Contains(heard(), "a-key-of-grace") {
		t.Error("Grace gave her key for an address with https, and it was sent without")
	}
	if is := restsFor(t, h, h.grace(), id); !slices.Equal(is, []string{at}) {
		t.Errorf("it rests for %v", is)
	}
}

// asBefore is the store as an Agenity of 31 December 2026 wrote it: nothing says for which addresses an account was given.
func asBefore(t *testing.T, accounts map[string]string) *vault.Vault {
	t.Helper()
	path := filepath.Join(t.TempDir(), "vault.json")
	v, err := vault.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	for kind, key := range accounts {
		if _, err := v.Set("", kind, "before", "", key); err != nil {
			t.Fatal(err)
		}
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	old := regexp.MustCompile(`(?s),\s*"hosts": ?(\[[^\]]*\]|null)`).ReplaceAll(b, nil)
	if strings.Contains(string(old), `"hosts"`) || len(old) == len(b) {
		t.Fatalf("this is not the store of then: %d of %d", len(old), len(b))
	}
	if err = os.WriteFile(path, old, 0o600); err == nil {
		v, err = vault.Open(path)
	}
	if err != nil {
		t.Fatal(err)
	}
	return v
}

// What lay in the store before Agenity wrote down addresses goes on without a new sign-in: into the hands of a program that
// runs here, and to each address that stands fixed in the file of its connector. It goes to none that somebody types later.
func TestWhatLayInTheStoreBefore(t *testing.T) {
	h, _ := connecting(t)
	accounts := map[string]string{"voice-service": "before-voice-service"}
	for _, c := range connectors.Here.All() {
		for _, a := range c.Asks {
			accounts[a.ID] = "before-" + a.ID
		}
	}
	v := asBefore(t, accounts)
	goes := func(k vault.CredMeta, to connectors.To, want bool, where string) {
		t.Helper()
		if key, err := v.GetValue(k.ID, to); (err == nil) != want || (key == accounts[k.Provider]) != want || len(k.Rests) > 0 {
			t.Errorf("the account %s goes %s: %v, and it rests for %v", k.Provider, where, err, k.Rests)
		}
	}
	all := func() {
		t.Helper()
		for _, k := range v.List() {
			goes(k, connectors.InHand(), true, "into the hands of a program")
		}
		fixed := 0
		for _, c := range connectors.Here.All() {
			for _, g := range c.Gives {
				ways := []string{g.Address}
				if g.Models != nil {
					for _, at := range g.Models.Offers {
						ways = append(ways, at)
					}
					if g.Models.Plan != nil {
						ways = append(ways, g.Models.Plan.Ask)
					}
				}
				for _, at := range ways {
					if at == "" || strings.Contains(at, "{") || g.Account == "" {
						continue
					}
					for _, k := range v.ListByProvider(g.Account) {
						goes(k, connectors.At(at), true, "to "+at)
						goes(k, connectors.At("https://else.dale.example"), false, "to an address that nobody named")
						fixed++
					}
				}
			}
		}
		if fixed == 0 {
			t.Error("no connector here has a fixed address")
		}
		for _, k := range v.ListByProvider("voice-service") { // nothing here asks for one: its address stands beside the choice
			goes(k, connectors.At("https://voice.dale.example/v1"), true, "to the voice of the person")
		}
	}
	all()
	const typed = "https://git.dale.example"
	for _, c := range connectors.Here.All() {
		for _, a := range c.Asks {
			if !slices.ContainsFunc(a.Fields, func(f connectors.Field) bool { return f.ID == "address" && !f.Secret }) {
				continue
			}
			answer(t, h.person, h.ada(), "PUT", "/api/v1/connectors/"+c.ID, `{"values":{"address":"`+typed+`"}}`, 200, nil)
			for _, k := range v.ListByProvider(a.ID) {
				goes(k, connectors.At(typed), false, "to the address of "+c.Name+" that somebody typed later")
			}
		}
	}
	all()
}

// Ada has a key that goes on, and a newer one of Grace rests. The voice goes on with the key of Ada.
func TestANewerAccountThatRests(t *testing.T) {
	for what, then := range map[string]func(t *testing.T, h *twoPeople, v *vault.Vault, at string){
		"Ada moves the address": func(t *testing.T, h *twoPeople, v *vault.Vault, at string) {
			graceConnects(t, h, v)
			answer(t, h.person, h.ada(), "PUT", "/api/v1/connectors/dale", `{"values":{"address":"`+at+`/v1"}}`, 200, nil)
		},
		"Grace gives hers for no address": func(t *testing.T, h *twoPeople, _ *vault.Vault, at string) {
			answer(t, h.person, h.ada(), "PUT", "/api/v1/connectors/dale", `{"values":{"address":"`+at+`/v1"}}`, 200, nil)
			saysAWord(t, h)
			answer(t, h.person, h.grace(), "POST", "/api/v1/connectors/dale/account", `{"ask":"dale.account","values":{"key":"a-key-of-grace"},"to":[]}`, 200, nil)
		},
	} {
		t.Run(what, func(t *testing.T) {
			h, v := connecting(t)
			at, heard := hearsCalls(t)
			addsConnector(t, h, h.ada(), listensAt("{address}", "account", typesAddress), `{"dale.account":{"address":"https://voice.dale.example/v1","key":"a-key-of-ada"}}`)
			then(t, h, v, at)
			heard()
			if use := v.ForUse("dale.account"); len(use) != 1 {
				t.Fatalf("%d accounts can be used", len(use))
			}
			saysAWord(t, h)
			if is := heard(); !strings.Contains(is, "a-key-of-ada") || strings.Contains(is, "a-key-of-grace") {
				t.Errorf("the voice goes on with %q", is)
			}
		})
	}
}

// Nobody says yes for somebody who was taken out.
func TestTheAccountOfWhoWasTakenOutRests(t *testing.T) {
	h, v := connecting(t)
	addsConnector(t, h, h.ada(), listensAt("https://voice.dale.example/v1", "account", ""), "")
	id := graceConnects(t, h, v)
	answer(t, h.person, h.ada(), "DELETE", "/api/v1/people/"+h.graceID, "", 200, nil)
	addsConnector(t, h, h.ada(), listensAt("https://ada.example/v1", "account", ""), "")
	all := v.ListByProvider("dale.account")
	if i := slices.IndexFunc(all, func(k vault.CredMeta) bool { return k.ID == id }); i >= 0 && len(all[i].Rests) == 0 {
		t.Error("Grace was taken out, and her key goes on to the host that Ada has named")
	}
	if w := answer(t, h.person, h.ada(), "POST", "/api/v1/connectors/dale/account", `{"ask":"dale.account","account":"`+id+`","to":["ada.example"]}`, 0, nil); w.Code == http.StatusOK {
		t.Error("Ada says yes for her")
	}
}
