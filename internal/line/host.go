package line

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"
	"golang.org/x/crypto/ssh"
)

// Host is Agenity's end of all lines.
type Host struct {
	signer ssh.Signer

	// OnKey is told the key of a container that came in with its token, before it is let in:
	// with it, the container finds back in after a restart (Admit).
	OnKey func(id, key string)
	// OnRefused is told when somebody comes as this container and is not let in.
	OnRefused func(id, why string)
	// OnGuest is told who may come in, for a way on which a container has to be let in before it
	// reaches Agenity: the token of one that is invited, later its key, both for one that is
	// renewed (Renew), and neither when it is dropped. It must not call the Host.
	OnGuest func(id, token, key string)
	// Later says of a container that is not let in now whether it will be: Agenity was started again
	// and has not come to its agent yet. That one is sent away without a word and comes again. A
	// word would count, and after some of them a container ends itself with all that it has (Guest).
	Later func(id string) bool
	// Carried makes this the Host of programs that start containers behind a wall (Post), and of
	// nothing else: they have no way to Agenity's tools, and only pass on the lines of containers. It
	// says who takes such a line at that door, nil for no door.
	Carried func(by, door string) func(net.Conn)
	// Most is how many ways to Agenity one of them may have open at once, 0 for any number.
	// Set it, as the five above, before the first line.
	Most int

	mu      sync.Mutex
	guests  map[string]*guest
	changed chan struct{} // closed at each change of guests, and made anew
	closed  bool

	knocking chan struct{} // those that nobody has let in yet
	homes    chan net.Conn
	stop     chan struct{}
}

// guest is one container that Agenity expects or knows.
type guest struct {
	token [sha256.Size]byte
	until time.Time // the token works until then, once; zero when it does not
	key   string    // "" until it came; with it and until, either opens the line
	conn  ssh.Conn  // nil while there is no line
	since time.Time // when conn came or went
}

// NewHost makes Agenity's end. The key is the one that all containers are told to expect.
func NewHost(key ed25519.PrivateKey) (*Host, error) {
	signer, err := ssh.NewSignerFromSigner(key)
	if err != nil {
		return nil, err
	}
	return &Host{
		signer: signer, guests: map[string]*guest{}, changed: make(chan struct{}),
		knocking: make(chan struct{}, 64), homes: make(chan net.Conn), stop: make(chan struct{}),
	}, nil
}

// Fingerprint is what a container knows Agenity by.
func (h *Host) Fingerprint() string { return ssh.FingerprintSHA256(h.signer.PublicKey()) }

func (h *Host) changedLocked() {
	close(h.changed)
	h.changed = make(chan struct{})
}

// Invite makes the token with which one container opens its line, once and not after lasts.
// What was there under this id is dropped.
func (h *Host) Invite(id string, lasts time.Duration) string {
	token, sum := NewToken()
	h.expect(id, token, sum, time.Now().Add(lasts))
	return token
}

// Renew is Invite for one that is known: its key counts until somebody comes with the token. So what works
// there goes on until then, also when nobody ever comes.
func (h *Host) Renew(id string, lasts time.Duration) string {
	h.mu.Lock()
	g := h.guests[id]
	if g == nil || g.key == "" {
		h.mu.Unlock()
		return h.Invite(id, lasts)
	}
	defer h.mu.Unlock()
	token, sum := NewToken()
	g.token, g.until = sum, time.Now().Add(lasts)
	h.tellLocked(id, token, g.key)
	return token
}

// Spent ends the token of one that has come with the key that it had already: SSH then asks for no token, so
// it says by its sum (Sum) that it has it. False when that is not the token that is awaited.
func (h *Host) Spent(id, sum string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	g := h.guests[id]
	if g == nil || g.key == "" || g.until.IsZero() || subtle.ConstantTimeCompare([]byte(hex.EncodeToString(g.token[:])), []byte(sum)) != 1 {
		return false
	}
	g.until = time.Time{}
	h.tellLocked(id, "", g.key)
	return true
}

// Sum names a token to whoever knows it, and nobody finds the token by that.
func Sum(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// Prolong lets a container that has not come yet come later: nobody could start it so far.
func (h *Host) Prolong(id string, lasts time.Duration) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if g := h.guests[id]; g != nil && !g.until.IsZero() {
		g.until = time.Now().Add(lasts)
	}
}

