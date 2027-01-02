package pods

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"fmt"
	"net/http"
	"net/url"
)

// keyField is where the key of this program lies in its Secret.
const keyField = "key"

// Key is the key by which an Agenity elsewhere knows this program again. It is made here, once, and
// kept in the Secret of that name. It leaves the cluster in no form: only its public half is shown.
//
// It is an error when the key is made and cannot be kept. The caller must not call Agenity with it
// then: the token would be spent for a key that is gone at the next start.
func (c *Cluster) Key(ctx context.Context, namespace, secret string) (ed25519.PrivateKey, error) {
	path := "/api/v1/namespaces/" + url.PathEscape(namespace) + "/secrets/" + url.PathEscape(secret)
	for range 3 {
		var is struct {
			APIVersion string            `json:"apiVersion"`
			Kind       string            `json:"kind"`
			Metadata   object            `json:"metadata"`
			Type       string            `json:"type,omitempty"`
			Data       map[string][]byte `json:"data"`
		}
		if err := c.call(ctx, http.MethodGet, path, nil, nil, &is); err != nil {
			return nil, fmt.Errorf("the Secret %s for the key of this program cannot be read: %w", secret, err)
		}
		if seed, there := is.Data[keyField]; there {
			if len(seed) != ed25519.SeedSize {
				return nil, fmt.Errorf("what is under %q in the Secret %s is no key. Whoever takes it away has to connect this cluster anew", keyField, secret)
			}
			return ed25519.NewKeyFromSeed(seed), nil
		}
		seed := make([]byte, ed25519.SeedSize)
		_, _ = rand.Read(seed) // never fails, see its documentation
		if is.Data == nil {
			is.Data = map[string][]byte{}
		}
		is.Data[keyField] = seed
		is.APIVersion, is.Kind = "v1", "Secret"
		// The version that was read goes along, so of two that make a key at once one is refused.
		switch err := c.call(ctx, http.MethodPut, path, nil, is, nil); {
		case err == nil:
			return ed25519.NewKeyFromSeed(seed), nil
		case !isCode(err, http.StatusConflict):
			return nil, fmt.Errorf("the key of this program cannot be kept in the Secret %s: %w", secret, err)
		}
	}
	return nil, fmt.Errorf("the Secret %s changes all the time", secret)
}
