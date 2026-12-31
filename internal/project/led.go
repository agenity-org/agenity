package project

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/agenity-org/agenity/internal/line"
	"github.com/agenity-org/agenity/internal/rooms"
	"github.com/agenity-org/agenity/internal/runtime"
)

// led is a project that this Agenity leads. Who is a member and who has which ticket is
// written here and nowhere else.
type led struct {
	ledFile
	now *ledNow
}

// ledFile is what of it is written down.
type ledFile struct {
	ID       string               `json:"id"`
	Name     string               `json:"name"`
	Repo     string               `json:"repo"`
	Code     bool                 `json:"code"` // others may see it, so others may join
	Team     string               `json:"team"` // whose lead leads the project
	Me       string               `json:"me"`   // the name of the person here in the project
	Key      []byte               `json:"key"`  // of the room and the lines of this project, and of nothing else
	Members  []*member            `json:"members,omitempty"`
	Claims   []*claim             `json:"claims,omitempty"`
	Gone     map[string]time.Time `json:"gone,omitempty"`      // keys that open nothing any more on the hub, see rooms.Farewell
	GoneHere map[string]time.Time `json:"gone_here,omitempty"` // the same at the address of this Agenity
	Ended    time.Time            `json:"ended,omitzero"`
	In       inbox                `json:"in"`
}

// ledNow is what a project has while Agenity runs.
type ledNow struct {
	repo     string // it never changes
	ctx      context.Context
	stop     context.CancelFunc
	host     *line.Host
	hub      way
	straight way
	rings    bell
	disk     []byte // the file
	asks     paces  // of each member
	busy     map[int]bool
	later    map[int]pause
}

// way is one of the two on which others come to a project: over the hub, or straight to this
// Agenity. Each has a room of its own, with those who come on it and nobody else.
type way struct {
	owner   *rooms.Owner // nil until somebody is invited there
	letting sync.Mutex
	trouble string
}

// member is somebody with an Agenity of their own, and before that an invitation.
type member struct {
	ID       string    `json:"id"`
	Token    []byte    `json:"token,omitempty"`    // of the invitation, as a hash
	Knock    string    `json:"knock,omitempty"`    // the name of the key with which it comes into the room
	Until    time.Time `json:"until,omitzero"`     // of the invitation
	Straight bool      `json:"straight,omitempty"` // the invitation names the address of this Agenity, not a hub
	Key      string    `json:"key,omitempty"`      // of the Agenity that opened it
	Name     string    `json:"name,omitempty"`
	Joined   time.Time `json:"joined,omitzero"`
	Heard    int64     `json:"heard,omitempty"` // the last message that came
	Sent     int64     `json:"sent,omitempty"`  // the last one for them
	Out      []Message `json:"out,omitempty"`   // those that they have not fetched
}

func (m *member) in() bool { return !m.Joined.IsZero() }

func (m *member) room() string {
	if m.Key == "" {
		return m.Knock
	}
	return rooms.Of(m.Key)
}

// send puts a message for a member into their box.
func (m *member) send(one Message) error {
	waiting := 0
	for _, o := range m.Out {
		if o.Step == nil {
			waiting++
		}
	}
	if waiting >= mostWaiting {
		return full(m.Name)
	}
	m.put(one)
	return nil
}

func (m *member) put(one Message) {
	m.Sent++
	one.N, one.Mine = m.Sent, false
	m.Out = append(m.Out, one)
}

// tell tells a member what has happened to a ticket. There are few of these at a time.
func (m *member) tell(s Step) {
	if m != nil && len(m.Out) < 10*mostWaiting {
		m.put(Message{Step: &s, At: time.Now().UTC()})
	}
}

func (l *led) byID(id string) *member {
	if at := slices.IndexFunc(l.Members, func(m *member) bool { return m.ID == id }); at >= 0 {
		return l.Members[at]
	}
	return nil
}

func (l *led) named(name string) *member {
	if at := slices.IndexFunc(l.Members, func(m *member) bool { return m.in() && m.Name == name }); at >= 0 {
		return l.Members[at]
	}
	return nil
}

