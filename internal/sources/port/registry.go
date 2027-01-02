package port

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"sync"

	"gopkg.in/yaml.v3"
)

// Opens makes the service as Agenity asks it. It reads itself what a house has set for it where Agenity runs. version is the one of this
// program, for a service that wants to know whose requests it gets.
type Opens func(version string) (Kind, error)

// Entry is a service at which people sign in for their documents.
type Entry struct {
	// Kind is the id of its connector, and the form of what that one gives. It stands in the store, so it stays as it is.
	Kind  string
	Name  string // as a person calls it
	Gives []Gift
	Opens Opens
}

// Gift is what a person can connect there: what is their own, or with Sites what people share with each other too.
type Gift struct {
	ID    string
	Name  string
	Sites bool
}

// Gift is the one for a connection.
func (e Entry) Gift(sites bool) (g Gift, there bool) {
	i := slices.IndexFunc(e.Gives, func(g Gift) bool { return g.Sites == sites })
	if i < 0 {
		return g, false
	}
	return e.Gives[i], true
}

var all = struct {
	sync.RWMutex
	of map[string]Entry
}{of: map[string]Entry{}}

// Register is for a service that comes with Agenity. file is its connector.yaml. It is called before the program begins, and a file that
// gives no documents, or twice the same, is a mistake in the program.
func Register(file []byte, opens Opens) {
	var is struct {
		ID    string `yaml:"id"`
		Name  string `yaml:"name"`
		Gives []struct {
			Kind  string `yaml:"kind"`
			ID    string `yaml:"id"`
			Name  string `yaml:"name"`
			Form  string `yaml:"form"`
			Sites bool   `yaml:"sites"`
		} `yaml:"gives"`
	}
	if err := yaml.Unmarshal(file, &is); err != nil {
		panic(fmt.Sprintf("sources: the file of a connector: %v", err))
	}
	e := Entry{Kind: is.ID, Name: is.Name, Opens: opens}
	for _, g := range is.Gives {
		if g.Kind != "documents" || g.Form != is.ID {
			continue
		}
		if _, twice := e.Gift(g.Sites); twice {
			panic("sources: the connector " + is.ID + " gives the same documents twice")
		}
		e.Gives = append(e.Gives, Gift{ID: cmp.Or(g.ID, is.ID), Name: cmp.Or(g.Name, is.Name), Sites: g.Sites})
	}
	if len(e.Gives) == 0 {
		panic("sources: the connector " + is.ID + " gives no documents of the form " + is.ID)
	}
	Add(e)
}

// Add makes a service known, in the place of the one of this kind that was there.
func Add(e Entry) {
	all.Lock()
	defer all.Unlock()
	all.of[e.Kind] = e
}

// Drop forgets a service.
func Drop(kind string) {
	all.Lock()
	defer all.Unlock()
	delete(all.of, kind)
}

// Of is the service of this kind, and whether there is one.
func Of(kind string) (e Entry, there bool) {
	all.RLock()
	defer all.RUnlock()
	e, there = all.of[kind]
	return e, there
}

// All are the services that Agenity knows, by their names.
func All() (is []Entry) {
	all.RLock()
	defer all.RUnlock()
	for _, e := range all.of {
		is = append(is, e)
	}
	slices.SortFunc(is, func(a, b Entry) int { return cmp.Or(strings.Compare(a.Name, b.Name), strings.Compare(a.Kind, b.Kind)) })
	return is
}
