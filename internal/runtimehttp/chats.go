package runtimehttp

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"

	"github.com/agenity-org/agenity/internal/a2a"
	"github.com/agenity-org/agenity/internal/foryou"
	"github.com/agenity-org/agenity/internal/own"
	"github.com/agenity-org/agenity/internal/persistence"
	"github.com/agenity-org/agenity/internal/runtime"
	"github.com/agenity-org/agenity/internal/trouble"
)

// A chat is the conversation of the person with one agent (docs/adr/0018). It is no store of its
// own: what the two wrote each other stands in the transcript of the team, among what the agents
// write each other there, and a chat shows only its own part of that.

// allTeams is what the stream of the events listens to, so that a page hears of the chats of every
// team without a connection more. No team can have this name.
const allTeams = "/"

type chat struct {
	ID     string    `json:"id,omitempty"` // under which what it did is kept, see history.go. Agenity itself has none here
	Name   string    `json:"name"`
	Team   string    `json:"team"`
	Lead   bool      `json:"lead,omitempty"`
	Last   *lastSaid `json:"last,omitempty"`
	Unread int       `json:"unread"` // of those that isRead counts. It is not the number of the page, see for_you.go

	Open  []foryou.Item `json:"open,omitempty"`  // its questions that wait for the person
	Calls *calling      `json:"calls,omitempty"` // for a phone that lies there

	Itself  bool   `json:"itself,omitempty"`  // it is that with Agenity itself, see itself.go
	Through bool   `json:"through,omitempty"` // Agenity itself tells the person in short what this one writes
	State   string `json:"state,omitempty"`   // "works" while it is at work, "stopped", "ended" when its program ended by itself; and of Agenity itself also "starts" and "off"
	Why     string `json:"why,omitempty"`     // why it is off or has ended
	Needs   string `json:"needs,omitempty"`   // for what it waits until the person does it, see needsOf
	Program string `json:"program,omitempty"` // these three of Agenity itself: on what it runs
	Model   string `json:"model,omitempty"`
	Account string `json:"account,omitempty"`
}

type lastSaid struct {
	ByPerson bool      `json:"by_person,omitempty"`
	Text     string    `json:"text"`
	At       time.Time `json:"at"`
	Kind     string    `json:"kind,omitempty"` // as in chatRow
	By       string    `json:"by,omitempty"`   // as in chatRow
}

// chatRow is a message of a chat, the oldest one first.
type chatRow struct {
	ID       string    `json:"id"`
	ByPerson bool      `json:"by_person,omitempty"`
	By       string    `json:"by,omitempty"` // the name of the person, when somebody else than the reader wrote it
	Body     string    `json:"body"`
	At       time.Time `json:"at"`
	Kind     string    `json:"kind,omitempty"` // as in foryou.Kinds, or an earlier name; "shift", "passed" and "theirs" are lines of the program
	Missed   bool      `json:"missed,omitempty"`
	Later    bool      `json:"later,omitempty"` // and it goes out by itself when the agent runs again
	Repo     string    `json:"repo,omitempty"`  // where #12 leads to

	Answers  string        `json:"answers,omitempty"`   // the message that this one belongs to: of a chat, or the question of an agent
	Item     *foryou.Item  `json:"item,omitempty"`      // what the daemon knows about a question, a decision and so on
	More     []foryou.Item `json:"more,omitempty"`      // the questions that stand on the same card and have no message of their own
	Noted    []own.Thing   `json:"noted,omitempty"`     // what of it holds longer (docs/adr/0042)
	NotNoted bool          `json:"not_noted,omitempty"` // something of it looks like a password or a key, and nobody notes one
	First    *foryou.First `json:"at_once,omitempty"`   // what the person read at once, because the agent was at work

	// Apart: it stands in the Inbox alone. The page leaves it out, and the phone shows it as long as it has no Inbox of its own (docs/adr/0065).
	Apart bool `json:"apart,omitempty"`

	passed bool // Agenity passed it on, with words of its own behind those of the person
	// private is who else reads it when it has words of documents that not everybody may open, else "".
	private string
}

