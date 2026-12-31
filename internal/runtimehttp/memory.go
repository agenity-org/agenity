package runtimehttp

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/agenity-org/agenity/internal/foryou"
	"github.com/agenity-org/agenity/internal/memory"
	"github.com/agenity-org/agenity/internal/runtime"
	"github.com/agenity-org/agenity/internal/trouble"
)

// teamMemory answers GET /api/v1/teams/{name}/memory and what lies below it: what the project of a
// team knows (docs/adr/0036), for the page Library.
//
//	/memory                  what there is, from where, how new
//	/memory/search?q=…       passages with their address; kind= and about= as often as needed
//	/memory/open?id=…        a source, or the lines around a place in it
//	/memory/related?id=…     what it rests on and what speaks of it
//	/memory/read             POST: asks its Git server again now, and answers with what there is then
func (s *Server) teamMemory(w http.ResponseWriter, r *http.Request, team, part string) {
	if (r.Method == http.MethodPost) != (part == "read") || r.Method != http.MethodGet && r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
		return
	}
	starts := runtime.BuiltInGitStarts(s.rt.BuiltInGit()) // asked first, so that it does not come to stand in between
	who, unknown := s.reader(r, team)
	switch {
	case unknown == nil || s.Memory == nil:
	case starts && (part == "" || part == "read"):
		writeJSON(w, http.StatusOK, map[string]any{"repo": "", "starts": true, "sources": []any{}, "newest": []any{}})
		return
	case starts && part == "search":
		writeJSON(w, http.StatusOK, memory.Answer{Results: []memory.Hit{}, Silent: memory.Starting()})
		return
	default:
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": plain(unknown)})
		return
	}
	if s.Memory == nil || who.Project == "" {
		if part == "" {
			writeJSON(w, http.StatusOK, map[string]any{"repo": "", "sources": []any{}, "newest": []any{}})
			return
		}
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "This project has no repository at a Git server, so there is nothing to look in."})
		return
	}
	asked := r.URL.Query()
	limit, _ := strconv.Atoi(asked.Get("limit"))
	limit = max(limit, 0)
	var answer any
	var err error
	if part == "read" {
		s.readsAgain(r.Context(), who.Project)
	}
	switch part {
	case "", "read":
		var is *memory.Library
		if is, err = s.Memory.Library(r.Context(), who); err == nil {
			answer = struct {
				Repo string `json:"repo"`
				*memory.Library
			}{who.Project, is}
		}
	case "search":
		answer, err = s.Memory.Search(r.Context(), who, memory.Question{Words: asked.Get("q"), Kinds: asked["kind"], About: asked["about"], Limit: limit})
	case "open":
		answer, err = s.opensSource(r.Context(), who, asked.Get("id"))
	case "related":
		answer, err = s.belongsTogether(r.Context(), who, asked.Get("id"), asked["how"], min(limit, 50))
	default:
		http.NotFound(w, r)
		return
	}
	switch {
	case errors.Is(err, memory.ErrNotHere):
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "There is nothing at this place that you can read."})
	case err != nil:
		if r.Context().Err() == nil {
			fmt.Fprintf(os.Stderr, "http: the memory of %s: %v\n", who.Project, err)
		}
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": trouble.Says("The library cannot be read now.", err)})
	default:
		writeJSON(w, http.StatusOK, answer)
	}
}

// readsAgain asks the Git server of a project once more, because somebody wants to know it now. What went
// wrong stands in what the memory knows of it.
func (s *Server) readsAgain(ctx context.Context, project string) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	var both sync.WaitGroup
	both.Go(func() {
		if err := s.Memory.Read(ctx, project); err != nil {
			fmt.Fprintf(os.Stderr, "http: %s could not be read: %v\n", project, err)
		}
	})
	if s.Scribe != nil {
		both.Go(func() { _ = s.Scribe.Read(ctx, project) }) // it says so itself
	}
	both.Wait()
}

// source is one as the page shows it: with the chat in which its message stands.
type source struct {
	*memory.Opened
	Chat string `json:"chat,omitempty"` // the agent with whom the person has it, as it is called now
}

// messageOf is the message at an address, in which an agent has shown something that was kept for this
// project. The memory itself knows no messages. This one is of the person to whom it was shown
// (docs/adr/0029): what they kept is there for everybody, and the message only for them, on their page
// and their phone. No agent opens one.
func (s *Server) messageOf(ctx context.Context, who memory.Reader, address string) (is foryou.Item, there bool) {
	a, err := memory.ParseAddress(address)
	if err != nil || a.Kind != memory.Message {
		return is, false
	}
	is, there = s.oneFor(ctx, a.Name)
	return is, there && is.Kind == foryou.Look && is.How == foryou.Kept && runtime.RepoAddress(is.Repo) == who.Project
}

// belongsTogether is what the memory knows of how something belongs to the rest. A message that whoever
// asks cannot open is left out: a line to it would lead nowhere.
func (s *Server) belongsTogether(ctx context.Context, who memory.Reader, id string, how []string, limit int) (*memory.Around, error) {
	closed := func(t memory.Thing) bool {
		_, there := s.messageOf(ctx, who, t.ID)
		return t.Kind == memory.Message && !there
	}
	is, err := s.Memory.Related(ctx, who, id, how, limit)
	if err != nil {
		return nil, err
	}
	if closed(is.Thing) {
		return nil, memory.ErrNotHere
	}
	is.Up = slices.DeleteFunc(is.Up, func(l memory.Line) bool { return closed(l.To) })
	return is, nil
}

// opensSource opens a source of the project, or the message with which it came.
func (s *Server) opensSource(ctx context.Context, who memory.Reader, id string) (*source, error) {
	if is, there := s.messageOf(ctx, who, id); there {
		return &source{&memory.Opened{Thing: memory.Thing{ID: id, Title: is.From, Kind: memory.Message, When: &is.At, There: true}, Text: is.Text, State: memory.Current}, s.rt.NameNow(is.By)}, nil
	}
	o, err := s.Memory.Open(ctx, who, id)
	if err != nil {
		return nil, err
	}
	if runtime.IsBuiltInGit(who.Project) {
		o.Link = "" // no person gets there
	}
	out := &source{Opened: o}
	if o.Shown != nil {
		if is, there := s.messageOf(ctx, who, o.Shown.Message); there {
			out.Chat = s.rt.NameNow(is.By)
		}
	}
	return out, nil
}

// reader is who asks in a team, for the memory. All who are signed in see the same projects (docs/adr/0029).
// What somebody asks is written down nowhere, so nobody else sees it. The error says why nobody can tell now
// which project that is.
func (s *Server) reader(_ *http.Request, team string) (memory.Reader, error) {
	repo, _, err := s.repoOf(team)
	if repo == "" {
		return memory.Reader{}, err
	}
	return memory.Reader{Project: runtime.RepoAddress(repo)}, nil
}

// memoryPart says whether a path below a team is one of teamMemory, and which.
func memoryPart(sub string) (part string, is bool) {
	if sub == "memory" {
		return "", true
	}
	return strings.CutPrefix(sub, "memory/")
}
