package session

import (
	"bytes"
	"cmp"
	"errors"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/creack/pty"
)

// DefaultRingBytes is the per-session replay-buffer capacity used when a
// caller leaves [Spec.RingBytes] zero. The default is sized so a freshly-
// attaching client (the canonical "close laptop, open phone" multi-device
// handoff path documented in products/sandbox/docs/user-journey.md
// Scene 6) replays a meaningful slice of the recent terminal context
// rather than just the last screen.
//
// History: pre-TBD-V22 (#1986 F1, 2026-05-20) this was a hardcoded
// 256 KiB literal, which on a real Plan-mode / file-listing / multi-turn
// agent session rolls in well under a minute — the multi-device replay
// claim in user-journey.md was unbacked. The default is now 1 MiB
// (1_048_576) — enough for several minutes of typical agent output, and
// trivially small against the per-Sandbox pty-server Pod memory budget
// (one ring per live PTY; ten concurrent sessions consume 10 MiB).
//
// Operators may override via the SANDBOX_RING_BUFFER_BYTES env var read
// in [LoadDefaultRingBytesFromEnv] at pty-server startup. The package
// also exposes the package-level variable directly so tests can set it
// without going through env. The HARD upper bound (16 MiB) exists to
// stop a misconfigured operator from making a single ring dominate the
// pty-server Pod's memory; values above the bound are clamped + logged
// (see [LoadDefaultRingBytesFromEnv]).
var DefaultRingBytes = 1 << 20 // 1 MiB

// MaxRingBytes is the hard ceiling enforced by [LoadDefaultRingBytesFromEnv].
// Per-Pod memory budget rationale: at 16 MiB × 10 concurrent sessions = 160
// MiB worst-case, still well under typical Sandbox Pod memory limits
// (architecture.md §1 sizing). Operators wanting larger replay windows
// should instead persist conversation history via the agent's own
// `--continue` flag (user-journey.md Scene 6 "Pod restart" row), not
// inflate the in-memory ring.
const MaxRingBytes = 16 << 20 // 16 MiB

