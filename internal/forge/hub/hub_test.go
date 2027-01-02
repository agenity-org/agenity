package hub

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/agenity-org/agenity/internal/forge"
)

func TestHowARepositoryWantsToBeMerged(t *testing.T) {
	yes, no := true, false
	for want, r := range map[string]Repo{"merge": {}, "squash": {Merge: &no, Squash: &yes}, "rebase": {Merges: &no, Squash: &no}} {
		if got := r.Way(); got != want {
			t.Errorf("%s, want %s", got, want)
		}
	}
}

// says is a server with one answer.
type says string

func (s says) AskAt(_ context.Context, _, _ string, _, out any) error {
	return json.Unmarshal([]byte(s), out)
}
func (says) Account() error { return nil }

func TestWhoCanReadTheRepository(t *testing.T) {
	for says, want := range map[says]bool{
		`{"private":true}`: false, `{"private":true,"visibility":"private"}`: false, `{"private":true,"visibility":"internal"}`: true, `{"private":true,"internal":true}`: true, `{}`: true,
	} {
		if is, err := (Repository{forge.Server{Asker: says}}).Public(t.Context()); err != nil || is != want {
			t.Errorf("%s is open: %v, %v", says, is, err)
		}
	}
}
