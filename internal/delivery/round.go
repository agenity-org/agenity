package delivery

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/agenity-org/agenity/internal/kits"
	"github.com/agenity-org/agenity/internal/places"
	"github.com/agenity-org/agenity/internal/safety"
)

// did is what came out of a round.
type did struct {
	state, step, words, first string
	help                      string // what helps, see Round.Help
	last                      []string
	noWalk                    bool
	limit                     string         // that ended it
	small                     bool           // its box had less disk than the settings say, see Round.Small
	most                      int            // what it had of the limit that ended it, see Round.Most
	within                    map[string]int // that a green one had, see Where.within
	noBox                     string         // why its box did not start
	refused                   []string       // hosts that it wanted and does not reach
	found                     []safety.Finding
	all, changes              []Change // to its judge, and those that nobody has said yes to
	saw                       *sawTest // of a test that is written before the code
}

// workplace is where a round works. Only cache and tools stay for the next one of the same project,
// and only of one that runs beside Agenity: a box has those of the main branch (stock.go).
type workplace struct {
	mirror string // the commits: a repository of Agenity's own, which the round only reads
	tree   string // the files, for this round alone
	home   string // of its programs, empty at the beginning
	tmp    string
	cache  string // what the package managers have fetched
	tools  string // as the lock file of the project names them
	log    string
}

const (
	stepMerge = "merge"
	stepTools = "tools"
	stepSetup = "setup"
	stepCheck = "check"
	stepWalk  = "walk"
)

