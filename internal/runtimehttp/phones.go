package runtimehttp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"slices"
	"time"

	"github.com/agenity-org/agenity/internal/people"
	"github.com/agenity-org/agenity/internal/phones"
	"github.com/agenity-org/agenity/internal/trouble"
)

// phoneRoutes are for the page: which phones there are, a code for a new one, and away with one.
func (s *Server) phoneRoutes(mux router) {
	handle := func(route string, do http.HandlerFunc) {
		mux.HandleFunc(route, func(w http.ResponseWriter, r *http.Request) {
			if s.Phones == nil {
				writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "Phones are off here. " + trouble.InTheLog})
				return
			}
			do(w, r)
		})
	}
	const at = "/api/v1/phones"
	handle("GET "+at, func(w http.ResponseWriter, r *http.Request) {
		hub, trouble := s.Phones.Hub()
		mine := slices.DeleteFunc(s.Phones.List(), func(p phones.Phone) bool { return !s.mine(r.Context(), people.Phone, p.ID) })
		writeJSON(w, http.StatusOK, map[string]any{"phones": mine, "hub": hub, "trouble": trouble})
	})
	handle("POST "+at, func(w http.ResponseWriter, r *http.Request) {
		link, id, until, err := s.Phones.Invite(r.Context())
		if err == nil && s.People != nil {
			// Before anybody can use the code: a phone of which nobody knows whose it is is the first person's.
			if err = s.People.Own(people.Phone, id, s.me(r.Context())); err != nil {
				_, _ = s.Phones.Remove(id)
			}
		}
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
		var was bool
		var err error
		if s.mine(r.Context(), people.Phone, r.PathValue("id")) {
			was, err = s.Phones.Remove(r.PathValue("id"))
		}
		switch {
		case err != nil:
			fmt.Fprintf(os.Stderr, "[phones] one is out, but it cannot be noted: %v\n", err)
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "The phone is out, but only until Agenity starts again. " + trouble.NotKept(err)})
		case !was:
			writeJSON(w, http.StatusNotFound, map[string]any{"error": "There is no such phone (any more)."})
		default:
			writeJSON(w, http.StatusOK, map[string]any{"ok": true})
		}
	})
}

// RingPhones rings the phones with a closed app for what calls the person whose they are, see newestCall, until ctx
// ends. What they read or answer on the page at once does not ring.
func (s *Server) RingPhones(ctx context.Context) {
	news, quiet := s.transcripts.subscribe(allTeams)
	defer quiet()
	s.Phones.Ring()                                   // when Agenity ended, the bell for the last message may not have rung yet
	began, last := time.Now(), map[string]time.Time{} // by the person
	for {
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
		for person := range s.withPhones() {
			if until, ends := s.phonesUntil(person); ends && !time.Now().Before(until) || s.People != nil && !s.People.IsHere(person) {
				continue // it would ring for something that it cannot show
			}
			before := last[person]
			if before.IsZero() {
				before = began
			}
			if newest := s.newestCall(s.inNameOf(ctx, person)); newest.After(before) {
				last[person] = newest
				s.Phones.RingThose(func(id string) bool { return s.whose(people.Phone, id) == person })
			}
		}
	}
}

// withPhones are the people who have one, as who gives them, and the first person in any case.
func (s *Server) withPhones() map[string]bool {
	all := map[string]bool{"": true}
	for _, one := range s.Phones.List() {
		all[s.whose(people.Phone, one.ID)] = true
	}
	return all
}

// reads is how long somebody has who looks at the page.
var reads = 2 * time.Second

// ForPhones is all that a phone can ask for, over its line. It has no way to the subscriptions,
// the Git accounts, the terminals and the settings: who finds a phone finds none of these. What
// is written there counts as the word of the person whose phone it is.
func (s *Server) ForPhones() http.Handler {
	if s.rt != nil {
		s.read.begin(s.rt.StateDir(), time.Now())
	}
	return noWayUp(s.asPhone(s.whatAPhoneAsks().ServeMux))
}

// phoneReads are the parts of a project that a phone asks for.
var phoneReads = []string{"messages", "course", "waited", "progress", "raci", "memory", "memory/search", "memory/open", "memory/related", "memory/ways", "memory/files", "memory/code", "memory/stores"}

func (s *Server) whatAPhoneAsks() *routes {
	mux := &routes{ServeMux: http.NewServeMux(), s: s}
	mux.HandleFunc("GET /api/v1/phone", func(w http.ResponseWriter, r *http.Request) {
		is, _ := s.Phones.Asking(r.Context())
		said := map[string]any{"name": is.Name, "version": Version}
		if at, err := url.Parse(s.PublicURL); err == nil && at.Host != "" && !ofThisMachine(at.Hostname()) {
			said["address"] = s.PublicURL // where the browser of the phone opens the page, for what the app does not have
		}
		writeJSON(w, http.StatusOK, said)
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
	mux.HandleFunc("GET /api/v1/steps/runs/{id}", s.stepRunOf) // the program of a step that waits in the Inbox
	// What agents did and do. What their programs wrote themselves stays on the page.
	mux.HandleFunc("GET /api/v1/history", s.pastAgents)
	mux.HandleFunc("GET /api/v1/history/{id}", s.pastAgent)
	mux.HandleFunc("GET /api/v1/teams", s.teamsHandler)
	// What the project of a team knows (memory.go) is asked by the name of the team only. Which repository
	// that is, Agenity looks up itself, and an address in the question names a place in that one.
	for _, part := range phoneReads {
		mux.HandleFunc("GET /api/v1/teams/{name}/"+part, s.teamByName)
	}
	mux.HandleFunc("GET /api/v1/teams/{name}/board", s.teamBoard)
	mux.HandleFunc("GET /api/v1/teams/{name}/tickets/{number}", s.teamTicket)
	mux.HandleFunc("GET /api/v1/teams/{name}/tickets/{number}/pictures/{proof}", s.proofPicture)
	mux.HandleFunc("GET /api/v1/sources", s.withSources(s.theirSources)) // the documents that the person has connected: to read
	mux.HandleFunc("GET /api/v1/events/stream", s.eventsStream)
	mux.HandleFunc("GET /api/v1/speech", s.speechWay)
	mux.HandleFunc("POST /api/v1/speech/listen", s.speechListen)
	mux.HandleFunc("POST /api/v1/speech/say", s.speechSay)
	mux.HandleFunc("POST /api/v1/speech/begin", s.speechBegins)
	mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "A phone cannot ask for this."})
	})
	return mux
}
