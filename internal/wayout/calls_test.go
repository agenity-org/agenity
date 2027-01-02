package wayout

import (
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"syscall"
	"testing"
	"time"
)

// gets makes one call and returns what a person would read.
func gets(t *testing.T, by http.RoundTripper, address string) (says string, err error) {
	t.Helper()
	a, err := (&http.Client{Transport: by}).Get(address)
	if err == nil {
		a.Body.Close()
		return "", nil
	}
	var is *Silent
	if errors.As(err, &is) {
		return is.ForPerson(), err
	}
	return "", err
}

// A host that takes the call and says nothing is given up, and the sentence names it.
func TestAListenerThatNeverAnswers(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	at := l.Addr().String()
	if says, err := gets(t, New(50*time.Millisecond, nil), "https://"+at); says != at+" does not answer." {
		t.Errorf("%q, %v", says, err)
	}
	l.Close()
	if says, err := gets(t, all, "https://"+at); says != at+" does not answer." {
		t.Errorf("nobody is there: %q, %v", says, err)
	}
}

func TestWhatAPersonReadsOfAHost(t *testing.T) {
	for _, c := range []struct {
		host string
		why  error
		says string
	}{
		{"learn.example.com", syscall.ETIMEDOUT, "learn.example.com does not answer. The network where Agenity runs may be closed for it."},
		{"learn.example.com:8443", syscall.ECONNREFUSED, "learn.example.com:8443 does not answer. The network where Agenity runs may be closed for it."},
		{"lern.example.com", &net.DNSError{IsNotFound: true}, "Nobody knows the name lern.example.com. Look whether it is written as it should be."},
		{"learn.example.com", &net.DNSError{IsTimeout: true}, "learn.example.com does not answer. The network where Agenity runs may be closed for it."},
		{"localhost:3000", syscall.ECONNREFUSED, "localhost:3000 does not answer."},
		{"[::1]:3000", syscall.ECONNREFUSED, "[::1]:3000 does not answer."},
	} {
		if says := (&Silent{Host: c.host, Why: c.why}).ForPerson(); says != c.says {
			t.Errorf("%s, %v: %q", c.host, c.why, says)
		}
	}
}

// Whoever has addresses that are never dialled goes through no proxy of the environment: there only the address of the proxy
// would be looked at. All others take it, as ever.
func TestWhoLooksAtAddressesTakesNoProxy(t *testing.T) {
	if New(Patience, func(string, string, syscall.RawConn) error { return nil }).by.Proxy != nil {
		t.Error("the proxy of the environment stands before the look at the address")
	}
	if all.by.Proxy == nil {
		t.Error("the calls for connectors do not take the proxy of the environment any more")
	}
}

// What is no silence keeps its own error: an address that is never dialled, and a service that breaks off.
func TestWhatIsNoSilence(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) }))
	defer s.Close()
	if says, err := gets(t, all, s.URL); says != "" || err == nil {
		t.Errorf("it breaks off: %q, %v", says, err)
	}
	never := errors.New("never this one")
	says, err := gets(t, New(Patience, func(string, string, syscall.RawConn) error { return never }), s.URL)
	if says != "" || !errors.Is(err, never) || !strings.Contains(err.Error(), "never this one") {
		t.Errorf("an address that is not dialled: %q, %v", says, err)
	}
}
