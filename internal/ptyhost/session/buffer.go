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

	sizes []size // of the terminal, for all that is still here, the oldest first
}

// size is how big the terminal is from byte `at` of its output on.
type size struct {
	at         int64
	rows, cols uint16
}

// Part is output that was made for one size of the terminal.
type Part struct {
	Rows, Cols uint16
	Output     []byte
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
	return r.since(from)
}

func (r *RingBuffer) since(from int64) ([]byte, int64) {
	held := r.held()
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

// Resize says how big the terminal is for all that is written from now on.
func (r *RingBuffer) Resize(rows, cols uint16) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if last := len(r.sizes) - 1; last >= 0 && r.sizes[last].at == r.end {
		r.sizes = r.sizes[:last] // nothing was written for it
	}
	r.sizes = append(r.sizes, size{r.end, rows, cols})
	for len(r.sizes) > 1 && r.sizes[1].at <= r.end-r.held() {
		r.sizes = r.sizes[1:]
	}
}

// Size is how big the terminal is now.
func (r *RingBuffer) Size() (rows, cols uint16) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.sizes) == 0 {
		return 0, 0
	}
	last := r.sizes[len(r.sizes)-1]
	return last.rows, last.cols
}

// Parts is what Since returns, cut where the size of the terminal changed. The last part
// has the size of now, also when nothing was written for it yet.
func (r *RingBuffer) Parts(from int64) ([]Part, int64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	output, begin := r.since(from)
	var parts []Part
	at := begin
	for i, size := range r.sizes {
		n := r.end - at
		if i+1 < len(r.sizes) {
			n = r.sizes[i+1].at - at
			if n <= 0 {
				continue
			}
		}
		parts = append(parts, Part{size.rows, size.cols, output[:n]})
		output, at = output[n:], at+n
	}
	return parts, begin
}

// Len returns the number of bytes currently retained (<= cap).
func (r *RingBuffer) Len() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return int(r.held())
}

func (r *RingBuffer) held() int64 {
	if r.full {
		return int64(r.cap)
	}
	return int64(r.pos)
}
