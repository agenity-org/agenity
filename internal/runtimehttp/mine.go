package runtimehttp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/connectors"
	"github.com/agenity-org/agenity/internal/foryou"
	"github.com/agenity-org/agenity/internal/keychain"
	"github.com/agenity-org/agenity/internal/memory"
	"github.com/agenity-org/agenity/internal/own"
	"github.com/agenity-org/agenity/internal/runtime"
	"github.com/agenity-org/agenity/internal/trouble"
)

// What Agenity knows about the person who asks, and what they have kept for themselves
// (docs/adr/0042). No request names a person: whose things these are comes from who asks.
func (s *Server) mineRoutes(mux router) {
	mux.HandleFunc("GET /api/v1/mine", s.mineAll)
	mux.HandleFunc("GET /api/v1/mine/search", s.mineSearch)
	mux.HandleFunc("GET /api/v1/mine/open", s.mineOpen)
	mux.HandleFunc("POST /api/v1/mine", s.mineAdd)
	mux.HandleFunc("PUT /api/v1/mine/off-the-record", s.mineOff)
	mux.HandleFunc("PATCH /api/v1/mine/{id}", s.mineChange)
	mux.HandleFunc("DELETE /api/v1/mine/{id}", s.mineForget)
}

// allOfMineRoutes take all of it along or destroy it at once. Only the page has them: whoever finds an open phone can do neither.
func (s *Server) allOfMineRoutes(mux router) {
	mux.HandleFunc("GET /api/v1/mine/along", s.mineAlong)
	mux.HandleFunc("DELETE /api/v1/mine", s.mineForgetAll)
}

// asks is the person who asks, "" for the first one (docs/adr/0029).
func (s *Server) asks(r *http.Request) string { return s.who(r.Context()) }

// aThing is one as the page has it: with the chat in which it was said or shown.
type aThing struct {
	own.Thing
	Chat string `json:"chat,omitempty"`
}

func (s *Server) asThing(ctx context.Context, t own.Thing) aThing {
	is := aThing{Thing: t}
	if t.Message != "" && t.By != "" {
		if name := s.rt.NameNow(t.By); name != "" {
			if _, there := s.chatPartner(ctx, name); there {
				is.Chat = name
			}
		}
	}
	return is
}

// noMine answers for what went wrong, and says whether something did.
func (s *Server) noMine(w http.ResponseWriter, err error) bool {
	var closed *own.Closed
	var notKept keychain.NotKept
	switch {
	case err == nil:
		return false
	case errors.Is(err, own.ErrNotThere), errors.Is(err, memory.ErrNotHere):
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "There is nothing at this place that you can read."})
	case errors.Is(err, own.ErrSecret):
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"error": "This looks like a password, a key or the number of a card. Agenity never notes or keeps one. Passwords and keys belong in the settings of an agent, under “Keys of this installation”.", "secret": true})
	case errors.As(err, &notKept):
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "This was not kept, because its key has no place now. " + sentence(notKept)})
	case errors.As(err, &closed):
		fmt.Fprintf(os.Stderr, "[own] %v\n", err)
		lies := ""
		if in := safeOf(closed.Place); in != "" {
			lies = " lies in " + in + " and"
		}
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "What you have here is all still there, but its key" + lies + " cannot be opened now. " + trouble.Later, "closed": closed.Place})
	default:
		fmt.Fprintf(os.Stderr, "[own] %v\n", err)
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": trouble.Says("This did not work.", err)})
	}
	return true
}

// safeOf is what people call the store of a connector in which a key lies, "" for a place of Agenity itself.
func safeOf(place own.Place) string {
	it, is := connectors.Here.Get(string(place))
	return either(is, it.Name, "")
}

func (s *Server) hasMine(w http.ResponseWriter) bool {
	if s.rt != nil && s.rt.Own() != nil {
		return true
	}
	writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "Nothing is kept here."})
	return false
}

func (s *Server) mineAll(w http.ResponseWriter, r *http.Request) {
	if !s.hasMine(w) {
		return
	}
	who := s.asks(r)
	all, err := s.rt.Own().All(who)
	if s.noMine(w, err) {
		return
	}
	place, err := s.rt.Own().State(who)
	if s.noMine(w, err) {
		return
	}
	off, err := s.rt.Own().Off(who, time.Now())
	if s.noMine(w, err) {
		return
	}
	things := make([]aThing, len(all))
	for i, t := range all {
		things[i] = s.asThing(r.Context(), t)
	}
	answer := map[string]any{"things": things, "place": place, "safe": safeOf(place), "off": off, "shared": s.rt.SharedBy(who), "several": len(s.everybody()) > 1}
	if lost := s.rt.Own().Lost(who); !lost.IsZero() {
		answer["lost"] = lost
	}
	writeJSON(w, http.StatusOK, answer)
}

