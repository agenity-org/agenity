package runtimehttp

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/board"
	"github.com/agenity-org/agenity/internal/board/boardtest"
	checks "github.com/agenity-org/agenity/internal/delivery"
	"github.com/agenity-org/agenity/internal/foryou"
	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/limits"
	"github.com/agenity-org/agenity/internal/runtime"
)

// asking is a project with a Git server, a log and a lead, ann, whose steps are looked at as in the program.
type asking struct {
	*talkers
	git   *boardtest.Host
	log   ledger.Log
	heard *broughtTo
	red   map[int]bool // tickets whose checks are red or still run
}

type itsChecks struct {
	someRounds
	red map[int]bool
}

func (c itsChecks) Checking(_ context.Context, _ string, ticket int) bool { return c.red[ticket] }

var _ Rounds = itsChecks{}
var _ Rounds = (*checks.Rounds)(nil)

// waitsForProof starts that project, with these helpers beside the lead.
func waitsForProof(t *testing.T, helpers ...string) *asking {
	t.Helper()
	h := &asking{talkers: lasting(t), git: boardtest.New(t, "gitea"), log: someLog(t), red: map[int]bool{}}
	h.git.Clock = func() time.Time { return time.Now().Add(2 * time.Second) } // a server counts in seconds
	in := filepath.Join(h.repos, "a")
	podman, err := exec.LookPath("podman")
	if err != nil {
		t.Fatal(err)
	}
	h.write(podman, strings.Replace(h.read(podman), "case \"$1\" in\n", "case \"$1\" in\nexec) while [ \"$1\" != timeout ]; do shift; done; cd '"+in+"' && exec \"$@\" ;;\n", 1)) // so somebody can look into their folder
	h.talkers.git(in, "init", "-q")
	h.talkers.git(in, "remote", "add", "origin", h.git.Repo()+".git")
	h.connects(h.git)
	h.keeps()
	h.gives()
	h.joins("ann", "tech-lead")
	for _, name := range helpers {
		h.joins(name, "backend-developer")
	}
	h.reads()
	return h
}

// keeps gives the daemon of this moment what the program gives it.
func (h *asking) keeps() {
	h.person.Scribe = board.NewScribe(h.rt.StateDir(), h.log, h.rt.Holding)
	h.rt.KeepLog(h.person.Scribe.Log())
	h.rt.KeepProofs(h.person.Scribe.Unproven)
	h.rt.HoldMethod(h.t.Context(), board.Covers(h.rt.StateDir()))
	h.person.Rounds = itsChecks{someRounds{h.t.TempDir()}, h.red}
	h.heard = &broughtTo{Deliverer: h.person.Deliverer}
	h.person.Deliverer = h.heard
}

func (h *asking) joins(name, role string) {
	h.t.Helper()
	h.asked(name, "shop", role)
	h.itsOwn(name)
}

func (h *asking) reads() {
	h.t.Helper()
	if err := h.person.Scribe.Read(h.t.Context(), h.git.Repo()); err != nil {
		h.t.Fatal(err)
	}
}

// built is a new ticket that an agent has built and handed in, and Agenity has read the Git server since.
func (h *asking) built(by, title, proven string) (number int) {
	h.t.Helper()
	defer h.reads()
	return h.handsIn(by, title, proven)
}

func (h *asking) handsIn(by, title, proven string) (number int) {
	h.t.Helper()
	var made struct{ Number int }
	h.does("ann", "write_ticket", map[string]any{"title": title, "text": "As they have asked for it.", "proven_when": proven, "points": 2, "agent": by}, &made)
	h.does(by, "write_ticket", map[string]any{"number": made.Number, "column": "in-progress"}, nil)
	h.does(by, "write_ticket", map[string]any{"number": made.Number, "column": "uat"}, nil)
	return made.Number
}

