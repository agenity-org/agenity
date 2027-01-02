package connectors

import (
	"errors"
	"fmt"
	"slices"

	"github.com/agenity-org/agenity/internal/builtin"
	"github.com/agenity-org/agenity/internal/codemap"
)

// A job that one tool does for all of Agenity, or for a project, is a kind of service with two forms: FormImage for a tool that is part of
// the image, and FormJSON for one of somebody else. Who does it is chosen, see rules.DoneBy and
// docs/adr/0096-what-agenity-brings-along-is-a-connector-too.md.

// inImage has for each of these kinds whether the image has the tool of a connector.
var inImage = map[string]func(connector string) bool{
	Map: func(id string) bool { return codemap.Built.Has(id) },
}

// OneDoes says whether a kind is such a job.
func OneDoes(kind string) bool { return inImage[kind] != nil }

// Doer is the connector that does a job, for what was chosen: the ID of a connector, builtin.Nobody, builtin.Gone, or "", which is the
// tool that is part of the image. The error is a sentence for an agent or a person, and then nobody does it.
func (s *Shelf) Doer(kind, chosen string) (Item, Gift, error) {
	switch chosen {
	case builtin.Nobody:
		return Item{}, Gift{}, errors.New("it is switched off")
	case builtin.Gone:
		return Item{}, Gift{}, errGone
	}
	off := ""
	for _, it := range s.All() {
		for _, g := range it.Gives {
			switch {
			case g.Kind != kind || chosen != "" && chosen != it.ID || chosen == "" && g.Form != FormImage:
			case !it.Is(g):
				off = it.Name
			default:
				return it, g, nil
			}
		}
	}
	switch {
	case off != "":
		return Item{}, Gift{}, fmt.Errorf("%s is switched off", off)
	case chosen != "":
		return Item{}, Gift{}, errGone
	}
	return Item{}, Gift{}, errors.New("nothing is set up for it")
}

var errGone = errors.New("what was chosen for it is not there any more")

// CanDo are the connectors that can do a job, switched on or not, in the order of the shelf.
func (s *Shelf) CanDo(kind string) (all []Item) {
	for _, it := range s.All() {
		if slices.ContainsFunc(it.Gives, func(g Gift) bool { return g.Kind == kind }) {
			all = append(all, it)
		}
	}
	return all
}
