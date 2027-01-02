package connectors

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"net"
	"net/netip"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"gopkg.in/yaml.v3"

	shipped "github.com/agenity-org/agenity/connectors"
	"github.com/agenity-org/agenity/internal/builtin"
	"github.com/agenity-org/agenity/internal/colleague"
	"github.com/agenity-org/agenity/internal/forge"
	"github.com/agenity-org/agenity/internal/limits"
	"github.com/agenity-org/agenity/internal/register"
	"github.com/agenity-org/agenity/internal/stores"
	"github.com/agenity-org/agenity/internal/webrtcrtc"
)

// Origin is where a connector comes from.
type Origin string

const (
	BuiltIn Origin = "built-in" // it comes with Agenity
	Brought Origin = "brought"  // the installation brings it
	Own     Origin = "own"      // a person has added it
)

// Item is a connector on the shelf.
type Item struct {
	Connector
	Origin Origin
	// Ready: the installation has connected it from the start.
	Ready bool
	// Given: its settings name the address, see Field.Setting. What people type does not count then.
	Given bool
	Kept
	files Files  // its folder
	sum   string // of everything in it
	mark  string // ProgramMark and the sum of its adapter, "" when it has none
	// trial are the accounts that a person typed to try it. Nobody has said yes to it yet.
	trial map[string]string
	// mine has those of the one person for whom it is called, when it is on the shelf already.
	mine func(kind string, to To) string
	// tried: somebody tries it, and reads there what comes of it. Every other call ends with its service.
	tried bool
	// signsIn are the hosts at which people sign in for it, by their own word. They stand in no file.
	signsIn []string
	heard   *heard // for a try, see there.go
}

// Kept is what Agenity keeps of a connector beside its folder. No secret is among it: those are in the store of accounts.
type Kept struct {
	Off    []string          `json:"off,omitempty"`    // the services that are switched off, as kind/id
	Values map[string]string `json:"values,omitempty"` // what a person has typed into the fields that are no secret
	// Of one that a person has added: where it came from, who added it and when, and the sum of the folder to which
	// that person said yes.
	From string    `json:"from,omitempty"`
	By   string    `json:"by,omitempty"`
	At   time.Time `json:"at,omitzero"`
	Sum  string    `json:"sum,omitempty"`
}

// Is says whether a service of it is switched on.
func (it Item) Is(g Gift) bool { return !slices.Contains(it.Off, g.Kind+"/"+g.ID) }

// IsOff says whether somebody has switched off what a connector gives of a kind.
func (s *Shelf) IsOff(kind, connector string) bool {
	it, is := s.Get(connector)
	return is && slices.ContainsFunc(it.Gives, func(g Gift) bool { return g.Kind == kind && !it.Is(g) })
}

// Hosts are those that its adapter may reach.
func (it Item) Hosts() []string { return it.hosts(it.Values) }

// Abroad are those of Hosts that only the file of a person's connector names. Who owns such a name decides where it leads,
// so for these no adapter gets into the network here. One that a person has typed, or that says in numbers where it is,
// can be there.
func (it Item) Abroad() (all []string) {
	if it.Origin != Own {
		return nil
	}
	for _, h := range it.Hosts() {
		host, _, err := net.SplitHostPort(h)
		if err != nil {
			host = h
		}
		_, err = netip.ParseAddr(host)
		typed := slices.ContainsFunc(slices.Collect(maps.Values(it.Values)), func(v string) bool { return HostOf(v) == h })
		if err != nil && !typed {
			all = append(all, h)
		}
	}
	return all
}

// Shelf has the connectors of an Agenity: those that come with it, those of its installation, and those of its people.
// All its methods can be called at the same time.
type Shelf struct {
	mu      sync.Mutex
	dir     string // of this Agenity, for what people add and change; "" keeps nothing
	kept    map[string]Kept
	changes int // it counts what this Agenity itself changed
	items   []Item
	wrong   []string
	seen    string // the state that items were made from
	looked  time.Time
	trouble map[string]string
	shipped []Item              // those that come with Agenity, nil: not read yet
	git     map[forge.Kind]bool // the Git services that it has made known, see git.go

	// What adapter.go needs.
	accounts func(kind string, to To) string
	guests   Guests // see there.go
	box      Runner
	tells    func()
	calls    map[*underWay]bool

	limits limits.Reads
	own    stores.With // see stores.go
}

