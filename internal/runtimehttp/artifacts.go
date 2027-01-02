package runtimehttp

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/artifacts"
	"github.com/agenity-org/agenity/internal/board"
	"github.com/agenity-org/agenity/internal/credential"
	"github.com/agenity-org/agenity/internal/foryou"
	"github.com/agenity-org/agenity/internal/memory"
	"github.com/agenity-org/agenity/internal/own"
	"github.com/agenity-org/agenity/internal/pdf"
	"github.com/agenity-org/agenity/internal/persistence"
	"github.com/agenity-org/agenity/internal/register"
	"github.com/agenity-org/agenity/internal/rights"
	"github.com/agenity-org/agenity/internal/runtime"
	"github.com/agenity-org/agenity/internal/trouble"
)

// The library of what agents make (docs/adr/0068). What a person has for themselves comes out of their own place, whatever a
// request says: whose it is comes from who asks. Everything here was made by agents, and no answer lets a browser run it.
func (s *Server) artifactRoutes(mux router) {
	if s.rt != nil {
		s.rt.OnArtifacts(s.newsOfArtifacts)
	}
	mux.HandleFunc("GET /api/v1/artifacts", s.listsArtifacts)
	mux.HandleFunc("GET /api/v1/artifacts/{id}", s.oneArtifact)
	mux.HandleFunc("GET /api/v1/artifacts/{id}/versions/{n}/files/{k}", s.artifactFile)
	mux.HandleFunc("GET /api/v1/artifacts/{id}/versions/{n}/picture", s.artifactPicture)
	mux.HandleFunc("POST /api/v1/artifacts/{id}/keep", s.artifactStays)
	mux.HandleFunc("POST /api/v1/artifacts/{id}/current", s.artifactShows)
	mux.HandleFunc("POST /api/v1/artifacts/{id}/raise", s.artifactRises)
	mux.HandleFunc("DELETE /api/v1/artifacts/{id}", s.artifactGoes)
}

func (s *Server) newsOfArtifacts() {
	if s.library != nil {
		s.library.notify(allTeams)
	}
}

// ─── who sees what ───────────────────────────────────────────────

// reaches narrows a question to what this person may see. It and seesArtifact are the only places that decide it.
func (s *Server) reaches(ctx context.Context, q artifacts.Query) (artifacts.Query, error) {
	who := s.who(ctx)
	q.For = &who
	if q.Level == string(artifacts.Organization) || q.Wants != "" && s.isFirst(ctx) {
		return q, nil
	}
	q.Own = &who
	of := q.Teams
	if len(of) == 0 {
		var err error
		if of, err = s.rt.Artifacts().Teams(ctx); err != nil {
			return q, err
		}
	}
	q.Teams, q.None = nil, true
	for _, team := range of {
		if slices.Contains(persistence.NoProject, team) || s.sees(ctx, team) {
			q.Teams = append(q.Teams, team)
		}
	}
	return q, nil
}

// seesArtifact says it for one. What waits for the word of a person is only theirs until they have said it, and what
// somebody wants to give to everybody is seen by whoever says yes to that.
func (s *Server) seesArtifact(ctx context.Context, a artifacts.Artifact) bool {
	switch mine := a.Person == s.who(ctx); {
	case a.Waits() && !mine:
		return false
	case a.Level == artifacts.Organization, a.Wants != nil && s.isFirst(ctx):
		return true
	case a.InNoProject():
		return mine
	}
	return s.sees(ctx, a.Team)
}

// removes is what it needs to take it away. Whoever had it made does that themselves, and what waits for their word is not with
// the project yet.
func (s *Server) removes(ctx context.Context, a artifacts.Artifact) rights.Can {
	switch mine := a.Person == s.who(ctx); {
	case mine && a.Waits():
		return rights.SeeProject
	case mine:
		return rights.OrderWork
	}
	return rights.ChangeProject
}

func (s *Server) mayWith(ctx context.Context, a artifacts.Artifact, needs rights.Can) bool {
	return a.Level == artifacts.Mine || a.InNoProject() || a.Level == artifacts.Organization && s.isFirst(ctx) || s.right(ctx, a.Team).Has(needs)
}

