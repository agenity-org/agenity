package auth

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

type asAService func(r *http.Request) any

func (f asAService) RoundTrip(r *http.Request) (*http.Response, error) {
	b, err := json.Marshal(f(r))
	return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(string(b))), Request: r}, err
}

// A service somewhere else names nothing on this computer: Agenity would ask there what that service wants.
func TestAServiceElsewhereNamesNothingHere(t *testing.T) {
	const at = "https://sign-in.example"
	here := []string{"http://127.0.0.1:6379/x", "http://localhost:8080/api/v1/x", "http://[::1]:9/x", "https://LOCALHOST/x"}
	for _, door := range here {
		for _, names := range []string{"authorization_endpoint", "token_endpoint", "jwks_uri"} {
			c, err := NewClient(Registration{Issuer: at, Client: "agenity", Back: "https://agents.example/back"})
			if err != nil {
				t.Fatal(err)
			}
			says := map[string]string{"issuer": at, "authorization_endpoint": at + "/in", "token_endpoint": at + "/token", "jwks_uri": at + "/keys"}
			says[names] = door
			c.check.client = &http.Client{Transport: asAService(func(r *http.Request) any {
				if r.URL.Scheme+"://"+r.URL.Host != at {
					t.Errorf("as %s it has made Agenity ask %s", names, r.URL)
				}
				if strings.HasSuffix(r.URL.Path, "openid-configuration") {
					return says
				}
				return map[string]string{"id_token": "e30.e30.e30"}
			})}
			_, one, err := c.Begin(t.Context())
			if names != "jwks_uri" && (err == nil || !strings.Contains(err.Error(), "on this computer")) {
				t.Errorf("as %s it may name %s: %v", names, door, err)
			}
			if err == nil {
				_, _ = c.Finish(t.Context(), one, url.Values{"state": {one.State}, "code": {"of its choice"}})
			}
			if _, err := c.check.fetch(t.Context()); names == "jwks_uri" && err == nil {
				t.Errorf("its keys come from %s", door)
			}
		}
	}

	// One that is on this computer names what it has here, and a gate is asked as it was before.
	for what, check := range map[string]*OIDCProvider{"on this computer": {issuer: "http://localhost:9"}, "of a gate": {issuer: at}} {
		if err := check.mayName("http://127.0.0.1:9/keys"); err != nil {
			t.Errorf("one %s: %v", what, err)
		}
	}
}
