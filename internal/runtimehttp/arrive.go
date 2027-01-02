package runtimehttp

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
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
	"sync"
	"time"

	"github.com/agenity-org/agenity/internal/arrive"
	"github.com/agenity-org/agenity/internal/board"
	"github.com/agenity-org/agenity/internal/credential"
	"github.com/agenity-org/agenity/internal/own"
	"github.com/agenity-org/agenity/internal/runtime"
	"github.com/agenity-org/agenity/internal/trouble"
)

// A project that runs already moves in with what is known about it (docs/adr/0056). What came in is a draft: it lies in the
// place of the person, encrypted and for them alone (docs/adr/0042), until they say yes. Nobody but the page asks here, and no
// request names a person.
func (s *Server) arriveRoutes(mux router) {
	if s.rt != nil {
		s.rt.OnBrought(s.broughtFor)
	}
	mux.HandleFunc("GET /api/v1/arrivals", s.arrival)
	mux.HandleFunc("POST /api/v1/arrivals", s.arrives)
	mux.HandleFunc("PATCH /api/v1/arrivals/{id}", s.arrivalChange)
	mux.HandleFunc("POST /api/v1/arrivals/{id}/sort", s.arrivalAgain)
	mux.HandleFunc("POST /api/v1/arrivals/{id}/begin", s.arrivalBegins)
	mux.HandleFunc("GET /api/v1/arrivals/{id}/files/{n}", s.arrivalFile)
	mux.HandleFunc("GET /api/v1/arrivals/{id}/files/{n}/held/{line}", s.arrivalHeld)
	mux.HandleFunc("DELETE /api/v1/arrivals/{id}", s.arrivalForget)
	mux.HandleFunc("GET /api/v1/arrivals/along", s.arrivalAlong)
}

// draftFile is what was found in the files, as the first of them. heldFile is the last: the lines that are held back, which are in nothing else.
const (
	draftFile = "what-was-found.json"
	heldFile  = "held-back.json"
)

// Sorters are where somebody sits who sorts for a person.
type Sorters interface {
	Of(person string, now time.Time) []runtime.Seat
	SitDown(where runtime.Seat, briefing string) (board.Sitter, error)
}

type seatsOf struct{ board.AtTheTable }

func (s seatsOf) Of(person string, now time.Time) []runtime.Seat { return s.SeatsOf(person, now) }

func (s *Server) sorters() Sorters {
	if s.Sorters != nil {
		return s.Sorters
	}
	return seatsOf{board.AtTheTable{Runtime: s.rt}}
}

// arrivals are what happens to the drafts at this moment. Each draft has one worker at most.
type arrivals struct {
	mu    sync.Mutex // whoever changes a draft has it, for as long as it takes to read and write it
	works map[string]*arriveWork
	pass  func() // a test ends a beginning here: before each step is noted, and after it
}

func (all *arrivals) passes() {
	if all.pass != nil {
		all.pass()
	}
}

type arriveWork struct {
	What string `json:"what"` // "sorts", "begins"
	Done int    `json:"done"`
	Of   int    `json:"of"`
	Why  string `json:"why,omitempty"` // it stopped
	ends context.CancelFunc
}

func arrivalID(repo string) string {
	sum := sha256.Sum256([]byte("arrival\x00" + strings.ToLower(repo)))
	return "brought-" + hex.EncodeToString(sum[:8])
}

func workOf(person, id string) string { return person + "\x00" + id }

// loads reads a draft, nil when there is none. With texts its files have what stands in them. The caller holds mu.
func (s *Server) loads(person, id string, texts bool) (*arrive.Arrival, error) {
	_, b, err := s.rt.Own().File(person, id, 0)
	if errors.Is(err, own.ErrNotThere) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	a := &arrive.Arrival{Limits: s.rt.Limit}
	if err := json.Unmarshal(b, a); err != nil {
		return nil, err
	}
	for i := range a.Files {
		if !texts {
			break
		}
		_, text, err := s.rt.Own().File(person, id, i+1)
		if err != nil {
			return nil, err
		}
		a.Files[i].Text = string(text)
	}
	if texts && len(a.Files) > 0 {
		_, b, err := s.rt.Own().File(person, id, len(a.Files)+1)
		if err != nil {
			return nil, err
		}
		var held []map[int]string
		if err := json.Unmarshal(b, &held); err != nil {
			return nil, err
		}
		for i := range a.Files {
			if i < len(held) {
				a.Files[i].Held = held[i]
			}
		}
	}
	return a, nil
}

