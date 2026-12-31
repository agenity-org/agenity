// Package issuertest is a stand-in for the sign-in service of a company, for tests: it shows its keys where
// OpenID Connect says, and signs whatever a test wants said.
package issuertest

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"maps"
	"math/big"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

// Client is for whom the tokens are.
const Client = "agenity-gate"

// Issuer is the service.
type Issuer struct {
	URL string

	t      testing.TB
	server *httptest.Server
	mu     sync.Mutex
	keys   []map[string]any
	asked  int
	away   bool
	slow   time.Duration
	named  string
}

// Key signs. Its public half stands at the issuer when Add has put it there.
type Key struct {
	ID, Alg string
	sign    crypto.Signer
}

// New starts one with a key that signs RS256.
func New(t testing.TB) (*Issuer, Key) {
	t.Helper()
	is := &Issuer{t: t}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /realm/.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		is.waits()
		is.mu.Lock()
		defer is.mu.Unlock()
		if is.away {
			http.Error(w, "away", http.StatusBadGateway)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"issuer": is.named, "jwks_uri": is.URL + "/keys"})
	})
	mux.HandleFunc("GET /realm/keys", func(w http.ResponseWriter, _ *http.Request) {
		is.waits()
		is.mu.Lock()
		defer is.mu.Unlock()
		is.asked++
		if is.away {
			http.Error(w, "away", http.StatusBadGateway)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": is.keys})
	})
	is.server = httptest.NewServer(mux)
	t.Cleanup(is.server.Close)
	is.URL = is.server.URL + "/realm"
	is.named = is.URL
	key := NewKey(t, "RS256", "one")
	is.Add(key)
	return is, key
}

// NewKey makes a key that no issuer shows yet.
func NewKey(t testing.TB, alg, id string) Key {
	t.Helper()
	k := Key{ID: id, Alg: alg}
	var err error
	switch alg {
	case "ES256":
		k.sign, err = ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	case "EdDSA":
		_, k.sign, err = ed25519.GenerateKey(rand.Reader)
	default:
		k.sign, err = rsa.GenerateKey(rand.Reader, 2048)
	}
	if err != nil {
		t.Fatal(err)
	}
	return k
}

// Public is how the issuer shows the key.
func (k Key) Public() map[string]any {
	b64 := base64.RawURLEncoding.EncodeToString
	shown := map[string]any{"kid": k.ID, "alg": k.Alg, "use": "sig"}
	switch pub := k.sign.Public().(type) {
	case *rsa.PublicKey:
		shown["kty"], shown["n"], shown["e"] = "RSA", b64(pub.N.Bytes()), b64(big.NewInt(int64(pub.E)).Bytes())
	case *ecdsa.PublicKey:
		at, _ := pub.Bytes() // 4, x, y
		shown["kty"], shown["crv"], shown["x"], shown["y"] = "EC", "P-256", b64(at[1:33]), b64(at[33:])
	case ed25519.PublicKey:
		shown["kty"], shown["crv"], shown["x"] = "OKP", "Ed25519", b64(pub)
	}
	return shown
}

// Add shows a key, Only shows no other one any more.
func (is *Issuer) Add(k Key) {
	is.mu.Lock()
	defer is.mu.Unlock()
	is.keys = append(is.keys, k.Public())
}

// Only shows this key and no other one.
func (is *Issuer) Only(k Key) {
	is.mu.Lock()
	defer is.mu.Unlock()
	is.keys = []map[string]any{k.Public()}
}

// Away lets it answer nothing, or answer again.
func (is *Issuer) Away(yes bool) {
	is.mu.Lock()
	defer is.mu.Unlock()
	is.away = yes
}

// Slow lets it take so long for each answer.
func (is *Issuer) Slow(d time.Duration) {
	is.mu.Lock()
	defer is.mu.Unlock()
	is.slow = d
}

func (is *Issuer) waits() {
	is.mu.Lock()
	d := is.slow
	is.mu.Unlock()
	time.Sleep(d)
}

// CallsItself changes the name that it says of itself.
func (is *Issuer) CallsItself(name string) {
	is.mu.Lock()
	defer is.mu.Unlock()
	is.named = name
}

// Asked is how often somebody has fetched the keys.
func (is *Issuer) Asked() int {
	is.mu.Lock()
	defer is.mu.Unlock()
	return is.asked
}

// Says is what an ID token about a person says, with changes: a nil takes one away.
func (is *Issuer) Says(subject string, changes map[string]any) map[string]any {
	now := time.Now()
	claims := map[string]any{
		"iss": is.URL, "aud": Client, "azp": Client, "sub": subject, "typ": "ID", "iat": now.Unix(), "exp": now.Add(5 * time.Minute).Unix(),
		"name": "Person " + subject, "email": subject + "@example.org", "email_verified": true,
	}
	maps.Copy(claims, changes)
	maps.DeleteFunc(claims, func(_ string, v any) bool { return v == nil })
	return claims
}

// Sign makes a token.
func (k Key) Sign(t testing.TB, header, claims map[string]any) string {
	t.Helper()
	all := map[string]any{"alg": k.Alg, "kid": k.ID, "typ": "JWT"}
	maps.Copy(all, header)
	maps.DeleteFunc(all, func(_ string, v any) bool { return v == nil })
	text := Part(t, all) + "." + Part(t, claims)
	sum := sha256.Sum256([]byte(text))
	var signature []byte
	var err error
	switch key := k.sign.(type) {
	case *ecdsa.PrivateKey:
		var r, s *big.Int
		if r, s, err = ecdsa.Sign(rand.Reader, key, sum[:]); err == nil {
			signature = append(r.FillBytes(make([]byte, 32)), s.FillBytes(make([]byte, 32))...)
		}
	case ed25519.PrivateKey:
		signature = ed25519.Sign(key, []byte(text))
	case *rsa.PrivateKey:
		if k.Alg == "PS256" {
			signature, err = rsa.SignPSS(rand.Reader, key, crypto.SHA256, sum[:], &rsa.PSSOptions{SaltLength: rsa.PSSSaltLengthEqualsHash})
		} else {
			signature, err = rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, sum[:])
		}
	}
	if err != nil {
		t.Fatal(err)
	}
	return text + "." + base64.RawURLEncoding.EncodeToString(signature)
}

// Part is one of the first two parts of a token.
func Part(t testing.TB, what any) string {
	t.Helper()
	b, err := json.Marshal(what)
	if err != nil {
		t.Fatal(err)
	}
	return base64.RawURLEncoding.EncodeToString(b)
}
