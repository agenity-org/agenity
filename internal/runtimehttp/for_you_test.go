package runtimehttp

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/a2a"
	"github.com/agenity-org/agenity/internal/board"
	"github.com/agenity-org/agenity/internal/board/boardtest"
	"github.com/agenity-org/agenity/internal/foryou"
	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/limits"
	"github.com/agenity-org/agenity/internal/mcpserver"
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

// gives lets the agents have the tools, in a project whose person wants to be asked. What goes on where nobody is asked: may_ask_test.go.
func (h *talkers) gives() {
	h.t.Helper()
	limitIs(h.t, h.rt, limits.AgentsAsk, 1)
	limitIs(h.t, h.rt, limits.ProofAsk, 1)
	tools := mcpserver.NewWithDeliverer(h.rt, h.deliverer)
	tools.Scribe, tools.Memory = h.person.Scribe, h.person.Memory
	tools.Readers, tools.Opens = ReadersOf(h.rt, h.person.People), OpensFor(h.rt, h.person.People)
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
	h.person.allOfMineRoutes(mux)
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

// An hour of a team. Agents are noisy, and the person is called for each question that only they can answer
// once, and for nothing else. The hour takes seconds here, so the second question joins the first one in its
// note, without a sound. Then they look into the app, and the third one rings again.
func TestAnHourOfATeam(t *testing.T) {
	h := aTeam(t)
	h.person.Phones = phonesOf(t, aHub(t))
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
	b := newBells()
	w, err := core.Listen(connection, "", b)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { w.Close() }()

	h.writes("ann", "bob", "Your piece is ticket #12: the order page.")
	h.tells("bob", "progress", "Ticket #12: half of the page is there.")
	h.writes("bob", "ann", "I begin with #12.")
	h.tells("ann", "", "Thanks, good work!") // an open model that has forgotten the kind
	h.tells("ann", "finished", "The menu is online. Ticket #11 is closed.", "ticket=11")
	h.waits("after the first quarter", "0 0")

	h.tells("ann", "question", "Which bank account gets the payments?", "why=Only you have it.", "meanwhile=All but the payment goes on.", "choices=Connect it|Later")
	b.shows(t, "rings: ann · shop: Which bank account gets the payments? [Connect it|Later|You decide]")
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
	b.shows(t, "is quiet: 2 questions for you: ann · shop: Which bank account gets the payments?\nann · shop: Until when can people order for the next day? []")
	h.tells("ann", "decision", "Prices are shown with tax.")
	h.tells("bob", "progress", "Ticket #12: the page is there, and I check it on a small phone.")
	h.says(http.MethodPost, "/ann/messages", map[string]any{"body": "Does it work on my old phone?", "answers": []string{}}, 201, nil)
	h.tells("ann", "answer", "Yes, bob tries it there now.")
	h.says(http.MethodPost, "/ann/read", map[string]any{"at": time.Now()}, 200, nil)
	w.Close() // they open the app, and put it away again
	var newest time.Time
	for _, c := range func() map[string]chat { _, by := h.list(); return by }() {
		if c.Last != nil && c.Last.At.After(newest) {
			newest = c.Last.At
		}
	}
	if w, err = core.Listen(connection, core.Since(b.kept, newest.Format(time.RFC3339Nano)), b); err != nil {
		t.Fatal(err)
	}
	h.tells("ann", "question", "May the shop go online under its own name?", "why=It cannot be undone.")
	last := b.shows(t, "rings: ann · shop: May the shop go online under its own name? [You decide]")
	_, info := h.rt.Get("ann")
	h.rt.HeardPerson(runtime.Caller{ID: info.AgentID, Name: "ann"})
	h.rt.EndsTurn(runtime.Caller{ID: info.AgentID, Name: "ann"}, "That is all for now. Shall I go on tomorrow?") // no kind
	h.waits("after the hour", "3 1")
	b.shows(t, "is quiet: 2 messages for you: ann · shop: May the shop go online under its own name?\nann · shop: That is all for now. Shall I go on tomorrow? []") // they had written to it, and are not there

	time.Sleep(4 * reads) // a bell that comes late
	if more := b.rest(); len(more) > 0 {
		t.Errorf("the phone shows more than the three questions and the answer:\n  %s", strings.Join(more, "\n  "))
	}
	open := func() int {
		var got struct{ Inbox struct{ Open int } }
		h.says(http.MethodGet, "", nil, 200, &got)
		return got.Inbox.Open
	}
	all := open() // the three questions, and what else the person has to see
	if all < 3 {
		t.Fatalf("%d things are open in the Inbox", all)
	}
	b.until(t, "the number at the icon is that of the Inbox", func() bool { return b.count == all })
	if err := w.Answer(last.Chat, last.Question, "You decide"); err != nil { // a tap on the button of the note
		t.Fatal(err)
	}
	b.until(t, "the number at the icon after the answer", func() bool { return b.count == all-1 })
	if now := open(); now != all-1 {
		t.Errorf("after the answer %d of %d are open in the Inbox", now, all)
	}
	h.waits("after an answer from the note", "2 1")
	if chat := h.chat("ann"); chat[len(chat)-1] != "I: You decide" {
		t.Errorf("the lead reads %q", chat[len(chat)-1])
	}
	b.shows(t, "is quiet: ann · shop: That is all for now. Shall I go on tomorrow? []")
	if more := b.rest(); len(more) > 0 {
		t.Errorf("after the answer the phone shows\n  %s", strings.Join(more, "\n  "))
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
			if stands, known := h.rt.ForYou().One(c.ID); !known || stands.Text != c.Text {
				t.Errorf("%q does not lead to it, but to %q", c.ID, stands.Text)
			}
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
		_, err := h.above.PassOn(t.Context(), "ann", text, nil, nil, true)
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
	_, err := h.above.PassOn(t.Context(), "ann", "Build a shop.", nil, nil, true)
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
	if got := calls(); !slices.Equal(got, []string{"ann: The first page is there."}) {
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

// A project that is deleted takes along what waited in it, at once and on every way: the person does not read for another
// minute, and nothing of it leads to a project that is not there.
func TestWhatWaitsEndsWithItsProject(t *testing.T) {
	h := aTeam(t)
	h.asked("cem", "blog", "tech-lead")
	h.tells("ann", "question", "Which bank account?", "why=It is your money.")
	h.tells("ann", "decision", "The header is blue.")
	h.tells("ann", "problem", "The bank does not answer.")
	h.tells("cem", "question", "Who may write?", "why=These are people that you know.")
	h.rt.ForYou().Add(foryou.Item{ID: "seen", Kind: foryou.Look, Team: "shop", By: "gone long ago", Text: "The first page", At: time.Now()})
	h.waits("before", "2 1")
	for _, name := range []string{"ann", "bob"} {
		if rec := h.ask(h.person.sessionByName, http.MethodDelete, "/api/v1/sessions/"+name, nil); rec.Code != http.StatusOK {
			t.Fatal(rec.Body)
		}
	}
	h.waits("when its agents are gone, and the team is there still", "1 1")
	if rec := h.ask(h.person.teamByName, http.MethodDelete, "/api/v1/teams/shop", nil); rec.Code != http.StatusOK {
		t.Fatal(rec.Body)
	}
	h.waits("when the project is gone", "1 0")
	got := h.home(h.firstPage(), "")
	if fmt.Sprint(got.Names) != "[blog]" || got.ForYou != 1 || len(got.Decided)+len(got.News) > 0 {
		t.Errorf("Home still shows %v, %q, %+v, %+v", got.Names, got.Says, got.Decided, got.News)
	}
	// One that was deleted with an earlier version, and what came while its agent was ending.
	h.rt.ForYou().Add(foryou.Item{ID: "late", Kind: foryou.Look, Team: "shop", By: "gone long ago", Text: "The second page", At: time.Now()})
	h.person.endsWhatIsOver(t.Context())
	h.waits("after the next look", "1 0")
}

// Whether a ticket works can be a question that only the person answers. Their answer is the proof, whichever
// way it takes, and nothing that they say otherwise is taken for one.
func TestTheAnswerIsTheProof(t *testing.T) {
	h := newTalkers(t)
	git := boardtest.New(t, "gitea")
	git.Clock = time.Now
	in := filepath.Join(h.repos, "a")
	h.git(in, "init", "-q")
	h.git(in, "remote", "add", "origin", git.Repo()+".git")
	h.connects(git)
	h.gives()
	h.asked("ann", "shop", "tech-lead")
	h.asked("bob", "shop", "backend-developer")
	h.person.Scribe = board.NewScribe(h.rt.StateDir(), someLog(t), h.rt.Holding)
	h.person.rt.KeepLog(h.person.Scribe.Log())
	mux := http.NewServeMux()
	mux.Handle("/", h.page())
	mux.HandleFunc("/api/v1/kanban/move", h.person.kanbanMove)
	reads := func() {
		t.Helper()
		if err := h.person.Scribe.Read(t.Context(), git.Repo()); err != nil {
			t.Fatal(err)
		}
	}
	reads()
	made := 0
	asks := func() (number int, id string) {
		t.Helper()
		made++
		git.Add(boardtest.Issue{Title: fmt.Sprint("Piece ", made), Text: "Proven when: it is there", Labels: []string{"status/completed", "points/3"}})
		if err := h.rt.GiveTicket("bob", runtime.Ticket{Repo: git.Repo(), Number: made}); err != nil {
			t.Fatal(err)
		}
		reads()
		if _, err := h.person.Scribe.AsksForProof(t.Context(), git.Repo(), made, ledger.By{Agent: "ann"}, ledger.By{Person: true}, ledger.By{Agent: "bob"}, "Look at the colour of the front page in your shop.", strings.TrimSpace); err != nil {
			t.Fatal(err)
		}
		q, _ := h.rt.AsksPerson("ann", foryou.Item{Text: fmt.Sprintf("Ticket %d, Piece %d: does it work?", made, made), Choices: []string{board.Works, board.WorksNot}, Ticket: made, Repo: git.Repo(), Proof: true})
		h.waits("when it is asked", "1 0")
		return made, q.ID
	}
	says := func(way http.Handler, path string, body map[string]any, code int) string {
		t.Helper()
		goesOn := git.HoldLists(t) // nobody waits for the other tickets, however many there are
		rec := h.ask(way.ServeHTTP, http.MethodPost, path, body)
		goesOn()
		if rec.Code != code {
			t.Fatalf("%s %v: %d %s, want %d", path, body, rec.Code, rec.Body, code)
		}
		return rec.Body.String()
	}
	stands := func(number int, column, waits string) {
		t.Helper()
		reads()
		table, err := h.person.Scribe.Table(t.Context(), git.Repo(), true)
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range table.Cards {
			if c.Number == number && c.Column != column {
				t.Errorf("#%d lies in %s and not in %s", number, c.Column, column)
			}
		}
		h.waits(fmt.Sprintf("after #%d", number), waits)
	}
	heard := func(who, words string) bool {
		return slices.ContainsFunc(h.talk("shop"), func(row string) bool { return strings.Contains(row, words) && strings.Contains(row, "delivered "+who) })
	}

	// On the first page.
	n, id := asks()
	git.Fail(http.StatusBadGateway)
	says(mux, "/api/v1/for-you/"+id+"/answer", map[string]any{"text": "It works"}, http.StatusBadGateway)
	git.Fail(0)
	h.waits("after the server could not be asked", "1 0")
	says(mux, "/api/v1/for-you/"+id+"/answer", map[string]any{"text": "It works"}, 201)
	stands(n, ledger.Proven, "0 0")
	if is := git.See(n); !is.Closed || len(is.Comments) != 1 {
		t.Errorf("#%d is not closed, or has words that nobody said: %+v", n, is)
	}
	if !heard("ann", fmt.Sprintf("(Answers your question “Ticket %d, Piece %d: does it work?”)", n, n)) {
		t.Errorf("the lead does not hear it: %q", h.talk("shop"))
	}

	// On a phone, with what they saw: whoever built it reads that, and the lead has the answer.
	n, id = asks()
	says(h.phone(), "/api/v1/for-you/"+id+"/answer", map[string]any{"text": "It does not work: the yellow is too pale."}, 201)
	stands(n, ledger.InWork, "0 0")
	if c := git.See(n).Comments; c[len(c)-1] != "**It does not work yet.** the yellow is too pale." {
		t.Errorf("the ticket says %q", c)
	}
	if !heard("bob", fmt.Sprintf("Ticket #%d “Piece %d” does not work yet: the yellow is too pale.", n, n)) || !heard("ann", "It does not work: the yellow is too pale.") {
		t.Errorf("not all of them hear it: %q", h.talk("shop"))
	}

	// On the board, where nobody knows of the question.
	n, id = asks()
	says(mux, "/api/v1/kanban/move", map[string]any{"repo": git.Repo() + ".git", "number": n, "to": ledger.Proven}, 200)
	stands(n, ledger.Proven, "0 0")
	if is, _ := h.rt.ForYou().One(id); is.How != foryou.Answered || is.Said != "It works" {
		t.Errorf("the question ends as %+v", is)
	}
	if !heard("ann", fmt.Sprintf("Ticket %d, Piece %d: does it work?”)", n, n)) {
		t.Errorf("the lead does not hear it: %q", h.talk("shop"))
	}

	// In the chat only words that say so are an answer.
	n, _ = asks()
	says(mux, "/api/v1/chats/ann/messages", map[string]any{"body": "I look at it in the evening, it works better with my glasses."}, 201)
	stands(n, ledger.Unproven, "1 0")
	says(mux, "/api/v1/chats/ann/messages", map[string]any{"body": "It works."}, 201)
	stands(n, ledger.Proven, "0 0")

	// They leave it to the others. That proves nothing.
	n, id = asks()
	says(mux, "/api/v1/for-you/"+id+"/answer", map[string]any{"text": "You decide"}, 201)
	stands(n, ledger.Unproven, "0 0")

	// The lead has it built again, so nobody has to look now. Built again it is another question, also within the hour.
	n, id = asks()
	git.Edit(n, func(i *boardtest.Issue) { i.Labels = []string{"status/in-progress", "points/3"} })
	reads()
	h.person.endsWhatIsOver(t.Context())
	stands(n, ledger.InWork, "0 0")
	if is, _ := h.rt.ForYou().One(id); is.How != foryou.Closed || is.Said != fmt.Sprintf("Ticket #%d does not wait for its proof any more.", n) {
		t.Errorf("the question ends as %+v", is)
	}
	for _, words := range []string{"It does not work", "It works"} {
		q, was := h.rt.AsksPerson("ann", foryou.Item{Text: "Does it work now?", Ticket: n, Repo: git.Repo(), Proof: true})
		if was != foryou.New {
			t.Errorf("before %q: they are not asked again", words)
		}
		says(mux, "/api/v1/for-you/"+q.ID+"/answer", map[string]any{"text": words}, 201)
	}
	stands(n, ledger.Proven, "0 0")

	// An agent of the lead to which it comes back for the second time begins a new conversation, and reads there what was said each time.
	given := make(chan string, 9)
	h.rt.KeepWork(runtime.WorkHooks{Once: func(name, _, text string) error {
		given <- name + ": " + text
		return nil
	}})
	go h.rt.FollowShifts(t.Context())
	_, ann := h.rt.Get("ann")
	if _, _, err := h.rt.SpawnFor(runtime.Caller{Name: "ann", ID: ann.AgentID}, runtime.SpawnSpec{Name: "cleo", AgentSlug: "sovereign-shell", Team: "shop"}); err != nil {
		t.Fatal(err)
	}
	h.container()
	n, _ = asks()
	if err := h.rt.GiveTicket("cleo", runtime.Ticket{Repo: git.Repo(), Number: n}); err != nil {
		t.Fatal(err)
	}
	if h.rt.SentBack("cleo", runtime.Ticket{Repo: git.Repo(), Number: n}, "The blue is too dark.", true, false) { // as its lead says it
		t.Error("it begins anew for the first repair")
	}
	git.Edit(n, func(is *boardtest.Issue) { is.Labels = []string{"status/completed", "points/3"} })
	reads()
	q, _ := h.rt.AsksPerson("ann", foryou.Item{Text: "Does it work now, with the other blue?", Ticket: n, Repo: git.Repo(), Proof: true})
	says(mux, "/api/v1/for-you/"+q.ID+"/answer", map[string]any{"text": "It does not work: The blue is too light."}, 201)
	if heard("cleo", "too light") || !heard("ann", "too light") {
		t.Errorf("the page has it, and the lead hears it: %q", h.talk("shop"))
	}
	select {
	case page := <-given:
		if !strings.HasPrefix(page, fmt.Sprintf("cleo: Your ticket is #%d", n)) || !strings.Contains(page, "The blue is too dark.") || !strings.Contains(page, "The blue is too light.") {
			t.Errorf("it begins with %q", page)
		}
	case <-time.After(time.Minute):
		t.Error("it has not begun anew")
	}
}

// broughtTo keeps what Agenity itself brings to its agents.
type broughtTo struct {
	a2a.Deliverer
	all []string
}

func (b *broughtTo) Deliver(ctx context.Context, m a2a.Message) (*a2a.Task, error) {
	if text, err := a2a.ExtractText(m); err == nil && m.From == runtime.Itself {
		b.all = append(b.all, m.ContextID+": "+text)
	}
	return b.Deliverer.Deliver(ctx, m)
}

// Whoever asked hears what became of it, whoever ends the question. The person's own words win against whoever ends the
// questions that nobody needs an answer to: that one looks the moment that the ticket is closed.
func TestWhoeverAskedAlwaysHears(t *testing.T) {
	h := newTalkers(t)
	git := boardtest.New(t, "gitea")
	git.Clock = time.Now
	in := filepath.Join(h.repos, "a")
	h.git(in, "init", "-q")
	h.git(in, "remote", "add", "origin", git.Repo()+".git")
	h.connects(git)
	h.gives()
	h.asked("ann", "shop", "tech-lead")
	h.asked("bob", "shop", "backend-developer")
	h.itsOwn("ann")
	h.itsOwn("bob")
	s := h.person.Scribe
	if s == nil {
		s = board.NewScribe(h.rt.StateDir(), someLog(t), h.rt.Holding)
		h.person.Scribe = s
	}
	h.rt.KeepLog(s.Log())
	page := http.NewServeMux()
	page.Handle("/", h.page())
	page.HandleFunc("/api/v1/kanban/move", h.person.kanbanMove)
	made := 0
	asks := func() (int, string) {
		t.Helper()
		made++
		git.Add(boardtest.Issue{Title: fmt.Sprint("Piece ", made), Text: "Proven when: it is there", Labels: []string{"status/completed", "points/3"}})
		if err := h.rt.GiveTicket("bob", runtime.Ticket{Repo: git.Repo(), Number: made}); err != nil {
			t.Fatal(err)
		}
		if err := s.Read(t.Context(), git.Repo()); err != nil {
			t.Fatal(err)
		}
		if _, err := s.AsksForProof(t.Context(), git.Repo(), made, ledger.By{Agent: "ann"}, ledger.By{Person: true}, ledger.By{Agent: "bob"}, "Look at the colour of the front page in your shop.", strings.TrimSpace); err != nil {
			t.Fatal(err)
		}
		q, _ := h.rt.AsksPerson("ann", foryou.Item{Text: fmt.Sprintf("Ticket %d, Piece %d: does it work?", made, made), Choices: []string{board.Works, board.WorksNot}, Ticket: made, Repo: git.Repo(), Proof: true})
		return made, q.ID
	}
	ends := func(id string, how foryou.How, said string) {
		t.Helper()
		if is, _ := h.rt.ForYou().One(id); is.How != how || !strings.Contains(is.Said, said) {
			t.Errorf("it ends as %q with %q, and not as %q with %q", is.How, is.Said, how, said)
		}
	}
	itself := &broughtTo{Deliverer: h.person.Deliverer}
	h.person.Deliverer = itself
	hears := func(when string, want ...string) {
		t.Helper()
		if !slices.Equal(itself.all, want) {
			t.Errorf("%s they hear %q, want %q", when, itself.all, want)
		}
		itself.all = nil
	}

	// Whoever ends the questions looks at the worst moment: the ticket is closed, and the person's words are not on their way yet.
	looks := 0
	s.OnNews(func(string) {
		looks++
		h.person.endsWhatIsOver(t.Context())
	})
	for _, to := range []string{ledger.Proven, ledger.InWork} {
		n, id := asks()
		before := looks
		body := map[string]any{"repo": git.Repo(), "number": n, "to": to}
		says := board.Works
		if to == ledger.InWork {
			body["said"], says = "the button is gone", board.WorksNot+": the button is gone"
		}
		if rec := h.ask(page.ServeHTTP, http.MethodPost, "/api/v1/kanban/move", body); rec.Code != 200 {
			t.Fatal(rec.Body)
		}
		if looks == before {
			t.Fatal("nobody has looked while it was put there, so this tries nothing")
		}
		ends(id, foryou.Answered, says)
		if !slices.ContainsFunc(h.talk("shop"), func(row string) bool {
			return strings.Contains(row, fmt.Sprintf("Ticket %d, Piece %d: does it work?”)", n, n)) && strings.Contains(row, "delivered ann")
		}) {
			t.Errorf("%s: the lead does not hear it: %q", to, h.talk("shop"))
		}
	}
	s.OnNews(func(string) {})
	hears("when the person has said it")

	// Somebody closes it at the Git server, or puts it back there. The person has said nothing, and the lead hears that nobody will.
	n, id := asks()
	yes, _ := h.rt.AsksPerson("ann", foryou.Item{Kind: foryou.Approval, Text: "May it go online?", Facts: []foryou.Fact{{Name: "It reaches", Text: "everybody"}}, Ticket: n, Repo: git.Repo()})
	if is := h.one(yes.ID); is.Group != "waits" || is.Holds == nil || *is.Holds != (holds{Tickets: 1, Points: 3}) {
		t.Errorf("a ticket waits for the yes: %q %+v", is.Group, is.Holds)
	}
	git.Edit(n, func(i *boardtest.Issue) { i.Closed = true })
	h.person.endsWhatIsOver(t.Context())
	h.person.endsWhatIsOver(t.Context())
	ends(id, foryou.Closed, "is closed")
	ends(yes.ID, foryou.Closed, "is closed")
	hears("when it is closed at the Git server", fmt.Sprintf("ann: Ticket #%d “Piece %d” is closed now, so nobody answers what you asked about it. Go on with what comes next.", n, n))
	n, id = asks()
	git.Edit(n, func(i *boardtest.Issue) { i.Labels = []string{"status/in-progress", "points/3"} })
	if err := s.Read(t.Context(), git.Repo()); err != nil {
		t.Fatal(err)
	}
	h.person.endsWhatIsOver(t.Context())
	ends(id, foryou.Closed, "does not wait for its proof any more")
	hears("when it is put back at the Git server", fmt.Sprintf("ann: Ticket #%d “Piece %d” does not wait for its proof any more, so nobody says now whether it works. Look at how it stands, and ask again when it is built.", n, n))

	// Nobody hears of their own doing.
	n, id = asks()
	if said, refused := h.call("ann", "write_ticket", map[string]any{"number": n, "column": "in-progress"}); refused {
		t.Fatal(said)
	}
	h.person.endsWhatIsOver(t.Context())
	ends(id, foryou.Closed, "does not wait for its proof any more")
	hears("when the lead takes it back itself")
}

// The whole way, with the tools of the agents and the line of a phone: a lead asks the person whether a ticket
// works, it stands on Home and rings, and it is gone the moment that anybody has said it or the ticket goes back.
func TestALeadAsksThePersonWhetherATicketWorks(t *testing.T) {
	h := newTalkers(t)
	git := boardtest.New(t, "gitea")
	git.Clock = time.Now
	in := filepath.Join(h.repos, "a")
	h.git(in, "init", "-q")
	h.git(in, "remote", "add", "origin", git.Repo()+".git")
	h.connects(git)
	h.person.Scribe = board.NewScribe(h.rt.StateDir(), someLog(t), h.rt.Holding)
	h.person.rt.KeepLog(h.person.Scribe.Log())
	h.gives()
	for name, role := range map[string]string{"ann": "tech-lead", "bob": "backend-developer", "eve": "qa-engineer"} {
		h.asked(name, "shop", role)
		h.itsOwn(name)
	}
	git.Add(boardtest.Issue{Title: "Order page", Text: "Proven when: a guest orders a bread", Labels: []string{"status/completed", "points/3"}})
	if err := h.rt.GiveTicket("bob", runtime.Ticket{Repo: git.Repo(), Number: 1}); err != nil {
		t.Fatal(err)
	}
	if err := h.person.Scribe.Read(t.Context(), git.Repo()); err != nil {
		t.Fatal(err)
	}

	h.person.Phones = phonesOf(t, aHub(t))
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
	h.person.followCourses()
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	go h.person.RingPhones(ctx)
	go h.person.KeepsForYou(ctx) // its round comes only each minute
	b := newBells()
	w, err := core.Listen(connection, "", b)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()

	page := http.NewServeMux()
	page.Handle("/", h.page())
	page.HandleFunc("/api/v1/kanban/move", h.person.kanbanMove)
	const why = "Look at the yellow of the first page in your shop."
	asks := func(when string) (id string) {
		t.Helper()
		if said, refused := h.call("ann", "prove", map[string]any{"number": 1, "by": "operator", "why": why}); refused {
			t.Fatalf("%s: %s", when, said)
		}
		note := b.shows(t, "rings: ann · shop: Ticket 1, Order page: does it work? [It works|It does not work|You decide]")
		for name, way := range map[string]http.Handler{"page": h.firstPage(), "phone": h.phone()} {
			got := h.home(way, "")
			if got.ForYou != 1 || len(got.Questions) != 1 || got.Questions[0].Ticket != 1 || got.Questions[0].Why != why || !slices.Equal(got.Questions[0].Choices, []string{"It works", "It does not work"}) || !strings.Contains(got.Says, "one question waits for you") {
				t.Fatalf("%s: Home on the %s has %d for the person, %+v, and says %q", when, name, got.ForYou, got.Questions, got.Says)
			}
			if id = got.Questions[0].ID; note.Question != id {
				t.Errorf("%s: the note answers %q, and Home %q", when, note.Question, id)
			}
		}
		h.waits(when, "1 0")
		return id
	}
	gone := func(when, column, how, said string) {
		t.Helper()
		began := time.Now()
		for h.home(h.firstPage(), "").ForYou != 0 {
			if time.Since(began) > 20*time.Second {
				t.Fatalf("%s: it still waits for the person", when)
			}
			time.Sleep(50 * time.Millisecond)
		}
		h.waits(when, "0 0")
		if err := h.person.Scribe.Read(t.Context(), git.Repo()); err != nil {
			t.Fatal(err)
		}
		if table, err := h.person.Scribe.Table(t.Context(), git.Repo(), true); err != nil || len(table.Cards) != 1 || table.Cards[0].Column != column {
			t.Errorf("%s: the ticket is not in %s: %+v %v", when, column, table.Cards, err)
		}
		var chat struct{ Messages []chatRow } // the same question says there what became of it
		h.says(http.MethodGet, "/ann/messages", nil, 200, &chat)
		var last *foryou.Item
		for _, m := range chat.Messages {
			if m.Item != nil && m.Item.Kind == foryou.Question {
				last = m.Item
			}
		}
		if last == nil || last.Open() || string(last.How) != how || !strings.Contains(last.Said, said) {
			t.Errorf("%s: in the chat it is %+v, and not %q with %q", when, last, how, said)
		}
	}
	says := func(way http.Handler, path string, body map[string]any, code int) {
		t.Helper()
		if rec := h.ask(way.ServeHTTP, http.MethodPost, path, body); rec.Code != code {
			t.Fatalf("%s %v: %d %s", path, body, rec.Code, rec.Body)
		}
	}
	again := func() { // it is repaired and handed in again
		t.Helper()
		git.Edit(1, func(i *boardtest.Issue) { i.Labels = []string{"status/completed", "points/3"} })
		if err := h.person.Scribe.Read(t.Context(), git.Repo()); err != nil {
			t.Fatal(err)
		}
	}

	if said, refused := h.call("bob", "prove", map[string]any{"number": 1, "by": "operator", "why": why}); !refused {
		t.Errorf("a helper asks the person: %s", said)
	}
	h.waits("after a helper has tried it", "0 0")

	id := asks("the first time")
	says(h.phone(), "/api/v1/for-you/"+id+"/answer", map[string]any{"text": "It does not work: the yellow is too pale."}, 201)
	gone("when they have said on the phone that it does not work", ledger.InWork, "answered", "It does not work: the yellow is too pale.")

	again()
	asks("when it is repaired")
	if said, refused := h.call("ann", "write_ticket", map[string]any{"number": 1, "column": "in-progress"}); refused {
		t.Fatal(said)
	}
	gone("when its lead takes it back", ledger.InWork, "closed", "does not wait for its proof any more")

	again()
	asks("when it is in again")
	if said, refused := h.call("eve", "prove", map[string]any{"number": 1, "passed": false, "seen": "On a small phone the button for the order lies under the clock."}); refused {
		t.Fatal(said)
	}
	gone("when somebody else has seen that it does not work", ledger.InWork, "closed", "does not wait for its proof any more")

	again()
	asks("after that")
	git.Edit(1, func(i *boardtest.Issue) { i.Labels = []string{"status/in-progress", "points/3"} })
	if err := h.person.Scribe.Read(t.Context(), git.Repo()); err != nil {
		t.Fatal(err)
	}
	gone("when somebody takes it back at the Git server", ledger.InWork, "closed", "does not wait for its proof any more")

	again()
	asks("once more")
	says(page, "/api/v1/kanban/move", map[string]any{"repo": git.Repo(), "number": 1, "to": ledger.Proven}, 200)
	gone("when they have said in its sheet that it works", ledger.Proven, "answered", "It works")
	if is := git.See(1); !is.Closed {
		t.Errorf("it is proven, and still open: %+v", is)
	}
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
