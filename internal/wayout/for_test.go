package wayout

import (
	"context"
	"encoding/base64"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"syscall"
	"testing"
)

// Agenity asks the way out for no host that no connector names, and for the others it says which connector it is for.
func TestNobodyAsksForAHostThatNoConnectorNames(t *testing.T) {
	s := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer s.Close()
	o := opens(t, s.Listener.Addr().String())
	o.names["other.example.com."] = []string{"93.184.216.35"}
	by := s.Client().Transport.(*http.Transport).Clone()
	by.TLSClientConfig.ServerName = "example.com"
	var direct []string
	by.DialContext = func(_ context.Context, _, address string) (net.Conn, error) {
		direct = append(direct, address)
		return nil, &net.OpError{Op: "dial", Err: syscall.ETIMEDOUT}
	}
	w := Around(by)
	learn := w.For("learn", func(host string) bool { return host == "learn.example.com" })
	for _, c := range []struct {
		address, direct, says string
	}{
		{"https://learn.example.com/mcp", "", ""},
		{"https://learn.example.com/other", "", ""},
		{"https://other.example.com", "other.example.com:443", "other.example.com does not answer. No connector names it, so Agenity called it directly, and the network here may be closed for it."},
		{"http://learn.example.com", "learn.example.com:80", "learn.example.com does not answer. The network where Agenity runs may be closed for it."},
		{"https://learn.example.com:8443", "learn.example.com:8443", "learn.example.com:8443 does not answer. The network where Agenity runs may be closed for it."},
	} {
		direct = nil
		says, err := gets(t, learn, c.address)
		if says != c.says || c.says == "" && err != nil || strings.Join(direct, " ") != c.direct {
			t.Errorf("%s: %q, %v, directly %q", c.address, says, err, direct)
		}
	}
	dialed, log := o.did()
	if len(dialed) != 1 || strings.Count(log, `"for":"learn","host":"learn.example.com","verdict":"admitted"`) != 1 {
		t.Errorf("one connection for both calls: %q\n%s", dialed, log)
	}

	// Another connector gets no connection of this one, and nothing goes over the way out where there is none.
	if _, err := gets(t, w.For("second", nil), "https://learn.example.com"); err != nil {
		t.Error(err)
	}
	if _, log := o.did(); !strings.Contains(log, `"for":"second"`) {
		t.Errorf("it took the connection of another one:\n%s", log)
	}
	t.Setenv("CHEPHERD_WAY_OUT", "")
	if direct = nil; true {
		_, _ = gets(t, learn, "https://learn.example.com")
	}
	if !slices.Equal(direct, []string{"learn.example.com:443"}) {
		t.Errorf("without a way out: directly %q", direct)
	}
}

// A program beside Agenity reaches the named host over the way out and the others as ever, with a password that is good as long
// as it runs. It never sees the token.
func TestAProgramBesideAgenity(t *testing.T) {
	echo := echoes(t)
	o := opens(t, echo)
	for _, hosts := range [][]string{nil, {""}, {"git.example.com:8443"}, {"git"}, {"10.0.0.7"}, {"http://git.example.com"}} {
		if env, ends, err := Beside("git", hosts...); env != nil || err != nil {
			t.Errorf("%q: %q, %v", hosts, env, err)
		} else {
			ends()
		}
	}
	env, ends, err := Beside("git", "Learn.example.com", "git.example.com:8443")
	if err != nil {
		t.Fatal(err)
	}
	defer ends()
	if slices.ContainsFunc(env, func(one string) bool { return strings.Contains(one, "good") }) || !slices.Contains(env, "NO_PROXY=") || !slices.Contains(env, "no_proxy=") {
		t.Errorf("its environment: %q", env)
	}
	at, err := url.Parse(strings.TrimPrefix(env[0], "HTTPS_PROXY="))
	if err != nil {
		t.Fatal(err)
	}
	asks := func(shown, host string) (net.Conn, *http.Response, error) {
		c, err := net.Dial("tcp", at.Host)
		if err != nil {
			return nil, nil, err
		}
		shows := http.Header{}
		if shown != "" {
			shows.Set("Proxy-Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(shown)))
		}
		return Ask(t.Context(), c, host, shows)
	}
	for _, shown := range []string{"", "agenity:", "agenity:nonsense"} {
		if _, a, err := asks(shown, "learn.example.com:443"); err != nil || a.StatusCode != http.StatusProxyAuthRequired || a.Header.Get("Proxy-Authenticate") == "" {
			t.Errorf("%q: %v, %v", shown, a, err)
		}
	}
	var open net.Conn
	for _, c := range []struct {
		host  string
		count int
	}{{"learn.example.com:443", 1}, {echo, 1}} {
		there, a, err := asks(at.User.String(), c.host)
		if err != nil || a.StatusCode != http.StatusOK {
			t.Fatalf("%s: %v, %v", c.host, a, err)
		}
		defer there.Close()
		if _, err := io.WriteString(there, "hello"); err != nil {
			t.Fatal(err)
		}
		said := make([]byte, 5)
		if _, err := io.ReadFull(there, said); string(said) != "hello" {
			t.Errorf("%s: %q, %v", c.host, said, err)
		}
		if dialed, _ := o.did(); len(dialed) != c.count {
			t.Errorf("%s: over the way out %q", c.host, dialed)
		}
		open = there
	}
	if _, log := o.did(); !strings.Contains(log, `"for":"git","host":"learn.example.com"`) {
		t.Error(log)
	}
	ends()
	if n, err := open.Read(make([]byte, 1)); err == nil {
		t.Errorf("a connection goes on after the program: %d", n)
	}
	if _, _, err := asks(at.User.String(), "learn.example.com:443"); err == nil {
		t.Error("the proxy is there after the program")
	}
}
