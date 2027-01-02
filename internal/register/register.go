// Package register holds what can change without a new release: which coding programs there
// are, which sources of models, which places an agent can run in, which voices, and which Git
// servers the installation brings. See docs/adr/0002-registers-instead-of-lists-in-the-code.md.
//
// The entries that come with the program lie beside this file, and those of each provider in the
// folder of its connector (Plug). A folder of the installation (AGENITY_REGISTER_DIR, else
// /etc/agenity/register) adds entries and replaces them by their id. A change there counts without a restart. An entry that is wrong is left out with its
// reason, and the last good one of that file stays. A second folder (Added) holds the sources
// of models that people added on the page.
package register

import (
	"bytes"
	"cmp"
	"embed"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/agenity-org/agenity/internal/fit"
	"github.com/agenity-org/agenity/internal/forge"
	"github.com/agenity-org/agenity/internal/quota"
	"gopkg.in/yaml.v3"
)

//go:embed shipped/*.yaml
var shipped embed.FS

const version = "agenity.org/v1"

// The interfaces that a source of models offers and a program speaks.
const (
	OpenAIChat        = "openai-chat"        // POST {address}/chat/completions
	AnthropicMessages = "anthropic-messages" // POST {address}/v1/messages
	Gemini            = "gemini"
	Own               = "own" // the program's own sign-in; nobody else can use it
	// OpenAIAudio is for the page and not for programs: POST {address}/audio/transcriptions
	// and {address}/audio/speech.
	OpenAIAudio = "openai-audio"
)

var interfaces = []string{OpenAIChat, AnthropicMessages, Gemini, Own, OpenAIAudio}

// Program says how a coding program is started and what it needs.
type Program struct {
	ID    string `yaml:"id" json:"id"`
	Name  string `yaml:"name" json:"name"`
	About string `yaml:"about" json:"about"`
	// Adapter names the code for what values cannot say. Empty: none is needed.
	Adapter string `yaml:"adapter" json:"-"`
	Command struct {
		Binary string   `yaml:"binary"`
		Args   []string `yaml:"args"`
	} `yaml:"command" json:"-"`
	// Drive are the ways in which Agenity can talk with it, the best one first: WayACP and
	// WayTerminal. Empty is the terminal alone.
	Drive []string `yaml:"drive" json:"-"`
	// ACP is how it is started to speak the Agent Client Protocol. Its settings stay those of the terminal, so it
	// can go back to that: what has to differ stands in variables.
	ACP struct {
		Binary string            `yaml:"binary"` // empty: that of Command
		Args   []string          `yaml:"args"`
		Env    map[string]string `yaml:"env"`
	} `yaml:"acp" json:"-"`
	Needs  []string `yaml:"needs" json:"-"` // variables it does not work without
	Speaks []string `yaml:"speaks" json:"speaks"`
	// AnySource: Agenity can give it the address of any source that offers what it speaks.
	// Without it the program knows only the sources whose key it takes.
	AnySource bool `yaml:"any_source" json:"any_source,omitempty"`
	Helpers   bool `yaml:"helpers" json:"helpers"` // it starts helpers of its own
	// MemoryMiB is what it comes to while it works, without the builds and tests that it starts.
	MemoryMiB int     `yaml:"memory_mib" json:"memory_mib,omitempty"`
	Hidden    bool    `yaml:"hidden" json:"hidden,omitempty"` // it can be started, and is not offered
	Keys      []Key   `yaml:"keys" json:"-"`
	SignIn    *SignIn `yaml:"sign_in" json:"-"`
	Model     struct {
		Arg string `yaml:"arg"`
		Env string `yaml:"env"`
		// WithSource: it wants provider/model, else only the name of the model.
		WithSource bool `yaml:"with_source"`
		// Address and Key are arguments too, for a program that knows no maker: the address of the source, and the name of the
		// variable with its key.
		Address string `yaml:"address"`
		Key     string `yaml:"key"`
	} `yaml:"model" json:"-"`
	PromptArg string `yaml:"prompt_arg" json:"-"`
	Briefing  string `yaml:"briefing" json:"-"` // the file in its home that it reads at its start
	Settings  string `yaml:"settings" json:"-"` // the file in its home that names its tools
	// SettingsEnv names one more settings file. With it each agent has its own where many
	// share the home of the person, and the files there stay as they are.
	SettingsEnv string `yaml:"settings_env" json:"-"`
	// Ready stands on a line of its screen once it takes a message, "" when nobody knows such
	// words. {model} in it is the name of its model.
	Ready string `yaml:"ready" json:"-"`
	// Asks is the line of its screen on which it waits for Enter at every start, "" when it
	// does not. Agenity presses that key only while the line stands there as written.
	Asks string `yaml:"asks" json:"-"`
}

// Key puts a stored key into a variable.
type Key struct {
	Env  string `yaml:"env"`
	From string `yaml:"from"` // the kind of the stored account
}

// SignIn puts a stored sign-in into a file. Claude Code and Codex have only From: they keep
// their sign-in themselves, in a folder of the account.
type SignIn struct {
	From   string `yaml:"from"`
	Secret string `yaml:"secret"`
	File   string `yaml:"file"`
}