// ofArtifact is about the project of an artifact. The route itself says that there is none, and that is the answer too for one that
// whoever asks may not see. What is a person's own, or in no project, only they can see.
func ofArtifact(needs func(*aCall, artifacts.Artifact) rights.Can) func(*aCall) []aim {
	return func(c *aCall) []aim {
		ctx := c.Context()
		f, err := c.s.artifact(ctx, c.PathValue("id"))
		if err != nil {
			return []aim{ownRows(rights.SeeProject)}
		}
		can := needs(c, f.is)
		switch {
		case can == rights.ChangeInstallation, can != rights.SeeProject && f.is.Level == artifacts.Organization && c.s.isFirst(ctx):
			return []aim{inAll(rights.ChangeInstallation, "Only the owner says yes to this.")}
		case can == rights.SeeProject, f.is.Level == artifacts.Mine, f.is.InNoProject():
			return []aim{ownRows(rights.SeeProject)}
		}
		return []aim{{what: inOne, name: f.is.Team, said: f.is.ID, needs: can}}
	}
}

func seeing(*aCall, artifacts.Artifact) rights.Can   { return rights.SeeProject }
func ordering(*aCall, artifacts.Artifact) rights.Can { return rights.OrderWork }

func keeping(c *aCall, a artifacts.Artifact) rights.Can {
	var asks struct{ For string }
	switch c.body(&asks); stayings[asks.For] {
	case foryou.KeptForMe:
		return rights.SeeProject
	case foryou.NotKept:
		return c.s.removes(c.Context(), a)
	}
	return rights.OrderWork
}

func raising(c *aCall, a artifacts.Artifact) rights.Can {
	var asks struct{ Yes *bool }
	if c.body(&asks); asks.Yes != nil {
		return rights.ChangeInstallation
	}
	return rights.OrderWork
}

// ofArtifacts is about the project that a list is asked for, and else each gets what they may see.
func ofArtifacts(c *aCall) []aim {
	if level := artifacts.Level(c.URL.Query().Get("level")); level == artifacts.Mine || level == artifacts.Organization {
		return []aim{ownRows(rights.SeeProject)}
	}
	return asked("team", ofProject, rights.SeeProject)(c)
}

// isFirst says whether whoever asks may give something to everybody.
func (s *Server) isFirst(ctx context.Context) bool { return s.People == nil || askedBy(ctx).first }

// anArtifact is one as the page has it.
type anArtifact struct {
	artifacts.Artifact
	ProgramName string   `json:"program_name"`
	Agent       string   `json:"agent,omitempty"` // the name that its maker has now, "" when it is gone
	Wants       *wantsUp `json:"wants,omitempty"`
}

type wantsUp struct {
	To      artifacts.Level `json:"to"`
	By      string          `json:"by,omitempty"` // "" for the first person, or whoever reads it
	At      time.Time       `json:"at"`
	Version int             `json:"version,omitempty"` // see artifacts.Wants
}

// foreign says whether something was given to everybody out of a project that whoever asks does not see. They have the thing
// then, and read nothing of the project.
func (s *Server) foreign(ctx context.Context, a artifacts.Artifact) bool {
	return a.Level == artifacts.Organization && !a.InNoProject() && !s.sees(ctx, a.Team)
}

func (s *Server) asArtifact(ctx context.Context, a artifacts.Artifact) anArtifact {
	if s.foreign(ctx, a) {
		a.Team, a.Repo, a.Person, a.Ticket, a.By, a.From, a.Where, a.Link = "", "", "", 0, "", "", "", ""
		if a.Versions, a.Last = 1, a.Version; !s.isFirst(ctx) {
			a.Wants = nil
		}
	}
	is := anArtifact{Artifact: a, ProgramName: a.Program}
	if p, known := register.Current().Program(a.Program); known && p.Name != "" {
		is.ProgramName = p.Name
	}
	if a.By != "" {
		is.Agent = s.rt.NameNow(a.By)
	}
	if a.Wants != nil {
		is.Wants = &wantsUp{a.Wants.To, s.notMe(ctx, a.Wants.Person), a.Wants.At, a.Wants.Version}
	}
	return is
}

// found is one with all its versions. begins is only set for what a person has for themselves: with which file of thing each version begins.
type found struct {
	is     artifacts.Artifact
	all    []artifacts.Version // the first one first
	begins []int
	thing  own.Thing
}

func (f *found) version(n int) (at int, there bool) {
	at = slices.IndexFunc(f.all, func(v artifacts.Version) bool { return v.N == n })
	return at, at >= 0
}

