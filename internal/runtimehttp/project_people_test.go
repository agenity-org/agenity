package runtimehttp

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/agenity-org/agenity/internal/a2a"
	"github.com/agenity-org/agenity/internal/people"
	"github.com/agenity-org/agenity/internal/persistence"
	"github.com/agenity-org/agenity/internal/rights"
	"github.com/agenity-org/agenity/internal/runtime"
)

// Letting people into a project and letting them go (docs/adr/0062). Ada is the first person. The shop is hers and the bakery
// is of Grace, and neither is in the project of the other one before somebody lets them in.

func ownProjects(t *testing.T, how string) *twoPeople {
	t.Helper()
	h := theTwo(t, how)
	h.apart = true
	h.can.Store(true)
	h.starts("", "shop", "ann", map[string]any{"roles": []string{"tech-lead"}, "goal": "Sell socks"})
	h.starts(h.graceID, "bakery", "cat", map[string]any{"roles": []string{"tech-lead"}, "goal": "Bake rolls", "cwd": filepath.Join(h.repos, "b")})
	return h
}

func (h *twoPeople) adaID() string {
	h.t.Helper()
	var is struct{ Me struct{ ID string } }
	answer(h.t, h.person, h.ada(), "GET", "/api/v1/people", "", 200, &is)
	return is.Me.ID
}

// peopleOfProject is what this person sees of the people of a project.
type peopleOfProject struct {
	May                   string
	Can                   []string
	People, Asked, Others []struct{ ID, Name, Mail, May, By string }
	Looks                 []struct{ Name, Why string }
	Changes               []struct{ Name, Who, Now string }
	How                   string
	PassOn                bool `json:"pass_on"`
}

func (h *twoPeople) in(token, project string) (is peopleOfProject) {
	h.t.Helper()
	answer(h.t, h.person, token, "GET", "/api/v1/teams/"+project+"/people", "", 200, &is)
	return is
}

func (h *twoPeople) asksToLet(token, project string, who map[string]string, code int) string {
	h.t.Helper()
	b, _ := json.Marshal(who)
	return answer(h.t, h.person, token, "POST", "/api/v1/teams/"+project+"/people", string(b), code, nil).Body.String()
}

// projects are those that somebody sees, and what they may do there.
func (h *twoPeople) projects(token string) map[string]string {
	h.t.Helper()
	var got struct {
		Rights map[string]struct{ May string }
	}
	answer(h.t, h.person, token, "GET", "/api/v1/teams", "", 200, &got)
	all := map[string]string{}
	for name, is := range got.Rights {
		all[name] = is.May
	}
	return all
}

// The names of projects and agents are one list, so somebody hears that a name is taken. They hear nothing else about it.
func TestTheNameOfAProjectIsTaken(t *testing.T) {
	h := ownProjects(t, "link")
	for _, one := range []struct{ method, path, body string }{
		{"POST", "/api/v1/teams", `{"name":"shop"}`},
		{"PATCH", "/api/v1/teams/bakery", `{"new_name":"shop"}`},
		{"POST", "/api/v1/sessions", `{"name":"dan","agent":"sovereign-shell","team":"shop","goal":"x"}`},
	} {
		w := answer(t, h.person, h.grace(), one.method, one.path, one.body, 409, nil)
		for _, word := range []string{"Ada", "socks", "sovereign", "tech-lead", "first person"} {
			if strings.Contains(w.Body.String(), word) {
				t.Errorf("%s %s %s says %q: %s", one.method, one.path, one.body, word, w.Body)
			}
		}
	}
	// An agent of others is a name that is taken, whatever that one does now.
	answer(t, h.person, h.grace(), "POST", "/api/v1/sessions", `{"name":"dan","agent":"sovereign-shell","team":"bakery"}`, 201, nil) // in a folder that Agenity makes for it
	h.container()
	taken := func() {
		t.Helper()
		for path, body := range map[string]string{"/api/v1/sessions": `{"name":"ann","agent":"sovereign-shell","team":"bakery"}`, "/api/v1/sessions/cat/rename": `{"new_name":"ann"}`} {
			r := httptest.NewRequest("POST", path, strings.NewReader(body))
			r.Header.Set("Authorization", "Bearer "+h.grace())
			w := httptest.NewRecorder()
			if h.person.Handler().ServeHTTP(w, r); w.Code < 400 || !strings.Contains(w.Body.String(), `the name \"ann\" is taken. Choose another one`) {
				t.Errorf("POST %s: %d %s", path, w.Code, w.Body)
			}
		}
	}
	taken()
	answer(t, h.person, h.ada(), "POST", "/api/v1/sessions/ann/stop", "", 200, nil)
	eventually(t, "ann has stopped", func() bool { sess, _ := h.rt.Get("ann"); return sess == nil })
	taken()
	if got := h.projects(h.grace()); len(got) != 1 || got["bakery"] != "owns" {
		t.Errorf("Grace has %v", got)
	}
	if got := h.projects(h.ada()); len(got) != 1 || got["shop"] != "owns" {
		t.Errorf("Ada has %v", got)
	}
}

