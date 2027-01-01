package runtimehttp

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	goruntime "runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/board"
	"github.com/agenity-org/agenity/internal/board/boardtest"
	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/persistence/sqlite"
	"github.com/agenity-org/agenity/internal/runtime"
)

func (h *talkers) numbers(query string) (got numbers) {
	h.t.Helper()
	rec := h.ask(h.firstPage().ServeHTTP, http.MethodGet, "/api/v1/progress"+query, nil)
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != http.StatusOK {
		h.t.Fatalf("%s: %d %s", query, rec.Code, rec.Body)
	}
	return got
}

// pastLog writes a log as it was: in the order of time, and all of it learned when it happened, or at one time.
type pastLog struct {
	project string
	learned time.Time
	all     []ledger.Event
}

func (y *pastLog) add(at time.Time, n int, kind ledger.Kind, d ledger.Data) {
	learned := at
	if !y.learned.IsZero() {
		learned = y.learned
	}
	y.all = append(y.all, ledger.Event{ID: ledger.NewID(), Project: y.project, Ticket: n, Kind: kind, Data: d, By: ledger.By{Agent: "bob"}, At: at, Learned: learned, From: ledger.Own})
}

// wrote is the shop with such a history and with plans, looked at once.
func (h *talkers) wrote(log ledger.Log, y *pastLog) {
	h.t.Helper()
	slices.SortStableFunc(y.all, func(a, b ledger.Event) int { return a.At.Compare(b.At) })
	if err := log.Append(h.t.Context(), y.all...); err != nil {
		h.t.Fatal(err)
	}
	store, err := sqlite.NewStore(h.t.Context(), h.t.TempDir()+"/plans.db")
	if err != nil {
		h.t.Fatal(err)
	}
	h.t.Cleanup(func() { _ = store.Close() })
	h.person.Scribe = board.NewScribe(h.rt.StateDir(), log, h.rt.Holding)
	h.person.Scribe.Clock(time.UTC)
	h.person.Scribe.Plans = store.Plans()
}

