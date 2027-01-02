package pods

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rsa"
	_ "crypto/sha256" // the hashes of the signatures below
	_ "crypto/sha512"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"os"
	"slices"
	"strings"
	"sync"
	"time"
)

// Whose token somebody shows is asked of no one: that needs a right in the whole cluster
// (TokenReview). Kubernetes signs the tokens of its accounts and lets every account read the
// public keys for that, so this program checks them itself. What it cannot see is that a Pod
// or an account was deleted meanwhile: its token counts until it expires. The chart asks for
// ten minutes, the shortest that Kubernetes gives.

const (
	keysHold  = 10 * time.Minute // the keys of the cluster are read again after that
	keysPause = 10 * time.Second // and not more often than this, whatever somebody sends
	ahead     = time.Minute      // that the clock of the cluster may be before that of here
)

// signers are the public keys with which the cluster signs, by their IDs.
type signers struct {
	mu     sync.Mutex
	issuer string
	keys   map[string]crypto.PublicKey
	raw    []byte // as the cluster shows them
	read   time.Time
}

// claims is what the cluster says in a token about an account.
type claims struct {
	Issuer     string   `json:"iss"`
	Subject    string   `json:"sub"`
	Audience   []string `json:"aud"`
	Expires    int64    `json:"exp"`
	NotBefore  int64    `json:"nbf"`
	Kubernetes struct {
		Namespace      string `json:"namespace"`
		ServiceAccount struct {
			Name string `json:"name"`
			UID  string `json:"uid"`
		} `json:"serviceaccount"`
	} `json:"kubernetes.io"`
}

func (c *claims) account() string {
	return "system:serviceaccount:" + c.Kubernetes.Namespace + ":" + c.Kubernetes.ServiceAccount.Name
}

// part reads one of the three parts of a token.
func part(text string, into any) error {
	b, err := base64.RawURLEncoding.DecodeString(text)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, into)
}

// WhoIs is the account that a token of this cluster is of, as its rules name it:
// system:serviceaccount:<namespace>:<name>. It is "" for every other text, also for a token that
// was made for another audience or has expired. An error says that the keys cannot be read.
func (c *Cluster) WhoIs(ctx context.Context, token, audience string) (string, error) {
	return whoIs(token, audience, func(id string) (string, crypto.PublicKey, error) { return c.signer(ctx, id) })
}

func whoIs(token, audience string, signer func(id string) (issuer string, key crypto.PublicKey, err error)) (string, error) {
	parts := strings.Split(token, ".")
	var head struct {
		Algorithm string          `json:"alg"`
		Key       string          `json:"kid"`
		Critical  json.RawMessage `json:"crit"`
	}
	if len(parts) != 3 || part(parts[0], &head) != nil || head.Critical != nil {
		return "", nil
	}
	signature, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return "", nil //nolint:nilerr // it is no token
	}
	issuer, key, err := signer(head.Key)
	if err != nil {
		return "", err
	}
	var says claims
	if !signs(key, head.Algorithm, parts[0]+"."+parts[1], signature) || part(parts[1], &says) != nil {
		return "", nil
	}
	now := time.Now()
	switch {
	case says.Issuer != issuer, audience == "", !slices.Contains(says.Audience, audience),
		!now.Before(time.Unix(says.Expires, 0)), now.Add(ahead).Before(time.Unix(says.NotBefore, 0)),
		says.Kubernetes.Namespace == "", says.Kubernetes.ServiceAccount.Name == "", says.Subject != says.account():
		return "", nil
	}
	return says.account(), nil
}

// signs checks a signature. The kind of the key decides about the algorithm, and what the token
// says has to be the same: "none", or a public key that is used as a password, opens nothing.
func signs(key crypto.PublicKey, algorithm, text string, signature []byte) bool {
	sum := func(h crypto.Hash) []byte {
		d := h.New()
		d.Write([]byte(text))
		return d.Sum(nil)
	}
	switch k := key.(type) {
	case *rsa.PublicKey:
		return algorithm == "RS256" && rsa.VerifyPKCS1v15(k, crypto.SHA256, sum(crypto.SHA256), signature) == nil
	case *ecdsa.PublicKey:
		size := (k.Curve.Params().BitSize + 7) / 8
		hash := map[string]crypto.Hash{"P-256": crypto.SHA256, "P-384": crypto.SHA384, "P-521": crypto.SHA512}[k.Curve.Params().Name]
		if algorithm != fmt.Sprintf("ES%d", hash.Size()*8) || len(signature) != 2*size {
			return false
		}
		return ecdsa.Verify(k, sum(hash), new(big.Int).SetBytes(signature[:size]), new(big.Int).SetBytes(signature[size:]))
	}
	return false
}

