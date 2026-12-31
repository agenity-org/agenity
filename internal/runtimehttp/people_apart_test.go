package runtimehttp

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/auth"
	"github.com/agenity-org/agenity/internal/auth/issuertest"
	"github.com/agenity-org/agenity/internal/people"
	"github.com/agenity-org/agenity/internal/rooms"
	"github.com/agenity-org/agenity/internal/runtime"
	"github.com/agenity-org/agenity/internal/vault"
	"github.com/agenity-org/agenity/mobile/core"
)

// What the people who use one Agenity have from each other (docs/adr/0029): Ada is the first person, Grace and Eve came later.

// ─── what a person tells Agenity is theirs ───────────────────────

// lines are what somebody sees that the program itself has written into their conversation.
func (h *twoPeople) lines(token string) (all []string) {
	h.t.Helper()
	var got struct{ Messages []chatRow }
	answer(h.t, h.person, token, "GET", "/api/v1/chats/"+runtime.Itself+"/messages", "", 200, &got)
	for _, m := range got.Messages {
		if m.Kind == passed {
			all = append(all, m.Body)
		}
	}
	return all
}

func (h *twoPeople) tells(token, text string) {
	h.t.Helper()
	h.writes(token, runtime.Itself, text)
	h.hears("[the person] " + text)
}

func TestOnlyWhatAgenityMadeOfItGoesToAProject(t *testing.T) {
	h := theTwo(t, "link")
	h.can.Store(true)
	h.asked("ann", "shop", "tech-lead")
	h.tells(h.grace(), "between us: I want to leave the company in May")
	h.ends("I keep it to myself.")
	h.tells(h.grace(), "tell the shop to sell socks. My boss is a fool.")
	// Also when the model quotes all of it, and when that goes at once.
	quote := "between us: I want to leave the company in May. tell the shop to sell socks. My boss is a fool."
	_, err := h.above.PassOn(t.Context(), "ann", "Sell socks.", &quote, nil, true)
	h.works("passes it on", err)
	h.ends("Done.")
	const went = "(Agenity passed this on, in short: Sell socks.)"
	same(t, "ann, for Ada", h.sees(h.ada(), "ann"), "Grace: "+went)
	same(t, "ann, for Grace", h.sees(h.grace(), "ann"), "I: "+went)
	same(t, "what Grace reads of it", h.lines(h.grace()), "To ann of the project shop: Sell socks.")
	same(t, "what Ada reads of it", h.lines(h.ada()))
	if c := h.chatOf(h.grace(), runtime.Itself); c.Last.Kind == passed || c.Last.Text != "Done." {
		t.Errorf("the list shows the line of the program as the last word: %+v", c.Last)
	}
	if said := h.person.whatWasSaid(t.Context(), h.graceID); strings.Contains(said, "To ann of") || !strings.Contains(said, "leave the company") {
		t.Errorf("what a new conversation of Grace knows: %s", said)
	}
	// The model is told so, too, and not when there is one person.
	if !strings.Contains(h.person.whatGoesOut(h.graceID), "everybody reads the projects") {
		t.Error("Agenity does not know that everybody reads a project")
	}
}

// What waits for an agent was taken down while Ada was alone. By the time that it goes out Grace is here, and reads it.
func TestWordsFromBeforeOthersCameStayWithTheirPerson(t *testing.T) {
	var comesIn func(name string) (token, id string)
	h := &twoPeople{aboveAll: newAboveAll(t, func(s *Server) { comesIn = onAPC(t, s) })}
	h.can.Store(true)
	h.ada = func() string { return firstToken }
	h.asked("ann", "shop", "tech-lead")
	h.person.steps = func() map[string]bool { return map[string]bool{"ann": true} }
	h.tells(h.ada(), "make it blue, my doctor says that red is bad for me")
	_, err := h.above.PassOn(t.Context(), "ann", "Blue.", nil, nil, false)
	h.works("passes it on", err)
	h.ends("It waits.")
	token, _ := comesIn("Grace")
	h.person.steps = func() map[string]bool { return nil }
	h.person.handOverNow(t.Context(), time.Now())
	same(t, "ann, for Grace", h.sees(token, "ann"), "The first person: (Agenity passed this on, in short: Blue.)")
	same(t, "what Ada reads of it", h.lines(h.ada()), "To ann of the project shop: Blue.")
}