// Each number of Home stands beside its whole, and all of them add up: what is left moved by what came in, without what was
// done. What the page switches between is in one answer.
func TestTheNumbersOfAProject(t *testing.T) {
	h, git, log := aShop(t)
	h.home(h.firstPage(), "") // the log is open, and the three tickets of the server are in it
	git.Fail(503)
	begins := time.Now().UTC().Truncate(24*time.Hour).AddDate(0, 0, -10)
	y := &pastLog{project: runtime.RepoAddress(git.Repo())}
	at := func(day int, hour float64) time.Time {
		return begins.AddDate(0, 0, day).Add(time.Duration(hour * float64(time.Hour)))
	}
	for n := 11; n <= 50; n++ {
		y.add(at(0, 9), n, ledger.TicketCreated, ledger.Data{Type: "story"})
		y.add(at(0, 9), n, ledger.TicketSized, ledger.Data{Points: 3})
	}
	for day := range 9 { // two each day, on two subscriptions
		for i := range 2 {
			n := 11 + 2*day + i
			y.add(at(day+1, 10), n, ledger.WorkStarted, ledger.Data{})
			y.add(at(day+1, 11), n, ledger.TokensUsed, ledger.Data{Activity: ledger.Build, Calls: 1, In: 900, Out: 100, Account: []string{"work", "gone"}[i]})
			y.add(at(day+1, 12), n, ledger.ProofPassed, ledger.Data{How: ledger.Closed})
		}
	}
	y.add(at(4, 8), 60, ledger.TicketCreated, ledger.Data{Type: "bug", Cause: ledger.Found})
	y.add(at(4, 8), 60, ledger.TicketSized, ledger.Data{Points: 5})
	y.add(at(5, 8), 50, ledger.TicketDropped, ledger.Data{})
	h.wrote(log, y)
	if err := h.person.Scribe.LookAtPlan(t.Context(), git.Repo(), time.Now()); err != nil {
		t.Fatal(err)
	}

	got := h.numbers("?project=shop&zone=UTC")
	if len(got.Projects) != 1 || got.Together != nil || !got.First || len(got.Since) != 3 {
		t.Fatalf("one project: %+v", got)
	}
	p := got.Projects[0]
	if p.Unit != "points" || p.Of != p.Done+p.Left || p.Line == nil || len(p.Line.Left) != numbersLine || p.Line.Left[numbersLine-1] != p.Left {
		t.Errorf("what is done and left does not add up: %+v", p)
	}
	for _, stretch := range []string{sinceVisit, sinceToday, sinceAWeek} {
		m, there := p.Moved[stretch]
		if !there || m.Left != m.Came-m.Out+m.Sized-m.Done {
			t.Errorf("%s: %+v", stretch, m)
		}
	}
	if len(p.Plans) != 1 || !p.Plans[0].At.Equal(at(1, 0)) || p.Plans[0].Of != 120 || p.NoPlan != nil {
		t.Fatalf("the first plan: %+v, or why there is none: %+v", p.Plans, p.NoPlan)
	}
	if p.Came == nil || p.Plans[0].Of+p.Came.Came-p.Came.Out+p.Came.Sized != p.Of || p.Came.Out != 3 || !slices.ContainsFunc(p.Came.Kinds, func(k ledger.Came) bool { return k.Kind == "bug" && k.Tickets == 2 }) {
		t.Errorf("since the first plan came in %+v, of %d now", p.Came, p.Of)
	}
	if p.Velocity == nil || p.End == nil || p.End.Is == "" || len(p.Scores) != 7 || p.Once == nil || p.Once.Again != 0 {
		t.Errorf("how fast, when it ends and the scores: %+v %+v %+v", p.Velocity, p.End, p.Scores)
	}
	week := 0
	for i, f := range got.Finished {
		if slices.Contains(f.In, sinceAWeek) {
			week++
		}
		if i > 0 && f.At.After(got.Finished[i-1].At) {
			t.Errorf("the last one is not first: %+v", got.Finished)
		}
	}
	if week != got.Many[sinceAWeek] || week < 12 {
		t.Errorf("finished in a week: %d of %+v", week, got.Many)
	}
	if n := len(got.Days); n < 10 || n > numbersDays || got.Days[n-1].Day != time.Now().UTC().Format(time.DateOnly) || !slices.ContainsFunc(got.Days, func(d aDay) bool {
		return d.Day == at(4, 0).Format(time.DateOnly) && d.Done == 6 && d.Came == 5 && d.Left == -1
	}) {
		t.Errorf("the days: %+v", got.Days)
	}
	if got.Price.Tokens != 18000 || got.Price.Points != 54 || got.Price.One != 333 || len(got.Took) != 1 || got.Took[0].Half != 7200 {
		t.Errorf("a point costs %+v, and it took %+v", got.Price, got.Took)
	}
	if len(got.On) != 2 || got.On[0].Tokens != 9000 || got.On[1].Tokens != 9000 || got.On[0].ID != "gone" || got.On[0].Name != "" || got.Old != got.Price.Used-18000 {
		t.Errorf("whose subscription has worked: %+v, and %d nobody knows", got.On, got.Old)
	}

	// At a moment that is over it is as it was then: the bug was not there.
	then := h.numbers("?project=shop&zone=UTC&at=" + url.QueryEscape(at(3, 18).Format(time.RFC3339)))
	was := then.Projects[0]
	if _, visit := then.Since[sinceVisit]; !then.Past || visit || was.Of != 120 || was.Done != 18 || was.Moved[sinceToday].Done != 6 || len(was.Scores) > 0 {
		t.Errorf("on the third day: %+v", then)
	}
	// Who has it already gets nothing, and hears of news.
	first := h.ask(h.firstPage().ServeHTTP, http.MethodGet, "/api/v1/progress?project=shop&at="+url.QueryEscape(at(3, 18).Format(time.RFC3339)), nil)
	if first.Header().Get("ETag") == "" {
		t.Error("the answer has no mark")
	}
	// One that is not there, and one that nobody may know of, say the same.
	gone := h.ask(h.firstPage().ServeHTTP, http.MethodGet, "/api/v1/progress?project=none", nil)
	home := h.ask(h.firstPage().ServeHTTP, http.MethodGet, "/api/v1/home?project=none", nil)
	if gone.Code != http.StatusNotFound || gone.Body.String() != home.Body.String() {
		t.Errorf("a project that is not there: %d %s", gone.Code, gone.Body)
	}
	if all := h.numbers(""); len(all.Projects) != 1 || all.Together != nil || len(all.Days) > 0 || len(all.Finished) > 0 {
		t.Errorf("all projects, and there is one: %+v", all)
	}
}

