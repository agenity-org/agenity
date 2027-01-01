package connectors

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/agenity-org/agenity/internal/limits"
)

// An agent can write a connector. What it hands in lies beside the shelf and does nothing: a person reads it, tries it and
// says yes to it like to any other one that they bring.

// Proposal is a connector that an agent has handed in.
type Proposal struct {
	Sum  string    `json:"sum"` // of its folder
	ID   string    `json:"id"`
	Name string    `json:"name"`
	By   string    `json:"by"` // the agent
	At   time.Time `json:"at"`
}

// Limits is how the shelf asks for a limit of the work.
func (s *Shelf) Limits(reads limits.Reads) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.limits = reads
}

// Propose keeps a connector until a person looks at it. A later one of the same id takes its place.
func (s *Shelf) Propose(files Files, by string) (Proposal, error) {
	it, err := s.Read(files, nil, nil)
	if err != nil {
		return Proposal{}, err
	}
	p := Proposal{Sum: it.Sum(), ID: it.ID, Name: it.Name, By: by, At: now()}
	all := slices.DeleteFunc(s.Proposals(), func(o Proposal) bool { return o.ID == p.ID })
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(all) >= s.limits.Of("", limits.NewConnectors) {
		return p, errors.New("too many connectors wait for a person already")
	}
	if s.dir == "" {
		return p, errors.New("this Agenity has no folder for what is connected")
	}
	folder := filepath.Join(s.dir, "proposed", p.ID)
	b, err := json.Marshal(p)
	return p, cmp.Or(err, os.RemoveAll(folder), it.files.Write(filepath.Join(folder, "files"), it.Adapter), os.WriteFile(filepath.Join(folder, "proposal.json"), b, 0o600))
}

// Proposals are those that wait, the oldest first.
func (s *Shelf) Proposals() []Proposal {
	s.mu.Lock()
	dir := s.dir
	s.mu.Unlock()
	all := []Proposal{}
	if dir == "" {
		return all
	}
	files, _ := filepath.Glob(filepath.Join(dir, "proposed", "*", "proposal.json"))
	for _, file := range files {
		var p Proposal
		if b, err := os.ReadFile(file); err == nil && json.Unmarshal(b, &p) == nil && p.ID == filepath.Base(filepath.Dir(file)) {
			all = append(all, p)
		}
	}
	slices.SortFunc(all, func(a, b Proposal) int { return cmp.Or(a.At.Compare(b.At), cmp.Compare(a.ID, b.ID)) })
	return all
}

// Proposed is one of them with its folder.
func (s *Shelf) Proposed(sum string) (p Proposal, files Files, err error) {
	all := s.Proposals()
	i := slices.IndexFunc(all, func(p Proposal) bool { return p.Sum == sum })
	if i < 0 {
		return p, nil, errors.New("this connector does not wait any more")
	}
	files, err = FilesOf(os.DirFS(filepath.Join(s.dir, "proposed", all[i].ID, "files")))
	if err == nil && files.Sum() != sum {
		err = fmt.Errorf("the folder of %s is not what was handed in", all[i].Name)
	}
	return all[i], files, err
}

// Refuse takes one away, because a person does not want it, or because it is on the shelf now. It says whether it was there.
func (s *Shelf) Refuse(sum string) (bool, error) {
	all := s.Proposals()
	i := slices.IndexFunc(all, func(p Proposal) bool { return p.Sum == sum })
	if i < 0 {
		return false, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return true, os.RemoveAll(filepath.Join(s.dir, "proposed", all[i].ID))
}