// LoadDefaultRingBytesFromEnv reads SANDBOX_RING_BUFFER_BYTES and, when
// set to a positive integer, updates [DefaultRingBytes]. Empty / non-
// integer / non-positive values leave the default unchanged. Values
// above [MaxRingBytes] are clamped (and the clamp is announced to the
// caller via the returned (effective, clamped) tuple so the pty-server
// can log the decision at startup).
//
// Called once from cmd/pty-server/main.go on process start; safe to
// call again from tests via t.Setenv + this function.
func LoadDefaultRingBytesFromEnv() (effective int, clamped bool) {
	raw := strings.TrimSpace(os.Getenv("SANDBOX_RING_BUFFER_BYTES"))
	if raw == "" {
		return DefaultRingBytes, false
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n <= 0 {
		return DefaultRingBytes, false
	}
	if n > MaxRingBytes {
		DefaultRingBytes = MaxRingBytes
		return MaxRingBytes, true
	}
	DefaultRingBytes = n
	return n, false
}

// ErrClosed indicates the Session has already exited (graceful or
// forced) and no further writes / signals / resizes will succeed.
var ErrClosed = errors.New("session: closed")

// Subscriber receives a copy of every PTY stdout chunk after attach.
// The Session writes the chunk to Ch; if Ch is full the Session drops
// the chunk for THAT subscriber only (slow consumers do not stall the
// PTY read loop or the other consumers). The Done channel is closed
// when the Session exits, signalling subscribers to wind down.
//
// Resized says that the terminal may have another size now.
type Subscriber struct {
	Ch      chan []byte
	Done    chan struct{}
	Resized chan struct{}
}

// Session is one PTY + one child process + N concurrent subscribers.
//
// Lifecycle:
//
//	NewSession -> Start -> (Subscribe / Write / Resize / Signal) ... -> Close
//
// Subscribe replays the ring buffer to the new subscriber, then joins
// it to the live fan-out. Close sends SIGTERM, waits gracefully for
// up to 5 s, then SIGKILLs (per architecture.md §2 "graceful stop,
// then SIGKILL").
type Session struct {
	ID        string
	CreatedAt time.Time

	program Program
	ring    *RingBuffer

	mu          sync.Mutex
	subscribers map[*Subscriber]struct{}
	closed      bool
	done        chan struct{}
	// readDone is closed by readLoop when it has drained the PTY master
	// and observed EOF/EIO. waitLoop waits on this (with a safety
	// deadline) before closing the master so a fast-exiting child's
	// tail output (#363) isn't lost to a race between cmd.Wait()
	// returning and the readLoop scheduler waking up.
	readDone chan struct{}
	exitErr  error

	// writeMu serializes all PTY stdin writes so operator keystrokes and
	// shepherd/MCP injections never interleave at the byte level.
	writeMu sync.Mutex
	// lastOperatorWrite records when the operator last sent keystrokes.
	// Used by callers (e.g. send_to_session) to implement a typing-skip
	// delay (FOUNDER_TYPING_SKIP_SECONDS) before injecting coach messages.
	lastOperatorWrite time.Time
	lastEnter         time.Time // whoever pressed it; see AfterEnter

	lastTurn chan struct{} // see Turn; under mu
	keys     sync.Mutex    // see Hold

	// told is closed when somebody has given the agent something to do.
	told     chan struct{}
	tellOnce sync.Once
	starting atomic.Bool // see Starting
	heard    atomic.Bool // see Heard
}

// Turn gives a message its place behind those that came before it. It may be typed when
// before is closed, and then done has to be called, also when nothing was typed.
func (s *Session) Turn() (before <-chan struct{}, done func()) {
	mine := make(chan struct{})
	s.mu.Lock()
	defer s.mu.Unlock()
	last := s.lastTurn
	if last == nil {
		last = make(chan struct{})
		close(last)
	}
	s.lastTurn = mine
	return last, func() { close(mine) }
}

// Tell says that somebody has given the agent something to do. A person who
// presses Enter does so by Write; whoever injects the words of somebody calls it.
func (s *Session) Tell() {
	s.heard.Store(true)
	s.tellOnce.Do(func() { close(s.told) })
}

// Told is closed once that has happened.
func (s *Session) Told() <-chan struct{} { return s.told }

// Starting says whether the program is still asking its first questions. Then the
// Enter of a person answers one of them, and gives the agent nothing to do.
func (s *Session) Starting(yes bool) { s.starting.Store(yes) }

// Heard says whether anything came from outside, be it a key or a message.
func (s *Session) Heard() bool { return s.heard.Load() }

// Spec describes how to spawn the agent process inside the PTY.
type Spec struct {
	// Command is argv. Command[0] is the binary, the rest are args.
	Command []string
	// Env is the full environment for the child. nil = inherit
	// pty-server's os.Environ().
	Env []string
	// Cwd is the child's working directory. "" = inherit.
	Cwd string
	// Rows / Cols seed the initial PTY size; the browser sends
	// SIGWINCH-triggering Resize() calls once it knows its viewport.
	Rows uint16
	Cols uint16
	// RingBytes is the replay buffer size in bytes. Zero ⇒
	// [DefaultRingBytes] (1 MiB, overridable via
	// SANDBOX_RING_BUFFER_BYTES at pty-server startup). The buffer
	// holds the trailing tail of PTY stdout for replay on new client
	// attach — see products/sandbox/docs/user-journey.md Scene 6
	// "Mobile handoff".
	RingBytes int
	// After is by how many steps of nice(2) the program, and all that it starts, comes after
	// this process when both want the processor. 0: it has the same priority. Only on Linux.
	After int
}

// Program is what runs in the terminal of a session: a child of this process (New), or a
// program on another computer whose terminal comes over a line (Of).
type Program interface {
	// Read gives what it prints, and an error when it has ended and all of that was read.
	// Write types.
	io.ReadWriteCloser
	Resize(rows, cols uint16) error
	Signal(sig syscall.Signal) error
	// PID is 0 when it runs on another computer.
	PID() int
	// Wait returns when it has ended, with the error of that. Several can wait.
	Wait() error
	// ExitCode waits for that too.
	ExitCode() int
}

// child is a program that this process started.
type child struct {
	*os.File
	cmd  *exec.Cmd
	wait func() error // cmd.Wait, for each who asks
}

func (c child) Resize(rows, cols uint16) error {
	return pty.Setsize(c.File, &pty.Winsize{Rows: rows, Cols: cols})
}

// Signal reaches the whole process group, so children
// spawned by the agent (e.g. shell tools) also receive the
// signal. The PTY allocated by creack/pty is the controlling
// terminal, so pid == pgid.
func (c child) Signal(sig syscall.Signal) error { return syscall.Kill(-c.cmd.Process.Pid, sig) }
func (c child) PID() int                        { return c.cmd.Process.Pid }
func (c child) Wait() error                     { return c.wait() }
func (c child) ExitCode() int {
	_ = c.wait()
	return c.cmd.ProcessState.ExitCode()
}

// New spawns the command in a fresh PTY and returns a started
// Session. The PTY read loop runs in its own goroutine; subscribers
// can be added immediately.
func New(id string, spec Spec) (*Session, error) {
	program, err := Start(&spec)
	if err != nil {
		return nil, err
	}
	return Of(id, program, spec), nil
}

// Start starts the command in a terminal of its own, for who wants to read it before a session does.
func Start(spec *Spec) (Program, error) {
	if len(spec.Command) == 0 {
		return nil, errors.New("session: empty Command")
	}
	spec.Rows, spec.Cols = cmp.Or(spec.Rows, 24), cmp.Or(spec.Cols, 80)

	cmd := exec.Command(spec.Command[0], spec.Command[1:]...)
	if spec.Env != nil {
		cmd.Env = spec.Env
	} else {
		cmd.Env = os.Environ()
	}
	if spec.Cwd != "" {
		cmd.Dir = spec.Cwd
	}

	var f *os.File
	start := func() (err error) {
		f, err = pty.StartWithSize(cmd, &pty.Winsize{Rows: spec.Rows, Cols: spec.Cols})
		return err
	}
	var err error
	if spec.After > 0 {
		err = after(spec.After, start)
	} else {
		err = start()
	}
	if err != nil {
		return nil, err
	}
	return child{f, cmd, sync.OnceValue(cmd.Wait)}, nil
}

// Of is the session of a program that runs already. Of spec only the size and RingBytes count.
func Of(id string, program Program, spec Spec) *Session {
	s := &Session{
		ID:          id,
		CreatedAt:   time.Now().UTC(),
		program:     program,
		ring:        NewRingBuffer(cmp.Or(spec.RingBytes, DefaultRingBytes)),
		subscribers: make(map[*Subscriber]struct{}),
		done:        make(chan struct{}),
		readDone:    make(chan struct{}),
		told:        make(chan struct{}),
	}

	s.ring.Resize(cmp.Or(spec.Rows, 24), cmp.Or(spec.Cols, 80))
	if far, ok := program.(interface{ OnSize(func(rows, cols uint16)) }); ok {
		far.OnSize(s.hasSize)
	}

	go s.readLoop()
	go s.waitLoop()

	return s
}

// readLoop drains the PTY master fd, mirrors every chunk into the
// ring buffer, and fans the chunk out to every live subscriber. It
// exits when the PTY is closed (typically: child exited and Wait()
// returned).
func (s *Session) readLoop() {
	defer close(s.readDone)
	buf := make([]byte, 32*1024)
	for {
		n, err := s.program.Read(buf)
		if n > 0 {
			chunk := make([]byte, n)
			copy(chunk, buf[:n])
			_, _ = s.ring.Write(chunk)
			s.fanout(chunk)
		}
		if err != nil {
			return
		}
	}
}

// waitLoop reaps the child process. When the child exits we wait for
// the readLoop to drain remaining buffered bytes from the PTY master
// (kernel auto-closes the slave on child exit → master Read returns
// remaining bytes then EIO), close the master, mark the Session
// closed, and signal all subscribers via Done.
//
// #363 — pre-fix waitLoop closed the master immediately after
// cmd.Wait() returned, racing the readLoop's drain of buffered tail
// output. Fast-exiting children ("printf marker; exit 42") could lose
// the tail entirely because Read returned -1 on the freshly-closed fd
// before the buffered bytes were delivered to the ring buffer.
// CI flake at ~27% in the runtime suite under -race; deterministic
// in PR #375's build.
func (s *Session) waitLoop() {
	err := s.program.Wait()
	// Wait for readLoop to drain the PTY master naturally. The
	// kernel closes the slave when the child process exits, which
	// causes master Read to return remaining buffered bytes then
	// EIO/EOF. Cap the wait at 2s as a safety net so a
	// pathological PTY (e.g. detached child still holding slave
	// open) can't hang the session reap.
	select {
	case <-s.readDone:
	case <-time.After(2 * time.Second):
	}
	s.mu.Lock()
	if !s.closed {
		s.closed = true
		s.exitErr = err
		_ = s.program.Close()
		close(s.done)
		for sub := range s.subscribers {
			close(sub.Done)
		}
	}
	s.mu.Unlock()
}

func (s *Session) fanout(chunk []byte) {
	s.mu.Lock()
	subs := make([]*Subscriber, 0, len(s.subscribers))
	for sub := range s.subscribers {
		subs = append(subs, sub)
	}
	s.mu.Unlock()
	for _, sub := range subs {
		select {
		case sub.Ch <- chunk:
		default:
			// Slow consumer: drop for this subscriber only;
			// the PTY-side and other consumers are unaffected.
		}
	}
}

// RingSnapshot returns the current ring-buffer snapshot — the
// trailing tail of PTY stdout/stderr the agent has produced so far.
// #363.
func (s *Session) RingSnapshot() []byte {
	if s.ring == nil {
		return nil
	}
	return s.ring.Snapshot()
}

// OutputSince returns the output after its first `from` bytes, and where it begins. That
// is another place than from when the session does not have that output (any more).
func (s *Session) OutputSince(from int64) ([]byte, int64) {
	return s.ring.Since(from)
}

// PartsSince is OutputSince, cut where the size of the terminal changed: what was made for
// one size cannot be read in a terminal of another. The last part has the size of now.
func (s *Session) PartsSince(from int64) ([]Part, int64) {
	return s.ring.Parts(from)
}

// Subscribe registers a new fan-out consumer. The returned Subscriber
// receives every PTY stdout chunk that arrives AFTER subscribe time;
// the second return value is a snapshot of the ring (call replay
// first, then loop on Ch).
func (s *Session) Subscribe(bufferDepth int) (*Subscriber, []byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil, nil, ErrClosed
	}
	if bufferDepth <= 0 {
		bufferDepth = 64
	}
	sub := &Subscriber{
		Ch:      make(chan []byte, bufferDepth),
		Done:    make(chan struct{}),
		Resized: make(chan struct{}, 1),
	}
	s.subscribers[sub] = struct{}{}
	return sub, s.ring.Snapshot(), nil
}

