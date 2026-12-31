package line

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	mathrand "math/rand/v2"
	"net"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/coder/websocket"
	"golang.org/x/crypto/ssh"

	"github.com/agenity-org/agenity/internal/ptyhost/session"
)

// Guest is the end of the line in a container. It keeps the terminals and their output, also
// while there is no line, and connects again until Agenity does not know it any more.
type Guest struct {
	Door Door
	// Dial opens a connection to Agenity. Without it a WebSocket is opened to Door.To.
	Dial func(ctx context.Context) (net.Conn, error)
	// Key is that of this container. Without it Run makes one.
	Key ed25519.PrivateKey
	// At is where the programs in the container find Agenity, 127.0.0.1:9090 when it is empty.
	At string
	// Patience is how long it looks for its Agenity, 12 hours when it is 0. Then it ends, and
	// with it what the computer costs.
	Patience time.Duration
	// Starts can change a command before it is started. With it several containers can be one computer,
	// each with a home and an address of its own, as in a test.
	Starts func(*Command)
	// Arrive is that before its first line, 90 seconds when it is 0. Nothing has begun by then, and
	// its place tells why only of a container that has ended.
	Arrive time.Duration
	// Say writes a line into the log of the container.
	Say func(format string, args ...any)

	mu        sync.Mutex
	terminals map[string]*kept
	conn      ssh.Conn
	changed   chan struct{}
	starting  sync.Mutex
}

// kept is a terminal in the container.
type kept struct {
	sess *session.Session
	keys chan []byte // what is typed next

	mu    sync.Mutex
	got   int64       // the input that is in keys, or was
	shown ssh.Channel // to the Agenity that shows it now
}

// ErrRefused is the end of a container that Agenity does not know (any more).
var ErrRefused = errors.New("Agenity does not let this computer in")

// The pauses between two tries. Tests shorten them.
var (
	firstPause = time.Second
	mostPause  = 30 * time.Second
	refusals   = 3 // so often in a row Agenity has to say no
)

func (g *Guest) say(format string, args ...any) {
	if g.Say != nil {
		g.Say(format, args...)
	}
}

// Run holds the line until ctx ends or Agenity does not want the container any more. All
// programs that it started end with it.
func (g *Guest) Run(ctx context.Context) error {
	key := g.Key
	if key == nil {
		var err error
		if _, key, err = ed25519.GenerateKey(rand.Reader); err != nil {
			return err
		}
	}
	signer, err := ssh.NewSignerFromSigner(key)
	if err != nil {
		return err
	}
	g.mu.Lock()
	g.terminals, g.changed = map[string]*kept{}, make(chan struct{})
	g.mu.Unlock()
	at, err := net.Listen("tcp", first(g.At, "127.0.0.1:9090"))
	if err != nil {
		return err
	}
	defer at.Close()
	go g.forward(ctx, at)
	defer g.endAll()

	dial := g.Dial
	if dial == nil {
		dial = func(ctx context.Context) (net.Conn, error) { return Dial(ctx, g.Door.To) }
	}
	long := first(g.Patience, 12*time.Hour)
	patience, came := min(long, first(g.Arrive, 90*time.Second)), false
	pause, no, seen := firstPause, 0, time.Now()
	for {
		held, err := g.hold(ctx, dial, signer)
		switch {
		case ctx.Err() != nil:
			return ctx.Err()
		case held:
			pause, no, seen = firstPause, 0, time.Now()
			patience, came = long, true
			g.say("The line has ended (%v). It is opened again.", err)
		case errors.Is(err, ErrRefused), strings.Contains(err.Error(), "unable to authenticate"):
			if no++; no >= refusals {
				if errors.Is(err, ErrRefused) {
					return err // with what Agenity said
				}
				return ErrRefused
			}
			if no == 1 { // however long it was away: it says no more, or it is an end
				pause = firstPause
			}
			g.say("%v", err)
		default:
			no = 0
			g.say("There is no line: %v", err)
		}
		left := patience - time.Since(seen)
		if left <= 0 && !came {
			return fmt.Errorf("It did not reach its Agenity in %.0f seconds: %s", patience.Seconds(), unreached(err, g.Door.To))
		} else if left <= 0 {
			return fmt.Errorf("Agenity was not there for %s: %w", patience, err)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(min(left, time.Duration(float64(pause)*(0.7+0.6*mathrand.Float64())))): // not all at once after a restart
		}
		pause = min(pause*2, mostPause)
	}
}

