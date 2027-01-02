package runtimehttp

import (
	"archive/zip"
	"bytes"
	"cmp"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/arrive"
	"github.com/agenity-org/agenity/internal/board"
	checks "github.com/agenity-org/agenity/internal/delivery"
	"github.com/agenity-org/agenity/internal/own"
	"github.com/agenity-org/agenity/internal/trouble"
)

// The person has said yes to a draft (docs/adr/0056, 4 and 15). What was ticked at that moment is noted first. Then one step comes after another, and after
// each one the draft knows what came of it. A step can end at any point, also between what it did and the note about it, so each of them looks up what
// is there before it makes something: a ticket by its mark, a commit by the marks in its message, a pull request by its branch.

func (s *Server) arrivalBegins(w http.ResponseWriter, r *http.Request) {
	if !s.hasMine(w) {
		return
	}
	var says struct {
		Seen []string `json:"seen"` // what stood ticked on the page
		Keep bool     `json:"keep"` // the draft stays, for the person alone
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&says); err != nil && !errors.Is(err, io.EOF) {
		bad(w, "This could not be read.")
		return
	}
	person, id := s.asks(r), r.PathValue("id")
	key := workOf(person, id)
	s.arriving.mu.Lock()
	defer s.arriving.mu.Unlock()
	a, err := s.loads(person, id, false)
	if s.noMine(w, err) {
		return
	}
	switch is := s.arriving.works[key]; {
	case a == nil:
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "This is not there any more. Bring it once more."})
		return
	case a.State == arrive.Reads || is != nil && is.What == "sorts" && is.Why == "":
		writeJSON(w, http.StatusConflict, map[string]any{"error": "Your notes are still being read."})
		return
	case is == nil || is.Why != "":
		if other, runs := s.beginsAlready(person, id); runs {
			writeJSON(w, http.StatusConflict, map[string]any{"error": cmp.Or(s.nameOf(other), "Somebody else") + " brings something along for this project at this moment. Begin when that has its place."})
			return
		}
		if a.Press(says.Seen, says.Keep); s.noMine(w, s.saves(person, id, a)) {
			return
		}
		ctx, ends := context.WithCancel(context.WithoutCancel(r.Context()))
		work := &arriveWork{What: "begins", ends: ends}
		if s.arriving.works == nil {
			s.arriving.works = map[string]*arriveWork{}
		}
		s.arriving.works[key] = work
		go func() {
			defer ends()
			made, err := s.beginsArrival(ctx, person, id, work)
			s.arriving.mu.Lock()
			defer s.arriving.mu.Unlock()
			if s.arriving.works[key] != work {
				return // it was forgotten meanwhile
			}
			if err == nil {
				delete(s.arriving.works, key)
				return
			}
			fmt.Fprintf(os.Stderr, "[arrive] not all of it found its place: %v\n", err)
			work.Why = trouble.Says("Not all of it has found its place yet. What has stays, and nothing is made twice.", err)
			var refused board.Refusal
			if errors.As(err, &refused) {
				work.Why = refused.Words + " What has found its place stays, and nothing is made twice."
			}
			if errors.Is(err, errOpenNow) {
				work.Why = errOpenNow.Error()
			}
			work.Why += made
		}()
	}
	writeJSON(w, http.StatusOK, map[string]any{"work": s.workLocked(person, id)})
}

// beginsAlready says who else brings something to its place in this repository now. Two at once would both make what is missing.
func (s *Server) beginsAlready(person, id string) (other string, runs bool) {
	for key, is := range s.arriving.works {
		if who, which, _ := strings.Cut(key, "\x00"); which == id && who != person && is.What == "begins" && is.Why == "" {
			return who, true
		}
	}
	return "", false
}

var errOpenNow = errors.New("People outside of the project can read this repository by now. Look once more at where each thing goes, and begin then.")

// isThere says which tickets and which pull request stand at the Git server because of these notes.
func isThere(a *arrive.Arrival) string {
	made := a.Became.Made()
	switch {
	case made == "":
		return ""
	case a.Public:
		return " Everybody can read what is there already: " + made + ". Look whether it names somebody, and delete there what nobody else shall read."
	}
	return " This is at the Git server already: " + made + "."
}

