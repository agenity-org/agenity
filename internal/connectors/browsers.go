package connectors

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"

	"github.com/agenity-org/agenity/internal/browsers"
	"github.com/agenity-org/agenity/internal/steps"
)

// BrowserGift has the browsers that the tests of projects drive (docs/adr/0104). Agenity reads here how a project names the version that it
// needs. Which files that version is, the tool says, and Agenity fetches them.
type BrowserGift struct {
	browsers.Known `yaml:",inline"`
}

var (
	aFile = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._-]{0,60}$`)
	// aVariable is one that the tests of a project can get from a connector. Those after it decide how a program runs or are of Agenity.
	aVariable = regexp.MustCompile(`^[A-Z][A-Z0-9_]{1,59}$`)
	noneOfIts = regexp.MustCompile(`^(?:NODE_.*|NPM_.*|PYTHON.*|RUBY.*|PERL.*|JAVA_.*|GO[A-Z]*|DISPLAY|XAUTHORITY|AGENITY_.*|CHEPHERD_.*)$`)
)

const (
	mostOfOne   = 20  // files, addresses or names in one list
	mostPattern = 300 // signs of a regular expression
)

func (b *BrowserGift) check(fields map[string]bool) error {
	switch {
	case b.Has == "":
		return errors.New("has: want the name of the browser that it brings, such as Chromium")
	case len(b.Version) == 0 || len(b.Version) > mostOfOne:
		return fmt.Errorf("version: want 1 to %d kinds of files in which a project names the version", mostOfOne)
	case len(b.From) == 0 || len(b.From) > mostOfOne:
		return fmt.Errorf("from: want 1 to %d addresses below which its files lie. Nothing is fetched from anywhere else", mostOfOne)
	case len(b.Sets) > mostOfOne || len(b.Others) > mostOfOne:
		return fmt.Errorf("sets and others have at most %d lines each", mostOfOne)
	case strings.Contains(b.Libraries, "`"):
		return errors.New("libraries: want one command, without a `")
	}
	if err := cmp.Or(line("has", b.Has, 40), oneAlphabet(b.Has), line("libraries", b.Libraries, 120)); err != nil {
		return err
	}
	for _, one := range b.Version {
		if len(one.Files) == 0 || len(one.Files) > mostOfOne {
			return fmt.Errorf("version: files: want 1 to %d names", mostOfOne)
		}
		for _, name := range one.Files {
			if !aFile.MatchString(name) {
				return fmt.Errorf("version: files: %q is no name of a file. It can lie in any folder of a project", name)
			}
		}
		if is, err := pattern1("version: words", one.Words); err != nil {
			return err
		} else if is == nil || is.NumSubexp() != 1 {
			return errors.New("version: words: want a regular expression with one group, which is the version")
		}
	}
	for _, from := range b.From {
		for _, in := range inBraces.FindAllStringSubmatch(from, -1) {
			if !fields[in[1]] {
				return fmt.Errorf("from: {%s} is no field of asks, or a secret one", in[1])
			}
		}
		if err := cmp.Or(line("from", from, 200), addressWith(from)); err != nil {
			return fmt.Errorf("from: %w", err)
		}
		if !strings.HasSuffix(from, "/") || strings.ContainsAny(from, "?#") || strings.Contains(from, "/../") {
			return fmt.Errorf("from: %q, want the folder below which its files lie, such as https://get.example.com/browsers/", from)
		}
	}
	for name, is := range b.Sets {
		if !aVariable.MatchString(name) || noneOfIts.MatchString(name) || steps.IsOurs(name) {
			return fmt.Errorf("sets: %q is no variable that the tests can get from it", name)
		}
		if err := line("sets: "+name, is, 200); err != nil {
			return err
		}
		if of := inBraces.FindString(strings.ReplaceAll(is, "{folder}", "")); of != "" {
			return fmt.Errorf("sets: %s: %s is nothing that Agenity knows here. It knows {folder}, where the browser lies", name, of)
		}
	}
	for name, words := range b.Others {
		if err := cmp.Or(line("others", name, 40), oneAlphabet(name)); err != nil {
			return err
		}
		if is, err := pattern1("others: "+name, words); err != nil {
			return err
		} else if is == nil || name == "" {
			return fmt.Errorf("others: %q: want the name of a browser, and the words by which tests say that they miss it", name)
		}
	}
	for name, words := range map[string]browsers.Words{"browser": b.Lacks.Browser, "libraries": b.Lacks.Libraries, "display": b.Lacks.Display} {
		if _, err := pattern1("lacks: "+name, words); err != nil {
			return err
		}
	}
	return nil
}

