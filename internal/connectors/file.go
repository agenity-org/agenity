// Package connectors holds the services that Agenity works with: for models, a voice, computers, code, agents of others
// and so on. Agenity knows the kinds of service and the open forms in which they speak, and the name of none. Each comes
// as a folder with a file connector.yaml, those that come with Agenity as well as those that a person writes. A service
// with a form of its own brings an adapter beside the file. See docs/PLUGINS.md and docs/adr/0077.
package connectors

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"path"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"gopkg.in/yaml.v3"

	"github.com/agenity-org/agenity/internal/fit"
	"github.com/agenity-org/agenity/internal/forge"
	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/register"
	"github.com/agenity-org/agenity/internal/sources/port"
	"github.com/agenity-org/agenity/internal/wayout"
	"github.com/agenity-org/agenity/internal/webrtcrtc"
)

const (
	// FileName is the file that makes a folder a connector.
	FileName = "connector.yaml"

	version = "agenity.org/v1"
	kindOf  = "connector"
)

// The kinds of service.
const (
	SignIn    = "sign-in"
	Code      = "code"
	Models    = "models"
	Voice     = "voice"
	Place     = "place"
	Agents    = "agents"
	Tools     = "tools"
	Documents = "documents"
	Events    = "events"
	Map       = "map"   // of the code
	Scans     = "scans" // pages that are a picture
	PDF       = "pdf"
	Way       = "way"       // between two computers
	Keys      = "keys"      // and all other secrets
	Meaning   = "meaning"   // finds what means nearly the same
	Relations = "relations" // gets a copy of how things belong together
	// MeaningModel says what a text means, for the store that does Meaning.
	MeaningModel = "meaning-model"
	Safety       = "safety"
	Release      = "release"    // programs for the steps that need a key
	Kit          = "kit"        // how a project is built and tested in its language
	Browser      = "browser"    // for the tests of a project
	GitServer    = "git-server" // that runs beside Agenity, for whoever has none of their own
)

// Kinds are all of them, in the order of the page, with the open forms of each that Agenity speaks. Those of code are the
// services that it knows, see Forms.
var Kinds = []struct {
	ID    string
	Forms []string
}{
	{Models, []string{register.OpenAIChat, register.AnthropicMessages, register.Gemini, FormProgram}},
	{Code, nil},
	{Voice, []string{register.OpenAIAudio}},
	{Place, []string{FormPlaces, FormPods, FormImage}},
	{Agents, []string{"a2a"}},
	{Tools, []string{"mcp"}},
	{Documents, []string{"webdav"}},
	{SignIn, []string{FormOIDC}},
	{Events, []string{FormSigned}},
	{Map, []string{FormJSON, FormImage}},
	{Scans, []string{FormJSON, FormImage}},
	{PDF, []string{FormJSON, FormImage}},
	{Way, []string{FormSTUN}},
	{Keys, []string{FormJSON, FormImage}},
	{Meaning, []string{FormJSON, FormImage}},
	{MeaningModel, []string{FormEmbeddings, FormImage}},
	{Relations, []string{FormJSON, FormImage}},
	{Safety, []string{FormJSON, FormImage}},
	{Release, []string{FormProgram}},
	{Kit, []string{FormCommands, FormJSON, FormImage}},
	{Browser, []string{FormJSON, FormImage}},
	{GitServer, []string{FormImage}},
}

// Forms are those of a kind, the usual one first.
func Forms(kind string) (forms []string) {
	if kind == Code {
		for _, its := range forge.All() {
			if its.Way == nil { // that of an adapter is no form
				forms = append(forms, string(its.Kind))
			}
		}
		return forms
	}
	for _, k := range Kinds {
		if k.ID == kind {
			forms = k.Forms
		}
	}
	return forms
}

const (
	FormProgram = "program"        // a program: one that writes code and signs in itself, or one for a step that needs a key
	FormPlaces  = "places"         // the interface of places over HTTP, see places.Remote
	FormOIDC    = "openid-connect" // OpenID Connect, found by its discovery document
	FormSigned  = "signed-call"    // a POST whose body is signed
	FormSCIM    = "scim"           // the people of a sign-in: SCIM 2.0
	FormList    = "list"           // likewise: a list at an address
	FormJSON    = "json"           // calls with JSON over HTTP, as docs/PLUGINS.md says for the kind
	FormPods    = "kubernetes"     // the interface of a program that starts containers in a cluster, see places.Starter
	FormImage   = "image"          // a tool that is part of the image of Agenity
	// FormCommands says all of a language in the file, so nothing is called: its commands run in the checks.
	FormCommands = "commands"
	FormSTUN     = "stun" // a server that tells a computer how the internet sees it

	FormEmbeddings = "openai-embeddings" // POST …/embeddings, as most gateways have it
)