// One person alone keeps what they had: their own words go along, and no line says so.
func TestTheWordsOfOnePersonGoAlong(t *testing.T) {
	h := &twoPeople{aboveAll: newAboveAll(t, func(s *Server) { onAPC(t, s) })}
	h.can.Store(true)
	h.ada = func() string { return firstToken }
	h.asked("ann", "shop", "tech-lead")
	h.tells(h.ada(), "make it blue")
	_, err := h.above.PassOn(t.Context(), "ann", "Blue.", nil, nil, false)
	h.works("passes it on", err)
	same(t, "ann", h.sees(h.ada(), "ann"), "I: make it blue\n\n(Agenity passed this on, in short: Blue.)")
	same(t, "what the program writes", h.lines(h.ada()))
	if h.person.whatGoesOut("") != "" {
		t.Error("it is told about others who are not here")
	}
}

// ─── who writes is who asks ──────────────────────────────────────

func TestNobodyWritesAsSomebodyElse(t *testing.T) {
	h := theTwo(t, "link")
	h.asked("ann", "shop", "tech-lead")
	h.asked("bob", "shop", "qa-engineer")
	h.rt.Peers().Register("helper-outside", "shop", "http://127.0.0.1:9/card", "http://127.0.0.1:9/jsonrpc")
	h.rt.Peers().Register("bob", "shop", "http://127.0.0.1:9/card", "http://127.0.0.1:9/jsonrpc") // the name of an agent that is here
	posts := func(token, author string) (as string) {
		t.Helper()
		b, _ := json.Marshal(map[string]string{"author": author, "body": "@operator from " + author})
		var got struct{ Author string }
		answer(t, h.person, token, "POST", "/api/v1/teams/shop/messages", string(b), 201, &got)
		return got.Author
	}
	for _, author := range []string{"", "operator", "ann", "bob", runtime.Itself, "Ada", "helper-outside"} {
		if as := posts(h.grace(), author); as != "operator" {
			t.Errorf("Grace writes as %q", as)
		}
		if as := posts(h.ada(), author); as != "operator" && author != "helper-outside" {
			t.Errorf("Ada writes as %q", as)
		}
	}
	// A program from outside has the token of the installation, and was registered under a name of its own.
	if as := posts(h.ada(), "helper-outside"); as != "helper-outside" {
		t.Errorf("a registered program from outside writes as %q", as)
	}
	var room struct{ Messages []transcriptRow }
	answer(t, h.person, h.ada(), "GET", "/api/v1/teams/shop/messages", "", 200, &room)
	for _, m := range room.Messages {
		if m.Author != "operator" && m.Author != "helper-outside" {
			t.Errorf("the room says that %s wrote %q", m.Author, m.Body)
		}
	}
	if h.person.registeredPeerByName("bob") != nil {
		t.Error("what is for bob goes to a program that somebody has registered under his name")
	}
}

// ─── a phone lives as long as its person ─────────────────────────

func TestAPhoneWaitsForASignInOfTheCompany(t *testing.T) {
	var comes func(subject string) string
	h := &twoPeople{aboveAll: newAboveAll(t, func(s *Server) {
		_, comes = atACompany(t, s, "ada")
		s.PhoneLasts = 4 * time.Second
	})}
	h.can.Store(true)
	h.asked("ann", "shop", "tech-lead")
	hub := httptest.NewServer(rooms.NewHub())
	defer hub.Close()
	h.person.Phones = phonesOf(t, hub.URL)
	var invited struct{ Link string }
	answer(t, h.person, comes("grace"), "POST", "/api/v1/phones", "{}", 0, &invited)
	go h.person.Phones.Serve(h.person.ForPhones())
	connection, err := core.Connect(invited.Link, "hers")
	h.works("connects the phone", err)
	phone, err := core.Open(connection, quiet{})
	h.works("opens the line", err)
	defer phone.Close()
	asks := func(method, path, body string, want int) string {
		t.Helper()
		var a *core.Answer
		eventually(t, fmt.Sprintf("%s %s: %d", method, path, want), func() bool {
			a, err = phone.Ask(method, path, body)
			return err == nil && a.Status == want
		})
		return string(a.Body)
	}
	answer(t, h.person, comes("grace"), "GET", "/api/v1/people", "", 200, nil)
	asks("GET", "/api/v1/chats", "", 200)
	id := h.person.Phones.List()[0].ID
	whose := h.person.whose(people.Phone, id)
	// The company lets her in no more: no token comes again. The phone asks all the time, and that does not keep it alive.
	said := asks("GET", "/api/v1/chats", "", 403)
	if !strings.Contains(said, "Open the page of Agenity once in a browser and sign in there") {
		t.Errorf("it does not say what helps: %s", said)
	}
	asks("POST", "/api/v1/chats/ann/messages", `{"body":"delete the shop"}`, 403)
	asks("GET", "/api/v1/events/stream", "", 403)
	for _, line := range h.sees(comes("ada"), "ann") {
		t.Errorf("ann got %q", line)
	}
	if until, ends := h.person.phonesUntil(whose); !ends || time.Now().Before(until) {
		t.Errorf("it would still ring, until %v", until)
	}
	// She signs in on the page, and the same phone goes on.
	answer(t, h.person, comes("grace"), "GET", "/api/v1/people", "", 200, nil)
	asks("GET", "/api/v1/chats", "", 200)

	if usual := (&Server{}); usual.phoneLasts() != 72*time.Hour || !strings.Contains(usual.openThePage(), "for 3 days") {
		t.Errorf("%v: %s", usual.phoneLasts(), usual.openThePage())
	}
}

