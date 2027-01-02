package kits

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// Own is a language that somebody describes in a file, without a line of code here. Its fields stand in docs/PLUGINS.md.
type Own struct {
	Part     string                `yaml:"part" json:"part"`
	Says     string                `yaml:"says" json:"says,omitempty"`
	Projects []string              `yaml:"projects" json:"projects,omitempty"`
	Packages []string              `yaml:"packages" json:"packages,omitempty"` // empty: Projects
	Endings  []string              `yaml:"endings" json:"endings,omitempty"`
	Tests    []string              `yaml:"tests" json:"tests,omitempty"`     // files with tests, as patterns
	Decides  []string              `yaml:"decides" json:"decides,omitempty"` // files that decide what the check says, as patterns
	Tools    []OwnTool             `yaml:"tools" json:"tools,omitempty"`
	Locks    []string              `yaml:"locks" json:"locks,omitempty"`
	Hosts    []string              `yaml:"hosts" json:"hosts,omitempty"`
	Keeps    map[string]string     `yaml:"keeps" json:"keeps,omitempty"` // a variable, and the folder that it names among what is kept
	Commands map[string]OwnCommand `yaml:"commands" json:"commands,omitempty"`
	Reports  []OwnReport           `yaml:"reports" json:"reports,omitempty"`
}

type OwnTool struct {
	Name    string   `yaml:"name" json:"name"`
	Version string   `yaml:"version" json:"version"`
	Named   []string `yaml:"named" json:"named,omitempty"` // files in which a project says its own version
}

type OwnCommand struct {
	Run     []string `yaml:"run" json:"run"`
	Needs   string   `yaml:"needs" json:"needs,omitempty"`
	Sources []string `yaml:"sources" json:"sources,omitempty"`
	Outputs []string `yaml:"outputs" json:"outputs,omitempty"`
}

// OwnReport is a file that the check writes, below the folder of a package.
type OwnReport struct {
	File string `yaml:"file" json:"file,omitempty"` // "" for what the check says itself
	Form string `yaml:"form" json:"form"`
	Tool string `yaml:"tool" json:"tool,omitempty"` // who writes it, empty: the language
}

// The forms of a report.
const (
	FormJUnit     = "junit"
	FormSARIF     = "sarif"
	FormTAP       = "tap"
	FormLcov      = "lcov"
	FormCobertura = "cobertura"
	FormOwn       = "own" // the service of its connector reads it
)

var (
	wents  = map[string]func(tool string, text []byte) (Went, error){FormJUnit: JUnit, FormSARIF: SARIF, FormTAP: TAP}
	lineds = map[string]func(text []byte, ran LineRan){FormLcov: Lcov, FormCobertura: Cobertura}
	// Forms are all of them.
	Forms = []string{FormJUnit, FormSARIF, FormTAP, FormLcov, FormCobertura, FormOwn}
	// usual are the commands that a language can bring. Where a project is deployed, and how one goes back, only the project knows.
	usual = []string{"setup", "check:fast", "check", "walk", "build"}
)

// IsReadBySomebody says whether its own service reads one of its reports.
func (o Own) IsReadBySomebody() bool {
	return slices.ContainsFunc(o.Reports, func(one OwnReport) bool { return one.Form == FormOwn })
}

// IsOnlyAPart says whether nothing but the part is said.
func (o Own) IsOnlyAPart() bool {
	return o.Says == "" && len(o.Commands)+len(o.Keeps) == 0 && len(o.Projects)+len(o.Packages)+len(o.Endings)+len(o.Tests)+len(o.Decides)+len(o.Tools)+len(o.Locks)+len(o.Hosts)+len(o.Reports) == 0
}

const mostOfOwn = 40 // entries of a list

