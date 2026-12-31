package buildings

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/line"
	"github.com/agenity-org/agenity/internal/places"
)

func keyOf(n byte) ed25519.PrivateKey {
	return ed25519.NewKeyFromSeed(bytes.Repeat([]byte{n}, 32))
}

func open(t *testing.T, dir string) (*Buildings, string) {
	t.Helper()
	b, err := Open(dir, keyOf(1), func(s string) { t.Log(s) })
	if err != nil {
		t.Fatal(err)
	}
	b.LetIn()
	srv := httptest.NewServer(b.Host())
	t.Cleanup(func() { b.Host().Close(); srv.Close() })
	return b, "ws" + strings.TrimPrefix(srv.URL, "http") + "/building"
}

// calls starts the program of a cluster, which answers every order with its name.
func calls(t *testing.T, door line.Door, key byte) (post *line.Post, stop func()) {
	t.Helper()
	post = &line.Post{Door: door, Key: keyOf(key), Say: t.Logf, Orders: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			t.Error("a token goes to a cluster somewhere else")
		}
		_, _ = io.WriteString(w, `{"cores":4,"memory_mib":8192,"each":true}`)
	})}
	ctx, cancel := context.WithCancel(context.Background())
	over := make(chan struct{})
	go func() { defer close(over); _ = post.Run(ctx) }()
	stop = func() { cancel(); <-over }
	t.Cleanup(stop)
	return post, stop
}

func (b *Buildings) becomes(t *testing.T, id, state string) Shown {
	t.Helper()
	for end := time.Now().Add(15 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		for _, one := range b.List() {
			if one.ID == id && one.State == state {
				return one
			}
		}
		if time.Now().After(end) {
			t.Fatalf("it does not become %s: %+v", state, b.List())
		}
	}
}

func TestAClusterSomewhereElse(t *testing.T) {
	looks = 10 * time.Millisecond
	dir := t.TempDir()
	b, to := open(t, dir)
	var wrong *Wrong
	for _, called := range []string{"", "  ", "-x", "a;b", "$(id)", "x\ny", strings.Repeat("x", 41)} {
		if _, _, err := b.Add(called, to); !errors.As(err, &wrong) {
			t.Errorf("the name %q: %v", called, err)
		}
	}
	one, door, err := b.Add(" Cellar 2 ", to)
	if err != nil || one.Name != "Cellar 2" {
		t.Fatal(one, err)
	}
	if _, _, err := b.Add("cellar 2", to); !errors.As(err, &wrong) {
		t.Errorf("a second one with the same name: %v", err)
	}
	if _, is := b.Place(one.ID); is {
		t.Error("something can be started where nobody has called")
	}
	if is := b.List(); len(is) != 1 || is[0].State != Expected || time.Until(is[0].Since) > Lasts {
		t.Errorf("%+v", is)
	}

	_, stop := calls(t, door, 7)
	b.becomes(t, one.ID, Here)
	at, is := b.Place(one.ID)
	if !is {
		t.Fatal("there is no way to it")
	}
	if facts, err := at.Facts(t.Context()); err != nil || facts.MemoryMiB != 8192 {
		t.Errorf("%+v, %v", facts, err)
	}
	// On the disk is no token, no address of the cluster, and only the public half of a key.
	text, _ := os.ReadFile(filepath.Join(dir, file))
	if strings.Contains(string(text), door.Token) || !strings.Contains(string(text), "SHA256:") {
		t.Errorf("on the disk: %s", text)
	}
	if info, _ := os.Stat(filepath.Join(dir, file)); info.Mode().Perm() != 0o600 {
		t.Errorf("the file is open for %v", info.Mode())
	}

	// Its line breaks. The way to it stays, and says that nobody answers, and by which name.
	ctx, cancel := context.WithCancel(t.Context())
	watched := make(chan struct{})
	go func() { defer close(watched); b.Watch(ctx) }()
	stop()
	quiet := b.becomes(t, one.ID, Silent)
	if _, err := at.Facts(t.Context()); places.CodeOf(err) != places.NotReached || !strings.Contains(err.Error(), "The cluster Cellar 2 does not answer") {
		t.Errorf("a cluster without a line: %v", err)
	}
	time.Sleep(50 * time.Millisecond)
	cancel()
	<-watched

	// Agenity is started again. It still knows it, and since when it is silent.
	b.Host().Close()
	b, to = open(t, dir)
	if is := b.List(); len(is) != 1 || is[0].State != Silent || is[0].Since.Sub(quiet.Since).Abs() > 2*time.Second || is[0].Since.IsZero() {
		t.Errorf("after a restart: %+v, before %+v", is, quiet)
	}
	calls(t, line.Door{To: to, As: door.As, Key: door.Key, Token: door.Token}, 7)
	b.becomes(t, one.ID, Here)

	// The command is read by somebody who comes as the same one.
	calls(t, line.Door{To: to, As: door.As, Key: door.Key, Token: door.Token}, 8)
	time.Sleep(200 * time.Millisecond)
	b.becomes(t, one.ID, Here)

	// It is installed anew: the old one is out from that moment.
	_, second, err := b.Again(one.ID, to)
	if err != nil {
		t.Fatal(err)
	}
	b.becomes(t, one.ID, Expected)
	calls(t, second, 9)
	b.becomes(t, one.ID, Here)

	if _, err := b.Remove(one.ID); err != nil {
		t.Fatal(err)
	}
	if up, _ := b.Host().Line(one.ID); up || len(b.List()) != 0 {
		t.Error("it is still there after it was taken out")
	}
	if at, _ := at.List(t.Context()); at != nil {
		t.Error("it still answers")
	}
	if _, err := b.Remove(one.ID); !errors.Is(err, ErrUnknown) {
		t.Errorf("a second time: %v", err)
	}
	b, _ = open(t, dir)
	if len(b.List()) != 0 {
		t.Error("it is back after a restart")
	}
}

