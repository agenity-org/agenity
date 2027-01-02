package wayout

import (
	"bytes"
	"cmp"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"slices"
	"strings"
	"sync"
	"time"
)

// Two verdicts more than a connection of Agenity itself can have.
const (
	notIts    Verdict = "not-its-maker"
	otherName Verdict = "other-name" // what the program said inside of it names another host, or hides the name
)

// Makers is where the program of an agent gets a connection to the maker of its model: `CONNECT host:443`, asked over the line
// that its container has. Whoever calls Serve knows from the line who asks. See docs/adr/0092.
type Makers struct {
	// Log takes one line for each connection. It is standard output when nobody says another one.
	Log io.Writer
	// Directly opens the connection where there is no way out. Without one the name is looked up once, and only an address of
	// the open internet is called.
	Directly Dialer

	still, again time.Duration // others than the usual ones, in a test

	mu      sync.Mutex
	open    map[string]int
	writing sync.Mutex
}

const (
	// mostOpen is how many connections one agent can have at once.
	mostOpen = 32
	// makerStill is how long a connection may be without a byte, as at the way out itself.
	makerStill = 10 * time.Minute
	// makerAgain is how often an open connection is asked whether it still may be.
	makerAgain = 5 * time.Second
	// greets is how long a program may take for the first message of TLS.
	greets = 10 * time.Second
)

// Serve takes one connection. id is who asks, and agent its name for the line, "" for a window in which somebody signs in and
// that no agent has. may says on which maker that one is now, by its ID, and the hosts of this maker. It is asked at the
// beginning, before the first byte goes on and while the connection is open, and answers with nothing when whoever asks may
// have none any more.
func (m *Makers) Serve(w http.ResponseWriter, r *http.Request, id, agent string, may func() (maker string, hosts []string)) {
	host, port, _ := net.SplitHostPort(r.Host)
	host = strings.TrimSuffix(strings.ToLower(host), ".")
	maker, hosts := may()
	one := entry{Host: host}
	if one.Agent = &agent; agent == "" {
		one.For, one.Agent = &maker, nil
	}
	many := m.comes(id)
	defer m.leaves(id)
	var (
		there net.Conn
		err   error
	)
	switch {
	case many > mostOpen:
		err = full
	case port != "443":
		err = otherWay
	case !slices.Contains(hosts, host):
		err = notIts
	default:
		address, directly := net.JoinHostPort(host, "443"), m.Directly
		if directly == nil {
			directly = checked
		}
		if Goes(address) { // what the way out finds in the network here, nobody opens to an agent
			directly = func(context.Context, string, string) (net.Conn, error) { return nil, inside }
		}
		there, err = Over(maker, directly)(r.Context(), "tcp", address)
	}
	if err != nil {
		one.Verdict = cameOf(err)
		one.writes(m.log(), &m.writing)
		refusal(w, host, one.Verdict)
		return
	}
	defer there.Close()
	here, rest, err := http.NewResponseController(w).Hijack()
	if err != nil {
		http.Error(w, "This connection cannot carry anything.", http.StatusInternalServerError)
		return
	}
	defer here.Close()
	if _, err := io.WriteString(here, "HTTP/1.1 200 OK\r\n\r\n"); err != nil {
		return
	}
	ends := func() { _, _ = here.Close(), there.Close() }
	still := func() bool { now, hosts := may(); return now == maker && slices.Contains(hosts, host) }

	late := time.AfterFunc(greets, ends)
	name, hidden, said := greeting(here, rest.Reader)
	switch one.Verdict = admitted; {
	case !late.Stop() || len(said) == 0:
		one.Verdict = noName
	case name != host || hidden:
		one.Verdict = otherName
	case !still(): // until here it took its time
		one.Verdict = notIts
	}
	one.writes(m.log(), &m.writing)
	if one.Verdict != admitted {
		return
	}

	over := make(chan struct{})
	defer close(over)
	go func() {
		again := time.NewTicker(cmp.Or(m.again, makerAgain))
		defer again.Stop()
		for {
			select {
			case <-over:
				return
			case <-again.C:
				if !still() {
					ends()
					return
				}
			}
		}
	}()
	carry(here, io.MultiReader(bytes.NewReader(said), rest.Reader), there, cmp.Or(m.still, makerStill))
}

func (m *Makers) comes(id string) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.open == nil {
		m.open = map[string]int{}
	}
	m.open[id]++
	return m.open[id]
}

func (m *Makers) leaves(id string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.open[id]--; m.open[id] <= 0 {
		delete(m.open, id)
	}
}

func (m *Makers) log() io.Writer {
	if m.Log == nil {
		return os.Stdout
	}
	return m.Log
}

// cameOf is the verdict about a connection that did not come about.
func cameOf(err error) Verdict {
	var (
		is   Verdict
		name *net.DNSError
	)
	switch {
	case errors.As(err, &is):
		return is
	case errors.As(err, &name) && name.IsNotFound:
		return unknown
	}
	return silent
}

// refusal says in a sentence why there is no connection, and to which host.
func refusal(w http.ResponseWriter, host string, is Verdict) {
	if !IsHost(host) {
		host = "This address" // it can be anything
	}
	status, words := http.StatusBadGateway, is.about(host)
	switch is {
	case notIts:
		status, words = http.StatusForbidden, host+" is no host of the maker on whose model this agent runs. Agenity connects its program with the hosts of this maker and with no others"
	case otherWay:
		status, words = http.StatusForbidden, host+" was not called: Agenity connects the program of an agent only with port 443"
	case full:
		status, words = http.StatusTooManyRequests, fmt.Sprintf("%s was not called: %d connections are open already. Try it again when one of them has ended", host, mostOpen)
	case inside:
		status, words = http.StatusForbidden, host+" was not called: its name leads to an address that is not on the open internet"
	case unknown:
		words = "nobody knows the name " + host
	}
	http.Error(w, words+".", status)
}

// checked is the way without a way out: it takes a name of the internet, looks it up once, and connects to what came.
func checked(ctx context.Context, _, address string) (net.Conn, error) {
	host, _, _ := net.SplitHostPort(address)
	c, is := (&Door{}).reach(ctx, host)
	if is != admitted {
		return nil, is
	}
	return c, nil
}

// secretName is the extension of TLS with which a program hides the name that it wants behind another one (RFC 9849).
const secretName = 0xfe0d

var errHeard = errors.New("the name is known")

// greeting reads the first message of a program, in which TLS names the host that it wants. said is all that came, for the
// host. Without this the name of one host would open all that share its address.
func greeting(c net.Conn, from io.Reader) (host string, hidden bool, said []byte) {
	var all bytes.Buffer
	_ = tls.Server(listens{c, io.TeeReader(from, &all)}, &tls.Config{GetConfigForClient: func(hello *tls.ClientHelloInfo) (*tls.Config, error) {
		host, hidden = strings.ToLower(hello.ServerName), slices.Contains(hello.Extensions, secretName)
		return nil, errHeard
	}}).Handshake()
	return host, hidden, all.Bytes()
}

// listens is a connection on which nobody answers.
type listens struct {
	net.Conn
	from io.Reader
}

func (l listens) Read(b []byte) (int, error)  { return l.from.Read(b) }
func (l listens) Write(b []byte) (int, error) { return len(b), nil }
