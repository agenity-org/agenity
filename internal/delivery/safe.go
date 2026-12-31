package delivery

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/safety"
)

// The step "safe" of a round: known vulnerabilities, secrets and insecure code. It is Agenity's own, and it is over before the first
// line of code of the change runs. docs/adr/0046-each-change-is-looked-through.md.

const stepSafe = "safe"

// safeTakes is how long a search may take, without the waiting for its programs and its data.
const safeTakes = 5 * time.Minute

// repoIn is the repository in a folder of ours, for a search.
func (r *Rounds) repoIn(dir string) safety.Repo {
	return safety.Repo{Git: func(ctx context.Context, in io.Reader, out io.Writer, args ...string) error {
		return r.gitFrom(ctx, dir, in, out, args...)
	}}
}

// memoryOf is what is remembered of the files of a project. The rounds of one share it.
func (r *Rounds) memoryOf(repo string) *safety.Memory {
	one, _ := r.memory.LoadOrStore(repo, &safety.Memory{File: filepath.Join(r.folderOf(repo), "looked.json")})
	return one.(*safety.Memory)
}

// asksWhat is what the search of a round is about.
func (r *Rounds) asksWhat(ctx context.Context, job *Round, w workplace, where Where) safety.Ask {
	ask := safety.Ask{Repo: r.repoIn(w.tree), Tree: "HEAD", Base: job.Onto, Branch: job.Commit, Memory: r.memoryOf(job.Repo), Jobs: where.jobs()}
	if job.Onto == "" { // the main branch itself, or a repository that has none yet
		if ask.Base = safety.NoCommit; job.From != "" {
			if ask.Base = job.From; !r.is(ctx, w.tree, job.From) { // somebody wrote it anew, and nobody knows what is new
				ask.Base, ask.Branch = "", ""
			}
		}
	}
	return ask
}

// jobs is how many files are looked at at once.
func (w Where) jobs() int {
	if w.Place == InBox {
		return min(max(w.Cores, 1), 4)
	}
	return min(max(runtime.NumCPU()/2, 1), 4)
}

// prepares reads all that the search of a round needs, while nobody but Agenity has touched the files.
func (r *Rounds) prepares(ctx context.Context, job *Round, w workplace, where Where, own string) (*safety.Job, error) {
	folder := filepath.Join(own, "pack")
	if err := os.MkdirAll(folder, 0o700); err != nil {
		return nil, err
	}
	return r.Safety.Prepare(ctx, r.asksWhat(ctx, job, w, where), folder)
}

// safe looks a change through. d is there when it does not go on, and b is nil when no program has to run.
func (r *Rounds) safe(ctx context.Context, job *Round, p project, w workplace, b box, look *safety.Job, log io.Writer) (d *did) {
	began := time.Now()
	_, _ = fmt.Fprintf(log, "== %s ==\n", stepSafe)
	defer func() { _, _ = fmt.Fprintf(log, "[%s took %s]\n", stepSafe, inWords(time.Since(began))) }()
	if !look.Idle() {
		at, over := r.placeIn(ctx, b, w)
		own, end := context.WithTimeoutCause(ctx, safeTakes+2*cmp.Or(r.Safety.Patience, 2*time.Minute), errLimit)
		look.Look(own, at)
		end()
		over()
	}
	if ctx.Err() != nil { // a newer push, or Agenity ends
		return &did{state: Broke, step: stepSafe, words: "The search for what is not safe was not run to its end."}
	}
	result := look.Judge()
	job.measures = append(job.measures, securityOf(result, job.Commit, job.Onto, false)...)
	for _, line := range describes(result) {
		_, _ = fmt.Fprintln(log, line)
	}
	for _, program := range []string{safety.Libraries, safety.Leaks, safety.Code} {
		switch why := result.Gaps[program]; why {
		case "":
			job.searched = append(job.searched, program)
		case safety.NoProgram, safety.NoData, safety.OldData:
			r.person(job.Agent, "Agenity does not look for "+looksFor[program]+" now: "+whyNot(result, program)+".", helpSearch[why])
		case safety.Nothing:
		default:
			fmt.Fprintf(os.Stderr, "delivery: the round of %s at %s: %s: %v\n", job.Branch, short(job.Commit), program, result.Errs[program])
			// Where it has never worked it is no answer about this change. Where it has, the change can be the reason.
			if p.Searched[program] == safety.VersionOf(program) && d == nil {
				d = &did{state: Broke, step: stepSafe, help: helpLog, words: "The search for " + looksFor[program] + " did not come to its end, so nobody knows whether this change is safe."}
			}
		}
	}
	if stop := result.Stop(); len(stop) > 0 {
		all := safety.Lines(stop, mostLast)
		for i := range all {
			all[i] = shown(all[i])
		}
		return &did{state: Red, step: stepSafe, words: "It is not safe: " + all[0], first: all[0], last: all, found: stop[:min(len(stop), mostFound)]}
	}
	return d
}

