package history

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/persistence"
)

// What an agent was there for.
const (
	Works     = "agent"
	Scheduled = "scheduled" // a run of an automation, by the clock
	Event     = "event"     // or because something has happened
	Call      = "call"      // or because somebody has asked for it
)

// How an agent has ended.
const (
	Removed    = "removed"
	HandedOver = "handed_over" // Next goes on with its work
	Done       = "done"
	Failed     = "failed"
	Halted     = "stopped"
	Moved      = "moved" // it works on in another project, as Next, and nobody there reads what it did here
)

// Past is what is known of an agent beside its steps, while it works and after its end.
type Past struct {
	ID      string    `json:"-"`
	Project string    `json:"-"` // the address of its repository
	Team    string    `json:"-"`
	Person  string    `json:"-"` // who has ordered it
	Kind    string    `json:"-"`
	Began   time.Time `json:"-"`
	Ended   time.Time `json:"-"`

	Name        string   `json:"name"`
	Also        []string `json:"also,omitempty"` // the projects beside Team that it was in: whoever reads it may read in each
	Program     string   `json:"program,omitempty"`
	ProgramName string   `json:"program_name,omitempty"`
	Model       string   `json:"model,omitempty"`
	ByAgent     string   `json:"by_agent,omitempty"` // the agent that has started it
	Account     string   `json:"account,omitempty"`  // the subscription, by its ID
	AccountOf   *string  `json:"account_of,omitempty"`
	How         string   `json:"how,omitempty"`
	First       string   `json:"first,omitempty"` // what it was told first
	Says        string   `json:"says,omitempty"`  // its last words
	Tickets     []int    `json:"tickets,omitempty"`
	Tokens      int64    `json:"tokens,omitempty"`
	Steps       int      `json:"steps,omitempty"`
	Made        int      `json:"made,omitempty"`
	Called      int      `json:"called,omitempty"`
	From        string   `json:"from,omitempty"` // whose work it went on with, by the ID
	Next        string   `json:"next,omitempty"` // who goes on with its work
	Of          string   `json:"of,omitempty"`   // the automation of a run
	Silent      bool     `json:"silent,omitempty"`
	Private     string   `json:"private,omitempty"` // who alone reads what it did, as in a2a.Message; "" is everybody who reads along
	Raw         Raw      `json:"raw"`
}

// Raw is where the record is that its program has written.
type Raw struct {
	Path  string `json:"path,omitempty"`  // a file
	Far   string `json:"far,omitempty"`   // on this place, and not here
	Talk  bool   `json:"talk,omitempty"`  // Agenity itself has kept what the two said
	Bytes int64  `json:"bytes,omitempty"` // of the file, as far as it was read
}

// Book keeps the history.
type Book struct{ Store persistence.HistoryRepository }

// packs a talk. A row has about 0.1 MB with 2,000 steps.
func (t *Talk) packs() ([]byte, error) {
	var b bytes.Buffer
	z := gzip.NewWriter(&b)
	if err := json.NewEncoder(z).Encode(t); err != nil {
		return nil, err
	}
	err := z.Close()
	return b.Bytes(), err
}

const mostPacked = 16 << 20

func unpacks(packed []byte) (*Talk, error) {
	t := &Talk{}
	if len(packed) == 0 {
		return t, nil
	}
	z, err := gzip.NewReader(bytes.NewReader(packed))
	if err == nil {
		err = json.NewDecoder(io.LimitReader(z, mostPacked)).Decode(t)
	}
	if err != nil {
		return nil, fmt.Errorf("the steps of an agent: %w", err)
	}
	return t, nil
}

const mostFound = 8000 // letters by which one agent is found

// found is by what an agent is found: what is known of it, what it made, and what was said, the newest first.
func found(p Past, t *Talk) string {
	var b strings.Builder
	for _, w := range []string{p.Name, p.ProgramName, p.Model, p.ByAgent, p.First, p.Says} {
		b.WriteString(w + " ")
	}
	for _, n := range p.Tickets {
		b.WriteString("#" + strconv.Itoa(n) + " ")
	}
	if t != nil {
		for _, m := range t.Made {
			if b.Len() > mostFound {
				break
			}
			b.WriteString(m.Title + " ")
		}
		for i := len(t.Steps) - 1; i >= 0 && b.Len() < mostFound; i-- {
			if s := t.Steps[i]; s.Kind == Said || s.Kind == Told || s.Kind == Gave || s.Kind == Asked {
				b.WriteString(s.Title + " ")
			}
		}
	}
	return strings.ToLower(b.String())
}

// IsFoundBy says whether an agent is found by what everybody may know of it, without a word of what it was told or said.
func (p Past) IsFoundBy(words string) bool {
	p.First, p.Says = "", ""
	known := found(p, nil)
	return !slices.ContainsFunc(wordsOf(words), func(w string) bool { return !strings.Contains(known, w) })
}

// Keep writes what is known now. mark is how far its record was read, for whoever goes on with it.
func (b Book) Keep(ctx context.Context, p Past, t *Talk, mark any) error {
	row := persistence.PastRow{ID: p.ID, Project: p.Project, Team: p.Team, Person: p.Person, Kind: p.Kind, Began: p.Began, Ended: p.Ended, Words: found(p, t)}
	var err error
	if row.Body, err = json.Marshal(p); err != nil {
		return err
	}
	if row.Mark, err = json.Marshal(mark); err != nil {
		return err
	}
	if t != nil {
		if row.Steps, err = t.packs(); err != nil {
			return err
		}
	}
	return b.Store.KeepPast(ctx, row)
}