// bringing is one whose things find their places.
type bringing struct {
	*Server
	ctx        context.Context
	person, id string
	work       *arriveWork
	b          *board.Board
	issues     []board.Issue
	lies       bool            // its commits lie on a branch that has no pull request
	a          *arrive.Arrival // as it is after the last step
}

// notes writes down what came of a step.
func (g *bringing) notes(do func(a *arrive.Arrival)) error { return g.notesWith(g.saves, do) }

func (g *bringing) notesWith(writes func(person, id string, a *arrive.Arrival) error, do func(a *arrive.Arrival)) error {
	g.arriving.passes()
	a, err := g.changesWith(g.person, g.id, writes, func(a *arrive.Arrival) error {
		if g.ctx.Err() != nil {
			return g.ctx.Err()
		}
		do(a)
		return nil
	})
	if err != nil {
		return err
	}
	if a == nil {
		return own.ErrNotThere
	}
	g.a = a
	g.arriving.passes()
	return nil
}

func (g *bringing) step(done, of int) {
	g.arriving.mu.Lock()
	g.work.Done, g.work.Of = done, of
	g.arriving.mu.Unlock()
}

// beginsArrival brings all of it to its place. When it breaks off, made is what stands at the Git server by now.
func (s *Server) beginsArrival(ctx context.Context, person, id string, work *arriveWork) (made string, err error) {
	g := &bringing{Server: s, ctx: ctx, person: person, id: id, work: work}
	if err = g.begins(); err != nil && ctx.Err() == nil && g.a != nil {
		made = g.made()
	}
	return made, err
}

// made asks the Git server once more, because an answer can have been lost.
func (g *bringing) made() string {
	no := errNoBoard
	if g.b != nil {
		ctx, end := context.WithTimeout(g.ctx, 20*time.Second)
		defer end()
		no = g.finds(ctx)
	}
	says := isThere(g.a)
	if g.lies {
		says += " The branch `" + g.a.Became.Branch + "` is there too, without a pull request."
	}
	switch {
	case no != nil && says == "":
		return " Nobody can see at this moment whether something was made: the Git server does not say it."
	case no != nil:
		return says + " There can be more: the Git server does not say it at this moment."
	case says == "":
		return " Nothing was made at the Git server."
	}
	return says
}

var errNoBoard = errors.New("nobody could ask the Git server")

// finds looks for what an earlier try has made there, and for what is there now.
func (g *bringing) finds(ctx context.Context) error {
	issues, _, err := g.b.List(ctx, "all")
	if err != nil {
		return err
	}
	g.issues, g.lies = issues, false
	var pull board.Pull
	has := false
	if is := g.a.Became; is.Branch != "" && is.Pull == 0 {
		if pull, has, err = g.b.PullOf(ctx, is.Branch); err != nil {
			return err
		}
		if !has {
			if g.lies, err = g.b.HasBranch(ctx, is.Branch); err != nil {
				return err
			}
		}
	}
	return g.notes(func(a *arrive.Arrival) {
		a.Finds(asTickets(issues))
		if has {
			a.Became.Pull, a.Became.PullLink = pull.Number, pull.URL
		}
	})
}

// staysClosed asks whether still nobody else can read the repository, as it was when the person looked.
func (g *bringing) staysClosed() error {
	if g.a.Public {
		return nil
	}
	if open, err := g.isOpen(g.ctx, g.a.Repo); err != nil || !open {
		return err
	}
	return cmp.Or(g.notes((*arrive.Arrival).Opens), errOpenNow)
}

const askAgain = 5 // tickets, and then the server is asked once more who can read them

func (g *bringing) begins() error {
	err := g.notes(func(*arrive.Arrival) {})
	if err != nil {
		return err
	}
	if g.b, err = board.Open(g.rt.StateDir(), g.a.Repo); err != nil {
		return err
	}
	if err := g.finds(g.ctx); err != nil {
		return err
	}
	if err := g.staysClosed(); err != nil {
		return err
	}
	tasks := g.a.Goes(arrive.ToTicket)
	of := len(tasks) + 4
	if err := g.rules(); err != nil {
		return err
	}
	for i, t := range tasks {
		g.step(i, of)
		if i > 0 && (i%askAgain == 0 || arrive.CouldName(t.Text, nil)) {
			if err := g.staysClosed(); err != nil {
				return err
			}
		}
		if err := g.ticket(t); err != nil {
			return err
		}
	}
	for i, next := range []func() error{g.inside, g.staysClosed, g.pull, g.checks} {
		g.step(len(tasks)+i, of)
		if err := next(); err != nil {
			return err
		}
	}
	g.Scribe.Soon(g.a.Repo)
	return g.notesWith(g.keepsArrival, func(a *arrive.Arrival) {
		a.Arrives(0, a.Goes(arrive.ToLead)...)
		a.Ends(time.Now().UTC())
	})
}