// What a phone has open ends with the time that it counts for.
func TestTheStreamOfAPhoneEndsToo(t *testing.T) {
	s, _, _ := bareServer(t)
	_, comes := atACompany(t, s, "ada")
	s.PhoneLasts = 1500 * time.Millisecond
	answer(t, s, comes("ada"), "GET", "/api/v1/people", "", 200, nil)
	until, _ := s.phonesUntil("")
	ctx, stop := context.WithDeadline(t.Context(), until)
	defer stop()
	w := httptest.NewRecorder()
	began := time.Now()
	untilOver(w, httptest.NewRequest(http.MethodGet, "/", nil), ctx, func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() })
	if took := time.Since(began); took > 5*time.Second {
		t.Errorf("it ended after %v", took)
	}
}

// On a PC no company says who comes in, so a phone there has no end of its own.
func TestAPhoneOnAPCHasNoEnd(t *testing.T) {
	s, _, _ := bareServer(t)
	onAPC(t, s)
	s.PhoneLasts = time.Nanosecond
	if until, ends := s.phonesUntil(""); ends {
		t.Errorf("it ends at %v", until)
	}
}

type quiet struct{}

func (quiet) State(string, string) {}
func (quiet) Event(string, string) {}

// ─── who the first person is ─────────────────────────────────────

func TestNobodyGetsWhatWasThereBeforeByBeingFirst(t *testing.T) {
	h := &twoPeople{aboveAll: newAboveAll(t)}
	h.can.Store(true)
	eventually(t, "Agenity is there", h.rt.HasItself)
	h.writesTo(runtime.Itself, "my secret plan")
	h.hears("[the person] my secret plan")
	h.ends("I keep it.")
	issuer, key := issuertest.New(t)
	dir := t.TempDir()
	company, err := auth.NewOIDCProvider(issuer.URL, issuertest.Client, "")
	h.works("the company", err)
	h.person.Company = company
	starts := func(names string) {
		t.Helper()
		if h.person.People, err = people.Open(dir, names); err != nil {
			t.Fatal(err)
		}
		h.rt.KnowPeople(h.person.People)
		h.person.People.Hears(func(c people.Change) { h.rt.WasFirst(c.Left); h.rt.IsFirstNow(c.Was) })
	}
	comes := func(subject string, more map[string]any) string { return key.Sign(t, nil, issuer.Says(subject, more)) }

	starts("")
	if says := h.person.NobodyFirst(); !strings.Contains(says, "AGENITY_FIRST_PERSON") {
		t.Errorf("the start says %q", says)
	}
	for route := range whoMay { // nothing of before is shown, on no way
		r := asIn(route)
		r.Header.Set("Authorization", "Bearer "+comes("eve", nil))
		w := httptest.NewRecorder()
		h.person.Handler().ServeHTTP(w, r)
		if whoMay[route] != anybody && w.Code != http.StatusForbidden || strings.Contains(w.Body.String(), "secret plan") {
			t.Errorf("%s: %d %.100s", route, w.Code, w.Body)
		}
	}
	var no struct {
		Error  string
		Closed bool
	}
	answer(t, h.person, comes("eve", nil), "GET", "/api/v1/people", "", 403, &no)
	if !no.Closed || !strings.Contains(no.Error, "nobody has said yet whose it is") {
		t.Errorf("the page reads %+v", no)
	}
	if n := len(h.person.People.List()); n != 1 {
		t.Errorf("%d people are written down", n)
	}

	// With the setting: first Ada comes before her address was checked, talks, and then with it checked.
	starts("ada@example.org")
	if says := h.person.NobodyFirst(); says != "" {
		t.Errorf("the start says %q", says)
	}
	early := func() string { return comes("ada", map[string]any{"email_verified": false}) }
	same(t, "before it was checked", h.sees(early(), runtime.Itself))
	h.writes(early(), runtime.Itself, "is somebody there?")
	h.hears("[the person] is somebody there?")
	h.ends("Yes.")
	ada := func() string { return comes("ada", nil) }
	same(t, "all that is hers", h.sees(ada(), runtime.Itself), "I: my secret plan", "Agenity: I keep it.", "I: is somebody there?", "Agenity: Yes.")

	// The setting names Eve now. She does not read what Ada has said, and Ada keeps it.
	starts("eve")
	eve := func() string { return comes("eve", nil) }
	if got := h.sees(eve(), runtime.Itself); slices.ContainsFunc(got, func(line string) bool { return strings.Contains(line, "somebody there") }) {
		t.Errorf("Eve reads %q", got)
	}
	if got := h.sees(ada(), runtime.Itself); !slices.Contains(got, "I: is somebody there?") {
		t.Errorf("Ada reads only %q", got)
	}
	var is struct{ Me struct{ First bool } }
	if answer(t, h.person, eve(), "GET", "/api/v1/people", "", 200, &is); !is.Me.First {
		t.Error("Eve is not the first person")
	}
}