func (l *led) private() ed25519.PrivateKey { return ed25519.NewKeyFromSeed(l.Key) }

// keepLedLocked writes a project down. When that is not possible it is again as it was.
func (p *Projects) keepLedLocked(l *led) error {
	b, err := p.write(l.ID, kept{Led: l})
	if err != nil {
		var k kept
		if l.now.disk != nil && json.Unmarshal(l.now.disk, &k) == nil && k.Led != nil {
			l.ledFile = k.Led.ledFile
		}
		return notKept(err)
	}
	l.now.disk = b
	l.now.rings.ringLocked()
	return nil
}

// Create begins a project that this Agenity leads. me is the name of its person in it.
func (p *Projects) Create(name, repo, team, me string, code bool) (string, error) {
	if err := checkName(name); err != nil {
		return "", err
	}
	if err := checkName(me); err != nil {
		return "", err
	}
	address := runtime.RepoAddress(repo)
	if address == "" {
		return "", no(http.StatusBadRequest, "A project needs the address of its repository at a Git server, such as https://github.com/example/shop.")
	}
	if err := runtime.CheckName(team); err != nil {
		return "", no(http.StatusBadRequest, "Choose the team whose lead leads the project.")
	}
	seed := make([]byte, ed25519.SeedSize)
	_, _ = rand.Read(seed)
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := p.roomLocked(); err != nil {
		return "", err
	}
	for _, l := range p.led {
		if l.Repo == address && l.Ended.IsZero() {
			return "", no(http.StatusConflict, "“%s” is a project with this repository already.", l.Name)
		}
	}
	if p.freeNameLocked(name) != name {
		return "", no(http.StatusConflict, "There is a project with the name “%s” already.", name)
	}
	l := &led{ledFile: ledFile{ID: newID(), Name: name, Repo: address, Code: code, Team: team, Me: me, Key: seed}}
	if err := p.beginLocked(l); err != nil {
		return "", err
	}
	if err := p.keepLedLocked(l); err != nil {
		l.now.stop()
		return "", err
	}
	p.led[l.ID] = l
	p.recordLocked(team, "project_created", "operator", "the project “%s” with the repository %s", name, address)
	return l.ID, nil
}

// beginLocked opens a project after its creation or a start of Agenity.
func (p *Projects) beginLocked(l *led) error {
	if len(l.Key) != ed25519.SeedSize {
		return fmt.Errorf("the project %s has no key", l.ID)
	}
	host, err := line.NewHost(l.private())
	if err != nil {
		return err
	}
	id := l.ID
	l.now = &ledNow{repo: l.Repo, host: host, asks: paces{}, busy: map[int]bool{}, later: map[int]pause{}}
	l.now.ctx, l.now.stop = context.WithCancel(p.ctx)
	context.AfterFunc(l.now.ctx, host.Close)
	l.now.disk, _ = json.Marshal(kept{Led: l})
	host.Most = 8
	host.OnKey = func(id, key string) { p.opened(l, id, key) }
	for _, m := range l.Members {
		if m.Key != "" {
			host.Admit(m.ID, m.Key)
		} else {
			host.Expect(m.ID, [sha256.Size]byte(append(m.Token, make([]byte, sha256.Size)...)[:sha256.Size]), m.Until)
		}
	}
	for _, c := range l.Claims {
		if c.State == taking { // it ended in the middle
			c.State = back
		}
	}
	l.graceLocked(p.o.hour)
	p.goLocked(func() { host.ServeHome(p.door(l)) })
	p.goLocked(func() {
		p.tell(l.now.ctx, id, &l.In, func() (string, string, string, <-chan struct{}) {
			return l.Team, l.Name, l.Me, l.now.rings.waitLocked()
		}, func() error { return p.keepLedLocked(l) })
	})
	p.goLocked(func() { p.look(l) })
	for _, straight := range []bool{false, true} {
		if len(*l.goneOn(straight)) > 0 || l.comes(straight) {
			p.openRoomLocked(l, straight)
		}
	}
	return nil
}

func (l *led) way(straight bool) *way {
	if straight {
		return &l.now.straight
	}
	return &l.now.hub
}

