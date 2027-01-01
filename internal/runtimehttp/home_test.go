package runtimehttp

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"path/filepath"
	goruntime "runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/board"
	"github.com/agenity-org/agenity/internal/board/boardtest"
	"github.com/agenity-org/agenity/internal/foryou"
	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/limits"
	"github.com/agenity-org/agenity/internal/runtime"
)

// aShop is a project with a repository whose first ticket was closed yesterday, and with a log.
func aShop(t *testing.T) (*talkers, *boardtest.Host, ledger.Log) { return aShopIn(t, true) }

func aShopIn(t *testing.T, database bool) (*talkers, *boardtest.Host, ledger.Log) {
	h := newTalkersIn(t, database)
	git, log := h.sells()
	return h, git, log
}

func (h *talkers) sells() (*boardtest.Host, ledger.Log) {
	h.t.Helper()
	git := boardtest.New(h.t, "github")
	in := filepath.Join(h.repos, "a")
	h.git(in, "init", "-q")
	h.git(in, "remote", "add", "origin", git.Repo()+".git")
	h.connects(git)
	h.gives()
	h.asked("ann", "shop", "tech-lead")
	h.asked("bob", "shop", "backend-developer")
	now := time.Now()
	at := now.Add(-72 * time.Hour)
	git.Clock = func() time.Time { return at }
	git.Add(boardtest.Issue{Title: "Menu", Labels: []string{"points/5", "type/story"}})
	git.Add(boardtest.Issue{Title: "Order page", Labels: []string{"points/3", "type/bug"}})
	git.Add(boardtest.Issue{Title: "Cakes", Labels: []string{"type/story"}}) // nobody has sized it: it counts 2
	at = now.Add(-20 * time.Hour)
	git.Edit(1, func(i *boardtest.Issue) { i.Closed = true })
	at = now
	log := someLog(h.t)
	h.person.Scribe = board.NewScribe(h.rt.StateDir(), log, h.rt.Holding)
	return git, log
}

// home asks for the first page, on the way of the page or of a phone.
func (h *talkers) home(way http.Handler, query string) (got home) {
	h.t.Helper()
	rec := h.ask(way.ServeHTTP, http.MethodGet, "/api/v1/home"+query, nil)
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != http.StatusOK {
		h.t.Fatalf("%s: %d %s", query, rec.Code, rec.Body)
	}
	return got
}

func (h *talkers) firstPage() http.Handler {
	mux := http.NewServeMux()
	h.person.homeRoutes(mux)
	return mux
}