func (s *Server) saves(person, id string, a *arrive.Arrival) error {
	b, err := json.Marshal(a)
	if err != nil {
		return err
	}
	return s.rt.Own().Rewrites(person, id, 0, b)
}

// keepsArrival puts a draft with its files there, in place of the one before. No search finds it, neither that of an agent nor that of the person.
// When they keep it after the beginning, they find it and nobody else.
func (s *Server) keepsArrival(person, id string, a *arrive.Arrival) error {
	b, err := json.Marshal(a)
	if err != nil {
		return err
	}
	t := own.Thing{ID: id, Text: "What you brought along for " + path.Base(a.Repo), Project: a.Repo, Team: path.Base(a.Repo), At: a.At, Only: own.Nobody, Files: []own.File{{Name: draftFile}}}
	if a.Keep && a.State == arrive.Begun {
		t.Only = own.Me
	}
	files := [][]byte{b}
	for _, f := range a.Files {
		t.Files, files = append(t.Files, own.File{Name: f.Name}), append(files, []byte(f.Text))
	}
	if len(a.Files) > 0 {
		held, err := json.Marshal(a.HeldBack())
		if err != nil {
			return err
		}
		t.Files, files = append(t.Files, own.File{Name: heldFile}), append(files, held)
	}
	return s.rt.Own().Holds(person, t, files)
}

// aDraft is one as the page has it.
type aDraft struct {
	ID string `json:"id"`
	*arrive.Arrival
	// These stay here.
	Sorted map[string][]arrive.Mark `json:"sorted,omitempty"`
	Paired map[string][]arrive.Pair `json:"paired,omitempty"`
	Let    map[string]bool          `json:"let,omitempty"`
	Past   map[string]arrive.Kind   `json:"past,omitempty"`
	Key    string                   `json:"key,omitempty"`
	Taking []arrive.Taken           `json:"taking,omitempty"`
	First  []string                 `json:"first"` // the IDs of what comes first
}

func draftOf(id string, a *arrive.Arrival) *aDraft {
	if a == nil {
		return nil
	}
	shown := *a
	shown.Files = slices.Clone(a.Files)
	for i := range shown.Files {
		shown.Files[i].Sums = nil // they are of what is held back too
	}
	d := &aDraft{ID: id, Arrival: &shown, First: []string{}}
	for _, t := range a.First(5) {
		d.First = append(d.First, t.ID)
	}
	return d
}

// refuses answers for what went wrong, and says whether something did.
func (s *Server) refuses(w http.ResponseWriter, err error) bool {
	var refused board.Refusal
	if errors.As(err, &refused) {
		writeJSON(w, refused.Status, map[string]any{"error": refused.Words})
		return true
	}
	return s.noMine(w, err)
}

func bad(w http.ResponseWriter, words string) {
	writeJSON(w, http.StatusBadRequest, map[string]any{"error": words})
}

// aboutRepo is the repository that a request is about.
func (s *Server) aboutRepo(account, address, name string) string {
	if repo := runtime.RepoAddress(address); repo != "" {
		return repo
	}
	if account == string(runtime.GitProviderEmbedded) && name != "" { // one of the built-in server has only a name on the page
		if at, login := s.rt.BuiltInGitAccount(); at != "" {
			user, _, _ := strings.Cut(login, ":")
			return runtime.RepoAddress(strings.TrimRight(at, "/") + "/" + user + "/" + path.Base(name))
		}
	}
	return ""
}

// repoOfArrival is the repository of a draft, "" when this person has none of this name.
func (s *Server) repoOfArrival(person, id string) (string, error) {
	if s.rt == nil || s.rt.Own() == nil {
		return "", nil
	}
	s.arriving.mu.Lock()
	defer s.arriving.mu.Unlock()
	a, err := s.loads(person, id, false)
	if a == nil {
		return "", err
	}
	return a.Repo, err
}