// The person whose Agenity this is sees that there is another project and who owns it. Reading what is said in it is a deliberate
// act for a while, with a reason, and its owner hears of it.
func TestTheFirstPersonLooksIntoAProject(t *testing.T) {
	h := ownProjects(t, "link")
	h.writes(h.grace(), "cat", "The rolls are for the walrus.")
	reads := func(want int) string {
		t.Helper()
		return answer(t, h.person, h.ada(), "GET", "/api/v1/chats/cat/messages", "", want, nil).Body.String()
	}
	var no struct{ Look string }
	if err := json.Unmarshal([]byte(reads(403)), &no); err != nil || no.Look != "bakery" {
		t.Errorf("Ada is not told that she can look into it: %+v, %v", no, err)
	}
	var list struct {
		Elsewhere []struct {
			Name   string
			Owners []string
		}
	}
	answer(t, h.person, h.ada(), "GET", "/api/v1/teams", "", 200, &list)
	if len(list.Elsewhere) != 1 || list.Elsewhere[0].Name != "bakery" || !slices.Equal(list.Elsewhere[0].Owners, []string{"Grace"}) {
		t.Errorf("the list of the others: %+v", list.Elsewhere)
	}
	if w := answer(t, h.person, h.grace(), "GET", "/api/v1/teams", "", 200, nil); strings.Contains(w.Body.String(), "shop") {
		t.Errorf("Grace sees the project of Ada in the list: %s", w.Body)
	}

	const open = "/api/v1/teams/bakery/open"
	answer(t, h.person, h.grace(), "POST", "/api/v1/teams/shop/open", `{"why":"I want to"}`, 403, nil)
	answer(t, h.person, h.ada(), "POST", open, `{"why":"  "}`, 400, nil)
	reads(403)
	var until struct{ Until time.Time }
	answer(t, h.person, h.ada(), "POST", open, `{"why":"The bill is wrong."}`, 200, &until)
	if left := time.Until(until.Until); left < 50*time.Minute || left > time.Hour {
		t.Errorf("it is open for %s", left)
	}
	if !strings.Contains(reads(200), "walrus") {
		t.Error("she looks into it and reads nothing")
	}
	// Reading is all.
	for _, one := range []struct{ method, path, body string }{
		{"POST", "/api/v1/chats/cat/messages", `{"body":"Bake bread."}`},
		{"POST", "/api/v1/teams/bakery/messages", `{"body":"Bake bread."}`},
		{"POST", "/api/v1/sessions/cat/pause", `{"paused":true}`},
		{"PATCH", "/api/v1/teams/bakery", `{"new_name":"mine"}`},
		{"DELETE", "/api/v1/teams/bakery", ""},
	} {
		answer(t, h.person, h.ada(), one.method, one.path, one.body, 403, nil)
	}
	if got := h.asksToLet(h.ada(), "bakery", map[string]string{"who": h.adaID(), "may": "owns"}, 403); !strings.Contains(got, "Only Grace can do that") {
		t.Errorf("she makes herself the owner, and hears %s", got)
	}
	want := "Ada, whose Agenity this is, looks into your project bakery for an hour. Why: The bill is wrong."
	if got := h.lines(h.grace()); !slices.Contains(got, want) {
		t.Errorf("Grace reads %q, want %q", got, want)
	}
	if got := h.in(h.grace(), "bakery").Looks; len(got) != 1 || got[0].Name != "Ada" || got[0].Why != "The bill is wrong." {
		t.Errorf("it is noted as %+v", got)
	}

	// When Grace does not use this Agenity any more, Ada makes somebody else its owner, herself too.
	answer(t, h.person, h.ada(), "DELETE", "/api/v1/people/"+h.graceID, "", 200, nil)
	h.asksToLet(h.ada(), "bakery", map[string]string{"who": h.adaID(), "may": "orders"}, 409)
	h.asksToLet(h.ada(), "bakery", map[string]string{"who": h.adaID(), "may": "owns"}, 200)
	if got := h.projects(h.ada()); got["bakery"] != "owns" {
		t.Errorf("Ada has %v", got)
	}
}

