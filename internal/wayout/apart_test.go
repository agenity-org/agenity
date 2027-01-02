package wayout

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"syscall"
	"testing"
)

// Where somebody else can run in the container of Agenity the token is no border. So nobody asks the way out there: the calls go as
// if there was none, and whoever reads why nothing answers reads that too (docs/adr/0094).
func TestTheWayOutStaysUnused(t *testing.T) {
	o := opens(t, echoes(t))
	var direct []string
	directly := func(_ context.Context, _, address string) (net.Conn, error) {
		direct = append(direct, address)
		return nil, &net.OpError{Op: "dial", Err: syscall.ETIMEDOUT}
	}
	calls := Around(&http.Transport{DialContext: directly}).For("learn", nil)
	const why = ": this installation has a way out for the calls to what is connected, and Agenity does not use it, because agents may run in its own container here. Whoever runs the installation has allowed that with AGENITY_AGENTS_BESIDE, and closes it by taking that out."
	t.Setenv("CHEPHERD_AGENTS_BESIDE", "1")
	for _, says := range []string{"", "0"} {
		t.Setenv("CHEPHERD_AGENTS_APART", says)
		direct = nil
		_, err := Over("learn", directly)(t.Context(), "tcp", "learn.example.com:443")
		if err == nil || strings.Join(direct, " ") != "learn.example.com:443" {
			t.Errorf("%q: %v, directly %q", says, err, direct)
		}
		if env, ends, err := Beside("git", "learn.example.com"); len(env) != 0 || err != nil {
			t.Errorf("%q: git gets %q, %v", says, env, err)
		} else {
			ends()
		}
		if got, _ := gets(t, calls, "https://learn.example.com"); got != "learn.example.com does not answer. The network where Agenity runs may be closed for it"+why {
			t.Errorf("%q: a person reads %q", says, got)
		}
		if got, _ := gets(t, calls, "https://git.agents.svc"); strings.Contains(got, "way out") {
			t.Errorf("%q: it has nothing to do with this one: %q", says, got)
		}
	}
	if dialed, log := o.did(); len(dialed) != 0 || log != "" {
		t.Errorf("the way out was asked: %q\n%s", dialed, log)
	}
	for _, says := range [][2]string{{"1", "1"}, {"", ""}} { // the older word wins, and without any it is used
		t.Setenv("CHEPHERD_AGENTS_APART", says[0])
		t.Setenv("CHEPHERD_AGENTS_BESIDE", says[1])
		if Unused() != "" {
			t.Errorf("%q: it is used, and the log says %q", says, Unused())
		}
	}
	c, err := Over("learn", directly)(t.Context(), "tcp", "learn.example.com:443")
	if err != nil {
		t.Fatalf("with it: %v", err)
	}
	c.Close()
	t.Setenv("CHEPHERD_WAY_OUT", "")
	if got, _ := gets(t, calls, "https://learn.example.com"); strings.Contains(got, "way out") {
		t.Errorf("there is none, and a person reads %q", got)
	}
}

// The names of the installation itself lead to its gate. Whoever comes there over the way out would look like somebody from the
// internet. So it leads to none of them, and looks none up.
func TestTheDoorLeadsToNoNameOfTheInstallation(t *testing.T) {
	o := opens(t, echoes(t))
	o.Not = "cloud.example.com, acme.example.net,"
	for _, name := range []string{"cloud.example.com.", "git.cloud.example.com.", "shop.acme.example.net.", "othercloud.example.com."} {
		o.names[name] = []string{"93.184.216.34", "93.184.216.34"}
	}
	for host, want := range map[string]error{"cloud.example.com": inside, "git.cloud.example.com": inside, "Shop.Acme.Example.NET.": inside, "othercloud.example.com": nil} {
		c, err := connect(t.Context(), "learn", host+":443")
		if !errors.Is(err, want) {
			t.Errorf("%s: %v", host, err)
		}
		if c != nil {
			c.Close()
		}
	}
	if dialed, log := o.did(); len(dialed) != 1 || len(o.names["git.cloud.example.com."]) != 2 || strings.Count(log, `"verdict":"inside"`) != 3 {
		t.Errorf("dialed %q\n%s", dialed, log)
	}
}

// What is no call, and a connection that nobody can take over, have their line too. The health of the Pod has none.
func TestWhatIsNoConnectionHasItsLine(t *testing.T) {
	o := opens(t, echoes(t))
	asks := func(method, target, host string) int {
		r := httptest.NewRequest(method, target, nil)
		r.Host = host
		r.Header.Set("Proxy-Authorization", "Bearer good")
		w := httptest.NewRecorder() // nobody can take this one over
		o.ServeHTTP(w, r)
		return w.Code
	}
	for _, c := range []struct {
		method, target, host string
		code                 int
		line                 string
	}{
		{http.MethodGet, "/healthz", "10.0.0.7:9093", http.StatusOK, ""},
		{http.MethodGet, "http://learn.example.com/a?secret=words", "learn.example.com", http.StatusMethodNotAllowed, `"host":"learn.example.com","verdict":"no-connect"}`},
		{http.MethodPost, "/healthz", "169.254.169.254", http.StatusMethodNotAllowed, `"host":"","verdict":"no-connect"}`},
		{http.MethodConnect, "/", "learn.example.com:443", http.StatusInternalServerError, `"host":"learn.example.com","verdict":"broken"}`},
	} {
		_, before := o.did()
		code := asks(c.method, c.target, c.host)
		_, log := o.did()
		line := strings.TrimPrefix(log, before)
		if code != c.code || c.line == "" && line != "" || !strings.Contains(line, c.line) || strings.Count(line, "\n") > 1 || strings.Contains(line, "secret") {
			t.Errorf("%s %s: %d, %q", c.method, c.target, code, line)
		}
	}
}