func (s *Server) mineSearch(w http.ResponseWriter, r *http.Request) {
	if !s.hasMine(w) {
		return
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	found, err := s.rt.Own().Search(r.Context(), own.Who{Person: s.asks(r)}, memory.Question{Words: r.URL.Query().Get("q"), Limit: min(max(limit, 0), 50)})
	if !s.noMine(w, err) {
		writeJSON(w, http.StatusOK, found)
	}
}

func (s *Server) mineOpen(w http.ResponseWriter, r *http.Request) {
	if !s.hasMine(w) {
		return
	}
	is, t, err := s.rt.Own().Read(r.Context(), own.Who{Person: s.asks(r)}, r.URL.Query().Get("id"))
	if s.noMine(w, err) {
		return
	}
	writeJSON(w, http.StatusOK, struct {
		*memory.Opened
		Mine aThing `json:"mine"`
	}{is, s.asThing(r.Context(), t)})
}

// mineAlong gives all of it as one file that opens without Agenity.
func (s *Server) mineAlong(w http.ResponseWriter, r *http.Request) {
	if !s.hasMine(w) {
		return
	}
	var b bytes.Buffer // whole or not at all
	if s.noMine(w, s.rt.Own().Along(s.asks(r), &b)) {
		return
	}
	h := w.Header()
	h.Set("Content-Type", "application/zip")
	h.Set("Content-Disposition", `attachment; filename="agenity-mine-`+time.Now().UTC().Format("2006-01-02")+`.zip"`)
	h.Set("Cache-Control", "no-store")
	h.Set("X-Content-Type-Options", "nosniff")
	_, _ = b.WriteTo(w)
}

// holdsIn is the project of a team, for what holds only there. "" is everywhere.
func (s *Server) holdsIn(w http.ResponseWriter, r *http.Request, team string) (project string, ok bool) {
	if team == "" {
		return "", true
	}
	who, err := s.reader(r, team)
	if err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": plain(err)})
		return "", false
	}
	if project = who.Project; project == "" {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"error": "This project has no repository at a Git server, so nothing can hold only there. Say it for all your projects, or give the project a repository first."})
		return "", false
	}
	return project, true
}

func (s *Server) mineAdd(w http.ResponseWriter, r *http.Request) {
	if !s.hasMine(w) {
		return
	}
	var a struct{ Text, Team string }
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&a); err != nil || strings.TrimSpace(a.Text) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "Write what Agenity should know, in a sentence."})
		return
	}
	project, ok := s.holdsIn(w, r, a.Team)
	if !ok {
		return
	}
	if project == "" {
		a.Team = ""
	}
	t, err := s.rt.Own().Note(s.asks(r), own.Thing{Text: a.Text, Project: project, Team: a.Team, At: time.Now().UTC()})
	if !s.noMine(w, err) {
		writeJSON(w, http.StatusCreated, s.asThing(r.Context(), t))
	}
}

func (s *Server) mineChange(w http.ResponseWriter, r *http.Request) {
	if !s.hasMine(w) {
		return
	}
	var a struct{ Text, Team *string }
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&a); err != nil || a.Text != nil && strings.TrimSpace(*a.Text) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "Write what Agenity should know, in a sentence. To take it away, forget it."})
		return
	}
	var project *string
	if a.Team != nil {
		is, ok := s.holdsIn(w, r, *a.Team)
		if !ok {
			return
		}
		project = &is
	}
	t, err := s.rt.Own().Change(s.asks(r), r.PathValue("id"), a.Text, project, a.Team)
	if !s.noMine(w, err) {
		writeJSON(w, http.StatusOK, s.asThing(r.Context(), t))
	}
}

func (s *Server) mineForget(w http.ResponseWriter, r *http.Request) {
	if !s.hasMine(w) {
		return
	}
	receipt, err := s.rt.Own().Forget(s.asks(r), r.PathValue("id"))
	if s.noMine(w, err) || s.noMine(w, s.dropsShown(r.Context(), receipt)) {
		return
	}
	s.newsOfMine()
	writeJSON(w, http.StatusOK, receipt)
}

// mineForgetAll takes a word, so that no slip of a program does it.
func (s *Server) mineForgetAll(w http.ResponseWriter, r *http.Request) {
	if !s.hasMine(w) {
		return
	}
	if r.URL.Query().Get("sure") != "all" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "Nothing was forgotten. Say sure=all to forget everything."})
		return
	}
	receipt, err := s.rt.Own().ForgetAll(s.asks(r))
	if s.noMine(w, err) || s.noMine(w, s.dropsShown(r.Context(), receipt)) {
		return
	}
	s.newsOfMine()
	writeJSON(w, http.StatusOK, receipt)
}

// dropsShown takes the copies away from which something was kept: they lie in the clear until their time is over.
func (s *Server) dropsShown(ctx context.Context, of *own.Receipt) (err error) {
	for _, t := range of.Of {
		if t.Kind == own.Kept {
			err = errors.Join(err, s.rt.ForYou().Drops(t.ID))
			if l := s.rt.Artifacts(); l != nil { // and the empty place that it left in the library
				err = errors.Join(err, l.Forgets(ctx, t.ID))
			}
		}
	}
	return err
}

