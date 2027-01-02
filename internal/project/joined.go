package project

import (
	"bytes"
	"cmp"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/agenity-org/agenity/internal/board"
	"github.com/agenity-org/agenity/internal/forge"
	"github.com/agenity-org/agenity/internal/line"
	"github.com/agenity-org/agenity/internal/rooms"
	"github.com/agenity-org/agenity/internal/runtime"
)

// joined is a project that another Agenity leads. What stands here about the others is what
// that one says.
type joined struct {
	joinedFile
	now *joinedNow
}

// joinedFile is what of it is written down.
type joinedFile struct {
	ID    string    `json:"id"`
	Local string    `json:"local"` // its name here
	State string    `json:"state"`
	Since time.Time `json:"since"` // it is in this state
	Team  string    `json:"team,omitempty"`
	Self  bool      `json:"self"` // the agents here take tickets without asking
	Door  line.Door `json:"door"`
	Key   []byte    `json:"key"` // of this Agenity in this project, and nowhere else
	View  View      `json:"view"`
	Why   string    `json:"why,omitempty"` // it is over

	Sent   int64     `json:"sent"`  // the last message from here
	Heard  int64     `json:"heard"` // the last one from there
	Out    []Message `json:"out,omitempty"`
	In     inbox     `json:"in"`
	Wishes []Wish    `json:"wishes,omitempty"`
}

type joinedNow struct {
	ctx     context.Context
	stop    context.CancelFunc
	asking  sync.Mutex // one line at a time before it has joined
	visit   *line.Visit
	client  *http.Client
	trouble string
	rings   bell
	disk    []byte
}

const (
	asked   = "asked" // the person has opened an invitation and not said yes
	isIn    = "in"
	over    = "over"    // the lead has ended it
	leaving = "leaving" // the person has left, and the lead does not know it yet
)

// seen says whether the page shows it.
func (j *joined) seen() bool { return j.State == isIn || j.State == over }

func (j *joined) private() ed25519.PrivateKey { return ed25519.NewKeyFromSeed(j.Key) }

func (j *joined) send(m Message) error {
	if len(j.Out) >= mostWaiting {
		return full(j.View.Lead)
	}
	j.put(m)
	return nil
}

func (j *joined) put(m Message) {
	j.Sent++
	m.N, m.Mine = j.Sent, false
	j.Out = append(j.Out, m)
}

// keepJoinedLocked is keepLedLocked for a project of somebody else.
func (p *Projects) keepJoinedLocked(j *joined) error {
	b, err := p.write(j.ID, kept{Joined: j})
	if err != nil {
		var k kept
		if j.now.disk != nil && json.Unmarshal(j.now.disk, &k) == nil && k.Joined != nil {
			j.joinedFile = k.Joined.joinedFile
		}
		return notKept(err)
	}
	j.now.disk = b
	j.now.rings.ringLocked()
	return nil
}

func (p *Projects) beginJoinedLocked(j *joined) {
	id := j.ID
	j.now = &joinedNow{}
	j.now.ctx, j.now.stop = context.WithCancel(p.ctx)
	j.now.disk, _ = json.Marshal(kept{Joined: j})
	switch {
	case j.State == asked && time.Since(j.Since) > invited:
		p.goLocked(func() { p.forgetJoined(j) })
	case j.State == isIn, j.State == leaving:
		p.goLocked(func() { p.stay(j) })
	}
	if j.State == isIn || j.State == over {
		p.goLocked(func() {
			p.tell(j.now.ctx, id, &j.In, func() (string, string, string, <-chan struct{}) {
				return j.Team, j.Local, j.View.Lead, j.now.rings.waitLocked()
			}, func() error { return p.keepJoinedLocked(j) })
		})
	}
}

func (p *Projects) forgetJoined(j *joined) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.forgetJoinedLocked(j)
}

func (p *Projects) forgetJoinedLocked(j *joined) {
	j.now.stop()
	delete(p.joined, j.ID)
	p.forget(j.ID)
}

func (p *Projects) joinedLocked(id string) (*joined, error) {
	if j := p.joined[id]; j != nil && j.State != leaving {
		return j, nil
	}
	return nil, no(http.StatusNotFound, "There is no such project here (any more).")
}