// On a PC somebody is chosen who is here already, and gets one of three rights.
func TestTheThreeRightsOfAProject(t *testing.T) {
	h := ownProjects(t, "link")
	ada, grace := h.adaID(), h.graceID
	h.writes(h.ada(), "ann", "The socks are for the walrus.")
	h.asksToLet(h.grace(), "shop", map[string]string{"who": grace, "may": "owns"}, 404)
	h.asksToLet(h.ada(), "shop", map[string]string{"who": grace, "may": "all"}, 400)
	h.asksToLet(h.ada(), "shop", map[string]string{"who": "p-nobody", "may": "looks"}, 404)
	h.asksToLet(h.ada(), "shop", map[string]string{"mail": "grace@example.org", "may": "looks"}, 409)
	if is := h.in(h.ada(), "shop"); is.How != "choose" || len(is.Others) != 1 || is.Others[0].ID != grace {
		t.Errorf("whom Ada can let in: %+v", is)
	}

	// Who looks: reads all of it, and writes for the people of the project. No agent gets work from that.
	h.asksToLet(h.ada(), "shop", map[string]string{"who": grace, "may": "looks"}, 200)
	if got := h.lines(h.grace()); !slices.Contains(got, "Ada has let you into the project shop. You see all of it and can comment.") {
		t.Errorf("Grace reads %q", got)
	}
	if got := strings.Join(h.sees(h.grace(), "ann"), "\n"); !strings.Contains(got, "A message to ann") && !strings.Contains(got, "walrus") {
		t.Errorf("Grace looks, and sees %q", got)
	}
	answer(t, h.person, h.grace(), "POST", "/api/v1/chats/ann/messages", `{"body":"Sell hats."}`, 403, nil)
	for _, one := range []struct{ method, path, body string }{
		{"POST", "/api/v1/sessions/ann/pause", `{"paused":true}`}, {"DELETE", "/api/v1/sessions/ann", ""}, {"PATCH", "/api/v1/teams/shop", `{"new_name":"hats"}`},
		{"POST", "/api/v1/sessions", `{"name":"dan","agent":"sovereign-shell","team":"shop","goal":"x"}`}, {"DELETE", "/api/v1/teams/shop", ""},
	} {
		answer(t, h.person, h.grace(), one.method, one.path, one.body, 403, nil)
	}
	before := len(h.deliverer.Talked())
	answer(t, h.person, h.grace(), "POST", "/api/v1/teams/shop/messages", `{"body":"@ann these socks are green"}`, 201, nil)
	if got := h.deliverer.Talked(); len(got) != before {
		t.Errorf("a comment is given to an agent: %+v", got[before:])
	}
	if len(h.finds(h.ada(), "these socks are green")) == 0 {
		t.Error("Ada does not read the comment of Grace")
	}
	if is := h.in(h.grace(), "shop"); is.May != "looks" || slices.Contains(is.Can, "work.order") || len(is.People) != 2 || is.Others != nil || is.Changes != nil {
		t.Errorf("Grace, who looks, sees of the people: %+v", is)
	}
	h.asksToLet(h.grace(), "shop", map[string]string{"who": grace, "may": "orders"}, 403)

	// Who orders work: gives agents work, and lets nobody in.
	h.asksToLet(h.ada(), "shop", map[string]string{"who": grace, "may": "orders"}, 200)
	h.writes(h.grace(), "ann", "Sell hats.")
	h.asksToLet(h.grace(), "shop", map[string]string{"who": grace, "may": "owns"}, 403)
	answer(t, h.person, h.grace(), "DELETE", "/api/v1/teams/shop/people?who="+ada, "", 403, nil)

	// Who owns it does that too, and the last one stays.
	answer(t, h.person, h.ada(), "DELETE", "/api/v1/teams/shop/people?who="+ada, "", 409, nil)
	h.asksToLet(h.ada(), "shop", map[string]string{"who": ada, "may": "orders"}, 409)
	h.asksToLet(h.ada(), "shop", map[string]string{"who": grace, "may": "owns"}, 200)
	answer(t, h.person, h.grace(), "DELETE", "/api/v1/teams/shop/people?who="+ada, "", 200, nil)
	if got := h.projects(h.ada()); len(got) != 0 {
		t.Errorf("Ada, whom Grace has let go, has %v", got)
	}
	answer(t, h.person, h.ada(), "GET", "/api/v1/chats/ann/messages", "", 403, nil)
	if got := h.projects(h.grace()); got["shop"] != "owns" {
		t.Errorf("Grace has %v", got)
	}
	var said []string
	for _, c := range h.in(h.grace(), "shop").Changes {
		said = append(said, c.Who+" "+c.Name+" "+c.Now)
	}
	slices.Sort(said)
	same(t, "who changed what", said, "Ada Ada owns", "Ada Grace looks", "Ada Grace orders", "Ada Grace owns", "Grace Ada ")
	h.asksToLet(h.grace(), "bakery", map[string]string{"who": ada, "may": "orders"}, 200)
	answer(t, h.person, h.ada(), "DELETE", "/api/v1/teams/bakery/people?who="+ada, "", 200, nil) // everybody can go themselves
}

