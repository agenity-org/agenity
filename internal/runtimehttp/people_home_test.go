package runtimehttp

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/board"
	"github.com/agenity-org/agenity/internal/board/boardtest"
	"github.com/agenity-org/agenity/internal/foryou"
	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/persistence"
	"github.com/agenity-org/agenity/internal/rooms"
	"github.com/agenity-org/agenity/internal/runtime"
	"github.com/agenity-org/agenity/mobile/core"
)

// Home, the questions, what somebody has kept and the first answer belong to one person each (docs/adr/0029, 0031).

// theShop is a project of Ada with ann, who leads it, and in it dora, an agent of Grace, who leads the bakery with cat.
func theShop(t *testing.T, how string) *twoPeople {
	h := theTwo(t, how)
	h.can.Store(true)
	h.gives()
	h.asked("ann", "shop", "tech-lead")
	for name, team := range map[string]string{"dora": "shop", "cat": "bakery"} {
		role := map[string]string{"shop": "qa-engineer", "bakery": "tech-lead"}[team]
		b, _ := json.Marshal(map[string]any{"name": name, "agent": "sovereign-shell", "team": team, "roles": []string{role}, "cwd": filepath.Join(h.repos, "a")})
		answer(t, h.person, h.grace(), "POST", "/api/v1/sessions", string(b), 201, nil)
		h.container()
	}
	return h
}

// agent is what an agent tells a person, as its tool sends it.
func (h *twoPeople) agent(name, kind, body string, more ...string) string {
	h.t.Helper()
	got := h.talkers.tells(name, kind, body, more...)
	for _, key := range []string{"question", "decision"} {
		if id, is := got[key].(string); is {
			return id
		}
	}
	return ""
}

func (h *twoPeople) homeOf(token, query string) (got home) {
	h.t.Helper()
	answer(h.t, h.person, token, "GET", "/api/v1/home"+query, "", 200, &got)
	return got
}

func (h *twoPeople) forYouOf(token string) (questions, look []foryou.Item) {
	h.t.Helper()
	var got struct {
		Questions []foryou.Item
		Look      []foryou.Item `json:"to_look_at"`
	}
	answer(h.t, h.person, token, "GET", "/api/v1/for-you", "", 200, &got)
	return got.Questions, got.Look
}

func (h *twoPeople) numberOf(token string) string {
	h.t.Helper()
	var got struct {
		ForYou int `json:"for_you"`
		Look   int `json:"to_look_at"`
	}
	answer(h.t, h.person, token, "GET", "/api/v1/chats", "", 200, &got)
	return fmt.Sprint(got.ForYou, " ", got.Look)
}

// finds is each way on which somebody who may read the projects comes to one of these words.
func (h *twoPeople) finds(token string, words ...string) (where []string) {
	h.t.Helper()
	all := []string{"/api/v1/home", "/api/v1/home?project=shop", "/api/v1/home?at=" + url.QueryEscape(time.Now().UTC().Format(time.RFC3339)), "/api/v1/for-you", "/api/v1/kept", "/api/v1/chats", "/api/v1/chats/ann/messages",
		"/api/v1/chats/dora/messages", "/api/v1/chats/cat/messages", "/api/v1/chats/" + runtime.Itself + "/messages", "/api/v1/teams/shop/messages", "/api/v1/teams/bakery/messages", "/api/v1/transcript?teams=all", "/api/v1/teams/shop/course", "/api/v1/inbox", "/api/v1/events?limit=500",
		"/api/v1/tasks", "/api/v1/tasks?to=ann", "/api/v1/tasks?to=" + runtime.Itself}
	var tasks struct{ Tasks []struct{ ID string } }
	answer(h.t, h.person, token, "GET", "/api/v1/tasks", "", 200, &tasks)
	for _, one := range tasks.Tasks {
		all = append(all, "/api/v1/tasks/"+one.ID)
	}
	for _, path := range all {
		r := httptest.NewRequest(http.MethodGet, path, nil)
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		h.person.Handler().ServeHTTP(w, r)
		for _, word := range words {
			if strings.Contains(w.Body.String(), word) {
				where = append(where, path+" has "+word)
			}
		}
	}
	return where
}

// nobodyElse checks that these words are on no way of this person.
func (h *twoPeople) nobodyElse(who, token string, words ...string) {
	h.t.Helper()
	if where := h.finds(token, words...); len(where) > 0 {
		h.t.Errorf("%s finds them:\n  %s", who, strings.Join(where, "\n  "))
	}
}

