package safety

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/limits"
)

// The kinds of findings, as they stand in AsideFile.
const (
	Secret   = "secret"
	Library  = "library"
	Insecure = "code"
)

// Finding is one thing that is not safe. It never has a secret in it, only where one stands.
type Finding struct {
	Kind string `json:"kind"`
	Rule string `json:"rule"` // the rule that has found it, or the name of the vulnerability
	File string `json:"file"`
	Line int    `json:"line,omitempty"`
	// Level is how bad it is: critical, high, medium, low or unrated.
	Level  string `json:"level"`
	Words  string `json:"words"`            // what is wrong
	Repair string `json:"repair,omitempty"` // what repairs it

	Library string `json:"library,omitempty"`
	Version string `json:"version,omitempty"`
	Fixed   string `json:"fixed,omitempty"` // the version without it
	Evil    bool   `json:"evil,omitempty"`  // the library itself is made to do harm

	New    bool   `json:"new,omitempty"`    // it came with this change
	Stops  bool   `json:"stops,omitempty"`  // and the change does not get in with it
	Commit string `json:"commit,omitempty"` // it stands only in this older commit
	Until  string `json:"until,omitempty"`  // it is set aside until that day
	Ticket int    `json:"ticket,omitempty"` // that Agenity has made for it

	ids []string // all names of a vulnerability
}

// Result is what came out of a search.
type Result struct {
	// Findings are those in what was looked at, the worst first. Those that are set aside are among them, with Until.
	Findings []Finding
	// By is who looks for each of the Parts. Gaps say by the part why there is no answer, Errs say it in words, and Servers what was not reached.
	By      map[string]Doer
	Gaps    map[string]string
	Errs    map[string]error
	Servers map[string]string
	// Libraries are so many in the lock files, and Files so many with code.
	Libraries, Files int
	Day              string // of the data on libraries
	Older            bool   // than a day: a newer copy could not be had yet
	Says             []string
	// WholeHistory says that all older commits were looked at, if somebody asked for that.
	WholeHistory bool
}

// Stop are the findings with which the change does not get in.
func (r Result) Stop() (some []Finding) {
	for _, f := range r.Findings {
		if f.Stops {
			some = append(some, f)
		}
	}
	return some
}

// Judge says what is there and what of it is new.
func (j *Job) Judge() Result {
	for part, d := range j.doers {
		if part != Library && j.gaps[part] == "" && !j.ask.Memory.looks(part, d.Stamp()) {
			j.gaps[part], j.errs[part] = Broken, errors.New("somebody else was chosen for it in the middle of this search")
		}
	}
	r := Result{By: j.doers, Gaps: j.gaps, Errs: j.errs, Servers: j.servers, Files: j.code, Day: j.dayWord(), Says: append(slices.Clone(j.Says), j.badLines...)}
	r.WholeHistory = j.ask.History && !j.cut
	r.Older = !j.day.IsZero() && j.s.now().Sub(j.day) > EachDay
	j.judgeLibraries(&r)
	if r.Gaps[Secret] == "" {
		j.judgeSecrets(&r)
	}
	if j.code == 0 && (r.Gaps[Insecure] == "" || r.Gaps[Insecure] == NoTool) {
		r.Gaps[Insecure] = Nothing
	} else if r.Gaps[Insecure] == "" {
		j.judgeCode(&r)
	}
	if j.ask.Base == "" { // then nobody has compared it with anything
		for i := range r.Findings {
			r.Findings[i].New, r.Findings[i].Stops = false, false
		}
	}
	slices.SortStableFunc(r.Findings, func(a, b Finding) int {
		return cmp.Or(btoi(b.Stops)-btoi(a.Stops), ranks[b.Level]-ranks[a.Level], strings.Compare(a.File, b.File), a.Line-b.Line, strings.Compare(a.Library, b.Library))
	})
	return r
}

func btoi(is bool) int {
	if is {
		return 1
	}
	return 0
}

