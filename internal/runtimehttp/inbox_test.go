package runtimehttp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/board"
	"github.com/agenity-org/agenity/internal/foryou"
	"github.com/agenity-org/agenity/internal/runtime"
)

// inTheTalk is what the conversation with an agent shows, without what stands in the Inbox alone, and what the list of the chats says of it last.
func (h *talkers) inTheTalk(name string) (all []string, last string) {
	h.t.Helper()
	var got struct{ Messages []chatRow }
	h.says(http.MethodGet, "/"+name+"/messages", nil, 200, &got)
	for _, m := range got.Messages {
		if !m.Apart {
			all = append(all, m.Body)
		}
	}
	if _, chats := h.list(); chats[name].Last != nil {
		last = chats[name].Last.Text
	}
	return all, last
}

// box asks an address of the Inbox as the page does it, and returns the error that comes with another code.
func (h *talkers) box(method, path string, body any, code int, into any) (wrong string) {
	h.t.Helper()
	rec := h.ask(h.page().ServeHTTP, method, "/api/v1/inbox"+path, body)
	var no struct{ Error string }
	_ = json.Unmarshal(rec.Body.Bytes(), &no)
	if rec.Code != code {
		h.t.Fatalf("%s /inbox%s: %d %s, want %d", method, path, rec.Code, rec.Body, code)
	}
	if into != nil {
		if err := json.Unmarshal(rec.Body.Bytes(), into); err != nil {
			h.t.Fatalf("%s: %v", rec.Body, err)
		}
	}
	return no.Error
}

type inboxList struct {
	Items  []inboxRow
	More   bool
	All    int
	Groups map[string]int
	Counts inboxCount
}

// lies is what a tab shows, each as "group kind title", with a * when it is new to the person.
func (h *talkers) lies(query string) (all []string, list inboxList) {
	h.t.Helper()
	h.box(http.MethodGet, query, nil, 200, &list)
	all = []string{}
	for _, i := range list.Items {
		line := strings.TrimSpace(i.Group + i.State + " " + string(i.Kind) + " " + i.Title)
		if i.Unread {
			line += " *"
		}
		all = append(all, line)
	}
	return all, list
}

func (h *talkers) shows(what, query string, want ...string) inboxList {
	h.t.Helper()
	got, list := h.lies(query)
	if !slices.Equal(got, want) {
		h.t.Errorf("%s:\n  %s\nwant\n  %s", what, strings.Join(got, "\n  "), strings.Join(want, "\n  "))
	}
	return list
}

func (h *talkers) one(id string) (row inboxRow) {
	h.t.Helper()
	row.inboxMore = &inboxMore{}
	h.box(http.MethodGet, "/"+id, nil, 200, &row)
	return row
}

// turn lets an agent read what the person has written and end its turn with these words, as a program without a tool does it.
func (h *talkers) turn(name, words string) {
	h.t.Helper()
	_, info := h.rt.Get(name)
	by := runtime.Caller{ID: info.AgentID, Name: name}
	var newest string
	var got struct{ Messages []chatRow }
	h.says(http.MethodGet, "/"+name+"/messages", nil, 200, &got)
	for _, m := range got.Messages {
		if m.ByPerson {
			newest = m.ID
		}
	}
	h.rt.HeardPerson(by)
	h.rt.AnswersTo(by, newest, "")
	h.rt.EndsTurn(by, words)
}

func (h *talkers) here(with string) {
	h.t.Helper()
	if rec := h.ask(h.page().ServeHTTP, http.MethodPost, "/api/v1/here", map[string]any{"page": "p-1", "with": with}); rec.Code != 200 {
		h.t.Fatalf("here: %d %s", rec.Code, rec.Body)
	}
}

