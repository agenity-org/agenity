package delivery

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/quality"
	"github.com/agenity-org/agenity/internal/safety"
)

// What a round says of the quality of a change: the files are counted before a line of it runs, and the rest is read from what its own
// check has written. Nothing runs a second time for it, and none of it holds a change up. docs/adr/0046-each-change-is-looked-through.md.

// countTakes is how long the counting of the files may take. It goes on beside the other steps.
const countTakes = time.Minute

// notes are what a round has learned of the quality of its commit.
type notes struct {
	counted chan struct{} // it is closed when source, added and err are there
	source  quality.Source
	added   quality.Added
	err     error

	ours          map[string]bool // the files of the commit
	reports       [][2]string     // that a test program can write: the folder of its package, and the name below it
	tests, linter bool            // the project has some

	check, walk     string // what they have written
	checked, passed bool   // the check has run to its end, and said yes
	coverage        quality.Coverage
}

var (
	linterFile = regexp.MustCompile(`(^|/)(\.eslintrc(\.\w+)?|eslint\.config\.\w+|\.oxlintrc\.json|biome\.jsonc?|\.?ruff\.toml|\.flake8|\.golangci\.\w+|clippy\.toml)$`)
	mostPlaces = 20 // folders with a package in which somebody looks for reports
)

// counts begins to count the files of a commit.
func (r *Rounds) counts(ctx context.Context, repo safety.Repo, base, tree string) *notes {
	n := &notes{counted: make(chan struct{}), ours: map[string]bool{}}
	files, err := repo.List(ctx, tree)
	if err != nil {
		n.err = err
		close(n.counted)
		return n
	}
	var places []string
	for _, f := range files {
		n.ours[f.Path] = true
		n.tests = n.tests || safety.IsOurs(f.Path) && isATest.MatchString(f.Path)
		n.linter = n.linter || linterFile.MatchString(f.Path)
		if dir := path.Dir(f.Path); slices.Contains(quality.Manifests, path.Base(f.Path)) && safety.IsOurs(f.Path) && !slices.Contains(places, dir) {
			places = append(places, dir)
		}
	}
	slices.SortStableFunc(places, func(a, b string) int { return strings.Count(a, "/") - strings.Count(b, "/") })
	if !slices.Contains(places, ".") {
		places = slices.Insert(places, 0, ".")
	}
	for _, dir := range places[:min(len(places), mostPlaces)] {
		for _, name := range quality.Reports {
			if !n.ours[path.Join(dir, name)] { // one in the commit says nothing of this round
				n.reports = append(n.reports, [2]string{dir, name})
			}
		}
	}
	go func() {
		defer close(n.counted)
		ctx, end := context.WithTimeout(ctx, countTakes)
		defer end()
		if base != "" {
			if n.added, n.err = quality.AddedIn(ctx, repo, base, tree); n.err != nil {
				return
			}
		}
		n.source, n.err = quality.Count(ctx, repo, base, tree, n.added)
	}()
	return n
}

// isATest are files with tests. A folder of that name can have others.
var isATest = regexp.MustCompile(`_test\.(go|py|rs|js|ts)$|\.(test|spec|cy)\.[cm]?[jt]sx?$|(^|/)test_[^/]*\.py$`)

// hears keeps what a step has written.
func (n *notes) hears(step, said string, e ending, err error) {
	switch {
	case n == nil || err != nil || e.Limit != "" || e.Code < 0 || e.Code == None:
	case step == stepCheck && !n.checked:
		n.check, n.checked, n.passed = said, true, e.Code == 0
	case step == stepWalk:
		n.walk = said
	}
}

const mostCoverage = 16 << 20 // bytes of one report

// covers reads which lines the tests of the check have run, before anything else can happen to the files.
func (n *notes) covers(ctx context.Context, b box) {
	if n == nil || !n.passed || len(n.reports) == 0 {
		return
	}
	ctx, end := context.WithTimeout(ctx, 20*time.Second)
	defer end()
	var names []string
	for _, one := range n.reports {
		names = append(names, path.Join(one[0], one[1]))
	}
	texts, err := b.reads(ctx, names)
	if err != nil {
		fmt.Fprintf(os.Stderr, "delivery: which lines the tests have run could not be read: %v\n", err)
	}
	seen := map[string]bool{}
	for _, one := range n.reports { // two reports of one package are the same run
		if text := texts[path.Join(one[0], one[1])]; len(text) > 0 && !seen[one[0]] {
			had := len(n.coverage.Lines)
			n.coverage.Add(one[1], strings.TrimPrefix(one[0], "."), text, func(name string) bool { return n.ours[name] })
			seen[one[0]] = len(n.coverage.Lines) > had
		}
	}
}