// rules are those of the person for all their projects. The same words are one, however often they are noted.
func (g *bringing) rules() error {
	for _, t := range g.a.Goes(arrive.ToPerson) {
		_, err := g.rt.Own().Note(g.person, own.Thing{Text: t.Text, At: time.Now().UTC()})
		if err != nil && !errors.Is(err, own.ErrSecret) {
			return err
		}
		if no := g.notes(func(a *arrive.Arrival) {
			if err != nil {
				a.Became.NotNoted++
				a.Drops(t)
				return
			}
			a.Became.Rules++
			a.Arrives(0, t)
		}); no != nil {
			return no
		}
	}
	return nil
}

func (g *bringing) ticket(t arrive.Taken) error {
	number := g.a.Made(t, asTickets(g.issues))
	if number == 0 {
		made, err := g.b.Create(g.ctx, arrive.TitleOf(t.Text), t.TicketText(g.a.MarkOf(t)))
		if err != nil {
			return err
		}
		number = made.Number
	}
	return g.notes(func(a *arrive.Arrival) {
		if !slices.Contains(a.Became.Tickets, number) {
			a.Became.Tickets = append(a.Became.Tickets, number)
		}
		a.Arrives(number, t)
	})
}

// insideFile is where that lies which stays in Agenity.
const insideFile = "good-to-know.md"

func insideID(of string) string { return "inside-" + strings.TrimPrefix(of, "brought-") }

// inside is what does not go into the repository. It lies in the place of the person, for this project: they find it, and the agents that work for them
// there. Nobody else does, because it can name somebody (docs/adr/0056, 14).
func (g *bringing) inside() error {
	some := g.a.Goes(arrive.Inside)
	if len(some) == 0 {
		return nil
	}
	id := insideID(g.id)
	_, was, err := g.rt.Own().File(g.person, id, 0)
	if err != nil && !errors.Is(err, own.ErrNotThere) {
		return err
	}
	if text := arrive.WithTexts(string(was), arrive.InsideHead, some); text != string(was) {
		name := path.Base(g.a.Repo)
		if err := g.rt.Own().Holds(g.person, own.Thing{ID: id, Text: "What stays inside Agenity about " + name, Project: g.a.Repo, Team: name, At: time.Now().UTC(), Files: []own.File{{Name: insideFile}}}, [][]byte{[]byte(text)}); err != nil {
			return err
		}
	}
	return g.notes(func(a *arrive.Arrival) {
		a.Became.Inside += len(some)
		a.Arrives(0, some...)
	})
}

