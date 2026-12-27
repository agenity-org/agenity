package federation

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/pion/webrtc/v4"

	"github.com/agenity-org/agenity/internal/line"
	"github.com/agenity-org/agenity/internal/ptyhost/session"
	"github.com/agenity-org/agenity/internal/webrtcrtc"
)

// An agent on another computer calls home over the hub. All that it prints arrives, also when
// the line breaks, and the hub sees none of it.
func TestTheLineOfAnAgentOverTheHub(t *testing.T) {
	hub := newFakeHub()
	var seen atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen.Add(max(r.ContentLength, 0))
		hub.handler().ServeHTTP(w, r)
	}))
	defer srv.Close()
	// Nobody answers there, so the two use the addresses of this machine.
	cfg := webrtcrtc.Config{ICEServers: []webrtc.ICEServer{{URLs: []string{"stun:127.0.0.1:9"}}}}
	h, err := line.NewHost(ed25519.NewKeyFromSeed(bytes.Repeat([]byte{3}, 32)))
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	ctx, cancel := context.WithCancel(t.Context())
	answerer := NewHubAnswerer(srv.URL, "org-home", cfg, srv.Client())
	answerer.PollInterval = 20 * time.Millisecond
	answerer.Line = h.Serve
	go answerer.Start(ctx)
	defer answerer.Wait()

	door := line.Door{To: "hub", As: "ada", Token: h.Invite("ada", time.Minute), Key: h.Fingerprint()}
	var now atomic.Value
	guest := &line.Guest{Door: door, At: "127.0.0.1:0", Say: t.Logf, Dial: func(ctx context.Context) (net.Conn, error) {
		s := webrtcrtc.NewHubSignaler(srv.URL, "org-home~ada", srv.Client())
		s.PollInterval = 20 * time.Millisecond
		c, err := webrtcrtc.DialStream(ctx, cfg, s, webrtcrtc.HubPeerScheme+"org-home")
		if err == nil {
			now.Store(c)
		}
		return c, err
	}}
	over := make(chan struct{})
	go func() { defer close(over); _ = guest.Run(ctx) }()
	defer func() { cancel(); <-over }()

	const n = 3_000_000
	s, err := h.Session("ada", "t", session.Spec{RingBytes: session.MaxRingBytes, Command: []string{"sh", "-c",
		"stty raw -echo; yes 0123456789abcde | head -c 1500000; read x; yes 0123456789abcde | head -c 1500000; exit 4"}})
	if err != nil {
		t.Fatal(err)
	}
	size := func(want int) {
		t.Helper()
		for end := time.Now().Add(40 * time.Second); len(s.RingSnapshot()) < want; time.Sleep(10 * time.Millisecond) {
			if time.Now().After(end) {
				t.Fatalf("%d bytes came, want %d", len(s.RingSnapshot()), want)
			}
		}
	}
	size(n / 2)
	_ = now.Load().(net.Conn).Close()
	if _, err := s.Write([]byte("go\n")); err != nil {
		t.Fatal(err)
	}
	size(n)
	<-s.Done()
	if got := string(s.RingSnapshot()); got != strings.Repeat("0123456789abcde\n", n/16) || s.ExitCode() != 4 {
		t.Errorf("%d bytes came and it ended with %d", len(got), s.ExitCode())
	}
	if seen.Load() == 0 || seen.Load() > 100_000 {
		t.Errorf("%d bytes went to the hub: it carries only how the two computers find each other", seen.Load())
	}
}

// fakeHub is the minimal body-blind signaling queue + directory the
// real chepherd-hub implements (cmd/chepherd-hub/signaling.go). Keyed by
// toOrgId; DrainPending on read. No mTLS — identity is the
// X-Chepherd-Org header (dev mode).
type fakeHub struct {
	mu     sync.Mutex
	frames map[string][]webrtcrtc.HubFrame // key: toOrgId
}

func newFakeHub() *fakeHub {
	return &fakeHub{frames: map[string][]webrtcrtc.HubFrame{}}
}

func (h *fakeHub) handler() http.Handler {
	mux := http.NewServeMux()
	post := func(kind string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			var f webrtcrtc.HubFrame
			if err := json.NewDecoder(r.Body).Decode(&f); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			f.Kind = kind
			f.CreatedAt = time.Now().UTC()
			h.mu.Lock()
			h.frames[f.ToOrgID] = append(h.frames[f.ToOrgID], f)
			h.mu.Unlock()
			w.WriteHeader(http.StatusAccepted)
			_ = json.NewEncoder(w).Encode(map[string]any{"accepted": true})
		}
	}
	mux.HandleFunc("/v1/signaling/offer", post("offer"))
	mux.HandleFunc("/v1/signaling/answer", post("answer"))
	mux.HandleFunc("/v1/signaling/ice", post("ice"))
	mux.HandleFunc("/v1/signaling/pending", func(w http.ResponseWriter, r *http.Request) {
		org := r.URL.Query().Get("orgId")
		h.mu.Lock()
		frames := h.frames[org]
		delete(h.frames, org)
		h.mu.Unlock()
		_ = json.NewEncoder(w).Encode(map[string]any{
			"org":    org,
			"frames": frames,
			"count":  len(frames),
		})
	})
	// TURN disabled in this test → 503 so the daemon falls through to
	// STUN-only (which for loopback host candidates is fine).
	mux.HandleFunc("/v1/turn/credentials", func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "TURN not configured", http.StatusServiceUnavailable)
	})
	return mux
}
