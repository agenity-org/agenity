package runtime

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/a2a"
	"github.com/agenity-org/agenity/internal/drive"
	"github.com/agenity-org/agenity/internal/history"
	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/persistence"
	"github.com/agenity-org/agenity/internal/persistence/sqlite"
	"github.com/agenity-org/agenity/internal/register"
)

func keepsHistory(t *testing.T, r *Runtime) history.Book {
	t.Helper()
	store, err := sqlite.NewStore(t.Context(), filepath.Join(t.TempDir(), "agenity.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	book := history.Book{Store: store.History()}
	if err := r.KeepHistory(book); err != nil {
		t.Fatal(err)
	}
	return book
}

func lineSays(id, text string) string {
	return fmt.Sprintf(`{"type":"assistant","timestamp":"2027-01-10T16:00:00Z","message":{"id":%q,"role":"assistant","content":[{"type":"text","text":%q}],"usage":{"input_tokens":1000,"output_tokens":50}}}`+"\n", id, text)
}

func lineCalls(id, call, tool, input string) string {
	return fmt.Sprintf(`{"type":"assistant","timestamp":"2027-01-10T16:00:01Z","message":{"id":%q,"role":"assistant","content":[{"type":"tool_use","id":%q,"name":%q,"input":%s}],"usage":{"input_tokens":1000,"output_tokens":50}}}`+"\n", id, call, tool, input)
}

func addsTo(t *testing.T, file, text string) {
	t.Helper()
	f, err := os.OpenFile(file, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err == nil {
		_, err = f.WriteString(text)
		_ = f.Close()
	}
	if err != nil {
		t.Fatal(err)
	}
}

func titles(steps []history.Step) string {
	all := []string{}
	for _, s := range steps {
		all = append(all, s.Kind+" "+s.Title)
	}
	return strings.Join(all, " | ")
}

// followed is an agent on Claude Code whose record is a file of the test.
func followed(t *testing.T) (r *Runtime, ada Caller, file string) {
	t.Helper()
	r = planHouse(t)
	ada, err := startsOne(t, r, someLead(t, r), "ada", "house/big")
	if err != nil {
		t.Fatal(err)
	}
	r.mu.Lock()
	d := r.wantedLocked("ada")
	d.spec.AgentSlug = register.ClaudeCode
	d.tickets = []Ticket{{Repo: thePageOfAnn, Number: 7}}
	repo := thePageOfAnn
	d.repo = &repo
	info := r.info[r.byName["ada"]]
	info.AgentSlug, info.ClaudeUUID = register.ClaudeCode, "a-talk"
	is := *info
	r.mu.Unlock()
	t.Setenv("HOME", t.TempDir())
	file = filepath.Join(talkDirs(is.talksIn(), is.Cwd, is.folder)[0], "a-talk.jsonl")
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		t.Fatal(err)
	}
	addsTo(t, file, `{"type":"summary"}`+"\n") // an empty one is none
	if r.talkOf(&is) != file {
		t.Fatalf("its conversation is not looked for in %s", file)
	}
	return r, ada, file
}

// An agent that is gone has the same steps as when it worked, and its tokens, its ticket and whose account it used are there too.
func TestWhatAnAgentDidStaysAfterItsEnd(t *testing.T) {
	r, ada, file := followed(t)
	ctx := t.Context()
	log := &someLog{}
	r.KeepLog(log)
	book := keepsHistory(t, r)
	addsTo(t, file, lineSays("m1", "I look at the page first.")+lineCalls("m2", "c1", "Bash", `{"command":"npm test"}`))
	r.StepsUntilNow(ctx)
	r.mu.Lock()
	r.usesLocked(r.wantedLocked("ada"), "big", ledger.Tokens{Calls: 1, In: 900, Out: 100})
	r.mu.Unlock()

	now, all := r.StepsNow(nil, 10, false)
	if len(all) != 2 || len(now) != 2 { // the lead is there too, with nothing it did
		t.Fatalf("%d agents at work, %v", len(now), all)
	}
	working, talk, err := r.PastOf(ctx, ada.ID)
	if err != nil || working == nil || !working.Ended.IsZero() {
		t.Fatalf("at work it is %+v, %v", working, err)
	}
	if got := titles(talk.Steps); got != "said I look at the page first. | called npm test" || !talk.Steps[1].On {
		t.Fatalf("its steps are %s", got)
	}

	// While it works, whoever looks gets what is new and no more.
	rev := talk.Rev()
	addsTo(t, file, lineSays("m3", "The tests are green."))
	r.StepsUntilNow(ctx)
	now, _ = r.StepsNow(map[string]int64{ada.ID: rev}, 10, true)
	if len(now) != 2 {
		t.Fatalf("news of %d", len(now))
	}
	for _, one := range now {
		if one.ID == ada.ID && titles(one.Steps) != "said The tests are green." {
			t.Errorf("new is %s", titles(one.Steps))
		}
	}

	addsTo(t, file, lineSays("m4", "Done."))
	if err := r.RemoveNow(Doer{Actor: "operator"}, "ada", true); err != nil {
		t.Fatal(err)
	}
	r.StepsUntilNow(ctx)
	if _, all := r.StepsNow(nil, 10, false); all[ada.ID] {
		t.Error("it is still at work")
	}
	past, talk, err := r.PastOf(ctx, ada.ID)
	if err != nil || past == nil {
		t.Fatalf("it is gone with all it did: %v", err)
	}
	if past.Ended.IsZero() || past.How != history.Removed || past.Tokens != 1000 || past.Name != "ada" || past.ByAgent != "lead" || past.Project != thePageOfAnn ||
		past.Says != "Done." || len(past.Tickets) != 1 || past.Tickets[0] != 7 || past.Called != 1 || past.Raw.Path != file {
		t.Errorf("of it is kept %+v", past)
	}
	if got := titles(talk.Steps); got != "said I look at the page first. | called npm test | said The tests are green. | said Done." || talk.Steps[1].On {
		t.Errorf("its steps are now %s, on %v", got, talk.Steps[1].On)
	}
	found, _, err := book.Find(ctx, history.Ask{Words: "green", Limit: 10})
	if err != nil || len(found) != 1 {
		t.Errorf("by its words there are %d of it, %v", len(found), err)
	}
}

// What an agent did before the end of Agenity is read once: the next Agenity goes on behind it, and an agent that went
// between the two has ended.
func TestTheNextAgenityGoesOnWithTheSteps(t *testing.T) {
	r, ada, file := followed(t)
	ctx := t.Context()
	book := keepsHistory(t, r)
	addsTo(t, file, lineSays("m1", "One."))
	r.StepsUntilNow(ctx)
	r.BookUse()
	r.pasts = pasts{}
	if err := r.KeepHistory(book); err != nil {
		t.Fatal(err)
	}
	addsTo(t, file, lineSays("m2", "Two."))
	r.StepsUntilNow(ctx)
	if _, talk, _ := r.PastOf(ctx, ada.ID); talk == nil || titles(talk.Steps) != "said One. | said Two." {
		t.Fatalf("after the start it has %+v", talk)
	}
	r.BookUse()
	r.mu.Lock()
	delete(r.desired, ada.ID)
	r.mu.Unlock()
	r.pasts = pasts{}
	if err := r.KeepHistory(book); err != nil {
		t.Fatal(err)
	}
	r.StepsUntilNow(ctx)
	if past, _, _ := r.PastOf(ctx, ada.ID); past == nil || past.How != history.Removed {
		t.Errorf("it is %+v", past)
	}
}

// A new agent that goes on with the work is a second page, and each of the two leads to the other.
func TestTheNextOneOfAnAgent(t *testing.T) {
	r, ada, file := followed(t)
	ctx := t.Context()
	keepsHistory(t, r)
	addsTo(t, file, lineSays("m1", "Half of it."))
	r.StepsUntilNow(ctx)
	r.mu.Lock()
	was := r.wantedLocked("ada")
	next := *was
	next.id, next.tookFrom = "the-next", was.id
	r.pasts.goesOn(was.id, next.id)
	delete(r.desired, was.id)
	r.desired[next.id] = &next
	r.info[r.byName["ada"]].AgentID = next.id
	r.mu.Unlock()
	r.StepsUntilNow(ctx)
	old, _, _ := r.PastOf(ctx, ada.ID)
	if old == nil || old.How != history.HandedOver || old.Next != "the-next" {
		t.Errorf("the one before is %+v", old)
	}
	if now, _, _ := r.PastOf(ctx, "the-next"); now == nil || now.From != ada.ID || !now.Ended.IsZero() {
		t.Errorf("the next one is %+v", now)
	}
}

// Whoever reads in the project to which an agent goes does not read what it did in the one before, and the other way round.
func TestAnAgentThatGoesToAnotherProject(t *testing.T) {
	r, ada, file := followed(t)
	ctx := t.Context()
	r.KeepLog(&someLog{})
	book := keepsHistory(t, r)
	n := 0
	says := func(text string) {
		n++
		time.Sleep(3 * time.Millisecond) // the lines have thousandths of a second
		addsTo(t, file, strings.Replace(lineSays(fmt.Sprint("m", n), text), "2027-01-10T16:00:00Z", time.Now().UTC().Format("2006-01-02T15:04:05.000Z"), 1))
		time.Sleep(3 * time.Millisecond)
	}
	goes := func(to string) {
		t.Helper()
		if err := r.Assign("ada", to, "backend-developer"); err != nil {
			t.Fatal(err)
		}
	}
	again := func() { // the next Agenity
		t.Helper()
		r.BookUse()
		r.pasts = pasts{}
		if err := r.KeepHistory(book); err != nil {
			t.Fatal(err)
		}
	}
	is := func(id, team, how, steps string) *history.Past {
		t.Helper()
		past, talk, err := r.PastOf(ctx, id)
		if err != nil || past == nil {
			t.Fatalf("%s is not there: %v", id, err)
		}
		if got := titles(talk.Steps); past.Team != team || past.How != how || got != steps || past.Ended.IsZero() != (how == "") {
			t.Errorf("%s is in %q, has ended %q at %s and did\n%s, and not %q, %q\n%s", id, past.Team, past.How, past.Ended, got, team, how, steps)
		}
		return past
	}
	was, _ := r.standingLocked("ada")
	says("The secret cake.")
	r.StepsUntilNow(ctx)
	r.mu.Lock()
	r.usesLocked(r.wantedLocked("ada"), "big", ledger.Tokens{Calls: 1, In: 900, Out: 100})
	r.mu.Unlock()
	if err := r.Opens(Caller{ID: ada.ID, Name: "ada"}, []string{"p-grace"}); err != nil {
		t.Fatal(err)
	}
	says("Half of it.") // nobody has read that when it goes
	goes("the-bakery")
	says("I begin here.")
	r.StepsUntilNow(ctx)
	first := is(ada.ID, "the-bakery", "", "said I begin here.").From
	old := is(first, was.Team, history.Moved, "said The secret cake. | said Half of it.")
	if old.Next != ada.ID || old.Tokens != 1000 || len(old.Tickets) != 1 || old.Private != a2a.OnlyFor([]string{"p-grace"}) {
		t.Errorf("the first part is %+v", old)
	}

	// The next Agenity goes on with the second part, and one that was not there when it went on tells them apart as well.
	again()
	says("Still here.")
	r.StepsUntilNow(ctx)
	is(ada.ID, "the-bakery", "", "said I begin here. | said Still here.")
	again()
	says("The last here.")
	goes("the-garden")
	says("Among flowers.")
	r.StepsUntilNow(ctx)
	second := is(ada.ID, "the-garden", "", "said Among flowers.")
	if second.From == first || second.Tokens != 0 {
		t.Errorf("the third part is %+v", second)
	}
	if is(second.From, "the-bakery", history.Moved, "said I begin here. | said Still here. | said The last here.").From != first {
		t.Error("the second part does not lead to the first one")
	}
	if err := r.RemoveNow(Doer{Actor: "operator"}, "ada", true); err != nil {
		t.Fatal(err)
	}
	r.StepsUntilNow(ctx)
	is(ada.ID, "the-garden", history.Removed, "said Among flowers.")
	found, _, err := book.Find(ctx, history.Ask{Limit: 10})
	if err != nil || len(found) != 3 || found[0].Private != old.Private || found[1].Private != old.Private {
		t.Errorf("%d parts, %v: %+v", len(found), err, found)
	}
}

// What an agent says after it has read a document is never there without who may read it, also when nobody looks between the two
// and its end.
func TestTheLastWordsOfOneThatHasReadADocument(t *testing.T) {
	r, ada, file := followed(t)
	ctx := t.Context()
	keepsHistory(t, r)
	addsTo(t, file, lineSays("m1", "I look for it."))
	r.StepsUntilNow(ctx)
	if past, _, _ := r.PastOf(ctx, ada.ID); past == nil || past.Private != "" {
		t.Fatalf("everybody reads it: %+v", past)
	}
	if err := r.Opens(Caller{ID: ada.ID, Name: "ada"}, []string{"p-grace"}); err != nil {
		t.Fatal(err)
	}
	mark := a2a.OnlyFor([]string{"p-grace"})
	if past, _, _ := r.PastOf(ctx, ada.ID); past.Private != mark {
		t.Errorf("at work it is %q", past.Private)
	}
	did, _ := r.StepsNow(map[string]int64{}, 5, false)
	if !slices.ContainsFunc(did, func(s StepsOf) bool { return s.ID == ada.ID && s.Private == mark }) {
		t.Errorf("whoever looks gets %+v", did)
	}
	addsTo(t, file, lineSays("m2", "It says 7,341."))
	r.mu.Lock()
	delete(r.desired, ada.ID)
	r.mu.Unlock()
	r.StepsUntilNow(ctx)
	if past, talk, _ := r.PastOf(ctx, ada.ID); past == nil || past.How != history.Removed || past.Private != mark || titles(talk.Steps) != "said I look for it. | said It says 7,341." {
		t.Errorf("after its end it is %+v with %+v", past, talk)
	}
}

// When nothing was kept before it went, what its record has of the project before is in no part.
func TestTheFirstLookAtOneThatHasGone(t *testing.T) {
	r, ada, file := followed(t)
	at := func(text string) {
		time.Sleep(3 * time.Millisecond)
		addsTo(t, file, strings.Replace(lineSays("m-"+text, text), "2027-01-10T16:00:00Z", time.Now().UTC().Format("2006-01-02T15:04:05.000Z"), 1))
		time.Sleep(3 * time.Millisecond)
	}
	at("Of the shop.")
	if err := r.Assign("ada", "the-bakery", "backend-developer"); err != nil {
		t.Fatal(err)
	}
	at("Of the bakery.")
	keepsHistory(t, r)
	r.StepsUntilNow(t.Context())
	if past, talk, err := r.PastOf(t.Context(), ada.ID); err != nil || past == nil || past.From != "" || past.Team != "the-bakery" || titles(talk.Steps) != "said Of the bakery." {
		t.Errorf("it is %+v with %+v, %v", past, talk, err)
	}
}

// A program that is no Claude Code and that Agenity does not talk with leaves no steps, and that is said.
func TestASilentProgram(t *testing.T) {
	r := planHouse(t)
	lead := someLead(t, r)
	keepsHistory(t, r)
	r.StepsUntilNow(t.Context())
	if past, talk, _ := r.PastOf(t.Context(), lead.ID); past == nil || !past.Silent || len(talk.Steps) != 0 {
		t.Errorf("it is %+v", past)
	}
}

// What agents and Agenity change is in the records after the program has ended, in the order in which it came. What only one
// person may know, what stands in the ledger, and what a route has written already is not.
func TestWhatStaysOfTheEvents(t *testing.T) {
	r, ada, file := followed(t)
	ctx := t.Context()
	book := keepsHistory(t, r)
	addsTo(t, file, lineSays("m1", "x"))
	r.StepsUntilNow(ctx)
	r.RecordEvent(Event{Kind: "agent_paused", Actor: "ada", Body: `"ada" paused "bob"`})
	r.RecordEvent(Event{Kind: "shift", Actor: "runtime", Body: `a new agent goes on as "ada" on Work`, Meta: map[string]any{"name": "ada"}})
	r.RecordEvent(Event{Kind: "connect", Actor: "runtime", Body: "private"})
	r.RecordEvent(Event{Kind: "ticket_changed", Actor: "ada", Body: "in the ledger"})
	r.RecordEvent(Event{Kind: "agent_paused", Actor: "ada", Body: "it says so itself, and nobody saw it", Told: true})
	r.RecordEvent(Event{Kind: "agent_paused", Actor: "operator", Person: "ann", Body: "paused ada"})
	r.RecordsWritten()
	all, _, err := book.Records(ctx, history.AskRecords{Every: true, Limit: 20})
	if err != nil {
		t.Fatal(err)
	}
	got := []string{}
	for _, a := range all {
		got = append(got, strings.Join([]string{a.Who, a.Does, a.Kind, a.Agent, a.Project}, " · "))
	}
	expect(t, "the records, newest first", got,
		" · A new agent goes on as \"ada\" on Work · agents · "+ada.ID+" · "+thePageOfAnn,
		history.ByAgent("ada")+" · has paused \"bob\" · agents · "+ada.ID+" · "+thePageOfAnn)
}

// Whoever looks hears of the next step within a second or two, and when nobody looks the records are read each minute.
func TestSomebodyLooks(t *testing.T) {
	r, ada, file := followed(t)
	keepsHistory(t, r)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	next, done := r.Looks()
	defer done()
	ended := make(chan struct{})
	go func() { r.FollowSteps(ctx); close(ended) }()
	addsTo(t, file, lineSays("m1", "Here."))
	deadline := time.After(10 * time.Second)
	for {
		news := next()
		if now, _ := r.StepsNow(map[string]int64{}, 5, false); len(now) > 0 {
			seen := false
			for _, one := range now {
				seen = seen || one.ID == ada.ID && titles(one.Steps) == "said Here."
			}
			if seen {
				break
			}
		}
		select {
		case <-news:
		case <-deadline:
			t.Fatal("nobody was told")
		}
	}
	cancel()
	<-ended
}

// What Agenity talks with a program is read from what it keeps of it, and goes on over a second conversation.
func TestStepsOfAProgramThatAgenityTalksWith(t *testing.T) {
	r := planHouse(t)
	ada, err := startsOne(t, r, someLead(t, r), "ada", "house/big")
	if err != nil {
		t.Fatal(err)
	}
	store, err := sqlite.NewStore(t.Context(), filepath.Join(t.TempDir(), "agenity.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	log := store.Conversations()
	r.spoken.Log = log
	ctx := t.Context()
	keepsHistory(t, r)
	writes := func(conversation string, rows ...persistence.ConversationEvent) {
		t.Helper()
		for i := range rows {
			rows[i].At = time.Now()
		}
		if _, err := log.Append(ctx, conversation, []byte("{}"), rows); err != nil {
			t.Fatal(err)
		}
	}
	for _, id := range []string{"c1", "c2"} {
		if err := log.Begin(ctx, persistence.Conversation{ID: id, Agent: ada.ID, Program: "coder"}); err != nil {
			t.Fatal(err)
		}
		writes(id, persistence.ConversationEvent{ID: id + "-1", Kind: drive.SaidAll, Turn: "t", About: "m", Text: "In " + id})
		r.StepsUntilNow(ctx)
	}
	past, talk, err := r.PastOf(ctx, ada.ID)
	if err != nil || past == nil || past.Silent || !strings.Contains(titles(talk.Steps), "In c1") || !strings.Contains(titles(talk.Steps), "In c2") {
		t.Errorf("it is %+v with %s, %v", past, titles(talk.Steps), err)
	}
}
