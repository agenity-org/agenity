package safety

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/limits"
)

// AsideFile has the findings that are wrong, or that somebody lives with, one in each line:
//
//	secret  test/keys.ts  github-pat           until 2027-03-01: made up, and no server knows it
//	library lodash        GHSA-jf85-cpcp-j695  until 2027-03-01: only its function "chunk" is used here
//	code    src/run.ts    js-runs-text-as-code until 2027-03-01: the text is one of our own
//
// Only the file of the main branch counts, as it is before a change: nobody lets their own change through with it. A name with a blank
// in it stands in quotation marks, and * stands for each rule.
const AsideFile = ".agenity/set-aside"

type aside struct {
	kind, what, rule, until string
}

var asideLine = regexp.MustCompile(`^(secret|library|code)\s+("[^"]+"|\S+)\s+(\S+)\s+until\s+(\d{4}-\d{2}-\d{2})\s*:\s*(\S.*)$`)

// readAside reads the file. bad are sentences about lines that count for nothing.
func readAside(text string, now time.Time, reads limits.Reads) (all []aside, bad []string) {
	most := reads.Long("", limits.SetAside) // a line can hold
	n := 0
	for line := range strings.Lines(text) {
		n++
		line = strings.TrimSpace(line)
		if line == "" || line[0] == '#' {
			continue
		}
		m := asideLine.FindStringSubmatch(line)
		if m == nil {
			bad = append(bad, fmt.Sprintf("%s:%d says nothing that Agenity can read. Write: secret, library or code, then the file or the library, the rule, \"until\" a day like 2027-03-01, a colon and the reason.", AsideFile, n))
			continue
		}
		until, err := time.Parse(time.DateOnly, m[4])
		switch {
		case err != nil:
			bad = append(bad, fmt.Sprintf("%s:%d: there is no day %s.", AsideFile, n, m[4]))
		case !now.Before(until.Add(24 * time.Hour)):
			bad = append(bad, fmt.Sprintf("%s:%d held until %s and counts no more.", AsideFile, n, m[4]))
		case until.Sub(now) > most:
			bad = append(bad, fmt.Sprintf("%s:%d holds for more than %s, so it does not count. Name a day before %s.", AsideFile, n, reads.Says("", limits.SetAside), now.Add(most).UTC().Format(time.DateOnly)))
		default:
			all = append(all, aside{m[1], strings.Trim(m[2], `"`), m[3], m[4]})
		}
	}
	return all, bad
}

// until says until when a finding is set aside, "" when it is not.
func (j *Job) until(kind, what string, rules ...string) string {
	for _, one := range j.aside {
		if one.kind == kind && (one.what == what || kind == Library && strings.EqualFold(one.what, what)) && (one.rule == "*" || slices.Contains(rules, one.rule)) {
			return one.until
		}
	}
	return ""
}

// AsideFor is the line that sets a finding aside, for whoever decides that. The day and the reason are theirs.
func (f Finding) AsideFor(now time.Time) string {
	what := f.File
	if f.Kind == Library {
		what = f.Library
	}
	if strings.ContainsAny(what, " \t") {
		what = `"` + what + `"`
	}
	return fmt.Sprintf("%s %s %s until %s: ", f.Kind, what, f.Rule, now.AddDate(0, 3, 0).UTC().Format(time.DateOnly))
}