// Dial opens a WebSocket for a line.
func Dial(ctx context.Context, to string) (net.Conn, error) {
	c, _, err := websocket.Dial(ctx, to, &websocket.DialOptions{CompressionMode: websocket.CompressionDisabled})
	if err != nil {
		return nil, err
	}
	return netConn(c), nil
}

// unreached says for people why no line came about. It is read outside of the container, and no
// error here has the token in it.
func unreached(err error, to string) string {
	at := Address(to)
	var name *net.DNSError
	var slow net.Error
	switch {
	case errors.As(err, &name) && name.IsNotFound:
		return fmt.Sprintf("nobody there knows the name %s", name.Name)
	case errors.As(err, &name):
		return fmt.Sprintf("the name %s could not be looked up (%v)", name.Name, name.Err)
	case errors.Is(err, syscall.ECONNREFUSED):
		return fmt.Sprintf("nobody listens at %s (connection refused)", at)
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &slow) && slow.Timeout():
		return fmt.Sprintf("%s does not answer, as when a rule of the network is in the way", at)
	}
	return fmt.Sprintf("%s: %v", at, err)
}

func first[T comparable](a, b T) T {
	var none T
	if a == none {
		return b
	}
	return a
}

// hold opens the line and holds it as long as it stands.
func (g *Guest) hold(ctx context.Context, dial func(context.Context) (net.Conn, error), key ssh.Signer) (held bool, err error) {
	conn, chans, reqs, why, err := knock(ctx, dial, g.Door, key)
	if err != nil {
		if why != "" { // Agenity says it when it does not let somebody in, and at no other time
			err = fmt.Errorf("%w: %s", ErrRefused, why)
		}
		return false, err
	}
	defer context.AfterFunc(ctx, func() { _ = conn.Close() })()
	done := make(chan struct{})
	defer close(done)
	go answerAlive(reqs)
	go keepAsking(conn, done)
	go g.serve(ctx, chans)
	g.say("The line to Agenity stands.")
	g.setConn(conn)
	err = conn.Wait()
	g.setConn(nil)
	return true, err
}

// knock opens a connection and the line on it. why is what Agenity says when it does not let
// the key in.
func knock(ctx context.Context, dial func(context.Context) (net.Conn, error), door Door, key ssh.Signer) (conn ssh.Conn, chans <-chan ssh.NewChannel, reqs <-chan *ssh.Request, why string, err error) {
	near, cancel := context.WithTimeout(ctx, 2*handshake)
	defer cancel()
	nc, err := dial(near)
	if err != nil {
		return nil, nil, nil, "", err
	}
	late := time.AfterFunc(handshake, func() { _ = nc.Close() })
	defer late.Stop()
	conn, chans, reqs, err = ssh.NewClientConn(nc, "agenity", &ssh.ClientConfig{
		User:          door.As,
		ClientVersion: "SSH-2.0-Agenity",
		Auth:          []ssh.AuthMethod{ssh.PublicKeys(key), ssh.Password(door.Token)},
		HostKeyCallback: func(_ string, _ net.Addr, key ssh.PublicKey) error {
			if ssh.FingerprintSHA256(key) != door.Key {
				return ErrSomebody
			}
			return nil
		},
		BannerCallback: func(message string) error { why = message; return nil },
	})
	if err != nil {
		_ = nc.Close()
	}
	return conn, chans, reqs, why, err
}

func (g *Guest) setConn(c ssh.Conn) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.conn = c
	close(g.changed)
	g.changed = make(chan struct{})
}

