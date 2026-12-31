package line

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	mathrand "math/rand/v2"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"
)

// The channels between Agenity and a program that starts containers behind a wall, see Post.
const (
	orders  = "orders@agenity.org" // Agenity opens it, and asks and orders over HTTP
	carried = "carry@agenity.org"  // the program opens it, for the line of a container beside it
)

// Beside begins the address of a door that a program beside the container passes on (Post). What
// follows is the name of the door, for example "beside:line". Only that program knows its own address.
const Beside = "beside:"

// Through is the setting of a container (Variable) with the address at which it reaches the program that
// passes its line on, for example ws://10.0.0.7:9092. A setting with another door stays as it is.
func Through(setting, at string) string {
	var d Door
	if json.Unmarshal([]byte(setting), &d) != nil {
		return setting
	}
	name, is := strings.CutPrefix(d.To, Beside)
	if !is {
		return setting
	}
	d.To = strings.TrimRight(at, "/") + "/" + name
	return d.String()
}

// carry is what the program says of a line that it passes on.
type carry struct {
	To string `json:"to"` // which door of Agenity the container has knocked at
}

// Post is the end of the line in a program that starts containers where Agenity does not get in, for
// example in the cluster of a building. It calls, so nothing is open there. Agenity asks and orders
// over the line, and the containers there reach Agenity through it: what it passes on is their own
// line, which it cannot read. Nobody runs a command or a terminal here, because whoever could would
// have the rights of this program. See docs/adr/0045-a-cluster-of-your-own-calls-its-agenity.md.
type Post struct {
	Door Door
	// Dial opens a connection to Agenity. Without it a WebSocket is opened to Door.To.
	Dial func(ctx context.Context) (net.Conn, error)
	// Key is that of this program, and the only thing by which Agenity knows it later.
	Key ed25519.PrivateKey
	// Orders answers what Agenity asks for.
	Orders http.Handler
	// Say writes a line into the log.
	Say func(format string, args ...any)

	mu      sync.Mutex
	conn    ssh.Conn
	why     string    // there is no line, for people
	down    time.Time // since when, zero while there is one
	changed chan struct{}
}

// refusedPause is the longest pause while Agenity does not let this program in. It goes on asking: a
// person can let it in again, and a program that ends would only be started anew by its cluster.
var refusedPause = 5 * time.Minute

func (p *Post) say(format string, args ...any) {
	if p.Say != nil {
		p.Say(format, args...)
	}
}

// Run holds the line until ctx ends.
func (p *Post) Run(ctx context.Context) error {
	signer, err := ssh.NewSignerFromSigner(p.Key)
	if err != nil {
		return err
	}
	dial := p.Dial
	if dial == nil {
		dial = func(ctx context.Context) (net.Conn, error) { return Dial(ctx, p.Door.To) }
	}
	came := make(chan net.Conn)
	srv := &http.Server{Handler: p.Orders, ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = srv.Serve(channels{ctx, came}) }()
	defer srv.Close()

	pause := firstPause
	for {
		conn, chans, reqs, why, err := knock(ctx, dial, p.Door, signer)
		most := mostPause
		switch {
		case ctx.Err() != nil:
			if err == nil {
				_ = conn.Close()
			}
			return ctx.Err()
		case err == nil:
			p.say("The line to Agenity stands.")
			err = p.hold(ctx, conn, chans, reqs, came)
			p.say("The line has ended (%v). It is opened again.", err)
			p.set(nil, "The line has ended.")
			pause = firstPause
		case why != "" || strings.Contains(err.Error(), "unable to authenticate"):
			most = refusedPause
			p.set(nil, "Agenity does not let this program in: "+first(why, "it does not know its key"))
			p.say("Agenity does not let this program in: %s", first(why, "it does not know its key"))
		default:
			p.set(nil, "Agenity is not reached: "+unreached(err, p.Door.To))
			p.say("There is no line: %v", err)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Duration(float64(pause) * (0.7 + 0.6*mathrand.Float64()))): // not all at once after a restart
		}
		pause = min(pause*2, most)
	}
}

