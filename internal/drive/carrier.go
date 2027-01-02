package drive

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/google/uuid"
)

// Carrier runs beside the program of an agent, in the terminal of the agent. It keeps each line
// that the program says until the log of Agenity has it, and starts the program again when that
// dies. What it does not know is what the lines mean.
type Carrier struct {
	Dir     string   // where it keeps the lines
	Command []string // the program, speaking over its input and output
	Env     []string // nil is that of the carrier

	// Instead is called when an Agenity that does not know the carrier types into the terminal.
	// The program has ended by then. What it returns ends the carrier.
	Instead func() error

	// First is done once before the program begins. When it does not work the program begins all the same, and Agenity hears why.
	First func(context.Context) error

	// Alone is how long a question of the program waits for an answer of Agenity. Then the carrier
	// allows it, for that one time: while Agenity is away nobody else can, and the agent would
	// stand still. 0 is never, for an agent that may not do all.
	Alone time.Duration

	// Apart: it runs in a container that no other agent has. That is the limit of what it may delete, and nobody is asked.
	Apart bool

	In  io.Reader // the terminal
	Out io.Writer

	store *store
	out   sync.Mutex

	// These two are those of the store: whoever sends waits for a line and for Agenity.
	mu      *sync.Mutex
	changed *sync.Cond

	from   int64 // the number of the next line to be sent
	begins int64 // counts how often somebody said where to begin
	sent   []int64
	flight int64 // bytes that were sent and have not arrived
	lines  map[int64]int64
	heard  bool // somebody listens
	run    string
	stdin  io.WriteCloser
	told   map[string]bool // true when the program has it, false while it waits for that
	tells  chan tell
	stops  bool
	older  bool
	proc   *os.Process
}

type tell struct {
	to      io.Writer
	run, id string
	text    []byte
}

// Tests change them.
var (
	windowSize     int64 = 4 << 20 // so much is on its way at most: less than the buffer of a line to another computer
	helloEach            = time.Second
	restartPause         = time.Second
	restartsMost         = 5 // within restartsIn
	restartsIn           = 10 * time.Minute
	stopPatience         = 5 * time.Second
	lastPatience         = 10 * time.Second // for Agenity to take the last lines
	errOlder             = errors.New("an earlier version of Agenity types here")
	knockOfAnOlder       = []byte("-knock taskID=")
)

// Run returns the code that the carrier ends with.
func (c *Carrier) Run(ctx context.Context) (int, error) {
	var err error
	if c.store, err = openStore(c.Dir); err != nil {
		return 1, fmt.Errorf("the folder for what the program says: %w", err)
	}
	defer c.store.close()
	c.mu, c.changed = &c.store.mu, c.store.changed
	c.lines, c.tells = map[int64]int64{}, make(chan tell, 256)
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	defer context.AfterFunc(ctx, func() {
		c.mu.Lock()
		c.stops = true
		c.changed.Broadcast()
		c.mu.Unlock()
		c.endProgram()
	})()

	go c.listen(cancel)
	go c.sayHello(ctx)
	go c.send(ctx)
	go c.giveOn()

	if c.First != nil {
		if err := c.First(ctx); err != nil && ctx.Err() == nil {
			for _, line := range strings.Split(err.Error(), "\n") { // as those of a program
				_ = c.store.add(lineErr, []byte(line))
			}
		}
	}
	code := c.keepRunning(ctx)
	c.mu.Lock()
	older := c.older
	c.mu.Unlock()
	if older {
		if c.Instead == nil {
			return 1, errOlder
		}
		return 1, c.Instead()
	}
	if ctx.Err() == nil {
		c.waitForLog()
	}
	return code, nil
}

func (c *Carrier) write(b []byte) {
	c.out.Lock()
	defer c.out.Unlock()
	_, _ = c.Out.Write(b) // when nobody is there any more, the terminal ends too
}

func (c *Carrier) sayHello(ctx context.Context) {
	for {
		c.mu.Lock()
		heard := c.heard
		c.mu.Unlock()
		if !heard {
			c.hello("")
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(helloEach):
		}
	}
}

