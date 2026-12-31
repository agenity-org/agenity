package ledger

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"reflect"
	"strings"
	"testing"
	"time"
)

// aPage is what a page has of a project, put together from one answer after the other (web/src/lib/course.js does the same).
type aPage struct {
	mark    string
	Moments []string
	Ways    map[int]string
	Days    []Day
	Sums    [3][]string
	Before  int
	at      [3]int64
	lines   map[string]int
}

func (p *aPage) reads(t *testing.T, is State, goesOn bool) (bytes int) {
	t.Helper()
	type sums struct {
		Names []string
		Rows  [][]int64
	}
	var a struct {
		Days       []Day
		FromBefore int `json:"from_before"`
		Course     written
		Checks     sums
		Cost       sums
		Took       sums
	}
	text, err := json.Marshal(is)
	if err == nil {
		err = json.Unmarshal(text, &a)
	}
	if err != nil {
		t.Fatal(err)
	}
	if goesOn {
		p.Days = p.Days[:len(p.Days)-1]
	} else {
		*p = aPage{mark: p.mark, Ways: map[int]string{}, lines: map[string]int{}}
	}
	p.Days, p.Before = append(p.Days, a.Days...), a.FromBefore
	c, late := a.Course, map[int64]int64{}
	for i := 0; i < len(c.Late); i += 2 {
		late[c.Late[i]] = c.Late[i+1]
	}
	who := func(i int) string { return fmt.Sprintf("%q %v", c.Names[i], i == 1) }
	for i, at := range c.At {
		c.From += at
		for name, by := range c.Lines {
			p.lines[name] += by[i]
		}
		p.Moments = append(p.Moments, fmt.Sprint(c.From, " ", late[int64(i)], " #", c.Ticket[i], " ", c.Kinds[c.Kind[i]], " ", who(c.By[i]), " ", p.lines))
	}
	for i, way := range c.Ways {
		says, from := fmt.Sprintf("%q %d", c.Types[way[1]], c.Begun[i]), 0
		for s := way[2:]; len(s) > 0; s = s[6:] {
			from += s[0]
			says += fmt.Sprint("; ", from, " ", c.Places[s[1]], " ", s[2:5], " ", who(s[5]))
		}
		p.Ways[way[0]] = says
	}
	for n, of := range []sums{a.Checks, a.Cost, a.Took} {
		for _, row := range of.Rows {
			p.at[n] += row[0]
			says := fmt.Sprint(p.at[n])
			for i := 1; i < len(row); i += 2 {
				says += fmt.Sprint(" ", of.Names[row[i]], "=", row[i+1])
			}
			p.Sums[n] = append(p.Sums[n], says)
		}
	}
	return len(text)
}

// Whoever gets what is new behind their mark has the same as whoever gets all of it: a page that asks after each news,
// one that comes back after a while, and one that has a mark from before the project was counted anew.
func TestWhatIsNewIsEnough(t *testing.T) {
	went, again := 0, 0
	for name, events := range histories(t) {
		r := rand.New(rand.NewPCG(uint64(len(events)), 7))
		var c Counting
		pages := [3]aPage{}
		for n := 0; n < len(events); {
			n = min(n+1+r.IntN(4)*r.IntN(4), len(events))
			is := c.Show(events[:n:n], events[n-1].Learned.In(time.FixedZone("", 4*3600)))
			var whole aPage
			whole.reads(t, is, false)
			for i := range pages {
				p := &pages[i]
				if i > 0 && r.IntN(4*i) > 0 {
					continue
				}
				had := ReadBookmark(p.mark)
				news, goesOn := is.Since(had)
				if goesOn != (is.Of != "" && had.Of == is.Of) {
					t.Fatalf("%s: %q goes on from %q: %v", name, is.Bookmark(), p.mark, goesOn)
				}
				if goesOn {
					went++
				} else if p.mark != "" {
					again++
				}
				p.reads(t, news, goesOn)
				p.mark = is.Bookmark().String()
				if all := []aPage{*p, whole}; !reflect.DeepEqual(all[0].shown(), all[1].shown()) {
					t.Fatalf("%s: after %d of %d events, page %d, which goes on: %v\n%+v\n%+v", name, n, len(events), i, goesOn, all[0].shown(), all[1].shown())
				}
			}
		}
	}
	if went < 2*again || again == 0 {
		t.Errorf("it went on %d times and began again %d times", went, again)
	}
}

func (p aPage) shown() aPage {
	p.mark, p.at, p.lines = "", [3]int64{}, nil
	return p
}

// A mark comes back from outside: one that is none, or of more than there is, gets all, and nothing goes wrong.
func TestABookmarkThatIsNone(t *testing.T) {
	events := asLearned(repairShop(t))
	var c Counting
	is := c.Show(events, events[len(events)-1].Learned)
	mark := is.Bookmark()
	if got := ReadBookmark(mark.String()); got != mark || is.Of == "" {
		t.Errorf("%q is read as %q", mark, got)
	}
	for _, from := range []string{"", "x", is.Of, is.Of + strings.Repeat(".0", 6), is.Of + ".1.1.1", is.Of + ".-1.-1.-1.-1.-1.-1", is.Of + ".1.1.1.1.1.99999999999999999999", is.Of + ".9999.1.1.1.1.1",
		is.Of + ".1.9999.1.1.1.1", is.Of + ".1.1.9999.1.1.1", is.Of + ".1.1.1.9999.1.1", is.Of + ".1.1.1.1.9999.1", is.Of + ".1.1.1.1.1.9999", "another" + strings.TrimPrefix(mark.String(), is.Of), strings.Repeat(".1", 6)} {
		if got, goesOn := is.Since(ReadBookmark(from)); goesOn || !reflect.DeepEqual(got, is) {
			t.Errorf("%q goes on", from)
		}
	}
	if whole := Show(events, events[len(events)-1].Learned); whole.Of != "" {
		t.Error("what was counted once can go on")
	} else if _, goesOn := whole.Since(whole.Bookmark()); goesOn {
		t.Error("what was counted once goes on")
	}
}

// Each page that is open asks after each news. In a project of a year it gets some hundred bytes for it.
func TestWhatIsNewIsSmall(t *testing.T) {
	events := asLearned(aBigProject())
	for n := range events {
		if n > 0 && !events[n].Learned.After(events[n-1].Learned) {
			events[n].Learned = events[n-1].Learned.Add(time.Millisecond)
		}
	}
	end := events[len(events)-1].Learned
	var c Counting
	was := c.Show(events, end)
	var whole []byte
	all := works(func() { whole, _ = json.Marshal(was) })
	for i, e := range []Event{
		event("n1", 4990, TokensUsed, end, Data{Activity: Build, Out: 100}),
		event("n2", 4990, TicketTyped, end, Data{Type: "bug"}),
		event("n3", 4990, TicketDropped, end, Data{}),
	} {
		mark := c.Show(events, end).Bookmark()
		end = end.Add(time.Second)
		e.At, e.Learned = end, end
		events = append(events, e)
		is := c.Show(events, end)
		var text []byte
		news := works(func() {
			tail, goesOn := is.Since(mark)
			if !goesOn {
				t.Fatal("it is counted anew")
			}
			text, _ = json.Marshal(tail)
		})
		t.Logf("%s: %d bytes, %s. All of it, with %d moments: %d bytes, %s", e.Kind, len(text), news, len(is.Course.Moments), len(whole), all)
		if len(text) > 4<<10 || news.bytes > 100<<10 {
			t.Errorf("news %d is %d bytes, for %d bytes of work", i, len(text), news.bytes)
		}
	}
}
