package main

import (
	"errors"
	"io"
	"net/http"
	"sync"
)

// The old ways are how two Agenities reached each other before there were rooms. Nobody proves
// there who he is, so they are only for a hub that lets in whom it knows by a certificate, and
// only with --old-addresses. Everybody else hears which version he needs.

// What one message has at most, and all that wait together. A body of 8 MB is 11 MB on its way.
const (
	mostRelayBody     = 8 << 20
	mostRelayFrame    = 12 << 20
	mostRelayWaits    = 64 << 20
	mostSignalingWait = 32 << 20
)

func (s *server) oldWays(mux *http.ServeMux) {
	mux.HandleFunc("/v1/", old)
	if !s.cfg.oldAddresses {
		return
	}
	mux.HandleFunc("/v1/signaling/offer", s.makeSignalingHandler(SignalingOffer))
	mux.HandleFunc("/v1/signaling/answer", s.makeSignalingHandler(SignalingAnswer))
	mux.HandleFunc("/v1/signaling/ice", s.makeSignalingHandler(SignalingICE))
	mux.HandleFunc("/v1/signaling/pending", s.handleSignalingPending)
	mux.HandleFunc("/v1/turn/credentials", s.handleTURNCredentials)
	// /v1/relay/tunnel is where a runner calls, /v1/relay/{org}/... goes to that runner.
	mux.HandleFunc("/v1/relay/", s.handleRelayInbound)
	mux.HandleFunc("/v1/federation/auth", s.handleFederationAuth)
}

// held counts bytes that wait, up to most.
type held struct {
	mu      sync.Mutex
	n, most int
}

func (h *held) take(n int) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.n+n > h.most {
		return false
	}
	h.n += n
	return true
}

func (h *held) give(n int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.n -= n
}

var errFull = errors.New("too much waits here already")

// read is all of a message, as long as there is room for it. The room is taken while it comes,
// and whoever has the message gives it back.
func (h *held) read(from io.Reader) ([]byte, error) {
	in := &counted{from: from, of: h}
	all, err := io.ReadAll(in)
	if err != nil {
		h.give(in.n)
		return nil, err
	}
	return all, nil
}

type counted struct {
	from io.Reader
	of   *held
	n    int
}

func (c *counted) Read(p []byte) (int, error) {
	n, err := c.from.Read(p)
	if n > 0 {
		if !c.of.take(n) {
			return 0, errFull
		}
		c.n += n
	}
	return n, err
}