func (h *asking) does(agent, tool string, args map[string]any, into any) {
	h.t.Helper()
	said, refused := h.call(agent, tool, args)
	if refused {
		h.t.Fatalf("%s: %s", tool, said)
	}
	if into != nil {
		if err := json.Unmarshal([]byte(said), into); err != nil {
			h.t.Fatal(err)
		}
	}
}

// ends is the end of a step of an agent, and what it hears then.
func (h *asking) ends(name string) string {
	h.t.Helper()
	_, is := h.rt.Get(name)
	return h.rt.StepEnds(h.t.Context(), runtime.Caller{ID: is.AgentID, Name: name})
}

// letsItPass: the lead hears what waits for its proof, and its next step is over too. Nobody was asked about anything before.
func (h *asking) letsItPass(numbers ...int) {
	h.t.Helper()
	if h.letsItPassToo(numbers...); h.asks() != "" || len(h.heard.all) > 0 {
		h.t.Fatalf("before the next minute somebody is asked: %s, %q", h.asks(), h.heard.all)
	}
}

func (h *asking) letsItPassToo(numbers ...int) {
	h.t.Helper()
	before := h.asks()
	_, is := h.rt.Get("ann")
	h.rt.Heard(runtime.Caller{ID: is.AgentID, Name: "ann"}, "somebody") // what it hears it hears once until somebody writes to it
	said := h.ends("ann")
	for _, n := range numbers {
		if !strings.Contains(said, fmt.Sprintf("#%d", n)) {
			h.t.Fatalf("the lead hears %q", said)
		}
	}
	h.round(0)
	if h.asks() != before || len(h.heard.all) > 0 {
		h.t.Fatalf("before its next step is over somebody is asked: %s, %q", h.asks(), h.heard.all)
	}
	if said := h.ends("ann"); said != "" {
		h.t.Fatalf("the lead hears a second time: %q", said)
	}
}

// round is what happens each minute, so long after now.
func (h *asking) round(later time.Duration) {
	h.t.Helper()
	h.person.endsWhatIsOver(h.t.Context())
	if later > 0 {
		h.person.asksInPlace(h.t.Context(), time.Now().Add(later))
	}
}

func (h *asking) questions() []foryou.Item { return h.rt.ForYou().Waiting(foryou.Question) }

// asks is of which tickets the person is asked now.
func (h *asking) asks() string {
	var all []string
	for _, q := range h.questions() {
		all = append(all, fmt.Sprint("#", q.Ticket))
	}
	return strings.Join(all, " ")
}

func (h *asking) wants(when, asks string, heard ...string) {
	h.t.Helper()
	if got := h.asks(); got != asks {
		h.t.Errorf("%s the person is asked about %q, want %q", when, got, asks)
	}
	if len(h.heard.all) != len(heard) {
		h.t.Errorf("%s the agents hear %q, want %q", when, h.heard.all, heard)
	} else {
		for i, one := range heard {
			if !strings.HasPrefix(h.heard.all[i], one) {
				h.t.Errorf("%s the agents hear %q, want %q", when, h.heard.all[i], one)
			}
		}
	}
	h.heard.all = nil
}