// A question lies in the Inbox until it has its answer. Reading it does not end it, and asking back does not either: what the agent
// says to that stands below it. Of two devices one gives the answer.
func TestAQuestionInTheInbox(t *testing.T) {
	h := aTeam(t)
	h.tells("ann", "question", "Which bank account gets the payments? We have two.", "why=Only you have it.", "choices=The first|The second", "meanwhile=All but the payment goes on.")
	list := h.shows("a question", "", "time question Which bank account gets the payments? *")
	if c := list.Counts; c.Open != 1 || c.Kinds["question"] != 1 || c.Projects["shop"] != 1 || c.Home != 1 || c.Bell != 1 || c.Newest == nil || c.Newest.ID != list.Items[0].ID {
		t.Errorf("the numbers: %+v", c)
	}
	id := list.Items[0].ID
	full := h.one(id)
	if full.Form != foryou.OneOf || full.Text != "We have two." || full.Why == "" || full.Meanwhile == "" || !slices.Equal(full.Choices, []string{"The first", "The second"}) || !full.Back || full.From != "ann" ||
		len(full.Path) != 1 || full.Path[0].What != "asked" || full.Path[0].Who != "ann" || full.Over != foryou.ByTool {
		t.Errorf("all of it: %+v", full)
	}
	h.box(http.MethodPost, "/"+id+"/read", nil, 200, nil)
	if list = h.shows("a question that was read", "", "time question Which bank account gets the payments?"); list.Counts.Open != 1 || list.Counts.Newest != nil {
		t.Errorf("it waits, and is not new: %+v", list.Counts)
	}

	h.box(http.MethodPost, "/"+id+"/say", map[string]any{"text": "Which one had the lower fees?"}, 201, nil)
	h.box(http.MethodPost, "/"+id+"/answer", map[string]any{"text": "And who can see it?"}, 201, nil) // it asks something, so it is no answer
	got := h.got("ann")
	if last := got[len(got)-2]; !strings.Contains(last, "(Asks back about your question “Which bank account gets the payments?”. That is no answer to it") || !strings.HasSuffix(last, "Which one had the lower fees?") {
		t.Errorf("the agent reads %q", last)
	}
	h.shows("a question with one back", "", "time question Which bank account gets the payments?")
	h.turn("ann", "The second one.")
	h.shows("the agent has said more", "", "time question Which bank account gets the payments? *")
	if full = h.one(id); len(full.Thread) != 3 || !full.Thread[0].Me || full.Thread[2].Me || full.Thread[2].Text != "The second one." || full.How != "" {
		t.Errorf("below it stand %+v", full.Thread)
	}
	h.shows("what the person has asked", "?show=asked")

	if wrong := h.box(http.MethodPost, "/"+id+"/answer", map[string]any{"choices": []string{"The third"}}, 400, nil); !strings.Contains(wrong, "not there any more") {
		t.Errorf("a choice that nobody offers: %q", wrong)
	}
	var said struct {
		To   string
		Item inboxRow
	}
	said.Item.inboxMore = &inboxMore{}
	h.box(http.MethodPost, "/"+id+"/answer", map[string]any{"choices": []string{"The second"}, "text": "For now."}, 201, &said)
	if said.To != "ann" || said.Item.How != foryou.Answered || said.Item.Said != "The second\nFor now." {
		t.Errorf("the answer: %+v", said)
	}
	if got = h.got("ann"); !strings.Contains(got[len(got)-1], "(Answers your question “Which bank account gets the payments? We have two.”)") || !strings.HasSuffix(got[len(got)-1], "The second\nFor now.") {
		t.Errorf("the agent reads %q", got[len(got)-1])
	}
	h.shows("after the answer", "")
	if list = h.shows("what is done", "?show=done", "question Which bank account gets the payments?"); list.Counts.Open != 0 || list.Items[0].Says != "The second" {
		t.Errorf("the number and what was said: %+v, %q", list.Counts, list.Items[0].Says)
	}
	var again struct {
		Error string
		Item  inboxRow
	}
	again.Item.inboxMore = &inboxMore{}
	if h.box(http.MethodPost, "/"+id+"/answer", map[string]any{"choices": []string{"The first"}}, 409, &again); again.Item.Said != "The second\nFor now." {
		t.Errorf("a second answer: %+v", again)
	}
	h.turn("ann", "I take the second one.")
	if all, last := h.inTheTalk("ann"); len(all) != 0 || last != "" {
		t.Errorf("it came by itself, and the conversation shows %q, last %q", all, last)
	}
}

