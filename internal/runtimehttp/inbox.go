package runtimehttp

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/agenity-org/agenity/internal/board"
	"github.com/agenity-org/agenity/internal/foryou"
	"github.com/agenity-org/agenity/internal/runtime"
	"github.com/agenity-org/agenity/internal/steps"
	"github.com/agenity-org/agenity/internal/trouble"
)

// The Inbox (docs/adr/0065): what is for the person, what they have asked, and what is done. All of it is one list,
// foryou.List, and what a page or a phone shows as a number is counted here and nowhere else.

func (s *Server) inboxRoutes(mux router) {
	mux.HandleFunc("GET /api/v1/inbox", s.inbox)
	mux.HandleFunc("GET /api/v1/inbox/{id}", s.inboxOne)
	mux.HandleFunc("POST /api/v1/inbox/{id}/answer", s.inboxAnswer)
	mux.HandleFunc("POST /api/v1/inbox/{id}/say", s.inboxSay)
	mux.HandleFunc("POST /api/v1/inbox/{id}/read", s.inboxRead)
	mux.HandleFunc("POST /api/v1/inbox/{id}/later", s.inboxLater)
	mux.HandleFunc("GET /api/v1/inbox/tells", s.inboxTells)
	mux.HandleFunc("PUT /api/v1/inbox/tells", s.inboxTells)
	mux.HandleFunc("POST /api/v1/here", s.hasOpen)
}

const (
	inboxPage  = 100      // rows of what is done, or was asked, at once
	inboxFirst = 7        // rows behind the bell and at Home
	mostGiven  = 45 << 20 // bytes of an answer with files, as it comes: they are a third longer on the way
)

// inboxRow is a line of the list, and with inboxMore all of an item.
type inboxRow struct {
	ID      string      `json:"id"`
	Kind    foryou.Kind `json:"kind"`
	Form    foryou.Form `json:"form"`
	Title   string      `json:"title"`
	Says    string      `json:"says,omitempty"` // the beginning of an answer, theirs too
	Project string      `json:"project"`
	From    string      `json:"from"`
	Over    string      `json:"over,omitempty"`
	At      time.Time   `json:"at"` // when it came before them last
	Due     time.Time   `json:"due,omitzero"`
	Later   time.Time   `json:"later,omitzero"`
	Ticket  int         `json:"ticket,omitempty"`
	Unread  bool        `json:"unread,omitempty"`
	Acts    bool        `json:"acts,omitempty"`  // something is wanted from them, and it is open
	Group   string      `json:"group,omitempty"` // waits, time, read or later; "" when it is done
	Holds   *holds      `json:"holds,omitempty"` // what stands still until then
	How     foryou.How  `json:"how,omitempty"`   // how it is over
	Ended   time.Time   `json:"ended,omitzero"`

	// of what they have asked
	To     string      `json:"to,omitempty"`
	State  string      `json:"state,omitempty"` // works, answered, gone
	About  time.Time   `json:"about,omitzero"`  // until when, only where that is measured
	Got    time.Time   `json:"got,omitzero"`    // the agent has read it then
	Step   string      `json:"step,omitempty"`  // what the agent has said last about its work
	On     *onTicket   `json:"on,omitempty"`    // at which ticket it works
	Answer *itsAnswers `json:"answer,omitempty"`

	*inboxMore
}

type holds struct {
	Tickets int `json:"tickets"`
	Points  int `json:"points,omitempty"`
}

type onTicket struct {
	Ticket int    `json:"ticket"`
	Title  string `json:"title,omitempty"`
}

type itsAnswers struct {
	Text   string    `json:"text"`
	At     time.Time `json:"at"`
	Unread bool      `json:"unread,omitempty"`
}