// theBrought is the project of a draft in the records, see deeds.go.
func theBrought(s *Server, r *http.Request, _ func(string) string) string {
	if repo, _ := s.repoOfArrival(s.asks(r), r.PathValue("id")); repo != "" {
		return path.Base(repo)
	}
	return ""
}

// foundHere is what the programs of a terminal keep on this computer for a repository. It is the computer of the first person, and nobody
// else hears of it.
func (s *Server) foundHere(person, repo string) []arrive.Found {
	home := s.HomeOfPerson
	if home == "" {
		home, _ = os.UserHomeDir()
	}
	if person != "" || home == "" {
		return nil
	}
	ours := s.rt.StateDir()
	return arrive.Here(home, func(folder string) bool {
		if folder == ours || strings.HasPrefix(folder, ours+"/") { // the agents of Agenity itself
			return false
		}
		return strings.EqualFold(runtime.RepoAddress(s.rt.GitRemote(folder)), repo)
	})
}

func (s *Server) arrival(w http.ResponseWriter, r *http.Request) {
	if !s.hasMine(w) {
		return
	}
	q, person := r.URL.Query(), s.asks(r)
	repo := s.aboutRepo(q.Get("account"), q.Get("address"), q.Get("name"))
	if repo == "" {
		bad(w, "Which repository is it?")
		return
	}
	id := arrivalID(repo)
	s.arriving.mu.Lock()
	a, err := s.loads(person, id, false)
	work := s.workLocked(person, id)
	s.arriving.mu.Unlock()
	if s.noMine(w, err) {
		return
	}
	switch { // Agenity was started again in the middle of it
	case a == nil || work != nil:
	case a.State == arrive.Reads:
		s.sortsSoon(r.Context(), person, id)
		work = &arriveWork{What: "sorts"}
	case a.State == arrive.Look && a.Taking != nil:
		work = &arriveWork{What: "begins", Why: "Agenity ended in the middle of it. What has found its place stays, and nothing is made twice." + isThere(a)}
	}
	var public *bool // nil when nobody can say it now
	if a != nil {
		public = &a.Public
	} else if is, err := s.isOpen(r.Context(), repo); err == nil {
		public = &is
	}
	type found struct {
		Program string   `json:"program"`
		Files   []string `json:"files"`
	}
	here := []found{}
	if q.Get("here") != "" {
		for _, f := range s.foundHere(person, repo) {
			one := found{Program: f.Program}
			for _, raw := range f.Files {
				one.Files = append(one.Files, arrive.ShownName(raw.Name))
			}
			here = append(here, one)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": id, "repo": repo, "public": public, "arrival": draftOf(id, a), "work": work, "here": here})
}

// isOpen says whether people outside of the project can read a repository. One of the built-in server is seen only by who has a login there.
func (s *Server) isOpen(ctx context.Context, repo string) (bool, error) {
	if runtime.IsBuiltInGit(repo) {
		return false, nil
	}
	b, err := board.Open(s.rt.StateDir(), repo)
	if err != nil {
		return false, err
	}
	ctx, end := context.WithTimeout(ctx, 20*time.Second)
	defer end()
	return b.IsOpen(ctx)
}

// workLocked is a copy of what happens to a draft now.
func (s *Server) workLocked(person, id string) *arriveWork {
	if is := s.arriving.works[workOf(person, id)]; is != nil {
		one := *is
		return &one
	}
	return nil
}

// arrives takes files in, and begins to sort them.
func (s *Server) arrives(w http.ResponseWriter, r *http.Request) {
	if !s.hasMine(w) {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, arrive.MostBytes+(4<<20))
	raws, says, why := filesIn(r)
	if why != "" {
		bad(w, why)
		return
	}
	q, person := r.URL.Query(), s.asks(r) // whose repository it is was asked with these words, see broughtFrom
	repo := s.aboutRepo(q.Get("account"), q.Get("address"), q.Get("name"))
	if repo == "" {
		bad(w, "Which repository is it?")
		return
	}
	if programs := says["here"]; len(programs) > 0 {
		for _, f := range s.foundHere(person, repo) {
			if slices.Contains(programs, f.Program) {
				raws = append(raws, f.Files...)
			}
		}
	}
	files, left := arrive.TakeIn(r.Context(), s.pdfsAt(repo), raws)
	if len(files) == 0 {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"error": "There is no text among these files that can be read.", "left": left})
		return
	}
	public, err := s.isOpen(r.Context(), repo)
	if s.refuses(w, err) {
		return
	}
	rules, err := s.rulesOf(r.Context(), repo, "")
	if s.refuses(w, err) {
		return
	}
	for _, name := range arrive.RuleFiles {
		if text := rules[name]; text != "" {
			theirs, _ := arrive.TakeIn(r.Context(), nil, []arrive.Raw{{Name: name, From: arrive.InRepository, Content: []byte(text)}})
			for _, f := range theirs {
				f.Name = "in the repository: " + name
				files = append(files, f)
			}
		}
	}
	id := arrivalID(repo)
	s.arriving.mu.Lock()
	defer s.arriving.mu.Unlock()
	if is := s.workLocked(person, id); is != nil && is.What == "begins" && is.Why == "" {
		writeJSON(w, http.StatusConflict, map[string]any{"error": "What you brought before finds its place at this moment. Bring the rest when that is done."})
		return
	}
	a, err := s.loads(person, id, true)
	if s.noMine(w, err) {
		return
	}
	if a == nil {
		a = &arrive.Arrival{Repo: repo, Key: rand.Text(), Limits: s.rt.Limit}
	}
	a.OpenTo(public)
	a.Brings(files, left, time.Now().UTC())
	if s.noMine(w, s.keepsArrival(person, id, a)) {
		return
	}
	s.sortsSoonLocked(r.Context(), person, id)
	writeJSON(w, http.StatusOK, map[string]any{"id": id, "repo": repo, "arrival": draftOf(id, a), "work": s.workLocked(person, id), "here": []any{}})
}

