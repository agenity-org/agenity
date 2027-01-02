package wayout

import (
	"bufio"
	"cmp"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/apart"
)

// Dialer opens a connection, as that of net does.
type Dialer = func(ctx context.Context, network, address string) (net.Conn, error)

// door is the address of the way out, as its installation says it. Without one everything goes directly. The token is that of
// the account of Agenity, for this alone, and the cluster lays a new one into its file every few minutes. Whoever runs beside
// Agenity could read it, so the way out is taken only where nobody does (docs/adr/0094).
func door() string {
	if !apart.Only() {
		return ""
	}
	return os.Getenv("CHEPHERD_WAY_OUT") // AGENITY_WAY_OUT
}

// Unused says why Agenity does not take the way out that its installation has, and "" where it does or there is none.
func Unused() string {
	if os.Getenv("CHEPHERD_WAY_OUT") == "" || apart.Only() {
		return ""
	}
	return "this installation has a way out for the calls to what is connected, and Agenity does not use it, because agents may run in its own container here. Whoever runs the installation has allowed that with AGENITY_AGENTS_BESIDE, and closes it by taking that out"
}

func tokenFile() string {
	return cmp.Or(os.Getenv("CHEPHERD_WAY_OUT_TOKEN_FILE"), "/var/run/agenity/way-out/token") // AGENITY_WAY_OUT_TOKEN_FILE
}

// bringsKeys is where Agenity gets the public keys of the cluster for the way out, which has no way to them (pods.Proved).
func bringsKeys(ctx context.Context) []byte {
	r, err := http.NewRequestWithContext(ctx, http.MethodGet, os.Getenv("CHEPHERD_WAY_OUT_KEYS"), nil) // AGENITY_WAY_OUT_KEYS
	if err != nil {
		return nil
	}
	a, err := (&http.Transport{DisableKeepAlives: true}).RoundTrip(r)
	if err != nil {
		return nil
	}
	defer a.Body.Close()
	keys, err := io.ReadAll(io.LimitReader(a.Body, 16<<10)) // the door reads 32 KB of headers
	if err != nil || a.StatusCode != http.StatusOK {
		return nil
	}
	return keys
}

// near says whether a host belongs to the platform that Agenity runs on, by the domains that the installation names. Their
// gateway is in the cluster, where the way out does not lead, and Agenity reaches it as ever.
func near(host string) bool { return under(host, os.Getenv("CHEPHERD_WAY_OUT_NOT")) } // AGENITY_WAY_OUT_NOT

// under says whether a host is one of these domains, with commas between them, or lies below one.
func under(host, domains string) bool {
	for domain := range strings.SplitSeq(domains, ",") {
		if domain = strings.TrimSpace(domain); domain != "" && (host == domain || strings.HasSuffix(host, "."+domain)) {
			return true
		}
	}
	return false
}

// Goes says whether a connection to this address takes the way out: where there is one, and for a name of the internet at
// port 443. Everything else is in the network here, and Agenity goes there itself, as ever.
func Goes(hostport string) bool { return door() != "" && leadsOut(hostport) }

func leadsOut(hostport string) bool {
	host, port, err := net.SplitHostPort(strings.ToLower(hostport))
	host = strings.TrimSuffix(host, ".")
	return err == nil && port == "443" && hostName.MatchString(host) && !ofNetwork(host) && !near(host)
}

// Over dials over the way out what takes it, and the rest directly. who is the connector that it is for, by its ID. The
// caller answers for it that somebody said yes to the host. An agent gets one only through Makers.
func Over(who string, directly Dialer) Dialer {
	return func(ctx context.Context, network, address string) (net.Conn, error) {
		if !Goes(address) {
			return directly(ctx, network, address)
		}
		c, err := connect(ctx, who, address)
		if errors.Is(err, inside) { // it has a name of the internet and is in the network here, as the Git server of a company
			if c, no := directly(ctx, network, address); no == nil || !unreached(no) {
				return c, no
			}
		}
		if err != nil && ctx.Err() == nil {
			return nil, &Silent{Host: strings.TrimSuffix(address, ":443"), Why: err}
		}
		return c, err
	}
}

func connect(ctx context.Context, who, hostport string) (net.Conn, error) {
	token, err := os.ReadFile(tokenFile())
	if err != nil {
		return nil, fmt.Errorf("%w: %w", stranger, err)
	}
	ctx, cancel := context.WithTimeout(ctx, Patience)
	defer cancel()
	shows := http.Header{"Proxy-Authorization": {"Bearer " + strings.TrimSpace(string(token))}, forHeader: {who}}
	c, err := asks(ctx, hostport, shows)
	if errors.Is(err, noKeys) { // it has begun anew, or the cluster signs with another key
		shows.Set(keysHeader, base64.StdEncoding.EncodeToString(bringsKeys(ctx)))
		return asks(ctx, hostport, shows)
	}
	return c, err
}

func asks(ctx context.Context, hostport string, shows http.Header) (net.Conn, error) {
	c, err := (&net.Dialer{KeepAlive: 30 * time.Second}).DialContext(ctx, "tcp", door())
	if err != nil {
		return nil, fmt.Errorf("%w: %w", shut, err)
	}
	c, answer, err := Ask(ctx, c, hostport, shows)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", shut, err)
	}
	switch is := Verdict(answer.Header.Get(verdictHeader)); {
	case answer.StatusCode == http.StatusOK:
		return c, nil
	case is == unknown:
		host, _, _ := net.SplitHostPort(hostport)
		return nil, &net.DNSError{Err: "no such host", Name: host, IsNotFound: true}
	case is == "":
		return nil, fmt.Errorf("%w: %s", shut, answer.Status)
	default:
		return nil, is
	}
}

// Ask asks the proxy at the other end of c for a connection to hostport, and returns what it answered. Without a yes c is
// closed.
func Ask(ctx context.Context, c net.Conn, hostport string, shows http.Header) (net.Conn, *http.Response, error) {
	stop := context.AfterFunc(ctx, func() { _ = c.Close() })
	r := &http.Request{Method: http.MethodConnect, URL: &url.URL{Opaque: hostport}, Host: hostport, Header: shows}
	err := r.Write(c)
	from := bufio.NewReader(c)
	var answer *http.Response
	if err == nil {
		answer, err = http.ReadResponse(from, r)
	}
	if !stop() && err == nil {
		err = ctx.Err()
	}
	if err != nil || answer.StatusCode != http.StatusOK {
		_ = c.Close()
		return nil, answer, err
	}
	return begun{c, from}, answer, nil
}

// begun is a connection of which something may have been read already.
type begun struct {
	net.Conn
	from *bufio.Reader
}

func (b begun) Read(p []byte) (int, error) { return b.from.Read(p) }

// shut is what Agenity itself says when the way out gives no answer.
const shut Verdict = "shut"

func (v Verdict) Error() string { return "the way out says: " + string(v) }

// about is a verdict as a person reads it, about the host that was called.
func (v Verdict) about(host string) string {
	const not = " was not called: the way out of this installation "
	switch v {
	case shut:
		return host + not + "does not answer. Try it again in a minute"
	case noKeys:
		return host + not + "is not ready yet. Try it again in a minute"
	case full:
		return host + not + "has too many connections open. Try it again in a minute"
	case stranger:
		return host + not + "does not know this Agenity. Whoever runs the installation has to look at it"
	case inside:
		return host + " lies in a network that is closed for Agenity: the way out of this installation leads only to the internet"
	case silent:
		return host + " does not answer"
	}
	return host + not + "refuses it (" + string(v) + ")"
}
