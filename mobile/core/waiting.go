package core

import (
	"bytes"
	"cmp"
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/agenity-org/agenity/internal/rooms"
)

// Notes is what a phone shows while the app is closed. The calls come one after the other, from
// another thread.
type Notes interface {
	Say(note *Note)
	// Read takes away the note at this place: the person has read or answered it elsewhere.
	Read(place string)
	// Counts says how many answers the person owes, for the icon of the app.
	Counts(questions int)
	// Works is true while the phone must not fall asleep.
	Works(on bool)
	// Keep is what Listen needs the next time, so that nothing is said twice.
	Keep(shown string)
	// Over is said when this phone was removed at Agenity. Nothing comes after it.
	Over(why string)
}

// The pages of the app that a note opens (docs/adr/0089). A test of the app reads them here: each has to be a screen of it.
const (
	opensAgents = "agents"
	opensChat   = "chat/" // and the name of the agent
	opensInbox  = "inbox"
	opensThing  = "inbox/" // and its ID
)

// Note is one of them. What calls the person within a minute stands in one, and the phone rings once.
type Note struct {
	Place    string // the next one with this place comes instead of it
	Title    string
	Text     string
	Rings    bool   // else it only changes what the person has there already
	Opens    string // the page of the app that a tap leads to
	Chat     string // an answer goes to this agent, "" when nothing can be answered here: there are several things in it
	Question string // and to this question of it, "" is the chat itself
	Choices  string // one on each line, the best first
	InApp    bool   // it is answered in the app alone, where all about it stands: it has no choices, and its one button opens the app
}

// Says is the text on a phone that has room for so many choices as buttons: it names the others.
func (n *Note) Says(buttons int) string {
	all := strings.Split(n.Choices, "\n")
	if n.Choices == "" || len(all) <= buttons {
		return n.Text
	}
	return n.Text + "\n\nOr: " + strings.Join(all[buttons:], " · ")
}

// shown is what the person knows already.
type shown struct {
	Since time.Time            `json:"since"`           // by the clock of Agenity; nothing from before is news
	Chats map[string]time.Time `json:"chats,omitempty"` // when each thing was written that was shown, see thing
	Notes []noted              `json:"notes,omitempty"`
	Last  int                  `json:"last,omitempty"` // counts the notes, so that each has a place of its own
}

// noted is a note that lies there, unless the person has wiped it away.
type noted struct {
	Place string    `json:"place"`
	Rang  time.Time `json:"rang"` // by the clock of the phone
	Of    []string  `json:"of"`   // the keys of its things
}

// thing is what calls the person: a question, or a message that they have not read.
type thing struct {
	Note
	key  string // stays the same while it is there: a chat, or a chat and one of its questions
	at   time.Time
	asks bool
	mute bool // the person knows of it another way
}

// Waiting is a phone whose app is closed. It has no line to Agenity, which would keep it awake. It
// waits at the hub for a bell that says nothing, then opens the line for a moment and looks.
type Waiting struct {
	k     kept
	notes Notes
	ctx   context.Context
	stop  context.CancelFunc
	nudge chan struct{}

	one   sync.Mutex // one line at a time: the hub knows this phone by one key
	shown shown

	mu      sync.Mutex
	ends    context.CancelFunc // the waiting at the hub, nil while it does not
	since   time.Time          // when that began, by the clock on the wall: the other one stands still in a phone that sleeps
	answers int                // of the person, on their way
	stale   bool               // they have answered since the last look: the number at the icon is from before that
}

// Listen begins to wait, with what Connect returned, and with what the last one gave to Keep, or "".
func Listen(connection, before string, notes Notes) (*Waiting, error) {
	var k kept
	if json.Unmarshal([]byte(connection), &k) != nil || len(k.Seed) != ed25519.SeedSize || k.Door.As == "" {
		return nil, errors.New("What this phone knows of its Agenity cannot be read. Connect it again.")
	}
	w := &Waiting{k: k, notes: notes, nudge: make(chan struct{}, 1)}
	_ = json.Unmarshal([]byte(before), &w.shown) // else everything unread is news
	w.ctx, w.stop = context.WithCancel(context.Background())
	go w.keep()
	return w, nil
}

// Meet is what Listen does with the chats, for an app that nobody sees and that has its own line all
// the same: the person speaks with it while the screen is off. list is the answer to GET /api/v1/chats.
// With partner they speak right now, so nothing of that one is said. It returns what the next one needs.
func Meet(before, list, partner string, notes Notes) string {
	var is shown
	var got chats
	_ = json.Unmarshal([]byte(before), &is)
	if json.Unmarshal([]byte(list), &got) != nil {
		return before
	}
	return is.says(got, partner, notes)
}

