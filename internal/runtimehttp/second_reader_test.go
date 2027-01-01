package runtimehttp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/board/boardtest"
	checks "github.com/agenity-org/agenity/internal/delivery"
	"github.com/agenity-org/agenity/internal/history"
	"github.com/agenity-org/agenity/internal/rights"
	"github.com/agenity-org/agenity/internal/rules"
)

// readingRounds are rounds in which something is read a second time.
type readingRounds struct {
	someRounds
	shown []checks.Round
	now   map[int]checks.Reading
	words map[int]checks.Need
	did   []string
	no    error
}

func (r *readingRounds) Show(string) checks.Shown { return checks.Shown{Rounds: r.shown} }

func (r *readingRounds) SecondReads(string) (map[int]checks.Reading, map[int]checks.Need) {
	return r.now, r.words
}

func (r *readingRounds) NeedsReader(_ context.Context, repo string, ticket int, by string, need *bool) error {
	is := "as the rules say"
	if need != nil {
		is = fmt.Sprint(*need)
	}
	r.did = append(r.did, fmt.Sprintf("%s: %s #%d %s", by, repo[strings.LastIndex(repo, "/")+1:], ticket, is))
	return r.no
}

func (r *readingRounds) HasRead(_ context.Context, _ string, ticket int, branch string, who checks.Reader, commit string, passed bool, points []checks.Point) (string, error) {
	r.did = append(r.did, fmt.Sprintf("%s %v #%d %s %s %v %v", who.Name, who.Person, ticket, branch, commit, passed, points))
	return "It is noted.", r.no
}

// At each card stands how far its second reader is, and at one that needs none that it needs none.
func TestTheSecondReaderAtEachCard(t *testing.T) {
	s, h := aBoard(t, "github")
	for n, label := range []string{"Security", "area/web", "area/web", "access", "area/web", "area/web", "area/web", "area/web", "area/web"} {
		h.Add(boardtest.Issue{Title: fmt.Sprint("Part ", n+1), Labels: []string{"status/in-progress", label}})
	}
	if rec := saveAccount(t, s, "github", h.URL, leak); rec.Code >= 300 {
		t.Fatal(rec.Body)
	}
	if err := s.Scribe.Read(t.Context(), h.Repo()); err != nil {
		t.Fatal(err)
	}
	at := time.Now()
	is := func(state string) checks.Reading {
		return checks.Reading{Branch: "b", Commit: "c1", Agent: "ben", Why: "it changes auth/login.go", State: state, At: at}
	}
	person := is(checks.ReadWaits)
	person.Person = true
	r := &readingRounds{words: map[int]checks.Need{3: {Yes: true, By: "Ada", At: at}, 4: {By: "Ada", At: at}},
		now:   map[int]checks.Reading{5: is(checks.ReadWaits), 6: is(checks.ReadsNow), 7: is(checks.ReadPassed), 8: is(checks.ReadReturned), 9: person},
		shown: []checks.Round{{ID: "r1", State: checks.Green, Branch: "b", Commit: "c1", Tickets: []int{6}}}}
	s.Rounds = r
	goes := func() (all []string) {
		t.Helper()
		table, _ := tableOf(t, s, h)
		if !slices.Contains(table.Steps, "read") {
			t.Fatalf("the step is not there: %v", table.Steps)
		}
		for _, c := range slices.Backward(table.Cards) {
			all = append(all, fmt.Sprint(c.Number, " ", c.Now["read"]))
		}
		return all
	}
	if got, want := strings.Join(goes(), ", "), "1 , 2 spared, 3 , 4 spared, 5 waits, 6 runs, 7 passed, 8 failed, 9 asks"; got != want {
		t.Errorf("%s\nand not\n%s", got, want)
	}
	// What was said about a commit does not stand there for the next one.
	r.shown = []checks.Round{{ID: "r2", State: checks.Runs, Branch: "b", Commit: "c2", Tickets: []int{7}}, {ID: "r3", State: checks.Runs, Branch: "b", Commit: "c2", Tickets: []int{8}}}
	if got := goes(); got[6] != "7 waits" || got[7] != "8 waits" {
		t.Errorf("after a new push: %v", got)
	}

	for n, want := range map[int]string{
		1: `{"why":"it has the label “security”"}`,
		2: `{}`,
		3: `{"word":{"yes":true,"by":"Ada","at":"` + at.Format(time.RFC3339Nano) + `"},"why":"Ada wants it"}`,
		4: `{"word":{"yes":false,"by":"Ada","at":"` + at.Format(time.RFC3339Nano) + `"}}`,
		8: `{"now":{"branch":"b","commit":"c1","agent":"ben","why":"it changes auth/login.go","state":"returned","at":"` + at.Format(time.RFC3339Nano) + `"},"why":"it changes auth/login.go"}`,
	} {
		got, _ := json.Marshal(s.wayNow(t.Context(), h.Repo()).reads.of(n))
		if string(got) != want {
			t.Errorf("ticket %d says %s, and not %s", n, got, want)
		}
	}
	s.Rounds = nil
	if got := s.wayNow(t.Context(), h.Repo()).reads.of(1); got != nil {
		t.Errorf("without checks it says %+v", got)
	}
}