// hello says who it is, how much it has and which program runs, "-" when none does. to is who has asked for that, "" when it says
// so by itself.
func (c *Carrier) hello(to string) {
	run := "-"
	c.mu.Lock()
	if c.proc != nil {
		run = c.run
	}
	c.mu.Unlock()
	c.write(frame("hello", c.store.id, c.store.newest(), frameVersion, run, to))
}

// listen takes what Agenity says until the terminal ends.
func (c *Carrier) listen(cancel func()) {
	defer cancel()
	var typed []byte
	in := &split{
		frame: c.hears,
		other: func(b []byte) { // nobody types here but one that does not know us
			typed = append(typed, b...)
			if bytes.Contains(typed, knockOfAnOlder) {
				c.mu.Lock()
				c.older, c.stops = true, true
				c.mu.Unlock()
				c.endProgram()
			}
			if len(typed) > 1<<10 {
				typed = append(typed[:0:0], typed[len(typed)-64:]...)
			}
		},
	}
	b := make([]byte, 64<<10)
	for {
		n, err := c.In.Read(b)
		_, _ = in.Write(b[:n])
		if err != nil {
			return
		}
		c.mu.Lock()
		older := c.older
		c.mu.Unlock()
		if older { // the rest is for the program that comes now
			runtime.Goexit()
		}
	}
}

func (c *Carrier) hears(verb string, rest []byte) {
	first, rest, _ := bytes.Cut(rest, []byte{' '})
	switch verb {
	case "who":
		c.hello(string(first))
	case "from":
		n, err := strconv.ParseInt(string(rest), 10, 64)
		if err != nil {
			return
		}
		if string(first) != c.store.id {
			n = 0
		}
		c.mu.Lock()
		c.heard, c.from, c.flight, c.lines = true, n+1, 0, map[int64]int64{}
		c.sent = nil
		c.begins++
		c.changed.Broadcast()
		c.mu.Unlock()
	case "got":
		n, err := strconv.ParseInt(string(first), 10, 64)
		if err != nil {
			return
		}
		c.mu.Lock()
		for len(c.sent) > 0 && c.sent[0] <= n {
			c.flight -= c.lines[c.sent[0]]
			delete(c.lines, c.sent[0])
			c.sent = c.sent[1:]
		}
		c.changed.Broadcast()
		c.mu.Unlock()
	case "kept":
		if n, err := strconv.ParseInt(string(first), 10, 64); err == nil {
			c.store.keeps(n)
		}
	case "tell":
		id, text, ok := bytes.Cut(rest, []byte{' '})
		if ok {
			c.gives(string(first), string(id), text)
		}
	case "again":
		c.mu.Lock()
		p, is := c.proc, string(first) == c.run
		c.mu.Unlock()
		if is && p != nil { // it did not answer, so nobody asks it
			killAll(p.Pid)
		}
	case "stop":
		c.mu.Lock()
		c.stops = true
		c.changed.Broadcast()
		c.mu.Unlock()
		go c.endProgram()
	}
}

// gives puts a line for the program into the queue. What it has got already is only said again.
func (c *Carrier) gives(run, id string, text []byte) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if run != c.run || c.stdin == nil { // it was for one that has ended
		return
	}
	if has, is := c.told[id]; is {
		if has {
			go c.write(frame("took", run, id))
		}
		return
	}
	c.told[id] = false
	select {
	case c.tells <- tell{to: c.stdin, run: run, id: id, text: append(bytes.Clone(text), '\n')}:
	default: // it reads nothing. Agenity ends it when it does not answer
		delete(c.told, id)
	}
}

// allowed is what the store has of an answer that the carrier gave.
type allowed struct {
	Run    string          `json:"run"`
	ID     json.RawMessage `json:"id"` // of the question
	Option string          `json:"option"`
}