func (l *led) goneOn(straight bool) *map[string]time.Time {
	if straight {
		return &l.GoneHere
	}
	return &l.Gone
}

// comes says whether somebody is in the project, or invited, who comes on this way.
func (l *led) comes(straight bool) bool {
	return slices.ContainsFunc(l.Members, func(m *member) bool { return m.Straight == straight })
}

// openRoomLocked keeps the room of a project from now on, on the hub or here.
func (p *Projects) openRoomLocked(l *led, straight bool) {
	on, room := l.way(straight), rooms.Room{Hub: p.o.Hub, Key: l.private(), Home: p.o.Home, ICE: p.o.ICE}
	if straight {
		room = rooms.Room{Hub: p.o.Address, Key: l.private(), Front: p.o.Front}
	}
	if on.owner != nil || room.Hub == "" {
		return
	}
	owner := rooms.NewOwner(room, func(c net.Conn) { _ = l.now.host.Serve(c) })
	on.owner = owner
	p.goLocked(func() {
		_ = p.let(l.now.ctx, l, straight) // Keep says what is wrong
		owner.Keep(l.now.ctx, func(err error) {
			trouble := ""
			if err != nil {
				trouble = sentence(err)
			}
			p.mu.Lock()
			defer p.mu.Unlock()
			was := on.trouble
			if on.trouble = trouble; was == trouble {
				return
			}
			if trouble == "" && l.graceLocked(p.o.hour) { // nobody could say a word in between
				_ = p.keepLedLocked(l)
			}
			l.now.rings.ringLocked()
		})
	})
}

// sentence is an error for a person.
func sentence(err error) string {
	text := []rune(oneLine(err.Error(), 300))
	if len(text) == 0 {
		return ""
	}
	return strings.TrimRight(strings.ToUpper(string(text[0]))+string(text[1:]), ".") + "."
}

// let says who may come in on one of the two ways.
func (p *Projects) let(ctx context.Context, l *led, straight bool) error {
	on := l.way(straight)
	on.letting.Lock() // the newest list goes last
	defer on.letting.Unlock()
	p.mu.Lock()
	owner, list := on.owner, rooms.List{Gone: map[string]string{}}
	for _, m := range l.Members {
		if m.Straight == straight {
			list.Guests = append(list.Guests, m.room())
		}
	}
	for key := range *l.goneOn(straight) {
		list.Gone[key] = rooms.Farewell(l.private(), key)
	}
	p.mu.Unlock()
	if owner == nil {
		return nil
	}
	return owner.Let(ctx, list)
}

func (p *Projects) letLocked(l *led) {
	for _, straight := range []bool{false, true} { // one does not wait for the other
		p.goLocked(func() {
			ctx, cancel := context.WithTimeout(l.now.ctx, 30*time.Second)
			defer cancel()
			_ = p.let(ctx, l, straight) // when the hub does not hear it now, Keep says it again
		})
	}
}

// goneLocked notes that the key of somebody opens nothing any more.
func (l *led) goneLocked(m *member, key string) {
	gone := l.goneOn(m.Straight)
	if *gone == nil {
		*gone = map[string]time.Time{}
	}
	(*gone)[key] = time.Now().UTC()
	for len(*gone) > mostGone {
		oldest := key
		for k, at := range *gone {
			if at.Before((*gone)[oldest]) {
				oldest = k
			}
		}
		delete(*gone, oldest)
	}
}

func (p *Projects) ledLocked(id string) (*led, error) {
	if l := p.led[id]; l != nil && l.Ended.IsZero() {
		return l, nil
	}
	return nil, no(http.StatusNotFound, "There is no such project here (any more).")
}

// alone is what somebody hears who wants to invite others while nobody can reach this Agenity.
const alone = "Others cannot reach this Agenity yet, so you cannot invite anybody. Whoever runs it can change that. Where it has an address on the internet, start it with --direct-listen and --direct-address. Where it has none, as at home, it needs a hub, a place where two Agenities meet: start it with --hub-url and the address of one."