// What was done again says the same on the page of one project, in the sum of several, for its sprint and at its ticket.
func TestTheNumbersOfWorkDoneAgain(t *testing.T) {
	h, git, log := aShop(t)
	h.home(h.firstPage(), "")
	for range 10 { // up to #13
		git.Add(boardtest.Issue{Title: "Socks"})
	}
	git.Fail(503)
	now := time.Now().UTC()
	y := &pastLog{project: runtime.RepoAddress(git.Repo())}
	ago := func(hours float64) time.Time { return now.Add(-time.Duration(hours * float64(time.Hour))) }
	uses := func(hours float64, n int, what string, thousand int64) {
		y.add(ago(hours), n, ledger.TokensUsed, ledger.Data{Activity: what, Calls: 1, In: thousand * 900, Out: thousand * 100})
	}
	for n := 11; n <= 13; n++ {
		y.add(ago(30), n, ledger.TicketCreated, ledger.Data{Type: "story"})
		y.add(ago(30), n, ledger.TicketSized, ledger.Data{Points: 5})
		y.add(ago(29), n, ledger.WorkStarted, ledger.Data{})
		uses(28, n, ledger.Build, 20)
	}
	y.add(ago(27), 11, ledger.RoundRed, ledger.Data{How: "check"})
	uses(26, 11, ledger.Build, 10)
	y.add(ago(25), 11, ledger.RoundRed, ledger.Data{How: "check"})
	uses(24, 11, ledger.Build, 15)
	y.add(ago(23), 11, ledger.RoundGreen, ledger.Data{})
	uses(22, 11, ledger.Review, 15)
	y.add(ago(21.5), 11, ledger.ReviewPassed, ledger.Data{})
	for n := 11; n <= 12; n++ {
		y.add(ago(21), n, ledger.ProofPassed, ledger.Data{How: ledger.Closed})
	}
	h.wrote(log, y) // and the shop has one that was done before

	h.person.Rounds = itWaits{}
	got := h.numbers("?project=shop&zone=UTC")
	p := got.Projects[0]
	if p.Once != nil && (len(p.Once.Shut) != 1 || p.Once.Shut[0].Place != "internal/door" || p.Once.Shut[0].Anew != 9) {
		t.Errorf("where nothing new begins: %+v", p.Once.Shut)
	}
	if p.Once == nil {
		t.Fatalf("there is no number: %+v", p)
	}
	if o := p.Once; o.Again != 25000 || o.First != 60000 || o.Checks != 15000 || o.Tickets != 3 || o.Few != 5 || o.Tell != 20 || o.Stop != 35 || o.Many != 1 || len(o.List) != 1 || o.List[0].Ticket != 11 || o.List[0].Number != 11 || o.List[0].Times != 3 || o.List[0].Tokens != 25000 {
		t.Errorf("what was done again: %+v", o)
	}
	var sprints ledger.Once
	for _, s := range p.Once.Last {
		sprints = sprints.Plus(s.Once)
	}
	if sprints.All() != 100000 || sprints.Again != 25000 {
		t.Errorf("its days, as it has no sprints yet: %+v", p.Once.Last)
	}
	if i := slices.IndexFunc(p.Scores, func(s aScore) bool { return s.Axis == "once" }); i < 0 || p.Scores[i].Score == nil || *p.Scores[i].Score != 75 || p.Scores[i].Of == nil || *p.Scores[i].Of != 3 {
		t.Errorf("its score: %+v", p.Scores)
	}
	if got.Once == nil || got.Once.Again != 25000 {
		t.Errorf("the sum of it: %+v", got.Once)
	}
	said := func(of numbers) string {
		if of.Looks == nil {
			return "nothing"
		}
		text, err := json.Marshal(of.Looks)
		if err != nil {
			t.Fatal(err)
		}
		return string(text)
	}
	if is, want := said(got), `{"days":7,"by":[{"who":"tests","times":3,"found":2},{"who":"reader","times":1,"found":0,"each":15000}]}`; is != want || said(h.numbers("")) != want {
		t.Errorf("who has looked at the work, for one project and for all:\n got %s\nwant %s\n all %s", is, want, said(h.numbers("")))
	}
	if all := h.numbers(""); all.Projects[0].Once == nil || len(all.Projects[0].Once.List) > 0 || all.Once.Again != 25000 {
		t.Errorf("among all projects: %+v", all.Projects[0].Once)
	}
	git.Fail(0)
	sheet, err := h.person.Scribe.Sheet(t.Context(), git.Repo(), 11)
	if err != nil || sheet.Again == nil || sheet.Again.Times != 3 || sheet.Again.Tokens != 25000 {
		t.Errorf("its ticket: %+v, %v", sheet.Again, err)
	}
	if sheet, err = h.person.Scribe.Sheet(t.Context(), git.Repo(), 12); err != nil || sheet.Again == nil || sheet.Again.Times != 1 || sheet.Again.Cost() != 0 {
		t.Errorf("one that was done once: %+v, %v", sheet.Again, err)
	}
}

