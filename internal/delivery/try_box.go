package delivery

import (
	"cmp"
	"context"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/agenity-org/agenity/internal/kits"
	"github.com/agenity-org/agenity/internal/places"
)

// What happens in the box of a try. What a round has done there before its checks begin happens here too, but for the files: they come as two
// packs of git, one out of the commits that Agenity has and one that the agent has handed in. Nobody outside the box reads the second one.

// The steps of a try. The tools and the packages of the project come before its command, as in a round.
const (
	stepFiles   = "files"
	stepCommand = "command"
)

// warm is a box that has worked for an agent and waits for its next try. What a compiler has made is still there, and so is what git
// leaves out. No other agent ever gets it, and nothing of it goes into the stock.
type warm struct {
	c                *container
	agent, who, repo string
	like             string // the settings with which it was started
	until, since     time.Time
	uses             int
	has, cut         []string // commits of the project that are in it, and those of them whose parents are not
	ready            string   // of what its tools and packages are, see laidOut
}

//go:embed try_lay.sh
var layScript string

// toolsAndPackages is the pattern of the files that name them, for grep: it ends the line of a file in the list of a commit.
func toolsAndPackages(k kits.Set) string {
	names := []string{}
	if k.Starts != nil {
		names = append(names, k.Starts.File, k.Starts.Lock)
	}
	for _, one := range k.Kits {
		names = slices.Concat(names, one.Packages, one.Locks)
	}
	slices.Sort(names)
	all := []string{`[^/]*\.lock`}
	for _, name := range slices.Compact(names) {
		if name != "" {
			all = append(all, regexp.QuoteMeta(name))
		}
	}
	return "[/\t](" + strings.Join(all, "|") + ")$"
}

// laidOut is what the box says of the files that lie in it now.
type laidOut struct {
	locks  string // changes when a file changes that names tools or packages
	locked bool
	line   string // the file with the commands, "" for none
}

// tries1 runs a try to its end. The box that comes back can wait for the next one.
func (r *Rounds) tries1(ctx context.Context, job *Try, main string, where Where, box *warm, out *output, at func(step string)) (did outcome, back *warm) {
	at(stepFiles)
	defer func() { at("") }()
	for {
		fresh := box == nil
		began := time.Now()
		if fresh {
			var err error
			if box, err = r.triesBox(ctx, job, where, out); err != nil {
				if wait := (waitsFor{}); errors.As(err, &wait) {
					return outcome{state: Waits, step: stepFiles, words: wait.words, help: wait.help}, nil
				}
				words, help := strings.TrimSuffix(err.Error(), "."), helpTryAgain
				if errors.Is(err, errNoStart) {
					help = where.site.reads().start
				}
				return outcome{state: NotRun, step: stepFiles, words: words, help: help}, nil
			}
			began = box.since
		}
		did, stays := r.inside(ctx, job, main, where, box, out, at)
		did.worked = time.Since(began)
		if stays {
			box.uses++
			return did, box
		}
		box.c.close()
		if box = nil; fresh || ctx.Err() != nil || did.state != NotRun && did.limit != limitDisk {
			return did, nil
		}
		// What the tries before have left can have been in the way, and that is nobody's fault.
		out.note("[this box had worked for you before, and that was in the way: it begins again in a new one]")
		at(stepFiles)
	}
}

// triesBox starts a box for a try, with the tools and packages that the main branch needs.
func (r *Rounds) triesBox(ctx context.Context, job *Try, where Where, out *output) (*warm, error) {
	r.mu.Lock()
	like := r.likeLocked(job.Repo, where)
	r.mu.Unlock()
	opens, end := ctx, context.CancelFunc(func() {})
	if where.site.Door == "" { // a cluster may let a box wait, and says what for
		opens, end = context.WithTimeoutCause(ctx, where.limit, errLimit)
	}
	defer end()
	c, err := r.getsBox(opens, job.ID, job.Repo, where, r.kits(job.Repo), out, func(what waitsFor) { r.trySays(job.ID, what) })
	if err != nil {
		return nil, err
	}
	box := &warm{c: c, agent: job.Agent, who: job.Who, repo: job.Repo, like: like, since: time.Now()}
	box.until = box.since.Add((2*mostFetches + 1) * time.Duration(where.Minutes+1) * time.Minute / 2) // its place ends it after twice as long, see open
	fills, end := context.WithTimeoutCause(ctx, where.limit, errLimit)
	defer end()
	if err = c.settles(fills); err == nil {
		c.processor, err = c.asks(fills, nil, boxKind)
	}
	if err == nil {
		stock := r.stockOf(job.Repo, c.processor)
		if _, no := os.Stat(stock); no != nil { // the next ones do not begin with nothing
			r.mu.Lock()
			if r.projectLocked(job.Repo).Main != "" {
				r.due[job.Repo] = c.processor
			}
			r.mu.Unlock()
		}
		err = c.stocks(fills, stock)
	}
	if err != nil {
		c.close()
		return nil, err
	}
	return box, nil
}