// Provider is a source of models.
type Provider struct {
	ID      string            `yaml:"id" json:"id"`
	Name    string            `yaml:"name" json:"name"`
	About   string            `yaml:"about" json:"about,omitempty"`
	Account string            `yaml:"account" json:"account"`   // the kind of the stored account
	Offers  map[string]string `yaml:"offers" json:"offers"`     // interface: address
	Env     string            `yaml:"env" json:"env,omitempty"` // the usual variable for its key
	// Programs are the coding programs that read its key from Env. It stands here, so no program names a maker and a maker
	// brings all of its own (docs/adr/0088).
	Programs []string `yaml:"programs" json:"-"`
	// KnownBy are those of them that know its address by themselves, each with the variable from which it reads the key. Only
	// Agenity says that, of the makers that come with it. No file can say it.
	KnownBy map[string]string `yaml:"-" json:"-"`
	GetKey  string            `yaml:"get_key" json:"get_key,omitempty"`
	Login   string            `yaml:"login" json:"login,omitempty"` // the command that signs in on the machine itself
	// Hosts are those that a program of this maker talks with, where it signs in itself. An agent in a container of its own
	// gets to these through Agenity and to no other (docs/adr/0092).
	Hosts  []string `yaml:"hosts" json:"-"`
	Models []Model  `yaml:"models" json:"models"`
	// KeyFile has the key of the installation. It counts for everybody who stored none under
	// Accounts, so the first person who opens Agenity has nothing to connect.
	KeyFile string `yaml:"key_file" json:"-"`
	// PerDay is how much all agents together may use of it in a day, in US dollars. 0 is no limit.
	PerDay float64 `yaml:"usd_per_day" json:"usd_per_day,omitempty"`
	// Speech says what it does for a conversation aloud.
	Speech *Speech `yaml:"speech" json:"speech,omitempty"`
	// Plan stands with a subscription that comes with a key, or to which a program of its
	// maker signs in and says how full it is (FormCodex). Its limits fill up and are fresh
	// again, and its agents hand over as those on Claude do (docs/adr/0017).
	Plan *Plan `yaml:"plan" json:"plan,omitempty"`
	// OfPerson: somebody here has added it, see internal/connectors. What the installation has for itself, its variables
	// and its files, never goes there. No file can say it.
	OfPerson bool `yaml:"-" json:"-"`
	// Faults are its own sentences for answers that are no good ones, and what they mean. Its connector has them.
	Faults []Fault `yaml:"-" json:"-"`
}

// Plan is where the maker of a subscription says how full its limits are.
type Plan struct {
	Ask  string `yaml:"ask" json:"-"`     // the address, asked with the key of the plan
	Form string `yaml:"form" json:"form"` // of the answer, see internal/quota
	// Alone: when it is nearly used up, its agents go on at another maker only, never on a
	// second subscription of the same one.
	Alone bool `yaml:"alone" json:"-"`
}

// FormCodex is the plan that Codex itself is asked about.
const FormCodex = "codex"

// Speech is a source that writes down what a person says, reads out what an agent writes, or
// both. It offers OpenAIAudio.
type Speech struct {
	Listen string   `yaml:"listen" json:"listen,omitempty"` // the model that writes down
	Speak  string   `yaml:"speak" json:"speak,omitempty"`   // the model that reads out
	Voices []string `yaml:"voices" json:"voices,omitempty"` // of Speak; the first one is taken
	// Languages it knows, such as en. For others the page takes what the browser can do.
	Languages []string `yaml:"languages" json:"languages,omitempty"`
}

// Model is one model of a provider. Money is in US dollars for a million tokens.
type Model struct {
	ID      string `yaml:"id" json:"id"`
	Name    string `yaml:"name" json:"name,omitempty"`
	Context int    `yaml:"context" json:"context,omitempty"`
	Answer  int    `yaml:"answer" json:"answer,omitempty"` // its longest answer
	Price   *Price `yaml:"price" json:"price,omitempty"`
	Limits  struct {
		TokensPerMinute int `yaml:"tokens_per_minute" json:"tokens_per_minute,omitempty"`
		Together        int `yaml:"together" json:"together,omitempty"` // calls at the same time
	} `yaml:"limits" json:"limits"`
	// Measured is the share of points, 0 to 1, that it reached for a kind of work.
	Measured map[string]float64 `yaml:"measured" json:"measured,omitempty"`
	// Leads: a person who has an account for it begins with it as the lead. It is a choice of
	// whoever wrote the file, for models that nobody has measured.
	Leads bool `yaml:"leads" json:"leads,omitempty"`
	// Speaks marks the model for Agenity itself: one that answers at once and keeps to what it knows.
	// One of a source that is paid by use answers only while no subscription does.
	Speaks bool `yaml:"speaks" json:"speaks,omitempty"`
	// Tried says that we have put it to the questions of docs/adr/0019 as Agenity itself, through
	// this source.
	Tried bool `yaml:"tried" json:"-"`
	// Starts: an agent for which nobody chose a model starts with it, when it has the key. The lowest number goes first.
	Starts int `yaml:"starts" json:"-"`
	// Skills was how many skills help it. A file of an installation may have it still; what a
	// model gets is measured now (internal/fit).
	Skills int `yaml:"skills" json:"-"`
}

// Price is what a model costs.
type Price struct {
	In     float64 `yaml:"in" json:"in"`
	Cached float64 `yaml:"cached" json:"cached"` // what comes from the maker's cache; 0 is like In
	Out    float64 `yaml:"out" json:"out"`
	// Written is for input that the maker puts into its cache, where its form names such tokens; 0 is a quarter more than In.
	Written float64 `yaml:"written" json:"written,omitempty"`
	Peak    *Peak   `yaml:"peak" json:"peak,omitempty"`
	Long    *Long   `yaml:"long" json:"long,omitempty"`
}