// Here is the shelf of this Agenity.
var Here = &Shelf{}

func init() {
	register.Plug(Here.Entries)
	colleague.NotBegun = Here.notBegun
	webrtcrtc.Plug(Here.Ways)
}

// notBegun are the codes with which an agent says that the same call can come again.
func (s *Shelf) notBegun() (all []string) {
	for _, it := range s.All() {
		for _, f := range it.Faults {
			if f.Again && f.Code != "" {
				all = append(all, f.Code)
			}
		}
	}
	return all
}

// The folder of the installation. It has files that are connectors, folders with one, and a file with kind: connected.
func brought() string {
	return cmp.Or(os.Getenv("CHEPHERD_CONNECTORS_DIR"), "/etc/agenity/connectors") // AGENITY_CONNECTORS_DIR
}

// ComesWith names other folders than those that come with this Agenity, for a test. nil are its own again.
func (s *Shelf) ComesWith(folders fs.FS) error {
	all, err := foldersOf(cmp.Or[fs.FS](folders, shipped.Folders))
	defer register.Changed()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.shipped = all; folders == nil {
		s.shipped = nil
	}
	s.changed()
	s.load()
	return err
}

// Open names the folder in which this Agenity keeps what its people connect.
func (s *Shelf) Open(dir string) error {
	defer register.Changed() // who looked before did not see them, and the voice and the agents of before start right after this
	s.mu.Lock()
	defer s.mu.Unlock()
	kept := map[string]Kept{}
	b, err := os.ReadFile(filepath.Join(dir, "connected.json"))
	if err == nil {
		err = json.Unmarshal(b, &kept)
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("what is connected cannot be read: %w", err)
	}
	s.dir, s.kept = dir, kept
	s.changed()
	s.load() // a Git service of theirs is known from now on
	return nil
}

// Tells names who wants to know when a person has changed something.
func (s *Shelf) Tells(f func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tells = f
}

// tell says that something changed. The caller does not hold mu.
func (s *Shelf) tell() {
	register.Changed()
	s.mu.Lock()
	s.load()
	f := s.tells
	s.mu.Unlock()
	if f != nil {
		f()
	}
}

func (s *Shelf) changed() { s.changes++; s.looked = time.Time{} }

// keep writes down what is connected, and takes it back when that is not possible. The caller holds mu.
func (s *Shelf) keep(id string, k *Kept) error {
	if s.dir == "" {
		return errors.New("this Agenity has no folder for what is connected")
	}
	next := maps.Clone(s.kept)
	if k == nil {
		delete(next, id)
	} else {
		next[id] = *k
	}
	b, err := json.MarshalIndent(next, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return err
	}
	file := filepath.Join(s.dir, "connected.json")
	if err := os.WriteFile(file+".new", b, 0o600); err != nil {
		return err
	}
	if err := os.Rename(file+".new", file); err != nil {
		return err
	}
	s.kept = next
	s.changed()
	return nil
}

// All are the connectors, in the order of their names.
func (s *Shelf) All() []Item {
	s.mu.Lock()
	s.load()
	all, keeps := slices.Clone(s.items), s.guests
	s.mu.Unlock()
	for i := range all {
		if keeps != nil {
			all[i].signsIn = keeps.Hosts(all[i].ID)
		}
	}
	return all
}

// Get finds a connector.
func (s *Shelf) Get(id string) (Item, bool) {
	all := s.All()
	i := slices.IndexFunc(all, func(it Item) bool { return it.ID == id })
	if i < 0 {
		return Item{}, false
	}
	return all[i], true
}

// Problems are the folders that were left out, and why.
func (s *Shelf) Problems() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.load()
	return slices.Clone(s.wrong)
}

