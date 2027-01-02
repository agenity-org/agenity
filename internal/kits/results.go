package kits

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"maps"
	"regexp"
	"slices"
	"strings"
)

// Result is a file in which the check of a project writes how it went, in a form that programs of many languages know.
type Result struct {
	Name string // below the folder of a package, "" for what the check says itself
	Read func(ctx context.Context, text []byte) (Went, error)
}

// Went is what one of them says.
type Went struct {
	Tests *Ran           // nil when it speaks of none
	Found map[string]int // how much each linter has found, also nothing. nil when it speaks of none
	First string         // the first that is wrong, in one line
}

// In says whether a package of this kit lies in a folder.
func (k *Kit) In(dir string, has func(name string) bool) bool {
	return slices.ContainsFunc(k.Packages, func(name string) bool {
		if dir != "." && dir != "" {
			name = dir + "/" + name
		}
		return has(name)
	})
}

// Plus adds what somebody else has counted.
func (r *Ran) Plus(more Ran) {
	r.Run, r.Red, r.Skipped = r.Run+more.Run, r.Red+more.Red, r.Skipped+more.Skipped
	for _, tool := range more.Tools {
		if !slices.Contains(r.Tools, tool) {
			r.Tools = append(r.Tools, tool)
		}
	}
}

// at puts the place of a fault before what is wrong there.
func at(file string, line int, says string) string {
	switch {
	case file == "":
		return says
	case line > 0:
		file = fmt.Sprintf("%s:%d", file, line)
	}
	return file + ": " + says
}

// firstLine is the first one of a text that says something.
func firstLine(texts ...string) string {
	for _, text := range texts {
		for line := range strings.Lines(text) {
			if line = strings.TrimSpace(line); line != "" {
				return line
			}
		}
	}
	return ""
}

// JUnit reads the XML of JUnit, which nearly every runner of tests can write.
func JUnit(tool string, text []byte) (w Went, err error) {
	type said struct {
		Message string `xml:"message,attr"`
		Text    string `xml:",chardata"`
	}
	type test struct {
		Class   string `xml:"classname,attr"`
		Name    string `xml:"name,attr"`
		File    string `xml:"file,attr"`
		Line    int    `xml:"line,attr"`
		Failure []said `xml:"failure"`
		Error   []said `xml:"error"`
		Skipped []said `xml:"skipped"`
	}
	all := Ran{Tools: []string{tool}}
	d, began := xml.NewDecoder(bytes.NewReader(text)), false
	d.CharsetReader = func(_ string, in io.Reader) (io.Reader, error) { return in, nil } // names and numbers are plain letters in each of them
	for {
		token, err := d.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return w, err
		}
		begins, is := token.(xml.StartElement)
		if !is {
			continue
		}
		switch begins.Name.Local {
		case "testsuites", "testsuite":
			began = true
		case "testcase":
			var one test
			if err := d.DecodeElement(&one, &begins); err != nil {
				return w, err
			}
			wrong := append(one.Failure, one.Error...)
			switch {
			case len(wrong) > 0:
				all.Run, all.Red = all.Run+1, all.Red+1
				if w.First == "" {
					name, says := strings.TrimSpace(one.Class+" "+one.Name), firstLine(wrong[0].Message, wrong[0].Text)
					w.First = at(one.File, one.Line, trimmed(name+": "+says, ": "))
				}
			case len(one.Skipped) > 0:
				all.Skipped++
			default:
				all.Run++
			}
		}
	}
	if !began {
		return w, errors.New("this is no report of JUnit: it has no testsuite")
	}
	w.Tests = &all
	return w, nil
}

