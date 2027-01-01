package runtimehttp

import (
	"context"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/foryou"
	"github.com/agenity-org/agenity/internal/persistence"
)

// aLeadAsksFirst is a daemon in which ada leads the project shop, and bigger work waits for a yes.
func aLeadAsksFirst(t *testing.T) *talkers {
	t.Helper()
	h := lasting(t)
	h.gives()
	asksFirst(t, h.household, true)
	if rec := h.ask(h.person.sessionsRoot, http.MethodPost, "/api/v1/sessions", map[string]any{
		"name": "ada", "agent": "sovereign-shell", "team": "shop", "cwd": filepath.Join(h.repos, "a"), "goal": "Make it faster"}); rec.Code != http.StatusCreated {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	return h
}

func (h *talkers) proposes(how string) string {
	h.t.Helper()
	said, refused := h.call("ada", "propose_plan", map[string]any{"how": how})
	if refused {
		h.t.Fatal(said)
	}
	return said
}

func (h *talkers) planState() string {
	h.t.Helper()
	return h.agents()["ada"]["plan"].(map[string]any)["state"].(string)
}

// thePlanAsked is the one question that waits for the person, as the page and the phone show it.
func (h *talkers) thePlanAsked(when, how string) (q foryou.Item) {
	h.t.Helper()
	for name, way := range map[string]http.Handler{"page": h.firstPage(), "phone": h.phone()} {
		got := h.home(way, "")
		if got.ForYou != 1 || len(got.Questions) != 1 || !strings.Contains(got.Says, "one question waits for you") {
			h.t.Fatalf("%s: a plan waits, and Home on the %s has %d for the person, %+v, and says %q", when, name, got.ForYou, got.Questions, got.Says)
		}
		if q = got.Questions[0]; q.Plan == "" || q.From != "ada" || !strings.Contains(q.Text, how) || !slices.Equal(q.Choices, []string{"Yes", "No"}) || q.Why == "" || q.Meanwhile == "" {
			h.t.Errorf("%s: the question on the %s is %+v", when, name, q)
		}
	}
	h.waits(when, "1 0")
	if _, by := h.list(); len(by["ada"].Open) != 1 || by["ada"].Open[0].ID != q.ID {
		h.t.Errorf("%s: the conversation shows %+v", when, by["ada"].Open)
	}
	return q
}

func (h *talkers) answersIt(way http.Handler, q foryou.Item, words string, code int) string {
	h.t.Helper()
	rec := h.ask(way.ServeHTTP, http.MethodPost, "/api/v1/for-you/"+q.ID+"/answer", map[string]any{"text": words})
	if rec.Code != code {
		h.t.Fatalf("the answer %q: %d %s, want %d", words, rec.Code, rec.Body, code)
	}
	return rec.Body.String()
}

// A plan that waits for a yes stands before the person like every other question, whatever its lead has told them, and it is
// gone the moment that it waits no more. The yes under it counts at once: nobody has to understand it.
func TestAPlanThatWaitsAsksThePerson(t *testing.T) {
	h := aLeadAsksFirst(t)
	if said := h.proposes("I do it alone."); !strings.Contains(said, "Agenity has asked them") || strings.Contains(said, "as a question") {
		t.Errorf("the lead would ask a second time: %s", said)
	}
	first := h.thePlanAsked("after the proposal", "I do it alone.")

	h.says(http.MethodPost, "/ada/messages", map[string]any{"body": "Hm, let me think about it."}, 201, nil)
	h.waits("after words that are no answer", "1 0")
	h.answersIt(h.firstPage2(), first, "Yes", 201)
	h.waits("after the yes", "0 0")
	if is := h.planState(); is != "approved" {
		t.Errorf("after the yes the plan is %q", is)
	}
	if room := h.talk("shop"); !strings.Contains(room[len(room)-1], "Agenity has noted it") || !strings.Contains(room[len(room)-1], "\n\nYes | delivered ada") {
		t.Errorf("the lead reads %q", room[len(room)-1])
	}
	if chat := h.chat("ada"); chat[len(chat)-1] != "I: Yes" {
		t.Errorf("the conversation ends with %q", chat[len(chat)-1])
	}

	h.proposes("A helper writes it.")
	second := h.thePlanAsked("after the next one", "A helper writes it.")
	if !strings.Contains(second.Meanwhile, "before") {
		t.Errorf("the plan before holds, and the question says until then %q", second.Meanwhile)
	}
	h.proposes("Two helpers write it.")
	third := h.thePlanAsked("after another one took its place", "Two helpers write it.")
	if third.ID == second.ID {
		t.Error("the question is still that of the plan before")
	}
	if said := h.answersIt(h.firstPage2(), second, "Yes", 409); !strings.Contains(said, "another plan") {
		t.Errorf("a yes to a plan that is gone: %s", said)
	}
	if is := h.planState(); is != "waits" {
		t.Errorf("after a yes to the plan before, the new one is %q", is)
	}
	h.answersIt(h.phone(), third, "No", 201)
	h.waits("after the no", "0 0")
	if is := h.planState(); is != "approved" { // the one before it
		t.Errorf("after the no it is %q", is)
	}

	h.proposes("Two helpers write it.") // the same words, and another plan all the same
	h.answersIt(h.firstPage2(), h.thePlanAsked("after the same words once more", "Two helpers write it."), "One is enough", 201)
	h.waits("after an answer that the lead has to understand", "0 0")
	if room := h.talk("shop"); h.planState() != "waits" || !strings.Contains(room[len(room)-1], "Note it with agenity.plan_answered") {
		t.Errorf("the plan is %q, and the lead reads %q", h.planState(), room[len(room)-1])
	}
	h.person.endsWhatIsOver(t.Context())
	h.waits("while the lead reads it", "0 0") // it is with the lead now
	if said, no := h.call("ada", "plan_answered", map[string]any{"yes": false, "said": "One is enough"}); no {
		t.Fatal(said)
	}

	h.proposes("One helper writes it.")
	fourth := h.thePlanAsked("after the smaller one", "One helper writes it.")
	if said, no := h.call("ada", "close_question", map[string]any{"id": fourth.ID, "answer": "They will say yes."}); !no {
		t.Errorf("the lead takes its plan away from the person: %s", said)
	}
	h.says(http.MethodPost, "/ada/messages", map[string]any{"body": "Good, do that."}, 201, nil)
	h.waits("before the lead has read the yes", "1 0")
	if said, no := h.call("ada", "plan_answered", map[string]any{"yes": true, "said": "Good, do that."}); no {
		t.Fatal(said)
	}
	h.waits("after the lead has noted it", "0 0")
	if q, _ := h.rt.ForYou().One(fourth.ID); q.How != foryou.InTheChat || q.Said != "Good, do that." {
		t.Errorf("the question in the conversation says %q %q", q.How, q.Said)
	}
}

// forgets lets nothing wait for anybody.
func forgets(t *testing.T, inbox persistence.InboxRepository) {
	t.Helper()
	all, err := inbox.Items(t.Context())
	if err != nil || len(all) == 0 {
		t.Fatalf("nothing waits: %v", err)
	}
	var c persistence.InboxChange
	for _, i := range all {
		c.RemoveItems = append(c.RemoveItems, i.ID)
	}
	if err := inbox.Change(t.Context(), c); err != nil {
		t.Fatal(err)
	}
}

// A plan can wait since a version that asked nobody, or since the moment in which the daemon ended. Somebody hears of it all the same.
func TestAPlanThatHasWaitedForLongAsksToo(t *testing.T) {
	h := aLeadAsksFirst(t)
	h.proposes("I do it alone.")
	h.thePlanAsked("before the end of the daemon", "I do it alone.")
	h.comeBack()
	h.thePlanAsked("after it", "I do it alone.")
	h.rt.Shutdown(10 * time.Second)
	forgets(t, h.store.Inbox())
	h.comeBack()
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	go h.person.KeepsForYou(ctx)
	for began := time.Now(); h.home(h.firstPage(), "").ForYou == 0; time.Sleep(50 * time.Millisecond) {
		if time.Since(began) > 20*time.Second {
			t.Fatal("a plan waits, and nobody hears of it")
		}
	}
	q := h.thePlanAsked("after the update", "I do it alone.")
	h.person.endsWhatIsOver(t.Context())
	if again := h.thePlanAsked("a minute later", "I do it alone."); again.ID != q.ID {
		t.Error("it asks each minute")
	}
	stop()
	if err := h.rt.Stop("ada"); err != nil {
		t.Fatal(err)
	}
	h.person.endsWhatIsOver(t.Context())
	h.waits("after the lead is gone", "0 0")
}

// firstPage2 is the page with the ways on which something is answered.
func (h *talkers) firstPage2() http.Handler {
	mux := http.NewServeMux()
	h.person.homeRoutes(mux)
	h.person.forYouRoutes(mux)
	return mux
}