// What a person saw: the lead makes a page, and hears at the end that no ticket belongs to it. It makes one, hands it in and says that it is
// done. The ticket waits for its proof, and nobody was asked. Now Agenity asks, in the words of agenity.prove: Home and what stands under
// "For you" say the same, and the answer is the proof.
func TestTheOnlyTicketOfALeadThatNobodyIsAskedAbout(t *testing.T) {
	h := waitsForProof(t)
	in := filepath.Join(h.repos, "a")
	h.write(filepath.Join(in, "index.html"), "<h1>Good Morning</h1>")
	if late := time.Now().Add(2 * time.Second); os.Chtimes(filepath.Join(in, "index.html"), late, late) != nil { // the look counts in seconds
		t.Fatal("the page has no time")
	}
	if said := h.ends("ann"); !strings.Contains(said, "No ticket belongs to the work") {
		t.Fatalf("the lead hears %q", said)
	}
	h.tells("ann", "finished", "Done. Created index.html with “good morning” in five languages.\n\n[the page](index.html)")
	n := h.handsIn("ann", "Page with good morning in five languages", "the page shows it in five languages") // and in the same breath its step is over
	if said := h.ends("ann"); said != "" {
		t.Fatalf("the end of its answer: %q", said)
	}
	if got := h.home(h.firstPage(), "?project=shop"); got.ForYou != 0 || len(got.Proofs) != 1 || got.Proofs[0] != (looksAt{Ticket: n}) {
		t.Errorf("until then Home has %d for them and says of the proof %+v", got.ForYou, got.Proofs)
	}
	h.round(0)
	h.wants("after that step", fmt.Sprint("#", n))
	q := h.questions()[0]
	if q.Text != fmt.Sprintf("Ticket %d, Page with good morning in five languages: does it work?", n) || q.Why != "Open index.html. It is proven when: the page shows it in five languages." ||
		!slices.Equal(q.Opens, []string{"index.html"}) || !slices.Equal(q.Choices, []string{board.Works, board.WorksNot}) || !q.Proof || q.From != "ann" || q.Repo != h.git.Repo() || q.With != "" {
		t.Errorf("they read %+v", q)
	}
	for name, way := range map[string]http.Handler{"page": h.firstPage(), "phone": h.phone()} {
		got := h.home(way, "?project=shop")
		if got.ForYou != 1 || len(got.Questions) != 1 || len(got.Proofs) != 0 || !strings.HasSuffix(got.Says, ", and nobody is at work: one question waits for you.") {
			t.Errorf("on the %s Home has %d for them, %+v, and says %q", name, got.ForYou, got.Proofs, got.Says)
		}
	}
	if c := h.git.See(n).Comments; len(c) != 1 || c[0] != "**The person is asked to look.** "+q.Why+"\n\nWritten by the agent `Agenity` in Agenity." {
		t.Errorf("the ticket says %q", c)
	}
	for range 3 { // nothing twice, however long they wait
		h.round(time.Hour)
	}
	h.wants("an hour later", fmt.Sprint("#", n))
	if c := h.git.See(n).Comments; len(c) != 1 {
		t.Errorf("the ticket says it again: %q", c)
	}
	if lines := h.chat("ann"); len(slices.DeleteFunc(lines, func(l string) bool { return !strings.Contains(l, "does it work?") })) != 1 {
		t.Errorf("the conversation says it %q", lines)
	}

	h.answersIt(h.page(), q, board.Works, 201)
	h.reads()
	h.round(time.Hour)
	h.wants("after the answer", "")
	if is := h.git.See(n); !is.Closed {
		t.Errorf("it is not closed: %+v", is)
	}
	if got := h.home(h.firstPage(), "?project=shop"); got.ForYou != 0 || len(got.Proofs) != 0 || !strings.HasPrefix(got.Says, "All 2 points are proven") {
		t.Errorf("after that Home says %q", got.Says)
	}
}

// insists: a lead says that its work is finished while nobody has seen this ticket work. It hears that first (docs/adr/0093, 8), and then says it all the same.
func (h *talkers) insists(agent string, ticket int, body string) {
	h.t.Helper()
	said, refused := h.call(agent, "send_to_session", map[string]any{"name": "operator", "kind": "finished", "body": body})
	if !refused || !strings.Contains(said, "Nothing was sent") || !strings.Contains(said, fmt.Sprintf("ticket #%d ", ticket)) {
		h.t.Errorf("%s hears nothing of ticket #%d first: %s", agent, ticket, said)
	}
	h.tells(agent, "finished", body)
}