// runs runs a round to its end. at is told where it is.
func (r *Rounds) runs(ctx context.Context, job *Round, p project, where Where, at func(step string)) (out did) {
	dir := r.folderOf(job.Repo)
	own := filepath.Join(dir, atWork+job.ID)
	inBox := where.Place == InBox
	w := workplace{r.mirrorOf(job.Repo), filepath.Join(own, "tree"), filepath.Join(own, "home"), filepath.Join(own, "tmp"),
		filepath.Join(dir, "cache"), filepath.Join(dir, "tools"), r.logOf(job)}
	broke := func(step, words, help string, err error) did {
		fmt.Fprintf(os.Stderr, "delivery: the round of %s at %s: %s: %v\n", job.Branch, short(job.Commit), words, err)
		return did{state: Broke, step: step, words: words, help: help}
	}
	saw := &sawTest{}
	if job.ForTest > 0 {
		defer func() { out = saw.ends(out, job.ForTest) }()
	}
	sweep(own)
	defer sweep(own)
	for _, d := range []string{w.home, w.tmp, w.cache, w.tools, filepath.Dir(w.log)} {
		if inBox && (d == w.cache || d == w.tools) { // a box has its own
			continue
		}
		if err := os.MkdirAll(d, 0o700); err != nil {
			return broke(stepMerge, "Agenity cannot make the folder of the round.", helpFolder, err)
		}
	}
	log, err := os.OpenFile(w.log, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return broke(stepMerge, "Agenity cannot write the log of the round.", helpFolder, err)
	}
	defer log.Close()
	_, _ = fmt.Fprintf(log, "%s\n%s\n", where.Ran, where.size())

	at(stepMerge)
	main := p.Main
	if p.Heads[main] == "" {
		main = job.Branch // the repository has no main branch yet
	}
	if err := r.fetch(ctx, w.mirror, job, main); err != nil {
		return broke(stepMerge, "The commit could not be fetched from the Git server.", helpServer, err)
	}
	if _, err := r.git(ctx, w.mirror, "cat-file", "-e", job.Commit+"^{commit}"); err != nil {
		return did{state: Ended, step: stepMerge, words: "The branch has another commit by now."}
	}
	if job.ForTest == 0 {
		job.Tickets = r.ticketsOf(ctx, w.mirror, job, main)
	}
	job.Onto = ""
	if d := r.fitsHere(ctx, w.mirror, job.Commit, where); d != nil {
		return *d
	}
	fits, err := r.merge(ctx, w, job, main)
	if job.Onto != "" {
		_, _ = fmt.Fprintf(log, "Commit %s of %s, joined with %s at %s.\n", job.Commit, job.Branch, main, job.Onto)
	} else {
		_, _ = fmt.Fprintf(log, "Commit %s of %s.\n", job.Commit, job.Branch)
	}
	if name := (noFile{}); errors.As(err, &name) {
		_, _ = fmt.Fprintf(log, "== %s ==\n%s\n", stepMerge, name.said)
		return did{state: Red, step: stepMerge, words: "The files of this commit cannot be laid out: " + name.said, first: name.said}
	} else if err != nil {
		return broke(stepMerge, "The files of the commit could not be laid out.", helpFolder, err)
	} else if fits != "" {
		_, _ = fmt.Fprintf(log, "== %s ==\n%s\n", stepMerge, fits)
		return did{state: Red, step: stepMerge, words: "It does not fit onto " + main + " any more: " + fits, first: fits}
	}
	k := r.kits(job.Repo)
	if k.Starts == nil { // it was chosen a moment ago
		return broke(stepMerge, r.unset(job.Repo), helpOff, errors.New(NoStarter))
	}
	judge, unseen, err := r.compares(ctx, k, w.tree, job, p.Good)
	if err != nil {
		return broke(stepMerge, "What this change does to the tests could not be read.", helpLog, err)
	}
	tests, err := r.proves(ctx, k, w.tree, judge)
	if err != nil {
		return broke(stepMerge, "The new tests could not be read.", helpLog, err)
	}
	var beside []laid
	var its itsTests
	itsWords := ""
	if job.ForTest > 0 {
		if saw.files, beside, err = r.apart(ctx, k, w.tree, judge); err != nil {
			return broke(stepMerge, "The files of the test could not be read.", helpLog, err)
		} else if len(saw.files) == 0 {
			return did{state: Red, step: stepTests, words: "No file of this push belongs to a test."}
		}
	} else {
		its = r.itsTests(job, &judge, tests)
		defer func() {
			if out.state == Green {
				out.words = strings.TrimSpace(strings.TrimSpace(itsWords+" "+out.words) + " " + unseen)
			}
			if out = out.with(judge.changes, r.needs(job.Repo, job.Branch, judge.changes)); out.state == Red && out.step == stepTests && its.take != "" {
				out.help = "The test that was written before the code is there with: " + its.take
			}
		}()
	}
	text, sources := r.lies(ctx, k, w.tree)
	switch {
	case !k.Has(text, stepCheck):
		words := k.Starts.File + " has no check any more. Without it nobody knows whether this works."
		return did{state: Red, step: stepCheck, words: words, first: words}
	case k.Starts.Idle(text, stepCheck):
		words := "The check in " + k.Starts.File + " only says yes: it runs nothing that could fail."
		return did{state: Red, step: stepCheck, words: words, first: words}
	}

	job.files, _ = r.git(ctx, w.tree, "rev-parse", "HEAD^{tree}")
	job.files = strings.TrimSpace(job.files)
	var look *safety.Job
	if r.Safety != nil && job.ForTest == 0 { // a test is looked through with the code for it
		job.notes = r.counts(ctx, k, r.repoIn(w.tree), r.asksWhat(ctx, job, w, where).Base, "HEAD")
		defer func() { <-job.notes.counted }() // it reads the files of the round
		at(stepSafe)
		if look, err = r.prepares(ctx, job, w, where, own); err != nil {
			return broke(stepSafe, "The files of the commit could not be read.", helpLog, err)
		}
		if look.Idle() { // all of it was looked at before
			if d := r.safe(ctx, job, p, w, nil, look, log); d != nil {
				return *d
			}
			look = nil
		}
	}

	if look == nil { // else the search still waits for a place to run in, and nobody may read that it is over
		at(stepTools)
	}
	if where.Place != InBox {
		most, end := context.WithTimeoutCause(ctx, where.limit, errLimit)
		job.browser = r.browserOf(most, job.Repo, w.tree, runtime.GOARCH, log)
		end()
	}
	opens, end := ctx, context.CancelFunc(func() {})
	if where.site.Door == "" { // a cluster may let a box wait, and says what for
		opens, end = context.WithTimeoutCause(ctx, where.limit, errLimit)
	}
	defer end()
	b, err := r.open(opens, job, w, where, k, main, true, log)
	if wait := (waitsFor{}); errors.As(err, &wait) {
		return did{state: Waits, words: wait.words, help: wait.help}
	} else if errors.Is(err, errTooMuch) {
		return where.hits(stepMerge, limitDisk, where.DiskMiB, "the commits of this branch take more than the "+places.GB(where.DiskMiB)+" that a box may write")
	} else if errors.Is(err, errNoStart) {
		d := broke(stepTools, capital(err.Error())+".", where.site.reads().start, err)
		if where.site.ID == "" { // in a chosen one it is tried again and again
			d.noBox = seen(strings.TrimPrefix(err.Error(), errNoStart.Error()+": "))
		}
		return d
	} else if err != nil {
		return broke(stepTools, capital(strings.TrimSuffix(err.Error(), "."))+".", helpLog, err)
	}
	defer b.close()
	fetched := func() int64 { return 0 } // beside Agenity nobody counts it, and what was fetched stays there
	if its, is := b.(*container); is {
		where, fetched = its.where, its.gate.came.Load // it can have less disk than the settings say
		job.processor, job.browser = its.processor, its.browser
	}
	if look != nil {
		at(stepSafe)
		if d := r.safe(ctx, job, p, w, b, look, log); d != nil {
			return *d
		}
		at(stepTools)
	}
	if job.notes != nil { // from here on code of the change runs, and git reads nothing there any more
		<-job.notes.counted
	}
	tools, end := lasts(ctx, where.limit, fetched) // what the box needed to begin is not its fault
	defer end()
	run := func(ctx context.Context, step, title string, args ...string) (ending, string, error) {
		began := time.Now()
		_, _ = fmt.Fprintf(log, "== %s ==\n", title)
		e, said, err := b.run(ctx, step, args...)
		_, _ = fmt.Fprintf(log, "[%s took %s]\n", step, inWords(time.Since(began)))
		return e, said, err
	}
	if err := b.lays(tools, beside); err != nil {
		return broke(stepTools, "What was pushed beside the test could not be laid back.", helpLog, err)
	}
	e, said, err := run(tools, stepTools, stepTools, k.Starts.Install...)
	if d := r.came(ctx, k, job, where, b, stepTools, e, said, err); d != nil {
		return *d
	}

	whole, end := lasts(ctx, where.limit, fetched)
	defer end()
	d := did{state: Green, noWalk: true, within: where.within()}
	for _, step := range []string{stepSetup, stepCheck, stepWalk} {
		if step == stepCheck && job.ForTest > 0 {
			return r.seesTest(whole, job, where, b, beside, tests, run, at, saw)
		}
		if step == stepCheck && len(its.here) > 0 {
			at(stepIts)
			var d *did
			if d, itsWords = its.asked(whole, b, where.limit, tests, run); d != nil {
				return *d
			}
		}
		if step != stepCheck && !k.Has(text, step) {
			continue
		}
		at(step)
		e, said, err := run(whole, step, step, k.Starts.Run(step)...)
		job.notes.hears(step, said, e, err)
		if step == stepCheck {
			job.notes.results(whole, b)
			job.notes.covers(whole, b)
		}
		if err == nil && e.Code == None && e.Limit == "" { // it says so itself, and that is no pass
			if step == stepCheck {
				return did{state: Red, step: step, words: "This project has no check yet.", first: "check says that there is none yet"}
			}
			continue
		}
		if d := r.came(ctx, k, job, where, b, step, e, said, err); d != nil {
			return *d
		}
		if step == stepWalk {
			d.noWalk = false
		}
	}

	// Do the new tests notice anything? Whatever comes out, the round goes on: it names all at once.
	if tests = its.left(tests); len(tests.all) > 0 {
		at(stepTests)
		found, words := tests.seenRed(whole, b, where.limit, run)
		judge.changes = append(judge.changes, found...)
		unseen = strings.TrimSpace(unseen + " " + words)
		_, _ = b.net() // what these have not reached is not the fault of what comes next
	}

	// Does the check notice anything? Its source files are broken in the copy, which is thrown away
	// after that, and it runs once more. One that says yes even then checks nothing.
	at(stepCheck + ", with broken files")
	if len(sources) == 0 {
		d.words = "Whether the check notices a fault was not tried: Agenity knows no source file here."
		return d
	}
	broken, err := b.breaks(whole, sources)
	if err != nil {
		fmt.Fprintf(os.Stderr, "delivery: the files could not be broken: %v\n", err)
	}
	switch {
	case whole.Err() != nil || errors.Is(err, errBoxGone) || err != nil && noRoom.MatchString(err.Error()):
		if whole.Err() == nil {
			return *r.came(ctx, k, job, where, b, stepCheck, ending{}, "", err)
		}
	case err != nil || broken == 0:
		return did{state: Red, step: stepCheck, words: takesAway, first: strings.TrimSuffix(takesAway, "."), noWalk: d.noWalk}
	}
	e, _, err = run(whole, stepCheck, fmt.Sprintf("check once more, with %d broken source files: it has to say no", broken), k.Starts.Run(stepCheck)...)
	switch {
	case err != nil && whole.Err() == nil:
		return *r.came(ctx, k, job, where, b, stepCheck, e, "", err)
	case err != nil:
		d.words = "Whether the check notices a fault was not seen in time."
	case e.Limit == limitFull || e.Limit == limitUnclear || e.Limit == limitComputer && where.Place == InBox:
		return *r.came(ctx, k, job, where, b, stepCheck, e, "", nil)
	case e.Limit != "": // it was within them before, and it can have been one of them that stopped it
		d.words = "Whether the check notices a fault was not seen: with broken files it came to a limit of its box."
	case e.Code == 0:
		return did{state: Red, step: stepCheck, words: hollow, first: strings.TrimSuffix(hollow, "."), noWalk: d.noWalk}
	}
	return d
}