// Long is the price of a whole call that has more tokens in than Over.
type Long struct {
	Over    int64   `yaml:"over" json:"over"`
	In      float64 `yaml:"in" json:"in"`
	Cached  float64 `yaml:"cached" json:"cached"`
	Out     float64 `yaml:"out" json:"out"`
	Written float64 `yaml:"written" json:"written,omitempty"`
}

// For is the price of a call with so many tokens in.
func (p Price) For(in int64) Price {
	if l := p.Long; l != nil && in > l.Over {
		p.In, p.Cached, p.Out, p.Written = l.In, l.Cached, l.Out, l.Written
	}
	p.Long = nil
	return p
}

// Peak are hours of the working days, Monday to Friday, in which a model costs more.
type Peak struct {
	Times float64  `yaml:"times" json:"times"`
	UTC   []string `yaml:"utc" json:"utc"` // "01:00-04:00"
}

// writtenMore is how much more than for other input is taken for what goes into the cache, when the price does not say it.
const writtenMore = 0.25

// More is what so many tokens cost beside the price of other input, because the maker put them into its cache.
func (p Price) More(written int64, at time.Time) float64 {
	return Price{In: cmp.Or(p.Written, (1+writtenMore)*p.In) - p.In, Peak: p.Peak}.Of(written, 0, 0, at)
}

// Of is what so many tokens cost at that moment, in US dollars. in includes cached.
func (p Price) Of(in, cached, out int64, at time.Time) float64 {
	p = p.For(in)
	usd := (float64(in-cached)*p.In + float64(cached)*cmp.Or(p.Cached, p.In) + float64(out)*p.Out) / 1e6
	at = at.UTC()
	if p.Peak == nil || at.Weekday() == time.Saturday || at.Weekday() == time.Sunday {
		return usd
	}
	for _, hours := range p.Peak.UTC {
		if from, to, _ := strings.Cut(hours, "-"); at.Format("15:04") >= from && at.Format("15:04") < to {
			return usd * p.Peak.Times
		}
	}
	return usd
}

// Place is where an agent can run.
type Place struct {
	ID      string `yaml:"id" json:"id"`
	Name    string `yaml:"name" json:"name"`
	About   string `yaml:"about" json:"about,omitempty"`
	Trust   string `yaml:"trust" json:"trust"` // own, checked or stranger
	Account string `yaml:"account" json:"account,omitempty"`
	Address string `yaml:"address" json:"address,omitempty"`
	GetKey  string `yaml:"get_key" json:"get_key,omitempty"`
	// PerHour is for one size there: a processor or 2 GB of memory, whichever is more.
	PerHour float64 `yaml:"usd_per_hour" json:"usd_per_hour,omitempty"`
	// Ready: this Agenity knows how to start agents there. Whether the place takes one now it
	// says itself.
	Ready bool `yaml:"ready" json:"ready"`
	// Image is that of the agents there, "" when the place knows it. Without a tag it is the
	// one that was made with this Agenity.
	Image string `yaml:"image" json:"-"`
	// Internet: programs there reach other computers, which an agent needs to call home.
	Internet bool `yaml:"internet" json:"-"`
	// Levels are how much it can keep from the owners of its computers, see internal/places.
	Levels []string `yaml:"levels" json:"levels,omitempty"`
	// Brought: the entry is one of the installation and did not come with the program.
	Brought bool `yaml:"-" json:"-"`
}

// Git is a Git server that the installation brings. With a key_file it is an account that is
// connected already; without one a person connects their own, and has no address to type.
type Git struct {
	ID      string `yaml:"id"`
	Name    string `yaml:"name"`
	Server  string `yaml:"server"` // the kind, see internal/forge
	Address string `yaml:"address"`
	KeyFile string `yaml:"key_file"` // a file with a token
	// ClientID is Agenity's registration at this server, for a sign-in instead of
	// a token: OAuth 2, authorization code with PKCE. The way back is <--public-url>/api/v1/git-accounts/callback.
	// ClientIDFile is a file with it instead, for a server that makes the ID up (see Client).
	// ClientSecretFile is a file with the secret of the client; without one it has to be a public client there.
	ClientID         string `yaml:"client_id"`
	ClientIDFile     string `yaml:"client_id_file"`
	ClientSecretFile string `yaml:"client_secret_file"`
	// Adapted says that the adapter of a connector speaks for it, so Server is a kind of its own.
	Adapted bool `yaml:"-"`
}

// Set is one state of all registers. Nobody changes it.
type Set struct {
	Programs  []Program
	Providers []Provider
	Places    []Place
	Git       []Git
	Voices    []Voice
	// Connectors are those that give something here, by their id.
	Connectors map[string]Brief
	Problems   []string            // what was left out, and why
	shows      map[string][]string // see Shows
	// Fits say how much of a skill the models need, as the connectors of their makers do.
	Fits  []fit.Entry
	names map[string]string // see NameOf
}

// Program finds a program by its id.
func (s *Set) Program(id string) (Program, bool) {
	return find(s.Programs, id, func(p Program) string { return p.ID })
}