// trySays notes what the box of a try waits for, nothing when the wait is over.
func (r *Rounds) trySays(id string, what waitsFor) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if what.words != "" {
		r.tries.why[id] = what
	} else if r.tries.why[id].words != "" {
		delete(r.tries.why, id)
		if at := slices.IndexFunc(r.kept.Tries, func(one *Try) bool { return one.ID == id }); at >= 0 {
			now := time.Now()
			r.kept.Tries[at].Began = &now
		}
	}
}

// inside does all that happens in a box that is there. stays says that the box can wait for the next try.
func (r *Rounds) inside(ctx context.Context, job *Try, main string, where Where, box *warm, out *output, at func(step string)) (did outcome, stays bool) {
	c := box.c
	c.log, c.where.DiskMiB, c.where.wanted = out, where.DiskMiB, 0
	fault := func(step string, e ending, said string, err error) outcome {
		return r.triedAt(ctx, c, step, e, said, err)
	}
	if box.uses > 0 { // it has promised its disk to others while it waited
		free, err := c.free(ctx)
		if err == nil {
			err = c.reserves(free)
		}
		if err != nil {
			return fault(stepFiles, ending{}, "", err), false
		}
		out.note("[the box of your last try goes on, with what git leaves out. Setup runs again when a file changes that names tools or packages; fresh gives you a new box]")
	}
	_, _ = fmt.Fprintf(out, "[%s, on the files as they lay in your folder at %s]\n", c.where.sizeOfTry(), job.Asked.Format("15:04:05"))
	files, end := context.WithTimeoutCause(ctx, where.limit, errLimit)
	defer end()
	began := time.Now()
	about, err := r.lays(files, job, main, box)
	if err != nil {
		return fault(stepFiles, ending{}, "", err), false
	}
	_, _ = fmt.Fprintf(out, "[the files were laid out in %s]\n", briefly(time.Since(began)))

	if ready := cmp.Or(about.locks, "none"); about.line != "" && ready != box.ready {
		c.locked, box.ready = about.locked, ""
		prepares, end := lasts(ctx, where.limit, c.gate.came.Load)
		defer end()
		for _, step := range []string{stepTools, stepSetup} {
			args := c.kits.Starts.Install
			if step == stepSetup {
				if args = c.kits.Starts.Run(step); !c.kits.Has(about.line, step) {
					continue
				}
			}
			at(step)
			began := time.Now()
			_, _ = fmt.Fprintf(out, "== %s ==\n", step)
			e, said, err := c.run(prepares, step, args...)
			_, _ = fmt.Fprintf(out, "\n[%s took %s]\n", step, briefly(time.Since(began)))
			if err != nil || e.Limit != "" || e.Code != 0 && e.Code != None {
				return r.triedAt(ctx, c, step, e, said, err), false
			}
		}
		// What setup makes and git does not leave out goes away with the next files. Then setup runs again for them, and nobody takes it for
		// something that the command has made.
		if made, _, notSeen := c.changed(prepares, true); len(made) == 0 && !notSeen {
			box.ready = ready
		}
	}

	at(stepCommand)
	_, _ = fmt.Fprintf(out, "== %s ==\n", seen(cutAt(job.Command, 300)))
	out.begins()
	whole, end := lasts(ctx, where.limit, c.gate.came.Load)
	defer end()
	dir := "{box}/tree"
	if job.Folder != "" {
		dir += "/" + job.Folder
	}
	// Its text lies in a file: so nothing in it means anything to anybody else, and it can be long.
	run := []string{"/bin/sh", "-c", `command -v bash >/dev/null && exec bash -c "$(cat "$1")" bash; exec sh -c "$(cat "$1")" sh`, "sh", "{box}/in/command"}
	if about.line != "" {
		run = append([]string{c.kits.Starts.Stands()}, c.kits.Starts.Exec(".", run...)...)
	}
	spec := c.round(run, dir, false)
	spec.Read = append(spec.Read, "{box}/in")
	began = time.Now()
	e, clean, err := c.until(whole, spec, out)
	out.ends()
	_, _ = fmt.Fprintf(out, "\n[the command took %s]\n", briefly(time.Since(began)))
	did = r.triedAt(ctx, c, stepCommand, e, out.last(), err)
	did.first, did.last = firstError(c.kits, out.last())
	if did.state == Ended {
		if did.last = lastLines(out.last()); e.Code == 0 {
			did.first = ""
		}
		looks, end := context.WithTimeoutCause(ctx, time.Minute, errLimit)
		defer end()
		did.changed, did.file, did.notSeen = c.changed(looks, false)
	}
	// Nobody knows what a box is like that broke or ran full.
	return did, clean && e.Limit == "" && (err != nil || e.Code >= 0)
}