func pastOf(r persistence.PastRow) (p Past, err error) {
	if err = json.Unmarshal(r.Body, &p); err != nil {
		return p, fmt.Errorf("the history of an agent: %w", err)
	}
	p.ID, p.Project, p.Team, p.Person, p.Kind, p.Began, p.Ended = r.ID, r.Project, r.Team, r.Person, r.Kind, r.Began, r.Ended
	return p, nil
}

// One is an agent with its steps, nil when there is none. Its mark goes into mark, unless that is nil.
func (b Book) One(ctx context.Context, id string, mark any) (*Past, *Talk, error) {
	r, err := b.Store.Past(ctx, id)
	if r == nil || err != nil {
		return nil, nil, err
	}
	p, err := pastOf(*r)
	if err != nil {
		return nil, nil, err
	}
	t, err := unpacks(r.Steps)
	if err != nil {
		return nil, nil, err
	}
	if mark != nil && len(r.Mark) > 0 {
		err = json.Unmarshal(r.Mark, mark)
	}
	return &p, t, err
}

// Ask picks finished agents. What is empty picks nothing out.
type Ask struct {
	Teams        []string // nil for all
	Person       *string
	Kinds        []string
	Working      bool
	Words        string
	Since, Until time.Time
	Before       string // Next of the answer before
	Limit        int
}

const mostAtOnce = 200

// Most is how many come at once.
func (a Ask) Most() int { return limit(a.Limit, 50) }

// After is where a list of finished agents goes on behind this one.
func (p Past) After() string { return textOf(p.Ended, p.ID) }

func limit(n, usual int) int {
	if n <= 0 {
		return usual
	}
	return min(n, mostAtOnce)
}

func wordsOf(text string) []string {
	words := strings.Fields(strings.ToLower(text))
	return words[:min(len(words), 8)]
}

// momentOf reads a place in a list, and textOf writes one.
func momentOf(text string) (m persistence.Moment, err error) {
	if text == "" {
		return m, nil
	}
	at, id, _ := strings.Cut(text, ".")
	n, err := strconv.ParseInt(at, 10, 64)
	if err != nil || n <= 0 {
		return m, ErrPlace
	}
	return persistence.Moment{At: time.Unix(0, n).UTC(), ID: id}, nil
}

func textOf(at time.Time, id string) string { return strconv.FormatInt(at.UnixNano(), 10) + "." + id }

// ErrPlace is why a list does not go on.
var ErrPlace = fmt.Errorf("the list does not go on there")

// Find gives agents without their steps, the one that ended last first, and where the list goes on, "" at its end.
func (b Book) Find(ctx context.Context, a Ask) (all []Past, next string, err error) {
	q := persistence.PastQuery{Teams: a.Teams, Person: a.Person, Kinds: a.Kinds, Working: a.Working, Words: wordsOf(a.Words), Since: a.Since, Until: a.Until}
	if q.Before, err = momentOf(a.Before); err != nil {
		return nil, "", err
	}
	most := a.Most()
	q.Limit = most + 1
	rows, err := b.Store.FindPast(ctx, q)
	if err != nil {
		return nil, "", err
	}
	for i, r := range rows {
		if i == most {
			last := rows[i-1]
			at := last.Ended
			if a.Working {
				at = last.Began
			}
			return all, textOf(at, last.ID), nil
		}
		p, err := pastOf(r)
		if err != nil {
			return nil, "", err
		}
		all = append(all, p)
	}
	return all, "", nil
}

// Lies is how much is kept, and where: the steps and acts in the database, the raw records where the programs wrote them.
type Lies struct {
	Agents int64 `json:"agents"`
	Steps  int64 `json:"steps_bytes"` // packed, as they lie there
	Acts   int64 `json:"records"`
	Raw    int64 `json:"raw"` // files that their programs write. An agent that went to another project has one for both parts
	Bytes  int64 `json:"raw_bytes"`
}

// Lies measures it.
func (b Book) Lies(ctx context.Context) (is Lies, err error) {
	if is.Agents, is.Steps, is.Acts, err = b.Store.HistorySize(ctx); err != nil {
		return is, err
	}
	files := map[string]int64{}
	for _, working := range []bool{true, false} {
		rows, err := b.Store.FindPast(ctx, persistence.PastQuery{Working: working})
		if err != nil {
			return is, err
		}
		for _, r := range rows {
			if p, err := pastOf(r); err != nil {
				return is, err
			} else if p.Raw.Path != "" {
				at := p.Raw.Far + "\n" + p.Raw.Path
				files[at] = max(files[at], p.Raw.Bytes)
			}
		}
	}
	for _, bytes := range files {
		is.Raw++
		is.Bytes += bytes
	}
	return is, nil
}

// HasTickets adds those that are new.
func (p *Past) HasTickets(numbers ...int) {
	for _, n := range numbers {
		if n > 0 && !slices.Contains(p.Tickets, n) {
			p.Tickets = append(p.Tickets, n)
		}
	}
	slices.Sort(p.Tickets)
}
