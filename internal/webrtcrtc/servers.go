package webrtcrtc

import (
	"context"
	"errors"
	"net"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/pion/webrtc/v4"
)

// A computer that stands behind a router does not know how the internet sees it. It asks a server that says so (STUN, RFC 8489), and tells
// the other computer what it heard. Any such server does, several are asked at once, and every answer is one way more to try. Which ones
// there are is not said here: internal/connectors has them, one for each connector of the kind "way"
// (docs/adr/0102-small-tools-and-addresses-are-connectors.md).

var plugged func() []string

// Plug says who knows the servers. It is called while the program starts, or by a test. With nil nobody does, as in the phone app.
func Plug(servers func() []string) { plugged = servers }

// Servers are the addresses of the servers to ask, each like stun:stun.example.org:3478. known is false where nobody says which there are.
func Servers() (all []string, known bool) {
	if plugged == nil {
		return nil, false
	}
	return plugged(), true
}

// DefaultICEServers are Servers, as a connection takes them.
func DefaultICEServers() []webrtc.ICEServer {
	all, _ := Servers()
	return Asked(all)
}

// Asked are these servers as a connection takes them. What is no address of one is left out: one such entry would end every connection.
func Asked(addresses []string) (all []webrtc.ICEServer) {
	for _, one := range addresses {
		if HostOf(one) != "" {
			all = append(all, webrtc.ICEServer{URLs: []string{one}})
		}
	}
	return all
}

var aHost = regexp.MustCompile(`^[a-z0-9:._-]{1,253}$`)

// HostOf is the host of such a server with its port, and "" when this is no address of one.
func HostOf(address string) string {
	u, err := url.Parse(address)
	if err != nil || u.Scheme != "stun" || u.RawQuery != "" || u.Fragment != "" {
		return ""
	}
	host, port, err := net.SplitHostPort(strings.ToLower(u.Opaque))
	if err != nil {
		host, port = strings.ToLower(u.Opaque), "3478"
	}
	if n, err := strconv.ParseUint(port, 10, 16); err != nil || n == 0 || !aHost.MatchString(host) {
		return ""
	}
	return net.JoinHostPort(host, port)
}

var errSilent = errors.New("it does not answer")

// Seen asks one server how the internet sees this computer, in the way of a connection. The error is that it does not say it.
func Seen(ctx context.Context, address string) error {
	g, err := webrtc.NewAPI().NewICEGatherer(webrtc.ICEGatherOptions{ICEServers: Asked([]string{address})})
	if err != nil {
		return err
	}
	defer g.Close()
	says := make(chan bool, 1)
	g.OnLocalCandidate(func(c *webrtc.ICECandidate) { // nil is the end of all
		if c == nil || c.Typ == webrtc.ICECandidateTypeSrflx {
			select {
			case says <- c != nil:
			default:
			}
		}
	})
	if err := g.Gather(); err != nil {
		return err
	}
	select {
	case seen := <-says:
		if seen {
			return nil
		}
		return errSilent
	case <-ctx.Done():
		return errSilent
	}
}