// Where more comes in than is done there is no end at this pace, and the picture of the course says none either.
func TestTheNumbersOfABacklogThatGrows(t *testing.T) {
	h, git, log := aShop(t)
	h.home(h.firstPage(), "")
	git.Fail(503) // it does not have the tickets of this log
	begins := time.Now().UTC().Truncate(24*time.Hour).AddDate(0, 0, -10)
	y := &pastLog{project: runtime.RepoAddress(git.Repo())}
	add := func(at time.Time, n int) {
		y.add(at, n, ledger.TicketCreated, ledger.Data{Type: "story"})
		y.add(at, n, ledger.TicketSized, ledger.Data{Points: 3})
	}
	for n := 11; n <= 60; n++ {
		add(begins.Add(9*time.Hour), n)
	}
	for day := range 9 { // two are done each day, and three come in
		at := begins.AddDate(0, 0, day+1).Add(12 * time.Hour)
		for i := range 2 {
			y.add(at, 11+2*day+i, ledger.ProofPassed, ledger.Data{How: ledger.Closed})
		}
		for i := range 3 {
			add(at.Add(time.Hour), 100+3*day+i)
		}
	}
	h.wrote(log, y)
	if err := h.person.Scribe.LookAtPlan(t.Context(), git.Repo(), time.Now()); err != nil {
		t.Fatal(err)
	}
	end := h.numbers("?project=shop&zone=UTC").Projects[0].End
	if end.Is != ledger.Grows || !end.Likely.IsZero() || end.Pace == nil || end.Pace.Left <= 0 {
		t.Errorf("it ends: %+v", end)
	}
	var drawn struct {
		When ledger.When `json:"when"`
	}
	if answer := call(t, h.person, http.MethodGet, "/api/v1/teams/shop/course", ""); json.Unmarshal(answer.Body.Bytes(), &drawn) != nil || drawn.When.No != ledger.Grows || !drawn.When.Likely.IsZero() {
		t.Errorf("its course says %d: %+v", answer.Code, drawn.When)
	}
}

// While nobody has sized a ticket everything is said in tickets, and there is no plan, with the reason.
func TestTheNumbersInTickets(t *testing.T) {
	h, git, log := aShop(t)
	for n := 1; n <= 2; n++ {
		git.Edit(n, func(i *boardtest.Issue) { i.Labels = []string{"type/story"} })
	}
	h.home(h.firstPage(), "")
	now := time.Now()
	y := &pastLog{project: runtime.RepoAddress(git.Repo()), learned: now}
	for n := 11; n <= 20; n++ {
		y.add(now.Add(-50*time.Minute), n, ledger.TicketCreated, ledger.Data{Type: "story"})
	}
	y.add(now.Add(-40*time.Minute), 11, ledger.WorkStarted, ledger.Data{})
	y.add(now.Add(-30*time.Minute), 11, ledger.ProofPassed, ledger.Data{How: ledger.Closed})
	h.wrote(log, y)
	p := h.numbers("?project=shop").Projects[0]
	if m := p.Moved[sinceVisit]; p.Unit != "tickets" || p.Of != p.Tickets[1] || p.Done != p.Tickets[0] || p.Of != 13 || m.Came != 10 || m.Done != 2 || p.Guessed != 0 {
		t.Errorf("nobody has sized any: %+v", p)
	}
	if p.NoPlan == nil || p.NoPlan.Is != ledger.Unsized || p.NoPlan.Sized != 0 || p.NoPlan.Tickets != 13 || len(p.Plans) != 0 {
		t.Errorf("why there is no plan: %+v", p.NoPlan)
	}
}

