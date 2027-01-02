package delivery

import (
	"archive/tar"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/klauspost/compress/zstd"

	"github.com/agenity-org/agenity/internal/places"
	"github.com/agenity-org/agenity/internal/safety"
	"github.com/agenity-org/agenity/internal/steps"
)

// Steps that need a key run in a box of their own, and never beside Agenity (docs/adr/0059). What they publish is made
// in another box before that, by the code of the project and without any key.

// StepBoxes is where they run.
type StepBoxes struct {
	Rounds   *Rounds
	Programs *safety.Programs // fetches the tools of a step
	// Tool is a program that a step of a project needs, as its connector says it. nil: nobody brings any.
	Tool func(repo, name string) (safety.Program, error)
}

const (
	stepMemory = 1 << 10 // MB of a box with a key
	mostWork   = 1 << 30 // bytes of finished work
)

// site is where a step runs: the place that is Agenity's own, or the cluster that the step names. Where the checks were
// sent makes no difference.
func (s StepBoxes) site(at string) (Site, waitsFor, error) {
	if at == "" {
		if s.Rounds.Site.Boxes == nil {
			return Site{}, waitsFor{}, fmt.Errorf("No step can run here, because %s. A key goes into a box of its own or nowhere: beside Agenity an agent could read it", cmp.Or(s.Rounds.NoSite, noEngine))
		}
		return s.Rounds.Site, waitsFor{}, nil
	}
	one, is := s.Rounds.cluster(at)
	if !is {
		return Site{}, waitsFor{}, errors.New("The cluster in which this step runs is not connected any more")
	}
	return one.Site, one.away(), nil
}

// Off says why no step can run there, "" when one can now or after a while.
func (s StepBoxes) Off(ctx context.Context, at string) string {
	if !s.Rounds.Agents.AllContained() {
		return "No step with a key can run here, because not every agent has a container of its own: one that runs beside Agenity is the same user as Agenity, and could read its keys before any step does."
	}
	site, away, err := s.site(at)
	if err != nil {
		return err.Error() + "."
	} else if away.words != "" {
		return ""
	}
	_, err = site.facts(ctx)
	if no := (*places.Refusal)(nil); errors.As(err, &no) && !no.Later && no.Code != places.NotReached {
		return "No step can run here. " + no.Message
	}
	if s.Rounds.boxes.leaking(site) {
		return "No step can run here: this cluster does not keep a box from its network, and it needs one that holds a NetworkPolicy."
	}
	return ""
}

