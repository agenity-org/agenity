package delivery

import (
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/agenity-org/agenity/internal/forge"
	"github.com/agenity-org/agenity/internal/kits"
	"github.com/agenity-org/agenity/internal/safety"
)

// Kind is what a change does to the judge of the change (docs/adr/0049).
type Kind string

const (
	Removed     Kind = "removed" // a test is gone
	SwitchedOff Kind = "off"     // a test does not run any more
	Decides     Kind = "decides" // a part of what decides whether the check says yes
	NeverRed    Kind = "never"   // a test that nobody has seen red
	Unnoticed   Kind = "blind"   // no new test is red without the change
	Unread      Kind = "unread"  // a file of tests that is too large to be read
	Rewritten   Kind = "written" // a test that was written before the code, by somebody else
)

// Change is one thing in a push that needs the yes of somebody who has not written it.
type Change struct {
	Kind Kind   `json:"kind"`
	File string `json:"file"`
	What string `json:"what,omitempty"` // the test, or the part of the file; "" for the whole file
	// Print is the same for the same change, on another branch too, and another one for any other content.
	// A yes is for a print.
	Print string `json:"print"`
}

// Which files decide whether the check says yes, each kit says for its own. Here stand those that belong to
// no language.

// scripts are those that the check may call.
var scripts = kits.Decides{Files: regexp.MustCompile(`\.(sh|bash|zsh|py|[cm]?[jt]s|rb|pl|go)$|(^|/)[^./]+$`), Newly: kits.InPlace}

// pipeline is what runs at the Git server. A new workflow judges nothing that one of these judges already.
var pipeline = kits.Decides{Newly: kits.Never}

var (
	walks = kits.Decides{Files: regexp.MustCompile(`(^|/)walks/`), Newly: kits.Never}
	// aside is what the checks of the code do not say any more.
	aside = kits.Decides{Files: regexp.MustCompile(`^` + regexp.QuoteMeta(safety.AsideFile) + `$`), Newly: kits.InPlace}
)

// ruleOf is the one for a file, nil for one that decides nothing.
func ruleOf(k kits.Set, name string) *kits.Decides {
	if kits.Strange(name) {
		return nil
	}
	for _, its := range forge.All() {
		if its.Workflow != nil && its.Workflow.Reads != nil && its.Workflow.Reads.MatchString(name) {
			return &pipeline
		}
	}
	all := k.Decides()
	for i := range all {
		if all[i].Files.MatchString(name) {
			return &all[i]
		}
	}
	for _, one := range []*kits.Decides{&walks, &scripts, &aside} {
		if one.Files.MatchString(name) {
			return one
		}
	}
	return nil
}

// judged names what a change does to the files that decide.
func judged(k kits.Set, files []changed, its kits.Work) (all []Change) {
	add := func(file, what, was, is string) {
		all = append(all, Change{Kind: Decides, File: file, What: what, Print: kits.Hashed(string(Decides), file, what, was, is)})
	}
	for _, f := range files {
		if f.name == safety.AsideFile { // a line less hides nothing
			before := strings.Split(string(f.was), "\n")
			for line := range strings.Lines(string(f.is)) {
				line = strings.TrimSpace(line)
				if line != "" && !strings.HasPrefix(line, "#") && !slices.ContainsFunc(before, func(old string) bool { return strings.TrimSpace(old) == line }) {
					add(f.name, line, "", line)
				}
			}
			continue
		}
		rule := ruleOf(k, f.name)
		if rule == nil || !f.had && (rule.Newly == kits.Never || rule.Newly == kits.InPlace && !its.Folders[path.Dir(f.name)]) {
			continue
		}
		its.Name = f.name
		parts := func(text []byte, id string, link bool) map[string]string {
			switch {
			case id == "":
				return nil
			case f.large:
				return map[string]string{"": id}
			case rule == &scripts && !link && !namedIn(k, its.Says, f.name):
				// The program itself can stand there too, in a command that starts it: that is what is judged, and no judge.
				return nil
			case rule.Parts == nil || link:
				return map[string]string{"": string(text)}
			}
			return rule.Parts(string(text), its)
		}
		was, is := parts(f.was, f.wasID, false), parts(f.is, f.isID, f.link)
		for _, part := range slices.Sorted(maps.Keys(joined(was, is))) {
			old, had := was[part]
			now, has := is[part]
			if had == has && (old == now || kits.Hashed(old) == kits.Hashed(now) && !blanks.MatchString(f.name)) {
				continue
			}
			add(f.name, part, old, now)
		}
	}
	return all
}

// blanks is for the files in which it matters how far a line stands to the right.
var blanks = regexp.MustCompile(`\.(py|ya?ml)$|(^|/)[^/.]*$`)

func joined(a, b map[string]string) map[string]string {
	both := maps.Clone(a)
	if both == nil {
		both = map[string]string{}
	}
	maps.Copy(both, b)
	return both
}

var (
	shell = regexp.MustCompile(`\.(sh|bash|zsh)$|(^|/)[^./]+$`)
	ofUse = regexp.MustCompile(`(?i)(^|/)(scripts?|tasks|tools|ci|hack|bin)/|(^|/)[^/]*(check|test|lint|walk|verify|setup)[^/]*$`)
)

// namedIn says whether commands name a script of the check.
func namedIn(k kits.Set, says, name string) bool {
	if !shell.MatchString(name) && !ofUse.MatchString(name) || k.IsTest(name) {
		return false
	}
	if !strings.Contains(name, "/") && kits.Word("./"+name).MatchString(says) {
		return true
	}
	says = strings.ReplaceAll(says, "./", "")
	for more := true; more && strings.ContainsAny(name, "/."); _, name, more = strings.Cut(name, "/") { // also as it is called from a folder on the way
		if kits.Word(name).MatchString(says) {
			return true
		}
	}
	return false
}

// comesTo is all that the commands of a round call: what their file says of them, the scripts of the
// project that these name, and what those name in their turn. read has a file as the main branch has it
// and as it is after the change.
func comesTo(k kits.Set, begins, names []string, read func(name string) []string) (says string) {
	if k.Starts != nil {
		for _, text := range read(k.Starts.File) {
			for _, body := range k.Starts.Parts(text, begins) {
				says += body + "\n"
			}
		}
	}
	known := map[string]bool{}
	for more := true; more && len(known) < 200; {
		more = false
		for _, name := range names {
			if known[name] || kits.Strange(name) {
				continue
			}
			again, its := false, func(text string) string { return text }
			if reach := k.Reach(name); reach != nil {
				if again = reach.Again; reach.Of != nil {
					its = func(text string) string { return reach.Of(text, says) }
				}
			} else if calls, ofRunner := k.Calls(says, name); ofRunner && !calls || !ofRunner && !namedIn(k, says, name) {
				continue
			}
			known[name] = !again
			for _, text := range read(name) {
				if add := its(text); add != "" && !strings.Contains(says, add) {
					says, more = says+add+"\n", true
				}
			}
		}
	}
	return says
}