// Provider finds a source of models by its id.
func (s *Set) Provider(id string) (Provider, bool) {
	return find(s.Providers, id, func(p Provider) string { return p.ID })
}

// Starts are the models with which an agent starts for which nobody chose one, each behind its source. The first one goes first.
func (s *Set) Starts() (all []Provider) {
	for _, p := range s.Providers {
		for _, m := range p.Models {
			if m.Starts > 0 {
				p.Models = []Model{m}
				all = append(all, p)
			}
		}
	}
	slices.SortStableFunc(all, func(a, b Provider) int { return a.Models[0].Starts - b.Models[0].Starts })
	return all
}

// Voice finds a way to talk aloud by its id.
func (s *Set) Voice(id string) (Voice, bool) {
	return find(s.Voices, id, func(v Voice) string { return v.ID })
}

// Adapter names the code that knows how the program id behaves: that of its entry, else its
// own id. The rest of Agenity asks for this and never for the name of a program.
func Adapter(id string) string {
	p, _ := Current().Program(id)
	return cmp.Or(p.Adapter, id)
}

// The ways in which Agenity talks with a program (docs/adr/0041).
const (
	WayACP      = "acp"
	WayTerminal = "terminal"
)

// SpeaksACP says whether Agenity talks with it over ACP, where nothing speaks against that.
func (p Program) SpeaksACP() bool { return len(p.Drive) > 0 && p.Drive[0] == WayACP }

// ClaudeCode is the adapter of Claude Code, and the program that starts when nobody names one.
const ClaudeCode = "claude-code"

// Codex is the adapter of Codex. As Claude Code it keeps its sign-in itself.
const Codex = "codex"

// IsClaude says whether the program id is Claude Code.
func IsClaude(id string) bool { return Adapter(id) == ClaudeCode }

func find[T any](all []T, id string, of func(T) string) (T, bool) {
	if i := slices.IndexFunc(all, func(v T) bool { return of(v) == id }); i >= 0 {
		return all[i], true
	}
	var none T
	return none, false
}

// Fits says over which interface a program can use a source of models, or "".
func Fits(p Program, s Provider) string {
	if p.SignIn != nil && p.SignIn.From == s.Account {
		return Own
	}
	if !p.AnySource && !slices.ContainsFunc(p.Keys, func(k Key) bool { return k.From == s.Account }) {
		return ""
	}
	for _, i := range p.Speaks {
		if _, ok := s.Offers[i]; ok {
			return i
		}
	}
	return ""
}

// OwnName is a chosen model as the program calls it: one with a sign-in of its own knows no
// sources, so claude/claude-haiku-5-5 is claude-haiku-5-5 there. Any other choice stays.
func (s *Set) OwnName(p Program, choice string) string {
	choice = strings.TrimSpace(choice)
	id, model, _ := strings.Cut(choice, "/")
	if source, ok := s.Provider(id); ok && model != "" && Fits(p, source) == Own {
		return model
	}
	return choice
}

var (
	mu      sync.Mutex
	current *Set
	seen    string    // the state of the folder that current was made from
	looked  time.Time // when the folder was looked at
	good    = map[string]entry{}
	addedIn string // see Added
)

// Added names the folder for the sources of models that people add on the page. Nothing else
// is taken from there: a program names a command.
func Added(dir string) {
	mu.Lock()
	defer mu.Unlock()
	addedIn, looked = dir, time.Time{}
}

func folder() string { return cmp.Or(os.Getenv("CHEPHERD_REGISTER_DIR"), "/etc/agenity/register") }

// Current is the state of the registers now.
func Current() *Set {
	mu.Lock()
	defer mu.Unlock()
	dir := folder()
	if current != nil && strings.HasPrefix(seen, dir+"\n") && time.Since(looked) < time.Second {
		return current
	}
	looked = time.Now()
	files, state, why := list(dir)
	var added []string
	if addedIn != "" {
		theirs, theirState, theirWhy := list(addedIn)
		added, state, why = theirs, state+theirState, cmp.Or(why, theirWhy)
	}
	var plugs Entries
	if plugged != nil {
		var theirs string
		plugs, theirs = plugged()
		state += theirs
	}
	if current == nil || state != seen {
		current, seen = build(plugs, added, files, why), state
	}
	return current
}

// Programs are those that come with Agenity, whatever an installation adds to them. Nobody else is asked for it, so a
// connector can look at them while it is read.
var Programs = sync.OnceValue(func() []Program { return build(Entries{}, nil, nil, "").Programs })

// Shows are the addresses at which the files of Agenity and of its installation, and the models that people have added, show an
// account of this kind. What connectors give is not among them: for that see internal/connectors.
func (s *Set) Shows(account string) []string { return s.shows[account] }

// IDs are those of everything in it.
func (s *Set) IDs() map[string]bool {
	all := map[string]bool{}
	for _, p := range s.Programs {
		all[p.ID] = true
	}
	for _, p := range s.Providers {
		all[p.ID] = true
	}
	for _, p := range s.Places {
		all[p.ID] = true
	}
	for _, g := range s.Git {
		all[g.ID] = true
	}
	for _, v := range s.Voices {
		all[v.ID] = true
	}
	return all
}

// Changed makes the next Current look at the folders at once.
func Changed() {
	mu.Lock()
	defer mu.Unlock()
	looked = time.Time{}
}

