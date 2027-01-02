// Package sourcestest is a made-up place of documents at which people sign in, for the tests of all who work with the port and not with a
// service. It does what such a service does on a bad day too: pages of changes that name an item twice, marks that are too old, a right that
// was taken back and that no change tells of, a request to wait.
//
// It lies in memory. How a real one speaks over the line is tested in the folder of its connector.
package sourcestest

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/sources/port"
)

// Name is its kind, and the id of its connector.
const Name = "cabinet"

// At is where people sign in.
const At = "https://sign-in.cabinet.example"

// Connector is the file with which somebody connects it, once Known has made the service known.
const Connector = "version: agenity.org/v1\nkind: connector\nabout: A made-up place of documents.\nid: " + Name + "\nname: Cabinet\nreaches: [sign-in.cabinet.example]\ngives:\n- {kind: documents, form: " + Name + ", id: " + Name + "-own, name: Cabinet}\n- {kind: documents, form: " + Name + ", id: " + Name + "-shared, name: Cabinet and its sites, sites: true}\n"

// Service is the place.
type Service struct {
	// Client is the one program that is registered, and Back where its people come back to.
	Client string
	Back   string
	// Carries is the registration of the house, empty for none.
	Carries port.Registration
	// Size is how many items a page of changes has.
	Size int
	// Quiet leaves out what lay in a folder that was deleted.
	Quiet bool
	// Rude are the requests that came though it had asked to wait.
	Rude int

	mu       sync.Mutex
	drives   map[string]*drive
	sites    map[string][]string // path of a site: its libraries
	admin    bool                // an administrator has allowed the sites
	opened   map[string]bool     // sites that were opened for this program
	codes    map[string]code
	devices  map[string]*device
	renewals map[string]grant // each is good once
	access   map[string]grant
	locked   time.Time // it asks to wait until then
	retry    time.Duration
	heard    bool // that it was asked while it waits
	out      map[string]bool
	dead     bool
	asked    map[string]int
	seq      int
}

type drive struct {
	id, name, owner, site string
	items                 map[string]*item
	oldest                int // marks before it are too old
}

type item struct {
	id, parent, name string
	folder, top      bool
	deleted          bool
	content          string
	size             int64
	only             []string // who may open it, nil for all who reach the library
	seq              int
	changed          time.Time
}

type grant struct {
	person string
	ask    port.Ask
}

type code struct {
	grant
	challenge, back string
}

type device struct {
	grant
	user, state string
}

// New is one with a registered program.
func New(client string) *Service {
	return &Service{Client: client, Size: 3, drives: map[string]*drive{}, sites: map[string][]string{}, opened: map[string]bool{}, codes: map[string]code{}, devices: map[string]*device{},
		renewals: map[string]grant{}, access: map[string]grant{}, out: map[string]bool{}, asked: map[string]int{}}
}

// Known makes it known to Agenity for this test, as a folder in connectors/ does.
func (s *Service) Known(t *testing.T) {
	t.Helper()
	port.Register([]byte(Connector), func(string) (port.Kind, error) { return s, nil })
	t.Cleanup(func() { port.Drop(Name) })
}

// ---- What a test does there ----

// Drive makes a library: of a person, or of a site by its path ("/sites/legal").
func (s *Service) Drive(id, name, owner, site string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d := &drive{id: id, name: name, owner: owner, site: site, items: map[string]*item{}}
	s.drives[id] = d
	if site != "" {
		s.sites[site] = append(s.sites[site], id)
	}
	s.put(d, &item{id: id + "-top", name: "root", folder: true, top: true})
}

// Put writes an item, or changes it. A name that ends with "/" is a folder. parent "" is the top.
func (s *Service) Put(in, id, parent, name, content string, only ...string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if parent == "" {
		parent = in + "-top"
	}
	s.put(s.drives[in], &item{id: id, parent: parent, name: strings.TrimSuffix(name, "/"), folder: strings.HasSuffix(name, "/"), content: content, size: int64(len(content)), only: only})
}

