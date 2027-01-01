package delivery

import (
	"context"
	"errors"
	"net"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/connectors"
)

func adapterCall(script string) connectors.Call {
	return connectors.Call{
		Connector: "hills", Sum: script, Program: "bin/run", Limit: 30 * time.Second, Reaches: []string{"registry.example"}, Body: []byte("a question"),
		Files: connectors.Files{connectors.FileName: []byte("kind: connector\n"), "bin/run": []byte("#!/bin/bash\n" + script)},
		Env:   map[string]string{"AGENITY_ACCOUNT": aKey, "PATH_INFO": "/programs"},
	}
}

// The adapter of somebody else has the folder of its connector, its account and its question, and nothing of Agenity.
func TestAnAdapterHasABoxOfItsOwn(t *testing.T) {
	b, s := stepping(t)
	a := &Adapters{Boxes: s}
	t.Cleanup(a.Close)
	t.Setenv("CHEPHERD_SECRET_OF_AGENITY", "only-for-agenity")
	c := adapterCall(`
printf 'Content-Type: text/plain\n\n'
echo "$PATH_INFO $(cat) $AGENITY_ACCOUNT"
ls "$WORK/connector"
env | grep -c only-for-agenity
echo "beside the answer" >&2
echo "$$" > "$HOME/was-here"; cat /proc/1/environ 2>/dev/null | tr '\0' '\n' | grep -c ghx_
exit 0`)
	d, err := a.Run(t.Context(), c)
	if want := "Content-Type: text/plain\n\n/programs a question " + aKey + "\nbin\nconnector.yaml\n0\n0\n"; err != nil || d.Code != 0 || string(d.Out) != want {
		t.Fatalf("%v %+v\n%s", err, d, d.Out)
	}
	b.nothingOf(aKey)

	// The next call finds the same box, and those at the same time have one each.
	begins := time.Now()
	c.Files["bin/run"] = []byte("another one, which nobody reads: the box has the folder already")
	if d, err = a.Run(t.Context(), c); err != nil || d.Code != 0 {
		t.Errorf("%v %+v after %s", err, d, time.Since(begins))
	}
	var all sync.WaitGroup
	for range 3 {
		all.Go(func() {
			if d, err := a.Run(t.Context(), adapterCall("cat; sleep 0.2")); err != nil || string(d.Out) != "a question" {
				t.Errorf("%v %q", err, d.Out)
			}
		})
	}
	all.Wait()
}

// What an adapter does wrong is known, and its box is not used again.
func TestAnAdapterThatDoesWhatItMustNot(t *testing.T) {
	_, s := stepping(t)
	a := &Adapters{Boxes: s}
	t.Cleanup(a.Close)
	d, err := a.Run(t.Context(), adapterCall(`for host in evil.example:443 registry.example:443; do curl -sS --max-time 5 "https://$host/" -o /dev/null; done; printf 'Status: 200\n\n'`))
	if err != nil || strings.Join(d.Refused, " ") != "evil.example" {
		t.Errorf("it was kept from %v: %v", d.Refused, err)
	}
	if d, err = a.Run(t.Context(), adapterCall("echo first >&2; echo no such account >&2; exit 3")); err != nil || d.Code != 3 || strings.TrimSpace(d.Says) != "no such account" {
		t.Errorf("%v %+v", err, d)
	}
	late := adapterCall("sleep 300")
	late.Limit = time.Second
	if d, err = a.Run(t.Context(), late); err != nil || !d.Late {
		t.Errorf("%v %+v", err, d)
	}
}

// Who does not wait for the box leaves it to the next one.
func TestAnAdapterWhoseBoxNobodyWaitsFor(t *testing.T) {
	_, s := stepping(t)
	a := &Adapters{Boxes: s}
	t.Cleanup(a.Close)
	gone, leaves := context.WithCancel(t.Context())
	leaves()
	if _, err := a.Run(gone, adapterCall("cat")); err == nil {
		t.Error("it waited")
	}
	if d, err := a.Run(t.Context(), adapterCall("cat")); err != nil || string(d.Out) != "a question" {
		t.Errorf("%v %q", err, d.Out)
	}
}

func TestAnAdapterWhereNoBoxIs(t *testing.T) {
	b := newBench(t)
	b.open().NoSite = "podman is switched off" // before the rounds begin, which read it
	b.goOn()
	a := &Adapters{Boxes: StepBoxes{Rounds: b.rounds}}
	if _, err := a.Run(t.Context(), adapterCall("cat")); err == nil || !strings.Contains(err.Error(), "only in a container of its own, and this Agenity cannot start one: podman is switched off.") {
		t.Errorf("%v", err)
	}
}

// A box is used for many calls, and each one finds it empty: the one before can have been for another account.
func TestAnAdapterFindsNothingOfTheCallBefore(t *testing.T) {
	_, s := stepping(t)
	a := &Adapters{Boxes: s}
	t.Cleanup(a.Close)
	c := adapterCall(`
ls -A "$HOME" "$TMPDIR" "$XDG_CACHE_HOME" | grep -v ':$\|^said$\|^$'
for at in "$HOME" "$TMPDIR" "$XDG_CACHE_HOME"; do mkdir -p "$at/.a/b"; echo "$AGENITY_ACCOUNT" > "$at/.a/b/kept"; echo "$AGENITY_ACCOUNT" > "$at/kept"; chmod 000 "$at/.a/b"; done
echo end; exit "$PATH_INFO"`)
	for _, code := range []string{"0", "3", "125", "0"} {
		c.Env["PATH_INFO"] = code
		if d, err := a.Run(t.Context(), c); err != nil || !strings.HasPrefix(string(d.Out), "end\n") || (d.Code == 0) != (code == "0") {
			t.Fatalf("%s: %v %+v %s", code, err, d, d.Out)
		}
	}
	if n := len(a.pools); n != 1 {
		t.Errorf("%d pools", n)
	}
}

// A host that only a file names does not lead an adapter into the network here, and the person reads which one wanted to.
func TestAnAdapterDoesNotGetIntoTheNetworkHere(t *testing.T) {
	_, s := stepping(t)
	var dialled atomic.Int32
	s.Rounds.boxes.dial = func(c control) dial {
		return func(_ context.Context, network, hostport string) (net.Conn, error) {
			if err := c(network, "10.1.2.3:443", nil); err != nil {
				return nil, &net.OpError{Op: "dial", Net: network, Err: err}
			}
			dialled.Add(1)
			return nil, errors.New("nobody is there")
		}
	}
	a := &Adapters{Boxes: s}
	t.Cleanup(a.Close)
	c := adapterCall(`curl -sS --max-time 5 "https://registry.example/" -o /dev/null; printf 'Status: 200\n\n'`)
	c.Abroad = c.Reaches
	if d, err := a.Run(t.Context(), c); err != nil || !slices.Equal(d.Inside, []string{"registry.example"}) || len(d.Refused) > 0 || dialled.Load() != 0 {
		t.Errorf("%v %+v, dialled %d times", err, d, dialled.Load())
	}
	c.Abroad = nil // a person has typed it
	if d, err := a.Run(t.Context(), c); err != nil || len(d.Inside) > 0 || dialled.Load() == 0 {
		t.Errorf("%v %+v, dialled %d times", err, d, dialled.Load())
	}
}
