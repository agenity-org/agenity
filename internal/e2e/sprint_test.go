package e2e

import (
	"fmt"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/board/boardtest"
)

// The installed program begins a sprint by itself when there is enough to do and somebody works. It is still there after
// another start, and nobody has asked for either.
func TestASprintBeginsByItself(t *testing.T) {
	s := newShop(t)
	type sprints struct {
		Off   bool
		Hours int
		All   []struct {
			From, Until time.Time
			Over        bool
		}
	}
	comes := func(what string, is func(sprints) bool) (now sprints) {
		t.Helper()
		for end := time.Now().Add(90 * time.Second); ; time.Sleep(500 * time.Millisecond) {
			var got struct{ Sprints *sprints }
			s.does(http.MethodGet, "/teams/shop/course?zone=UTC", "", &got)
			if got.Sprints != nil && is(*got.Sprints) {
				return *got.Sprints
			}
			if time.Now().After(end) {
				t.Fatalf("%s does not come: %+v\n%s", what, got.Sprints, s.output())
			}
		}
	}
	for n := range 7 {
		s.git.Add(boardtest.Issue{Title: fmt.Sprint("Bread ", n), Text: "**Proven when:** somebody eats it", Labels: []string{"points/3"}})
	}
	words, done := s.calls("lead", "agenity.write_ticket", map[string]any{"title": "Order bread", "text": "A guest orders a bread.", "proven_when": "a guest orders a bread on a phone", "type": "story", "points": 5, "column": "in-progress"})
	if !done {
		t.Fatal(words)
	}
	first := comes("a sprint", func(s sprints) bool { return len(s.All) == 1 && !s.All[0].Over })
	if until := first.All[0].Until.UTC(); first.Hours != 4 || until.Hour()%4 != 0 || until.Minute() != 0 || until.Sub(first.All[0].From) < 2*time.Hour {
		t.Errorf("it is no stretch of the clock: %+v", first)
	}
	onBoard := func() *struct{ Until time.Time } {
		t.Helper()
		var table struct{ Sprint *struct{ Until time.Time } }
		s.does(http.MethodGet, "/kanban?repo="+url.QueryEscape(s.git.Repo()), "", &table)
		return table.Sprint
	}
	if is := onBoard(); is == nil || !is.Until.Equal(first.All[0].Until) {
		t.Errorf("the board has %+v", is)
	}
	s.stop()
	s.opens()
	again := comes("the same one", func(s sprints) bool { return len(s.All) > 0 })
	if len(again.All) != 1 || !again.All[0].From.Equal(first.All[0].From) || !again.All[0].Until.Equal(first.All[0].Until) {
		t.Errorf("after another start it is %+v, and it was %+v", again, first)
	}
	s.does(http.MethodPut, "/rules/limits", `{"project":"shop","limit":"sprint-hours","value":0,"zone":"UTC"}`, nil)
	comes("the end", func(s sprints) bool { return s.Off && len(s.All) == 1 && s.All[0].Over })
	if is := onBoard(); is != nil {
		t.Errorf("they are off, and the board has %+v", is)
	}
}
