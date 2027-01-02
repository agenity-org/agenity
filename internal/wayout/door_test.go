package wayout

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

const ours = "system:serviceaccount:agents:agenity"

// open is a way out for a test, and what it did. Each host is at one address of the internet, and all of these are service.
type open struct {
	*Door
	mu     sync.Mutex
	dialed []string
	log    bytes.Buffer
	names  map[string][]string // the answers for a name, another time the next one
}

func (o *open) Write(b []byte) (int, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.log.Write(b)
}

func (o *open) did() (dialed []string, log string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	return append([]string(nil), o.dialed...), o.log.String()
}

// opens begins one and makes it that of this Agenity, with a good token. service is where its connections lead.
func opens(t *testing.T, service string) *open {
	t.Helper()
	o := &open{names: map[string][]string{"learn.example.com.": {"93.184.216.34"}}}
	o.Door = &Door{From: ours, Most: 4, Still: time.Minute, Log: o,
		WhoIs: func(_ context.Context, token, audience string) (string, error) {
			switch {
			case audience != Audience:
				return "", nil
			case token == "no keys":
				return "", errors.New("they are not there")
			}
			return map[string]string{"good": ours, "another": "system:serviceaccount:agents:default"}[token], nil
		},
		lookup: func(_ context.Context, host string) (all []netip.Addr, err error) {
			o.mu.Lock()
			defer o.mu.Unlock()
			answers, is := o.names[host]
			if !is {
				return nil, &net.DNSError{Name: host, IsNotFound: true}
			}
			for _, one := range strings.Fields(answers[0]) {
				all = append(all, netip.MustParseAddr(one))
			}
			if len(answers) > 1 {
				o.names[host] = answers[1:]
			}
			return all, nil
		},
		dial: func(ctx context.Context, network, address string) (net.Conn, error) {
			o.mu.Lock()
			o.dialed = append(o.dialed, address)
			o.mu.Unlock()
			return (&net.Dialer{}).DialContext(ctx, network, service)
		},
	}
	s := httptest.NewServer(o.Door)
	t.Cleanup(s.Close)
	t.Setenv("CHEPHERD_AGENTS_APART", "1") // without it nobody asks, see TestTheWayOutStaysUnused
	t.Setenv("CHEPHERD_WAY_OUT", strings.TrimPrefix(s.URL, "http://"))
	shows(t, "good")
	return o
}

// shows lays this token into the file of Agenity.
func shows(t *testing.T, token string) {
	t.Helper()
	file := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(file, []byte(token+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CHEPHERD_WAY_OUT_TOKEN_FILE", file)
}

// echoes is a service that says everything again.
func echoes(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func() { defer c.Close(); _, _ = io.Copy(c, c) }()
		}
	}()
	return l.Addr().String()
}

// A door that has just begun has no keys of the cluster. Agenity brings them, once.
func TestAgenityBringsTheKeys(t *testing.T) {
	o := opens(t, echoes(t))
	var heard []string
	knows := o.WhoIs
	o.WhoIs = func(ctx context.Context, token, audience string) (string, error) {
		if !slices.Contains(heard, "the keys") {
			return "", errors.New("they are not there")
		}
		return knows(ctx, token, audience)
	}
	o.Hear = func(keys []byte) { heard = append(heard, string(keys)) }
	get := func() error {
		c, err := connect(t.Context(), "learn", "learn.example.com:443")
		if err == nil {
			c.Close()
		}
		return err
	}
	if err := get(); !errors.Is(err, noKeys) {
		t.Errorf("nobody has them: %v", err)
	}
	from := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "the keys") }))
	defer from.Close()
	t.Setenv("CHEPHERD_WAY_OUT_KEYS", from.URL+"/keys")
	for range 2 {
		if err := get(); err != nil {
			t.Error(err)
		}
	}
	if len(heard) != 1 {
		t.Errorf("it heard %q", heard)
	}
}

// What belongs to the platform here is behind a gateway in the cluster, where the way out does not lead.
func TestTheHostsOfThePlatformAreNear(t *testing.T) {
	t.Setenv("CHEPHERD_AGENTS_APART", "1")
	t.Setenv("CHEPHERD_WAY_OUT", "127.0.0.1:1")
	t.Setenv("CHEPHERD_WAY_OUT_NOT", "cloud.example.com, acme.example.net,")
	for address, goes := range map[string]bool{
		"git.cloud.example.com:443": false, "Cloud.Example.com.:443": false, "shop.acme.example.net:443": false,
		"othercloud.example.com:443": true, "example.net:443": true, "learn.example.org:443": true, "learn.example.org:80": false,
	} {
		if got := Goes(address); got != goes {
			t.Errorf("%s: %v", address, got)
		}
	}
}

