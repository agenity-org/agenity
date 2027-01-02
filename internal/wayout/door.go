package wayout

import (
	"cmp"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Audience is who the token of Agenity's service account has to be made for, so that it opens nothing else, and no other
// token of the account opens this.
const Audience = "agenity-way-out"

// The headers of the CONNECT: a call names what it is for, and a refusal its verdict.
const (
	forHeader     = "Agenity-For"
	verdictHeader = "Agenity-Verdict"
	keysHeader    = "Agenity-Keys" // the public keys of the cluster in base64, when the door has said that it has none
)

// Verdict is what came of a connection.
type Verdict string

const (
	admitted Verdict = "admitted"
	stranger Verdict = "stranger" // it has no token of the one account, or none that counts
	noKeys   Verdict = "no-keys"  // nobody can be known, because the key of the cluster is not there
	full     Verdict = "full"
	noCall   Verdict = "no-connect" // it asks for something else than a connection
	broken   Verdict = "broken"     // it cannot be taken over, so nothing was carried
	otherWay Verdict = "not-443"
	noName   Verdict = "no-name" // an address in numbers, or nothing at all
	inside   Verdict = "inside"  // it leads into a network that is not the open internet
	unknown  Verdict = "unknown" // nobody knows the name
	silent   Verdict = "silent"
)

// says is a verdict for the log of whoever asked, and its status.
var says = map[Verdict]struct {
	status int
	words  string
}{
	stranger: {http.StatusProxyAuthRequired, "This way out is for the program of Agenity alone."},
	noKeys:   {http.StatusServiceUnavailable, "The public keys of the cluster are not there yet."},
	full:     {http.StatusServiceUnavailable, "Too many connections are open."},
	noCall:   {http.StatusMethodNotAllowed, "This way out takes only CONNECT."},
	broken:   {http.StatusInternalServerError, "This connection cannot carry anything."},
	otherWay: {http.StatusForbidden, "This way out leads only to port 443."},
	noName:   {http.StatusForbidden, "This way out takes the name of a host, and no address."},
	inside:   {http.StatusForbidden, "This name leads to an address that is not on the open internet."},
	unknown:  {http.StatusBadGateway, "Nobody knows this name."},
	silent:   {http.StatusGatewayTimeout, "The host does not answer."},
}

// Door is the other end of the way, in a Pod of its own. It takes `CONNECT host:443` from one service account, looks the name
// up, and carries the bytes to an address that it has checked. What is in them is between Agenity and the host. See
// docs/adr/0091.
type Door struct {
	// From is the account of Agenity: system:serviceaccount:<namespace>:<name>. WhoIs says whose token one is, "" for none.
	From  string
	WhoIs func(ctx context.Context, token, audience string) (string, error)
	// Hear gets the public keys of the cluster that a call brings along. WhoIs answers with an error while it needs one.
	Hear func(keys []byte)
	// Not are the domains of the installation itself, with commas between them. Their gate is in the cluster, and who comes to it
	// from here would look like somebody from the internet.
	Not string
	// Most is the number of connections at once, and Still how long one may be without a byte.
	Most  int
	Still time.Duration
	// Log takes one line for each connection.
	Log io.Writer

	lookup func(ctx context.Context, host string) ([]netip.Addr, error)
	dial   func(ctx context.Context, network, address string) (net.Conn, error)

	open    atomic.Int64
	writing sync.Mutex
}

// reachTime is for the name and the connection together. It is shorter than Patience, so that the reason comes back in time.
const reachTime = Patience - 2*time.Second

func (d *Door) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet && r.RequestURI == "/healthz" {
		return
	}
	_, port, _ := net.SplitHostPort(r.Host)
	host := strings.TrimSuffix(strings.ToLower(hostOnly(r.Host)), ".")
	refuses := func(is Verdict) {
		d.writes(r, host, is)
		w.Header().Set(verdictHeader, string(is))
		http.Error(w, says[is].words, says[is].status)
	}
	if r.Method != http.MethodConnect {
		refuses(noCall)
		return
	}
	defer d.open.Add(-1)
	many := d.open.Add(1)
	there, is := net.Conn(nil), d.knows(r)
	switch {
	case is != admitted:
	case many > int64(d.Most):
		is = full
	case port != "443":
		is = otherWay
	default:
		there, is = d.reach(r.Context(), host)
	}
	if is != admitted {
		refuses(is)
		return
	}
	defer there.Close()
	here, rest, err := http.NewResponseController(w).Hijack()
	if err != nil {
		refuses(broken)
		return
	}
	defer here.Close()
	d.writes(r, host, is)
	if _, err := io.WriteString(here, "HTTP/1.1 200 OK\r\n\r\n"); err == nil {
		carry(here, rest.Reader, there, d.Still)
	}
}

// knows says whether this is the program of Agenity.
func (d *Door) knows(r *http.Request) Verdict {
	token, ok := strings.CutPrefix(r.Header.Get("Proxy-Authorization"), "Bearer ")
	if !ok || d.From == "" {
		return stranger
	}
	if keys, err := base64.StdEncoding.DecodeString(r.Header.Get(keysHeader)); err == nil && len(keys) > 0 && d.Hear != nil {
		d.Hear(keys)
	}
	switch who, err := d.WhoIs(r.Context(), token, Audience); {
	case err != nil:
		return noKeys
	case who != d.From:
		return stranger
	}
	return admitted
}

