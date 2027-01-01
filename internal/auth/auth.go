// Package auth provides chepherd's pluggable authentication layer (#128).
//
// Three backing implementations:
//
//   - LocalProvider — generates a bootstrap token on first start, an HS256
//     JWT signed with a per-installation secret. No external dependency.
//     The default.
//
//   - OIDCProvider — the sign-in of a company (OpenID Connect): the ID token
//     that a gate in front passes on, see oidc.go.
//
//   - NoneProvider — no check, for one person on their own computer, or behind
//     a sign-in gate that lets one person through. Chosen with
//     CHEPHERD_AUTH_MODE=none, never by default or after an error.
package auth

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Identity is the validated principal behind one token. Returned by
// AuthProvider.Validate; consumed by handlers that need to know "who is
// making this request".
type Identity struct {
	Subject string            // user-id ("operator" or "agent-<name>", or the name that the company's sign-in has for a person)
	Issuer  string            // "chepherd-local", or the address of the company's sign-in
	Claims  map[string]any    // raw token claims (for richer authz logic later)
	Expiry  time.Time         // absolute expiry — handlers can short-circuit early
	Made    time.Time         // when the company's sign-in has said this
	Extra   map[string]string // implementation-specific attributes
	Groups  []string          // in which the company's sign-in says they are, none when it says nothing about that
	said    object            // all that the checked ID token says
}

// Says is one thing of the checked ID token, "" when it says nothing there, or no text.
func (i *Identity) Says(name string) string { return i.said.text(name) }

// AuthProvider is the unified authentication interface.
type AuthProvider interface {
	// Mode returns "local", "oidc" or "none". Used in logs.
	Mode() string
	// Validate parses + verifies a raw token (no "Bearer " prefix).
	// Returns ErrInvalidToken for any failure so callers don't leak
	// internal validation details to the wire.
	Validate(ctx context.Context, token string) (*Identity, error)
	// IssueBootstrapToken creates an operator token for first-run UX
	// (LocalProvider). NoneProvider returns ErrNotSupported.
	IssueBootstrapToken(ctx context.Context, subject string, ttl time.Duration) (string, error)
}

// ErrInvalidToken is returned when validation fails for any reason.
// Use errors.Is to detect.
var ErrInvalidToken = errors.New("invalid token")

// ErrNotSupported is returned when an AuthProvider doesn't implement
// an optional method (e.g. IssueBootstrapToken in the mode "none").
var ErrNotSupported = errors.New("not supported by this auth provider")

// New constructs the configured AuthProvider. Selection priority:
//
//	$CHEPHERD_AUTH_MODE = "local" | "oidc" | "none"
//	else $CHEPHERD_PROFILE = "enterprise" → oidc
//	else local
//
// The mode oidc reads $CHEPHERD_OIDC_ISSUER, $CHEPHERD_OIDC_AUDIENCE and
// $CHEPHERD_OIDC_KEYS_URL (NewOIDCProvider).
//
// Any other word is an error. A caller that gets an error must not serve:
// nothing would check who calls.
//
// stateDir is where the LocalProvider persists its signing secret.
func New(mode, stateDir string) (AuthProvider, error) {
	if mode == "" {
		mode = os.Getenv("CHEPHERD_AUTH_MODE")
	}
	if mode == "" && os.Getenv("CHEPHERD_PROFILE") == "enterprise" {
		mode = "oidc"
	}
	if mode == "" {
		mode = "local"
	}
	switch mode {
	case "local":
		return NewLocalProvider(stateDir)
	case "none":
		return NoneProvider{}, nil
	case "oidc":
		p, err := NewOIDCProvider(os.Getenv("CHEPHERD_OIDC_ISSUER"), os.Getenv("CHEPHERD_OIDC_AUDIENCE"), os.Getenv("CHEPHERD_OIDC_KEYS_URL"))
		if err != nil { // no nil of a type in an interface
			return nil, err
		}
		return p, nil
	default:
		return nil, fmt.Errorf("auth: unknown mode %q in CHEPHERD_AUTH_MODE (want local | oidc | none)", mode)
	}
}

// ─── LocalProvider — HS256 JWT, machine-local secret ────────────────────────

// LocalProvider signs HS256 JWTs with a per-installation secret stored at
// $stateDir/auth.secret. On first start (or if the secret file is missing
// or too short) a 32-byte random secret is generated, written 0600, and
// used for all subsequent signing. The "bootstrap token" is
// just an HS256 JWT issued by this provider — operators paste it once
// to log into the dashboard.
type LocalProvider struct {
	mu     sync.RWMutex
	secret []byte
}

