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

// Table is what is known here: what a person chose, what was measured here, what Agenity brings.
type Table struct{ own []Entry }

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
// Among those of one kind the one that names more counts.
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
	return best
}

// Known says whether somebody has measured or decided it.
func (e Entry) Known() bool { return e.By != "" }

// lasts is how long a measurement of this installation counts. The makers change models under
// the same name.
const lasts = 90 * 24 * time.Hour

// Old says that it was measured here so long ago that it should be measured again.
func (e Entry) Old(now time.Time) bool {
	day, err := time.Parse(time.DateOnly, e.On)
	return e.By == Here && (err != nil || now.Sub(day) > lasts)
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
// to bring more than one fault, and more than chance does in a big measurement.
func Decide(counts map[Level]Count) Level {
	best, most := -1.0, 1
	for _, c := range counts {
		best, most = max(best, c.Points()), max(most, c.Of)
	}
	room := max(1/float64(most), 0.05) + 1e-9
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
		return Table{}, nil
	}
	var own []Entry
	if err == nil {
		err = json.Unmarshal(b, &own)
	}
	if err != nil {
		return Table{}, fmt.Errorf("%s: %w", path(stateDir), err)
	}
	return Table{own}, nil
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