// A question whether a change of the checks may stay is about the same ticket (docs/adr/0049), and the files that it names are nothing to look at.
func TestWhatTheChecksAskNamesNothingToOpen(t *testing.T) {
	h := waitsForProof(t)
	for _, name := range []string{"index.html", "door.html"} {
		h.write(filepath.Join(h.repos, "a", name), "<h1>Good Morning</h1>")
	}
	n := h.built("ann", "The page", "the page says good morning")
	h.insists("ann", n, fmt.Sprintf("#%d is in: [the page](index.html)", n))
	h.rt.AsksPerson("ann", foryou.Item{Text: "May ann change how its work is checked?\n\n- `door.html decides what is checked, and it is different`", Choices: []string{checks.MayStay, checks.MayNotStay},
		Ticket: n, Repo: h.git.Repo(), Checks: "r1"})
	h.round(11 * time.Minute)
	all := slices.DeleteFunc(h.questions(), func(q foryou.Item) bool { return !q.Proof })
	if len(all) != 1 || !slices.Equal(all[0].Opens, []string{"index.html"}) {
		t.Errorf("they are asked %+v", all)
	}
}

// Where somebody else is there who did not build it, that one is asked, and the person only when it lets that pass too or is gone.
func TestAnotherAgentIsAskedFirst(t *testing.T) {
	h := waitsForProof(t, "bob", "eve")
	n := h.built("bob", "The door", "a person walks through")
	h.letsItPass(n)
	h.round(0)
	h.wants("after the step of the lead", "", fmt.Sprintf("eve: Look whether ticket #%d “The door” works. You did not build it, so your word counts.\nProven when: a person walks through\n", n))
	if got := h.home(h.firstPage(), "?project=shop"); got.ForYou != 0 || len(got.Proofs) != 1 || got.Proofs[0] != (looksAt{Ticket: n, Who: "eve"}) {
		t.Errorf("Home says of the proof %+v", got.Proofs)
	}
	h.round(5 * time.Minute)
	h.wants("while eve can still look", "")
	h.round(11 * time.Minute)
	h.wants("after ten quiet minutes", fmt.Sprint("#", n))
	h.round(time.Hour)
	h.wants("and after that", fmt.Sprint("#", n))

	// Whoever was asked can still say it, and then nobody asks the person any more.
	h.does("eve", "prove", map[string]any{"number": n, "passed": true, "seen": "I pressed the handle on the first page, the door turned and I stood in the next room.", "output": "open"}, nil)
	h.wants("after eve has looked", "")

	// She is gone.
	n = h.built("bob", "The window", "it opens")
	h.round(11 * time.Minute)
	h.wants("the next one", "", "eve: Look whether")
	h.round(0)
	h.wants("while she can look", "")
	if said, no := h.call("ann", "stop_session", map[string]any{"name": "eve"}); no {
		t.Fatal(said)
	}
	h.round(0)
	h.wants("when she is gone", fmt.Sprint("#", n))
}