// pull lays all that goes into the repository into one pull request: into the one of this project that is open, else into a new one from the newest
// main. Nothing goes to the main branch before a person has read it there.
func (g *bringing) pull() error {
	some := g.a.Goes(arrive.ToPull)
	if len(some) == 0 {
		return nil
	}
	branch, there, has := g.a.Became.Branch, false, false
	var pull board.Pull
	var err error
	said, onBranch := []string(nil), []string(nil)
	if said, err = g.b.Messages(g.ctx, ""); err != nil {
		return err
	}
	if branch != "" { // of an earlier beginning, or of this one before it broke off
		if there, err = g.b.HasBranch(g.ctx, branch); err != nil {
			return err
		}
		if there {
			if onBranch, err = g.b.Messages(g.ctx, branch); err != nil {
				return err
			}
		}
		if pull, has, err = g.b.PullOf(g.ctx, branch); err != nil {
			return err
		}
	}
	in := func(all []string, t arrive.Taken) bool {
		return slices.ContainsFunc(all, func(text string) bool { return g.a.Has(text, t) })
	}
	var laid, rest []arrive.Taken
	begun := false // its commits lie there, and it has no pull request yet
	for _, t := range some {
		switch {
		case in(onBranch, t):
			laid, begun = append(laid, t), begun || !has && !in(said, t)
		case in(said, t):
			laid = append(laid, t)
		default:
			rest = append(rest, t)
		}
	}
	if len(rest) == 0 && !begun {
		return g.notes(func(a *arrive.Arrival) {
			if has {
				a.Became.Pull, a.Became.PullLink = pull.Number, pull.URL
			}
			a.Arrives(0, laid...)
		})
	}
	if has && !pull.Open { // somebody has merged it or closed it
		branch, there, has = "", false, false
	}
	if branch == "" {
		if pull, has, err = g.b.OpenPull(g.ctx, arrive.Branch); err != nil {
			return err
		}
		if branch, there = pull.Branch, has; !has {
			branch = arrive.Branch + strings.ToLower(rand.Text()[:10])
		}
	}

	from := "" // where the files are read
	if there {
		from = branch
	}
	rules, err := g.rulesOf(g.ctx, g.a.Repo, from)
	if err != nil {
		return err
	}
	texts, _, err := g.b.Text(g.ctx, arrive.TextFile, from)
	if err != nil {
		return err
	}
	of := func(rule bool) (all []arrive.Taken) {
		return slices.DeleteFunc(slices.Clone(rest), func(t arrive.Taken) bool { return (t.Kind == arrive.Rule) != rule })
	}
	name, was := arrive.RulesFile(rules)
	var files []board.Laid
	if text := arrive.WithRules(was, of(true)); text != was {
		files = append(files, board.Laid{Path: name, Content: text, Message: g.message("docs: the rules of this project, brought along", of(true))})
	}
	if text := arrive.WithTextsOf(texts, of(false)); text != texts {
		files = append(files, board.Laid{Path: arrive.TextFile, Content: text, Message: g.message("docs: what was decided before this project came to Agenity", of(false))})
	}
	if len(files) == 0 && !begun { // all of it stands there already
		return g.notes(func(a *arrive.Arrival) { a.Arrives(0, some...) })
	}
	if err := g.notes(func(a *arrive.Arrival) { // before it is made, so that it is found again
		a.Became.Branch, a.Became.Pull, a.Became.PullLink = branch, pull.Number, pull.URL
		if !has {
			a.Became.Pull, a.Became.PullLink = 0, ""
		}
	}); err != nil {
		return err
	}
	pull, err = g.b.Propose(g.ctx, branch, files, "What was known before this project came to Agenity",
		"This project ran before it came to Agenity. Somebody has brought along the rules that its agents had and what was decided, word for word from the notes of the project, and has looked at each of them.\n\n"+
			"Read it before you merge it. Nothing of this is on the main branch before that, nothing that stood in these files was taken out, and nothing else is changed.")
	if err != nil {
		return err
	}
	return g.notes(func(a *arrive.Arrival) {
		a.Became.Pull, a.Became.PullLink = pull.Number, pull.URL
		if len(of(true)) > 0 {
			a.Became.RulesFile = name
		}
		a.Arrives(0, some...)
	})
}

// message is that of a commit, with the marks of what it brings.
func (g *bringing) message(title string, things []arrive.Taken) string {
	var b strings.Builder
	b.WriteString(title + "\n\nBrought along from the notes of this project, word for word.\n\n")
	for _, t := range things {
		b.WriteString(g.a.MarkOf(t) + "\n")
	}
	return b.String()
}

// checks makes the ticket about the checks of the project, which nobody has asked for, unless it has them or that ticket.
func (g *bringing) checks() error {
	number := 0
	if at := slices.IndexFunc(g.issues, func(is board.Issue) bool { return is.Title == checks.LineTitle }); at >= 0 {
		if is := g.issues[at]; is.Closed || is.Points > 0 {
			return nil
		}
		number = g.issues[at].Number // it was made, and then something ended
	} else {
		k := g.rt.KitsAt(g.a.Repo)
		if k.Starts == nil { // nobody runs commands in this project, so nobody asks for some
			return nil
		}
		if _, is, err := g.b.Text(g.ctx, k.CommandsFile(), ""); err != nil || is {
			return err
		}
		made, err := g.b.Create(g.ctx, checks.LineTitle, checks.ArrivedText(k, g.b.Server))
		if err != nil {
			return err
		}
		number = made.Number
		g.arriving.passes()
	}
	g.rt.PutThere(g.a.Repo, number, "")
	return g.b.Estimate(g.ctx, number, 2)
}