// atWork is how the folder of a round that runs begins.
const atWork = "at-"

// open makes the box of a round, with the files of its commit in it, and stocked what its main branch has
// fetched before.
func (r *Rounds) open(ctx context.Context, job *Round, w workplace, where Where, k kits.Set, main string, stocked bool, log io.Writer) (box, error) {
	locked := r.locks(ctx, k, w.tree)
	if where.Place != InBox {
		ctx, end := context.WithTimeoutCause(ctx, where.limit, errLimit)
		defer end()
		program, err := k.Starts.Program(ctx, filepath.Join(r.Launchers, k.Starts.Name))
		if err != nil {
			return nil, err
		}
		return beside{r: r, w: w, kits: k, program: program, log: log, locked: locked, browser: job.browser}, nil
	}
	bundle, commit, err := r.bundle(ctx, w, main, where.DiskMiB)
	if err != nil {
		return nil, fmt.Errorf("the files of the commit could not be packed: %w", err)
	}
	c, err := r.getsBox(ctx, job.ID, job.Repo, where, k, log, func(what waitsFor) { r.says(job.ID, what) })
	if err != nil {
		return nil, err
	}
	ctx, end := context.WithTimeoutCause(ctx, where.limit, errLimit) // it can have waited for its box for longer than a round lasts
	defer end()
	c.locked = locked
	if err := c.fill(ctx, bundle, commit, main); err != nil {
		c.close()
		return nil, err
	}
	if c.processor, err = c.asks(ctx, nil, boxKind); err == nil && stocked {
		err = c.stocks(ctx, r.stockOf(job.Repo, c.processor))
	}
	if err == nil {
		err = c.browses(ctx, r, job.Repo, w.tree)
	}
	if err != nil {
		c.close()
		return nil, err
	}
	return c, nil
}

// getsBox starts an empty box for a round, or for something else of a project that has an ID of its own.
func (r *Rounds) getsBox(ctx context.Context, id, repo string, where Where, k kits.Set, log io.Writer, says func(waitsFor)) (c *container, err error) {
	r.mu.Lock()
	hosts := slices.Concat(r.kept.Settings.Hosts, r.kept.Settings.HostsOf[repo])
	r.mu.Unlock()
	if err = r.sweeps(ctx, where.site); err == nil {
		c, err = r.boxes.open(ctx, where.site, id, where, k, hosts, log, says)
	}
	if no := (*places.Refusal)(nil); errors.As(err, &no) && no.Later {
		if no.Code == places.NotReached { // it does not answer now
			return nil, waitsFor{words: no.Message, help: where.site.reads().help}
		}
		return nil, waitsFor{words: no.Message, help: helpGoesOn} // it is full, and its words say what helps
	} else if err != nil {
		return nil, err
	}
	r.boxed(where.site)
	return c, nil
}