// pattern1 is a regular expression in a file, nil for none.
func pattern1(what string, words browsers.Words) (*regexp.Regexp, error) {
	if words == "" {
		return nil, nil
	}
	if err := line(what, string(words), mostPattern); err != nil {
		return nil, err
	}
	is, err := regexp.Compile(string(words))
	if err != nil {
		return nil, fmt.Errorf("%s: %q is no regular expression as Go has them", what, words)
	}
	return is, nil
}

// Browsers is who has the browsers for the tests, for what was chosen, see Doer.
func (s *Shelf) Browsers(chosen string) (c browsers.Choice) {
	it, g, err := s.Doer(Browser, chosen)
	if err == nil {
		c.By, err = s.browserOf(it, g)
	}
	if err != nil {
		c.By, c.Why = browsers.By{}, err.Error()
	}
	for _, it := range s.CanDo(Browser) {
		if it.ID == c.By.ID {
			continue
		}
		i := slices.IndexFunc(it.Gives, func(g Gift) bool { return g.Browser != nil })
		c.Others = append(c.Others, browsers.By{ID: it.ID, Name: it.Name, Known: it.Gives[i].Browser.Known})
	}
	return c
}

func (s *Shelf) browserOf(it Item, g Gift) (by browsers.By, err error) {
	by = browsers.By{ID: it.ID, Name: it.Name, Known: g.Browser.Known}
	if it.Origin != BuiltIn && len(it.sum) > 12 {
		by.Mark = it.sum[:12] // another version of it can name other files
	}
	typed := map[string]string{}
	for field, is := range it.Values {
		typed[field] = strings.TrimRight(strings.TrimSpace(is), "/")
	}
	by.From = nil
	for _, from := range g.Browser.From {
		if from, err = fill(from, typed); err != nil {
			return by, fmt.Errorf("the address of %s is missing", it.Name)
		}
		by.From = append(by.From, from)
	}
	if g.Form == FormImage {
		by.Tool, _ = browsers.Built.Of(it.ID) // it is there, see checkGift
		return by, nil
	}
	at, err := s.called(it, g)
	if errors.Is(err, errUnset) {
		return by, fmt.Errorf("the address of %s is missing", it.Name)
	}
	by.Tool = browserService{at}
	return by, err
}

// browserService is a tool of somebody else that says which files a browser is: one call with JSON, see docs/PLUGINS.md.
type browserService struct{ service }

var _ BrowserService = browserService{}

func (b browserService) Files(ctx context.Context, _ browsers.Reads, version, processor string) ([]browsers.File, error) {
	var a struct{ Files []browsers.File }
	_, err := b.asks(ctx, http.MethodPost, "/files", nil, map[string]string{"version": version, "processor": processor}, &a)
	return a.Files, err
}

// tryBrowser asks for the files of the newest version, which is the one without a name, and fetches none.
func (s *Shelf) tryBrowser(ctx context.Context, it Item, g Gift) (string, error) {
	by, err := s.browserOf(it, g)
	if err != nil {
		return "", err
	}
	if g.Form == FormImage {
		return "It is part of Agenity. A browser is fetched when a project needs it.", nil
	}
	files, err := by.Tool.Files(ctx, nil, "", "amd64")
	if err == nil {
		err = by.Usable(files)
	}
	return fmt.Sprintf("It names %s for its newest %s.", count(len(files), "file", "files"), by.Has), err
}