// Connector is what the file says.
type Connector struct {
	ID    string `yaml:"id"`
	Name  string `yaml:"name"`
	About string `yaml:"about"` // one sentence
	Page  string `yaml:"page"`  // where a person reads more
	// Picture is a file in the folder, an SVG or a PNG.
	Picture string `yaml:"picture"`
	Release string `yaml:"release"` // as its author counts them
	// Gives are its kinds of service, each of which a person switches by itself.
	Gives []Gift `yaml:"gives"`
	// Asks are the accounts that it takes. None: it is open to everybody.
	Asks []Ask `yaml:"asks"`
	// Faults are its own sentences for what goes wrong.
	Faults []Fault `yaml:"faults"`
	// Adapter is the program in the folder that speaks for a service with a form of its own. Empty: none is needed.
	Adapter string `yaml:"adapter"`
	// Reaches are the hosts that the adapter talks with, each with its port where that is not 443. It reaches no other. A
	// sign-in service names here the other hosts at which its doors are.
	// {field} is the host of the address that a person types there.
	Reaches []string `yaml:"reaches"`
	// Settings are addresses and files that an installation has with this provider.
	Settings Settings `yaml:"settings"`
	// Knows is what is known of the models of this maker.
	Knows Knows `yaml:"knows"`
}

// Knows holds for the models of a maker from whichever source an agent gets them, also when none of its own is switched on. In the
// connector of a person it holds for those that an agent gets from this one.
type Knows struct {
	// Names are how a person reads an ID that no file gives a name: how it begins, up to the first "-", and the words for that.
	Names map[string]string `yaml:"names"`
	// Fits say how much of a skill they need (docs/adr/0016).
	Fits []fit.Entry `yaml:"fits"`
}

func (k Knows) check() error {
	for begin, words := range k.Names {
		if err := line("knows: names", words, 30); err != nil {
			return err
		}
		if begin == "" || strings.ContainsAny(begin, "- /") || begin != strings.ToLower(begin) {
			return fmt.Errorf("knows: names: %q is no way in which an ID begins, want what stands before its first \"-\"", begin)
		}
	}
	for _, e := range k.Fits {
		if err := cmp.Or(e.Check(), line("why", e.Why, 300)); err != nil {
			return fmt.Errorf("knows: fits: %w", err)
		}
	}
	return nil
}

// Settings are what Agenity otherwise has no value for. A setting of the installation itself goes before them.
type Settings struct {
	Hub          string `yaml:"hub"`           // where Agenities find each other
	ProgramsFile string `yaml:"programs_file"` // more coding programs, in the older form
	// Hides are variables with a secret of this provider. No agent gets them from Agenity.
	Hides []string `yaml:"hides"`
}

func (s Settings) none() bool { return s.Hub == "" && s.ProgramsFile == "" && len(s.Hides) == 0 }

// Gift is one service that a connector gives.
type Gift struct {
	what
	head
	// Of these one is there, by its kind.
	Models    *register.Provider
	Voice     *VoiceGift
	Place     *PlaceGift
	Code      *register.Git
	Facts     forge.Facts `yaml:"service"` // of Code
	SignIn    *SignInGift
	Agents    *AgentsGift
	Tools     *ToolsGift
	Documents *DocumentsGift
	Events    *EventsGift
	Map       *MapGift
	Scans     *ScansGift
	PDF       *PDFGift
	Way       *WayGift
	Keys      *KeysGift
	Meaning   *MeaningGift
	Model     *MeaningModelGift
	Relations *RelationsGift
	Safety    *SafetyGift
	Release   *ReleaseGift
	Kit       *KitGift
	Browser   *BrowserGift
}

// what says of which kind a service is, and who speaks its form.
type what struct {
	Kind string `yaml:"kind"`
	Form string `yaml:"form"`
	// By is ByAdapter when the adapter speaks for it. Without an address it does.
	By string `yaml:"by"`
}

// ByAdapter is a service that only the adapter of its connector can speak with.
const ByAdapter = "adapter"

// head is what the services of all kinds have.
type head struct {
	ID      string `yaml:"id"`      // empty: that of the connector
	Name    string `yaml:"name"`    // likewise
	About   string `yaml:"about"`   // one sentence
	Address string `yaml:"address"` // it may have {names} of fields that are no secret
	Account string `yaml:"account"` // the ID of one of Asks. Empty: the only one of them, or none
}

// VoiceGift is a service that listens, speaks or both.
type VoiceGift struct {
	Needs   string              `yaml:"needs"`
	Costs   string              `yaml:"costs"`
	Suggest bool                `yaml:"suggest"`
	Listens *register.VoiceHalf `yaml:"listens"`
	Speaks  *register.VoiceHalf `yaml:"speaks"`
	Sound   string              `yaml:"sound"`
	// Hears says who gets the sound.
	Hears string `yaml:"hears"`
	// Try: its door answers also while nobody behind it can do the work, so only a word tells.
	Try bool `yaml:"try"`
	// Runs are programs that this voice needs at a place of the same connector, one for each half.
	Runs *struct {
		At      string                 `yaml:"at"` // the ID of the place
		Listens *register.ProgramOrder `yaml:"listens"`
		Speaks  *register.ProgramOrder `yaml:"speaks"`
	} `yaml:"runs"`
	// Beside is a program for both halves that Agenity starts on its own computer. On a cluster the installation has set it up.
	Beside *register.ProgramOrder `yaml:"beside"`
	// Page is a model for a program in the page itself, which is the worker.js in the folder page of the connector. It has the
	// rights of the page, so only what comes with Agenity has one.
	Page *struct {
		From  string               `yaml:"from"`
		Files []register.VoiceFile `yaml:"files"`
	} `yaml:"page"`
}

