package places

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// Podman is the computer of Agenity itself, by the podman of the person. It takes jobs; the agents
// beside Agenity are started by internal/runtime/container.go.
//
// Nothing of this computer is in the container of a job: no folder, no socket and no network. Its
// line (internal/line) is its standard input and output, which Line hands over. So a job ends with
// Agenity, whatever ends that. See docs/adr/0039-each-round-has-a-box-of-its-own.md.
type Podman struct {
	// Command is how podman is called. Where Agenity is in a container itself, it calls that of
	// the computer: podman --remote --url ...
	Command []string
	// Image is that of the agents.
	Image string
	// Owner is the name of this installation, by which it knows its containers.
	Owner string
	// Flags are more arguments for each container, for a podman that needs them.
	Flags func() []string

	mu   sync.Mutex
	runs map[string]*podmanJob

	asking sync.Mutex // podman can take a while, and nobody else waits for that
	facts  Facts
	fault  error
	asked  time.Time
	works  bool // it has answered once
}

// BoxLabel is on an image that can hold a job: its agenity knows how, and mise is in it.
const BoxLabel = "org.agenity.box"

const (
	jobPrefix  = "agenity-job-"
	labelJobOf = "agenity.org/job-of"
	jobPids    = 2048
	// JobProgram is the first process of a job, in the image.
	JobProgram = "/usr/local/bin/agenity"
	// JobFolder is the only one in which a job can write, besides /tmp and the other folders in its
	// memory. It is a volume without a name, which goes away with the container.
	JobFolder = "/home/agent"
	// JobTmp is how much of its memory a job can have as /tmp, in MB.
	JobTmp    = 512
	factsHold = 30 * time.Second
	askPodman = 30 * time.Second
)

// podmanJob is one that runs, or ran.
type podmanJob struct {
	name  string
	line  *stdio
	cmd   *exec.Cmd
	over  chan struct{} // closed when the container is gone, with all that it had
	said  *lastBytes
	until time.Time

	mu      sync.Mutex
	status  Status
	stopped bool
}

func (p *Podman) Cost(Order) float64 { return 0 }

// Offers is nil when a job gets a container here.
func (p *Podman) Offers(ctx context.Context, o Order) error {
	if !o.Job {
		return &Refusal{Code: NotPossible, Field: "job", Message: "Agenity starts agents on this computer in another way."}
	}
	is, err := p.Facts(ctx)
	switch {
	case err != nil:
		return err
	case is.MemoryMiB > 0 && o.MemoryMiB > is.MemoryMiB:
		return &Refusal{Code: BadOrder, Field: "memory_mib", Message: fmt.Sprintf("A box may use %s of memory, and this computer has %s.", GB(o.MemoryMiB), GB(is.MemoryMiB))}
	case !Standard.Covers(o.Level):
		return &Refusal{Code: NoLevel, Field: "level", Message: "Whoever runs this computer can read what runs on it."}
	}
	return nil
}

// GB says an amount of memory or disk for people.
func GB(mib int) string {
	return strings.TrimSuffix(strconv.FormatFloat(float64(mib)/1024, 'f', 1, 64), ".0") + " GB"
}

// Facts asks podman, and holds the answer for a while: whoever opens the page does not wait for it.
// The error is a *Refusal, with Later when podman only does not answer now.
func (p *Podman) Facts(ctx context.Context) (Facts, error) {
	p.asking.Lock()
	defer p.asking.Unlock()
	if !p.asked.IsZero() && time.Since(p.asked) < factsHold {
		return p.facts, p.fault
	}
	p.facts, p.fault = p.ask(ctx)
	if ctx.Err() == nil { // else the one that asked went away, and podman may be well
		p.asked = time.Now()
	}
	return p.facts, p.fault
}