// Entries are what the connectors give to the registers, see register.Plug. The first one that gives something under an id
// has it: what comes with Agenity, then what the installation brings, then what people have added, one after the other.
func (s *Shelf) Entries() (all register.Entries, state string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.load()
	all.Connectors, all.Problems, all.Names = map[string]register.Brief{}, slices.Clone(s.wrong), map[string]string{}
	items, rank := slices.Clone(s.items), map[Origin]int{Brought: 1, Own: 2}
	slices.SortStableFunc(items, func(a, b Item) int { return cmp.Or(rank[a.Origin]-rank[b.Origin], a.At.Compare(b.At)) })
	for _, it := range items {
		all.Connectors[it.ID] = it.brief()
		it.knows(&all)
		for _, g := range it.Gives {
			if !it.Is(g) || g.Kind == Code && it.Origin == BuiltIn { // a person connects an account there with its address
				continue
			}
			values := it.Values
			if values == nil {
				values = map[string]string{}
			}
			e, err := it.gives(g, values)
			if errors.Is(err, errUnset) {
				continue
			}
			if err != nil {
				all.Problems = append(all.Problems, fmt.Sprintf("%s: %s: %v", it.ID, g.Kind, err))
				continue
			}
			all.Providers, all.Places = append(all.Providers, e.Providers...), append(all.Places, e.Places...)
			all.Git, all.Voices = append(all.Git, e.Git...), append(all.Voices, e.Voices...)
		}
	}
	return all, fmt.Sprint("\nconnectors ", s.seen)
}

// EntriesOf are what this connector gives to the registers, whether it is switched on or not: all of it, or one service.
// What a person has not filled in yet gives nothing.
func (it Item) EntriesOf(kind, gift string) (all register.Entries) {
	values := it.Values
	if values == nil {
		values = map[string]string{}
	}
	for _, g := range it.Gives {
		if kind != "" && g.Kind != kind || gift != "" && g.ID != gift {
			continue
		}
		if e, err := it.gives(g, values); err == nil {
			all.Providers, all.Places = append(all.Providers, e.Providers...), append(all.Places, e.Places...)
			all.Git, all.Voices = append(all.Git, e.Git...), append(all.Voices, e.Voices...)
		}
	}
	return all
}

// gives is one service as an entry of the registers, which says who has added it. A program that reads the key of a maker that
// comes with Agenity knows where that maker is: we have looked.
func (it Item) gives(g Gift, values map[string]string) (register.Entries, error) {
	e, err := it.entry(g, values)
	for i := range e.Providers {
		p := &e.Providers[i]
		if p.OfPerson = it.Origin == Own; it.Origin == BuiltIn && len(p.Programs) > 0 {
			p.KnownBy = map[string]string{}
			for _, program := range p.Programs {
				p.KnownBy[program] = p.Env
			}
		}
	}
	return e, err
}

// Settings are those of all connectors together. One that the installation has connected goes first.
func (s *Shelf) Settings() (all Settings) {
	items := s.All()
	rank := func(it Item) int { return map[bool]int{false: 1}[it.Ready] }
	slices.SortStableFunc(items, func(a, b Item) int { return rank(a) - rank(b) })
	for _, it := range items {
		all.Hub, all.ProgramsFile, all.Hides = cmp.Or(all.Hub, it.Settings.Hub), cmp.Or(all.ProgramsFile, it.Settings.ProgramsFile), append(all.Hides, it.Settings.Hides...)
	}
	return all
}

// Switch turns a service of a connector on or off.
func (s *Shelf) Switch(id, kind, gift string, on bool) error {
	it, ok := s.Get(id)
	if _, is := it.gift(kind, gift); !ok || !is {
		return fmt.Errorf("there is no connector %s that gives %s", id, kind)
	}
	s.mu.Lock()
	defer s.tell()
	defer s.mu.Unlock()
	k, name := s.kept[id], kind+"/"+gift
	k.Off = slices.DeleteFunc(slices.Clone(k.Off), func(o string) bool { return o == name })
	if !on {
		k.Off = append(k.Off, name)
	}
	return s.keep(id, &k)
}

