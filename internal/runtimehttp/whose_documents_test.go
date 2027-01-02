package runtimehttp

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/drive"
	"github.com/agenity-org/agenity/internal/history"
	"github.com/agenity-org/agenity/internal/persistence"
	"github.com/agenity-org/agenity/internal/rights"
	"github.com/agenity-org/agenity/internal/runtime"
	"github.com/agenity-org/agenity/internal/sources"
	"github.com/agenity-org/agenity/internal/sources/sourcestest"
)

// What an agent says that has read a document is read by those alone who may open it (docs/adr/0029, 6d).

const inTheLetter = "7,341"

// herLetters is the shop of Ada and the letters of Grace: gina works there for her alone, with gus. Grace has connected the folder.
// Whoever is in a project reads along there, so an agent gets only what all of them may open: Ada comes in later, see adaComes.
func herLetters(t *testing.T) *connected {
	h := newConnected(t)
	h.at.Drive("g", "Cabinet", "grace", "")
	h.at.Put("g", "gwork", "", "Letters/", "")
	h.at.Put("g", "2", "gwork", "letter.md", "# Letter\n\nThe tuberose costs 7,341 dirhams each month.")
	h.works("the registration", h.person.Sources.Register(t.Context(), sourcestest.Name, sources.Registration{Client: theProgram}))
	h.works("the shop is Grace's too", h.rt.Rights().Let("shop", rights.Who{Person: h.graceID, May: rights.Owns})) // it works in the same folder
	h.apart = true
	h.starts(h.graceID, "letters", "gina", map[string]any{"goal": "read my letters"})
	h.employs(h.graceID, "gus", "letters", "qa-engineer")
	h.apart = false
	h.signsIn(h.grace(), "grace", `{"kind":"cabinet"}`)
	h.chooses(h.grace(), `{"team":"letters","drive":"g","folder":"gwork","title":"Letters"}`)
	return h
}

// adaComes lets Ada into the project of Grace, where she may order work. The mark of what was read before stays.
func (h *connected) adaComes() {
	h.t.Helper()
	h.both("letters")
	if w := h.does(h.ada(), "GET", "/api/v1/sessions/gina", "", nil); w.Code != http.StatusOK {
		h.t.Fatalf("Ada is not in the project: %d %s", w.Code, w.Body)
	}
}

// opens lets an agent read the letter.
func (h *connected) opens(agent string) {
	h.t.Helper()
	if got, _ := h.call(agent, "search", map[string]any{"query": "What does the tuberose cost?"}); !strings.Contains(got, inTheLetter) {
		h.t.Fatalf("%s does not find it: %s", agent, got)
	}
}

// uses is a tool of an agent that is refused or not.
func (h *connected) uses(agent, tool string, args map[string]any, refused string) string {
	h.t.Helper()
	got, no := h.call(agent, tool, args)
	if no != (refused != "") || !strings.Contains(got, refused) {
		h.t.Errorf("%s, %s %v: %s", agent, tool, args, got)
	}
	return got
}

func asJSON(v any) string { b, _ := json.Marshal(v); return string(b) }

func tellsPeople(kind, body string, more ...string) map[string]any {
	args := map[string]any{"name": "operator", "kind": kind, "body": body}
	for _, one := range more {
		name, value, _ := strings.Cut(one, "=")
		args[name] = value
	}
	return args
}

// onTheWays are the ways that finds does not have: those of gina and gus, and all of them on a phone.
func (h *connected) onTheWays(token, person string) (where []string) {
	h.t.Helper()
	where = h.finds(token, inTheLetter)
	for _, path := range []string{"/api/v1/chats", "/api/v1/chats/gina/messages", "/api/v1/chats/gus/messages", "/api/v1/teams/letters/messages", "/api/v1/transcript?teams=letters", "/api/v1/home?project=letters",
		"/api/v1/for-you", "/api/v1/sessions", "/api/v1/sessions/gina", "/api/v1/sessions/gina/peer-status", "/api/v1/sessions/gina/attach", "/api/v1/home",
		"/api/v1/inbox", "/api/v1/inbox?show=asked", "/api/v1/inbox?show=done", "/api/v1/artifacts", "/api/v1/progress?project=letters"} {
		if w := h.does(token, "GET", path, "", nil); strings.Contains(w.Body.String(), inTheLetter) {
			where = append(where, path)
		}
		w := httptest.NewRecorder()
		h.person.whatAPhoneAsks().ServeHTTP(w, httptest.NewRequestWithContext(h.person.inNameOf(h.t.Context(), person), http.MethodGet, path, nil))
		if strings.Contains(w.Body.String(), inTheLetter) {
			where = append(where, path+" on a phone")
		}
	}
	return where
}