var errLink = no(http.StatusBadRequest, "This is not an invitation. Copy the whole address, with what stands behind the #.")

func doorOf(link string) (line.Door, error) {
	_, code, is := strings.Cut(strings.TrimSpace(link), "#")
	if !is {
		code = strings.TrimSpace(link)
	}
	b, err := base64.RawURLEncoding.DecodeString(code)
	var d line.Door
	if err != nil || len(b) > 4000 || json.Unmarshal(b, &d) != nil || d.As == "" || d.Token == "" || !strings.HasPrefix(d.Key, "SHA256:") || !strings.HasPrefix(d.To, "hub+") || len(d.As) > 100 {
		return d, errLink
	}
	if rooms.CheckHub(strings.TrimPrefix(d.To, "hub+")) != nil {
		return d, errLink
	}
	return d, nil
}

// CheckInvitation says whether this is the link of an invitation at all. It asks nobody.
func CheckInvitation(link string) error { _, err := doorOf(link); return err }

// Waits says whether the person still has to say yes or no to this invitation.
func (p *Projects) Waits(link string) bool {
	d, err := doorOf(link)
	if err != nil {
		return false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, j := range p.joined {
		if j.Door.Key == d.Key && (j.State == isIn || j.State == leaving) {
			return false
		}
	}
	return true
}

func checkHub(address string) error { return rooms.CheckHub(address) }

// Invited is what the person sees before they say yes.
type Invited struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Repo string `json:"repo"`
	Lead string `json:"lead"`
	Hub  string `json:"hub"`
}

