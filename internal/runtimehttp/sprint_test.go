package runtimehttp

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"path/filepath"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/board"
	"github.com/agenity-org/agenity/internal/board/boardtest"
	"github.com/agenity-org/agenity/internal/runtime"
)

// The page has the sprints with the course of the project, and the person says there how long they are, or that there are
// none. Nothing else of the project is different then.
func TestThePersonChoosesTheSprints(t *testing.T) {
	h := newAboveAll(t)
	s := h.person
	git := boardtest.New(t, "github")
	now := time.Now().Add(-2 * time.Hour)
	git.Clock = func() time.Time { return now }
	in := filepath.Join(h.repos, "a")
	h.git(in, "init", "-q")
	h.git(in, "remote", "add", "origin", git.Repo()+".git")
	h.begins("shop", "ann", "sell socks")
	if err := runtime.SaveGitProviders(h.rt.StateDir(), []*runtime.GitProvider{{ID: "1", Kind: "github", RepoURL: git.URL, Token: git.Token, CommitName: "Ada"}}); err != nil {
		t.Fatal(err)
	}
	for n := range 8 {
		git.Add(boardtest.Issue{Title: fmt.Sprint("Socks ", n), Text: "**Proven when:** somebody wears them", Labels: []string{"points/3"}})
	}

	now = now.Add(time.Hour)
	git.Edit(1, func(i *boardtest.Issue) { i.Labels = append(i.Labels, "status/in-progress") })

	type answer struct {
		Mark    string
		After   string
		Days    []json.RawMessage
		Course  json.RawMessage
		When    json.RawMessage
		Sprints *board.Sprints
	}
	asksSince := func(mark string) (got answer) {
		t.Helper()
		rec := call(t, s, http.MethodGet, "/api/v1/teams/shop/course?zone=Asia/Kolkata&since="+url.QueryEscape(mark), "")
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != http.StatusOK {
			t.Fatalf("%d %s", rec.Code, rec.Body)
		}
		return got
	}
	asks := func() answer { t.Helper(); return asksSince("") }
	says := func(body string) (int, string) {
		rec := call(t, s, http.MethodPost, "/api/v1/teams/shop/flow", body)
		return rec.Code, rec.Body.String()
	}
	if got := asks(); got.Sprints != nil {
		t.Errorf("nobody keeps a log, and there are sprints: %+v", got.Sprints)
	}
	if code, why := says(`{"hours":2}`); code != http.StatusConflict {
		t.Errorf("nobody keeps a log: %d %s", code, why)
	}
	s.Scribe = board.NewScribe(h.rt.StateDir(), someLog(t), h.rt.Holding)
	if got := asks(); got.Sprints == nil || got.Sprints.Hours != 4 || len(got.Sprints.All) != 0 {
		t.Errorf("before the first one: %+v", got.Sprints)
	}
	for body, want := range map[string]int{`{"hours":3,"zone":"UTC"}`: 400, `{"hours":2,"zone":"Asia/Atlantis"}`: 400, `no`: 400, `{}`: 400} {
		if code, why := says(body); code != want {
			t.Errorf("%s: %d %s", body, code, why)
		}
	}
	if code, why := says(`{"hours":2,"zone":"Asia/Kolkata"}`); code != http.StatusOK { // and one begins at once
		t.Fatal(code, why)
	}
	with := asks()
	if is := with.Sprints; is.Hours != 2 || is.Off || is.Zone != "Asia/Kolkata" || len(is.All) != 1 || is.All[0].Over || is.All[0].Until.Minute() != 30 && is.All[0].Until.UTC().Minute() != 30 {
		t.Errorf("two hours each: %+v", is)
	}
	if same := asksSince(with.Mark); same.After != with.Mark || same.Sprints != nil {
		t.Errorf("a page that has them gets them again: %+v", same)
	}
	if code, why := says(`{"off":true}`); code != http.StatusOK {
		t.Fatal(code, why)
	}
	if other := asksSince(with.Mark); other.After != with.Mark || other.Sprints == nil || !other.Sprints.Off {
		t.Errorf("a page that has the course does not hear that they are off: %+v", other)
	}
	without := asks()
	if is := without.Sprints; !is.Off || is.Hours != 2 || len(is.All) != 1 || !is.All[0].Over {
		t.Errorf("without them: %+v", is)
	}
	if len(with.Days) == 0 || fmt.Sprint(with.Days) != fmt.Sprint(without.Days) || string(with.When) == "" {
		t.Errorf("without sprints the days are others:\n%s\n%s", with.Days, without.Days)
	}
	if rec := call(t, s, http.MethodPost, "/api/v1/teams/nobody/flow", `{"off":true}`); rec.Code != http.StatusConflict {
		t.Errorf("a project that is not there: %d %s", rec.Code, rec.Body)
	}
}