// allows answers a question that nobody has answered, but for one that only a person may answer. This is all that the carrier
// knows of ACP.
func (c *Carrier) allows(run string, question []byte) {
	var m message
	var p permission
	if json.Unmarshal(question, &m) != nil || m.Method != askingFor || !fits(m.Params, &p) {
		return
	}
	once := slices.IndexFunc(p.Options, func(o offered) bool { return o.Kind == allowOnce })
	here, _ := os.Getwd()
	if once < 0 || !c.Apart && ForPerson(p.Tool.tool(), here) {
		return
	}
	id := replyTo(m.ID)
	c.mu.Lock()
	_, answered := c.told[id]
	if answered || run != c.run || c.stdin == nil {
		c.mu.Unlock()
		return
	}
	c.told[id] = false
	to := c.stdin
	c.mu.Unlock()
	a := allowed{Run: run, ID: m.ID, Option: p.Options[once].ID}
	if c.store.add(lineAlone, line(a)) == nil { // first what it does, and then it does it
		c.tells <- tell{to: to, run: run, id: id, text: append(answerTo(m.ID, a.Option), '\n')}
	}
}

// giveOn writes to the program: it may read slowly, and the terminal must not wait for that.
func (c *Carrier) giveOn() {
	for t := range c.tells {
		if _, err := t.to.Write(t.text); err != nil {
			continue // it has ended
		}
		c.mu.Lock()
		if t.run == c.run {
			c.told[t.id] = true
		}
		c.mu.Unlock()
		c.write(frame("took", t.run, t.id))
	}
}

// send sends the lines of the store, one after the other.
func (c *Carrier) send(ctx context.Context) {
	in := &lines{s: c.store}
	defer in.close()
	var begins int64
	for {
		c.mu.Lock()
		for ctx.Err() == nil && begins == c.begins && (c.flight >= windowSize || c.store.last < in.next) {
			c.changed.Wait() // Run wakes it when ctx ends
		}
		if ctx.Err() != nil {
			c.mu.Unlock()
			return
		}
		if begins != c.begins {
			begins = c.begins
			in.seek(c.from)
			c.mu.Unlock()
			continue
		}
		c.mu.Unlock()
		n, text, err := in.read()
		if err != nil {
			select { // it was deleted just now, or the disk does not answer
			case <-ctx.Done():
			case <-time.After(100 * time.Millisecond):
			}
			continue
		}
		c.mu.Lock()
		if c.begins != begins {
			c.mu.Unlock()
			continue
		}
		c.sent = append(c.sent, n)
		c.lines[n] = int64(len(text))
		c.flight += int64(len(text))
		c.mu.Unlock()
		c.write(lineFrame(n, text))
	}
}

