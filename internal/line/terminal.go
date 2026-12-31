package line

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"sync"
	"syscall"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/agenity-org/agenity/internal/ptyhost/session"
)

// Terminal is a program in a container, as the session that shows it sees it. It outlives the
// line: what the program prints meanwhile waits in the container, and what is typed waits here.
type Terminal struct {
	h        *Host
	id, name string
	start    *Command
	stop     context.CancelFunc
	kick     chan struct{} // there is something to send

	mu     sync.Mutex
	cond   *sync.Cond // for Read, and for whoever fills queue
	queue  []item
	queued int
	got    int64 // the output that came, counted from the start of the program
	onSize func(rows, cols uint16)

	typedAt int64    // where waits begins
	waits   [][]byte // typed, and the program has not got it yet
	waiting int
	known   bool // typedAt is that of the program
	size    size // that somebody asked for here
	resized bool // the program does not know it yet
	signals []syscall.Signal
	up      bool

	ended bool
	how   ended
	done  chan struct{}
}

// item is a piece of output, or a size that the output behind it was made for.
type item struct {
	text []byte
	size *size
}

const (
	mostQueued  = 1 << 20
	mostWaiting = 1 << 20
)

var _ session.Program = (*Terminal)(nil)

// Terminal is the program called name in a container. With start it is started when there is
// none yet. Nothing waits for the line: until it is there the program has printed nothing.
func (h *Host) Terminal(id, name string, start *Command) *Terminal {
	ctx, stop := context.WithCancel(context.Background())
	t := &Terminal{h: h, id: id, name: name, start: start, stop: stop, kick: make(chan struct{}, 1), done: make(chan struct{})}
	t.cond = sync.NewCond(&t.mu)
	go t.run(ctx)
	return t
}

// Session starts a command in a terminal of a container and returns its session. It is what
// session.New is for a program beside Agenity.
func (h *Host) Session(id, name string, spec session.Spec) (*session.Session, error) {
	if len(spec.Command) == 0 {
		return nil, errors.New("line: there is no command")
	}
	t := h.Terminal(id, name, &Command{Argv: spec.Command, Env: spec.Env, Dir: spec.Cwd, Rows: spec.Rows, Cols: spec.Cols})
	return session.Of(name, t, spec), nil
}

func (t *Terminal) run(ctx context.Context) {
	for ctx.Err() == nil {
		conn, err := t.h.Await(ctx, t.id)
		if err != nil {
			t.finish(ended{Code: -1, Error: err.Error()})
			return
		}
		var no *Refusal
		if err := t.follow(ctx, conn); errors.As(err, &no) {
			t.finish(ended{Code: -1, Error: no.Why})
			return
		} else if err == nil {
			return // it has ended
		}
		select { // the host may not have noticed yet that the line is gone
		case <-ctx.Done():
		case <-time.After(50 * time.Millisecond):
		}
	}
}

// follow is one line's part of the life of the program. It returns nil when that has ended.
func (t *Terminal) follow(ctx context.Context, conn ssh.Conn) error {
	t.mu.Lock()
	from := t.got
	t.mu.Unlock()
	ch, reqs, err := openChannel(conn, terminals, attach{Name: t.name, Start: t.start, From: from})
	if err != nil {
		return err
	}
	go ssh.DiscardRequests(reqs)
	defer ch.Close()
	defer context.AfterFunc(ctx, func() { _ = ch.Close() })()
	f := frames(ch)
	kind, b, err := f.next()
	var g greeting
	if err != nil {
		return err
	} else if kind != hello || json.Unmarshal(b, &g) != nil || g.Typed < 0 {
		return errOdd
	}
	t.greeted(g.Typed)
	gone := make(chan struct{})
	defer func() {
		close(gone)
		t.mu.Lock()
		t.up = false
		t.mu.Unlock()
	}()
	go func() {
		if t.type_(f, g.Typed, gone) != nil {
			_ = ch.Close()
		}
	}()
	for {
		kind, b, err := f.next()
		if err != nil {
			return err
		}
		switch kind {
		case output:
			at, text, err := placeOf(b)
			if err != nil {
				return err
			}
			t.printed(at, text)
		case sized:
			var s size
			if json.Unmarshal(b, &s) == nil && s.Rows > 0 && s.Cols > 0 {
				t.put(item{size: &s})
			}
		case typed:
			at, _, err := placeOf(b)
			if err != nil {
				return err
			}
			t.arrived(at)
		case over:
			var e ended
			_ = json.Unmarshal(b, &e)
			_ = f.send(enough)
			t.finish(e)
			return nil
		}
	}
}

// greeted takes over what the program has got: an Agenity that was started anew begins there.
func (t *Terminal) greeted(at int64) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if !t.known {
		t.typedAt, t.known = at, true
	}
	t.arrivedLocked(at)
	t.up, t.resized = true, t.size.Rows > 0
}

func (t *Terminal) arrived(at int64) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.arrivedLocked(at)
}

// arrivedLocked forgets what the program has got.
func (t *Terminal) arrivedLocked(at int64) {
	for len(t.waits) > 0 && at > t.typedAt {
		n := int(min(at-t.typedAt, int64(len(t.waits[0]))))
		t.waits[0] = t.waits[0][n:]
		t.typedAt, t.waiting = t.typedAt+int64(n), t.waiting-n
		if len(t.waits[0]) == 0 {
			t.waits = t.waits[1:]
		}
	}
}