// shown is a line of a search as it stands on a page and in a message. It says what repairs it at its end, so it may be longer than
// what a program has written.
func shown(line string) string {
	var out strings.Builder
	for part := range slices.Chunk([]rune(line), mostOfAnError) {
		out.WriteString(seen(string(part)))
	}
	return cutAt(out.String(), 3*mostOfAnError)
}

// mostFound is how many findings a round keeps for the page.
const mostFound = 50

var looksFor = map[string]string{safety.Libraries: "known vulnerabilities", safety.Leaks: "secrets", safety.Code: "insecure code"}

var helpSearch = map[string]string{
	safety.NoProgram: "Look whether the computer on which Agenity runs reaches github.com. Agenity tries it again by itself.",
	safety.NoData:    "Look whether the computer on which Agenity runs reaches osv-vulnerabilities.storage.googleapis.com. Agenity tries it again by itself.",
	safety.OldData:   "What it knows of vulnerabilities is more than two weeks old. Look whether the computer on which Agenity runs reaches osv-vulnerabilities.storage.googleapis.com.",
}

func whyNot(r safety.Result, program string) string {
	if err := r.Errs[program]; err != nil {
		return strings.TrimSuffix(cutAt(seen(err.Error()), mostOfAnError), ".")
	}
	return map[string]string{safety.NoData: "it has no list of them yet", safety.OldData: "its list of them is too old"}[r.Gaps[program]]
}

// describes is what the log of the round says of a search: how much was looked at, and what was found.
func describes(r safety.Result) (all []string) {
	for _, program := range []string{safety.Libraries, safety.Leaks, safety.Code} {
		line := capital(looksFor[program]) + ": "
		switch why := r.Gaps[program]; why {
		case "":
			kind := map[string]string{safety.Libraries: safety.Library, safety.Leaks: safety.Secret, safety.Code: safety.Insecure}[program]
			n, isNew, aside := 0, 0, 0
			for _, f := range r.Findings {
				if f.Kind != kind {
					continue
				} else if f.Until != "" {
					aside++
					continue
				}
				n++
				if f.New {
					isNew++
				}
			}
			line += fmt.Sprintf("%d, %d of them new", n, isNew)
			if aside > 0 {
				line += fmt.Sprintf(", and %d more are set aside in %s", aside, safety.AsideFile)
			}
			switch program {
			case safety.Libraries:
				line += fmt.Sprintf(". %d libraries were looked at, with the list of %s", r.Libraries, r.Day)
			case safety.Code:
				line += fmt.Sprintf(". %d files were looked at", r.Files)
			}
			line += "."
		case safety.Nothing:
			line += "there is nothing here that could have any."
		default:
			line += "nobody has looked: " + cmp.Or(whyNot(r, program), why) + "."
		}
		all = append(all, line)
	}
	for _, says := range r.Says {
		all = append(all, shown(says))
	}
	for i, f := range r.Findings {
		if i == mostFound {
			all = append(all, fmt.Sprintf("and %d more", len(r.Findings)-i))
			break
		}
		about := f.Level
		if f.New {
			about += ", new"
		}
		if f.Until != "" {
			about += ", set aside until " + f.Until
		}
		all = append(all, fmt.Sprintf("  [%s] %s %s", about, shown(f.At()), shown(f.Words)))
	}
	return all
}

