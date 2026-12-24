// Package session implements the per-PTY session model used by
// pty-server. A Session owns one PTY file descriptor + the child
// process attached to it, plus a fan-out hub that ships PTY stdout to
// any number of concurrent WebSocket subscribers (browser tabs, mobile
// card-mode clients).
//
// The ring buffer here keeps the trailing tail of PTY output so a
// newly attaching client can replay the recent terminal context
// before joining the live stream — see architecture.md §1 "ring
// buffer for replay" and §2 "Replay last N KB on reconnect" and the
// canonical "close laptop, open phone" multi-device handoff path in
// user-journey.md Scene 6.
//
// Default capacity is [DefaultRingBytes] (1 MiB); operators may
// override via SANDBOX_RING_BUFFER_BYTES at pty-server startup. See
// session.go documentation for the rationale + memory-budget
// reasoning. Pre-TBD-V22 (#1986 F1, 2026-05-20) the default was a
// hardcoded 256 KiB literal which on a real agent session rolled
// in well under a minute, defeating the multi-device replay claim.
package session

import "sync"

// RingBuffer is a fixed-capacity byte ring used to retain the recent
// tail of PTY stdout for replay on new client connect.
//
// The buffer is goroutine-safe: Write() is called from the PTY read
// loop, Snapshot() from any number of attaching subscribers.
type RingBuffer struct {
	mu   sync.Mutex
	buf  []byte
	cap  int
	full bool
	pos  int   // next write position
	end  int64 // how many bytes were ever written
}

// NewRingBuffer returns a ring of the given capacity in bytes. Use
// [DefaultRingBytes] (1 MiB) for the canonical Sandbox session default;
// callers that pass <= 0 get a 1-byte ring (preserves prior behaviour
// and protects make([]byte, …) from a zero-or-negative size).
func NewRingBuffer(capacity int) *RingBuffer {
	if capacity <= 0 {
		capacity = 1
	}
	return &RingBuffer{
		buf: make([]byte, capacity),
		cap: capacity,
	}
}

// Write appends p to the ring, overwriting the oldest bytes if needed.
// It never errors and never blocks beyond its own mutex.
func (r *RingBuffer) Write(p []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, b := range p {
		r.buf[r.pos] = b
		r.pos++
		if r.pos >= r.cap {
			r.pos = 0
			r.full = true
		}
	}
	r.end += int64(len(p))
	return len(p), nil
}

// Snapshot returns a copy of the ring contents in chronological order
// (oldest byte first). Safe to call while writes are in flight.
func (r *RingBuffer) Snapshot() []byte {
	all, _ := r.Since(-1)
	return all
}

// Since returns what was written after the first `from` bytes, and where it begins:
// at from, or at the oldest byte that is still here when from is not here.
func (r *RingBuffer) Since(from int64) ([]byte, int64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	held := int64(r.pos)
	if r.full {
		held = int64(r.cap)
	}
	n := r.end - from
	if from < 0 || n < 0 || n > held {
		n = held
	}
	out := make([]byte, n)
	first := r.pos - int(n)
	if first < 0 {
		first += r.cap
	}
	copied := copy(out, r.buf[first:])
	copy(out[copied:], r.buf)
	return out, r.end - n
}

// Len returns the number of bytes currently retained (<= cap).
func (r *RingBuffer) Len() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.full {
		return r.cap
	}
	return r.pos
}
