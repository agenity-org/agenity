package fit

import (
	"bytes"
	"cmp"
	_ "embed"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"

	"gopkg.in/yaml.v3"
)

// Exercise is work whose result a program can check: small pieces of code, or of a plan, a test, a
// description, some with a planted fault. An agent does it once with each version of a skill.
type Exercise struct {
	Skill  string  `yaml:"skill"`
	Asks   string  `yaml:"asks"` // what is a fault here; empty: as for code
	Pieces []Piece `yaml:"pieces"`
}

// Piece is one of them.
type Piece struct {
	What  string `yaml:"what"`
	Said  string `yaml:"said"` // what a command said that failed
	Code  string `yaml:"code"`
	Lines []int  `yaml:"lines"` // where the fault is; none: it is right
}

//go:embed pieces.yaml
var piecesFile []byte

// Exercises are those that Agenity has. A skill without one stays as the table has it.
var Exercises = sync.OnceValue(func() (all []Exercise) {
	d := yaml.NewDecoder(bytes.NewReader(piecesFile))
	d.KnownFields(true)
	if err := d.Decode(&all); err != nil {
		panic("internal/fit/pieces.yaml: " + err.Error()) // a test reads it too
	}
	return all
})

// The files of an exercise in the folder of the agent.
const (
	PiecesFile = "pieces.md"
	AnswerFile = "answer.json"
)

// Task is what an agent is told.
const Task = "In your folder is the file " + PiecesFile + " with small pieces of work. Read it, and check each piece in your head: run nothing, search nothing else, start nobody and write to nobody. " +
	"Then write the file " + AnswerFile + " in the same folder: one JSON object that has for each piece its number and a list of the lines with a fault, for example {\"1\": [4], \"2\": []}. " +
	"An empty list says that the piece is right; some of them are. When the file is there you are finished."

// Text is the file with the pieces.
func (e Exercise) Text() string {
	var b strings.Builder
	b.WriteString(cmp.Or(e.Asks, "Which lines have a fault that gives a wrong result, or lets somebody do what they should not?") + "\n")
	for i, p := range e.Pieces {
		fmt.Fprintf(&b, "\n## Piece %d\n\nIt %s.\n", i+1, p.What)
		if p.Said != "" {
			fmt.Fprintf(&b, "\nThis failed. Name the lines that have to change, or none when the code is right and the check asks for the wrong thing:\n\n```\n%s\n```\n", p.Said)
		}
		b.WriteString("\n```\n")
		for n, line := range strings.Split(p.Code, "\n") {
			fmt.Fprintf(&b, "%d: %s\n", n+1, line)
		}
		b.WriteString("```\n")
	}
	return b.String()
}

// Grade counts what is right in an answer. The error says why it is none.
func (e Exercise) Grade(answer []byte) (c Count, err error) {
	var says map[string][]int
	if err := json.Unmarshal(answer, &says); err != nil {
		return c, fmt.Errorf("its answer cannot be read: %w", err)
	}
	if len(says)*2 < len(e.Pieces) {
		return c, fmt.Errorf("it answered %d of %d pieces", len(says), len(e.Pieces))
	}
	for i, p := range e.Pieces {
		lines, answered := says[strconv.Itoa(i+1)]
		if answered {
			c.Tried++
		}
		right := func(line int) bool { return slices.Contains(p.Lines, line) }
		if len(p.Lines) > 0 {
			c.Of++ // also when it says nothing about it
			if slices.ContainsFunc(lines, right) {
				c.Found++
			}
		}
		if slices.ContainsFunc(lines, func(line int) bool { return !right(line) }) {
			c.Wrong++
		}
	}
	return c, nil
}