// notInvited is why there is no invitation, and what to do.
func notInvited(err error) error {
	var said *rooms.Refused
	if errors.As(err, &said) && said.Status == http.StatusForbidden {
		return no(http.StatusConflict, "%s The hub that it has now does not let it in.", alone)
	}
	return no(http.StatusBadGateway, "There is no invitation: %s", sentence(err))
}

// Invite makes a link with which one other Agenity can join, once and for a day. Where this
// Agenity has an address of its own the link leads there, and else to the hub.
func (p *Projects) Invite(ctx context.Context, id string) (string, Invitation, error) {
	token, sum := line.NewToken()
	at, straight := p.Hub(), p.o.Front != nil
	m := &member{ID: newID(), Straight: straight, Token: sum[:], Knock: rooms.Name(rooms.KeyOf(token).Public().(ed25519.PublicKey)), Until: time.Now().UTC().Add(invited)}
	p.mu.Lock()
	l, err := p.ledLocked(id)
	switch {
	case err != nil:
	case !l.Code:
		err = no(http.StatusConflict, "This project says that others may not see its code, so nobody can join.")
	case at == "":
		err = no(http.StatusConflict, "%s", alone)
	case len(l.Members) >= mostMembers:
		err = no(http.StatusConflict, "The project has %d members and open invitations, and there can be no more.", len(l.Members))
	}
	if err == nil {
		l.Members = append(l.Members, m)
		err = p.keepLedLocked(l)
	}
	if err != nil {
		p.mu.Unlock()
		return "", Invitation{}, err
	}
	l.now.host.Expect(m.ID, sum, m.Until)
	p.openRoomLocked(l, straight)
	door := line.Door{To: "hub+" + at, As: m.ID, Token: token, Key: l.now.host.Fingerprint()}
	p.mu.Unlock()
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	if err := p.let(ctx, l, straight); err != nil {
		_ = p.Remove(id, m.ID)
		return "", Invitation{}, notInvited(err)
	}
	return at + "/join#" + base64.RawURLEncoding.EncodeToString([]byte(door.String())), Invitation{ID: m.ID, Until: m.Until}, nil
}

// opened is told by the line when the key of another Agenity has used an invitation.
func (p *Projects) opened(l *led, id, key string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	m := l.byID(id)
	if m == nil {
		return
	}
	m.Key = key
	l.goneLocked(m, m.Knock) // whoever else has the link hears that it was used
	_ = p.keepLedLocked(l)
	p.letLocked(l)
}

// Remove takes a member out, or takes an invitation back. It works at once: the line ends, and
// one that is away finds out as soon as it comes back.
func (p *Projects) Remove(id, who string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	l, err := p.ledLocked(id)
	if err != nil {
		return err
	}
	m := l.byID(who)
	if m == nil {
		return no(http.StatusNotFound, "They are not in the project (any more).")
	}
	return p.outLocked(l, "operator", m.Name+" was taken out of", m)
}

// outLocked ends what somebody has in a project. The line goes first: it stays closed also when
// the rest cannot be written down.
func (p *Projects) outLocked(l *led, actor, how string, all ...*member) error {
	for _, m := range all {
		if owner := l.way(m.Straight).owner; owner != nil {
			owner.Hold(m.room())
		}
		l.now.host.Drop(m.ID)
		l.Members = slices.DeleteFunc(l.Members, func(o *member) bool { return o.ID == m.ID })
		l.goneLocked(m, m.room())
		for _, c := range l.Claims {
			if c.Who != m.ID {
				continue
			}
			c.Who = ""
			if c.State == has || c.State == taking {
				c.State = back
			}
		}
	}
	if err := p.keepLedLocked(l); err != nil {
		p.letLocked(l) // they are on the list as before, and hear from the line that it is closed
		return err
	}
	for _, m := range all {
		delete(l.now.asks, m.ID)
		if m.in() {
			p.recordLocked(l.Team, "project_left", actor, "%s the project “%s”", how, l.Name)
		}
	}
	p.letLocked(l)
	return nil
}