// Whoever is asked whether a ticket works has to go and look at it. So these questions stand in the Inbox also while they talk with the
// agent, each once, and the conversation goes on without them.
func TestWhetherATicketWorksStandsInTheInbox(t *testing.T) {
	h := aTeam(t)
	h.here("ann")
	for n := 1; n <= 3; n++ {
		if q, _ := h.rt.AsksPerson("ann", foryou.Item{Text: fmt.Sprintf("Ticket %d, Doors: does it work?", n), Choices: []string{board.Works, board.WorksNot}, Ticket: n, Proof: true}); q.InChat {
			t.Errorf("ticket %d stands in the conversation", n)
		}
	}
	if q, _ := h.rt.AsksPerson("ann", foryou.Item{Text: "May ann change how its work is checked?", Choices: []string{"Yes", "No"}, Checks: "c-1"}); q.InChat {
		t.Error("a check that changes stands in the conversation")
	}
	if q, _ := h.rt.AsksPerson("ann", foryou.Item{Text: "Which red do you like?"}); !q.InChat {
		t.Error("what they can answer at once stands in the conversation")
	}
	if open := h.shows("four to look at", "", "time question May ann change how its work is checked? *", "time question Ticket 3, Doors: does it work? *", "time question Ticket 2, Doors: does it work? *", "time question Ticket 1, Doors: does it work? *").Counts.Open; open != 4 {
		t.Errorf("%d wait", open)
	}
}

// Agenity itself needs a yes. It counts once, for exactly what stood there, and only the person gives it: not with words, and not
// for what took its place. What cannot be done then waits again, and says why.
func TestAYesCountsForWhatWasShown(t *testing.T) {
	h := aTeam(t)
	var done []string
	var fails error
	h.rt.WhenSaid("mail", func(_ context.Context, i foryou.Item) error {
		if fails != nil {
			return fails
		}
		done = append(done, fmt.Sprint(i.Agreed(), " ", string(i.Exactly)))
		return nil
	})
	puts := func(to string) foryou.Item {
		i, _ := h.rt.Puts(foryou.Item{Kind: foryou.Approval, Key: "mail", Does: "mail", Team: "shop", Title: "Send the invitation", Text: "It goes out at once.", Exactly: json.RawMessage(`"` + to + `"`),
			Facts: []foryou.Fact{{Name: "It reaches", Text: to}}, Choices: []string{"Yes, send it", "No"}})
		return i
	}
	i := puts("41 people")
	h.shows("an approval", "", "time approval Send the invitation *")
	was := h.one(i.ID)
	if was.Form != foryou.AYes || was.Facts[0].Text != "41 people" || was.Path[0].What != "made" {
		t.Errorf("all of it: %+v", was)
	}
	yes := func(shown string, code int) string {
		return h.box(http.MethodPost, "/"+i.ID+"/answer", map[string]any{"choices": []string{"Yes, send it"}, "shown": shown}, code, nil)
	}
	if wrong := yes("", 400); !strings.Contains(wrong, "does not count") {
		t.Errorf("a yes to nobody knows what: %q", wrong)
	}
	if wrong := h.box(http.MethodPost, "/"+i.ID+"/answer", map[string]any{"text": "Yes, send it"}, 409, nil); !strings.Contains(wrong, "Say yes or no") || len(done) > 0 {
		t.Errorf("words alone: %q, done %v", wrong, done)
	}
	if puts("4100 people").ID != i.ID {
		t.Error("the same approval lies there twice")
	}
	if wrong := yes(was.Shown, 409); !strings.Contains(wrong, "has changed since you saw it") || len(done) > 0 {
		t.Errorf("a yes to what stood there before: %q, done %v", wrong, done)
	}
	fails = errors.New("The post office does not answer.")
	now := h.one(i.ID).Shown
	if wrong := yes(now, 409); !strings.Contains(wrong, "The post office does not answer. It waits again.") {
		t.Errorf("what cannot be done: %q", wrong)
	}
	if list := h.shows("it waits again", "", "time approval Send the invitation *"); h.one(list.Items[0].ID).Trouble != "The post office does not answer." {
		t.Error("it does not say why it waits again")
	}
	fails = nil
	yes(now, 201)
	yes(now, 409)
	if len(done) != 1 || done[0] != `true "4100 people"` {
		t.Errorf("done: %v", done)
	}
	if one := h.one(i.ID); !one.Did || !slices.Equal(one.Chose, []string{"Yes, send it"}) {
		t.Errorf("afterwards: %+v", one)
	}
}