// Only one account gets a connection, and nobody hears more than that.
func TestWhoGetsAConnection(t *testing.T) {
	o := opens(t, echoes(t))
	for token, want := range map[string]error{"good": nil, "": stranger, "another": stranger, "nonsense": stranger, "no keys": noKeys} {
		shows(t, token)
		c, err := connect(t.Context(), "learn", "learn.example.com:443")
		if !errors.Is(err, want) {
			t.Errorf("%q: %v", token, err)
		}
		if c != nil {
			c.Close()
		}
	}
	if dialed, _ := o.did(); len(dialed) != 1 {
		t.Errorf("for whom it opened one: %v", dialed)
	}
	r, _ := http.Get("http://" + door() + "/healthz")
	if r == nil || r.StatusCode != http.StatusOK {
		t.Errorf("its health: %v", r)
	}
	r, err := (&http.Client{Transport: &http.Transport{Proxy: http.ProxyURL(r.Request.URL)}}).Get("http://learn.example.com/healthz")
	if err != nil || r.StatusCode != http.StatusMethodNotAllowed {
		t.Errorf("without a CONNECT: %v %v", r, err)
	}
}

func TestWhereItLeads(t *testing.T) {
	o := opens(t, echoes(t))
	for host, answers := range map[string][]string{
		"two.example.com.":       {"2606:4700::6810:85e5 104.16.133.229"},
		"home.example.com.":      {"192.168.1.20"},
		"cluster.example.com.":   {"10.43.0.1"},
		"half.example.com.":      {"93.184.216.34 10.0.0.7"},
		"mapped.example.com.":    {"::ffff:10.0.0.7"},
		"six.example.com.":       {"fd00::7"},
		"link.example.com.":      {"fe80::1"},
		"itself.example.com.":    {"::1"},
		"nat.example.com.":       {"64:ff9b::a00:7"},
		"sixtofour.example.com.": {"2002:a00:7::1"},
		"cloud.example.com.":     {"169.254.169.254"},
		"azure.example.com.":     {"168.63.129.16"},
		"shared.example.com.":    {"100.100.100.200"},
		"nothing.example.com.":   {""},
		"turns.example.com.":     {"93.184.216.34", "10.0.0.7"},
	} {
		o.names[host] = answers
	}
	for to, want := range map[string]Verdict{
		"learn.example.com:443":                     admitted,
		"LEARN.example.com.:443":                    admitted,
		"two.example.com:443":                       admitted,
		"turns.example.com:443":                     admitted,
		"learn.example.com:80":                      otherWay,
		"learn.example.com:8443":                    otherWay,
		"learn.example.com":                         otherWay,
		"home.example.com:443":                      inside,
		"cluster.example.com:443":                   inside,
		"half.example.com:443":                      inside,
		"mapped.example.com:443":                    inside,
		"six.example.com:443":                       inside,
		"link.example.com:443":                      inside,
		"itself.example.com:443":                    inside,
		"nat.example.com:443":                       inside,
		"sixtofour.example.com:443":                 inside,
		"cloud.example.com:443":                     inside,
		"azure.example.com:443":                     inside,
		"shared.example.com:443":                    inside,
		"agenity-pods.agents.svc.cluster.local:443": inside,
		"metadata.google.internal:443":              inside,
		"kubernetes.default.svc:443":                inside,
		"kubernetes:443":                            noName,
		"93.184.216.34:443":                         noName,
		"[2606:4700::6810:85e5]:443":                noName,
		"127.1:443":                                 noName,
		"0x7f.0.0.0x1:443":                          noName,
		"2130706433:443":                            noName,
		"nobody.example.com:443":                    unknown,
		"nothing.example.com:443":                   unknown,
	} {
		before, _ := o.did()
		r := httptest.NewRequest(http.MethodConnect, "/", nil)
		r.Host = to
		r.Header.Set("Proxy-Authorization", "Bearer good")
		w := httptest.NewRecorder() // it cannot carry anything, so a yes ends with 500
		o.ServeHTTP(w, r)
		got := Verdict(w.Header().Get(verdictHeader))
		if w.Code == http.StatusInternalServerError {
			got = admitted
		}
		after, _ := o.did()
		if got != want || (want == admitted) != (len(after) > len(before)) {
			t.Errorf("%s: %q (%d), dialed %v", to, got, w.Code, after[len(before):])
		}
	}
	// What is dialed is the address that was looked at, the first of version 4, and the name is not looked up again.
	dialed, _ := o.did()
	for _, one := range dialed {
		if one != "93.184.216.34:443" && one != "104.16.133.229:443" {
			t.Errorf("it went to %s", one)
		}
	}
	if left := o.names["turns.example.com."]; len(left) != 1 || left[0] != "10.0.0.7" {
		t.Errorf("a name was looked up twice: %v", left)
	}
}

