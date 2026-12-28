package main

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"log"
	"net"
	"net/netip"
	"strings"
	"sync"

	"github.com/pion/turn/v5"
)

// The relay carries what two Agenities say to each other when they cannot reach one another. It
// is no way into the network that it stands in: it sends only to addresses of the open internet,
// and to its own one where that is a place which it gave to somebody itself. Two that both come
// over this relay meet there.

// notOpen are the networks that are not the open internet, by the registries of IANA for
// addresses with a special purpose.
var notOpen = nets("0.0.0.0/8", "10.0.0.0/8", "100.64.0.0/10", "127.0.0.0/8", "169.254.0.0/16", "172.16.0.0/12",
	"192.0.0.0/24", "192.0.2.0/24", "192.88.99.0/24", "192.168.0.0/16", "198.18.0.0/15", "198.51.100.0/24",
	"203.0.113.0/24", "224.0.0.0/4", "240.0.0.0/4",
	"2001::/23", "2001:db8::/32", "2002::/16", "3fff::/20")

// openSix is all of version 6 that is given out at all. What holds an address of version 4
// inside (NAT64 and the like) lies outside of it, or in notOpen.
var openSix = netip.MustParsePrefix("2000::/3")

func nets(all ...string) []netip.Prefix {
	var out []netip.Prefix
	for _, one := range all {
		out = append(out, netip.MustParsePrefix(one))
	}
	return out
}

// mayReach says whether the relay sends to an address. own is the one that it gives out.
func mayReach(own, to net.IP) bool {
	at, ok := netip.AddrFromSlice(to)
	if !ok {
		return false
	}
	at = at.Unmap()
	if to.Equal(own) {
		return true // ownPlaces looks at the port
	}
	if at.Is6() && !openSix.Contains(at) {
		return false
	}
	for _, net := range notOpen {
		if net.Contains(at) {
			return false
		}
	}
	return true
}

// ownPlaces gives out places on the relay, and lets nothing through to its own address but to
// those. Else it would reach what listens on its computer behind the wall that guards it.
type ownPlaces struct {
	turn.RelayAddressGenerator
	ip   net.IP
	open sync.Map // the ports
}

func (o *ownPlaces) AllocatePacketConn(conf turn.AllocateListenerConfig) (net.PacketConn, net.Addr, error) {
	conn, addr, err := o.RelayAddressGenerator.AllocatePacketConn(conf)
	if err != nil {
		return nil, nil, err
	}
	at, ok := addr.(*net.UDPAddr)
	if !ok {
		_ = conn.Close()
		return nil, nil, errors.New("the relay has a place without a port")
	}
	o.open.Store(at.Port, true)
	return &place{conn, o, at.Port}, addr, nil
}

var errNoTCP = errors.New("the relay carries no TCP")

func (o *ownPlaces) AllocateListener(turn.AllocateListenerConfig) (net.Listener, net.Addr, error) {
	return nil, nil, errNoTCP
}

func (o *ownPlaces) AllocateConn(turn.AllocateConnConfig) (net.Conn, error) { return nil, errNoTCP }

type place struct {
	net.PacketConn
	of   *ownPlaces
	port int
}

func (p *place) WriteTo(b []byte, to net.Addr) (int, error) {
	at, ok := to.(*net.UDPAddr)
	if !ok {
		return 0, errors.New("the relay sends only UDP")
	}
	if at.IP.Equal(p.of.ip) {
		if _, open := p.of.open.Load(at.Port); !open {
			return len(b), nil // as lost as anything that nobody waits for
		}
	}
	return p.PacketConn.WriteTo(b, to)
}

func (p *place) Close() error {
	p.of.open.Delete(p.port)
	return p.PacketConn.Close()
}

// How many places one name has on the relay at once. A connection takes one or two on each side.
const (
	placesOfAnOwner = 64 // who has one connection for each guest and each computer
	placesOfOthers  = 8
	ownerMark       = "owner-"
)

// places counts them.
type places struct {
	mu    sync.Mutex
	taken map[string]int
}

func (p *places) free(name, _ string, _ net.Addr) bool {
	most := placesOfOthers
	if strings.HasPrefix(name, ownerMark) {
		most = placesOfAnOwner
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.taken[name] < most {
		return true
	}
	log.Printf("[chepherd-hub] turn alloc REFUSED user=%s has %d places", name, most)
	return false
}

func (p *places) add(name string, n int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.taken[name] += n; p.taken[name] <= 0 {
		delete(p.taken, name)
	}
}

// relayNames makes the name that a key has on the relay. It is the same each time, so the places
// of a key can be counted. The relay writes it into its log, so it does not say whose it is: a
// secret goes in that is gone when the hub ends.
func relayNames() func(key string, owner bool) string {
	secret := make([]byte, 32)
	_, _ = rand.Read(secret)
	return func(key string, owner bool) string {
		sum := hmac.New(sha256.New, secret)
		sum.Write([]byte(key))
		name := hex.EncodeToString(sum.Sum(nil)[:9])
		if owner {
			name = ownerMark + name
		}
		return name
	}
}