// On a new one the first who comes is the first person, as before, also after the program was started again without anybody.
func TestANewAgenityBelongsToTheFirstWhoComes(t *testing.T) {
	s, _, _ := bareServer(t)
	_, comes := atACompany(t, s, "")
	if s.usedBefore() || s.NobodyFirst() != "" {
		t.Errorf("a new one counts as used: %s", s.NobodyFirst())
	}
	var is struct {
		Me    struct{ First bool }
		Found bool
	}
	if answer(t, s, comes("ada"), "GET", "/api/v1/people", "", 200, &is); !is.Me.First || !is.Found {
		t.Errorf("%+v", is)
	}
}

// Each of these belongs to somebody.
func TestWhatCountsAsUsedBefore(t *testing.T) {
	for what, do := range map[string]func(t *testing.T, s *Server, state string){
		"a finished setup": func(t *testing.T, s *Server, _ string) {
			finished := true
			if err := s.rt.ChangeSetup(nil, nil, &finished, nil, nil); err != nil {
				t.Fatal(err)
			}
		},
		"a subscription": func(t *testing.T, _ *Server, state string) { signedInTo(t, state, "work") },
		"a project": func(t *testing.T, s *Server, _ string) {
			if _, _, err := s.rt.CreateTeam("shop", "", ""); err != nil {
				t.Fatal(err)
			}
		},
		"a key": func(t *testing.T, s *Server, state string) {
			v, err := vault.Open(filepath.Join(state, "vault.json"))
			if err == nil {
				s.Vault = v
				_, err = v.Set("", "custom", "x", "", "made-up")
			}
			if err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(what, func(t *testing.T) {
			s, _, state := bareServer(t)
			_, comes := atACompany(t, s, "")
			do(t, s, state)
			answer(t, s, comes("eve"), "GET", "/api/v1/people", "", 403, nil)
		})
	}
}

// ─── a voice belongs to whoever has connected it ─────────────────

func TestNobodyTakesTheVoiceOfSomebodyElse(t *testing.T) {
	h := theTwo(t, "link")
	v, err := vault.Open(filepath.Join(t.TempDir(), "vault.json"))
	h.works("the vault", err)
	h.person.Vault = v
	h.rt.SetVault(keysOf{v})
	own := func(address, ear, key string) string {
		b, _ := json.Marshal(map[string]any{"listen": map[string]string{"voice": "own", "place": "service"}, "speak": map[string]string{"voice": "browser", "place": "browser"},
			"own": map[string]string{"address": address, "listen": ear, "key": key}})
		return string(b)
	}
	const at, elsewhere = "http://127.0.0.1:9/v1", "http://127.0.0.1:10/v1"
	list := func(token string) (all []struct{ ID, Owner string }) {
		answer(t, h.person, token, "GET", "/api/v1/vault", "", 200, &all)
		return all
	}
	answer(t, h.person, h.ada(), "PUT", "/api/v1/voice", own(at, "ear", "made-up-of-ada"), 200, nil)
	adas := list(h.ada())
	if len(adas) != 1 || adas[0].Owner != "" || list(h.grace())[0].Owner != "Ada" {
		t.Fatalf("%+v, for Grace %+v", adas, list(h.grace()))
	}
	// Another key, another address, and only another model: each of them would take it from her.
	for what, body := range map[string]string{"her key": own(at, "ear", "made-up-of-grace"), "another address": own(elsewhere, "ear", "made-up-of-grace"),
		"another address without a key": own(elsewhere, "ear", ""), "another model": own(at, "other-ear", "")} {
		var no struct{ Error string }
		answer(t, h.person, h.grace(), "PUT", "/api/v1/voice", body, 403, &no)
		if !strings.HasPrefix(no.Error, "Ada has connected the own voice that is here") {
			t.Errorf("%s: %s", what, no.Error)
		}
	}
	if key, err := v.GetValue(adas[0].ID); err != nil || key != "made-up-of-ada" || h.rt.OwnVoice().Address != at || h.rt.OwnVoice().Listen != "ear" {
		t.Errorf("Ada's voice is %+v now, %v", h.rt.OwnVoice(), err)
	}
	// The same as it is, and only another choice of what is there: Grace can do that.
	answer(t, h.person, h.grace(), "PUT", "/api/v1/voice", own(at, "ear", ""), 200, nil)

	// Ada takes hers away, and then there is room for that of Grace, who can take it away herself.
	answer(t, h.person, h.ada(), "DELETE", "/api/v1/vault/"+adas[0].ID, "", 200, nil)
	answer(t, h.person, h.grace(), "PUT", "/api/v1/voice", own(at, "ear", "made-up-of-grace"), 200, nil)
	hers := list(h.grace())
	if len(hers) != 1 || hers[0].Owner != "" || list(h.ada())[0].Owner != "Grace" {
		t.Fatalf("%+v", hers)
	}
	// Ada is the first person, and cannot either, as long as Grace is here.
	answer(t, h.person, h.ada(), "PUT", "/api/v1/voice", own(at, "ear", "made-up-of-ada"), 403, nil)
	answer(t, h.person, h.ada(), "DELETE", "/api/v1/people/"+h.graceID, "", 200, nil)
	answer(t, h.person, h.ada(), "PUT", "/api/v1/voice", own(at, "ear", "made-up-of-ada"), 200, nil)
	if all := list(h.ada()); len(all) != 2 || h.rt.OwnVoice().KeyID == hers[0].ID {
		t.Errorf("it is written over the key of Grace, or not used: %+v", all)
	}
}

// The account that pays for a voice, in the same way: each person has their own, and it is noted whose it is.
func TestTheAccountForAVoiceBelongsToWhoeverConnectedIt(t *testing.T) {
	h := theTwo(t, "link")
	v, err := vault.Open(filepath.Join(t.TempDir(), "vault.json"))
	h.works("the vault", err)
	h.person.Vault = v
	h.rt.SetVault(keysOf{v})
	var n atomic.Int32
	grid := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/device/code" {
			_, _ = fmt.Fprint(w, `{"device_code":"d","user_code":"ABCD","verification_uri":"https://grid.example/yes","verification_uri_complete":"https://grid.example/yes","interval":1,"expires_in":60}`)
			return
		}

		_, _ = fmt.Fprintf(w, `{"access_token":"grid-key-%d"}`, n.Add(1))
	}))
	defer grid.Close()
	dir := t.TempDir()
	h.works("the register", os.WriteFile(filepath.Join(dir, "better.yaml"), []byte("version: agenity.org/v1\nkind: voice\nid: better\nname: Natural voice\nabout: Better.\nspeaks: {model: mouth, voices: [anna]}\nat: [{place: iogrid, address: \""+grid.URL+"\", account: iogrid-api, connect: \""+grid.URL+"/device\", scope: ai}]\n"), 0o600))
	t.Setenv("CHEPHERD_REGISTER_DIR", dir)
	connects := func(token string, keys int) {
		t.Helper()
		answer(t, h.person, token, "POST", "/api/v1/voice/connect", `{"voice":"better","place":"iogrid"}`, 200, nil)
		was := n.Load()
		eventually(t, "the account is there", func() bool {
			all := v.ListByProvider("iogrid-api")
			return n.Load() > was && len(all) == keys && slices.ContainsFunc(all, func(k vault.CredMeta) bool {
				key, _ := v.GetValue(k.ID)
				return key == fmt.Sprintf("grid-key-%d", n.Load())
			})
		})
	}
	connects(h.ada(), 1)
	connects(h.grace(), 2) // hers beside that of Ada
	connects(h.grace(), 2) // and then in the place of her own
	whose := map[string]int{}
	for _, k := range v.ListByProvider("iogrid-api") {
		whose[h.person.whose(people.Subscription, k.ID)]++
	}
	if whose[""] != 1 || whose[h.graceID] != 1 {
		t.Errorf("the accounts belong to %v", whose)
	}
}