// artifact finds it in the library, or with the person who asks.
func (s *Server) artifact(ctx context.Context, id string) (f found, err error) {
	l := s.rt.Artifacts()
	if l == nil {
		return f, artifacts.ErrNotThere
	}
	if f.is, err = l.One(ctx, id); err == nil {
		if !s.seesArtifact(ctx, f.is) {
			return found{}, artifacts.ErrNotThere
		}
		f.all, err = l.Versions(ctx, id)
		if s.foreign(ctx, f.is) { // everybody has one version, and whoever says yes to the next one sees that too
			f.all = slices.DeleteFunc(f.all, func(v artifacts.Version) bool {
				return v.N != f.is.Version && (v.N != f.is.Offered() || !s.isFirst(ctx))
			})
		}
		return f, err
	}
	if !errors.Is(err, artifacts.ErrNotThere) {
		return f, err
	}
	mine, err := s.keptOnes(s.who(ctx))
	if err != nil {
		return f, err
	}
	for _, t := range mine {
		if t.ID == id {
			return s.ofMine(ctx, t), nil
		}
	}
	return f, artifacts.ErrNotThere
}

// ofMine reads one out of what a person has for themselves, also what came there before there were artifacts.
func (s *Server) ofMine(ctx context.Context, t own.Thing) found {
	if h, is := runtime.HeldIn(t); is {
		return found{is: h.Is, all: h.All, begins: h.Begins, thing: t}
	}
	v := artifacts.Version{N: 1, At: t.At, By: t.By, From: t.From, How: artifacts.Shown, Message: t.Message, Ticket: t.Ticket, Says: t.Text, Kind: artifacts.Document, Files: []artifacts.File{}}
	for _, f := range t.Files {
		v.Files = append(v.Files, artifacts.File{Name: f.Name, Size: f.Size})
	}
	v.Look.Words = t.Text
	if len(v.Files) > 0 {
		v.Kind = cmp.Or(artifacts.KindOf(v.Files[0].Name), artifacts.Document)
		if v.Files[0].Size <= 1<<20 {
			if _, content, err := s.rt.Own().File(s.who(ctx), t.ID, 0); err == nil {
				v.Look = artifacts.LooksOf(ctx, func() (pdf.Reader, error) { return s.rt.PDFTool(t.Team) }, v.Kind, v.Files[0].Name, content)
			}
		}
	}
	return found{thing: t, all: []artifacts.Version{v}, begins: []int{0}, is: artifacts.Artifact{
		ID: t.ID, Title: artifacts.Titled(t.Text), Kind: v.Kind, Level: artifacts.Mine, Team: t.Team, Repo: t.Project, Ticket: t.Ticket, By: t.By, From: t.From,
		How: artifacts.Shown, Asked: true, Stays: string(artifacts.Mine), Version: 1, Versions: 1, Last: 1, Made: t.At, Changed: t.At, Look: v.Look,
	}}
}

// noArtifact answers for what went wrong, and says whether something did.
func (s *Server) noArtifact(w http.ResponseWriter, err error) bool {
	var closed *own.Closed
	var refused board.Refusal
	switch {
	case err == nil:
		return false
	case errors.Is(err, artifacts.ErrNotThere), errors.Is(err, own.ErrNotThere), errors.Is(err, os.ErrNotExist):
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "This is not there any more."})
	case errors.Is(err, artifacts.ErrNewer):
		writeJSON(w, http.StatusConflict, map[string]any{"error": "There is another version now. Look at that one first."})
	case errors.As(err, &refused):
		writeJSON(w, refused.Status, map[string]any{"error": refused.Words})
	case errors.As(err, &closed):
		return s.noMine(w, err)
	default:
		fmt.Fprintf(os.Stderr, "[artifacts] %v\n", err)
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": trouble.Says("This did not work.", err)})
	}
	return true
}

// theArtifact is the one of the address, and says it itself when there is none.
func (s *Server) theArtifact(w http.ResponseWriter, r *http.Request) (f found, ok bool) {
	f, err := s.artifact(r.Context(), r.PathValue("id"))
	return f, !s.noArtifact(w, err)
}

// artifactOf is the one that something to look at brought.
func (s *Server) artifactOf(w http.ResponseWriter, r *http.Request, of foryou.Artifact) (f found, ok bool) {
	f, err := s.artifact(r.Context(), of.ID)
	return f, !s.noArtifact(w, err)
}

// ─── what is there ───────────────────────────────────────────────

const mostListed = 200

