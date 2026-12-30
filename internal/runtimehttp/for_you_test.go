package runtimehttp

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/board/boardtest"
	"github.com/agenity-org/agenity/internal/foryou"
	"github.com/agenity-org/agenity/internal/mcpserver"
	"github.com/agenity-org/agenity/internal/rooms"
	"github.com/agenity-org/agenity/internal/runtime"
	"github.com/agenity-org/agenity/mobile/core"
)

// aTeam is a project with a lead, ann, and a helper, bob, who have the tools as in the program.
func aTeam(t *testing.T) *talkers {
	h := newTalkers(t)
	h.gives()
	h.asked("ann", "shop", "tech-lead")
	h.asked("bob", "shop", "backend-developer")
	return h
}

func (h *talkers) gives() {
	h.t.Helper()
	tools := mcpserver.NewWithDeliverer(h.rt, h.deliverer)
	tools.SetTaskStore(h.store.Tasks())
	tools.SetAuthToken("person")
	if err := tools.StartHTTP("127.0.0.1:0"); err != nil {
		h.t.Fatal(err)
	}
	if err := tools.AddHTTPListener("127.0.0.1:0"); err != nil {
		h.t.Fatal(err)
	}
	h.t.Cleanup(tools.Stop)
	h.tools = "http://" + tools.ExtraListenerAddrs()[0] + "/mcp?token=person"
}

// connects gives the person an account at this Git server.
func (h *talkers) connects(git *boardtest.Host) {
	h.t.Helper()
	if err := runtime.SaveGitProviders(h.rt.StateDir(), []*runtime.GitProvider{{ID: "1", Kind: runtime.GitProviderKind(git.Kind), RepoURL: git.URL, Token: git.Token, CommitName: "Ada"}}); err != nil {
		h.t.Fatal(err)
	}
}

// tells lets an agent send something to the person, and returns what the tool answers.
func (h *talkers) tells(agent, kind, body string, more ...string) map[string]any {
	h.t.Helper()
	args := map[string]any{"name": "operator", "body": body}
	if kind != "" {
		args["kind"] = kind
	}
	for _, one := range more {
		name, value, _ := strings.Cut(one, "=")
		args[name] = value
	}
	said, refused := h.call(agent, "send_to_session", args)
	var got map[string]any
	if refused || json.Unmarshal([]byte(said), &got) != nil {
		h.t.Fatalf("%s tells %q: %s", agent, body, said)
	}
	return got
}

// number is what one of the ways to the daemon shows as the red number, and beside it what there is to look at.
func (h *talkers) number(way http.Handler) string {
	h.t.Helper()
	var got struct {
		ForYou   *int `json:"for_you"`
		ToLookAt int  `json:"to_look_at"`
	}
	rec := h.ask(way.ServeHTTP, http.MethodGet, "/api/v1/chats", nil)
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || got.ForYou == nil {
		h.t.Fatalf("%v: %s", err, rec.Body)
	}
	return fmt.Sprint(*got.ForYou, " ", got.ToLookAt)
}

func (h *talkers) page() http.Handler {
	mux := http.NewServeMux()
	h.person.chatRoutes(mux)
	h.person.forYouRoutes(mux)
	return mux
}

// phone is what a phone of the first person asks for. That Agenity has to know it is checked over a real line, see
// TestAPhoneWaitsForASignInOfTheCompany.
func (h *talkers) phone() http.Handler { return aPhoneOf(h.person) }

func aPhoneOf(s *Server) http.Handler {
	way := s.whatAPhoneAsks()
	return noWayUp(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		way.ServeHTTP(w, r.WithContext(s.inNameOf(r.Context(), "")))
	}))
}

// waits checks the number on every way.
func (h *talkers) waits(when, want string) {
	h.t.Helper()
	for name, way := range map[string]http.Handler{"page": h.page(), "phone": h.phone()} {
		if got := h.number(way); got != want {
			h.t.Errorf("%s the %s shows %s, want %s", when, name, got, want)
		}
	}
}