func (s *Server) chatRoutes(mux router) {
	if s.rt != nil {
		s.read.begin(s.rt.StateDir(), time.Now())
		s.rt.OnOwn(runtime.OwnHooks{Said: s.saidTo, Noted: s.newsOfMine})
	}
	mux.HandleFunc("GET /api/v1/chats", s.chats)
	mux.HandleFunc("GET /api/v1/chats/{name}/messages", s.chatMessages)
	mux.HandleFunc("POST /api/v1/chats/{name}/messages", s.chatWrite)
	mux.HandleFunc("POST /api/v1/chats/{name}/read", s.chatRead)
}

// chats are those with every agent that there is, the one with the newest message first.
func (s *Server) chats(w http.ResponseWriter, r *http.Request) {
	if s.keepsChats(w) {
		// git: a link to the built-in Git server leads a person nowhere, so the page opens the same thing itself.
		all := s.chatList(r.Context())
		// for_you is the number of the page, of the phone and of the icon: the questions that are open, and nothing else.
		counts := s.countsInbox(r.Context(), s.inboxOf(r.Context()), time.Now())
		writeJSON(w, http.StatusOK, map[string]any{"inbox": counts, "chats": all, "git": s.rt.BuiltInGit(), "talks": s.talks.of(s.who(r.Context())),
			"approvals": s.approvals(r.Context(), nil), "for_you": len(s.waiting(r.Context(), foryou.Question, nil)), "to_look_at": len(s.waiting(r.Context(), foryou.Look, nil))})
	}
}

func (s *Server) chatList(ctx context.Context) []chat {
	tasks, who := s.readSent(ctx), s.who(ctx)
	read := s.readBy(who)
	teams := map[string][]transcriptRow{}
	all, names := []chat{}, s.allAgents()
	if s.rt.HasItself() {
		names = append(names, runtime.Itself)
	}
	running, waiting := s.rt.Agents()
	runs, needs := map[string]*runtime.SessionInfo{}, map[string]string{}
	for _, is := range running {
		runs[is.Name] = is
	}
	for _, is := range slices.Concat(waiting, running) {
		needs[is.Name] = s.needsOf(ctx, is)
	}
	asks := map[string][]foryou.Item{}
	for _, q := range s.waiting(ctx, foryou.Question, nil) {
		asks[q.From] = append(asks[q.From], q)
	}
	calls, inbox, apart := s.calls(ctx), s.saidInInbox(ctx), s.rt.ForYou().Apart()
	for _, name := range names {
		is, known := s.chatPartner(ctx, name)
		if !known {
			continue
		}
		rows, had := teams[is.Team]
		if !had {
			rows = s.collectTranscriptRows(ctx, s.channelOf(ctx, is.Team), is.Team, tasks)
			teams[is.Team] = rows
		}
		c := chat{ID: is.ID(), Name: name, Team: is.Team, Lead: is.Team != "" && s.resolveTeamLead(is.Team) == name, Itself: name == runtime.Itself, Through: s.rt.ToldThroughItself(name, who), Open: asks[name]}
		if c.Itself {
			c.Team, c.Lead = name, false
			c.Program, c.Model, c.Account = s.rt.ItselfOn(who)
			c.State, c.Why = s.itselfState(who)
		} else if c.Why, _ = s.rt.Ended(name); s.rt.IsStopped(name) {
			c.State = "stopped"
		} else if c.Why != "" {
			c.State = "ended"
		} else if atWork(runs[name]) {
			c.State = "works"
		}
		c.Needs = needs[name]
		seen := read.until(s.rt.StateDir(), name)
		for _, m := range s.linked(ctx, chatWith(rows, name, c.Lead), apart) {
			if ofTheProgram(m) || m.Apart {
				continue
			}
			c.Last = &lastSaid{m.ByPerson, beginning(m.Body), m.At, m.Kind, m.By}
			if m.ByPerson || !m.At.After(seen) {
				continue
			}
			if (isRead(m.Kind) || c.Itself) && !inbox[m.ID] {
				c.Unread++
			}
		}
		c.Calls = calls[name]
		all = append(all, c)
	}
	slices.SortStableFunc(all, func(a, b chat) int {
		at := func(c chat) time.Time {
			if c.Last == nil {
				return time.Time{}
			}
			return c.Last.At
		}
		return cmp.Or(at(b).Compare(at(a)), cmp.Compare(a.Name, b.Name))
	})
	return all
}

