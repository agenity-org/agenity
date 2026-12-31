package ledger

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

var update = flag.Bool("update", false, "write what the program gives into the files of the tests")

// aYear is the public history of a repository with 455 tickets, as the program reads it from its
// server. The numbers are other ones, the time is moved by weeks, and it holds no title and no name.
func aYear(t *testing.T) (events []Event) {
	t.Helper()
	text, err := os.ReadFile("testdata/a-year.json")
	if err != nil {
		t.Fatal(err)
	}
	var rows [][]json.RawMessage
	if err := json.Unmarshal(text, &rows); err != nil {
		t.Fatal(err)
	}
	for i, row := range rows {
		var at int64
		e := Event{ID: fmt.Sprint(i), Project: "https://git.example.org/ada/app", From: "github"}
		for n, to := range []any{&at, &e.Ticket, &e.Kind, &e.Data}[:len(row)] {
			if err := json.Unmarshal(row[n], to); err != nil {
				t.Fatalf("%d: %v", i, err)
			}
		}
		e.At = time.Unix(at, 0).UTC()
		e.Learned = e.At
		if err := Check(e); err != nil {
			t.Fatalf("%d: %v", i, err)
		}
		events = append(events, e)
	}
	return events
}

// withItsCost adds what the program would have written beside the example: the tokens of whoever had a ticket each
// time it was handed in, 200,000 for each of its points, and how the checks of that push ended. Of ticket 5 nobody
// told any tokens, and eli, who took over ticket 1 from ada, has another model.
func withItsCost(t *testing.T, events []Event) []Event {
	t.Helper()
	models := map[string]string{"ada": "claude-opus-5-5", "ben": "glm-5.2", "eli": "kimi-k2.5", "lea": "claude-opus-5-5"}
	all, has, points, handed := slices.Clone(events), map[int]string{}, map[int]int64{}, map[int]bool{}
	add := func(of Event, ticket int, agent string, kind Kind, after time.Duration, d Data) {
		e := Event{ID: fmt.Sprint("cost-", len(all)), Project: of.Project, From: Own, Ticket: ticket, Kind: kind, By: By{Agent: agent, Model: models[agent]}, At: of.At.Add(after), Learned: of.Learned.Add(after), Data: d}
		if err := Check(e); err != nil {
			t.Fatal(err)
		}
		all = append(all, e)
	}
	uses := func(of Event, activity string) {
		if n := points[of.Ticket]; of.Ticket != 5 && n > 0 {
			add(of, of.Ticket, has[of.Ticket], TokensUsed, 0, Data{Activity: activity, Calls: 40, In: n * 190_000, Cached: n * 160_000, Out: n * 10_000})
		}
	}
	for _, e := range events {
		switch e.Kind {
		case TicketSized:
			points[e.Ticket] = int64(e.Data.Points)
		case WorkStarted:
			has[e.Ticket] = e.By.Agent
			add(e, 0, "lea", TokensUsed, time.Minute, Data{Activity: Planning, Calls: 4, In: 28_000, Cached: 20_000, Out: 2_000})
		case WorkHandedOver:
			uses(e, Build)
			has[e.Ticket] = e.Data.To
		case WorkSubmitted:
			if handed[e.Ticket] {
				uses(e, Rework)
			} else {
				uses(e, Build)
			}
			if !handed[e.Ticket] && e.Ticket%3 == 1 {
				add(e, e.Ticket, has[e.Ticket], RoundRed, time.Second, Data{How: []string{"check", "walk"}[e.Ticket/3%2]})
			}
			add(e, e.Ticket, has[e.Ticket], RoundGreen, 2*time.Second, Data{})
			handed[e.Ticket] = true
		}
	}
	slices.SortStableFunc(all, func(a, b Event) int { return a.Learned.Compare(b.Learned) })
	return all
}

