package connectors

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/builtin"
	"github.com/agenity-org/agenity/internal/forge"
	"github.com/agenity-org/agenity/internal/steps"
)

const (
	aSum      = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	hillsLift = `kind: release
    program: {name: lift, version: 1.2.0, from: "https://get.example.com/lift/1.2.0/", packed: lift, files: {linux/amd64: {name: lift-amd64.tar.gz, sha256: ` + aSum + `}, linux/arm64: {name: lift-arm64.tar.gz, sha256: ` + aSum + `}}}
    steps:
      - title: Lift a version
        key: 'An account that can only lift. {registry_key}'
        step:
          name: lift-version
          does: 'Lifts {IMAGE} up to {TARGET}.'
          program:
            text: |
              set -euo pipefail
              lift "$TARGET" "$REGISTRY/$IMAGE:$APP_VERSION" --token "$TOKEN"
          values: [{name: APP_VERSION, about: The version, kind: version}]
          settings:
            - {name: TARGET, about: Where it goes}
            - {name: REGISTRY, about: The registry, text: '{registry}'}
            - {name: IMAGE, about: Its name there, text: '{image}'}
            - {name: REPOSITORY, about: The project, text: '{repository}'}
          keys: [{name: TOKEN, about: Lifts}]
          hosts: ['{TARGET}']
          place: '{TARGET}'
          minutes: 5`
)

func nobodyChosen(string) string { return "" }

// A connector brings a program for the steps that need a key, and no line of Agenity knows it.
func TestAProgramForSteps(t *testing.T) {
	alone(t)
	s, _ := added(t, hills(hillsLift, ""), nil)
	of := func(chosen string) steps.Tool {
		all := s.ReleaseTools(func(job string) string {
			if job == "release/lift" {
				return chosen
			}
			return ""
		})
		for _, one := range all {
			if one.Name != "lift" && (one.Sum != "" || one.Off != "") || one.Name == "lift" && one.Off == "" && one.Sum == "" {
				t.Errorf("only what did not come with Agenity has a sum: %+v", one)
			}
		}
		return all[slices.IndexFunc(all, func(is steps.Tool) bool { return is.Name == "lift" })]
	}
	first := of("")
	if first.Off != "" || of("hills") != first || of(builtin.Nobody).Off != "it is switched off" || of("moor").Off == "" {
		t.Errorf("%+v, chosen %+v, nobody %+v", first, of("hills"), of(builtin.Nobody))
	}
	is, err := s.ReleaseProgram("lift", "")
	if err != nil || is.Name != "lift" || is.Version != "1.2.0-"+first.Sum[:12] || is.From != "https://get.example.com/lift/1.2.0/" || is.Packed != "lift" || is.Files["linux/arm64"] != [2]string{"lift-arm64.tar.gz", aSum} {
		t.Errorf("%+v %v", is, err)
	}
	if _, err = s.ReleaseProgram("lift", builtin.Nobody); err == nil || err.Error() != "the step needs the program lift, and it is switched off" {
		t.Errorf("switched off: %v", err)
	}

	proposed := func(chosen func(string) string) (is steps.Template, there bool) {
		for _, one := range s.ReleaseSteps("https://git.example.org/Ada/Shop.git", chosen) {
			if one.Step.Name == "lift-version" {
				return one, true
			}
		}
		return is, false
	}
	one, there := proposed(nobodyChosen)
	settings := map[string]string{}
	for _, its := range one.Step.Settings {
		settings[its.Name] = its.Text
	}
	if !there || one.Key != "An account that can only lift." || !slices.Equal(one.Step.Tools, []string{"lift"}) || settings["IMAGE"] != "ada/shop" || settings["REPOSITORY"] != "Ada/Shop" || settings["REGISTRY"] != "" || settings["TARGET"] != "" {
		t.Errorf("the step that it proposes: %v %+v", there, one)
	}
	if _, there = proposed(func(string) string { return builtin.Nobody }); there {
		t.Error("it proposes a step whose program nobody brings")
	}

	// The program decides which one it is, and not the words around it.
	other, _ := added(t, hills(hillsLift, "page: https://hills.example.com\n"), nil)
	if sum := other.ReleaseTools(nobodyChosen); !slices.ContainsFunc(sum, func(is steps.Tool) bool { return is == first }) {
		t.Errorf("with another page it is another program: %+v", sum)
	}
	other, _ = added(t, hills(strings.Replace(hillsLift, aSum, strings.ToLower(strings.Repeat("F", 64)), 1), ""), nil)
	if sum := other.ReleaseTools(nobodyChosen); slices.ContainsFunc(sum, func(is steps.Tool) bool { return is == first }) {
		t.Error("another file is the same program")
	}
}

// Two bring a program with one name: it is there once, and the one that is chosen brings it.
func TestTwoBringOneProgram(t *testing.T) {
	alone(t)
	s, _ := added(t, hills(hillsLift, ""), nil)
	moor := hills(strings.Replace(hillsLift, "version: 1.2.0", "version: 2.0.0", 1), "")
	moor[FileName] = []byte(strings.NewReplacer("id: hills", "id: moor", "name: Hills", "name: Moor").Replace(string(moor[FileName])))
	it, err := s.Read(moor, nil, nil)
	if err == nil {
		err = s.Yes(it, "its folder", "anna")
	}
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, name := range s.releases() {
		if name == "lift" {
			n++
		}
	}
	first, _ := s.ReleaseProgram("lift", "")
	second, err := s.ReleaseProgram("lift", "moor")
	if n != 1 || !strings.HasPrefix(first.Version, "1.2.0-") || !strings.HasPrefix(second.Version, "2.0.0-") || err != nil {
		t.Errorf("%d times, %s and %s, %v", n, first.Version, second.Version, err)
	}
}