// atWork is an agent whose screen has just moved, but none whose model is refused: that one only prints so. The page
// draws the line at the same place.
func atWork(is *runtime.SessionInfo) bool {
	return is != nil && !is.Exited && is.Halt == nil && is.Bytes5m > 0 && is.IdleSeconds < 6
}

func (s *Server) chatMessages(w http.ResponseWriter, r *http.Request) {
	name, team, ok := s.chatOf(w, r)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"messages": s.chatRows(r.Context(), name, team), "off": s.offTheRecord(r.Context())})
}

// chatRows are the messages between the person and one agent.
func (s *Server) chatRows(ctx context.Context, name, team string) []chatRow {
	return s.chatRowsOf(ctx, name, team, s.readSent(ctx))
}

func (s *Server) chatRowsOf(ctx context.Context, name, team string, tasks sent) []chatRow {
	rows := s.collectTranscriptRows(ctx, s.channelOf(ctx, team), team, tasks)
	all := s.noted(ctx, s.linked(ctx, chatWith(rows, name, team != "" && s.resolveTeamLead(team) == name), s.rt.ForYou().Apart()))
	if _, since := s.rt.Ended(name); !since.IsZero() {
		for i := range all {
			all[i].Later = all[i].Missed && !all[i].At.Before(since)
		}
	}
	return all
}

// chatPartner is what an agent is with which the person can talk, one in a project that they are in. Agenity itself is there also
// when it does not run now, and each person has their own conversation with it.
func (s *Server) chatPartner(ctx context.Context, name string) (runtime.Standing, bool) {
	if name == runtime.Itself && s.rt.HasItself() {
		return runtime.Standing{Team: runtime.ItselfTeam(s.who(ctx))}, true
	}
	if !s.seesAgent(ctx, name) {
		return runtime.Standing{}, false
	}
	return s.rt.Standing(name)
}

// chatWrite sends a message of the person to this one agent. A name in its text is only a word.
func (s *Server) chatWrite(w http.ResponseWriter, r *http.Request) {
	name, team, ok := s.chatOf(w, r)
	if !ok {
		return
	}
	var a struct {
		fromPage
		Body    string
		Zone    *int      // how many minutes the clock of the person is ahead of UTC
		Answers *[]string // the IDs of the questions that this answers, see answers
		Place   *onPage   // what they had in front of them
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&a); err != nil || strings.TrimSpace(a.Body) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "The message is empty, or it cannot be read."})
		return
	}
	if err := s.canBe(r.Context(), a.fromPage); err != nil {
		notSaid(w, err)
		return
	}
	// The page can go away in the middle, and a message is not kept without being delivered.
	ctx := context.WithoutCancel(r.Context())
	if a.Zone != nil {
		s.rt.PersonIsAt(s.who(ctx), *a.Zone)
	}
	status := http.StatusCreated
	says, err := s.once(ctx, a.ID, func() (any, error) {
		was, err := s.saidAlready(ctx, a.ID)
		if err != nil {
			return nil, err
		}
		if was != nil {
			status = http.StatusOK
			return s.cameBefore(ctx, name, team, was), nil
		}
		return s.writes(s.withPlace(ctx, name, a.Place), a.ID, name, team, strings.TrimSpace(a.Body), a.Answers)
	})
	if err != nil {
		notSaid(w, err)
		return
	}
	writeJSON(w, status, says)
}