// came says what came out of a round whose step ended like this, nil when it goes on.
func (r *Rounds) came(ctx context.Context, k kits.Set, job *Round, where Where, b box, step string, e ending, said string, err error) *did {
	refused, failed := b.net()
	first, last := firstError(k, said)
	over := func(state, words, first string) *did {
		return &did{state: state, step: step, words: capital(words) + ".", first: first, last: last, limit: e.Limit, refused: refused}
	}
	// unknown is for what the change need not have done: what starts the box, the computer, the network or a server
	// can. Some of it only the change says, and it may lie. It gains nothing by that: nobody knows then,
	// and its ticket stays open.
	unknown := func(words, help string) *did {
		d := over(Broke, words, first)
		d.help = help
		return d
	}
	hits := func(limit, words string) *did {
		d := where.hits(step, limit, where.within()[limit], words)
		d.last, d.refused = last, refused
		return &d
	}
	if e.Limit == limitComputer && where.Place != InBox && e.Code != 128+int(syscall.SIGKILL) && !killed.MatchString(said) {
		e.Limit = "" // it was some other program of this computer
	}
	fetches := step == stepTools || step == stepSetup
	switch {
	case errors.Is(err, errLimit):
		after, late := inWords(where.limit), tooLong{}
		if errors.As(err, &late); late.fetches {
			after += ", and as long again as it fetched something," // it is not counted, see lasts
		}
		words := fmt.Sprintf("%s was not finished after %s, so the round was ended", step, strings.TrimSuffix(after, ","))
		if step == stepTools || late.still { // it was only fetching
			e.Limit = limitTime
			return unknown(words, helpNetwork)
		}
		return hits(limitTime, words)
	case err != nil && ctx.Err() != nil: // a newer push, or Agenity ends
		return over(Broke, step+" was not run to its end", "")
	case err != nil && step == stepTools && !errors.Is(err, errBoxGone): // nothing of the change has run yet
		fmt.Fprintf(os.Stderr, "delivery: the round of %s at %s: %s: %v\n", job.Branch, short(job.Commit), step, err)
		return unknown(step+" could not be run", helpLog)
	case errors.Is(err, errNoLine):
		return unknown("the line to the cluster "+where.site.Name+" broke in the middle of "+step, where.site.reads().help)
	case errors.Is(err, errNoEnd):
		return unknown("what "+step+" had started could not be ended, so nobody knows what the next step would find", helpNoEnd)
	case err != nil:
		fmt.Fprintf(os.Stderr, "delivery: the round of %s at %s: %s: %v\n", job.Branch, short(job.Commit), step, err)
		return unknown("the box broke in the middle of "+step, cmp.Or(where.site.reads().box, helpBox))
	case e.Limit == limitMemory:
		return hits(limitMemory, fmt.Sprintf("%s needed more than the %s of memory that a box may use", step, places.GB(where.MemoryMiB)))
	case e.Limit == limitComputer:
		if where.Kind != OnComputer && where.Place == InBox {
			return unknown(where.site.reads().computer+" had no memory left in the middle of "+step, helpNode)
		}
		return unknown("the computer on which Agenity runs had no memory left in the middle of "+step, helpMemory)
	case e.Limit == limitUnclear:
		return unknown(fmt.Sprintf("there was no memory left in the middle of %s: the box had used its %s, or the computer had none, and nobody can tell which", step, places.GB(where.MemoryMiB)), helpUnclear)
	case e.Limit == limitDisk && where.wanted > 0: // by the settings it would have had more
		d := over(Waits, fmt.Sprintf("%s needed more than %s of disk, and no more was free on %s", step, places.GB(where.DiskMiB), where.site.reads().computer), "")
		d.small, d.help = true, where.site.reads().disk
		return d
	case e.Limit == limitDisk:
		return hits(limitDisk, fmt.Sprintf("%s wrote more than the %s that a box may write", step, places.GB(where.DiskMiB)))
	case e.Limit == limitFull:
		return unknown("the disk of "+cmp.Or(where.site.reads().computer, "this computer")+" ran full", cmp.Or(where.site.reads().disk, helpDisk))
	case e.Code < 0:
		words := step + " ended the program that runs it, so nobody knows how it went"
		return over(Red, words, words)
	case e.Code == 0:
		return nil
	case fetches && blames(said, refused):
		words := fmt.Sprintf("%s wanted something from %s, and a box does not reach that", step, inOneLine(refused))
		return over(Red, words, words)
	case len(failed) > 0 && (fetches || noNetwork.MatchString(said) || slices.ContainsFunc(failed, func(host string) bool { return strings.Contains(said, host) })):
		return unknown(inOneLine(failed)+" could not be reached", helpNetwork)
	case fetches && noNetwork.MatchString(said):
		return unknown("something could not be fetched: "+first, helpNetwork)
	}
	if words, help := job.browser.lacks(step, said); words != "" {
		return unknown(words, help)
	}
	if words := job.browser.other(said); words != "" {
		return over(Red, words, words)
	}
	d := red(k, step, said, job.notes.first(step))
	d.refused = refused
	return &d
}

// killed is what a shell or a package manager writes when the system has ended a program.
var killed = regexp.MustCompile(`(?i)\bkilled\b|\bSIGKILL\b`)

// refusal is what programs write when a proxy does not let them through.
var refusal = regexp.MustCompile(`(?i)tunnel|\b403\b|forbidden`)

// blames says whether a program ended because of hosts that it did not reach. Some ask for news of
// themselves on the way, go on without, and end for another reason.
func blames(said string, refused []string) bool {
	return len(refused) > 0 && (refusal.MatchString(said) || slices.ContainsFunc(refused, func(host string) bool { return strings.Contains(said, host) }))
}

func inOneLine(names []string) string {
	if n := len(names); n > 1 {
		return strings.Join(names[:n-1], ", ") + " and " + names[n-1]
	}
	return strings.Join(names, "")
}

// red is a step that says no. knows is the first error that stands in a report of it, which is better than the best line of its log.
func red(k kits.Set, step, said, knows string) did {
	first, last := firstError(k, said)
	first = cmp.Or(knows, first, "it ended with a fault and wrote nothing")
	return did{state: Red, step: step, words: step + " is red: " + first, first: first, last: last}
}