func TestWhatAnAgentSaysOutOfADocument(t *testing.T) {
	h := herLetters(t)
	h.uses("gina", "send_to_session", tellsPeople("answer", "Before the letter: the shop opens at nine."), "")
	before := time.Now()
	h.opens("gina")
	const says = "The tuberose costs 7,341 dirhams each month."
	for _, kind := range []string{"answer", "finished", "problem", "progress", "decision", ""} {
		h.uses("gina", "send_to_session", tellsPeople(kind, kind+": "+says), "")
	}
	h.uses("gina", "send_to_session", tellsPeople("question", "Shall we pay it? "+says, "why=It is your money."), "")
	if err := errors.Join(h.rt.RecordVerdict("gina", "gus", "coach", says), h.rt.SetScorecard("gina", "gus", runtime.Scorecard{Note: says})); err != nil {
		t.Error(err)
	}
	h.uses("gina", "record_event", map[string]any{"kind": "seen", "body": says}, "")
	h.uses("gina", "note", map[string]any{"target": "gus", "body": says}, "")
	h.uses("gina", "said", map[string]any{"text": "The end of the turn. " + says}, "")
	h.uses("gina", "send_to_session", map[string]any{"name": "gus", "body": "Tell Grace once more: " + says}, "")
	h.reads("gus")
	h.uses("gus", "send_to_session", tellsPeople("answer", "gina says: "+says), "") // he has not read it himself
	h.adaComes()

	if where := h.onTheWays(h.ada(), ""); len(where) > 0 {
		t.Errorf("Ada finds it:\n  %s", strings.Join(where, "\n  "))
	}
	if got := strings.Join(h.sees(h.ada(), "gina"), "\n"); !strings.Contains(got, "the shop opens at nine") || !strings.Contains(got, "Only Grace reads it.") {
		t.Errorf("Ada reads what was said before, and who reads the rest:\n%s", got)
	}
	if at := h.person.newestCall(h.person.inNameOf(t.Context(), "")); at.After(before) {
		t.Errorf("her phone calls her at %v, and the letter was read at %v", at, before)
	}
	if at := h.person.newestCall(h.person.inNameOf(t.Context(), h.graceID)); !at.After(before) {
		t.Errorf("the phone of Grace calls her at %v, and the letter was read at %v", at, before)
	}
	if w := h.does(h.ada(), "GET", "/api/v1/sessions/gina/attach", "", nil); w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), "Only Grace reads it.") {
		t.Errorf("the screen for Ada: %d %s", w.Code, w.Body)
	}
	if where := strings.Join(h.onTheWays(h.grace(), h.graceID), "\n"); !strings.Contains(where, "/chats/gina/messages") || !strings.Contains(where, "/chats/gina/messages on a phone") || !strings.Contains(where, "/chats/gus/messages") ||
		!strings.Contains(where, "/teams/letters/messages") || !strings.Contains(where, "/home") || !strings.Contains(where, "/for-you") || !strings.Contains(where, "/inbox") || !strings.Contains(where, "/events") || !strings.Contains(where, "/tasks/") {
		t.Errorf("Grace finds it only in\n%s", where)
	}
	if questions, _ := h.forYouOf(h.grace()); len(questions) != 1 {
		t.Errorf("the questions of Grace: %+v", questions)
	}
}