// An hour of a team. Agents are noisy, and the person is called three times: for each question that only
// they can answer once, and for nothing else.
func TestAnHourOfATeam(t *testing.T) {
	reads = 300 * time.Millisecond
	h := aTeam(t)
	hub := rooms.NewHub()
	srv := httptest.NewServer(hub)
	defer srv.Close()
	h.person.Phones = phonesOf(t, srv.URL)
	link, _, _, err := h.person.Phones.Invite(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	go h.person.Phones.Serve(h.person.ForPhones())
	connection, err := core.Connect(link, "mine")
	if err != nil {
		t.Fatal(err)
	}
	if err := h.person.Phones.Rings(h.person.Phones.List()[0].ID, true); err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	go h.person.RingPhones(ctx)
	b := bells{make(chan string, 1000)}
	w, err := core.Listen(connection, "", b)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	var rung []string
	rings := func(what string) {
		t.Helper()
		for late := time.After(20 * time.Second); ; {
			select {
			case one := <-b.heard:
				if strings.HasPrefix(one, "ann") || strings.HasPrefix(one, "bob") {
					if rung = append(rung, one); !strings.Contains(one, what) {
						t.Errorf("the phone rings for %q, want %q", one, what)
					}
					return
				}
			case <-late:
				t.Fatalf("the phone does not ring for %q", what)
			}
		}
	}

	h.writes("ann", "bob", "Your piece is ticket #12: the order page.")
	h.tells("bob", "progress", "Ticket #12: half of the page is there.")
	h.writes("bob", "ann", "I begin with #12.")
	h.tells("ann", "", "Thanks, good work!") // an open model that has forgotten the kind
	h.tells("ann", "finished", "The menu is online. Ticket #11 is closed.", "ticket=11")
	h.waits("after the first quarter", "0 0")

	h.tells("ann", "question", "Which bank account gets the payments?", "why=Only you have it.", "meanwhile=All but the payment goes on.", "choices=Connect it|Later")
	rings("Which bank account gets the payments?")
	h.tells("ann", "question", "Payments: what bank account should get them?", "why=Only you have it.")
	if got := h.tells("bob", "question", "May I use another font?", "why=It is a matter of taste."); got["routed"] != "lead" || got["to"] != "ann" {
		t.Errorf("the question of a helper: %v", got)
	}
	h.writes("ann", "bob", "Yes, that is yours to decide.")
	h.waits("after the first question", "1 0")

	h.says(http.MethodPost, "/ann/messages", map[string]any{"body": "When is it ready?", "answers": []string{}}, 201, nil)
	h.tells("ann", "answer", "On Friday, when nothing comes between.")
	h.says(http.MethodPost, "/ann/read", map[string]any{"at": time.Now()}, 200, nil) // they look at it
	h.rt.HumanInbox("ann", "[shift] The subscription has reached its limit. The work goes on with the other one.")
	h.tells("ann", "problem", "The check of the form failed twice. We have found why.")
	h.tells("ann", "look", "The new drawing of the order page.")
	h.waits("after half an hour", "1 1")

	h.tells("ann", "question", "Until when can people order for the next day?", "why=Your habit decides this.", "choices=18:00|20:00")
	rings("Until when can people order")
	h.tells("ann", "decision", "Prices are shown with tax.")
	h.tells("bob", "progress", "Ticket #12: the page is there, and I check it on a small phone.")
	h.says(http.MethodPost, "/ann/messages", map[string]any{"body": "Does it work on my old phone?", "answers": []string{}}, 201, nil)
	h.tells("ann", "answer", "Yes, bob tries it there now.")
	h.says(http.MethodPost, "/ann/read", map[string]any{"at": time.Now()}, 200, nil)
	h.tells("ann", "question", "May the shop go online under its own name?", "why=It cannot be undone.")
	rings("May the shop go online under its own name?")
	_, info := h.rt.Get("ann")
	h.rt.HeardPerson(runtime.Caller{ID: info.AgentID, Name: "ann"})
	h.rt.EndsTurn(runtime.Caller{ID: info.AgentID, Name: "ann"}, "That is all for now. Shall I go on tomorrow?") // no kind
	h.waits("after the hour", "3 1")

	time.Sleep(4 * reads) // a bell that comes late
	for {
		select {
		case one := <-b.heard:
			if strings.HasPrefix(one, "ann") || strings.HasPrefix(one, "bob") {
				rung = append(rung, one)
			}
			continue
		default:
		}
		break
	}
	if len(rung) != 3 {
		t.Errorf("the phone rings %d times, want 3:\n  %s", len(rung), strings.Join(rung, "\n  "))
	}

	// All is there, on its place: progress in the room of the team, and no chat has it.
	if chat := strings.Join(append(h.chat("ann"), h.chat("bob")...), "\n"); strings.Contains(chat, "half of the page") || !strings.Contains(chat, "ann: Thanks, good work!") || !strings.Contains(chat, "ann (decision): Prices") {
		t.Errorf("the chats:\n%s", chat)
	}
	if room := strings.Join(h.talk("shop"), "\n"); !strings.Contains(room, "half of the page") {
		t.Errorf("the room of the team:\n%s", room)
	}
}

// An answer that the person waits for calls them when they are not there to read it.
func TestAnAnswerCallsWhoIsAway(t *testing.T) {
	h := aTeam(t)
	call := func() string {
		_, by := h.list()
		if c := by["ann"].Calls; c != nil {
			return fmt.Sprint(c.Text, " ", c.Question)
		}
		return ""
	}
	h.tells("ann", "finished", "The menu is online.")
	h.tells("ann", "", "The page is there too.")
	if got := call(); got != "" {
		t.Errorf("nothing has asked for them, and %q calls", got)
	}
	h.tells("ann", "answer", "On Friday.")
	if got := call(); got != "On Friday. false" {
		t.Errorf("an answer: %q", got)
	}
	h.says(http.MethodPost, "/ann/read", map[string]any{"at": time.Now()}, 200, nil)
	if got := call(); got != "" {
		t.Errorf("they have read it, and %q calls", got)
	}
	if _, by := h.list(); by["ann"].Unread != 0 {
		t.Errorf("unread: %d", by["ann"].Unread)
	}
	h.tells("ann", "problem", "The check failed.")
	h.tells("ann", "decision", "We take the other library.")
	if _, by := h.list(); by["ann"].Unread != 0 || by["ann"].Last.Kind != "decision" {
		t.Errorf("what nobody has to read counts: %+v", by["ann"])
	}
}

// A question goes away everywhere, whichever way its answer takes.
func TestAQuestionIsAnsweredOnEveryWay(t *testing.T) {
	h := aTeam(t)
	post := func(way http.Handler, path string, body map[string]any, code int) (got map[string]any) {
		t.Helper()
		rec := h.ask(way.ServeHTTP, http.MethodPost, path, body)
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != code {
			t.Fatalf("%s: %d %s, want %d", path, rec.Code, rec.Body, code)
		}
		return got
	}
	asks := func(text string) string {
		t.Helper()
		id, _ := h.tells("ann", "question", text, "why=Only you know it.", "choices=Yes|No")["question"].(string)
		h.waits("when it is asked", "1 0")
		return id
	}
	rows := func() (last [2]chatRow) {
		var got struct{ Messages []chatRow }
		h.says(http.MethodGet, "/ann/messages", nil, 200, &got)
		return [2]chatRow(got.Messages[len(got.Messages)-2:])
	}

	// Under the question on the first page, and only the first of two devices.
	id := asks("Shall it have a menu in Arabic?")
	post(h.page(), "/api/v1/for-you/"+id+"/answer", map[string]any{"text": " "}, 400)
	post(h.page(), "/api/v1/for-you/"+id+"/answer", map[string]any{"text": "Yes"}, 201)
	h.waits("after the answer on the page", "0 0")
	if late := post(h.phone(), "/api/v1/for-you/"+id+"/answer", map[string]any{"text": "No"}, 409); !strings.Contains(late["error"].(string), "“Yes”") {
		t.Errorf("the second device reads %v", late)
	}
	last := rows()
	if last[0].Item == nil || last[0].Item.Said != "Yes" || last[1].Body != "Yes" || last[1].Answers != id {
		t.Errorf("the chat: %+v", last)
	}
	if room := h.talk("shop"); !strings.Contains(room[len(room)-1], "(Answers your question “Shall it have a menu in Arabic?”)") {
		t.Errorf("the agent does not read what the answer is about: %q", room[len(room)-1])
	}

	// On the phone.
	id = asks("Shall it take cards?")
	post(h.phone(), "/api/v1/for-you/"+id+"/answer", map[string]any{"text": "You decide"}, 201)
	h.waits("after the answer on the phone", "0 0")

	// In the chat: whoever writes there says what it answers. An older phone does not, and then it is the one that is open.
	id = asks("Shall it show the prices with tax?")
	post(h.page(), "/api/v1/chats/ann/messages", map[string]any{"body": "What does the page look like?"}, 201)
	h.waits("after a question of theirs", "1 0")
	post(h.page(), "/api/v1/chats/ann/messages", map[string]any{"body": "The drawing is fine.", "answers": []string{}}, 201)
	h.waits("after a message about something else", "1 0")
	if got := post(h.phone(), "/api/v1/chats/ann/messages", map[string]any{"body": "With tax."}, 201); fmt.Sprint(got["answered"]) != "["+id+"]" {
		t.Errorf("the phone hears %v", got)
	}
	h.waits("after the answer in the chat", "0 0")

	// Two are open, and nobody says which one it was: then none.
	one := asks("Shall it have pictures?")
	two, _ := h.tells("ann", "question", "Shall people see who bakes?", "why=Only you know it.")["question"].(string)
	post(h.page(), "/api/v1/chats/ann/messages", map[string]any{"body": "Yes."}, 201)
	h.waits("after an answer to nobody knows what", "2 0")
	post(h.page(), "/api/v1/chats/ann/messages", map[string]any{"body": "Yes.", "answers": []string{two}}, 201)
	h.waits("after the answer to the second", "1 0")
	if open := h.rt.ForYou().Waiting(foryou.Question); open[0].ID != one {
		t.Errorf("open is %+v", open)
	}

	// The lead has found it.
	if said, no := h.call("ann", "close_question", map[string]any{"why": "The photos lie in the repository."}); no {
		t.Error(said)
	}
	h.waits("when the lead has found it", "0 0")
	if is, _ := h.rt.ForYou().One(one); is.How != foryou.Found || is.Said != "The photos lie in the repository." {
		t.Errorf("it says %+v", is)
	}
}

// By voice they answer Agenity itself, which says what the answer is about. A model that forgets that breaks nothing.
func TestAQuestionIsAnsweredByVoice(t *testing.T) {
	h := newAboveAll(t)
	h.gives()
	h.can.Store(true)
	h.asked("ann", "shop", "tech-lead")
	asks := func(text string) string {
		id, _ := h.tells("ann", "question", text, "why=Only you know it.")["question"].(string)
		return id
	}
	first := asks("Which bank account gets the payments?")
	h.writesTo(runtime.Itself, "It is the one of the shop.")
	h.hears("[the person] It is the one of the shop.")
	h.hears(`"waits_for_the_person":[{"id":"` + first + `"`)
	passes := func(text string, ids *[]string) {
		t.Helper()
		_, err := h.above.PassOn(t.Context(), "ann", text, nil, true)
		h.works("the word of the person", err)
		h.above.Answers("ann", ids, text)
	}
	passes("Draw it in blue.", &[]string{}) // it answers nothing
	h.waits("after something else", "1 0")
	passes("It is the account of the shop.", &[]string{first})
	h.waits("after the answer", "0 0")
	asks("Until when can people order?")
	passes("Until six.", nil) // forgotten
	h.waits("after the answer to the only one", "0 0")
	asks("May it go online?")
	asks("Which name does it get?")
	passes("Yes.", nil)
	h.waits("when it can be two", "2 0")
	h.ends("I have told the lead.")
	// The one about the time has its answer, so nobody hears of it any more.
	for _, text := range []string{"May it go online?", "Which name does it get?"} {
		h.hears("[question] " + text)
		h.ends("-")
	}
	if h.heard("Until when can people order?") {
		t.Error("Agenity tells them of a question that they have answered")
	}

	// What an agent says through Agenity is no word of the person.
	h.writes("ann", runtime.Itself, "May I answer it myself?")
	h.hears("May I answer it myself?")
	h.above.Answers("ann", &[]string{h.rt.ForYou().Waiting(foryou.Question)[0].ID}, "Yes")
	h.waits("after the word of an agent", "2 0")
}

// Agenity tells the person in its own words what a lead asks. That is not a second question, and calls nobody again.
func TestAgenityDoesNotCallTwiceForOneQuestion(t *testing.T) {
	h := newAboveAll(t)
	h.gives()
	h.can.Store(true)
	h.asked("ann", "shop", "tech-lead")
	h.writesTo(runtime.Itself, "Build me a shop.")
	h.hears("Build me a shop.")
	_, err := h.above.PassOn(t.Context(), "ann", "Build a shop.", nil, true)
	h.works("the word of the person", err)
	_, info := h.rt.Get("ann")
	h.rt.HeardPerson(runtime.Caller{ID: info.AgentID, Name: "ann"})
	h.ends("The lead has it.")
	h.says(http.MethodPost, "/"+url.PathEscape(runtime.Itself)+"/read", map[string]any{"at": time.Now()}, 200, nil)

	h.tells("ann", "finished", "The first page is there.") // the first word about what they wanted, so they hear it
	h.hears("[finished] The first page is there.")
	h.ends("The first page of the shop is there.")
	calls := func() (all []string) {
		_, by := h.list()
		for _, name := range []string{runtime.Itself, "ann"} {
			if c := by[name].Calls; c != nil {
				all = append(all, name+": "+c.Text)
			}
		}
		return all
	}
	if got := calls(); !slices.Equal(got, []string{"Agenity: The first page of the shop is there."}) {
		t.Errorf("after the answer: %q", got)
	}
	h.says(http.MethodPost, "/"+url.PathEscape(runtime.Itself)+"/read", map[string]any{"at": time.Now()}, 200, nil)
	h.tells("ann", "problem", "One check has failed.")
	h.tells("ann", "question", "Which bank account?", "why=Only you have it.", "choices=Mine|None")
	h.hears("[question] Which bank account?\nThey can choose: Mine / None")
	if strings.Contains(h.typed(), "One check has failed") {
		t.Error("Agenity reads out what only stands on the first page")
	}
	h.ends("The lead wants to know the bank account.")
	if got := calls(); !slices.Equal(got, []string{"ann: Which bank account?"}) {
		t.Errorf("after the question: %q", got)
	}
}

// Nobody needs the answer any more, so nobody asks for it.
func TestAQuestionEndsByItself(t *testing.T) {
	h := aTeam(t)
	git := boardtest.New(t, "gitea")
	git.Add(boardtest.Issue{Title: "Pay by card"})
	git.Add(boardtest.Issue{Title: "Order", Closed: true})
	h.connects(git)
	asks := func(ticket int, text string) string {
		q, _ := h.rt.AsksPerson("ann", foryou.Item{Text: text, Ticket: ticket, Repo: git.Repo()})
		return q.ID
	}
	open, closed, none := asks(1, "Which bank account?"), asks(2, "Until when?"), asks(0, "Which name?")
	h.person.endsWhatIsOver(t.Context())
	how := func(id string) string {
		is, _ := h.rt.ForYou().One(id)
		return string(is.How) + "|" + is.Said
	}
	if how(open) != "|" || how(none) != "|" || how(closed) != "closed|Ticket #2 is closed, so nobody needs the answer any more." {
		t.Errorf("%q, %q, %q", how(open), how(none), how(closed))
	}
	h.rt.TicketClosed(git.Repo(), 1)
	h.waits("when both tickets are closed", "1 0")
	if rec := h.ask(h.person.sessionByName, http.MethodDelete, "/api/v1/sessions/ann", nil); rec.Code >= 300 {
		t.Fatal(rec.Body)
	}
	h.person.endsWhatIsOver(t.Context())
	h.waits("when the agent is gone", "0 0")
}

// A decision holds until the person takes it back, and then the lead reads that.
func TestADecisionIsTakenBack(t *testing.T) {
	h := aTeam(t)
	id, _ := h.tells("ann", "decision", "Prices are shown with tax.")["decision"].(string)
	h.waits("after a decision", "0 0")
	for _, code := range []int{201, 409} {
		if rec := h.ask(h.page().ServeHTTP, http.MethodPost, "/api/v1/for-you/"+id+"/take-back", map[string]any{}); rec.Code != code {
			t.Errorf("%d %s, want %d", rec.Code, rec.Body, code)
		}
	}
	room := h.talk("shop")
	if last := room[len(room)-1]; !strings.Contains(last, "Takes back your decision “Prices are shown with tax.”") || !strings.Contains(last, "delivered ann") {
		t.Errorf("the lead reads %q", last)
	}
	if chat := h.chat("ann"); chat[len(chat)-1] != "I: I take this back." {
		t.Errorf("the chat: %q", chat)
	}
	if rec := h.ask(h.page().ServeHTTP, http.MethodPost, "/api/v1/for-you/"+id+"/answer", map[string]any{"text": "x"}); rec.Code != 404 {
		t.Errorf("a decision is answered: %d", rec.Code)
	}
}