// The change of a ticket lies on a branch, and the main branch does not have it. The lead hears that once and has time to take it in. No agent
// can prove the ticket meanwhile. The person can, and reads before that what happens then; the lead is told to take it in after that too.
func TestWhatIsNotInTheMainBranch(t *testing.T) {
	h := waitsForProof(t, "bob", "eve")
	branch := "feat/door"
	h.person.Scribe.Outside = func(_ context.Context, _ string, _ int, _ time.Time) string { return branch }
	n := h.built("bob", "The door", "a person walks through")
	seen := map[string]any{"number": n, "passed": true, "seen": "I pressed the handle on the first page, the door turned and I stood in the next room.", "output": "open"}
	if said, no := h.call("eve", "prove", seen); !no || !strings.Contains(said, "lies on the branch feat/door") {
		t.Errorf("eve proves it: %s", said)
	}
	if said, no := h.call("ann", "prove", map[string]any{"number": n, "by": "operator", "why": "The handle of the door on the first page of the shop."}); !no || !strings.Contains(said, "Whoever leads merges it") {
		t.Errorf("the lead asks the person: %s", said)
	}
	h.letsItPass(n)
	h.round(0)
	h.wants("after the step of the lead", "", fmt.Sprintf("ann: Ticket #%d “The door” is handed in, and its change lies on the branch feat/door: the main branch does not have it. Merge it", n))
	h.round(5 * time.Minute)
	h.wants("while the lead can still take it in", "")
	h.round(25 * time.Minute)
	h.wants("after that", fmt.Sprint("#", n))
	const counts = "Its change is not in the main branch yet: it lies on “feat/door”. If you say that it works, the ticket counts as proven, and the lead is told to take the change in."
	if open := h.rt.ForYou().Waiting(foryou.Question); len(open) != 1 || !strings.HasSuffix(open[0].Why, counts) {
		t.Errorf("they read %+v", open)
	}
	if sheet, err := h.person.Scribe.Sheet(t.Context(), h.git.Repo(), n); err != nil || sheet.Counts != counts {
		t.Errorf("in the ticket they read %q, %v", sheet.Counts, err)
	}
	put, _, err := h.person.puts(t.Context(), h.git.Repo(), n, ledger.Proven, "", "")
	if err != nil || put.Column != ledger.Proven {
		t.Fatalf("%+v %v", put, err)
	}
	if said := strings.Join(h.heard.all, "\n"); !strings.Contains(said, fmt.Sprintf("ann: "+"Ticket #%d “The door” works, and it counts as proven. Its change lies on the branch feat/door, and the main branch does not have it: take it in", n)) {
		t.Errorf("the lead hears %q", said)
	}

	// Once it is in, it goes as ever.
	n = h.built("bob", "The window", "it opens")
	branch = ""
	seen["number"] = n
	h.does("eve", "prove", seen, nil)
	if sheet, err := h.person.Scribe.Sheet(t.Context(), h.git.Repo(), n); err != nil || sheet.Counts != "" {
		t.Errorf("in the ticket they read %q, %v", sheet.Counts, err)
	}
}

// The lead asks an agent itself, and that one lets it pass. It has never got to ask, because it does nothing: also then somebody is asked.
func TestTenQuietMinutes(t *testing.T) {
	h := waitsForProof(t, "bob", "eve")
	first := h.built("bob", "The door", "a person walks through")
	h.does("ann", "prove", map[string]any{"number": first, "by": "eve"}, nil)
	h.round(9 * time.Minute)
	h.wants("nine minutes after the lead has asked eve", "")
	h.round(11 * time.Minute)
	h.wants("eleven minutes after it", fmt.Sprint("#", first))

	second := h.built("bob", "The window", "it opens")
	h.round(9 * time.Minute)
	h.wants("nine minutes after the window is in", fmt.Sprint("#", first))
	h.round(11 * time.Minute)
	h.wants("eleven minutes after it", fmt.Sprint("#", first), fmt.Sprintf("eve: Look whether ticket #%d", second))

	// Also when the person has stopped the lead.
	third := h.built("bob", "The roof", "it holds")
	if said, no := h.call("ann", "stop_session", map[string]any{"name": "eve"}); no {
		t.Fatal(said)
	}
	if err := h.rt.StopAndKeep(runtime.Doer{}, "ann"); err != nil {
		t.Fatal(err)
	}
	h.round(5 * time.Minute)
	if strings.Contains(h.asks(), fmt.Sprint("#", third)) {
		t.Error("they are asked at once about what a stopped lead has not asked")
	}
	h.round(11 * time.Minute)
	if !strings.Contains(h.asks(), fmt.Sprint("#", third)) {
		t.Errorf("the lead is stopped, and the person is asked about %s", h.asks())
	}
}

