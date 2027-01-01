// Package fit says which version of a skill an agent gets: none, the light one or the full one
// (docs/adr/0016). What good work has is the same for every model, and stands with the skill.
// How much a model has to be told is a fact about the model and the program around it. It is
// measured, and measured again for the next model.
package fit

import (
	"bytes"
	"cmp"
	_ "embed"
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

	"gopkg.in/yaml.v3"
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
	ByUs     = "agenity" // stands in shipped.yaml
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
}

//go:embed shipped.yaml
var shippedFile []byte

var shipped = sync.OnceValue(func() []Entry {
	all, err := read(shippedFile)
	if err != nil {
		panic("internal/fit/shipped.yaml: " + err.Error()) // a test reads it too
	}
	return all
})

func read(b []byte) (all []Entry, err error) {
	d := yaml.NewDecoder(bytes.NewReader(b))
	d.KnownFields(true)
	if err = d.Decode(&all); err != nil {
		return nil, err
	}
	for i := range all {
		all[i].By = ByUs
		if !slices.Contains(Levels, all[i].Level) || len(all[i].Models) == 0 || all[i].On == "" {
			return nil, fmt.Errorf("line %d has no level, no model or no day: %+v", i+1, all[i])
		}
	}
	return all, nil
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

// Usual are those that Agenity brings.
var Usual = Numbers{More: 5, Days: 90, Cents: 10}

// Table is what is known here: what a person chose, what was measured here, what Agenity brings.
type Table struct {
	own []Entry
	by  Numbers
}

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
	return slices.ContainsFunc(slices.Concat(t.own, shipped()), func(e Entry) bool {
		return e.By != ByPerson && (e.Program == "" || e.Program == program) && slices.Contains(e.Models, Name(model))
	})
}

// For says which version of a skill an agent on that program and model gets, and why. Without
// an entry it is the full one: nobody has measured this model yet.
//
// The word of a person counts most, then what was measured here, then what Agenity brings.
// Among those of one kind the one that names more counts. What was counted is decided by the numbers of now.
func (t Table) For(skill, program, model string) Entry {
	name, best, rank := Name(model), Entry{Level: Full}, -1
	for _, all := range [][]Entry{t.own, shipped()} {
		for _, e := range all {
			if e.Skill != "" && e.Skill != skill || e.Program != "" && e.Program != program || !slices.Contains(e.Models, name) {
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

// Load reads the table. What cannot be read is reported and left out: the agents then get what
// Agenity brings.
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
	return Table{own, Usual}, nil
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
