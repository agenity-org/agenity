package connectors

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"

	"github.com/agenity-org/agenity/internal/safety"
)

// SafetyGift looks through the files of each change for what is not safe (docs/adr/0101).
type SafetyGift struct {
	// LooksFor is the part that it does, one of safety.Parts. A tool that does several has a service for each.
	LooksFor string `yaml:"looks_for"`
}

func (g *SafetyGift) check() error {
	if !slices.Contains(safety.Parts, g.LooksFor) {
		return fmt.Errorf("looks_for: %q, want one of %s", g.LooksFor, strings.Join(safety.Parts, ", "))
	}
	return nil
}

func init() {
	for part, built := range safety.Built {
		inImage[Safety+"/"+part] = built.Has
	}
}

// Searcher is who looks for a part of what is not safe, for what was chosen, see Doer.
func (s *Shelf) Searcher(part, chosen string) (d safety.Doer, err error) {
	it, g, err := s.Doer(Safety+"/"+part, chosen)
	if err != nil {
		return d, err
	}
	d = safety.Doer{ID: it.ID, Name: it.Name}
	d.Tool, err = s.searcherOf(it, g)
	return d, err
}

func (s *Shelf) searcherOf(it Item, g Gift) (safety.Tool, error) {
	part := g.Safety.LooksFor
	if g.Form == FormImage {
		tool, _ := safety.Built[part].Of(it.ID) // it is there, see checkGift
		return tool, nil
	}
	at, err := s.called(it, g)
	if errors.Is(err, errUnset) {
		return nil, fmt.Errorf("the address of %s is missing", it.Name)
	}
	if err != nil {
		return nil, err
	}
	if g.By != ByAdapter {
		at.client.Timeout = 0 // a search says itself how long it may take
	}
	return searchService{at, part, it.sum}, nil
}

// searchService is a tool of somebody else that looks for a part: one call with JSON, see docs/PLUGINS.md.
type searchService struct {
	service
	part string
	sum  string // of its connector
}

var _ SafetyService = searchService{}

// mostLooked is how many bytes of files go to it in one call. More of them go in several.
const mostLooked = 8 << 20

// Version changes with its connector: then it looks at every file again.
func (l searchService) Version() (release, rules string) { return l.sum[:min(len(l.sum), 12)], "" }

// lookedAt is a file as it goes there.
type lookedAt struct {
	Name string `json:"name"` // by which it is called in the answer
	Path string `json:"path"` // in the project
	Kind string `json:"kind,omitempty"`
	Text string `json:"text"`
}

func (l searchService) Look(ctx context.Context, w *safety.Work) (all safety.Answer, err error) {
	var some []lookedAt
	size := 0
	sends := func() error {
		if len(some) == 0 {
			return nil
		}
		one, err := l.asked(ctx, some)
		if err != nil {
			return err
		}
		all.Found, all.Libraries = append(all.Found, one.Found...), append(all.Libraries, one.Libraries...)
		for name, why := range one.Unread {
			if all.Unread == nil {
				all.Unread = map[string]string{}
			}
			all.Unread[name] = why
		}
		some, size = nil, 0
		return nil
	}
	err = w.Texts(func(f safety.Given, text []byte) error {
		if size+len(text) > mostLooked {
			if err := sends(); err != nil {
				return err
			}
		}
		some, size = append(some, lookedAt{f.Name, f.Path, f.Kind, string(text)}), size+len(text)
		return nil
	})
	if err == nil {
		err = sends()
	}
	return all, err
}

// asked sends files there. An answer that lacks something is none: nobody says then that all is well.
func (l searchService) asked(ctx context.Context, files []lookedAt) (a safety.Answer, err error) {
	said, err := l.sends(ctx, http.MethodPost, "/look", nil, map[string]any{"looks_for": l.part, "files": files})
	if err != nil {
		if said == nil || slices.Contains([]int{http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound, http.StatusTooManyRequests, http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout}, said.StatusCode) {
			err = safety.NotHere{Err: err, Server: HostOf(l.address)} // that is not for what is in the files
		}
		return a, err
	}
	defer said.Body.Close()
	b, err := io.ReadAll(io.LimitReader(said.Body, 4*answer))
	if err != nil {
		return a, safety.NotHere{Err: fmt.Errorf("%s does not answer", l.name), Server: HostOf(l.address)}
	}
	if a, err = safety.ReadAnswer(l.part, b); err != nil {
		return a, fmt.Errorf("%s answers something that Agenity does not understand: %w", l.name, err)
	}
	return a, nil
}

// Works gives it one small file, to try it.
func (l searchService) Works(ctx context.Context) error {
	one := map[string]lookedAt{
		safety.Secret:   {Path: "try.txt", Text: "There is no password here.\n"},
		safety.Insecure: {Path: "try.py", Text: "def one():\n    return 1\n"},
		safety.Library:  {Path: "package-lock.json", Kind: "npm", Text: `{"name":"try","lockfileVersion":3,"packages":{"":{"name":"try"},"node_modules/left-pad":{"version":"1.3.0"}}}` + "\n"},
	}[l.part]
	one.Name = "try/" + one.Path
	_, err := l.asked(ctx, []lookedAt{one})
	return err
}