// While the person is in the conversation with an agent its question stands there and calls nobody. When they leave it, or their phone
// lies in a tunnel, what has no answer lies in the Inbox. A yes stands there also while they talk.
func TestAQuestionInAConversation(t *testing.T) {
	h := aTeam(t)
	h.here("ann")
	h.tells("ann", "question", "Which colour do you like?", "why=Your taste.")
	h.shows("while they talk", "")
	if _, chats := h.list(); len(chats["ann"].Open) != 1 {
		t.Error("the chat does not show the question")
	}
	h.tells("ann", "approval", "May the page go online?", `facts=It reaches: everybody`)
	h.shows("an approval while they talk", "", "time approval May the page go online? *")
	h.here("")
	list := h.shows("they have left", "", "time question Which colour do you like? *", "time approval May the page go online? *")
	h.box(http.MethodPost, "/"+list.Items[0].ID+"/answer", map[string]any{"text": "Blue."}, 201, nil)
	h.says(http.MethodPost, "/ann/messages", map[string]any{"body": "Make it large as well.", "answers": []string{}}, 201, nil)
	h.turn("ann", "It is large.")
	if all, last := h.inTheTalk("ann"); !slices.Equal(all, []string{"Which colour do you like?", "Blue.", "Make it large as well.", "It is large."}) || last != "It is large." {
		t.Errorf("the conversation shows %q, last %q", all, last)
	}
}

// What a person asks an agent stands under "I asked", with who works on it, and the answer comes to it. It is new to them until they
// have read it, unless they are in that conversation.
func TestWhatThePersonHasAsked(t *testing.T) {
	h := aTeam(t)
	asks := func(words string) {
		h.says(http.MethodPost, "/ann/messages", map[string]any{"body": words, "answers": []string{}}, 201, nil)
	}
	asks("When is the order page ready?")
	list := h.shows("what they have asked", "?show=asked", "works answer When is the order page ready?")
	if h.shows("nothing is for them", ""); list.Counts.Asked != 1 || list.Counts.Open != 0 || list.Items[0].To != "ann" || !list.Items[0].About.IsZero() {
		t.Errorf("%+v %+v", list.Counts, list.Items[0])
	}
	h.turn("ann", "On Friday, when nothing comes between.")
	h.shows("the answer is there", "", "readanswered answer When is the order page ready? *")
	id := list.Items[0].ID
	if one := h.one(id); one.Question != "When is the order page ready?" || one.Text != "On Friday, when nothing comes between." || one.Answer == nil || !one.Answer.Unread || len(one.Thread) != 0 {
		t.Errorf("all of it, and the answer once: %+v", one)
	}
	if steps := h.one(id).Path; len(steps) != 3 || steps[0].What != "you" || steps[1].What != "got" || steps[2].What != "answered" {
		t.Errorf("how it came: %+v", steps)
	}
	h.box(http.MethodPost, "/"+id+"/read", nil, 200, nil)
	h.shows("after it was read", "")
	h.shows("and it stays under what they asked", "?show=asked", "answered answer When is the order page ready?")

	h.box(http.MethodPost, "/"+id+"/say", map[string]any{"text": "Which Friday?"}, 201, nil)
	h.shows("they go on about it", "?show=asked", "works answer When is the order page ready?")
	h.turn("ann", "The next one.")
	if one := h.one(id); one.Text != "On Friday, when nothing comes between." || len(one.Thread) != 2 || !one.Thread[0].Me || one.Thread[1].Text != "The next one." || one.Answer == nil || one.Answer.Text != "The next one." {
		t.Errorf("the second answer below the first: %q %+v %+v", one.Text, one.Thread, one.Answer)
	}
	h.box(http.MethodPost, "/"+id+"/read", nil, 200, nil)

	h.here("ann")
	asks("And the prices?")
	h.turn("ann", "They are there.")
	if list = h.shows("in the conversation it is not new to them", ""); list.Counts.Open != 0 {
		t.Errorf("%+v", list.Counts)
	}
}