// Look opens an invitation: which project it is, and whose. From then on nobody else can use
// it. Nothing else happens until the person says yes.
func (p *Projects) Look(ctx context.Context, link string) (Invited, error) {
	d, err := doorOf(link)
	if err != nil {
		return Invited{}, err
	}
	p.mu.Lock()
	var j *joined
	for _, l := range p.led {
		if l.now.host.Fingerprint() == d.Key {
			err = no(http.StatusConflict, "This is an invitation to your own project. Send it to somebody else.")
		}
	}
	for _, o := range p.joined {
		switch {
		case o.State == asked && time.Since(o.Since) > invited:
			p.forgetJoinedLocked(o)
		case o.Door.Key != d.Key:
		case o.State == asked && o.Door == d:
			j = o
		case o.State == isIn:
			err = no(http.StatusConflict, "This Agenity is in the project “%s” already.", o.Local)
		}
	}
	first := j == nil
	if err == nil && first {
		if err = p.roomLocked(); err == nil {
			seed := make([]byte, ed25519.SeedSize)
			_, _ = rand.Read(seed)
			j = &joined{joinedFile: joinedFile{ID: newID(), State: asked, Since: time.Now().UTC(), Door: d, Key: seed}}
			p.beginJoinedLocked(j)
			if err = p.keepJoinedLocked(j); err == nil { // before the invitation is used: this key alone has it then
				p.joined[j.ID] = j
			}
		}
	}
	p.mu.Unlock()
	if err != nil {
		return Invited{}, err
	}
	var v View
	if err := p.ask(ctx, j, http.MethodGet, "/project", nil, &v); err != nil {
		if first && errors.Is(err, rooms.ErrNotThere) { // so nobody there has seen the key
			p.forgetJoined(j)
		}
		return Invited{}, p.noInvitation(j, err)
	}
	if v = clean(v); v.Name == "" || v.Repo == "" || v.Lead == "" {
		return Invited{}, errNoProject
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	j.View = v
	return Invited{ID: j.ID, Name: v.Name, Repo: v.Repo, Lead: v.Lead, Hub: strings.TrimPrefix(d.To, "hub+")}, p.keepJoinedLocked(j)
}

var errNoProject = no(http.StatusBadGateway, "The other Agenity does not say which project it is.")

// noInvitation says why somebody cannot come in, and forgets an invitation that is over.
func (p *Projects) noInvitation(j *joined, err error) error {
	text := ""
	var r Refusal
	switch {
	case errors.Is(err, line.ErrUsed):
		text = "Somebody has used this invitation already. Ask for a new one."
	case errors.Is(err, line.ErrLate):
		text = "The time of this invitation is over. Ask for a new one."
	case errors.Is(err, line.ErrNoMore), errors.Is(err, rooms.ErrFarewell), errors.As(err, &r) && r.Status == http.StatusGone:
		text = "This invitation was used, or it was taken back. Ask for a new one."
	case errors.Is(err, line.ErrSomebody):
		return no(http.StatusBadGateway, "Somebody else answers in the place of the Agenity that has invited you. Nothing was sent to them. Ask for a new invitation, over another way.")
	case errors.As(err, &r):
		return err
	case errors.Is(err, rooms.ErrNotThere):
		return no(http.StatusBadGateway, "The Agenity that has invited you is not there at the moment, or the invitation is over. Try again later, or ask.")
	default:
		return no(http.StatusBadGateway, "%s", sentence(err))
	}
	p.forgetJoined(j)
	return no(http.StatusGone, "%s", text)
}

// call opens a line to the Agenity of the lead.
func (p *Projects) call(ctx context.Context, j *joined) (*line.Visit, *http.Client, error) {
	p.mu.Lock()
	door, key := j.Door, j.private()
	p.mu.Unlock()
	room := rooms.Room{Hub: strings.TrimPrefix(door.To, "hub+"), Name: rooms.Of(door.Key), Key: key, Home: p.o.Home, ICE: p.o.ICE}
	visit, err := line.Call(ctx, door, key, func(ctx context.Context) (net.Conn, error) { return room.DialWith(ctx, door.Token) })
	if err != nil {
		return nil, nil, err
	}
	return visit, &http.Client{Transport: &http.Transport{
		DialContext:     func(ctx context.Context, _, _ string) (net.Conn, error) { return visit.Dial(ctx) },
		MaxConnsPerHost: 4,
	}}, nil
}

// ask asks the lead's Agenity one thing before this one has joined.
func (p *Projects) ask(ctx context.Context, j *joined, method, path string, in, out any) error {
	j.now.asking.Lock()
	defer j.now.asking.Unlock()
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	visit, client, err := p.call(ctx, j)
	if err != nil {
		return err
	}
	defer visit.Close()
	defer client.CloseIdleConnections()
	return request(ctx, client, method, path, in, out)
}

// request asks over a line. What the other one says about a no is quoted: it is not a sentence
// of this Agenity.
func request(ctx context.Context, client *http.Client, method, path string, in, out any) error {
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, "http://project"+path, body)
	if err != nil {
		return err
	}
	resp, err := client.Do(req)
	if err != nil {
		return line.ErrBroken
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return line.ErrBroken
	}
	if resp.StatusCode/100 != 2 {
		var s said
		_ = json.Unmarshal(b, &s)
		words := strings.NewReplacer("“", "'", "”", "'").Replace(oneLine(cmp.Or(s.Error, http.StatusText(resp.StatusCode)), 300))
		return Refusal{resp.StatusCode, "The Agenity of the lead says: “" + words + "”"}
	}
	if json.Unmarshal(b, out) != nil {
		return errors.New("the Agenity of the lead answers something that nobody understands")
	}
	return nil
}

