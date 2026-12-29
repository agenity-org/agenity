package main

import (
	"crypto/sha256"
	"encoding/base64"
	"bytes"
	"context"
	"crypto/ed25519"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/pion/webrtc/v4"

	"github.com/agenity-org/agenity/internal/rooms"
)

// An Agenity of a version without rooms hears why nobody answers, and nobody learns of it.
func TestAnOldAgenityHearsWhyItIsAlone(t *testing.T) {
	hub, _ := newHubServer(t, &config{})
	for _, c := range []struct{ method, path, body string }{
		{"POST", "/v1/registry/announce", `{"orgId":"ada.example","card":{}}`},
		{"GET", "/v1/registry/peers", ""},
		{"POST", "/v1/signaling/offer", `{"toOrgId":"bob.example","sessionId":"s","payload":{"sdp":"x"}}`},
		{"GET", "/v1/signaling/pending?orgId=ada.example", ""},
		{"GET", "/v1/turn/credentials", ""},
		{"GET", "/v1/relay/tunnel", ""},
		{"POST", "/v1/relay/bob.example/a2a/x", "x"},
		{"POST", "/v1/federation/auth", "{}"},
	} {
		req, _ := http.NewRequest(c.method, hub.URL+c.path, strings.NewReader(c.body))
		req.Header.Set("X-Chepherd-Org", "ada.example")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusUpgradeRequired || !strings.Contains(string(b), "Update Agenity") {
			t.Errorf("%s %s: %d %s", c.method, c.path, resp.StatusCode, b)
		}
	}
}

// Two that meet in a room get the relay, others do not, and the log of the hub says nothing
// about either of them.
func TestTheHubWritesNothingAboutARoom(t *testing.T) {
	var said bytes.Buffer
	log.SetOutput(&said)
	defer log.SetOutput(os.Stderr)
	hub, _ := newHubServer(t, &config{turnListen: "127.0.0.1:0", turnSecret: "not-a-real-one", turnPublicHost: "127.0.0.1:9"})
	owner, guest := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{1}, 32)), ed25519.NewKeyFromSeed(bytes.Repeat([]byte{2}, 32))
	name, itsName := rooms.Name(owner.Public().(ed25519.PublicKey)), rooms.Name(guest.Public().(ed25519.PublicKey))
	ice := []webrtc.ICEServer{{URLs: []string{"stun:127.0.0.1:9"}}}
	o := rooms.NewOwner(rooms.Room{Hub: hub.URL, Key: owner, ICE: ice}, func(c net.Conn) { _, _ = io.Copy(c, c) })
	if err := o.Let(t.Context(), rooms.List{Guests: []string{itsName}}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	over := make(chan struct{})
	go func() { defer close(over); o.Keep(ctx, func(error) {}) }()
	defer func() { cancel(); <-over }()
	near, done := context.WithTimeout(ctx, 40*time.Second)
	defer done()
	c, err := rooms.Room{Hub: hub.URL, Name: name, Key: guest, ICE: ice}.Dial(near)
	if err != nil {
		t.Fatal(err)
	}
	_ = c.Close()
	for _, word := range []string{name, itsName, name[:8], itsName[:8], "candidate"} {
		if strings.Contains(said.String(), word) {
			t.Errorf("%q stands in the log of the hub:\n%s", word, said.String())
		}
	}
	resp, err := http.Get(hub.URL + "/v2/rooms/" + name + "/relay")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized || strings.Contains(string(b), "password") {
		t.Errorf("anybody gets the relay: %d %s", resp.StatusCode, b)
	}
}

// A phone's own camera opens this one. The browser runs only the script whose sum the page names.
func TestThePageOfAPhone(t *testing.T) {
	hub, _ := newHubServer(t, &config{})
	resp, err := http.Get(hub.URL + "/phone")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	_, script, _ := strings.Cut(string(b), "<script>")
	script, _, _ = strings.Cut(script, "</script>")
	sum := sha256.Sum256([]byte(script))
	if policy := resp.Header.Get("Content-Security-Policy"); resp.StatusCode != 200 || !strings.Contains(script, `"agenity://phone" + location.hash`) ||
		!strings.Contains(policy, "script-src 'sha256-"+base64.StdEncoding.EncodeToString(sum[:])+"'") {
		t.Errorf("%d %q %s", resp.StatusCode, policy, b)
	}
}

func TestThePageOfAnInvitation(t *testing.T) {
	hub, _ := newHubServer(t, &config{})
	resp, err := http.Get(hub.URL + "/join")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != 200 || !strings.Contains(string(b), "Join a project") || strings.Contains(string(b), "<script") {
		t.Errorf("%d %s", resp.StatusCode, b)
	}
}