type inboxMore struct {
	Text      string           `json:"text"`
	Question  string           `json:"question,omitempty"` // of an answer: what they had asked or ordered
	Asked     time.Time        `json:"asked,omitzero"`     // and when
	Why       string           `json:"why,omitempty"`
	Meanwhile string           `json:"meanwhile,omitempty"`
	Facts     []foryou.Fact    `json:"facts,omitempty"`
	Lasts     string           `json:"lasts,omitempty"`
	Choices   []string         `json:"choices,omitempty"`
	Number    *foryou.Number   `json:"number,omitempty"`
	Files     []shownThere     `json:"files,omitempty"`
	Opens     []string         `json:"opens,omitempty"`
	Artifact  *foryou.Artifact `json:"artifact,omitempty"`
	Thread    []foryou.Line    `json:"thread,omitempty"`
	Path      []pathStep       `json:"path"`
	Said      string           `json:"said,omitempty"`
	Chose     []string         `json:"chose,omitempty"`
	Did       bool             `json:"did,omitempty"` // what follows from the answer is done
	Trouble   string           `json:"trouble,omitempty"`
	Came      string           `json:"came,omitempty"` // what came of it, where that is more than that it is done
	Kept      string           `json:"kept,omitempty"` // where it is kept, in words, and its address
	Link      string           `json:"link,omitempty"`
	Shown     string           `json:"shown"`          // see foryou.Item.Sign
	Back      bool             `json:"back,omitempty"` // somebody is there whom they can ask back
	Chat      string           `json:"chat,omitempty"` // whose conversation it belongs to
	About     string           `json:"ticket_title,omitempty"`
	Plan      bool             `json:"plan,omitempty"` // it asks whether the plan of that agent may hold, and the page can show that
	Run       string           `json:"run,omitempty"`  // it asks for this run of a step with a key
}

type shownThere struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
	At   string `json:"at"` // its address
}

// pathStep is one step of how something came here. The page has the words.
type pathStep struct {
	What string    `json:"what"` // asked, program, made, you, got, came, read, later, over, done
	Who  string    `json:"who,omitempty"`
	At   time.Time `json:"at"`
}

// inboxCount is what stands in numbers beside the word Inbox.
type inboxCount struct {
	Open     int                 `json:"open"` // the one number: what is wanted from them, and what is new to them
	Asked    int                 `json:"asked"`
	Home     int                 `json:"home"`
	Bell     int                 `json:"bell"`
	Kinds    map[foryou.Kind]int `json:"kinds"`
	Projects map[string]int      `json:"projects"`
	Newest   *inboxRow           `json:"newest,omitempty"` // of what the bell tells, and only while it is new to them
}

// ─── what stands where ───────────────────────────────────────────

// inboxKind is the kind under which something stands in the Inbox, "" for what never does.
func inboxKind(i foryou.Item) foryou.Kind {
	switch i.Kind {
	case foryou.Asked:
		return foryou.Answer
	case foryou.Question, foryou.Approval, foryou.Task, foryou.Answer, foryou.Look, foryou.News:
		return i.Kind
	}
	return ""
}

// group is where an item stands among what is for the person, "" when it does not. Somebody waits, it has time, it is only to read,
// or they have put it off.
func (s *Server) group(i foryou.Item, person string, now time.Time) string {
	switch {
	case i.Talking || inboxKind(i) == "":
		return ""
	case i.Acts() && !i.Open(), i.Kind == foryou.Asked && i.Open():
		return ""
	case i.Acts() && i.Later.After(now):
		return "later"
	case i.Acts():
		if h := s.holdsUp(i); h != nil || i.Over == foryou.ByAsking || !i.Due.IsZero() && i.Due.Before(now) {
			return "waits"
		}
		return "time"
	case i.Kind == foryou.Asked && i.How != foryou.Answered:
		return ""
	case i.ReadBy(person).IsZero():
		return "read"
	}
	return ""
}

// holdsUp is what of the work waits for the answer: the ticket that it is about, while that is open.
func (s *Server) holdsUp(i foryou.Item) *holds {
	if !i.Open() || i.Ticket == 0 || i.Repo == "" || !foryou.Asks(i.Kind) {
		return nil
	}
	is, known := s.Scribe.TicketOf(i.Repo, i.Ticket)
	if !known || is.Closed {
		return nil
	}
	return &holds{Tickets: 1, Points: is.Points}
}