// A command that was not used before a restart of Agenity counts no more, and the page can say so.
func TestACommandDoesNotOutliveAgenity(t *testing.T) {
	dir := t.TempDir()
	b, to := open(t, dir)
	one, door, err := b.Add("cellar", to)
	if err != nil {
		t.Fatal(err)
	}
	b.Host().Close()
	b, to = open(t, dir)
	b.becomes(t, one.ID, Late)
	calls(t, line.Door{To: to, As: door.As, Key: door.Key, Token: door.Token}, 7)
	for end := time.Now().Add(10 * time.Second); b.List()[0].Refused == ""; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("nobody reads that it was turned away")
		}
	}
	b.becomes(t, one.ID, Late)
}

// A list that cannot be read is not an empty one.
func TestAListThatCannotBeRead(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, file), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(dir, keyOf(1), func(string) {}); err == nil {
		t.Error("it goes on with an empty list, and would write over the old one")
	}
}

// What a building passes on comes to the door that it names, and to no other.
func TestWhoTakesTheLinesOfItsPods(t *testing.T) {
	b, to := open(t, t.TempDir())
	one, door, err := b.Add("cellar", to)
	if err != nil {
		t.Fatal(err)
	}
	got := make(chan string, 1)
	b.Takes(ForBoxes, func(c net.Conn) {
		said := make([]byte, 5)
		_, _ = io.ReadFull(c, said)
		got <- string(said)
		_ = c.Close()
	})
	post, _ := calls(t, door, 7)
	b.becomes(t, one.ID, Here)
	near, far := net.Pipe()
	go func() { _ = post.Carry(t.Context(), "box", far) }()
	_, _ = near.Write([]byte("hello"))
	if said := <-got; said != "hello" {
		t.Errorf("%q", said)
	}
	_, far = net.Pipe()
	var no *line.Refusal
	if err := post.Carry(t.Context(), "line", far); !errors.As(err, &no) {
		t.Errorf("a door that nobody has opened: %v", err)
	}
}