// filesIn reads what a page sends: the files, and the words beside them by their names. All of it stays in memory, because these texts lie nowhere in the
// clear. The reader of Go for a whole form takes a thousand files and calls more of them too large.
func filesIn(r *http.Request) (raws []arrive.Raw, says map[string][]string, why string) {
	const mostParts = 5000
	parts, err := r.MultipartReader()
	if err != nil {
		return nil, nil, "This could not be read."
	}
	large := fmt.Sprintf("Together these files are too large. Bring at most %d MB at once: the notes, without the code and without pictures.", arrive.MostBytes>>20)
	says = map[string][]string{}
	for n := 0; ; n++ {
		p, err := parts.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		var limit *http.MaxBytesError
		if errors.As(err, &limit) {
			return nil, nil, large
		} else if err != nil {
			return nil, nil, "Not all of it arrived. Try it once more."
		}
		if n == mostParts {
			return nil, nil, fmt.Sprintf("These are more than %d files. Bring the folder with the notes, without the one with the code.", mostParts)
		}
		content, err := io.ReadAll(p)
		if errors.As(err, &limit) {
			return nil, nil, large
		} else if err != nil {
			return nil, nil, "Not all of it arrived. Try it once more."
		}
		if p.FormName() == "files" {
			raws = append(raws, arrive.Raw{Name: p.FileName(), Content: content})
		} else {
			says[p.FormName()] = append(says[p.FormName()], string(content))
		}
	}
	var about []struct {
		Name       string    `json:"name"` // with its folders
		Changed    time.Time `json:"changed"`
		Everywhere bool      `json:"everywhere"`
	}
	_ = json.Unmarshal([]byte(strings.Join(says["about"], "")), &about)
	for i := range min(len(raws), len(about)) {
		raws[i].Name, raws[i].Changed, raws[i].Everywhere = about[i].Name, about[i].Changed, about[i].Everywhere
	}
	return raws, says, ""
}