// Somebody puts it off, and it comes back by itself. What stands in the Inbox stands there after a start of Agenity too.
func TestLater(t *testing.T) {
	h := aTeam(t)
	h.tells("ann", "question", "Which colour do you like?", "why=Your taste.")
	id := h.shows("a question", "", "time question Which colour do you like? *").Items[0].ID
	if wrong := h.box(http.MethodPost, "/"+id+"/later", map[string]any{"until": time.Now().Add(-time.Hour)}, 400, nil); !strings.Contains(wrong, "still to come") {
		t.Errorf("until yesterday: %q", wrong)
	}
	h.box(http.MethodPost, "/"+id+"/later", map[string]any{"until": time.Now().Add(700 * time.Millisecond)}, 200, nil)
	list := h.shows("put off", "", "later question Which colour do you like? *")
	if list.Counts.Open != 0 || list.Items[0].Later.IsZero() {
		t.Errorf("it is counted: %+v", list.Counts)
	}
	eventually(t, "it comes back", func() bool {
		h.person.endsWhatIsOver(t.Context())
		got, list := h.lies("")
		return list.Counts.Open == 1 && got[0] == "time question Which colour do you like? *"
	})
	h.box(http.MethodPost, "/"+id+"/later", map[string]any{"until": time.Now().Add(time.Hour)}, 200, nil)
	h.box(http.MethodPost, "/"+id+"/later", map[string]any{}, 200, nil)
	h.shows("at once", "", "time question Which colour do you like? *")
}

// An agent that asks for a yes gets one that it cannot read the wrong way round. Where it names no two choices they are Yes and No. Where it
// has written its own, Agenity does not know which of them is the yes, and says what was chosen.
func TestAnAgentReadsWhatWasChosen(t *testing.T) {
	h := aTeam(t)
	const once, no, chosen = "It counts once, and for exactly this", "They say no, so do not do it", "only for exactly what you have shown"
	for n, c := range []struct{ choices, takes, reads string }{
		{"", "Yes", once}, {"", "No", no}, {"choices=Send it", "Yes", once}, {"choices=Send it", "No", no}, {"choices=Yes|No", "No", no},
		{"choices=No, keep them|Yes, delete them", "No, keep them", chosen}, {"choices=No, keep them|Yes, delete them", "Yes, delete them", chosen},
		{"choices=Delete the old ones|Delete all of them|No", "Delete all of them", chosen},
	} {
		fields := []string{"facts=It reaches: 4,000 customers"}
		if c.choices != "" {
			fields = append(fields, c.choices)
		}
		h.tells("ann", "approval", fmt.Sprintf("May I tidy up shop %d?", n), fields...)
		_, list := h.lies("")
		if len(list.Items) != 1 {
			t.Fatalf("%+v: %+v", c, list.Items)
		}
		row := h.one(list.Items[0].ID)
		h.box(http.MethodPost, "/"+row.ID+"/answer", map[string]any{"choices": []string{c.takes}, "shown": row.Shown}, 201, nil)
		all := h.got("ann")
		got := all[len(all)-1]
		for _, say := range []string{once, no, chosen} {
			if strings.Contains(got, say) != (say == c.reads) {
				t.Errorf("%s of %q: the agent reads %q", c.takes, c.choices, got)
			}
		}
		if !strings.HasSuffix(got, "\n"+c.takes) {
			t.Errorf("%s of %q does not stand there: %q", c.takes, c.choices, got)
		}
	}
}

