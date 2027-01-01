// Package roles has the roles that Agenity brings: what somebody answers for, and the skills that come with it (docs/adr/0014).
// What a person has changed in them, and the roles that a person has made, are rules (internal/rules, docs/adr/0079).
//
// No text of a role uses the words that the repository bans, enforced by TestNoBannedVocab.
package roles

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Role is one job-function entry.
type Role struct {
	ID            string    `json:"id"`
	Name          string    `json:"name"`
	Icon          string    `json:"icon"`
	Category      string    `json:"category"` // leadership | methodology | engineering | operations | quality
	Description   string    `json:"description"`
	PrimaryPrompt string    `json:"primary_prompt"` // what somebody with this role reads
	DefaultSkills []string  `json:"default_skills"` // the IDs of the skills that come with it
	ReadOnly      bool      `json:"read_only"`      // Agenity brings it
	Source        string    `json:"source"`         // "chepherd" | "user-{uuid}"
	SortOrder     int       `json:"sort_order"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// Shipped are the roles that Agenity brings, in their order.
func Shipped() []Role { return builtinSet() }

// before is the folder where roles lay until they became rules.
func before(stateDir string) string { return filepath.Join(stateDir, "roles-registry") }

// Before reads what persons had set there: the roles that they have made, and for one that Agenity brings the skills that they
// chose for it. There is nothing when it was read already, see Taken.
func Before(stateDir string) (own []Role, skills map[string][]string, err error) {
	entries, err := os.ReadDir(before(stateDir))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil, nil
	} else if err != nil {
		return nil, nil, err
	}
	skills = map[string][]string{}
	for _, e := range entries {
		if e.IsDir() || filepath.Ext(e.Name()) != ".json" {
			continue
		}
		text, err := os.ReadFile(filepath.Join(before(stateDir), e.Name()))
		if err != nil {
			return nil, nil, err
		}
		var is Role
		if err := json.Unmarshal(text, &is); err != nil {
			fmt.Fprintf(os.Stderr, "[roles] %s cannot be read and is left out: %v\n", e.Name(), err)
			continue
		}
		if id, chosen := strings.CutSuffix(e.Name(), ".default_skills.json"); chosen {
			if is.DefaultSkills != nil {
				skills[id] = is.DefaultSkills
			}
		} else if is.ID != "" && is.Name != "" {
			own = append(own, is)
		}
	}
	return own, skills, nil
}

// Taken says that what Before has read lies elsewhere now. The files stay under another name.
func Taken(stateDir string) error {
	err := os.Rename(before(stateDir), before(stateDir)+".taken")
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}