// called says that Agenity calls this voice at an address. The others are programs, and Agenity knows where they run.
func (v *VoiceGift) called() bool {
	return v == nil || v.Runs == nil && v.Beside == nil && v.Page == nil
}

// near says that it is a program at the side of Agenity itself, which no account opens.
func (v *VoiceGift) near() bool { return v != nil && (v.Beside != nil || v.Page != nil) }

// PlaceGift is where programs run.
type PlaceGift struct {
	Trust string `yaml:"trust"` // own, checked or stranger
	// For says what may run there: agents, programs (such as that of a voice), or both.
	For      []string `yaml:"for"`
	PerHour  float64  `yaml:"usd_per_hour"`
	Internet bool     `yaml:"internet"`
	Levels   []string `yaml:"levels"`
	Image    string   `yaml:"image"`
	GetKey   string   `yaml:"get_key"`
}

// AgentsGift is an agent of somebody else, found by its card.
type AgentsGift struct{}

// ToolsGift is a server of tools.
type ToolsGift struct{}

// DocumentsGift is where documents lie.
type DocumentsGift struct {
	// Sites says that people share libraries with each other there, and that this opens those too. Only a service at which each person signs
	// in has it, see ByPerson.
	Sites bool `yaml:"sites"`
}

// ByPerson says that each person signs in there for what they may open, and that the code of the connector speaks for it: see
// internal/sources/port. The form of such a service is the id of its connector.
func (g Gift) ByPerson() bool {
	_, is := port.Of(g.Form)
	return is && g.Kind == Documents
}

// EventsGift is an address that hears what happens.
type EventsGift struct {
	Of []string `yaml:"of"` // empty: everything
}

// Ask is an account that a connector takes.
type Ask struct {
	ID   string `yaml:"id"` // the kind under which it is stored
	Name string `yaml:"name"`
	// With is how a person connects it: WithFields, WithBrowser, WithProgram or WithThere.
	With string `yaml:"with"`
	// Implied: the file says nothing of it, and it is there in case that the service wants a sign-in, see there.go.
	Implied bool `yaml:"-"`
	// Address is where a sign-in with the browser begins (RFC 8628), and Scope what it is for.
	Address string  `yaml:"address"`
	Scope   string  `yaml:"scope"`
	GetKey  string  `yaml:"get_key"` // the page on which one gets a key
	Fields  []Field `yaml:"fields"`  // empty: one, for a key
}

const (
	WithFields  = "fields"
	WithBrowser = "browser"
	WithProgram = "program" // a coding program signs in itself
	// WithThere: the service says itself where one signs in for it (docs/adr/0090).
	WithThere = "sign-in-there"
)

// Field is one line that a person fills in. Only one of them can be a secret, and that one is the account.
type Field struct {
	ID     string `yaml:"id" json:"id"`
	Name   string `yaml:"name" json:"name"`
	Hint   string `yaml:"hint" json:"hint,omitempty"`
	Secret bool   `yaml:"secret" json:"secret,omitempty"`
	// Optional: it can stay empty.
	Optional bool `yaml:"optional" json:"optional,omitempty"`
	// Setting is a variable of the installation that fills it. That of a secret names the file which has it.
	Setting string `yaml:"setting" json:"-"`
}

// Fault is a sentence of the provider for an answer that is no good one.
type Fault struct {
	Status int    `yaml:"status"` // of HTTP
	Code   string `yaml:"code"`   // in the answer, such as insufficient_credit
	Words  string `yaml:"words"`  // a piece of the answer, in small or capital letters
	// Means: what an agent does then, for a maker of models that says it in a way of its own. See register.MeansLimit.
	Means string `yaml:"means"`
	Says  string `yaml:"says"`
	Link  string `yaml:"link"` // where it is solved
	// Again: nothing has begun, and the same call can come again after a moment.
	Again bool `yaml:"again"`
}

// mostFile is how long the file of a connector can be. The longest one that comes with Agenity has 5 KB.
const mostFile = 256 << 10

// mostFaults is how many sentences of its own a provider can have for what goes wrong. None that comes with Agenity has ten.
const mostFaults = 50

// mostHosts is how many hosts the program of a maker can talk with. None that comes with Agenity has five.
const mostHosts = 12

