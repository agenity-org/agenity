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
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// did is what came out of a round.
type did struct {
	state, step, words, first string
	last                      []string
	noWalk                    bool
}

// place is where a round works. Only cache and tools stay for the next one of the same project.
type workplace struct {
	mirror string // the commits: a repository of Agenity's own, which the round only reads
	tree   string // the files, for this round alone
	home   string // of its programs, empty at the beginning
	tmp    string
	cache  string // what the package managers have fetched
	tools  string // Node, Go, Python as mise.lock names them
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
func (r *Rounds) runs(ctx context.Context, job *Round, p project, at func(step string)) did {
	dir := r.folderOf(job.Repo)
	w := workplace{r.mirrorOf(job.Repo), filepath.Join(dir, "tree"), filepath.Join(dir, "home"), filepath.Join(dir, "tmp"),
		filepath.Join(dir, "cache"), filepath.Join(dir, "tools"), r.logOf(job)}
	broke := func(step, words string, err error) did {
		fmt.Fprintf(os.Stderr, "delivery: the round of %s at %s: %s: %v\n", job.Branch, short(job.Commit), words, err)
		return did{state: Broke, step: step, words: words}
	}
	sweep(w.tree, w.home, w.tmp)
	defer sweep(w.tree, w.home, w.tmp)
	for _, d := range []string{w.home, w.tmp, w.cache, w.tools, filepath.Dir(w.log)} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			return broke(stepMerge, "Agenity cannot make the folder of the round.", err)
		}
	}
	log, err := os.OpenFile(w.log, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return broke(stepMerge, "Agenity cannot write the log of the round.", err)
	}
	defer log.Close()

	at(stepMerge)
	main := p.Main
	if p.Heads[main] == "" {
		main = job.Branch // the repository has no main branch yet
	}
	if err := r.fetch(ctx, w.mirror, job, main); err != nil {
		return broke(stepMerge, "The commit could not be fetched from the Git server.", err)
	}
	if _, err := r.git(ctx, w.mirror, "cat-file", "-e", job.Commit+"^{commit}"); err != nil {
		return did{state: Ended, step: stepMerge, words: "The branch has another commit by now."}
	}
	job.Tickets = r.ticketsOf(ctx, w.mirror, job, main)
	fits, err := r.merge(ctx, w, job, main)
	if err != nil {
		return broke(stepMerge, "The files of the commit could not be laid out.", err)
	} else if fits != "" {
		_, _ = fmt.Fprintf(log, "== %s ==\n%s\n", stepMerge, fits)
		return did{state: Red, step: stepMerge, words: "It does not fit onto " + main + " any more: " + fits, first: fits}
	}
	text, sources := r.lies(ctx, w.tree)
	switch {
	case !HasLine(text):
		words := CommandsFile + " has no check any more. Without it nobody knows whether this works."
		return did{state: Red, step: stepCheck, words: words, first: words}
	case saysNothing(text):
		words := "The check in " + CommandsFile + " only says yes: it runs nothing that could fail."
		return did{state: Red, step: stepCheck, words: words, first: words}
	}

	at(stepTools)
	mise, err := r.Mise.Program(ctx)
	if err != nil {
		return broke(stepTools, capital(err.Error())+".", err)
	}
	steps := steps{r: r, w: w, mise: mise, log: log, locked: r.has(ctx, w.tree, lockFile)}
	tools, end := context.WithTimeoutCause(ctx, r.Limit, errLimit)
	defer end()
	code, said, err := steps.run(tools, stepTools, "install")
	switch {
	case err != nil:
		return broke(stepTools, "The tools of the project could not be installed.", err)
	case code != 0 && noNetwork.MatchString(said):
		first, last := firstError(said)
		return did{state: Broke, step: stepTools, words: "The tools of the project could not be fetched: " + first, first: first, last: last}
	case code != 0:
		return red(stepTools, said)
	}

	whole, end := context.WithTimeoutCause(ctx, r.Limit, errLimit)
	defer end()
	d := did{state: Green, noWalk: true}
	for _, step := range []string{stepSetup, stepCheck, stepWalk} {
		if step != stepCheck && !hasTask(text, step) {
			continue
		}
		at(step)
		code, said, err := steps.run(whole, step, "run", step)
		switch {
		case errors.Is(err, errLimit):
			_, last := firstError(said)
			words := fmt.Sprintf("%s was not finished after %s, so the round was ended", step, inWords(r.Limit))
			return did{state: Red, step: step, words: capital(words) + ".", first: words, last: last}
		case err != nil:
			return broke(step, "The round could not be run.", err)
		case code == None && step == stepCheck:
			return did{state: Red, step: step, words: "This project has no check yet.", first: "check says that there is none yet"}
		case code == None: // it says so itself, and that is no pass
		case code != 0 && step == stepSetup && noNetwork.MatchString(said):
			first, last := firstError(said)
			return did{state: Broke, step: step, words: "Something could not be fetched: " + first, first: first, last: last}
		case code != 0:
			return red(step, said)
		case step == stepWalk:
			d.noWalk = false
		}
	}
	d.words = r.proves(whole, steps, sources, at)
	if d.words == hollow {
		d.state, d.step, d.first = Red, stepCheck, strings.TrimSuffix(hollow, ".")
	}
	return d
}