// forward carries what the programs in the container want of Agenity over the line. While
// there is none they wait for it a while: most give up at the first refusal.
func (g *Guest) forward(ctx context.Context, at net.Listener) {
	for {
		c, err := at.Accept()
		if err != nil {
			return
		}
		go func() {
			for end := time.After(time.Minute); ; {
				g.mu.Lock()
				conn, changed := g.conn, g.changed
				g.mu.Unlock()
				if conn != nil {
					if ch, reqs, err := openChannel(conn, home, nil); err == nil {
						go ssh.DiscardRequests(reqs)
						both(ch, c)
						return
					}
				}
				select {
				case <-ctx.Done():
				case <-end:
				case <-changed:
					continue
				}
				_ = c.Close()
				return
			}
		}()
	}
}

func (g *Guest) serve(ctx context.Context, chans <-chan ssh.NewChannel) {
	for one := range chans {
		switch one.ChannelType() {
		case terminals:
			go g.terminal(one)
		case commands:
			go g.command(ctx, one)
		default:
			_ = one.Reject(ssh.UnknownChannelType, "nobody knows this here")
		}
	}
}

// environment is that of the image and what is added. Of two values the last one counts.
func environment(more []string) []string { return append(os.Environ(), more...) }

// find is the terminal of a name, started when it is new.
func (g *Guest) find(a attach) (*kept, error) {
	g.starting.Lock() // two lines can ask for the same one
	defer g.starting.Unlock()
	g.mu.Lock()
	t := g.terminals[a.Name]
	g.mu.Unlock()
	if t != nil {
		return t, nil
	}
	if a.Start == nil {
		return nil, errors.New("the program does not run on the computer any more")
	}
	if g.Starts != nil {
		g.Starts(a.Start)
	}
	s, err := session.New(a.Name, session.Spec{
		Command: a.Start.Argv, Env: environment(a.Start.Env), Cwd: a.Start.Dir,
		Rows: a.Start.Rows, Cols: a.Start.Cols, RingBytes: session.MaxRingBytes,
	})
	if err != nil {
		return nil, fmt.Errorf("it could not be started: %w", err)
	}
	t = &kept{sess: s, keys: make(chan []byte, 4096)}
	go t.typeKeys()
	g.mu.Lock()
	g.terminals[a.Name] = t
	g.mu.Unlock()
	return t, nil
}

func (g *Guest) terminal(one ssh.NewChannel) {
	var a attach
	if json.Unmarshal(one.ExtraData(), &a) != nil || a.Name == "" {
		_ = one.Reject(ssh.ConnectionFailed, "which terminal?")
		return
	}
	t, err := g.find(a)
	if err != nil {
		_ = one.Reject(ssh.ConnectionFailed, err.Error())
		return
	}
	ch, reqs, err := one.Accept()
	if err != nil {
		return
	}
	defer ch.Close()
	go ssh.DiscardRequests(reqs)
	f := frames(ch)
	t.mu.Lock()
	if t.shown != nil {
		_ = t.shown.Close() // over a line that is broken, and nobody noticed
	}
	t.shown = ch
	got := t.got
	t.mu.Unlock()
	if f.sendJSON(hello, greeting{Typed: got}) != nil {
		return
	}
	gone, known := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(gone)
		t.take(f, ch, known)
	}()
	if t.show(f, a.From, gone) != nil {
		return
	}
	select { // the program has ended, and Agenity has to know it before it is forgotten
	case <-known:
		g.mu.Lock()
		delete(g.terminals, a.Name)
		g.mu.Unlock()
	case <-gone:
	}
}

// show sends the output from a place on, until the program has ended or the channel has.
func (t *kept) show(f *framed, from int64, gone <-chan struct{}) error {
	sub, _, err := t.sess.Subscribe(1) // it only says that there is output
	if err == nil {
		defer t.sess.Unsubscribe(sub)
	}
	done := t.sess.Done()
	next, early := from, true
	send := func() error {
		parts, at := t.sess.PartsSince(next)
		for _, part := range parts {
			if early && part.Rows > 0 {
				if err := f.sendJSON(sized, size{part.Rows, part.Cols}); err != nil {
					return err
				}
			}
			if err := f.sendAt(output, at, part.Output); err != nil {
				return err
			}
			at += int64(len(part.Output))
		}
		next, early = at, false
		return nil
	}
	for err == nil {
		if err := send(); err != nil {
			return err
		}
		select {
		case <-gone:
			return io.EOF
		case <-sub.Ch:
			continue
		case <-sub.Resized:
			continue
		case <-done:
		}
		break
	}
	if err := send(); err != nil { // its last words
		return err
	}
	e := ended{Code: t.sess.ExitCode()}
	return f.sendJSON(over, e)
}

