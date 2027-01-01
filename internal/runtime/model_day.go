package runtime

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/agenity-org/agenity/internal/register"
)

// modelDay is what all agents together have used today of the sources that cost by use. An agent
// has a sum of its own; this one holds however many there are (usd_per_day in the register).
type modelDay struct {
	mu   sync.Mutex
	file string // "" is not kept
	now  func() time.Time

	Day string             `json:"day"` // in UTC, such as 2026-12-30
	USD map[string]float64 `json:"usd"` // by the ID of the source
}

func newModelDay(stateDir string) *modelDay {
	m := &modelDay{now: time.Now, file: filepath.Join(stateDir, "model-day.json")}
	b, err := os.ReadFile(m.file)
	if err == nil {
		err = json.Unmarshal(b, m)
	}
	if err != nil && !os.IsNotExist(err) {
		fmt.Fprintf(os.Stderr, "runtime: what the models have cost today cannot be read, and counts from nothing: %v\n", err)
	}
	return m
}

// turnLocked begins a new day. The caller holds mu.
func (m *modelDay) turnLocked() {
	if day := m.now().UTC().Format(time.DateOnly); day != m.Day || m.USD == nil {
		m.Day, m.USD = day, map[string]float64{}
	}
}

func (m *modelDay) add(source string, usd float64) {
	if m == nil || source == "" || usd <= 0 {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.turnLocked()
	m.USD[source] += usd
	b, err := json.Marshal(m)
	if err == nil {
		err = os.WriteFile(m.file+".tmp", b, 0o600)
	}
	if err == nil {
		err = os.Rename(m.file+".tmp", m.file)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "runtime: what the models have cost today cannot be saved: %v\n", err)
	}
}

func (m *modelDay) used(source string) float64 {
	usd, _ := m.usedUntil(source)
	return usd
}

// usedUntil is what a source has cost today, and when the next day begins.
func (m *modelDay) usedUntil(source string) (usd float64, next time.Time) {
	if m == nil {
		return 0, time.Time{}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.turnLocked()
	return m.USD[source], m.now().UTC().Truncate(24 * time.Hour).Add(24 * time.Hour)
}

// spent is why a source passes on no call today, nil when its day is not used up. most is what it may cost in one, see perDay.
func (m *modelDay) spent(p register.Provider, most float64) *noMoney {
	used, next := m.usedUntil(p.ID)
	if most <= 0 || used < most {
		return nil
	}
	return &noMoney{Halt{Kind: HaltDay, Of: p.Name, Most: most, Until: &next},
		fmt.Sprintf("all agents together have used $%.2f of the $%.2f that %s may cost in a day. It goes on by itself at %s. Until then take a model of another source", used, most, p.Name, clock(next))}
}

// SourceDay is what a source of models has cost today.
type SourceDay struct {
	Name string  `json:"name"`
	USD  float64 `json:"usd_used_today"`
	Most float64 `json:"usd_most_a_day"`
}

func (m *modelDay) all(perDay func(register.Provider) float64) []SourceDay {
	var days []SourceDay
	for _, p := range register.Current().Providers {
		if most := perDay(p); most > 0 {
			days = append(days, SourceDay{p.Name, cents(m.used(p.ID)), most})
		}
	}
	return days
}