type program struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func (s *Server) listsArtifacts(w http.ResponseWriter, r *http.Request) {
	if s.rt == nil || s.rt.Artifacts() == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": runtime.ErrNoLibrary.Error()})
		return
	}
	asks, ctx := r.URL.Query(), r.Context()
	q := artifacts.Query{Ticket: number(asks.Get("ticket")), Agent: asks.Get("agent"), Program: asks.Get("program"), Kind: asks.Get("kind"), Title: asks.Get("q"), Wants: asks.Get("wants")}
	q.Before, _ = strconv.ParseInt(asks.Get("before"), 10, 64)
	if q.Limit = number(asks.Get("limit")); q.Limit <= 0 || q.Limit > mostListed {
		q.Limit = 60
	}
	if team := asks.Get("team"); team != "" {
		q.Teams = []string{team}
	}
	level := artifacts.Level(asks.Get("level"))
	q.Here = q.Title == ""               // a search also finds what was put away
	if level == artifacts.Organization { // what a project gave to everybody stays in its own list too
		q.Level, q.Teams = string(level), nil
	}
	var all []artifacts.Artifact
	var counts []count
	var err error
	if level == artifacts.Mine {
		all, counts, err = s.listsMine(ctx, q)
	} else {
		all, counts, err = s.listsShared(ctx, q)
	}
	if s.noArtifact(w, err) {
		return
	}
	next := ""
	if len(all) > q.Limit {
		all = all[:q.Limit]
		next = strconv.FormatInt(all[len(all)-1].Changed.UnixNano(), 10)
	}
	list := make([]anArtifact, len(all))
	for i, a := range all {
		list[i] = s.asArtifact(ctx, a)
	}
	total, kinds, programs := 0, []artifacts.Kind{}, []program{}
	for _, c := range counts {
		if (q.Kind == "" || q.Kind == string(c.kind)) && (q.Program == "" || q.Program == c.program) {
			total += c.n
		}
		if !slices.Contains(kinds, c.kind) {
			kinds = append(kinds, c.kind)
		}
		if c.program != "" && !slices.ContainsFunc(programs, func(p program) bool { return p.ID == c.program }) {
			programs = append(programs, program{c.program, s.asArtifact(ctx, artifacts.Artifact{Program: c.program}).ProgramName})
		}
	}
	slices.SortFunc(kinds, func(a, b artifacts.Kind) int {
		return slices.Index(artifacts.Kinds, a) - slices.Index(artifacts.Kinds, b)
	})
	slices.SortFunc(programs, func(a, b program) int { return cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
	writeJSON(w, http.StatusOK, map[string]any{"artifacts": list, "next": next, "kinds": kinds, "programs": programs, "total": total})
}

// count is how many there are of a kind by a program, whichever of the two was asked for: the page lets a person choose from them.
type count struct {
	kind    artifacts.Kind
	program string
	n       int
}

func (s *Server) listsShared(ctx context.Context, q artifacts.Query) (all []artifacts.Artifact, counts []count, err error) {
	if q, err = s.reaches(ctx, q); err != nil {
		return nil, nil, err
	}
	every := q
	every.Kind, every.Program, every.Before, every.Limit = "", "", 0, 0
	tally, err := s.rt.Artifacts().Tally(ctx, every)
	if err != nil {
		return nil, nil, err
	}
	for _, c := range tally {
		counts = append(counts, count{artifacts.Kind(c.Kind), c.Program, c.Count})
	}
	q.Limit++
	all, err = s.rt.Artifacts().List(ctx, q)
	return all, counts, err
}

func (s *Server) listsMine(ctx context.Context, q artifacts.Query) (all []artifacts.Artifact, counts []count, err error) {
	things, err := s.keptOnes(s.who(ctx))
	if err != nil {
		return nil, nil, err
	}
	words := strings.ToLower(strings.TrimSpace(q.Title))
	for _, t := range things {
		a := s.ofMine(ctx, t).is
		if len(q.Teams) > 0 && !slices.Contains(q.Teams, a.Team) || q.Ticket > 0 && a.Ticket != q.Ticket || q.Agent != "" && a.By != q.Agent || !strings.Contains(strings.ToLower(a.Title), words) {
			continue
		}
		if at := slices.IndexFunc(counts, func(c count) bool { return c.kind == a.Kind && c.program == a.Program }); at >= 0 {
			counts[at].n++
		} else {
			counts = append(counts, count{a.Kind, a.Program, 1})
		}
		if (q.Kind == "" || q.Kind == string(a.Kind)) && (q.Program == "" || q.Program == a.Program) && (q.Before == 0 || a.Changed.UnixNano() < q.Before) {
			all = append(all, a)
		}
	}
	slices.SortStableFunc(all, func(a, b artifacts.Artifact) int { return b.Changed.Compare(a.Changed) })
	return all, counts, nil
}

func number(text string) int {
	n, _ := strconv.Atoi(text)
	return n
}

// used is a place at which a person finds it.
type used struct {
	Kind   string    `json:"kind"` // ticket, message or repository
	Team   string    `json:"team,omitempty"`
	Number int       `json:"number,omitempty"`
	ID     string    `json:"id,omitempty"` // of the message
	With   string    `json:"with,omitempty"`
	At     time.Time `json:"at,omitzero"`
	Where  string    `json:"where,omitempty"`
	Link   string    `json:"link,omitempty"`
}

func (s *Server) oneArtifact(w http.ResponseWriter, r *http.Request) {
	f, ok := s.theArtifact(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	is := s.asArtifact(ctx, f.is)
	uses := []used{}
	add := func(u used) {
		if !slices.ContainsFunc(uses, func(o used) bool { return o.Kind == u.Kind && o.Number == u.Number && o.ID == u.ID }) {
			uses = append(uses, u)
		}
	}
	versions := slices.Clone(f.all)
	slices.Reverse(versions)
	if s.foreign(ctx, f.is) {
		for i := range versions {
			v := &versions[i]
			v.By, v.From, v.Path, v.Says, v.Message, v.Ticket = "", "", "", "", "", 0
		}
	}
	for i, v := range versions {
		if v.Ticket > 0 {
			add(used{Kind: "ticket", Team: f.is.Team, Number: v.Ticket})
		}
		if v.Message != "" {
			with := ""
			if v.By != "" {
				with = s.rt.NameNow(v.By)
			}
			if _, there := s.chatPartner(ctx, with); there && s.forWhomIs(ctx, v.Message) {
				add(used{Kind: "message", ID: v.Message, With: with, At: v.At})
			}
		}
		if v.Files == nil {
			versions[i].Files = []artifacts.File{}
		}
	}
	if is.Where != "" {
		add(used{Kind: "repository", Where: f.is.Where, Link: f.is.Link})
	}
	orders := s.mayWith(ctx, f.is, rights.OrderWork)
	may := map[string]any{"raise": "", "me": f.is.Level == artifacts.Project && f.is.Person == s.who(ctx), "order": orders, "remove": s.mayWith(ctx, f.is, s.removes(ctx, f.is))}
	if canRise(f.is) {
		switch {
		case s.isFirst(ctx) && (orders || f.is.Wants != nil):
			may["raise"] = "gives"
		case orders:
			may["raise"] = "asks"
		}
	}
	names := map[string]string{}
	for _, v := range f.all {
		names[v.Program] = s.asArtifact(ctx, artifacts.Artifact{Program: v.Program}).ProgramName
	}
	writeJSON(w, http.StatusOK, map[string]any{"artifact": is, "versions": versions, "used": uses, "may": may, "programs": names})
}

// forWhomIs says whether the message about something to look at came to who asks.
func (s *Server) forWhomIs(ctx context.Context, message string) bool {
	_, theirs := s.oneFor(ctx, message)
	return theirs
}

// ─── its files ───────────────────────────────────────────────────

// fileOf reads a file of a version, wherever it lies.
func (s *Server) fileOf(ctx context.Context, f found, n, k int) (name string, content io.ReadCloser, size int64, err error) {
	at, there := f.version(n)
	if !there || k < 0 || k >= len(f.all[at].Files) {
		return "", nil, 0, artifacts.ErrNotThere
	}
	if f.begins != nil {
		name, b, err := s.rt.Own().File(s.who(ctx), f.is.ID, f.begins[at]+k)
		return name, io.NopCloser(bytes.NewReader(b)), int64(len(b)), err
	}
	file, name, err := s.rt.Artifacts().File(ctx, f.is.ID, n, k)
	if err != nil {
		return "", nil, 0, err
	}
	size = -1
	if is, err := file.Stat(); err == nil {
		size = is.Size()
	}
	return name, file, size, nil
}

func (s *Server) artifactFile(w http.ResponseWriter, r *http.Request) {
	k, err := strconv.Atoi(r.PathValue("k"))
	if err != nil {
		noFile(w)
		return
	}
	f, ok := s.theArtifact(w, r)
	if !ok {
		return
	}
	s.givesArtifact(w, r, f, number(r.PathValue("n")), k)
}

func (s *Server) givesArtifact(w http.ResponseWriter, r *http.Request, f found, n, k int) {
	name, content, size, err := s.fileOf(r.Context(), f, n, k)
	if s.noArtifact(w, err) {
		return
	}
	defer content.Close()
	sendsFile(w, content, name, size)
}

// artifactPicture is a small one that was made here out of the pixels of the first file. Nothing else of the file is in it.
func (s *Server) artifactPicture(w http.ResponseWriter, r *http.Request) {
	f, ok := s.theArtifact(w, r)
	if !ok {
		return
	}
	n := number(r.PathValue("n"))
	var small []byte
	if f.begins == nil {
		file, err := s.rt.Artifacts().Small(r.Context(), f.is.ID, n)
		if err == nil {
			small, err = io.ReadAll(file)
			err = errors.Join(err, file.Close())
		}
		if s.noArtifact(w, err) {
			return
		}
	} else {
		_, content, _, err := s.fileOf(r.Context(), f, n, 0)
		if s.noArtifact(w, err) {
			return
		}
		if b, err := io.ReadAll(content); err == nil {
			small = artifacts.SmallOf(b)
		}
	}
	if len(small) == 0 {
		noFile(w)
		return
	}
	h := w.Header()
	h.Set("Content-Type", "image/png")
	h.Set("Content-Length", strconv.Itoa(len(small)))
	h.Set("Cache-Control", "private, max-age=86400") // a version never changes
	h.Set("Content-Security-Policy", "sandbox; default-src 'none'")
	h.Set("X-Content-Type-Options", "nosniff")
	_, _ = w.Write(small)
}

// ─── what a person does with it ──────────────────────────────────

// artifactStays does what the person has said about where it shall stay. It holds for the message about it too.
func (s *Server) artifactStays(w http.ResponseWriter, r *http.Request) {
	var a struct{ For string }
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&a)
	how, known := stayings[a.For]
	if !known {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "For whom is it? Say project, me or nobody."})
		return
	}
	s.keeping.Lock()
	defer s.keeping.Unlock()
	f, ok := s.theArtifact(w, r)
	if !ok {
		return
	}
	if f.is.Level == artifacts.Mine { // it lies with this person already
		if how != foryou.KeptForMe {
			writeJSON(w, http.StatusConflict, map[string]any{"error": "You have this for yourself already."})
			return
		}
		s.saysArtifact(w, r, f.is.ID)
		return
	}
	if s.noArtifact(w, s.stays(r, f, how)) {
		return
	}
	if how == foryou.NotKept {
		writeJSON(w, http.StatusOK, map[string]any{"gone": true})
		return
	}
	s.saysArtifact(w, r, f.is.ID)
}