func (s *Server) inboxRowOf(i foryou.Item, person string, now time.Time) inboxRow {
	i = s.asItIsNow(i)
	title, _ := foryou.TitleOf(i)
	row := inboxRow{ID: i.ID, Kind: inboxKind(i), Form: foryou.FormOf(i), Title: title, Project: i.Team, From: i.From, Over: cmp.Or(i.Over, foryou.ByTool), At: i.Asked, Due: i.Due,
		Ticket: i.Ticket, Unread: i.ReadBy(person).IsZero(), Acts: i.Acts() && i.Open(), Group: s.group(i, person, now), Holds: s.holdsUp(i), How: i.How, Ended: i.Ended}
	if i.Later.After(now) {
		row.Later = i.Later
	}
	if i.Acts() && (i.How == foryou.Answered || i.How == foryou.InTheChat) {
		row.Says, _ = foryou.TitleOf(foryou.Item{Text: i.Said})
	}
	if i.Kind != foryou.Asked {
		return row
	}
	row.To, row.State, row.Got = i.From, "works", i.Got
	switch {
	case i.How == foryou.Answered:
		answer, _ := foryou.TitleOf(foryou.Item{Text: i.Said})
		row.State, row.Says = "answered", answer
		row.Answer = &itsAnswers{Text: answer, At: i.Ended, Unread: row.Unread}
	case !i.Open():
		row.State = "gone"
	default:
		row.At, row.Unread = i.At, false
		if pace := s.rt.PaceOf(i.From); pace.Takes > 0 && !pace.Since.IsZero() && pace.Since.Add(pace.Takes).After(now) {
			row.About = pace.Since.Add(pace.Takes)
		}
		if step := s.rt.LastStep(i.From); s.reads(person, step.Private, step.At) {
			row.Step = short(step.Text, 200)
		}
		if is, _ := s.rt.Standing(i.From); len(is.Tickets) > 0 {
			on := is.Tickets[len(is.Tickets)-1]
			row.On = &onTicket{on.Number, s.Scribe.TitleOf(on.Repo, on.Number)}
		}
	}
	return row
}

// inboxOf is what of the list is for whoever asks.
func (s *Server) inboxOf(ctx context.Context) []foryou.Item {
	all := s.rt.ForYou().All(func(i foryou.Item) bool { return inboxKind(i) != "" && s.isFor(ctx, i) })
	for n := range all {
		all[n] = s.asRead(ctx, all[n])
	}
	return all
}

// asRead is an item as it goes to whoever asks, on every way: without the words that they may not read, because the agent that said them has read documents that not
// everybody here may open (docs/adr/0029, 6d). As in the chat they see that there is something, and who reads it.
func (s *Server) asRead(ctx context.Context, i foryou.Item) foryou.Item {
	mine := true
	for n, line := range i.Thread {
		if s.isAmong(ctx, line.Private, line.At) {
			continue
		}
		if mine {
			i.Thread, mine = slices.Clone(i.Thread), false
		}
		words := s.notYours(line.Private, line.At)
		if i.Said == line.Text {
			i.Said = words
		}
		if i.Kind == foryou.Answer && i.Text == line.Text {
			i.Text = words
		}
		i.Thread[n].Text = words
	}
	return i
}

// saidInInbox are the messages that stand in the Inbox of whoever asks. A chat does not count them as well.
func (s *Server) saidInInbox(ctx context.Context) map[string]bool {
	all := map[string]bool{}
	for _, i := range s.inboxOf(ctx) {
		if i.Talking {
			continue
		}
		all[i.ID] = true
		for _, line := range i.Thread {
			all[line.ID] = true
		}
	}
	return all
}