// At a company somebody is let in by their address. They are in the project when they sign in for the first time, and only when
// the company says that the address is theirs.
func TestSomebodyIsLetInByAddress(t *testing.T) {
	var comes func(string) string
	h := &twoPeople{aboveAll: newAboveAll(t, func(s *Server) { _, comes = atACompany(t, s, "ada") }), apart: true}
	h.ada, h.grace = func() string { return comes("ada") }, func() string { return comes("grace") }
	h.can.Store(true)
	h.adaID()
	h.starts("", "shop", "ann", map[string]any{"roles": []string{"tech-lead"}, "goal": "Sell socks"})

	h.asksToLet(h.ada(), "shop", map[string]string{"mail": "no address", "may": "orders"}, 400)
	if got := h.asksToLet(h.ada(), "shop", map[string]string{"mail": " Grace@Example.org ", "may": "orders"}, 200); !strings.Contains(got, `"waits":true`) {
		t.Errorf("she has not been here, and it says %s", got)
	}
	h.asksToLet(h.ada(), "shop", map[string]string{"mail": "eve@example.org", "may": "looks"}, 200)
	if is := h.in(h.ada(), "shop"); is.How != "address" || len(is.Asked) != 2 || len(is.People) != 1 {
		t.Errorf("before they come: %+v", is)
	}
	if got := h.projects(h.grace()); len(got) != 1 || got["shop"] != "orders" {
		t.Errorf("at her first sign-in Grace has %v", got)
	}
	answer(t, h.person, h.grace(), "GET", "/api/v1/people", "", 200, nil)
	var is struct{ Me struct{ ID string } }
	answer(t, h.person, h.grace(), "GET", "/api/v1/people", "", 200, &is)
	h.graceID = is.Me.ID
	if got := h.lines(h.grace()); !slices.Contains(got, "Person ada has let you into the project shop. You can order work there. It runs on what you have connected yourself.") {
		t.Errorf("Grace reads %q", got)
	}
	// Taken back before she came.
	answer(t, h.person, h.ada(), "DELETE", "/api/v1/teams/shop/people?mail=eve@example.org", "", 200, nil)
	if got := h.projects(comes("eve")); len(got) != 0 {
		t.Errorf("Eve is not asked in any more, and has %v", got)
	}
	// She is known here now, so her address lets her in at once.
	if got := h.asksToLet(h.ada(), "shop", map[string]string{"mail": "eve@example.org", "may": "looks"}, 200); !strings.Contains(got, `"waits":false`) {
		t.Errorf("Eve has been here, and it says %s", got)
	}
	if got := h.projects(comes("eve")); got["shop"] != "looks" {
		t.Errorf("Eve has %v", got)
	}
}

// Letting somebody go ends what they have open there at once, a terminal and what a stream still says, and nothing else.
func TestLettingGoEndsWhatIsOpen(t *testing.T) {
	h := ownProjects(t, "link")
	h.lets("shop", h.graceID, rights.Orders)
	door := httptest.NewServer(h.person.Handler())
	t.Cleanup(door.Close)
	opens := func(agent string) *websocket.Conn {
		t.Helper()
		conn, _, err := websocket.DefaultDialer.Dial(strings.Replace(door.URL, "http", "ws", 1)+"/api/v1/sessions/"+agent+"/attach?token="+h.grace(), nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = conn.Close() })
		return conn
	}
	over := func(conn *websocket.Conn) chan struct{} {
		ends := make(chan struct{})
		go func() {
			defer close(ends)
			for {
				if _, _, err := conn.ReadMessage(); err != nil {
					return
				}
			}
		}()
		return ends
	}
	isOver := func(what string, ends chan struct{}, want bool) {
		t.Helper()
		select {
		case <-ends:
			if !want {
				t.Errorf("%s ended", what)
			}
		case <-time.After(map[bool]time.Duration{true: 5 * time.Second, false: 300 * time.Millisecond}[want]):
			if want {
				t.Errorf("%s goes on", what)
			}
		}
	}
	shop, bakery := over(opens("ann")), over(opens("cat"))

	resp, err := http.Get(door.URL + "/api/v1/events/stream?token=" + h.grace())
	h.works("the stream", err)
	t.Cleanup(func() { _ = resp.Body.Close() })
	told := make(chan string, 200)
	go func() {
		for lines := bufio.NewScanner(resp.Body); lines.Scan(); {
			told <- lines.Text()
		}
		close(told)
	}()
	hears := func(word string, want bool) {
		t.Helper()
		for end := time.After(map[bool]time.Duration{true: 5 * time.Second, false: 500 * time.Millisecond}[want]); ; {
			select {
			case line, open := <-told:
				if !open {
					t.Fatal("the stream of all that happens ended")
				}
				if strings.Contains(line, word) {
					if !want {
						t.Errorf("the stream says %s", line)
					}
					return
				}
			case <-end:
				if want {
					t.Errorf("the stream never says %q", word)
				}
				return
			}
		}
	}
	says := func(agent, word string) {
		h.rt.RecordEvent(runtime.Event{Kind: "agent_paused", Actor: "runtime", Body: word, Meta: map[string]any{"name": agent}})
	}
	says("ann", "pelican")
	hears("pelican", true)

	// First she only looks: what she types is not work any more.
	h.lets("shop", h.graceID, rights.Looks)
	isOver("the terminal in which Grace could type", shop, true)
	looks := opens("ann")
	if err := looks.WriteMessage(websocket.BinaryMessage, []byte("cormorant\r")); err != nil {
		t.Fatal(err)
	}
	time.Sleep(300 * time.Millisecond)
	if sess, _ := h.rt.Get("ann"); strings.Contains(string(sess.RingSnapshot()), "cormorant") {
		t.Error("whoever only looks types into the terminal of an agent")
	}
	shop = over(looks)
	says("ann", "gannet")
	hears("gannet", true)

	answer(t, h.person, h.ada(), "DELETE", "/api/v1/teams/shop/people?who="+h.graceID, "", 200, nil)
	isOver("the terminal of the shop", shop, true)
	isOver("the terminal of her own project", bakery, false)
	says("ann", "flamingo")
	hears("flamingo", false)
	says("cat", "heron")
	hears("heron", true)
	for _, path := range []string{"/api/v1/chats/ann/messages", "/api/v1/sessions/ann/attach", "/api/v1/teams/shop/stream", "/api/v1/teams/shop/people"} {
		answer(t, h.person, h.grace(), "GET", path, "", 404, nil)
	}
}