// says are the measurements of a commit, without those that the search for what is not safe has. isNew says whether it is a change, so that
// something can be new in it.
func (n *notes) says(commit, onto string, main bool) (all []ledger.Measure) {
	add := func(name string, value, of int, parts map[string]int, tool, version string) {
		m := ledger.Measure{Commit: commit, Onto: onto, Main: main, Name: name, State: ledger.Got, Value: float64(value), Of: float64(of), Unit: ledger.Measures[name].Unit, Tool: tool, ToolVersion: version, Parts: map[string]float64{}}
		for part, n := range parts {
			if part == ledger.News && main { // nobody has compared it with anything
				continue
			}
			m.Parts[part] = float64(n)
		}
		all = append(all, m)
	}
	gap := func(name, why string) { all = append(all, noMeasure(commit, onto, main, name, why)) }
	by := func(tools []string) string {
		one := strings.Join(tools, "+")
		return one[:min(len(one), 60)]
	}

	<-n.counted
	s := n.source
	switch {
	case n.err != nil:
		why := ledger.WhyBroke
		if errors.Is(n.err, context.DeadlineExceeded) {
			why = ledger.WhyTime
		}
		fmt.Fprintf(os.Stderr, "delivery: the files of %s could not be counted: %v\n", short(commit), n.err)
		gap(ledger.Complex, why)
		gap(ledger.Doubled, why)
	default:
		if s.Functions > 0 {
			add(ledger.Complex, s.Complex, s.Functions, map[string]int{ledger.LimitWas: quality.Limit, ledger.Most: s.Most, ledger.News: s.NewComplex}, quality.Tool, quality.Version)
		} else {
			gap(ledger.Complex, ledger.WhyNothing)
		}
		if s.Counted > 0 {
			add(ledger.Doubled, s.Doubled, s.Counted, map[string]int{ledger.News: s.NewDoubled}, quality.Tool, quality.Version)
		} else {
			gap(ledger.Doubled, ledger.WhyNothing)
		}
	}
	if !n.checked {
		return all
	}
	if t, known := quality.TestsIn(n.check + "\n" + n.walk); known {
		add(ledger.Tests, t.Run, 0, map[string]int{ledger.RedTests: t.Red, ledger.Skipped: t.Skipped}, by(t.Tools), "")
	} else if n.tests {
		gap(ledger.Tests, ledger.WhyNoReport)
	} else {
		gap(ledger.Tests, ledger.WhyNoTests)
	}
	if l, known := quality.LintIn(n.check, n.passed); known {
		add(ledger.Lint, l.Findings, 0, nil, by(l.Tools), "")
		if n.err == nil {
			all[len(all)-1].Of = float64(s.Lines)
		}
	} else if n.linter {
		gap(ledger.Lint, ledger.WhyNoReport)
	} else {
		gap(ledger.Lint, ledger.WhyNoLinter)
	}
	if ran, of, newRan, isNew := n.coverage.Sum(n.added); of > 0 {
		parts := map[string]int{ledger.NewCovered: newRan, ledger.NewLines: isNew}
		add(ledger.Coverage, ran, of, parts, by(n.coverage.Tools), "")
	} else if n.passed {
		gap(ledger.Coverage, ledger.WhyNoCoverage)
	}
	return all
}

func noMeasure(commit, onto string, main bool, name, why string) ledger.Measure {
	return ledger.Measure{Commit: commit, Onto: onto, Main: main, Name: name, State: ledger.Whys[why], Why: why}
}

// fromTheRound are the measures that only a check can have, so the main branch has them from the round of the same files.
var fromTheRound = []string{ledger.Tests, ledger.Coverage, ledger.Lint}

// tried is what the check said of a commit, by git's name of all its files together.
type tried struct {
	Files    string           `json:"files"`
	Measures []ledger.Measure `json:"measures"`
}

const mostTried = 30

