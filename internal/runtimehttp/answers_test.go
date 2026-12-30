package runtimehttp

import (
	"database/sql"
	"net/http"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/runtime"
)

// comeBack ends the daemon and starts the next one on the same database, which stores the
// messages as the program does it. Its agents do not run.
func (h *talkers) comeBack() {
	h.t.Helper()
	h.rt.Shutdown(10 * time.Second)
	h.again(h.store)
	h.stores()
}

// lasting is a household whose agents are in the database too.
func lasting(t *testing.T) *talkers {
	t.Helper()
	h := newTalkers(t)
	h.again(h.store)
	h.stores()
	return h
}

func (h *talkers) adds(name, team string) {
	h.t.Helper()
	if rec := h.ask(h.person.sessionsRoot, http.MethodPost, "/api/v1/sessions", map[string]any{"name": name, "agent": "sovereign-shell", "team": team, "cwd": filepath.Join(h.repos, "a")}); rec.Code != http.StatusCreated {
		h.t.Fatalf("%s: %d %s", name, rec.Code, rec.Body)
	}
}

// The whole conversation of a team stands in its Talk after the workspace has come back,
// what the agents answered too: in the right order, each once.
func TestTheWholeTalkComesBack(t *testing.T) {
	h := lasting(t)
	h.adds("ann", "one")
	h.adds("bob", "one")
	h.adds("cat", "two")
	h.posts("one", "@ann what is new?")
	h.rt.HumanInbox("ann", "I ask bob")
	h.writes("ann", "bob", "is it done?")
	h.writes("bob", "ann", "it is")
	h.rt.HumanInbox("ann", "[done] all is done")
	h.posts("one", "@ann thank you")
	h.rt.HumanInbox("cat", "hello from two")
	h.rt.HumanInbox("runtime", "[failure] of this moment")
	want := map[string][]string{
		"one": {"operator: @ann what is new? | delivered ann", "ann: I ask bob", "ann: is it done? | delivered bob", "bob: it is | delivered ann",
			"ann: all is done", "operator: @ann thank you | delivered ann"},
		"two": {"cat: hello from two"},
	}
	before := map[string][]string{}
	for team, lines := range want {
		before[team] = append(slices.Clone(lines), "runtime: of this moment")
	}
	h.stands("before", before)
	h.comeBack()
	h.stands("after the workspace has come back", want)
	h.rt.HumanInbox("ann", "here I am again")
	h.comeBack()
	want["one"] = append(want["one"], "ann: here I am again")
	h.stands("after the second time", want)
}

// The answers of an agent stay his when he gets another name, stay in the team in which he
// wrote them, and stay when he is deleted. An agent that takes the old name inherits none.
func TestAnswersStayWithWhoWroteThem(t *testing.T) {
	h := lasting(t)
	h.adds("ann", "one")
	h.adds("bob", "one")
	h.rt.HumanInbox("ann", "first")
	h.rt.HumanInbox("bob", "second")
	if rec := h.ask(h.person.sessionByName, http.MethodPost, "/api/v1/sessions/ann/rename", map[string]any{"new_name": "eva"}); rec.Code != http.StatusOK {
		t.Fatalf("rename: %d %s", rec.Code, rec.Body)
	}
	h.adds("ann", "one")
	h.rt.HumanInbox("ann", "I am new")
	if rec := h.ask(h.person.teamByName, http.MethodPatch, "/api/v1/teams/one", map[string]any{"new_name": "crew"}); rec.Code != http.StatusOK {
		t.Fatal(rec.Body)
	}
	if rec := h.ask(h.person.sessionByName, http.MethodDelete, "/api/v1/sessions/bob", nil); rec.Code >= 300 {
		t.Fatalf("delete: %d %s", rec.Code, rec.Body)
	}
	want := map[string][]string{"crew": {"eva: first", "bob: second", "ann: I am new"}}
	h.stands("before", want)
	h.comeBack()
	h.stands("after the workspace has come back", want)
	if rec := h.ask(h.person.sessionByName, http.MethodDelete, "/api/v1/sessions/eva", nil); rec.Code >= 300 {
		t.Fatalf("delete: %d %s", rec.Code, rec.Body)
	}
	h.stands("when the one with the new name is gone", map[string][]string{"crew": {"ann: first", "bob: second", "ann: I am new"}})
}

// What an agent without a team says stands in every Talk, after a restart as before it.
func TestAnswersOfNoTeamComeBack(t *testing.T) {
	h := lasting(t)
	h.adds("ann", "one")
	h.adds("bob", "one")
	h.takesOut("bob", "one")
	h.rt.HumanInbox("bob", "I am alone")
	want := map[string][]string{"one": {"bob: I am alone"}}
	h.stands("before", want)
	h.comeBack()
	h.stands("after", want)
	for _, team := range h.rt.ListTeams() {
		if team.Name != "one" && team.Name != "default" {
			t.Errorf("the team %q is there", team.Name)
		}
	}
}

// Agenity itself also answers where no program of it has ever run. That stands in the chat with it after
// a restart too, and in no Talk.
func TestAnswersOfItselfComeBackWithoutAProgram(t *testing.T) {
	h := lasting(t)
	h.adds("ann", "one")
	h.rt.HumanInbox(runtime.Itself, "Nothing new.")
	stands := func(when string) {
		t.Helper()
		rows := h.person.chatRows(t.Context(), runtime.Itself, runtime.Itself)
		if len(rows) != 1 || rows[0].Body != "Nothing new." || rows[0].ByPerson {
			t.Errorf("%s, the chat with it: %+v", when, rows)
		}
		h.stands(when, map[string][]string{"one": nil})
	}
	stands("before")
	h.comeBack()
	stands("after")
}

// An answer that cannot be stored is still seen, and the agent is not held up.
func TestAnAnswerThatCannotBeKeptIsSeen(t *testing.T) {
	h := newTalkers(t)
	h.asked("ann", "one", "tech-lead")
	h.rt.OnAnswer(func(runtime.HumanInboxEntry) bool { return false })
	h.rt.HumanInbox("ann", "do you see me?")
	h.stands("without a store", map[string][]string{"one": {"ann: do you see me?"}})
}

// What the agents wrote does not grow for ever, and what the person wrote is never removed.
func TestOldAnswersGoAndThePersonsWordsStay(t *testing.T) {
	h := newTalkers(t)
	h.asked("ann", "one", "tech-lead")
	h.posts("one", "the oldest")
	for range howManyRows + 5 {
		h.rt.HumanInbox("ann", "again")
	}
	if got := h.talk("one"); len(got) != howManyRows || got[0] != "ann: again" {
		t.Errorf("%d rows are shown", len(got))
	}
	db, err := sql.Open("sqlite", "file:"+h.path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var answers, others int
	if err := db.QueryRow(`SELECT count(*) FILTER (WHERE author_id <> ''), count(*) FILTER (WHERE body = 'the oldest') FROM channel_messages`).Scan(&answers, &others); err != nil || answers != howManyRows || others != 1 {
		t.Errorf("%d answers and %d messages of the person are kept, %v", answers, others, err)
	}
}