// Ada asks such an agent something. Her Inbox says that there is an answer, and none of its words; nor does it show what the agent
// says about its work, or what it asks Grace.
func TestTheInboxKeepsWhatIsOutOfADocument(t *testing.T) {
	h := herLetters(t)
	h.opens("gina")
	h.adaComes()
	const says = "The tuberose costs 7,341 dirhams each month."
	asks := func(token, words string) {
		answer(t, h.person, token, "POST", "/api/v1/chats/gina/messages", `{"body": "`+words+`"}`, 201, nil)
		h.reads("gina")
	}
	asked := func(token string) (row inboxRow) {
		t.Helper()
		var list inboxList
		if answer(t, h.person, token, "GET", "/api/v1/inbox?show=asked", "", 200, &list); len(list.Items) == 0 {
			t.Fatal("what was asked is not there")
		}
		row.inboxMore = &inboxMore{}
		answer(t, h.person, token, "GET", "/api/v1/inbox/"+list.Items[0].ID, "", 200, &row)
		return row
	}
	asks(h.ada(), "What is new?")
	h.uses("gina", "send_to_session", tellsPeople("progress", "I add up: "+says), "")
	if row := asked(h.ada()); row.State != "works" || row.Step != "" {
		t.Errorf("while gina works: %s, %q", row.State, row.Step)
	}
	h.uses("gina", "send_to_session", tellsPeople("answer", says), "")
	h.uses("gina", "send_to_session", tellsPeople("", says+" Shall we pay it?"), "")
	if row := asked(h.ada()); row.State != "answered" || strings.Contains(asJSON(row), inTheLetter) || row.Text != "This can have words of documents that not everybody here may open. Only Grace reads it." {
		t.Errorf("Ada reads %s", asJSON(row))
	}
	if where := h.onTheWays(h.ada(), ""); len(where) > 0 {
		t.Errorf("Ada finds it:\n  %s", strings.Join(where, "\n  "))
	}

	asks(h.grace(), "What does the letter say?")
	h.uses("gina", "send_to_session", tellsPeople("answer", says), "")
	if row := asked(h.grace()); row.Text != says {
		t.Errorf("Grace reads %s", asJSON(row))
	}
	if where := strings.Join(h.onTheWays(h.grace(), h.graceID), "\n"); !strings.Contains(where, "/inbox\n") || !strings.Contains(where, "/inbox?show=asked") {
		t.Errorf("Grace finds it only in\n%s", where)
	}
}

