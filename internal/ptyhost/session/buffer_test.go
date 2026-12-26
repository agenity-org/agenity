// buffer_test.go — coverage for the replay ring buffer + the
// SANDBOX_RING_BUFFER_BYTES env-driven default (TBD-V22 #1986 F1,
// 2026-05-20). The Session lifecycle proper (PTY + child process)
// needs /bin/sh + a TTY and is exercised end-to-end in integration
// tests; this file isolates the ring + env-loader so they're
// reachable from `go test` in any container.
package session

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
)

func TestRingBuffer_WriteShortAndSnapshot(t *testing.T) {
	t.Parallel()
	r := NewRingBuffer(16)
	n, err := r.Write([]byte("hello"))
	if err != nil || n != 5 {
		t.Fatalf("write short: n=%d err=%v", n, err)
	}
	if got := r.Len(); got != 5 {
		t.Fatalf("len after short write: got %d want 5", got)
	}
	if got := r.Snapshot(); !bytes.Equal(got, []byte("hello")) {
		t.Fatalf("snapshot short: got %q", got)
	}
}

func TestRingBuffer_WrapPreservesChronologicalOrder(t *testing.T) {
	t.Parallel()
	r := NewRingBuffer(8)
	// Write 13 bytes into an 8-byte ring — last 8 must survive in
	// chronological order.
	r.Write([]byte("ABCDEFGHIJKLM"))
	if got := r.Len(); got != 8 {
		t.Fatalf("len after wrap: got %d want 8", got)
	}
	want := []byte("FGHIJKLM")
	if got := r.Snapshot(); !bytes.Equal(got, want) {
		t.Fatalf("snapshot after wrap: got %q want %q", got, want)
	}
}

func TestRingBuffer_RejectsZeroCapacity(t *testing.T) {
	t.Parallel()
	// NewRingBuffer(<=0) must NOT panic on make([]byte, n) — it
	// promotes to capacity 1 so the ring is at least usable for a
	// degenerate single-byte stream.
	r := NewRingBuffer(0)
	if r == nil {
		t.Fatal("NewRingBuffer(0) returned nil")
	}
	r.Write([]byte("xyz"))
	if got := r.Len(); got != 1 {
		t.Fatalf("zero-cap promoted len: got %d want 1", got)
	}
	if got := r.Snapshot(); !bytes.Equal(got, []byte("z")) {
		t.Fatalf("zero-cap promoted snapshot: got %q want %q", got, "z")
	}
}

func TestDefaultRingBytes_OneMiB(t *testing.T) {
	// Pre-TBD-V22 the default was 256 KiB which on a real agent
	// session rolled in well under a minute. The new default is
	// 1 MiB — large enough to cover several minutes of typical
	// agent output, small enough to be trivial against per-Pod
	// memory budgets. This test is a guardrail against an accidental
	// downward revert.
	if DefaultRingBytes != 1<<20 {
		t.Fatalf("DefaultRingBytes: got %d want %d (1 MiB)", DefaultRingBytes, 1<<20)
	}
}

func TestLoadDefaultRingBytesFromEnv_Unset(t *testing.T) {
	t.Setenv("SANDBOX_RING_BUFFER_BYTES", "")
	// Reset to known-good before the test so a prior parallel test
	// hasn't moved DefaultRingBytes.
	prev := DefaultRingBytes
	DefaultRingBytes = 1 << 20
	t.Cleanup(func() { DefaultRingBytes = prev })

	got, clamped := LoadDefaultRingBytesFromEnv()
	if got != 1<<20 || clamped {
		t.Fatalf("unset env: got (%d,%v) want (%d,false)", got, clamped, 1<<20)
	}
}

func TestLoadDefaultRingBytesFromEnv_HonorsValidValue(t *testing.T) {
	prev := DefaultRingBytes
	t.Cleanup(func() { DefaultRingBytes = prev })

	t.Setenv("SANDBOX_RING_BUFFER_BYTES", "524288")
	got, clamped := LoadDefaultRingBytesFromEnv()
	if got != 524288 || clamped {
		t.Fatalf("valid env: got (%d,%v) want (524288,false)", got, clamped)
	}
	if DefaultRingBytes != 524288 {
		t.Fatalf("DefaultRingBytes after env: got %d want 524288", DefaultRingBytes)
	}
}

