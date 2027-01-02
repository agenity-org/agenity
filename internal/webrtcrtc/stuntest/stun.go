// Package stuntest is a server for tests that tells a computer how it is seen.
package stuntest

import (
	"net"
	"sync/atomic"
	"testing"

	"github.com/pion/turn/v5"
)

// Server is one. Asked is how many packets came.
type Server struct {
	Address string // like stun:127.0.0.1:3478
	net.PacketConn
	Asked atomic.Int64
}

func (s *Server) ReadFrom(b []byte) (int, net.Addr, error) {
	n, from, err := s.PacketConn.ReadFrom(b)
	if err == nil {
		s.Asked.Add(1)
	}
	return n, from, err
}

// New starts one until the test ends.
func New(t testing.TB) *Server {
	t.Helper()
	s, stop, err := Start()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(stop)
	return s
}

// Start starts one for all tests of a package.
func Start() (s *Server, stop func(), err error) {
	conn, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		return nil, nil, err
	}
	s = &Server{Address: "stun:" + conn.LocalAddr().String(), PacketConn: conn}
	srv, err := turn.NewServer(turn.ServerConfig{
		Realm:       "test",
		AuthHandler: func(*turn.RequestAttributes) (string, []byte, bool) { return "", nil, false },
		PacketConnConfigs: []turn.PacketConnConfig{{PacketConn: s, RelayAddressGenerator: &turn.RelayAddressGeneratorStatic{
			RelayAddress: net.IPv4(127, 0, 0, 1), Address: "127.0.0.1"}}},
	})
	return s, func() { _ = srv.Close() }, err
}
