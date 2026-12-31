package runtimehttp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"time"

	"github.com/agenity-org/agenity/internal/phones"
)

// phoneRoutes are for the page: which phones there are, a code for a new one, and away with one.
func (s *Server) phoneRoutes(mux *http.ServeMux) {
	handle := func(route string, do http.HandlerFunc) {
		mux.HandleFunc(route, func(w http.ResponseWriter, r *http.Request) {
			if s.Phones == nil {
				writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "Phones are off here. The log says why."})
				return
			}
			do(w, r)
		})
	}
	const at = "/api/v1/phones"
	handle("GET "+at, func(w http.ResponseWriter, _ *http.Request) {
		hub, trouble := s.Phones.Hub()
		writeJSON(w, http.StatusOK, map[string]any{"phones": s.Phones.List(), "hub": hub, "trouble": trouble})
	})
	handle("POST "+at, func(w http.ResponseWriter, r *http.Request) {
		link, id, until, err := s.Phones.Invite(r.Context())
		switch {
		case errors.Is(err, phones.ErrNoHub), errors.Is(err, phones.ErrMost):
			writeJSON(w, http.StatusConflict, map[string]any{"error": err.Error()})
		case err != nil:
			fmt.Fprintf(os.Stderr, "[phones] %v\n", err)
			writeJSON(w, http.StatusBadGateway, map[string]any{"error": plain(err)})
		default:
			writeJSON(w, http.StatusCreated, map[string]any{"link": link, "id": id, "until": until})
		}
	})
	handle("DELETE "+at+"/{id}", func(w http.ResponseWriter, r *http.Request) {
		was, err := s.Phones.Remove(r.PathValue("id"))
		switch {
		case err != nil:
			fmt.Fprintf(os.Stderr, "[phones] one is out, but it cannot be noted: %v\n", err)
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "The phone is out, but only until Agenity starts again: it cannot be written down. The log says why."})
		case !was:
			writeJSON(w, http.StatusNotFound, map[string]any{"error": "There is no such phone (any more)."})
		default:
			writeJSON(w, http.StatusOK, map[string]any{"ok": true})
		}
	})
}

// RingPhones rings the phones with a closed app for what calls the person, see newestCall, until ctx
// ends. What they read or answer on the page at once does not ring.
func (s *Server) RingPhones(ctx context.Context) {
	news, quiet := s.transcripts.subscribe(allTeams)
	defer quiet()
	s.Phones.Ring() // when Agenity ended, the bell for the last message may not have rung yet
	for last := time.Now(); ; {
		select {
		case <-ctx.Done():
			return
		case <-news:
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(reads):
		}
		if newest := s.newestCall(ctx); newest.After(last) {
			last = newest
			s.Phones.Ring()
		}
	}
}

// reads is how long somebody has who looks at the page.
var reads = 2 * time.Second

// ForPhones is all that a phone can ask for, over its line. It has no way to the subscriptions,
// the Git accounts, the terminals and the settings: who finds a phone finds none of these. What
// is written there counts as the word of the person.
func (s *Server) ForPhones() http.Handler {
	if s.rt != nil {
		s.read.begin(s.rt.StateDir())
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/phone", func(w http.ResponseWriter, r *http.Request) {
		is, _ := s.Phones.Asking(r.Context())
		writeJSON(w, http.StatusOK, map[string]any{"name": is.Name, "version": Version})
	})
	mux.HandleFunc("PUT /api/v1/phone", func(w http.ResponseWriter, r *http.Request) {
		var a struct {
			Name  string
			Rings *bool // whether it wants the bell, see RingPhones
		}
		is, known := s.Phones.Asking(r.Context())
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&a); err != nil || !known {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "This cannot be read."})
			return
		}
		if err := s.Phones.Name(is.ID, a.Name); err != nil {
			fmt.Fprintf(os.Stderr, "[phones] a name cannot be noted: %v\n", err)
		}
		said := map[string]any{"ok": true}
		if a.Rings != nil {
			if err := s.Phones.Rings(is.ID, *a.Rings); err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "Agenity cannot note that now."})
				return
			}
			said["rings"] = *a.Rings // an Agenity before 0.35 says nothing about it
		}
		writeJSON(w, http.StatusOK, said)
	})
	mux.HandleFunc("GET /api/v1/chats", s.chats)
	mux.HandleFunc("GET /api/v1/chats/{name}/messages", s.chatMessages)
	mux.HandleFunc("POST /api/v1/chats/{name}/messages", s.chatWrite)
	mux.HandleFunc("POST /api/v1/chats/{name}/read", s.chatRead)
	s.forYouRoutes(mux)
	s.homeRoutes(mux)
	mux.HandleFunc("GET /api/v1/teams", s.teamsHandler)
	// What the project of a team knows (memory.go) is asked by the name of the team only. Which repository
	// that is, Agenity looks up itself, and an address in the question names a place in that one.
	for _, part := range []string{"messages", "course", "waited", "progress", "raci", "memory", "memory/search", "memory/open", "memory/related"} {
		mux.HandleFunc("GET /api/v1/teams/{name}/"+part, s.teamByName)
	}
	mux.HandleFunc("GET /api/v1/teams/{name}/tickets/{number}", s.teamTicket)
	mux.HandleFunc("GET /api/v1/teams/{name}/tickets/{number}/pictures/{proof}", s.proofPicture)
	mux.HandleFunc("GET /api/v1/events/stream", s.eventsStream)
	mux.HandleFunc("GET /api/v1/speech", s.speechWay)
	mux.HandleFunc("POST /api/v1/speech/listen", s.speechListen)
	mux.HandleFunc("POST /api/v1/speech/say", s.speechSay)
	mux.HandleFunc("POST /api/v1/speech/begin", s.speechBegins)
	mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "A phone cannot ask for this."})
	})
	return noWayUp(mux)
}