// What a connector proposes is a whole step once a person has filled it in, short enough to be read, and asks for nothing that it does not use.
func TestEachProposedStepIsAStep(t *testing.T) {
	alone(t)
	s, _ := added(t, hills(hillsLift, ""), nil)
	all := steps.Templates("https://git.example.org/Ada/Shop", s.ReleaseSteps("https://git.example.org/Ada/Shop", nobodyChosen)...)
	names := map[string]bool{}
	for _, one := range all {
		is := one.Step
		if err := one.Check(); err != nil || one.Key == "" || one.Title == "" {
			t.Errorf("%s: %v %+v", is.Name, err, one)
		}
		if n := strings.Count(is.Program.Text, "\n"); n > 25 || !strings.Contains(is.Program.Text, "set -euo pipefail") {
			t.Errorf("%s has %d lines: nobody reads that in a minute", is.Name, n)
		}
		for _, v := range is.Values { // else a person is asked for something that nobody uses
			if !strings.Contains(is.Program.Text, "$"+v.Name) && !(v.Kind == steps.Commit && is.Work != nil) {
				t.Errorf("%s does not use %s", is.Name, v.Name)
			}
		}
		for _, k := range is.Keys {
			if k.Name != "KUBECONFIG" && !strings.Contains(is.Program.Text, "$"+k.Name) {
				t.Errorf("%s does not use %s", is.Name, k.Name)
			}
		}
		if is.Undoes != "" && !names[is.Undoes] {
			t.Errorf("%s undoes %s, which is not there", is.Name, is.Undoes)
		}
		names[is.Name] = true
	}
	if len(names) != len(all) || !names["lift-version"] || !names["run-on-server"] {
		t.Errorf("%d steps with the names %v", len(all), names)
	}
}

// The registry that a step proposes is the one that the Git service of the project says.
func TestTheRegistryOfTheGitService(t *testing.T) {
	alone(t)
	s, _ := added(t, hills(hillsLift, ""), nil)
	n := 0
	for _, its := range forge.All() {
		if its.Registry.Address == "" {
			continue
		}
		n++
		all := s.ReleaseSteps("https://"+its.Hosts[0]+"/ada/shop", nobodyChosen)
		one := all[slices.IndexFunc(all, func(is steps.Template) bool { return is.Step.Name == "lift-version" })]
		if one.Step.Settings[1].Text != its.Registry.Address || one.Key != "An account that can only lift. "+its.Registry.Key || its.Registry.Key == "" {
			t.Errorf("%s: %+v", its.Kind, one)
		}
	}
	if n == 0 {
		t.Skip("no Git service here has one")
	}
}

func TestWhatIsNoProgramForSteps(t *testing.T) {
	alone(t)
	for name, change := range map[string][2]string{
		"an address":              {"kind: release\n", "kind: release\n    address: https://hills.example.com\n"},
		"a name with a path":      {"name: lift,", "name: ../lift,"},
		"no https":                {"https://get", "http://get"},
		"a folder without an end": {"lift/1.2.0/", "lift/1.2.0"},
		"a question behind it":    {"lift/1.2.0/", "lift/?a=/"},
		"a file with a path":      {"lift-arm64.tar.gz", "../lift-arm64.tar.gz"},
		"no sum":                  {"sha256: " + aSum + "}, linux", "sha256: abc}, linux"},
		"another computer":        {"linux/arm64", "windows/arm64"},
		"a version with a path":   {"version: 1.2.0", "version: 1.2/0"},
		"a step without a text":   {"lift \"$TARGET\"", "\x00"},
		"a step with other tools": {"minutes: 5", "minutes: 5\n          tools: [other]"},
		"a step for one project":  {"minutes: 5", "minutes: 5\n          repo: https://git.example.com/a/b"},
		"a step at a cluster":     {"minutes: 5", "minutes: 5\n          at: hall"},
		"where its key is from":   {"about: Lifts}", "about: Lifts, from: {kind: vault, id: k1}}"},
		"a step nobody knows":     {"minutes: 5", "minutes: 5\n          sudo: true"},
		"a free text":             {"kind: version}]", "kind: text}]"},
		"a setting nobody has":    {"place: '{TARGET}'", "place: '{OTHER}'"},
		"no title":                {"title: Lift a version", "title: ''"},
	} {
		if !strings.Contains(hillsLift, change[0]) {
			t.Fatalf("%s changes nothing", name)
		}
		if _, err := (&Shelf{}).Read(hills(strings.Replace(hillsLift, change[0], change[1], 1), ""), nil, nil); err == nil {
			t.Errorf("%s is taken", name)
		}
	}
}

// The example in docs/PLUGINS.md is a connector as it stands there.
func TestTheProgramForStepsOnThePage(t *testing.T) {
	b, err := os.ReadFile("../../docs/PLUGINS.md")
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, its := range regexp.MustCompile("(?s)```yml\n(.*?)```").FindAllSubmatch(b, -1) {
		c, err := Parse(its[1])
		if strings.Contains(string(its[1]), "kind: kit") {
			continue // see TestTheLanguageOnThePage
		}
		if n++; err != nil || len(c.Gives) != 1 || c.Gives[0].Release == nil || len(c.Gives[0].Release.Steps) != 1 {
			t.Errorf("%v %+v", err, c)
		}
	}
	if n != 1 {
		t.Errorf("%d examples", n)
	}
}