// Fill keeps what a person typed into the fields that are no secret.
func (s *Shelf) Fill(id string, values map[string]string) error {
	it, ok := s.Get(id)
	if !ok {
		return fmt.Errorf("there is no connector %s", id)
	}
	if it.Given {
		return it.givenBy()
	}
	if err := it.fits(values); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.tell()
	defer s.mu.Unlock()
	k := s.kept[id]
	k.Values = maps.Clone(k.Values)
	if k.Values == nil {
		k.Values = map[string]string{}
	}
	maps.Copy(k.Values, values)
	return s.keep(id, &k)
}

// fits says what is wrong with what a person typed.
func (c *Connector) fits(values map[string]string) error {
	known := map[string]string{}
	for _, a := range c.Asks {
		for _, f := range a.Fields {
			if !f.Secret {
				known[f.ID] = f.Name
			}
		}
	}
	for id, v := range values {
		if known[id] == "" {
			return fmt.Errorf("%s: it does not ask for that", id)
		}
		if err := line(known[id], v, 500); err != nil {
			return err
		}
		values[id] = strings.TrimSpace(v)
	}
	for _, g := range c.Gives {
		at, err := fill(g.Address, values)
		if err != nil || g.Address == "" || at == g.Address {
			continue
		}
		if g.Way != nil {
			if err := g.Way.check(at); err != nil {
				return err
			}
			continue
		}
		if g.knownToTool() {
			if toolAt(at) == "" {
				return errors.New("this is no address. The password has a field of its own")
			}
		} else if err := address(at); err != nil {
			return fmt.Errorf("%w. One is https://service.example.com", err)
		}
	}
	return nil
}

// Trouble is what an adapter did that it must not, "" when there was nothing since it was added.
func (s *Shelf) Trouble(id string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.trouble[id]
}

func (s *Shelf) troubled(id, says string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.trouble == nil {
		s.trouble = map[string]string{}
	}
	s.trouble[id] = says
}

// load reads the folders again when something changed. The caller holds mu.
func (s *Shelf) load() {
	dir := brought()
	if s.items != nil && strings.HasPrefix(s.seen, dir+"\n") && time.Since(s.looked) < time.Second {
		return
	}
	s.looked = time.Now()
	state := dir + "\n" + fmt.Sprintln(s.changes) + stateOf(dir)
	if s.items != nil && state == s.seen {
		return
	}
	s.seen, s.items, s.wrong = state, nil, nil
	if s.shipped == nil {
		all, err := foldersOf(shipped.Folders)
		if err != nil {
			panic(err) // a test reads them all
		}
		s.shipped = all
	}
	for _, it := range s.shipped {
		it.Kept = s.kept[it.ID]
		s.items = append(s.items, it)
	}
	ready := s.ofInstallation(dir)
	for id, k := range s.kept {
		if k.From == "" {
			continue
		}
		folder := filepath.Join(s.dir, "folders", id)
		it, err := folderOf(os.DirFS(folder))
		if err == nil && it.sum != k.Sum {
			err = errors.New("its folder is not the one any more to which somebody said yes")
		}
		it.Origin, it.Kept = Own, k
		s.put(it, folder, err)
	}
	for i := range s.items {
		it := &s.items[i]
		it.Given = it.isGiven()
		it.Ready = it.Given || slices.Contains(ready, it.ID)
	}
	slices.SortFunc(s.items, func(a, b Item) int {
		return cmp.Or(strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)), strings.Compare(a.ID, b.ID))
	})
	s.knowGit()
	s.endsCalls()
}

// put lays a connector of the installation or of a person on the shelf, unless something speaks against that.
func (s *Shelf) put(it Item, where string, err error) {
	if err == nil {
		err = it.standsAlone()
	}
	if err == nil && it.Origin == Own {
		err = it.ofPerson()
	}
	if err == nil && slices.ContainsFunc(s.items, func(o Item) bool { return o.ID == it.ID }) {
		err = fmt.Errorf("there is a connector %s already", it.ID)
	}
	for i := range s.items {
		if err == nil {
			err = it.sharesVariable(&s.items[i].Connector)
		}
	}
	if err != nil {
		s.wrong = append(s.wrong, fmt.Sprintf("%s: %v", where, err))
		return
	}
	if it.Origin == Own { // they are for the whole Agenity, so they are its installation's to say
		it.Settings = Settings{}
	}
	it.scope()
	s.items = append(s.items, it)
}