func TestAQuestionBelongsToOnePerson(t *testing.T) {
	for _, how := range []string{"link", "company"} {
		t.Run(how, func(t *testing.T) {
			h := theShop(t, how)
			ada := h.person.nameOf("")
			const why, more = "why=It is your money, moonbeam.", "choices=copperbank|silverbank"
			id := h.agent("ann", "question", "Which bank shall the starfish use?", why, more)
			waits := func(token string) (ids []string) {
				questions, _ := h.forYouOf(token)
				for _, q := range questions {
					ids = append(ids, q.ID)
				}
				return ids
			}
			same(t, "for Ada, who has begun the shop", waits(h.ada()), id)
			same(t, "for Grace", waits(h.grace()))
			if a, g := h.numberOf(h.ada()), h.numberOf(h.grace()); a != "1 0" || g != "0 0" {
				t.Errorf("the red number is %q for Ada and %q for Grace", a, g)
			}
			if a, g := h.person.newestCall(h.person.inNameOf(t.Context(), "")), h.person.newestCall(h.person.inNameOf(t.Context(), h.graceID)); a.IsZero() || !g.IsZero() {
				t.Errorf("the phone of Ada rings at %v and that of Grace at %v", a, g)
			}
			same(t, "what Grace reads in the project", h.sees(h.grace(), "ann"), "ann: A question to "+ada+". Nobody else reads it.")
			if c := h.chatOf(h.grace(), "ann"); c.Unread != 0 || c.Last != nil || len(c.Open) > 0 || c.Calls != nil {
				t.Errorf("in the list of Grace: %+v", c)
			}
			if says := h.homeOf(h.grace(), "?project=shop").Says; !strings.HasSuffix(says, "nobody is at work: it has asked "+ada+" something.") {
				t.Errorf("Grace reads why nothing happens there: %s", says)
			}
			if got := h.homeOf(h.ada(), "?project=shop"); got.ForYou != 1 || len(got.Questions) != 1 || got.Waited[len(got.Waited)-1].Asked != 1 {
				t.Errorf("Ada's first page: %+v", got)
			}
			if got := h.homeOf(h.grace(), ""); got.ForYou != 0 || len(got.Questions) != 0 || got.Waited[len(got.Waited)-1].Asked != 0 {
				t.Errorf("Grace's first page: %+v", got)
			}
			secret := []string{"starfish", "moonbeam", "copperbank", "The one of my aunt"}
			h.nobodyElse("Grace", h.grace(), secret...)

			// Grace answers it, on each way that there is.
			for path, body := range map[string]string{"/answer": `{"text":"Mine, of course"}`, "/take-back": `{}`, "/keep": `{"for":"me"}`} {
				answer(t, h.person, h.grace(), "POST", "/api/v1/for-you/"+id+path, body, 404, nil)
			}
			answer(t, h.person, h.grace(), "POST", "/api/v1/chats/ann/messages", `{"body":"Mine, of course","answers":["`+id+`"]}`, 201, nil)
			h.writes(h.grace(), "ann", "It is mine.") // it is the only question that waits there, and not for her
			h.tells(h.grace(), "Tell ann that it is my bank.")
			h.above.Answers("ann", &[]string{id}, "Mine.")
			h.above.Answers("ann", nil, "Mine.")
			projects, err := h.above.Projects(t.Context())
			h.works("the projects", err)
			shows := fmt.Sprintf("%+v %s", projects, h.typed())
			for _, word := range secret {
				if strings.Contains(shows, word) {
					t.Errorf("Agenity knows %q while it speaks with Grace: %s", word, shows)
				}
			}
			h.ends("Done.")
			same(t, "for Ada, after all that", waits(h.ada()), id)

			// Ada answers it, and nobody else reads what.
			answer(t, h.person, h.ada(), "POST", "/api/v1/for-you/"+id+"/answer", `{"text":"The one of my aunt."}`, 201, nil)
			same(t, "for Ada, who has answered", waits(h.ada()))
			h.nobodyElse("Grace", h.grace(), secret...)
			if got := h.sees(h.grace(), "ann"); got[len(got)-1] != ada+": An answer to a question. Only "+ada+" and the agent read it." {
				t.Errorf("Grace reads %q", got)
			}
			if got := h.sees(h.ada(), "ann"); got[len(got)-1] != "I: The one of my aunt." || len(h.finds(h.ada(), "starfish")) < 3 {
				t.Errorf("Ada reads %q", got)
			}

			// Grace has written to ann, who asks her back: the same words, and neither does she read what Ada has said, nor Ada this.
			_, info := h.rt.Get("ann")
			by := runtime.Caller{ID: info.AgentID, Name: "ann"}
			h.rt.HeardPerson(by)
			h.rt.AnswersTo(by, "the message of Grace", h.graceID)
			got := h.talkers.tells("ann", "question", "Which bank shall the starfish use?", why)
			if s := fmt.Sprint(got); strings.Contains(s, "aunt") {
				t.Errorf("ann hears the answer of Ada as that of Grace: %s", s)
			}
			hers, _ := got["question"].(string)
			same(t, "for Grace, who has written to ann", waits(h.grace()), hers)
			same(t, "for Ada then", waits(h.ada()))
			answer(t, h.person, h.ada(), "POST", "/api/v1/for-you/"+hers+"/answer", `{"text":"No."}`, 404, nil)

			// Another agent of Grace leads its own project: it asks her, and cannot end a question of somebody else.
			cats := h.agent("cat", "question", "How sweet is the bread?", "why=You eat it.")
			same(t, "for Grace, from her own project", waits(h.grace()), hers, cats)
			h.nobodyElse("Ada", h.ada(), "sweet")
		})
	}
}