// Do runs a step to its end.
func (s StepBoxes) Do(ctx context.Context, job steps.Job, log io.Writer) (steps.Ended, error) {
	select { // what an earlier Agenity has left goes first, and it would take this one for that
	case <-s.Rounds.cleaned:
	case <-ctx.Done():
		return steps.Ended{}, context.Cause(ctx)
	}
	own := filepath.Join(s.Rounds.Dir, "steps", atWork+job.ID)
	sweep(own)
	defer sweep(own)
	if err := os.MkdirAll(own, 0o700); err != nil {
		return steps.Ended{}, err
	}
	work := ""
	if job.Work != nil {
		work = filepath.Join(own, "work.tar.zst")
		if err := s.makes(ctx, job, own, work, log); err != nil {
			return steps.Ended{}, later(err)
		}
	}
	c, err := s.opens(ctx, job, "a step", job.Hosts, stepMemory, log)
	if err != nil {
		return steps.Ended{}, later(err)
	}
	defer c.close()
	if err := s.equips(ctx, c, job, work); err != nil {
		return steps.Ended{}, later(err)
	}
	secret, err := job.Begins(ctx)
	if err != nil {
		return steps.Ended{}, err
	}

	set := map[string][]byte{}
	for _, kv := range job.Set {
		name, is, _ := strings.Cut(kv, "=")
		set[name] = []byte(is) // what a person has typed is not looked through for {box}
	}
	for name, is := range secret.Vars {
		set[name] = is
	}
	spec := Spec{
		Run: []string{"/bin/bash", "--noprofile", "--norc", "{keep}/" + programFile}, Dir: "{box}/home",
		Env: append(boxEnv("{box}/home", "{box}/tmp", "{box}/cache", append(c.kits.Keeps("{box}/cache"), "HTTPS_PROXY=http://{proxy}", "https_proxy=http://{proxy}",
			"NO_PROXY=localhost,127.0.0.1,::1", "no_proxy=localhost,127.0.0.1,::1", "WORK={box}/tree", "REACH={self} "+BoxCommand+" "+boxReach)...),
			"PATH={box}/"+safety.BinFolder+":/usr/local/bin:/usr/bin:/bin:/usr/local/sbin:/usr/sbin:/sbin"),
		Set: set, Keep: map[string][]byte{programFile: []byte(job.Program)}, KeepAs: map[string]string{},
		Write: []string{"{box}/home", "{box}/tmp", "{box}/cache"}, Read: []string{"{box}/tree", "{box}/" + safety.Folder, "{self}"},
		Folder: "{box}", Most: int64(c.where.DiskMiB) << 20, Left: int64(diskLeft) << 20, Memory: int64(c.where.MemoryMiB) << 20,
	}
	for name, is := range secret.Files {
		spec.Keep[name], spec.KeepAs[name] = is, name
	}
	near, end := context.WithTimeoutCause(ctx, job.Limit, errLimit)
	defer end()
	e, err := c.doesBy(near, nil, boxKeys, spec, secret.Out)
	refused, _, _ := c.gate.seen()
	ended := steps.Ended{Code: e.Code, Hosts: secret.Without(refused...)}
	switch {
	case errors.Is(err, errLimit):
		ended.Limit = "its time of " + inWords(job.Limit)
		return ended, nil
	case ctx.Err() != nil:
		return ended, context.Cause(ctx)
	case errors.Is(err, errBoxGone) && !errors.Is(err, errNoLine):
		switch is := c.ended(ctx); {
		case is.Memory:
			e.Limit = limitMemory
		case is.Disk:
			e.Limit = limitDisk
		default:
			return ended, steps.ErrLost
		}
	case errors.Is(err, errBoxGone), errors.Is(err, errNoEnd):
		return ended, steps.ErrLost
	case err != nil:
		return ended, err
	}
	ended.Limit = map[string]string{limitMemory: "the memory of its box, " + places.GB(c.where.MemoryMiB), limitDisk: "the disk of its box, " + places.GB(c.where.DiskMiB),
		limitFull: "the disk of the computer, which is full", limitComputer: "the memory of the computer, which had none left", limitUnclear: "the memory, of its box or of the computer"}[e.Limit]
	return ended, nil
}

// programFile is the program of the step among what is kept in memory. No variable is called that.
const programFile = "program"

// later is why a step has not begun, as a steps.Later where that ends by itself.
func later(err error) error {
	wait, no := waitsFor{}, (*places.Refusal)(nil)
	switch {
	case errors.As(err, &wait):
		return steps.Later{Words: wait.words}
	case errors.As(err, &no) && no.Later:
		return steps.Later{Words: no.Message}
	}
	return err
}

