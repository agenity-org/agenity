package auth

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rsa"
	_ "crypto/sha256" // the hashes of the signatures below
	_ "crypto/sha512"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync"
	"time"
)

// The sign-in of a company (OpenID Connect), docs/adr/0029. A gate in front of Agenity signs people in, and
// passes on what the issuer has said about them: the ID token. Agenity checks that itself, each time: who
// signed it, for whom, and until when. What the gate or anybody else writes beside it counts for nothing.

// ErrIssuerAway is returned when the keys of the issuer cannot be fetched: nobody can be checked, and nobody
// comes in.
var ErrIssuerAway = errors.New("the sign-in service of the company does not answer, so nobody can be checked now")

const (
	keysFresh  = time.Hour        // then the keys are fetched again
	keysStay   = 24 * time.Hour   // so long they count while the issuer does not answer
	keysPause  = 30 * time.Second // between two fetches that a token with an unknown key asks for
	clocksOff  = 30 * time.Second // that two clocks may differ
	mostTokens = 16 << 10         // letters of a token
)

// OIDCProvider is the mode "oidc".
type OIDCProvider struct {
	issuer, audience string
	keysAt           string // "" until the issuer has said it
	says             string // what the address of the issuer is called where somebody sets it
	elsewhere        bool   // the issuer of a Client is not on this computer, see mayName
	client           *http.Client
	now              func() time.Time

	mu     sync.Mutex
	keys   []jwk
	got    time.Time // when the keys came
	tried  time.Time // when they were asked for
	sought time.Time // when they were asked for because of a key that nobody knew
	under  *fetching // the fetch that is under way
}

// fetching is one fetch. Whoever needs the keys meanwhile waits for this one, and not for one of their own after it.
type fetching struct {
	over chan struct{}
	keys []jwk // and none: the issuer is away
}

// Issuer is the address of the service whose tokens it checks.
func (p *OIDCProvider) Issuer() string { return p.issuer }

// NewOIDCProvider checks tokens that issuer has made for audience, which is the client of the gate there. keysAt
// is where the keys of the issuer are, "" for the place that it names itself.
func NewOIDCProvider(issuer, audience, keysAt string) (*OIDCProvider, error) {
	if issuer == "" || audience == "" {
		return nil, errors.New("auth: the mode oidc (also chosen by AGENITY_PROFILE=enterprise) needs AGENITY_OIDC_ISSUER, the address of the company's sign-in service, " +
			"and AGENITY_OIDC_AUDIENCE, the client there of the gate in front of Agenity. The gate has to pass the ID token on in the header Authorization")
	}
	if err := safeAddress(issuer, false); err != nil {
		return nil, fmt.Errorf("auth: AGENITY_OIDC_ISSUER: %w", err)
	}
	if keysAt != "" {
		if err := safeAddress(keysAt, true); err != nil {
			return nil, fmt.Errorf("auth: AGENITY_OIDC_KEYS_URL: %w", err)
		}
	}
	return &OIDCProvider{issuer: issuer, audience: audience, keysAt: keysAt, says: "AGENITY_OIDC_ISSUER", now: time.Now, client: &http.Client{
		Timeout:       10 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }, // the keys come from where somebody said
	}}, nil
}

// safeAddress refuses plain http, over which anybody in between could put their own key. It may be used on this
// computer, and inside a cluster when the installation itself has named the address there.
func safeAddress(address string, inCluster bool) error {
	u, err := url.Parse(address)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return fmt.Errorf("%q is not an address", address)
	}
	name := strings.ToLower(u.Hostname())
	inside := strings.HasSuffix(name, ".svc") || strings.HasSuffix(name, ".svc.cluster.local")
	if u.Scheme == "https" || u.Scheme == "http" && (onThisComputer(address) || inCluster && inside) {
		return nil
	}
	return fmt.Errorf("%q has to begin with https://", address)
}

func onThisComputer(address string) bool {
	u, err := url.Parse(address)
	if err != nil {
		return false
	}
	name := strings.ToLower(u.Hostname())
	ip := net.ParseIP(name)
	return name == "localhost" || ip != nil && ip.IsLoopback()
}