// Since is what to give Listen when the app has just been open: the person has seen the list of the
// chats, and at is when the newest message in it was written, as Agenity has said it.
func Since(before, at string) string {
	var is shown
	_ = json.Unmarshal([]byte(before), &is)
	is.Notes = nil // they went away when the app was opened
	if t, err := time.Parse(time.RFC3339Nano, at); err == nil && t.After(is.Since) {
		is.Since, is.Chats = t, nil
	}
	b, _ := json.Marshal(is)
	return string(b)
}

// Close ends it. Nothing is said after it, but for what is being said.
func (w *Waiting) Close() { w.stop() }

// Nudge is said when the phone has another network (changed), and now and then: a connection that is
// gone does not say so itself.
func (w *Waiting) Nudge(changed bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if !changed && w.ends != nil && time.Now().Round(0).Sub(w.since) < overdue {
		return
	}
	rooms.Fresh()
	select {
	case w.nudge <- struct{}{}:
	default:
	}
	if w.ends != nil {
		w.ends()
	}
}

// overdue is after how long the hub has answered for certain, with a bell or without.
const overdue = 5 * time.Minute

// Answer sends what the person says in a note, to the question that it is about, or else into the chat.
func (w *Waiting) Answer(chat, question, text string) error {
	path, body := reply(chat, question, text)
	w.mu.Lock()
	w.answers++
	if w.ends != nil {
		w.ends() // the hub knows this phone by one key, so it can do one thing at a time
	}
	w.mu.Unlock()
	defer func() {
		w.mu.Lock()
		w.answers, w.stale = w.answers-1, true
		w.mu.Unlock()
	}()
	err := w.with(func(ctx context.Context, client *http.Client) error {
		a, err := ask(ctx, client, http.MethodPost, path, body)
		if err != nil {
			return err
		}
		return taken(a)
	})
	var no errSaid
	if err != nil && !errors.As(err, &no) {
		return errors.New(sentence(err))
	}
	return err
}

// Answer is that of Waiting, over the line that the app has while the person speaks with it and the screen is off.
func (p *Phone) Answer(chat, question, text string) error {
	path, body := reply(chat, question, text)
	a, err := p.Ask(http.MethodPost, path, body)
	if err != nil {
		return err
	}
	return taken(a)
}

// reply is where an answer goes to, and how it is written there.
func reply(chat, question, text string) (path, body string) {
	path, what := "/api/v1/chats/"+url.PathEscape(chat)+"/messages", map[string]any{"body": text}
	if question != "" {
		_, east := time.Now().Zone()
		path, what = "/api/v1/for-you/"+url.PathEscape(question)+"/answer", map[string]any{"text": text, "zone": east / 60}
	}
	b, _ := json.Marshal(what)
	return path, string(b)
}

func taken(a *Answer) error {
	if a.Status/100 == 2 {
		return nil
	}
	var said struct{ Error string }
	_ = json.Unmarshal(a.Body, &said)
	return errSaid(cmp.Or(said.Error, "Agenity did not take it."))
}

// errSaid is a no of Agenity, in its own words.
type errSaid string

func (e errSaid) Error() string { return string(e) }

// with opens the line for one thing. After Close it still ends what the person has begun.
func (w *Waiting) with(do func(context.Context, *http.Client) error) error {
	w.one.Lock()
	defer w.one.Unlock()
	w.notes.Works(true)
	defer w.notes.Works(false)
	ctx, cancel := context.WithTimeout(context.WithoutCancel(w.ctx), 45*time.Second)
	defer cancel()
	visit, err := call(ctx, w.k)
	if err != nil {
		return err
	}
	defer visit.Close()
	client := over(visit)
	defer client.CloseIdleConnections()
	return do(ctx, client)
}

// The pauses after a no. The way that a phone has at night can be gone for hours.
var rests = []time.Duration{2 * time.Second, 10 * time.Second, 30 * time.Second, time.Minute, 5 * time.Minute, 15 * time.Minute}

func (w *Waiting) keep() {
	look := true // the bell may have rung before
	for fails := 0; w.ctx.Err() == nil; {
		var err error
		if look {
			if err = w.look(); err == nil {
				look = false
			}
		} else {
			began := time.Now()
			if look, err = w.rung(); err == nil && !look && time.Since(began) < 10*time.Second {
				err = errors.New("the hub does not let this phone wait") // else it would ask again and again
			}
		}
		switch {
		case w.ctx.Err() != nil:
			return
		case err == nil:
			fails = 0
			continue
		case out(err):
			w.notes.Over(sentence(err))
			return
		}
		look = true // nobody knows what came meanwhile
		select {
		case <-w.ctx.Done():
			return
		case <-w.nudge:
			fails = 0
		case <-time.After(rests[min(fails, len(rests)-1)]):
			fails++
		}
	}
}

