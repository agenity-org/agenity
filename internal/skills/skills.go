// Package skills has the skills that Agenity brings: each says how a kind of work is done well (docs/adr/0004, 0014). Those of
// persons are rules (internal/rules, docs/adr/0080), and the whole library is rules.Book.Skills.
package skills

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

// Skill is one of them.
type Skill struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Icon        string `json:"icon"`

	// PromptOverride is the whole text.
	PromptOverride string `json:"prompt_override"`

	// Asks is what good work of this kind has, whoever does it. Every agent whose role names the
	// skill reads it, on every model. How much more a model has to be told differs
	// (internal/fit): nothing, Light, or the whole text.
	Asks  string `json:"asks,omitempty"`
	Light string `json:"light,omitempty"`

	// OrgOverrideBody is what a person wrote in an earlier version instead of the text of a skill that Agenity brings.
	OrgOverrideBody string `json:"org_override_body,omitempty"`

	// UpstreamSource says after what the text was written.
	UpstreamSource string `json:"upstream_source,omitempty"`

	Source    string   `json:"source"`
	Tags      []string `json:"tags,omitempty"`
	ReadOnly  bool     `json:"read_only"` // Agenity brings it, else a person has made it
	SortOrder int      `json:"sort_order"`

	// House says that it is about Agenity and not about the work: no model can know it, so
	// each one gets it that carries a role with it (docs/adr/0014).
	House bool `json:"house,omitempty"`

	// Everybody says that each agent gets it, whatever its roles are.
	Everybody bool `json:"everybody,omitempty"`

	// Version names the text when it is not the whole one, on the copy that an agent gets.
	Version string `json:"-"`

	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// EffectiveBody is the text that an agent reads.
func (s *Skill) EffectiveBody() string {
	if s.OrgOverrideBody != "" {
		return s.OrgOverrideBody
	}
	return s.PromptOverride
}

// Shipped are the skills that Agenity brings, in their order.
func Shipped() []Skill { return builtinSet() }

// before is the folder where skills lay until they became rules.
func before(stateDir string) string { return filepath.Join(stateDir, "skills-registry") }

// Before reads what persons had set there: the skills that they have made, and by its ID the text that they wrote for one that
// Agenity brings. There is nothing when it was read already, see Taken.
func Before(stateDir string) (own []Skill, texts map[string]string, err error) {
	entries, err := os.ReadDir(before(stateDir))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil, nil
	} else if err != nil {
		return nil, nil, err
	}
	texts = map[string]string{}
	for _, e := range entries {
		if e.IsDir() || filepath.Ext(e.Name()) != ".json" {
			continue
		}
		text, err := os.ReadFile(filepath.Join(before(stateDir), e.Name()))
		if err != nil {
			return nil, nil, err
		}
		id, instead := strings.CutSuffix(e.Name(), ".override.json")
		var is struct {
			Skill
			Body string `json:"override_body"`
		}
		switch err := json.Unmarshal(text, &is); {
		case err != nil:
			fmt.Fprintf(os.Stderr, "[skills] %s cannot be read and is left out: %v\n", e.Name(), err)
		case instead && is.Body != "":
			texts[id] = is.Body
		case !instead && is.ID != "" && is.Name != "" && is.EffectiveBody() != "":
			own = append(own, is.Skill)
		}
	}
	return own, texts, nil
}

// Taken says that what Before has read lies elsewhere now. The files stay under another name.
func Taken(stateDir string) error {
	err := os.Rename(before(stateDir), before(stateDir)+".taken")
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}