// apart is the time between a text and the Enter behind it, and before the next text.
// claude-code takes what comes at once for one pasted text and sends nothing of it. On a
// line two that were typed one after the other can arrive together.
const apart = 120 * time.Millisecond

func (t *kept) typeKeys() {
	var last time.Time
	var enter bool
	for {
		select {
		case <-t.sess.Done():
			return
		case text := <-t.keys:
			now := bytes.ContainsRune(text, '\r')
			if now || enter {
				time.Sleep(apart - time.Since(last))
			}
			_, _ = t.sess.Write(text)
			last, enter = time.Now(), now
		}
	}
}

// take gives the program what comes over the channel.
func (t *kept) take(f *framed, ch ssh.Channel, known chan<- struct{}) {
	for {
		kind, b, err := f.next()
		if err != nil {
			return
		}
		switch kind {
		case input:
			at, text, err := placeOf(b)
			if err != nil {
				return
			}
			t.mu.Lock()
			if t.shown != ch { // another line has taken over
				t.mu.Unlock()
				return
			}
			if had := t.got - at; had > 0 { // it came before the line broke
				text = text[min(had, int64(len(text))):]
			} else {
				t.got = at
			}
			full := false
			if len(text) > 0 {
				select {
				case t.keys <- text:
					t.got += int64(len(text))
				default:
					full = true
				}
			}
			got := t.got
			t.mu.Unlock()
			if full { // the program reads nothing. Agenity keeps the text and comes with it again
				return
			}
			if f.send(typed, place(got)) != nil {
				return
			}
		case resize:
			var s size
			if json.Unmarshal(b, &s) == nil && s.Rows > 0 && s.Cols > 0 {
				_ = t.sess.Resize(s.Rows, s.Cols)
			}
		case signal:
			if n, err := strconv.Atoi(string(b)); err == nil {
				_ = t.sess.Signal(syscall.Signal(n))
			}
		case enough:
			close(known)
			return
		}
	}
}

// command runs a command without a terminal: its output is that of the channel.
func (g *Guest) command(ctx context.Context, one ssh.NewChannel) {
	var c Command
	if json.Unmarshal(one.ExtraData(), &c) != nil || len(c.Argv) == 0 {
		_ = one.Reject(ssh.ConnectionFailed, "which command?")
		return
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	if g.Starts != nil {
		g.Starts(&c)
	}
	cmd := exec.CommandContext(ctx, c.Argv[0], c.Argv[1:]...)
	cmd.Env, cmd.Dir, cmd.WaitDelay = environment(c.Env), c.Dir, 2*time.Second
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true} // what it started ends with it
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	ch, reqs, err := one.Accept()
	if err != nil {
		return
	}
	defer ch.Close()
	go func() {
		ssh.DiscardRequests(reqs)
		cancel() // Agenity does not wait for it any more
	}()
	cmd.Stdout, cmd.Stderr = ch, ch.Stderr()
	in, err := cmd.StdinPipe() // not ch itself: the end of the command would wait for that of ch
	if err == nil {
		err = cmd.Start()
	}
	if err == nil {
		go func() { _, _ = io.Copy(in, ch); _ = in.Close() }()
		err = cmd.Wait()
	}
	e := ended{}
	if err != nil {
		e = ended{Code: -1, Error: err.Error()}
		if cmd.ProcessState != nil && cmd.ProcessState.ExitCode() > 0 {
			e = ended{Code: cmd.ProcessState.ExitCode()}
		}
	}
	b, _ := json.Marshal(e)
	_, _ = ch.SendRequest("ended", false, b)
}

// endAll ends the programs, as somebody who stops an agent does.
func (g *Guest) endAll() {
	g.mu.Lock()
	all := g.terminals
	g.terminals = map[string]*kept{}
	g.mu.Unlock()
	var wait sync.WaitGroup
	for _, t := range all {
		wait.Go(func() { _ = t.sess.Close() })
	}
	wait.Wait()
}
