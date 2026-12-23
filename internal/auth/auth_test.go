package auth

import (
	"bytes"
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

// Anyone can guess a short secret and sign with it.
func TestAShortSecretIsReplaced(t *testing.T) {
	for _, size := range []int{0, 1, 31, 32, 40} {
		dir := t.TempDir()
		path := filepath.Join(dir, "auth.secret")
		was := bytes.Repeat([]byte("x"), size)
		if err := os.WriteFile(path, was, 0o600); err != nil {
			t.Fatal(err)
		}
		p, err := NewLocalProvider(dir)
		if err != nil {
			t.Fatal(err)
		}
		now, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(now, p.secret) || len(now) < 32 {
			t.Errorf("%d bytes: the file holds %d bytes and %d are in use", size, len(now), len(p.secret))
		}
		if kept := bytes.Equal(now, was); kept != (size >= 32) {
			t.Errorf("%d bytes: kept is %v", size, kept)
		}
	}
}