// Parse reads and checks the file of a connector.
func Parse(b []byte) (c Connector, err error) {
	if len(b) > mostFile {
		return c, fmt.Errorf("the file is longer than %d KB", mostFile>>10)
	}
	var node yaml.Node
	d := yaml.NewDecoder(bytes.NewReader(b))
	if err := d.Decode(&node); errors.Is(err, io.EOF) {
		return c, errors.New("the file is empty")
	} else if err != nil {
		return c, err
	}
	if d.Decode(&yaml.Node{}) != io.EOF {
		return c, errors.New("there is more than one connector in the file")
	}
	var v struct {
		Version   string `yaml:"version"`
		Kind      string `yaml:"kind"`
		Connector `yaml:",inline"`
	}
	if err := strictly(&node, &v); err != nil {
		return c, err
	}
	if v.Version != version || v.Kind != kindOf {
		return c, fmt.Errorf("it begins with version: %s and kind: %s", version, kindOf)
	}
	c = v.Connector
	return c, c.check()
}

// strictly refuses a field that nobody knows: one with a slip in its name would be without effect.
func strictly(node *yaml.Node, into any) error {
	b, err := yaml.Marshal(node)
	if err != nil {
		return err
	}
	d := yaml.NewDecoder(bytes.NewReader(b))
	d.KnownFields(true)
	return d.Decode(into)
}

// UnmarshalYAML reads the values of a service by its kind.
func (g *Gift) UnmarshalYAML(node *yaml.Node) error {
	err := node.Decode(&g.what)
	if err != nil {
		return err
	}
	switch g.Kind {
	case Models:
		var v struct {
			what              `yaml:",inline"`
			Address           string `yaml:"address"`
			register.Provider `yaml:",inline"`
		}
		err = strictly(node, &v)
		p := v.Provider
		g.head, g.Models = head{p.ID, p.Name, p.About, v.Address, p.Account}, &p
	case Code:
		var v struct {
			what    `yaml:",inline"`
			About   string `yaml:"about"`
			Account string `yaml:"account"`
			// Service is what Agenity asks internal/forge for.
			Service      forge.Facts `yaml:"service"`
			register.Git `yaml:",inline"`
		}
		err = strictly(node, &v)
		c := v.Git
		g.head, g.Code, g.Facts = head{c.ID, c.Name, v.About, c.Address, v.Account}, &c, v.Service
	case Voice:
		g.head, g.Voice, err = read[VoiceGift](node)
	case Place:
		g.head, g.Place, err = read[PlaceGift](node)
	case SignIn:
		g.head, g.SignIn, err = read[SignInGift](node)
	case Agents:
		g.head, g.Agents, err = read[AgentsGift](node)
	case Tools:
		g.head, g.Tools, err = read[ToolsGift](node)
	case Documents:
		g.head, g.Documents, err = read[DocumentsGift](node)
	case Events:
		g.head, g.Events, err = read[EventsGift](node)
	case Map:
		g.head, g.Map, err = read[MapGift](node)
	case Scans:
		g.head, g.Scans, err = read[ScansGift](node)
	case PDF:
		g.head, g.PDF, err = read[PDFGift](node)
	case Way:
		g.head, g.Way, err = read[WayGift](node)
	case Keys:
		g.head, g.Keys, err = read[KeysGift](node)
	case Meaning:
		g.head, g.Meaning, err = read[MeaningGift](node)
	case MeaningModel:
		g.head, g.Model, err = read[MeaningModelGift](node)
	case Relations:
		g.head, g.Relations, err = read[RelationsGift](node)
	case Safety:
		g.head, g.Safety, err = read[SafetyGift](node)
	case Release:
		g.head, g.Release, err = read[ReleaseGift](node)
	case Kit:
		g.head, g.Kit, err = read[KitGift](node)
	case Browser:
		g.head, g.Browser, err = read[BrowserGift](node)
	case GitServer:
		g.head, _, err = read[struct{}](node)
	default:
		err = fmt.Errorf("gives: the kind is %q, want one of %s", g.Kind, strings.Join(kinds(), ", "))
	}
	return err
}

func read[T any](node *yaml.Node) (head, *T, error) {
	var v struct {
		what `yaml:",inline"`
		head `yaml:",inline"`
		Of   T `yaml:",inline"`
	}
	err := strictly(node, &v)
	return v.head, &v.Of, err
}

func kinds() (all []string) {
	for _, k := range Kinds {
		all = append(all, k.ID)
	}
	return all
}

var (
	isID      = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,39}$`)
	isField   = regexp.MustCompile(`^[a-z][a-z0-9_]{0,29}$`)
	isHost    = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?(\.[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?)*$`)
	isSetting = regexp.MustCompile(`^AGENITY_[A-Z0-9_]+$`)
	isPicture = regexp.MustCompile(`^[A-Za-z0-9_-]+\.(svg|png)$`)
	inBraces  = regexp.MustCompile(`\{([^{}]*)\}`)
)

