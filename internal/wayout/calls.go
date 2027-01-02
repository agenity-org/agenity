// Package wayout is the way of the calls that Agenity itself makes to what a person has connected.
package wayout

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"syscall"
	"time"
)

// Patience is how long a host may say nothing before there is a connection. What stands in front of Agenity often gives a
// call up after half a minute, and then nobody hears why.
const Patience = 10 * time.Second

// Silent is a host that was not reached.
type Silent struct {
	Host string // as its address names it, with the port when that is not 443
	Why  error

	unnamed bool // no connector names it, so it was called directly where there is a way out
}

func (e *Silent) Error() string {
	var (
		name *net.DNSError
		is   Verdict
	)
	switch ip, err := netip.ParseAddr(hostOnly(e.Host)); {
	case errors.As(e.Why, &name) && name.IsNotFound:
		return fmt.Sprintf("nobody knows the name %s. Look whether it is written as it should be", e.Host)
	case errors.As(e.Why, &is):
		return is.about(e.Host)
	case err == nil && ip.IsLoopback(), hostOnly(e.Host) == "localhost":
		return e.Host + " does not answer"
	}
	if e.unnamed {
		return e.Host + " does not answer. No connector names it, so Agenity called it directly, and the network here may be closed for it"
	}
	says := e.Host + " does not answer. The network where Agenity runs may be closed for it"
	if why := Unused(); why != "" && leadsOut(withPort(e.Host)) {
		says += ": " + why
	}
	return says
}

func (e *Silent) Unwrap() error { return e.Why }

// ForPerson is the whole of it as a person reads it. A host is written as it is, also at the beginning.
func (e *Silent) ForPerson() string {
	return strings.Replace(e.Error(), "nobody", "Nobody", 1) + "."
}

func hostOnly(hostport string) string {
	if host, _, err := net.SplitHostPort(hostport); err == nil {
		return host
	}
	return strings.Trim(hostport, "[]")
}

// Control is asked about each address before it is dialled.
type Control func(network, address string, c syscall.RawConn) error

// all is what the calls for every connector share.
var all = New(Patience, nil)

// Way is a transport that says in words which host did not answer. See For.
type Way struct {
	by *http.Transport

	mu  sync.Mutex
	out map[string]*http.Transport // those over the way out, by whom they are for
}

// New makes another one, with a patience of its own, and with addresses that it never dials. With such addresses it takes no
// proxy from the environment.
func New(patience time.Duration, never Control) *Way {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.DialContext = (&net.Dialer{Timeout: patience, KeepAlive: 30 * time.Second, Control: never}).DialContext
	t.TLSHandshakeTimeout = patience
	if never != nil {
		t.Proxy = nil // the address of a proxy of the environment would be looked at, and never that of the host behind it
	}
	return Around(t)
}

// Around makes one of a transport.
func Around(t *http.Transport) *Way { return &Way{by: t} }

// RoundTrip calls directly.
func (w *Way) RoundTrip(r *http.Request) (*http.Response, error) { return carries(w.by, r) }

func carries(by *http.Transport, r *http.Request) (*http.Response, error) {
	a, err := by.RoundTrip(r)
	if is := (*Silent)(nil); err != nil && !errors.As(err, &is) && r.Context().Err() == nil && unreached(err) {
		return nil, &Silent{Host: strings.TrimSuffix(r.URL.Host, ":443"), Why: err}
	}
	return a, err
}

// unreached tells a host that nobody came to from one that broke off, and from an address that is never dialled.
func unreached(err error) bool {
	var (
		name *net.DNSError
		dial *net.OpError
		no   syscall.Errno
		late interface{ Timeout() bool }
	)
	return errors.As(err, &name) || errors.As(err, &late) && late.Timeout() ||
		errors.As(err, &dial) && dial.Op == "dial" && errors.As(err, &no)
}