// What an agent does runs on what its person has connected. Somebody else who orders work in the project takes it over with one
// act, and then it runs on theirs: their words are never paid by a plan of somebody else.
func TestTakingOverOverThePage(t *testing.T) {
	s, _ := claudeServer(t, "sleep 60")
	comesIn := onAPC(t, s)
	go s.rt.FollowShifts(t.Context())
	grace, graceID := comesIn("Grace")
	eve, eveID := comesIn("Eve")
	for _, id := range []string{"adas", "graces"} {
		signedInTo(t, s.rt.StateDir(), id)
	}
	if err := s.People.Own(people.Subscription, "graces", graceID); err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(map[string]any{"name": "ann", "agent": "claude-code", "cwd": t.TempDir(), "team": "shop", "claude_token_id": "adas"})
	w, r := httptest.NewRecorder(), httptest.NewRequest("POST", "/api/v1/sessions", bytes.NewReader(b))
	if s.sessionsRoot(w, r.WithContext(s.inNameOf(r.Context(), ""))); w.Code/100 != 2 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	t.Cleanup(func() { _ = s.rt.Stop("ann") })
	for who, may := range map[string]rights.Set{graceID: rights.Orders, eveID: rights.Looks} {
		if err := s.rt.Rights().Let("shop", rights.Who{Person: who, May: may}); err != nil {
			t.Fatal(err)
		}
	}
	var no struct {
		Error, Who string
		TakeOver   string `json:"take_over"`
	}
	answer(t, s, grace, "POST", "/api/v1/sessions/ann/poke-prompt", `{"prompt":"Be brief."}`, 409, &no)
	if no.TakeOver != "ann" || no.Who != "Ada" && no.Who != "The first person" {
		t.Errorf("Grace is told %+v", no)
	}
	const over = "/api/v1/sessions/ann/take-over"
	answer(t, s, eve, "POST", over, "", 403, nil)
	var took struct{ Agents []string }
	answer(t, s, grace, "POST", over, "", 200, &took)
	if !slices.Equal(took.Agents, []string{"ann"}) {
		t.Errorf("Grace has taken over %q", took.Agents)
	}
	eventually(t, "it works for Grace now", func() bool { return s.rt.GivesWork("ann", graceID) == nil })
	if err := s.rt.GivesWork("ann", ""); err == nil {
		t.Error("the words of Ada run on the subscription of Grace")
	}
	answer(t, s, firstToken, "POST", "/api/v1/sessions/ann/poke-prompt", `{"prompt":"Be brief."}`, 409, nil)
	account := func() string {
		var got struct {
			Accounts []struct {
				ID     string
				Agents []string
			}
		}
		answer(t, s, grace, "GET", "/api/v1/claude-accounts", "", 200, &got)
		for _, one := range got.Accounts {
			if slices.Contains(one.Agents, "ann") {
				return one.ID
			}
		}
		return ""
	}
	eventually(t, "it runs on the subscription of Grace", func() bool { return account() == "graces" })
	if w := answer(t, s, eve, "GET", "/api/v1/events", "", 200, nil); !strings.Contains(w.Body.String(), `"by":"Grace"`) {
		t.Errorf("the project does not say who has taken it over: %s", w.Body)
	}
}

