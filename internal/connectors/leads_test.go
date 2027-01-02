package connectors

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"

	"golang.org/x/net/dns/dnsmessage"

	"github.com/agenity-org/agenity/internal/connectors/there"
	"github.com/agenity-org/agenity/internal/connectors/there/standin"
)

// names lets made-up names lead to these addresses, as whoever owns them can have it.
func names(t *testing.T, all map[string][]string) {
	t.Helper()
	at, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { at.Close() })
	go func() {
		b := make([]byte, 1500)
		for {
			n, from, err := at.ReadFrom(b)
			if err != nil {
				return
			}
			var q dnsmessage.Message
			if q.Unpack(b[:n]) != nil || len(q.Questions) != 1 {
				continue
			}
			a := dnsmessage.Message{Header: dnsmessage.Header{ID: q.ID, Response: true, Authoritative: true, RecursionAvailable: true}, Questions: q.Questions}
			is, known := all[strings.TrimSuffix(q.Questions[0].Name.String(), ".")]
			if !known {
				a.RCode = dnsmessage.RCodeNameError
			}
			for _, one := range is {
				if ip := netip.MustParseAddr(one); q.Questions[0].Type == dnsmessage.TypeA && ip.Is4() {
					a.Answers = append(a.Answers, dnsmessage.Resource{Header: dnsmessage.ResourceHeader{Name: q.Questions[0].Name, Type: dnsmessage.TypeA, Class: dnsmessage.ClassINET, TTL: 1}, Body: &dnsmessage.AResource{A: ip.As4()}})
				}
			}
			if out, err := a.Pack(); err == nil {
				_, _ = at.WriteTo(out, from)
			}
		}
	}()
	was := net.DefaultResolver
	net.DefaultResolver = &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "udp", at.LocalAddr().String())
	}}
	t.Cleanup(func() { net.DefaultResolver = was })
}

func TestWhereANameLeads(t *testing.T) {
	names(t, map[string][]string{
		"out.example": {"203.0.113.7", "198.51.100.7"}, "here.example": {"10.0.0.7", "127.0.0.1"}, "both.example": {"203.0.113.7", "10.0.0.7"}, "turned.example": {"10.0.0.7", "203.0.113.7"},
		"never.example": {"203.0.113.7", "10.0.0.7", "169.254.169.254"},
	})
	for host, is := range map[string]there.Place{
		"out.example": there.Outside, "here.example": there.Here, "both.example": there.Both, "turned.example": there.Both, "never.example": there.Never, "nobody.example": there.Outside,
	} {
		if got := where(t.Context(), host); got != is {
			t.Errorf("%s is %v, want %v", host, got, is)
		}
	}
}

// Where a name leads is written by whoever owns it. So a service outside is none of the network here because its name leads here as well, and
// it names no sign-in in that network.
func TestAServiceOutsideNamesNothingInTheNetworkHere(t *testing.T) {
	for what, leads := range map[string][]string{
		"https outside": {"203.0.113.7"}, "https outside and here": {"203.0.113.7", "127.0.0.1"}, "http outside": {"203.0.113.7"}, "http outside and here": {"203.0.113.7", "127.0.0.1"},
	} {
		t.Run(what, func(t *testing.T) {
			scheme, _, _ := strings.Cut(what, " ")
			names(t, map[string][]string{"tools.lake.example": leads, "wiki.house.example": {"10.0.0.7"}})
			s := standin.New(t)
			by, went := s.Named(scheme+"://tools.lake.example/mcp", scheme+"://wiki.house.example")
			w := there.Way{Where: where, Client: func(string) *http.Client { return calls(by) }}
			d, err := w.Find(t.Context(), scheme+"://tools.lake.example/mcp", there.Asks{Bearer: true})
			if d != nil || err == nil {
				t.Errorf("it would send a code to %+v", d)
			}
			for _, one := range went() {
				if strings.Contains(one, "wiki.house.example") {
					t.Errorf("Agenity went into the network here: %s (%v)", one, err)
				}
			}
		})
	}
}

// One whose name leads outside and here signs people in itself, or has somebody outside do it.
func TestAServiceWhoseNameLeadsToBoth(t *testing.T) {
	names(t, map[string][]string{"tools.lake.example": {"203.0.113.7", "10.0.0.7"}, "login.lake.example": {"203.0.113.8"}})
	for _, login := range []string{"https://login.lake.example", "https://tools.lake.example"} {
		w := there.Way{Where: where, Client: func(string) *http.Client {
			return calls(saidAt{
				"https://tools.lake.example/.well-known/oauth-protected-resource/mcp": `{"resource":"https://tools.lake.example/mcp","authorization_servers":["AT"]}`,
				login + "/.well-known/oauth-authorization-server": `{"issuer":"AT","authorization_endpoint":"AT/yes","token_endpoint":"AT/token","registration_endpoint":"AT/register",` +
					`"response_types_supported":["code"],"code_challenge_methods_supported":["S256"]}`,
			}.at(login))
		}}
		if d, err := w.Find(t.Context(), "https://tools.lake.example/mcp", there.Asks{Bearer: true}); err != nil || d.Token != login+"/token" {
			t.Errorf("with its sign-in at %s: %+v, %v", login, d, err)
		}
	}
}

// saidAt are what is said, by address.
type saidAt map[string]string

func (a saidAt) at(login string) saidAt {
	for address, says := range a {
		a[address] = strings.ReplaceAll(says, "AT", login)
	}
	return a
}

func (a saidAt) RoundTrip(r *http.Request) (*http.Response, error) {
	rec := httptest.NewRecorder()
	if says, is := a[r.URL.String()]; is {
		rec.Header().Set("Content-Type", "application/json")
		_, _ = rec.WriteString(says)
	} else {
		rec.WriteHeader(http.StatusNotFound)
	}
	return rec.Result(), nil
}