func (s *Server) saysArtifact(w http.ResponseWriter, r *http.Request, id string) {
	f, err := s.artifact(r.Context(), id)
	if errors.Is(err, artifacts.ErrNotThere) { // the owner has said no to it, and is not in that project
		writeJSON(w, http.StatusOK, map[string]any{"gone": true})
	} else if !s.noArtifact(w, err) {
		writeJSON(w, http.StatusOK, map[string]any{"artifact": s.asArtifact(r.Context(), f.is)})
	}
}

var stayings = map[string]foryou.How{"project": foryou.Kept, "me": foryou.KeptForMe, "nobody": foryou.NotKept}

// stays keeps an artifact of the library, and ends the messages that ask for it. It is done first and noted then, so that
// nothing counts as kept that is not, and twice the same leaves one. The caller holds keeping.
func (s *Server) stays(r *http.Request, f found, how foryou.How) error {
	ctx, l, a, where, link := r.Context(), s.rt.Artifacts(), f.is, "", ""
	var err error
	switch how {
	case foryou.Kept:
		at, there := f.version(a.Version)
		if !there {
			return artifacts.ErrNotThere
		}
		v := f.all[at]
		names := make([]string, len(v.Files))
		for k, file := range v.Files {
			names[k] = file.Name
		}
		if len(names) == 1 && strings.HasPrefix(strings.ToLower(names[0]), "index.") { // that name says nothing in a folder with others
			names[0] = foryou.Called(a.Title) + path.Ext(names[0])
		}
		where, link, err = s.keepsForProject(ctx, toKeep{repo: a.Repo, by: a.By, from: v.From, text: cmp.Or(v.Says, a.Title), ticket: a.Ticket, message: v.Message, at: v.At, names: names, read: func(k int) ([]byte, error) {
			_, file, _, err := s.fileOf(ctx, f, v.N, k)
			if err != nil {
				return nil, err
			}
			defer file.Close()
			return io.ReadAll(file)
		}})
		if errors.Is(err, errNoRepository) { // the library is a place too: the project sees it there from now on
			if err = nil; !a.Waits() {
				err = board.Refusal{Status: http.StatusUnprocessableEntity, Words: "This project has no repository at a Git server yet. It stays here, where everybody in the project sees it."}
			}
		}
		if err == nil {
			_, err = l.Stays(ctx, a.ID, where, link)
		}
		if err == nil && s.Memory != nil {
			s.Memory.Soon()
		}
	case foryou.KeptForMe:
		switch {
		case s.rt.Own() == nil:
			return board.Refusal{Status: http.StatusServiceUnavailable, Words: "Nothing is kept here."}
		case a.Person != s.who(ctx): // it would be gone for everybody else
			return board.Refusal{Status: http.StatusConflict, Words: "This belongs to the project. You can only take for yourself what was made for you."}
		}
		_, err = l.Takes(ctx, a.ID, s.who(ctx))
	default:
		_, err = l.Leaves(ctx, a.ID)
	}
	if err != nil {
		return err
	}
	list, now := s.rt.ForYou(), time.Now()
	for _, i := range list.All(func(i foryou.Item) bool { return i.Open() && i.Artifact != nil && i.Artifact.ID == a.ID }) {
		list.End(i.ID, how, "", now)
		list.Lies(i.ID, where, link)
	}
	if s.transcripts != nil {
		s.transcripts.notify(allTeams)
	}
	return nil
}