// Each connection is one line, with the host and nothing else of what was asked.
func TestTheLineOfAConnection(t *testing.T) {
	o := opens(t, echoes(t))
	c, err := connect(t.Context(), "learn-tools", "learn.example.com:443")
	if err != nil {
		t.Fatal(err)
	}
	c.Close()
	_, _ = connect(t.Context(), "Anna's words", "home.example.org:443")
	r := httptest.NewRequest(http.MethodConnect, "/", nil)
	r.Host = "anna:word@home.example.org:443"
	r.Header.Set("Proxy-Authorization", "Bearer good")
	o.ServeHTTP(httptest.NewRecorder(), r)
	_, log := o.did()
	lines := strings.Split(strings.TrimSpace(log), "\n")
	for i, want := range []string{"learn-tools learn.example.com admitted", " home.example.org unknown", "  no-name"} {
		var one map[string]string
		if i >= len(lines) || json.Unmarshal([]byte(lines[i]), &one) != nil {
			t.Fatalf("line %d of %q", i, log)
		}
		if at, err := time.Parse(time.RFC3339, one["time"]); err != nil || time.Since(at) > time.Minute || len(one) != 4 {
			t.Errorf("%v %v", one, err)
		}
		if got := one["for"] + " " + one["host"] + " " + one["verdict"]; got != want && i < 2 || i == 2 && one["verdict"] == string(admitted) {
			t.Errorf("%q, and not %q", got, want)
		}
	}
	if len(lines) != 3 || strings.Contains(log, "good") || strings.Contains(log, "Anna") || strings.Contains(log, "word") || strings.Contains(log, "93.184") {
		t.Errorf("%s", log)
	}
}

// A connection without a byte ends, and there are never more than the most.
func TestWhatEndsAConnection(t *testing.T) {
	o := opens(t, echoes(t))
	o.Still, o.Most = 2*time.Second, 2
	first, err := connect(t.Context(), "learn", "learn.example.com:443")
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	for range 5 { // together longer than it may be without one
		time.Sleep(500 * time.Millisecond)
		if _, err := first.Write([]byte("a")); err != nil {
			t.Fatalf("it ended while something came: %v", err)
		}
		if _, err := first.Read(make([]byte, 1)); err != nil {
			t.Fatalf("it ended while something came: %v", err)
		}
	}
	second, err := connect(t.Context(), "learn", "learn.example.com:443")
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	if _, err := connect(t.Context(), "learn", "learn.example.com:443"); !errors.Is(err, full) {
		t.Errorf("a third one: %v", err)
	}
	_ = second.SetReadDeadline(time.Now().Add(time.Minute))
	if _, err := second.Read(make([]byte, 1)); !errors.Is(err, io.EOF) && (err == nil || strings.Contains(err.Error(), "timeout")) {
		t.Errorf("one without a byte: %v", err)
	}
}

// What nobody reaches is said in time, and a host that is in the network here is called from here.
func TestWhatAPersonReadsOfTheWayOut(t *testing.T) {
	o := opens(t, "127.0.0.1:1")
	o.names["home.example.com."] = []string{"10.0.0.7"}
	here := errors.New("never this one")
	for _, c := range []struct {
		host     string
		directly error
		says     string
	}{
		{"learn.example.com", nil, "learn.example.com does not answer."},
		{"lern.example.com", nil, "Nobody knows the name lern.example.com. Look whether it is written as it should be."},
		{"home.example.com", context.DeadlineExceeded, "home.example.com lies in a network that is closed for Agenity: the way out of this installation leads only to the internet."},
		{"home.example.com", here, ""},
		{"home.example.com", nil, "yes"},
	} {
		_, err := Over("learn", func(context.Context, string, string) (net.Conn, error) { return nil, c.directly })(t.Context(), "tcp", c.host+":443")
		var no *Silent
		switch {
		case c.says == "yes" && err == nil, c.says == "" && errors.Is(err, here):
		case !errors.As(err, &no) || no.ForPerson() != c.says:
			t.Errorf("%s: %v", c.host, err)
		}
	}
	asked, _ := o.did()
	for _, host := range []string{"learn.example.com:80", "git.agents.svc:443", "10.0.0.7:443", "localhost:443", "gitea:443"} { // these are never asked of it
		if _, err := Over("learn", func(context.Context, string, string) (net.Conn, error) { return nil, here })(t.Context(), "tcp", host); !errors.Is(err, here) {
			t.Errorf("%s: %v", host, err)
		}
	}
	if now, _ := o.did(); len(now) != len(asked) {
		t.Errorf("it was asked for %v", now)
	}
	shows(t, "another")
	_, err := Over("learn", nil)(t.Context(), "tcp", "learn.example.com:443")
	if want := "learn.example.com was not called: the way out of this installation does not know this Agenity. Whoever runs the installation has to look at it"; err == nil || err.Error() != want {
		t.Errorf("%v", err)
	}
	t.Setenv("CHEPHERD_WAY_OUT", "127.0.0.1:1")
	_, err = Over("learn", nil)(t.Context(), "tcp", "learn.example.com:443")
	if want := "learn.example.com was not called: the way out of this installation does not answer. Try it again in a minute"; err == nil || err.Error() != want {
		t.Errorf("%v", err)
	}
}