// rung waits for the bell. It does not begin while there is something to see already: an answer of the person may come at any
// moment between the last look and here. An error is a way that broke, also by Nudge.
func (w *Waiting) rung() (bool, error) {
	select { // the other network was there before this began
	case <-w.nudge:
	default:
	}
	ctx, cancel := context.WithCancel(w.ctx)
	defer cancel()
	w.one.Lock()
	defer w.one.Unlock()
	w.mu.Lock()
	if w.answers > 0 || w.stale {
		w.mu.Unlock()
		return true, nil
	}
	w.ends, w.since = cancel, time.Now().Round(0)
	w.mu.Unlock()
	defer func() {
		w.mu.Lock()
		w.ends = nil
		w.mu.Unlock()
	}()
	room := rooms.Room{Hub: strings.TrimPrefix(w.k.Door.To, "hub+"), Name: rooms.Of(w.k.Door.Key), Key: ed25519.NewKeyFromSeed(w.k.Seed)}
	return room.Rung(ctx)
}

// look opens the line, and says what is new.
func (w *Waiting) look() error {
	var got chats
	err := w.with(func(ctx context.Context, client *http.Client) error {
		w.mu.Lock()
		w.stale = false
		w.mu.Unlock()
		a, err := ask(ctx, client, http.MethodGet, "/api/v1/chats", "")
		if err != nil {
			return err
		}
		if a.Status != http.StatusOK || json.NewDecoder(bytes.NewReader(a.Body)).Decode(&got) != nil {
			return errors.New("the chats cannot be read")
		}
		return nil
	})
	if err != nil || w.ctx.Err() != nil {
		return err
	}
	w.notes.Keep(w.shown.says(got, "", w.notes))
	return nil
}

// says shows what is new in the chats, and returns what to keep.
func (is *shown) says(got chats, partner string, notes Notes) string {
	say, gone := is.meets(got.call(partner), time.Now())
	for _, place := range gone {
		notes.Read(place)
	}
	if got.Inbox != nil { // before the notes: on some phones they carry it to the icon
		notes.Counts(got.Inbox.Open)
	} else if got.ForYou != nil {
		notes.Counts(*got.ForYou + len(got.Approvals))
	}
	for _, n := range say {
		notes.Say(&n)
	}
	b, _ := json.Marshal(is)
	return string(b)
}

// chats is what a closed phone reads of GET /api/v1/chats.
type chats struct {
	ForYou *int                `json:"for_you"` // nil from an Agenity before there were kinds of messages
	Inbox  *struct{ Open int } // nil from an Agenity before it had one
	// Approvals are what waits for a yes. A person reads all about it before they give one, so a note only says that it waits.
	Approvals []struct {
		ID, Title, From, Team string
		At                    time.Time
	}
	Chats []struct {
		Name, Team   string
		Lead, Itself bool
		Through      bool // Agenity itself tells the person of it, so it is not said twice
		Unread       int
		Last         struct {
			ByPerson bool `json:"by_person"`
			Text     string
			Kind     string
			At       time.Time
		}
		Open []struct { // its questions
			ID, Text string
			Choices  []string
			Asked    time.Time
		}
		Calls *struct { // the newest of its open questions, or an unread answer: only that is worth a note
			ID       string // in the Inbox. An Agenity from before says none
			Text     string
			At       time.Time
			Question bool
		}
	}
}

// unnamed is a lead to whom nobody gave a name. It is called what it is, by the same rule as in web/src/words/home.js.
var unnamed = regexp.MustCompile(`(^|-)lead(-\d+)?$`)

// youDecide is an answer to every question. Agenity knows these words (web/src/words/home.js).
const youDecide = "You decide"