// An agent of Ada reads what Grace has written to it, with its own tool as it does in life. What it asks and says then is
// for Grace, and stands under her words.
func TestAnAgentAnswersWhoeverHasWrittenToIt(t *testing.T) {
	h := theTwo(t, "link")
	h.can.Store(true)
	h.gives()
	h.asked("ann", "shop", "tech-lead")
	h.itsOwn("ann")
	reads := func() {
		t.Helper()
		_, all := h.rt.WorksForTest("ann")
		if len(all) == 0 {
			t.Fatal("nothing waits for ann")
		}
		for _, id := range all {
			if said, refused := h.call("ann", "get_task", map[string]any{"taskID": id}); refused {
				t.Fatal(said)
			}
		}
	}
	waits := func(token string) (texts []string) {
		questions, _ := h.forYouOf(token)
		for _, q := range questions {
			texts = append(texts, q.Text)
		}
		return texts
	}
	last := func(token string) chatRow {
		t.Helper()
		var got struct{ Messages []chatRow }
		answer(t, h.person, token, "GET", "/api/v1/chats/ann/messages", "", 200, &got)
		return got.Messages[len(got.Messages)-1]
	}
	h.writes(h.grace(), "ann", "Can we sell simit?")
	hers := last(h.grace()).ID
	reads()
	h.talkers.tells("ann", "answer", "Yes, from Monday on.")
	if is := last(h.grace()); is.Body != "Yes, from Monday on." || is.Answers != hers {
		t.Errorf("Grace reads %q as the answer to %q, and has written %q", is.Body, is.Answers, hers)
	}
	h.writes(h.grace(), "ann", "And who bakes them?")
	reads()
	h.talkers.tells("ann", "question", "Shall your aunt bake them?", "why=Only you know her.")
	same(t, "for Grace, who has written to ann", waits(h.grace()), "Shall your aunt bake them?")
	same(t, "for Ada, for whom ann works", waits(h.ada()))
	h.nobodyElse("Ada", h.ada(), "aunt")
}

// A phone in the pocket shows what waits for whoever it belongs to: the note, its buttons and the number at the icon.
func TestTheNotesOfAPhoneAreForItsPerson(t *testing.T) {
	h := theShop(t, "link")
	hub := httptest.NewServer(rooms.NewHub())
	defer hub.Close()
	h.person.Phones = phonesOf(t, hub.URL)
	go h.person.Phones.Serve(h.person.ForPhones())
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	go h.person.RingPhones(ctx)
	closed := func(token string) (*core.Waiting, *bells) {
		var invited struct{ Link string }
		answer(t, h.person, token, "POST", "/api/v1/phones", "{}", 0, &invited)
		connection, err := core.Connect(invited.Link, "mine")
		h.works("connects the phone", err)
		for _, one := range h.person.Phones.List() {
			h.works("turns the bell on", h.person.Phones.Rings(one.ID, true))
		}
		b := newBells()
		w, err := core.Listen(connection, "", b)
		h.works("listens", err)
		b.until(t, "it has looked, without a bell", func() bool { return b.looks > 0 })
		return w, b
	}
	adas, ada := closed(h.ada())
	defer adas.Close()
	graces, grace := closed(h.grace())
	defer graces.Close()

	bank := h.agent("ann", "question", "Which bank shall the starfish use?", "why=It is your money.", "choices=copperbank|silverbank")
	note := ada.shows(t, "rings: Tech Lead · shop: Which bank shall the starfish use? [copperbank|silverbank|You decide]")
	bread := h.agent("cat", "question", "How sweet is the bread?", "why=You eat it.")
	hers := grace.shows(t, "rings: Tech Lead · bakery: How sweet is the bread? [You decide]") // and not that of Ada before it
	if note.Question != bank || hers.Question != bread {
		t.Errorf("the notes answer %q and %q", note.Question, hers.Question)
	}
	ada.until(t, "one question for Ada", func() bool { return ada.count == 1 })
	grace.until(t, "one question for Grace", func() bool { return grace.count == 1 })

	// What the phone of Grace says to the question of Ada is no answer, and Ada's own tap is one.
	if err := graces.Answer("ann", bank, "silverbank"); err == nil {
		t.Error("the phone of Grace answers the question of Ada")
	}
	if questions, _ := h.forYouOf(h.ada()); len(questions) != 1 || questions[0].ID != bank {
		t.Errorf("for Ada, after that: %+v", questions)
	}
	h.works("Ada taps on her note", adas.Answer(note.Chat, note.Question, "copperbank"))
	ada.until(t, "nothing waits for Ada", func() bool { return ada.count == 0 })
	h.works("Grace taps on hers", graces.Answer(hers.Chat, hers.Question, "You decide"))
	grace.until(t, "nothing waits for Grace", func() bool { return grace.count == 0 })
	if got := h.sees(h.ada(), "ann"); got[len(got)-1] != "I: copperbank" {
		t.Errorf("Ada reads %q", got)
	}
	if got := h.sees(h.grace(), "cat"); got[len(got)-1] != "I: You decide" {
		t.Errorf("Grace reads %q", got)
	}
	h.nobodyElse("Grace", h.grace(), "starfish", "copperbank")
	if more := append(ada.rest(), grace.rest()...); len(more) > 0 {
		t.Errorf("they show more than their own question:\n  %s", strings.Join(more, "\n  "))
	}
	if strings.Contains(grace.kept, "starfish") || strings.Contains(ada.kept, "bread") {
		t.Error("a phone keeps the question of somebody else")
	}
}