// A person who may order work says at the ticket whether it is read a second time, and what came out of it. Nobody else does.
func TestWhatAPersonSaysOfAReading(t *testing.T) {
	h := theTwo(t, "link")
	h.keepsHistory()
	git, _ := h.sells()
	h.itsOwn("ann")
	h.rt.StepsUntilNow(t.Context())
	h.lets("shop", h.graceID, rights.Looks)
	r := &readingRounds{}
	h.person.Rounds = r
	need := func(token, says string, code int) {
		t.Helper()
		answer(t, h.person, token, "POST", needsAt, `{"repo":"`+git.Repo()+`.git","number":4`+says+`}`, code, nil)
	}
	read := func(token, says string, code int) {
		t.Helper()
		answer(t, h.person, token, "POST", hasReadAt, `{"repo":"`+git.Repo()+`","number":4,"branch":"work","commit":"c1",`+says+`}`, code, nil)
	}
	for _, one := range []struct {
		token string
		code  int
	}{{h.own["ann"], 401}, {h.grace(), 403}} {
		need(one.token, `,"need":true`, one.code)
		read(one.token, `"passed":true`, one.code)
	}
	if len(r.did) != 0 {
		t.Fatalf("%q", r.did)
	}
	need(h.ada(), `,"need":true`, 200)
	need(h.ada(), `,"need":false`, 200)
	need(h.ada(), "", 200)
	read(h.ada(), `"passed":true`, 200)
	read(h.ada(), `"passed":false,"points":[{"what":"It lets everybody in."}]`, 200)
	answer(t, h.person, h.ada(), "POST", needsAt, `{"repo":"`+git.Repo()+`"}`, 400, nil)
	name := git.Repo()[strings.LastIndex(git.Repo(), "/")+1:]
	want := []string{"Ada: " + name + " #4 true", "Ada: " + name + " #4 false", "Ada: " + name + " #4 as the rules say", "Ada true #4 work c1 true []", "Ada true #4 work c1 false [It lets everybody in.]"}
	if !slices.Equal(r.did, want) {
		t.Errorf("%q, and not %q", r.did, want)
	}
	r.no = errors.New("Somebody has pushed on work since you have opened this. Look at it once more.")
	read(h.ada(), `"passed":true`, 409)
	h.person.Rounds = nil
	need(h.ada(), `,"need":true`, 409)
	if got, want := h.recordsFor(h.ada(), "?who=people&limit=3"), []string{
		"I (Ada) has said of ticket #4: the rules say whether it is read a second time",
		"I (Ada) has said of ticket #4: nobody has to read it a second time",
		"I (Ada) has said of ticket #4: somebody reads it a second time",
	}; !slices.Equal(got, want) {
		t.Errorf("the records say %q", got)
	}
}