// hold serves one line until it ends.
func (p *Post) hold(ctx context.Context, conn ssh.Conn, chans <-chan ssh.NewChannel, reqs <-chan *ssh.Request, came chan<- net.Conn) error {
	defer context.AfterFunc(ctx, func() { _ = conn.Close() })()
	done := make(chan struct{})
	defer close(done)
	go answerAlive(reqs)
	go keepAsking(conn, done)
	go func() {
		for one := range chans {
			if one.ChannelType() != orders {
				_ = one.Reject(ssh.Prohibited, "this program takes orders for containers, and nothing else")
				continue
			}
			ch, asks, err := one.Accept()
			if err != nil {
				return
			}
			go ssh.DiscardRequests(asks)
			ours, theirs := net.Pipe() // an HTTP server wants deadlines, and a channel has none
			go both(ch, theirs)
			select {
			case came <- ours:
			case <-ctx.Done():
				_ = ours.Close()
			}
		}
	}()
	p.set(conn, "")
	return conn.Wait()
}

func (p *Post) set(c ssh.Conn, why string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.conn, p.why = c, why
	if c != nil {
		p.down = time.Time{}
	} else if p.down.IsZero() {
		p.down = time.Now()
	}
	if p.changed != nil {
		close(p.changed)
	}
	p.changed = make(chan struct{})
}

// Stands says whether there is a line now, and else why not, for people.
func (p *Post) Stands() (is bool, why string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.conn != nil, first(p.why, "It has not called yet.")
}

// Away is for how long there has been no line now, 0 while there is one and before the first knock.
func (p *Post) Away() time.Duration {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.down.IsZero() {
		return 0
	}
	return time.Since(p.down)
}

// Carry passes a connection of a container on to that door of Agenity, and returns when it ends. While
// there is no line it waits for one a while.
func (p *Post) Carry(ctx context.Context, to string, from net.Conn) error {
	defer from.Close()
	for end := time.After(time.Minute); ; {
		p.mu.Lock()
		if p.changed == nil {
			p.changed = make(chan struct{})
		}
		conn, changed := p.conn, p.changed
		p.mu.Unlock()
		if conn != nil {
			ch, reqs, err := openChannel(conn, carried, carry{To: to})
			var no *Refusal
			switch {
			case err == nil:
				go ssh.DiscardRequests(reqs)
				both(ch, from)
				return nil
			case errors.As(err, &no):
				return err
			}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-end:
			return ErrBroken
		case <-changed:
		}
	}
}

// ServePost takes what a container beside the program opens over a WebSocket, and passes it on to that
// door of Agenity.
func (p *Post) ServePost(to string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := accept(w, r)
		if err != nil {
			return // it has answered
		}
		if err := p.Carry(context.WithoutCancel(r.Context()), to, c); err != nil {
			p.say("A container is not passed on: %v", err)
		}
	})
}

// channels is the listener for what Agenity opens.
type channels struct {
	ctx  context.Context
	came <-chan net.Conn
}

func (l channels) Accept() (net.Conn, error) {
	select {
	case c := <-l.came:
		return c, nil
	case <-l.ctx.Done():
		return nil, net.ErrClosed
	}
}
func (l channels) Close() error   { return nil }
func (l channels) Addr() net.Addr { return &net.TCPAddr{} }

// ─── Agenity's side ──────────────────────────────────────────────

// Orders opens a way for orders to the program with this id. Without a line it says so at once.
func (h *Host) Orders(_ context.Context, id string) (net.Conn, error) {
	h.mu.Lock()
	var conn ssh.Conn
	if g := h.guests[id]; g != nil {
		conn = g.conn
	}
	h.mu.Unlock()
	if conn == nil {
		return nil, ErrBroken
	}
	ch, reqs, err := openChannel(conn, orders, nil)
	if err != nil {
		return nil, err
	}
	go ssh.DiscardRequests(reqs)
	ours, theirs := net.Pipe() // who speaks HTTP wants deadlines, and a channel has none
	go both(ch, theirs)
	return ours, nil
}

// carries takes the line of a container that a program passes on.
func (h *Host) carries(id string, one ssh.NewChannel) {
	var c carry
	if json.Unmarshal(one.ExtraData(), &c) != nil {
		_ = one.Reject(ssh.ConnectionFailed, "to which door?")
		return
	}
	door := h.Carried(id, c.To)
	if door == nil {
		_ = one.Reject(ssh.Prohibited, "there is no such door")
		return
	}
	ch, reqs, err := one.Accept()
	if err != nil {
		return
	}
	go ssh.DiscardRequests(reqs)
	ours, theirs := net.Pipe()
	go both(ch, theirs)
	door(ours)
}