// cameBefore is what the page hears of a message that is there already: what it would have heard the first time.
func (s *Server) cameBefore(ctx context.Context, name, team string, was *persistence.ChannelMessage) map[string]any {
	missed, answered := false, []string{}
	for _, m := range s.chatRows(ctx, name, team) {
		missed = missed || m.ID == was.ID && m.Missed
	}
	if q := s.rt.ForYou().To(was.ID); q != "" {
		answered = append(answered, q)
	}
	return map[string]any{"id": was.ID, "at": was.CreatedAt, "missed": missed, "stopped": s.rt.IsStopped(name), "answered": answered}
}

// writes keeps the message and delivers it. id is "" when the page has made none.
func (s *Server) writes(ctx context.Context, id, name, team, body string, answers *[]string) (map[string]any, error) {
	private := s.isAnAnswer(ctx, name, answers) // before answers, which ends what was asked
	ended := s.answers(ctx, name, answers, body)
	answered, over := []string{}, ""
	for _, q := range ended {
		answered = append(answered, q.ID)
		over += s.answersTo(ctx, q)
	}
	if answers != nil && over != "" { // else it is only likely, and the agent sees for itself
		body = over + "\n" + body
	}
	busy := s.isBusy(name)
	ch, err := channelOfAnswer(ctx, s.rt, s.ChannelStore, team)
	var said map[string]any
	asks := len(ended) == 0 && runtime.IsQuestion(body)
	if err == nil {
		if id = cmp.Or(id, uuid.NewString()); asks { // before the message, for the answer can come at once
			s.rt.HasAsked(s.who(ctx), name, id, body)
		}
		for _, q := range ended {
			s.rt.ForYou().GoesTo(id, q.ID)
		}
		said, err = s.postTo(ctx, id, ch, team, "operator", body, name, private)
	}
	s.belongs(id, ended, err)
	if err != nil {
		s.rt.ForYou().Forgets(id)
		return nil, fmt.Errorf("to %s: %w", name, err)
	}
	if busy && asks {
		go s.answersFirst(ctx, name, id, body)
	}
	return map[string]any{"id": said["id"], "at": said["created_at"], "missed": len(said["delivered"].([]string)) == 0, "stopped": s.rt.IsStopped(name), "answered": answered}, nil
}

// chatRead notes up to when the person has seen the messages, for every device of theirs.
func (s *Server) chatRead(w http.ResponseWriter, r *http.Request) {
	name, _, ok := s.chatOf(w, r)
	if !ok {
		return
	}
	var a struct{ At time.Time }
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&a); err != nil || a.At.IsZero() {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "Until when? Send the time of the newest message that was seen."})
		return
	}
	moved, err := s.readBy(s.who(r.Context())).mark(s.rt.StateDir(), name, a.At)
	if err != nil {
		fmt.Fprintf(os.Stderr, "[chat] what was read cannot be noted: %v\n", err)
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": trouble.NotKept(err)})
		return
	}
	person := s.who(r.Context()) // an answer that they read there is read
	if read := s.rt.ForYou().Read(person, time.Now(), func(i foryou.Item) bool {
		return inboxKind(i) == foryou.Answer && (i.Kind == foryou.Answer || !i.Open()) && i.Person == person && !i.Asked.After(a.At) && s.asItIsNow(i).From == name
	}); (moved || read) && s.transcripts != nil {
		s.transcripts.notify(allTeams)
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) keepsChats(w http.ResponseWriter) bool {
	if s.ChannelStore != nil && s.rt != nil {
		return true
	}
	writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "Messages are not kept here."})
	return false
}

// chatOf is the agent that a call names, and its team.
func (s *Server) chatOf(w http.ResponseWriter, r *http.Request) (name, team string, ok bool) {
	if !s.keepsChats(w) {
		return "", "", false
	}
	name = r.PathValue("name")
	is, known := s.chatPartner(r.Context(), name)
	if !known {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": fmt.Sprintf("There is no agent with the name %q any more.", name)})
		return "", "", false
	}
	return name, is.Team, true
}