// waitForLog gives Agenity the time to take the last lines. What it does not take stays in the
// store for the next start.
func (c *Carrier) waitForLog() {
	end := time.Now().Add(lastPatience)
	for time.Now().Before(end) {
		c.mu.Lock()
		done := c.store.kept >= c.store.last
		c.mu.Unlock()
		if done {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// ─── the program ─────────────────────────────────────────────────

// keepRunning starts the program, and again when it has died, until somebody stops it or it has
// died too often.
func (c *Carrier) keepRunning(ctx context.Context) (code int) {
	var died []time.Time
	for {
		began := time.Now()
		var started bool
		code, started = c.runOnce()
		c.mu.Lock()
		stops := c.stops
		c.mu.Unlock()
		if stops || ctx.Err() != nil {
			return 0
		} else if !started { // it is not there, and will not be there the next time
			return code
		}
		died = append(died, time.Now())
		for len(died) > 0 && time.Since(died[0]) > restartsIn {
			died = died[1:]
		}
		if len(died) > restartsMost {
			return max(code, 1)
		}
		pause := restartPause << (len(died) - 1)
		if time.Since(began) > time.Minute {
			pause = 0
		}
		select {
		case <-ctx.Done():
			return 0
		case <-time.After(pause):
		}
	}
}

// runOnce starts the program and returns when it has ended and all that it said is stored.
func (c *Carrier) runOnce() (code int, started bool) {
	runtime.LockOSThread() // the program ends with the thread that has started it, see withParent
	defer runtime.UnlockOSThread()
	run := uuid.NewString()
	cmd := exec.Command(c.Command[0], c.Command[1:]...)
	cmd.Env = c.Env
	cmd.SysProcAttr = withParent()
	stdin, err := cmd.StdinPipe()
	if err == nil {
		var out, faults io.ReadCloser
		if out, err = cmd.StdoutPipe(); err == nil {
			if faults, err = cmd.StderrPipe(); err == nil {
				if err = cmd.Start(); err == nil {
					return c.follow(cmd, run, stdin, out, faults), true
				}
			}
		}
	}
	_ = c.store.add(lineBegan, []byte(run))
	_ = c.store.add(lineErr, []byte(err.Error()))
	_ = c.store.add(lineEnded, []byte(run+" 127"))
	return 127, false
}

func (c *Carrier) follow(cmd *exec.Cmd, run string, stdin io.WriteCloser, out, faults io.ReadCloser) int {
	_ = c.store.add(lineBegan, []byte(run)) // before it can say something
	c.mu.Lock()
	c.run, c.stdin, c.told, c.proc = run, stdin, map[string]bool{}, cmd.Process
	stops := c.stops
	c.mu.Unlock()
	if stops {
		go c.endProgram()
	}
	var all sync.WaitGroup
	all.Go(func() { c.takes(lineOut, out) })
	all.Go(func() { c.takes(lineErr, faults) })
	done := make(chan struct{})
	go func() { all.Wait(); close(done) }()
	state, _ := cmd.Process.Wait()
	select { // what it started can hold its output open for ever
	case <-done:
	case <-time.After(2 * time.Second):
	}
	_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	_, _ = out.Close(), faults.Close()
	<-done
	c.mu.Lock()
	c.stdin, c.proc = nil, nil
	c.mu.Unlock()
	_ = stdin.Close()
	code := 1
	if state != nil {
		if code = state.ExitCode(); code < 0 {
			code = 137
		}
	}
	_ = c.store.add(lineEnded, fmt.Appendf(nil, "%s %d", run, code))
	return code
}

// takes stores each line of a stream.
func (c *Carrier) takes(kind byte, from io.Reader) {
	in := bufio.NewReaderSize(from, 64<<10)
	var line []byte
	size := 0
	end := func(whole bool) {
		text := bytes.TrimSuffix(line, []byte{'\r'})
		switch {
		case size > mostLine:
			_ = c.store.add(lineLong, append(strconv.AppendInt(nil, int64(size), 10), append([]byte{' '}, text[:min(mostHead, len(text))]...)...))
		case len(text) > 0 && (whole || kind != lineOut): // the half of a message says nothing
			_ = c.store.add(kind, text)
			if c.Alone > 0 && kind == lineOut && bytes.Contains(text, []byte(askingFor)) {
				c.mu.Lock()
				run := c.run
				c.mu.Unlock()
				time.AfterFunc(c.Alone, func() { c.allows(run, text) })
			}
		}
		line, size = nil, 0
	}
	for {
		piece, err := in.ReadSlice('\n')
		size += len(piece)
		whole := err == nil
		if whole {
			piece = piece[:len(piece)-1]
			size--
		}
		if size <= mostLine {
			line = append(line, piece...)
		} else if len(line) > mostHead {
			line = bytes.Clone(line[:mostHead])
		}
		if whole {
			end(true)
		} else if !errors.Is(err, bufio.ErrBufferFull) {
			end(false)
			return
		}
	}
}

// killAll ends a process and all that it has started: a server of its own can be in another group, and
// it hangs as well.
func killAll(pid int) {
	all, from := []int{pid}, parents()
	for i := 0; i < len(all); i++ {
		for child, parent := range from {
			if parent == all[i] && !slices.Contains(all, child) {
				all = append(all, child)
			}
		}
	}
	_ = syscall.Kill(-pid, syscall.SIGKILL)
	for _, p := range all {
		_ = syscall.Kill(p, syscall.SIGKILL)
	}
}

// endProgram asks the program to end, and ends it when it does not.
func (c *Carrier) endProgram() {
	c.mu.Lock()
	p, stdin := c.proc, c.stdin
	c.mu.Unlock()
	if p == nil {
		return
	}
	is := func() bool {
		c.mu.Lock()
		defer c.mu.Unlock()
		return c.proc == p
	}
	_ = stdin.Close()
	for _, sig := range []syscall.Signal{syscall.SIGTERM, syscall.SIGKILL} {
		for end := time.Now().Add(stopPatience); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
			if !is() {
				return
			}
		}
		_ = syscall.Kill(-p.Pid, sig)
	}
}