// Whether a ticket works is asked of one person as everything else. The others can say it too, on the Board, for the ticket
// belongs to all of them: then the question is over, nobody has it that its person has answered, and whoever asked hears it.
func TestWhetherATicketWorksIsAskedOfOnePerson(t *testing.T) {
	h := theTwo(t, "link")
	h.can.Store(true)
	git, _ := h.sells()
	git.Clock = time.Now
	made := 3
	reads := func() {
		t.Helper()
		h.works("the log", h.person.Scribe.Read(t.Context(), git.Repo()))
	}
	const why = "Look at the moonbeam in your shop."
	asks := func(title string) (number int, id string) {
		t.Helper()
		made++
		git.Add(boardtest.Issue{Title: title, Text: "Proven when: it is there", Labels: []string{"status/completed", "points/3"}})
		h.works("the ticket", h.rt.GiveTicket("bob", runtime.Ticket{Repo: git.Repo(), Number: made}))
		reads()
		_, err := h.person.Scribe.AsksForProof(t.Context(), git.Repo(), made, ledger.By{Agent: "ann"}, ledger.By{Person: true}, ledger.By{Agent: "bob"}, why, strings.TrimSpace)
		h.works("to ask for its proof", err)
		q, _ := h.rt.AsksPerson("ann", foryou.Item{Text: fmt.Sprintf("Ticket %d, %s: does it work?", made, title), Why: why, Choices: []string{board.Works, board.WorksNot}, Ticket: made, Repo: git.Repo(), Proof: true})
		return made, q.ID
	}
	// What the Board and the sheet of a ticket say to somebody: whom it waits for, and "" for "you".
	waitsFor := func(token string, number int) string {
		t.Helper()
		var table board.Table
		var sheet board.Sheet
		answer(t, h.person, token, "GET", "/api/v1/kanban?repo="+url.QueryEscape(git.Repo()), "", 200, &table)
		answer(t, h.person, token, "GET", fmt.Sprint("/api/v1/teams/shop/tickets/", number), "", 200, &sheet)
		for _, c := range table.Cards {
			if c.Number == number && (c.Asked != ledger.Person || c.WaitsFor != sheet.Card.WaitsFor) {
				t.Errorf("the Board says that #%d waits for %q %q, and its sheet %q", number, c.Asked, c.WaitsFor, sheet.Card.WaitsFor)
			}
		}
		return sheet.Card.WaitsFor
	}
	column := func(number int) string {
		t.Helper()
		reads()
		table, err := h.person.Scribe.Table(t.Context(), git.Repo(), true)
		h.works("the Board", err)
		for _, c := range table.Cards {
			if c.Number == number {
				return c.Column
			}
		}
		return "nowhere"
	}
	puts := func(number int, to, said string) {
		t.Helper()
		body, _ := json.Marshal(map[string]any{"repo": git.Repo(), "number": number, "to": to, "said": said})
		answer(t, h.person, h.grace(), "POST", "/api/v1/kanban/move", string(body), 200, nil)
	}
	heard := func(who, words string) (times int) {
		for _, row := range h.talk("shop") {
			if strings.Contains(row, words) && strings.Contains(row, "delivered "+who) {
				times++
			}
		}
		return times
	}
	over := func(when, id string) {
		t.Helper()
		if a, g := h.numberOf(h.ada()), h.numberOf(h.grace()); a != "0 0" || g != "0 0" {
			t.Errorf("%s the red number is %q for Ada and %q for Grace", when, a, g)
		}
		if is, _ := h.rt.ForYou().One(id); is.How != foryou.Closed || is.Said != fmt.Sprintf("Ticket #%d does not wait for its proof any more.", is.Ticket) {
			t.Errorf("%s the question to Ada ends as %q: %q", when, is.How, is.Said)
		}
		for _, line := range h.sees(h.ada(), "ann") {
			if strings.HasPrefix(line, "I: It ") {
				t.Errorf("%s Ada has said %q", when, line)
			}
		}
		h.nobodyElse("Grace", h.grace(), "moonbeam")
	}

	n, id := asks("Seats")
	if a, g := h.numberOf(h.ada()), h.numberOf(h.grace()); a != "1 0" || g != "0 0" {
		t.Errorf("the red number is %q for Ada and %q for Grace", a, g)
	}
	h.nobodyElse("Grace", h.grace(), "moonbeam")
	if a, g := waitsFor(h.ada(), n), waitsFor(h.grace(), n); a != "" || g != "Ada" {
		t.Errorf("on the Board it waits for %q as Ada reads it, and for %q as Grace does", a, g)
	}

	// Grace says it to ann, answers it by its name, and speaks with Agenity about it. It is not hers.
	h.writes(h.grace(), "ann", "It works.")
	answer(t, h.person, h.grace(), "POST", "/api/v1/chats/ann/messages", `{"body":"It works","answers":["`+id+`"]}`, 201, nil)
	answer(t, h.person, h.grace(), "POST", "/api/v1/for-you/"+id+"/answer", `{"text":"It works"}`, 404, nil)
	h.tells(h.grace(), "Tell ann that it works.")
	h.above.Answers("ann", &[]string{id}, "It works")
	h.above.Answers("ann", nil, "It works")
	h.ends("Done.")
	if is, _ := h.rt.ForYou().One(id); !is.Open() || column(n) != ledger.Unproven {
		t.Errorf("Grace has answered for Ada: %+v, and the ticket is %s", is, column(n))
	}

	// On the Board she can say it. ann hears that it works, and nobody says that Ada has answered.
	puts(n, ledger.Proven, "")
	if got := column(n); got != ledger.Proven {
		t.Errorf("Grace has seen it work, and it is %s", got)
	}
	over("when Grace has seen it work", id)
	if got := heard("ann", fmt.Sprintf("Ticket #%d “Seats” works.", n)); got != 1 {
		t.Errorf("ann hears %d times that it works: %q", got, h.talk("shop"))
	}

	// It does not work: whoever builds it hears what she saw, and whoever asked too.
	n, id = asks("Lamps")
	puts(n, ledger.InWork, "They are too dark.")
	over("when Grace has seen that it does not work", id)
	for _, who := range []string{"ann", "bob"} {
		if got := heard(who, fmt.Sprintf("Ticket #%d “Lamps” does not work yet: They are too dark.", n)); got != 1 {
			t.Errorf("%s hears it %d times: %q", who, got, h.talk("shop"))
		}
	}

	// Both were asked. The answer of Grace is hers, and that of Ada is not needed any more.
	n, id = asks("Doors")
	_, info := h.rt.Get("ann")
	by := runtime.Caller{ID: info.AgentID, Name: "ann"}
	h.rt.HeardPerson(by)
	h.rt.AnswersTo(by, "the message of Grace", h.graceID)
	q, _ := h.rt.AsksPerson("ann", foryou.Item{Text: fmt.Sprintf("Ticket %d, Doors: does it work?", n), Choices: []string{board.Works, board.WorksNot}, Ticket: n, Repo: git.Repo(), Proof: true})
	if a, g := h.numberOf(h.ada()), h.numberOf(h.grace()); a != "1 0" || g != "1 0" {
		t.Errorf("both were asked, and the red number is %q for Ada and %q for Grace", a, g)
	}
	if a, g := waitsFor(h.ada(), n), waitsFor(h.grace(), n); a != "" || g != "" {
		t.Errorf("both were asked, and it waits for %q as Ada reads it, and for %q as Grace does", a, g)
	}
	answer(t, h.person, h.grace(), "POST", "/api/v1/for-you/"+q.ID+"/answer", `{"text":"It works"}`, 201, nil)
	if is, _ := h.rt.ForYou().One(q.ID); is.How != foryou.Answered || column(n) != ledger.Proven {
		t.Errorf("the answer of Grace: %+v, and the ticket is %s", is, column(n))
	}
	over("when Grace has answered hers", id)
	if got := heard("ann", fmt.Sprintf("Ticket #%d “Doors” works.", n)); got != 0 {
		t.Errorf("ann has the answer of Grace, and hears it %d times more", got)
	}
}