// until runs a step until it ends or ctx does. clean says that nothing of it runs any more, so that the next step has the box for itself.
func (c *container) until(ctx context.Context, spec Spec, out io.Writer) (e ending, clean bool, err error) {
	own, cancel := context.WithCancel(context.WithoutCancel(ctx))
	defer cancel()
	defer context.AfterFunc(ctx, func() {
		if why := context.Cause(ctx); !errors.Is(why, errLimit) && !errors.Is(why, errStopped) { // nobody comes after it
			cancel()
		}
		time.AfterFunc(boxEnds, cancel)
	})()
	e, err = c.endsIn(own, ctx.Done(), spec, out)
	if clean = err == nil; ctx.Err() != nil {
		err = context.Cause(ctx)
	}
	return e, clean, err
}

// lastLines are the last lines that a command has written, short enough for a message.
func lastLines(text string) (last []string) {
	for line := range strings.Lines(text) {
		if line = seen(strings.TrimRight(line, " \r\n")); line != "" {
			last = append(last, line)
		}
	}
	return slices.Clone(last[max(0, len(last)-mostLast):])
}

// lays brings the files of a try into its box. What is there already is not sent, and not laid out, again.
func (r *Rounds) lays(ctx context.Context, job *Try, main string, box *warm) (about laidOut, err error) {
	c, mirror := box.c, r.mirrorOf(job.Repo)
	onto, cut, base, err := r.below(ctx, job, main)
	if err != nil {
		return about, err
	}
	sends := slices.DeleteFunc(slices.Clone(onto), func(one string) bool { return slices.Contains(box.has, one) })
	cuts := slices.Compact(slices.Sorted(slices.Values(slices.Concat(box.cut, cut))))
	pack, err := os.Open(r.tryFile(&Try{ID: job.ID, Repo: job.Repo}, "pack"))
	if err != nil {
		return about, err
	}
	defer pack.Close()
	// All at once: to a cluster somewhere else each one takes the time of the way there.
	files := map[string]io.Reader{"files.pack": pack, "command": strings.NewReader(job.Command),
		"shallow": strings.NewReader(strings.Join(append(slices.Clone(cuts), append(job.Roots, "")...), "\n")), "history.pack": strings.NewReader("")}
	packs := make(chan error, 1)
	packs <- nil
	if len(sends) > 0 {
		var wants strings.Builder
		for _, one := range cuts {
			wants.WriteString("--shallow " + one + "\n")
		}
		wants.WriteString(strings.Join(sends, "\n") + "\n")
		for _, one := range box.has {
			wants.WriteString("^" + one + "\n")
		}
		from, to := io.Pipe()
		defer from.CloseWithError(errBoxGone)
		<-packs
		go func() {
			err := r.gitFrom(ctx, mirror, strings.NewReader(wants.String()), &upTo{to: to, left: int64(c.where.DiskMiB) << 20}, "pack-objects", "--revs", "--stdout", "-q", "--thin", "--delta-base-offset")
			_ = to.CloseWithError(err)
			packs <- err
		}()
		files["history.pack"] = from
	}
	went := make(chan error, len(files))
	for name, in := range files {
		go func() {
			_, err := c.asks(ctx, in, boxKeeps, name)
			if from, is := in.(*io.PipeReader); is {
				_ = from.CloseWithError(errBoxGone) // nobody reads any more
			}
			went <- err
		}()
	}
	for range files {
		err = cmp.Or(err, <-went)
	}
	if no := <-packs; no != nil && !errors.Is(no, errBoxGone) {
		err = fmt.Errorf("the commits of the project could not be packed: %w", no)
	}
	if err != nil {
		return about, err
	}
	lock := ""
	if c.kits.Starts != nil {
		lock = c.kits.Starts.Lock
	}
	spec := c.spec([]string{"/bin/sh", "-c", layScript, "sh", "{box}", job.Commit, base, main, toolsAndPackages(c.kits), lock, c.kits.CommandsFile()}, "{box}/tree", "{box}/tmp", "{box}/home")
	spec.Read, spec.Env = []string{"{box}/in"}, append(spec.Env, "HOME={box}/home", "TMPDIR={box}/tmp", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_TERMINAL_PROMPT=0", "LC_ALL=C")
	out := &ends{to: io.Discard}
	e, err := c.does(ctx, spec, out)
	if err == nil {
		err = e.failed("git", out.String())
	}
	if err == nil && e.Code != 0 {
		err = fmt.Errorf("git could not lay the files out: %s", cutAt(seen(strings.TrimSpace(out.String())), mostOfAnError))
	}
	if err != nil {
		return about, err
	}
	box.has, box.cut = slices.Concat(box.has, sends), cuts
	said := out.String()
	about.locks, said, _ = strings.Cut(said, "\n")
	first, said, _ := strings.Cut(said, "\n")
	about.locked, about.line = first == "locked", said
	return about, nil
}

// below is what lies below the files of a try: the commits onto which they were handed in, how far back their history goes along, and the
// commit at which they left the main branch. All that is behind that one stays here: a box asks what is new against it, and nobody carries
// the ten years before.
func (r *Rounds) below(ctx context.Context, job *Try, main string) (onto, cut []string, base string, err error) {
	mirror, of := r.mirrorOf(job.Repo), "refs/heads/"+main
	hasMain := main != "" && r.is(ctx, mirror, of)
	for _, one := range job.Onto {
		if !r.is(ctx, mirror, one) {
			return nil, nil, "", fmt.Errorf("commit %s is not there any more, on which your work lies. Try it once more", short(one))
		}
		if onto = append(onto, one); !hasMain {
			cut = append(cut, one)
			continue
		}
		out, err := r.git(ctx, mirror, "rev-list", "--boundary", one, "^"+of)
		if err != nil {
			return nil, nil, "", err
		}
		inner := false
		for _, line := range strings.Fields(out) {
			if edge, is := strings.CutPrefix(line, "-"); is {
				cut = append(cut, edge)
			} else {
				inner = true
			}
		}
		if !inner { // it is one of the main branch itself
			cut = append(cut, one)
		}
	}
	if hasMain && len(onto) > 0 {
		out, _ := r.git(ctx, mirror, "merge-base", of, onto[0]) // none where the two have nothing in common
		base = strings.TrimSpace(out)
	}
	return onto, cut, base, nil
}

// whatChanged is what a command has left: the names of the files, a zero, and the difference.
const whatChanged = `cd "$1/tree" || exit 1
git() { command git -c core.hooksPath=/dev/null -c core.fsmonitor=false -c core.quotePath=false "$@"; }
find .git -name '*.lock' -type f -delete
git add -A -N . || exit 1
git diff --name-only -z --no-ext-diff --no-textconv | head -c 20000
printf '\0'
git diff --binary --no-ext-diff --no-textconv | head -c "$2"
[ "$3" != settle ] || git add -A .`

const (
	mostPatch   = 1 << 20
	mostChanged = 50
)

// changed says which files a command has changed or made, as far as git does not leave them out. With settle the next look begins there.
func (c *container) changed(ctx context.Context, settle bool) (names []string, patch string, notSeen bool) {
	spec := c.spec([]string{"/bin/sh", "-c", whatChanged, "sh", "{box}", fmt.Sprint(mostPatch + 1), map[bool]string{true: "settle", false: "look"}[settle]}, "{box}/tree", "{box}/tmp", "{box}/home")
	spec.Env = append(spec.Env, "HOME={box}/home", "TMPDIR={box}/tmp", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_TERMINAL_PROMPT=0", "LC_ALL=C")
	var out firstOf
	out.left = 2*mostPatch + 1
	e, err := c.does(ctx, spec, &out)
	if err != nil || e.Code != 0 || e.Limit != "" {
		return nil, "", true
	}
	text := out.String()
	if rest, none := strings.CutPrefix(text, "\x00"); none { // no name at all
		return nil, "", rest != ""
	}
	list, patch, _ := strings.Cut(text, "\x00\x00")
	for name := range strings.SplitSeq(list, "\x00") {
		if len(names) == mostChanged {
			names = append(names, "and more")
			break
		}
		names = append(names, seen(name))
	}
	if len(patch) > mostPatch {
		patch = ""
	}
	return names, patch, false
}

// firstOf keeps the first bytes that it gets.
type firstOf struct {
	strings.Builder
	left int
}

func (f *firstOf) Write(b []byte) (int, error) {
	n := min(len(b), f.left)
	f.left -= n
	_, _ = f.Builder.Write(b[:n])
	return len(b), nil
}

// triedAt says how a step ended. Only the command itself has an exit code, and before it begins nothing is known of it.
func (r *Rounds) triedAt(ctx context.Context, c *container, step string, e ending, said string, err error) outcome {
	where := c.where
	refused, failed := c.net()
	of, its := map[string]string{stepFiles: "laying out the files", stepTools: "fetching the tools of the project", stepSetup: "setup of the project", stepCommand: "the command"}[step], where.site.reads()
	state, tail := Unknown, ""
	if step != stepCommand {
		state, tail = NotRun, ". The command has not begun"
	}
	over := func(words, help string) outcome {
		return outcome{state: state, step: step, words: words + tail, help: help, limit: e.Limit, refused: refused}
	}
	hits := func(limit, words string) outcome {
		e.Limit = limit
		d := over(words, helpTryMore)
		d.most = where.within()[limit]
		if state == Unknown {
			d.state = AtLimit
		}
		if most := map[string]int{limitMemory: where.Most, limitDisk: where.MostDisk}[limit]; most > 0 && d.most >= most {
			d.help = helpTryMost
		}
		return d
	}
	wait := waitsFor{}
	switch {
	case ctx.Err() != nil && !errors.Is(err, errLimit): // somebody has ended it, and says why, see endsTry
		return over(of+" was ended", "")
	case errors.As(err, &wait):
		return outcome{state: Waits, step: step, words: wait.words, help: wait.help}
	case errors.Is(err, errLimit):
		after, late := inWords(where.limit), tooLong{}
		if errors.As(err, &late); late.fetches {
			after += ", and as long again as it fetched something"
		}
		return hits(limitTime, of+" was not over after "+after)
	case errors.Is(err, errNoLine):
		return over("the line to the cluster "+where.site.Name+" broke in the middle of "+of, helpTryAgain)
	case errors.Is(err, errNoEnd):
		return over("what "+of+" had started could not be ended", helpNoEnd)
	case errors.Is(err, errBoxGone):
		fmt.Fprintf(os.Stderr, "delivery: a try at %s: %v\n", step, err)
		return over("the box broke in the middle of "+of, helpTryAgain)
	case err != nil:
		fmt.Fprintf(os.Stderr, "delivery: a try at %s: %v\n", step, err)
		return over(strings.TrimSuffix(err.Error(), "."), helpTryAgain)
	case e.Limit == limitMemory:
		return hits(limitMemory, fmt.Sprintf("%s needed more than the %s of memory that a box may use", of, places.GB(where.MemoryMiB)))
	case e.Limit == limitDisk && where.wanted > 0: // by the settings it would have had more
		return hits(limitDisk, fmt.Sprintf("%s needed more than %s of disk, and no more was free on %s", of, places.GB(where.DiskMiB), its.computer))
	case e.Limit == limitDisk:
		return hits(limitDisk, fmt.Sprintf("%s wrote more than the %s that a box may write", of, places.GB(where.DiskMiB)))
	case e.Limit == limitComputer:
		return over(cmp.Or(its.computer, "the computer")+" had no memory left in the middle of "+of, helpTryAgain)
	case e.Limit == limitUnclear:
		return over("there was no memory left in the middle of "+of+", of the box or of its computer, and nobody can tell which", helpTryAgain)
	case e.Limit == limitFull:
		return over("the disk of "+cmp.Or(its.computer, "the computer")+" ran full", helpTryAgain)
	case e.Code < 0:
		return over(of+" ended the program that runs it, so nobody knows how it went", "")
	case step == stepCommand:
		d := outcome{state: Ended, step: step, code: e.Code, refused: refused}
		if e.Code == 128+int(syscall.SIGKILL) {
			d.help = "SIGKILL ended it. None of the limits of the box did."
		}
		return d
	}
	first, _ := firstError(c.kits, said)
	d := over(fmt.Sprintf("%s ended with exit code %d: %s", of, e.Code, cmp.Or(first, "it wrote nothing")), "The output says all of it.")
	if len(refused) > 0 && blames(said, refused) {
		d.words, d.help = fmt.Sprintf("%s wanted something from %s, and a box does not reach that", of, inOneLine(refused))+tail, "The person can allow it under Connectors."
	} else if len(failed) > 0 {
		d.words, d.help = inOneLine(failed)+" could not be reached"+tail, helpTryAgain
	}
	return d
}

// ─── what it writes ──────────────────────────────────────────────

const (
	mostOutput = 8 << 20
	mostTail   = 256 << 10
)

// output keeps what a try writes: in a file up to a size, and after that the end. It can be read while more comes.
type output struct {
	mu   sync.Mutex
	file *os.File
	at   string
	left int
	tail []byte
	gone int

	command []byte // the end of what the command itself has written
	of      bool   // it writes now
}

func newOutput(at string) (*output, error) {
	f, err := os.OpenFile(at, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	return &output{file: f, at: at, left: mostOutput}, err
}

func (o *output) Write(b []byte) (int, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	all := len(b)
	if o.of {
		o.command = append(o.command, b...)
		if over := len(o.command) - mostTail; over > mostTail {
			o.command = append([]byte(nil), o.command[over:]...)
		}
	}
	if n := min(len(b), o.left); n > 0 && o.file != nil {
		o.left -= n
		_, _ = o.file.Write(b[:n])
		b = b[n:]
	}
	o.tail = append(o.tail, b...)
	if over := len(o.tail) - mostTail; over > mostTail {
		o.tail, o.gone = append([]byte(nil), o.tail[over:]...), o.gone+over
	}
	return all, nil // a full disk stops no command
}

func (o *output) note(line string) { _, _ = o.Write([]byte(line + "\n")) }

// begins and ends say between which lines the command itself writes.
func (o *output) begins() {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.of, o.command = true, nil
}

func (o *output) ends() {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.of = false
}

// last is the end of what the command has written.
func (o *output) last() string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return string(o.command)
}

func (o *output) endLocked() string {
	if o.gone > 0 {
		return fmt.Sprintf("\n[%d bytes are left out here]\n", o.gone) + string(o.tail)
	}
	return string(o.tail)
}

func (o *output) text() string {
	o.mu.Lock()
	defer o.mu.Unlock()
	text, _ := os.ReadFile(o.at)
	if o.file == nil {
		return string(text)
	}
	return string(text) + o.endLocked()
}

func (o *output) close() {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.file != nil {
		_, _ = o.file.WriteString(o.endLocked())
		_ = o.file.Close()
		o.file, o.tail = nil, nil
	}
}

// briefly is inWords for what mostly takes a moment.
func briefly(d time.Duration) string {
	if d < 10*time.Second {
		return fmt.Sprintf("%.1f seconds", d.Seconds())
	}
	return inWords(d)
}