func red(step, said string) did {
	first, last := firstError(said)
	first = cmp.Or(first, "it ended with a fault and wrote nothing")
	return did{state: Red, step: step, words: step + " is red: " + first, first: first, last: last}
}

// noNetwork is what programs write when they do not get to a server. Then the change is not to blame.
var noNetwork = regexp.MustCompile(`(?i)could ?n[o']t resolve|temporary failure in name resolution|no such host|ENOTFOUND|EAI_AGAIN|ETIMEDOUT|ECONNRESET|` +
	`network is unreachable|TLS handshake timeout|i/o timeout|dns error|error sending request|failed to connect|connection (?:refused|timed out|reset)|(?:502|503|504) (?:Bad Gateway|Service Unavailable|Gateway Time-?out)`)

// ─── a step in its box ───────────────────────────────────────────

type steps struct {
	r      *Rounds
	w      workplace
	mise   string
	log    io.Writer
	locked bool
}

// run runs mise in a box and returns the exit code and what was written. The error says that the
// box could not be built, or why it was ended.
func (s steps) run(ctx context.Context, step string, args ...string) (int, string, error) {
	_, _ = fmt.Fprintf(s.log, "== %s ==\n", step)
	said := &ends{to: s.log}
	env := boxEnv(s.w.home, s.w.tmp, s.w.cache, append(proxies(os.Environ()),
		"MISE_DATA_DIR="+s.w.tools, "MISE_CACHE_DIR="+filepath.Join(s.w.cache, "mise"), "MISE_STATE_DIR="+filepath.Join(s.w.home, "mise-state"),
		"MISE_CONFIG_DIR="+filepath.Join(s.w.home, "mise"), "MISE_TRUSTED_CONFIG_PATHS="+s.w.tree, "MISE_CEILING_PATHS="+filepath.Dir(s.w.tree),
		"MISE_YES=1", "MISE_HIDE_UPDATE_WARNING=1")...)
	if s.locked {
		env = append(env, "MISE_LOCKED=1")
	}
	spec := Spec{Run: append([]string{s.mise}, args...), Dir: s.w.tree, Env: env, Must: s.r.Agents.Contained(), Ports: s.r.Ports(),
		Write: []string{s.w.tree, s.w.home, s.w.tmp, s.w.cache}, Read: []string{s.w.mirror, s.mise}}
	if step == stepTools { // only there: the checks do not change the tools for the next round
		spec.Write = append(spec.Write, s.w.tools)
	} else {
		spec.Read = append(spec.Read, s.w.tools)
	}
	code, err := runBox(ctx, s.r.Self, spec, said)
	text := said.String()
	if err == nil && code == errNoBox && strings.Contains(text, "the box") {
		err = errors.New(strings.TrimSpace(text))
	}
	return code, text, err
}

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

const hollow = "The check says yes also when all source files are broken, so it checks nothing."

// proves breaks the source files in the copy, which is thrown away after that, and runs the check
// once more. One that says yes even then checks nothing. The answer is hollow, a sentence for a
// person where it could not be tried, or "".
func (r *Rounds) proves(ctx context.Context, s steps, sources []string, at func(string)) string {
	at(stepCheck + ", with broken files")
	broken, err := breakAll(s.w.tree, sources)
	if err != nil {
		fmt.Fprintf(os.Stderr, "delivery: the files could not be broken: %v\n", err)
	}
	if broken == 0 {
		return "Whether the check notices a fault was not tried: Agenity knows no source file here."
	}
	code, _, err := s.run(ctx, "check once more, with "+strconv.Itoa(broken)+" broken source files: it has to say no", "run", stepCheck)
	switch {
	case err != nil:
		return "Whether the check notices a fault was not seen in time."
	case code == 0:
		return hollow
	}
	return ""
}

const nonsense = ")))( broken by Agenity on purpose: the check has to say no now\n"

// nonsenseIn is for files in which a line of nonsense would be text.
var nonsenseIn = map[string]string{
	".astro": "---\n" + nonsense + "---\n", ".vue": "<script>\n" + nonsense + "</script>\n", ".svelte": "<script>\n" + nonsense + "</script>\n", ".php": "<?php\n" + nonsense,
}

// languages are those of which one line of nonsense is no program. A shell script is left out: it
// is often the check itself.
var languages = strings.Fields(".ts .tsx .mts .cts .js .jsx .mjs .cjs .astro .svelte .vue .go .py .rs .java .kt .kts .swift .c .h .cc .cpp .hpp .cs .rb .php .ex .exs .scala .dart .lua .zig .hs .ml")

var notOurs = regexp.MustCompile(`(^|/)(node_modules|vendor|third_party|dist)/|\.config\.\w+$|\.d\.ts$`)