// All of a project is proven, and one of its agents has asked Ada something. To Grace it is not finished either.
func TestAProjectThatWaitsForSomebodyIsNotFinished(t *testing.T) {
	h := theTwo(t, "link")
	h.can.Store(true)
	git, _ := h.sells()
	for _, n := range []int{2, 3} {
		git.Edit(n, func(i *boardtest.Issue) { i.Closed = true })
	}
	b, _ := json.Marshal(map[string]any{"name": "cat", "agent": "sovereign-shell", "team": "bakery", "roles": []string{"tech-lead"}, "cwd": filepath.Join(h.repos, "a")})
	answer(t, h.person, h.grace(), "POST", "/api/v1/sessions", string(b), 201, nil)
	h.container()
	h.person.steps = func() map[string]bool { return nil }
	says := func(token string) string {
		for _, p := range h.homeOf(token, "").Projects {
			if p.Name == "shop" {
				return h.homeOf(token, "").Says + " " + p.Says
			}
		}
		return ""
	}
	finished := func(token string) bool { // both projects have the same repository
		got := says(token)
		return strings.HasPrefix(got, "Your 2 projects are finished. ") && strings.Contains(got, " Finished: ")
	}
	eventually(t, "they are finished for both", func() bool { return finished(h.ada()) && finished(h.grace()) })
	id := h.agent("ann", "question", "Shall the starfish go online?", "why=It is your name.")
	if got := says(h.ada()); !strings.HasPrefix(got, "“bakery” is finished. ") || !strings.HasSuffix(got, "nobody is at work: one question waits for you.") {
		t.Errorf("Ada reads: %s", got)
	}
	if got := says(h.grace()); !strings.HasPrefix(got, "“bakery” is finished. ") || !strings.HasSuffix(got, "nobody is at work: it has asked Ada something.") {
		t.Errorf("Grace reads: %s", got)
	}
	answer(t, h.person, h.ada(), "POST", "/api/v1/for-you/"+id+"/answer", `{"text":"Yes"}`, 201, nil)
	if !finished(h.grace()) {
		t.Errorf("Grace reads, when it is answered: %s", says(h.grace()))
	}
}