// artifactShows makes another version the current one.
func (s *Server) artifactShows(w http.ResponseWriter, r *http.Request) {
	var a struct{ Version int }
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&a)
	f, ok := s.theArtifact(w, r)
	if !ok {
		return
	}
	var err error
	switch _, there := f.version(a.Version); {
	case !there:
		err = artifacts.ErrNotThere
	case a.Version == f.is.Version:
	case f.is.Level == artifacts.Mine:
		if err = s.rt.ShowsMine(s.who(r.Context()), f.is.ID, a.Version); err == nil {
			s.newsOfArtifacts()
		}
	case f.is.Level == artifacts.Organization && !s.isFirst(r.Context()):
		_, err = s.rt.Artifacts().Offers(r.Context(), f.is.ID, s.who(r.Context()), a.Version)
	default:
		_, err = s.rt.Artifacts().Shows(r.Context(), f.is.ID, a.Version)
	}
	if !s.noArtifact(w, err) {
		s.saysArtifact(w, r, f.is.ID)
	}
}

// canRise is whether there is something that everybody could get: what stays with a project, or a newer version of what they have.
func canRise(a artifacts.Artifact) bool {
	return !a.InNoProject() && (a.Level == artifacts.Project && !a.Waits() || a.Level == artifacts.Organization && a.Wants != nil)
}

