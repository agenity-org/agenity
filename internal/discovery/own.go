package discovery

import (
	"bufio"
	"cmp"
	"context"
	"crypto/subtle"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/agenity-org/agenity/internal/wayout"
)

// A server that Agenity runs itself is at an address where others can listen too, the agents among them,
// and at any moment when it does not run. So the server shows first who it is, and only then a login goes
// there (docs/adr/0043): Agenity lays a text that nobody has seen where only this server reads it, and
// asks for it on the very connection that the login takes. Where the system shows who listens here, it is
// asked once for each listener, and nobody can pass the question on to the server meanwhile: as long as
// somebody else listens at its address, it does not.

// Proof lays a new text where only the server itself reads it, and says at which path it answers with it.
type Proof func(ctx context.Context) (path, text string, err error)

// ownAnswers is how long the server may take for its answer. It is a small file.
const ownAnswers = 10 * time.Second

// ErrNotOwn is somebody who answers at the address of a server of Agenity's own and is not that one.
var ErrNotOwn = errors.New("another program answers at the address of Agenity's own server, so it gets no login")

type ownServer struct {
	mu     sync.Mutex
	proofs []Proof
	of     []string // whose they are
	known  string   // the listener that has shown it
	not    string   // the one that could not, and until when nobody asks it again
	until  time.Time
}

var (
	ownMu      sync.Mutex
	ownServers = map[string]*ownServer{} // by host:port
)

// Own says that Agenity runs the server at an address itself. Whoever reads a login for it says so first.
// of names the folder of the server, so that it can be said again and again.
func Own(address, of string, proof Proof) {
	at := hostPort(address)
	if at == "" {
		return
	}
	ownMu.Lock()
	s := ownServers[at]
	if s == nil {
		s = &ownServer{}
		ownServers[at] = s
	}
	ownMu.Unlock()
	s.mu.Lock()
	defer s.mu.Unlock()
	if !slices.Contains(s.of, of) {
		s.of, s.proofs = append(s.of, of), append(s.proofs, proof)
	}
}

func hostPort(address string) string {
	u, err := url.Parse(address)
	if err != nil || u.Hostname() == "" {
		return ""
	}
	port := u.Port()
	if port == "" {
		if port = "80"; u.Scheme == "https" {
			port = "443"
		}
	}
	return net.JoinHostPort(strings.ToLower(u.Hostname()), port)
}

func ownAt(at string) *ownServer {
	ownMu.Lock()
	defer ownMu.Unlock()
	return ownServers[at]
}

// Shows is nil when the server at an address is nobody that Agenity runs itself, or has shown that it is
// that one. It is for a login that leaves with another program, such as git.
func Shows(ctx context.Context, address string) error {
	at := hostPort(address)
	s := ownAt(at)
	if s == nil {
		return nil
	}
	if now, sees := listens(at); sees && now != "" && s.knows(now) {
		return nil
	}
	conn, err := dialOwn(ctx, "tcp", at)
	if err != nil {
		return err
	}
	return conn.Close()
}

// way sends requests: those to a server of Agenity's own on connections to that one alone.
type way struct {
	other http.RoundTripper // nil for http.DefaultTransport
	own   *http.Transport
	out   http.RoundTripper // where there is a way out. A person has typed the address, and no answer leads to another server.
}

// Way is t for all requests with a login.
func Way(t *http.Transport) http.RoundTripper {
	own := t.Clone()
	own.Proxy, own.DialContext = nil, dialOwn
	return way{t, own, wayout.Around(t).For("git", nil)}
}

func (w way) RoundTrip(r *http.Request) (*http.Response, error) {
	if ownAt(hostPort(r.URL.Scheme+"://"+r.URL.Host)) != nil {
		return w.own.RoundTrip(r)
	}
	if r.URL.Scheme == "https" && wayout.Goes(net.JoinHostPort(r.URL.Hostname(), cmp.Or(r.URL.Port(), "443"))) {
		return w.out.RoundTrip(r)
	}
	if w.other == nil {
		return http.DefaultTransport.RoundTrip(r)
	}
	return w.other.RoundTrip(r)
}

var plainWay = func() way {
	w := Way(http.DefaultTransport.(*http.Transport)).(way)
	w.other = nil
	return w
}()

// dialOwn is a connection to a server of Agenity's own.
func dialOwn(ctx context.Context, network, at string) (net.Conn, error) {
	s := ownAt(at)
	if s == nil {
		return nil, ErrNotOwn
	}
	for try := 0; ; try++ {
		before, sees := listens(at)
		conn, err := (&net.Dialer{Timeout: 10 * time.Second}).DialContext(ctx, network, at)
		if err != nil {
			return nil, err
		}
		err = s.shows(ctx, conn, at, before, sees)
		if err == nil {
			return conn, nil
		}
		_ = conn.Close()
		if !errors.Is(err, errOtherNow) || try == 3 {
			return nil, err
		}
		select { // it has just been started
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(50 * time.Millisecond):
		}
	}
}

