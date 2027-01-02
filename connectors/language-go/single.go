package languagego

import (
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/agenity-org/agenity/internal/kits"
)

// Some tests by their names.

func fromHere(p kits.Program, dir string) bool { return p.HasOne(dir, "go.mod") }

func call(a kits.Asked) []string {
	if _, module := moduleOf(a.Texts, a.Ones[0].File); module == "" {
		return nil
	}
	var folders, names []string
	for _, one := range a.Ones {
		folders, names = append(folders, "./"+path.Dir(kits.Within(a.Dir, one.File))), append(names, regexp.QuoteMeta(one.Name))
	}
	slices.Sort(folders)
	slices.Sort(names)
	return append([]string{"go", "test", "-v", "-vet=off", "-count=1", fmt.Sprintf("-timeout=%ds", max(a.Seconds*3/4, 10)),
		"-run", "^(" + strings.Join(slices.Compact(names), "|") + ")$"}, slices.Compact(folders)...)
}

func read(a kits.Asked, said string) (heard kits.Heard) {
	_, module := moduleOf(a.Texts, a.Ones[0].File)
	heard.Ended = readGo(said, func(folder, name string, is kits.Colour) {
		heard.Tells(a, is, func(one kits.Test) bool {
			return one.Name == name && path.Join(module, path.Dir(kits.Within(a.Dir, one.File))) == folder
		})
	})
	return heard
}

var goSaid = regexp.MustCompile(`(?:^=== RUN\s+(\S+)$|--- (PASS|FAIL|SKIP): (\S+) \([\d.]+s\)|^(ok  |FAIL)\t(\S+)(.*))`)

// readGo tells of each test how it ended. One that began and did not end was in the middle of its work
// when a fault or its time ended the program of its package.
func readGo(said string, tell func(folder, name string, is kits.Colour)) (ended bool) {
	is, open := map[string]kits.Colour{}, map[string]bool{}
	for line := range strings.Lines(said) {
		m := goSaid.FindStringSubmatch(strings.TrimRight(line, "\r\n"))
		switch {
		case m == nil:
		case m[1] != "":
			if !strings.Contains(m[1], "/") {
				open[m[1]] = true
			}
		case m[2] != "":
			if !strings.Contains(m[3], "/") {
				is[m[3]] = map[string]kits.Colour{"PASS": kits.Green, "FAIL": kits.Red}[m[2]]
				delete(open, m[3])
			}
		default:
			if m[4] == "FAIL" && !strings.Contains(m[6], "[") { // else it was not even built
				ended = ended || strings.Contains(said, "\npanic: ") || strings.Contains(said, "\nfatal error: ") || len(open) > 0
				for name := range open {
					is[name] = kits.Red
				}
			}
			for name, one := range is {
				tell(m[5], name, one)
			}
			is, open = map[string]kits.Colour{}, map[string]bool{}
		}
	}
	return ended
}

var saidWhy = regexp.MustCompile(`(?m)^\s+(\w\S*_test\.go:\d+: .+)(?:\n {8}.*)*\n\s*--- FAIL: \S`)

// why: go test -v writes it before it says that a test is red.
func why(said string) string {
	if is := saidWhy.FindStringSubmatch(said); is != nil {
		return is[1]
	}
	return ""
}