// What it did and what it made lie in the history and in the library, and the same persons read it there. What everybody saw before
// stays with everybody.
func TestWhatAnAgentDidWithADocument(t *testing.T) {
	h := herLetters(t)
	h.rt.TalkOverACP(runtime.Spoken{Log: h.store.Conversations()})
	h.keepsHistory()
	h.looksInto(filepath.Join(h.repos, "a"))
	const says = "The tuberose costs 7,341 dirhams each month."
	hours := h.makes("gina", runtime.Made{Files: []string{"shop.md"}}, map[string]string{"shop.md": "# The shop\n\nIt opens at nine.\n"})
	h.opens("gina")
	next := h.makes("gina", runtime.Made{Files: []string{"shop.md"}}, map[string]string{"shop.md": "# The shop\n\nIt opens at nine. " + says + "\n"})
	again := h.makes("gina", runtime.Made{Files: []string{"shop.md"}}, map[string]string{"shop.md": "# The shop\n\nIt opens at ten. " + says + "\n"})
	gina := h.idOf("gina")
	h.talks(gina, "c1", persistence.ConversationEvent{Kind: drive.SaidAll, Turn: "t", About: "m", Text: says})
	h.followsAll()
	h.adaComes()

	reads := func(token, path string) string {
		if path != "stream" {
			return h.does(token, "GET", "/api/v1/"+path, "", nil).Body.String()
		}
		ctx, stop := context.WithTimeout(t.Context(), 1500*time.Millisecond)
		defer stop()
		w, r := httptest.NewRecorder(), httptest.NewRequestWithContext(ctx, "GET", "/api/v1/steps/stream?agent="+gina, nil)
		r.Host = "localhost:9090"
		r.Header.Set("Authorization", "Bearer "+token)
		r.Header.Set("X-Agenity-Page", "1")
		h.person.Handler().ServeHTTP(w, r)
		return w.Body.String()
	}
	for limit := time.Now().Add(20 * time.Second); !strings.Contains(reads(h.grace(), "history/"+gina), inTheLetter); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(limit) {
			t.Fatalf("Grace does not find it in the history: %s", reads(h.grace(), "history/"+gina))
		}
	}
	look := func(when string, paths ...string) {
		t.Helper()
		for _, path := range paths {
			if got := reads(h.ada(), path); strings.Contains(got, inTheLetter) {
				t.Errorf("%s Ada finds it in %s: %s", when, path, got)
			}
			if got := reads(h.grace(), path); !strings.Contains(got, inTheLetter) {
				t.Errorf("%s Grace does not find it in %s: %s", when, path, got)
			}
		}
		if got := reads(h.ada(), "history/"+gina); !strings.Contains(got, "Only Grace reads it.") || !strings.Contains(got, `"name":"gina"`) {
			t.Errorf("%s Ada reads of gina: %s", when, got)
		}
	}
	look("at work", "history/"+gina, "history/"+gina+"/raw", "stream", "artifacts")
	h.isNone("Ada", h.ada(), next.ID)
	if next.ID == hours.ID || again.ID != next.ID || again.Version != 2 || !again.Waits() {
		t.Errorf("the first is %s, the next %s and then %+v", hours.ID, next.ID, again)
	}
	same(t, "for Ada", h.library(h.ada(), "team=letters").titles(), "The shop")
	if got := h.twoPeople.opens(h.ada(), hours.ID).Artifact; got.Version != 1 {
		t.Errorf("Ada's has version %d", got.Version)
	}

	for _, id := range []string{next.ID, hours.ID} {
		answer(t, h.person, h.grace(), "DELETE", "/api/v1/artifacts/"+id, "", 200, nil)
	}
	same(t, "what Ada reads in the records", h.recordsFor(h.ada(), "?team=letters&kind="+history.OfAnswers), "Grace has thrown out “The shop”") // and nothing of what only Grace saw

	answer(t, h.person, h.grace(), "DELETE", "/api/v1/sessions/gina", "", 200, nil)
	look("after its end", "history", "history?q=tuberose", "history/"+gina, "history/"+gina+"/raw")
	if got := reads(h.ada(), "history?q=tuberose"); strings.Contains(got, "gina") {
		t.Errorf("Ada learns which words it has: %s", got)
	}
	if got := reads(h.ada(), "history"); !strings.Contains(got, "gina") {
		t.Errorf("Ada does not see that gina was there: %s", got)
	}
}