// Large is a file of which only the size is there.
func (s *Service) Large(in, id, parent, name string, size int64) {
	s.Put(in, id, parent, name, "x")
	s.mu.Lock()
	defer s.mu.Unlock()
	s.drives[in].items[id].size = size
}

// Move gives an item another folder. What lies in it is not told of for that.
func (s *Service) Move(in, id, parent string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d := s.drives[in]
	i := *d.items[id]
	if i.parent = parent; parent == "" {
		i.parent = in + "-top"
	}
	s.put(d, &i)
}

// Only changes who may open an item. No change tells of it.
func (s *Service) Only(in, id string, who ...string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.drives[in].items[id].only = who
}

// Delete takes an item away, and what lies in it.
func (s *Service) Delete(in, id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.delete(s.drives[in], id, false)
}

func (s *Service) delete(d *drive, id string, below bool) {
	for _, i := range d.items {
		if i.parent == id && !i.deleted {
			s.delete(d, i.id, true)
		}
	}
	i := *d.items[id]
	i.deleted = true
	if below && s.Quiet {
		i.seq = 0
		d.items[id] = &i
		return
	}
	s.put(d, &i)
}

func (s *Service) put(d *drive, i *item) {
	s.seq++
	i.seq, i.changed = s.seq, time.Date(2026, 12, 1, 8, 0, s.seq%60, 0, time.UTC)
	d.items[i.id] = i
}

// Forget makes every mark too old.
func (s *Service) Forget(in string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.seq++
	s.drives[in].oldest = s.seq
}

// Busy lets it ask to wait for a while, and name the time after which it goes on.
func (s *Service) Busy(retry, lasts time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.locked, s.retry, s.heard = time.Now().Add(lasts), retry, false
}

// Dead lets it answer nothing useful, or again.
func (s *Service) Dead(is bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.dead = is
}

// Out takes the sign-in of a person back, as a new password does.
func (s *Service) Out(person string, is bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.out[person] = is
}

// Allow is an administrator who allows the sites, and opens some for this program.
func (s *Service) Allow(sites ...string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.admin = true
	for _, site := range sites {
		s.opened[site] = true
	}
}

// Entered is a person who enters a code. "" says no.
func (s *Service) Entered(user, person string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, d := range s.devices {
		if d.user == user {
			d.person, d.state = person, "yes"
			if person == "" {
				d.state = "no"
			}
		}
	}
}

// Count is how often something was asked: "delta" for a page of changes, "complete" for one from the beginning, "410" for a mark that was too
// old, "content" for a file, "batch" for rights, "token" for a sign-in or its renewal.
func (s *Service) Count(what string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.asked[what]
}

