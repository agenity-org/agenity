package wayout

import (
	"cmp"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"errors"
	"io"
	"net"
	"net/http"
	"slices"
	"strings"
	"time"
)

// Everything that Agenity itself calls for what somebody has connected goes over one of these. Where there is no way out,
// For and Beside change nothing. An agent gets neither: its network is the one that its project has (docs/adr/0091).

// For is the transport for the calls for one connector. who is its ID, for the line about a connection, and names says whether
// the connector names a host, as the list does that a person reads before they say yes. nil is for a client that goes only to
// an address that a person has typed. A host without a name goes as ever: directly.
func For(who string, names func(host string) bool) http.RoundTripper { return all.For(who, names) }

// For is the same, for a way of its own.
func (w *Way) For(who string, names func(host string) bool) http.RoundTripper {
	return chosen{w, who, names}
}

type chosen struct {
	way   *Way
	who   string
	names func(host string) bool
}

func (c chosen) RoundTrip(r *http.Request) (*http.Response, error) {
	host := strings.TrimSuffix(strings.ToLower(r.URL.Hostname()), ".")
	if r.URL.Scheme != "https" || !Goes(net.JoinHostPort(host, cmp.Or(r.URL.Port(), "443"))) {
		return c.way.RoundTrip(r)
	}
	if c.names == nil || c.names(host) {
		return carries(c.way.over(c.who), r)
	}
	a, err := c.way.RoundTrip(r)
	if is := (*Silent)(nil); errors.As(err, &is) {
		is.unnamed = true
	}
	return a, err
}

// CloseIdleConnections is what http.Client asks for.
func (c chosen) CloseIdleConnections() { c.way.CloseIdleConnections() }

// CloseIdleConnections closes those of all.
func (w *Way) CloseIdleConnections() {
	w.by.CloseIdleConnections()
	w.mu.Lock()
	defer w.mu.Unlock()
	for _, t := range w.out {
		t.CloseIdleConnections()
	}
}

// over is the transport for one connector: a connection is never that of another one, so that the line about it is true.
func (w *Way) over(who string) *http.Transport {
	w.mu.Lock()
	defer w.mu.Unlock()
	t := w.out[who]
	if t == nil {
		t = w.by.Clone()
		t.Proxy, t.DialContext = nil, Over(who, w.by.DialContext)
		if w.out == nil {
			w.out = map[string]*http.Transport{}
		}
		w.out[who] = t
	}
	return t
}

// Beside is the way out for a program that Agenity starts for one call, such as git. It is a proxy on this computer that lives as
// long as the program does: env has its address and a password of its own, and the token of Agenity stays here. hosts are those
// that somebody has named, each with its port where that is not 443, and every other one is called directly. Without a way
// out to any of them env is empty. ends is never nil.
func Beside(who string, hosts ...string) (env []string, ends func(), err error) {
	named := slices.DeleteFunc(slices.Clone(hosts), func(host string) bool { return !Goes(withPort(host)) })
	if len(named) == 0 {
		return nil, func() {}, nil
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, func() {}, err
	}
	directly := (&net.Dialer{Timeout: Patience, KeepAlive: 30 * time.Second}).DialContext
	password, over := rand.Text(), Over(who, directly)
	runs, quit := context.WithCancel(context.Background())
	proxy := &http.Server{ReadHeaderTimeout: Patience, BaseContext: func(net.Listener) context.Context { return runs }, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, shown, _ := proxyAuth(r); subtle.ConstantTimeCompare([]byte(shown), []byte(password)) != 1 {
			w.Header().Set("Proxy-Authenticate", `Basic realm="Agenity"`) // git asks without one first
			http.Error(w, "This proxy is for one program.", http.StatusProxyAuthRequired)
			return
		}
		if r.Method != http.MethodConnect {
			http.Error(w, "This proxy takes only CONNECT.", http.StatusMethodNotAllowed)
			return
		}
		dial := directly
		if slices.ContainsFunc(named, func(host string) bool { return strings.EqualFold(withPort(host), r.Host) }) {
			dial = over
		}
		there, err := dial(r.Context(), "tcp", r.Host)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		defer there.Close()
		here, rest, err := http.NewResponseController(w).Hijack()
		if err != nil {
			return
		}
		defer here.Close()
		defer context.AfterFunc(runs, func() { _, _ = here.Close(), there.Close() })()
		if _, err := io.WriteString(here, "HTTP/1.1 200 OK\r\n\r\n"); err == nil {
			carry(here, rest.Reader, there, besideStill)
		}
	})}
	go func() { _ = proxy.Serve(l) }()
	at := "http://agenity:" + password + "@" + l.Addr().String()
	return []string{"HTTPS_PROXY=" + at, "https_proxy=" + at, "NO_PROXY=", "no_proxy="}, func() { quit(); _ = proxy.Close() }, nil
}

// besideStill is longer than the way out itself waits for a byte: that one ends a connection.
const besideStill = time.Hour

func withPort(host string) string {
	if _, _, err := net.SplitHostPort(host); err == nil {
		return host
	}
	return net.JoinHostPort(host, "443")
}

func proxyAuth(r *http.Request) (user, password string, ok bool) {
	return (&http.Request{Header: http.Header{"Authorization": r.Header["Proxy-Authorization"]}}).BasicAuth()
}

// carry brings the bytes both ways until one side has finished (TLS says so itself), or until nothing came for too long.
func carry(here net.Conn, from io.Reader, there net.Conn, still time.Duration) {
	_ = here.SetDeadline(time.Time{})
	late := time.AfterFunc(still, func() { _, _ = here.Close(), there.Close() })
	defer late.Stop()
	over := make(chan struct{}, 2)
	way := func(to io.Writer, from io.Reader) {
		_, _ = io.Copy(to, alive{from, func() { late.Reset(still) }})
		over <- struct{}{}
	}
	go way(there, from)
	go way(here, there)
	<-over
}

// alive says each time that something came.
type alive struct {
	io.Reader
	came func()
}

func (a alive) Read(b []byte) (int, error) {
	n, err := a.Reader.Read(b)
	if n > 0 {
		a.came()
	}
	return n, err
}
