package delivery

import (
	"bufio"
	"cmp"
	"context"
	"crypto/tls"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

// A box has no network. What the programs in it fetch goes through this proxy, which is on the side
// of Agenity: it opens connections to the hosts of a list, by their names, and to nothing else. See
// docs/adr/0039-each-round-has-a-box-of-its-own.md, point 4.

// usualHosts are those from which mise, npm, Go and uv fetch what the lock files of a project name.
// docs/adr/0030 says for what each of them is needed.
var usualHosts = []string{
	"github.com", "release-assets.githubusercontent.com", // mise, Python, uv and most other tools
	"nodejs.org", "dl.google.com", // Node and Go
	"registry.npmjs.org", "proxy.golang.org", "sum.golang.org", "pypi.org", "files.pythonhosted.org", // packages
}

var hostName = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?(\.[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?)*$`)

// asHost is what a person typed as the name of a host, perhaps with a port, in the one form in
// which it is compared.
func asHost(typed string) (string, error) {
	name := strings.TrimSuffix(strings.TrimPrefix(strings.ToLower(strings.TrimSpace(typed)), "https://"), "/")
	host, port, err := net.SplitHostPort(name)
	if err != nil {
		host, port = name, ""
	}
	if n, bad := parsePort(cmp.Or(port, "443")); bad || n == 0 || len(host) > 253 || !hostName.MatchString(host) {
		return "", fmt.Errorf("%q is no name of a host. Write it like registry.example.org, without a path", typed)
	}
	if port != "" && port != "443" {
		return net.JoinHostPort(host, port), nil
	}
	return host, nil
}

func parsePort(text string) (n int, bad bool) {
	for _, c := range text {
		if n = n*10 + int(c-'0'); c < '0' || c > '9' || n > 65535 {
			return 0, true
		}
	}
	return n, text == ""
}

// gate is the way out of one box.
type gate struct {
	own    []string                              // the hosts that the person has added
	abroad []string                              // those of them that are never in the network here
	only   bool                                  // it reaches no others: not the usual ones either
	proxy  func(*http.Request) (*url.URL, error) // that Agenity itself uses

	dialer dialers // nil for the one of the system

	came atomic.Int64 // bytes, also of connections that are still open

	mu      sync.Mutex
	refused []string // hosts that are not on the list, once each
	inside  []string // those of abroad that lead into the network here
	failed  []string // hosts that are, and that nobody reached
	bytes   int64
}

type (
	// control is asked about each address before it is dialled.
	control func(network, address string, c syscall.RawConn) error
	dial    func(ctx context.Context, network, address string) (net.Conn, error)
	dialers func(control) dial
)

const (
	reachTime  = 20 * time.Second
	mostNoted  = 20 // hosts, of each kind
	errOutside = "this address is that of this computer"
)

var (
	errOwn     = errors.New(errOutside)
	errPrivate = errors.New("this address is in the network here, and not on the internet")
)

// allows says whether a host is on the list, and whether it is one of the person, which can be in the network here.
func (g *gate) allows(hostport string) (own, ok bool) {
	host, port, err := net.SplitHostPort(strings.ToLower(hostport))
	if err != nil {
		return false, false
	}
	host = strings.TrimSuffix(host, ".")
	if port == "443" {
		if slices.Contains(g.own, host) {
			return !slices.Contains(g.abroad, host), true
		}
		return false, !g.only && slices.Contains(usualHosts, host)
	}
	host = net.JoinHostPort(host, port)
	return !slices.Contains(g.abroad, host), slices.Contains(g.own, host)
}

// ServeHTTP takes `CONNECT host:443` and carries the bytes. What is in them is between the program
// and that host.
func (g *gate) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodConnect {
		if r.URL.Host != "" { // else somebody asks the proxy itself
			g.note(&g.refused, r.Host)
		}
		http.Error(w, "A box fetches over https only.", http.StatusForbidden)
		return
	}
	own, ok := g.allows(r.Host)
	if !ok {
		g.note(&g.refused, r.Host)
		if g.only {
			http.Error(w, "This step does not name "+r.Host+" among its hosts.", http.StatusForbidden)
			return
		}
		http.Error(w, "A box does not reach "+r.Host+". The person who runs this Agenity can allow it under Connectors.", http.StatusForbidden)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), reachTime)
	defer cancel()
	there, err := g.reach(ctx, r.Host, own)
	if err != nil {
		if r.Context().Err() == nil { // else the program did not wait
			g.note(&g.failed, r.Host)
			if len(g.abroad) > 0 && (errors.Is(err, errPrivate) || errors.Is(err, errOwn)) {
				g.note(&g.inside, r.Host)
			}
		}
		http.Error(w, r.Host+" was not reached: "+err.Error(), http.StatusBadGateway)
		return
	}
	defer there.Close()
	here, rest, err := http.NewResponseController(w).Hijack()
	if err != nil {
		return
	}
	defer here.Close()
	_ = here.SetDeadline(time.Time{})
	if _, err := io.WriteString(here, "HTTP/1.1 200 OK\r\n\r\n"); err != nil {
		return
	}
	over := make(chan struct{}, 2)
	carry := func(to io.Writer, from io.Reader) {
		n, _ := io.Copy(to, from)
		g.mu.Lock()
		g.bytes += n
		g.mu.Unlock()
		over <- struct{}{}
	}
	go carry(there, rest.Reader)
	go carry(counted{here, &g.came}, there)
	<-over // TLS says itself when one side has finished
}

// counted counts what goes through it at once, so that somebody sees whether something still comes.
type counted struct {
	to io.Writer
	n  *atomic.Int64
}

func (c counted) Write(b []byte) (int, error) {
	n, err := c.to.Write(b)
	c.n.Add(int64(n))
	return n, err
}

func (g *gate) note(where *[]string, hostport string) {
	host, port, err := net.SplitHostPort(strings.ToLower(hostport))
	if err != nil {
		host, port = strings.ToLower(hostport), ""
	}
	if port != "443" && port != "" && port != "80" {
		host = net.JoinHostPort(host, port)
	}
	if name, err := asHost(host); err == nil { // it stands on a page, and a program chose it
		g.mu.Lock()
		defer g.mu.Unlock()
		if !slices.Contains(*where, name) && len(*where) < mostNoted {
			*where = append(*where, name)
		}
	}
}

// seen is what the gate has noted since the last time, and how much went through it.
func (g *gate) seen() (refused, failed []string, bytes int64) {
	g.mu.Lock()
	defer g.mu.Unlock()
	refused, failed, bytes = g.refused, g.failed, g.bytes
	g.refused, g.failed, g.bytes = nil, nil, 0
	return refused, failed, bytes
}

// led are the hosts of abroad that lead into the network here, since the last time.
func (g *gate) led() (inside []string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	inside, g.inside = g.inside, nil
	return inside
}

// reach opens a connection to a host: directly, or through the proxy that Agenity itself has.
func (g *gate) reach(ctx context.Context, hostport string, own bool) (net.Conn, error) {
	proxy := g.proxy
	if proxy == nil {
		proxy = http.ProxyFromEnvironment
	}
	by, err := proxy(&http.Request{URL: &url.URL{Scheme: "https", Host: hostport}})
	if err != nil {
		return nil, errors.New("the setting of the proxy of Agenity cannot be read") // a password can be in it
	}
	dialer := g.dialer
	if dialer == nil {
		dialer = func(c control) dial { return (&net.Dialer{Timeout: reachTime, Control: c}).DialContext }
	}
	if by != nil {
		return through(ctx, by, hostport, dialer(nil))
	}
	// Each address is looked at when it is dialled, and not the name before: between the two a name
	// can get another address.
	return dialer(func(_, address string, _ syscall.RawConn) error { return mayReach(address, own) })(ctx, "tcp", hostport)
}

// mayReach says whether an address may be dialled for a box. own is for a host that the person has
// added: that can be in the network at home.
func mayReach(address string, own bool) error {
	at, err := netip.ParseAddrPort(address)
	if err != nil {
		return err
	}
	ip := at.Addr().Unmap().WithZone("")
	if !ip.IsGlobalUnicast() { // loopback, link-local with the data of a cloud, multicast, nothing at all
		return errOwn
	}
	mine, err := net.InterfaceAddrs()
	if err != nil {
		return err
	}
	for _, one := range mine {
		if of, err := netip.ParsePrefix(one.String()); err == nil && of.Addr().Unmap() == ip {
			return errOwn
		}
	}
	if !own && (ip.IsPrivate() || shared.Contains(ip)) {
		return errPrivate
	}
	return nil
}

var shared = netip.MustParsePrefix("100.64.0.0/10") // of a provider, and of networks such as Tailscale

// through asks another proxy for the connection.
func through(ctx context.Context, by *url.URL, hostport string, dial dial) (net.Conn, error) {
	port := map[string]string{"http": "80", "https": "443"}[by.Scheme]
	if port == "" {
		return nil, fmt.Errorf("Agenity cannot use a proxy of the kind %q for a box", by.Scheme)
	}
	c, err := dial(ctx, "tcp", net.JoinHostPort(by.Hostname(), cmp.Or(by.Port(), port)))
	if err != nil {
		return nil, errors.New("the proxy of Agenity does not answer")
	}
	stop := context.AfterFunc(ctx, func() { _ = c.Close() })
	if by.Scheme == "https" {
		c = tls.Client(c, &tls.Config{ServerName: by.Hostname()})
	}
	ask := &http.Request{Method: http.MethodConnect, URL: &url.URL{Opaque: hostport}, Host: hostport, Header: http.Header{}}
	if by.User != nil {
		password, _ := by.User.Password()
		ask.Header.Set("Proxy-Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(by.User.Username()+":"+password)))
	}
	err = ask.Write(c)
	answer := bufio.NewReader(c)
	if err == nil {
		var res *http.Response
		if res, err = http.ReadResponse(answer, ask); err == nil && res.StatusCode != http.StatusOK {
			err = errors.New("the proxy of Agenity said " + res.Status)
		}
	}
	if !stop() && err == nil {
		err = ctx.Err()
	}
	if err != nil {
		_ = c.Close()
		return nil, err
	}
	return begun{c, answer}, nil
}

// begun is a connection of which something may have been read already.
type begun struct {
	net.Conn
	from *bufio.Reader
}

func (b begun) Read(p []byte) (int, error) { return b.from.Read(p) }