// Signs is where the browser of a person comes back to after they have signed in at address. "nobody" says no.
func (s *Service) Signs(address, person string) (back string, err error) {
	u, err := url.Parse(address)
	if err != nil {
		return "", err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	q := u.Query()
	if u.Scheme+"://"+u.Host != At || q.Get("client") != s.Client || q.Get("back") != s.Back || q.Get("challenge") == "" {
		return "", fmt.Errorf("this program or this address is not registered: %s", address)
	}
	to := url.Values{"state": {q.Get("state")}}
	switch sites := q.Get("sites") == "true"; {
	case person == "nobody":
		to.Set("error", "access_denied")
		to.Set("error_description", "the person said no")
	case sites && !s.admin:
		to.Set("error", "access_denied")
		to.Set("error_description", "an administrator has to allow it")
	default:
		key := rand.Text()
		s.codes[key] = code{grant{person, port.Ask{Sites: sites, Registration: port.Registration{All: q.Get("all") == "true"}}}, q.Get("challenge"), q.Get("back")}
		to.Set("code", key)
	}
	return s.Back + "?" + to.Encode(), nil
}

// ---- port.Kind ----

// Abilities implements port.Kind.
func (s *Service) Abilities() port.Abilities { return port.Abilities{Registers: true, Sites: true} }

// Carried implements port.Kind.
func (s *Service) Carried() port.Registration { return s.Carries }

var isPart = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9.-]*$`)

// Checks implements port.Kind.
func (s *Service) Checks(r port.Registration) (field, why string) {
	switch {
	case r.Client != "" && !isPart.MatchString(r.Client):
		return "client", "The number of the program has letters, digits and dashes."
	case r.Tenant != "" && !isPart.MatchString(r.Tenant):
		return "tenant", "The name of the house has letters, digits, dots and dashes."
	}
	return "", ""
}

// Page implements port.Kind.
func (s *Service) Page(back string) port.Page {
	return port.Page{Permissions: At + "/programs", Registers: At + "/new", Client: port.Typed{Name: "Number of the program"}, Tenant: port.Typed{Name: "Name of the house", Why: "For a house of your own."},
		Some: []port.Step{{Does: "Make the program known, with this address", Code: back}}, All: []port.Step{{Does: "Make the program known for every site, with this address", Code: back}}}
}

// Said implements port.Kind.
func (s *Service) Said(code, description string) error {
	t := &port.Trouble{State: port.Silent, Says: code}
	switch {
	case strings.Contains(description, "administrator"):
		t.State = port.Admin
	case code == "access_denied":
		t.State = port.Refused
	}
	return t
}

// At implements port.Kind.
func (s *Service) At() string { return At }

func challenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return hex.EncodeToString(sum[:])
}

// Browser implements port.Kind.
func (s *Service) Browser(a port.Ask, back, state, verifier string) string {
	return At + "/?" + url.Values{"client": {a.Client}, "back": {back}, "state": {state}, "challenge": {challenge(verifier)}, "sites": {strconv.FormatBool(a.Sites)}, "all": {strconv.FormatBool(a.All)}}.Encode()
}

var silent = &port.Trouble{State: port.Silent, Says: "it answers nothing useful"}

// gives is a new sign-in. Whoever calls it holds the lock.
func (s *Service) gives(g grant) *port.Grant {
	access, renewal := "access-"+rand.Text(), "renewal-"+rand.Text()
	s.access[access], s.renewals[renewal] = g, g
	return &port.Grant{Access: access, Renewal: renewal, Ends: time.Now().Add(time.Hour), Account: port.Account{Key: "house/id-" + g.person, Name: g.person + "@example.com"}}
}

// Redeem implements port.Kind.
func (s *Service) Redeem(_ context.Context, a port.Ask, back, key, verifier string) (*port.Grant, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.asked["token"]++
	c, is := s.codes[key]
	delete(s.codes, key)
	switch {
	case s.dead:
		return nil, silent
	case !is || a.Client != s.Client || c.back != back || c.challenge != challenge(verifier):
		return nil, &port.Trouble{State: port.Refused, Says: "no such code"}
	}
	return s.gives(c.grant), nil
}

// Code implements port.Kind.
func (s *Service) Code(_ context.Context, a port.Ask) (*port.Code, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch {
	case s.dead:
		return nil, silent
	case a.Client != s.Client:
		return nil, &port.Trouble{State: port.Registered, Says: "no such program"}
	case a.Sites && !s.admin:
		return nil, &port.Trouble{State: port.Admin}
	}
	key, user := rand.Text(), rand.Text()[:8]
	s.devices[key] = &device{grant: grant{ask: a}, user: user, state: "waits"}
	return &port.Code{Device: key, User: user, At: At + "/code", Every: 20 * time.Millisecond, Ends: time.Now().Add(15 * time.Minute)}, nil
}

// Poll implements port.Kind.
func (s *Service) Poll(_ context.Context, _ port.Ask, c *port.Code) (*port.Grant, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d := s.devices[c.Device]
	switch {
	case s.dead:
		return nil, silent
	case d == nil:
		return nil, port.ErrLate
	case d.state == "waits":
		return nil, port.ErrNotYet
	case d.state == "no":
		return nil, &port.Trouble{State: port.Refused}
	}
	s.asked["token"]++
	delete(s.devices, c.Device)
	return s.gives(d.grant), nil
}

// Renew implements port.Kind.
func (s *Service) Renew(_ context.Context, a port.Ask, renewal string) (*port.Grant, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.asked["token"]++
	g, is := s.renewals[renewal]
	switch {
	case s.dead:
		return nil, silent
	case a.Client != s.Client:
		return nil, &port.Trouble{State: port.Registered, Says: "no such program"}
	case !is || s.out[g.person]:
		return nil, &port.Trouble{State: port.SignedOut, Says: "the sign-in does not count"}
	}
	delete(s.renewals, renewal)
	got := s.gives(g)
	got.Account = port.Account{}
	return got, nil
}

// As implements port.Kind.
func (s *Service) As(access func(ctx context.Context, refused bool) (string, error)) port.Source {
	return &files{s: s, access: access}
}

// ---- port.Source ----

type files struct {
	s      *Service
	access func(ctx context.Context, refused bool) (string, error)

	mu    sync.Mutex
	until time.Time
}

// as does something with the sign-in that is good now, and holds the lock of the service meanwhile. After a refusal it asks once for another one.
func (f *files) as(ctx context.Context, do func(s *Service, g grant) error) error {
	f.mu.Lock()
	until := f.until
	f.mu.Unlock()
	if time.Now().Before(until) { // whoever goes on asking is locked out for longer
		return &port.Trouble{State: port.Busy, Until: until}
	}
	for refused := false; ; refused = true {
		token, err := f.access(ctx, refused)
		if err != nil {
			return err
		}
		if again, err := f.once(token, do); !again {
			return err
		} else if refused {
			return &port.Trouble{State: port.SignedOut}
		}
	}
}

func (f *files) once(token string, do func(s *Service, g grant) error) (again bool, err error) {
	s := f.s
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.dead {
		return false, silent
	}
	if now := time.Now(); now.Before(s.locked) {
		if s.heard {
			s.Rude++
		}
		s.heard = true
		f.mu.Lock()
		f.until = now.Add(max(s.retry, time.Second))
		f.mu.Unlock()
		return false, &port.Trouble{State: port.Busy, Until: now.Add(max(s.retry, time.Second))}
	}
	g, is := s.access[token]
	if !is || s.out[g.person] {
		return true, nil
	}
	return false, do(s, g)
}

var vanished = &port.Trouble{State: port.Vanished}

func (s *Service) sees(g grant, site string) bool {
	return g.ask.Sites && (g.ask.All || s.opened[site])
}

func (s *Service) reached(g grant, id string) (*drive, error) {
	d := s.drives[id]
	if d == nil || d.owner != g.person && (d.site == "" || !s.sees(g, d.site)) {
		return nil, vanished
	}
	return d, nil
}

// opens says whether a person may open an item: nobody has closed it or a folder above it for them.
func (d *drive) opens(g grant, i *item) bool {
	for ; i != nil; i = d.items[i.parent] {
		if i.only != nil && !slices.Contains(i.only, g.person) {
			return false
		}
	}
	return true
}

func (d *drive) is(i *item) port.Item {
	if i.deleted { // without its name
		return port.Item{ID: i.id, Parent: i.parent, Gone: true}
	}
	sum := sha256.Sum256([]byte(i.content + strconv.FormatInt(i.size, 10)))
	is := port.Item{ID: i.id, Parent: i.parent, Name: i.name, URL: "https://files.example.com/" + d.id + "/" + i.id, Size: i.size, Changed: i.changed, Folder: i.folder, Top: i.top, Sum: hex.EncodeToString(sum[:])}
	for _, c := range d.items {
		if i.folder && c.parent == i.id && !c.deleted {
			is.Children++
		}
	}
	return is
}

// Changes implements port.Source. A mark has the number of the last change that was told, and of a page the item after which it goes on.
func (f *files) Changes(ctx context.Context, in string, _ []string, mark string) (c *port.Changes, err error) {
	err = f.as(ctx, func(s *Service, g grant) error {
		d, err := s.reached(g, in)
		if err != nil {
			return err
		}
		s.asked["delta"]++
		since, after, until := 0, 0, s.seq
		if mark == "" {
			s.asked["complete"]++
		} else if _, err := fmt.Sscanf(mark, "%d.%d.%d", &since, &after, &until); err != nil {
			return &port.Trouble{State: port.Silent, Says: "no such mark"}
		}
		if until == 0 {
			until = s.seq
		}
		if since > 0 && since < d.oldest {
			s.asked["410"]++
			c = &port.Changes{Again: true, Next: fmt.Sprintf("0.0.%d", s.seq)}
			return nil
		}
		var all []*item
		for _, i := range d.items {
			if i.seq > since && i.seq <= until && (since > 0 || !i.deleted) && (i.deleted || d.opens(g, i)) {
				all = append(all, i)
			}
		}
		slices.SortFunc(all, func(a, b *item) int { return a.seq - b.seq })
		c = &port.Changes{}
		if last := len(all) - 1; after == 0 && last > 0 && !all[last].deleted && !all[last].top { // it comes twice, first with an old name
			early := d.is(all[last])
			early.Name = "an old name.md"
			c.Items = append(c.Items, early)
		}
		end := min(after+s.Size, len(all))
		for _, i := range all[after:end] {
			c.Items = append(c.Items, d.is(i))
		}
		if end < len(all) {
			c.Next = fmt.Sprintf("%d.%d.%d", since, end, until)
		} else {
			c.Mark = fmt.Sprintf("%d.0.0", until)
		}
		return nil
	})
	return c, err
}

// Open implements port.Source.
func (f *files) Open(ctx context.Context, r port.Ref, most int64) (content []byte, err error) {
	err = f.as(ctx, func(s *Service, g grant) error {
		d, err := s.reached(g, r.Drive)
		if err != nil {
			return err
		}
		i := d.items[r.ID]
		if i == nil || i.deleted || !d.opens(g, i) {
			return vanished
		}
		s.asked["content"]++
		if int64(len(i.content)) > most {
			return port.ErrLarge
		}
		content = []byte(i.content)
		return nil
	})
	return content, err
}

// MayRead implements port.Source.
func (f *files) MayRead(ctx context.Context, items []port.Ref) (may []bool, err error) {
	err = f.as(ctx, func(s *Service, g grant) error {
		s.asked["batch"]++
		may = make([]bool, len(items))
		for n, r := range items[:min(len(items), port.AtOnce)] {
			if d, err := s.reached(g, r.Drive); err == nil {
				i := d.items[r.ID]
				may[n] = i != nil && !i.deleted && d.opens(g, i)
			}
		}
		return nil
	})
	return may, err
}

// Drives implements port.Source.
func (f *files) Drives(ctx context.Context, site string) (all []port.Drive, err error) {
	err = f.as(ctx, func(s *Service, g grant) error {
		if site == "" {
			for _, d := range s.drives {
				if d.owner == g.person {
					all = []port.Drive{{ID: d.id, Title: d.name, Own: true}}
					return nil
				}
			}
			return vanished
		}
		path := ""
		if u, err := url.Parse(strings.TrimSpace(site)); err == nil { // any address in it will do
			if parts := strings.Split(strings.Trim(u.Path, "/"), "/"); len(parts) > 1 {
				path = "/" + parts[0] + "/" + parts[1]
			}
		}
		switch {
		case s.sites[path] == nil:
			return vanished
		case !s.sees(g, path):
			return &port.Trouble{State: port.Admin}
		}
		for _, id := range s.sites[path] {
			all = append(all, port.Drive{ID: id, Title: s.drives[id].name})
		}
		return nil
	})
	return all, err
}

// Folders implements port.Source.
func (f *files) Folders(ctx context.Context, in, folder string) (all []port.Folder, err error) {
	err = f.as(ctx, func(s *Service, g grant) error {
		d, err := s.reached(g, in)
		if err != nil {
			return err
		}
		if folder == "" {
			folder = d.id + "-top"
		}
		if i := d.items[folder]; i == nil || i.deleted || !d.opens(g, i) {
			return vanished
		}
		all = []port.Folder{}
		for _, i := range d.items {
			if i.parent == folder && i.folder && !i.deleted && d.opens(g, i) {
				is := d.is(i)
				all = append(all, port.Folder{ID: i.id, Title: i.name, URL: is.URL, Holds: is.Children})
			}
		}
		slices.SortFunc(all, func(a, b port.Folder) int { return strings.Compare(a.Title, b.Title) })
		return nil
	})
	return all, err
}