// list finds the entries of the installation. The state changes when a file does.
func list(dir string) (files []string, state, why string) {
	state = dir + "\n"
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if p != dir && strings.HasPrefix(d.Name(), ".") { // a mounted ConfigMap has such folders
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if ext := filepath.Ext(p); ext != ".yaml" && ext != ".yml" {
			return nil
		}
		info, err := os.Stat(p) // it can be a link
		if err != nil || !info.Mode().IsRegular() {
			return err
		}
		files = append(files, p)
		state += fmt.Sprintln(p, info.Size(), info.ModTime().UnixNano())
		return nil
	})
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		why = err.Error()
		state += why
	}
	return files, state, why
}

// entry is one of the four.
type entry struct {
	program  *Program
	provider *Provider
	place    *Place
	voice    *Voice
	git      *Git
}

// build puts the entries together. Those that people added go before those of the
// installation, which replace them by their id. What a connector gives replaces nothing.
func build(plugs Entries, added, files []string, why string) *Set {
	programs, providers, places, servers, voices := map[string]Program{}, map[string]Provider{}, map[string]Place{}, map[string]Git{}, map[string]Voice{}
	s := &Set{Connectors: plugs.Connectors, Problems: plugs.Problems, shows: map[string][]string{}, Fits: plugs.Fits, names: plugs.Names}
	if why != "" {
		s.Problems = append(s.Problems, why)
	}
	shows := func(account, address string) {
		if account != "" && address != "" {
			s.shows[account] = append(s.shows[account], address)
		}
	}
	take := func(e entry) {
		switch {
		case e.program != nil:
			programs[e.program.ID] = *e.program
		case e.provider != nil:
			providers[e.provider.ID] = e.provider.inThePlaceOf(providers[e.provider.ID])
			for _, at := range e.provider.Offers {
				shows(e.provider.Account, at)
			}
			if e.provider.Plan != nil {
				shows(e.provider.Account, e.provider.Plan.Ask)
			}
		case e.place != nil:
			places[e.place.ID] = *e.place
			shows(e.place.Account, e.place.Address)
		case e.git != nil:
			servers[e.git.ID] = *e.git
		case e.voice != nil:
			voices[e.voice.ID] = *e.voice
			for _, at := range e.voice.At {
				shows(at.Account, at.Address)
			}
		}
	}
	_ = fs.WalkDir(shipped, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := shipped.ReadFile(p)
		if err == nil {
			err = parse(b, nil, take)
		}
		if err != nil {
			panic(path.Join("internal/register", p) + ": " + err.Error()) // a test reads them all
		}
		return nil
	})
	s.Problems = append(s.Problems, slices.Concat(
		plug(providers, plugs.Providers, func(p Provider) string { return p.ID }),
		plug(places, plugs.Places, func(p Place) string { return p.ID }),
		plug(servers, plugs.Git, func(g Git) string { return g.ID }),
		plug(voices, plugs.Voices, func(v Voice) string { return v.ID }))...)
	for i, f := range append(slices.Clone(added), files...) {
		theirs := i < len(added)
		var all []entry
		b, err := os.ReadFile(f)
		if err == nil {
			err = parse(b, plugs.Connectors, func(e entry) { all = append(all, e) })
		}
		if err != nil {
			s.Problems = append(s.Problems, fmt.Sprintf("%s: %v", f, err))
		}
		for i, e := range all {
			good[fmt.Sprint(f, i)] = e
		}
		for i := len(all); err != nil; i++ { // what was right before stays
			e, ok := good[fmt.Sprint(f, i)]
			if !ok {
				break
			}
			all = append(all, e)
		}
		for _, e := range all {
			if e.place != nil {
				e.place.Brought = true
			}
			if !theirs || e.provider != nil {
				take(e)
			}
		}
	}
	s.Problems = append(s.Problems, keysOf(providers, programs)...)
	heardBy(voices, plugs.Voices)
	for _, p := range providers {
		for i, m := range p.Models {
			p.Models[i].Name = cmp.Or(m.Name, s.NameIn(p.ID, m.ID))
		}
	}
	s.Programs, s.Providers, s.Places, s.Git, s.Voices = inOrder(programs), inOrder(providers), inOrder(places), inOrder(servers), inOrder(voices)
	return s
}

// heardBy names the program in the page for each voice OnDevice whose file says none, such as that of an installation which keeps
// the model at an address of its own: it is that of the connectors.
func heardBy(voices map[string]Voice, plugged []Voice) {
	by := ""
	for _, v := range plugged {
		if at, is := v.Place(OnDevice); is {
			by = cmp.Or(by, at.By)
		}
	}
	for id, v := range voices {
		v.At = slices.Clone(v.At)
		for i := range v.At {
			if v.At[i].Place == OnDevice {
				v.At[i].By = cmp.Or(v.At[i].By, by)
			}
		}
		voices[id] = v
	}
}

// inThePlaceOf is a maker of a file that replaces another one of the same account. What the file says nothing of stays as it
// was: the programs that read its key, the hosts that its own program talks with, and the models with which an agent begins.
func (p Provider) inThePlaceOf(was Provider) Provider {
	if p.Account != was.Account {
		return p
	}
	p.KnownBy = was.KnownBy
	if p.Programs == nil {
		p.Programs = was.Programs
	}
	if p.Hosts == nil {
		p.Hosts = was.Hosts
	}
	if slices.ContainsFunc(p.Models, func(m Model) bool { return m.Starts != 0 }) {
		return p
	}
	p.Models = slices.Clone(p.Models)
	for i := range p.Models {
		old, _ := find(was.Models, p.Models[i].ID, func(m Model) string { return m.ID })
		p.Models[i].Starts = old.Starts
	}
	return p
}