// Join says yes. name is what the person is called in the project, and self says whether the
// agents of the team take tickets without asking.
func (p *Projects) Join(ctx context.Context, id, name, team string, self bool) error {
	if err := checkName(name); err != nil {
		return err
	}
	if err := runtime.CheckName(team); err != nil {
		return no(http.StatusBadRequest, "Choose the team whose lead works for the project.")
	}
	p.mu.Lock()
	j, err := p.joinedLocked(id)
	if err == nil && j.State != asked {
		err = no(http.StatusConflict, "This Agenity is in the project already.")
	}
	p.mu.Unlock()
	if err != nil {
		return err
	}
	var v View
	if err := p.ask(ctx, j, http.MethodPost, "/join", joining{Name: name}, &v); err != nil {
		return p.noInvitation(j, err)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if j.State != asked {
		return nil // somebody has clicked twice
	}
	if v = clean(v); v.Name == "" || v.Repo == "" || v.Lead == "" {
		return errNoProject
	}
	if v.Name != j.View.Name || v.Repo != j.View.Repo || v.Lead != j.View.Lead { // the person has said yes to something else
		j.View = v
		if err := p.keepJoinedLocked(j); err != nil {
			return err
		}
		return no(http.StatusConflict, "The invitation is for something else by now: the project “%s” of “%s” with the repository %s. Look at it, and say yes again if you want that one.", v.Name, v.Lead, v.Repo)
	}
	j.Local = p.freeNameLocked(v.Name)
	j.State, j.Since, j.Team, j.Self, j.View, j.Door.Token = isIn, time.Now().UTC(), team, self, v, ""
	j.In.news("%s", j.welcome())
	if err := p.keepJoinedLocked(j); err != nil {
		return err
	}
	p.recordLocked(j.Team, "project_joined", "operator", "this Agenity has joined the project “%s” of %s", j.Local, v.Lead)
	j.now.stop()
	p.beginJoinedLocked(j)
	return nil
}

func (j *joined) welcome() string {
	ask := "Your person wants to be asked first: when you ask for a ticket, they decide."
	if j.Self {
		ask = "Your person lets you take tickets without asking first."
	}
	return fmt.Sprintf("Your person has joined this project, which “%s” leads with another Agenity. Its repository is %s. You write to the lead with agenity.send_to_session to `%s@%s`. The tickets that are free to take have the label %s. You ask for one with agenity.project_ticket and do take, and hand in the work as a pull request with do hand_in. %s",
		j.View.Lead, j.View.Repo, j.View.Lead, j.Local, board.Free, ask)
}

// Choose changes which team works for a project, and whether its agents take tickets
// without asking.
func (p *Projects) Choose(id string, team *string, self *bool) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	j, err := p.joinedLocked(id)
	if err != nil {
		return err
	}
	if team != nil {
		if runtime.CheckName(*team) != nil {
			return no(http.StatusBadRequest, "Choose the team whose lead works for the project.")
		}
		j.Team = *team
	}
	if self != nil {
		j.Self = *self
	}
	return p.keepJoinedLocked(j)
}

// Leave ends the part of this Agenity in a project, or says no to an invitation. It works at
// once, also when the lead is away: that one hears it later.
func (p *Projects) Leave(id string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	j, err := p.joinedLocked(id)
	if err != nil {
		return err
	}
	if j.State == over {
		p.forgetJoinedLocked(j)
		return nil
	}
	was, team := j.State, j.Team
	j.State, j.Since = leaving, time.Now().UTC()
	j.Out, j.In, j.Wishes, j.Team = nil, inbox{Seq: j.In.Seq}, nil, ""
	if err := p.keepJoinedLocked(j); err != nil {
		return err
	}
	if was == asked {
		j.now.stop()
		p.beginJoinedLocked(j)
	} else {
		p.recordLocked(team, "project_left", "operator", "this Agenity has left the project “%s”", j.Local)
	}
	return nil
}

// clean is what another Agenity says about its project, without what cannot be true, and
// without what a page or an agent could take for something else.
func clean(v View) View {
	ok := func(name string) string {
		if checkName(name) != nil {
			return ""
		}
		return name
	}
	v.Name, v.Lead, v.You, v.Repo = ok(v.Name), ok(v.Lead), ok(v.You), runtime.RepoAddress(oneLine(v.Repo, 500))
	people := []Person{}
	for _, one := range v.People[:min(len(v.People), mostMembers+1)] {
		if one.ID = ""; ok(one.Name) != "" {
			people = append(people, one)
		}
	}
	work := []Work{}
	for _, w := range v.Work[:min(len(v.Work), 500)] {
		w.Title, w.Who, w.Commit = oneLine(w.Title, 200), ok(w.Who), oneLine(w.Commit, 64)
		if u, err := url.Parse(w.URL); err != nil || u.Scheme != "https" && u.Scheme != "http" {
			w.URL = ""
		}
		work = append(work, w)
	}
	v.People, v.Work = people, work
	return v
}

func (j *joined) shown() Shown {
	s := Shown{ID: j.ID, State: j.State, Local: j.Local, Team: j.Team, View: j.View, Self: j.Self, Trouble: j.now.trouble, Wishes: j.Wishes, Messages: j.In.shown(), Waiting: len(j.Out), Hub: strings.TrimPrefix(j.Door.To, "hub+")}
	if j.State == over {
		s.Trouble = j.Why
	}
	if j.now.visit == nil { // nobody knows
		s.People = slices.Clone(s.People)
		for i := range s.People {
			s.People[i].Here = s.People[i].You
		}
	}
	return s
}