// errOtherNow is a listener that has changed while the connection was made: nobody knows whose it is.
var errOtherNow = fmt.Errorf("%w: it has changed just now", ErrNotOwn)

func (s *ownServer) knows(listener string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.known == listener
}

// shows says whether the server is at the other end of conn, which was made while before listened there.
func (s *ownServer) shows(ctx context.Context, conn net.Conn, at, before string, sees bool) error {
	same := func() bool { now, _ := listens(at); return !sees || before != "" && now == before }
	if !same() {
		return errOtherNow
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if sees && s.known == before {
		return nil
	}
	if sees && s.not == before && time.Now().Before(s.until) {
		return ErrNotOwn
	}
	err := ErrNotOwn
	for i := len(s.proofs) - 1; i >= 0 && err != nil; i-- {
		err = answersWith(ctx, conn, at, s.proofs[i])
	}
	if !same() {
		return errOtherNow
	}
	if !sees {
		return err
	}
	if err != nil {
		s.not, s.until = before, time.Now().Add(3*time.Second)
		return err
	}
	s.known = before
	return nil
}

func answersWith(ctx context.Context, conn net.Conn, at string, proof Proof) error {
	path, text, err := proof(ctx)
	if err != nil {
		return fmt.Errorf("%w (%w)", ErrNotOwn, err)
	}
	if err := conn.SetDeadline(time.Now().Add(ownAnswers)); err != nil {
		return err
	}
	stop := context.AfterFunc(ctx, func() { _ = conn.SetDeadline(time.Unix(1, 0)) }) // nobody waits any more
	defer stop()
	if _, err := fmt.Fprintf(conn, "GET %s HTTP/1.1\r\nHost: %s\r\nUser-Agent: agenity\r\nAccept-Encoding: identity\r\n\r\n", path, at); err != nil {
		return err
	}
	in := bufio.NewReader(conn)
	resp, err := http.ReadResponse(in, nil)
	if err != nil {
		return fmt.Errorf("%w (%w)", ErrNotOwn, err)
	}
	said, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil || resp.Close || in.Buffered() > 0 || resp.StatusCode != http.StatusOK || subtle.ConstantTimeCompare(said, []byte(text)) != 1 {
		return ErrNotOwn
	}
	if !stop() {
		return ctx.Err()
	}
	return conn.SetDeadline(time.Time{})
}

// listenersIn are the tables of the system with who listens. A Mac has none.
var listenersIn atomic.Pointer[[]string]

func init() { listenersIn.Store(&[]string{"/proc/net/tcp", "/proc/net/tcp6"}) }

// listens is the one that listens at an address, "" for nobody or more than one, by a number that no
// other one gets. sees is false where nobody can say it: on a Mac, and for an address of another network.
func listens(at string) (listener string, sees bool) {
	to, err := netip.ParseAddrPort(at)
	if err != nil || !ofThisNetwork(to.Addr().Unmap()) {
		return "", false
	}
	var all []string
	for i, table := range *listenersIn.Load() {
		b, err := os.ReadFile(table)
		if err != nil {
			if i == 0 {
				return "", false
			}
			continue // no IPv6
		}
		for line := range strings.Lines(string(b)) {
			f := strings.Fields(line)
			if len(f) < 10 || f[3] != "0A" { // LISTEN
				continue
			}
			if on, ok := tableAddress(f[1]); ok && on.Port() == to.Port() && (on.Addr().IsUnspecified() || on.Addr() == to.Addr().Unmap()) {
				all = append(all, f[9])
			}
		}
	}
	if len(all) != 1 || all[0] == "0" {
		return "", true
	}
	return all[0], true
}

func ofThisNetwork(ip netip.Addr) bool {
	if ip.IsLoopback() {
		return true
	}
	all, _ := net.InterfaceAddrs()
	return slices.ContainsFunc(all, func(a net.Addr) bool {
		p, err := netip.ParsePrefix(a.String())
		return err == nil && p.Addr().Unmap() == ip
	})
}

// tableAddress reads 0100007F:5BB8. The system writes each four bytes as the number that they are for it.
func tableAddress(text string) (netip.AddrPort, bool) {
	ip, port, _ := strings.Cut(text, ":")
	n, err := strconv.ParseUint(port, 16, 16)
	if err != nil || len(ip)%8 != 0 {
		return netip.AddrPort{}, false
	}
	var b []byte
	for ; ip != ""; ip = ip[8:] {
		v, err := strconv.ParseUint(ip[:8], 16, 32)
		if err != nil {
			return netip.AddrPort{}, false
		}
		b = binary.NativeEndian.AppendUint32(b, uint32(v))
	}
	a, ok := netip.AddrFromSlice(b)
	return netip.AddrPortFrom(a.Unmap(), uint16(n)), ok
}
