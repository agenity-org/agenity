package webrtcrtc

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"sync"
	"time"

	"github.com/pion/webrtc/v4"
)

// StreamLabel is the name of a data channel that carries bytes instead of JSON-RPC: the line of
// an agent that runs somewhere else (internal/line).
const StreamLabel = "agenity-line"

// DialStream opens a connection to a peer through the signaler. The bytes go from computer to
// computer, or over the relay of the hub, and are encrypted between the two ends.
func DialStream(ctx context.Context, cfg Config, signaler Signaler, peerURL string) (net.Conn, error) {
	cfg.ChannelLabel = StreamLabel
	pc, err := NewPeerConnection(cfg)
	if err != nil {
		return nil, err
	}
	s := newStream(pc, pc.ch)
	offer, err := pc.CreateOfferGathered()
	if err == nil {
		var answer webrtc.SessionDescription
		if answer, err = signaler.ExchangeOffer(ctx, peerURL, offer); err == nil {
			err = pc.SetRemoteAnswer(answer)
		}
	}
	if err != nil {
		_ = s.Close()
		return nil, err
	}
	select {
	case <-s.open:
		return s, nil
	case <-s.closed:
		return nil, errors.New("webrtc: the two computers find no way to each other")
	case <-ctx.Done():
		_ = s.Close()
		return nil, fmt.Errorf("webrtc: the two computers find no way to each other: %w", ctx.Err())
	}
}

// OnStream registers who takes a data channel that carries bytes. Set it before the offer.
func (p *PeerConnection) OnStream(cb func(net.Conn)) {
	p.mu.Lock()
	p.onStream = cb
	p.mu.Unlock()
}

// stream is a data channel as a connection.
type stream struct {
	pc     *PeerConnection
	ch     *webrtc.DataChannel
	in     *io.PipeReader
	open   chan struct{}
	low    chan struct{}
	closed chan struct{}
	once   sync.Once
	write  sync.Mutex
}

const (
	mostInMessage  = 16 << 10  // what every implementation takes in one message
	mostUnsent     = 1 << 20   // Write waits when more is on its way,
	fewEnoughAgain = 256 << 10 // until it is this
)

func newStream(pc *PeerConnection, ch *webrtc.DataChannel) *stream {
	in, out := io.Pipe()
	s := &stream{pc: pc, ch: ch, in: in, open: make(chan struct{}), low: make(chan struct{}, 1), closed: make(chan struct{})}
	ch.SetBufferedAmountLowThreshold(fewEnoughAgain)
	ch.OnBufferedAmountLow(func() {
		select {
		case s.low <- struct{}{}:
		default:
		}
	})
	// Whoever reads slowly holds the channel up here, and with it the other side.
	ch.OnMessage(func(m webrtc.DataChannelMessage) { _, _ = out.Write(m.Data) })
	ch.OnOpen(func() { close(s.open) })
	ch.OnClose(func() { _ = s.Close() })
	pc.pc.OnConnectionStateChange(func(now webrtc.PeerConnectionState) {
		if now == webrtc.PeerConnectionStateFailed || now == webrtc.PeerConnectionStateClosed {
			_ = s.Close()
		}
	})
	return s
}

func (s *stream) Read(p []byte) (int, error) { return s.in.Read(p) }

func (s *stream) Write(p []byte) (n int, err error) {
	s.write.Lock()
	defer s.write.Unlock()
	for len(p) > 0 {
		for s.ch.BufferedAmount() > mostUnsent {
			select {
			case <-s.low:
			case <-time.After(time.Second): // the notice can come before it is waited for
			case <-s.closed:
				return n, net.ErrClosed
			}
		}
		part := p[:min(len(p), mostInMessage)]
		if err := s.ch.Send(part); err != nil {
			return n, err
		}
		n, p = n+len(part), p[len(part):]
	}
	return n, nil
}

func (s *stream) Close() error {
	s.once.Do(func() {
		close(s.closed)
		_ = s.in.CloseWithError(io.EOF)
		go func() { _ = s.pc.Close() }() // it waits for callbacks, and this can be one
	})
	return nil
}

func (s *stream) LocalAddr() net.Addr              { return streamAddr{} }
func (s *stream) RemoteAddr() net.Addr             { return streamAddr{} }
func (s *stream) SetDeadline(time.Time) error      { return os.ErrNoDeadline }
func (s *stream) SetReadDeadline(time.Time) error  { return os.ErrNoDeadline }
func (s *stream) SetWriteDeadline(time.Time) error { return os.ErrNoDeadline }

type streamAddr struct{}

func (streamAddr) Network() string { return "webrtc" }
func (streamAddr) String() string  { return StreamLabel }