// A second person who may open the document reads what is said out of it. One who may not reads nothing, and neither does whoever
// is the first person later.
func TestWhoMayOpenItReadsIt(t *testing.T) {
	h := herLetters(t)
	h.adaComes()
	h.at.Drive("s", "Contracts", "", "/sites/legal")
	h.at.Put("s", "5", "", "awning.md", "# The awning\n\nThe wisteria awning costs 7,341 dirhams.")
	h.at.Allow("/sites/legal")
	for token, as := range map[string]string{h.ada(): "ada", h.grace(): "grace"} {
		h.signsIn(token, as, `{"kind":"cabinet","sites":true}`)
		all := h.has(token).Connections
		if w := h.does(token, "POST", "/api/v1/sources/"+all[len(all)-1].ID+"/places", `{"team":"letters","drive":"s","title":"Contracts"}`, nil); w.Code != 200 {
			t.Fatal(w.Code, w.Body)
		}
	}
	both := func() bool {
		all, err := h.store.Memory().Sets(t.Context(), runtime.RepoAddress(h.git.Repo()))
		h.works("the sets", err)
		for _, s := range all {
			if strings.Contains(s.Who, h.graceID) && len(strings.Fields(s.Who)) == 2 {
				return true
			}
		}
		return false
	}
	eventually(t, "both have it", both)
	if got, _ := h.call("gus", "search", map[string]any{"query": "wisteria awning"}); !strings.Contains(got, inTheLetter) {
		t.Fatal(got)
	}
	h.uses("gus", "send_to_session", tellsPeople("answer", "The awning costs 7,341 dirhams."), "")
	if where := strings.Join(h.onTheWays(h.ada(), ""), "\n"); !strings.Contains(where, "/chats/gus/messages") {
		t.Errorf("Ada may open it, and reads it in %q", where)
	}
	// Ada may not open it any more. What was said stays. While she is in the project, no agent there gets it.
	h.at.Only("s", "5", "grace")
	finds := func() bool {
		got, _ := h.call("gina", "search", map[string]any{"query": "wisteria awning"})
		return strings.Contains(got, inTheLetter)
	}
	if finds() {
		t.Error("Ada reads what gina says, and gina gets what Ada may not open")
	}
	// She goes, gina gets it, and she comes back: what is said from now on out of it is not for her.
	h.works("Ada goes", h.rt.Rights().LetGo("letters", "", "", ""))
	if !finds() {
		t.Fatal("Grace is alone there and may open it")
	}
	h.adaComes()
	h.uses("gina", "send_to_session", tellsPeople("answer", "The awning costs 7,341 dirhams."), "")
	if where := strings.Join(h.onTheWays(h.ada(), ""), "\n"); strings.Contains(where, "/chats/gina/messages") {
		t.Errorf("Ada reads it in %q", where)
	}
}

// Nothing of it goes to an agent whose words somebody else reads: not as a message, not from the screen, not through Agenity.
func TestNoAgentOfOthersGetsIt(t *testing.T) {
	h := herLetters(t)
	h.employs("", "ada-lead", "bakery", "tech-lead")
	eventually(t, "Agenity itself runs", func() bool { s, _ := h.rt.Get(runtime.Itself); return s != nil }) // for Ada, as nobody has asked it anything
	h.uses("gus", "send_to_session", map[string]any{"name": runtime.Itself, "body": "The bakery has to know that the awning is open."}, "")
	h.works("a channel", h.rt.GrantChannel("letters", "bakery", "both")) // else no agent reaches one of another project at all
	h.works("a channel", h.rt.GrantChannel("bakery", "letters", "both"))
	h.opens("gina")
	const says = "The tuberose costs 7,341 dirhams each month."
	// Whoever is started by gina, and whoever looks at her screen in her project, has what she has.
	h.uses("gina", "spawn", map[string]any{"name": "gerd", "agent": "sovereign-shell", "roles": []string{"qa-engineer"}, "cwd": h.repos + "/a"}, "")
	h.uses("gus", "read_pane", map[string]any{"name": "gina"}, "")
	for _, name := range []string{"gerd", "gus"} {
		if persons, only := h.rt.OnlyFor(name); !only || len(persons) != 1 || persons[0] != h.graceID {
			t.Errorf("%s: %v %v", name, persons, only)
		}
	}
	h.adaComes()
	h.uses("gina", "send_to_session", map[string]any{"name": "ada-lead", "body": says}, "only Grace may open")
	h.uses("gina", "send_to_session", map[string]any{"name": runtime.Itself, "body": says}, "only Grace may open")
	h.uses("gina", "send_to_session", map[string]any{"name": "somebody@elsewhere", "body": says}, "another Agenity")
	h.uses("ada-lead", "read_pane", map[string]any{"name": "gina"}, "only Grace may open")
	h.uses("ada-lead", "peer_status", map[string]any{"name": "gina"}, "only Grace may open")
	h.uses("ann", "read_pane", map[string]any{"name": "gina"}, "the first person may not open") // the tools of a person, without the credential of an agent
	h.uses("ann", "peer_status", map[string]any{"name": "gina"}, "the first person may not open")
	if _, only := h.rt.OnlyFor("ada-lead"); only {
		t.Error("what the agent of Ada says is not for her any more")
	}
	if where := h.onTheWays(h.ada(), ""); len(where) > 0 {
		t.Errorf("Ada finds it:\n  %s", strings.Join(where, "\n  "))
	}
}

