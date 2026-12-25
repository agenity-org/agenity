package session

import (
	"strings"
	"testing"
	"time"
)

// What a person types while a message is typed comes behind it, whole and in order.
func TestHoldKeepsTheKeysOfAPersonBack(t *testing.T) {
	s, err := New("hold", Spec{Command: []string{"cat"}})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	release := s.Hold()
	typed := make(chan struct{})
	go func() {
		defer close(typed)
		for _, k := range []string{"a", "b", "c\r"} {
			_, _ = s.Write([]byte(k))
		}
	}()
	time.Sleep(50 * time.Millisecond)
	for _, part := range []string{"mes", "sage", "\r"} {
		if _, err := s.Inject([]byte(part)); err != nil {
			t.Fatal(err)
		}
	}
	if !s.LastOperatorWrite().IsZero() {
		t.Error("a key came between")
	}
	release()
	<-typed
	if !s.LastEnter().After(s.LastOperatorWrite()) {
		t.Error("the last key was Enter, and LastEnter does not say so")
	}
	for end := time.Now().Add(5 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		got := strings.Join(strings.Fields(string(s.RingSnapshot())), " ")
		if strings.HasPrefix(got, "message") && strings.HasSuffix(got, "abc") {
			return
		}
		if time.Now().After(end) {
			t.Fatalf("the program got %q", got)
		}
	}
}