// The pauses between two tries to reach the lead's Agenity. Tests shorten them.
var (
	firstPause = 2 * time.Second
	mostPause  = 2 * time.Minute
)

// isOver says whether the lead's Agenity itself has said that this one is not in the project.
// That it cannot be reached is not that.
func isOver(err error) bool {
	var r Refusal
	return errors.Is(err, rooms.ErrFarewell) || errors.Is(err, line.ErrNoMore) || errors.As(err, &r) && r.Status == http.StatusGone
}

// stay keeps a line to the lead's Agenity as long as this one is in the project, and says
// goodbye when the person has left.
func (p *Projects) stay(j *joined) {
	pause := firstPause
	for j.now.ctx.Err() == nil {
		visit, client, err := p.call(j.now.ctx, j)
		if err == nil {
			pause = firstPause
			err = p.talk(j, visit, client)
			visit.Close()
			client.CloseIdleConnections()
		}
		p.mu.Lock()
		gone, rings := j.State == leaving, j.now.rings.waitLocked()
		switch {
		case p.closed:
		case gone && (isOver(err) || errors.Is(err, errLeft) || time.Since(j.Since) > keepsGone):
			p.forgetJoinedLocked(j)
		case isOver(err):
			j.State, j.Since, j.Out, j.Wishes = over, time.Now().UTC(), nil, nil
			j.Why = fmt.Sprintf("“%s” has ended the project, or taken this Agenity out of it.", j.View.Lead)
			j.In.news("%s Stop the work for it.", j.Why)
			_ = p.keepJoinedLocked(j)
			p.recordLocked(j.Team, "project_left", j.View.Lead, "this Agenity is not in the project “%s” any more", j.Local)
			p.mu.Unlock()
			return
		case errors.Is(err, rooms.ErrNotThere), errors.Is(err, line.ErrBroken), err == nil:
			j.now.trouble = fmt.Sprintf("The Agenity of “%s” is not there at the moment. What you write waits here until it is.", j.View.Lead)
		case errors.Is(err, line.ErrSomebody):
			j.now.trouble = fmt.Sprintf("Somebody else answers in the place of the Agenity of “%s”. Nothing is sent to them.", j.View.Lead)
		default:
			j.now.trouble = fmt.Sprintf("The Agenity of “%s” cannot be reached at the moment. What you write waits here until it can. %s", j.View.Lead, sentence(err))
		}
		p.mu.Unlock()
		for wait := time.After(pause); wait != nil; {
			select {
			case <-j.now.ctx.Done():
				return
			case <-wait:
				wait = nil
			case <-rings: // the person has left: that is said at once
				p.mu.Lock()
				if rings = j.now.rings.waitLocked(); j.State == leaving && !gone {
					wait = nil
				}
				p.mu.Unlock()
			}
		}
		pause = min(2*pause, mostPause)
	}
}

var errLeft = errors.New("the lead knows that this Agenity has left")

// talk brings what was written here and fetches what is new, until the line ends.
func (p *Projects) talk(j *joined, visit *line.Visit, client *http.Client) error {
	ctx, cancel := context.WithCancel(j.now.ctx)
	defer cancel()
	p.mu.Lock()
	j.now.visit, j.now.client, j.now.trouble = visit, client, ""
	p.mu.Unlock()
	defer func() {
		p.mu.Lock()
		j.now.visit, j.now.client = nil, nil
		p.mu.Unlock()
	}()
	ends := make(chan error, 2)
	var both sync.WaitGroup
	for _, one := range []func(context.Context, *joined, *http.Client) error{p.bring, p.fetchNews} {
		both.Go(func() {
			ends <- one(ctx, j, client)
			cancel()
			visit.Close()
		})
	}
	first := <-ends
	both.Wait()
	second := <-ends
	if (errors.Is(first, line.ErrBroken) || errors.Is(first, context.Canceled)) && !errors.Is(second, context.Canceled) { // that is only the end of the first
		return second
	}
	return first
}