// Two projects beside each other, and together: what can be added up is, and a repository of two projects counts once.
func TestTheNumbersTogether(t *testing.T) {
	now := time.Date(2027, 1, 10, 12, 0, 0, 0, time.UTC)
	of := func(repo string, points int, came int) numbersOf {
		at := now.Add(-48 * time.Hour)
		p := numbersOf{Name: repo, Unit: "points", repo: repo, per: 1, Of: points, Done: 1, Left: points - 1, Tickets: [2]int{1, points}, Price: &ledger.Price{Tokens: 10, Points: 1, Used: 15, On: map[string]int64{"a": 12}},
			Moved: map[string]ledger.Moved{sinceToday: {Done: 1, Came: came, Left: came - 1, Tickets: 1, Kinds: []ledger.Came{{Kind: "bug", Points: came, Tickets: 1}}}}, Came: &ledger.Moved{Came: came}}
		p.course.Moments = []ledger.Moment{{At: at, Lines: ledger.Lines{Left: points}}, {At: now.Add(-time.Hour), Lines: ledger.Lines{Left: points - 1}}}
		return p
	}
	tickets := of("three", 9, 2)
	tickets.Unit = "tickets"
	a := numbers{Projects: []numbersOf{of("one", 10, 3), of("two", 20, 5), of("one", 10, 3), tickets, {Name: "four", Trouble: noTickets}}}
	a.sum(now)
	is := a.Together
	if is == nil || is.Of != 30 || is.Left != 28 || is.Tickets != [2]int{2, 30} || a.Without != 1 || is.Came.Came != 8 {
		t.Fatalf("together: %+v, without %d", is, a.Without)
	}
	if m := is.Moved[sinceToday]; m.Came != 8 || m.Done != 2 || m.Left != 6 || m.Tickets != 2 || len(m.Kinds) != 1 || m.Kinds[0].Points != 8 {
		t.Errorf("together today: %+v", m)
	}
	if line := is.Line.Left; line[0] != 30 || line[numbersLine-1] != 28 {
		t.Errorf("their line: %v", line)
	}
	if a.Price.Used != 45 || a.Price.Tokens != 30 {
		t.Errorf("their tokens: %+v", a.Price)
	}
	one := numbers{Projects: []numbersOf{of("one", 10, 3), of("one", 10, 3)}}
	if one.sum(now); one.Together != nil {
		t.Errorf("one repository of two projects: %+v", one.Together)
	}
}