// A new project begins with a ticket that Agenity itself puts there. The person has asked for nothing yet, and that is what
// they read. When their first wish is done, all of what they asked for is done, whatever of that ticket is still open.
func TestWhatNobodyAskedForIsNoPointOfTheProject(t *testing.T) {
	h := newTalkers(t)
	git, log := boardtest.New(t, "github"), someLog(t)
	in := filepath.Join(h.repos, "a")
	h.git(in, "init", "-q")
	h.git(in, "remote", "add", "origin", git.Repo()+".git")
	h.connects(git)
	h.gives()
	h.asked("ann", "shop", "tech-lead")
	h.person.Scribe = board.NewScribe(h.rt.StateDir(), log, h.rt.Holding)
	git.Add(boardtest.Issue{Title: "Each change is tried out by itself before it counts", Labels: []string{"points/2", "type/chore"}})
	project := runtime.RepoAddress(git.Repo())
	if err := log.Append(t.Context(), ledger.Event{ID: "own", Project: project, Ticket: 1, Kind: ledger.TicketOwn, At: time.Now(), From: ledger.Own}); err != nil {
		t.Fatal(err)
	}
	says := func(when, want string, proven, of int) {
		t.Helper()
		if err := h.person.Scribe.Read(t.Context(), git.Repo()); err != nil {
			t.Fatal(err)
		}
		if got := h.home(h.firstPage(), "?project=shop"); got.Says != want || got.Proven != proven || got.Of != of {
			t.Errorf("%s: %q, %d of %d", when, got.Says, got.Proven, got.Of)
		}
		// Agenity itself says the same when they ask it.
		var itself struct {
			Projects []struct{ Tickets itsBoard }
		}
		all, err := above{h.person}.Projects(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		b, _ := json.Marshal(all)
		if err := json.Unmarshal(b, &itself); err != nil || len(itself.Projects) != 1 {
			t.Fatalf("%v: %s", err, b)
		}
		if n := itself.Projects[0].Tickets; n.PointsOfDone != proven || n.Points != of || n.Open+n.Doing+n.Done != min(of, 1) {
			t.Errorf("%s: Agenity itself says %+v", when, n)
		}
	}
	says("a new project", "Nothing is planned yet, and nobody is at work now.", 0, 0)
	git.Add(boardtest.Issue{Title: "Order bread", Labels: []string{"points/3", "type/story"}})
	says("the first wish", "0 of 3 points are proven, and nobody is at work now.", 0, 3)
	if err := log.Append(t.Context(), ledger.Event{ID: "seen", Project: project, Ticket: 2, Kind: ledger.ProofPassed, At: time.Now(), From: ledger.Own, By: ledger.By{Person: true}, Data: ledger.Data{How: ledger.Seen}}); err != nil {
		t.Fatal(err)
	}
	git.Edit(2, func(i *boardtest.Issue) { i.Closed = true })
	says("it is done", "Finished: all 3 points are proven.", 3, 3)
}

// The first page says what is, and each number on it is the one that stands elsewhere: the points are
// those of the log, the questions those of the red number.
func TestTheFirstPage(t *testing.T) {
	h, git, _ := aShop(t)
	works := []string{"bob"}
	h.person.steps = func() map[string]bool {
		busy := map[string]bool{}
		for _, name := range works {
			busy[name] = true
		}
		return busy
	}
	if err := h.rt.GiveTicket("bob", runtime.Ticket{Repo: git.Repo(), Number: 2}); err != nil {
		t.Fatal(err)
	}
	h.tells("ann", "question", "Which bank account gets the payments?", "why=The contract is yours.", "choices=Mine|The one of the shop")
	h.tells("bob", "look", "The new drawing.")
	h.tells("ann", "decision", "Prices are shown with tax.")
	h.tells("ann", "finished", "The menu is online.")
	h.tells("bob", "progress", "The page is there, and I check it on a small phone.")
	h.rt.HumanInbox("bob", "[shift] Agenity was interrupted at 2026-12-31T00:01:00Z and came back at 2026-12-31T00:02:00Z. The work goes on where it was.")
	h.rt.HumanInbox("bob", "[passed] Your message went to ann.")
	h.rt.AsksPerson("ann", foryou.Item{Text: "Until when?", Ticket: 1, Repo: git.Repo()})
	h.rt.TicketClosed(git.Repo(), 1)

	for name, way := range map[string]http.Handler{"page": h.firstPage(), "phone": h.phone()} {
		got := h.home(way, "")
		if got.All || got.Name != "shop" || got.Lead != "ann" || fmt.Sprint(got.Names) != "[shop]" {
			t.Errorf("%s: with one project the page is that of it: %+v", name, got.homeInShort)
		}
		if got.Says != "5 of 10 points are proven, one agent is at work, and one question waits for you." || got.Guessed != 2 || got.Tickets != "" {
			t.Errorf("%s: %q, %d guessed, %q", name, got.Says, got.Guessed, got.Tickets)
		}
		if n := fmt.Sprint(got.ForYou, " ", got.ToLookAt); n != h.number(h.page()) || n != "1 1" || got.ForYou != len(got.Questions) {
			t.Errorf("%s: the page counts %s, and the red number is %s", name, n, h.number(h.page()))
		}
		if len(got.Work) != 1 || got.Work[0].Name != "bob" || got.Work[0].Ticket == nil || got.Work[0].Ticket.Title != "Order page" || got.Work[0].Step != "The page is there, and I check it on a small phone." {
			t.Errorf("%s: at work: %+v", name, got.Work)
		}
		var news []string
		for _, n := range got.News {
			news = append(news, fmt.Sprint(n.Kind, ": ", n.Text, " ", n.Said))
		}
		slices.Sort(news)
		// No progress, nothing to look at, and no question that is open: all of that stands elsewhere.
		if want := []string{"decision: Prices are shown with tax. ", "finished: The menu is online. ", "question: Until when? Ticket #1 is closed, so nobody needs the answer any more.", "ticket: Menu "}; !slices.Equal(news, want) {
			t.Errorf("%s: new is %q, want %q", name, news, want)
		}
		if len(got.Decided) != 1 || !got.First {
			t.Errorf("%s: decided %+v, first %v", name, got.Decided, got.First)
		}
	}

	// The words of who has finished a ticket and the ticket itself are one thing.
	works = nil
	h.rt.TellsPerson("ann", foryou.Finished, foryou.Item{Text: "The menu can be read on a phone.", Ticket: 1, Repo: git.Repo()})
	got := h.home(h.firstPage(), "?project=shop")
	for _, n := range got.News {
		if n.Kind == "ticket" || n.Text == "The menu can be read on a phone." && (n.Ticket == nil || n.Ticket.Title != "Menu") {
			t.Errorf("it is there twice, or without its ticket: %+v", n)
		}
	}
	if got.Says != "5 of 10 points are proven, and nobody is at work: one question waits for you." {
		t.Errorf("when nobody works: %q", got.Says)
	}
	if rec := h.ask(h.firstPage().ServeHTTP, http.MethodGet, "/api/v1/home?project=gone", nil); rec.Code != 404 {
		t.Errorf("a project that is not there: %d", rec.Code)
	}
}

func TestTheFirstPageOfAllProjects(t *testing.T) {
	h, _, _ := aShop(t)
	h.asked("cem", "blog", "tech-lead")
	h.person.steps = func() map[string]bool { return map[string]bool{"bob": true} }
	h.tells("cem", "question", "Who may write?", "why=These are people that you know.")
	got := h.home(h.firstPage(), "")
	if !got.All || got.Says != "One agent is at work in your 2 projects, and one question waits for you." || fmt.Sprint(got.Names) != "[blog shop]" {
		t.Errorf("%+v", got.homeInShort)
	}
	if len(got.Projects) != 2 || got.Projects[0].Name != "blog" || got.Projects[0].ForYou != 1 || got.Projects[1].AtWork != 1 {
		t.Errorf("what needs the person stands first: %+v", got.Projects)
	}
	if shop := got.Projects[1].Left; len(shop) != smallLine || shop[0] != 10 || shop[smallLine-1] != 5 {
		t.Errorf("what is left of 10 points, as a small line: %v", shop)
	}
	if one := h.home(h.firstPage(), "?project=shop"); one.ForYou != 0 || one.Says != "5 of 10 points are proven, and one agent is at work." {
		t.Errorf("the shop: %+v", one.homeInShort)
	}

	// An agent without a project makes no third project of it, and where it works too, it is not said that all work in them.
	h.asked("max", "", "backend-developer")
	if got := h.home(h.firstPage(), ""); len(got.Projects) != 3 || got.Says != "One agent is at work in your 2 projects, and one question waits for you." {
		t.Errorf("with an agent beside the projects: %q, %+v", got.Says, got.Projects)
	}
	h.person.steps = func() map[string]bool { return map[string]bool{"bob": true, "max": true} }
	if got := h.home(h.firstPage(), ""); got.Says != "2 agents are at work, and one question waits for you." {
		t.Errorf("one of them works beside the projects: %q", got.Says)
	}
}

// After a night with many finished tickets, what went wrong would be the first to fall off the end of the list.
func TestWhatWentWrongIsNeverCutOff(t *testing.T) {
	list := func(kinds string) (all []news) {
		for i, k := range kinds {
			all = append(all, news{ID: fmt.Sprint(i), Kind: map[rune]string{'f': "finished", 'p': "problem"}[k]})
		}
		return all
	}
	for _, one := range []struct {
		kinds, want string
		most, more  int
	}{
		{"fffpfp", "0 3 5", 3, 3},
		{"ffp", "0 1 2", 3, 0},
		{"pppp", "0 1", 2, 2},
		{"", "", 3, 0},
	} {
		some, more := theNewest(list(one.kinds), one.most)
		ids := []string{}
		for _, n := range some {
			ids = append(ids, n.ID)
		}
		if got := strings.Join(ids, " "); got != one.want || more != one.more {
			t.Errorf("%s: %q and %d more, want %q and %d", one.kinds, got, more, one.want, one.more)
		}
	}
}

// Two projects in one repository: on what nobody works there, nobody works in either, and above them that is still one ticket.
func TestHomeSaysOnWhatNobodyWorks(t *testing.T) {
	h, git, log := aShop(t)
	h.asked("cem", "blog", "tech-lead")
	h.person.steps = func() map[string]bool { return map[string]bool{"bob": true} }
	h.tells("cem", "question", "Who may write?", "why=These are people that you know.")
	then := time.Now()
	if err := log.Append(t.Context(), ledger.Event{ID: ledger.NewID(), Project: runtime.RepoAddress(git.Repo()), Ticket: 3, Kind: ledger.WorkStarted, By: ledger.By{Agent: "eve"}, At: then, From: ledger.Own}); err != nil {
		t.Fatal(err)
	}
	const nobody = " Nobody works on one ticket that is in work."
	eventually(t, "Home says that nobody works on it", func() bool { return strings.HasSuffix(h.home(h.firstPage(), "").Says, nobody) })
	got := h.home(h.firstPage(), "")
	if want := "One agent is at work in your 2 projects, and one question waits for you." + nobody; got.Says != want {
		t.Errorf("all of them: %q, want %q", got.Says, want)
	}
	for _, p := range got.Projects {
		if strings.Count(p.Says, nobody) != 1 {
			t.Errorf("%s: %q", p.Name, p.Says)
		}
	}
	if past := h.home(h.firstPage(), "?at="+then.Add(-time.Hour).UTC().Format(time.RFC3339)); strings.Contains(past.Says, "obody works") || past.Projects[0].Left == nil {
		t.Errorf("nobody knows who worked at an earlier moment, and the line ends there: %q %v", past.Says, past.Projects[0].Left)
	}
}

func TestOnWhatNobodyWorks(t *testing.T) {
	for n, want := range map[int]string{0: "", 1: " Nobody works on one ticket that is in work.", 4: " Nobody works on 4 tickets that are in work."} {
		if got := standStill(n); got != want {
			t.Errorf("%d: %q, want %q", n, got, want)
		}
	}
}

// What is new is new until the person has been there, and stays so while they look.
func TestWhatIsNewOnTheFirstPage(t *testing.T) {
	h := aTeam(t)
	h.tells("ann", "finished", "The menu is online.")
	visit := func(body any) int {
		return h.ask(h.firstPage().ServeHTTP, http.MethodPost, "/api/v1/home/visit", body).Code
	}
	if a, b := visit(map[string]any{"project": "shop"}), visit("shop"); a != 200 || b != 400 {
		t.Errorf("a visit: %d, and without a word %d", a, b)
	}
	if got := h.home(h.firstPage(), ""); len(got.News) != 1 {
		t.Errorf("what they look at goes away: %+v", got.News)
	}
	h.rt.ForYou().Visits("", "shop", time.Now().Add(2*time.Hour)) // they come again later
	if got := h.home(h.firstPage(), ""); len(got.News) != 0 || got.First {
		t.Errorf("what they have seen is new again: %+v", got.News)
	}
}

// The page and the phone take each list of an answer as a list. An empty one is [] and never null, for one
// project and for all of them, now and at each moment before.
func TestAnEmptyListIsAList(t *testing.T) {
	h, _, _ := aShop(t)
	h.asked("eve", "bakery", "tech-lead") // a project without a repository
	h.home(h.firstPage(), "")
	before := time.Now()
	time.Sleep(20 * time.Millisecond)
	id, _ := h.tells("ann", "question", "Which bank account?", "why=The contract is yours.")["question"].(string)
	asked := time.Now()
	time.Sleep(20 * time.Millisecond)
	if rec := h.ask(h.page().ServeHTTP, http.MethodPost, "/api/v1/for-you/"+id+"/answer", map[string]any{"text": "Mine"}); rec.Code != 201 {
		t.Fatal(rec.Body)
	}
	var nulls func(at string, v any) []string
	nulls = func(at string, v any) (all []string) {
		switch v := v.(type) {
		case nil:
			return []string{at}
		case map[string]any:
			for k, one := range v {
				all = append(all, nulls(at+"."+k, one)...)
			}
		case []any:
			for i, one := range v {
				all = append(all, nulls(fmt.Sprint(at, "[", i, "]"), one)...)
			}
		}
		return all
	}
	waited := 0
	for _, of := range []string{"", "project=shop", "project=bakery"} {
		for _, at := range []time.Time{{}, before.Add(-90 * 24 * time.Hour), before.Add(-30 * time.Hour), before, asked, time.Now()} {
			query := "?" + of
			if !at.IsZero() {
				query += "&at=" + url.QueryEscape(at.Format(time.RFC3339Nano))
			}
			rec := h.ask(h.firstPage().ServeHTTP, http.MethodGet, "/api/v1/home"+query, nil)
			var got map[string]any
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != http.StatusOK {
				t.Fatalf("%s: %d %s", query, rec.Code, rec.Body)
			}
			if is := nulls("home", got); len(is) > 0 {
				t.Errorf("%s has null at %v", query, is)
			}
			if questions, _ := got["questions"].([]any); len(questions) > 0 {
				waited++
			}
		}
	}
	if waited != 2 {
		t.Errorf("a question waited in %d answers: that of the shop and that of all projects at that moment were to have it", waited)
	}
}

// A moment that is over is shown as it was: neither the points nor the questions nor the work of now.
func TestTheFirstPageOfAMomentThatIsOver(t *testing.T) {
	h, git, log := aShop(t)
	h.person.steps = func() map[string]bool { return map[string]bool{"ann": true} }
	h.home(h.firstPage(), "") // the log learns what was
	began := time.Now()
	if err := log.Append(t.Context(), ledger.Event{ID: ledger.NewID(), Project: runtime.RepoAddress(git.Repo()), Ticket: 2, Kind: ledger.WorkStarted, By: ledger.By{Agent: "bob"}, At: began, From: ledger.Own}); err != nil {
		t.Fatal(err)
	}
	id, _ := h.tells("ann", "question", "Which bank account?", "why=The contract is yours.")["question"].(string)
	time.Sleep(20 * time.Millisecond)
	then := time.Now()
	time.Sleep(20 * time.Millisecond)
	if rec := h.ask(h.page().ServeHTTP, http.MethodPost, "/api/v1/for-you/"+id+"/answer", map[string]any{"text": "Mine"}); rec.Code != 201 {
		t.Fatal(rec.Body)
	}
	if err := log.Append(t.Context(), ledger.Event{ID: ledger.NewID(), Project: runtime.RepoAddress(git.Repo()), Ticket: 2, Kind: ledger.WorkSubmitted, By: ledger.By{Agent: "bob"}, At: time.Now(), From: ledger.Own}); err != nil {
		t.Fatal(err)
	}
	at := func(when time.Time) home {
		return h.home(h.firstPage(), "?project=shop&at="+url.QueryEscape(when.Format(time.RFC3339Nano)))
	}
	got := at(then)
	if !got.Past || got.Says != "5 of 10 points were proven, one ticket was in work, and one question waited for you." {
		t.Errorf("then: %q", got.Says)
	}
	if len(got.Questions) != 1 || !got.Questions[0].Open() || got.Questions[0].Said != "" {
		t.Errorf("the question was open then, and nobody knew the answer: %+v", got.Questions)
	}
	if len(got.Work) != 1 || got.Work[0].Name != "bob" || got.Work[0].Ticket.Title != "Order page" || got.Work[0].Since.Sub(began).Abs() > time.Millisecond {
		t.Errorf("in work then: %+v", got.Work)
	}
	if got := at(time.Now().Add(-48 * time.Hour)); got.Says != "0 of 10 points were proven, 0 tickets were in work, and 0 questions waited for you." || len(got.News) != 0 {
		t.Errorf("two days ago: %q, %+v", got.Says, got.News)
	}
	if now := h.home(h.firstPage(), ""); now.Past || now.ForYou != 0 || len(now.Work) != 1 || now.Work[0].Name != "ann" {
		t.Errorf("now: %+v", now)
	}
	if rec := h.ask(h.firstPage().ServeHTTP, http.MethodGet, "/api/v1/home?at=yesterday", nil); rec.Code != 400 {
		t.Errorf("yesterday: %d", rec.Code)
	}
	if got := at(time.Now().Add(time.Hour)); !got.Past || got.Now.After(time.Now()) || got.ForYou != 0 || got.Proven != 5 {
		t.Errorf("by a clock that is ahead: %+v", got.homeInShort)
	}
	// The same numbers as in the course that the chart shows, at each of its moments.
	is, err := h.person.Scribe.Known(t.Context(), git.Repo(), true, time.Now())
	if err != nil || len(is.Course.Moments) < 5 {
		t.Fatal(err, len(is.Course.Moments))
	}
	seen := map[string]bool{}
	for i, m := range is.Course.Moments {
		if i+1 < len(is.Course.Moments) && is.Course.Moments[i+1].At.Equal(m.At) {
			continue // more happened at this instant
		}
		got := at(m.At)
		proven, of, unit := howFar(m.Lines)
		if got.Proven != proven || got.Of != of || got.Unit != unit || (len(got.Work) > 0) != (m.Work > 0) {
			t.Errorf("%s: %d of %d %s, and %d at work; the chart has %+v", m.At, got.Proven, got.Of, got.Unit, len(got.Work), m.Lines)
		}
		seen[fmt.Sprint(m.Proven, "/", m.Scope, " ", m.Work)] = true
	}
	if len(seen) < 3 {
		t.Errorf("that says little, for there were only %v", seen)
	}
}

// A Git server that is slow or silent does not hold up the page: it shows what is known, and says so.
func TestTheFirstPageWithoutTheGitServer(t *testing.T) {
	h, git, log := aShop(t)
	git.Fail(503)
	if got := h.home(h.firstPage(), ""); got.Tickets != "not read" || !strings.HasPrefix(got.Says, "The tickets cannot be read now") {
		t.Errorf("never read: %q %q", got.Tickets, got.Says)
	}
	git.Fail(0)
	if err := h.person.Scribe.Read(t.Context(), git.Repo()); err != nil {
		t.Fatal(err)
	}
	if got := h.home(h.firstPage(), ""); got.Tickets != "" || got.Of != 10 {
		t.Fatalf("read: %q %q", got.Tickets, got.Says)
	}
	git.Fail(503)
	if h.person.Scribe.Read(t.Context(), git.Repo()) == nil {
		t.Fatal("the server is down")
	}
	got := h.home(h.firstPage(), "")
	if got.Tickets != "old" || got.Read.IsZero() || got.Says != "5 of 10 points are proven, and nobody is at work now." {
		t.Errorf("silent since: %q %v %q", got.Tickets, got.Read, got.Says)
	}

	// Agenity has begun again, and the server takes long: the page has what the log knows at once, and hears when the rest is there.
	git.Fail(0)
	h.person.Scribe = board.NewScribe(h.rt.StateDir(), log, h.rt.Holding)
	h.person.followCourses()
	news, stop := h.person.courses.subscribe(allTeams)
	defer stop()
	answers := make(chan struct{})
	git.Hold(answers)
	began := time.Now()
	got = h.home(h.firstPage(), "")
	if took := time.Since(began); took > 2*time.Second || got.Of != 10 || got.Tickets != "not read" {
		t.Errorf("after %s: %d, %q", took, got.Of, got.Tickets)
	}
	close(answers)
	select {
	case <-news:
	case <-time.After(10 * time.Second):
		t.Fatal("nobody says that the new tickets are there")
	}
	if got = h.home(h.firstPage(), ""); got.Tickets != "" || got.Read.IsZero() {
		t.Errorf("and then: %q %v", got.Tickets, got.Read)
	}
}

// While nobody has sized a ticket nobody has said a point: Home counts the tickets. The log takes each for 2.
func TestTheFirstPageCountsTicketsThatNobodyHasSized(t *testing.T) {
	h, git, _ := aShop(t)
	git.Edit(1, func(i *boardtest.Issue) { i.Labels = []string{"type/story"} })
	git.Edit(2, func(i *boardtest.Issue) { i.Labels = []string{"type/bug"} })
	got := h.home(h.firstPage(), "")
	if got.Says != "1 of 3 tickets are proven, and nobody is at work now." || got.Proven != 1 || got.Of != 3 || got.Unit != "tickets" || got.Guessed != 0 {
		t.Errorf("%q, %d of %d %s, %d guessed", got.Says, got.Proven, got.Of, got.Unit, got.Guessed)
	}
}

// With 500 tickets and 50,000 events a view has 300 ms: now, at a moment that is over, and after each piece of news.
func TestTheFirstPageOfALongProject(t *testing.T) {
	h, git, log := aShop(t)
	h.home(h.firstPage(), "") // the log is open
	begins := time.Now().Add(-60 * 24 * time.Hour)
	var all []ledger.Event
	add := func(n, minute int, kind ledger.Kind, d ledger.Data) {
		at := begins.Add(time.Duration(minute) * time.Minute)
		all = append(all, ledger.Event{ID: ledger.NewID(), Project: runtime.RepoAddress(git.Repo()), Ticket: n, Kind: kind, Data: d, By: ledger.By{Agent: "bob"}, At: at, Learned: at, From: ledger.Own})
	}
	for n := 10; n < 510; n++ {
		add(n, n*100, ledger.TicketCreated, ledger.Data{Type: "story"})
		add(n, n*100+1, ledger.TicketSized, ledger.Data{Points: 3})
		add(n, n*100+2, ledger.WorkStarted, ledger.Data{})
		for i := range 96 {
			add(n, n*100+3+i, ledger.TokensUsed, ledger.Data{Activity: ledger.Build, Calls: 1, In: 1000, Out: 10})
		}
		add(n, n*100+99, ledger.ProofPassed, ledger.Data{How: ledger.Closed})
	}
	if err := log.Append(t.Context(), all...); err != nil {
		t.Fatal(err)
	}
	// Agenity begins again and reads the log. Its server is silent, for it does not have these tickets.
	git.Fail(503)
	h.person.Scribe = board.NewScribe(h.rt.StateDir(), log, h.rt.Holding)
	page := h.firstPage()
	began := time.Now()
	h.home(page, "")
	t.Logf("%d events, the first time: %s", len(all), time.Since(began).Round(time.Millisecond))
	// What it asks the memory for is the same on every machine, and the time is not. The history was counted once, and
	// no question counts it again. The middle of nine, for the program does other things meanwhile.
	asks := func(do func()) int {
		var before, after goruntime.MemStats
		goruntime.ReadMemStats(&before)
		do()
		goruntime.ReadMemStats(&after)
		return int(after.TotalAlloc - before.TotalAlloc)
	}
	whole := asks(func() { ledger.Show(all, time.Now()) })
	took := func(what, query string, before func(i int)) {
		var each []time.Duration
		var bytes []int
		for i := range 9 {
			before(i)
			began := time.Now()
			bytes = append(bytes, asks(func() {
				if got := h.home(page, query); got.Of < 1500 {
					t.Fatalf("%s: %d of %d", what, got.Proven, got.Of)
				}
			}))
			each = append(each, time.Since(began))
		}
		slices.Sort(each)
		slices.Sort(bytes)
		t.Logf("%d events, %s: %s and %d kB in the middle, %s at most; to count all of them takes %d kB", len(all), what, each[4].Round(time.Microsecond), bytes[4]>>10, each[8].Round(time.Microsecond), whole>>10)
		if bytes[4] > whole/10 {
			t.Errorf("%s asks for %d kB, and to count the whole history again takes %d kB", what, bytes[4]>>10, whole>>10)
		}
	}
	took("now", "", func(int) {})
	took("at a moment that is over", "?at="+url.QueryEscape(begins.Add(40*24*time.Hour).Format(time.RFC3339Nano)), func(int) {})
	took("after news", "", func(i int) {
		e := ledger.Event{ID: ledger.NewID(), Project: runtime.RepoAddress(git.Repo()), Ticket: 2, Kind: ledger.TicketSized, Data: ledger.Data{Points: 1 + i%8}, At: time.Now(), From: ledger.Own}
		if err := log.Append(t.Context(), e); err != nil {
			t.Fatal(err)
		}
	})
}

func TestHowAProjectStands(t *testing.T) {
	now := time.Date(2026, 12, 31, 20, 0, 0, 0, time.FixedZone("", 4*3600))
	rests := func(until ...time.Duration) func(*aProject) {
		return func(p *aProject) {
			p.agents = len(until)
			for _, d := range until {
				a := alone{Why: isHalted}
				if d > 0 {
					a = alone{Why: isResting, Until: new(now.Add(d).UTC())}
				}
				p.rest = append(p.rest, restsNow{alone: a})
			}
		}
	}
	read := aProject{repo: "r", read: now, agents: 2, quiet: limits.Reads(nil).Long("", limits.QuietAgent)}
	with := func(proven, scope int, change func(*aProject)) aProject {
		p := read
		p.counted = ledger.Lines{Proven: proven, Scope: scope, Left: scope - proven, Tickets: scope}
		if change != nil {
			change(&p)
		}
		return p
	}
	paused := func(ago time.Duration, by string, busy int) func(*aProject) {
		return func(p *aProject) {
			at := now.Add(-ago)
			p.paused, p.pausedBy, p.work = &at, by, make([]worksNow, busy)
		}
	}
	work := func(n int) func(*aProject) { return func(p *aProject) { p.work = make([]worksNow, n) } }
	for want, one := range map[string]struct {
		p      aProject
		forYou int
	}{
		"24 of 32 points are proven, and 3 agents are at work.":                                                       {with(24, 32, work(3)), 0},
		"24 of 32 points are proven, one agent is at work, and 2 questions wait for you.":                             {with(24, 32, work(1)), 2},
		"24 of 32 points are proven, and nobody is at work: one question waits for you.":                              {with(24, 32, nil), 1},
		"24 of 32 points are proven. Paused by Ada, since 19:30.":                                                     {with(24, 32, paused(30*time.Minute, "Ada", 0)), 0},
		"24 of 32 points are proven. Paused since 19:30: 2 agents finish their step, and one question waits for you.": {with(24, 32, paused(30*time.Minute, "", 2)), 1},
		"24 of 32 points are proven, and its agents are stopped.":                                                     {with(24, 32, func(p *aProject) { p.agents = 0 }), 0},
		"24 of 32 points are proven, and nobody has been at work for 3 hours.":                                        {with(24, 32, func(p *aProject) { p.last = now.Add(-3*time.Hour - time.Minute) }), 0},
		"0 of 1 point is proven, and nobody is at work now.":                                                          {with(0, 1, nil), 0},
		"24 of 32 points are proven, and its agent rests until tomorrow, 04:00.":                                      {with(24, 32, rests(8*time.Hour)), 0},
		"24 of 32 points are proven, and its agents rest until 21:30.":                                                {with(24, 32, rests(8*time.Hour, 90*time.Minute)), 0},
		"24 of 32 points are proven, and its agent rests until Sunday, 10:00.":                                        {with(24, 32, rests(62*time.Hour)), 0},
		"24 of 32 points are proven, and its agent rests.":                                                            {with(24, 32, rests(0)), 0},
		"Finished: all 32 points are proven.":                                                                         {with(32, 32, nil), 0},
		"Finished: 1 of 1 point is proven.":                                                                           {with(1, 1, func(p *aProject) { p.agents = 0 }), 0},
		"All 32 points are proven, and one agent is at work.":                                                         {with(32, 32, work(1)), 0},
		"All 32 points are proven, and nobody is at work: one question waits for you.":                                {with(32, 32, nil), 1},
		"There is no ticket yet, and one agent is at work.":                                                           {with(0, 0, work(1)), 0},
		"The tickets cannot be read now, and nobody is at work now.":                                                  {aProject{repo: "r", agents: 1}, 0},
		"The tickets are not counted yet, and nobody is at work now.":                                                 {aProject{repo: "r", agents: 1, read: now, issues: []board.Issue{{Number: 1}}}, 0},
		"Nothing is planned yet, and one agent is at work.":                                                           {aProject{repo: "r", agents: 1, read: now, work: make([]worksNow, 1), issues: []board.Issue{{Number: 1}}, own: map[int]bool{1: true}, counted: ledger.Lines{Own: 2, OwnLeft: 2}}, 0},
		"0 of 1 ticket is proven, and nobody is at work now.":                                                         {aProject{repo: "r", agents: 1, read: now, counted: ledger.Lines{Scope: 2, Left: 2, Guessed: 2, Tickets: 1}}, 0},
	} {
		if got := howItStands(one.p, forThem{questions: one.forYou}, nil, now); got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
	for want, got := range map[string]string{
		"24 of 32 points are proven, and nobody is at work: it has asked Ada and Eve something.": howItStands(with(24, 32, nil), forThem{questions: 0}, []string{"Ada", "Eve"}, now),
		"24 of 32 points are proven, and nobody is at work: one question waits for you. ":        howItStands(with(24, 32, nil), forThem{questions: 1}, []string{"Ada"}, now) + " ",
		"All 32 points are proven, and nobody is at work: it has asked Ada something.":           howItStands(with(32, 32, nil), forThem{questions: 0}, []string{"Ada"}, now),

		"Nobody is at work now in your 3 projects, and no question waits for you.":                                         howAllStand(3, nil, 0, forThem{questions: 0}, 0, false, false),
		"“shop” is finished. One agent is at work in your other project, and one question waits for you.":                  howAllStand(2, []string{"shop"}, 1, forThem{questions: 1}, 0, false, false),
		"“shop” and “blog” are finished. Nobody is at work now in your 2 other projects, and no question waits for you.":   howAllStand(4, []string{"shop", "blog"}, 0, forThem{questions: 0}, 0, false, false),
		"3 of your 5 projects are finished. 2 agents are at work in your 2 other projects, and no question waits for you.": howAllStand(5, []string{"a", "b", "c"}, 2, forThem{questions: 0}, 0, false, false),
		"Your 2 projects are finished.":                                                         howAllStand(2, []string{"shop", "blog"}, 0, forThem{questions: 0}, 0, false, false),
		"“shop” is finished.":                                                                   howAllStand(1, []string{"shop"}, 0, forThem{questions: 0}, 0, false, false),
		"2 agents are at work, and no question waits for you.":                                  howAllStand(3, nil, 2, forThem{questions: 0}, 0, false, true),
		"“shop” is finished. One agent is at work, and no question waits for you.":              howAllStand(1, []string{"shop"}, 1, forThem{questions: 0}, 0, false, true),
		"One agent is at work in your 2 projects, and one agent needs you.":                     howAllStand(2, nil, 1, forThem{questions: 0}, 1, false, false),
		"Nobody is at work now, 2 questions wait for you, and 3 agents need you.":               howAllStand(1, nil, 0, forThem{questions: 2}, 3, false, false),
		"“shop” is finished. Nobody is at work now, and one agent needs you.":                   howAllStand(1, []string{"shop"}, 0, forThem{questions: 0}, 1, false, false),
		"4 agents are at work in your 3 projects, and one question waits for you.":              howAllStand(3, nil, 4, forThem{questions: 1}, 0, false, false),
		"All 32 points are proven, and nobody is at work: one thing waits for you.":             howItStands(with(32, 32, nil), forThem{more: 1}, nil, now),
		"One agent is at work in your 2 projects, and 3 things wait for you.":                   howAllStand(2, nil, 1, forThem{1, 2}, 0, false, false),
		"One ticket was in work in your 3 projects, and 2 questions waited for you.":            howAllStand(3, nil, 1, forThem{questions: 2}, 0, true, false),
		"24 of 32 points were proven, 0 tickets were in work, and one question waited for you.": howItStood(with(24, 32, nil), 1),
	} {
		if got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
}