// artifactRises gives something of a project to everybody. The first person does it, for the version that they name because they
// have seen it, and everybody else asks them for it.
func (s *Server) artifactRises(w http.ResponseWriter, r *http.Request) {
	a := struct {
		To      artifacts.Level
		Yes     *bool
		Version int
	}{To: artifacts.Organization}
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&a)
	f, ok := s.theArtifact(w, r)
	if !ok {
		return
	}
	first := s.isFirst(r.Context())
	switch {
	case a.To != artifacts.Organization:
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "To whom? Say org."})
		return
	case !canRise(f.is):
		writeJSON(w, http.StatusConflict, map[string]any{"error": "Only what stays with a project can go to everybody."})
		return
	}
	var err error
	if first {
		_, err = s.rt.Artifacts().Raises(r.Context(), f.is.ID, a.To, a.Version, a.Yes == nil || *a.Yes)
	} else {
		_, err = s.rt.Artifacts().Asks(r.Context(), f.is.ID, s.who(r.Context()), a.To)
	}
	if !s.noArtifact(w, err) {
		s.saysArtifact(w, r, f.is.ID)
	}
}

// artifactGoes takes it out with all its versions. What was put into a repository stays there.
func (s *Server) artifactGoes(w http.ResponseWriter, r *http.Request) {
	s.keeping.Lock()
	defer s.keeping.Unlock()
	f, ok := s.theArtifact(w, r)
	if !ok {
		return
	}
	if f.is.Level != artifacts.Mine {
		if !s.noArtifact(w, s.stays(r, f, foryou.NotKept)) {
			writeJSON(w, http.StatusOK, map[string]any{"gone": true})
		}
		return
	}
	receipt, err := s.rt.Own().Forget(s.who(r.Context()), f.is.ID)
	if s.noMine(w, err) || s.noMine(w, s.dropsShown(r.Context(), receipt)) {
		return
	}
	s.newsOfMine()
	writeJSON(w, http.StatusOK, map[string]any{"gone": true, "receipt": receipt})
}