// noNetwork is what programs write when they do not get to a server, or it is overloaded. Then the
// change is not to blame.
var noNetwork = regexp.MustCompile(`(?i)could ?n[o']t resolve|temporary failure in name resolution|no such host|ENOTFOUND|EAI_AGAIN|ETIMEDOUT|ECONNRESET|` +
	`network is unreachable|TLS handshake timeout|i/o timeout|dns error|error sending request|failed to connect|connection (?:refused|timed out|reset)|` +
	`\b(?:429|500|502|503|504)\b.{0,3}(?:Too Many Requests|Internal Server Error|Bad Gateway|Service Unavailable|Gateway Time-?out)`)

// ─── a step beside Agenity ───────────────────────────────────────

// beside is the box of a round that has no container.
type beside struct {
	r       *Rounds
	w       workplace
	kits    kits.Set
	program string // that runs the commands
	log     io.Writer
	locked  bool
	browser
}

func (s beside) run(ctx context.Context, step string, args ...string) (ending, string, error) {
	said := &ends{to: s.log}
	its := s.kits.Starts.Env(kits.Folders{Tree: s.w.tree, Home: s.w.home, Cache: s.w.cache, Tools: s.w.tools, Locked: s.locked})
	spec := Spec{Run: append([]string{s.program}, args...), Dir: s.w.tree, Must: s.r.Agents.Contained(), Ports: s.r.Ports(),
		Env:   boxEnv(s.w.home, s.w.tmp, s.w.cache, slices.Concat(s.kits.Keeps(s.w.cache), proxies(os.Environ()), its)...),
		Write: []string{s.w.tree, s.w.home, s.w.tmp, s.w.cache}, Read: []string{s.w.mirror, s.program}}
	if step == stepTools { // only there: the checks do not change the tools for the next round
		spec.Write = append(spec.Write, s.w.tools)
	} else {
		spec.Read = append(spec.Read, s.w.tools)
	}
	s.browser.goesInto(&spec, step)
	e, err := runBox(ctx, s.r.Self, spec, said)
	return e, said.String(), err
}

func (s beside) breaks(_ context.Context, sources []string) (int, error) {
	return breakAll(s.w.tree, sources)
}
func (s beside) lays(_ context.Context, files []laid) error { return layAll(s.w.tree, files) }
func (s beside) net() (refused, failed []string)            { return nil, nil } // nobody looks there
func (s beside) close()                                     {}

// ends keeps the beginning and the end of what a program writes, and hands it on. A program that
// does not stop writing fills no disk.
type ends struct {
	to    io.Writer
	begin []byte
	end   []byte
	gone  int
}

const (
	mostBegin = 1 << 20
	mostEnd   = 64 << 10
)

func (e *ends) Write(b []byte) (int, error) {
	all := len(b)
	if n := min(len(b), mostBegin-len(e.begin)); n > 0 {
		e.begin = append(e.begin, b[:n]...)
		_, _ = e.to.Write(b[:n])
		b = b[n:]
	}
	e.end = append(e.end, b...)
	if over := len(e.end) - mostEnd; over > mostEnd {
		e.end, e.gone = append([]byte(nil), e.end[over:]...), e.gone+over
	}
	return all, nil
}

// String also writes the end into the log. It is called once, when the program has ended.
func (e *ends) String() string {
	if e.gone > 0 {
		e.end = append(fmt.Appendf(nil, "\n[%d bytes are left out here]\n", e.gone), e.end...)
	}
	_, _ = e.to.Write(e.end)
	return string(e.begin) + string(e.end)
}

// ─── does the check notice anything? ─────────────────────────────

const (
	hollow    = "The check says yes also when all source files are broken, so it checks nothing."
	takesAway = "The check takes its source files away, or keeps them from being changed, so nobody can see whether it checks anything."
)

// noRoom is what the system says when the disk has no room or a fault. Then the check is not to blame.
var noRoom = regexp.MustCompile(`(?i)no space left|quota exceeded|input/output error`)

const nonsense = ")))( broken by Agenity on purpose: the check has to say no now\n"

// nonsenseIn is for files in which a line of nonsense would be text.
var nonsenseIn = map[string]string{
	".astro": "---\n" + nonsense + "---\n", ".vue": "<script>\n" + nonsense + "</script>\n", ".svelte": "<script>\n" + nonsense + "</script>\n", ".php": "<?php\n" + nonsense,
}

// languages are those of which one line of nonsense is no program. A shell script is left out: it
// is often the check itself.
var languages = strings.Fields(".ts .tsx .mts .cts .js .jsx .mjs .cjs .astro .svelte .vue .go .py .rs .java .kt .kts .swift .c .h .cc .cpp .hpp .cs .rb .php .ex .exs .scala .dart .lua .zig .hs .ml")

var notOurs = regexp.MustCompile(`(^|/)(node_modules|vendor|third_party|dist)/|\.config\.\w+$|\.d\.ts$`)

// ─── how much is laid out ────────────────────────────────────────

// freeHere is how many bytes the disk under a folder has free, false where nobody says it. Tests change it.
var freeHere = func(folder string) (int64, bool) {
	free, err := freeOn(folder)
	return free, err == nil
}

// fitsHere says why the files of a commit are not laid out here, nil when they are: they may take as much
// as a box may write, and what the disk has free.
func (r *Rounds) fitsHere(ctx context.Context, mirror, commit string, where Where) *did {
	r.mu.Lock()
	most := cmp.Or(where.DiskMiB, r.kept.Settings.DiskMiB, usualDisk)
	r.mu.Unlock()
	mib, err := r.weighs(ctx, mirror, commit, most)
	if err != nil {
		fmt.Fprintf(os.Stderr, "delivery: nobody knows how large the files of %s are: %v\n", short(commit), err)
		return &did{state: Broke, step: stepMerge, words: "The files of the commit could not be read.", help: helpLog}
	}
	if mib > most {
		d := where.hits(stepMerge, limitDisk, most, "the files of this commit take more than the "+places.GB(most)+" that a check may write")
		return &d
	}
	if free, known := freeHere(mirror); known && int(free>>20) < mib+diskLeft {
		return &did{state: Waits, step: stepMerge, help: helpDisk, words: fmt.Sprintf("The disk of this computer has %s free, and the files of this commit take %s. %s more stay free for all else.",
			places.GB(int(free>>20)), places.GB(mib), places.GB(diskLeft))}
	}
	return nil
}