func (p *Podman) ask(ctx context.Context) (is Facts, err error) {
	if len(p.Command) == 0 {
		return is, &Refusal{Code: NotPossible, Message: "There is no podman on this computer."}
	}
	if _, err := exec.LookPath(p.Command[0]); err != nil {
		return is, &Refusal{Code: NotPossible, Message: "There is no podman on this computer."}
	}
	out, err := p.call(ctx, "info", "--format", "{{.Host.CPUs}} {{.Host.MemTotal}} {{.Host.CgroupControllers}}")
	if err != nil {
		// One that has never answered is as good as none: nobody waits for it. One that has can
		// come back.
		return is, &Refusal{Code: NotReached, Later: p.works, Message: "Podman does not answer: " + err.Error()}
	}
	p.works = true
	f := strings.SplitN(out+"  ", " ", 3)
	is.Cores, _ = strconv.Atoi(f[0])
	bytes, _ := strconv.ParseInt(f[1], 10, 64)
	is.MemoryMiB = int(bytes >> 20)
	can := strings.Fields(strings.Trim(f[2], "[] ")) // without root only what the system hands on to a person
	for _, what := range []string{"cpu", "memory", "pids"} {
		if !slices.Contains(can, what) {
			is.NotLimited = append(is.NotLimited, what)
		}
	}
	out, err = p.call(ctx, "image", "inspect", "--format", `{{.Id}} {{index .Labels "`+BoxLabel+`"}}`, p.Image)
	if err != nil && p.lacksImage(ctx, err) {
		return is, &Refusal{Code: NotPossible, Message: "Podman is here, but not the image of the agents. `make agent-image` builds it."}
	} else if err != nil {
		return is, &Refusal{Code: NotReached, Later: true, Message: "Podman does not answer: " + err.Error()}
	}
	id, label, _ := strings.Cut(out, " ")
	if label == "" {
		return is, &Refusal{Code: NotPossible, Message: "Podman is here, but the image of your agents is from before Agenity had boxes. `make agent-image` builds it anew."}
	}
	is.image = id
	return is, nil
}

// lacksImage says whether an image could not be looked at because it is not there. Podman has a code
// for that alone: 1. With a locked storage or a full disk it ends with another one, and the words
// differ from one podman to the next.
func (p *Podman) lacksImage(ctx context.Context, fault error) bool {
	ended := (*podmanEnded)(nil)
	if !errors.As(fault, &ended) {
		return false // it did not answer in time, and would not do so now
	}
	_, err := p.call(ctx, "image", "exists", p.Image)
	return errors.As(err, &ended) && ended.code == 1
}

// podmanEnded is a call that podman itself ended with a fault.
type podmanEnded struct {
	words string
	code  int
}

func (e *podmanEnded) Error() string { return e.words }

// call runs a short command of podman and returns what it printed.
func (p *Podman) call(ctx context.Context, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, askPodman)
	defer cancel()
	args = append(slices.Clone(p.Command[1:]), args...)
	cmd := exec.CommandContext(ctx, p.Command[0], args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true} // Ctrl-C at Agenity is not for it
	cmd.WaitDelay = time.Second
	var out, said strings.Builder
	cmd.Stdout, cmd.Stderr = &out, &said
	err := cmd.Run()
	switch {
	case ctx.Err() != nil:
		return "", errors.New("no answer in time")
	case err != nil:
		return "", &podmanEnded{cmp.Or(lastLine(said.String()), err.Error()), cmd.ProcessState.ExitCode()}
	}
	return strings.TrimSpace(out.String()), nil
}

func lastLine(text string) string {
	lines := strings.Split(strings.TrimSpace(text), "\n")
	last := strings.TrimPrefix(lines[len(lines)-1], "Error: ")
	return last[:min(len(last), 300)]
}

func (p *Podman) name(id string) string { return jobPrefix + p.Owner + "-" + id }

// arguments are those of `podman run` for a job.
func (p *Podman) arguments(is Facts, o Order) []string {
	limited := func(what string) bool { return !slices.Contains(is.NotLimited, what) }
	args := []string{"run", "--interactive", "--rm", "--name", p.name(o.ID), "--label", labelJobOf + "=" + p.Owner,
		"--pull", "never", "--log-driver", "none", "--network", "none", "--hostname", "box",
		"--http-proxy=false", // else podman puts those of Agenity in, and a password can be in them
		// No program of the change can get new rights: each step takes that from itself before it turns into one (box_linux.go).
		// With no-new-privileges here crun lays the rules of AppArmor for a container over its own ones, as
		// root on Ubuntu, and then no program of the box may end another one: what a step left would run on.
		"--cap-drop", "all",
		"--read-only", "--tmpfs", "/tmp:rw,exec,nosuid,nodev,size=" + strconv.Itoa(JobTmp) + "m", "--volume", JobFolder, "--workdir", JobFolder,
		"--stop-signal", "KILL", // the first process asks for no other one
		"--timeout", strconv.Itoa(max(int(o.EndsAfter/time.Second), 1)), // also when nobody is there any more who ends it
		"--entrypoint", JobProgram,
	}
	if limited("memory") {
		m := strconv.Itoa(o.MemoryMiB) + "m"
		// crun puts a container into a group below the one that systemd makes, with the same limit for both. Then
		// the outer one comes to it first, and in the box it looks as if the computer had no memory
		// left (box_linux.go). runc makes no such group and does not know this word.
		args = append(args, "--annotation", "run.oci.systemd.subgroup=")
		args = append(args, "--memory", m, "--memory-swap", m, "--shm-size", strconv.Itoa(max(o.MemoryMiB/4, 64))+"m") // the last one counts as memory
	}
	if limited("cpu") {
		args = append(args, "--cpus", strconv.Itoa(o.CPUs), "--cpu-shares", "256") // of 1024: Agenity and its agents go first
	}
	if limited("pids") {
		args = append(args, "--pids-limit", strconv.Itoa(jobPids))
	}
	if p.Flags != nil {
		args = append(args, p.Flags()...)
	}
	for _, name := range sortedKeys(o.Settings) {
		args = append(args, "--env", name) // the value comes from the environment of podman, where nobody else reads it
	}
	return append(append(args, is.image), o.Arguments...)
}