// line says what is wrong with a text that a person reads before a yes: it is one line in which nothing is hidden.
func line(what, text string, most int) error {
	if len([]rune(text)) > most {
		return fmt.Errorf("%s is longer than %d signs", what, most)
	}
	if strings.ContainsFunc(text, func(r rune) bool { return !unicode.IsPrint(r) }) {
		return fmt.Errorf("%s has a sign in it that nobody sees", what)
	}
	return nil
}

// oneAlphabet refuses a name with letters of two alphabets in which some look the same.
func oneAlphabet(name string) error {
	if strings.ContainsFunc(name, func(r rune) bool { return unicode.Is(unicode.Latin, r) }) &&
		strings.ContainsFunc(name, func(r rune) bool {
			return unicode.In(r, unicode.Cyrillic, unicode.Greek, unicode.Armenian, unicode.Cherokee)
		}) {
		return fmt.Errorf("the name %q has letters of two alphabets that look the same", name)
	}
	return nil
}

func (c *Connector) check() error {
	switch {
	case !isID.MatchString(c.ID):
		return fmt.Errorf("id %q: small letters, digits and hyphens", c.ID)
	case c.Name == "" || c.About == "":
		return errors.New("name and about are what a person reads, both are needed")
	case len(c.Gives) == 0:
		return errors.New("gives is empty: what is it for?")
	case c.Page != "" && address(c.Page) != nil:
		return fmt.Errorf("page: %w", address(c.Page))
	case c.Picture != "" && !isPicture.MatchString(c.Picture):
		return fmt.Errorf("picture %q: a file beside %s that ends with .svg or .png", c.Picture, FileName)
	case c.Adapter != "" && (!path.IsAbs("/"+c.Adapter) || path.Clean(c.Adapter) != c.Adapter || strings.HasPrefix(c.Adapter, "..") || strings.HasPrefix(c.Adapter, "/") || c.Adapter == "."):
		return fmt.Errorf("adapter %q: a program in the folder", c.Adapter)
	case c.Adapter == "" && len(c.Reaches) > 0 && !slices.ContainsFunc(c.Gives, func(g Gift) bool { return g.Kind == SignIn || g.ByPerson() }):
		return errors.New("reaches is for an adapter, or for a sign-in service that has doors at other hosts. Without them Agenity itself calls the addresses that stand in the file")
	case c.Settings.Hub != "" && address(c.Settings.Hub) != nil:
		return fmt.Errorf("settings: hub: %w", address(c.Settings.Hub))
	}
	for _, one := range []struct {
		what, text string
		most       int
	}{{"name", c.Name, 40}, {"about", c.About, 200}, {"release", c.Release, 40}} {
		if err := line(one.what, one.text, one.most); err != nil {
			return err
		}
	}
	if err := cmp.Or(oneAlphabet(c.Name), c.Knows.check()); err != nil {
		return err
	}
	fields := map[string]bool{} // those that are no secret
	for i := range c.Asks {
		if err := c.Asks[i].check(fields); err != nil {
			return fmt.Errorf("asks: %w", err)
		}
		if j := slices.IndexFunc(c.Asks, func(a Ask) bool { return a.ID == c.Asks[i].ID }); j < i {
			return fmt.Errorf("asks: %s is there twice", c.Asks[i].ID)
		}
	}
	for i, h := range c.Reaches {
		if in := inBraces.FindStringSubmatch(h); in != nil && in[0] == h {
			if !fields[in[1]] {
				return fmt.Errorf("reaches: %s is no field of asks, or a secret one", h)
			}
			continue
		}
		host, err := asHost(h)
		if err != nil {
			return err
		}
		c.Reaches[i] = host
	}
	if len(c.Faults) > mostFaults {
		return fmt.Errorf("faults: %d of them, want at most %d", len(c.Faults), mostFaults)
	}
	for _, f := range c.Faults {
		by := 0
		for _, has := range []bool{f.Status != 0, f.Code != "", f.Words != ""} {
			if has {
				by++
			}
		}
		if f.Says == "" || by != 1 {
			return errors.New("faults: each has a status, a code or words, says, and perhaps a link")
		}
		if !slices.Contains([]string{"", register.MeansLimit, register.MeansSignIn}, f.Means) {
			return fmt.Errorf("faults: means: %q, want %s or %s", f.Means, register.MeansLimit, register.MeansSignIn)
		}
		if f.Link != "" && address(f.Link) != nil {
			return fmt.Errorf("faults: link: %w", address(f.Link))
		}
		if err := line("faults: says", f.Says, 200); err != nil {
			return err
		}
	}
	seen := map[string]bool{}
	for i := range c.Gives {
		g := &c.Gives[i]
		g.ID, g.Name = cmp.Or(g.ID, c.ID), cmp.Or(g.Name, c.Name)
		if g.Account == "" && len(c.Asks) == 1 && g.Kind != GitServer && !g.Voice.near() && !(g.Way != nil && hasSecret(c.Asks[0])) { // no account goes to those
			g.Account = c.Asks[0].ID
		}
		if s := g.SignIn; s != nil && s.People != nil && s.People.Form != "" {
			s.People.Account = cmp.Or(s.People.Account, g.Account)
		}
		if seen[g.Kind+" "+g.ID] {
			return fmt.Errorf("gives: %s is there twice. Give one of them an id", g.ID)
		}
		seen[g.Kind+" "+g.ID] = true
		if err := c.checkGift(g, fields); err != nil {
			return fmt.Errorf("gives: %s %s: %w", g.Kind, g.ID, err)
		}
		if c.ask(g.Account).With == WithThere && !g.takesKeys() {
			return fmt.Errorf("gives: %s %s: with: %s is for a service at an address of its own, and of these kinds: %s", g.Kind, g.ID, WithThere, strings.Join(takesKeys, ", "))
		}
	}
	if len(c.Asks) == 0 { // what a file does not say, the service can. One for voices or for places says it, so that it does not seem to work without
		for i := range c.Gives {
			if g := &c.Gives[i]; g.takesKeys() && g.Voice == nil && g.Place == nil {
				c.Asks, g.Account = []Ask{{ID: "account", Name: c.Name, With: WithThere, Implied: true}}, "account"
			}
		}
	}
	for _, to := range (Item{Connector: *c}).addresses() {
		if err := addressWith(to.address); err != nil {
			return err
		}
	}
	return nil
}