// The lists stand on the page of who does what, hold at once, and go back to what holds without them.
func TestAPersonChangesWhatIsReadASecondTime(t *testing.T) {
	h := theTwo(t, "link")
	h.keepsHistory()
	book, err := rules.Open(t.Context(), h.store.Rules())
	h.works("the rules", err)
	h.rt.KeepRules(book)
	h.begins("shop", "ann", "Sell starfish")
	h.itsOwn("ann")
	h.rt.StepsUntilNow(t.Context())
	h.lets("shop", h.graceID, rights.Looks)

	lists := func(is whoDoesWhat) map[string]costlyList {
		all := map[string]costlyList{}
		for _, one := range is.Costly {
			all[one.ID] = one
		}
		return all
	}
	shipped := lists(h.whoDoes(h.grace(), "shop"))
	if len(shipped) != 2 || !slices.Contains(shipped["labels"].Is, "security") || !slices.Contains(shipped["paths"].Is, "migrations/") || shipped["labels"].Set {
		t.Fatalf("as shipped: %+v", shipped)
	}
	sets := func(token, project, list string, entries []string, code int) (got whoDoesWhat) {
		t.Helper()
		b, _ := json.Marshal(map[string]any{"project": project, "list": list, "entries": entries})
		into := any(&got)
		if code != 200 {
			into = nil
		}
		answer(t, h.person, token, "PUT", costlyAt, string(b), code, into)
		return got
	}
	sets(h.own["ann"], "shop", "labels", nil, 401)
	sets(h.grace(), "shop", "labels", nil, 403)
	sets(h.grace(), "", "labels", nil, 403)
	sets(h.ada(), "shop", "colours", []string{"red"}, 409)
	sets(h.ada(), "shop", "paths", []string{"**"}, 409)
	sets(h.ada(), "nowhere", "paths", []string{"a/"}, 404)
	if got := lists(h.whoDoes(h.ada(), "shop")); got["labels"].Set || got["paths"].Set {
		t.Fatalf("something was changed: %+v", got)
	}

	if got := lists(sets(h.ada(), "shop", "labels", []string{}, 200))["labels"]; len(got.Is) != 0 || got.Is == nil || !got.Set || got.By != "Ada" || got.At == nil || !slices.Equal(got.Base, shipped["labels"].Is) {
		t.Errorf("none: %+v", got)
	}
	if got := sets(h.ada(), "", "paths", []string{"money/", "*.sql"}, 200); !slices.Equal(lists(got)["paths"].Is, []string{"money/", "*.sql"}) || got.Changed != 1 {
		t.Errorf("for all: %+v, and %d changed", lists(got), got.Changed)
	}
	if got := lists(h.whoDoes(h.ada(), "shop"))["paths"]; !slices.Equal(got.Is, []string{"money/", "*.sql"}) || got.Set {
		t.Errorf("the shop did not follow: %+v", got)
	}
	if got := lists(sets(h.ada(), "shop", "labels", shipped["labels"].Is, 200))["labels"]; got.Set {
		t.Errorf("it did not go back: %+v", got)
	}
	var back whoDoesWhat
	answer(t, h.person, h.ada(), "POST", whoDoesWhatAt+"/back", `{"project":""}`, 200, &back)
	if got := lists(back)["paths"]; got.Set || !slices.Equal(got.Is, shipped["paths"].Is) || back.Changed != 0 {
		t.Errorf("all went back, and still %+v", got)
	}
	want := []string{
		"I (Ada) has set back all of who does what in all projects to what it was",
		"I (Ada) has changed what is read a second time in shop: tickets with one of these labels: security, access, payments, migration",
		"I (Ada) has changed what is read a second time in all projects: changes at one of these paths: money/, *.sql",
		"I (Ada) has changed what is read a second time in shop: tickets with one of these labels: none",
	}
	if got := h.recordsFor(h.ada(), "?kind="+history.OfSettings); !slices.Equal(got, want) {
		t.Errorf("the records say\n%s", strings.Join(got, "\n"))
	}
}
