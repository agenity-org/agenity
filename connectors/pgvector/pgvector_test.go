package pgvector

import (
	"errors"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/stores"
)

func TestPgvectorNeedsAnAddressWithoutAPassword(t *testing.T) {
	for _, at := range []string{"", "localhost:5432", "http://localhost/x", "host=localhost password=secret", "postgres://me:secret@localhost/x", "postgres://me@localhost/x?password=secret"} {
		if _, err := Open(stores.With{Address: at}); err == nil || strings.Contains(err.Error(), "secret") {
			t.Errorf("%q: %v", at, err)
		}
	}
	s, err := Open(stores.With{Address: "postgres://me@localhost:1/x", Secret: func() (string, error) { return "", errors.New("no such file") }})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()
	if _, err := s.Begin(t.Context(), "x"); err == nil || !strings.Contains(err.Error(), "password of the PostgreSQL cannot be read") {
		t.Errorf("no file with a password: %v", err)
	}
}