func (s *Server) countsInbox(ctx context.Context, all []foryou.Item, now time.Time) inboxCount {
	person := s.who(ctx)
	n, tells := inboxCount{Kinds: map[foryou.Kind]int{}, Projects: map[string]int{}}, s.rt.ForYou().Tells(person)
	var newest foryou.Item
	for _, i := range all {
		if i.Kind == foryou.Asked && i.Open() {
			n.Asked++
			continue
		}
		if group := s.group(i, person, now); group == "" || group == "later" {
			continue
		}
		kind := inboxKind(i)
		n.Open++
		n.Kinds[kind]++
		n.Projects[i.Team]++
		if tells[kind].Home {
			n.Home++
		}
		if tells[kind].Bell {
			if n.Bell++; i.ReadBy(person).IsZero() && i.Asked.After(newest.Asked) {
				newest = i
			}
		}
	}
	if newest.ID != "" {
		row := s.inboxRowOf(newest, person, now)
		n.Newest = &row
	}
	return n
}

func (s *Server) inbox(w http.ResponseWriter, r *http.Request) {
	if !s.keepsChats(w) {
		return
	}
	q, now, person := r.URL.Query(), time.Now(), s.who(r.Context())
	show, project, kind := cmp.Or(q.Get("show"), "open"), q.Get("project"), foryou.Kind(q.Get("kind"))
	before, _ := time.Parse(time.RFC3339Nano, q.Get("before"))
	all := s.inboxOf(r.Context())
	if q.Has("project") { // the numbers are of that project then, as the rows are
		all = slices.DeleteFunc(all, func(i foryou.Item) bool { return i.Team != project })
	}
	on, tells := q.Get("on"), s.rt.ForYou().Tells(person) // "home" or "bell": only what they want to be told of there
	rows, groups := []inboxRow{}, map[string]int{}
	for _, i := range all {
		if kind != "" && kind != inboxKind(i) {
			continue
		}
		asked, group := i.Kind == foryou.Asked, s.group(i, person, now)
		if show == "asked" != asked && show != "open" || show == "open" && group == "" || show == "done" && (group != "" || i.Talking) {
			continue
		}
		if tell := tells[inboxKind(i)]; on != "" && (group == "later" || on == "home" && !tell.Home || on == "bell" && !tell.Bell) {
			continue
		}
		if group != "" {
			groups[group]++
		}
		row := s.inboxRowOf(i, person, now)
		if show == "asked" {
			row.At = i.At
		}
		rows = append(rows, row)
	}
	at := func(row inboxRow) time.Time { // of what is done: when that was
		if show == "done" && !row.Ended.IsZero() {
			return row.Ended
		}
		return row.At
	}
	more, many := false, len(rows)
	if show == "open" {
		first := func(row inboxRow) int { return slices.Index([]string{"waits", "time", "read", "later"}, row.Group) }
		slices.SortStableFunc(rows, func(a, b inboxRow) int {
			if by := cmp.Compare(first(a), first(b)); by != 0 || a.Group == "later" {
				return cmp.Or(by, a.Later.Compare(b.Later))
			}
			return b.At.Compare(a.At) // read or not: nothing moves away under the hand that has just opened it
		})
		if on != "" { // Home and the bell show the first ones, and "all" says how many there are
			rows = rows[:min(len(rows), inboxFirst)]
		}
	} else {
		if !before.IsZero() {
			rows = slices.DeleteFunc(rows, func(row inboxRow) bool { return !at(row).Before(before) })
		}
		slices.SortStableFunc(rows, func(a, b inboxRow) int { return at(b).Compare(at(a)) })
		if more = len(rows) > inboxPage; more {
			rows = rows[:inboxPage]
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": rows, "more": more, "all": many, "groups": groups, "counts": s.countsInbox(r.Context(), all, now)})
}

// inInbox is the item that a call names, when it is for whoever asks. Else they hear what they would hear if it had never been.
func (s *Server) inInbox(w http.ResponseWriter, r *http.Request) (foryou.Item, bool) {
	if !s.keepsChats(w) {
		return foryou.Item{}, false
	}
	is, known := s.oneFor(r.Context(), r.PathValue("id"))
	if !known || inboxKind(is) == "" {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "This is not there any more."})
		return foryou.Item{}, false
	}
	return is, true
}