func (a *Ask) check(fields map[string]bool) error {
	a.With = cmp.Or(a.With, WithFields)
	switch {
	case !isID.MatchString(a.ID):
		return fmt.Errorf("id %q: small letters, digits and hyphens", a.ID)
	case a.Name == "":
		return fmt.Errorf("%s: name is what a person reads", a.ID)
	case !slices.Contains([]string{WithFields, WithBrowser, WithProgram, WithThere}, a.With):
		return fmt.Errorf("%s: with is %q, want %s, %s, %s or %s", a.ID, a.With, WithFields, WithBrowser, WithProgram, WithThere)
	case a.With == WithThere && secretName(*a) != "":
		return fmt.Errorf("%s: with: %s and a secret do not go together: what opens the service comes from the sign-in", a.ID, WithThere)
	case (a.With == WithBrowser) != (a.Address != ""):
		return fmt.Errorf("%s: an address, where the sign-in begins, and with: %s belong together", a.ID, WithBrowser)
	case a.Address != "" && address(a.Address) != nil:
		return fmt.Errorf("%s: %w", a.ID, address(a.Address))
	case a.GetKey != "" && address(a.GetKey) != nil:
		return fmt.Errorf("%s: get_key: %w", a.ID, address(a.GetKey))
	}
	if err := line(a.ID+": name", a.Name, 80); err != nil {
		return err
	}
	if len(a.Fields) == 0 && a.With == WithFields {
		a.Fields = []Field{{ID: "key", Name: "Key", Secret: true}}
	}
	secrets := 0
	for _, f := range a.Fields {
		switch {
		case !isField.MatchString(f.ID) || f.Name == "":
			return fmt.Errorf("%s: fields: each has an id of small letters and a name", a.ID)
		case fields[f.ID]:
			return fmt.Errorf("%s: fields: %s is there twice", a.ID, f.ID)
		case f.Setting != "" && !isSetting.MatchString(f.Setting):
			return fmt.Errorf("%s: fields: setting: %q, want a name such as AGENITY_SERVICE_URL", a.ID, f.Setting)
		case f.Secret:
			secrets++
		default:
			fields[f.ID] = true
		}
		if err := cmp.Or(line(a.ID+": the name of a field", f.Name, 60), line(a.ID+": the hint of a field", f.Hint, 120)); err != nil {
			return err
		}
	}
	if secrets > 1 {
		return fmt.Errorf("%s: fields: only one can be a secret", a.ID)
	}
	return nil
}