// opens is a box for a step with nothing in it, that reaches these hosts. nil is what the checks of the project reach.
func (s StepBoxes) opens(ctx context.Context, job steps.Job, called string, hosts []string, memory int, log io.Writer, out ...wayOfAdapter) (*container, error) {
	r := s.Rounds
	site, away, err := s.site(job.At)
	if err != nil {
		return nil, err
	} else if away.words != "" {
		return nil, away
	}
	if err := r.sweeps(ctx, site); err != nil {
		return nil, err
	}
	is, err := site.facts(ctx)
	if err != nil {
		return nil, err
	} else if r.boxes.leaking(site) {
		return nil, noWallAt(site)
	}
	r.mu.Lock()
	limits := r.kept.Settings.Limits
	if hosts == nil {
		hosts = slices.Concat(r.kept.Settings.Hosts, r.kept.Settings.HostsOf[job.Repo])
	}
	r.mu.Unlock()
	if memory > 0 {
		limits = Limits{MemoryMiB: memory, DiskMiB: leastDisk}
	}
	w := r.inBox(site, is, limits)
	w.called, w.only, w.Minutes = called, memory > 0, int(job.Limit/time.Minute)
	for _, o := range out {
		w.who, w.abroad = o.who, o.abroad
	}
	if why := w.room(0); why.words != "" {
		return nil, why
	}
	near, end := context.WithTimeoutCause(ctx, stepOpens, waitsFor{words: "Its box did not come within " + inWords(stepOpens) + "."})
	defer end()
	c, err := r.boxes.open(near, site, job.ID, w, r.kits(job.Repo), hosts, log, func(waitsFor) {})
	if err != nil {
		return nil, err
	}
	if err = c.settles(near); err == nil {
		c.processor, err = c.asks(near, nil, boxKind)
	}
	if err != nil {
		c.close()
		return nil, err
	}
	return c, nil
}

// stepOpens is how long a step waits for its box until another one has its turn.
const stepOpens = 10 * time.Minute

// equips lays the tools and the finished work into the box.
func (s StepBoxes) equips(ctx context.Context, c *container, job steps.Job, work string) error {
	lays := func(file string) error {
		f, err := os.Open(file)
		if err != nil {
			return err
		}
		defer f.Close()
		_, err = c.asks(ctx, f, boxStock)
		return err
	}
	for _, name := range job.Tools {
		if s.Programs == nil || s.Tool == nil {
			return errors.New("this Agenity cannot fetch " + name)
		}
		program, err := s.Tool(job.Repo, name)
		if err != nil {
			return err
		}
		file, err := s.Programs.Packed(ctx, program, c.processor)
		if err != nil {
			return err
		} else if err := lays(file); err != nil {
			return fmt.Errorf("%s does not get into the box: %w", name, err)
		}
	}
	empty := filepath.Join(s.Rounds.Dir, "steps", atWork+job.ID, "folders.tar.zst")
	if err := folders(empty, "tree", safety.Folder); err != nil {
		return err
	} else if err := lays(empty); err != nil {
		return err
	}
	if work != "" {
		if err := lays(work); err != nil {
			return fmt.Errorf("the finished work does not get into the box: %w", err)
		}
	}
	// It is tried with nothing in it, as long as no key is there: its image can be of an older Agenity.
	e, err := c.doesBy(ctx, nil, boxKeys, Spec{Run: []string{"/bin/bash", "{keep}/try"}, Dir: "{box}/home", Env: []string{}, Write: []string{"{box}/home"},
		Keep: map[string][]byte{"try": []byte("exit 7")}}, io.Discard)
	if err == nil && e.Code != 7 {
		err = fmt.Errorf("a program in it ends with %d and not as it should", e.Code)
	}
	return err
}

