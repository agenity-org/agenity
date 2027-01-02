// Package fit says which version of a skill an agent gets: none, the light one or the full one
// (docs/adr/0016). What good work has is the same for every model, and stands with the skill.
// How much a model has to be told is a fact about the model and the program around it. It is
// measured, and measured again for the next model.
package fit

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

// Level is how much of a skill an agent gets.
type Level string

const (
	None  Level = "none"
	Light Level = "light"
	Full  Level = "full"
)

// Levels are all of them, the lightest first.
var Levels = []Level{None, Light, Full}

// Who says it.
const (
	ByUs     = "agenity" // measured by us: the connector that says it comes with Agenity
	ByMaker  = "maker"   // another connector says it
	Here     = "here"    // this installation measured it
	ByPerson = "person"
)

// Count is what came out with one version.
type Count struct {
	Found  int     `yaml:"found" json:"found"` // of the planted faults
	Of     int     `yaml:"of" json:"of"`
	Wrong  int     `yaml:"wrong" json:"wrong"` // pieces where it named something that is right
	Tried  int     `yaml:"tried" json:"tried"`
	Tokens int64   `yaml:"tokens" json:"tokens,omitempty"`
	USD    float64 `yaml:"usd" json:"usd,omitempty"`
}

// Entry is a line of the table. An empty skill or program stands for all of them.
type Entry struct {
	Skill   string          `yaml:"skill" json:"skill,omitempty"`
	Program string          `yaml:"program" json:"program,omitempty"`
	Models  []string        `yaml:"models" json:"models"` // the names that one model has
	Level   Level           `yaml:"level" json:"level"`
	On      string          `yaml:"on" json:"on,omitempty"` // the day
	By      string          `yaml:"-" json:"by"`
	Why     string          `yaml:"why" json:"why,omitempty"`
	Counts  map[Level]Count `yaml:"counts" json:"counts,omitempty"`
	// Sources are where an agent has to get the model from for it to hold, none for anywhere.
	Sources []string `yaml:"-" json:"-"`
}

// speaksOf says whether it is about a model on this program. A model stands behind its source, as in source/model.
func (e Entry) speaksOf(program, model string) bool {
	source, _, _ := strings.Cut(strings.TrimSpace(model), "/")
	return (e.Program == "" || e.Program == program) && slices.Contains(e.Models, Name(model)) &&
		(len(e.Sources) == 0 || slices.Contains(e.Sources, source))
}

// Check says what is wrong with an entry that a connector brings.
func (e Entry) Check() error {
	_, err := time.Parse(time.DateOnly, e.On)
	switch {
	case len(e.Models) == 0 || slices.ContainsFunc(e.Models, func(m string) bool { return m == "" || m != Name(m) }):
		return errors.New("models: the IDs of the models for which it holds, in small letters and without a source")
	case !slices.Contains(Levels, e.Level):
		return fmt.Errorf("level: %q, want one of %v", e.Level, Levels)
	case err != nil:
		return fmt.Errorf("on: %q, want the day on which it was found, such as 2026-12-29", e.On)
	case e.Why == "" && len(e.Counts) != len(Levels):
		return fmt.Errorf("want counts for each of %v, or a sentence why", Levels)
	}
	return nil
}

// Name is the name of a model without the source it comes from.
func Name(model string) string {
	return strings.ToLower(strings.TrimSpace(model[strings.LastIndex(model, "/")+1:]))
}

// Numbers decide how a skill lives on a model. A person can change them (internal/rules).
type Numbers struct {
	More  int // of 100: a longer text stays when it is better by more than that
	Days  int // so long a measurement of this installation counts: the makers change models under the same name
	Cents int // a skill that costs no more is measured without being asked for
}

// Usual are those of who changed none.
var Usual = Numbers{More: 5, Days: 90, Cents: 10}

// Table is what is known here: what a person chose, what was measured here, what the connectors bring.
type Table struct {
	own, brought []Entry
	by           Numbers
}

// With is the table with what the connectors bring. Who knows the connectors gives it, this package knows none.
func (t Table) With(brought []Entry) Table { t.brought = brought; return t }

// Under is the table as these numbers see it.
func (t Table) Under(n Numbers) Table { t.by = n; return t }

// State is where a skill is in its life on a model.
type State string

const (
	Tried State = "tried" // nobody has measured it yet, or too long ago
	InUse State = "use"   // the model is told how to do it
	Rests State = "rests" // the model does it as well without
)

// State says it for an entry of the table.
func (t Table) State(e Entry, now time.Time) State {
	switch {
	case !e.Known() || e.Old(now, t.by.Days):
		return Tried
	case e.Level == None:
		return Rests
	}
	return InUse
}

// Knows says whether somebody measured this model at some work.
func (t Table) Knows(program, model string) bool {
	return slices.ContainsFunc(slices.Concat(t.own, t.brought), func(e Entry) bool {
		return e.By != ByPerson && e.speaksOf(program, model)
	})
}