// channelOf is where the messages of a team stand, or those of the agents without one. It makes none.
func (s *Server) channelOf(ctx context.Context, team string) *persistence.Channel {
	if team != "" {
		return s.teamChannel(ctx, team)
	}
	if ch, err := s.ChannelStore.GetByName(ctx, ofNoTeam); err == nil && ch != nil {
		return ch
	}
	return &persistence.Channel{Name: ofNoTeam}
}

// chatWith are the rows of a transcript, the newest first, that the person and one agent wrote
// each other. The lead has those too that the person wrote to nobody by name.
func chatWith(rows []transcriptRow, name string, lead bool) []chatRow {
	out, seen := []chatRow{}, map[string]bool{}
	for _, row := range slices.Backward(rows) {
		if seen[row.ID] { // what stands in every Talk
			continue
		}
		seen[row.ID] = true
		m := chatRow{ID: row.ID, Body: row.Body, At: row.CreatedAt, Repo: row.TeamRepoURL}
		switch {
		case row.Author == "operator" || row.Author == "":
			m.ByPerson, m.By = true, row.By
			nobody := lead && row.ReachedNobody && len(row.Mentions) == 0
			if !nobody && !slices.Contains(row.Recipients, name) {
				continue
			}
			m.Missed = nobody || slices.Contains(row.Undelivered, name) || slices.Contains(row.Failed, name)
			m.Body = strings.TrimSpace(strings.TrimPrefix(m.Body, "@"+name+" "))
			_, m.passed = strings.CutSuffix(m.Body, answerRule)
			m.Body = strings.TrimSuffix(strings.TrimSuffix(m.Body, viaRule), answerRule)
			if row.private == anAnswer || row.private == "" && row.By == "" { // else a person has written that line
				m.Body = itsAnswer.ReplaceAllString(m.Body, "")
			}
		case row.Author == name && slices.Equal(row.Recipients, []string{"operator"}):
			if _, kind, is := strings.Cut(row.Kind, "alert:"); is {
				m.Kind = kind
			}
			if m.Kind == string(foryou.Progress) { // it is for the team
				continue
			}
		default:
			continue
		}
		if row.Kind == theirs {
			m.Kind = theirs
		}
		if _, only := a2a.WhoReads(row.private); only {
			m.private = row.private
		}
		out = append(out, m)
	}
	return out
}

// linked adds what the daemon knows about the messages of a chat: which one answers which, and what
// became of a question. The first answer to a message is for whoever has written it, and an item for whom it is.
func (s *Server) linked(ctx context.Context, all []chatRow, apart map[string]bool) []chatRow {
	list, there := s.rt.ForYou(), map[string]bool{}
	for _, m := range all {
		there[strings.TrimPrefix(m.ID, "alert:")] = true
	}
	for i := range all {
		id := strings.TrimPrefix(all[i].ID, "alert:")
		all[i].Apart = apart[id]
		if all[i].Answers = list.To(id); all[i].Kind == theirs {
			continue
		}
		if all[i].ByPerson && all[i].By == "" {
			all[i].First = list.First(id)
		}
		if is, known := s.oneFor(ctx, id); known {
			is = s.asItIsNow(is)
			all[i].Item = &is
			if is.Proof {
				for _, q := range list.All(func(q foryou.Item) bool { return q.With == is.ID && !there[q.ID] && s.isFor(ctx, q) }) {
					all[i].More = append(all[i].More, s.asRead(ctx, s.asItIsNow(q)))
				}
			}
		}
	}
	return all
}

// signs are those of Markdown: a list that shows one line of a message has no use for them.
var signs = regexp.MustCompile("(?m)```[a-z]*|^\\s*(?:#+|[-*+]|>)\\s+|\\*\\*|`")

// beginning is what the list of the chats shows of a message.
func beginning(text string) string {
	text = strings.Join(strings.Fields(signs.ReplaceAllString(text, "")), " ")
	if short := []rune(text); len(short) > 140 {
		return string(short[:140]) + "…"
	}
	return text
}