// Who orders work in a project says which settings of its clone may run programs, and of no other folder.
func TestWhoTrustsAFolder(t *testing.T) {
	h := ownProjects(t, "link")
	clone, other := filepath.Join(h.rt.StateDir(), "workspaces", "shop-1"), filepath.Join(h.rt.StateDir(), "workspaces", "bakery-1")
	for dir, whose := range map[string][2]string{clone: {"shop", ""}, other: {"bakery", h.graceID}} {
		h.works("a clone for the project", h.rt.MayWorkIn(whose[0], whose[1], dir, ""))
		h.works("a clone", os.MkdirAll(dir, 0o700))
	}
	h.starts("", "shop", "bob", map[string]any{"cwd": clone})
	h.starts(h.graceID, "bakery", "dan", map[string]any{"cwd": other})
	trusts := func(dir string, code int) {
		t.Helper()
		b, _ := json.Marshal(map[string]string{"folder": dir})
		answer(t, h.person, h.grace(), "POST", "/api/v1/folders/trusted", string(b), code, nil)
	}
	trusts(clone, 403)
	trusts(filepath.Join(h.repos, "a"), 403)
	h.lets("shop", h.graceID, rights.Looks)
	trusts(clone, 403)
	h.lets("shop", h.graceID, rights.Orders)
	trusts(clone, 200)
	trusts(other, 200)
	var list struct{ Events []runtime.Event }
	answer(t, h.person, h.ada(), "GET", "/api/v1/events", "", 200, &list)
	if i := slices.IndexFunc(list.Events, func(e runtime.Event) bool { return e.Kind == "folder_trusted" }); i < 0 || list.Events[i].By != "Grace" {
		t.Errorf("nobody knows that it was Grace: %+v", list.Events)
	}
}

// An owner who is let go is out, whatever she asks for in that moment.
func TestAnOwnerWhoIsLetGoStaysOut(t *testing.T) {
	h := ownProjects(t, "link")
	for range 10 {
		h.lets("shop", h.graceID, rights.Owns)
		token, over := h.grace(), make(chan struct{})
		var all sync.WaitGroup
		for range 4 {
			all.Go(func() {
				for {
					select {
					case <-over:
						return
					default:
						h.asksAs(token, "POST", "/api/v1/teams/shop/people", `{"who":"`+h.graceID+`","may":"owns"}`)
					}
				}
			})
		}
		time.Sleep(10 * time.Millisecond)
		answer(t, h.person, h.ada(), "DELETE", "/api/v1/teams/shop/people?who="+h.graceID, "", 200, nil)
		time.Sleep(10 * time.Millisecond)
		close(over)
		all.Wait()
		if may := h.rt.Rights().Set("shop", h.graceID); may != rights.None {
			t.Fatalf("after Ada has let her go Grace has %q", may)
		}
	}
}

// asksAs is a call of somebody whatever the answer is.
func (h *twoPeople) asksAs(token, method, path, body string) (code int, says string) {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Header.Set("Authorization", "Bearer "+token)
	r.Header.Set("X-Agenity-Page", "1")
	w := httptest.NewRecorder()
	h.person.Handler().ServeHTTP(w, r)
	return w.Code, w.Body.String()
}

// The company has given an address to somebody else since then.
func TestAnAddressLetsInWhoeverHasItNow(t *testing.T) {
	h := ownProjects(t, "company")
	signs := func(who string) string {
		t.Helper()
		v, err := h.person.People.BySignIn(people.SignIn{Issuer: "https://company.example", Subject: who, Name: who, Mail: "desk@example.org", MailIsTheirs: true}, func() bool { return true })
		h.works(who, err)
		return v.Person
	}
	cat, dan := signs("cathy"), signs("daniel")
	h.asksToLet(h.ada(), "shop", map[string]string{"mail": "desk@example.org", "may": "orders"}, 200)
	if was, now := h.rt.Rights().Set("shop", cat), h.rt.Rights().Set("shop", dan); was != rights.None || now != rights.Orders {
		t.Errorf("who had the address before has %q, who has it now %q", was, now)
	}
}