// bring gives the lead's Agenity what was written here, one after the other. Each message
// stays until that one has written it down.
func (p *Projects) bring(ctx context.Context, j *joined, client *http.Client) error {
	for {
		p.mu.Lock()
		gone, rings := j.State == leaving, j.now.rings.waitLocked()
		var m *Message
		if len(j.Out) > 0 {
			first := j.Out[0]
			m = &first
		}
		p.mu.Unlock()
		var err error
		var nothing struct{}
		switch {
		case gone:
			if err = request(ctx, client, http.MethodPost, "/leave", nil, &nothing); err == nil {
				err = errLeft
			}
			return err
		case m == nil:
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-rings:
			}
			continue
		}
		near, cancel := context.WithTimeout(ctx, time.Minute)
		err = request(near, client, http.MethodPost, "/say", m, &nothing)
		cancel()
		var r Refusal
		refused := errors.As(err, &r)
		if refused && (r.Status == http.StatusTooManyRequests || r.Status >= 500) { // it wants it later
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(retell):
			}
			continue
		}
		if err != nil && (!refused || r.Status == http.StatusGone) {
			return err
		}
		p.mu.Lock()
		if j.State != leaving {
			j.Out = slices.DeleteFunc(j.Out, func(o Message) bool { return o.N == m.N })
			if refused {
				j.In.news("A message to “%s” was not taken. %s", oneLine(cmp.Or(m.To, j.View.Lead), 30), r.Words)
			}
			err = p.keepJoinedLocked(j)
		}
		p.mu.Unlock()
		if refused || err == nil {
			continue
		}
		select { // the disk is full: the other one knows this message already when it comes again
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(retell):
		}
	}
}

func (p *Projects) fetchNews(ctx context.Context, j *joined, client *http.Client) error {
	seen := ""
	for {
		p.mu.Lock()
		after, gone := j.Heard, j.State == leaving
		p.mu.Unlock()
		if gone {
			<-ctx.Done()
			return ctx.Err()
		}
		var got fetched
		near, cancel := context.WithTimeout(ctx, newsWaits+30*time.Second)
		err := request(near, client, http.MethodGet, fmt.Sprintf("/news?after=%d&seen=%s", after, url.QueryEscape(seen)), nil, &got)
		cancel()
		var r Refusal
		if errors.As(err, &r) && r.Status != http.StatusGone { // it wants to be asked later
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(retell):
			}
			continue
		}
		if err != nil {
			return err
		}
		full := false
		p.mu.Lock()
		if j.State == isIn && (len(got.Messages) > 0 || got.View != nil) {
			full = j.took(got)
			err = p.keepJoinedLocked(j)
		}
		p.mu.Unlock()
		if err != nil || full {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(retell):
			}
			continue
		}
		seen = got.Seen
	}
}

// took writes down what the lead's Agenity says. A message that is there already is not
// there twice. full says that some are left there for now, because no agent here reads them.
func (j *joined) took(got fetched) (full bool) {
	if got.View != nil {
		v := clean(*got.View)
		v.Name, v.Repo, v.Lead = j.View.Name, j.View.Repo, j.View.Lead // the person has said yes to these
		j.View = v
	}
	for _, m := range got.Messages {
		if m.N <= j.Heard {
			continue
		}
		waits := 0
		for _, o := range j.In.Messages {
			if !o.Told && !o.Mine {
				waits++
			}
		}
		if waits >= 2*mostWaiting {
			return true
		}
		j.Heard = m.N
		if m.Step != nil {
			if text := m.Step.says(); text != "" {
				j.In.newsOf(j.View.Lead, "%s", text)
			}
		} else if checkName(m.From) == nil {
			j.In.add(Message{From: m.From, To: j.View.You, By: oneLine(m.By, 60), Person: oneLine(m.Person, 60), Text: cut(m.Text, mostText), At: time.Now().UTC()})
		}
	}
	return false
}

// inLocked is the project of a writer that somebody else leads.
func (p *Projects) inLocked(w Writer, name string) (*joined, error) {
	var found *joined
	for _, j := range p.joined {
		if j.State != isIn || !w.in(j.Team) || name != "" && j.Local != name {
			continue
		}
		if found != nil {
			return nil, no(http.StatusBadRequest, "You are in more than one project. Say which one with project.")
		}
		found = j
	}
	if found == nil {
		return nil, no(http.StatusNotFound, "That is for a project that another Agenity leads, and you are in no such project.")
	}
	return found, nil
}