// mayName says whether the issuer may name an address. One that is somewhere else names nothing on this computer: it would choose what
// Agenity asks here.
func (p *OIDCProvider) mayName(address string) error {
	if p.elsewhere && onThisComputer(address) {
		return fmt.Errorf("%q is on this computer, and the sign-in service is not", address)
	}
	return safeAddress(address, false)
}

func (p *OIDCProvider) Mode() string { return "oidc" }

func (p *OIDCProvider) IssueBootstrapToken(context.Context, string, time.Duration) (string, error) {
	return "", ErrNotSupported
}

// Validate returns who the token is about. It returns ErrInvalidToken, with the reason for the log, or
// ErrIssuerAway.
func (p *OIDCProvider) Validate(ctx context.Context, token string) (*Identity, error) {
	no := func(why string) (*Identity, error) { return nil, fmt.Errorf("%w: %s", ErrInvalidToken, why) }
	if len(token) > mostTokens {
		return no("it is too long")
	}
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return no("it is not a signed token")
	}
	header, err := fields(parts[0])
	if err != nil {
		return no("its head cannot be read")
	}
	alg, kid, typ := header.text("alg"), header.text("kid"), header.text("typ")
	if _, known := algorithms[alg]; !known { // "none" too, and those with a shared secret
		return no("nobody has signed it in a way that counts here")
	}
	if header["crit"] != nil {
		return no("it asks for something that is not known here")
	}
	if typ != "" && !strings.EqualFold(typ, "JWT") { // an issuer signs other things with the same key
		return no("it is not an ID token")
	}
	signature, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return no("its signature cannot be read")
	}
	if err := p.signed(ctx, alg, kid, parts[0]+"."+parts[1], signature); err != nil {
		if errors.Is(err, ErrIssuerAway) {
			return nil, err
		}
		return no(err.Error())
	}

	claims, err := fields(parts[1])
	if err != nil {
		return no("what it says cannot be read")
	}
	if claims.text("iss") != p.issuer {
		return no("somebody else has made it")
	}
	to := claims.texts("aud")
	if !slices.Contains(to, p.audience) {
		return no("it is for somebody else")
	}
	if azp := claims.text("azp"); azp != p.audience && (azp != "" || len(to) > 1) {
		return no("somebody else has asked for it")
	}
	if typ := claims.text("typ"); typ != "" && typ != "ID" { // as Keycloak calls it: the others are for other servers
		return no("it is not an ID token")
	}
	if claims["events"] != nil { // it says that somebody has signed out
		return no("it is not an ID token")
	}
	now := p.now()
	until, made := claims.at("exp"), claims.at("iat")
	switch {
	case until.IsZero() || made.IsZero():
		return no("it does not say since when and until when it holds")
	case !now.Before(until.Add(clocksOff)):
		return no("it has ended")
	case made.After(now.Add(clocksOff)), claims.at("nbf").After(now.Add(clocksOff)):
		return no("it does not hold yet")
	}
	subject := claims.text("sub")
	if subject == "" || len(subject) > 255 {
		return no("it does not say who it is about")
	}
	name := claims.text("name")
	if name == "" {
		name = claims.text("preferred_username")
	}
	is := &Identity{Subject: subject, Issuer: p.issuer, Expiry: until, Made: made, said: claims, Groups: claims.texts("groups"), Extra: map[string]string{"name": name, "mail": claims.text("email")}}
	if string(claims["email_verified"]) == "true" {
		is.Extra["mail_is_theirs"] = "true"
	}
	return is, nil
}

// object is a JSON object whose names are read as they are: the usual reader takes "SUB" for "sub" too.
type object map[string]json.RawMessage

func fields(part string) (object, error) {
	b, err := base64.RawURLEncoding.DecodeString(part)
	if err != nil {
		return nil, err
	}
	var o object
	return o, json.Unmarshal(b, &o)
}

func (o object) text(name string) (text string) {
	if json.Unmarshal(o[name], &text) != nil {
		return ""
	}
	return text
}

func (o object) texts(name string) (all []string) {
	if one := o.text(name); one != "" {
		return []string{one}
	}
	if json.Unmarshal(o[name], &all) != nil {
		return nil
	}
	return all
}

