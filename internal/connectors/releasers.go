package connectors

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"reflect"
	"regexp"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/agenity-org/agenity/internal/forge"
	"github.com/agenity-org/agenity/internal/safety"
	"github.com/agenity-org/agenity/internal/steps"
	"github.com/agenity-org/agenity/internal/wayout"
)

// ReleaseGift brings a program for the steps that need a key, such as one that lays a version onto a cluster (docs/adr/0101). It runs only in the box of a step that a person has accepted.
type ReleaseGift struct {
	Program ReleaseProgram `yaml:"program"`
	// Steps are proposed to whoever makes a step. Nothing of them runs before a person has read one and accepted it.
	Steps []ReleaseStep `yaml:"steps"`
}

// ReleaseProgram is one release of it, for Linux. It is fetched when a step needs it first.
type ReleaseProgram struct {
	Name    string `yaml:"name"` // as a step calls it, empty: the ID of the service
	Version string `yaml:"version"`
	From    string `yaml:"from"`   // the folder in which Files lie
	Packed  string `yaml:"packed"` // its name in an archive, "" when the file is the program itself
	// Files are by the processor: linux/amd64, linux/arm64.
	Files map[string]ReleaseFile `yaml:"files"`
}

// ReleaseFile is known by its sum, so what comes is what the file of the connector means.
type ReleaseFile struct {
	Name   string `yaml:"name"`
	SHA256 string `yaml:"sha256"`
}

// ReleaseStep is a step that lacks only what a person has to fill in. In the text of a setting {repository} is owner/name of the project,
// {image} the same in small letters, and {registry} where its Git service keeps images. {registry_key} in Key says which key that one takes.
type ReleaseStep struct {
	Title string   `yaml:"title"`
	Key   string   `yaml:"key"` // how one makes a key that can do only this
	Step  stepForm `yaml:"step"`
}

// stepForm is a step with the names that it has in the API, see docs/PLUGINS.md.
type stepForm string

func (f *stepForm) UnmarshalYAML(node *yaml.Node) error {
	var is any
	if err := node.Decode(&is); err != nil {
		return err
	}
	text, err := json.Marshal(is)
	*f = stepForm(text)
	return err
}