// securityOf are the measurements of a search.
func securityOf(r safety.Result, commit, onto string, main bool) (all []ledger.Measure) {
	of := func(name, program, kind, rules string, levels bool) {
		m := ledger.Measure{Commit: commit, Onto: onto, Main: main, Name: name, Tool: program, ToolVersion: safety.VersionOf(program), Rules: rules}
		if why := r.Gaps[program]; why != "" {
			m.State, m.Why = ledger.Whys[why], why
			all = append(all, m)
			return
		}
		m.State, m.Unit, m.Parts = ledger.Got, ledger.Measures[name].Unit, map[string]float64{ledger.SetAside: 0, ledger.News: 0}
		if levels {
			for _, level := range []string{ledger.Critical, ledger.High, ledger.Medium, ledger.Low, ledger.Unrated} {
				m.Parts[level] = 0
			}
		}
		if kind == safety.Library {
			m.Parts[ledger.Repairable] = 0
		}
		if kind == safety.Secret && r.WholeHistory {
			m.Parts[ledger.InHistory] = 0
		}
		for _, f := range r.Findings {
			switch {
			case f.Kind != kind || kind == safety.Secret && f.Commit != "" && main && !r.WholeHistory:
				continue
			case f.Until != "":
				m.Parts[ledger.SetAside]++
				continue
			}
			m.Value++
			if f.New {
				m.Parts[ledger.News]++
			}
			if levels {
				m.Parts[f.Level]++
			}
			if kind == safety.Library && f.Fixed != "" {
				m.Parts[ledger.Repairable]++
			}
			if f.Commit != "" && r.WholeHistory {
				m.Parts[ledger.InHistory]++
			}
		}
		m.Of = map[string]float64{safety.Library: float64(r.Libraries), safety.Insecure: float64(r.Files)}[kind]
		all = append(all, m)
	}
	of(ledger.KnownFaults, safety.Libraries, safety.Library, r.Day, true)
	of(ledger.Secrets, safety.Leaks, safety.Secret, "", false)
	of(ledger.InsecureCode, safety.Code, safety.Insecure, safety.RulesVersion(), true)
	return all
}

// ─── where the programs run ──────────────────────────────────────

// mostReport is how much one of the programs may write.
const mostReport = 64 << 20

// placeIn is where the programs of a search run for a box, and what takes them away again.
func (r *Rounds) placeIn(ctx context.Context, b box, w workplace) (at safety.Place, over func()) {
	if c, is := b.(*container); is {
		return inContainerOf{c}, func() {
			// What lies there counts for the disk that the change may use.
			spec := c.spec([]string{"/bin/rm", "-rf", "{box}/" + safety.Folder}, "{box}")
			if e, err := c.does(ctx, spec, io.Discard); ctx.Err() == nil && (err != nil || e.Code != 0) {
				fmt.Fprintf(os.Stderr, "delivery: the programs of a search stay in a box: %d %v\n", e.Code, err)
			}
		}
	}
	own := filepath.Dir(w.tree)
	return besideUs{r, own}, func() { sweep(filepath.Join(own, safety.Folder)) }
}

// envOf is what a program of a search gets of an environment. A way to the network is not in it.
func envOf(folder string, more []string) []string {
	env := []string{"PATH=/usr/local/bin:/usr/bin:/bin", "HOME=" + folder + "/home", "TMPDIR=" + folder + "/home", "XDG_CACHE_HOME=" + folder + "/home", "LANG=C.UTF-8", "TZ=UTC", "NO_COLOR=1"}
	return append(env, there(folder, more)...)
}

// listOf is what a program of a search has to see of the folders above its own. osv-scanner goes to a lock file step by step from the first
// folder of the computer and opens each one. Without that it says that it does not know the file, for every file.
func listOf(program string) []string {
	if program == safety.Libraries {
		return []string{"/"}
	}
	return nil
}

func there(folder string, all []string) (some []string) {
	for _, one := range all {
		some = append(some, strings.ReplaceAll(one, "{safe}", folder))
	}
	return some
}

// failed is what an ending means for a search.
func (e ending) failed(program, said string) error {
	switch {
	case e.Limit != "":
		return safety.ErrMemory
	case e.Code < 0 || e.Code > 128:
		return fmt.Errorf("%s was ended: %s", program, cutAt(seen(strings.TrimSpace(said)), mostOfAnError))
	}
	return nil
}

type inContainerOf struct{ c *container }

func (p inContainerOf) Processor() string { return p.c.processor }

func (p inContainerOf) Lay(ctx context.Context, pack io.Reader) error {
	_, err := p.c.asks(ctx, pack, boxStock)
	return err
}

