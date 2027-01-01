// Command service runs the sign-in service for tests as a process of its own, for a walk through the page in a browser. It prints its address on one
// line, and ends with its input. Under /set a test says who can sign in there, and what the service does.
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"time"

	"github.com/agenity-org/agenity/internal/auth/signintest"
)

func main() {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		log.Fatal(err)
	}
	at := "http://" + l.Addr().String()
	s := signintest.New(at)
	mux := http.NewServeMux()
	mux.Handle("/", s)
	mux.HandleFunc("PUT /set/users", said(func(r *http.Request) error {
		var u signintest.User
		if err := json.NewDecoder(r.Body).Decode(&u); err != nil {
			return err
		}
		s.Has(u)
		return nil
	}))
	mux.HandleFunc("DELETE /set/users/{id}", said(func(r *http.Request) error { s.Loses(r.PathValue("id")); return nil }))
	mux.HandleFunc("PUT /set", said(func(r *http.Request) error {
		var is struct {
			Away   *bool   `json:"away"`
			Lasts  *int    `json:"lasts"` // seconds
			Pushes *string `json:"pushes"`
			Bearer *string `json:"bearer"`
		}
		if err := json.NewDecoder(r.Body).Decode(&is); err != nil {
			return err
		}
		s.Set(func(s *signintest.Service) {
			if is.Away != nil {
				s.Away = *is.Away
			}
			if is.Lasts != nil {
				s.Lasts = time.Duration(*is.Lasts) * time.Second
			}
			if is.Pushes != nil {
				s.Pushes = *is.Pushes
			}
			if is.Bearer != nil {
				s.Bearer = *is.Bearer
			}
		})
		return nil
	}))
	mux.HandleFunc("POST /set/push/{id}", said(func(r *http.Request) error { return s.Push(r.Context(), r.PathValue("id")) }))
	fmt.Println(at)
	go func() {
		_, _ = io.Copy(io.Discard, os.Stdin) // whoever began it is gone
		_ = l.Close()
	}()
	if err := http.Serve(l, mux); err != nil && !errors.Is(err, net.ErrClosed) { //nolint:gosec // a test on this machine only
		log.Fatal(err)
	}
}

func said(does func(*http.Request) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := does(r); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}