// Several tickets are one card, one message and one call. One that comes later joins them and calls nobody.
func TestSeveralTicketsAreOneCard(t *testing.T) {
	h := waitsForProof(t)
	calls := func() (at time.Time, text string) {
		_, by := h.list()
		if c := by["ann"].Calls; c != nil {
			at, text = c.At, c.Text
		}
		return at, text
	}
	var all []int
	for _, title := range []string{"The door", "The window", "The roof"} {
		all = append(all, h.built("ann", title, "somebody sees "+strings.ToLower(title)))
	}
	h.letsItPass(all...)
	h.round(0)
	h.wants("after that", fmt.Sprintf("#%d #%d #%d", all[0], all[1], all[2]))
	waits := h.questions()
	if waits[0].With != "" || waits[1].With != waits[0].ID || waits[2].With != waits[0].ID {
		t.Errorf("they stand on the cards %q, %q and %q", waits[0].With, waits[1].With, waits[2].With)
	}
	rang, text := calls()
	if !rang.Equal(waits[0].Asked) || text != waits[0].Text {
		t.Errorf("it calls with %q at %v", text, rang)
	}
	if lines := slices.DeleteFunc(h.chat("ann"), func(l string) bool { return !strings.Contains(l, "does it work?") }); len(lines) != 1 {
		t.Errorf("the conversation has %q", lines)
	}
	more := func() (n int) {
		for _, m := range h.person.chatRows(t.Context(), "ann", "shop") {
			n += len(m.More)
		}
		return n
	}
	if n := more(); n != 2 {
		t.Errorf("%d more stand on the card in the conversation", n)
	}

	// The first is answered, and another one is built.
	h.answersIt(h.page(), waits[0], board.WorksNot+": it is stuck", 201)
	fourth := h.built("ann", "The floor", "it bears a person")
	h.round(11 * time.Minute)
	h.wants("with a later one", fmt.Sprintf("#%d #%d #%d", all[1], all[2], fourth))
	if late := h.questions()[2]; late.With != waits[0].ID {
		t.Errorf("the later one stands on the card %q", late.With)
	}
	if at, _ := calls(); at.After(rang) {
		t.Error("the later one calls them again")
	}
	if n := more(); n != 3 {
		t.Errorf("%d more stand on the card in the conversation", n)
	}

	// Nothing of it is open any more: the next one is a new card, and calls.
	for _, q := range h.questions() {
		h.answersIt(h.page(), q, board.Works, 201)
	}
	h.reads()
	fifth := h.built("ann", "The lamp", "it shines")
	h.round(11 * time.Minute)
	h.wants("on a new card", fmt.Sprint("#", fifth))
	if at, _ := calls(); h.questions()[0].With != "" || !at.After(rang) {
		t.Error("a new card calls nobody")
	}
}

// The lead asks after all, when Agenity has asked in its place: that is the same question. And a restart forgets neither who has let it pass nor
// who was asked.
func TestAQuestionInPlaceOfTheLeadComesOnce(t *testing.T) {
	h := waitsForProof(t)
	first := h.built("ann", "The door", "it opens")
	h.letsItPass(first)
	h.round(0)
	h.does("ann", "prove", map[string]any{"number": first, "by": "operator", "why": "Press the handle of the first door, only you have the key."}, nil)
	h.wants("when the lead has asked too", fmt.Sprint("#", first))
	second := h.built("ann", "The window", "it opens")
	h.letsItPassToo(second)

	h.comeBack()
	limitIs(t, h.rt, limits.ProofAsk, 1)
	h.keeps()
	h.reads()
	h.wants("after a restart", fmt.Sprint("#", first))
	for range 3 {
		h.round(0)
	}
	h.wants("a minute after it", fmt.Sprintf("#%d #%d", first, second))
	for number, most := range map[int]int{first: 2, second: 1} {
		if c := h.git.See(number).Comments; len(c) != most {
			t.Errorf("ticket #%d says %q", number, c)
		}
	}
}