// Unsubscribe removes the subscriber from the fan-out set. Safe to
// call even after the Session has exited.
func (s *Session) Unsubscribe(sub *Subscriber) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.subscribers, sub)
}

// Hold keeps the keys of a person back until release is called, so that nothing comes
// between the parts of what is typed meanwhile. They are typed then, in their order.
func (s *Session) Hold() (release func()) {
	s.keys.Lock()
	return s.keys.Unlock
}

// Write forwards user keystrokes (raw bytes from the WS) to PTY stdin.
// writeMu is held for the duration so concurrent shepherd injections
// cannot interleave with operator keystrokes at the byte level.
func (s *Session) Write(p []byte) (int, error) {
	s.keys.Lock()
	defer s.keys.Unlock()
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return 0, ErrClosed
	}
	s.mu.Unlock()

	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	s.lastOperatorWrite = time.Now()
	s.heard.Store(true)
	if bytes.ContainsRune(p, '\r') && !s.starting.Load() {
		s.Tell()
	}
	return s.typeLocked(p)
}

func (s *Session) typeLocked(p []byte) (int, error) {
	n, err := s.program.Write(p)
	if bytes.ContainsRune(p, '\r') {
		s.lastEnter = time.Now()
	}
	return n, err
}

// LastEnter returns when Enter was pressed last, whoever did it.
func (s *Session) LastEnter() time.Time {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	return s.lastEnter
}