// An account names its server. Whatever else somebody writes as the address of a repository is looked at like any address they
// type: the folders of this computer and the keys of its ssh are of whoever may use the computer.
func TestAnAccountOpensNoOtherWay(t *testing.T) {
	h := ownProjects(t, "link")
	dir := filepath.Join(h.rt.StateDir(), "workspaces", "plans")
	h.works("a folder", os.MkdirAll(dir, 0o755))
	gitIn(t, dir, "init", "-q", "-b", "main")
	gitIn(t, dir, "commit", "-q", "--allow-empty", "-m", "never pushed")
	bin, asked := t.TempDir(), filepath.Join(t.TempDir(), "asked")
	h.works("an ssh", os.WriteFile(filepath.Join(bin, "ssh"), []byte("#!/bin/sh\necho \"$*\" >> "+asked+"\nexit 1\n"), 0o755))
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))

	server := newPeopleHost(t, map[string]string{"word-g": "grace", "word-a": "ada"})
	connects := func(token, word string) string {
		var is struct{ ID string }
		answer(t, h.person, token, "POST", "/api/v1/git-providers", `{"kind":"gitea","repo_url":"`+server.url+`","token":"`+word+`"}`, 0, &is)
		return is.ID
	}
	begins := func(token, team, name, account, address string) (int, string) {
		b, _ := json.Marshal(map[string]string{"name": name, "agent": "sovereign-shell", "team": team, "provider_id": account, "clone_url": address})
		return h.asksAs(token, "POST", "/api/v1/sessions", string(b))
	}
	graces := connects(h.grace(), "word-g")
	for i, address := range []string{dir, "file://" + dir, "FILE://" + dir, "ext::cat " + dir, "git@git.example.org:ada/plans.git", "ssh://git@git.example.org/ada/plans.git", "http://169.254.169.254/ada/plans"} {
		name := fmt.Sprintf("gil-%d", i)
		if code, says := begins(h.grace(), "bakery", name, graces, address); code < 400 {
			t.Errorf("%s: %d %s", address, code, says)
		}
		if s, _ := h.rt.Get(name); s != nil {
			t.Errorf("%s: the agent is there", address)
		}
	}
	if b, err := os.ReadFile(asked); err == nil {
		t.Errorf("ssh was asked for somebody else: %s", b)
	}
	if code, says := begins(h.ada(), "shop", "al", connects(h.ada(), "word-a"), dir); code >= 300 {
		t.Errorf("whose computer it is: %d %s", code, says)
	}
}

// What an agent asks Agenity stays among the people of its project: each of them can have told it to ask, and reads the answer.
func TestWhatAnAgentAsksAgenityStaysInItsProject(t *testing.T) {
	h := ownProjects(t, "link")
	h.starts("", "shop", "bob", map[string]any{})
	h.starts("", "safe", "sam", map[string]any{"roles": []string{"tech-lead"}, "goal": "the code of the safe is 4711"})
	h.starts("", "", "rob", map[string]any{})
	asks := func(what string) (projects string) {
		t.Helper()
		h.aboveAll.writes("ann", runtime.Itself, what)
		h.hears("writes to you, and the person does not see it] " + what)
		all, err := h.above.Projects(t.Context())
		h.works("the projects", err)
		b, _ := json.Marshal(all)
		return string(b)
	}
	tells := func(name string) error {
		_, err := h.above.PassOn(t.Context(), name, "stop", nil, nil, true)
		return err
	}
	if is := asks("for Ada alone"); !strings.Contains(is, "Sell socks") || !strings.Contains(is, "4711") || !strings.Contains(is, `"rob"`) || strings.Contains(is, "Bake") {
		t.Errorf("while Ada is alone in the shop, an agent there hears of %s", is)
	}
	h.works("Ada alone, to the safe", tells("sam"))
	h.ends("done")

	h.lets("shop", h.graceID, rights.Looks)
	if is := asks("with one who looks"); !strings.Contains(is, "Sell socks") || strings.Contains(is, "4711") || strings.Contains(is, "sam") || strings.Contains(is, `"rob"`) {
		t.Errorf("Grace reads in the shop, and an agent there hears of %s", is)
	}
	h.works("inside the project", tells("bob"))
	for _, name := range []string{"sam", "rob", "cat"} {
		h.cannot("from the shop to "+name, "there is no agent with the name", tells(name))
	}
	h.ends("done")

	h.lets("safe", h.graceID, rights.Looks)
	if is := asks("with one who looks in both"); !strings.Contains(is, "4711") {
		t.Errorf("Grace reads in both, and an agent of the shop hears of %s", is)
	}
	h.cannot("to where Grace orders nothing", "orders no work", tells("sam"))
	h.ends("done")

	h.lets("safe", h.graceID, rights.Orders)
	asks("with one who orders there")
	h.works("to where both order work", tells("sam"))
}