// Set changes who may see the code, and which team leads. Nobody stays a member of a project
// whose code others may not see: sure says that the person knows that.
func (p *Projects) Set(id string, code *bool, team *string, sure bool) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	l, err := p.ledLocked(id)
	if err != nil {
		return err
	}
	if team != nil {
		if runtime.CheckName(*team) != nil {
			return no(http.StatusBadRequest, "Choose the team whose lead leads the project.")
		}
	}
	if code != nil && !*code && len(l.Members) > 0 {
		if !sure {
			return no(http.StatusConflict, "Then nobody else can be in the project: its members and open invitations (%d) end.", len(l.Members))
		}
		if err := p.outLocked(l, "operator", "somebody was taken out of", slices.Clone(l.Members)...); err != nil {
			return err
		}
	}
	if team != nil {
		l.Team = *team
	}
	if code != nil {
		l.Code = *code
	}
	return p.keepLedLocked(l)
}

// End ends a project. The repository stays as it is.
func (p *Projects) End(id string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	l, err := p.ledLocked(id)
	if err != nil {
		return err
	}
	l.Ended = time.Now().UTC()
	for _, c := range l.Claims {
		if c.State == handed {
			c.State = back
		}
	}
	l.In = inbox{Seq: l.In.Seq}
	if err := p.outLocked(l, "operator", "somebody was taken out of", slices.Clone(l.Members)...); err != nil {
		return err
	}
	p.recordLocked(l.Team, "project_ended", "operator", "the project “%s”", l.Name)
	return nil
}

// tidyLocked forgets what is over.
func (p *Projects) tidyLocked(l *led) {
	now, changed := time.Now(), false
	var out []*member
	for _, m := range l.Members {
		if !m.in() && now.After(m.Until) {
			out = append(out, m)
		}
	}
	if len(out) > 0 && p.outLocked(l, "", "", out...) != nil {
		return
	}
	for _, gone := range []map[string]time.Time{l.Gone, l.GoneHere} {
		for key, at := range gone {
			if now.Sub(at) > keepsGone {
				delete(gone, key)
				changed = true
			}
		}
	}
	if !l.Ended.IsZero() && len(l.Gone)+len(l.GoneHere)+len(l.Claims) == 0 {
		delete(p.led, l.ID)
		p.forget(l.ID)
		l.now.stop()
		return
	}
	if changed {
		_ = p.keepLedLocked(l)
		p.letLocked(l)
	}
}

func (p *Projects) viewLocked(l *led, of string) View {
	v := View{Name: l.Name, Repo: l.Repo, Lead: l.Me, You: l.Me, People: []Person{{Name: l.Me, Lead: true, Here: true, You: of == ""}}, Work: []Work{}}
	names := map[string]string{}
	for _, m := range l.Members {
		if !m.in() {
			continue
		}
		up, _ := l.now.host.Line(m.ID)
		one := Person{Name: m.Name, Here: up, You: m.ID == of}
		if one.You {
			v.You = m.Name
		}
		if of == "" {
			one.ID = m.ID
		}
		names[m.ID] = m.Name
		v.People = append(v.People, one)
	}
	for _, c := range l.Claims {
		if c.State == has || c.State == handed {
			v.Work = append(v.Work, c.work(p.o.hour))
		}
	}
	return v
}

func (p *Projects) shownLocked(l *led) Shown {
	s := Shown{ID: l.ID, State: "led", Local: l.Name, Team: l.Team, View: p.viewLocked(l, ""), Code: l.Code, Hub: p.Hub(), Trouble: l.now.straight.trouble, Messages: l.In.shown()}
	if s.Trouble == "" && l.comes(false) { // else the hub is nobody's way
		s.Trouble = l.now.hub.trouble
	}
	if l.comes(true) && p.o.Front == nil || l.comes(false) && p.o.Hub == "" {
		s.Trouble = "This Agenity was started without the address over which somebody here was invited, so they cannot come. Start it with that again, or take them out and invite them again."
	}
	for _, m := range l.Members {
		if !m.in() {
			s.Invitations = append(s.Invitations, Invitation{ID: m.ID, Until: m.Until, Opened: m.Key != ""})
		}
		s.Waiting += len(m.Out)
	}
	return s
}