// The page looks a moment up in the course (web/src/lib/course.js), and Fold counts it. The tests of
// the page have the course of two projects from here, and 200 moments as Fold counted them, so that
// both have to say the same. After a change that is meant:
//
//	go test ./internal/ledger -run TestThePagesCourses -update
func TestThePagesCourses(t *testing.T) {
	type moment struct {
		At    int64             `json:"at"`
		Lines Lines             `json:"lines"`
		Where map[string][3]int `json:"where"` // the tickets at each place: how many, their points and the sum of their numbers
	}
	type project struct {
		Now     int64    `json:"now"`
		Answer  State    `json:"answer"`
		Moments []moment `json:"moments"`
		Dated   []When   `json:"dated"` // at the first and at the last of these moments with a date for its end
	}
	zone := time.FixedZone("", 4*60*60) // where the browser of those tests is
	courses := map[string]project{}
	for name, events := range map[string][]Event{"shop": withItsCost(t, repairShop(t)), "year": aYear(t)} {
		end := events[len(events)-1].At.Add(3 * time.Hour).Truncate(time.Hour).In(zone)
		is := project{Now: end.UnixMilli(), Answer: Show(events, end)}
		r := rand.New(rand.NewPCG(37, 5))
		begin := is.Answer.Course.Moments[0].At.Add(time.Second)
		for range 200 {
			at := begin.Add(time.Duration(r.Int64N(int64(end.Sub(begin))))).Truncate(time.Second).In(zone)
			then := Show(events, at)
			m := moment{At: at.UnixMilli(), Lines: then.Days[len(then.Days)-1].Lines, Where: map[string][3]int{}}
			for n, ticket := range then.Tickets {
				if place := ticket.Place(); ticket.Come && place != "" {
					w := m.Where[place]
					m.Where[place] = [3]int{w[0] + 1, w[1] + ticket.stands().Points, w[2] + n}
				}
			}
			is.Moments = append(is.Moments, m)
			if w := then.Course.When(at); !w.Likely.IsZero() {
				is.Dated = append(is.Dated, w)
			}
		}
		slices.SortFunc(is.Dated, func(a, b When) int { return a.At.Compare(b.At) })
		if n := len(is.Dated); n > 2 {
			is.Dated = []When{is.Dated[0], is.Dated[n-1]}
		}
		courses[name] = is
	}
	isOnFile(t, "courses.json", courses)
}

// The page puts a course together from one answer after the other, and has to have the same then as with all of it at
// once. This is the example as a page gets it that asks after every few events; one of them was learned late, so
// there it gets all of it again.
func TestThePartsOfACourse(t *testing.T) {
	type part struct {
		Mark  string `json:"mark"`
		After string `json:"after,omitempty"`
		State
	}
	events := asLearned(withItsCost(t, repairShop(t)))
	var parts []part
	var c Counting
	names := map[string]string{}
	mark, again := Bookmark{}, 0
	for n := 0; n < len(events); {
		n = min(n+4+n%3, len(events))
		until := events[n-1].Learned
		if n == len(events) {
			until = events[n-1].At.Add(3 * time.Hour).Truncate(time.Hour) // as in courses.json
		}
		is := c.Show(events[:n:n], until.In(time.FixedZone("", 4*60*60)))
		if names[is.Of] == "" {
			names[is.Of] = fmt.Sprint("counting-", len(names)+1) // each time the same
		}
		says := func(m Bookmark) string { m.Of = names[m.Of]; return m.String() }
		news, goesOn := is.Since(mark)
		one := part{Mark: says(is.Bookmark()), State: news}
		if goesOn {
			one.After = says(mark)
		} else {
			again++
		}
		parts, mark = append(parts, one), is.Bookmark()
	}
	if again < 2 || len(parts) < 4*again {
		t.Errorf("of %d answers %d were all of it", len(parts), again)
	}
	isOnFile(t, "course-in-parts.json", parts)
}

// isOnFile compares with a file of the tests of the page, and writes it with -update.
func isOnFile(t *testing.T, name string, is any) {
	t.Helper()
	says, err := json.Marshal(is)
	if err != nil {
		t.Fatal(err)
	}
	says = append(says, '\n')
	path := filepath.Join("..", "..", "web", "tests", name)
	if *update {
		if err := os.WriteFile(path, says, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if is, err := os.ReadFile(path); err != nil || !bytes.Equal(is, says) {
		t.Errorf("%s is not what the program says any more; run this test with -update", path)
	}
}