// Taken is a ticket that an agent here may work on now.
type Taken struct {
	Number int    `json:"number"`
	Title  string `json:"title"`
	Until  string `json:"until"`
	Asks   bool   `json:"your_person_decides,omitempty"` // the person has to say yes first
	Repo   string `json:"push_to,omitempty"`
	Branch string `json:"branch,omitempty"`
	Into   string `json:"into,omitempty"`
	What   string `json:"what_now"`
}

// Take asks the lead's Agenity for a ticket, or first the person here when they want that.
func (p *Projects) Take(ctx context.Context, w Writer, project string, number int) (Taken, error) {
	if number < 1 {
		return Taken{}, no(http.StatusBadRequest, "Say which ticket, with number.")
	}
	p.mu.Lock()
	j, err := p.inLocked(w, project)
	if err != nil {
		p.mu.Unlock()
		return Taken{}, err
	}
	has := slices.ContainsFunc(j.View.Work, func(o Work) bool { return o.Number == number && o.Who == j.View.You })
	if !j.Self && !w.person() && !has {
		defer p.mu.Unlock()
		if !slices.ContainsFunc(j.Wishes, func(o Wish) bool { return o.Number == number }) {
			if len(j.Wishes) >= mostWishes {
				return Taken{}, no(http.StatusTooManyRequests, "Your person has %d tickets to decide about already.", len(j.Wishes))
			}
			j.Wishes = append(j.Wishes, Wish{Number: number, Agent: w.Agent, At: time.Now().UTC()})
			if err := p.keepJoinedLocked(j); err != nil {
				return Taken{}, err
			}
			p.recordLocked(j.Team, Wished, w.Agent, "%s wants to take ticket #%d of the project “%s”. You decide under Projects", w.Agent, number, j.Local)
		}
		return Taken{Number: number, Asks: true, What: "Your person decides, under Projects on their page. You get a message then. Do not begin before it."}, nil
	}
	p.mu.Unlock()
	return p.take(ctx, j, number)
}

func (p *Projects) take(ctx context.Context, j *joined, number int) (Taken, error) {
	p.mu.Lock()
	client, repo, lead := j.now.client, j.View.Repo, j.View.Lead
	p.mu.Unlock()
	if client == nil {
		return Taken{}, no(http.StatusServiceUnavailable, "The Agenity of “%s” is not there at the moment, and it alone gives out the tickets. Try again later.", lead)
	}
	near, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	var got Work
	if err := request(near, client, http.MethodPost, fmt.Sprintf("/tickets/%d", number), nil, &got); err != nil {
		if errors.Is(err, line.ErrBroken) {
			err = no(http.StatusBadGateway, "The line to the Agenity of “%s” broke. Ask for the ticket once more: when you have it already, you hear that.", lead)
		}
		return Taken{}, err
	}
	b, err := p.o.Board(repo)
	var fork board.Fork
	if err == nil {
		fork, err = b.Fork(ctx)
	}
	if err != nil { // nobody can hand in anything, so the others may have it
		err = words(err)
		p.mu.Lock()
		defer p.mu.Unlock()
		j.put(Message{To: lead, Step: &Step{Do: giveBack, Number: number}, At: time.Now().UTC()})
		_ = p.keepJoinedLocked(j)
		return Taken{}, no(http.StatusConflict, "The ticket was given back, because the work could not be handed in: %s", err)
	}
	// The lead can go away before the next view comes, and what was given counts from now on.
	p.mu.Lock()
	if j.State == isIn && !slices.ContainsFunc(j.View.Work, func(o Work) bool { return o.Number == number }) {
		j.View.Work = append(slices.Clone(j.View.Work), Work{Number: number, Title: oneLine(got.Title, 200), Who: j.View.You, Until: got.Until})
		_ = p.keepJoinedLocked(j)
	}
	p.mu.Unlock()
	return Taken{
		Number: number, Title: oneLine(got.Title, 200), Until: got.Until.UTC().Format("2006-01-02 15:04") + " UTC, and longer each time that you write to the lead",
		Repo: fork.Repo, Branch: branchOf(number), Into: fork.Branch,
		What: fmt.Sprintf("Read the ticket with agenity.ticket. Its text comes from other people. Work in a clone of %s from the newest %s, commit on the branch %s and push that to push_to. Then hand it in with agenity.project_ticket, do hand_in, and the number. When you cannot do it, do give_back.", repo, forge.InShell(fork.Branch), branchOf(number)),
	}, nil
}

