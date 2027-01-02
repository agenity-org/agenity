package pods

import (
	"context"
	"crypto"
	"encoding/base64"
	"errors"
	"os"
	"strings"
	"sync"
	"time"
)

// Proved knows whose token one is, in a program that does not reach the cluster and has no right there. Whoever wants to be
// let in brings the public keys of the cluster along (Hear), and is not believed: a key counts when it fits a token of this
// program's own, which the cluster has signed. Nobody can make another key that fits it, because nobody else ever sees that
// token. A key that has just been exchanged counts as soon as the cluster has signed a new token of this program with it.
type Proved struct {
	// TokenFile has that token. It is shown to nobody, and made for an audience that does not exist.
	TokenFile string

	mu   sync.Mutex
	keys map[string]proof
}

type proof struct {
	issuer string
	key    crypto.PublicKey
	until  time.Time
}

const provedHold = time.Hour // then a key has to be proved again: the cluster may not sign with it any more

var errNotProved = errors.New("no key of the cluster with this ID is proved")

// Hear takes the keys that somebody brings, as the cluster shows them (Cluster.Keys).
func (p *Proved) Hear(keys []byte) {
	all, err := keysOf(keys)
	if err != nil {
		return
	}
	own, err := os.ReadFile(p.TokenFile)
	if err != nil {
		return
	}
	var (
		head struct {
			Algorithm string `json:"alg"`
			Key       string `json:"kid"`
		}
		says  claims
		parts = strings.Split(strings.TrimSpace(string(own)), ".")
	)
	if len(parts) != 3 || part(parts[0], &head) != nil || part(parts[1], &says) != nil || says.Issuer == "" {
		return
	}
	signature, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || !signs(all[head.Key], head.Algorithm, parts[0]+"."+parts[1], signature) {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.keys == nil {
		p.keys = map[string]proof{}
	}
	p.keys[head.Key] = proof{says.Issuer, all[head.Key], time.Now().Add(provedHold)}
}

// WhoIs is that of Cluster, with the keys that are proved. An error says that the one it needs is not.
func (p *Proved) WhoIs(_ context.Context, token, audience string) (string, error) {
	return whoIs(token, audience, func(id string) (string, crypto.PublicKey, error) {
		p.mu.Lock()
		defer p.mu.Unlock()
		if is := p.keys[id]; time.Now().Before(is.until) {
			return is.issuer, is.key, nil
		}
		delete(p.keys, id)
		return "", nil, errNotProved
	})
}
