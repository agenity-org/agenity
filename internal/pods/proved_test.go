package pods

import (
	"crypto"
	"crypto/elliptic"
	"encoding/base64"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/wayout"
)

// The way out reaches no cluster, and nobody has to trust who brings it the keys: only those of its own cluster count, and with
// them it lets in one account.
func TestTheWayOutKnowsAgenity(t *testing.T) {
	// shown is what a cluster with these keys shows, over the program that makes the Pods.
	shown := func(keys map[string]crypto.Signer) string {
		s := httptest.NewServer(&discovery{keys: keys})
		defer s.Close()
		own := filepath.Join(t.TempDir(), "token")
		must(t, os.WriteFile(own, []byte("its-own"), 0o600))
		h := &Handler{Pods: New(&Cluster{Address: s.URL, TokenFile: own, Client: s.Client()}, Settings{Say: t.Logf})}
		a := httptest.NewRecorder()
		h.ServeHTTP(a, httptest.NewRequest(http.MethodGet, "/keys", nil))
		if a.Code != http.StatusOK {
			t.Fatalf("the keys: %d %s", a.Code, a.Body)
		}
		return a.Body.String()
	}
	key, next, theirs := rsaKey(t), ecKey(t, elliptic.P256()), rsaKey(t)
	forIt := func(c object) { c["aud"] = []string{wayout.Audience} }
	itsOwn := func(c object) {
		c["aud"], c["jti"], c["sub"] = []string{"nobody"}, "only the cluster and the way out know this", "system:serviceaccount:agents:way-out"
		c["kubernetes.io"] = object{"namespace": "agents", "serviceaccount": object{"name": "way-out", "uid": "9"}}
	}
	rs, es := object{"alg": "RS256", "kid": "k1"}, object{"alg": "ES256", "kid": "k2"}
	p := &Proved{TokenFile: filepath.Join(t.TempDir(), "token")}
	door := httptest.NewServer(&wayout.Door{From: "system:serviceaccount:agents:agenity", WhoIs: p.WhoIs, Hear: p.Hear, Most: 9, Still: time.Minute, Log: io.Discard})
	defer door.Close()
	// asks wants a port that it never gets: whoever is let in hears that, and everybody else not even this.
	asks := func(token, keys string) string {
		r, err := http.NewRequest(http.MethodConnect, door.URL, nil)
		must(t, err)
		r.Host = "learn.example.com:80"
		if token != "" {
			r.Header.Set("Proxy-Authorization", "Bearer "+token)
		}
		if keys != "" {
			r.Header.Set("Agenity-Keys", base64.StdEncoding.EncodeToString([]byte(keys)))
		}
		a, err := http.DefaultTransport.RoundTrip(r)
		must(t, err)
		a.Body.Close()
		return a.Header.Get("Agenity-Verdict")
	}
	is := func(what, got, want string) {
		t.Helper()
		if got != want {
			t.Errorf("%s: %q, want %q", what, got, want)
		}
	}
	good, forged := signed(t, key, rs, asCluster(forIt)), signed(t, theirs, rs, asCluster(forIt))
	keys, false_ := shown(map[string]crypto.Signer{"k1": key, "k2": next}), shown(map[string]crypto.Signer{"k1": theirs})

	is("without a token of its own", asks(good, keys), "no-keys")
	must(t, os.WriteFile(p.TokenFile, []byte(signed(t, key, rs, asCluster(itsOwn))+"\n"), 0o600))
	is("before the keys are there", asks(good, ""), "no-keys")
	is("somebody with keys of their own", asks(forged, false_), "no-keys")
	is("what is no keys", asks(good, `{"keys": "k1"}`), "no-keys")
	is("Agenity with the keys", asks(good, keys), "not-443")
	is("Agenity after that", asks(good, ""), "not-443")
	is("somebody with keys of their own, later", asks(forged, false_), "stranger")
	is("Agenity still", asks(good, ""), "not-443")
	for name, token := range map[string]string{
		"no token":           "",
		"no good token":      strings.ToUpper(good),
		"a wrong audience":   signed(t, key, rs, asCluster(nil)),
		"the way out itself": signed(t, key, rs, asCluster(itsOwn)),
		"another account": signed(t, key, rs, asCluster(func(c object) {
			forIt(c)
			c["sub"] = "system:serviceaccount:agents:default"
			c["kubernetes.io"] = object{"namespace": "agents", "serviceaccount": object{"name": "default", "uid": "3"}}
		})),
		"another cluster":    signed(t, key, rs, asCluster(func(c object) { forIt(c); c["iss"] = "https://other.example" })),
		"one that has ended": signed(t, key, rs, asCluster(func(c object) { forIt(c); c["exp"] = time.Now().Add(-time.Second).Unix() })),
	} {
		is(name, asks(token, keys), "stranger")
	}

	// The cluster signs with another key: it counts when the way out has a token that is signed with it.
	good = signed(t, next, es, asCluster(forIt))
	is("a new key before its own new token", asks(good, keys), "no-keys")
	must(t, os.WriteFile(p.TokenFile, []byte(signed(t, next, es, asCluster(itsOwn))), 0o600))
	is("a new key", asks(good, keys), "not-443")
	is("the key of before, for a while", asks(signed(t, key, rs, asCluster(forIt)), ""), "not-443")
	p.mu.Lock()
	old := p.keys["k1"]
	old.until = time.Now()
	p.keys["k1"] = old
	p.mu.Unlock()
	is("and then no more", asks(signed(t, key, rs, asCluster(forIt)), keys), "no-keys")
}
