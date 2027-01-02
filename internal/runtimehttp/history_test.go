package runtimehttp

import (
	"bufio"
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/board"
	"github.com/agenity-org/agenity/internal/drive"
	"github.com/agenity-org/agenity/internal/history"
	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/limits"
	"github.com/agenity-org/agenity/internal/persistence"
	"github.com/agenity-org/agenity/internal/runtime"
)

type listOfPast struct {
	Agents []seenPast
	Next   string
	People []seenWho
}

type onePastAnswer struct {
	Agent  seenPast
	Steps  []history.Step
	Made   []history.Thing
	Called []history.Use
	Left   int
}

type seenRecord struct {
	ID, Who, Side, Does, About, Team, Agent, Kind string
	Me                                            bool
	Ticket                                        int
}

func (h *talkers) keepsHistory() *history.Book {
	h.t.Helper()
	if err := h.rt.KeepHistory(history.Book{Store: h.store.History()}); err != nil {
		h.t.Fatal(err)
	}
	return h.rt.Book()
}

func (h *twoPeople) recordsFor(token, query string) (lines []string) {
	h.t.Helper()
	h.rt.RecordsWritten()
	var got struct{ Records []seenRecord }
	answer(h.t, h.person, token, "GET", "/api/v1/records"+query, "", 200, &got)
	for _, r := range got.Records {
		who := r.Who
		if r.Me {
			who = "I (" + r.Who + ")"
		}
		lines = append(lines, who+" "+r.Does)
	}
	return lines
}

var aValue = regexp.MustCompile(`\{[^}]*\}`)

// A new route that changes something is written into the records, or somebody has said why it is not.
func TestEveryRouteThatChangesSomethingIsWrittenDown(t *testing.T) {
	bare := func(route string) string { return aValue.ReplaceAllString(route, "{}") }
	said, routes := map[string]bool{}, map[string]bool{}
	for route := range deeds {
		said[bare(route)] = true
	}
	for route, why := range notDeeds {
		if said[bare(route)] {
			t.Errorf("%q is a deed and none", route)
		}
		if said[bare(route)] = true; why == "" {
			t.Errorf("nobody says why %q is no record", route)
		}
	}
	for route := range whoMay {
		method, at, has := strings.Cut(bare(route), " ")
		if routes[bare(route)] = true; !has {
			under := slices.ContainsFunc(slices.Collect(maps.Keys(deeds)), func(d string) bool {
				_, to, _ := strings.Cut(bare(d), " ")
				return to == method || strings.HasSuffix(method, "/") && strings.HasPrefix(to, method)
			})
			if !under && !said[method] {
				t.Errorf("%q takes something in, and it is not in deeds or notDeeds (deeds.go)", route)
			}
		} else if method != http.MethodGet && !said[method+" "+at] {
			t.Errorf("%q changes something, and it is not in deeds or notDeeds (deeds.go)", route)
		}
	}
	// And the other way round: what is in the two lists is there.
	for route := range said {
		_, at, has := strings.Cut(route, " ")
		there := routes[route]
		for r := range routes {
			there = there || has && !strings.Contains(r, " ") && (r == at || strings.HasSuffix(r, "/") && r != "/" && strings.HasPrefix(at, r))
		}
		if !there {
			t.Errorf("there is no route %q", route)
		}
	}
	// No sentence takes a value that can be a secret.
	for route, d := range deeds {
		for _, v := range aValue.FindAllString(d.says, -1) {
			if !strings.Contains(route, v) && !slices.Contains([]string{"{it}", "{name}", "{new_name}", "{target}", "{usd}", "{word}", "{agent}", "{team}"}, v) {
				t.Errorf("%q says %s", route, v)
			}
		}
	}
}

