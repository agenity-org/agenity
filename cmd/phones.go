package cmd

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"time"
)

// openForPhones answers the phones at an address of their own until ctx ends. The page and the API
// are not there: on a platform they stand behind its sign-in, and this address does not.
func openForPhones(ctx context.Context, listen string, door http.Handler) error {
	switch {
	case listen == "" && door == nil:
		return nil
	case listen == "" || door == nil:
		return errors.New("--phones-listen and --phones-address go together: where this Agenity listens, and the address under which phones reach that")
	}
	at, err := net.Listen("tcp", listen)
	if err != nil {
		return fmt.Errorf("--phones-listen: %w", err)
	}
	srv := &http.Server{Handler: door, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 2 * time.Minute, MaxHeaderBytes: 16 << 10}
	context.AfterFunc(ctx, func() { _ = srv.Close() })
	go func() {
		if err := srv.Serve(at); !errors.Is(err, http.ErrServerClosed) {
			fmt.Fprintf(os.Stderr, "[phones] no phone comes in any more: %v\n", err)
		}
	}()
	return nil
}