// The forms for a number, a date, several choices and a file, and what the agent reads.
func TestTheFormsOfAnswers(t *testing.T) {
	h := aTeam(t)
	_, info := h.rt.Get("ann")
	folder := info.Cwd
	h.looksInto(folder)
	for _, c := range []struct {
		fields []string
		answer map[string]any
		reads  string
	}{
		{[]string{"form=many", "choices=Red|Blue|Green"}, map[string]any{"choices": []string{"Red", "Green"}}, "Red, Green"},
		{[]string{"form=number", `number={"is": 3, "from": 1, "to": 9, "unit": "agents"}`}, map[string]any{"number": 5}, "5 agents"},
		{[]string{"form=date"}, map[string]any{"date": "2027-01-08"}, "Friday, 8 January 2027 (2027-01-08)"},
		{[]string{"form=file"}, map[string]any{"files": []map[string]any{{"name": "../the plan.txt", "data": []byte("one\ntwo\n")}}}, "Here it is: .agenity/files/the-plan.txt"},
	} {
		h.tells("ann", "task", "Do this: "+c.fields[0], append([]string{"why=Only you can."}, c.fields...)...)
		_, list := h.lies("")
		if len(list.Items) != 1 || "form="+string(list.Items[0].Form) != c.fields[0] || list.Items[0].Kind != foryou.Task {
			t.Fatalf("%v: %+v", c.fields, list.Items)
		}
		h.box(http.MethodPost, "/"+list.Items[0].ID+"/answer", c.answer, 201, nil)
		if got := h.got("ann"); !strings.HasSuffix(got[len(got)-1], "\n"+c.reads) {
			t.Errorf("%v: the agent reads %q", c.fields, got[len(got)-1])
		}
	}
	if is, err := os.ReadFile(filepath.Join(folder, ".agenity/files/the-plan.txt")); string(is) != "one\ntwo\n" {
		t.Errorf("the file: %q %v", is, err)
	}
	h.tells("ann", "task", "How many?", "why=Only you can.", "form=number", `number={"is": 3, "from": 1, "to": 9}`)
	_, list := h.lies("")
	if wrong := h.box(http.MethodPost, "/"+list.Items[0].ID+"/answer", map[string]any{"number": 12}, 400, nil); !strings.Contains(wrong, "from 1 to 9") {
		t.Errorf("a number that is too big: %q", wrong)
	}
}

// Without a kind Agenity decides by what it knows: a question stands in the Inbox, what was asked for is an answer, and all else is
// only in the chat.
func TestAMessageWithoutAKind(t *testing.T) {
	h := aTeam(t)
	h.tells("ann", "", "The first page is there.")
	h.shows("progress", "")
	h.tells("ann", "", "The page is there. Shall it be blue or green?")
	h.shows("a question", "", "time question The page is there. Shall it be blue or green? *")
	if got := h.tells("bob", "", "May I use another font?"); got["routed"] != "lead" {
		t.Errorf("a helper asks its lead: %+v", got)
	}
	h.tells("ann", "news", "This is no kind for an agent.")
	h.shows("a word that is no kind", "", "time question The page is there. Shall it be blue or green? *")
}