// ─── subscriptions, over the page ────────────────────────────────

func TestOnlyWhoeverConnectedASubscriptionLendsIt(t *testing.T) {
	s, _ := claudeServer(t, "sleep 60")
	comesIn := onAPC(t, s)
	grace, graceID := comesIn("Grace")
	eve, _ := comesIn("Eve")
	for _, id := range []string{"adas", "graces"} {
		signedInTo(t, s.rt.StateDir(), id)
	}
	if err := s.People.Own(people.Subscription, "graces", graceID); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.rt.CreateTeam("shop", "", ""); err != nil {
		t.Fatal(err)
	}
	const lent = "/api/v1/claude-accounts/graces/lent/shop"
	for who, token := range map[string]string{"Ada": firstToken, "Eve": eve} {
		for _, one := range []struct{ method, path, body string }{{"PUT", lent, ""}, {"DELETE", lent, ""}, {"PATCH", "/api/v1/claude-accounts/graces", `{"use":"self"}`}, {"PATCH", "/api/v1/claude-accounts/graces", `{"name":"mine"}`},
			{"POST", "/api/v1/claude-accounts/graces/hand-over", "{}"}, {"DELETE", "/api/v1/claude-accounts/graces", ""}, {"POST", "/api/v1/claude-logins", `{"account":"graces"}`}} {
			if w := answer(t, s, token, one.method, one.path, one.body, 403, nil); !strings.Contains(w.Body.String(), "Somebody else has connected this one") {
				t.Errorf("%s, %s %s: %s", who, one.method, one.path, w.Body)
			}
		}
	}
	starts := func(token, name, team string) *httptest.ResponseRecorder {
		b, _ := json.Marshal(map[string]any{"name": name, "agent": "claude-code", "cwd": t.TempDir(), "team": team, "claude_token_id": "graces"})
		t.Cleanup(func() { _ = s.rt.Stop(name) })
		return answer(t, s, token, "POST", "/api/v1/sessions", string(b), 0, nil)
	}
	if w := starts(eve, "one", "shop"); w.Code != 403 || !strings.Contains(w.Body.String(), "This subscription belongs to somebody else") {
		t.Errorf("Eve names it: %d %s", w.Code, w.Body)
	}
	answer(t, s, grace, "PUT", lent, "", 200, nil)
	var seen struct {
		Lent   map[string][]string
		Owners map[string]string
		Yours  []string
		Rules  bool
	}
	answer(t, s, eve, "GET", "/api/v1/claude-accounts", "", 200, &seen)
	if !slices.Equal(seen.Lent["graces"], []string{"shop"}) || seen.Owners["graces"] != "Grace" || len(seen.Yours) > 0 || seen.Rules {
		t.Errorf("Eve sees %+v", seen)
	}
	var list struct{ Events []runtime.Event }
	answer(t, s, eve, "GET", "/api/v1/events", "", 200, &list)
	if !slices.ContainsFunc(list.Events, func(e runtime.Event) bool {
		return e.Kind == "subscription_lent" && e.By == "Grace" && strings.Contains(e.Body, "shop")
	}) {
		t.Errorf("the project does not say who has lent it: %+v", list.Events)
	}
	if w := starts(eve, "two", "shop"); w.Code/100 != 2 {
		t.Errorf("Eve in the project that has it: %d %s", w.Code, w.Body)
	}
	if w := starts(eve, "three", "other"); w.Code != 403 {
		t.Errorf("Eve in another project: %d %s", w.Code, w.Body)
	}
	// What an agent can run on, as the page shows it: what is theirs, and what is lent to this project.
	offers := func(token, team string) bool {
		w := answer(t, s, token, "GET", "/api/v1/register?team="+url.QueryEscape(team), "", 200, nil)
		return strings.Contains(w.Body.String(), `"graces"`)
	}
	if !offers(eve, "shop") || offers(eve, "other") || offers(firstToken, "") || !offers(grace, "other") {
		t.Errorf("offered: Eve in the shop %v, elsewhere %v, Ada %v, Grace %v", offers(eve, "shop"), offers(eve, "other"), offers(firstToken, ""), offers(grace, "other"))
	}
	answer(t, s, grace, "DELETE", lent, "", 200, nil)
	if w := starts(eve, "four", "shop"); w.Code != 403 {
		t.Errorf("after Grace has taken it back: %d %s", w.Code, w.Body)
	}
	// The first person takes away what somebody has left, and only then.
	answer(t, s, firstToken, "DELETE", "/api/v1/people/"+graceID, "", 200, nil)
	answer(t, s, eve, "DELETE", "/api/v1/claude-accounts/graces", "", 403, nil)
	answer(t, s, firstToken, "PATCH", "/api/v1/claude-accounts/graces", `{"use":"self"}`, 403, nil)
	if err := s.rt.Stop("two"); err != nil { // else it leaves the subscription at the next look at the shifts
		t.Fatal(err)
	}
	answer(t, s, firstToken, "DELETE", "/api/v1/claude-accounts/graces", "", 200, nil)
}