// rulesOf are the files of rules that a repository has on a branch, "" for the main one.
func (s *Server) rulesOf(ctx context.Context, repo, branch string) (map[string]string, error) {
	b, err := board.Open(s.rt.StateDir(), repo)
	if err != nil {
		return nil, err
	}
	all := map[string]string{}
	for _, name := range arrive.RuleFiles {
		text, is, err := b.Text(ctx, name, branch)
		if err != nil {
			return nil, err
		}
		if is && strings.TrimSpace(text) != "" {
			all[name] = text
		}
	}
	return all, nil
}

func (s *Server) arrivalAgain(w http.ResponseWriter, r *http.Request) {
	if !s.hasMine(w) {
		return
	}
	s.sortsSoon(r.Context(), s.asks(r), r.PathValue("id"))
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) sortsSoon(ctx context.Context, person, id string) {
	s.arriving.mu.Lock()
	defer s.arriving.mu.Unlock()
	s.sortsSoonLocked(ctx, person, id)
}

// sortsSoonLocked lets somebody sort. When one does already, that one ends first: what it has done is kept.
func (s *Server) sortsSoonLocked(ctx context.Context, person, id string) {
	if s.arriving.works == nil {
		s.arriving.works = map[string]*arriveWork{}
	}
	key := workOf(person, id)
	if is := s.arriving.works[key]; is != nil && is.What == "begins" && is.Why == "" {
		return
	} else if is != nil {
		is.ends()
	}
	ctx, ends := context.WithCancel(context.WithoutCancel(ctx)) // the page may go away meanwhile
	work := &arriveWork{What: "sorts", ends: ends}
	s.arriving.works[key] = work
	go func() {
		defer ends()
		err := s.sortsArrival(ctx, person, id, work)
		s.arriving.mu.Lock()
		defer s.arriving.mu.Unlock()
		if s.arriving.works[key] != work {
			return // another one does it
		}
		if err == nil {
			delete(s.arriving.works, key)
			return
		}
		fmt.Fprintf(os.Stderr, "[arrive] the notes could not be sorted: %v\n", err)
		work.Why = sortingStopped(err)
	}()
}

var errNoSeat = errors.New("no subscription has room")

func sortingStopped(err error) string {
	var refused board.Refusal
	if errors.As(err, &refused) {
		return refused.Words + " What was read is kept."
	}
	if errors.Is(err, errNoSeat) {
		return "No subscription has room now to read your notes. They are kept. Try again later, or connect one more subscription."
	}
	return trouble.Says("Your notes could not be read to the end. What was read is kept.", err)
}

const (
	sortTime   = 5 * time.Minute // for one answer
	mostAtOnce = 2               // questions at the same time
)

// changesDraft reads a draft, does something with it and writes it. It is not there any more when nil comes back.
func (s *Server) changesDraft(person, id string, do func(a *arrive.Arrival) error) (*arrive.Arrival, error) {
	return s.changesWith(person, id, s.saves, do)
}

// changesWith is that with another way to write it: saves for what is known of the texts, keepsArrival where these change too.
func (s *Server) changesWith(person, id string, writes func(person, id string, a *arrive.Arrival) error, do func(a *arrive.Arrival) error) (*arrive.Arrival, error) {
	s.arriving.mu.Lock()
	defer s.arriving.mu.Unlock()
	a, err := s.loads(person, id, true)
	if err != nil || a == nil {
		return nil, err
	}
	if err := do(a); err != nil {
		return nil, err
	}
	return a, writes(person, id, a)
}

