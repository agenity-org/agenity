//go:build linux

package pods

import (
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/agenity-org/agenity/connectors/kubernetes/pods/podstest"
)

// The key is made once, whoever asks and how often, and nobody goes on with one that was not kept.
func TestTheKeyOfAStarterIsKept(t *testing.T) {
	c := podstest.New(t, Audience)
	at := &Cluster{Address: c.URL, TokenFile: c.TokenOfPods, Client: c.Client}

	c.OnSecret = func(map[string]any) error { return errors.New("secrets is forbidden") }
	if key, err := at.Key(t.Context(), podstest.Namespace, podstest.Secret); err == nil || key != nil || !strings.Contains(err.Error(), "cannot be kept") {
		t.Errorf("a key that is not kept: %v", err)
	}
	c.OnSecret = nil
	if _, err := at.Key(t.Context(), podstest.Namespace, "another"); err == nil || !strings.Contains(err.Error(), "cannot be read") {
		t.Errorf("another Secret: %v", err)
	}

	// Two at once, as when one is started while the other still ends.
	keys := make([]string, 8)
	var all sync.WaitGroup
	for i := range keys {
		all.Go(func() {
			key, err := at.Key(t.Context(), podstest.Namespace, podstest.Secret)
			if err != nil {
				t.Error(err)
			}
			keys[i] = string(key)
		})
	}
	all.Wait()
	for _, key := range keys {
		if key != keys[0] || key == "" {
			t.Fatal("they have made more than one key")
		}
	}
	if again, err := at.Key(t.Context(), podstest.Namespace, podstest.Secret); err != nil || string(again) != keys[0] {
		t.Errorf("after a restart it is another key: %v", err)
	}
}