// NewToken makes a token, and what Expect wants to know of it. Nobody finds the token by that.
func NewToken() (token string, sum [sha256.Size]byte) {
	b := make([]byte, 32)
	_, _ = rand.Read(b) // never fails
	token = base64.RawURLEncoding.EncodeToString(b)
	return token, sha256.Sum256([]byte(token))
}

// Expect is Invite with a token that is there already: an invitation goes on when Agenity
// starts again.
func (h *Host) Expect(id string, token [sha256.Size]byte, until time.Time) {
	h.expect(id, "", token, until)
}

func (h *Host) expect(id, token string, sum [sha256.Size]byte, until time.Time) {
	h.Drop(id)
	h.mu.Lock()
	defer h.mu.Unlock()
	h.guests[id] = &guest{token: sum, until: until, since: time.Now()}
	if token != "" {
		h.tellLocked(id, token, "")
	}
	h.changedLocked()
}

func (h *Host) tellLocked(id, token, key string) {
	if h.OnGuest != nil {
		h.OnGuest(id, token, key)
	}
}

// Admit lets a container in that an earlier Agenity knew by this key.
func (h *Host) Admit(id, key string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.guests[id] = &guest{key: key, since: time.Now()}
	h.tellLocked(id, "", key)
	h.changedLocked()
}

// Drop ends the line of a container and lets it in no more.
func (h *Host) Drop(id string) {
	h.mu.Lock()
	var conn ssh.Conn // read here: Serve takes it away when the line breaks
	if g := h.guests[id]; g != nil {
		conn = g.conn
	}
	delete(h.guests, id)
	h.tellLocked(id, "", "")
	h.changedLocked()
	h.mu.Unlock()
	if conn != nil {
		_ = conn.Close()
	}
}

// Line says whether there is a line now, and since when that is so.
func (h *Host) Line(id string) (up bool, since time.Time) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if g := h.guests[id]; g != nil {
		return g.conn != nil, g.since
	}
	return false, time.Time{}
}

// ErrNotExpected: Agenity does not wait for this container any more.
var ErrNotExpected = errors.New("Agenity does not expect this computer any more")

// Await waits for the line of a container.
func (h *Host) Await(ctx context.Context, id string) (ssh.Conn, error) {
	for {
		h.mu.Lock()
		g, changed := h.guests[id], h.changed
		var conn ssh.Conn
		if g != nil {
			conn = g.conn
		}
		h.mu.Unlock()
		if g == nil {
			return nil, ErrNotExpected
		}
		if conn != nil {
			return conn, nil
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-h.stop:
			return nil, ErrNotExpected
		case <-changed:
		}
	}
}

// Close ends all lines. The containers go on and look for Agenity.
func (h *Host) Close() {
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		return
	}
	h.closed = true
	close(h.stop)
	var all []ssh.Conn
	for _, g := range h.guests {
		if g.conn != nil {
			all = append(all, g.conn)
		}
	}
	h.mu.Unlock()
	for _, c := range all {
		_ = c.Close()
	}
}

var (
	errStranger = errors.New("Agenity does not expect this computer (any more)")
	errUsed     = errors.New("the token was used before, by another computer")
	errLate     = errors.New("the token is not valid any more")
	errToken    = errors.New("the token is wrong")
	errLater    = errors.New("Agenity has not come to this computer yet")
)

func (h *Host) later(id string) bool {
	h.mu.Lock()
	known := h.guests[id] != nil
	h.mu.Unlock()
	return !known && h.Later != nil && h.Later(id) // not while mu is held
}

