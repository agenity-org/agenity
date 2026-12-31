package cmd

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"time"

	"github.com/agenity-org/agenity/internal/rooms"
)

// frontAt has the rooms of this Agenity at an address of its own, where its phones and the
// Agenities that it has invited come straight to it. It is nil without such an address.
func frontAt(listen, address string) (*rooms.Front, error) {
	switch {
	case listen == "" && address == "":
		return nil, nil
	case listen == "" || address == "":
		return nil, errors.New("--direct-listen and --direct-address go together: where this Agenity listens, and the address under which others reach that")
	case rooms.CheckHub(address) != nil:
		return nil, fmt.Errorf("--direct-address: %q is no address, such as https://agents.example.org", address)
	}
	return rooms.NewFront(), nil
}

// comeStraight answers at that address until ctx ends: the rooms, which let in only who has a key
// there, two pages that say what to do with a link, and what a cluster somewhere else needs. The page, the
// API and the tools are not there: on a platform they stand behind its sign-in, and this address does not.
func comeStraight(ctx context.Context, listen string, front *rooms.Front, clusters func(*http.ServeMux)) error {
	if front == nil {
		return nil
	}
	at, err := net.Listen("tcp", listen)
	if err != nil {
		return fmt.Errorf("--direct-listen: %w", err)
	}
	mux := doorOf(front)
	clusters(mux)
	srv := serverForStrangers(mux)
	context.AfterFunc(ctx, func() { _ = srv.Close() })
	go func() {
		if err := srv.Serve(at); !errors.Is(err, http.ErrServerClosed) {
			fmt.Fprintf(os.Stderr, "[direct] no phone and no other Agenity comes in any more: %v\n", err)
		}
	}()
	return nil
}

func doorOf(front *rooms.Front) *http.ServeMux {
	mux := http.NewServeMux()
	mux.Handle("/v2/rooms/", front)
	mux.HandleFunc("GET /phone", rooms.PhonePage)
	mux.HandleFunc("GET /join", rooms.JoinPage)
	return mux
}

// serverForStrangers stands open to strangers. One who announces a body and does not send it would
// hold his connection, and with enough of them every way from a proxy to here: before Go sends an
// answer it waits for the rest. So such an answer ends the connection, and a request has its time.
// Neither touches a line or a long question, which have been read when they begin.
func serverForStrangers(to http.Handler) *http.Server {
	return &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.ContentLength != 0 {
				w.Header().Set("Connection", "close")
			}
			to.ServeHTTP(w, r)
		}),
		ReadTimeout: 20 * time.Second, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 2 * time.Minute, MaxHeaderBytes: 16 << 10,
	}
}