func (s *Server) inboxOne(w http.ResponseWriter, r *http.Request) {
	if is, known := s.inInbox(w, r); known {
		writeJSON(w, http.StatusOK, s.inFull(r.Context(), is))
	}
}

func (s *Server) inFull(ctx context.Context, i foryou.Item) inboxRow {
	i = s.asRead(ctx, s.asItIsNow(i))
	row := s.inboxRowOf(i, s.who(ctx), time.Now())
	_, rest := foryou.TitleOf(i)
	m := &inboxMore{Text: rest, Why: i.Why, Meanwhile: i.Meanwhile, Facts: i.Facts, Lasts: i.Lasts, Choices: i.Choices, Number: i.Number, Opens: i.Opens, Artifact: i.Artifact, Thread: i.Thread, Said: i.Said, Chose: i.Chose,
		Did: !i.Did.IsZero(), Trouble: i.Trouble, Came: i.Came, Kept: i.Where, Link: i.Link, Shown: i.Sign(), Chat: s.askedBack(i), About: s.Scribe.TitleOf(i.Repo, i.Ticket), Plan: i.Plan != "", Run: steps.RunIn(i)}
	for n, f := range i.Files {
		m.Files = append(m.Files, shownThere{f.Name, f.Size, fmt.Sprintf("/api/v1/for-you/%s/files/%d", i.ID, n)})
	}
	switch m.Back = m.Chat != ""; i.Kind {
	case foryou.Asked:
		m.Text, m.Question, m.Asked = i.Said, i.Text, i.At
	case foryou.Answer:
		m.Text = i.Text
		if of, err := s.ChannelStore.Message(ctx, i.Of); i.Of != "" && err == nil && of != nil && s.isMine(ctx, of.Person, of.CreatedAt) {
			m.Question, m.Asked = of.Body, of.CreatedAt
		}
	}
	if (i.Kind == foryou.Asked || i.Kind == foryou.Answer) && len(m.Thread) > 0 && !m.Thread[0].Me { // the answer, and below it what was said after it
		m.Text, m.Thread = m.Thread[0].Text, m.Thread[1:]
	}
	m.Path = pathOf(i, s.who(ctx))
	row.inboxMore = m
	return row
}

// pathOf is how something came here, as far as it was noted.
func pathOf(i foryou.Item, person string) []pathStep {
	first := pathStep{"asked", i.From, i.At}
	switch {
	case i.Kind == foryou.Asked:
		first = pathStep{"you", "", i.At}
	case i.Over == foryou.ByAsking:
		first.What = "program"
	case i.By == "":
		first.What = "made"
	}
	all := []pathStep{first}
	add := func(what, who string, at time.Time) {
		if !at.IsZero() {
			all = append(all, pathStep{what, who, at})
		}
	}
	add("got", i.From, i.Got)
	if i.Asked.Sub(i.At) > time.Second && i.Kind != foryou.Asked {
		add("came", "", i.Asked)
	}
	if i.Kind == foryou.Asked {
		add("answered", i.From, i.Ended)
	}
	add("read", "", i.ReadBy(person))
	add("later", "", i.Later)
	if i.Kind != foryou.Asked {
		add("over", string(i.How), i.Ended)
	}
	add("done", "", i.Did)
	slices.SortStableFunc(all[1:], func(a, b pathStep) int { return a.At.Compare(b.At) })
	return all
}

// ─── what the person does ────────────────────────────────────────

// askedBack is who hears what the person says under an item: whoever wrote it, or Agenity itself for its own. "" is nobody.
func (s *Server) askedBack(i foryou.Item) string {
	if i.By == "" && s.rt.HasItself() {
		return runtime.Itself
	}
	if to := s.rt.NameNow(i.By); to != "" {
		return to
	}
	if i.By != "" && i.From == runtime.Itself && s.rt.HasItself() {
		return runtime.Itself
	}
	return ""
}

// givenFile is a file that the person gives with an answer.
type givenFile struct {
	Name string
	Data []byte // base64 on the way
}