// What a person changes is in the records at once, with their name for the others, and what did not work is not.
func TestWhatPeopleDoIsInTheRecords(t *testing.T) {
	h := theTwo(t, "link")
	h.keepsHistory()
	h.asked("ann", "shop", "tech-lead")
	h.asked("bob", "shop", "backend-developer")
	h.rt.StepsUntilNow(t.Context())
	same(t, "before anybody did something", h.recordsFor(h.ada(), "?who=people"))

	answer(t, h.person, h.grace(), "POST", "/api/v1/sessions/bob/rename", `{"new_name":"bert"}`, 200, nil)
	answer(t, h.person, h.ada(), "POST", "/api/v1/sessions/ann/interrupt", "", 200, nil)
	answer(t, h.person, h.ada(), "POST", "/api/v1/sessions/nobody/interrupt", "", 404, nil)
	answer(t, h.person, h.grace(), "PATCH", "/api/v1/people/me", `{"name":"Grace H."}`, 200, nil)
	answer(t, h.person, h.grace(), "POST", "/api/v1/vault", `{"provider":"openai","label":"mine","token":"do-not-write-this-down"}`, 0, nil)
	answer(t, h.person, h.ada(), "DELETE", "/api/v1/sessions/bert", "", 200, nil)
	answer(t, h.person, h.ada(), "GET", "/api/v1/sessions", "", 200, nil)

	all := h.recordsFor(h.ada(), "?who=people")
	want := []string{"I (Ada) has removed the agent bert", "Grace H. goes by the name Grace H. now", "I (Ada) has interrupted ann", "Grace H. has renamed bob to bert"}
	if got := slices.DeleteFunc(slices.Clone(all), func(l string) bool { return strings.Contains(l, "key") }); !slices.Equal(got, want) {
		t.Errorf("Ada reads\n%s\nand not\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if got := h.recordsFor(h.grace(), "?q=renamed"); !slices.Equal(got, []string{"I (Grace H.) has renamed bob to bert"}) {
		t.Errorf("Grace finds %q", got)
	}
	same(t, "what Grace did in the shop", h.recordsFor(h.ada(), "?team=shop&who="+url.QueryEscape(history.ByPerson(h.graceID))), "Grace H. has renamed bob to bert")
	answer(t, h.person, h.grace(), "GET", "/api/v1/records?team=nothing", "", 404, nil)
	same(t, "a kind", h.recordsFor(h.ada(), "?kind="+history.OfPeople), "Grace H. goes by the name Grace H. now")
	var first struct {
		Records []seenRecord
		Next    string
		People  []seenWho
	}
	answer(t, h.person, h.ada(), "GET", "/api/v1/records?who=people&limit=1", "", 200, &first)
	if len(first.Records) != 1 || first.Next == "" || first.Records[0].Team != "shop" || first.Records[0].Agent == "" || len(first.People) != 2 || first.People[0].ID == "" {
		t.Errorf("the first page is %+v", first)
	}
	answer(t, h.person, h.ada(), "GET", "/api/v1/records?before=nowhere", "", 400, nil)
	answer(t, h.person, h.ada(), "GET", "/api/v1/records?since=yesterday", "", 400, nil)

	// Of an answer it says what was asked for and who asked, and never the words: these are for one person. No request says its own.
	limitIs(t, h.rt, limits.AgentsAsk, 1)
	asks := h.agent("ann", "question", "Which bank shall the starfish use?", "why=It is your money.")
	needs := h.agent("ann", "approval", "Sell the starfish", "why=It is yours.", "facts=It reaches: everybody")
	answer(t, h.person, h.ada(), "POST", "/api/v1/for-you/"+asks+"/answer", `{"text":"The one of my aunt.","it":"a pelican"}`, 0, nil)
	answer(t, h.person, h.ada(), "POST", "/api/v1/inbox/"+needs+"/answer", `{"text":"Yes, do."}`, 201, nil)
	same(t, "what was answered", h.recordsFor(h.grace(), "?kind="+history.OfAnswers), "Ada has answered ann, who needed an approval", "Ada has answered a question of ann")

	// The table has the same, and that somebody took it out is a record too.
	rec := answer(t, h.person, h.grace(), "GET", "/api/v1/records/export?who=people&kind="+history.OfAgents, "", 200, nil)
	all = h.recordsFor(h.grace(), "?who=people&kind="+history.OfAgents+"&limit=200")
	rows, err := csv.NewReader(rec.Body).ReadAll()
	if err != nil || len(rows) != len(all)+1 || !strings.HasPrefix(rec.Header().Get("Content-Disposition"), "attachment") {
		t.Errorf("the table has %d rows for %d records, %v", len(rows), len(all), err)
	}
	if got := h.recordsFor(h.ada(), "?kind="+history.OfRaw); !slices.Equal(got, []string{"Grace H. has taken out the records"}) {
		t.Errorf("of the table there is %q", got)
	}
	if everything, _ := json.Marshal([]any{h.recordsFor(h.ada(), "?limit=200"), rows}); strings.Contains(string(everything), "do-not-write") {
		t.Error("a secret is in the records")
	}
}

// talks lets a program with which Agenity talks say something, as the driver writes it down.
func (h *talkers) talks(agent, conversation string, rows ...persistence.ConversationEvent) {
	h.t.Helper()
	log := h.store.Conversations()
	_ = log.Begin(h.t.Context(), persistence.Conversation{ID: conversation, Agent: agent, Program: "coder"})
	for i := range rows {
		rows[i].ID, rows[i].At = fmt.Sprintf("%s-%d-%d", conversation, time.Now().UnixNano(), i), time.Now()
	}
	if _, err := log.Append(h.t.Context(), conversation, []byte("{}"), rows); err != nil {
		h.t.Fatal(err)
	}
}

// followsAll lets the agents be followed until the end of the test, as in cmd/run.go.
func (h *talkers) followsAll() {
	ctx, stop := context.WithCancel(h.t.Context())
	done := make(chan struct{})
	go func() { defer close(done); h.rt.FollowSteps(ctx) }()
	h.t.Cleanup(func() { stop(); <-done })
}

// An agent has the same page while it works and after its end, and whoever looks sees each step as it comes.
func TestAnAgentIsSeenAtWorkAndAfterItsEnd(t *testing.T) {
	h := theTwo(t, "link")
	h.rt.TalkOverACP(runtime.Spoken{Log: h.store.Conversations()})
	h.keepsHistory()
	h.asked("ann", "shop", "tech-lead")
	answer(t, h.person, h.ada(), "POST", "/api/v1/sessions", `{"name":"bob","agent":"sovereign-shell","team":"shop","cwd":"`+filepath.Join(h.repos, "a")+`"}`, 201, nil)
	h.container()
	_, info := h.rt.Get("bob")
	bob := info.AgentID
	h.talks(bob, "c1", persistence.ConversationEvent{Kind: drive.SaidAll, Turn: "t", About: "m", Text: "I look at the cakes first."})
	h.followsAll()

	srv := httptest.NewServer(h.person.Handler())
	t.Cleanup(srv.Close)
	looks := func(query string) (next func(event string) map[string]any) {
		t.Helper()
		ctx, stop := context.WithTimeout(t.Context(), 20*time.Second)
		req, _ := http.NewRequestWithContext(ctx, "GET", srv.URL+"/api/v1/steps/stream"+query, nil)
		req.Header.Set("Authorization", "Bearer "+h.grace())
		req.Header.Set("X-Agenity-Page", "1")
		resp, err := http.DefaultClient.Do(req)
		if err != nil || resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "text/event-stream" {
			t.Fatalf("the stream: %v %v", resp, err)
		}
		t.Cleanup(func() { stop(); _ = resp.Body.Close() })
		lines, event := bufio.NewScanner(resp.Body), ""
		return func(want string) map[string]any {
			t.Helper()
			for lines.Scan() {
				if e, is := strings.CutPrefix(lines.Text(), "event: "); is {
					event = e
				} else if text, is := strings.CutPrefix(lines.Text(), "data: "); is && event == want {
					got := map[string]any{}
					if err := json.Unmarshal([]byte(text), &got); err != nil {
						t.Fatal(err)
					}
					if query == "" && got["id"] != bob {
						continue
					}
					return got
				}
			}
			t.Fatalf("the stream has ended before %s", want)
			return nil
		}
	}
	all, one := looks(""), looks("?agent="+url.QueryEscape(bob))
	has := func(got map[string]any, want string) bool {
		b, _ := json.Marshal(got["steps"])
		return strings.Contains(string(b), want)
	}
	const first = "I look at the cakes first."
	got := all("steps")
	for !has(got, first) { // nobody has read its record yet when the first tile comes
		got = all("steps")
	}
	if got["name"] != "bob" || got["team"] != "shop" || got["by"] != "Ada" || got["program_name"] != "Raw Shell" {
		t.Errorf("a tile has %v", got)
	}
	for !has(one("steps"), first) {
	}
	h.talks(bob, "c1", persistence.ConversationEvent{Kind: drive.SaidAll, Turn: "t2", About: "m2", Text: "They are green now."})
	if got := one("steps"); !has(got, "They are green now.") || has(got, "cakes") {
		t.Errorf("whoever looks at bob gets %v, and that he has seen before", got["steps"])
	}
	for got := all("steps"); !has(got, "They are green now."); got = all("steps") {
	}

	var now onePastAnswer
	answer(t, h.person, h.grace(), "GET", "/api/v1/history/"+bob, "", 200, &now)
	if now.Agent.Ended != nil || now.Agent.Name != "bob" || len(now.Steps) < 2 || !now.Agent.Raw || now.Agent.Silent || now.Agent.By != "Ada" {
		t.Errorf("at work bob is %+v", now)
	}
	answer(t, h.person, h.ada(), "DELETE", "/api/v1/sessions/bob", "", 200, nil)
	if got := one("gone"); got["id"] != bob {
		t.Errorf("gone is %v", got)
	}
	all("gone")
	var past onePastAnswer
	answer(t, h.person, h.grace(), "GET", "/api/v1/history/"+bob, "", 200, &past)
	if past.Agent.Ended == nil || past.Agent.How != history.Removed || fmt.Sprint(past.Steps) != fmt.Sprint(now.Steps) {
		t.Errorf("after its end bob is %+v\nand was %+v", past, now)
	}

	var list listOfPast
	find := func(query string) (names []string) {
		t.Helper()
		list = listOfPast{}
		answer(t, h.person, h.grace(), "GET", "/api/v1/history"+query, "", 200, &list)
		for _, a := range list.Agents {
			names = append(names, a.Name)
		}
		return names
	}
	same(t, "all that are over", find(""), "bob")
	same(t, "by words", find("?q="+url.QueryEscape("cakes FIRST")), "bob")
	same(t, "by other words", find("?q=pies"))
	same(t, "of the project", find("?team=shop&kind=agent"), "bob")
	answer(t, h.person, h.grace(), "GET", "/api/v1/history?team=bank", "", 404, nil)
	same(t, "of Grace", find("?person="+h.graceID))
	same(t, "since tomorrow", find("?since="+url.QueryEscape(time.Now().Add(24*time.Hour).Format(time.RFC3339))))

	// The whole record goes out, and Ada reads that Grace has taken it.
	rec := answer(t, h.person, h.grace(), "GET", "/api/v1/history/"+bob+"/raw", "", 200, nil)
	if n := strings.Count(rec.Body.String(), "\n"); n != 2 || !strings.Contains(rec.Body.String(), "They are green now.") || rec.Header().Get("X-Content-Type-Options") != "nosniff" || !strings.Contains(rec.Header().Get("Content-Disposition"), `"bob.jsonl"`) {
		t.Errorf("the record has %d lines and %v: %s", n, rec.Header(), rec.Body)
	}
	same(t, "who took it out", h.recordsFor(h.ada(), "?kind="+history.OfRaw), "Grace has taken out the whole record of bob")
	same(t, "who removed bob", h.recordsFor(h.grace(), "?who=people&q=removed"), "Ada has removed the agent bob")
}

// What was said to somebody alone goes to nobody else, neither in a list nor with the whole record.
func TestWhatIsPrivateIsNotInTheHistory(t *testing.T) {
	h := theTwo(t, "link")
	book := h.keepsHistory()
	h.asked("ann", "shop", "tech-lead") // both of them are in the shop
	keep := func(id, team, of string) {
		t.Helper()
		talk := &history.Talk{Steps: []history.Step{{N: 1, At: time.Now(), Kind: history.Told, Of: of, Title: "x"}}, Last: 1}
		if err := book.Keep(t.Context(), history.Past{ID: id, Kind: history.Works, Name: id, Team: team, Began: time.Now().Add(-time.Hour), Ended: time.Now(), Raw: history.Raw{Path: "/nowhere/at/all"}}, talk, nil); err != nil {
			t.Fatal(err)
		}
	}
	keep("told", "shop", history.Hidden)
	keep("old", "shop", "")
	var why struct{ Error string }
	answer(t, h.person, h.grace(), "GET", "/api/v1/history/told", "", 200, nil)
	if answer(t, h.person, h.grace(), "GET", "/api/v1/history/told/raw", "", 403, &why); !strings.Contains(why.Error, "for themselves alone") {
		t.Errorf("it says %q", why.Error)
	}
	if answer(t, h.person, h.grace(), "GET", "/api/v1/history/old/raw", "", 404, &why); strings.Contains(why.Error, "nowhere") || why.Error == "" {
		t.Errorf("of a record that is gone it says %q", why.Error)
	}
	h.rt.RecordsWritten()
	same(t, "nobody took anything out", h.recordsFor(h.ada(), "?kind="+history.OfRaw))
	// One that there is not and one that is not theirs have the same answer.
	keep("with-grace", runtime.Itself+"/"+h.graceID, "")
	no := answer(t, h.person, h.ada(), "GET", "/api/v1/history/with-grace", "", 404, nil).Body.String()
	if never := answer(t, h.person, h.ada(), "GET", "/api/v1/history/never", "", 404, nil).Body.String(); no != never {
		t.Errorf("%s and %s", no, never)
	}
	answer(t, h.person, h.grace(), "GET", "/api/v1/history/with-grace", "", 200, nil)
	var list listOfPast
	if answer(t, h.person, h.ada(), "GET", "/api/v1/history", "", 200, &list); len(list.Agents) != 2 {
		t.Errorf("Ada's list has %+v", list.Agents)
	}
}

// idOf is an agent in the history.
func (h *talkers) idOf(name string) string {
	h.t.Helper()
	_, info := h.rt.Get(name)
	if info == nil {
		h.t.Fatalf("there is no agent %s", name)
	}
	return info.AgentID
}

// The past is read by whoever reads along in the project, by nobody else, and after somebody was let in all of it (docs/adr/0062).
func TestThePastOfTheProjectsOfSomebody(t *testing.T) {
	h := ownProjects(t, "link")
	book := h.keepsHistory()
	h.starts("", "shop", "abe", map[string]any{"roles": []string{"backend-developer"}})
	h.rt.StepsUntilNow(t.Context())
	abe, cat := h.idOf("abe"), h.idOf("cat")
	answer(t, h.person, h.ada(), "DELETE", "/api/v1/sessions/abe", "", 200, nil)
	answer(t, h.person, h.ada(), "PATCH", "/api/v1/people/me", `{"name":"Ada L."}`, 200, nil)
	answer(t, h.person, h.grace(), "PATCH", "/api/v1/people/me", `{"name":"Grace H."}`, 200, nil)
	h.rt.StepsUntilNow(t.Context())
	keep := func(id string, is history.Past) {
		t.Helper()
		is.ID, is.Kind, is.Name, is.Began, is.Ended, is.Raw = id, history.Works, id, time.Now().Add(-time.Hour), time.Now().Add(-time.Minute), history.Raw{Path: "/nowhere"}
		if err := book.Keep(t.Context(), is, &history.Talk{Steps: []history.Step{{N: 1, At: time.Now(), Kind: history.Said, Title: id}}, Last: 1}, nil); err != nil {
			t.Fatal(err)
		}
	}
	keep("in-both", history.Past{Team: "shop", Also: []string{"bakery"}})
	keep("moved-on", history.Past{Team: "bakery", How: history.Moved, Next: abe})
	keep("alone-of-grace", history.Past{Person: h.graceID})
	keep("alone-of-ada", history.Past{}) // the first person, who sees what is in no project
	names := func(token, query string) string {
		t.Helper()
		var list listOfPast
		answer(t, h.person, token, "GET", "/api/v1/history"+query, "", 200, &list)
		all := []string{}
		for _, a := range list.Agents {
			all = append(all, a.Name)
		}
		slices.Sort(all)
		return strings.Join(all, " ")
	}
	never := answer(t, h.person, h.grace(), "GET", "/api/v1/history/never", "", 404, nil).Body.String()
	isNot := func(token, address string) {
		t.Helper()
		if got := answer(t, h.person, token, "GET", address, "", 404, nil).Body.String(); strings.HasPrefix(address, "/api/v1/history/") && got != never {
			t.Errorf("%s says %s, and %s of what never was", address, got, never)
		}
	}

	if got := names(h.ada(), ""); got != "abe alone-of-ada alone-of-grace" {
		t.Errorf("Ada, who is in the shop alone, reads of %q", got)
	}
	if got := names(h.grace(), ""); got != "alone-of-grace moved-on" {
		t.Errorf("Grace, who is in the bakery alone, reads of %q", got)
	}
	for _, address := range []string{"/api/v1/history/" + abe, "/api/v1/history/" + abe + "/raw", "/api/v1/history/in-both", "/api/v1/history/alone-of-ada", "/api/v1/history?team=shop", "/api/v1/records?team=shop", "/api/v1/records/export?team=shop", "/api/v1/steps/stream?team=shop"} {
		isNot(h.grace(), address)
	}
	for _, address := range []string{"/api/v1/history/" + cat, "/api/v1/history/in-both", "/api/v1/history/moved-on"} {
		isNot(h.ada(), address)
	}
	same(t, "what Grace reads of what happened", h.recordsFor(h.grace(), "?who=people"), "I (Grace H.) goes by the name Grace H. now")
	same(t, "what Ada reads of what happened", h.recordsFor(h.ada(), "?who=people"), "Grace H. goes by the name Grace H. now", "I (Ada L.) goes by the name Ada L. now", "I (Ada L.) has removed the agent abe")
	answer(t, h.person, h.grace(), "GET", "/api/v1/records/storage", "", 403, nil)
	answer(t, h.person, h.ada(), "GET", "/api/v1/records/storage", "", 200, nil)
	var one onePastAnswer
	answer(t, h.person, h.grace(), "GET", "/api/v1/history/moved-on", "", 200, &one)
	if one.Agent.Next != "" || one.Agent.How != history.Moved {
		t.Errorf("it leads to what Grace does not find: %+v", one.Agent)
	}
	var why struct{ Error string }
	if answer(t, h.person, h.grace(), "GET", "/api/v1/history/moved-on/raw", "", 403, &why); !strings.Contains(why.Error, "more than one project") {
		t.Errorf("its whole record: %q", why.Error)
	}

	h.asksToLet(h.ada(), "shop", map[string]string{"who": h.graceID, "may": "looks"}, 200)
	if got := names(h.grace(), ""); got != "abe alone-of-grace in-both moved-on" {
		t.Errorf("Grace, who is in both now, reads of %q", got)
	}
	answer(t, h.person, h.grace(), "GET", "/api/v1/history/"+abe, "", 200, nil)
	same(t, "what Grace reads of the shop", h.recordsFor(h.grace(), "?team=shop&who=people"), "Ada L. has decided: Grace H. looks and comments in the project shop", "Ada L. has removed the agent abe")
	answer(t, h.person, h.grace(), "POST", "/api/v1/sessions/ann/interrupt", "", 403, nil) // that is an order
	answer(t, h.person, h.ada(), "DELETE", "/api/v1/teams/shop/people?who="+h.graceID, "", 200, nil)
	isNot(h.grace(), "/api/v1/history/"+abe)
	same(t, "who took her out", h.recordsFor(h.ada(), "?team=shop&who=people&limit=1"), "I (Ada L.) has taken Grace H. out of the project shop")
}

// A phone reads of the past what its person reads on the page, and nothing of a project that they are not in (docs/adr/0089).
func TestThePastOnAPhone(t *testing.T) {
	h := ownProjects(t, "link")
	h.keepsHistory()
	h.rt.StepsUntilNow(t.Context())
	ann, cat := h.idOf("ann"), h.idOf("cat")
	phone := h.onPhone
	for _, whose := range []struct{ person, team, own, other string }{{"", "shop", ann, cat}, {h.graceID, "bakery", cat, ann}} {
		if got := phone(whose.person, "/history/"+whose.own, 200); !strings.Contains(got, `"id":"`+whose.own+`"`) || !strings.Contains(got, `"steps":`) {
			t.Errorf("their own one: %.200s", got)
		}
		if never := phone(whose.person, "/history/never", 404); phone(whose.person, "/history/"+whose.other, 404) != never {
			t.Error("one of somebody else is told apart from what never was")
		}
		if chats := phone(whose.person, "/chats", 200); !strings.Contains(chats, `"id":"`+whose.own+`"`) || strings.Contains(chats, whose.other) {
			t.Errorf("the chats lead to %.300s", chats)
		}
		phone(whose.person, "/history?team="+whose.team, 200)
	}
	if got := phone(h.graceID, "/history", 200); strings.Contains(got, `"team":"shop"`) {
		t.Errorf("Grace reads of the shop: %.300s", got)
	}
	phone(h.graceID, "/history?team=shop", 404)
	phone("", "/history/"+ann+"/raw", 404)
}

// What an agent did that has read a document which not everybody may open is read by those alone who may open it: while it works,
// after its end, as a file and by a search (docs/adr/0029, 6d).
func TestThePastOfOneThatHasReadALetter(t *testing.T) {
	h := herLetters(t)
	h.rt.TalkOverACP(runtime.Spoken{Log: h.store.Conversations()})
	h.keepsHistory()
	const why = "This agent has read documents that not everybody here may open. Only Grace reads it."
	gina, gus := h.idOf("gina"), h.idOf("gus")
	n := 0
	says := func(agent, text string) {
		t.Helper()
		n++
		h.talks(agent, "c-"+agent, persistence.ConversationEvent{Kind: drive.SaidAll, Turn: fmt.Sprint("t", n), About: fmt.Sprint("m", n), Text: text})
		h.rt.StepsUntilNow(t.Context())
	}
	h.opens("gina")
	says(gina, "The tuberose costs "+inTheLetter+", more than roses.")
	says(gus, "The roses are red.")
	h.uses("gina", "record_event", map[string]any{"kind": "agent_paused", "body": "It is " + inTheLetter}, "")
	h.adaComes()

	looks := func(token string) string { // for a moment, in which gina says something more
		t.Helper()
		ctx, stop := context.WithTimeout(t.Context(), time.Second)
		defer stop()
		req := httptest.NewRequest("GET", "/api/v1/steps/stream?team=letters", nil).WithContext(ctx)
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("X-Agenity-Page", "1")
		w, done := httptest.NewRecorder(), make(chan struct{})
		go func() { defer close(done); h.person.Handler().ServeHTTP(w, req) }()
		time.Sleep(200 * time.Millisecond)
		says(gina, "Still "+inTheLetter+".")
		<-done
		return w.Body.String()
	}
	if got := looks(h.ada()); strings.Contains(got, inTheLetter) || strings.Count(got, why) != 1 || !strings.Contains(got, "The roses are red.") {
		t.Errorf("Ada, who looks, gets %s", got)
	}
	if got := looks(h.grace()); strings.Count(got, inTheLetter) < 2 || strings.Contains(got, why) {
		t.Errorf("Grace, who looks, gets %s", got)
	}

	reads := func(when string) {
		t.Helper()
		var one onePastAnswer
		got := answer(t, h.person, h.ada(), "GET", "/api/v1/history/"+gina, "", 200, &one).Body.String()
		if one.Agent.Theirs != why || one.Agent.Name != "gina" || one.Agent.Raw || one.Agent.Steps != 0 || len(one.Steps) != 0 || strings.Contains(got, inTheLetter) {
			t.Errorf("%s Ada reads %s", when, got)
		}
		var no struct{ Error string }
		if answer(t, h.person, h.ada(), "GET", "/api/v1/history/"+gina+"/raw", "", 403, &no); no.Error != why {
			t.Errorf("%s Ada takes nothing out: %q", when, no.Error)
		}
		one = onePastAnswer{}
		if got := answer(t, h.person, h.grace(), "GET", "/api/v1/history/"+gina, "", 200, &one).Body.String(); one.Agent.Theirs != "" || !strings.Contains(got, inTheLetter) {
			t.Errorf("%s Grace reads %s", when, got)
		}
		answer(t, h.person, h.grace(), "GET", "/api/v1/history/"+gina+"/raw", "", 200, nil)
		one = onePastAnswer{}
		if answer(t, h.person, h.ada(), "GET", "/api/v1/history/"+gus, "", 200, &one); one.Agent.Theirs != "" || len(one.Steps) == 0 {
			t.Errorf("%s of gus Ada reads %+v", when, one)
		}
	}
	reads("at work")
	for _, name := range []string{"gina", "gus"} {
		answer(t, h.person, h.grace(), "DELETE", "/api/v1/sessions/"+name, "", 200, nil)
		h.rt.StepsUntilNow(t.Context())
	}
	reads("after its end")

	find := func(token, query string) (names string, goesOn bool) {
		t.Helper()
		var list listOfPast
		got := answer(t, h.person, token, "GET", "/api/v1/history"+query, "", 200, &list).Body.String()
		for _, a := range list.Agents {
			names += a.Name + " "
		}
		if token == h.ada() && strings.Contains(got, inTheLetter) {
			t.Errorf("Ada finds %s", got)
		}
		return names, list.Next != ""
	}
	for _, c := range []struct {
		query, ada, grace string
		more              bool // Grace hears that there is another one
	}{{"", "gus gina ", "gus gina ", false}, {"?q=gina", "gina ", "gina ", false}, {"?q=" + url.QueryEscape(inTheLetter), "", "gina ", false}, {"?q=roses", "gus ", "gus gina ", false}, {"?q=roses&limit=1", "gus ", "gus ", true}} {
		if got, more := find(h.ada(), c.query); got != c.ada || more {
			t.Errorf("%q: Ada finds %q, and more: %v", c.query, got, more)
		}
		if got, more := find(h.grace(), c.query); got != c.grace || more != c.more {
			t.Errorf("%q: Grace finds %q, and more: %v", c.query, got, more)
		}
	}
	for _, who := range []string{h.ada(), h.grace()} {
		if got := strings.Join(h.recordsFor(who, ""), "\n"); strings.Contains(got, inTheLetter) || !strings.Contains(got, "removed the agent gina") {
			t.Errorf("the records have %s", got)
		}
	}
}

func TestNoHistoryIsKept(t *testing.T) {
	h := theTwo(t, "link")
	for _, at := range []string{"/api/v1/history", "/api/v1/history/x", "/api/v1/history/x/raw", "/api/v1/steps/stream", "/api/v1/records", "/api/v1/records/export"} {
		var no struct{ Error string }
		if answer(t, h.person, h.ada(), "GET", at, "", 503, &no); no.Error != notKept {
			t.Errorf("%s says %q", at, no.Error)
		}
	}
	answer(t, h.person, h.ada(), "POST", "/api/v1/people/links", `{}`, 201, nil) // all else works
}

// A year of a busy project: 1,000 agents that are gone, each with 300 steps, and a log with 50,000 events.
func TestAThousandAgentsThatAreGone(t *testing.T) {
	if testing.Short() {
		t.Skip("it writes a large file")
	}
	agents, events := 1000, 50_000
	if watched { // what it says is then no time of Agenity's, and writing all of it would take the package a quarter of an hour
		agents, events = agents/10, events/10
	}
	h, git, _ := aShop(t)
	onAPC(t, h.person)
	book := h.keepsHistory()
	log := ledger.Open(h.store.Ledger())
	h.person.Scribe = board.NewScribe(h.rt.StateDir(), log, h.rt.Holding)
	repo, ctx, begin := git.Repo(), t.Context(), time.Now().Add(-365*24*time.Hour)
	before := sizeOf(t, h.path)
	for i := range agents {
		talk := &history.Talk{}
		at := begin.Add(time.Duration(i) * 8 * time.Hour)
		talk.WasTold(at, fmt.Sprintf("Take ticket %d and see that the page of cakes shows all of them, also those without a picture.", i))
		for n := range 300 {
			talk.Did(at.Add(time.Duration(n)*20*time.Second), fmt.Sprintf("Read web/src/components/cakes/Card%d.svelte and what it takes from its shop", n%40))
		}
		talk.HasSaid(at.Add(3*time.Hour), fmt.Sprintf("The cakes of ticket %d are shown.", i))
		is := history.Past{ID: fmt.Sprintf("agent-%04d", i), Project: runtime.RepoAddress(repo), Kind: history.Works, Name: fmt.Sprintf("dev-%d", i), Team: "shop", Program: "claude-code", ProgramName: "Claude Code",
			Began: at, Ended: at.Add(3 * time.Hour), How: history.Removed, Tokens: 2_000_000, Tickets: []int{1 + i%3}}
		is.Steps, is.Made, is.Called = talk.Counts()
		is.First, is.Says = talk.First, talk.Says
		if err := book.Keep(ctx, is, talk, map[string]any{"at": i}); err != nil {
			t.Fatal(err)
		}
	}
	t.Logf("MEASURED %d agents with 302 steps each take %d KB, %d bytes each", agents, (sizeOf(t, h.path)-before)>>10, (sizeOf(t, h.path)-before)/int64(agents))
	kinds := []ledger.Kind{ledger.WorkStarted, ledger.WorkSubmitted, ledger.RoundGreen, ledger.WorkBuilt, ledger.ProofPassed}
	for i := 0; i < events; i += 1000 {
		some := make([]ledger.Event, 1000)
		for n := range some {
			some[n] = ledger.Event{ID: fmt.Sprintf("k%d", i+n), From: ledger.Own, Learned: begin, Project: runtime.RepoAddress(repo), At: begin.Add(time.Duration(i+n) * 10 * time.Minute), Kind: kinds[n%len(kinds)], Ticket: 1 + n%500, By: ledger.By{Agent: fmt.Sprintf("dev-%d", n%1000)}}
		}
		if err := log.Append(ctx, some...); err != nil {
			t.Fatal(err)
		}
	}
	if got := answer(t, h.person, firstToken, "GET", "/api/v1/records/storage", "", 200, nil).Body.String(); !strings.Contains(got, fmt.Sprintf(`"agents":%d,`, agents)) || strings.Contains(got, `"steps_bytes":0`) {
		t.Errorf("where it lies: %s", got)
	}
	for _, at := range []string{"/api/v1/history", "/api/v1/history?q=ticket+777", "/api/v1/history?q=pies", "/api/v1/history?team=shop&until=" + url.QueryEscape(begin.Add(1000*time.Hour).UTC().Format(time.RFC3339)), fmt.Sprintf("/api/v1/history/agent-%04d", agents/2),
		"/api/v1/records", "/api/v1/records?q=dev-77", "/api/v1/records?q=nothing-of-it", "/api/v1/records?who=agents&team=shop&q=menu", "/api/v1/records?who=people", "/api/v1/records/storage"} {
		times := []time.Duration{}
		size := 0
		for range 5 {
			since := time.Now()
			size = answer(t, h.person, firstToken, "GET", at, "", 200, nil).Body.Len()
			times = append(times, time.Since(since))
		}
		slices.Sort(times)
		t.Logf("MEASURED %-60s %5d ms, %d bytes", at, times[2].Milliseconds(), size)
		if times[2] > 300*time.Millisecond && !watched {
			t.Errorf("%s takes %s", at, times[2])
		}
	}
}

func sizeOf(t *testing.T, path string) (size int64) {
	t.Helper()
	files, _ := filepath.Glob(path + "*")
	for _, f := range files {
		if is, err := os.Stat(f); err == nil {
			size += is.Size()
		}
	}
	return size
}