// What somebody does to an agent of all, everybody learns with their name. And who has written the general rules says who
// asks, never the body.
func TestWhoDidSomethingToAnAgent(t *testing.T) {
	h := theTwo(t, "link")
	h.can.Store(true)
	h.asked("ann", "shop", "tech-lead")
	h.asked("bob", "shop", "qa-engineer")
	do := func(token, method, path, body string) {
		t.Helper()
		if w := answer(t, h.person, token, method, path, body, 0, nil); w.Code != 200 {
			t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body)
		}
	}
	last := func(kind, by string) {
		t.Helper()
		var list struct{ Events []runtime.Event }
		answer(t, h.person, h.ada(), "GET", "/api/v1/events?limit=500", "", 200, &list)
		i := slices.IndexFunc(list.Events, func(e runtime.Event) bool { return e.Kind == kind && e.By == by })
		if i < 0 {
			t.Errorf("nobody learns that %q did it: %s in %+v", by, kind, list.Events)
		}
	}
	do(h.grace(), "POST", "/api/v1/sessions/ann/rename", `{"new_name":"eva"}`)
	last("agent_renamed", "Grace")
	do(h.grace(), "POST", "/api/v1/sessions/eva/poke-prompt", `{"prompt":"Be brief."}`)
	last("prompt_poke", "Grace")
	do(h.grace(), "POST", "/api/v1/sessions/eva/pause", `{"paused":true}`)
	last("agent_paused", "Grace")
	do(h.grace(), "POST", "/api/v1/sessions/eva/pause", `{"paused":false}`)
	last("agent_resumed", "Grace")
	do(h.grace(), "POST", "/api/v1/sessions/eva/restart", `{}`)
	last("agent_restart", "Grace")
	do(h.grace(), "POST", "/api/v1/sessions/eva/stop", `{}`)
	last("agent_stopped", "Grace")
	do(h.grace(), "POST", "/api/v1/sessions/eva/start", `{}`)
	last("agent_came_back", "Grace")
	do(h.grace(), "DELETE", "/api/v1/sessions/eva", ``)
	last("agent_removed", "Grace")
	do(h.ada(), "POST", "/api/v1/sessions/bob/rename", `{"new_name":"tom"}`)
	last("agent_renamed", "") // herself
	do(h.grace(), "PUT", "/api/v1/canon", `{"body":"Be kind.","updated_by":"Ada"}`)
	var rules struct {
		UpdatedBy string `json:"updated_by"`
	}
	answer(t, h.person, h.ada(), "GET", "/api/v1/canon", "", 200, &rules)
	if rules.UpdatedBy != "Grace" {
		t.Errorf("%q has written them", rules.UpdatedBy)
	}
}

