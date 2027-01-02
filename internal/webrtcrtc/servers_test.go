package webrtcrtc

import (
	"os"
	"testing"

	"github.com/agenity-org/agenity/internal/webrtcrtc/stuntest"
)

// The computers of these tests ask a server beside them.
func TestMain(m *testing.M) {
	s, stop, err := stuntest.Start()
	if err != nil {
		panic(err)
	}
	Plug(func() []string { return []string{s.Address} })
	code := m.Run()
	stop()
	os.Exit(code)
}

func TestTheAddressOfAServer(t *testing.T) {
	t.Parallel()
	for address, want := range map[string]string{
		"stun:stun.example.org:3478": "stun.example.org:3478", "stun:stun.example.org": "stun.example.org:3478", "stun:[2001:db8::1]:19302": "[2001:db8::1]:19302", "stun:STUN.example.org:1": "stun.example.org:1",
		"": "", "stun:": "", "stun.example.org:3478": "", "stuns:stun.example.org:5349": "", "turn:stun.example.org:3478": "", "https://stun.example.org": "", "stun://stun.example.org": "",
		"stun:stun.example.org:0": "", "stun:stun.example.org:70000": "", "stun:stun.example.org:3478?transport=tcp": "", "stun:a b:3478": "", "stun:me@stun.example.org:3478": "", "stun:stun.example.org:3478/x": "",
	} {
		if got := HostOf(address); got != want {
			t.Errorf("%q: %q, want %q", address, got, want)
		}
	}
}

// One wrong entry among several ends no connection.
func TestAWrongServerIsLeftOut(t *testing.T) {
	t.Parallel()
	all := Asked([]string{"stun:stun.example.org:3478", "nonsense", "turn:turn.example.org:3478"})
	if len(all) != 1 || all[0].URLs[0] != "stun:stun.example.org:3478" {
		t.Errorf("%+v", all)
	}
	if Asked(nil) != nil {
		t.Error("nobody is asked, and there is a server")
	}
}

func TestAServerSaysHowItSeesThisComputer(t *testing.T) {
	t.Parallel()
	s := stuntest.New(t)
	if err := Seen(t.Context(), s.Address); err != nil || s.Asked.Load() == 0 {
		t.Errorf("%v, asked %d times", err, s.Asked.Load())
	}
	silent := stuntest.New(t)
	_ = silent.PacketConn.Close()
	if err := Seen(t.Context(), silent.Address); err == nil {
		t.Error("nobody is there, and it answers")
	}
}