func (j *Job) judgeLibraries(r *Result) {
	if gap := r.Gaps[Library]; len(j.locks) == 0 {
		if gap == "" || gap == NoTool {
			r.Gaps[Library] = Nothing
		}
		return
	} else if gap == NoTool {
		return
	}
	known, there, here := map[string]bool{}, map[string]bool{}, 0
	for _, f := range j.base {
		if one := j.locks[f.key()]; one != nil && one.is != nil {
			for _, its := range one.is.Found {
				for _, id := range its.IDs {
					known[its.library()+" "+id] = true
				}
			}
		}
	}
	seen := map[string]bool{}
	for _, f := range j.now {
		one := j.locks[f.key()]
		if one == nil {
			continue
		}
		here++
		if one.is == nil {
			continue
		}
		for _, its := range one.is.Libraries {
			there[one.kind+" "+its] = true
		}
		for _, its := range one.is.Found {
			key := its.library() + " " + its.Version + " " + its.IDs[0]
			if seen[key] { // it stands in several lock files
				continue
			}
			seen[key] = true
			new := Finding{Kind: Library, Rule: its.IDs[0], File: f.Path, Line: one.lineOf(its), Level: its.Level, Library: its.Name, Version: its.Version, Fixed: its.Fixed, Evil: its.Evil, ids: its.IDs}
			new.New = !slices.ContainsFunc(its.IDs, func(id string) bool { return known[its.library()+" "+id] })
			new.Words = fmt.Sprintf("%s %s has a known vulnerability (%s): %s.", its.Name, its.Version, its.IDs[0], strings.TrimSuffix(cmp.Or(its.Words, "its makers say no more in one line"), "."))
			switch {
			case its.Evil:
				new.Words = fmt.Sprintf("%s %s is made to do harm (%s).", its.Name, its.Version, its.IDs[0])
				new.Repair = "Take it out, and do not run it. Whoever has installed it changes the passwords and keys of that computer."
			case its.Fixed != "":
				new.Repair = fmt.Sprintf("Take %s %s or newer.", its.Name, its.Fixed)
			default:
				new.Repair = "There is no version without it yet."
			}
			new.Until = j.until(Library, its.Name, its.IDs...)
			new.Stops = new.New && new.Until == "" && ranks[its.Level] >= ranks[High] && (its.Fixed != "" || its.Evil)
			r.Findings = append(r.Findings, new)
		}
	}
	r.Libraries = len(there)
	switch {
	case r.Gaps[Library] != "":
	case here == 0:
		r.Gaps[Library] = Nothing
	case len(j.noData) > 0:
		r.Gaps[Library] = NoData
	case j.s.now().Sub(j.day) > j.s.Limits.Long("", limits.HolesAge): // such a copy does not say any more that all is well
		r.Gaps[Library] = OldData
	case r.Libraries == 0: // a lock file that names none
		r.Gaps[Library] = Nothing
	}
}

const (
	secretRepair = "Take it out and give it to the program from outside, as a setting. Take it out of all commits of this branch too, and make a new one where it comes from: " +
		"whoever has read the branch has this one. If it is made up for a test, put it together there out of two parts."
	oldSecretRepair = "Take it out and give it to the program from outside, as a setting. Make a new one where it comes from: whoever has read the repository has this one."
)

// real says whether what was found is one. What is called a guess is none, but where a password is meant to stand.
func real(f File, s spot) bool {
	return s.Level != Low || settings.MatchString(f.Path) && !examples.MatchString(f.Path)
}

// compares gives what tells a new finding from an old one. Each old one stands for one: first for that in the file of the same name, then
// for one that was moved to another. known are the sums of all old ones.
func (j *Job) compares(part string) (known map[string]bool, isNew func(File, spot) bool) {
	known = map[string]bool{}
	old, moved := map[string]int{}, map[string]int{} // by the name and the sum; by the sum alone
	for _, f := range j.base {
		found, _ := j.ask.Memory.spots(f, part)
		for _, s := range found {
			known[s.Sum] = true
			old[f.Path+" "+s.Sum]++
		}
	}
	stays := map[string]int{}
	for _, f := range j.now {
		found, _ := j.ask.Memory.spots(f, part)
		for _, s := range found {
			stays[f.Path+" "+s.Sum]++
		}
	}
	for key, n := range old {
		moved[key[strings.LastIndexByte(key, ' ')+1:]] += max(0, n-stays[key])
	}
	return known, func(f File, s spot) bool {
		if key := f.Path + " " + s.Sum; old[key] > 0 {
			old[key]--
			return false
		} else if moved[s.Sum] > 0 {
			moved[s.Sum]--
			return false
		}
		return true
	}
}

