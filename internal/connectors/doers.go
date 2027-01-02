package connectors

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/agenity-org/agenity/internal/browsers"
	"github.com/agenity-org/agenity/internal/builtin"
	"github.com/agenity-org/agenity/internal/codemap"
	"github.com/agenity-org/agenity/internal/gitserver"
	"github.com/agenity-org/agenity/internal/keychain"
	"github.com/agenity-org/agenity/internal/kits"
	"github.com/agenity-org/agenity/internal/ocr"
	"github.com/agenity-org/agenity/internal/pdf"
	"github.com/agenity-org/agenity/internal/places"
	"github.com/agenity-org/agenity/internal/safety"
	"github.com/agenity-org/agenity/internal/stores"
)

// A job that one tool does for all of Agenity, or for a project, is a kind of service with two forms: FormImage for a tool that is part of
// the image, and FormJSON for one of somebody else. Who does it is chosen, see rules.DoneBy and
// docs/adr/0096-what-agenity-brings-along-is-a-connector-too.md. Places for agents and Git servers have the form FormImage as well, and are
// no such job: each stands side by side with those of other services, and who starts them is settled once, when Agenity begins. See
// docs/adr/0105-where-agents-run-is-a-connector-too.md and docs/adr/0106-the-git-server-that-comes-along-is-a-connector-too.md.

// Job is what a service does, by the name with which somebody is chosen for it: its kind, and where several tools do one kind together also
// its part, such as "safety/secret" (docs/adr/0101).
func (g Gift) Job() string {
	switch {
	case g.Safety != nil:
		return g.Kind + "/" + g.Safety.LooksFor
	case g.Release != nil:
		return g.Kind + "/" + g.Release.Program.Name
	case g.Kit != nil:
		return g.Kind + "/" + g.Kit.Part
	}
	return g.Kind
}

// PartsOf are the parts of a kind that several tools do together, each part with a choice of its own. All others have none.
func PartsOf(kind string) []string {
	switch kind {
	case Safety:
		return safety.Parts
	case Release: // each program that a connector brings
		return Here.releases()
	case Kit: // each language that a connector brings
		return Here.kitParts()
	}
	return nil
}

// JobOf is the name of a job for which one is chosen: a kind without parts, or a part of a kind.
func JobOf(kind, part string) (job string, is bool) {
	if job = kind; part != "" {
		job += "/" + part
	}
	return job, OneDoes(job)
}

// inImage has for each of these jobs, and for what is settled at the start, whether the image has the tool of a connector.
var inImage = map[string]func(connector string) bool{
	Map:          func(id string) bool { return codemap.Built.Has(id) },
	Scans:        func(id string) bool { return ocr.Built.Has(id) },
	PDF:          func(id string) bool { return pdf.Built.Has(id) },
	Keys:         func(id string) bool { return keychain.Built.Has(id) },
	Meaning:      func(id string) bool { return stores.BuiltMeanings.Has(id) },
	MeaningModel: func(id string) bool { return stores.BuiltModels.Has(id) },
	Relations:    func(id string) bool { return stores.BuiltRelations.Has(id) },
	Place:        places.Has,
	Browser:      func(id string) bool { return browsers.Built.Has(id) },
	GitServer:    gitserver.Has,
}

// builtFor says whether the image has the tool of a connector for a job.
func builtFor(job, connector string) bool {
	if kind, part, _ := strings.Cut(job, "/"); kind == Kit {
		one, is := kits.Built.Of(connector)
		return is && one.Part == part
	}
	return inImage[job] != nil && inImage[job](connector)
}

// OneDoes says whether one tool at a time does a job.
func OneDoes(job string) bool {
	kind, part, _ := strings.Cut(job, "/")
	return !AtStart(job) && inImage[job] != nil || (kind == Release || kind == Kit) && part != "" && slices.Contains(PartsOf(kind), part)
}

// AtStart says whether who does the work of a kind is settled when Agenity begins, for all projects together.
func AtStart(kind string) bool { return kind == Place || kind == GitServer }

// knownToTool is a gift whose address only a tool of the image knows to read, such as that of a database, see toolAt. A safe for secrets
// has a usual one.
func (g Gift) knownToTool() bool { return g.Form == FormImage && g.Address != "" && g.Keys == nil }

// Itself says whether Agenity does such a job itself where nobody else was chosen. There is one answer for all projects then
// (docs/adr/0102).
func Itself(kind string) bool { return kind == Keys }

// Doer is the connector that does a job, for what was chosen: the ID of a connector, builtin.Nobody, builtin.Gone, or "", which is the one
// that the installation has set up, or else the tool that is part of the image, or the first that brings a program or a language. One of
// these whose address nobody has given does nothing. The error is a sentence for an agent or a person, and then nobody does it.
func (s *Shelf) Doer(job, chosen string) (Item, Gift, error) {
	switch {
	case chosen == builtin.Nobody || chosen == "" && Itself(job):
		return Item{}, Gift{}, errors.New("it is switched off")
	case chosen == builtin.Gone:
		return Item{}, Gift{}, errGone
	}
	var does Item
	var with Gift
	for _, it := range s.All() {
		for _, g := range it.Gives {
			if g.Job() != job || chosen != "" && chosen != it.ID {
				continue
			}
			if _, err := fill(g.Address, it.Values); chosen == "" && (err != nil || !it.Given && g.Form != FormImage && g.Release == nil && g.Kit == nil) {
				continue
			}
			if does.ID == "" || before(it, g) > before(does, with) {
				does, with = it, g
			}
		}
	}
	switch {
	case does.ID != "" && does.Is(with):
		return does, with, nil
	case does.ID != "":
		return Item{}, Gift{}, fmt.Errorf("%s is switched off", does.Name)
	case chosen != "":
		return Item{}, Gift{}, errGone
	}
	return Item{}, Gift{}, errors.New("nothing is set up for it")
}

// before is how far in front a connector stands for a job for which nobody was chosen: what the installation has set up, what is switched on,
// what is part of the image. The first of equal ones does it.
func before(it Item, g Gift) (n int) {
	if it.Given {
		n += 4
	} else if g.Form == FormImage {
		n++
	}
	if it.Is(g) {
		n += 2
	}
	return n
}

var errGone = errors.New("what was chosen for it is not there any more")

// CanDo are the connectors that can do a job, switched on or not, in the order of the shelf.
func (s *Shelf) CanDo(job string) (all []Item) {
	for _, it := range s.All() {
		if slices.ContainsFunc(it.Gives, func(g Gift) bool { return g.Job() == job }) {
			all = append(all, it)
		}
	}
	return all
}