// folders writes an archive with nothing but these folders.
func folders(file string, names ...string) error {
	f, err := os.OpenFile(file, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	small, err := zstd.NewWriter(f)
	if err != nil {
		return err
	}
	all := tar.NewWriter(small)
	for _, name := range names {
		err = errors.Join(err, all.WriteHeader(&tar.Header{Typeflag: tar.TypeDir, Name: name + "/", Mode: 0o755}))
	}
	return errors.Join(err, all.Close(), small.Close(), f.Close())
}

// ─── the finished work ───────────────────────────────────────────

// makes writes the files that a step needs of the project into file: those of the commit, or what a command of the
// project makes of them in a box without a key.
func (s StepBoxes) makes(ctx context.Context, job steps.Job, own, file string, log io.Writer) error {
	r := s.Rounds
	r.mu.Lock()
	main := r.projectLocked(job.Repo).Main
	r.mu.Unlock()
	mirror := r.mirrorOf(job.Repo)
	if err := os.MkdirAll(r.folderOf(job.Repo), 0o700); err != nil {
		return err
	}
	if err := r.fetch(ctx, mirror, &Round{Repo: job.Repo, Branch: main}, main); err != nil {
		return fmt.Errorf("the commit could not be fetched from the Git server: %w", err)
	}
	if _, err := r.git(ctx, mirror, "merge-base", "--is-ancestor", job.Commit, "refs/heads/"+main); err != nil {
		return fmt.Errorf("the commit %s is not on %s any more", short(job.Commit), main)
	}
	if job.Work.Make == "" {
		return finished(file, job.Work.Files, func(to io.Writer) error {
			small, err := zstd.NewWriter(to)
			if err != nil {
				return err
			}
			near, end := context.WithTimeout(ctx, gitTakes)
			defer end()
			return errors.Join(r.gitTo(near, mirror, small, append([]string{"archive", "--format=tar", "--prefix=tree/", job.Commit, "--"}, job.Work.Files...)...), small.Close())
		})
	}

	_, _ = fmt.Fprintf(log, "== %s, without a key ==\n", job.Work.Make)
	w := workplace{mirror: mirror, tree: filepath.Join(own, "tree"), tmp: own}
	if _, err := r.merge(ctx, w, &Round{Repo: job.Repo, Branch: main, Commit: job.Commit}, main); err != nil {
		return fmt.Errorf("the files of the commit could not be laid out: %w", err)
	}
	c, err := s.opens(ctx, job, "the work for a step", nil, 0, log)
	if err != nil {
		return err
	}
	defer c.close()
	bundle, commit, err := r.bundle(ctx, w, main, c.where.DiskMiB)
	if err != nil {
		return fmt.Errorf("the files of the commit could not be packed: %w", err)
	}
	f, err := os.Open(bundle)
	if err != nil {
		return err
	}
	defer f.Close()
	if _, err := c.asks(ctx, f, boxTakes, commit, main); err != nil {
		return err
	}
	if err := c.stocks(ctx, r.stockOf(job.Repo, c.processor)); err != nil {
		return err
	}
	k := c.kits
	if k.Starts == nil {
		return errors.New(NoStarter)
	}
	c.locked = r.locks(ctx, k, w.tree)
	near, end := context.WithTimeoutCause(ctx, max(r.lasts(), job.Limit), errLimit)
	defer end()
	commands, _ := r.lies(ctx, k, w.tree)
	for _, one := range []struct {
		step string
		args []string
	}{{stepTools, k.Starts.Install}, {stepSetup, k.Starts.Run(stepSetup)}, {job.Work.Make, k.Starts.Run(job.Work.Make)}} {
		if one.step == stepSetup && !k.Has(commands, stepSetup) {
			continue
		}
		e, said, err := c.run(near, one.step, one.args...)
		switch first, _ := firstError(k, said); {
		case errors.Is(err, errLimit):
			return fmt.Errorf("%s took longer than %s", one.step, inWords(max(r.lasts(), job.Limit)))
		case err != nil:
			return fmt.Errorf("%s: %w", one.step, err)
		case e.Limit != "":
			return fmt.Errorf("%s came to a limit of its box: %s", one.step, e.Limit)
		case e.Code != 0:
			return fmt.Errorf("%s ended with %d. %s", one.step, e.Code, first)
		}
	}
	var inTree []string
	for _, name := range job.Work.Files {
		inTree = append(inTree, "tree/"+strings.TrimSuffix(name, "/"))
	}
	return finished(file, job.Work.Files, func(to io.Writer) error {
		_, err := c.asksTo(near, nil, to, boxPack, inTree...)
		return err
	})
}

// finished takes an archive with files of the project in and keeps it. Code of the project can have made it, and it is
// about to lie beside a key. So there is no link in it: one to /proc/self/environ would publish the key as a file.
func finished(file string, names []string, write func(io.Writer) error) error {
	came, gives := io.Pipe()
	wrote := make(chan error, 1)
	go func() {
		err := write(gives)
		_ = gives.CloseWithError(err)
		wrote <- err
	}()
	err := filesOnly(file, names, came)
	_ = came.CloseWithError(errors.New("it was not taken"))
	if no := <-wrote; no != nil && err != nil && !errors.Is(err, errLink) {
		return fmt.Errorf("the finished work could not be packed: %w", no)
	}
	return err
}

var errLink = errors.New("a step takes files, and no links")

func filesOnly(file string, names []string, in io.Reader) (err error) {
	small, err := zstd.NewReader(in, zstd.WithDecoderMaxMemory(512<<20))
	if err != nil {
		return err
	}
	defer small.Close()
	f, err := os.OpenFile(file, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	packed, err := zstd.NewWriter(f, zstd.WithEncoderLevel(zstd.SpeedFastest))
	if err != nil {
		return err
	}
	out, files, bytes := tar.NewWriter(packed), 0, int64(0)
	inside := func(name string) bool {
		return slices.ContainsFunc(names, func(one string) bool {
			one = "tree/" + strings.TrimSuffix(one, "/")
			return name == one || strings.HasPrefix(name, one+"/")
		})
	}
	made := map[string]bool{"tree": true}
	folder := func(name string) error { // with those around it, which the archive of a box does not have
		for i, c := range name + "/" {
			if c == '/' && !made[name[:i]] {
				made[name[:i]] = true
				if err := out.WriteHeader(&tar.Header{Typeflag: tar.TypeDir, Name: name[:i] + "/", Mode: 0o755}); err != nil {
					return err
				}
			}
		}
		return nil
	}
	for all := tar.NewReader(small); ; {
		h, err := all.Next()
		if errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			return err
		}
		name := strings.TrimSuffix(h.Name, "/")
		if h.Typeflag == tar.TypeXGlobalHeader || h.Typeflag == tar.TypeDir && !inside(name) {
			continue
		}
		if path.Clean(name) != name || !inside(name) {
			return fmt.Errorf("the finished work has %q, which the step does not name", h.Name)
		}
		switch h.Typeflag {
		case tar.TypeDir:
			if err := folder(name); err != nil {
				return err
			}
		case tar.TypeReg:
			if files, bytes = files+1, bytes+h.Size; bytes > mostWork || files > 100_000 {
				return fmt.Errorf("the finished work has more than %s or 100,000 files", places.GB(mostWork>>20))
			}
			if err := folder(path.Dir(name)); err != nil {
				return err
			}
			if err := out.WriteHeader(&tar.Header{Typeflag: tar.TypeReg, Name: name, Mode: h.Mode & 0o755, Size: h.Size, ModTime: h.ModTime}); err != nil {
				return err
			} else if _, err := io.Copy(out, all); err != nil {
				return err
			}
		default:
			return fmt.Errorf("%s in the finished work is a link: %w", strings.TrimPrefix(name, "tree/"), errLink)
		}
	}
	if files == 0 {
		return fmt.Errorf("there is nothing in %s", strings.Join(names, ", "))
	}
	return errors.Join(out.Close(), packed.Close())
}

// ─── the main branch ─────────────────────────────────────────────

// GreenMain is the newest commit of the main branch, and whether its checks are green: a round of its own was, or one that
// had joined the same files. Where nobody has checked it, a round begins, and agent hears how it ends.
func (r *Rounds) GreenMain(ctx context.Context, repo, agent string) (steps.Head, error) {
	r.look(ctx, repo) // somebody can have merged a moment ago
	head, main, err := r.headOf(repo)
	if err != nil {
		return steps.Head{}, err
	}
	is := steps.Head{Commit: head}
	name := short(head) + " on " + main
	r.mu.Lock()
	var green []Round
	for _, one := range slices.Backward(r.kept.Rounds) {
		switch {
		case one.Repo != repo:
		case one.Commit == head && one.Branch == main && !one.over():
			is.Words = "The checks of " + name + " still run."
			if c := r.standsLocked(one); c != nil {
				is.Words = "Nobody has checked " + name + ". " + c.notChecked(one.of())
			} else if one.ForStep {
				is.Words += " You hear how they end."
			}
		case one.Commit == head && one.Branch == main && one.State != Green:
			is.Words = "The checks of " + name + " are not green: " + one.Words
		case one.State == Green:
			green = append(green, *one)
			is.Green = is.Green || one.Commit == head && one.Branch == main
			continue
		default:
			continue
		}
		if is.Words != "" {
			break
		}
	}
	r.mu.Unlock()
	if is.Green || is.Words != "" {
		return is, nil
	}
	if is.Green = r.sameFiles(ctx, repo, main, head, green); is.Green {
		return is, nil
	}
	if off := cmp.Or(r.off(r.now(ctx)), r.unset(repo)); off != "" {
		is.Words = "Nobody has checked " + name + ". " + off
		return is, nil
	}
	r.ask(&Round{Repo: repo, Branch: main, Commit: head, Agent: agent, ForStep: true})
	is.Words = "Nobody has checked " + name + " yet, so its checks begin now. You hear how they end: ask again when they are green."
	return is, nil
}

func (r *Rounds) headOf(repo string) (head, main string, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	p := r.kept.Projects[repo]
	if p == nil || p.Main == "" || p.Heads[p.Main] == "" {
		return "", "", errors.New("the repository has no main branch yet, or the Git server does not answer")
	}
	return p.Heads[p.Main], p.Main, nil
}

// sameFiles says whether one of these rounds has checked exactly the files of a commit: whoever merges at the Git server
// makes a commit that nobody has seen, of files that a round has joined in the same way.
func (r *Rounds) sameFiles(ctx context.Context, repo, main, commit string, green []Round) bool {
	mirror := r.mirrorOf(repo)
	if len(green) == 0 || r.fetch(ctx, mirror, &Round{Repo: repo, Branch: main}, main) != nil {
		return false
	}
	files, err := r.git(ctx, mirror, "rev-parse", "--verify", commit+"^{tree}")
	if err != nil {
		return false
	}
	for _, one := range green[:min(len(green), 30)] {
		if one.Onto == "" {
			continue
		}
		if joined, err := r.git(ctx, mirror, "merge-tree", "--write-tree", one.Onto, one.Commit); err == nil && joined == files {
			return true
		}
	}
	return false
}

// Between are the first lines of the commits of the main branch from one to another, the newest first, and how many
// there are. It is what Agenity has here already.
func (r *Rounds) Between(ctx context.Context, repo, from, to string) (some []string, count int) {
	mirror := r.mirrorOf(repo)
	out, err := r.git(ctx, mirror, "log", "--first-parent", "--format=%s", "-n", "200", from+".."+to, "--")
	if err != nil {
		return nil, 0
	}
	for line := range strings.Lines(out) {
		if count++; count <= 10 {
			some = append(some, seen(strings.TrimSpace(line)))
		}
	}
	return some, count
}

// FileOnMain is a file as it is on the main branch now, and at which commit.
func (r *Rounds) FileOnMain(ctx context.Context, repo, name string) (text, commit string, err error) {
	r.look(ctx, repo)
	head, main, err := r.headOf(repo)
	if err != nil {
		return "", "", err
	}
	mirror := r.mirrorOf(repo)
	if err := os.MkdirAll(r.folderOf(repo), 0o700); err != nil {
		return "", "", err
	} else if err := r.fetch(ctx, mirror, &Round{Repo: repo, Branch: main}, main); err != nil {
		return "", "", errors.New("the Git server does not answer")
	}
	size, err := r.git(ctx, mirror, "cat-file", "-s", head+":"+name)
	if n, no := strconv.Atoi(strings.TrimSpace(size)); err != nil || no != nil {
		return "", "", fmt.Errorf("there is no file %s on %s", name, main)
	} else if n > 64<<10 {
		return "", "", fmt.Errorf("%s has %d KB. A program for a step has 64 at most, because a person has to read it", name, n>>10)
	}
	text, err = r.git(ctx, mirror, "cat-file", "blob", head+":"+name)
	return text, head, err
}