// AfterEnter waits until the last Enter is a moment ago. When a text comes right behind
// one, claude-code takes both for one pasted text and sends neither.
func (s *Session) AfterEnter() {
	const moment = 120 * time.Millisecond
	for {
		s.writeMu.Lock()
		rest := moment - time.Since(s.lastEnter)
		s.writeMu.Unlock()
		if rest <= 0 {
			return
		}
		time.Sleep(rest)
	}
}

// Inject writes bytes directly to PTY stdin as a programmatic injection
// (shepherd coach messages, system prompts, etc.). Unlike Write it does NOT
// update lastOperatorWrite. It respects the same writeMu so it never
// interleaves with operator keystrokes.
func (s *Session) Inject(p []byte) (int, error) {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return 0, ErrClosed
	}
	s.mu.Unlock()

	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	return s.typeLocked(p)
}

// LastOperatorWrite returns the time the operator last wrote keystrokes.
// Zero value means no operator input has been received yet.
func (s *Session) LastOperatorWrite() time.Time {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	return s.lastOperatorWrite
}

// Resize triggers SIGWINCH on the child by re-setting the PTY winsize
// (per architecture.md §1 / §2 "SIGWINCH on browser resize"). It is the size for all who
// look at the terminal, so each of them hears of it.
func (s *Session) Resize(rows, cols uint16) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return ErrClosed
	}
	// Before the child knows it: what it draws for the new size belongs behind it.
	s.sizeLocked(rows, cols)
	return s.program.Resize(rows, cols)
}