// standsAlone says what is wrong with the names in a connector that did not come with Agenity: each one begins with its
// own, so that none takes the place of something else.
func (c *Connector) standsAlone() error {
	// add, own, job, jobs and embedded are words in the addresses of the page, and two are chosen where no connector is.
	for _, taken := range []string{"add", "own", "job", "jobs", "embedded", builtin.Nobody, builtin.Gone, register.InBrowser, register.OnDevice, register.Here, register.InCluster, register.AtService} {
		if c.ID == taken {
			return fmt.Errorf("the id %s is a word of Agenity", taken)
		}
	}
	for _, g := range c.Gives {
		if g.Voice != nil && g.Voice.Page != nil {
			return errors.New("page is for the voices that come with Agenity: such a program is a part of its page")
		}
		if g.ID != c.ID && !strings.HasPrefix(g.ID, c.ID+"-") {
			return fmt.Errorf("gives: the id %s has to be %s, or to begin with %s-", g.ID, c.ID, c.ID)
		}
	}
	return nil
}

// ofPerson says what is wrong with a connector that a person adds: it can only give, and takes nothing of the
// installation but the accounts that somebody connects for it.
func (c *Connector) ofPerson() error {
	if !c.Settings.none() {
		return errors.New("settings are for the connectors that an installation brings")
	}
	for _, a := range c.Asks {
		if slices.ContainsFunc(a.Fields, func(f Field) bool { return f.Setting != "" }) {
			return errors.New("setting is for the connectors that an installation brings: it names one of its variables")
		}
	}
	for _, g := range c.Gives {
		file := ""
		if c := g.Code; c != nil {
			file = cmp.Or(field("key_file", c.KeyFile), field("client_id_file", c.ClientIDFile), field("client_secret_file", c.ClientSecretFile))
		} else if g.Models != nil {
			file = field("key_file", g.Models.KeyFile)
		}
		if file != "" {
			return fmt.Errorf("%s is for the connectors that an installation brings: it is a file beside Agenity", file)
		}
		if g.Map != nil && len(g.Map.Leaves) > 0 {
			return errors.New("leaves is for the connectors that an installation brings: what agents make in such a folder is not handed over")
		}
		if g.Form == FormImage {
			return fmt.Errorf("the form %s is for the tools that are part of Agenity. One of your own has the form %s", FormImage, Forms(g.Kind)[0])
		}
		if g.Models != nil && g.Models.Env != "" {
			return errors.New("env is for the connectors that an installation brings: it names one of its variables. Agents reach the models of this one through Agenity, and need no key")
		}
	}
	return nil
}

// field is its name when there is something in it.
func field(name, is string) string {
	if is == "" {
		return ""
	}
	return name
}

// scope gives the accounts of a connector names that only it can have: no ID of ours has a dot. So none asks for an
// account that somebody has given to another one.
func (c *Connector) scope() {
	of := func(id string) string {
		if id == "" {
			return ""
		}
		return c.ID + "." + id
	}
	c.Asks, c.Gives = slices.Clone(c.Asks), slices.Clone(c.Gives)
	for i := range c.Asks {
		c.Asks[i].ID = of(c.Asks[i].ID)
	}
	for i := range c.Gives {
		c.Gives[i].Account = of(c.Gives[i].Account)
		if s := c.Gives[i].SignIn; s != nil && s.People != nil {
			is, people := *s, *s.People
			people.Account = of(people.Account)
			is.People = &people
			c.Gives[i].SignIn = &is
		}
	}
}