// weighs is how many MB the files of a commit take on a disk. It stops counting above most.
func (r *Rounds) weighs(ctx context.Context, mirror, commit string, most int) (mib int, err error) {
	ctx, cancel := context.WithTimeout(ctx, gitTakes)
	defer cancel()
	to := &sizes{most: int64(most) << 20}
	err = r.gitTo(ctx, mirror, to, "ls-tree", "-r", "-l", "-z", commit)
	if to.bytes > to.most {
		return most + 1, nil
	}
	return int((to.bytes + 1<<20 - 1) >> 20), err
}

// sizes adds up what `git ls-tree -l -z` writes: "mode type object size<tab>name", with a zero behind each.
type sizes struct {
	bytes, most int64
	line        []byte // up to its tab: a name can be long
	named       bool
}

func (s *sizes) Write(b []byte) (int, error) {
	for _, c := range b {
		switch {
		case c == 0:
			fields := strings.Fields(string(s.line))
			if size, err := strconv.ParseInt(fields[max(len(fields)-1, 0)], 10, 64); err == nil {
				const block = 4 << 10
				s.bytes += (size/block + 1) * block
			}
			s.line, s.named = s.line[:0], false
		case c == '\t':
			s.named = true
		case !s.named:
			s.line = append(s.line, c)
		}
	}
	if s.bytes > s.most {
		return 0, errTooMuch
	}
	return len(b), nil
}

// noFile is a file of a commit that cannot be laid out, and why.
type noFile struct{ said string }

func (n noFile) Error() string { return n.said }

// What git says of a file whose name is too long for a disk, and of one that it lays out nowhere.
var (
	longName = regexp.MustCompile(`(?m)(?:'([^'\n]*)'|file (.*)): File name too long`)
	noPath   = regexp.MustCompile(`invalid path '([^'\n]*)'`)
)

// layout is err of a git that has laid files out, and a noFile where the commit itself is to blame.
func layout(err error) error {
	if err == nil {
		return nil
	}
	short := func(name string) string {
		if all := []rune(name); len(all) > 60 {
			name = string(all[:60]) + "…"
		}
		return seen(name)
	}
	if m := longName.FindStringSubmatch(err.Error()); m != nil {
		return noFile{"the name of a file is longer than a disk takes: " + short(m[1]+m[2])}
	}
	if m := noPath.FindStringSubmatch(err.Error()); m != nil {
		return noFile{"git lays out no file with this name: " + short(m[1])}
	}
	return err
}

// breakAll writes nonsense into source files. The code of the round has run in this folder, so
// what lies there now can be a link to somewhere else: each file is made anew, and never outside. It
// can have shut its folders too. They belong to the same user, so they are opened again.
func breakAll(tree string, sources []string) (broken int, err error) {
	root, err := rootOf(tree)
	if err != nil {
		return 0, err
	}
	defer root.Close()
	for _, name := range sources {
		is, err := breakOne(root, name)
		if errors.Is(err, fs.ErrPermission) {
			opens(root, path.Dir(name))
			is, err = breakOne(root, name)
		}
		if err != nil {
			return broken, err
		}
		if is {
			broken++
		}
	}
	return broken, nil
}

// rootOf opens the folder of the files after code of the round has run in it.
func rootOf(tree string) (*os.Root, error) {
	if is, err := os.Lstat(tree); err != nil || !is.IsDir() {
		return nil, errors.Join(err, errors.New("the folder of the files is gone"))
	}
	if err := os.Chmod(tree, 0o700); err != nil {
		return nil, err
	}
	return os.OpenRoot(tree)
}

// opens gives each folder on the way back its rights, the outer ones first.
func opens(root *os.Root, folder string) {
	if folder != "." {
		opens(root, path.Dir(folder))
	}
	_ = root.Chmod(folder, 0o700)
}

// breakOne is false for what is no file any more.
func breakOne(root *os.Root, name string) (bool, error) {
	if is, err := root.Lstat(name); errors.Is(err, fs.ErrPermission) {
		return false, err
	} else if err != nil || !is.Mode().IsRegular() {
		return false, nil
	}
	if err := root.Remove(name); err != nil {
		return false, err
	}
	f, err := root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return false, err
	}
	_, err = f.WriteString(cmp.Or(nonsenseIn[path.Ext(name)], nonsense))
	return true, errors.Join(err, f.Close())
}

// laid is a file as it is laid into the tree of a round.
type laid struct {
	Name string `json:"name"`
	Mode string `json:"mode,omitempty"` // as git has it, "" for one that goes away
	Text []byte `json:"text,omitempty"`
}

// layAll lays files into the tree, with the same care as breakAll. What goes away goes first: a file can
// lie where a folder was.
func layAll(tree string, files []laid) error {
	root, err := rootOf(tree)
	if err != nil {
		return err
	}
	defer root.Close()
	for _, gone := range []bool{true, false} {
		for _, f := range files {
			if (f.Mode == "") != gone {
				continue
			}
			err := layOne(root, f)
			if errors.Is(err, fs.ErrPermission) {
				opens(root, path.Dir(f.Name))
				err = layOne(root, f)
			}
			if err != nil {
				return err
			}
		}
	}
	return nil
}

