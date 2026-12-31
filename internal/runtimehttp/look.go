package runtimehttp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/board"
	"github.com/agenity-org/agenity/internal/credential"
	"github.com/agenity-org/agenity/internal/foryou"
	"github.com/agenity-org/agenity/internal/memory"
	"github.com/agenity-org/agenity/internal/own"
	"github.com/agenity-org/agenity/internal/trouble"
)

// What agents show the person (docs/adr/0031): they look at it, and keep it for the project, for
// themselves, or not at all. For the project it goes into the repository, with who made it and from
// which ticket. The agent hears nothing of it: that would be one more turn, and nothing follows from it.

// keptIn is the folder of the repository.
const keptIn = memory.KeptIn

func (s *Server) lookRoutes(mux router) {
	mux.HandleFunc("GET /api/v1/for-you/{id}/files/{n}", s.shownFile)
	mux.HandleFunc("POST /api/v1/for-you/{id}/keep", s.keepsIt)
	mux.HandleFunc("GET /api/v1/kept", s.keptForMe)
	mux.HandleFunc("GET /api/v1/kept/{id}/files/{n}", s.keptFile)
	mux.HandleFunc("DELETE /api/v1/kept/{id}", s.mineForget)
}

func (s *Server) shownFile(w http.ResponseWriter, r *http.Request) {
	is, known := s.oneFor(r.Context(), r.PathValue("id"))
	n, err := strconv.Atoi(r.PathValue("n"))
	if !known || err != nil || n < 0 || n >= len(is.Files) {
		noFile(w)
		return
	}
	f, err := s.rt.ForYou().Shown(is, n)
	givesFile(w, f, is.Files[n].Name, err)
}

func (s *Server) keptFile(w http.ResponseWriter, r *http.Request) {
	n, err := strconv.Atoi(r.PathValue("n"))
	if err != nil {
		noFile(w)
		return
	}
	if !s.hasMine(w) {
		return
	}
	name, content, err := s.rt.Own().File(s.asks(r), r.PathValue("id"), n)
	if errors.Is(err, own.ErrNotThere) {
		noFile(w)
		return
	}
	if !s.noMine(w, err) {
		sendsFile(w, bytes.NewReader(content), name, int64(len(content)))
	}
}

func noFile(w http.ResponseWriter) {
	writeJSON(w, http.StatusNotFound, map[string]any{"error": "This file is not there any more."})
}

// givesFile sends what an agent wrote. As in files: a browser may only save it, and runs nothing of it.
func givesFile(w http.ResponseWriter, f *os.File, name string, err error) {
	if errors.Is(err, fs.ErrNotExist) {
		noFile(w)
		return
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "[for-you] a file that was shown: %v\n", err)
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": trouble.Says("This file cannot be read now.", err)})
		return
	}
	defer f.Close()
	size := int64(-1)
	if is, err := f.Stat(); err == nil {
		size = is.Size()
	}
	sendsFile(w, f, name, size)
}

func sendsFile(w http.ResponseWriter, f io.Reader, name string, size int64) {
	h := w.Header()
	h.Set("Cache-Control", "no-store")
	h.Set("Content-Type", "application/octet-stream")
	h.Set("Content-Disposition", "attachment")
	if d := mime.FormatMediaType("attachment", map[string]string{"filename": filepath.Base(name)}); d != "" {
		h.Set("Content-Disposition", d)
	}
	h.Set("Content-Security-Policy", "sandbox; default-src 'none'")
	h.Set("X-Content-Type-Options", "nosniff")
	if size >= 0 {
		h.Set("Content-Length", strconv.FormatInt(size, 10))
	}
	_, _ = io.Copy(w, f)
}