func (j *Job) judgeSecrets(r *Result) {
	known, isNew := j.compares(Secret)
	there := map[string]bool{}
	add := func(f File, s spot, new bool) {
		one := Finding{Kind: Secret, Rule: s.Rule, File: f.Path, Line: s.Line, Level: High, New: new, Commit: f.Commit, Repair: oldSecretRepair, Words: fmt.Sprintf("A secret stands here (%s).", s.Rule)}
		if new {
			one.Repair = secretRepair
		}
		if f.Commit != "" {
			one.Words = fmt.Sprintf("A secret stands in the older commit %s (%s). Whoever reads the repository reads it there.", f.Commit[:min(8, len(f.Commit))], s.Rule)
		}
		one.Until = j.until(Secret, f.Path, s.Rule)
		one.Stops = new && one.Until == ""
		r.Findings = append(r.Findings, one)
	}
	for _, f := range j.now {
		found, _ := j.ask.Memory.spots(f, Secret)
		for _, s := range found {
			if !real(f, s) {
				continue
			}
			there[s.Sum] = true
			add(f, s, isNew(f, s))
		}
	}
	for _, f := range j.older {
		found, _ := j.ask.Memory.spots(f, Secret)
		for _, s := range found {
			if known[s.Sum] && !j.ask.History || there[s.Sum] || !real(f, s) {
				continue
			}
			there[s.Sum] = true
			add(f, s, !j.ask.History)
		}
	}
}

func (j *Job) judgeCode(r *Result) {
	_, isNew := j.compares(Insecure)
	explains, _ := j.doers[Insecure].Tool.(Explains)
	for _, f := range j.now {
		if !isCode(f.Path) {
			continue
		}
		found, _ := j.ask.Memory.spots(f, Insecure)
		for _, s := range found {
			words, repair := s.Words, s.Repair
			if explains != nil {
				words, repair = explains.Explain(s.Rule)
			}
			one := Finding{Kind: Insecure, Rule: s.Rule, File: f.Path, Line: s.Line, Level: s.Level, Words: words, Repair: repair, New: isNew(f, s)}
			one.Until = j.until(Insecure, f.Path, s.Rule)
			one.Stops = one.New && one.Until == "" && ranks[s.Level] >= ranks[High]
			r.Findings = append(r.Findings, one)
		}
	}
}

// At is where it stands: "src/run.ts:4".
func (f Finding) At() string {
	if f.Line > 0 {
		return fmt.Sprintf("%s:%d", f.File, f.Line)
	}
	return f.File
}

// Newest is the version of a library that has none of these findings any more, "" where there is none.
func Newest(all []Finding) (fixed string) {
	for _, f := range all {
		if f.Fixed != "" && (fixed == "" || OlderThan(fixed, f.Fixed)) {
			fixed = f.Fixed
		}
	}
	return fixed
}

// Sentence is all of it in one line, in the form in which the first error of a check is said: where, what, and what repairs it.
func (f Finding) Sentence() string {
	return strings.TrimSpace(f.At() + ": " + f.Words + " " + f.Repair)
}

// Lines are what an agent has to read of the findings that stop its change: one line for each library with all that is known of it, and
// one for each other finding, at most so many.
func Lines(some []Finding, most int) (all []string) {
	of := map[string]int{}
	var kept []Finding
	more := map[int][]string{}
	for _, f := range some {
		key := f.Library + " " + f.Version
		if at, is := of[key]; f.Kind == Library && is {
			more[at] = append(more[at], f.Rule)
			if OlderThan(kept[at].Fixed, f.Fixed) {
				kept[at].Fixed = f.Fixed
				kept[at].Repair = fmt.Sprintf("Take %s %s or newer.", f.Library, f.Fixed)
			}
			continue
		} else if f.Kind == Library {
			of[key] = len(kept)
		}
		kept = append(kept, f)
	}
	for i, f := range kept {
		if len(all) == most {
			all = append(all, fmt.Sprintf("and %d more", len(kept)-most))
			break
		}
		if also := more[i]; len(also) > 0 {
			f.Words += fmt.Sprintf(" It has %d more of this kind (%s).", len(also), strings.Join(also[:min(len(also), 4)], ", "))
		}
		all = append(all, f.Sentence())
	}
	return all
}

// Age is how old the data are, for a sentence.
func Age(day string, now time.Time) string {
	at, err := time.Parse(time.DateOnly, day)
	if err != nil {
		return ""
	}
	if days := int(now.Sub(at).Hours() / 24); days > 1 {
		return fmt.Sprintf("%d days old", days)
	}
	return "of today"
}