// concludes writes down what a round has measured. The numbers of the main branch come from the look at it, see watch.go: here those of a
// check are kept for it. A squashed, a merged and a rebased change have other commits there, and the same files.
func (r *Rounds) concludes(job *Round, did did) {
	if r.Safety == nil || did.state != Green && did.state != Red {
		return
	}
	if job.notes != nil {
		job.measures = append(job.measures, job.notes.says(job.Commit, job.Onto, false)...)
	}
	r.mu.Lock()
	p := r.projectLocked(job.Repo)
	main := p.Main
	if job.files != "" && job.notes != nil && job.notes.checked {
		one := tried{Files: job.files}
		for _, m := range job.measures {
			if slices.Contains(fromTheRound, m.Name) {
				m.Onto = ""
				one.Measures = append(one.Measures, m)
			}
		}
		p.Tried = append(slices.DeleteFunc(p.Tried, func(t tried) bool { return t.Files == job.files }), one)
		p.Tried = p.Tried[max(0, len(p.Tried)-mostTried):]
		if p.Watched != nil && job.Commit == p.Watched.Commit { // it was looked at before its round
			p.Watched.Rules = ""
		}
	}
	r.mu.Unlock()
	if job.Branch == main {
		return
	}
	for name := range ledger.Measures {
		if !slices.ContainsFunc(job.measures, func(m ledger.Measure) bool { return m.Name == name }) {
			job.measures = append(job.measures, noMeasure(job.Commit, job.Onto, false, name, ledger.WhyNotRun))
		}
	}
	r.Log.Event(Event{Kind: Measured, Repo: job.Repo, Measures: job.measures})
}

// ofMain are the measurements of a commit of the main branch: its files counted, and what a check has said of the same files.
func (r *Rounds) ofMain(ctx context.Context, repo safety.Repo, p project, commit string) []ledger.Measure {
	n := r.counts(ctx, repo, "", commit)
	all := n.says(commit, "", true)
	var files bytes.Buffer
	if err := repo.Git(ctx, nil, &files, "rev-parse", commit+"^{tree}"); err != nil {
		fmt.Fprintf(os.Stderr, "delivery: the files of %s have no name: %v\n", short(commit), err)
	}
	var had []ledger.Measure
	for _, one := range p.Tried {
		if one.Files == strings.TrimSpace(files.String()) {
			had = one.Measures
		}
	}
	for _, name := range fromTheRound {
		at := slices.IndexFunc(had, func(m ledger.Measure) bool { return m.Name == name })
		if at < 0 {
			all = append(all, noMeasure(commit, "", true, name, ledger.WhyNotRun))
			continue
		}
		m := had[at]
		m.Commit, m.Main, m.Parts = commit, true, map[string]float64{}
		for part, n := range had[at].Parts {
			if part != ledger.NewCovered && part != ledger.NewLines && part != ledger.News {
				m.Parts[part] = n
			}
		}
		all = append(all, m)
	}
	return all
}

// ─── reading a file of a box ─────────────────────────────────────

// reads has the beginning of each file that is there.
func (s beside) reads(_ context.Context, names []string) (map[string][]byte, error) {
	root, err := os.OpenRoot(s.w.tree)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	texts := map[string][]byte{}
	for _, name := range names {
		file, err := root.OpenFile(filepath.FromSlash(name), os.O_RDONLY|syscall.O_NONBLOCK, 0)
		if err != nil {
			continue
		}
		if is, err := file.Stat(); err == nil && is.Mode().IsRegular() {
			texts[name], _ = io.ReadAll(io.LimitReader(file, mostCoverage))
		}
		_ = file.Close()
	}
	return texts, nil
}

func (c *container) reads(ctx context.Context, names []string) (map[string][]byte, error) {
	spec := c.spec(append([]string{"/usr/bin/head", "-v", "-c", fmt.Sprint(mostCoverage), "--"}, names...))
	spec.Dir, spec.Read = "{box}/tree", []string{"{box}/tree"}
	var out bytes.Buffer
	if _, err := c.does(ctx, spec, &upTo{to: &out, left: mostReport}); err != nil {
		return nil, err
	}
	texts, rest := map[string][]byte{}, out.Bytes()
	for i, name := range names { // they come in their order
		_, after, is := bytes.Cut(rest, []byte("==> "+name+" <==\n"))
		if !is {
			continue
		}
		rest, texts[name] = after, after
		for _, next := range names[i+1:] {
			if at := bytes.Index(after, []byte("==> "+next+" <==\n")); at >= 0 {
				texts[name] = after[:at]
				break
			}
		}
	}
	return texts, nil
}