func (o object) at(name string) time.Time {
	var seconds float64
	if json.Unmarshal(o[name], &seconds) != nil || seconds <= 0 || seconds > 1<<40 {
		return time.Time{}
	}
	return time.Unix(int64(seconds), 0)
}

// ─── signatures ──────────────────────────────────────────────────

// algorithm is a kind of signature that counts: each with a key of its own, that nobody but the issuer has.
type algorithm struct {
	kind  string // of the key
	hash  crypto.Hash
	curve string
	pss   bool
}

var algorithms = map[string]algorithm{
	"RS256": {kind: "RSA", hash: crypto.SHA256}, "RS384": {kind: "RSA", hash: crypto.SHA384}, "RS512": {kind: "RSA", hash: crypto.SHA512},
	"PS256": {kind: "RSA", hash: crypto.SHA256, pss: true}, "PS384": {kind: "RSA", hash: crypto.SHA384, pss: true}, "PS512": {kind: "RSA", hash: crypto.SHA512, pss: true},
	"ES256": {kind: "EC", hash: crypto.SHA256, curve: "P-256"}, "ES384": {kind: "EC", hash: crypto.SHA384, curve: "P-384"}, "ES512": {kind: "EC", hash: crypto.SHA512, curve: "P-521"},
	"EdDSA": {kind: "OKP", curve: "Ed25519"},
}

// jwk is a key as the issuer shows it.
type jwk struct {
	Kty, Use, Alg, Kid string
	Crv, X, Y, N, E    string
}

// verifies says whether the key that belongs to the signature has made it. The key says of which kind it is, not the token.
func (k jwk) verifies(alg string, text string, signature []byte) bool {
	a := algorithms[alg]
	if k.Kty != a.kind || k.Use != "" && k.Use != "sig" || k.Alg != "" && k.Alg != alg || a.curve != k.Crv {
		return false
	}
	number := func(s string) *big.Int {
		b, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(s, "="))
		if err != nil {
			return new(big.Int)
		}
		return new(big.Int).SetBytes(b)
	}
	if a.kind == "OKP" {
		b, err := base64.RawURLEncoding.DecodeString(k.X)
		return err == nil && len(b) == ed25519.PublicKeySize && ed25519.Verify(b, []byte(text), signature)
	}
	h := a.hash.New()
	h.Write([]byte(text))
	sum := h.Sum(nil)
	if a.kind == "RSA" {
		e := number(k.E)
		pub := &rsa.PublicKey{N: number(k.N), E: int(e.Int64())}
		if pub.N.BitLen() < 2048 || pub.N.BitLen() > 8192 || !e.IsInt64() || e.Int64() < 3 || e.Int64() > 1<<31-1 {
			return false
		}
		if a.pss {
			return rsa.VerifyPSS(pub, a.hash, sum, signature, &rsa.PSSOptions{SaltLength: rsa.PSSSaltLengthEqualsHash}) == nil
		}
		return rsa.VerifyPKCS1v15(pub, a.hash, sum, signature) == nil
	}
	curve := map[string]elliptic.Curve{"P-256": elliptic.P256(), "P-384": elliptic.P384(), "P-521": elliptic.P521()}[k.Crv]
	size := (curve.Params().BitSize + 7) / 8
	x, y := number(k.X), number(k.Y)
	if len(signature) != 2*size || x.BitLen() > 8*size || y.BitLen() > 8*size {
		return false
	}
	at := make([]byte, 1+2*size)
	at[0] = 4 // both numbers follow
	x.FillBytes(at[1 : 1+size])
	y.FillBytes(at[1+size:])
	pub, err := ecdsa.ParseUncompressedPublicKey(curve, at)
	if err != nil { // no point of the curve
		return false
	}
	return ecdsa.Verify(pub, sum, new(big.Int).SetBytes(signature[:size]), new(big.Int).SetBytes(signature[size:]))
}