// whoFor is what may stand in the log: the name of a connector as Agenity writes it, and nothing that somebody typed.
var whoFor = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,79}$`)

func (d *Door) writes(r *http.Request, host string, is Verdict) {
	who := r.Header.Get(forHeader)
	entry{For: &who, Host: host, Verdict: is}.writes(d.Log, &d.writing)
}

// entry is the one line of a connection. It has the name of the host, and nothing else of what was asked.
type entry struct {
	Time    string  `json:"time"`
	For     *string `json:"for,omitempty"`   // the connector, or
	Agent   *string `json:"agent,omitempty"` // the agent that it is for
	Host    string  `json:"host"`
	Verdict Verdict `json:"verdict"`
}

func (e entry) writes(to io.Writer, one *sync.Mutex) {
	if !hostName.MatchString(e.Host) {
		e.Host = "" // it can be anything
	}
	if e.For != nil && !whoFor.MatchString(*e.For) {
		e.For = new(string)
	}
	e.Time = time.Now().UTC().Format(time.RFC3339)
	one.Lock()
	defer one.Unlock()
	_ = json.NewEncoder(to).Encode(e)
}

// hostName has a point in it: what has none is the name of something in this cluster. The last part is no number, as in
// 127.1, which some programs read as an address.
var hostName = regexp.MustCompile(`^([a-z0-9_]([a-z0-9_-]{0,61}[a-z0-9])?\.)+[a-z]([a-z0-9-]{0,61}[a-z0-9])?$`)

// IsHost says whether this is the name of a host as the internet has them: small letters, no port, and no address in numbers.
func IsHost(host string) bool {
	return len(host) <= 253 && hostName.MatchString(host) && !ofNetwork(host)
}

// notOutside are the ends of names that no host on the internet has.
var notOutside = []string{".local", ".localhost", ".internal", ".svc", ".home.arpa"}

func ofNetwork(host string) bool {
	return slices.ContainsFunc(notOutside, func(end string) bool { return strings.HasSuffix(host, end) })
}

// reach looks a name up once, and connects to one of the addresses that came. All of them have to be on the open internet:
// whoever owns a name decides where it leads, and can change that at any moment.
func (d *Door) reach(ctx context.Context, host string) (net.Conn, Verdict) {
	if len(host) > 253 || !hostName.MatchString(host) {
		return nil, noName
	}
	if ofNetwork(host) || under(host, d.Not) {
		return nil, inside
	}
	ctx, cancel := context.WithTimeout(ctx, reachTime)
	defer cancel()
	lookup, dial := d.lookup, d.dial
	if lookup == nil {
		lookup = func(ctx context.Context, host string) ([]netip.Addr, error) {
			return net.DefaultResolver.LookupNetIP(ctx, "ip", host)
		}
	}
	if dial == nil {
		dial = (&net.Dialer{}).DialContext
	}
	all, err := lookup(ctx, host+".") // with the point nobody tries it as a name of the cluster first
	var no *net.DNSError
	switch {
	case errors.As(err, &no) && no.IsNotFound, err == nil && len(all) == 0:
		return nil, unknown
	case err != nil:
		return nil, silent
	case slices.ContainsFunc(all, func(ip netip.Addr) bool { return !outside(ip) }):
		return nil, inside
	}
	slices.SortStableFunc(all, func(a, b netip.Addr) int { return cmp.Compare(a.Unmap().BitLen(), b.Unmap().BitLen()) }) // many networks have no way for version 6
	all = all[:min(len(all), 4)]
	for i, ip := range all {
		until, _ := ctx.Deadline()
		one, done := context.WithTimeout(ctx, time.Until(until)/time.Duration(len(all)-i))
		c, err := dial(one, "tcp", netip.AddrPortFrom(ip.Unmap(), 443).String())
		done()
		if err == nil {
			return c, admitted
		}
	}
	return nil, silent
}

// notOpen are the networks that are not the open internet, by the registries of IANA for addresses with a special purpose,
// and one address of a cloud for its own machines. The chart closes the same ones (templates/way-out.yaml).
var notOpen = nets("0.0.0.0/8", "10.0.0.0/8", "100.64.0.0/10", "127.0.0.0/8", "168.63.129.16/32", "169.254.0.0/16", "172.16.0.0/12",
	"192.0.0.0/24", "192.0.2.0/24", "192.88.99.0/24", "192.168.0.0/16", "198.18.0.0/15", "198.51.100.0/24",
	"203.0.113.0/24", "224.0.0.0/4", "240.0.0.0/4",
	"2001::/23", "2001:db8::/32", "2002::/16", "3fff::/20")

// openSix is all of version 6 that is given out at all. What holds an address of version 4 inside lies outside of it, or in
// notOpen.
var openSix = netip.MustParsePrefix("2000::/3")

func nets(all ...string) (out []netip.Prefix) {
	for _, one := range all {
		out = append(out, netip.MustParsePrefix(one))
	}
	return out
}

// outside says whether an address is on the open internet.
func outside(ip netip.Addr) bool {
	if ip.Zone() != "" {
		return false
	}
	ip = ip.Unmap()
	return ip.IsValid() && (ip.Is4() || openSix.Contains(ip)) && !slices.ContainsFunc(notOpen, func(n netip.Prefix) bool { return n.Contains(ip) })
}