func layOne(root *os.Root, f laid) error {
	if _, err := root.Lstat(f.Name); err == nil {
		if err := root.RemoveAll(f.Name); err != nil {
			return err
		}
	} else if errors.Is(err, fs.ErrPermission) {
		return err
	}
	if f.Mode == "" {
		return nil
	}
	if err := root.MkdirAll(path.Dir(f.Name), 0o755); err != nil {
		return err
	}
	if f.Mode == aLink {
		return root.Symlink(string(f.Text), f.Name)
	}
	rights := fs.FileMode(0o644)
	if f.Mode == aProgram {
		rights = 0o755
	}
	to, err := root.OpenFile(f.Name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, rights)
	if err != nil {
		return err
	}
	_, err = to.Write(f.Text)
	return errors.Join(err, to.Close())
}

// ─── git ─────────────────────────────────────────────────────────

// git runs it in a repository of Agenity's own. No setting and no program of the person or of the
// repository is in force. It never runs in the tree after code of the round has run there.
func (r *Rounds) git(ctx context.Context, dir string, args ...string) (string, error) {
	var out bytes.Buffer
	err := r.gitTo(ctx, dir, &out, args...)
	return out.String(), err
}

func (r *Rounds) gitTo(ctx context.Context, dir string, out io.Writer, args ...string) error {
	return r.gitFrom(ctx, dir, nil, out, args...)
}

// gitFrom is gitTo for a git that reads something.
func (r *Rounds) gitFrom(ctx context.Context, dir string, in io.Reader, out io.Writer, args ...string) error {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir, "-c", "core.hooksPath=/dev/null", "-c", "gc.auto=0", "-c", "maintenance.auto=false",
		"-c", "advice.detachedHead=false", "-c", "core.fsmonitor=false", "-c", "safe.directory=*", "-c", "init.defaultBranch=main", "-c", "commit.gpgsign=false"}, args...)...)
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + r.Dir, "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1", "GIT_TERMINAL_PROMPT=0", "LC_ALL=C",
		"GIT_AUTHOR_NAME=Agenity", "GIT_AUTHOR_EMAIL=agenity@localhost", "GIT_COMMITTER_NAME=Agenity", "GIT_COMMITTER_EMAIL=agenity@localhost"}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel, cmd.WaitDelay = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }, 5*time.Second
	var said bytes.Buffer
	cmd.Stdin, cmd.Stdout, cmd.Stderr = in, out, &said
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("git %s: %w: %s", args[0], err, strings.TrimSpace(said.String()))
	}
	return nil
}

const gitTakes = 3 * time.Minute

func (r *Rounds) fetch(ctx context.Context, mirror string, job *Round, main string) error {
	r.fetches.Lock()
	defer r.fetches.Unlock()
	unlock(mirror)
	if _, err := os.Stat(filepath.Join(mirror, "HEAD")); err != nil {
		sweep(mirror)
		if err := os.MkdirAll(mirror, 0o700); err != nil {
			return err
		}
		if _, err := r.git(ctx, mirror, "init", "-q", "--bare"); err != nil {
			return err
		}
	}
	branches := []string{job.Branch}
	if main != job.Branch {
		branches = append(branches, main)
	}
	if err := r.Git.Fetch(ctx, job.Repo, mirror, branches...); err != nil {
		return err
	}
	_, err := r.git(ctx, mirror, "symbolic-ref", "HEAD", "refs/heads/"+main)
	return err
}

// unlock takes away what a git has left in the mirror that was ended in the middle of its work: by a newer
// push, with its Agenity, or with the whole computer. Its lock would let no other git write there ever
// again, so no commit of the project could be checked any more; and nobody else removes its half of a
// pack. Whoever calls it holds fetches, so no git writes there now.
func unlock(mirror string) {
	left, _ := filepath.Glob(filepath.Join(mirror, "*.lock"))
	packs, _ := filepath.Glob(filepath.Join(mirror, "objects", "pack", "tmp_*"))
	left = append(left, packs...)
	_ = filepath.WalkDir(filepath.Join(mirror, "refs"), func(at string, e fs.DirEntry, err error) error {
		if err == nil && !e.IsDir() && strings.HasSuffix(at, ".lock") { // no branch may be called that
			left = append(left, at)
		}
		return nil
	})
	for _, one := range left {
		if err := os.Remove(one); err != nil {
			fmt.Fprintf(os.Stderr, "delivery: what an ended git has left stays there: %v\n", err)
		}
	}
}

// merge lays out the files of the commit, merged with the main branch, and notes in job with which
// commit of it. fits names what does not fit, "" when all does.
func (r *Rounds) merge(ctx context.Context, w workplace, job *Round, main string) (fits string, err error) {
	ctx, cancel := context.WithTimeout(ctx, gitTakes)
	defer cancel()
	if _, err := r.git(ctx, w.mirror, "clone", "-q", "--shared", "--no-checkout", "--no-tags", w.mirror, w.tree); err != nil {
		return "", err
	}
	from := "refs/remotes/origin/" + main
	if main == job.Branch {
		from = job.Commit
	}
	if _, err := r.git(ctx, w.tree, "checkout", "-q", "--detach", from); main == job.Branch {
		return "", layout(err)
	} else if err != nil {
		return "", err
	}
	onto, err := r.git(ctx, w.tree, "rev-parse", "HEAD") // before the merge, and not what the server has by then
	if err != nil {
		return "", err
	}
	job.Onto = strings.TrimSpace(onto)
	_, merged := r.git(ctx, w.tree, "merge", "-q", "--no-edit", job.Commit)
	if merged == nil {
		return "", nil
	}
	both, err := r.git(ctx, w.tree, "diff", "--name-only", "--diff-filter=U", "-z")
	if ctx.Err() != nil || err != nil {
		return "", errors.Join(merged, err)
	}
	names := strings.Split(strings.TrimRight(both, "\x00"), "\x00")
	if names[0] == "" {
		if strings.Contains(merged.Error(), "unrelated histories") {
			return "the branch has no commit in common with " + main, nil
		}
		return "", layout(merged)
	}
	more := ""
	if len(names) > 5 {
		names, more = names[:5], fmt.Sprintf(" and %d more", len(names)-5)
	}
	return seen("both sides changed " + strings.Join(names, ", ") + more), nil
}