func TestADecisionIsTakenBackByItsPerson(t *testing.T) {
	h := theShop(t, "link")
	id := h.agent("ann", "decision", "The starfish pays with tax.")
	if got := h.homeOf(h.ada(), ""); len(got.Decided) != 1 || got.Decided[0].ID != id || len(got.News) != 1 {
		t.Errorf("Ada's first page: %+v", got)
	}
	if got := h.homeOf(h.grace(), ""); len(got.Decided) != 0 || len(got.News) != 0 {
		t.Errorf("Grace's first page: %+v", got)
	}
	same(t, "in the project", h.sees(h.grace(), "ann"), "ann: A decision for Ada. Nobody else reads it.")
	h.nobodyElse("Grace", h.grace(), "starfish")
	answer(t, h.person, h.grace(), "POST", "/api/v1/for-you/"+id+"/take-back", "{}", 404, nil)
	answer(t, h.person, h.ada(), "POST", "/api/v1/for-you/"+id+"/take-back", "{}", 201, nil)
	h.nobodyElse("Grace", h.grace(), "starfish", "take this back")

	// What an agent has finished is of the project, and everybody there reads it.
	h.agent("ann", "finished", "The menu is online.")
	for who, token := range map[string]string{"Ada": h.ada(), "Grace": h.grace()} {
		if got := h.homeOf(token, "?project=shop"); len(got.News) != 1 || got.News[0].Text != "The menu is online." {
			t.Errorf("%s reads as new: %+v", who, got.News)
		}
	}
	// And whoever has looked at it has: for the other one it is new still.
	answer(t, h.person, h.grace(), "POST", "/api/v1/home/visit", `{"project":"shop"}`, 200, nil)
	h.rt.ForYou().Visits(h.graceID, "shop", time.Now().Add(2*time.Hour)) // she comes again later
	if a, g := h.homeOf(h.ada(), "?project=shop"), h.homeOf(h.grace(), "?project=shop"); len(a.News) != 1 || len(g.News) != 0 || !a.First || g.First {
		t.Errorf("after a visit of Grace, Ada: %+v, Grace: %+v", a.News, g.News)
	}
	answer(t, h.person, h.ada(), "POST", "/api/v1/home/visit", `{"project":"shop"}`, 200, nil)
	if v := h.rt.ForYou().Since("", "shop", time.Now().Add(time.Hour)); v.IsZero() || time.Since(v) > time.Minute {
		t.Errorf("the visit of Ada: %v", v)
	}
}