// For says which version of a skill an agent on that program and model gets, and why. Without
// an entry it is the full one: nobody has measured this model yet.
//
// The word of a person counts most, then what was measured here, then what a connector brings.
// Among those of one kind the one that names more counts. What was counted is decided by the numbers of now.
func (t Table) For(skill, program, model string) Entry {
	best, rank := Entry{Level: Full}, -1
	for _, all := range [][]Entry{t.own, t.brought} {
		for _, e := range all {
			if e.Skill != "" && e.Skill != skill || !e.speaksOf(program, model) {
				continue
			}
			is := 0
			switch e.By {
			case ByPerson:
				is = 8
			case Here:
				is = 4
			}
			if e.Skill != "" {
				is += 2
			}
			if e.Program != "" {
				is++
			}
			if is > rank {
				best, rank = e, is
			}
		}
	}
	if best.By != ByPerson && len(best.Counts) == len(Levels) {
		best.Level = Decide(best.Counts, t.by.More)
	}
	return best
}

// Known says whether somebody has measured or decided it.
func (e Entry) Known() bool { return e.By != "" }

// Old says that it was measured here so long ago that it should be measured again.
func (e Entry) Old(now time.Time, days int) bool {
	day, err := time.Parse(time.DateOnly, e.On)
	return e.By == Here && (err != nil || now.Sub(day) > time.Duration(days)*24*time.Hour)
}

// And is the sum of two rounds.
func (c Count) And(d Count) Count {
	return Count{c.Found + d.Found, c.Of + d.Of, c.Wrong + d.Wrong, c.Tried + d.Tried, c.Tokens + d.Tokens, c.USD + d.USD}
}

// Points is how good the work was, from -1 to 1: the share of the faults that it found, less
// the share of the pieces where it saw one that is none.
func (c Count) Points() float64 {
	if c.Of == 0 || c.Tried == 0 {
		return -1
	}
	return float64(c.Found)/float64(c.Of) - float64(c.Wrong)/float64(c.Tried)
}

// Decide takes the lightest version that is about as good as the best one. A longer text has
// to bring more than one fault, and in a big measurement be better by more than so many of 100.
func Decide(counts map[Level]Count, more int) Level {
	best, most := -1.0, 1
	for _, c := range counts {
		best, most = max(best, c.Points()), max(most, c.Of)
	}
	room := max(1/float64(most), float64(more)/100) + 1e-9
	for _, l := range Levels {
		if c, is := counts[l]; is && c.Points() >= best-room {
			return l
		}
	}
	return Full
}

// ---- what this installation knows by itself ----

var mu sync.Mutex

func path(stateDir string) string { return filepath.Join(stateDir, "skill-fit.json") }

// Load reads what this installation knows. What cannot be read is reported and left out.
func Load(stateDir string) (Table, error) {
	b, err := os.ReadFile(path(stateDir))
	if errors.Is(err, fs.ErrNotExist) {
		return Table{by: Usual}, nil
	}
	var own []Entry
	if err == nil {
		err = json.Unmarshal(b, &own)
	}
	if err != nil {
		return Table{by: Usual}, fmt.Errorf("%s: %w", path(stateDir), err)
	}
	return Table{own: own, by: Usual}, nil
}

// Put stores entries of a person or of this installation in place of the same ones from before.
// An entry without a level only takes the one from before away.
func Put(stateDir string, entries ...Entry) error {
	mu.Lock()
	defer mu.Unlock()
	t, err := Load(stateDir)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if e.By != ByPerson && e.By != Here || len(e.Models) != 1 || e.Level != "" && !slices.Contains(Levels, e.Level) {
			return fmt.Errorf("no entry for this table: %+v", e)
		}
		t.own = slices.DeleteFunc(t.own, func(o Entry) bool {
			return o.By == e.By && o.Skill == e.Skill && o.Program == e.Program && slices.Equal(o.Models, e.Models)
		})
		if e.Level != "" {
			t.own = append(t.own, e)
		}
	}
	slices.SortStableFunc(t.own, func(a, b Entry) int {
		return cmp.Or(strings.Compare(a.Models[0], b.Models[0]), strings.Compare(a.Program, b.Program), strings.Compare(a.Skill, b.Skill))
	})
	b, err := json.MarshalIndent(t.own, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(path(stateDir)+".tmp", b, 0o600); err != nil {
		return err
	}
	return os.Rename(path(stateDir)+".tmp", path(stateDir))
}

// Models are the models that the table names, with the program where the entry is only for one.
func (t Table) Models() (all [][2]string) {
	for _, e := range t.own {
		if one := [2]string{e.Program, e.Models[0]}; !slices.Contains(all, one) {
			all = append(all, one)
		}
	}
	return all
}