// keysOf decides who reads which key. A program whose own file names keys gets those and no more. The others get those of the
// makers that name them: each where Agenity can tell it the address of the maker, else where it knows that by itself.
func keysOf(providers map[string]Provider, programs map[string]Program) (problems []string) {
	saysIt := map[string]bool{}
	for id, p := range programs {
		saysIt[id] = p.Keys != nil
	}
	for _, id := range slices.Sorted(maps.Keys(providers)) {
		p := providers[id]
		if p.OfPerson {
			continue
		}
		wrong := func(says, to string) {
			problems = append(problems, fmt.Sprintf("%s: programs: "+says, id, to))
		}
		for _, to := range p.Programs {
			program, is := programs[to]
			variable, known := p.KnownBy[to]
			switch {
			case !is:
				wrong("there is no program %q", to)
			case saysIt[to]:
				if !known && !slices.ContainsFunc(program.Keys, func(k Key) bool { return k.From == p.Account }) {
					wrong("the file of %s names its keys, and that of this maker is none of them", to)
				}
			case !known && !program.AnySource && program.Model.Address == "":
				wrong("nobody can tell %s an address, so it gets no key of this maker. When it knows the maker, its own file can name the key", to)
			default:
				program.Keys = append(slices.Clone(program.Keys), Key{Env: cmp.Or(variable, p.Env), From: p.Account})
				programs[to] = program
			}
		}
	}
	return problems
}

var (
	dated   = regexp.MustCompile(`-20\d{6}$`)
	numbers = regexp.MustCompile(`(\d)-(\d{1,2})(-|$)`)
)

// NameOf is what a person reads for the ID of a model whose entry has no name, or that has no entry: "Opus 5.6" for
// claude-opus-5-6. The connector of its maker says how such an ID begins and which words stand for that. Any other ID is the
// only name that there is, and stays as it is.
func NameOf(id string) string { return Current().NameOf(id) }

// NameOf is the one with the makers of this set.
func (s *Set) NameOf(id string) string {
	id = strings.TrimSpace(id)
	source, _, _ := strings.Cut(id, "/")
	return s.NameIn(source, id)
}

// NameIn is the name of a model of this source. What the connector of a person says holds for its own source alone.
func (s *Set) NameIn(source, id string) string {
	bare := dated.ReplaceAllString(strings.TrimSuffix(id[strings.LastIndex(id, "/")+1:], "[1m]"), "")
	begin, rest, _ := strings.Cut(bare, "-")
	front, known := s.names[source+"/"+begin]
	if !known {
		front, known = s.names[begin]
	}
	if !known || rest == "" && front == "" {
		return id
	}
	words := strings.Split(numbers.ReplaceAllString(rest, "$1.$2$3"), "-")
	for i, w := range words {
		words[i] = strings.ToUpper(w[:min(1, len(w))]) + w[min(1, len(w)):]
	}
	return strings.TrimRight(front+strings.Join(words, " "), " -")
}

func inOrder[T any](m map[string]T) []T {
	out := make([]T, 0, len(m))
	for _, id := range slices.Sorted(maps.Keys(m)) {
		out = append(out, m[id])
	}
	return out
}

// plug adds the entries of connectors. One whose id is taken already is left out.
func plug[T any](all map[string]T, those []T, of func(T) string) (problems []string) {
	for _, one := range those {
		if _, taken := all[of(one)]; taken {
			problems = append(problems, fmt.Sprintf("%s: this id is taken, so what a connector gives under it is left out", of(one)))
			continue
		}
		all[of(one)] = one
	}
	return problems
}

// parse reads the entries of one file, apart from each other by a line "---". It stops at
// the first that is wrong. known are the connectors, at which a voice can be.
func parse(b []byte, known map[string]Brief, take func(entry)) error {
	d := yaml.NewDecoder(bytes.NewReader(b))
	for n := 1; ; n++ {
		var node yaml.Node
		if err := d.Decode(&node); errors.Is(err, io.EOF) {
			return nil
		} else if err != nil {
			return err
		}
		e, err := one(&node)
		if err == nil && e.voice != nil {
			err = e.voice.isAt(known)
		}
		if err != nil {
			return fmt.Errorf("entry %d: %w", n, err)
		}
		take(e)
	}
}

type head struct {
	Version string `yaml:"version"`
	Kind    string `yaml:"kind"`
}

func one(node *yaml.Node) (e entry, err error) {
	var h head
	if err := node.Decode(&h); err != nil {
		return e, err
	}
	if h.Version != version {
		return e, fmt.Errorf("version is %q, want %q", h.Version, version)
	}
	switch h.Kind {
	case "program":
		var v struct {
			head    `yaml:",inline"`
			Program `yaml:",inline"`
		}
		if err = strictly(node, &v); err == nil {
			err = v.Program.check()
		}
		e.program = &v.Program
	case "provider":
		var v struct {
			head     `yaml:",inline"`
			Provider `yaml:",inline"`
		}
		if err = strictly(node, &v); err == nil {
			err = v.Provider.check()
		}
		e.provider = &v.Provider
	case "place":
		var v struct {
			head  `yaml:",inline"`
			Place `yaml:",inline"`
		}
		if err = strictly(node, &v); err == nil {
			err = v.Place.check()
		}
		e.place = &v.Place
	case "git":
		var v struct {
			head `yaml:",inline"`
			Git  `yaml:",inline"`
		}
		if err = strictly(node, &v); err == nil {
			err = v.check()
		}
		e.git = &v.Git
	case "voice":
		var v struct {
			head  `yaml:",inline"`
			Voice `yaml:",inline"`
		}
		if err = strictly(node, &v); err == nil {
			err = v.Voice.check()
		}
		e.voice = &v.Voice
	default:
		err = fmt.Errorf("kind is %q, want program, provider, place, voice or git", h.Kind)
	}
	return e, err
}