// ofInstallation lays the connectors of the installation on the shelf, and finds which ones it has connected.
func (s *Shelf) ofInstallation(dir string) (ready []string) {
	entries, err := os.ReadDir(dir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		s.wrong = append(s.wrong, err.Error())
	}
	for _, e := range entries {
		at := filepath.Join(dir, e.Name())
		if strings.HasPrefix(e.Name(), ".") { // a mounted ConfigMap has such folders
			continue
		}
		if info, err := os.Stat(at); err == nil && info.IsDir() {
			it, err := folderOf(os.DirFS(at))
			it.Origin, it.Kept = Brought, s.kept[it.ID]
			s.put(it, at, err)
			continue
		}
		if ext := path.Ext(e.Name()); ext != ".yaml" && ext != ".yml" {
			continue
		}
		b, err := os.ReadFile(at)
		if err != nil {
			s.wrong = append(s.wrong, err.Error())
			continue
		}
		if ids, is, err := connected(b); is {
			if err != nil {
				s.wrong = append(s.wrong, fmt.Sprintf("%s: %v", at, err))
			}
			ready = append(ready, ids...)
			continue
		}
		c, err := Parse(b)
		if err == nil && c.Adapter != "" {
			err = errors.New("one with an adapter needs a folder")
		}
		it := Item{Connector: c, Origin: Brought, Kept: s.kept[c.ID], files: Files{FileName: b}, sum: Files{FileName: b}.Sum()}
		it.Picture = ""
		s.put(it, at, err)
	}
	return ready
}

// connected reads the file that says what the installation has connected.
func connected(b []byte) (ids []string, is bool, err error) {
	var v struct {
		Version    string   `yaml:"version"`
		Kind       string   `yaml:"kind"`
		Connectors []string `yaml:"connectors"`
	}
	if yaml.Unmarshal(b, &v) != nil || v.Kind != "connected" {
		return nil, false, nil
	}
	d := yaml.NewDecoder(bytes.NewReader(b))
	d.KnownFields(true)
	if err := d.Decode(&v); err != nil {
		return nil, true, err
	}
	return v.Connectors, true, nil
}

// stateOf changes when a file below a folder does.
func stateOf(dir string) (state string) {
	_ = filepath.WalkDir(dir, func(p string, _ fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if info, err := os.Stat(p); err == nil {
			state += fmt.Sprintln(p, info.Size(), info.ModTime().UnixNano())
		}
		return nil
	})
	return state
}

// foldersOf reads the connectors that come with Agenity. Each is a folder like that of anybody else.
func foldersOf(folders fs.FS) (all []Item, err error) {
	dirs, err := fs.ReadDir(folders, ".")
	if err != nil {
		return nil, err
	}
	all = []Item{}
	for _, d := range dirs {
		if !d.IsDir() {
			continue
		}
		folder, err := fs.Sub(folders, d.Name())
		if err != nil {
			return nil, err
		}
		it, err := folderOf(folder)
		if err == nil && it.ID != d.Name() {
			err = fmt.Errorf("its id is %s", it.ID)
		}
		if err != nil {
			return nil, fmt.Errorf("connectors/%s: %w", d.Name(), err)
		}
		it.Origin = BuiltIn
		all = append(all, it)
	}
	return all, nil
}

// folderOf reads the folder of a connector.
func folderOf(folder fs.FS) (it Item, err error) {
	files, err := FilesOf(folder)
	if err != nil {
		return it, err
	}
	b, ok := files[FileName]
	if !ok {
		return it, fmt.Errorf("there is no file %s", FileName)
	}
	return itemOf(files, b)
}

// itemOf is the connector of a folder whose file is b.
func itemOf(files Files, b []byte) (it Item, err error) {
	if it.Connector, err = Parse(b); err != nil {
		return it, err
	}
	if it.Picture != "" && len(files[it.Picture]) == 0 {
		return it, fmt.Errorf("picture: there is no file %s", it.Picture)
	}
	it.files, it.sum = files, files.Sum()
	if it.Adapter != "" {
		program := it.program()
		program[FileName] = []byte(it.Adapter) // which of its files is started
		it.mark = ProgramMark + program.Sum()
	}
	return it, nil
}

func now() time.Time { return time.Now().UTC().Truncate(time.Second) }

// Sign is the picture of a connector, and what kind of file it is.
func (it Item) Sign() (b []byte, mime string) {
	if b = it.files[it.Picture]; len(b) == 0 {
		return nil, ""
	}
	if path.Ext(it.Picture) == ".svg" {
		return b, "image/svg+xml"
	}
	return b, "image/png"
}
