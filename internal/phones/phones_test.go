package phones

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/line"
	"github.com/agenity-org/agenity/internal/rooms"
)

// A code that nobody has used in its ten minutes opens not even the way to the lock.
func TestACodeAfterItsTimeIsNobody(t *testing.T) {
	p, err := New(Options{Dir: t.TempDir(), Address: "https://agents.example.org"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)
	srv := httptest.NewServer(p.Door())
	t.Cleanup(srv.Close)
	link, _, _, err := p.Invite(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	_, code, _ := strings.Cut(link, "#")
	b, err := base64.RawURLEncoding.DecodeString(code)
	if err != nil {
		t.Fatal(err)
	}
	var door line.Door
	if err := json.Unmarshal(b, &door); err != nil {
		t.Fatal(err)
	}
	phone := rooms.Room{Hub: srv.URL, Name: rooms.Of(door.Key), Key: rooms.KeyOf(door.Token)}
	c, err := phone.Dial(t.Context())
	if err != nil {
		t.Fatalf("in its time: %v", err)
	}
	_ = c.Close()
	p.mu.Lock()
	p.kept.Phones[0].until = time.Now()
	p.mu.Unlock()
	if err := p.let(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := phone.Dial(t.Context()); !errors.Is(err, rooms.ErrNotThere) {
		t.Errorf("after its time: %v", err)
	}
}
