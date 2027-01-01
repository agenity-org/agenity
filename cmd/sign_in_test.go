package cmd

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/agenity-org/agenity/internal/auth"
	"github.com/agenity-org/agenity/internal/people"
	"github.com/agenity-org/agenity/internal/runtimehttp"
	"github.com/agenity-org/agenity/internal/vault"
)

func TestWhereASignInServiceSendsPeopleBack(t *testing.T) {
	for _, c := range []struct{ public, listen, want string }{
		{"https://agents.example.com", "0.0.0.0:8080", "https://agents.example.com"},
		{"", "127.0.0.1:8080", "http://localhost:8080"},
		{"", "localhost:9000", "http://localhost:9000"},
		{"", "[::1]:8080", "http://localhost:8080"},
		{"", "0.0.0.0:8080", ""},
		{"", ":8080", ""},
		{"", "192.0.2.7:8080", ""},
		{"", "agents.example.com:8080", ""},
	} {
		if is := homeOf(c.public, c.listen); is != c.want {
			t.Errorf("%q and %q: %q, want %q", c.public, c.listen, is, c.want)
		}
	}
}

// Where a gate says who comes in, or nobody is asked, no service can be connected, whatever lies in the folder.
func TestNoSignInServiceBesideAGate(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "sign-in.json"), []byte(`{"name":"x","issuer":"https://x.example","client":"c"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	known, err := people.Open(dir, "")
	if err != nil {
		t.Fatal(err)
	}
	keys, err := vault.Open(filepath.Join(dir, "vault.json"))
	if err != nil {
		t.Fatal(err)
	}
	gate, err := auth.NewOIDCProvider("https://gate.example", "agenity", "")
	if err != nil {
		t.Fatal(err)
	}
	for what, rs := range map[string]*runtimehttp.Server{"a gate": {Company: gate}, "a gate and a token": {Company: gate, AuthToken: "t"}, "nobody is asked": {}} {
		openSignIn(rs, known, keys, dir, "https://agents.example")()
		if rs.SignIn != nil {
			t.Errorf("%s, and there is a service", what)
		}
	}
	rs := &runtimehttp.Server{AuthToken: "t"}
	defer openSignIn(rs, known, keys, dir, "https://agents.example")()
	if rs.SignIn == nil || rs.TokenAt != filepath.Join(dir, "auth.printed") {
		t.Errorf("a token, and no service can be connected: %+v", rs.SignIn)
	}
}
