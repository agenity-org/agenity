package runtimehttp

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// A new project is a repository first, and then a lead in it. When Agenity ends between the two, or
// the lead does not start, the person asks for the same once more, or Agenity hears it again. Then
// the project goes on in the repository that is there, and gets no second one beside it.

// halfBegun is a repository that was made for a project, and has no lead yet.
type halfBegun struct {
	Account  string    `json:"account"`
	Name     string    `json:"name"` // of the project, as asName makes it
	FullName string    `json:"full_name"`
	CloneURL string    `json:"clone_url"`
	At       time.Time `json:"at"`
	Person   string    `json:"person,omitempty"` // who wanted it, "" for the first person
}

// begun is the last of them, in one small file.
type begun struct{ mu sync.Mutex }

func (b *begun) file(dir string) string { return filepath.Join(dir, "half-begun.json") }

func (b *begun) keep(dir string, half halfBegun) {
	b.mu.Lock()
	defer b.mu.Unlock()
	text, err := json.Marshal(half)
	if err == nil {
		err = os.WriteFile(b.file(dir)+".tmp", text, 0o600)
	}
	if err == nil {
		err = os.Rename(b.file(dir)+".tmp", b.file(dir))
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "[agenity-itself] how far a new project has come cannot be noted: %v\n", err)
	}
}

// find is the one with this name on this account that this person wanted, when it is of the last hour:
// what somebody else has begun is not theirs, also when both call it the same. used says which
// names a project has already: then its lead has started after all.
func (b *begun) find(dir, account, name, person string, used func(string) bool) (half halfBegun, ok bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	text, err := os.ReadFile(b.file(dir))
	if err != nil || json.Unmarshal(text, &half) != nil {
		return halfBegun{}, false
	}
	return half, half.Account == account && half.Name == name && half.Person == person && time.Since(half.At) < stillWaits && !used(filepath.Base(half.FullName))
}
