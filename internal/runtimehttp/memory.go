package runtimehttp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/agenity-org/agenity/internal/board"
	"github.com/agenity-org/agenity/internal/foryou"
	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/lessons"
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
//	/memory/ways?id=…        what it leads to over several steps: to= and through= are a kind, a sort of name or an id
//	/memory/files?q=…        the files that one reads, by name: kind=, from= and limit=
//	/memory/code?in=…        where the code lies: the folders of a folder, and how many files each has
//	/memory/stores           the other databases that the memory is connected to, and how it stands with them
//	/memory/read             POST: asks its Git server again now, and answers with what there is then
//	/memory/scans            POST: fetches what it takes to read scans, and answers with what there is then
//	/memory/lesson           POST {id, word}: the word of a person about a lesson or a draft, right or wrong
func (s *Server) teamMemory(w http.ResponseWriter, r *http.Request, team, part string) {
	if (r.Method == http.MethodPost) != (part == "read" || part == "scans" || part == "lesson") || r.Method != http.MethodGet && r.Method != http.MethodPost {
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
	var said *lessons.Outcome
	switch part {
	case "lesson":
		if said = s.judgesLesson(w, r, who.Project); said == nil {
			return
		}
	case "read":
		s.readsAgain(r.Context(), who.Project)
	case "scans":
		s.Memory.FetchScanFiles(r.Context(), who.Project)
	}
	switch part {
	case "", "read", "scans", "lesson":
		var is *memory.Library
		if is, err = s.Memory.Library(r.Context(), who); err == nil {
			var learned []lessons.Lesson
			if s.Lessons != nil {
				learned, err = s.Lessons.All(r.Context(), who.Project)
			}
			answer = struct {
				Repo string `json:"repo"`
				*memory.Library
				Lessons []lessons.Lesson `json:"lessons,omitempty"`
				Said    *lessons.Outcome `json:"said,omitempty"`
			}{who.Project, is, learned, said}
		}
	case "search":
		var found *memory.Answer
		if found, err = s.Memory.Search(r.Context(), who, memory.Question{Words: asked.Get("q"), Kinds: asked["kind"], About: asked["about"], Limit: limit}); err == nil && s.Lessons != nil {
			s.Lessons.Marks(r.Context(), who.Project, nil, found.Results, found.Near, found.Meant)
		}
		answer = found
	case "open":
		answer, err = s.opensSource(r.Context(), who, asked.Get("id"))
	case "related":
		answer, err = s.belongsTogether(r.Context(), who, asked.Get("id"), asked["how"], min(limit, 50))
	case "ways":
		steps, _ := strconv.Atoi(asked.Get("steps"))
		answer, err = s.leadsTo(r.Context(), who, memory.Far{From: asked.Get("id"), To: asked.Get("to"), Through: asked.Get("through"), Kinds: asked["how"], Steps: max(steps, 0), Limit: min(limit, 50)})
	case "files":
		from, _ := strconv.Atoi(asked.Get("from"))
		answer, err = s.Memory.Shelf(r.Context(), who, asked.Get("q"), asked.Get("kind"), from, limit)
	case "code":
		if answer, err = s.Memory.CodeMap(who, asked.Get("in")); errors.Is(err, memory.ErrNotRead) {
			answer, err = memory.CodeMap{Parts: []memory.CodePart{}, Files: []memory.Thing{}}, nil
		}
	case "stores":
		answer = map[string]any{"stores": s.Memory.HomesOf(who.Project)}
	default:
		http.NotFound(w, r)
		return
	}
	switch {
	case errors.Is(err, memory.ErrNoEnd):
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "Choose what is looked for: " + strings.TrimPrefix(err.Error(), "say what is looked for: ") + "."})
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

// judgesLesson does what a person has said about a lesson. nil says that the answer is written already.
func (s *Server) judgesLesson(w http.ResponseWriter, r *http.Request, project string) *lessons.Outcome {
	var a struct{ ID, Word string }
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&a)
	if s.Lessons == nil || a.ID == "" || a.Word != lessons.Right && a.Word != lessons.Wrong {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "Say which lesson it is, and right or wrong."})
		return nil
	}
	// It is not cut off when the page goes away: then the repository would say one thing and what is noted another.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), keepTime)
	defer cancel()
	said, err := s.Lessons.Report(ctx, project, lessons.By{By: ledger.By{Person: true}}, a.ID, a.Word, "")
	var no lessons.Refusal
	var refused board.Refusal
	switch {
	case errors.As(err, &no):
		writeJSON(w, http.StatusConflict, map[string]any{"error": "Somebody has decided about this meanwhile."})
	case errors.As(err, &refused):
		writeJSON(w, refused.Status, map[string]any{"error": refused.Words})
	case err != nil:
		fmt.Fprintf(os.Stderr, "http: the word of a person about a lesson: %v\n", err)
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": trouble.Says("This could not be written down.", err)})
	default:
		return &said
	}
	return nil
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

// closed says of a thing whether it is a message that whoever asks cannot open.
func (s *Server) closed(ctx context.Context, who memory.Reader) func(memory.Thing) bool {
	return func(t memory.Thing) bool {
		_, there := s.messageOf(ctx, who, t.ID)
		return t.Kind == memory.Message && !there
	}
}

// leadsTo is what the memory finds over several steps, without the ways over a message that whoever asks cannot open.
func (s *Server) leadsTo(ctx context.Context, who memory.Reader, q memory.Far) (*memory.Journey, error) {
	is, err := s.Memory.Ways(ctx, who, q)
	if err != nil {
		return nil, err
	}
	closed := s.closed(ctx, who)
	if closed(is.Thing) {
		return nil, memory.ErrNotHere
	}
	is.Ways = slices.DeleteFunc(is.Ways, func(w memory.Way) bool {
		return slices.ContainsFunc(w.Steps, func(l memory.Line) bool { return closed(l.From) || closed(l.To) })
	})
	return is, nil
}

// belongsTogether is what the memory knows of how something belongs to the rest. A message that whoever
// asks cannot open is left out: a line to it would lead nowhere.
func (s *Server) belongsTogether(ctx context.Context, who memory.Reader, id string, how []string, limit int) (*memory.Around, error) {
	closed := s.closed(ctx, who)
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
	if runtime.IsBuiltInGit(who.Project) && !strings.HasPrefix(id, memory.Document+":") {
		o.Link = "" // no person gets there
	}
	if s.Lessons != nil {
		s.Lessons.Marks(ctx, who.Project, o)
	}
	out := &source{Opened: o}
	if o.Shown != nil {
		if is, there := s.messageOf(ctx, who, o.Shown.Message); there {
			out.Chat = s.rt.NameNow(is.By)
		}
	}
	return out, nil
}

// reader is who asks in a team, for the memory. Whether they may is asked before, see inProject.
// What somebody asks is written down nowhere, so nobody else sees it. The error says why nobody can tell now
// which project that is.
func (s *Server) reader(r *http.Request, team string) (memory.Reader, error) {
	repo, _, err := s.repoOf(team)
	if repo == "" {
		return memory.Reader{}, err
	}
	return memory.Reader{Project: runtime.RepoAddress(repo), Person: s.sourcePerson(r.Context())}, nil // for what they have connected themselves
}

// memoryPart says whether a path below a team is one of teamMemory, and which.
func memoryPart(sub string) (part string, is bool) {
	if sub == "memory" {
		return "", true
	}
	return strings.CutPrefix(sub, "memory/")
}