// type_ sends what is typed from the place at on, and sizes and signals, until the line is gone.
func (t *Terminal) type_(f *framed, at int64, gone <-chan struct{}) error {
	for {
		t.mu.Lock()
		begin, all := t.typedAt, slices.Clone(t.waits)
		s, resized, signals := t.size, t.resized, t.signals
		t.resized, t.signals = false, nil
		t.mu.Unlock()
		at = max(at, begin)
		if resized {
			if err := f.sendJSON(resize, s); err != nil {
				return err
			}
		}
		for _, one := range all { // each as it was typed: an Enter behind a text is not a part of it
			if skip := at - begin; skip < int64(len(one)) {
				if err := f.sendAt(input, at, one[max(skip, 0):]); err != nil {
					return err
				}
				at = begin + int64(len(one))
			}
			begin += int64(len(one))
		}
		for _, sig := range signals {
			if err := f.send(signal, []byte(strconv.Itoa(int(sig)))); err != nil {
				return err
			}
			if sig == syscall.SIGKILL {
				t.finish(ended{Code: 128 + int(sig)})
			}
		}
		select {
		case <-gone:
			return nil
		case <-t.kick:
		}
	}
}

func (t *Terminal) kicked() {
	select {
	case t.kick <- struct{}{}:
	default:
	}
}

func (t *Terminal) printed(at int64, text []byte) {
	t.mu.Lock()
	missing := at - t.got
	t.mu.Unlock()
	if missing < 0 { // it was here already
		if -missing >= int64(len(text)) {
			return
		}
		at, text = at-missing, text[-missing:]
	} else if missing > 0 {
		t.put(item{text: fmt.Appendf(nil, "\r\n[Agenity: the line was away for long, and %d bytes of output are missing here]\r\n", missing)})
	}
	t.put(item{text: text})
	t.mu.Lock()
	t.got = at + int64(len(text))
	t.mu.Unlock()
}

// put waits while much is queued, so that the container waits too.
func (t *Terminal) put(i item) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for t.queued > mostQueued && !t.ended {
		t.cond.Wait()
	}
	t.queue, t.queued = append(t.queue, i), t.queued+len(i.text)
	t.cond.Broadcast()
}

func (t *Terminal) finish(e ended) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.ended {
		return
	}
	t.ended, t.how = true, e
	t.stop()
	close(t.done)
	t.cond.Broadcast()
}

// Say puts a line of Agenity itself on the screen, such as what the container waits for.
func (t *Terminal) Say(text string) { t.put(item{text: []byte("\x1b[2m" + text + "\x1b[0m\r\n")}) }

// Fail ends a program that never came to be, or that is gone with its computer. The screen says why.
func (t *Terminal) Fail(why string) {
	t.Say(why)
	t.finish(ended{Code: -1, Error: why})
}

// Leave lets the program go on without Agenity, which ends.
func (t *Terminal) Leave() { t.finish(ended{Code: -1, Error: "Agenity has ended"}) }

// OnSize is told of the size that the program has when Agenity did not give it that itself.
// It is called by Read, in its place between the output.
func (t *Terminal) OnSize(f func(rows, cols uint16)) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.onSize = f
}

func (t *Terminal) Read(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for {
		for len(t.queue) == 0 {
			if t.ended {
				return 0, io.EOF
			}
			t.cond.Wait()
		}
		first := &t.queue[0]
		if first.size != nil {
			s, tell := *first.size, t.onSize
			t.queue = t.queue[1:]
			if tell != nil && t.size.Rows == 0 {
				t.mu.Unlock()
				tell(s.Rows, s.Cols)
				t.mu.Lock()
			}
			continue
		}
		n := copy(p, first.text)
		first.text = first.text[n:]
		if len(first.text) == 0 {
			t.queue = t.queue[1:]
		}
		t.queued -= n
		t.cond.Broadcast()
		return n, nil
	}
}

var errFull = errors.New("the line to the computer is away, and no more can be typed until it is back")

func (t *Terminal) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	switch {
	case t.ended:
		return 0, session.ErrClosed
	case t.waiting+len(p) > mostWaiting:
		return 0, errFull
	case len(p) == 0:
		return 0, nil
	}
	t.waits, t.waiting = append(t.waits, slices.Clone(p)), t.waiting+len(p)
	t.kicked()
	return len(p), nil
}

func (t *Terminal) Resize(rows, cols uint16) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.size, t.resized = size{rows, cols}, true
	t.kicked()
	return nil
}

// Signal reaches the program over the line. Without one, and after a SIGKILL, it only ends
// here: whoever stops an agent also takes its container away.
func (t *Terminal) Signal(sig syscall.Signal) error {
	t.mu.Lock()
	up := t.up
	if up {
		t.signals = append(t.signals, sig)
		t.kicked()
	}
	t.mu.Unlock()
	switch end := func() { t.finish(ended{Code: 128 + int(sig)}) }; {
	case !up && (sig == syscall.SIGKILL || sig == syscall.SIGTERM):
		end()
	case sig == syscall.SIGKILL: // type_ says it when it is sent
		time.AfterFunc(3*time.Second, end)
	}
	return nil
}

func (t *Terminal) PID() int { return 0 }

func (t *Terminal) Wait() error {
	<-t.done
	return t.how.err()
}

func (t *Terminal) ExitCode() int {
	<-t.done
	return t.how.Code
}

// Killed is whether a signal ended the program, and not Agenity: its container was still there and
// said so. It waits for the end.
func (t *Terminal) Killed() bool {
	<-t.done
	return t.how.Code == -1 && t.how.Error == ""
}

// Why is what kept the program from running, or took it away with its computer. It is "" when the
// program ended with a code or by a signal. It waits for the end.
func (t *Terminal) Why() string {
	<-t.done
	return t.how.Error
}

func (t *Terminal) Close() error { return nil }