// mineOff ends that agents note what the person says, or lets them again.
func (s *Server) mineOff(w http.ResponseWriter, r *http.Request) {
	if !s.hasMine(w) {
		return
	}
	var a struct{ Off *bool }
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&a); err != nil || a.Off == nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "Say off: true or false."})
		return
	}
	if !s.noMine(w, s.rt.Own().OffRecord(s.asks(r), *a.Off)) {
		s.newsOfMine()
		writeJSON(w, http.StatusOK, map[string]any{"off": *a.Off})
	}
}

// saidTo are the messages of persons to an agent, each in their own words alone, the newest first. What
// Agenity made of them when it passed them on does not count. Each person is asked for as themselves, so
// that nobody's words are taken for those of somebody else.
func (s *Server) saidTo(agent string) []runtime.SaidByPerson {
	if s.ChannelStore == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	all := []runtime.SaidByPerson{}
	for _, person := range s.everybody() {
		ctx := s.inNameOf(ctx, person)
		is, known := s.chatPartner(ctx, agent)
		if !known { // they are not in its project
			continue
		}
		rows := s.collectTranscriptRows(ctx, s.channelOf(ctx, is.Team), is.Team, s.readSent(ctx))
		asked := ""
		for _, m := range chatWith(rows, agent, is.Team != "" && s.resolveTeamLead(is.Team) == agent) {
			if !m.ByPerson {
				asked = m.Body
			}
			if !m.ByPerson || m.By != "" || m.Kind == theirs {
				continue
			}
			if at := strings.LastIndex(m.Body, passedOn); m.passed && at >= 0 {
				m.Body = m.Body[:at]
			}
			all = append(all, runtime.SaidByPerson{ID: m.ID, Person: person, Text: m.Body, Asked: asked, At: m.At})
		}
	}
	slices.SortStableFunc(all, func(a, b runtime.SaidByPerson) int { return b.At.Compare(a.At) })
	return all
}

// everybody are the IDs of all who are here, "" for the first person.
func (s *Server) everybody() []string {
	all := []string{""}
	if s.People == nil {
		return all
	}
	for _, one := range s.People.List() {
		if one.ID != s.People.First() && s.People.IsHere(one.ID) {
			all = append(all, one.ID)
		}
	}
	return all
}

// noted adds to the messages of whoever asks which of their sentences were noted.
func (s *Server) noted(ctx context.Context, all []chatRow) []chatRow {
	if s.rt == nil || s.rt.Own() == nil {
		return all
	}
	things, err := s.rt.Own().All(s.who(ctx))
	if err != nil {
		return all // the page Library says it
	}
	not, err := s.rt.Own().Refused(s.who(ctx))
	if err != nil {
		return all
	}
	of := map[string][]own.Thing{}
	for _, t := range things {
		if t.Kind == own.Said && t.Message != "" {
			of[t.Message] = append(of[t.Message], t)
		}
	}
	for i := range all {
		if all[i].ByPerson {
			all[i].Noted, all[i].NotNoted = of[all[i].ID], not[all[i].ID]
		}
	}
	return all
}

// offTheRecord says whether whoever asks speaks off the record now: the conversation says it where they write.
func (s *Server) offTheRecord(ctx context.Context) bool {
	if s.rt == nil || s.rt.Own() == nil {
		return false
	}
	off, _ := s.rt.Own().Off(s.who(ctx), time.Now()) // the page Library says what is wrong
	return off
}

func (s *Server) newsOfMine() {
	if s.transcripts != nil {
		s.transcripts.notify(allTeams)
	}
}

// keepsForMe puts something to look at into what is the person's own.
func (s *Server) keepsForMe(r *http.Request, is foryou.Item) error {
	names := foryou.Names(is.Files)
	files := make([][]byte, len(is.Files))
	t := own.Thing{ID: is.ID, Text: is.Text, Team: is.Team, Ticket: is.Ticket, Message: is.ID, By: is.By, From: is.From, At: is.At, Files: make([]own.File, len(is.Files))}
	if is.Repo != "" {
		t.Project = runtime.RepoAddress(is.Repo)
	}
	for n := range is.Files {
		f, err := s.rt.ForYou().Shown(is, n)
		if err != nil {
			return err
		}
		files[n], err = io.ReadAll(f)
		if err = errors.Join(err, f.Close()); err != nil {
			return err
		}
		t.Files[n].Name = names[n]
	}
	return s.rt.Own().Keep(s.asks(r), t, files)
}

// keptOnes are what somebody has kept for themselves, as Home lists them.
func (s *Server) keptOnes(person string) ([]own.Thing, error) {
	if s.rt == nil || s.rt.Own() == nil {
		return []own.Thing{}, nil
	}
	all, err := s.rt.Own().All(person)
	kept := []own.Thing{}
	for _, t := range all {
		if t.Kind == own.Kept && t.Only != own.Nobody { // a draft has its own page
			kept = append(kept, t)
		}
	}
	return kept, err
}