// readMarks is until when a person has read what each agent wrote. It lies in one small file, which goes with the human, see ReadGoesWith.
type readMarks struct {
	mu    sync.Mutex
	of    string // the person, "" for the first one, who has the file of the versions before
	known int64  // which move of the files it has seen, 0 for none
	kept  struct {
		Since time.Time            `json:"since"` // nothing from before is new
		Until map[string]time.Time `json:"until"`
	}
}

const readFile = "chats-read.json"

func (m *readMarks) file(dir string) string { return readFileOf(dir, m.of) }

func readFileOf(dir, person string) string {
	if person == "" {
		return filepath.Join(dir, readFile)
	}
	return filepath.Join(dir, "chats-read-"+person+".json")
}

// readMoves counts how often such a file has got another name.
var readMoves atomic.Int64

// ReadGoesWith is for when somebody else becomes the first person: what they have read goes with each of the two. from and to are how
// that human was called and is now, "" for the first person.
func ReadGoesWith(dir, from, to string) error {
	err := os.Rename(readFileOf(dir, from), readFileOf(dir, to))
	readMoves.Add(1)
	if errors.Is(err, fs.ErrNotExist) {
		return nil // they have not read anything yet, or it was done before
	}
	return err
}

// readBy are the marks of one person. What was there before they came is not new.
func (s *Server) readBy(person string) *readMarks {
	if person == "" {
		return &s.read
	}
	s.readMu.Lock()
	defer s.readMu.Unlock()
	is := s.readOf[person]
	if is == nil {
		is = &readMarks{of: person}
		if one, known := s.People.Get(person); known {
			is.begin(s.rt.StateDir(), one.Since)
		}
		if s.readOf == nil {
			s.readOf = map[string]*readMarks{}
		}
		s.readOf[person] = is
	}
	return is
}

func (m *readMarks) until(dir, name string) time.Time {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.loadLocked(dir)
	if at := m.kept.Until[name]; at.After(m.kept.Since) {
		return at
	}
	return m.kept.Since
}

// begin sets the first mark: what was there before there were chats is not new.
func (m *readMarks) begin(dir string, at time.Time) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.loadLocked(dir); m.kept.Since.IsZero() {
		m.kept.Since = at.UTC()
		if err := m.saveLocked(dir); err != nil {
			fmt.Fprintf(os.Stderr, "[chat] what was read cannot be noted: %v\n", err)
		}
	}
}

// mark moves the mark on, never back, and says whether it did.
func (m *readMarks) mark(dir, name string, at time.Time) (bool, error) {
	if now := time.Now(); at.After(now) {
		at = now // the clock of a phone
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.loadLocked(dir)
	before, had := m.kept.Until[name]
	if !at.After(before) {
		return false, nil
	}
	m.kept.Until[name] = at.UTC()
	if err := m.saveLocked(dir); err != nil {
		if m.kept.Until[name] = before; !had {
			delete(m.kept.Until, name)
		}
		return false, err
	}
	return true, nil
}

func (m *readMarks) saveLocked(dir string) error {
	b, err := json.Marshal(m.kept)
	if err != nil {
		return err
	}
	path := m.file(dir)
	if err := os.WriteFile(path+".tmp", b, 0o600); err != nil {
		return err
	}
	return os.Rename(path+".tmp", path)
}

func (m *readMarks) loadLocked(dir string) {
	moves := readMoves.Load() + 1
	if m.known == moves {
		return
	}
	m.known, m.kept.Since, m.kept.Until = moves, time.Time{}, nil
	b, err := os.ReadFile(m.file(dir))
	if err == nil {
		err = json.Unmarshal(b, &m.kept)
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		fmt.Fprintf(os.Stderr, "[chat] what was read is not known any more: %v\n", err)
	}
	if m.kept.Until == nil {
		m.kept.Until = map[string]time.Time{}
	}
}