// checkGift looks at what all kinds have. What only one kind has is checked where it becomes an entry, see entries.go.
func (c *Connector) checkGift(g *Gift, fields map[string]bool) error {
	if g.Form == "" {
		g.Form = usualForm(g)
	}
	forms := Forms(g.Kind)
	if g.Safety != nil {
		if err := g.Safety.check(); err != nil {
			return err
		}
	}
	if g.Release != nil {
		if g.Address != "" {
			return errors.New("address: a program has none. Where it is fetched stands under program: from")
		} else if err := g.Release.check(g.ID); err != nil {
			return err
		}
	}
	if g.Kit != nil {
		if g.Form != FormJSON && g.Address != "" {
			return fmt.Errorf("address: with form: %s nobody is called", g.Form)
		} else if err := g.Kit.check(g.Form); err != nil {
			return err
		}
	}
	if g.Code != nil && c.Adapter != "" && (g.By == ByAdapter || g.By == "" && g.Form == "") {
		if err := c.checkGit(g); err != nil {
			return err
		}
		g.By, g.Form, forms = ByAdapter, g.ID, nil
	} else if g.Code != nil && g.Form != c.ID && !reflect.DeepEqual(g.Facts, forge.Facts{}) {
		return fmt.Errorf("service: Agenity knows what is so at a %s. Only a service with an adapter says it itself", g.Form)
	}
	if _, its := port.Of(c.ID); its && g.Kind == Documents {
		forms = append(slices.Clone(forms), c.ID)
	}
	if g.By == "" && c.Adapter != "" && g.Address == "" && slices.Contains(byAdapter, g.Kind) && g.Voice.called() && g.Form != FormCommands {
		g.By = ByAdapter
	}
	switch {
	case g.By != "" && g.By != ByAdapter:
		return fmt.Errorf("by: %q, want %s, or nothing", g.By, ByAdapter)
	case g.By != "" && c.Adapter == "":
		return errors.New("by: adapter, and this connector has none")
	case g.By != "" && g.Form == FormCommands:
		return fmt.Errorf("by: with form: %s nobody is called", FormCommands)
	case g.By != "" && !slices.Contains(byAdapter, g.Kind):
		return fmt.Errorf("an adapter cannot give %s: they need an address in an open form. An adapter can give %s", g.Kind, strings.Join(byAdapter, ", "))
	case forms != nil && !slices.Contains(forms, g.Form):
		return fmt.Errorf("the form is %q, want one of %s", g.Form, strings.Join(forms, ", "))
	case g.Form == FormImage && !builtFor(g.Job(), c.ID):
		return fmt.Errorf("the form is %s, and no tool %s is part of Agenity.%s", FormImage, c.ID, howToBring(g.Kind))
	case !isID.MatchString(g.ID):
		return fmt.Errorf("id %q: small letters, digits and hyphens", g.ID)
	case g.ByPerson() && (g.Address != "" || g.By != "" || g.Account != ""):
		return errors.New("its own code knows where it is, and each person signs in there: it has no address and no account")
	case g.Documents != nil && g.Documents.Sites && !g.ByPerson():
		return errors.New("sites: only a service at which each person signs in has them")
	case g.Account != "" && !slices.ContainsFunc(c.Asks, func(a Ask) bool { return a.ID == g.Account }):
		return fmt.Errorf("account %q is none of asks", g.Account)
	}
	if err := cmp.Or(line("name", g.Name, 60), line("about", g.About, 300), oneAlphabet(g.Name)); err != nil {
		return err
	}
	for _, in := range inBraces.FindAllStringSubmatch(g.Address, -1) {
		if !fields[in[1]] {
			return fmt.Errorf("address: {%s} is no field of asks, or a secret one", in[1])
		}
	}
	if g.Address != "" {
		check := addressWith
		if g.Way != nil {
			check = g.Way.check
		}
		if err := check(g.Address); err != nil {
			return err
		}
	}
	if g.By != "" && g.Address != "" && !c.reaches(HostOf(g.Address), nil) && !inBraces.MatchString(g.Address) {
		return fmt.Errorf("the host of %s is not in reaches", g.Address)
	}
	if (g.By == "" || g.Code != nil) && g.Address == "" && needsAddress(g) {
		return errors.New("an address is missing. Or let a person give it: address: \"{address}\", and a field with that id")
	}
	if g.SignIn != nil {
		return c.checkSignIn(g.SignIn, fields)
	}
	if g.Models != nil && len(g.Models.Hosts) > 0 {
		if g.Form != FormProgram || len(g.Models.Hosts) > mostHosts {
			return fmt.Errorf("hosts: for a program that signs in itself (form: %s), at most %d. Every other form has an address", FormProgram, mostHosts)
		}
		for _, host := range g.Models.Hosts {
			if !wayout.IsHost(host) {
				return fmt.Errorf("hosts: %q is no name of a host on the internet. Write it like api.example.com, in small letters, without a port, a path or a star", host)
			}
		}
	}
	if g.Map != nil {
		if err := g.Map.check(); err != nil {
			return err
		}
	}
	if g.Scans != nil {
		if err := g.Scans.check(); err != nil {
			return err
		}
	}
	if g.Keys != nil {
		if err := g.Keys.check(c.ID); err != nil {
			return err
		}
	}
	if g.Model != nil {
		if err := g.Model.check(g.Form, fields); err != nil {
			return err
		}
	}
	if g.Browser != nil {
		if err := g.Browser.check(fields); err != nil {
			return err
		}
	}
	if g.Events != nil {
		for _, kind := range g.Events.Of {
			if told := ledger.Told(); !slices.Contains(told, kind) {
				return fmt.Errorf("of: nothing that happens is called %q. There are %s", kind, strings.Join(told, ", "))
			}
		}
	}
	_, err := c.entry(*g, nil)
	return err
}