var (
	isProgram = regexp.MustCompile(`^[a-z][a-z0-9-]{1,39}$`)
	isVersion = regexp.MustCompile(`^[0-9A-Za-z][0-9A-Za-z.+_-]{0,39}$`)
	isPacked  = regexp.MustCompile(`^[0-9A-Za-z][0-9A-Za-z.+_-]{0,119}$`)
	isSum     = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

func (g *ReleaseGift) check(id string) error {
	g.Program.Name = cmp.Or(g.Program.Name, id)
	p, name := g.Program, g.Program.Name
	from, err := url.Parse(p.From)
	switch {
	case !isProgram.MatchString(name):
		return fmt.Errorf("program: name: %q, want small letters, digits and hyphens, and a letter first", name)
	case !isVersion.MatchString(p.Version):
		return fmt.Errorf("program: version: %q, want one such as 1.4.0", p.Version)
	case err != nil || from.Scheme != "https" || !wayout.IsHost(from.Host) || from.User != nil || from.RawQuery != "" || from.Fragment != "" || !strings.HasSuffix(from.Path, "/"):
		return fmt.Errorf("program: from: %q, want the folder in which its files lie, such as https://get.example.com/releases/", p.From)
	case p.Packed != "" && !isPacked.MatchString(p.Packed):
		return fmt.Errorf("program: packed: %q, want the name that it has in the archive", p.Packed)
	case len(p.Files) == 0:
		return errors.New("program: files: none is there. Want one for linux/amd64, for linux/arm64 or for both")
	}
	for processor, file := range p.Files {
		switch {
		case processor != "linux/amd64" && processor != "linux/arm64":
			return fmt.Errorf("program: files: %q, want linux/amd64 or linux/arm64", processor)
		case !isPacked.MatchString(file.Name):
			return fmt.Errorf("program: files: %s: name: %q is no name of a file", processor, file.Name)
		case !isSum.MatchString(file.SHA256):
			return fmt.Errorf("program: files: %s: sha256: %q, want the 64 digits and letters of its sum", processor, file.SHA256)
		}
	}
	for i, one := range g.Steps {
		if one.Title == "" || one.Key == "" {
			return fmt.Errorf("steps: %d: title and key are what a person reads, both are needed", i+1)
		}
		is, err := one.Step.read()
		if err = cmp.Or(line("title", one.Title, 100), line("key", one.Key, 600), err); err == nil {
			is = filledFor(is, "owner/name", "registry.example.org")
			is.Tools = []string{name}
			err = steps.Template{Step: is}.Check()
		}
		if err != nil {
			return fmt.Errorf("steps: %q: %w", cmp.Or(one.Title, fmt.Sprint(i+1)), err)
		}
	}
	return nil
}

// read is the step. What a person or Agenity says, such as where a key comes from, is no part of it.
func (f stepForm) read() (is steps.Step, err error) {
	d := json.NewDecoder(strings.NewReader(string(f)))
	d.DisallowUnknownFields()
	if err := d.Decode(&is); err != nil {
		return is, fmt.Errorf("step: %w", err)
	}
	own := steps.Step{Name: is.Name, Does: is.Does, Program: steps.Program{Text: is.Program.Text}, Values: is.Values, Settings: is.Settings, Keys: slices.Clone(is.Keys),
		Hosts: is.Hosts, Work: is.Work, Place: is.Place, Minutes: is.Minutes, Undoes: is.Undoes, Back: is.Back}
	for i := range own.Keys {
		own.Keys[i].From = steps.Source{}
	}
	if !reflect.DeepEqual(own, is) {
		return is, errors.New("step: it has name, does, program: text, values, settings, keys, hosts, work, place, minutes, undoes and back. The rest a person says, or Agenity")
	}
	return is, nil
}

// releases are the names of the programs that the connectors bring, each once, in the order of the shelf.
func (s *Shelf) releases() (names []string) {
	for _, it := range s.All() {
		for _, g := range it.Gives {
			if g.Release != nil && !slices.Contains(names, g.Release.Program.Name) {
				names = append(names, g.Release.Program.Name)
			}
		}
	}
	return names
}

// ReleaseTools are these programs for a project. chosen says who was chosen to bring one, see Doer.
func (s *Shelf) ReleaseTools(chosen func(job string) string) (all []steps.Tool) {
	for _, name := range s.releases() {
		is := steps.Tool{Name: name}
		if it, g, err := s.Doer(Release+"/"+name, chosen(Release+"/"+name)); err != nil {
			is.Off = err.Error()
		} else {
			is.Sum = g.Release.Program.sum(it)
		}
		all = append(all, is)
	}
	return all
}

// ReleaseProgram is one of them, to be fetched.
func (s *Shelf) ReleaseProgram(name, chosen string) (safety.Program, error) {
	it, g, err := s.Doer(Release+"/"+name, chosen)
	if err != nil {
		return safety.Program{}, fmt.Errorf("the step needs the program %s, and %w", name, err)
	}
	p := g.Release.Program
	is := safety.Program{Name: name, Version: p.Version, From: p.From, Packed: p.Packed, Files: map[string][2]string{}}
	if sum := p.sum(it); sum != "" { // so that it never lies in the folder of another one with its name
		is.Version += "-" + sum[:12]
	}
	for processor, file := range p.Files {
		is.Files[processor] = [2]string{file.Name, file.SHA256}
	}
	return is, nil
}

// sum is of the program alone, whatever else changes in its connector. One that comes with Agenity has none: a step that a person has accepted
// goes on with the next release of it.
func (p ReleaseProgram) sum(it Item) string {
	if it.Origin == BuiltIn {
		return ""
	}
	text, _ := json.Marshal(struct {
		Packed string
		Files  map[string]ReleaseFile
	}{p.Packed, p.Files})
	sum := sha256.Sum256(text)
	return hex.EncodeToString(sum[:])
}

// ReleaseSteps are the steps that the connectors propose for a project, of those programs that it can have now.
func (s *Shelf) ReleaseSteps(repo string, chosen func(job string) string) (all []steps.Template) {
	path := steps.PathOf(repo)
	registry, key := registryOf(repo)
	for _, name := range s.releases() {
		_, g, err := s.Doer(Release+"/"+name, chosen(Release+"/"+name))
		if err != nil {
			continue
		}
		for _, one := range g.Release.Steps {
			is, err := one.Step.read()
			if err != nil {
				continue // it was read when the connector came, see check
			}
			is = filledFor(is, path, registry)
			is.Tools = []string{name}
			all = append(all, steps.Template{Title: one.Title, Key: strings.TrimSpace(strings.ReplaceAll(one.Key, "{registry_key}", key)), Step: is})
		}
	}
	return all
}

// filledFor is the step for a project: path is its owner/name.
func filledFor(is steps.Step, path, registry string) steps.Step {
	text := strings.NewReplacer("{repository}", path, "{image}", strings.ToLower(path), "{registry}", registry)
	for i := range is.Settings {
		is.Settings[i].Text = text.Replace(is.Settings[i].Text)
	}
	return is
}

// registryOf is where the Git service of a project keeps images, and which key it takes. "" when it says nothing: a person fills it in.
func registryOf(repo string) (address, key string) {
	u, err := url.Parse(repo)
	if err != nil {
		return "", ""
	}
	its, _ := forge.Of(forge.At(u.Host))
	return its.Registry.Address, its.Registry.Key
}
