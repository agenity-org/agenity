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
	for name, events := range map[string][]Event{"shop": repairShop(t), "year": aYear(t)} {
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
	says, err := json.Marshal(courses)
	if err != nil {
		t.Fatal(err)
	}
	says = append(says, '\n')
	path := filepath.Join("..", "..", "web", "tests", "courses.json")
	if *update {
		if err := os.WriteFile(path, says, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if is, err := os.ReadFile(path); err != nil || !bytes.Equal(is, says) {
		t.Errorf("%s is not what the program says any more; run this test with -update", path)
	}
}
