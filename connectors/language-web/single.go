package languageweb

import (
	"encoding/json"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/agenity-org/agenity/internal/kits"
)

// Some tests by their names, with Vitest or Jest.

var (
	runner = regexp.MustCompile(`"(vitest|jest)"\s*:`)
	first  = regexp.MustCompile(`"vitest"\s*:`)
)

func fromHere(p kits.Program, dir string) bool {
	return runner.MatchString(p.Texts[path.Join(dir, "package.json")])
}

func call(a kits.Asked) []string {
	var files []string
	for _, one := range a.Ones {
		files = append(files, kits.Within(a.Dir, one.File))
	}
	slices.Sort(files)
	files = slices.Compact(files)
	switch its := a.Texts[path.Join(a.Dir, "package.json")]; {
	case !runner.MatchString(its):
		return nil
	case first.MatchString(its):
		return append([]string{"npx", "--no", "--", "vitest", "run", "--reporter=json", "--bail=0"}, files...)
	}
	return append([]string{"npx", "--no", "--", "jest", "--json", "--bail=0", "--coverage=false", "--runTestsByPath"}, files...)
}

var saidJSON = regexp.MustCompile(`\{"num\w+":`)

func read(a kits.Asked, said string) (heard kits.Heard) {
	at := saidJSON.FindStringIndex(said)
	if at == nil {
		return heard
	}
	var all struct {
		TestResults []struct {
			Name             string
			AssertionResults []struct{ Title, Status string }
		}
	}
	if json.NewDecoder(strings.NewReader(said[at[0]:])).Decode(&all) != nil {
		return heard
	}
	for _, file := range all.TestResults {
		for _, its := range file.AssertionResults {
			is := map[string]kits.Colour{"passed": kits.Green, "failed": kits.Red}[its.Status]
			heard.Tells(a, is, func(one kits.Test) bool {
				return strings.HasSuffix("/"+file.Name, "/"+one.File) && titled(one.Name).MatchString(its.Title)
			})
		}
	}
	return heard
}

var fillsIn = regexp.MustCompile(`\$\{[^}]*\}|%[a-zA-Z#%$]|\$[\w.]+`)

// titled is how the title of a test in a source file looks when it runs.
func titled(name string) *regexp.Regexp {
	name = strings.NewReplacer(`\'`, `'`, `\"`, `"`, "\\`", "`").Replace(name)
	like, at := "^", 0
	for _, m := range fillsIn.FindAllStringIndex(name, -1) {
		like += regexp.QuoteMeta(name[at:m[0]]) + "(?s:.*)"
		at = m[1]
	}
	return regexp.MustCompile(like + regexp.QuoteMeta(name[at:]) + "$")
}

var saidWhy = regexp.MustCompile(`"failureMessages":\s*\[\s*("(?:[^"\\]|\\.)+")`)

// why: both runners have it in their JSON.
func why(said string) string {
	is := saidWhy.FindStringSubmatch(said)
	if is == nil {
		return ""
	}
	var text string
	if json.Unmarshal([]byte(is[1]), &text) != nil {
		return ""
	}
	text, _, _ = strings.Cut(text, "\n")
	return text
}