// sortsArrival asks for everything that nobody has sorted yet, and then what does not go together. Each answer is kept at once, so
// nothing is sent a second time when it breaks off.
func (s *Server) sortsArrival(ctx context.Context, person, id string, work *arriveWork) error {
	s.arriving.mu.Lock()
	a, err := s.loads(person, id, true)
	s.arriving.mu.Unlock()
	if err != nil || a == nil {
		return err
	}
	packets := a.Packets()
	s.arriving.mu.Lock()
	work.Of = len(packets) + 1
	s.arriving.mu.Unlock()

	todo := make(chan arrive.Packet, len(packets))
	for _, p := range packets {
		todo <- p
	}
	close(todo)
	ctx, stop := context.WithCancelCause(ctx)
	defer stop(nil)
	var all sync.WaitGroup
	for range min(mostAtOnce, len(packets)) {
		all.Go(func() {
			for p := range todo {
				err := s.asksSorter(ctx, person, id, arrive.SortBriefing, p.Ask(), arrive.SortAgain, func(a *arrive.Arrival, answer string) error { return a.Takes(p, answer) })
				if err != nil {
					stop(err)
					return
				}
				s.arriving.mu.Lock()
				work.Done++
				s.arriving.mu.Unlock()
			}
		})
	}
	all.Wait()
	if ctx.Err() != nil {
		return context.Cause(ctx)
	}
	tickets, err := s.ticketsOf(ctx, a.Repo)
	if err != nil { // without them a task that has a ticket would get a second one
		return err
	}
	where, err := s.whereIs(ctx, a.Repo, a.Sums())
	if err != nil { // and what lies in the repository would be written there a second time
		return err
	}
	key, ask := "", ""
	if _, err := s.changesDraft(person, id, func(a *arrive.Arrival) error {
		if ctx.Err() != nil {
			return ctx.Err() // newer files came
		}
		a.LiesIn(where)
		a.Sorts()
		a.Compare(tickets)
		key, ask = a.Pairs()
		return nil
	}); err != nil {
		return err
	}
	if ask != "" {
		err := s.asksSorter(ctx, person, id, arrive.PairBriefing, ask, arrive.PairAgain, func(a *arrive.Arrival, answer string) error { return a.TakesPairs(key, answer) })
		if errors.Is(err, arrive.ErrNoPlaces) { // then nobody has found a contradiction. The person sees all of it anyway
			fmt.Fprintf(os.Stderr, "[arrive] nobody compared the things: %v\n", err)
		} else if err != nil {
			return err
		}
	}
	_, err = s.changesDraft(person, id, func(a *arrive.Arrival) error {
		if ctx.Err() != nil {
			return ctx.Err() // newer files came
		}
		a.Sorts()
		a.Compare(tickets)
		a.State = arrive.Look
		return nil
	})
	return err
}

// asksSorter asks one who sits down for this question alone: the ones before would go along with each next one.
func (s *Server) asksSorter(ctx context.Context, person, id, briefing, ask, again string, takes func(*arrive.Arrival, string) error) error {
	seats, last := s.sorters().Of(person, time.Now()), errNoSeat
	for _, seat := range seats {
		one, err := s.sorters().SitDown(seat, briefing)
		for n := 0; errors.Is(err, runtime.ErrBusy) && n < 60; n++ {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(5 * time.Second):
			}
			one, err = s.sorters().SitDown(seat, briefing)
		}
		if err != nil {
			last = err
			continue
		}
		text := ask
		for range 2 {
			asked, end := context.WithTimeout(ctx, sortTime)
			answer, wrong := one.Ask(asked, text)
			end()
			if err = wrong; err != nil {
				break
			}
			if _, err = s.changesDraft(person, id, func(a *arrive.Arrival) error {
				a.Sent += len(text)
				return takes(a, answer)
			}); !errors.Is(err, arrive.ErrNoPlaces) {
				break
			}
			text = again
		}
		used := one.End()
		if _, no := s.changesDraft(person, id, func(a *arrive.Arrival) error {
			a.Used.Calls, a.Used.In, a.Used.Cached, a.Used.Out = a.Used.Calls+used.Calls, a.Used.In+used.In, a.Used.Cached+used.Cached, a.Used.Out+used.Out
			return nil
		}); no != nil {
			return no
		}
		if err == nil || ctx.Err() != nil {
			return err
		}
		last = err
	}
	return last
}

// whereIs says where files lie in a repository already, by the sums of their contents.
func (s *Server) whereIs(ctx context.Context, repo string, sums []string) (map[string]string, error) {
	if len(sums) == 0 {
		return nil, nil
	}
	b, err := board.Open(s.rt.StateDir(), repo)
	if err != nil {
		return nil, err
	}
	return b.Where(ctx, sums)
}