// Nobody is asked about what Agenity itself has put there, while a check is red or runs, and about a chore before its day is over.
func TestWhenNobodyIsAskedWhetherItWorks(t *testing.T) {
	h := waitsForProof(t)
	own, red := h.built("ann", "Each change is tried out", "a push is green"), h.built("ann", "The door", "it opens")
	h.rt.PutThere(h.git.Repo(), own, "")
	h.red[red] = true
	var chore struct{ Number int }
	h.does("ann", "write_ticket", map[string]any{"title": "Newer parts", "text": "x", "proven_when": "all goes on", "type": "chore", "points": 1, "agent": "ann"}, &chore)
	for _, column := range []string{"in-progress", "uat"} {
		h.does("ann", "write_ticket", map[string]any{"number": chore.Number, "column": column}, nil)
	}
	h.reads()
	h.round(time.Hour)
	h.wants("an hour later", "")
	if got := h.home(h.firstPage(), "?project=shop"); slices.ContainsFunc(got.Proofs, func(l looksAt) bool { return l.Ticket == own }) || len(got.Proofs) != 2 {
		t.Errorf("Home says of the proofs %+v", got.Proofs)
	}
	h.red[red] = false
	h.round(time.Hour)
	h.wants("when the check is green", fmt.Sprint("#", red))
	h.round(25 * time.Hour)
	h.wants("a day later", fmt.Sprintf("#%d #%d", red, chore.Number))
}

// Who says "You decide" is not asked again. An agent can still be, and the person can still say it in the ticket.
func TestWhoHasSaidSomethingElseIsNotAskedAgain(t *testing.T) {
	h := waitsForProof(t)
	n := h.built("ann", "The door", "it opens")
	h.letsItPass(n)
	h.round(0)
	h.answersIt(h.page(), h.questions()[0], "You decide", 201)
	h.round(2 * time.Hour)
	h.wants("after “You decide”", "")
	if got := h.home(h.firstPage(), "?project=shop"); len(got.Proofs) != 1 || got.Proofs[0] != (looksAt{Ticket: n, Yours: true}) {
		t.Errorf("Home says of the proof %+v", got.Proofs)
	}
	h.joins("eve", "qa-engineer")
	h.round(0)
	h.wants("before the lead could do something", "")
	h.round(11 * time.Minute)
	h.wants("when somebody can look", "", fmt.Sprintf("eve: Look whether ticket #%d", n))
	h.round(2 * time.Hour)
	h.wants("when eve lets it pass", "")

	// It does not work: it is built again, and that is another question.
	h.does("eve", "prove", map[string]any{"number": n, "passed": false, "seen": "I pressed the handle on the first page and the door did not turn."}, nil)
	h.heard.all = nil
	h.does("ann", "stop_session", map[string]any{"name": "eve"}, nil)
	h.git.Clock = func() time.Time { return time.Now().Add(4 * time.Second) } // that took a while: in the same second the log could not tell the two apart
	h.does("ann", "write_ticket", map[string]any{"number": n, "column": "uat"}, nil)
	h.reads()
	h.round(11 * time.Minute)
	h.wants("built again", fmt.Sprint("#", n))
}

// A merge closes the ticket and proves nothing. The question goes on until somebody has said it. One that is closed while they are asked is not
// asked about again.
func TestAClosedTicketIsAskedAbout(t *testing.T) {
	h := waitsForProof(t)
	n := h.built("ann", "The door", "it opens")
	h.git.Edit(n, func(i *boardtest.Issue) { i.Closed = true })
	h.reads()
	h.round(11 * time.Minute)
	h.wants("closed before anybody was asked", fmt.Sprint("#", n))
	h.round(11 * time.Minute)
	h.wants("a minute later", fmt.Sprint("#", n))
	if said, no := h.call("ann", "close_question", map[string]any{"why": "It works."}); !no || !strings.Contains(said, "agenity.prove") {
		t.Errorf("the lead ends the question: %q", said)
	}
	h.answersIt(h.page(), h.questions()[0], board.Works, 201)
	h.round(time.Hour)
	h.wants("after the answer", "")

	n = h.built("ann", "The window", "it opens")
	h.round(11 * time.Minute)
	h.wants("open when they are asked", fmt.Sprint("#", n))
	h.git.Edit(n, func(i *boardtest.Issue) { i.Closed = true })
	h.reads()
	for range 3 {
		h.round(time.Hour)
	}
	h.wants("closed while they are asked", "", fmt.Sprintf("ann: Ticket #%d “The window” is closed now", n))
}