func TestLoadDefaultRingBytesFromEnv_ClampsAboveCeiling(t *testing.T) {
	prev := DefaultRingBytes
	t.Cleanup(func() { DefaultRingBytes = prev })

	t.Setenv("SANDBOX_RING_BUFFER_BYTES", "999999999") // ~1 GiB
	got, clamped := LoadDefaultRingBytesFromEnv()
	if got != MaxRingBytes || !clamped {
		t.Fatalf("ceiling clamp: got (%d,%v) want (%d,true)", got, clamped, MaxRingBytes)
	}
	if DefaultRingBytes != MaxRingBytes {
		t.Fatalf("DefaultRingBytes after clamp: got %d want %d", DefaultRingBytes, MaxRingBytes)
	}
}

func TestLoadDefaultRingBytesFromEnv_RejectsGarbage(t *testing.T) {
	prev := DefaultRingBytes
	DefaultRingBytes = 1 << 20
	t.Cleanup(func() { DefaultRingBytes = prev })

	for _, raw := range []string{"abc", "-100", "0", " "} {
		t.Run(strings.ReplaceAll(raw, " ", "_space_"), func(t *testing.T) {
			t.Setenv("SANDBOX_RING_BUFFER_BYTES", raw)
			got, clamped := LoadDefaultRingBytesFromEnv()
			if got != 1<<20 || clamped {
				t.Fatalf("garbage %q: got (%d,%v) want (%d,false)", raw, got, clamped, 1<<20)
			}
		})
	}
}

func TestMaxRingBytes_SixteenMiB(t *testing.T) {
	if MaxRingBytes != 16<<20 {
		t.Fatalf("MaxRingBytes: got %d want %d (16 MiB)", MaxRingBytes, 16<<20)
	}
}

// Whoever knows how much it has gets the rest, and no byte twice; or it gets all that
// is here and sees by the place that something is missing.
func TestRingBuffer_Since(t *testing.T) {
	t.Parallel()
	const ring = 7
	r := NewRingBuffer(ring)
	var all []byte
	for i := range 40 {
		for from := int64(-1); from <= int64(len(all))+1; from++ {
			want := max(0, int64(len(all))-ring)
			if from >= want && from <= int64(len(all)) {
				want = from
			}
			if got, at := r.Since(from); at != want || !bytes.Equal(got, all[want:]) {
				t.Fatalf("after %d bytes, from %d: %q at %d, want %q at %d", len(all), from, got, at, all[want:], want)
			}
		}
		chunk := bytes.Repeat([]byte{byte('a' + i%26)}, i%4)
		all = append(all, chunk...)
		_, _ = r.Write(chunk)
	}
}

func TestRingBuffer_Parts(t *testing.T) {
	r := NewRingBuffer(8)
	want := func(from int64, want string) {
		t.Helper()
		parts, at := r.Parts(from)
		got := fmt.Sprint(at)
		for _, p := range parts {
			got += fmt.Sprintf(" %dx%d %q", p.Rows, p.Cols, p.Output)
		}
		if got != want {
			t.Errorf("Parts(%d) = %s, want %s", from, got, want)
		}
	}
	r.Resize(24, 80)
	want(0, `0 24x80 ""`)
	_, _ = r.Write([]byte("abc"))
	r.Resize(50, 200) // nothing is written for it
	r.Resize(42, 43)
	want(0, `0 24x80 "abc" 42x43 ""`)
	_, _ = r.Write([]byte("de"))
	want(0, `0 24x80 "abc" 42x43 "de"`)
	want(1, `1 24x80 "bc" 42x43 "de"`)
	want(3, `3 42x43 "de"`)
	want(5, `5 42x43 ""`)
	_, _ = r.Write([]byte("fghijk")) // "abc" is gone
	want(1, `3 42x43 "defghijk"`)
	r.Resize(49, 98)
	want(1, `3 42x43 "defghijk" 49x98 ""`)
	if len(r.sizes) != 2 {
		t.Errorf("%d sizes kept for output of two", len(r.sizes))
	}
}