func (p inContainerOf) Run(ctx context.Context, program, at string, env, args []string, out string) (int, []byte, error) {
	const folder = "{box}/" + safety.Folder
	spec := p.c.spec(append([]string{cmp.Or(at, "{box}/"+safety.BinFolder+"/"+program)}, there(folder, args)...), folder+"/out", folder+"/home")
	spec.Dir, spec.Env, spec.Read, spec.List = folder+"/home", envOf(folder, env), []string{folder}, listOf(program)
	said := &ends{to: io.Discard}
	e, err := p.c.does(ctx, spec, said)
	if err = cmp.Or(err, e.failed(program, said.String())); err != nil {
		return 0, nil, err
	}
	var text bytes.Buffer
	spec = p.c.spec([]string{"/bin/cat", folder + "/out/" + out}, folder+"/home")
	spec.Dir, spec.Read = folder+"/home", []string{folder}
	is, err := p.c.does(ctx, spec, &upTo{to: &text, left: mostReport})
	if err = cmp.Or(err, is.failed("cat", "")); err == nil && is.Code != 0 {
		err = fmt.Errorf("%s ended with %d and wrote nothing: %s", program, e.Code, cutAt(seen(strings.TrimSpace(said.String())), mostOfAnError))
	}
	return e.Code, text.Bytes(), err
}

type besideUs struct {
	r   *Rounds
	own string // the folder of the round
}

func (p besideUs) Processor() string                           { return "" }
func (p besideUs) Lay(_ context.Context, pack io.Reader) error { return unpack(p.own, pack) }

func (p besideUs) Run(ctx context.Context, program, at string, env, args []string, out string) (int, []byte, error) {
	folder, said := filepath.Join(p.own, safety.Folder), &ends{to: io.Discard}
	spec := Spec{Run: append([]string{at}, there(folder, args)...), Dir: folder + "/home", Env: envOf(folder, env), Must: p.r.Agents.Contained(), Ports: p.r.Ports(),
		Write: []string{folder + "/out", folder + "/home"}, Read: []string{folder, at}, List: listOf(program)}
	e, err := runBox(ctx, p.r.Self, spec, said)
	if err != nil {
		return 0, nil, err
	}
	if e.Limit == limitComputer && e.Code != 128+9 { // it was some other program of this computer
		e.Limit = ""
	}
	if err := e.failed(program, said.String()); err != nil {
		return 0, nil, err
	}
	file, err := os.Open(filepath.Join(folder, "out", out))
	if err != nil {
		return 0, nil, fmt.Errorf("%s ended with %d and wrote nothing: %s", program, e.Code, cutAt(seen(strings.TrimSpace(said.String())), mostOfAnError))
	}
	defer file.Close()
	text, err := io.ReadAll(io.LimitReader(file, mostReport))
	return e.Code, text, err
}

// spec is a step of our own in the box: a program that may write in some folders alone.
func (c *container) spec(run []string, write ...string) Spec {
	return Spec{Run: run, Dir: "{box}", Env: []string{"PATH=/usr/local/bin:/usr/bin:/bin", "LANG=C.UTF-8"}, Write: write,
		Folder: "{box}", Most: int64(c.where.DiskMiB) << 20, Left: int64(diskLeft) << 20, Memory: int64(c.where.MemoryMiB) << 20}
}

// does runs a Spec in the box, and says how it ended.
func (c *container) does(ctx context.Context, spec Spec, out io.Writer) (ending, error) {
	return c.doesUntil(ctx, nil, spec, out)
}

// doesUntil also ends the step when enough is closed, and then waits until nothing of it runs any more.
func (c *container) doesUntil(ctx context.Context, enough <-chan struct{}, spec Spec, out io.Writer) (ending, error) {
	return c.doesBy(ctx, enough, boxStep, spec, out)
}

func (c *container) doesBy(ctx context.Context, enough <-chan struct{}, verb string, spec Spec, out io.Writer) (ending, error) {
	text, err := json.Marshal(spec)
	if err != nil {
		return ending{Code: errNoBox}, err
	}
	in, stays := io.Pipe() // the step runs as long as this is open
	defer stays.Close()
	over := make(chan struct{})
	defer close(over)
	go func() {
		_, _ = stays.Write(append(text, '\n'))
		select {
		case <-enough:
			_ = stays.Close()
		case <-over:
		}
	}()
	defer in.Close()
	code, said, err := c.call(ctx, in, out, verb)
	if errors.Is(err, errBoxGone) && c.at.lost(ctx) { // nobody there says anything
		err = fmt.Errorf("%w: %w", errBoxGone, errNoLine)
	}
	if err != nil {
		return ending{Code: code}, err
	}
	return readEnding(code, said)
}