func (s *Server) ticketsOf(ctx context.Context, repo string) ([]arrive.Ticket, error) {
	b, err := board.Open(s.rt.StateDir(), repo)
	if err != nil {
		return nil, err
	}
	found, _, err := b.List(ctx, "all")
	return asTickets(found), err
}

func asTickets(found []board.Issue) []arrive.Ticket {
	all := make([]arrive.Ticket, len(found))
	for i, one := range found {
		all[i] = arrive.Ticket{Number: one.Number, Title: one.Title, Text: one.Text, Closed: one.Closed}
	}
	return all
}

// arrivalChange is what the person says about one thing or to one question.
func (s *Server) arrivalChange(w http.ResponseWriter, r *http.Request) {
	if !s.hasMine(w) {
		return
	}
	var c struct {
		Thing string   `json:"thing"`
		All   []string `json:"all"` // the same for several
		Ask   string   `json:"ask"`
		Says  string   `json:"says"`
		Let   *struct {
			File int `json:"file"` // its number
			Line int `json:"line"` // 0 is its name
			To   int `json:"to"`   // the last one of several below each other
		} `json:"let"` // a line that is held back comes in
		Sure bool `json:"sure"` // no secret stands in these words, says the person
		arrive.Changes
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&c); err != nil {
		bad(w, "This could not be read.")
		return
	}
	if c.Text != nil && !c.Sure && credential.Could(*c.Text) { // it goes into a ticket or a file that others read
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"error": "These words could hold a password or a key. Others can read them later.", "held": true})
		return
	}
	id, known := r.PathValue("id"), true
	if c.Let != nil {
		s.takesHeld(w, r, id, c.Let.File, c.Let.Line, c.Let.To)
		return
	}
	a, err := s.changesDraft(s.asks(r), id, func(a *arrive.Arrival) error {
		if c.Ask != "" {
			known = a.Answer(c.Ask, c.Says)
			return nil
		}
		for _, one := range append(c.All, c.Thing) {
			if one != "" {
				known = a.Change(one, c.Changes) && known
			}
		}
		return nil
	})
	if s.noMine(w, err) {
		return
	}
	if a == nil || !known {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "This is not there any more. Look at the page again."})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"arrival": draftOf(id, a)})
}

func (s *Server) arrivalFile(w http.ResponseWriter, r *http.Request) {
	if !s.hasMine(w) {
		return
	}
	n, err := strconv.Atoi(r.PathValue("n"))
	if err != nil || n < 0 {
		noFile(w)
		return
	}
	name, content, err := s.rt.Own().File(s.asks(r), r.PathValue("id"), n+1)
	if errors.Is(err, own.ErrNotThere) || err == nil && name == heldFile {
		noFile(w)
		return
	}
	if s.noMine(w, err) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"name": name, "text": string(content)})
}

// arrivalHeld shows one line that is held back, to the person whose notes these are, and nothing else that is.
func (s *Server) arrivalHeld(w http.ResponseWriter, r *http.Request) {
	if !s.hasMine(w) {
		return
	}
	n, no := strconv.Atoi(r.PathValue("n"))
	line, not := strconv.Atoi(r.PathValue("line"))
	s.arriving.mu.Lock()
	a, err := s.loads(s.asks(r), r.PathValue("id"), true)
	s.arriving.mu.Unlock()
	if s.noMine(w, err) {
		return
	}
	if a != nil && no == nil && not == nil && n >= 0 && n < len(a.Files) {
		to, _ := strconv.Atoi(r.URL.Query().Get("to"))
		var texts []string
		for _, one := range a.Files[n].HeldFrom(line, to) {
			texts = append(texts, a.Files[n].Held[one])
		}
		if len(texts) > 0 {
			w.Header().Set("Cache-Control", "no-store")
			writeJSON(w, http.StatusOK, map[string]any{"text": strings.Join(texts, "\n")})
			return
		}
	}
	noFile(w)
}