// broughtFor is the page with which the lead of a person begins in a project, see runtime.OnBrought. After two weeks the
// project knows more than that page.
func (s *Server) broughtFor(person, repo string) string {
	if s.rt == nil || s.rt.Own() == nil {
		return ""
	}
	s.arriving.mu.Lock()
	defer s.arriving.mu.Unlock()
	a, err := s.loads(person, arrivalID(repo), false)
	if err != nil || a == nil || time.Since(a.Begun) > 14*24*time.Hour {
		return ""
	}
	return a.Page()
}

// ─── The way back ────────────────────────────────────────────────

var decidedIn = regexp.MustCompile(`(?mi)^\W*decided\W*:.*$`)

const mostAsked = 60 // tickets whose comments are read

// arrivalAlong writes what is known here as files of the kind that came in. All of it is asked for now: the tickets, the files of the repository, and
// what the person has said for all their projects.
func (s *Server) arrivalAlong(w http.ResponseWriter, r *http.Request) {
	if !s.hasMine(w) {
		return
	}
	q, person := r.URL.Query(), s.asks(r)
	repo := s.aboutRepo(q.Get("account"), q.Get("address"), q.Get("name"))
	if repo == "" {
		bad(w, "Which repository is it?")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), keepTime)
	defer cancel()
	b, err := board.Open(s.rt.StateDir(), repo)
	if s.refuses(w, err) {
		return
	}
	out := arrive.Out{Project: path.Base(repo), Texts: map[string]string{}}
	if out.Rules, err = s.rulesOf(ctx, repo, ""); s.refuses(w, err) {
		return
	}
	from := "" // what waits in a pull request is known too
	if p, is, err := b.OpenPull(ctx, arrive.Branch); err == nil && is {
		from = p.Branch
	}
	if text, is, err := b.Text(ctx, arrive.TextFile, from); err == nil && is {
		out.Texts[path.Base(arrive.TextFile)] = text
	}
	if _, text, err := s.rt.Own().File(person, insideID(arrivalID(repo)), 0); err == nil {
		out.Texts[insideFile] = string(text)
	}
	issues, _, err := b.List(ctx, "all")
	if s.refuses(w, err) {
		return
	}
	for i, one := range issues {
		if one.Dropped {
			continue
		}
		t := arrive.OutTicket{Number: one.Number, Title: one.Title, Decided: decidedIn.FindAllString(one.Text, 20)}
		if one.Comments > 0 && i < mostAsked {
			comments, err := b.Comments(ctx, one)
			if s.refuses(w, err) {
				return
			}
			for _, c := range comments {
				t.Decided = append(t.Decided, decidedIn.FindAllString(c.Text, 20)...)
			}
		}
		if one.Closed {
			out.Done = append(out.Done, t)
		} else {
			out.Open = append(out.Open, t)
			if one.Column == board.Columns[1].ID {
				out.Stands = append(out.Stands, fmt.Sprintf("In work: %s (#%d)", one.Title, one.Number))
			}
		}
	}
	things, err := s.rt.Own().All(person)
	if s.noMine(w, err) {
		return
	}
	for _, t := range things {
		if t.Kind == own.Said && t.Project == "" {
			out.Always = append(out.Always, strings.Join(strings.Fields(t.Text), " "))
		}
	}
	var z bytes.Buffer // whole or not at all
	archive := zip.NewWriter(&z)
	files := out.Files(time.Now())
	for _, name := range slices.Sorted(maps.Keys(files)) {
		f, err := archive.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: time.Now()})
		if err == nil {
			_, err = f.Write([]byte(files[name]))
		}
		if s.noMine(w, err) {
			return
		}
	}
	if s.noMine(w, archive.Close()) {
		return
	}
	h := w.Header()
	h.Set("Content-Type", "application/zip")
	h.Set("Content-Disposition", `attachment; filename="`+asName(out.Project)+`-notes.zip"`)
	h.Set("Cache-Control", "no-store")
	h.Set("X-Content-Type-Options", "nosniff")
	_, _ = z.WriteTo(w)
}
