package connectors

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"slices"

	"github.com/agenity-org/agenity/internal/kits"
	"github.com/agenity-org/agenity/internal/wayout"
)

// KitGift is how a project is built and tested: in one language, with one runner, or by the program that runs the commands of all of them
// (docs/adr/0103). Each of these is a part with a choice of its own. For a tool of the image nothing but the part stands in the file: the rest is code.
type KitGift struct {
	kits.Own `yaml:",inline"` // part: such as go, or kits.Starts
}

var isPart = regexp.MustCompile(`^[a-z][a-z0-9-]{1,29}$`)

func (g *KitGift) check(form string) error {
	switch {
	case !isPart.MatchString(g.Part):
		return fmt.Errorf("part: %q, want the language in small letters, such as elixir", g.Part)
	case form == FormImage && !g.IsOnlyAPart():
		return fmt.Errorf("for a tool that is part of Agenity (form: %s) only the part stands here", FormImage)
	case form == FormImage:
		return nil
	case g.Part == kits.Starts:
		return fmt.Errorf("part: %s is the program that runs the commands of every project, and that one is part of Agenity. A file says how it is for a language", kits.Starts)
	case form == FormCommands && g.IsReadBySomebody():
		return fmt.Errorf("reports: with form: %s the service of this connector reads them, so the form of the service is %s", kits.FormOwn, FormJSON)
	case form == FormJSON && !g.IsReadBySomebody():
		return fmt.Errorf("reports: none has form: %s, so there is nothing to ask. Without that the form of the service is %s", kits.FormOwn, FormCommands)
	}
	for _, host := range g.Hosts {
		if !wayout.IsHost(host) {
			return fmt.Errorf("hosts: %q is no name of a host on the internet. Write it like repo.example.org, without a port, a path or a star", host)
		}
	}
	return g.Own.Check()
}

// kitParts are the parts that connectors bring, each once: who runs the commands first, and then in the order of the shelf.
func (s *Shelf) kitParts() []string {
	parts := []string{kits.Starts}
	for _, it := range s.All() {
		for _, g := range it.Gives {
			if g.Kit != nil && !slices.Contains(parts, g.Kit.Part) {
				parts = append(parts, g.Kit.Part)
			}
		}
	}
	return parts
}

// Language is what people call such a part, as the connector says it that is part of the image, or else the first. "" for who runs the commands.
func (s *Shelf) Language(job string) (name string) {
	if job == Kit+"/"+kits.Starts {
		return ""
	}
	for _, it := range s.CanDo(job) {
		for _, g := range it.Gives {
			if g.Kit != nil && g.Job() == job && (name == "" || g.Form == FormImage) {
				name = cmp.Or(g.Kit.Says, g.Name)
			}
		}
	}
	return name
}

// Kits are those of a project. chosen says who was chosen for a part, see Doer. A part for which nobody is there is left out, and what belongs to
// it is not done.
func (s *Shelf) Kits(chosen func(job string) string) kits.Set {
	var all []*kits.Kit
	for _, part := range s.kitParts() {
		job := Kit + "/" + part
		it, g, err := s.Doer(job, chosen(job))
		if err != nil {
			continue
		}
		if g.Form == FormImage {
			one, _ := kits.Built.Of(it.ID) // it is there, see checkGift
			all = append(all, one)
			continue
		}
		all = append(all, g.Kit.Kit(func(ctx context.Context, report kits.OwnReport, text []byte) (kits.Went, error) {
			return s.reads(ctx, it, g, report, text)
		}))
	}
	return kits.Of(all...)
}

// reads asks the service of a connector what stands in a report of a check: one call with JSON, see docs/PLUGINS.md.
func (s *Shelf) reads(ctx context.Context, it Item, g Gift, report kits.OwnReport, text []byte) (went kits.Went, err error) {
	at, err := s.called(it, g)
	if errors.Is(err, errUnset) {
		return went, fmt.Errorf("the address of %s is missing", it.Name)
	}
	if err != nil {
		return went, err
	}
	said, err := at.sends(ctx, http.MethodPost, "/read", nil, map[string]any{"part": g.Kit.Part, "file": report.File, "text": string(text)})
	if err != nil {
		return went, err
	}
	defer said.Body.Close()
	b, err := io.ReadAll(io.LimitReader(said.Body, answer))
	if err != nil {
		return went, fmt.Errorf("%s does not answer", it.Name)
	}
	var is kits.Answer
	if err = json.Unmarshal(b, &is); err == nil {
		tool := report.Tool
		if tool == "" {
			tool = g.Kit.Part
		}
		went, err = is.Went(tool)
	}
	if err != nil {
		return went, fmt.Errorf("%s answers something that Agenity does not understand: %w", it.Name, err)
	}
	return went, nil
}

// readsWell gives it an empty report, to try it: it says then that no test is in it.
func (s *Shelf) readsWell(ctx context.Context, it Item, g Gift) error {
	at := slices.IndexFunc(g.Kit.Reports, func(one kits.OwnReport) bool { return one.Form == kits.FormOwn })
	_, err := s.reads(ctx, it, g, g.Kit.Reports[at], nil)
	return err
}