// call are the things that call the person, each by itself. What the partner says they hear.
func (got chats) call(partner string) (all []thing) {
	leads := map[string]bool{}
	for _, c := range got.Chats {
		leads[c.Name] = c.Lead
	}
	called := func(name string) string {
		if leads[name] && unnamed.MatchString(name) {
			return "Tech Lead"
		}
		return name
	}
	// What waits for the person has a place of its own in the Inbox, with all about it. An Agenity from before has no such place, and the
	// app shows there what waits.
	place := func(id string) string {
		if got.Inbox == nil || id == "" {
			return opensInbox
		}
		return opensThing + url.PathEscape(id)
	}
	for _, a := range got.Approvals {
		title := called(a.From)
		if a.Team != "" {
			title += " · " + a.Team
		}
		all = append(all, thing{Note{Title: title, Text: a.Title, Opens: place(a.ID), Chat: a.From, Question: a.ID, InApp: true}, "approval/" + a.ID, a.At, true, false})
	}
	for _, c := range got.Chats {
		title := called(c.Name)
		if !c.Itself && c.Team != "" {
			title += " · " + c.Team
		}
		inChat := opensChat + url.PathEscape(c.Name)
		is := func(key, question, text, opens string, choices []string, at time.Time, asks, mute bool) {
			all = append(all, thing{Note{Title: title, Text: text, Opens: opens, Chat: c.Name, Question: question, Choices: strings.Join(choices, "\n")}, key, at, asks, mute || c.Name == partner})
		}
		switch {
		case got.ForYou == nil && c.Unread > 0 && !c.Last.ByPerson:
			asks, choices := c.Last.Kind == "question", []string(nil)
			if asks {
				choices = []string{"Yes", "No"}
			}
			is(c.Name, "", c.Last.Text, inChat, choices, c.Last.At, asks, c.Through)
		case got.ForYou != nil:
			for _, q := range c.Open {
				choices := slices.DeleteFunc(q.Choices, func(one string) bool { return strings.EqualFold(one, youDecide) })
				is(c.Name+"/"+q.ID, q.ID, q.Text, place(q.ID), append(choices, youDecide), q.Asked, true, false)
			}
			if c.Calls != nil && !c.Calls.Question {
				opens := inChat
				if got.Inbox != nil {
					opens = place(c.Calls.ID)
				}
				is(c.Name, "", c.Calls.Text, opens, nil, c.Calls.At, false, false)
			}
		}
	}
	return all
}

// together is how long what comes goes into the note that is there.
var together = time.Minute

// meets compares what calls the person now with what they know. It returns the notes to show, and
// the places of those that nobody needs any more.
func (is *shown) meets(now []thing, clock time.Time) (say []Note, gone []string) {
	things, changed, news := map[string]thing{}, map[string]bool{}, []string(nil)
	for _, t := range now {
		things[t.key] = t
		if !t.mute && t.at.After(is.Since) && t.at.After(is.Chats[t.key]) {
			news = append(news, t.key)
		}
	}
	// What is answered, read or asked once more leaves its note.
	left := is.Notes[:0]
	for _, n := range is.Notes {
		before := len(n.Of)
		n.Of = slices.DeleteFunc(n.Of, func(key string) bool { _, there := things[key]; return !there })
		if len(n.Of) == 0 { // the person is done with it, so what comes now rings anew
			gone = append(gone, n.Place)
			continue
		}
		n.Of = slices.DeleteFunc(n.Of, func(key string) bool { return slices.Contains(news, key) })
		changed[n.Place] = len(n.Of) != before
		left = append(left, n)
	}
	is.Notes = left
	rings := ""
	if len(news) > 0 {
		last := len(is.Notes) - 1
		if last < 0 || clock.Before(is.Notes[last].Rang) || clock.Sub(is.Notes[last].Rang) >= together {
			is.Last++
			rings = "n" + strconv.Itoa(is.Last)
			is.Notes = append(is.Notes, noted{Place: rings, Rang: clock})
			last++
		}
		is.Notes[last].Of = append(is.Notes[last].Of, news...)
		changed[is.Notes[last].Place] = true
	}
	for _, n := range is.Notes {
		switch {
		case !changed[n.Place]:
		case len(n.Of) == 0:
			gone = append(gone, n.Place)
		default:
			note := oneOf(n.Of, things)
			note.Place, note.Rings = n.Place, n.Place == rings
			say = append(say, note)
		}
	}
	is.Notes = slices.DeleteFunc(is.Notes, func(n noted) bool { return len(n.Of) == 0 })
	is.Chats = map[string]time.Time{}
	for key, t := range things {
		is.Chats[key] = t.at
	}
	return say, gone
}

// oneOf is the note for these things. Several have no buttons: each needs an answer of its own.
func oneOf(keys []string, things map[string]thing) Note {
	if len(keys) == 1 {
		return things[keys[0]].Note
	}
	asks, opens, lines := 0, opensAgents, make([]string, len(keys))
	for i, key := range keys {
		t := things[key]
		if t.asks {
			asks++
		}
		if strings.HasPrefix(t.Opens, opensInbox) {
			opens = opensInbox
		}
		lines[i] = t.Title + ": " + strings.Join(strings.Fields(t.Text), " ")
	}
	what := "messages"
	if asks == len(keys) {
		what = "questions"
	}
	return Note{Title: strconv.Itoa(len(keys)) + " " + what + " for you", Text: strings.Join(lines, "\n"), Opens: opens}
}