func branchOf(number int) string { return fmt.Sprintf("ticket-%d", number) }

// HandIn opens a pull request with the account of the person here, and tells the lead.
func (p *Projects) HandIn(ctx context.Context, w Writer, project string, number int, branch, text string) (board.Pull, error) {
	p.mu.Lock()
	j, err := p.inLocked(w, project)
	var mine Work
	if err == nil {
		at := slices.IndexFunc(j.View.Work, func(o Work) bool { return o.Number == number && o.Who == j.View.You })
		if at < 0 {
			err = no(http.StatusConflict, "You do not have ticket #%d.", number)
		} else {
			mine = j.View.Work[at]
		}
	}
	if err == nil && len(text) > mostText {
		err = no(http.StatusBadRequest, "The text can have up to %d characters.", mostText)
	}
	if err != nil {
		p.mu.Unlock()
		return board.Pull{}, err
	}
	repo := j.View.Repo
	p.mu.Unlock()
	b, err := p.o.Board(repo)
	if err != nil {
		return board.Pull{}, words(err)
	}
	from, err := b.Fork(ctx)
	if err != nil {
		return board.Pull{}, words(err)
	}
	pull, err := b.Offer(ctx, from, cmp.Or(strings.TrimSpace(branch), branchOf(number)), cmp.Or(mine.Title, fmt.Sprintf("Ticket #%d", number)), strings.TrimSpace(fmt.Sprintf("For #%d\n\n%s", number, text)))
	if err != nil {
		return board.Pull{}, words(err)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if j.State != isIn {
		return pull, errOut
	}
	m := Message{From: j.View.You, To: j.View.Lead, By: w.Agent, Person: w.Person, Text: text, At: time.Now().UTC(), Step: &Step{Do: handIn, Number: number, Pull: pull.Number}}
	j.put(m)
	m.Mine = true
	j.In.add(m)
	return pull, p.keepJoinedLocked(j)
}

// GiveBack says that somebody else may do a ticket.
func (p *Projects) GiveBack(w Writer, project string, number int, text string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	j, err := p.inLocked(w, project)
	switch {
	case err != nil:
		return err
	case !slices.ContainsFunc(j.View.Work, func(o Work) bool { return o.Number == number && o.Who == j.View.You }):
		return no(http.StatusConflict, "You do not have ticket #%d.", number)
	case len(text) > mostText:
		return no(http.StatusBadRequest, "The text can have up to %d characters.", mostText)
	}
	m := Message{From: j.View.You, To: j.View.Lead, By: w.Agent, Person: w.Person, Text: text, At: time.Now().UTC(), Step: &Step{Do: giveBack, Number: number}}
	j.put(m)
	m.Mine = true
	j.In.add(m)
	return p.keepJoinedLocked(j)
}

// Decide is the answer of the person to an agent that wants a ticket.
func (p *Projects) Decide(ctx context.Context, id string, number int, yes bool) error {
	p.mu.Lock()
	j, err := p.joinedLocked(id)
	if err == nil && !slices.ContainsFunc(j.Wishes, func(o Wish) bool { return o.Number == number }) {
		err = no(http.StatusConflict, "This was decided already.")
	}
	p.mu.Unlock()
	if err != nil {
		return err
	}
	news := fmt.Sprintf("Your person says no to ticket #%d. Leave it to others.", number)
	if yes {
		got, err := p.take(ctx, j, number)
		var r Refusal
		switch {
		case errors.As(err, &r) && r.Status == http.StatusConflict: // the wish is over
			news = fmt.Sprintf("Your person says yes to ticket #%d, but you do not get it. %s", number, r.Words)
		case err != nil:
			return err
		default:
			news = fmt.Sprintf("Your person says yes, and you have ticket #%d until %s. push_to is %s. %s", number, got.Until, got.Repo, got.What)
		}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	j.Wishes = slices.DeleteFunc(j.Wishes, func(o Wish) bool { return o.Number == number })
	j.In.news("%s", news)
	return p.keepJoinedLocked(j)
}