// inboxAnswer takes what the person has put into the form of an item. A yes counts once, and for what stood there. Words alone that
// ask something go back to whoever asked, and the item stays open.
func (s *Server) inboxAnswer(w http.ResponseWriter, r *http.Request) {
	var a struct {
		foryou.Given
		Files []givenFile
		ID    string // of the message, when they ask back
		Zone  *int
		By    string
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, mostGiven)).Decode(&a); err != nil {
		words := "The answer is empty, or it cannot be read."
		if big := (*http.MaxBytesError)(nil); errors.As(err, &big) {
			words = "These files are too big. All together can have 30 MB."
		}
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": words})
		return
	}
	if err := s.canBe(r.Context(), fromPage{ID: a.ID, By: a.By}); err != nil {
		notSaid(w, err)
		return
	}
	is, known := s.inInbox(w, r)
	if !known {
		return
	}
	if a.Zone != nil {
		s.rt.PersonIsAt(s.who(r.Context()), *a.Zone)
	}
	r = r.WithContext(context.WithoutCancel(r.Context())) // as in chatWrite
	alone := len(a.Choices) == 0 && a.Number == nil && a.Date == "" && len(a.Files) == 0 && strings.TrimSpace(a.Text) != ""
	if alone && is.How == foryou.Answered && is.Said == strings.TrimSpace(a.Text) { // it has come, and the page has not heard that
		writeJSON(w, http.StatusConflict, map[string]any{"error": over(is), "item": s.inFull(r.Context(), is)})
		return
	}
	if alone && (!is.Open() || !foryou.Asks(is.Kind) || is.Kind == foryou.Approval || !is.Proof && runtime.IsQuestion(a.Text)) {
		s.saysUnder(w, r, is, a.ID, a.Text)
		return
	}
	if !is.Open() {
		writeJSON(w, http.StatusConflict, map[string]any{"error": over(is), "item": s.inFull(r.Context(), is)})
		return
	}
	to := s.rt.NameNow(is.By)
	if to == "" && is.By != "" && is.From != runtime.Itself {
		s.rt.NobodyAsks()
		writeJSON(w, http.StatusGone, map[string]any{"error": "The agent that wrote this is gone."})
		return
	}
	names := []string{}
	for _, f := range a.Files {
		names = append(names, f.Name)
	}
	reply, err := is.Reply(a.Given, names...)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	if reply.Sign == "" { // only a yes has to be for exactly what they saw
		reply.Sign = is.Sign()
	}
	if len(a.Files) > 0 {
		if to == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "Nobody can take a file here. Answer in words."})
			return
		}
		all := make([]runtime.GivenFile, len(a.Files))
		for n, f := range a.Files {
			all[n] = runtime.GivenFile(f)
		}
		lie, err := s.rt.Gives(r.Context(), to, all)
		if err != nil {
			fmt.Fprintf(os.Stderr, "[inbox] files for %s: %v\n", to, err)
			writeJSON(w, http.StatusConflict, map[string]any{"error": err.Error()})
			return
		}
		reply, _ = is.Reply(a.Given, lie...)
		reply.Sign = cmp.Or(reply.Sign, is.Sign())
	}
	is, took := s.rt.ForYou().Says(is.ID, reply, time.Now())
	switch took {
	case foryou.Absent:
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "This is not there any more."})
		return
	case foryou.Over:
		writeJSON(w, http.StatusConflict, map[string]any{"error": over(is), "item": s.inFull(r.Context(), is)})
		return
	case foryou.Another:
		writeJSON(w, http.StatusConflict, map[string]any{"error": "This has changed since you saw it. Look at it once more: nothing was done.", "item": s.inFull(r.Context(), is)})
		return
	}
	s.rt.ForYou().Read(s.who(r.Context()), time.Now(), func(o foryou.Item) bool { return o.ID == is.ID })
	sent, no := s.follows(r.Context(), is, to, reply.Text, func(q foryou.Item, words string) string { return s.answersTo(r.Context(), q) + "\n" + words })
	if no != nil {
		no(w)
		return
	}
	if now, known := s.rt.ForYou().One(is.ID); known {
		is = now
	}
	sent["item"] = s.inFull(r.Context(), is)
	writeJSON(w, http.StatusCreated, sent)
}