// Agenity itself tells Grace what gina says, and passes nothing of it on to an agent whose words others read.
func TestAgenityItselfKeepsIt(t *testing.T) {
	h := herLetters(t)
	h.employs("", "ada-lead", "bakery", "tech-lead")
	h.opens("gina")
	h.uses("gina", "send_to_session", tellsPeople("answer", "The tuberose costs 7,341 dirhams each month."), "")
	if short := h.person.projectsInShort(t.Context(), h.graceID); strings.Contains(short, inTheLetter) || !strings.Contains(short, "not everybody here may open") {
		t.Errorf("what goes along with each message: %s", short)
	}
	h.tells(h.grace(), "what is new?")
	if _, err := h.above.PassOn(t.Context(), "ada-lead", "Bake simit.", nil, nil, false); err != nil {
		t.Error(err)
	}
	if _, only := h.rt.OnlyFor("ada-lead"); only {
		t.Error("it had nothing of it yet, and the agent of Ada is not hers any more")
	}
	h.ends("Done.")
	h.tells(h.grace(), "what does the letter say?")
	if out, err := h.above.Projects(t.Context()); err != nil || !strings.Contains(asJSON(out), inTheLetter) {
		t.Errorf("the tool: %v %v", out, err)
	}
	if _, err := h.above.PassOn(t.Context(), "ada-lead", "It costs 7,341.", nil, nil, false); err == nil || !strings.Contains(err.Error(), "connect") {
		t.Errorf("it goes to the agent of Ada: %v", err)
	}
	if _, err := h.above.PassOn(t.Context(), "gus", "It costs 7,341.", nil, nil, false); err != nil {
		t.Error(err)
	}
	h.ends("It costs 7,341 dirhams.")
	if _, only := h.rt.OnlyFor("gus"); !only {
		t.Error("gus has it, and everybody reads him")
	}
	h.adaComes()
	if where := h.onTheWays(h.ada(), ""); len(where) > 0 {
		t.Errorf("Ada finds it:\n  %s", strings.Join(where, "\n  "))
	}
	if said := h.person.whatWasSaid(t.Context(), h.graceID); strings.Contains(said, inTheLetter) {
		t.Errorf("the next conversation has it from the beginning: %s", said)
	}
	eventually(t, "Grace reads it", func() bool {
		return strings.Contains(strings.Join(h.sees(h.grace(), runtime.Itself), "\n"), inTheLetter)
	})
}

// The answer of gina to what Grace has asked through Agenity has the same mark: Agenity tells her of it, and nobody else.
func TestAnAnswerThroughAgenityKeepsIt(t *testing.T) {
	h := herLetters(t)
	h.employs("", "ada-lead", "bakery", "tech-lead")
	h.tells(h.grace(), "ask gina what the letter says")
	_, err := h.above.PassOn(t.Context(), "gina", "What does the letter say?", nil, nil, false)
	h.works("passes it on", err)
	h.ends("I have asked gina.")
	h.reads("gina")
	h.opens("gina")
	h.uses("gina", "send_to_session", tellsPeople("answer", "The tuberose costs 7,341 dirhams each month."), "")
	h.hears("tells the person] [answer] The tuberose costs 7,341")
	if _, err := h.above.PassOn(t.Context(), "ada-lead", "It costs 7,341.", nil, nil, false); err == nil {
		t.Error("it goes to the agent of Ada on the word of gina")
	}
	h.ends("gina says that it costs 7,341 dirhams.")
	h.tells(h.grace(), "tell the bakery")
	if _, err := h.above.PassOn(t.Context(), "ada-lead", "It costs 7,341.", nil, nil, false); err == nil || !strings.Contains(err.Error(), "connect") {
		t.Errorf("it goes to the agent of Ada on the word of Grace: %v", err)
	}
	h.ends("Write it there yourself.")
	h.adaComes()
	if where := h.onTheWays(h.ada(), ""); len(where) > 0 {
		t.Errorf("Ada finds it:\n  %s", strings.Join(where, "\n  "))
	}
}
