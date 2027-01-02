package cmd

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/pflag"

	"github.com/agenity-org/agenity/internal/keychain"
	"github.com/agenity-org/agenity/internal/rules"
)

// An installation names its safe at the start as it always did. Each tool of the image has these flags, and no line here knows one.
func TestTheStartNamesTheSafe(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "")
	token := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(token, []byte("s3cret\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	asked := ""
	safe := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for _, all := range r.Header {
			if strings.Contains(strings.Join(all, " "), "s3cret") {
				asked = r.URL.Path
			}
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer safe.Close()
	starts := func(args ...string) (keychain.Place, error) {
		var k keyFlags
		f := pflag.NewFlagSet("run", pflag.ContinueOnError)
		k.on(f)
		if err := f.Parse(args); err != nil {
			return keychain.Place{}, err
		}
		return k.opens()
	}
	for _, args := range [][]string{nil, {"--keychain-backend=file"}} {
		if is, err := starts(args...); err != nil || is.Store != nil {
			t.Errorf("with %q: %v %v", args, is, err)
		}
	}
	for _, id := range keychain.Built.IDs() {
		by := "--keychain-backend=" + id
		for want, args := range map[string][]string{
			"it needs --" + id + "-addr": {by, "--" + id + "-token-file=" + token},
			id + "-token-file":           {by, "--" + id + "-addr=" + safe.URL},
			"no such file":               {by, "--" + id + "-addr=" + safe.URL, "--" + id + "-token-file=" + token + "-of-nobody"},
		} {
			if is, err := starts(args...); err == nil || !strings.Contains(err.Error(), want) || is.Store != nil {
				t.Errorf("with %q: %v, want %q", args, err, want)
			}
		}
		is, err := starts(by, "--"+id+"-addr="+safe.URL, "--"+id+"-token-file="+token)
		if err != nil || is.ID != id {
			t.Fatalf("%v %v", is, err)
		}
		now := keepsSecrets(is, func() *rules.Book { return nil })()
		if now.Chosen.ID != id || now.Why != nil {
			t.Errorf("%s was named, and the secrets lie in %+v", id, now)
		}
		if asked = ""; now.Chosen.Store != nil {
			_, _ = now.Chosen.Get("automation/a/call")
		}
		if !strings.HasSuffix(asked, "automation/a/call") {
			t.Errorf("%s was asked for %q", id, asked)
		}
	}
	if now := keepsSecrets(keychain.Place{}, func() *rules.Book { return nil })(); now.Chosen.Store != nil || now.Why != nil {
		t.Errorf("nobody has named or chosen one: %+v", now)
	}
}