// signed says with an error why the signature does not count.
func (p *OIDCProvider) signed(ctx context.Context, alg, kid, text string, signature []byte) error {
	fits := func(keys []jwk) (mine []jwk) {
		for _, k := range keys {
			if k.Kty == algorithms[alg].kind && k.Kid == kid {
				mine = append(mine, k)
			}
		}
		if kid == "" && len(keys) == 1 { // the issuer has one key and names it nowhere, or the token does not
			return keys
		}
		return mine
	}
	keys, err := p.known(ctx, func(keys []jwk) bool { return len(fits(keys)) > 0 })
	if err != nil {
		return err
	}
	mine := fits(keys)
	if len(mine) == 0 {
		return errors.New("the issuer does not have this key")
	}
	if !slices.ContainsFunc(mine, func(k jwk) bool { return k.verifies(alg, text, signature) }) {
		return errors.New("the signature is wrong")
	}
	return nil
}

// known are the keys of the issuer. They are fetched again when they are old, and when none of them is good: an
// issuer changes its keys. That is done at once, and then not again for keysPause, because whoever makes tokens up can
// bring it about.
func (p *OIDCProvider) known(ctx context.Context, good func([]jwk) bool) ([]jwk, error) {
	p.mu.Lock()
	now := p.now()
	if now.Sub(p.got) > keysStay {
		p.keys = nil
	}
	keys, has, fresh := p.keys, len(p.keys) > 0, now.Sub(p.got) < keysFresh
	switch {
	case has && fresh && (good(keys) || now.Sub(p.sought) < keysPause), has && !fresh && p.under == nil && now.Sub(p.tried) < keysPause:
		p.mu.Unlock()
		return keys, nil
	case !has && p.under == nil && now.Sub(p.tried) < time.Second: // it does not answer, and many ask
		p.mu.Unlock()
		return nil, ErrIssuerAway
	}
	if has && fresh {
		p.sought = now
	}
	one := p.under
	if one == nil {
		one = &fetching{over: make(chan struct{})}
		p.under, p.tried = one, now
		go p.fetches(one) // whoever asked first may leave
	}
	p.mu.Unlock()
	select {
	case <-one.over:
	case <-ctx.Done():
		return nil, ErrIssuerAway
	}
	if len(one.keys) == 0 {
		return nil, ErrIssuerAway
	}
	return one.keys, nil
}

// fetches does one fetch. When the issuer is away, the keys of before go on for a while.
func (p *OIDCProvider) fetches(one *fetching) {
	fresh, err := p.fetch(context.Background())
	if err != nil {
		fmt.Fprintf(os.Stderr, "[sign-in] the keys of the sign-in service cannot be fetched: %v\n", err)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if err == nil {
		p.keys, p.got = fresh, p.now()
	}
	one.keys, p.under = p.keys, nil
	close(one.over)
}

func (p *OIDCProvider) fetch(ctx context.Context) ([]jwk, error) {
	if p.keysAt == "" {
		says, err := p.discover(ctx)
		if err != nil {
			return nil, err
		}
		if err := p.mayName(says.Keys); err != nil {
			return nil, fmt.Errorf("the place of the keys: %w", err)
		}
		p.keysAt = says.Keys // there is one fetch at a time
	}
	var set struct{ Keys []jwk }
	if err := p.read(ctx, p.keysAt, &set); err != nil {
		return nil, err
	}
	keys := slices.DeleteFunc(set.Keys, func(k jwk) bool { return k.Use != "" && k.Use != "sig" })
	if len(keys) == 0 {
		return nil, errors.New("the service names no key")
	}
	return keys, nil
}

// doors are what the issuer says of itself.
type doors struct {
	Issuer string   `json:"issuer"`
	Asks   string   `json:"authorization_endpoint"`
	Gives  string   `json:"token_endpoint"`
	Keys   string   `json:"jwks_uri"`
	Ways   []string `json:"token_endpoint_auth_methods_supported"`
}

func (p *OIDCProvider) discover(ctx context.Context) (says doors, err error) {
	if err := p.read(ctx, strings.TrimRight(p.issuer, "/")+"/.well-known/openid-configuration", &says); err != nil {
		return says, err
	}
	if says.Issuer != p.issuer {
		return says, fmt.Errorf("the service at %s calls itself %q. %s has to be the same, letter for letter", p.issuer, says.Issuer, p.says)
	}
	return says, nil
}

func (p *OIDCProvider) read(ctx context.Context, address string, into any) error {
	r, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return err
	}
	resp, err := p.client.Do(r)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s answers %d", address, resp.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(into)
}