// howToBring is how somebody brings a tool of this kind that is no part of the image.
func howToBring(kind string) string {
	if !CanBring(kind) {
		return " One of your own is built into an image of your own, see docs/PLUGINS.md"
	}
	return " One of your own has the form " + Forms(kind)[0]
}

// CanBring says whether somebody can add a service of this kind to an Agenity that runs, and not only to its image.
func CanBring(kind string) bool { return !slices.Equal(Forms(kind), []string{FormImage}) }

// usualForm is the one that a kind has when the file does not say it.
func usualForm(g *Gift) string {
	switch {
	case g.Code != nil && g.By == ByAdapter:
		return g.Code.Server
	case g.Code != nil:
		return cmp.Or(g.Code.Server, string(forge.Tells(g.Address)))
	case g.Models == nil:
	case hasOwn(g.Models.Offers):
		return FormProgram
	default:
		for _, form := range []string{register.OpenAIChat, register.AnthropicMessages, register.Gemini} {
			if _, is := g.Models.Offers[form]; is {
				return form
			}
		}
	}
	if forms := Forms(g.Kind); len(forms) > 0 {
		return forms[0]
	}
	return ""
}

func hasOwn(offers map[string]string) bool { _, is := offers[register.Own]; return is }

func needsAddress(g *Gift) bool {
	switch {
	case g.Models != nil:
		return len(g.Models.Offers) == 0 && g.Form != FormProgram
	case g.Voice != nil:
		return g.Voice.called()
	case g.Place != nil:
		return g.Form == FormPlaces
	case g.Release != nil:
		return false
	}
	return g.Form != FormImage && g.Form != FormCommands && !g.ByPerson()
}

func address(of string) error {
	u, err := url.Parse(of)
	if err != nil || u.Scheme != "https" && u.Scheme != "http" || u.Host == "" || u.User != nil {
		return fmt.Errorf("%q is no address", of)
	}
	if !plainHost(u.Host) {
		return fmt.Errorf("%q: the name of a host has plain letters, such as xn--bcher-kva.example for bücher.example", of)
	}
	if host := strings.ToLower(strings.TrimRight(u.Hostname(), ".")); strings.HasSuffix(host, adapterHost) { // it would go with the account of that one
		return fmt.Errorf("%q is for the adapter of a connector, and Agenity alone calls it", of)
	}
	return nil
}

// plainHost says that the name of a host has only letters that mean the same everywhere. It is asked before the name is made
// small: that turns some other letters into plain ones, and a call goes to another host then.
func plainHost(host string) bool {
	return !strings.ContainsFunc(host, func(r rune) bool { return r > unicode.MaxASCII })
}

// asHost is the name of a host in the one form in which it is compared, with its port when that is not 443.
func asHost(typed string) (string, error) {
	name := strings.ToLower(strings.TrimSpace(typed))
	host, port, err := net.SplitHostPort(name)
	if err != nil {
		host, port = name, "443"
	}
	if n, err := strconv.Atoi(port); err != nil || n < 1 || n > 65535 || len(host) > 253 || !plainHost(typed) || !isHost.MatchString(host) {
		return "", fmt.Errorf("reaches: %q is no name of a host. Write it like api.example.com, without a path", typed)
	}
	if port == "443" {
		return host, nil
	}
	return net.JoinHostPort(host, port), nil
}

// addressWith is the same for one in which a person fills in something. What stands at its beginning has the https:// in it.
func addressWith(fields string) error {
	if fields == "" {
		return nil
	}
	plain := fields
	if at := inBraces.FindStringIndex(plain); at != nil && at[0] == 0 {
		plain = "https://x" + plain[at[1]:]
	}
	return address(inBraces.ReplaceAllString(plain, "x"))
}

// HostOf is the host of an address, as Reaches names it.
func HostOf(of string) string {
	if host := webrtcrtc.HostOf(of); host != "" {
		return host
	}
	u, err := url.Parse(of)
	if err != nil || u.Host == "" {
		return ""
	}
	if u.Port() == "" && u.Scheme == "http" {
		return net.JoinHostPort(strings.ToLower(u.Hostname()), "80")
	}
	host, err := asHost(u.Host)
	if err != nil {
		return u.Host
	}
	return host
}

// reaches says whether the file names a host. values are what a person has typed.
func (c *Connector) reaches(host string, values map[string]string) bool {
	return slices.Contains(c.hosts(values), host)
}

// hosts are those of Reaches, with what a person has typed.
func (c *Connector) hosts(values map[string]string) (all []string) {
	for _, h := range c.Reaches {
		if in := inBraces.FindStringSubmatch(h); in != nil {
			if h = HostOf(values[in[1]]); h == "" {
				continue
			}
		}
		all = append(all, h)
	}
	return all
}

// Fault finds the sentence of the provider for an answer, nil when it has none.
func (c *Connector) Fault(status int, code string) *Fault {
	for i, f := range c.Faults {
		if f.Status != 0 && f.Status == status || f.Code != "" && f.Code == code {
			return &c.Faults[i]
		}
	}
	return nil
}