const localProviderName = "chepherd-local"

// NewLocalProvider opens (or initializes) the local auth secret at
// $stateDir/auth.secret. Permissions: dir 0700, file 0600.
func NewLocalProvider(stateDir string) (*LocalProvider, error) {
	path := filepath.Join(stateDir, "auth.secret")
	if err := os.MkdirAll(stateDir, 0o700); err != nil {
		return nil, fmt.Errorf("auth: mkdir stateDir: %w", err)
	}
	secret, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return nil, fmt.Errorf("auth: read secret: %w", err)
	}
	// A cut-off first write leaves a short file. Anyone could guess a short
	// secret and sign with it, so it counts as none.
	if len(secret) < 32 {
		secret = make([]byte, 32)
		if _, err := rand.Read(secret); err != nil {
			return nil, fmt.Errorf("auth: rand: %w", err)
		}
		if err := os.WriteFile(path, secret, 0o600); err != nil {
			return nil, fmt.Errorf("auth: write secret: %w", err)
		}
	}
	return &LocalProvider{secret: secret}, nil
}

func (p *LocalProvider) Mode() string { return "local" }

// IssueBootstrapToken signs an HS256 JWT for `subject`. The expiry in it (ttl,
// 30 days when zero) counts only for Validate. The daemon does not call that
// for its own token: it compares the whole text and uses the same token until
// its file is deleted, see operatorToken in cmd/run.go.
func (p *LocalProvider) IssueBootstrapToken(_ context.Context, subject string, ttl time.Duration) (string, error) {
	if subject == "" {
		subject = "operator"
	}
	if ttl <= 0 {
		ttl = 30 * 24 * time.Hour
	}
	now := time.Now().UTC()
	header := map[string]string{"alg": "HS256", "typ": "JWT"}
	claims := map[string]any{
		"iss": localProviderName,
		"sub": subject,
		"iat": now.Unix(),
		"exp": now.Add(ttl).Unix(),
		"jti": rand.Text(), // else two of the same second are one and the same
	}
	h, _ := json.Marshal(header)
	c, _ := json.Marshal(claims)
	hb := base64.RawURLEncoding.EncodeToString(h)
	cb := base64.RawURLEncoding.EncodeToString(c)
	signing := hb + "." + cb
	p.mu.RLock()
	sig := hmacSHA256(p.secret, []byte(signing))
	p.mu.RUnlock()
	return signing + "." + base64.RawURLEncoding.EncodeToString(sig), nil
}

func (p *LocalProvider) Validate(_ context.Context, token string) (*Identity, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return nil, ErrInvalidToken
	}
	signing := parts[0] + "." + parts[1]
	gotSig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return nil, ErrInvalidToken
	}
	p.mu.RLock()
	want := hmacSHA256(p.secret, []byte(signing))
	p.mu.RUnlock()
	if !hmac.Equal(gotSig, want) {
		return nil, ErrInvalidToken
	}
	claimsBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, ErrInvalidToken
	}
	var claims map[string]any
	if err := json.Unmarshal(claimsBytes, &claims); err != nil {
		return nil, ErrInvalidToken
	}
	expF, _ := claims["exp"].(float64)
	if expF == 0 {
		return nil, ErrInvalidToken
	}
	exp := time.Unix(int64(expF), 0).UTC()
	if time.Now().UTC().After(exp) {
		return nil, ErrInvalidToken
	}
	sub, _ := claims["sub"].(string)
	iss, _ := claims["iss"].(string)
	if iss != localProviderName {
		return nil, ErrInvalidToken
	}
	return &Identity{Subject: sub, Issuer: iss, Claims: claims, Expiry: exp}, nil
}

func hmacSHA256(key, msg []byte) []byte {
	mac := hmac.New(sha256.New, key)
	mac.Write(msg)
	return mac.Sum(nil)
}

// ─── NoneProvider — no check ─────────────────────────────────────────────────

// NoneProvider is the mode "none": the daemon checks nothing, and whoever comes
// is the first person. It vouches for no token and issues none.
type NoneProvider struct{}

func (NoneProvider) Mode() string { return "none" }

func (NoneProvider) Validate(context.Context, string) (*Identity, error) {
	return nil, ErrInvalidToken
}

func (NoneProvider) IssueBootstrapToken(context.Context, string, time.Duration) (string, error) {
	return "", ErrNotSupported
}