// SARIF reads the form in which programs that look at code say what they found.
func SARIF(_ string, text []byte) (w Went, err error) {
	var all struct {
		Runs []struct {
			Tool struct {
				Driver struct {
					Name string `json:"name"`
				} `json:"driver"`
			} `json:"tool"`
			Results []struct {
				Kind         string `json:"kind"`
				Level        string `json:"level"`
				Suppressions []struct {
					Status string `json:"status"`
				} `json:"suppressions"`
				Message struct {
					Text string `json:"text"`
				} `json:"message"`
				Locations []struct {
					Physical struct {
						Artifact struct {
							URI string `json:"uri"`
						} `json:"artifactLocation"`
						Region struct {
							Line int `json:"startLine"`
						} `json:"region"`
					} `json:"physicalLocation"`
				} `json:"locations"`
			} `json:"results"`
		} `json:"runs"`
	}
	if err := json.Unmarshal(text, &all); err != nil {
		return w, err
	}
	if all.Runs == nil {
		return w, errors.New("this is no report of SARIF: it has no runs")
	}
	w.Found = map[string]int{}
	worst := ""
	for _, run := range all.Runs {
		tool := cmp.Or(strings.ToLower(firstLine(run.Tool.Driver.Name)), "linter")
		w.Found[tool] += 0
		for _, one := range run.Results {
			if one.Kind != "" && one.Kind != "fail" || len(one.Suppressions) > 0 || one.Level == "none" {
				continue
			}
			w.Found[tool]++
			says := firstLine(one.Message.Text)
			if len(one.Locations) > 0 {
				its := one.Locations[0].Physical
				says = at(its.Artifact.URI, its.Region.Line, says)
			}
			if one.Level == "error" && worst == "" {
				worst = says
			}
			w.First = cmp.Or(w.First, says)
		}
	}
	w.First = cmp.Or(worst, w.First)
	return w, nil
}

var (
	ofTAP  = regexp.MustCompile(`^(not )?ok\b(?:\s+\d+)?\s*(?:-\s+)?([^#]*)(?:#\s*(?i:(skip|todo)).*)?`)
	gaveUp = regexp.MustCompile(`^Bail out!\s*(.*)$`)
)

// TAP reads the Test Anything Protocol. A test in a test is a part of the one around it.
func TAP(tool string, text []byte) (w Went, err error) {
	all, began := Ran{Tools: []string{tool}}, false
	for line := range bytes.Lines(text) {
		says := strings.TrimRight(string(line), " \t\r\n")
		if stops := gaveUp.FindStringSubmatch(says); stops != nil {
			began, all.Run, all.Red = true, all.Run+1, all.Red+1
			w.First = cmp.Or(w.First, trimmed("it stopped: "+stops[1], ": "))
			break
		}
		one := ofTAP.FindStringSubmatch(says)
		switch {
		case one == nil:
			began = began || strings.HasPrefix(says, "1..") || strings.HasPrefix(says, "TAP version ")
			continue
		case one[3] != "":
			all.Skipped++
		case one[1] != "":
			all.Run, all.Red = all.Run+1, all.Red+1
			w.First = cmp.Or(w.First, strings.TrimSpace(one[2]), "a test failed")
		default:
			all.Run++
		}
		began = true
	}
	if !began {
		return w, errors.New("this is no TAP: no test is in it")
	}
	w.Tests = &all
	return w, nil
}

const mostFound = 20 // linters of which one report speaks

// Answer is what somebody else has read in a report, see docs/PLUGINS.md.
type Answer struct {
	Tests *struct {
		Run     int `json:"run"`
		Red     int `json:"red"`
		Skipped int `json:"skipped"`
	} `json:"tests"`
	Found map[string]int `json:"found"`
	First string         `json:"first"`
}

// Went is it in the words of this package. What cannot be is an error: nobody counts it then.
func (a Answer) Went(tool string) (w Went, err error) {
	if t := a.Tests; t != nil {
		if t.Run < 0 || t.Red < 0 || t.Skipped < 0 || t.Red > t.Run {
			return w, fmt.Errorf("%d tests of which %d are red and %d skipped cannot be", t.Run, t.Red, t.Skipped)
		}
		w.Tests = &Ran{Run: t.Run, Red: t.Red, Skipped: t.Skipped, Tools: []string{tool}}
	}
	if len(a.Found) > mostFound {
		return w, fmt.Errorf("found: %d programs, want at most %d", len(a.Found), mostFound)
	}
	for _, name := range slices.Sorted(maps.Keys(a.Found)) {
		if !isTool.MatchString(name) || a.Found[name] < 0 {
			return w, fmt.Errorf("found: %q: %d cannot be", name, a.Found[name])
		}
	}
	if w.Tests == nil && a.Found == nil {
		return w, errors.New("it speaks of no tests and of no linter")
	}
	w.Found, w.First = a.Found, firstLine(a.First)
	return w, nil
}