// keepsIt does what the person has said about something to look at. It is done first and noted then, so
// that nothing counts as kept that is not, and twice the same leaves one.
func (s *Server) keepsIt(w http.ResponseWriter, r *http.Request) {
	if !s.keepsChats(w) {
		return
	}
	var a struct{ For string }
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&a)
	how, known := map[string]foryou.How{"project": foryou.Kept, "me": foryou.KeptForMe, "nobody": foryou.NotKept}[a.For]
	if !known {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "For whom is it? Say project, me or nobody."})
		return
	}
	s.keeping.Lock()
	defer s.keeping.Unlock()
	list := s.rt.ForYou()
	is, there := s.oneFor(r.Context(), r.PathValue("id"))
	switch {
	case !there || is.Kind != foryou.Look:
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "This is not there any more."})
		return
	case !is.Open() && is.How != how: // on another device
		writeJSON(w, http.StatusConflict, map[string]any{"error": over(is), "item": s.asItIsNow(is)})
		return
	case !is.Open():
		writeJSON(w, http.StatusOK, map[string]any{"item": s.asItIsNow(is)})
		return
	}
	where, link := "", ""
	var err error
	if how != foryou.NotKept {
		in, err := s.secretIn(is)
		if err != nil {
			fmt.Fprintf(os.Stderr, "[for-you] whether a password is in something to look at could not be read: %v\n", err)
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": trouble.Says("It could not be kept.", err)})
			return
		}
		if in != "" {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"error": "This was not kept: something in " + in + " looks like a password, a key or the number of a card. Ask " + is.From + " to take it out and to show it again.", "secret": true})
			return
		}
	}
	switch how {
	case foryou.Kept:
		if where, link, err = s.keepsForProject(r.Context(), is); err == nil && s.Memory != nil {
			s.Memory.Soon()
		}
	case foryou.KeptForMe:
		if !s.hasMine(w) {
			return
		}
		err = s.keepsForMe(r, is)
	}
	if err != nil {
		var refused board.Refusal
		if errors.As(err, &refused) {
			writeJSON(w, refused.Status, map[string]any{"error": refused.Words})
			return
		}
		if closed := new(own.Closed); errors.As(err, &closed) {
			s.noMine(w, err)
			return
		}
		fmt.Fprintf(os.Stderr, "[for-you] something to look at could not be kept: %v\n", err)
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": trouble.NotKept(err)})
		return
	}
	list.End(is.ID, how, "", time.Now())
	list.Lies(is.ID, where, link)
	if s.transcripts != nil {
		s.transcripts.notify(allTeams)
	}
	is, _ = list.One(is.ID)
	writeJSON(w, http.StatusOK, map[string]any{"item": s.asItIsNow(is)})
}

// keepTime is how long the Git server has for all files of one message.
const keepTime = 2 * time.Minute

// keepsForProject puts it into the repository: a single file under its name, several into a folder of
// their own, and words alone as a text.
func (s *Server) keepsForProject(ctx context.Context, is foryou.Item) (where, link string, err error) {
	if is.Repo == "" { // it had none when it was shown, or nobody could tell it then
		now, _ := s.rt.Standing(s.rt.NameNow(is.By))
		if is.Repo, err = s.rt.WhichRepo(now); err != nil {
			return "", "", board.Refusal{Status: http.StatusServiceUnavailable, Words: plain(err)}
		}
	}
	if is.Repo == "" {
		return "", "", board.Refusal{Status: http.StatusUnprocessableEntity, Words: "This project has no repository at a Git server yet, so there is no place to keep it for the project. Keep it for yourself."}
	}
	// It is not cut off when the page goes away: then the half of it would lie there.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), keepTime)
	defer cancel()
	b, err := board.Open(s.rt.StateDir(), is.Repo)
	if err != nil {
		return "", "", err
	}
	put := func(path string, content []byte) error {
		message := "docs: keep " + strings.TrimPrefix(path, keptIn) + "\n\n" + is.From + " has shown this, and the person has kept it for the project: “" + short(strings.Join(strings.Fields(is.Text), " "), 500) + "”\n\nMade-by: " + is.From
		if is.Ticket > 0 {
			message += fmt.Sprintf("\nTicket: #%d", is.Ticket)
		}
		message += "\n" + memory.ShownIn + is.ID
		at, to, err := b.Keep(ctx, path, content, message+"\n")
		if err == nil && where == "" {
			where, link = at, to
		}
		return err
	}
	if len(is.Files) == 0 {
		from := is.From
		if is.Ticket > 0 {
			from += fmt.Sprintf(", ticket #%d", is.Ticket)
		}
		text := strings.TrimSpace(is.Text) + "\n\n*" + from + ", " + is.At.Format("2 January 2006") + "*\n"
		err = put(keptIn+foryou.Called(is.Text)+".md", []byte(text))
		return where, link, err
	}
	in := keptIn
	if len(is.Files) > 1 {
		in += foryou.Called(is.Text) + "/"
	}
	for n, name := range foryou.Names(is.Files) {
		f, err := s.rt.ForYou().Shown(is, n)
		if err != nil {
			return "", "", err
		}
		content, err := io.ReadAll(f)
		f.Close()
		if err == nil {
			err = put(in+name, content)
		}
		if err != nil {
			return "", "", err
		}
	}
	return where, link, nil
}

// secretIn is where in it a password or a key stands, "" when there is none. What is kept is read again by agents, and a
// repository forgets nothing.
func (s *Server) secretIn(is foryou.Item) (string, error) {
	if credential.Written(is.Text) {
		return "the message", nil
	}
	for n, name := range foryou.Names(is.Files) {
		f, err := s.rt.ForYou().Shown(is, n)
		if err != nil {
			return "", err
		}
		content, err := io.ReadAll(f)
		if err = errors.Join(err, f.Close()); err != nil {
			return "", err
		}
		if memory.HasSecret(name, content) {
			return name, nil
		}
	}
	return "", nil
}

// keptForMe lists what the person has kept for themselves.
func (s *Server) keptForMe(w http.ResponseWriter, r *http.Request) {
	if !s.hasMine(w) {
		return
	}
	if kept, err := s.keptOnes(s.asks(r)); !s.noMine(w, err) {
		writeJSON(w, http.StatusOK, map[string]any{"kept": kept})
	}
}