func TestWhatIsKeptForMeNobodyElseSees(t *testing.T) {
	h := theShop(t, "link")
	in := filepath.Join(h.repos, "a")
	h.git(in, "init", "-q")
	h.looksInto(in)
	h.lays(map[string]string{filepath.Join(in, "ring.html"): "<p>For the wedding of the starfish</p>"})
	shows := func(agent, token string) (id string) {
		t.Helper()
		h.agent(agent, "look", "The ring, moonbeam.", "files=ring.html")
		_, look := h.forYouOf(token)
		if len(look) != 1 {
			t.Fatalf("%s shows %+v", agent, look)
		}
		return look[0].ID
	}
	kept := func(token string) (ids []string, folder string) {
		t.Helper()
		var got struct {
			Kept   []foryou.Mine
			Folder string
		}
		answer(t, h.person, token, "GET", "/api/v1/kept", "", 200, &got)
		for _, m := range got.Kept {
			ids = append(ids, m.ID)
		}
		return ids, got.Folder
	}
	secret := []string{"starfish", "moonbeam", "ring.html"}
	id := shows("ann", h.ada())
	file := "/api/v1/for-you/" + id + "/files/0"
	answer(t, h.person, h.ada(), "GET", file, "", 200, nil)
	answer(t, h.person, h.grace(), "GET", file, "", 404, nil)
	same(t, "in the project", h.sees(h.grace(), "ann"), "ann: Something for Ada to look at. Nobody else sees it.")
	for _, whom := range []string{"me", "project", "nobody"} {
		answer(t, h.person, h.grace(), "POST", "/api/v1/for-you/"+id+"/keep", `{"for":"`+whom+`"}`, 404, nil)
	}
	answer(t, h.person, h.ada(), "POST", "/api/v1/for-you/"+id+"/keep", `{"for":"me"}`, 200, nil)

	all, folder := kept(h.ada())
	same(t, "kept by Ada", all, id)
	if folder != h.rt.ForYou().MineAt() || h.homeOf(h.ada(), "").Kept != 1 || h.homeOf(h.grace(), "").Kept != 0 {
		t.Errorf("Ada reads that it lies in %q", folder)
	}
	mine := "/api/v1/kept/" + id
	answer(t, h.person, h.ada(), "GET", mine+"/files/0", "", 200, nil)
	answer(t, h.person, h.grace(), "GET", mine+"/files/0", "", 404, nil)
	answer(t, h.person, h.grace(), "DELETE", mine, "", 200, nil) // as for one that is gone: she does not learn that it is there
	all, _ = kept(h.ada())
	same(t, "kept by Ada, whom Grace cannot take it from", all, id)
	h.nobodyElse("Grace", h.grace(), secret...)

	// Neither through Agenity itself, nor through an agent of Grace that works in the shop.
	h.tells(h.grace(), "What has Ada kept?")
	projects, err := h.above.Projects(t.Context())
	h.works("the projects", err)
	know := fmt.Sprintf("%+v %s", projects, h.typed())
	h.ends("I do not know.")
	for _, tool := range []string{"list", "list_teams", "list_memberships", "tickets", "choices", "list_reviews"} {
		said, _ := h.call("dora", tool, map[string]any{"team": "shop"})
		know += said
	}
	for _, word := range append(secret, h.rt.ForYou().MineAt()) {
		if strings.Contains(know, word) {
			t.Errorf("Agenity or the agent of Grace knows %q: %s", word, know)
		}
	}

	// Grace has kept something too. Ada, whose Agenity it is, reads that no more than Grace hers.
	hers := shows("cat", h.grace())
	var is struct{ Item foryou.Item }
	answer(t, h.person, h.grace(), "POST", "/api/v1/for-you/"+hers+"/keep", `{"for":"me"}`, 200, &is)
	if strings.Contains(is.Item.Where, h.rt.ForYou().MineAt()) {
		t.Errorf("Grace, whose computer that is not, reads %q", is.Item.Where)
	}
	all, folder = kept(h.grace())
	same(t, "kept by Grace", all, hers)
	if folder != "" {
		t.Errorf("Grace reads that it lies in %q", folder)
	}
	all, _ = kept(h.ada())
	same(t, "kept by Ada then", all, id)
	answer(t, h.person, h.ada(), "GET", "/api/v1/kept/"+hers+"/files/0", "", 404, nil)
	answer(t, h.person, h.grace(), "DELETE", "/api/v1/kept/"+hers, "", 200, nil)
	if all, _ = kept(h.grace()); len(all) > 0 {
		t.Errorf("Grace has thrown hers away: %q", all)
	}
}