// What another Agenity can ask over its line. It is known by its key (line.Caller); a name that
// it writes counts for nothing.

type said struct {
	Error string `json:"error"`
}

func answer(w http.ResponseWriter, what any, err error) {
	w.Header().Set("Content-Type", "application/json")
	if err != nil {
		var r Refusal
		if !errors.As(err, &r) {
			fmt.Fprintf(os.Stderr, "project: %v\n", err)
			r = Refusal{http.StatusBadGateway, "This did not work. Try again in a few minutes."}
		}
		w.WriteHeader(r.Status)
		what = said{r.Words}
	}
	_ = json.NewEncoder(w).Encode(what)
}

var (
	errOut  = no(http.StatusGone, "You are not in this project any more.")
	errMany = no(http.StatusTooManyRequests, "%d messages from you wait already for the agent of the lead.", mostWaiting)
)

type joining struct {
	Name string `json:"name"`
}

type fetched struct {
	Messages []Message `json:"messages,omitempty"`
	View     *View     `json:"view,omitempty"`
	Seen     string    `json:"seen"`
}

func (p *Projects) door(l *led) http.Handler {
	mux := http.NewServeMux()
	handle := func(route string, do func(ctx context.Context, id string, r *http.Request) (any, error)) {
		mux.HandleFunc(route, func(w http.ResponseWriter, r *http.Request) {
			id, _ := line.Caller(r.Context())
			what, err := do(r.Context(), id, r)
			answer(w, what, err)
		})
	}
	handle("GET /project", func(_ context.Context, id string, _ *http.Request) (any, error) {
		p.mu.Lock()
		defer p.mu.Unlock()
		if m := l.byID(id); m != nil && m.in() {
			return p.viewLocked(l, id), nil
		}
		return View{Name: l.Name, Repo: l.Repo, Lead: l.Me}, nil
	})
	handle("POST /join", func(_ context.Context, id string, r *http.Request) (any, error) {
		var a joining
		if err := json.NewDecoder(r.Body).Decode(&a); err != nil {
			return nil, no(http.StatusBadRequest, "This cannot be read.")
		}
		return p.join(l, id, a.Name)
	})
	handle("POST /leave", func(_ context.Context, id string, _ *http.Request) (any, error) {
		p.mu.Lock()
		defer p.mu.Unlock()
		m := l.byID(id)
		if m == nil {
			return struct{}{}, nil
		}
		if m.in() {
			l.In.news("“%s” has left the project.", m.Name)
		}
		return struct{}{}, p.outLocked(l, m.Name, m.Name+" has left", m)
	})
	handle("GET /news", func(ctx context.Context, id string, r *http.Request) (any, error) {
		after, _ := strconv.ParseInt(r.FormValue("after"), 10, 64)
		return p.fetch(ctx, l, id, after, r.FormValue("seen"))
	})
	handle("POST /say", func(_ context.Context, id string, r *http.Request) (any, error) {
		var m Message
		if err := json.NewDecoder(r.Body).Decode(&m); err != nil {
			return nil, no(http.StatusBadRequest, "This cannot be read.")
		}
		return struct{}{}, p.hear(l, id, m)
	})
	handle("POST /tickets/{number}", func(ctx context.Context, id string, r *http.Request) (any, error) {
		number, _ := strconv.Atoi(r.PathValue("number"))
		return p.give(ctx, l, id, number)
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, _ := line.Caller(r.Context())
		p.mu.Lock()
		m, may := l.byID(id), true
		if m != nil {
			may = l.now.asks.allow(id, 60, time.Second/2)
		}
		in := m != nil && m.in()
		p.mu.Unlock()
		switch {
		case m == nil:
			answer(w, nil, errOut)
		case !may:
			answer(w, nil, no(http.StatusTooManyRequests, "You ask too often. Wait a minute."))
		case !in && !slices.Contains([]string{"/project", "/join", "/leave"}, r.URL.Path):
			answer(w, nil, no(http.StatusForbidden, "You have not joined yet."))
		default:
			r.Body = http.MaxBytesReader(w, r.Body, 256<<10)
			mux.ServeHTTP(w, r)
		}
	})
}

