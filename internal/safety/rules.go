package safety

import (
	"crypto/sha256"
	"embed"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"strings"
	"sync"

	"gopkg.in/yaml.v3"
)

// The rules for insecure code. Those in rules/own are ours, few and narrow, and a new finding of one stops a change. Those in
// rules/gitlab are of https://gitlab.com/gitlab-org/security-products/sast-rules, the folders go, python and javascript, whose files
// are under the MIT licence (GitLab Inc.) or Apache-2.0 (gosec). They find more and are wrong more often, so they only count.
//
//go:embed rules/own/*.yaml rules/gitlab/*/*.yml
var ruleFiles embed.FS

const ofGitLab = "2.10.3" // the version of rules/gitlab

// The severities, as the log has them (ledger.Critical and so on).
const (
	Critical = "critical"
	High     = "high"
	Medium   = "medium"
	Low      = "low"
	Unrated  = "unrated"
)

// rule is one for insecure code.
type rule struct {
	level, words, repair string
}

// ruleSet are all of them.
type ruleSet struct {
	version string
	files   map[string][]byte // as opengrep gets them
	rules   map[string]rule
}

var rulesOf = sync.OnceValue(func() (all ruleSet) {
	all.files, all.rules = map[string][]byte{}, map[string]rule{}
	sum := sha256.New()
	err := fs.WalkDir(ruleFiles, "rules", func(at string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return err
		}
		text, err := ruleFiles.ReadFile(at)
		if err != nil {
			return err
		}
		var is struct {
			Rules []struct {
				ID, Message string
				Metadata    struct {
					Repair   string
					Short    string `yaml:"shortDescription"`
					Severity string `yaml:"security-severity"`
				}
			}
		}
		if err := yaml.Unmarshal(text, &is); err != nil {
			return fmt.Errorf("%s: %w", at, err)
		}
		own, counts := strings.HasPrefix(at, "rules/own/"), 0
		for _, one := range is.Rules {
			its := rule{level: High, words: inOneLine(one.Message), repair: inOneLine(one.Metadata.Repair)}
			if !own {
				its = rule{level: strings.ToLower(one.Metadata.Severity), words: strings.TrimSuffix(inOneLine(one.Metadata.Short), ".") + ".", repair: helpIn(one.Message)}
				if its.level == "info" {
					continue
				} else if its.level != Low {
					its.level = Medium
				}
			}
			all.rules[one.ID] = its
			counts++
		}
		if counts == 0 {
			return nil
		}
		_, _ = sum.Write(text)
		all.files[path.Base(path.Dir(at))+"-"+path.Base(at)] = text
		return nil
	})
	if err != nil {
		panic(err) // they are in the program, and a test reads them
	}
	all.version = fmt.Sprintf("%x+gitlab.%s", sum.Sum(nil)[:4], ofGitLab)
	return all
})

// RulesVersion names the rules for insecure code. It is another one as soon as a rule has changed.
func RulesVersion() string { return rulesOf().version }

func inOneLine(text string) string { return strings.Join(strings.Fields(text), " ") }

var sentenceEnds = regexp.MustCompile(`[.!?] `)

// helpIn is what a rule of GitLab says that helps: the beginning of its second paragraph.
func helpIn(message string) string {
	parts := strings.Split(strings.TrimSpace(message), "\n\n")
	if len(parts) < 2 || strings.Contains(parts[1], "```") {
		return ""
	}
	text := inOneLine(parts[1])
	if ends := sentenceEnds.FindAllStringIndex(text+" ", 2); len(ends) > 0 {
		text = text[:ends[len(ends)-1][0]+1]
	}
	if len(text) > 300 || strings.HasSuffix(text, ":") {
		return ""
	}
	return text
}