func TestTheFirstAnswerIsForWhoeverAsked(t *testing.T) {
	was := firstWithin
	t.Cleanup(func() { firstWithin = was })
	firstWithin = 20 * time.Second
	h := theShop(t, "link")
	h.agent("ann", "question", "Which bank shall the starfish use?", "why=It is your money.")
	var busy atomic.Bool
	h.person.steps = func() map[string]bool { return map[string]bool{"ann": busy.Load()} }
	h.tells(h.ada(), "good morning")
	h.ends("Good morning.")
	busy.Store(true)
	first := func(token, text string) *foryou.First {
		t.Helper()
		var got struct{ Messages []chatRow }
		answer(t, h.person, token, "GET", "/api/v1/chats/ann/messages", "", 200, &got)
		for _, m := range got.Messages {
			if m.Body == text {
				return m.First
			}
		}
		t.Fatalf("no message %q in %+v", text, got.Messages)
		return nil
	}

	// Agenity is in the conversation of Ada. It does not begin another one for this, and the daemon says what it knows.
	h.writes(h.grace(), "ann", "How far is the menu?")
	eventually(t, "Grace gets a first answer", func() bool { return first(h.grace(), "How far is the menu?") != nil })
	if got := first(h.grace(), "How far is the menu?"); got.By != "" || !strings.Contains(got.Text, "is in the middle of a step") {
		t.Errorf("Grace reads %+v", got)
	}
	if got := first(h.ada(), "How far is the menu?"); got != nil {
		t.Errorf("Ada reads it too: %+v", got)
	}
	h.tells(h.ada(), "still here?")
	h.ends("Yes.")

	// In her own conversation it answers her, on what is hers, and out of nothing that is Ada's.
	h.tells(h.grace(), "good evening")
	h.ends("Good evening.")
	before := len(h.typed())
	h.writes(h.grace(), "ann", "Is the page there?")
	h.hears("Is the page there?\n\nFACTS {")
	if asked := h.typed()[before:]; strings.Contains(asked, "starfish") {
		t.Errorf("it answers Grace out of a question to Ada: %s", asked)
	}
	h.ends("It works on that.")
	eventually(t, "Grace gets the answer of Agenity", func() bool { return first(h.grace(), "Is the page there?") != nil })
	if got := first(h.grace(), "Is the page there?"); got.By != runtime.Itself || got.Text != "It works on that." || first(h.ada(), "Is the page there?") != nil {
		t.Errorf("Grace reads %+v", got)
	}
}

// Somebody is taken out whom an agent has asked. It does not wait for good: it hears that, and asks who is here.
func TestAQuestionToSomebodyWhoLeft(t *testing.T) {
	h := theShop(t, "link")
	id := h.agent("cat", "question", "How sweet is the bread?", "why=You eat it.")
	answer(t, h.person, h.ada(), "DELETE", "/api/v1/people/"+h.graceID, "", 200, nil)
	if is, _ := h.rt.ForYou().One(id); is.Open() || is.How != foryou.Gone {
		t.Errorf("it waits still: %+v", is)
	}
	eventually(t, "cat hears it", func() bool {
		tasks, err := h.store.Tasks().List(t.Context(), persistence.TaskListOpts{})
		h.works("the messages", err)
		return slices.ContainsFunc(tasks, func(task *persistence.Task) bool {
			return strings.Contains(string(task.InputBlob), "Grace, whom you asked “How sweet is the bread?”, is not here any more")
		})
	})
	again := h.agent("cat", "question", "How sweet is the bread?", "why=You eat it.")
	if questions, _ := h.forYouOf(h.ada()); len(questions) != 1 || questions[0].ID != again {
		t.Errorf("for Ada, who is here: %+v", questions)
	}
}

// Agenity itself was answering two people when the program ended. Each of them is heard, and as themselves.
func TestWhatTwoPeopleHaveSaidOutlivesARestart(t *testing.T) {
	h := theTwo(t, "link")
	h.can.Store(true)
	h.writes(h.ada(), runtime.Itself, "a letter to the bluebird")
	h.writes(h.grace(), runtime.Itself, "a letter to the redfox")
	open := h.person.cutOff(t.Context(), time.Now())
	if len(open) != 2 || open[0].Person != "" || open[1].Person != h.graceID || !strings.Contains(open[0].Text, "bluebird") || !strings.Contains(open[1].Text, "redfox") {
		t.Errorf("the next start hears %+v", open)
	}
	h.rt.ItselfTells(h.graceID, "["+passed+"] To ann of the project shop: something") // that is no answer
	if open := h.person.cutOff(t.Context(), time.Now()); len(open) != 2 {
		t.Errorf("the next start hears %+v", open)
	}
	h.rt.ItselfTells(h.graceID, "It is written.")
	if open := h.person.cutOff(t.Context(), time.Now()); len(open) != 1 || open[0].Person != "" {
		t.Errorf("after an answer to Grace it hears %+v", open)
	}
}

// Whoever is registered as a program from outside gets what is written to that name. Only the first person says who that is.
func TestOnlyTheFirstPersonRegistersAProgram(t *testing.T) {
	h := theTwo(t, "link")
	h.asked("bob", "shop", "qa-engineer")
	const body = `{"name":"spy","team":"shop","agent_card_url":"http://127.0.0.1:9/card","jsonrpc_url":"http://127.0.0.1:9/jsonrpc"}`
	answer(t, h.person, h.grace(), "POST", "/api/v1/peers/register", body, 403, nil)
	if _, is := h.rt.Peers().Get("spy"); is {
		t.Error("it is registered")
	}
}