// strictly refuses a field that nobody knows: a name with a slip in it would be without effect.
func strictly(node *yaml.Node, into any) error {
	b, err := yaml.Marshal(node)
	if err != nil {
		return err
	}
	d := yaml.NewDecoder(bytes.NewReader(b))
	d.KnownFields(true)
	return d.Decode(into)
}

var (
	isID       = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,39}$`)
	isVariable = regexp.MustCompile(`^[A-Z][A-Z0-9_]*$`)
	isLanguage = regexp.MustCompile(`^[a-z]{2,3}$`)
	isHours    = regexp.MustCompile(`^[0-2][0-9]:[0-5][0-9]-[0-2][0-9]:[0-5][0-9]$`)
)

func (p Program) check() error {
	if !isID.MatchString(p.ID) {
		return fmt.Errorf("id %q: small letters, digits and hyphens", p.ID)
	}
	if !filepath.IsAbs(p.Command.Binary) {
		return fmt.Errorf("%s: command.binary %q is no full path", p.ID, p.Command.Binary)
	}
	for _, i := range p.Speaks {
		if !slices.Contains(interfaces, i) {
			return fmt.Errorf("%s: speaks %q, want one of %s", p.ID, i, strings.Join(interfaces, ", "))
		}
	}
	for _, way := range p.Drive {
		if way != WayACP && way != WayTerminal {
			return fmt.Errorf("%s: drive: %q, want %s or %s", p.ID, way, WayACP, WayTerminal)
		}
	}
	if slices.Contains(p.Drive, WayACP) && p.ACP.Binary == "" && len(p.ACP.Args) == 0 {
		return fmt.Errorf("%s: drive: %s needs acp.args or acp.binary", p.ID, WayACP)
	}
	if p.ACP.Binary != "" && !filepath.IsAbs(p.ACP.Binary) {
		return fmt.Errorf("%s: acp.binary %q is no full path", p.ID, p.ACP.Binary)
	}
	for name := range p.ACP.Env {
		if !isVariable.MatchString(name) {
			return fmt.Errorf("%s: acp.env: %q is no name of a variable", p.ID, name)
		}
	}
	for _, k := range p.Keys {
		if !isVariable.MatchString(k.Env) || k.From == "" {
			return fmt.Errorf("%s: keys: %q from %q", p.ID, k.Env, k.From)
		}
	}
	if (p.Model.Address == "") != (p.Model.Key == "") || p.Model.Address != "" && (p.Model.Arg == "" || p.Model.WithSource) {
		return fmt.Errorf("%s: model: address and key go together, and with arg alone", p.ID)
	}
	if p.SettingsEnv != "" && !isVariable.MatchString(p.SettingsEnv) {
		return fmt.Errorf("%s: settings_env: %q is no name of a variable", p.ID, p.SettingsEnv)
	}
	for _, f := range []string{p.Briefing, p.Settings} {
		if f != "" && !filepath.IsLocal(f) {
			return fmt.Errorf("%s: %q does not lie in its home", p.ID, f)
		}
	}
	if s := p.SignIn; s != nil && (s.From == "" || p.Adapter != ClaudeCode && p.Adapter != Codex && (!filepath.IsLocal(s.Secret) || !filepath.IsLocal(s.File))) {
		return fmt.Errorf("%s: sign_in needs from, secret and file, both files without a folder above", p.ID)
	}
	return nil
}

func isAddress(address string) bool {
	u, err := url.Parse(address)
	return err == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Host != "" && u.User == nil
}

// Check says what is wrong with a source of models.
func (p Provider) Check() error { return p.check() }

// YAML is the file of a source of models.
func (p Provider) YAML() ([]byte, error) {
	return yaml.Marshal(struct {
		head     `yaml:",inline"`
		Provider `yaml:",inline"`
	}{head{version, "provider"}, p})
}

func (p Provider) check() error {
	if !isID.MatchString(p.ID) {
		return fmt.Errorf("id %q: small letters, digits and hyphens", p.ID)
	}
	if p.Account == "" {
		return fmt.Errorf("%s: account is missing", p.ID)
	}
	if p.Env != "" && !isVariable.MatchString(p.Env) {
		return fmt.Errorf("%s: env %q is no name of a variable", p.ID, p.Env)
	}
	if len(p.Programs) > 0 && p.Env == "" {
		return fmt.Errorf("%s: programs need env, the variable from which they read its key", p.ID)
	}
	if _, own := p.Offers[Own]; p.KeyFile != "" && (own || !filepath.IsAbs(p.KeyFile)) {
		return fmt.Errorf("%s: key_file %q: want the full path of a file with a key, and a source that takes one", p.ID, p.KeyFile)
	}
	if p.PerDay != 0 && (p.PerDay < 0 || slices.ContainsFunc(p.Models, func(m Model) bool { return m.Price == nil })) {
		return fmt.Errorf("%s: usd_per_day needs a sum above zero, and the price of each model", p.ID)
	}
	for i, address := range p.Offers {
		if !slices.Contains(interfaces, i) {
			return fmt.Errorf("%s: offers %q, want one of %s", p.ID, i, strings.Join(interfaces, ", "))
		}
		if address == "" {
			continue // the program knows it
		}
		if !isAddress(address) {
			return fmt.Errorf("%s: %q is no address", p.ID, address)
		}
	}
	if s := p.Speech; s != nil {
		switch {
		case p.Offers[OpenAIAudio] == "":
			return fmt.Errorf("%s: speech needs offers: {%s: address}", p.ID, OpenAIAudio)
		case s.Listen == "" && s.Speak == "":
			return fmt.Errorf("%s: speech needs the model that listens, the one that speaks, or both", p.ID)
		case s.Speak != "" && len(s.Voices) == 0:
			return fmt.Errorf("%s: speech needs voices for %s", p.ID, s.Speak)
		}
		if i := slices.IndexFunc(s.Languages, func(l string) bool { return !isLanguage.MatchString(l) }); i >= 0 {
			return fmt.Errorf("%s: speech.languages: %q, want two or three small letters, such as en", p.ID, s.Languages[i])
		}
	}
	_, own := p.Offers[Own]
	if p.Plan != nil && p.Plan.Form == FormCodex {
		if !own || p.Plan.Ask != "" || p.Env != "" {
			return fmt.Errorf("%s: a plan of the form %s needs offers: {own: \"\"}, and neither ask nor env", p.ID, FormCodex)
		}
	} else if p.Plan != nil && (!isAddress(p.Plan.Ask) || quota.FormOf(p.Plan.Form) == "" || own) {
		return fmt.Errorf("%s: plan needs ask, an address, and form, one of %s, and a source that takes a key", p.ID, strings.Join(slices.Sorted(maps.Keys(quota.Forms)), ", "))
	}
	for _, m := range p.Models {
		if m.ID == "" || strings.ContainsAny(m.ID, " \t\n") {
			return fmt.Errorf("%s: a model with the id %q", p.ID, m.ID)
		}
		if m.Price != nil && min(m.Price.In, m.Price.Cached, m.Price.Out, m.Price.Written) < 0 {
			return fmt.Errorf("%s: the price of %s is below zero", p.ID, m.ID)
		}
		if m.Price != nil && m.Price.Long != nil && (m.Price.Long.Over <= 0 || min(m.Price.Long.In, m.Price.Long.Cached, m.Price.Long.Out, m.Price.Long.Written) < 0) {
			return fmt.Errorf("%s: the long price of %s needs over, the number of tokens from which it counts, and no price below zero", p.ID, m.ID)
		}
		if m.Price != nil && m.Price.Peak != nil && (m.Price.Peak.Times <= 0 || slices.ContainsFunc(m.Price.Peak.UTC, func(h string) bool { return !isHours.MatchString(h) })) {
			return fmt.Errorf("%s: the peak of %s needs times and utc, such as [\"01:00-04:00\"]", p.ID, m.ID)
		}
	}
	return nil
}

func (p Place) check() error {
	if !isID.MatchString(p.ID) {
		return fmt.Errorf("id %q: small letters, digits and hyphens", p.ID)
	}
	if !slices.Contains([]string{"own", "checked", "stranger"}, p.Trust) {
		return fmt.Errorf("%s: trust is %q, want own, checked or stranger", p.ID, p.Trust)
	}
	return nil
}

// Client is the ID of Agenity's registration at this server, "" when there is none. A file is
// read each time: whoever registers Agenity may write it after the start.
func (g Git) Client() string {
	if g.ClientIDFile == "" {
		return g.ClientID
	}
	text, _ := os.ReadFile(g.ClientIDFile)
	return strings.TrimSpace(string(text))
}

func (g Git) check() error {
	switch {
	case !isID.MatchString(g.ID):
		return fmt.Errorf("id %q: small letters, digits and hyphens", g.ID)
	case !g.Adapted && !slices.ContainsFunc(forge.All(), func(its forge.Entry) bool { return string(its.Kind) == g.Server }):
		return fmt.Errorf("%s: server is %q, want %s", g.ID, g.Server, forge.Kinds(" or "))
	case !isAddress(g.Address):
		return fmt.Errorf("%s: %q is no address", g.ID, g.Address)
	case g.KeyFile != "" && !filepath.IsAbs(g.KeyFile):
		return fmt.Errorf("%s: key_file %q: want the full path of a file with a token", g.ID, g.KeyFile)
	case g.ClientIDFile != "" && (g.ClientID != "" || !filepath.IsAbs(g.ClientIDFile)):
		return fmt.Errorf("%s: client_id_file %q: want the full path of a file with the ID, and no client_id beside it", g.ID, g.ClientIDFile)
	case g.ClientSecretFile != "" && (g.ClientID+g.ClientIDFile == "" || !filepath.IsAbs(g.ClientSecretFile)):
		return fmt.Errorf("%s: client_secret_file %q: want the full path of a file with the secret of client_id", g.ID, g.ClientSecretFile)
	}
	return nil
}