// signer returns the key with this ID, nil when the cluster has none, and who the cluster says
// that it is. A key that is not known can be a new one, so it reads them again.
func (c *Cluster) signer(ctx context.Context, id string) (issuer string, key crypto.PublicKey, err error) {
	s := &c.signers
	s.mu.Lock()
	defer s.mu.Unlock()
	if age := time.Since(s.read); age > keysHold || s.keys[id] == nil && age > keysPause {
		if err := c.readSigners(ctx, s); err != nil {
			return "", nil, fmt.Errorf("the public keys of the cluster, which Kubernetes lets every account read (system:service-account-issuer-discovery): %w", err)
		}
	}
	return s.issuer, s.keys[id], nil
}

// Keys are the public keys of the cluster as it shows them to every account, for a program that does not reach it (Proved).
func (c *Cluster) Keys(ctx context.Context) ([]byte, error) {
	s := &c.signers
	s.mu.Lock()
	defer s.mu.Unlock()
	if time.Since(s.read) > keysPause {
		if err := c.readSigners(ctx, s); err != nil {
			return nil, err
		}
	}
	return s.raw, nil
}

func (c *Cluster) readSigners(ctx context.Context, s *signers) error {
	var about struct {
		Issuer string `json:"issuer"`
	}
	if err := c.call(ctx, http.MethodGet, "/.well-known/openid-configuration", nil, nil, &about); err != nil {
		return err
	}
	if about.Issuer == "" {
		return errors.New("the cluster does not say who issues its tokens")
	}
	// The API server has them itself, also where its description names another address for the
	// world outside.
	var raw json.RawMessage
	if err := c.call(ctx, http.MethodGet, "/openid/v1/jwks", nil, nil, &raw); err != nil {
		return err
	}
	keys, err := keysOf(raw)
	if err != nil {
		return err
	}
	s.issuer, s.keys, s.raw, s.read = about.Issuer, keys, raw, time.Now()
	return nil
}

// keysOf reads the keys that a cluster shows, by their IDs.
func keysOf(raw []byte) (map[string]crypto.PublicKey, error) {
	var all struct {
		Keys []struct {
			ID     string `json:"kid"`
			Kind   string `json:"kty"`
			N      string `json:"n"`
			E      string `json:"e"`
			Curve  string `json:"crv"`
			X      string `json:"x"`
			Y      string `json:"y"`
			UsedTo string `json:"use"`
		} `json:"keys"`
	}
	if err := json.Unmarshal(raw, &all); err != nil {
		return nil, err
	}
	keys := map[string]crypto.PublicKey{}
	for _, k := range all.Keys {
		number := func(text string) []byte { b, _ := base64.RawURLEncoding.DecodeString(text); return b }
		curve := map[string]elliptic.Curve{"P-256": elliptic.P256(), "P-384": elliptic.P384(), "P-521": elliptic.P521()}[k.Curve]
		switch {
		case k.UsedTo != "" && k.UsedTo != "sig":
		case k.Kind == "RSA":
			if n, e := new(big.Int).SetBytes(number(k.N)), new(big.Int).SetBytes(number(k.E)); n.Sign() > 0 && e.IsInt64() && e.Int64() > 1 && e.Int64() < 1<<31 {
				keys[k.ID] = &rsa.PublicKey{N: n, E: int(e.Int64())}
			}
		case k.Kind == "EC" && curve != nil:
			size := (curve.Params().BitSize + 7) / 8
			x, y := new(big.Int).SetBytes(number(k.X)), new(big.Int).SetBytes(number(k.Y))
			if x.BitLen() > size*8 || y.BitLen() > size*8 {
				continue
			}
			point := append([]byte{4}, append(x.FillBytes(make([]byte, size)), y.FillBytes(make([]byte, size))...)...)
			if key, err := ecdsa.ParseUncompressedPublicKey(curve, point); err == nil {
				keys[k.ID] = key
			}
		}
	}
	if len(keys) == 0 {
		return nil, errors.New("the cluster shows no key that this program can use")
	}
	return keys, nil
}

// itself is the account of this program, as the owner of what it makes: when the installation
// is taken away, its account goes, and the cluster takes the Pods away with it. Its own token
// says who it is, and needs no check: the cluster has put it there.
func (c *Cluster) itself() (object, error) {
	token, err := os.ReadFile(c.TokenFile)
	if err != nil {
		return nil, err
	}
	var says claims
	parts := strings.Split(strings.TrimSpace(string(token)), ".")
	if len(parts) != 3 || part(parts[1], &says) != nil || says.Kubernetes.ServiceAccount.Name == "" || says.Kubernetes.ServiceAccount.UID == "" {
		return nil, errors.New("this program needs a service account of its own, and its token names none")
	}
	account := says.Kubernetes.ServiceAccount
	return object{"apiVersion": "v1", "kind": "ServiceAccount", "name": account.Name, "uid": account.UID}, nil
}
