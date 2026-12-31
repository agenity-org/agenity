package auth

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestTheModesOfTheSignIn(t *testing.T) {
	company := [2]string{"https://id.example.org/realm", "gate"}
	for _, c := range []struct {
		mode, env, profile, want string
		company                  [2]string
	}{
		{want: "local"},
		{mode: "local", want: "local"},
		{mode: "none", want: "none"},
		{env: "none", want: "none"},
		{env: "none", profile: "enterprise", want: "none"},
		{profile: "enterprise"}, // whose sign-ins count was not said
		{mode: "oidc"},
		{mode: "oidc", company: [2]string{company[0], ""}},
		{mode: "oidc", company: [2]string{"", company[1]}},
		{mode: "oidc", company: company, want: "oidc"},
		{profile: "enterprise", company: company, want: "oidc"},
		{env: "local", profile: "enterprise", company: company, want: "local"},
		{mode: "off"},
		{mode: "None"},
		{env: "keycloak"},
	} {
		t.Setenv("CHEPHERD_AUTH_MODE", c.env)
		t.Setenv("CHEPHERD_PROFILE", c.profile)
		t.Setenv("CHEPHERD_OIDC_ISSUER", c.company[0])
		t.Setenv("CHEPHERD_OIDC_AUDIENCE", c.company[1])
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

// Who replaces a token wants another one, however soon.
func TestNoTwoTokensAreTheSame(t *testing.T) {
	p, err := NewLocalProvider(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	one, err1 := p.IssueBootstrapToken(t.Context(), "operator", 0)
	two, err2 := p.IssueBootstrapToken(t.Context(), "operator", 0)
	if err1 != nil || err2 != nil || one == two {
		t.Errorf("the second token is the first one: %v (%v, %v)", one == two, err1, err2)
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