// follows does what an answer means that is written down already: it proves a ticket, lets a plan hold, does what was asked for, and
// comes to the agent in the words of body. When it cannot be, the item waits again, and no says why.
func (s *Server) follows(ctx context.Context, is foryou.Item, to, words string, body func(foryou.Item, string) string) (sent map[string]any, no func(http.ResponseWriter)) {
	conflict := func(words string) func(http.ResponseWriter) {
		return func(w http.ResponseWriter) { writeJSON(w, http.StatusConflict, map[string]any{"error": words}) }
	}
	if verdict, passed, seen := board.Verdict(words); is.Proof && verdict {
		if err := s.judges(ctx, is, passed, seen); err != nil {
			s.rt.ForYou().Again(is.ID)
			return nil, func(w http.ResponseWriter) { boardSays(w, err) }
		}
	}
	if err := s.saysToPlan(ctx, is, words); err != nil {
		return nil, conflict("Your answer does not count: " + err.Error() + ".")
	}
	if err := s.saysToChecks(is, words); err != nil {
		return nil, conflict(err.Error())
	}
	if err := s.rt.FollowsFrom(ctx, is); err != nil {
		return nil, conflict("Your answer could not be done: " + strings.TrimSuffix(err.Error(), ".") + ". It waits again.")
	}
	if is.By == "" || to == "" || is.Over == foryou.ByAsking { // Agenity itself has asked, or a program, and it is done now
		s.rt.ForYou().Reached(is.ID)
		if s.transcripts != nil {
			s.transcripts.notify(allTeams)
		}
		return map[string]any{"at": is.Ended}, nil
	}
	id := uuid.NewString()
	s.rt.ForYou().GoesTo(id, is.ID)
	said, err := s.toAgent(ctx, id, to, body(is, words))
	if err != nil {
		s.belongs("", []foryou.Item{is}, err)
		fmt.Fprintf(os.Stderr, "[for-you] an answer to %s: %v\n", to, err)
		return nil, func(w http.ResponseWriter) {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": trouble.Says("The answer could not be kept.", err)})
		}
	}
	s.belongs(said["id"].(string), []foryou.Item{is}, nil)
	return map[string]any{"id": said["id"], "at": said["created_at"], "to": to, "missed": len(said["delivered"].([]string)) == 0, "stopped": s.rt.IsStopped(to)}, nil
}

func (s *Server) inboxSay(w http.ResponseWriter, r *http.Request) {
	var a struct{ Text, ID, By string }
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&a); err != nil || strings.TrimSpace(a.Text) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "The message is empty, or it cannot be read."})
		return
	}
	if err := s.canBe(r.Context(), fromPage{ID: a.ID, By: a.By}); err != nil {
		notSaid(w, err)
		return
	}
	if is, known := s.inInbox(w, r); known {
		s.saysUnder(w, r.WithContext(context.WithoutCancel(r.Context())), is, a.ID, a.Text)
	}
}

// saysUnder brings what the person says under an item to whoever wrote it. The item stays as it is, and what comes back stands under it.
func (s *Server) saysUnder(w http.ResponseWriter, r *http.Request, is foryou.Item, id, text string) {
	ctx := r.Context()
	id, text = cmp.Or(id, uuid.NewString()), strings.TrimSpace(text)
	to := s.askedBack(is)
	if to == "" {
		words := "Nobody is there who could answer that. Say yes or no, or leave it."
		if is.By != "" {
			words = "The agent that wrote this is gone."
		}
		writeJSON(w, http.StatusConflict, map[string]any{"error": words})
		return
	}
	line := foryou.Line{ID: id, Me: true, Text: text, At: time.Now()}
	said, err := s.once(ctx, id, func() (any, error) {
		if was, err := s.saidAlready(ctx, id); err != nil || was != nil {
			return map[string]any{"line": line}, err
		}
		s.rt.ForYou().Wrote(is.ID, line) // before the message: the answer can come at once
		if _, err := s.toAgent(ctx, id, to, s.asksBack(ctx, is)+"\n"+text); err != nil {
			s.rt.ForYou().Unsaid(is.ID, id)
			return nil, err
		}
		return map[string]any{"line": line}, nil
	})
	if err != nil {
		notSaid(w, err)
		return
	}
	if s.transcripts != nil {
		s.transcripts.notify(allTeams)
	}
	if now, known := s.rt.ForYou().One(is.ID); known {
		is = now
	}
	writeJSON(w, http.StatusCreated, map[string]any{"line": said.(map[string]any)["line"], "item": s.inFull(ctx, is)})
}

