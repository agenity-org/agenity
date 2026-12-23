package auth

import (
	"os"
	"path/filepath"
	"testing"
)

func TestOnlyLocalAndNoneAreModes(t *testing.T) {
	for _, c := range []struct{ mode, env, profile, want string }{
		{want: "local"},
		{mode: "local", want: "local"},
		{mode: "none", want: "none"},
		{env: "none", want: "none"},
		{env: "none", profile: "enterprise", want: "none"},
		{profile: "enterprise"},
		{mode: "oidc"},
		{mode: "off"},
		{mode: "None"},
		{env: "keycloak"},
	} {
		t.Setenv("CHEPHERD_AUTH_MODE", c.env)
		t.Setenv("CHEPHERD_PROFILE", c.profile)
		ap, err := New(c.mode, t.TempDir())
		switch {
		case c.want == "" && err == nil:
			t.Errorf("%+v: accepted as %q, want an error", c, ap.Mode())
		case c.want != "" && err != nil:
			t.Errorf("%+v: %v", c, err)
		case c.want != "" && ap.Mode() != c.want:
			t.Errorf("%+v: the mode is %q", c, ap.Mode())
		}
	}
}

// Anyone can sign with an empty secret.
func TestAnEmptySecretIsReplaced(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "auth.secret")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	p, err := NewLocalProvider(dir)
	if err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(path); err != nil || len(b) != 32 || len(p.secret) != 32 {
		t.Errorf("the secret has %d bytes in the file and %d in use (%v), want 32", len(b), len(p.secret), err)
	}
}
