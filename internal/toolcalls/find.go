package toolcalls

import (
	"cmp"
	"context"
	"encoding/json"
	"slices"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/agenity-org/agenity/internal/connectors"
	"github.com/agenity-org/agenity/internal/limits"
)

const (
	mostFound  = 8    // tools for one search
	mostSchema = 4000 // letters of the schema of one of them, where others came too
	mostNames  = 60   // names of tools, where none fits
	mostAbout  = 300  // letters of what its server says of a tool
)

// Found is a tool for an agent.
type Found struct {
	Connector string          `json:"connector"`
	Tool      string          `json:"tool"`
	About     string          `json:"about,omitempty"`
	Asks      bool            `json:"asks_a_person,omitempty"` // its first call waits for a yes
	Arguments json.RawMessage `json:"arguments,omitempty"`
	More      string          `json:"more,omitempty"`
}

// Search is what there is for some words.
type Search struct {
	Tools []Found `json:"tools"`
	// Others are names, with the connector before each: of all when none fits.
	Others []string `json:"others,omitempty"`
	Silent []string `json:"silent,omitempty"` // the servers that did not answer, with the reason
}

// Find looks for tools by words of what an agent wants to do, or by the exact name of one.
func (c *Calls) Find(ctx context.Context, project, words string) Search {
	servers := c.servers(project)
	lists, wrong := make([][]connectors.Tool, len(servers)), make([]error, len(servers))
	var all sync.WaitGroup
	for n, s := range servers {
		all.Go(func() { lists[n], wrong[n] = c.Shelf.ToolsOf(ctx, s.ID) })
	}
	all.Wait()
	is := Search{Tools: []Found{}}
	for n, err := range wrong {
		if err != nil {
			is.Silent = append(is.Silent, servers[n].ID+": "+sentence(err))
		}
	}
	type one struct {
		connectors.Tool
		fits int
	}
	var tools []one
	exact := false
	words = strings.TrimSpace(words)
	for _, t := range slices.Concat(lists...) {
		fits := fit(t, pieces(words))
		if named := strings.EqualFold(words, t.Name) || strings.EqualFold(words, t.Server.ID+" "+t.Name); named {
			exact, fits = true, 1<<20
		}
		tools = append(tools, one{t, fits})
	}
	slices.SortStableFunc(tools, func(a, b one) int {
		return cmp.Or(cmp.Compare(b.fits, a.fits), strings.Compare(a.Server.ID, b.Server.ID), strings.Compare(a.Name, b.Name))
	})
	// The schemas are words from outside like an answer, so the same limit holds for all of them together.
	room := c.Rt.Limit(project, limits.ToolLetters)
	for _, t := range tools {
		if t.fits == 0 && words != "" || exact && t.fits < 1<<20 || len(is.Tools) == mostFound {
			break
		}
		f := Found{Connector: t.Server.ID, Tool: t.Name, About: short(strings.Join(strings.Fields(t.About), " "), mostAbout),
			Asks: !t.Reads && !c.Rt.Rules().MayUse(ctx, project, t.Server.ID, t.Name, t.Sum)}
		switch long := utf8.RuneCount(t.Schema); {
		case long > room && exact:
			f.More = "What it takes is too long to be shown."
		case long > room || long > mostSchema && !exact:
			f.More = "What it takes is long: search for exactly this name to see it."
		default:
			f.Arguments, room = t.Schema, room-long
		}
		is.Tools = append(is.Tools, f)
	}
	if len(is.Tools) == 0 || words == "" {
		for _, t := range tools[len(is.Tools):min(len(tools), mostNames)] {
			is.Others = append(is.Others, t.Server.ID+" "+t.Name)
		}
	}
	return is
}

// pieces are the words of a text, also of a name such as findBoat or find_boat.
func pieces(text string) (all []string) {
	var word strings.Builder
	ends := func() {
		if word.Len() > 0 {
			all = append(all, strings.ToLower(word.String()))
			word.Reset()
		}
	}
	small := false
	for _, r := range text {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) || unicode.IsUpper(r) && small {
			ends()
		}
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			word.WriteRune(r)
		}
		small = unicode.IsLower(r)
	}
	ends()
	return all
}

// fit counts how well a tool fits the words: its name says more than its description, and that more than the name of its service.
func fit(t connectors.Tool, words []string) (sum int) {
	for _, in := range []struct {
		text  string
		count int
	}{{t.Name, 8}, {short(t.About, 4*mostAbout), 2}, {t.Server.Name + " " + t.Server.ID, 1}} {
		its := pieces(in.text)
		for _, w := range words {
			if slices.ContainsFunc(its, func(p string) bool { return alike(p, w) }) {
				sum += in.count
			}
		}
	}
	return sum
}

// alike says whether two words are the same but for their end, as boat and boats.
func alike(a, b string) bool {
	if a == b {
		return true
	}
	if len(a) > len(b) {
		a, b = b, a
	}
	return len(a) >= 4 && len(b)-len(a) <= 3 && strings.HasPrefix(b, a)
}