// breakAll writes nonsense into source files. The code of the round has run in this folder, so
// what lies there now can be a link to somewhere else: each file is made anew, and never outside.
func breakAll(tree string, sources []string) (broken int, err error) {
	root, err := os.OpenRoot(tree)
	if err != nil {
		return 0, err
	}
	defer root.Close()
	for _, name := range sources {
		if is, err := root.Lstat(name); err != nil || !is.Mode().IsRegular() {
			continue
		}
		if err := root.Remove(name); err != nil {
			return broken, err
		}
		f, err := root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err != nil {
			return broken, err
		}
		_, err = f.WriteString(cmp.Or(nonsenseIn[path.Ext(name)], nonsense))
		if err := errors.Join(err, f.Close()); err != nil {
			return broken, err
		}
		broken++
	}
	return broken, nil
}

// saysNothing is for a check like `true` or `echo ok`, which needs no try.
func saysNothing(text string) bool {
	_, task, found := strings.Cut(text, "[tasks.check]")
	if !found {
		return false
	}
	if end := strings.Index(task, "\n["); end >= 0 {
		task = task[:end]
	}
	_, run, found := strings.Cut(task, "\nrun")
	if !found || strings.Contains(task, "\ndepends") {
		return false
	}
	words := 0
	for _, quote := range regexp.MustCompile(`"((?:[^"\\]|\\.)*)"|'([^']*)'`).FindAllStringSubmatch(run, -1) {
		for _, one := range regexp.MustCompile(`&&|\|\||;|\\n|\n`).Split(quote[1]+quote[2], -1) {
			if one = strings.TrimSpace(one); one != "" && !regexp.MustCompile(`^(true|:|exit 0|(echo|printf)\b[^|>$(`+"`"+`]*)$`).MatchString(one) {
				return false
			}
			words++
		}
	}
	return words > 0
}

// ─── git ─────────────────────────────────────────────────────────

// git runs it in a repository of Agenity's own. No setting and no program of the person or of the
// repository is in force. It never runs in the tree after code of the round has run there.
func (r *Rounds) git(ctx context.Context, dir string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir, "-c", "core.hooksPath=/dev/null", "-c", "gc.auto=0", "-c", "maintenance.auto=false",
		"-c", "advice.detachedHead=false", "-c", "core.fsmonitor=false", "-c", "safe.directory=*", "-c", "init.defaultBranch=main", "-c", "commit.gpgsign=false"}, args...)...)
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + r.Dir, "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1", "GIT_TERMINAL_PROMPT=0", "LC_ALL=C",
		"GIT_AUTHOR_NAME=Agenity", "GIT_AUTHOR_EMAIL=agenity@localhost", "GIT_COMMITTER_NAME=Agenity", "GIT_COMMITTER_EMAIL=agenity@localhost"}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel, cmd.WaitDelay = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }, 5*time.Second
	var out, said bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &said
	if err := cmd.Run(); err != nil {
		return out.String(), fmt.Errorf("git %s: %w: %s", args[0], err, strings.TrimSpace(said.String()))
	}
	return out.String(), nil
}

const gitTakes = 3 * time.Minute

func (r *Rounds) fetch(ctx context.Context, mirror string, job *Round, main string) error {
	r.fetches.Lock()
	defer r.fetches.Unlock()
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

// merge lays out the files of the commit, merged with the main branch. fits names what does not
// fit, "" when all does.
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
	if _, err := r.git(ctx, w.tree, "checkout", "-q", "--detach", from); err != nil || main == job.Branch {
		return "", err
	}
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
		return "", merged
	}
	more := ""
	if len(names) > 5 {
		names, more = names[:5], fmt.Sprintf(" and %d more", len(names)-5)
	}
	return seen("both sides changed " + strings.Join(names, ", ") + more), nil
}

// lies reads what the round needs to know of the files, before code of the change runs.
func (r *Rounds) lies(ctx context.Context, tree string) (commands string, sources []string) {
	root, err := os.OpenRoot(tree)
	if err != nil {
		return "", nil
	}
	defer root.Close()
	p := place{root}
	commands = p.read(CommandsFile)
	calls := commands
	for _, name := range []string{"package.json", "Makefile", "makefile", "GNUmakefile", "justfile", "Justfile", ".justfile"} {
		calls += "\n" + p.read(name)
	}
	names, err := r.git(ctx, tree, "ls-files", "-z")
	if err != nil {
		return commands, nil
	}
	for name := range strings.SplitSeq(names, "\x00") {
		// A file that the commands call by its name is the check itself. If it were broken, the
		// check would say no for that reason alone.
		if slices.Contains(languages, path.Ext(name)) && !notOurs.MatchString(name) && !strings.Contains(calls, name) {
			sources = append(sources, name)
		}
	}
	return commands, sources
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

func inWords(d time.Duration) string {
	if d < 2*time.Minute {
		return fmt.Sprintf("%d seconds", int(d.Round(time.Second).Seconds()))
	}
	return fmt.Sprintf("%d minutes", int(d.Round(time.Minute).Minutes()))
}