// lies reads what the round needs to know of the files, before code of the change runs.
func (r *Rounds) lies(ctx context.Context, k kits.Set, tree string) (commands string, sources []string) {
	root, err := os.OpenRoot(tree)
	if err != nil {
		return "", nil
	}
	defer root.Close()
	p := place{root}
	if k.Starts != nil {
		commands = p.Read(k.Starts.File)
	}
	calls := commands
	for _, its := range k.Runners() {
		for _, name := range its.Files {
			calls += "\n" + p.Read(name)
		}
	}
	names, err := r.git(ctx, tree, "ls-files", "-z")
	if err != nil {
		return commands, nil
	}
	for name := range strings.SplitSeq(names, "\x00") {
		// A file that the commands call by its name is the check itself. If it were broken, the
		// check would say no for that reason alone.
		if (slices.Contains(languages, path.Ext(name)) || k.Counts(path.Ext(name))) && !notOurs.MatchString(name) && !strings.Contains(calls, name) {
			sources = append(sources, name)
		}
	}
	return commands, sources
}

// locks says whether the lock file of the tools is in the commit.
func (r *Rounds) locks(ctx context.Context, k kits.Set, tree string) bool {
	return k.Starts != nil && k.Starts.Lock != "" && r.has(ctx, tree, k.Starts.Lock)
}

func (r *Rounds) has(ctx context.Context, tree, name string) bool {
	out, err := r.git(ctx, tree, "ls-files", "--", name)
	return err == nil && strings.TrimSpace(out) != ""
}

var (
	inMessage = regexp.MustCompile(`(?m)(?:^|[\s(\[,:])#(\d{1,7})\b`)
	inBranch  = regexp.MustCompile(`(?:^|[/_-])(\d{1,7})(?:$|[/_-])`)
	ofPull    = regexp.MustCompile(`(?m)^Merge pull request #.*$`)
)

// ticketsOf are the tickets that a push is about, the one of the newest commit first: those that
// its commits name, else the one that the name of the branch or its agent has.
func (r *Rounds) ticketsOf(ctx context.Context, mirror string, job *Round, main string) (all []int) {
	log := []string{"log", "--format=%B%x00", "-n", "50", job.Commit}
	switch {
	case main != job.Branch:
		log = append(log, "^refs/heads/"+main)
	case job.From != "":
		log = append(log, "^"+job.From)
	default:
		log[3] = "1"
	}
	said, err := r.git(ctx, mirror, log...)
	if err != nil && job.From != "" { // the commit before is gone: somebody wrote the branch anew
		said, _ = r.git(ctx, mirror, "log", "--format=%B%x00", "-n", "1", job.Commit)
	}
	add := func(text string) {
		if n, _ := strconv.Atoi(text); n > 0 && !slices.Contains(all, n) && len(all) < 20 {
			all = append(all, n)
		}
	}
	for _, m := range inMessage.FindAllStringSubmatch(ofPull.ReplaceAllString(said, ""), -1) {
		add(m[1])
	}
	if len(all) > 0 || main == job.Branch {
		return all
	}
	its := r.Agents.Tickets(job.Agent, job.Repo)
	named := inBranch.FindStringSubmatch(job.Branch)
	switch {
	case len(its) == 1:
		return its
	case named != nil:
		add(named[1])
	}
	return all
}

// sweep removes folders of a round. Its code can have taken the rights away that this needs.
func sweep(dirs ...string) {
	for _, dir := range dirs {
		if os.RemoveAll(dir) == nil {
			continue
		}
		_ = filepath.WalkDir(dir, func(at string, e fs.DirEntry, _ error) error {
			if e != nil && e.IsDir() { // no link: it would change what lies elsewhere
				_ = os.Chmod(at, 0o700)
			}
			return nil
		})
		if err := os.RemoveAll(dir); err != nil {
			fmt.Fprintf(os.Stderr, "delivery: %v\n", err)
		}
	}
}

// mostFetches is how many times as long as its limit a step may take when it fetches all the time.
const mostFetches = 6

// tooLong is errLimit from lasts.
type tooLong struct {
	fetches bool // some of the time did not count
	still   bool // it fetched all the time, until nobody waited any longer
}

func (tooLong) Error() string        { return errLimit.Error() }
func (tooLong) Is(target error) bool { return target == errLimit }

// lasts ends after so long with errLimit. Time in which something comes over the network does not
// count: a slow one is nobody's fault, and each box begins with nothing. A trickle is no fetching, and
// what fetches for ever ends too.
func lasts(ctx context.Context, limit time.Duration, fetched func() int64) (context.Context, context.CancelFunc) {
	own, stop := context.WithCancelCause(ctx)
	go func() {
		tick := min(limit/20, 5*time.Second)
		began, left, was, how := time.Now(), limit, fetched(), tooLong{}
		for left > 0 && !how.still {
			last := time.Now()
			select {
			case <-own.Done():
				return
			case <-time.After(min(tick, left)):
			}
			now := fetched()
			if float64(now-was) > 1024*time.Since(last).Seconds() {
				how.fetches, how.still = true, time.Since(began) > mostFetches*limit
			} else {
				left -= time.Since(last)
			}
			was = now
		}
		stop(how)
	}()
	return own, func() { stop(nil) }
}

func inWords(d time.Duration) string {
	if d < 2*time.Minute {
		return fmt.Sprintf("%d seconds", int(d.Round(time.Second).Seconds()))
	}
	return fmt.Sprintf("%d minutes", int(d.Round(time.Minute).Minutes()))
}