func sortedKeys(m map[string]string) (keys []string) {
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

// Start starts the container of a job. Whoever wants something of it takes its Line.
func (p *Podman) Start(ctx context.Context, o Order) (Status, error) {
	if err := cmp.Or(o.check(), p.Offers(ctx, o)); err != nil {
		return Status{}, err
	}
	is, err := p.Facts(ctx)
	if err != nil {
		return Status{}, err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if was := p.runs[o.ID]; was != nil {
		return was.now(), nil
	}
	args := append(slices.Clone(p.Command[1:]), p.arguments(is, o)...)
	job := &podmanJob{name: p.name(o.ID), over: make(chan struct{}), said: &lastBytes{most: 8000}, until: time.Now().Add(o.EndsAfter),
		status: Status{ID: o.ID, Name: o.Name, State: Starting, Runs: 1, Keeps: fmt.Sprintf("It can use up to %d processors, %s of memory and %s of disk.", o.CPUs, GB(o.MemoryMiB), GB(o.DiskMiB))}}
	job.cmd = exec.Command(p.Command[0], args...)
	job.cmd.Env = os.Environ()
	for name, value := range o.Settings {
		job.cmd.Env = append(job.cmd.Env, name+"="+value)
	}
	job.cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	job.cmd.Stderr = job.said
	job.cmd.WaitDelay = time.Second
	// Pipes of our own: those of exec are closed when the program ends, also when its last words
	// are not read yet.
	in, toIt, err := os.Pipe()
	if err != nil {
		return Status{}, err
	}
	fromIt, out, err := os.Pipe()
	if err != nil {
		_, _ = in.Close(), toIt.Close()
		return Status{}, err
	}
	job.cmd.Stdin, job.cmd.Stdout = in, out
	job.line = &stdio{r: fromIt, w: toIt}
	err = job.cmd.Start()
	_, _ = in.Close(), out.Close()
	if err != nil {
		_ = job.line.Close()
		return Status{}, &Refusal{Code: NotReached, Later: true, Message: "Podman could not be started: " + err.Error()}
	}
	if p.runs == nil {
		p.runs = map[string]*podmanJob{}
	}
	p.runs[o.ID] = job
	go p.follow(o.ID, job)
	return job.now(), nil
}

// follow waits for the end of a job, and removes what podman may have left of it.
func (p *Podman) follow(id string, job *podmanJob) {
	err := job.cmd.Wait()
	job.mu.Lock()
	s := &job.status
	code := job.cmd.ProcessState.ExitCode()
	switch {
	case job.stopped:
		s.State = Stopped
	case !time.Now().Before(job.until):
		s.State, s.Reason = Stopped, "Its time was up."
	case code == 125: // podman itself, and not the program
		s.State, s.Reason = Failed, "Podman could not start it: "+lastLine(job.said.String())
	case code < 0:
		s.State, s.Reason = Gone, fmt.Sprintf("Podman ended: %v.", err)
	default:
		s.State, s.ExitCode = Ended, &code
		if code == 137 {
			s.Reason = "Somebody ended it, or it needed more memory than it had."
		}
	}
	job.mu.Unlock()
	p.remove(job.name)
	_ = job.line.Close()
	close(job.over)
	time.AfterFunc(time.Hour, func() {
		p.mu.Lock()
		defer p.mu.Unlock()
		delete(p.runs, id)
	})
}

func (p *Podman) remove(name string) {
	// Not in the time of whoever asked: what is left over takes room until somebody finds it.
	_, _ = p.call(context.Background(), "rm", "--force", "--volumes", "--ignore", name)
}

func (j *podmanJob) now() Status {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.status
}

func (p *Podman) job(id string) *podmanJob {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.runs[id]
}

// Line is the way to the program in the container of a job: what it writes and reads.
func (p *Podman) Line(id string) (net.Conn, error) {
	job := p.job(id)
	if job == nil {
		return nil, ErrNotThere
	}
	return job.line, nil
}

func (p *Podman) State(ctx context.Context, id string, known Status) (Status, error) {
	job := p.job(id)
	if job == nil {
		return Status{}, ErrNotThere
	}
	if now := job.now(); !now.same(known) {
		return now, nil
	}
	select {
	case <-ctx.Done():
		return Status{}, ctx.Err()
	case <-job.over:
		return job.now(), nil
	}
}

// Stop ends a job. It comes back when nothing of it is left.
func (p *Podman) Stop(ctx context.Context, id string) error {
	job := p.job(id)
	if job == nil {
		return nil
	}
	job.mu.Lock()
	job.stopped = job.stopped || !job.status.State.Over()
	job.mu.Unlock()
	_ = job.line.Close() // then its first process ends, and with it all others
	select {
	case <-job.over:
		return nil
	case <-ctx.Done():
	case <-time.After(5 * time.Second):
	}
	p.remove(job.name)
	select {
	case <-job.over:
		return nil
	case <-time.After(5 * time.Second):
		_ = syscall.Kill(-job.cmd.Process.Pid, syscall.SIGKILL)
		return errors.New("podman does not end " + job.name)
	}
}

func (p *Podman) List(ctx context.Context) (all []Status, err error) {
	if len(p.Command) == 0 {
		return nil, nil
	}
	names, err := p.call(ctx, "ps", "--all", "--filter", "label="+labelJobOf+"="+p.Owner, "--format", "{{.Names}}")
	if err != nil {
		return nil, err
	}
	for _, name := range strings.Fields(names) {
		id, is := strings.CutPrefix(name, p.name(""))
		if !is {
			continue
		}
		one := Status{ID: id, State: Gone, Reason: "It is from an earlier run of Agenity."}
		if job := p.job(id); job != nil {
			one = job.now()
		}
		all = append(all, one)
	}
	return all, nil
}

// Sweep removes the jobs of an earlier Agenity: nobody has their line any more.
func (p *Podman) Sweep(ctx context.Context) error {
	all, err := p.List(ctx)
	for _, one := range all {
		if p.job(one.ID) == nil {
			p.remove(p.name(one.ID))
		}
	}
	return err
}

func (p *Podman) Log(_ context.Context, id string) (string, error) {
	job := p.job(id)
	if job == nil {
		return "", ErrNotThere
	}
	return job.said.String(), nil
}

// stdio is the standard input and output of a program as one connection.
type stdio struct {
	r, w *os.File
	once sync.Once
}

func (s *stdio) Read(b []byte) (int, error)  { return s.r.Read(b) }
func (s *stdio) Write(b []byte) (int, error) { return s.w.Write(b) }
func (s *stdio) Close() (err error) {
	s.once.Do(func() { err = errors.Join(s.w.Close(), s.r.Close()) })
	return err
}
func (s *stdio) LocalAddr() net.Addr  { return stdioAddr{} }
func (s *stdio) RemoteAddr() net.Addr { return stdioAddr{} }
func (s *stdio) SetDeadline(t time.Time) error {
	return errors.Join(s.r.SetDeadline(t), s.w.SetDeadline(t))
}
func (s *stdio) SetReadDeadline(t time.Time) error  { return s.r.SetReadDeadline(t) }
func (s *stdio) SetWriteDeadline(t time.Time) error { return s.w.SetWriteDeadline(t) }

// OwnStdio is that of this program, for the other end.
func OwnStdio() net.Conn { return &stdio{r: os.Stdin, w: os.Stdout} }

type stdioAddr struct{}

func (stdioAddr) Network() string { return "stdio" }
func (stdioAddr) String() string  { return "stdio" }

// lastBytes keeps the end of what is written.
type lastBytes struct {
	mu   sync.Mutex
	most int
	kept []byte
}

func (l *lastBytes) Write(b []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.kept = append(l.kept, b...)
	if over := len(l.kept) - l.most; over > l.most {
		l.kept = append([]byte(nil), l.kept[over:]...)
	}
	return len(b), nil
}

func (l *lastBytes) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return string(l.kept[max(0, len(l.kept)-l.most):])
}

var _ io.Writer = (*lastBytes)(nil)

// Forget makes it ask podman again, for tests.
func (p *Podman) Forget() {
	p.asking.Lock()
	defer p.asking.Unlock()
	p.asked = time.Time{}
}