// What the lead has told the person before is still open when Agenity asks in its name: it owes them the answer to that.
func TestAgenityAsksAndTheLeadHasSaidNothing(t *testing.T) {
	h := waitsForProof(t)
	n := h.built("ann", "The door", "it opens")
	h.letsItPass(n)
	h.says(http.MethodPost, "/ann/messages", map[string]any{"body": "What did it cost?"}, 201, nil)
	_, is := h.rt.Get("ann")
	h.rt.HeardPerson(runtime.Caller{ID: is.AgentID, Name: "ann"})
	if !h.rt.OwesPerson("ann") {
		t.Fatal("it has read what they asked, and owes them nothing")
	}
	h.round(0)
	h.wants("after that", fmt.Sprint("#", n))
	if !h.rt.OwesPerson("ann") {
		t.Error("the question of Agenity counts as an answer of the lead")
	}
}

// Where nothing was named that is there, it says so. What is named elsewhere, or only looks like a file, is none.
func TestWhatThereIsToOpen(t *testing.T) {
	h := waitsForProof(t)
	in := filepath.Join(h.repos, "a")
	h.write(filepath.Join(in, "shop/menu.html"), "x")
	h.write(filepath.Join(in, "main.go"), "x")
	for text, want := range map[string]string{
		"See shop/menu.html and main.go":                          "shop/menu.html",
		"See [the menu](" + in + "/shop/menu.html).":              "shop/menu.html",
		"It runs at https://shop.example.org/menu?day=1.":         "https://shop.example.org/menu?day=1",
		"It is at " + h.rt.BuiltInGit() + "/a/b.git, that is all": "",
		"I made other.html, e.g. for 1.5.pdf":                     "",
		"../../../etc/hosts.txt":                                  "",
		"shop/menu.html, `shop/menu.html`, https://a.example.org": "https://a.example.org shop/menu.html",
	} {
		if h.rt.BuiltInGit() == "" && strings.HasPrefix(text, "It is at") {
			continue
		}
		if got := strings.Join(h.person.named("ann", text), " "); got != want {
			t.Errorf("%q names %q, want %q", text, got, want)
		}
	}
	first := h.built("ann", "The menu", "a guest reads it")
	h.insists("ann", first, fmt.Sprintf("Ticket #%d is done: shop/menu.html.", first))
	second := h.built("ann", "The prices", "they are right")
	h.write(filepath.Join(in, "a.md"), "x")
	third := h.built("ann", "The rest", "ok") // little is known, and still they are asked
	h.insists("ann", third, fmt.Sprintf("Ticket #%d is done: a.md.", third))
	h.round(11 * time.Minute)
	why := map[int]string{}
	for _, q := range h.questions() {
		why[q.Ticket] = q.Why
	}
	if why[first] != "Open shop/menu.html. It is proven when: a guest reads it." || why[second] != "Nobody has said what to open. What was done stands in the ticket. It is proven when: they are right." || why[third] != "Open a.md. It is proven when: ok." {
		t.Errorf("they read %v", why)
	}
	if is := h.git.See(second); ledger.Built(h.person.Scribe.Builders(h.git.Repo(), second, ledger.By{}), h.rt.By("ann")) == false {
		t.Errorf("nobody knows who built %+v", is)
	}
}