// The numbers of a long project are looked up. What that takes is measured against counting its history once.
func TestTheNumbersOfALongProject(t *testing.T) {
	h, git, log := aShop(t)
	h.home(h.firstPage(), "")
	git.Fail(503)
	begins := time.Now().UTC().Truncate(24*time.Hour).AddDate(0, 0, -40)
	y := &pastLog{project: runtime.RepoAddress(git.Repo())}
	for n := 10; n < 510; n++ {
		at := begins.Add(time.Duration(n) * 100 * time.Minute)
		y.add(begins.Add(time.Hour+time.Duration(n)*time.Second), n, ledger.TicketCreated, ledger.Data{Type: "story"})
		y.add(begins.Add(2*time.Hour+time.Duration(n)*time.Second), n, ledger.TicketSized, ledger.Data{Points: 3})
		y.add(at.Add(2*time.Minute), n, ledger.WorkStarted, ledger.Data{})
		for i := range 96 {
			y.add(at.Add(time.Duration(3+i)*time.Minute), n, ledger.TokensUsed, ledger.Data{Activity: ledger.Build, Calls: 1, In: 1000, Out: 10, Account: "work"})
		}
		if n < 500 {
			y.add(at.Add(99*time.Minute), n, ledger.ProofPassed, ledger.Data{How: ledger.Closed})
		}
	}
	h.wrote(log, y)
	if err := h.person.Scribe.LookAtPlan(t.Context(), git.Repo(), time.Now()); err != nil {
		t.Fatal(err)
	}
	h.numbers("?project=shop")
	bytes := func(do func()) int {
		var before, after goruntime.MemStats
		goruntime.ReadMemStats(&before)
		do()
		goruntime.ReadMemStats(&after)
		return int(after.TotalAlloc - before.TotalAlloc)
	}
	whole := bytes(func() { ledger.Show(y.all, time.Now()) })
	began := time.Now()
	ledger.Show(y.all, time.Now())
	counting := time.Since(began)
	for _, query := range []string{"?project=shop", "", "?project=shop&at=" + url.QueryEscape(begins.Add(20*24*time.Hour).Format(time.RFC3339))} {
		var each []time.Duration
		var asked []int
		for range 9 {
			began := time.Now()
			asked = append(asked, bytes(func() {
				if got := h.numbers(query); got.Projects[0].Of < 1500 {
					t.Fatalf("%s: %+v", query, got.Projects[0])
				}
			}))
			each = append(each, time.Since(began))
		}
		slices.Sort(each)
		slices.Sort(asked)
		says := fmt.Sprintf("%d EVENTS, %q: %s and %d kB in the middle; to count all of them takes %s and %d kB", len(y.all), query, each[4].Round(100*time.Microsecond), asked[4]>>10, counting.Round(time.Millisecond), whole>>10)
		t.Log(says)
		if asked[4] > whole/5 {
			t.Error(says)
		}
	}
	if got := h.ask(h.firstPage().ServeHTTP, http.MethodGet, "/api/v1/progress", nil).Body.String(); len(got) > 40<<10 || strings.Contains(got, `"finished"`) {
		t.Errorf("the page of all projects gets %d kB", len(got)>>10)
	}
}

// A server that has not told its history yet is no project without work.
func TestNumbersThatWereNeverReadAreNoZeros(t *testing.T) {
	h, git, _ := aShop(t)
	git.Fail(503)
	var got numbers
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if got = h.numbers("?project=shop&zone=UTC"); len(got.Projects) == 1 && got.Projects[0].Trouble != "" {
			break
		}
	}
	if len(got.Projects) != 1 || got.Projects[0].Trouble != notReadNow || got.Projects[0].Moved != nil {
		t.Errorf("a server that does not answer: %+v", got.Projects)
	}
}

// Whoever was let into a project in which nobody works yet finds it at Home, and nobody else hears that there is one.
func TestAProjectInWhichNobodyWorksIsAtHome(t *testing.T) {
	h := theShop(t, "link")
	if _, _, err := h.rt.CreateTeam("cellar", "", ""); err != nil {
		t.Fatal(err)
	}
	h.works("the cellar is Grace's", h.rt.Rights().Begins("cellar", h.graceID))
	names := func(token string) (all []string) {
		var got numbers
		answer(t, h.person, token, "GET", "/api/v1/progress", "", 200, &got)
		for _, p := range got.Projects {
			all = append(all, p.Name)
		}
		return all
	}
	if all := names(h.grace()); !slices.Contains(all, "cellar") {
		t.Errorf("Grace has %v", all)
	}
	if all := names(h.ada()); len(all) == 0 || slices.Contains(all, "cellar") {
		t.Errorf("Ada has %v", all)
	}
	var one numbers
	answer(t, h.person, h.grace(), "GET", "/api/v1/progress?project=cellar", "", 200, &one)
	if len(one.Projects) != 1 || one.Projects[0].Trouble != noTickets {
		t.Errorf("the cellar alone: %+v", one.Projects)
	}
	var home home
	answer(t, h.person, h.grace(), "GET", "/api/v1/home?project=cellar", "", 200, &home)
	for _, of := range []string{"progress", "home"} {
		answer(t, h.person, h.ada(), "GET", "/api/v1/"+of+"?project=cellar", "", 403, nil) // she runs this Agenity: she can look into it, and Grace sees that
	}
}