func (s *Session) sizeLocked(rows, cols uint16) {
	s.ring.Resize(rows, cols)
	for sub := range s.subscribers {
		select {
		case sub.Resized <- struct{}{}:
		default:
		}
	}
}

// hasSize notes the size of a program that ran before this session was made.
func (s *Session) hasSize(rows, cols uint16) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.closed {
		s.sizeLocked(rows, cols)
	}
}

// Rows is the height of the terminal, in lines.
func (s *Session) Rows() int {
	rows, _ := s.ring.Size()
	return int(rows)
}

// PID returns the spawned child process's PID, or 0 if the session
// has closed or never started.
func (s *Session) PID() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return 0
	}
	return s.program.PID()
}

// Signal delivers a UNIX signal to the child process group. The
// pty-server API accepts named INT / QUIT / TERM / KILL (the canonical
// "user-driven abort" set from architecture.md §2).
func (s *Session) Signal(sig syscall.Signal) error {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return ErrClosed
	}
	s.mu.Unlock()
	return s.program.Signal(sig)
}

// CloseWait is how long Close waits for the child after SIGTERM. Only tests change it.
var CloseWait = 5 * time.Second

// Close gracefully stops the child: SIGTERM, wait up to CloseWait, SIGKILL.
// Idempotent.
func (s *Session) Close() error {
	s.mu.Lock()
	already := s.closed
	s.mu.Unlock()
	if already {
		return nil
	}
	_ = s.Signal(syscall.SIGTERM)
	select {
	case <-s.done:
		return nil
	case <-time.After(CloseWait):
	}
	_ = s.Signal(syscall.SIGKILL)
	<-s.done
	return nil
}

// Done returns a channel closed when the session has exited.
func (s *Session) Done() <-chan struct{} { return s.done }

// ExitError is the process exit error after Wait, or nil if the
// session has not exited / exited successfully.
func (s *Session) ExitError() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.closed {
		return nil
	}
	return s.exitErr
}

// ExitCode returns the spawned child's exit code, or -1 if the session
// is still running. Returns 0 for clean exits and the actual code (or
// 128+signal) for failures.
func (s *Session) ExitCode() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.closed {
		return -1
	}
	return s.program.ExitCode()
}

// Compile-time assertion that *Session implements io.Writer for any
// future use that wants to push raw bytes (e.g. test fakes).
var _ io.Writer = (*Session)(nil)