// asksBack stands over what the person says under an item, so that the agent knows what it is about.
func (s *Server) asksBack(ctx context.Context, is foryou.Item) string {
	title, _ := foryou.TitleOf(is)
	between := "." + s.rt.BetweenYou(s.who(ctx))
	switch {
	case is.By == "":
		b := &strings.Builder{}
		for _, f := range is.Facts {
			fmt.Fprintf(b, " %s: %s.", f.Name, f.Text)
		}
		return about("Asks about what waits in their Inbox", title+". "+is.Text+b.String(), ". Only they can answer that, so do nothing about it: say what they want to know"+between)
	case is.Open() && foryou.Asks(is.Kind):
		return about("Asks back about your question", title, ". That is no answer to it: say what they want to know, and do not ask yours again, because it still waits for them"+between)
	case is.Kind == foryou.Asked:
		return about("Goes on about what they had asked", title, between)
	}
	return about("Says something to", title, between)
}

func (s *Server) inboxRead(w http.ResponseWriter, r *http.Request) {
	is, known := s.inInbox(w, r)
	if !known {
		return
	}
	if s.rt.ForYou().Read(s.who(r.Context()), time.Now(), func(o foryou.Item) bool { return o.ID == is.ID }) && s.transcripts != nil {
		s.transcripts.notify(allTeams)
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) inboxLater(w http.ResponseWriter, r *http.Request) {
	var a struct{ Until string }
	err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&a)
	until := time.Time{}
	if err == nil && a.Until != "" {
		if until, err = time.Parse(time.RFC3339Nano, a.Until); err == nil && !until.After(time.Now()) {
			err = errors.New("it is over")
		}
	}
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "Until when? Give a time that is still to come."})
		return
	}
	is, known := s.inInbox(w, r)
	if !known {
		return
	}
	if !is.Acts() || !is.Open() {
		writeJSON(w, http.StatusConflict, map[string]any{"error": over(is), "item": s.inFull(r.Context(), is)})
		return
	}
	s.rt.ForYou().PutsOff(is.ID, until)
	if s.transcripts != nil {
		s.transcripts.notify(allTeams)
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "later": until})
}

// inboxTells is when to tell the person of something new, by its kind: on Home, with the bell, and with a sound of the phone.
func (s *Server) inboxTells(w http.ResponseWriter, r *http.Request) {
	if !s.keepsChats(w) {
		return
	}
	person := s.who(r.Context())
	if r.Method == http.MethodPut {
		var a map[foryou.Kind]foryou.Tell
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&a); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "This cannot be read."})
			return
		}
		s.rt.ForYou().SetTells(person, a)
		if s.transcripts != nil {
			s.transcripts.notify(allTeams)
		}
	}
	writeJSON(w, http.StatusOK, s.rt.ForYou().Tells(person))
}

// hasOpen notes which conversation a page or phone of the person shows now, see runtime.Here.
func (s *Server) hasOpen(w http.ResponseWriter, r *http.Request) {
	if s.rt == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "Nothing is kept here."})
		return
	}
	var a struct{ With, Page string }
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&a); err != nil || a.Page == "" || len(a.Page) > 80 {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "Say which page it is, and with whom."})
		return
	}
	s.rt.Here(s.who(r.Context()), a.Page, a.With)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