// letIn decides about a key. One that came in before is enough. A new one needs the token,
// and SSH has made sure by then that whoever sends the token holds the key.
func (h *Host) letIn(c ssh.ConnMetadata, key ssh.PublicKey) (*ssh.Permissions, error) {
	id, print := c.User(), ssh.FingerprintSHA256(key)
	h.mu.Lock()
	defer h.mu.Unlock()
	switch g := h.guests[id]; {
	case g == nil:
		return nil, h.refused(id, errStranger)
	case g.key == print:
		return &ssh.Permissions{Extensions: map[string]string{"id": id}}, nil
	case g.key != "" && g.until.IsZero():
		return nil, h.refused(id, errUsed)
	}
	return nil, &ssh.PartialSuccessError{Next: ssh.ServerAuthCallbacks{
		PasswordCallback: func(_ ssh.ConnMetadata, token []byte) (*ssh.Permissions, error) {
			if err := h.spend(id, print, token); err != nil {
				return nil, h.refused(id, err)
			}
			if h.OnKey != nil { // not while mu is held
				h.OnKey(id, print)
			}
			return &ssh.Permissions{Extensions: map[string]string{"id": id}}, nil
		},
	}}
}

// spend takes the token of a container. From then on its key opens the line.
func (h *Host) spend(id, key string, token []byte) error {
	sum := sha256.Sum256(token)
	h.mu.Lock()
	defer h.mu.Unlock()
	g := h.guests[id]
	switch {
	case g == nil:
		return errStranger
	case subtle.ConstantTimeCompare(sum[:], g.token[:]) != 1:
		return errToken
	case g.key != "" && g.until.IsZero():
		return errUsed
	case time.Now().After(g.until):
		return errLate
	}
	g.key, g.until = key, time.Time{}
	h.tellLocked(id, "", key)
	return nil
}

// refused tells the container why, in its own log, and Agenity.
func (h *Host) refused(id string, why error) error {
	if h.OnRefused != nil {
		go h.OnRefused(id, why.Error())
	}
	return &ssh.BannerError{Err: why, Message: why.Error()}
}

// Serve makes a line of a connection that a container opened, and returns when it ends.
func (h *Host) Serve(nc net.Conn) error {
	defer nc.Close()
	select {
	case h.knocking <- struct{}{}:
	default:
		return errors.New("too many computers that nobody knows want to connect")
	}
	late := time.AfterFunc(handshake, func() { _ = nc.Close() })
	conf := &ssh.ServerConfig{MaxAuthTries: 3, ServerVersion: "SSH-2.0-Agenity", PublicKeyCallback: func(c ssh.ConnMetadata, key ssh.PublicKey) (*ssh.Permissions, error) {
		if h.later(c.User()) {
			_ = nc.Close()
			return nil, errLater
		}
		return h.letIn(c, key)
	}}
	conf.AddHostKey(h.signer)
	conn, chans, reqs, err := ssh.NewServerConn(nc, conf)
	late.Stop()
	<-h.knocking
	if err != nil {
		return err
	}
	id := conn.Permissions.Extensions["id"]
	done := make(chan struct{})
	defer close(done)
	go answerAlive(reqs)
	go keepAsking(conn, done)

	h.mu.Lock()
	g := h.guests[id]
	if g == nil || h.closed {
		h.mu.Unlock()
		_ = conn.Close()
		return errStranger
	}
	before := g.conn // one that nobody noticed yet is broken: the container has one line
	g.conn, g.since = conn, time.Now()
	h.changedLocked()
	h.mu.Unlock()
	if before != nil {
		_ = before.Close()
	}
	go h.answer(id, chans)
	err = conn.Wait()

	h.mu.Lock()
	if g.conn == ssh.Conn(conn) {
		g.conn, g.since = nil, time.Now()
		h.changedLocked()
	}
	h.mu.Unlock()
	return err
}

// ServeHTTP is where a container comes in over a WebSocket.
func (h *Host) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if c, err := accept(w, r); err == nil { // else it has answered
		_ = h.Serve(c)
	}
}

func accept(w http.ResponseWriter, r *http.Request) (net.Conn, error) {
	c, err := websocket.Accept(w, r, &websocket.AcceptOptions{CompressionMode: websocket.CompressionDisabled})
	if err != nil {
		return nil, err
	}
	return netConn(c), nil
}

func netConn(c *websocket.Conn) net.Conn {
	nc := websocket.NetConn(context.Background(), c, websocket.MessageBinary)
	c.SetReadLimit(-1)
	return nc
}