// takesHeld takes some of them in, and what stands there is read like all else then.
func (s *Server) takesHeld(w http.ResponseWriter, r *http.Request, id string, file, from, to int) {
	person, known := s.asks(r), false
	s.arriving.mu.Lock()
	if is := s.workLocked(person, id); is != nil && is.What == "begins" && is.Why == "" {
		s.arriving.mu.Unlock()
		writeJSON(w, http.StatusConflict, map[string]any{"error": "What you brought finds its place at this moment. Let this in when that is done."})
		return
	}
	s.arriving.mu.Unlock()
	a, err := s.changesWith(person, id, s.keepsArrival, func(a *arrive.Arrival) error {
		if file < 0 || file >= len(a.Files) || !a.LetsIn(a.Files[file].Name, from, to) {
			return own.ErrNotThere
		}
		known = true
		return nil
	})
	if s.noMine(w, err) {
		return
	}
	if a == nil || !known {
		noFile(w)
		return
	}
	s.sortsSoon(r.Context(), person, id)
	s.arriving.mu.Lock()
	work := s.workLocked(person, id)
	s.arriving.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"arrival": draftOf(id, a), "work": work})
}

func (s *Server) arrivalForget(w http.ResponseWriter, r *http.Request) {
	if !s.hasMine(w) {
		return
	}
	person, id := s.asks(r), r.PathValue("id")
	s.arriving.mu.Lock()
	err := s.forgetsLocked(person, id)
	s.arriving.mu.Unlock()
	if !s.noMine(w, err) {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	}
}

// drafts are those of everybody for a repository, or for all when it is "".
func (s *Server) drafts(repo string) (all map[string][]string) {
	all = map[string][]string{}
	if s.rt == nil || s.rt.Own() == nil {
		return all
	}
	for _, person := range s.everybody() {
		things, _ := s.rt.Own().All(person) // one that does not open now stays as it is
		for _, t := range things {
			if t.Kind == own.Kept && t.ID == arrivalID(t.Project) && (repo == "" || strings.EqualFold(t.Project, repo)) {
				all[person] = append(all[person], t.ID)
			}
		}
	}
	return all
}

// agentLeaves notes in the drafts for a repository which project has worked on it. When a project is deleted its agents go first, and then nothing else
// says that any more.
func (s *Server) agentLeaves(name string) {
	is, _ := s.rt.Standing(name)
	repo := s.rt.TicketRepo(is)
	if repo == "" || is.Team == "" {
		return
	}
	for person, ids := range s.drafts(repo) {
		for _, id := range ids {
			if _, err := s.changesDraft(person, id, func(a *arrive.Arrival) error {
				if !slices.Contains(a.Teams, is.Team) {
					a.Teams = append(a.Teams, is.Team)
				}
				return nil
			}); err != nil {
				fmt.Fprintf(os.Stderr, "[arrive] a draft does not know its project: %v\n", err)
			}
		}
	}
}

// projectIsGone forgets what everybody has brought along for a project that was deleted, unless another one works on the same repository.
func (s *Server) projectIsGone(team string) {
	for person, ids := range s.drafts("") {
		for _, id := range ids {
			s.arriving.mu.Lock()
			a, err := s.loads(person, id, false)
			if err == nil && a != nil && slices.Contains(a.Teams, team) && !slices.ContainsFunc(s.rt.TicketRepos(), func(is string) bool { return strings.EqualFold(is, a.Repo) }) {
				if err = s.forgetsLocked(person, id); err == nil { // and what stayed inside, which can name somebody
					if _, err = s.rt.Own().Forget(person, insideID(id)); errors.Is(err, own.ErrNotThere) {
						err = nil
					}
				}
			}
			s.arriving.mu.Unlock()
			if err != nil {
				fmt.Fprintf(os.Stderr, "[arrive] a draft of the project %s stays: %v\n", team, err)
			}
		}
	}
}

func (s *Server) forgetsLocked(person, id string) error {
	if is := s.arriving.works[workOf(person, id)]; is != nil && is.ends != nil {
		is.ends()
		delete(s.arriving.works, workOf(person, id))
	}
	_, err := s.rt.Own().Forget(person, id)
	return err
}
