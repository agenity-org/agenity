package webrtcrtc

import (
	"context"
	"io"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/pion/webrtc/v4"
)

// next is another computer in the same process. Whoever answers says something at once, as an
// SSH server does.
type next struct {
	Signaler
	t    *testing.T
	said chan error
}

func (n next) ExchangeOffer(_ context.Context, _ string, offer webrtc.SessionDescription) (webrtc.SessionDescription, error) {
	pc, err := NewPeerConnectionForAnswerer(noServers)
	if err != nil {
		return webrtc.SessionDescription{}, err
	}
	pc.OnStream(func(c net.Conn) {
		_, err := c.Write([]byte("hello"))
		n.said <- err
	})
	n.t.Cleanup(func() { _ = pc.Close() })
	return pc.SetRemoteOfferGathered(offer)
}

var noServers = Config{ICEServers: []webrtc.ICEServer{{}}}

func TestWhoeverAnswersCanSpeakFirst(t *testing.T) {
	for range 20 {
		ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
		n := next{t: t, said: make(chan error, 1)}
		c, err := DialStream(ctx, noServers, n, "")
		if err != nil {
			t.Fatal(err)
		}
		if err := <-n.said; err != nil {
			t.Fatalf("the first word: %v", err)
		}
		b := make([]byte, 5)
		if _, err := io.ReadFull(c, b); err != nil || string(b) != "hello" {
			t.Fatalf("%q, %v", b, err)
		}
		_ = c.Close()
		cancel()
	}
}

func TestCreateOfferGathered_BundlesCandidates(t *testing.T) {
	t.Parallel()
	pc, err := NewPeerConnection(Config{ICEServers: nil})
	if err != nil {
		t.Fatalf("NewPeerConnection: %v", err)
	}
	defer pc.Close()
	offer, err := pc.CreateOfferGathered()
	if err != nil {
		t.Fatalf("CreateOfferGathered: %v", err)
	}
	// Non-trickle: the gathered offer SDP must already carry at least one
	// host candidate inline (a=candidate), so the answerer can complete
	// the connection without any follow-up ICE frames.
	if !strings.Contains(offer.SDP, "a=candidate") {
		t.Fatalf("gathered offer SDP carries no a=candidate line:\n%s", offer.SDP)
	}
}