var (
	isTool     = regexp.MustCompile(`^[A-Za-z0-9][\w.@:+/-]{0,59}$`)
	isVersion  = regexp.MustCompile(`^[0-9A-Za-z][\w.+-]{0,39}$`)
	isEnding   = regexp.MustCompile(`^\.[a-z0-9]{1,12}$`)
	isBase     = regexp.MustCompile(`^[\w.@+-]{1,80}$`)
	isPath     = regexp.MustCompile(`^[\w.@+*?-]+(/[\w.@+*?-]+)*$`)
	isVariable = regexp.MustCompile(`^[A-Z][A-Z0-9_]{1,39}$`)
	isFolder   = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,39}$`)
	notTheirs  = regexp.MustCompile(`^(PATH|HOME|SHELL|TMPDIR|USER|LD_.*|DYLD_.*|GIT_.*|AGENITY_.*|CHEPHERD_.*|.*_PROXY)$`) // what a box itself says
)

// Check says what is wrong with it. Whoever calls it looks at Part and Hosts.
func (o Own) Check() error {
	if len(o.Projects) == 0 {
		return errors.New("projects: none is there. Want the files at the top of a repository by which one knows such a project")
	}
	for _, some := range []struct {
		what string
		all  []string
		is   *regexp.Regexp
		want string
	}{
		{"projects", o.Projects, isBase, "the name of a file"}, {"packages", o.Packages, isBase, "the name of a file"}, {"locks", o.Locks, isBase, "the name of a file"},
		{"endings", o.Endings, isEnding, "one such as .ex"}, {"tests", o.Tests, isPath, "a name such as *_test.exs or tests/*.exs"}, {"decides", o.Decides, isPath, "a name such as .credo.exs or config/*.exs"},
		{"hosts", o.Hosts, isBase, "the name of a host"},
	} {
		if len(some.all) > mostOfOwn {
			return fmt.Errorf("%s: %d, want at most %d", some.what, len(some.all), mostOfOwn)
		}
		for _, one := range some.all {
			if !some.is.MatchString(one) || some.is != isEnding && (one == "." || slices.Contains(strings.Split(one, "/"), "..")) {
				return fmt.Errorf("%s: %q, want %s", some.what, one, some.want)
			}
		}
	}
	if err := inALine("says", o.Says, 80); err != nil {
		return err
	}
	for _, one := range o.Tools {
		if !isTool.MatchString(one.Name) || !isVersion.MatchString(one.Version) {
			return fmt.Errorf("tools: %q %q, want a name such as elixir and a version such as 1.19", one.Name, one.Version)
		}
		if i := slices.IndexFunc(one.Named, func(name string) bool { return !isBase.MatchString(name) }); i >= 0 {
			return fmt.Errorf("tools: %s: named: %q, want the name of a file", one.Name, one.Named[i])
		}
	}
	for name, folder := range o.Keeps {
		if !isVariable.MatchString(name) || notTheirs.MatchString(name) || !isFolder.MatchString(folder) {
			return fmt.Errorf("keeps: %s: %s, want a variable of its programs that names a folder, such as HEX_HOME: hex", name, folder)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(o.Commands)) {
		one := o.Commands[name]
		switch {
		case !slices.Contains(usual, name):
			return fmt.Errorf("commands: %q, want one of %s. Where a project is put, and how one goes back, it says itself", name, strings.Join(usual, ", "))
		case len(one.Run) == 0 || len(one.Run) > mostOfOwn:
			return fmt.Errorf("commands: %s: run has %d lines, want 1 to %d", name, len(one.Run), mostOfOwn)
		case one.Needs != "" && (one.Needs == name || o.Commands[one.Needs].Run == nil):
			return fmt.Errorf("commands: %s: needs: %q is none of its other commands", name, one.Needs)
		}
		for _, line := range slices.Concat(one.Run, one.Sources, one.Outputs) {
			if err := cmp.Or(inALine("commands: "+name, line, 500), notEmpty("commands: "+name, line)); err != nil {
				return err
			}
		}
	}
	for _, one := range o.Reports {
		switch {
		case !slices.Contains(Forms, one.Form):
			return fmt.Errorf("reports: form: %q, want one of %s", one.Form, strings.Join(Forms, ", "))
		case one.File == "" && one.Form != FormTAP:
			return fmt.Errorf("reports: %s: file is missing. Only %s can also stand in what the check says", one.Form, FormTAP)
		case one.File != "" && (!isPath.MatchString(one.File) || strings.ContainsAny(one.File, "*?") || path.Clean(one.File) != one.File || strings.HasPrefix(one.File, "..")):
			return fmt.Errorf("reports: file: %q, want its place in the folder of the project, such as reports/junit.xml", one.File)
		case one.Tool != "" && !isTool.MatchString(one.Tool):
			return fmt.Errorf("reports: tool: %q, want the name of a program", one.Tool)
		}
	}
	if len(o.Reports) > 10 {
		return fmt.Errorf("reports: %d, want at most 10", len(o.Reports))
	}
	return nil
}

func inALine(what, text string, most int) error {
	if len([]rune(text)) > most {
		return fmt.Errorf("%s: %q is longer than %d signs", what, string([]rune(text)[:40])+"…", most)
	}
	if strings.ContainsFunc(text, func(r rune) bool { return !unicode.IsPrint(r) }) {
		return fmt.Errorf("%s: %q has a sign in it that nobody sees. Give each line an entry of its own", what, text)
	}
	return nil
}

func notEmpty(what, text string) error {
	if strings.TrimSpace(text) == "" {
		return fmt.Errorf("%s: a line of it is empty", what)
	}
	return nil
}

// rankOfOwn is after those that are part of the image: what Agenity knows better goes first.
const rankOfOwn = 90

// Kit is what Agenity does with it. asks reads a report with the service of its connector.
func (o Own) Kit(asks func(ctx context.Context, report OwnReport, text []byte) (Went, error)) *Kit {
	k := &Kit{Part: o.Part, Says: o.Says, Rank: rankOfOwn, Own: &o,
		Projects: o.Projects, Packages: o.Packages, Endings: o.Endings, Locks: o.Locks, Hosts: o.Hosts, More: anyOf(o.Tests)}
	if len(k.Packages) == 0 {
		k.Packages = o.Projects
	}
	for _, one := range o.Tools {
		k.Tools = append(k.Tools, Tool{Name: one.Name, Version: one.Version, Named: one.Named})
	}
	if len(o.Commands) > 0 {
		all := map[string]Command{}
		for name, one := range o.Commands {
			all[name] = Command{Run: one.Run, Needs: one.Needs, Sources: one.Sources, Outputs: one.Outputs}
		}
		k.Commands = func(Place) map[string]Command { return maps.Clone(all) }
	}
	if len(o.Keeps) > 0 {
		k.Keeps = func(folder string) (all []string) {
			for _, name := range slices.Sorted(maps.Keys(o.Keeps)) {
				all = append(all, name+"="+folder+"/"+o.Part+"-"+o.Keeps[name])
			}
			return all
		}
	}
	if like := anyOf(o.Decides); like != nil {
		k.Decides = []Decides{{Files: like, Newly: InPlace}}
	}
	for _, one := range o.Reports {
		tool := cmp.Or(one.Tool, o.Part)
		if reads := lineds[one.Form]; reads != nil {
			k.Reports = append(k.Reports, Report{Name: one.File, Tool: tool, Read: reads})
			continue
		}
		reads := func(ctx context.Context, text []byte) (Went, error) { return asks(ctx, one, text) }
		if form := wents[one.Form]; form != nil {
			reads = func(_ context.Context, text []byte) (Went, error) { return form(tool, text) }
		} else if asks == nil {
			continue
		}
		k.Results = append(k.Results, Result{Name: one.File, Read: reads})
	}
	return k
}

// anyOf finds the files that one of these patterns means. One without a folder is a name in every folder.
func anyOf(patterns []string) *regexp.Regexp {
	if len(patterns) == 0 {
		return nil
	}
	var all []string
	for _, one := range patterns {
		like := strings.NewReplacer(`\*\*/`, `(?:.*/)?`, `\*`, `[^/]*`, `\?`, `[^/]`).Replace(regexp.QuoteMeta(one))
		if !strings.Contains(one, "/") {
			like = `(?:.*/)?` + like
		}
		all = append(all, like)
	}
	return regexp.MustCompile(`^(?:` + strings.Join(all, "|") + `)$`)
}
