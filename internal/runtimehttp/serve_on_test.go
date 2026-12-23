package runtimehttp

import (
	"net"
	"net/http"
	"testing"
)

// ServeOn returns an error for a port that is taken, and an open port
// otherwise.
func TestServeOnReportsATakenPort(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	if srv, err := New(nil).ServeOn(ln.Addr().String()); err == nil {
		_ = srv.Close()
		t.Fatal("no error for a port that is taken")
	}
	addr := ln.Addr().String()
	_ = ln.Close()
	srv, err := New(nil).ServeOn(addr)
	if err != nil {
		t.Fatalf("free port: %v", err)
	}
	defer srv.Close()
	resp, err := http.Get("http://" + addr + "/no-such-page")
	if err != nil {
		t.Fatalf("the port is not open when ServeOn returns: %v", err)
	}
	_ = resp.Body.Close()
}