// ─── into the repository ─────────────────────────────────────────

// toKeep is something that goes into the repository of a project.
type toKeep struct {
	repo, by, from string
	text           string // what was said about it, or what it is called
	message        string // in which it was shown, "" when it was not
	ticket         int
	at             time.Time
	names          []string
	read           func(n int) ([]byte, error)
}

// ofItem is something to look at whose files lie with its message: from before there was a library, or without a database.
func (s *Server) ofItem(is foryou.Item) toKeep {
	return toKeep{repo: is.Repo, by: is.By, from: is.From, text: is.Text, message: is.ID, ticket: is.Ticket, at: is.At, names: foryou.Names(is.Files), read: func(n int) ([]byte, error) {
		f, err := s.rt.ForYou().Shown(is, n)
		if err != nil {
			return nil, err
		}
		defer f.Close()
		return io.ReadAll(f)
	}}
}

var errNoRepository = board.Refusal{Status: http.StatusUnprocessableEntity, Words: "This project has no repository at a Git server yet, so there is no place to keep it for the project. Keep it for yourself."}

// keepsForProject puts it into the repository: a single file under its name, several into a folder of
// their own, and words alone as a text.
func (s *Server) keepsForProject(ctx context.Context, is toKeep) (where, link string, err error) {
	if is.repo == "" { // it had none when it was shown, or nobody could tell it then
		now, _ := s.rt.Standing(s.rt.NameNow(is.by))
		if is.repo, err = s.rt.WhichRepo(now); err != nil {
			return "", "", board.Refusal{Status: http.StatusServiceUnavailable, Words: plain(err)}
		}
	}
	if is.repo == "" {
		return "", "", errNoRepository
	}
	// It is not cut off when the page goes away: then the half of it would lie there.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), keepTime)
	defer cancel()
	b, err := board.Open(s.rt.StateDir(), is.repo)
	if err != nil {
		return "", "", err
	}
	put := func(path string, content []byte) error {
		message := "docs: keep " + strings.TrimPrefix(path, keptIn) + "\n\n" + is.from + " has shown this, and the person has kept it for the project: “" + short(strings.Join(strings.Fields(is.text), " "), 500) + "”\n\nMade-by: " + is.from
		if is.ticket > 0 {
			message += fmt.Sprintf("\nTicket: #%d", is.ticket)
		}
		if is.message != "" {
			message += "\n" + memory.ShownIn + is.message
		}
		at, to, err := b.Keep(ctx, path, content, message+"\n")
		if err == nil && where == "" {
			where, link = at, to
		}
		return err
	}
	if len(is.names) == 0 {
		from := is.from
		if is.ticket > 0 {
			from += fmt.Sprintf(", ticket #%d", is.ticket)
		}
		text := strings.TrimSpace(is.text) + "\n\n*" + from + ", " + is.at.Format("2 January 2006") + "*\n"
		err = put(keptIn+foryou.Called(is.text)+".md", []byte(text))
		return where, link, err
	}
	in := keptIn
	if len(is.names) > 1 {
		in += foryou.Called(is.text) + "/"
	}
	for n, name := range is.names {
		content, err := is.read(n)
		if err == nil {
			err = put(in+name, content)
		}
		if err != nil {
			return "", "", err
		}
	}
	return where, link, nil
}

// pdfsAt is who reads the PDF files of the project that has a repository.
func (s *Server) pdfsAt(repo string) memory.PDFs {
	return func() (pdf.Reader, error) { return s.rt.PDFTool(s.rt.ProjectAt(repo)) }
}

// secretIn is where in it a password or a key stands, "" when there is none. What is kept is read again by agents, and a
// repository forgets nothing.
func (s *Server) secretIn(is toKeep) (string, error) {
	if credential.Written(is.text) {
		return "the message", nil
	}
	for n, name := range is.names {
		content, err := is.read(n)
		if err != nil {
			return "", err
		}
		if memory.HasSecret(context.Background(), s.pdfsAt(is.repo), name, content) {
			return name, nil
		}
	}
	return "", nil
}