// The first person can make a link for somebody and come in as them. So everybody sees where they are signed in, and with
// whose link, and ends what is not theirs (docs/adr/0029, 3).
func TestSomebodySeesWhoCameInAsThem(t *testing.T) {
	s, _, _ := bareServer(t)
	comesIn := onAPC(t, s)
	grace, graceID := comesIn("Grace")
	eve, _ := comesIn("Eve")
	browsers := func(token string) []seenBrowser {
		t.Helper()
		var got struct{ Browsers []seenBrowser }
		answer(t, s, token, "GET", "/api/v1/people", "", 200, &got)
		return got.Browsers
	}
	var link struct{ Code string }
	answer(t, s, firstToken, "POST", "/api/v1/people/links", `{"for":"`+graceID+`"}`, 201, &link)
	r := httptest.NewRequest("POST", comeInAt, strings.NewReader(`{"code":"`+link.Code+`"}`))
	r.Header.Set("X-Agenity-Page", "1")
	r.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/143.0.0.0 Safari/537.36")
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, r)
	var as struct{ Token, ID string }
	if err := json.Unmarshal(w.Body.Bytes(), &as); err != nil || as.ID != graceID {
		t.Fatalf("Ada as Grace: %d %s", w.Code, w.Body)
	}
	other := func(token string) (seenBrowser, bool) {
		t.Helper()
		all := browsers(token)
		i := slices.IndexFunc(all, func(b seenBrowser) bool { return !b.Me })
		if len(all) != 2 || i < 0 {
			t.Fatalf("the browsers of Grace are %+v", all)
		}
		return all[i], all[i].New
	}
	if b, isNew := other(grace); !isNew || b.By != "The first person" && b.By != s.People.NameOf(s.People.First()) || b.What != "Chrome on Windows" {
		t.Errorf("Grace sees %+v", b)
	}
	// Whoever came in as Grace cannot take the word away from her.
	answer(t, s, as.Token, "PATCH", "/api/v1/people/me", `{"browsers":true}`, 200, nil)
	b, isNew := other(grace)
	if !isNew {
		t.Error("the other browser has taken the word away")
	}
	answer(t, s, grace, "PATCH", "/api/v1/people/me", `{"browsers":true}`, 200, nil)
	if _, isNew := other(grace); isNew {
		t.Error("Grace has read it, and it goes on")
	}
	// Nobody else sees or ends them, the first person neither.
	for who, token := range map[string]string{"Ada": firstToken, "Eve": eve} {
		if slices.ContainsFunc(browsers(token), func(is seenBrowser) bool { return is.ID == b.ID }) {
			t.Errorf("%s sees a browser of Grace", who)
		}
		answer(t, s, token, "DELETE", "/api/v1/people/browsers/"+b.ID, "", 404, nil)
	}
	answer(t, s, as.Token, "GET", "/api/v1/people", "", 200, nil)
	answer(t, s, grace, "DELETE", "/api/v1/people/browsers/"+b.ID, "", 200, nil)
	answer(t, s, as.Token, "GET", "/api/v1/people", "", 401, nil)
	answer(t, s, grace, "DELETE", "/api/v1/people/browsers/"+b.ID, "", 404, nil)
	if all := browsers(grace); len(all) != 1 || !all[0].Me {
		t.Errorf("after it: %+v", all)
	}
}