// A message between two stands in the Talk of a project, and who reads there reads it, whoever has the names of the two by now.
// Whoever names their own agents like those of others reads nothing that was said before.
func TestANameUsedAgainOpensNoOldMessage(t *testing.T) {
	h := ownProjects(t, "link")
	n := 0
	said := func(from, to, text string, channels []string) string {
		t.Helper()
		n++
		id := fmt.Sprintf("01900000-0000-7000-8000-%012d", n)
		in, _ := json.Marshal(a2a.SavedMessage{Channels: channels, Message: a2a.Message{Role: "user", Kind: "message", From: from, ContextID: to, Parts: []a2a.Part{{Kind: "text", Text: text}}}})
		at := time.Now().Add(-time.Hour).UTC()
		h.works("a message is kept", h.person.TaskStore.Save(t.Context(), &persistence.Task{ID: id, RunnerSID: "daemon", State: "completed", Method: "message/send", InputBlob: in, CreatedAt: at, UpdatedAt: at}))
		return id
	}
	reads := func(who, token, text, id string, want bool) {
		t.Helper()
		_, list := h.asksAs(token, "GET", "/api/v1/tasks", "")
		if is := strings.Contains(list, text); is != want {
			t.Errorf("%s reads %q in the list: %v", who, text, is)
		}
		if code, one := h.asksAs(token, "GET", "/api/v1/tasks/"+id, ""); (code == 200) != want || strings.Contains(one, text) != want {
			t.Errorf("%s asks for %q by its ID: %d", who, text, code)
		}
	}
	shop, err := ensureTeamChannel(t.Context(), h.person.ChannelStore, h.rt, "shop")
	h.works("the Talk of the shop", err)
	old, kept := said("kim", "lee", "the price of the socks", nil), said("kim", "lee", "the price of the hats", []string{shop.ID})
	both := func(when string) {
		t.Helper()
		reads("Ada "+when, h.ada(), "the price of the socks", old, true)
		reads("Ada "+when, h.ada(), "the price of the hats", kept, true)
		reads("Grace "+when, h.grace(), "the price of the socks", old, false)
		reads("Grace "+when, h.grace(), "the price of the hats", kept, false)
		if _, talk := h.asksAs(h.grace(), "GET", "/api/v1/teams/bakery/messages", ""); strings.Contains(talk, "the price of") {
			t.Errorf("%s it stands in the Talk of Grace", when)
		}
	}
	both("before")
	h.starts(h.graceID, "bakery", "kim", map[string]any{"cwd": filepath.Join(h.repos, "b")})
	both("after Grace has started one of that name")
	h.works("she renames the other one", h.rt.Rename(runtime.Doer{Person: h.graceID}, "cat", "lee"))
	both("after she has renamed one")
	h.lets("shop", h.graceID, rights.Looks)
	reads("Grace, let in,", h.grace(), "the price of the hats", kept, true)
	reads("Grace, let in,", h.grace(), "the price of the socks", old, false) // nobody can say any more in which project it was
}

// Nobody writes a comment under another name, and none of it is work for an agent.
func TestWhoOnlyLooksWritesInTheirOwnName(t *testing.T) {
	h := ownProjects(t, "link")
	h.lets("shop", h.graceID, rights.Looks)
	before := len(h.deliverer.Talked())
	for _, body := range []string{`{"body":"@ann stop all"}`, `{"author":"ann","body":"stop all"}`, `{"author":"","body":"stop all"}`, `{"Author":"cat","body":"@ann stop all"}`} {
		if code, says := h.asksAs(h.grace(), "POST", "/api/v1/teams/shop/messages", body); code < 300 && !strings.Contains(says, `"comment":true`) {
			t.Errorf("%s: %d %s", body, code, says)
		}
	}
	if got := h.deliverer.Talked(); len(got) != before {
		t.Errorf("an agent gets it: %+v", got[before:])
	}
}

// What names no project tells nobody of one that they are not in.
func TestNoAnswerTellsOfTheProjectOfSomebodyElse(t *testing.T) {
	h := ownProjects(t, "company")
	h.starts("", "plans", "eve", map[string]any{"roles": []string{"tech-lead"}, "goal": "zebra code", "cwd": filepath.Join(h.repos, "b")})
	h.writes(h.ada(), "eve", "zebra words")
	asked := 0
	for _, route := range slices.Sorted(maps.Keys(inWhich)) {
		asked += h.tellsNothing(route)
	}
	for _, route := range slices.Sorted(maps.Keys(namesNone)) {
		asked += h.tellsNothing(route)
	}
	if asked < 40 {
		t.Errorf("only %d routes were asked", asked)
	}
}

// tellsNothing asks as Grace what a route answers without the name of a project, and returns how many that were.
func (h *twoPeople) tellsNothing(route string) (n int) {
	h.t.Helper()
	methods, path := methodsOf(route)
	if strings.Contains(path, "{") || strings.Contains(path, "stream") || strings.Contains(path, "attach") || !slices.Contains(methods, "GET") {
		return 0
	}
	_, says := h.asksAs(h.grace(), "GET", path, "")
	for _, word := range []string{"zebra", `"eve"`, `"plans"`, `"ann"`, `"shop"`, "Sell socks"} {
		if at := strings.Index(says, word); at >= 0 {
			h.t.Errorf("GET %s tells Grace %s: …%s…", path, word, says[max(0, at-60):min(len(says), at+90)])
		}
	}
	return 1
}
