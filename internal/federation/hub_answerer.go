// HubAnswerer is how an agent on another computer reaches its Agenity when nobody can open a
// connection to that one from outside: the loop asks the hub for offers, all of it outbound,
// and answers each with the addresses of this computer.
//
// It takes only lines (internal/line), which let nobody in but the containers that this
// Agenity has started. A message of somebody else comes by a project and no other way: see
// internal/project and docs/adr/0009-projects-of-several-agenities.md.
package federation

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/agenity-org/agenity/internal/webrtcrtc"
)

// hubAnswererPollInterval is the cadence at which the answerer drains
// its hub mailbox looking for inbound offer frames. 500ms keeps inbound
// connection setup sub-second without hammering the hub. Pinned, not
// slept-on, in tests (the in-process hub answers on the first poll).
const hubAnswererPollInterval = 500 * time.Millisecond

// HubAnswerer drains inbound offer frames from the hub + brings up an
// answerer PeerConnection per session. Construct via NewHubAnswerer; drive with Start(ctx).
type HubAnswerer struct {
	hubURL  string
	myOrgID string
	cfg     webrtcrtc.Config
	http    *http.Client

	// PollInterval overrides hubAnswererPollInterval. Zero uses the
	// default. Tests set a small value to keep the round-trip tight.
	PollInterval time.Duration

	// Line takes the connection of an agent that runs somewhere else (internal/line) and
	// returns when it has ended. Set it before Start.
	Line func(net.Conn) error

	mu   sync.Mutex
	pcs  map[string]*webrtcrtc.PeerConnection // keyed by sessionId
	done chan struct{}
}

// NewHubAnswerer constructs the answerer. httpClient may be nil (a
// 30s-timeout client is used). cfg carries the ICE servers (STUN
// defaults + hub TURN) the answerer PeerConnections gather against.
func NewHubAnswerer(hubURL, myOrgID string, cfg webrtcrtc.Config, httpClient *http.Client) *HubAnswerer {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 30 * time.Second}
	}
	return &HubAnswerer{
		hubURL:  hubURL,
		myOrgID: myOrgID,
		cfg:     cfg,
		http:    httpClient,
		pcs:     map[string]*webrtcrtc.PeerConnection{},
		done:    make(chan struct{}),
	}
}

// Start runs the poll loop until ctx is canceled. Blocking — callers
// typically `go answerer.Start(ctx)`. On ctx cancel it closes every
// live answerer PeerConnection + signals Stop waiters.
func (a *HubAnswerer) Start(ctx context.Context) {
	interval := a.PollInterval
	if interval <= 0 {
		interval = hubAnswererPollInterval
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	defer a.closeAll()
	defer close(a.done)
	for {
		a.pollOnce(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// Wait blocks until Start has returned (ctx canceled + cleanup done).
// Used by tests + graceful shutdown to confirm the loop has drained.
func (a *HubAnswerer) Wait() { <-a.done }

// pollOnce drains the hub mailbox + handles every offer frame found.
func (a *HubAnswerer) pollOnce(ctx context.Context) {
	frames, err := webrtcrtc.HubPending(ctx, a.http, a.hubURL, a.myOrgID)
	if err != nil {
		// Transient (hub down, network blip) — next tick retries.
		fmt.Fprintf(stderrPrintf, "[hub-answerer] pending poll: %v\n", err)
		return
	}
	for _, f := range frames {
		if f.Kind != "offer" {
			// Stray ice/answer frame — the offerer is the only one that
			// consumes answers; ignore here.
			continue
		}
		if err := a.handleOffer(ctx, f); err != nil {
			fmt.Fprintf(stderrPrintf, "[hub-answerer] handle offer session=%s from=%s: %v\n",
				f.SessionID, f.FromOrgID, err)
		}
	}
}

// handleOffer brings up an answerer PeerConnection for one offer frame,
// and posts the gathered answer back to the offerer via the hub.
func (a *HubAnswerer) handleOffer(ctx context.Context, f webrtcrtc.HubFrame) error {
	var offer = mustSessionDescription(f.Payload)
	pc, err := webrtcrtc.NewPeerConnectionForAnswerer(a.cfg)
	if err != nil {
		return fmt.Errorf("new answerer PC: %w", err)
	}
	if a.Line != nil {
		pc.OnStream(func(c net.Conn) {
			_ = a.Line(c)
			_ = c.Close()
			a.forget(f.SessionID, pc)
		})
	}
	answer, err := pc.SetRemoteOfferGathered(offer)
	if err != nil {
		_ = pc.Close()
		return fmt.Errorf("set remote offer: %w", err)
	}
	payload, err := json.Marshal(answer)
	if err != nil {
		_ = pc.Close()
		return fmt.Errorf("marshal answer: %w", err)
	}
	if err := webrtcrtc.HubPostFrame(ctx, a.http, a.hubURL, a.myOrgID, "answer", webrtcrtc.HubFrame{
		FromOrgID: a.myOrgID,
		ToOrgID:   f.FromOrgID,
		SessionID: f.SessionID,
		Payload:   payload,
	}); err != nil {
		_ = pc.Close()
		return fmt.Errorf("post answer: %w", err)
	}

	a.mu.Lock()
	// Replace any stale PC for this session (re-offer on the same id).
	if old, ok := a.pcs[f.SessionID]; ok {
		_ = old.Close()
	}
	a.pcs[f.SessionID] = pc
	a.mu.Unlock()
	return nil
}

func (a *HubAnswerer) forget(session string, pc *webrtcrtc.PeerConnection) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.pcs[session] == pc {
		delete(a.pcs, session)
	}
}

func (a *HubAnswerer) closeAll() {
	a.mu.Lock()
	pcs := a.pcs
	a.pcs = map[string]*webrtcrtc.PeerConnection{}
	a.mu.Unlock()
	for _, pc := range pcs {
		_ = pc.Close()
	}
}

// mustSessionDescription unmarshals a frame payload into a
// webrtc.SessionDescription, returning the zero value on error (the
// caller's SetRemoteOfferGathered then fails loudly with a real SDP
// parse error).
func mustSessionDescription(payload json.RawMessage) webrtcrtc.SessionDescription {
	var sd webrtcrtc.SessionDescription
	_ = json.Unmarshal(payload, &sd)
	return sd
}