// Where a company signs people in, it says where they are signed in, and Agenity claims nothing.
func TestACompanyKnowsTheBrowsersItself(t *testing.T) {
	s, _, _ := bareServer(t)
	_, comes := atACompany(t, s, "ada")
	var got struct {
		How      string
		Browsers []seenBrowser
	}
	answer(t, s, comes("ada"), "GET", "/api/v1/people", "", 200, &got)
	if got.How != "company" || got.Browsers == nil || len(got.Browsers) > 0 {
		t.Errorf("%+v", got)
	}
}

// What somebody has left the first person may take away, so the page has to know which: a button that only gets a
// refusal is none, and one that is missing leaves it here for ever.
func TestThePageKnowsWhatSomebodyHasLeft(t *testing.T) {
	s, _ := claudeServer(t, "sleep 60")
	comesIn := onAPC(t, s)
	_, graceID := comesIn("Grace")
	eve, _ := comesIn("Eve")
	signedInTo(t, s.rt.StateDir(), "graces")
	key, err := s.Vault.Set("", "zai", "her plan", "", "made-up")
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"graces", key} {
		if err := s.People.Own(people.Subscription, id, graceID); err != nil {
			t.Fatal(err)
		}
	}
	left := func(token string) (accounts []string, keys int) {
		t.Helper()
		var a struct{ Left []string }
		answer(t, s, token, "GET", "/api/v1/claude-accounts", "", 200, &a)
		var all []struct {
			Owner string
			Left  bool
		}
		answer(t, s, token, "GET", "/api/v1/vault", "", 200, &all)
		for _, k := range all {
			if k.Left {
				keys++
			}
		}
		return a.Left, keys
	}
	if a, k := left(firstToken); len(a) > 0 || k > 0 {
		t.Errorf("Grace is here, and Ada may take away %v and %d keys", a, k)
	}
	answer(t, s, firstToken, "DELETE", "/api/v1/people/"+graceID, "", 200, nil)
	if a, k := left(firstToken); !slices.Equal(a, []string{"graces"}) || k != 1 {
		t.Errorf("Grace is out, and Ada may take away %v and %d keys", a, k)
	}
	if a, k := left(eve); len(a) > 0 || k > 0 {
		t.Errorf("Eve may take away %v and %d keys", a, k)
	}
}