// News come once, and are over when they were read. When to tell somebody of what each chooses alone.
func TestNewsAndWhenToTell(t *testing.T) {
	h := aTeam(t)
	news := func() {
		h.rt.Puts(foryou.Item{Kind: foryou.News, Key: "epic.done/shop/7", Team: "shop", Title: "The epic Settings is done, 33 tickets."})
	}
	news()
	news()
	list := h.shows("news", "", "read news The epic Settings is done, 33 tickets. *")
	if list.Counts.Open != 1 || list.Counts.Bell != 1 || list.Counts.Home != 1 {
		t.Errorf("%+v", list.Counts)
	}
	if list = h.shows("with the bell", "?on=bell", "read news The epic Settings is done, 33 tickets. *"); list.All != 1 || list.Groups["read"] != 1 {
		t.Errorf("how many: %d %v", list.All, list.Groups)
	}
	var tells map[string]foryou.Tell
	h.box(http.MethodGet, "/tells", nil, 200, &tells)
	if is := tells["news"]; !is.Home || !is.Bell || is.Phone || !tells["question"].Phone {
		t.Errorf("at first: %+v", tells)
	}
	h.box(http.MethodPut, "/tells", map[string]any{"news": map[string]any{"home": false, "bell": false, "phone": false}}, 200, &tells)
	if tells["news"].Home || !tells["question"].Home {
		t.Errorf("they have chosen: %+v", tells)
	}
	if list = h.shows("the Inbox shows all", "", "read news The epic Settings is done, 33 tickets. *"); list.Counts.Open != 1 || list.Counts.Bell != 0 || list.Counts.Home != 0 {
		t.Errorf("%+v", list.Counts)
	}
	h.shows("with the bell no more", "?on=bell")
	h.shows("and not on Home", "?on=home")
	h.box(http.MethodPost, "/"+list.Items[0].ID+"/read", nil, 200, nil)
	news()
	h.shows("they were read", "")
	h.shows("done", "?show=done", "news The epic Settings is done, 33 tickets.")
	h.shows("of another project", "?show=done&project=bakery")
	h.rt.Puts(foryou.Item{Kind: foryou.News, Key: "epic.done/bakery/1", Team: "bakery", Title: "The epic Ovens is done, 4 tickets."})
	if list = h.shows("another project", "?project=bakery", "read news The epic Ovens is done, 4 tickets. *"); list.Counts.Open != 1 {
		t.Errorf("%+v", list.Counts)
	}
	if list = h.shows("nothing of this one", "?project=shop"); list.Counts.Open != 0 || list.Counts.Kinds["news"] != 0 {
		t.Errorf("the numbers are of the project that is asked for: %+v", list.Counts)
	}
	h.shows("of another kind", "?show=done&kind=question")
}

// What is for one person nobody else reads, answers or can tell from what never was.
func TestTheInboxOfAnother(t *testing.T) {
	h := theShop(t, "link")
	ask := func(token, method, path, body string) (int, string) {
		rec := answer(t, h.person, token, method, "/api/v1/inbox"+path, body, 0, nil)
		return rec.Code, rec.Body.String()
	}
	h.agent("ann", "question", "Which bank account gets the payments?", "why=Only you have it.")
	var list inboxList
	answer(t, h.person, h.ada(), "GET", "/api/v1/inbox", "", 200, &list)
	if len(list.Items) != 1 {
		t.Fatalf("Ada sees %+v", list.Items)
	}
	id := list.Items[0].ID
	var other inboxList
	answer(t, h.person, h.grace(), "GET", "/api/v1/inbox", "", 200, &other)
	if len(other.Items) != 0 || other.Counts.Open != 0 || len(other.Counts.Projects) != 0 {
		t.Errorf("Grace sees %+v", other)
	}
	for _, c := range []struct{ method, path, body string }{
		{"GET", "", ""}, {"POST", "/answer", `{"text": "The first."}`}, {"POST", "/say", `{"text": "Which ones?"}`}, {"POST", "/read", ""}, {"POST", "/later", `{}`},
	} {
		code, says := ask(h.grace(), c.method, "/"+id+c.path, c.body)
		never, saysNever := ask(h.grace(), c.method, "/there-was-none"+c.path, c.body)
		if code != 404 || never != 404 || says != saysNever {
			t.Errorf("%s %s: %d %s, and of what never was %d %s", c.method, c.path, code, says, never, saysNever)
		}
	}
	if one := h.rt.ForYou().Waiting(foryou.Question); len(one) != 1 || len(one[0].Reads) != 0 {
		t.Errorf("Grace has changed something: %+v", one)
	}
}

// What Agenity itself lays there for a project comes to somebody who is in it, whoever was named.
func TestAYesGoesToSomebodyInTheProject(t *testing.T) {
	h := livesApart(t, "link")
	i, _ := h.rt.Puts(foryou.Item{Kind: foryou.Approval, Team: "greenhouse", Text: "Shall the new plan count?", Does: "test.plan"})
	lies := func(token string) (is bool) {
		var list inboxList
		answer(t, h.person, token, "GET", "/api/v1/inbox", "", 200, &list)
		return slices.ContainsFunc(list.Items, func(row inboxRow) bool { return row.ID == i.ID })
	}
	if lies(h.ada()) || !lies(h.grace()) {
		t.Errorf("Ada, who is not in greenhouse, has it: %v; Grace, whose it is: %v", lies(h.ada()), lies(h.grace()))
	}
}