// answer takes what a container opens: the way to Agenity's tools, and nothing else. Of a program that
// passes lines on it takes these, and nothing else.
func (h *Host) answer(id string, chans <-chan ssh.NewChannel) {
	only, there := home, "there is only the way to Agenity here"
	if h.Carried != nil {
		only, there = carried, "there is only the way for the lines of containers here"
	}
	var open atomic.Int64
	for one := range chans {
		if one.ChannelType() != only {
			_ = one.Reject(ssh.UnknownChannelType, there)
			continue
		}
		if h.Most > 0 && open.Load() >= int64(h.Most) {
			_ = one.Reject(ssh.ResourceShortage, "too many are open already")
			continue
		}
		if h.Carried != nil {
			open.Add(1)
			go func() { defer open.Add(-1); h.carries(id, one) }()
			continue
		}
		ch, reqs, err := one.Accept()
		if err != nil {
			return
		}
		go ssh.DiscardRequests(reqs)
		ours, theirs := net.Pipe() // an HTTP server wants deadlines, and a channel has none
		open.Add(1)
		go func() { defer open.Add(-1); both(ch, theirs) }()
		select {
		case h.homes <- from{ours, id}:
		case <-h.stop:
			_ = ours.Close()
		}
	}
}

// from is a connection of a container.
type from struct {
	net.Conn
	id string
}

type callerKey struct{}

// Caller is the container that a request came from, over its line.
func Caller(ctx context.Context) (id string, ok bool) {
	id, ok = ctx.Value(callerKey{}).(string)
	return id, ok
}

// ServeHome answers what containers ask Agenity for over their lines, until Close.
func (h *Host) ServeHome(handler http.Handler) {
	s := &http.Server{
		Handler: handler, ReadHeaderTimeout: 10 * time.Second,
		ConnContext: func(ctx context.Context, c net.Conn) context.Context {
			return context.WithValue(ctx, callerKey{}, c.(from).id)
		},
	}
	_ = s.Serve(homes{h})
	_ = s.Close()
}

// homes is the listener of ServeHome.
type homes struct{ h *Host }

func (l homes) Accept() (net.Conn, error) {
	select {
	case c := <-l.h.homes:
		return c, nil
	case <-l.h.stop:
		return nil, net.ErrClosed
	}
}
func (l homes) Close() error   { return nil }
func (l homes) Addr() net.Addr { return &net.UnixAddr{Name: "lines", Net: "unix"} }

// Run runs a command in a container without a terminal, and returns when it has ended. The
// error is *Refusal when the container could not start it, and *Failed when it ended with one.
func (h *Host) Run(ctx context.Context, id string, c Command, stdin io.Reader, stdout io.Writer) error {
	conn, err := h.Await(ctx, id)
	if err != nil {
		return err
	}
	ch, reqs, err := openChannel(conn, commands, c)
	if err != nil {
		return err
	}
	defer ch.Close()
	defer context.AfterFunc(ctx, func() { _ = ch.Close() })()
	how := make(chan ended, 1)
	go func() {
		defer close(how)
		for r := range reqs {
			var e ended
			if r.Type == "ended" && json.Unmarshal(r.Payload, &e) == nil {
				how <- e
				return
			}
		}
	}()
	go func() {
		if stdin != nil {
			_, _ = io.Copy(ch, stdin)
		}
		_ = ch.CloseWrite()
	}()
	said := &firstWords{most: 2000}
	words := make(chan struct{})
	go func() { defer close(words); _, _ = io.Copy(said, ch.Stderr()) }()
	if stdout == nil {
		stdout = io.Discard
	}
	_, err = io.Copy(stdout, ch)
	e, whole := <-how
	switch {
	case ctx.Err() != nil:
		return ctx.Err()
	case !whole:
		return ErrBroken
	case err != nil:
		return err
	}
	<-words
	if err := e.err(); err != nil {
		return &Failed{Code: e.Code, Said: string(said.kept), err: err}
	}
	return nil
}

// Failed is a command that ended with an error. Said is the beginning of what it said.
type Failed struct {
	Code int
	Said string
	err  error
}

func (f *Failed) Error() string { return fmt.Sprintf("%v: %s", f.err, f.Said) }

type firstWords struct {
	most int
	kept []byte
}

func (f *firstWords) Write(p []byte) (int, error) {
	f.kept = append(f.kept, p[:min(len(p), f.most-len(f.kept))]...)
	return len(p), nil
}