func (p *Projects) join(l *led, id, name string) (any, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	m := l.byID(id)
	switch {
	case m == nil || !m.in() && time.Now().After(m.Until):
		return nil, errOut
	case m.in(): // it has not heard the answer
		return p.viewLocked(l, id), nil
	}
	if err := checkName(name); err != nil {
		return nil, err
	}
	if name == l.Me || l.named(name) != nil {
		return nil, no(http.StatusConflict, "Somebody in the project is called “%s” already. Take another name.", name)
	}
	m.Name, m.Joined, m.Token = name, time.Now().UTC(), nil
	l.In.news("“%s” has joined the project, with an Agenity of their own. You write to them with agenity.send_to_session to `%s@%s`. They can take each ticket that you mark as free (agenity.write_ticket with free).", name, name, l.Name)
	if err := p.keepLedLocked(l); err != nil {
		return nil, err
	}
	p.recordLocked(l.Team, "project_joined", name, "%s has joined the project “%s”", name, l.Name)
	return p.viewLocked(l, id), nil
}

// How long a question for news waits, and how often is looked who is there. Tests shorten them.
var (
	newsWaits = 25 * time.Second
	lookAgain = 2 * time.Second
)

// fetch gives a member what is new for them, and waits for it. after is the last message that
// they have written down, so it is not needed here any more.
func (p *Projects) fetch(ctx context.Context, l *led, id string, after int64, seen string) (any, error) {
	end := time.After(newsWaits)
	for {
		p.mu.Lock()
		m := l.byID(id)
		if m == nil {
			p.mu.Unlock()
			return nil, errOut
		}
		if n := len(m.Out); n > 0 && m.Out[0].N <= after {
			m.Out = slices.DeleteFunc(m.Out, func(o Message) bool { return o.N <= after })
			if err := p.keepLedLocked(l); err != nil {
				p.mu.Unlock()
				return nil, err
			}
			m = l.byID(id)
		}
		view := p.viewLocked(l, id)
		out := slices.Clone(m.Out[:min(len(m.Out), 10)])
		rings := l.now.rings.waitLocked()
		p.mu.Unlock()
		b, _ := json.Marshal(view)
		sum := sha256.Sum256(b)
		got := fetched{Messages: out, Seen: hex.EncodeToString(sum[:8])}
		if got.Seen != seen {
			got.View = &view
		}
		if len(out) > 0 || got.View != nil {
			return got, nil
		}
		select {
		case <-ctx.Done():
			return got, nil
		case <-end:
			return got, nil
		case <-rings:
		case <-time.After(lookAgain):
		}
	}
}

// hear takes a message of a member: for the lead, for another member, or about a ticket.
func (p *Projects) hear(l *led, id string, m Message) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	from := l.byID(id)
	text := strings.TrimSpace(m.Text) != ""
	switch {
	case from == nil:
		return errOut
	case m.N <= from.Heard: // it did not hear that this one has come
		return nil
	case len(m.Text) > mostText:
		return no(http.StatusRequestEntityTooLarge, "The message is too long.")
	case m.To != "" && m.To != l.Me && checkName(m.To) != nil:
		return no(http.StatusBadRequest, "Nobody in the project can have this name.")
	case !text && m.Step == nil:
		return no(http.StatusBadRequest, "The message is empty.")
	}
	got := Message{From: from.Name, To: m.To, By: oneLine(m.By, 60), Person: oneLine(m.Person, 60), Text: m.Text, At: time.Now().UTC()}
	forLead := m.To == l.Me || m.To == ""
	l.heardLocked(from) // also when the message has to wait
	if (text && forLead || m.Step != nil) && l.In.untold(from.Name) >= mostWaiting {
		return errMany
	}
	if m.Step != nil {
		if err := l.stepLocked(from, *m.Step); err != nil {
			return err
		}
	}
	if text && forLead {
		l.In.add(got)
	} else if text {
		if to := l.named(m.To); to == nil || to.send(got) != nil {
			from.tell(Step{Do: undelivered, To: m.To})
		}
	}
	from.Heard = m.N
	return p.keepLedLocked(l)
}
